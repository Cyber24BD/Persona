package journal

import (
	"fmt"
	"strings"
	"time"
)

// ExportMarkdown builds a Markdown document of all journal entries (newest
// first), including mood, energy, tags and every reflection field.
func (s *Service) ExportMarkdown() (string, int, error) {
	entries, err := s.ListEntries(EntryFilter{Limit: 500})
	if err != nil {
		return "", 0, err
	}
	var b strings.Builder
	now := time.Now().Format(dateLayout)
	b.WriteString("# Persona Journal\n\n")
	b.WriteString(fmt.Sprintf("Exported %s · %d entries\n\n", now, len(entries)))
	if len(entries) == 0 {
		b.WriteString("No journal entries yet.\n")
		return b.String(), 0, nil
	}
	for _, e := range entries {
		title := e.Title
		if title == "" {
			title = "Untitled day"
		}
		b.WriteString("---\n\n")
		b.WriteString(fmt.Sprintf("## %s — %s\n\n", e.Date, title))
		var meta []string
		if e.Mood > 0 {
			meta = append(meta, fmt.Sprintf("Mood: %d/5", e.Mood))
		}
		if e.Energy > 0 {
			meta = append(meta, fmt.Sprintf("Energy: %d/5", e.Energy))
		}
		if len(meta) > 0 {
			b.WriteString("*" + strings.Join(meta, " · ") + "*\n\n")
		}
		if len(e.Tags) > 0 {
			tags := make([]string, len(e.Tags))
			for i, t := range e.Tags {
				tags[i] = "#" + t
			}
			b.WriteString(strings.Join(tags, " ") + "\n\n")
		}
		writeSection(&b, "Gratitude", e.Gratitude)
		writeSection(&b, "Highlights", e.Highlights)
		writeSection(&b, "Challenges", e.Challenges)
		if strings.TrimSpace(e.ReflectionMD) != "" {
			b.WriteString("### Reflection\n\n")
			b.WriteString(strings.TrimSpace(e.ReflectionMD) + "\n\n")
		}
	}
	return b.String(), len(entries), nil
}

func writeSection(b *strings.Builder, heading, value string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return
	}
	b.WriteString("### " + heading + "\n\n")
	b.WriteString(value + "\n\n")
}
