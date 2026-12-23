package journal

import (
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

const settingsKey = "journal_settings"

// Settings holds per-device journal customization.
type Settings struct {
	MoodLabels        [5]string `json:"moodLabels"`
	EnergyLabels      [5]string `json:"energyLabels"`
	GratitudeLabel    string    `json:"gratitudeLabel"`
	GratitudePrompt   string    `json:"gratitudePrompt"`
	HighlightsLabel   string    `json:"highlightsLabel"`
	HighlightsPrompt  string    `json:"highlightsPrompt"`
	ChallengesLabel   string    `json:"challengesLabel"`
	ChallengesPrompt  string    `json:"challengesPrompt"`
	ReflectionLabel   string    `json:"reflectionLabel"`
	ReflectionPrompt  string    `json:"reflectionPrompt"`
	ReflectionPrompts []string  `json:"reflectionPrompts"`
	ShowEnergy        bool      `json:"showEnergy"`
	ShowChallenges    bool      `json:"showChallenges"`
	Autosave          bool      `json:"autosave"`
	AutosaveSeconds   int       `json:"autosaveSeconds"`
	ReminderEnabled   bool      `json:"reminderEnabled"`
	ReminderTime      string    `json:"reminderTime"`
}

// DefaultSettings returns the built-in journal labels and behavior.
func DefaultSettings() Settings {
	return Settings{
		MoodLabels:       [5]string{"Rough", "Low", "Okay", "Good", "Great"},
		EnergyLabels:     [5]string{"Drained", "Low", "Steady", "Charged", "Energized"},
		GratitudeLabel:   "Gratitude",
		GratitudePrompt:  "Three things I'm grateful for…",
		HighlightsLabel:  "Highlights",
		HighlightsPrompt: "What went well today?",
		ChallengesLabel:  "Challenges & lessons",
		ChallengesPrompt: "What was hard? What did you learn?",
		ReflectionLabel:  "Reflection",
		ReflectionPrompt: "Write freely in Markdown… What mattered today? What do you want to carry into tomorrow?",
		ReflectionPrompts: []string{
			"What mattered most today?",
			"What energized or drained me?",
			"What would I do differently?",
			"One small win to remember",
			"What am I carrying into tomorrow?",
		},
		ShowEnergy:      true,
		ShowChallenges:  true,
		Autosave:        true,
		AutosaveSeconds: 3,
		ReminderEnabled: false,
		ReminderTime:    "20:00",
	}
}

// GetSettings returns saved journal settings merged with defaults.
func (s *Service) GetSettings() (Settings, error) {
	out := DefaultSettings()
	raw, ok, err := s.db.GetSetting(settingsKey)
	if err != nil {
		return out, err
	}
	if !ok || strings.TrimSpace(raw) == "" {
		return out, nil
	}
	var saved Settings
	if err := json.Unmarshal([]byte(raw), &saved); err != nil {
		return out, nil
	}
	return mergeSettings(out, saved), nil
}

// SaveSettings validates and stores journal settings.
func (s *Service) SaveSettings(in Settings) (Settings, error) {
	prev, _ := s.GetSettings()
	out := mergeSettings(DefaultSettings(), in)
	if err := validateSettings(out); err != nil {
		return Settings{}, err
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return Settings{}, err
	}
	if err := s.db.SetSetting(settingsKey, string(raw)); err != nil {
		return Settings{}, err
	}
	// A changed reminder schedule should be eligible to fire again today.
	if prev.ReminderEnabled != out.ReminderEnabled || prev.ReminderTime != out.ReminderTime {
		_ = s.db.SetSetting(reminderFiredKey, "")
	}
	return out, nil
}

func mergeSettings(base, saved Settings) Settings {
	for i := 0; i < 5; i++ {
		if strings.TrimSpace(saved.MoodLabels[i]) != "" {
			base.MoodLabels[i] = strings.TrimSpace(saved.MoodLabels[i])
		}
		if strings.TrimSpace(saved.EnergyLabels[i]) != "" {
			base.EnergyLabels[i] = strings.TrimSpace(saved.EnergyLabels[i])
		}
	}
	setIf := func(dst *string, v string) {
		if strings.TrimSpace(v) != "" {
			*dst = strings.TrimSpace(v)
		}
	}
	setIf(&base.GratitudeLabel, saved.GratitudeLabel)
	setIf(&base.GratitudePrompt, saved.GratitudePrompt)
	setIf(&base.HighlightsLabel, saved.HighlightsLabel)
	setIf(&base.HighlightsPrompt, saved.HighlightsPrompt)
	setIf(&base.ChallengesLabel, saved.ChallengesLabel)
	setIf(&base.ChallengesPrompt, saved.ChallengesPrompt)
	setIf(&base.ReflectionLabel, saved.ReflectionLabel)
	setIf(&base.ReflectionPrompt, saved.ReflectionPrompt)
	if len(saved.ReflectionPrompts) > 0 {
		base.ReflectionPrompts = cleanPrompts(saved.ReflectionPrompts)
	}
	// Booleans default usefully when decoding older/partial JSON: only honor
	// explicit false for fields that are valid to turn off. We keep saved flags
	// when they are intentionally false; callers send all fields from the UI.
	base.ShowEnergy = saved.ShowEnergy
	base.ShowChallenges = saved.ShowChallenges
	base.Autosave = saved.Autosave
	base.ReminderEnabled = saved.ReminderEnabled
	if trimmed := strings.TrimSpace(saved.ReminderTime); trimmed != "" {
		base.ReminderTime = trimmed
	}
	if saved.AutosaveSeconds > 0 {
		base.AutosaveSeconds = saved.AutosaveSeconds
	}
	return base
}

func cleanPrompts(list []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, raw := range list {
		p := strings.Join(strings.Fields(raw), " ")
		if p == "" || seen[p] {
			continue
		}
		if utf8.RuneCountInString(p) > 200 {
			p = string([]rune(p)[:200])
		}
		seen[p] = true
		out = append(out, p)
		if len(out) >= 20 {
			break
		}
	}
	if len(out) == 0 {
		return DefaultSettings().ReflectionPrompts
	}
	return out
}

func validateSettings(in Settings) error {
	check := func(name, v string, max int) error {
		if v == "" {
			return errors.New(name + " cannot be empty")
		}
		if utf8.RuneCountInString(v) > max {
			return errors.New(name + " is too long")
		}
		return nil
	}
	for i := 0; i < 5; i++ {
		if err := check("mood label", in.MoodLabels[i], 30); err != nil {
			return err
		}
		if err := check("energy label", in.EnergyLabels[i], 30); err != nil {
			return err
		}
	}
	for _, f := range []struct {
		name string
		v    string
		max  int
	}{
		{"gratitude label", in.GratitudeLabel, 60},
		{"gratitude prompt", in.GratitudePrompt, 200},
		{"highlights label", in.HighlightsLabel, 60},
		{"highlights prompt", in.HighlightsPrompt, 200},
		{"challenges label", in.ChallengesLabel, 60},
		{"challenges prompt", in.ChallengesPrompt, 200},
		{"reflection label", in.ReflectionLabel, 60},
		{"reflection prompt", in.ReflectionPrompt, 300},
	} {
		if err := check(f.name, f.v, f.max); err != nil {
			return err
		}
	}
	if in.AutosaveSeconds < 1 || in.AutosaveSeconds > 30 {
		return errors.New("autosave delay must be between 1 and 30 seconds")
	}
	if in.ReminderTime == "" {
		return errors.New("reminder time cannot be empty")
	}
	if t, err := time.Parse("15:04", in.ReminderTime); err != nil || len(in.ReminderTime) != 5 || t.Format("15:04") != in.ReminderTime {
		return errors.New("reminder time must use HH:MM")
	}
	if len(in.ReflectionPrompts) == 0 || len(in.ReflectionPrompts) > 20 {
		return errors.New("keep between 1 and 20 reflection prompts")
	}
	for _, p := range in.ReflectionPrompts {
		if utf8.RuneCountInString(p) > 200 {
			return errors.New("reflection prompt is too long")
		}
	}
	return nil
}
