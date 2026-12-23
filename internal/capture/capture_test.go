package capture_test

import (
	"path/filepath"
	"testing"
	"time"

	"persona/internal/capture"
	"persona/internal/modules"
	"persona/internal/modules/goals"
	"persona/internal/modules/habits"
	"persona/internal/modules/notes"
	"persona/internal/modules/projects"
	"persona/internal/modules/schedule"
	"persona/internal/modules/todos"
	"persona/internal/store"
)

func testNow() time.Time {
	return time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
}

func TestParseTodos(t *testing.T) {
	now := testNow()
	cases := []struct {
		name  string
		text  string
		check func(t *testing.T, p capture.Parsed)
	}{
		{
			name: "date time tag priority",
			text: "Pay rent tomorrow at 9am #finance !high",
			check: func(t *testing.T, p capture.Parsed) {
				if p.Kind != capture.KindTodo || p.Title != "Pay rent" {
					t.Fatalf("got kind=%s title=%q", p.Kind, p.Title)
				}
				if p.DueDate != "2026-12-24" || p.DueTime != "09:00" {
					t.Fatalf("due = %s %s", p.DueDate, p.DueTime)
				}
				if p.Priority != 3 {
					t.Fatalf("priority = %d", p.Priority)
				}
				if len(p.Tags) != 1 || p.Tags[0] != "finance" {
					t.Fatalf("tags = %v", p.Tags)
				}
			},
		},
		{
			name: "plain todo",
			text: "Buy milk #errands !low",
			check: func(t *testing.T, p capture.Parsed) {
				if p.Kind != capture.KindTodo || p.Title != "Buy milk" {
					t.Fatalf("got kind=%s title=%q", p.Kind, p.Title)
				}
				if p.DueDate != "" || p.DueTime != "" {
					t.Fatalf("due should be empty, got %s %s", p.DueDate, p.DueTime)
				}
				if p.Priority != 1 || len(p.Tags) != 1 || p.Tags[0] != "errands" {
					t.Fatalf("priority=%d tags=%v", p.Priority, p.Tags)
				}
			},
		},
		{
			name: "weekday time",
			text: "Call mom friday 18:00",
			check: func(t *testing.T, p capture.Parsed) {
				if p.Kind != capture.KindTodo || p.Title != "Call mom" {
					t.Fatalf("got kind=%s title=%q", p.Kind, p.Title)
				}
				if p.DueDate != "2026-12-25" || p.DueTime != "18:00" {
					t.Fatalf("due = %s %s", p.DueDate, p.DueTime)
				}
			},
		},
		{
			name: "tomorrow morning sets period time",
			text: "submit report tomorrow morning",
			check: func(t *testing.T, p capture.Parsed) {
				if p.Kind != capture.KindTodo || p.Title != "submit report" {
					t.Fatalf("got kind=%s title=%q", p.Kind, p.Title)
				}
				if p.DueDate != "2026-12-24" || p.DueTime != "09:00" {
					t.Fatalf("due = %s %s", p.DueDate, p.DueTime)
				}
			},
		},
		{
			name: "monthly repeating todo",
			text: "Pay rent every month",
			check: func(t *testing.T, p capture.Parsed) {
				if p.Kind != capture.KindTodo || p.Title != "Pay rent" || p.Repeat != "monthly" {
					t.Fatalf("kind=%s title=%q repeat=%q", p.Kind, p.Title, p.Repeat)
				}
			},
		},
		{
			name: "reminder relative to due time",
			text: "Call plumber tomorrow 2pm remind me 15m before",
			check: func(t *testing.T, p capture.Parsed) {
				if p.Kind != capture.KindTodo || p.Title != "Call plumber" {
					t.Fatalf("kind=%s title=%q", p.Kind, p.Title)
				}
				if p.DueDate != "2026-12-24" || p.DueTime != "14:00" {
					t.Fatalf("due = %s %s", p.DueDate, p.DueTime)
				}
				if p.ReminderAt != "2026-12-24T13:45:00Z" {
					t.Fatalf("reminderAt = %q", p.ReminderAt)
				}
			},
		},
		{
			name: "call without preposition stays todo",
			text: "call mom tomorrow at 5pm",
			check: func(t *testing.T, p capture.Parsed) {
				if p.Kind != capture.KindTodo || p.Title != "call mom" {
					t.Fatalf("kind=%s title=%q", p.Kind, p.Title)
				}
				if p.DueDate != "2026-12-24" || p.DueTime != "17:00" {
					t.Fatalf("due = %s %s", p.DueDate, p.DueTime)
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.check(t, capture.Parse(tc.text, now))
		})
	}
}

func TestParseEvents(t *testing.T) {
	now := testNow()
	cases := []struct {
		name  string
		text  string
		check func(t *testing.T, p capture.Parsed)
	}{
		{
			name: "meeting with duration",
			text: "Meeting with Alex next tuesday 3pm for 1h",
			check: func(t *testing.T, p capture.Parsed) {
				if p.Kind != capture.KindEvent || p.Title != "Meeting with Alex" {
					t.Fatalf("kind=%s title=%q", p.Kind, p.Title)
				}
				if p.StartAt != "2026-12-29T15:00:00Z" || p.EndAt != "2026-12-29T16:00:00Z" {
					t.Fatalf("start=%s end=%s", p.StartAt, p.EndAt)
				}
				if p.AllDay || p.DurationMin != 60 {
					t.Fatalf("allDay=%v duration=%d", p.AllDay, p.DurationMin)
				}
			},
		},
		{
			name: "lunch default time",
			text: "Lunch with Sam tomorrow",
			check: func(t *testing.T, p capture.Parsed) {
				if p.Kind != capture.KindEvent || p.Title != "Lunch with Sam" {
					t.Fatalf("kind=%s title=%q", p.Kind, p.Title)
				}
				if p.StartAt != "2026-12-24T12:00:00Z" || p.EndAt != "2026-12-24T13:00:00Z" {
					t.Fatalf("start=%s end=%s", p.StartAt, p.EndAt)
				}
			},
		},
		{
			name: "all day event",
			text: "Dentist appointment tomorrow",
			check: func(t *testing.T, p capture.Parsed) {
				if p.Kind != capture.KindEvent || p.Title != "Dentist appointment" {
					t.Fatalf("kind=%s title=%q", p.Kind, p.Title)
				}
				if !p.AllDay || p.StartAt != "2026-12-24T00:00:00Z" || p.EndAt != "2026-12-25T00:00:00Z" {
					t.Fatalf("allDay=%v start=%s end=%s", p.AllDay, p.StartAt, p.EndAt)
				}
			},
		},
		{
			name: "weekday repeat",
			text: "Standup every weekday at 9:30am",
			check: func(t *testing.T, p capture.Parsed) {
				if p.Kind != capture.KindEvent || p.Title != "Standup" {
					t.Fatalf("kind=%s title=%q", p.Kind, p.Title)
				}
				if p.RRule != "FREQ=WEEKLY;INTERVAL=1;BYDAY=MO,TU,WE,TH,FR" {
					t.Fatalf("rrule = %q", p.RRule)
				}
				// 09:30 has already passed at 10:00, so it moves to tomorrow.
				if p.StartAt != "2026-12-24T09:30:00Z" {
					t.Fatalf("start = %q", p.StartAt)
				}
			},
		},
		{
			name: "reminder before",
			text: "remind me 15m before meeting with Alex tomorrow at 3pm",
			check: func(t *testing.T, p capture.Parsed) {
				if p.Kind != capture.KindEvent || p.Title != "meeting with Alex" {
					t.Fatalf("kind=%s title=%q", p.Kind, p.Title)
				}
				if len(p.ReminderMinutes) != 1 || p.ReminderMinutes[0] != 15 {
					t.Fatalf("reminders = %v", p.ReminderMinutes)
				}
				if p.StartAt != "2026-12-24T15:00:00Z" {
					t.Fatalf("start = %q", p.StartAt)
				}
			},
		},
		{
			name: "relative clock time",
			text: "meeting in 30 minutes",
			check: func(t *testing.T, p capture.Parsed) {
				if p.Kind != capture.KindEvent || p.StartAt != "2026-12-23T10:30:00Z" {
					t.Fatalf("kind=%s start=%q", p.Kind, p.StartAt)
				}
			},
		},
		{
			name: "explicit prefix",
			text: "event: Design review on Jan 5 2027 at noon",
			check: func(t *testing.T, p capture.Parsed) {
				if p.Kind != capture.KindEvent || p.Title != "Design review" {
					t.Fatalf("kind=%s title=%q", p.Kind, p.Title)
				}
				if p.StartAt != "2027-01-05T12:00:00Z" {
					t.Fatalf("start = %q", p.StartAt)
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.check(t, capture.Parse(tc.text, now))
		})
	}
}

func TestParseHabitsAndNotes(t *testing.T) {
	now := testNow()
	t.Run("duration habit", func(t *testing.T) {
		p := capture.Parse("Habit: read 30 min every day at 9pm", now)
		if p.Kind != capture.KindHabit || p.Title != "read" {
			t.Fatalf("kind=%s title=%q", p.Kind, p.Title)
		}
		if p.TargetType != "duration" || p.TargetValue != 30 || p.Unit != "min" {
			t.Fatalf("target=%s %v %s", p.TargetType, p.TargetValue, p.Unit)
		}
		if p.ReminderTime != "21:00" {
			t.Fatalf("reminder = %q", p.ReminderTime)
		}
		if p.HabitKind != "build" {
			t.Fatalf("habitKind = %q", p.HabitKind)
		}
	})
	t.Run("weekly habit inferred", func(t *testing.T) {
		p := capture.Parse("Gym 3x a week", now)
		if p.Kind != capture.KindHabit || p.Title != "Gym" {
			t.Fatalf("kind=%s title=%q", p.Kind, p.Title)
		}
		if p.TargetType != "weekly" || p.TimesPerWeek != 3 {
			t.Fatalf("target=%s times=%d", p.TargetType, p.TimesPerWeek)
		}
	})
	t.Run("weekday habit", func(t *testing.T) {
		p := capture.Parse("habit: stretch every monday and wednesday", now)
		if p.Kind != capture.KindHabit || p.Title != "stretch" || p.TimesPerWeek != 2 {
			t.Fatalf("kind=%s title=%q times=%d", p.Kind, p.Title, p.TimesPerWeek)
		}
	})
	t.Run("avoid habit", func(t *testing.T) {
		p := capture.Parse("quit: smoking", now)
		if p.Kind != capture.KindHabit || p.Title != "smoking" || p.HabitKind != "avoid" {
			t.Fatalf("kind=%s title=%q habitKind=%q", p.Kind, p.Title, p.HabitKind)
		}
	})
	t.Run("note title and body", func(t *testing.T) {
		p := capture.Parse("Note: ideas for launch\n- landing page\n- emails", now)
		if p.Kind != capture.KindNote || p.Title != "ideas for launch" {
			t.Fatalf("kind=%s title=%q", p.Kind, p.Title)
		}
		if p.BodyMD != "- landing page\n- emails" {
			t.Fatalf("body = %q", p.BodyMD)
		}
	})
}

func newService(t *testing.T) (*capture.Service, *todos.Service, *habits.Service, *notes.Service, *schedule.Service) {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.MigrateCore(); err != nil {
		t.Fatal(err)
	}
	projSvc := projects.NewService(st)
	todoSvc := todos.NewService(st)
	todoSvc.SetProjectDirectory(projSvc)
	projSvc.SetCardStore(todoSvc)
	habitSvc := habits.NewService(st)
	goalSvc := goals.NewService(st)
	noteSvc := notes.NewService(st, dir)
	schedSvc := schedule.NewService(st)
	reg := modules.NewRegistry(
		projects.NewModule(projSvc),
		todos.NewModule(todoSvc),
		habits.NewModule(habitSvc),
		goals.NewModule(goalSvc),
		notes.NewModule(noteSvc),
		schedule.NewModule(schedSvc),
	)
	if err := reg.ApplyMigrations(st); err != nil {
		t.Fatal(err)
	}
	svc := capture.NewService(todoSvc, habitSvc, noteSvc, schedSvc, goalSvc)
	svc.SetClock(testNow)
	return svc, todoSvc, habitSvc, noteSvc, schedSvc
}

func TestServiceCreatesAndUndoes(t *testing.T) {
	svc, todoSvc, habitSvc, noteSvc, schedSvc := newService(t)

	t.Run("todo", func(t *testing.T) {
		res, err := svc.Create("Pay rent tomorrow at 9am #finance !high")
		if err != nil {
			t.Fatal(err)
		}
		if res.Module != "todos" || res.ID <= 0 {
			t.Fatalf("result = %+v", res)
		}
		task, err := todoSvc.GetTask(res.ID)
		if err != nil {
			t.Fatal(err)
		}
		if task.Title != "Pay rent" || task.DueDate != "2026-12-24" || task.DueTime != "09:00" || task.Priority != 3 {
			t.Fatalf("task = %+v", task)
		}
		if len(task.Tags) != 1 || task.Tags[0] != "finance" {
			t.Fatalf("tags = %v", task.Tags)
		}
		if err := svc.Undo(res); err != nil {
			t.Fatal(err)
		}
		if _, err := todoSvc.GetTask(res.ID); err == nil {
			t.Fatal("task should be deleted after undo")
		}
	})

	t.Run("event", func(t *testing.T) {
		preview := svc.Parse("Meeting with Alex tomorrow at 3pm for 1h")
		if preview.Kind != capture.KindEvent || preview.BookID <= 0 || preview.BookName != "Personal" {
			t.Fatalf("preview = %+v", preview)
		}
		res, err := svc.Create("Meeting with Alex tomorrow at 3pm for 1h")
		if err != nil {
			t.Fatal(err)
		}
		if res.Module != "schedule" {
			t.Fatalf("module = %s", res.Module)
		}
		ev, err := schedSvc.GetEvent(res.ID)
		if err != nil {
			t.Fatal(err)
		}
		if ev.Title != "Meeting with Alex" || ev.StartAt != "2026-12-24T15:00:00Z" || ev.EndAt != "2026-12-24T16:00:00Z" {
			t.Fatalf("event = %+v", ev)
		}
		if ev.BookName != "Personal" {
			t.Fatalf("book = %q", ev.BookName)
		}
	})

	t.Run("habit", func(t *testing.T) {
		res, err := svc.Create("Habit: read 30 min every day at 9pm")
		if err != nil {
			t.Fatal(err)
		}
		detail, err := habitSvc.GetHabit(res.ID, "2026-12-23")
		if err != nil {
			t.Fatal(err)
		}
		h := detail.Habit
		if h.Name != "read" || h.TargetType != "duration" || h.TargetValue != 30 || h.ReminderTime != "21:00" {
			t.Fatalf("habit = %+v", h)
		}
	})

	t.Run("note", func(t *testing.T) {
		res, err := svc.Create("Note: Launch plan\nShip the quick capture bar")
		if err != nil {
			t.Fatal(err)
		}
		detail, err := noteSvc.GetNote(res.ID)
		if err != nil {
			t.Fatal(err)
		}
		if detail.Note.Title != "Launch plan" || detail.Note.BodyMD != "Ship the quick capture bar" {
			t.Fatalf("note = %+v", detail.Note)
		}
	})

	t.Run("goal", func(t *testing.T) {
		preview := svc.Parse("Goal: Launch Persona 1.0 by Dec 31 #work")
		if preview.Kind != capture.KindGoal || preview.Title != "Launch Persona 1.0" || preview.DueDate != "2026-12-31" {
			t.Fatalf("goal preview = %+v", preview)
		}
		res, err := svc.Create("Goal: Launch Persona 1.0 by Dec 31 #work")
		if err != nil {
			t.Fatal(err)
		}
		if res.Module != "goals" || res.ID <= 0 {
			t.Fatalf("goal result = %+v", res)
		}
		if err := svc.Undo(res); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("empty input", func(t *testing.T) {
		if _, err := svc.Create("   "); err == nil {
			t.Fatal("expected an error for empty input")
		}
		if _, err := svc.Create("#onlytag"); err == nil {
			t.Fatal("expected an error for a capture with no title")
		}
	})
}
