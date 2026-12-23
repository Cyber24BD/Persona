//go:build android

package main

import (
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"persona/internal/app"
)

var (
	platformMu       sync.Mutex
	platformFgActive bool
	// platformForeground tracks whether the Android activity is visible so
	// reminders post a local notification only while Persona is backgrounded.
	platformForeground atomic.Bool
)

func platformAfterStart(wailsApp *application.App, rt *app.Runtime) {
	if wailsApp == nil || wailsApp.Event == nil {
		return
	}
	// Android maps ActivityCreated to Common.ApplicationStarted. Start or stop
	// the auto-sync foreground service once the activity exists, and refresh it
	// on resume so it reflects the current sync settings.
	wailsApp.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		platformForeground.Store(true)
		platformRefreshSyncBackground(rt)
	})
	wailsApp.Event.OnApplicationEvent(events.Android.ActivityResumed, func(*application.ApplicationEvent) {
		platformForeground.Store(true)
		// Android 15 may have stopped the dataSync service after its daily
		// timeout while the app was backgrounded. Force a refresh on resume so
		// the foreground service is re-established when sync still wants it.
		platformResumeSyncBackground(rt)
	})
	wailsApp.Event.OnApplicationEvent(events.Android.ActivityPaused, func(*application.ApplicationEvent) {
		platformForeground.Store(false)
	})
	wailsApp.Event.OnApplicationEvent(events.Android.ActivityStopped, func(*application.ApplicationEvent) {
		platformForeground.Store(false)
	})
}

// Android does not have the desktop tray, autostart, global hotkey or update
// check shell; these hooks return safe unavailable values.
func platformDesktopSetup(*application.App, *application.WebviewWindow, *app.Runtime) {}

// platformOpenURL opens an http(s) URL in the Android system browser through
// the hardened Wails bridge (ExternalLinks validates scheme/host).
func platformOpenURL(rawURL string) error {
	if !strings.HasPrefix(rawURL, "https://") && !strings.HasPrefix(rawURL, "http://") {
		return errors.New("only http and https links can be opened")
	}
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return errors.New("the sign-in link is invalid")
	}
	application.Android.OpenURL(rawURL)
	return nil
}

// Android has no desktop notifications service; it uses the native
// application.Android.Notify bridge in platformNotifyReminder below.
func platformExtraServices() []application.Service { return nil }

func platformDesktopSupported() bool { return false }

func platformTrayEnabled() bool { return false }

func platformGlobalHotkey() string { return "" }

func platformAutostartState() (bool, bool, error) { return false, false, nil }

func platformSetAutostart(bool) error {
	return errors.New("autostart is not available on Android")
}

// platformRefreshSyncBackground reads the shared Cloud Sync status and keeps
// the Android foreground service in sync with the enabled/auto-sync state.
// The scheduler and its settings are shared with desktop; only process
// lifetime differs on Android.
func platformRefreshSyncBackground(rt *app.Runtime) {
	if rt == nil || rt.BackupSync == nil {
		return
	}
	st, err := rt.BackupSync.Status()
	if err != nil {
		return
	}
	platformSetSyncBackground(st.Enabled && st.AutoSync && st.Configured)
}

// platformResumeSyncBackground re-applies the desired service state on resume.
// The cached flag can be stale if Android stopped the service (for example on
// the Android 15 dataSync timeout), so clear it before syncing state.
func platformResumeSyncBackground(rt *app.Runtime) {
	platformMu.Lock()
	platformFgActive = false
	platformMu.Unlock()
	platformRefreshSyncBackground(rt)
}

func platformSetSyncBackground(active bool) {
	platformMu.Lock()
	defer platformMu.Unlock()
	if active == platformFgActive {
		return
	}
	if active {
		payload, _ := json.Marshal(map[string]string{
			"title": "Persona Cloud Sync",
			"text":  "Automatic sync is on",
		})
		application.Android.StartForegroundService(string(payload))
		platformFgActive = true
		return
	}
	application.Android.StopForegroundService()
	platformFgActive = false
}

func platformNotifyReminder(ev ReminderEvent) {
	if platformForeground.Load() {
		return
	}
	title := strings.TrimSpace(ev.Title)
	if title == "" {
		title = "Persona reminder"
	}
	body := strings.TrimSpace(ev.Message)
	if body == "" {
		parts := []string{}
		due := strings.TrimSpace(ev.DueDate)
		if t := strings.TrimSpace(ev.DueTime); t != "" {
			if due != "" {
				due += " "
			}
			due += t
		}
		if due != "" {
			parts = append(parts, due)
		}
		if ev.Module != "" {
			parts = append(parts, ev.Module)
		}
		body = strings.Join(parts, " · ")
	}
	if body == "" {
		body = "You have a reminder in Persona."
	}
	payload, _ := json.Marshal(map[string]string{"title": title, "body": body})
	application.Android.Notify(string(payload))
}
