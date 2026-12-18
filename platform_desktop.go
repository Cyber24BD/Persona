//go:build !android

package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"

	"persona/internal/app"
)

// Desktop builds keep the native shell behavior unchanged; these hooks exist so
// shared app wiring can call the same platform entry points on every OS.
func platformAfterStart(*application.App, *app.Runtime) {}

func platformSetSyncBackground(bool) {}

func platformNotifyReminder(ReminderEvent) {}
