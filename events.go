package main

import "github.com/wailsapp/wails/v3/pkg/application"

// ChangedEvent tells the UI that module data changed. Screens reload the
// modules they show when they receive it.
type ChangedEvent struct {
	Module string  `json:"module"`
	Action string  `json:"action"`
	IDs    []int64 `json:"ids"`
}

// ReminderEvent is emitted when a task reminder is due.
type ReminderEvent struct {
	Module   string `json:"module"`
	EntityID int64  `json:"entityId"`
	Title    string `json:"title"`
	Message  string `json:"message"`
	DueDate  string `json:"dueDate"`
	DueTime  string `json:"dueTime"`
}

func emit(name string, payload any) {
	a := application.Get()
	if a == nil || a.Event == nil {
		return
	}
	a.Event.Emit(name, payload)
}

func emitChanged(module, action string, ids ...int64) {
	if ids == nil {
		ids = []int64{}
	}
	emit("persona:changed", ChangedEvent{Module: module, Action: action, IDs: ids})
}

// emitReminder tells the UI a reminder fired and lets the platform layer add a
// native notification where supported (Android while backgrounded).
func emitReminder(ev ReminderEvent) {
	emit("reminder:fired", ev)
	platformNotifyReminder(ev)
}
