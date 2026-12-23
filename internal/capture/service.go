package capture

import (
	"errors"
	"strings"
	"time"

	"persona/internal/modules/goals"
	"persona/internal/modules/habits"
	"persona/internal/modules/notes"
	"persona/internal/modules/schedule"
	"persona/internal/modules/todos"
)

// TodoAPI is the part of the todos module that quick capture needs.
type TodoAPI interface {
	CreateTask(todos.TaskInput) (todos.Task, error)
	DeleteTask(int64) error
}

// HabitAPI is the part of the habits module that quick capture needs.
type HabitAPI interface {
	CreateHabit(habits.HabitInput) (habits.Habit, error)
	DeleteHabit(int64) error
}

// NoteAPI is the part of the notes module that quick capture needs.
type NoteAPI interface {
	CreateNote(notes.NoteInput) (notes.Note, error)
	DeleteNote(int64) error
}

// ScheduleAPI is the part of the schedule module that quick capture needs.
type ScheduleAPI interface {
	ListCalendarBooks() ([]schedule.CalendarBook, error)
	CreateCalendarBook(schedule.BookInput) (schedule.CalendarBook, error)
	CreateEvent(schedule.EventInput) (schedule.Event, error)
	DeleteEvent(int64) error
}

// GoalAPI is the part of the goals module that quick capture needs.
type GoalAPI interface {
	CreateGoal(goals.GoalInput) (goals.Goal, error)
	DeleteGoal(int64) error
}

// Service parses free-form sentences and creates the matching record using
// the owning module's service. It owns no tables of its own.
type Service struct {
	todos    TodoAPI
	habits   HabitAPI
	notes    NoteAPI
	schedule ScheduleAPI
	goals    GoalAPI
	now      func() time.Time
	changed  func(module, action string, id int64)
}

// SetChangedHook wires the module data-changed event (UI refresh).
func (s *Service) SetChangedHook(fn func(module, action string, id int64)) {
	s.changed = fn
}

func (s *Service) notify(module, action string, id int64) {
	if s.changed != nil {
		s.changed(module, action, id)
	}
}

// NewService wires quick capture to the module services.
func NewService(t TodoAPI, h HabitAPI, n NoteAPI, s ScheduleAPI, g GoalAPI) *Service {
	return &Service{todos: t, habits: h, notes: n, schedule: s, goals: g, now: time.Now}
}

// SetClock overrides the clock (used by tests).
func (s *Service) SetClock(fn func() time.Time) {
	if fn != nil {
		s.now = fn
	}
}

// Parse returns a preview of what the sentence would create, including the
// default calendar book for events.
func (s *Service) Parse(text string) Parsed {
	now := s.now()
	p := Parse(text, now)
	s.resolveBook(&p)
	p.Summary = Summarize(p, now)
	return p
}

// Preview is the Wails-friendly alias for Parse.
func (s *Service) Preview(text string) (Parsed, error) {
	return s.Parse(text), nil
}

