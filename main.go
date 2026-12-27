package main

import (
	"embed"
	"fmt"
	"log"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"persona/internal/analysis"
	"persona/internal/app"
	"persona/internal/modules/business"
	"persona/internal/modules/focus"
	"persona/internal/modules/habits"
	"persona/internal/modules/journal"
	"persona/internal/modules/money"
	"persona/internal/modules/schedule"
	"persona/internal/modules/todos"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	rt, err := app.Start(app.Config{})
	if err != nil {
		log.Fatal(err)
	}
	defer rt.Close()

	// Start the local server before the window opens so the UI always sees
	// a live service on desktop. Android disables the loopback server because
	// another app on the device could reach it.
	serverErr := make(chan error, 1)
	if app.LocalServerSupported() {
		go func() {
			if err := rt.Server.Start(); err != nil {
				log.Printf("server error: %v", err)
				serverErr <- err
			}
		}()
		log.Printf("Local endpoint: %s", rt.Server.BaseURL())
	} else {
		log.Printf("Local server: disabled on this platform")
	}
	log.Printf("Persona %s", app.Version)
	log.Printf("Data directory: %s", rt.Paths.DataDir)

	rt.Todos.SetReminderHook(func(t todos.Task) {
		emitReminder(ReminderEvent{Module: "todos", EntityID: t.ID, Title: t.Title, DueDate: t.DueDate, DueTime: t.DueTime})
	})
	rt.Habits.SetReminderHook(func(h habits.Habit) {
		emitReminder(ReminderEvent{Module: "habits", EntityID: h.ID, Title: h.Name, DueDate: time.Now().Format("2006-01-02"), DueTime: h.ReminderTime})
	})
	rt.Schedule.SetReminderHook(func(r schedule.Reminder) {
		dueDate := r.StartAt
		dueTime := ""
		if t, err := time.Parse(time.RFC3339, r.StartAt); err == nil {
			l := t.In(time.Local)
			dueDate = l.Format("2006-01-02")
			dueTime = l.Format("15:04")
		}
		emitReminder(ReminderEvent{Module: "schedule", EntityID: r.EventID, Title: r.Title, DueDate: dueDate, DueTime: dueTime})
	})
	rt.Journal.SetReminderHook(func(r journal.Reminder) {
		emitReminder(ReminderEvent{
			Module: "journal", Title: "How did today feel?", Message: r.Prompt,
			DueDate: r.Date, DueTime: r.Time,
		})
	})
	rt.Analysis.SetNudgeHook(func(n analysis.WeeklyReviewNudge) {
		emitReminder(ReminderEvent{
			Module: "weekly_review", Title: "Weekly review is ready",
			Message: "Reflect on this week and set your focus for next week.",
			DueDate: n.WeekEnd, DueTime: n.Time,
		})
	})
	rt.Business.SetBillReminderHook(func(b business.BillReminder) {
		emitReminder(ReminderEvent{
			Module: "business", EntityID: b.RuleID, Title: b.Name, Message: b.Message,
			DueDate: b.DueDate,
		})
	})
	rt.Business.SetBudgetAlertHook(func(a business.BudgetAlert) {
		title := "Budget alert"
		if a.Name != "" {
			title = "Budget alert: " + a.Name
		}
		emitReminder(ReminderEvent{
			Module: "business", EntityID: a.BudgetID, Title: title, Message: a.Message,
			DueDate: a.PeriodEnd,
		})
	})
	rt.Money.SetReminderHook(func(r money.Reminder) {
		emitReminder(ReminderEvent{
			Module: "money", EntityID: r.EntityID, Title: r.Title, Message: r.Message,
			DueDate: r.DueDate, DueTime: r.DueTime,
		})
	})
	rt.Money.SetChangedHook(func(action string, id int64) {
		emitChanged("money", action, id)
	})
	rt.Focus.SetReminderHook(func(ev focus.FocusEvent) {
		emitReminder(ReminderEvent{
			Module: "focus", EntityID: ev.SessionID, Title: ev.Title, Message: ev.Message,
			DueDate: ev.DueDate, DueTime: ev.DueTime,
		})
		emitChanged("focus", ev.Type, ev.SessionID)
		if ev.Type == focus.EventSessionComplete {
			emitChanged("business", "logged", 0)
			emitChanged("habits", "logged", 0)
			emitChanged("planner", "done", 0)
		}
	})

	rt.AI.SetEmit(func(name string, payload any) {
		emit(name, payload)
	})
	rt.AI.SetChangedHook(func(module, action string, id int64) {
		emitChanged(module, action, id)
	})
	wireAutomationHooks(rt)
	rt.Capture.SetChangedHook(func(module, action string, id int64) {
		emitChanged(module, action, id)
	})
	rt.MCP.SetEmit(func(name string, payload any) {
		emit(name, payload)
	})
	rt.Analysis.SetEmit(func(name string, payload any) {
		emit(name, payload)
	})
	rt.Notes.SetChangedHook(func(module, action string, id int64) {
		emitChanged(module, action, id)
	})
	rt.Backup.SetEmit(func(name string, payload any) {
		emit(name, payload)
	})
	rt.BackupSync.SetEmit(func(name string, payload any) {
		emit(name, payload)
	})

	wailsApp := application.New(application.Options{
		Name:        "Persona",
		Description: "AI Personal Management Software",
		Services: []application.Service{
			application.NewService(NewAppService(rt)),
			application.NewService(NewSecurityService(rt)),
			application.NewService(NewDesktopService(rt)),
			application.NewService(NewProjectsService(rt)),
			application.NewService(NewTodosService(rt)),
			application.NewService(NewHabitsService(rt)),
			application.NewService(NewJournalService(rt)),
			application.NewService(NewGoalsService(rt)),
			application.NewService(NewNotesService(rt)),
			application.NewService(NewBookmarksService(rt)),
			application.NewService(NewMediaService(rt)),
			application.NewService(NewSkillsService(rt)),
			application.NewService(NewScheduleService(rt)),
			application.NewService(NewCaptureService(rt)),
			application.NewService(NewBusinessService(rt)),
			application.NewService(NewMoneyService(rt)),
			application.NewService(NewWhiteboardService(rt)),
			application.NewService(NewPlannerService(rt)),
			application.NewService(NewFocusService(rt)),
			application.NewService(NewTodayService(rt)),
			application.NewService(NewAIService(rt)),
			application.NewService(NewMCPService(rt)),
			application.NewService(NewAnalysisService(rt)),
			application.NewService(NewBackupService(rt)),
			application.NewService(NewSyncService(rt)),
			application.NewService(NewDataService(rt)),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		OnShutdown: func() {
			_ = rt.Close()
		},
	})

	eventsReady.Store(true)
	win := wailsApp.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:            "Persona",
		Width:            1360,
		Height:           860,
		MinWidth:         960,
		MinHeight:        640,
		BackgroundColour: application.NewRGB(246, 245, 241),
		URL:              "/",
	})

	platformDesktopSetup(wailsApp, win, rt)
	platformAfterStart(wailsApp, rt)

	if err := wailsApp.Run(); err != nil {
		fmt.Println("Error:", err)
	}
	select {
	case err := <-serverErr:
		if err != nil {
			log.Printf("server error: %v", err)
		}
	default:
	}
}
