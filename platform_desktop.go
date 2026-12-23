//go:build !android

package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"log"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"persona/internal/app"
)

//go:embed build/appicon.png
var desktopTrayIcon []byte

var (
	desktopMu     sync.Mutex
	desktopApp    *application.App
	desktopWindow *application.WebviewWindow
	desktopTray   *application.SystemTray
	desktopHotKey = "Ctrl+Shift+Space"
)

func platformAfterStart(*application.App, *app.Runtime) {}

// platformOpenURL opens an http(s) URL in the operating system browser.
func platformOpenURL(rawURL string) error {
	if !strings.HasPrefix(rawURL, "https://") && !strings.HasPrefix(rawURL, "http://") {
		return errors.New("only http and https links can be opened")
	}
	a := application.Get()
	if a == nil || a.Browser == nil {
		return errors.New("the desktop browser integration is not ready")
	}
	return a.Browser.OpenURL(rawURL)
}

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

	// Start the Wails notification service (Windows Toast, Linux D-Bus,
	// macOS Notification Center) once for native desktop reminder alerts.
	notifSvc := notifications.New()
	if err := notifSvc.ServiceStartup(context.Background(), application.ServiceOptions{}); err != nil {
		log.Printf("notifications service startup failed: %v", err)
	} else if runtime.GOOS == "darwin" {
		go func() { _, _ = notifSvc.RequestNotificationAuthorization() }()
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

func platformNotifyReminder(ev ReminderEvent) {
	title := strings.TrimSpace(ev.Title)
	if title == "" {
		title = "Persona reminder"
	}
	body := strings.TrimSpace(ev.Message)
	if body == "" {
		parts := []string{}
		if due := strings.TrimSpace(ev.DueDate); due != "" {
			if t := strings.TrimSpace(ev.DueTime); t != "" {
				due += " " + t
			}
			parts = append(parts, due)
		}
		if ev.Module != "" {
			parts = append(parts, ev.Module)
		}
		body = strings.Join(parts, " - ")
		if body == "" {
			body = "You have a reminder in Persona."
		}
	}
	id := fmt.Sprintf("persona-%s-%d-%d", ev.Module, ev.EntityID, time.Now().UnixNano())
	_ = notifications.New().SendNotification(notifications.NotificationOptions{
		ID:       id,
		Title:    title,
		Body:     body,
		ThreadID: "persona-" + ev.Module,
	})
}