// Create parses the sentence and creates the record in its module.
func (s *Service) Create(text string) (Result, error) {
	if strings.TrimSpace(text) == "" {
		return Result{}, errors.New("write something to capture")
	}
	now := s.now()
	p := Parse(text, now)
	s.resolveBook(&p)
	p.Summary = Summarize(p, now)
	if p.Kind != KindNote && strings.TrimSpace(p.Title) == "" {
		return Result{}, errors.New("add a title to capture")
	}
	if p.Kind == KindNote && strings.TrimSpace(p.Title) == "" && strings.TrimSpace(p.BodyMD) == "" {
		return Result{}, errors.New("write something to capture")
	}

	switch p.Kind {
	case KindEvent:
		if s.schedule == nil {
			return Result{}, errors.New("schedule is not available")
		}
		if p.BookID <= 0 {
			book, err := s.schedule.CreateCalendarBook(schedule.BookInput{
				Name: "Personal", Color: "#0f7a7a", Visible: true,
			})
			if err != nil {
				return Result{}, err
			}
			p.BookID = book.ID
			p.BookName = book.Name
			p.Summary = Summarize(p, now)
		}
		ev, err := s.schedule.CreateEvent(schedule.EventInput{
			BookID:          p.BookID,
			Title:           p.Title,
			StartAt:         p.StartAt,
			EndAt:           p.EndAt,
			AllDay:          p.AllDay,
			RRule:           p.RRule,
			ReminderMinutes: p.ReminderMinutes,
		})
		if err != nil {
			return Result{}, err
		}
		s.notify("schedule", "captured", ev.ID)
		return Result{Kind: KindEvent, Module: "schedule", ID: ev.ID, Title: ev.Title, Summary: p.Summary, Parsed: p}, nil

	case KindHabit:
		if s.habits == nil {
			return Result{}, errors.New("habits are not available")
		}
		kind := p.HabitKind
		if kind != "avoid" {
			kind = "build"
		}
		targetType := p.TargetType
		if targetType == "" {
			targetType = "check"
		}
		targetValue := p.TargetValue
		if targetValue == 0 {
			switch targetType {
			case "weekly":
				targetValue = float64(p.TimesPerWeek)
			case "check":
				targetValue = 1
			}
		}
		h, err := s.habits.CreateHabit(habits.HabitInput{
			Name:         p.Title,
			Kind:         kind,
			TargetType:   targetType,
			TargetValue:  targetValue,
			Unit:         p.Unit,
			TimesPerWeek: p.TimesPerWeek,
			ReminderTime: p.ReminderTime,
			StartDate:    now.In(now.Location()).Format("2006-01-02"),
		})
		if err != nil {
			return Result{}, err
		}
		s.notify("habits", "captured", h.ID)
		return Result{Kind: KindHabit, Module: "habits", ID: h.ID, Title: h.Name, Summary: p.Summary, Parsed: p}, nil

	case KindNote:
		if s.notes == nil {
			return Result{}, errors.New("notes are not available")
		}
		n, err := s.notes.CreateNote(notes.NoteInput{
			Title:  p.Title,
			BodyMD: p.BodyMD,
			Type:   "note",
			Tags:   p.Tags,
		})
		if err != nil {
			return Result{}, err
		}
		s.notify("notes", "captured", n.ID)
		return Result{Kind: KindNote, Module: "notes", ID: n.ID, Title: n.Title, Summary: p.Summary, Parsed: p}, nil

	case KindGoal:
		if s.goals == nil {
			return Result{}, errors.New("goals are not available")
		}
		gr, err := s.goals.CreateGoal(goals.GoalInput{
			Title:      p.Title,
			TargetDate: p.DueDate,
			Status:     "active",
			Progress:   0,
			Color:      "#4f46e5",
			Tags:       p.Tags,
		})
		if err != nil {
			return Result{}, err
		}
		s.notify("goals", "captured", gr.ID)
		return Result{Kind: KindGoal, Module: "goals", ID: gr.ID, Title: gr.Title, Summary: p.Summary, Parsed: p}, nil

	default:
		if s.todos == nil {
			return Result{}, errors.New("todos are not available")
		}
		repeat := p.Repeat
		if repeat == "" {
			repeat = "none"
		}
		t, err := s.todos.CreateTask(todos.TaskInput{
			Title:      p.Title,
			DueDate:    p.DueDate,
			DueTime:    p.DueTime,
			ReminderAt: p.ReminderAt,
			Priority:   p.Priority,
			Status:     "open",
			RepeatRule: repeat,
			Tags:       p.Tags,
		})
		if err != nil {
			return Result{}, err
		}
		s.notify("todos", "captured", t.ID)
		return Result{Kind: KindTodo, Module: "todos", ID: t.ID, Title: t.Title, Summary: p.Summary, Parsed: p}, nil
	}
}

// Undo deletes the record created by a quick capture (used by AI/MCP undo).
func (s *Service) Undo(res Result) error {
	if res.ID <= 0 {
		return errors.New("nothing to undo")
	}
	var err error
	switch res.Module {
	case "todos":
		if s.todos == nil {
			return errors.New("todos are not available")
		}
		err = s.todos.DeleteTask(res.ID)
	case "schedule":
		if s.schedule == nil {
			return errors.New("schedule is not available")
		}
		err = s.schedule.DeleteEvent(res.ID)
	case "habits":
		if s.habits == nil {
			return errors.New("habits are not available")
		}
		err = s.habits.DeleteHabit(res.ID)
	case "notes":
		if s.notes == nil {
			return errors.New("notes are not available")
		}
		err = s.notes.DeleteNote(res.ID)
	case "goals":
		if s.goals == nil {
			return errors.New("goals are not available")
		}
		err = s.goals.DeleteGoal(res.ID)
	default:
		return errors.New("nothing to undo")
	}
	if err == nil {
		s.notify(res.Module, "undo", res.ID)
	}
	return err
}

// resolveBook picks the first visible local calendar book for events.
func (s *Service) resolveBook(p *Parsed) {
	if p.Kind != KindEvent || s.schedule == nil || p.BookID > 0 {
		return
	}
	books, err := s.schedule.ListCalendarBooks()
	if err != nil {
		return
	}
	var fallback *schedule.CalendarBook
	for i := range books {
		if books[i].Kind != "local" {
			continue
		}
		if fallback == nil {
			fallback = &books[i]
		}
		if books[i].Visible {
			p.BookID = books[i].ID
			p.BookName = books[i].Name
			return
		}
	}
	if fallback != nil {
		p.BookID = fallback.ID
		p.BookName = fallback.Name
	}
}
