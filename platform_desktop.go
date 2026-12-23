//go:build !android

package main

import (
	_ "embed"
	"errors"
	"log"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"persona/internal/app"
)

//go:embed build/appicon.png
var desktopTrayIcon []byte

var (
	desktopMu      sync.Mutex
	desktopApp     *application.App
	desktopWindow  *application.WebviewWindow
	desktopTray    *application.SystemTray
	desktopHotKey  = "Ctrl+Shift+Space"
)

func platformAfterStart(*application.App, *app.Runtime) {}

// platformDesktopSetup installs the desktop-only shell features: tray icon,
// global Quick Capture hotkey and a startup update check.
func platformDesktopSetup(wailsApp *application.App, win *application.WebviewWindow, rt *app.Runtime) {
	if wailsApp == nil {
		return
	}
	desktopMu.Lock()
	desktopApp = wailsApp
	desktopWindow = win
	desktopMu.Unlock()

	showWindow := func() {
		desktopMu.Lock()
		w := desktopWindow
		desktopMu.Unlock()
		if w == nil {
			return
		}
		w.Show()
		w.Restore()
	}
	emitQuickCapture := func() {
		showWindow()
		if wailsApp.Event != nil {
			wailsApp.Event.Emit("app:quick-capture", map[string]any{})
		}
	}

	if wailsApp.SystemTray != nil {
		tray := wailsApp.SystemTray.New()
		tray.SetIcon(desktopTrayIcon)
		tray.SetTooltip("Persona — AI Personal Manager")
		menu := application.NewMenu()
		menu.Add("Show Persona").OnClick(func(*application.Context) {
			showWindow()
		})
		menu.Add("Quick Capture").OnClick(func(*application.Context) {
			emitQuickCapture()
		})
		menu.AddSeparator()
		menu.Add("Quit Persona").OnClick(func(*application.Context) {
			if wailsApp.Event != nil {
				wailsApp.Event.Emit("app:quit-requested", map[string]any{})
			}
			wailsApp.Quit()
		})
		tray.SetMenu(menu)
		tray.OnClick(func() {
			desktopMu.Lock()
			w := desktopWindow
			desktopMu.Unlock()
			if w == nil {
				return
			}
			if w.IsVisible() {
				w.Hide()
			} else {
				w.Show()
				w.Restore()
			}
		})
		desktopMu.Lock()
		desktopTray = tray
		desktopMu.Unlock()
	}

	if wailsApp.GlobalShortcut != nil {
		if err := wailsApp.GlobalShortcut.Register("CmdOrCtrl+Shift+Space", emitQuickCapture); err != nil {
			log.Printf("global shortcut registration failed: %v", err)
		}
	}

	// Check for updates shortly after startup without blocking launch.
	go func() {
		time.Sleep(4 * time.Second)
		if rt == nil {
			return
		}
		info, err := rt.CheckForUpdates()
		if err == nil && info.UpdateAvailable && wailsApp.Event != nil {
			wailsApp.Event.Emit("app:update-available", info)
		}
	}()
}

func platformDesktopSupported() bool { return true }

func platformTrayEnabled() bool {
	desktopMu.Lock()
	defer desktopMu.Unlock()
	return desktopTray != nil
}

func platformGlobalHotkey() string { return desktopHotKey }

func platformAutostartState() (bool, bool, error) {
	desktopMu.Lock()
	appRef := desktopApp
	desktopMu.Unlock()
	if appRef == nil || appRef.Autostart == nil {
		return true, false, nil
	}
	enabled, err := appRef.Autostart.IsEnabled()
	if err != nil {
		return true, false, err
	}
	return true, enabled, nil
}

func platformSetAutostart(enabled bool) error {
	desktopMu.Lock()
	appRef := desktopApp
	desktopMu.Unlock()
	if appRef == nil || appRef.Autostart == nil {
		return errors.New("desktop integration is not ready")
	}
	if enabled {
		return appRef.Autostart.Enable()
	}
	return appRef.Autostart.Disable()
}

func platformSetSyncBackground(bool) {}

func platformNotifyReminder(ReminderEvent) {}
