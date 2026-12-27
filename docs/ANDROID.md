# Android Platform & Cross-Platform Architecture

Persona supports Windows, Linux, and Android from one codebase. Android is not a fork:
it runs the same Go modules, SQLite database schema, Wails service adapters, Cloud Sync engine,
and Svelte UI. Only platform plumbing and build assets live in separate platform folders.

---

## 1. Repository analysis and design decisions

Before Android work, Persona was a single Wails v3 desktop app:

- `main.go` + `appservice_*.go` + `events.go` are the Wails shell and service adapters.
- `internal/**` contains all business logic (modules, store, AI, MCP, backup, backupsync, server).
- `frontend/**` is one responsive-capable Svelte 5 app, but the shell previously assumed a
  248 px permanent sidebar and desktop-width content padding.
- `build/windows` and `build/linux` already follow a folder-per-platform convention.
- `internal/app/paths.go` only knew desktop OS conventions.
- `internal/secrets` used `go-keyring` with a local fallback file.
- Backup folder picking used a native folder dialog and failed on Android.

Android decisions:

1. **Wails v3 native Android host** — same `main.go`; Go is compiled as `libwails.so`
   (`GOOS=android`, `CGO_ENABLED=1`, `-buildmode=c-shared`) with the NDK and loaded by the
   Java host in `build/android`. WebView assets are served in-process by `WebViewAssetLoader`.
   Root `main_android.go` (`//go:build android`) registers `main` with Wails via
   `application.RegisterAndroidMain(main)`, so no generated build overlay is required.
2. **Keep modules and sync untouched** — no Android-specific copies of module/backup/sync code.
   Android uses the same encrypted Supabase/Firebase Cloud Sync, same Sync Key, same
   provider credentials, and same auto-sync settings.
3. **Platform folders** — `build/windows`, `build/linux`, and `build/android` hold platform
   build/host assets. Go OS differences live next to the code as `*_android.go` / desktop files.
4. **App sandbox storage** — Android data lives under `getFilesDir()/Persona` (database,
   attachments, logs, exports, backups). Explicit `PERSONA_DATA_DIR` still overrides it.
5. **Keystore-backed secrets** — API keys, MCP token, provider credentials, and the Sync Key
   use `application.Mobile.Secure*` (Android Keystore/EncryptedSharedPreferences) with the
   existing `secrets.fallback` file only when secure storage is unavailable.
6. **Backup behavior on Android** — SAF exposes document URIs rather than filesystem paths.
   `PickFolder` therefore selects an app-managed `backups/` folder for zip backups, while
   "Restore from file..." still uses the Wails SAF file picker. Desktop keeps its native folder picker.
7. **Auto-sync lifecycle** — the existing scheduler still runs while Persona is open. On Android,
   when Cloud Sync is enabled with auto-sync on and fully configured, a low-priority foreground
   service (`WailsForegroundService`, type `dataSync`) keeps the process alive in the background.
   Turning sync/auto-sync off or clearing the Sync Key stops the service.
8. **Mobile UI** — the shared Svelte UI adapts at narrow widths: slide-over navigation drawer,
   bottom navigation, compact top bar, responsive paddings, wrapping actions/forms, single-pane
   Notes navigation, stacked detail headers, a mobile whiteboard editor with a compact header and
   overlay inspector, and scrollable full-width dialogs. Desktop layouts are unchanged at
   `>= 900px`.
9. **Android system back** — `MainActivity` routes hardware/gesture back through a shared
   cancelable `persona:back` event handled by `frontend/src/lib/back.svelte.ts`. Open modals,
   drawers, mobile Notes panes, whiteboard tools/inspector and detail views close first; at the
   root the host falls back to WebView history and then exits. No Android-only UI fork is needed.
10. **Android security hardening** — no local HTTP/MCP listener (platform hook disables the
    shared server and reports MCP unavailable), no `addJavascriptInterface` bridge (origin-scoped
    `WebViewCompat.addWebMessageListener` + document-start shim), strict main-frame navigation
    allowlist, validated external links in the system browser, shared CSP and sandboxed iframes,
    minimal manifest permissions, bounded file-picker cache copies, and sanitized logging.

---

## 2. Folder structure

```
Persona/
├─ main.go                     # shared Wails entrypoint (desktop + Android)
├─ main_android.go             # Android c-shared entrypoint registration (build tag android)
├─ platform_android.go         # Android lifecycle/foreground-service hooks (build tag android)
├─ platform_desktop.go         # no-op desktop hooks (build tag !android)
├─ appservice_*.go             # shared Wails service adapters
├─ internal/
│  ├─ app/
│  │  ├─ paths.go              # shared path resolution
│  │  ├─ paths_android.go      # Android sandbox default data dir
│  │  └─ paths_desktop.go      # Windows/Linux/macOS default data dirs
│  ├─ secrets/
│  │  ├─ secrets.go            # shared store API + fallback file
│  │  ├─ platform_android.go   # Android secure storage
│  │  └─ platform_keyring.go   # desktop OS keychain
│  ├─ backupsync/              # SHARED Cloud Sync engine (unchanged)
│  ├─ backup/                  # SHARED zip backup engine
│  └─ ...                      # all other shared modules
├─ frontend/src/               # SHARED Svelte 5 UI (responsive)
├─ build/
│  ├─ Taskfile.yml             # shared frontend/bindings tasks
│  ├─ windows/                 # Windows build + NSIS assets
│  ├─ linux/                   # Linux build + deb/AppImage assets
│  └─ android/
│     ├─ Taskfile.yml          # Android build/package/run tasks
│     ├─ app/                  # Gradle module: AndroidManifest, Java Wails host, icons
│     ├─ scripts/androidtool/  # cross-platform Android compile/assemble helper
│     └─ settings.gradle etc.
├─ docs/ANDROID.md             # this document (architecture, parity, build, release)
└─ AGENTS.md                   # AI agent orientation and parity rules
```

---

## 3. Cross-platform feature parity matrix

| Feature area | Shared source of truth | Windows | Linux | Android | Android platform code |
|---|---|---|---|---|---|
| Modules/DB/migrations | `internal/modules/**`, `internal/store/**` | yes | yes | yes | same CGO SQLite + `sqlite_fts5` via NDK |
| Quick Capture | `internal/capture/**`, `frontend/src/lib/components/QuickCapture.svelte` | yes | yes | yes | same parser/service/UI; ⚡ mobile top-bar button (no hardware shortcut dependency); Android share sheet prefill writes `pending_share.json` and `AppService.ConsumeSharedContent` delivers it to Quick Capture |
| Android share & home-screen widgets | `internal/app/widget.go`, `appservice.go`, `build/android/.../Persona*Widget*`, `PersonaNative`, `AndroidManifest.xml`, `frontend/src/App.svelte`, `QuickCapture.svelte` | n/a (desktop app shell) | n/a | yes | `ACTION_SEND`/`ACTION_SEND_MULTIPLE` text/plain + cold/locked queue; Today/Habits/Quick widgets with RemoteViews, adaptive rows, light/dark palette; headless JNI exports (`PersonaNative.widgetSnapshot/widgetAction`) reuse shared Go services/database; one-tap complete/toggle actions + app-pause/periodic refresh |
| Journal | `internal/modules/journal/**`, `frontend/src/lib/screens/Journal.svelte` | yes | yes | yes | same module/service/UI; responsive editor + calendar + entry grid; Today card; audio memos via shared attachments (`attachments/journal/`), inline player and recorder |
| Voice Quick Capture & audio memos | `internal/ai/transcribe.go`, `internal/modules/journal/attachments.go`, `frontend/src/lib/voice.ts`, `VoiceRecorder.svelte`, `AudioMemoPlayer.svelte`, `QuickCapture.svelte`, `Journal.svelte`, `Notes.svelte`, `Ai.svelte` | yes (MediaRecorder/upload → configured OpenAI-compatible `/audio/transcriptions`) | yes (same) | yes | Android Quick Capture uses native system `SpeechRecognizer` via origin-scoped WebMessage `personaVoice` bridge + `android:VoiceResult` event and runtime `RECORD_AUDIO` (no transcription provider needed); WebView microphone grant is limited to app-origin `RESOURCE_AUDIO_CAPTURE` for audio memos; desktop/web transcription uses configured provider/model |
| Focus / Pomodoro sessions | `internal/modules/focus/**`, `internal/app/focus_adapters.go`, `appservice_focus.go`, `Focus.svelte`, `FocusTimerCard.svelte`, `Today.svelte`, `Planner*.svelte`, `Analysis.svelte` | yes | yes | yes | same module/ticker/UI while process is alive; completion auto-logs Business time + optional habit check-in + planner block done; reminders use shared `emitReminder` → desktop/Android notifications; Cloud Sync only terminal sessions |
| Project timeline, Gantt & task dependencies | `internal/modules/todos/{dependencies,timeline}.go`, `appservice_todos.go`, `ProjectTimeline.svelte`, `TaskModal.svelte`, `ProjectDetail.svelte`, `DependencyWarningsCard.svelte`, `Today.svelte` | yes | yes | yes | same tasks `start_date`/`task_dependencies` schema, cycle/cross-project validation, critical path/warnings, project Timeline tab with horizontal scrolling Gantt and Today blocked-task card; AI/MCP tools shared |
| Goals | `internal/modules/goals/**`, `frontend/src/lib/screens/Goals.svelte` | yes | yes | yes | same module/service/UI; responsive cards, filters, goal form modal and milestone detail modal |
| Note graph | `internal/modules/notes/graph.go`, `frontend/src/lib/components/NoteGraphModal.svelte` | yes | yes | yes | same graph service + responsive SVG modal with touch/keyboard node selection |
| Bookmarks & link library | `internal/modules/bookmarks/**`, `appservice_bookmarks.go`, `frontend/src/lib/screens/Bookmarks.svelte`, `BookmarkModal.svelte`, `BookmarkCollectionModal.svelte` | yes | yes | yes | same module/service/UI and metadata/link fetch (shared Go HTTP + SSRF guard); metadata/link checks use configured network like AI providers, mobile single-pane library/list/detail with back controls; nested collection tree/drag-to-nest/parent picker/include-subcollections filter shared; collections/highlights/FTS/import/export/Cloud Sync/Clear shared |
| Library (watch & read history) | `internal/modules/media/**`, `appservice_media.go`, `frontend/src/lib/screens/Library.svelte`, `LibraryDetailPanel.svelte`, `LibraryEntryModal.svelte`, `LibrarySearchModal.svelte` | yes | yes | yes | same module/service/UI and online search/metadata refresh (shared Go HTTP providers: Google Books, iTunes, TVmaze, Jikan); mobile cover grid + modal detail and full-width desktop grid + sticky detail panel; progress/history/notes/tags/search/Cloud Sync/Clear shared |
| AI memory + Notes RAG | `internal/ai/memory.go`, `internal/app/app.go` note adapter, `Ai.svelte` | yes | yes | yes | shared service/tools/UI; embeddings call configured OpenAI-compatible endpoint (no platform code) |
| Desktop shell | `platform_desktop.go`, `platform_android.go`, `internal/app/update.go` | yes | yes | no (hidden; top-bar Quick Capture) | Wails v3 SystemTray/GlobalShortcut/Autostart on desktop; Android stubs return unsupported |
| App lock PIN | `internal/app/lock.go`, `internal/secrets/**`, `frontend/src/lib/components/LockScreen.svelte` | yes | yes | yes | same PBKDF2 hash + Secrets (`Secure*` on Android) + lock screen with mobile keypad and idle auto-lock |
| Universal search | `internal/search/**`, `internal/app/search.go`, `appservice.go`, `CommandPalette.svelte` | yes | yes | yes | same ranked FTS5 index with LIKE fallback, lazy schema/triggers/backfill and restore rebuild (`Store.Epoch`/schema check); command palette filters, highlighted snippets and recent history work with touch/keyboard on mobile; `search_all` tool shared |
| Business budgets, recurring bills & subscriptions | `internal/modules/business/{budgets,recurring_money,bills}.go`, `appservice_business.go`, `Business*Panel*.svelte`, `Analysis.svelte` | yes | yes | yes | same module/service/UI; rollover/threshold/alert markers and subscription price history included in backups/Cloud Sync/Clear; budget alerts and bill reminders use shared `emitReminder` → desktop native notifications / Android background notifications; Analysis spend forecast shared |
| AI automations | `internal/ai/{automations,automation_run}.go`, `appservice_ai.go`, `Automations.svelte`, `AutomationTodayBanner.svelte`, root `automation_hooks.go` | yes | yes | yes | same scheduler/tool-policy/run engine/UI while the app process is open; delivery uses shared reminders/notifications and journal draft hook; `automations_*` tools shared |
| AI/MCP/analysis | `internal/ai`, `internal/mcp`, `internal/analysis` | yes | yes | yes | same |
| Analysis deep insights + weekly review wizard | `internal/analysis/**`, `frontend/src/lib/screens/Analysis.svelte`, `frontend/src/lib/components/WeeklyReviewWizard.svelte` | yes | yes | yes | same shared engine/UI; `weekly_reviews` migration and analytics indexes run on Android too; AI draft uses the same provider config |
| Local HTTP/MCP server | `internal/server`, `internal/mcp`, `main.go` | yes | yes | no (disabled; UI reports unavailable) | `internal/app/local_server_android.go` disables shared server; `/mcp` hidden; MCP status `Available=false`, URL/token hidden |
| Cloud Sync (Supabase/Firebase) | `internal/backupsync/**`, `appservice_sync.go` | yes | yes | yes | same API/UX; `platform_android.go` foreground service keeps auto-sync alive |
| Local backup/restore | `internal/backup/**`, `appservice_backup.go` | folder picker | folder picker | app sandbox `backups/`; SAF restore | `appservice_backup.go` platform branch + shared temp dir under `<dataDir>`; shared archive limits |
| WebView security | `frontend/index.html`, shared iframe embeds | CSP + sandboxed embeds | CSP + sandboxed embeds | origin-scoped WebMessage bridge, navigation allowlist, CSP + sandboxed embeds | `MainActivity`, `ExternalLinks`, `WailsBridge` |
| Secure secrets | `internal/secrets` | OS keychain | Secret Service | Android Keystore-backed storage | `internal/secrets/platform_android.go` |
| Data directory | `internal/app/paths.go` | `%APPDATA%\Persona` | XDG data dir | `filesDir/Persona` | `internal/app/paths_android.go` |
| AI provider/API keys | shared settings/secrets | yes | yes | yes | secure storage |
| Personal Money workspace (incl. recurring rules) | `internal/modules/money/**`, `appservice_money.go`, `internal/app/money_tools.go`, `frontend/src/lib/screens/Money.svelte`, `frontend/src/lib/components/money/*`, `Today.svelte` | yes | yes | yes | same shared module/service/UI; 30 s money scheduler auto-posts subscriptions + recurring income/expense rules, fires cancel/renewal, recurring-due and auto-show budget reminders through `emitReminder` → desktop native notifications / Android background notifications, syncs auto rates; 11 `finance_*` tables included in backups/Cloud Sync/Clear; exports use shared `<dataDir>/exports/`; search + AI/MCP tools shared |
| Mobile editing & soft keyboard | `frontend/src/lib/keyboard.ts`, `frontend/src/app.css`, `Modal.svelte`, `MarkdownEditor.svelte`, `ArticleEditor.svelte`, `Notes.svelte`, `Ai.svelte`, `QuickCapture.svelte`, `index.html` | desktop resizable viewport | desktop resizable viewport | yes | same shared visualViewport coordinator: handles both overlaid and natively resized Android keyboards, pins app shell/modals/drawers/quick capture/command palette to `--app-height`, hides bottom nav while typing, compacts Notes/AI chrome and uses fixed header/footer + scrollable modal body; single-row scrollable markdown toolbars and compact Notes footer row; landscape/portrait/orientation safe |
| Notes/Skills/Business attachments | shared modules | yes | yes | yes | same sandbox attachments; synced attachments on demand |
| Note templates | `internal/modules/notes/templates.go`, `frontend/src/lib/components/NoteTemplatesModal.svelte` | yes | yes | yes | same templates/UI; custom templates sync via `note_templates` spec (built-ins ship locally via migration) |
| Obsidian vault sync | `internal/modules/notes/obsidian.go`, `frontend/src/lib/components/ObsidianVaultsModal.svelte` | yes | yes | import-only | desktop uses native folder picker + local filesystem two-way sync (manual + 5-minute background loop for enabled vaults); Android hides folder path sync and documents **Import folder** one-way `.md` copy with frontmatter tags |
| Note graph enhancements | `internal/modules/notes/graph.go`, `frontend/src/lib/components/NoteGraphModal.svelte` | yes | yes | yes | same graph/UI: unresolved ghosts, entity links, filters, drag/zoom, neighbor lists, spatial-hash layout |
| Svelte UI/screens | `frontend/src/**` | desktop layout | desktop layout | responsive mobile layout | shared media queries + mobile nav |
| System back navigation | `frontend/src/lib/back.svelte.ts` | n/a (Escape/UI close) | n/a (Escape/UI close) | closes overlays, editors and detail views before exiting | `MainActivity` `OnBackPressedCallback` dispatches `persona:back` |
| Reminders & nudge notifications | shared hooks + `persona:changed`/events; `journal/reminders.go`, `analysis/weekly_nudge.go`, `modules/business/bills.go`, `modules/money/*` (subscription cancel/renewal + auto-show budgets), `ai/automation_run.go`, `modules/focus/*` | in-app toast + native system notification | in-app toast + native system notification | in-app toast; local notification when backgrounded | `platform_desktop.go` (Wails notifications service), `platform_android.go` (`application.Android.Notify`); bill/subscription, money reminders, automation and focus completion/break reminders use the same `reminder:fired` path |
| Google Calendar & CalDAV two-way sync | `internal/modules/schedule/{accounts,sync,google,caldav}.go`, `appservice_schedule.go`, `CalendarManagerModal.svelte` | yes (OAuth loopback browser via Wails; OS keychain) | yes (OAuth loopback browser via Wails; Secret Service) | yes (same engine/UI; browser via hardened `ExternalLinks`; Android Keystore storage; loopback listener on 127.0.0.1:53682) | `platform_desktop.go` / `platform_android.go` `platformOpenURL`; shared `internal/secrets`; device-local account/mapping tables excluded from Cloud Sync |
| Daily Planner | `internal/modules/planner/**`, `appservice_planner.go`, `Planner.svelte`, `PlannerBlockModal.svelte` | yes | yes | yes | same module/service/UI with touch-friendly timeline, time inputs in the block modal and bottom-sheet layout |

### Adding a feature safely

1. Implement in shared Go/Svelte code first.
2. If it touches OS-specific behavior, add/extend the platform implementations and update the table above.
3. Keep service method names/payloads identical on every platform so bindings and sync remain stable.
4. Test desktop (`windows:build` or `linux:build`), Android (`android:package`), Go tests, and `npm run check`.

---

## 4. Android implementation plan (completed milestones)

- [x] Repository analysis and cross-platform architecture/folder plan (this document, `AGENTS.md`).
- [x] Toolchain: JDK 21, Android SDK platform-tools/build-tools 35/platform 35, NDK 26.3, emulator + API 35 image.
- [x] Wails Android host project added in `build/android` with Persona id/name/version/icons/manifest.
- [x] Cross-platform Android build helper + Taskfile tasks (Windows/Linux/macOS).
- [x] Android paths (`filesDir/Persona`) and Keystore-backed secrets with shared fallback.
- [x] Backup folder behavior on Android + platform indicator in app status.
- [x] Auto-sync foreground-service integration on Android (`SyncService` updates on config changes).
- [x] Reminder local notification hook on Android.
- [x] Responsive mobile Svelte shell (drawer, bottom navigation, compact top bar, fluid content/dialogs).
- [x] Shared `sqlite_fts5` tag enabled for Android builds (same search behavior as desktop releases).
- [x] Build, verify, and produce release APK (`bin/persona.apk`) + checksums.
- [x] Update architecture, release, README, progress docs and tests.

---

## 5. Android build and packaging

### Prerequisites

- Go 1.26+ (toolchain in `go.mod`), Node 22+, npm, Wails v3 CLI (`wails3`).
- JDK 21 (`JAVA_HOME`).
- Android SDK (`ANDROID_HOME` or `ANDROID_SDK_ROOT`):
  - `platform-tools`
  - `platforms;android-35`
  - `build-tools;35.0.0`
  - `ndk;26.3.11579264` (or set `ANDROID_NDK_HOME`; any NDK r26+ works)
  - optional: `emulator`, `system-images;android-35;google_apis;x86_64` (emulator) or `arm64-v8a` (Apple Silicon).
- `build/android/scripts/androidtool` (run via `wails3 task android:install:deps` or
  `go run ./build/android/scripts/androidtool check-deps`) verifies the same requirements.

Environment variables used by the build:

| Variable | Purpose |
|---|---|
| `ANDROID_HOME` / `ANDROID_SDK_ROOT` | SDK location |
| `ANDROID_NDK_HOME` | Explicit NDK location (otherwise newest under `$ANDROID_HOME/ndk`) |
| `JAVA_HOME` | JDK 21 for Gradle |
| `ANDROID_KEYSTORE_FILE`, `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS`, `ANDROID_KEY_PASSWORD` | Optional release signing override. Otherwise Gradle auto-loads `~/.persona/android/persona-release.properties` + its keystore if present (stable Persona release key used for published APKs), and falls back to the debug keystore only when neither exists |
| `PERSONA_DATA_DIR` | Optional runtime data directory override (works on every platform) |

### Build commands

Run from the repository root. Android tasks work on Windows, Linux, and macOS because the
NDK compile and Gradle wrapper invocation are handled by `build/android/scripts/androidtool`.

```bash
# Check Android development dependencies (Go, JDK, SDK, NDK, adb, emulator)
wails3 task android:install:deps

# Compile the shared Go code into libwails.so (plus frontend build) without assembling an APK
wails3 task android:build

wails3 task android:package          # release APK arm64 -> bin/persona.apk
wails3 task android:package:fat      # release APK arm64 + x86_64 -> bin/persona.apk
wails3 task android:bundle           # release AAB arm64 -> bin/persona.aab
wails3 task android:bundle:fat       # release AAB arm64 + x86_64
wails3 task android:run              # debug build + install + launch in emulator
wails3 task android:run:device       # debug build for arm64 + install on connected device
wails3 task android:deploy-device    # release APK on connected physical device
wails3 task android:deploy-emulator  # release APK on Android emulator
wails3 task android:compile:go:shared ARCH=arm64 PRODUCTION=true
wails3 task android:assemble:apk:release
```

For the common production release, use one of:

```bash
wails3 task android:package          # arm64 real devices -> bin/persona.apk
wails3 task android:package:fat      # arm64 + x86_64 (devices + emulator) -> bin/persona.apk
```

Artifacts in `bin/` are gitignored and must not be committed, except the ready-to-use release
distributables published for direct download (`bin/persona.apk`, `bin/persona.exe`, and
`bin/persona.deb`). Release signing priority in `build/android/app/build.gradle`:
1. `ANDROID_KEYSTORE_FILE`, `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS`,
   `ANDROID_KEY_PASSWORD` environment variables (absolute path).
2. `~/.persona/android/persona-release.properties` (`storeFile`, `storePassword`, `keyAlias`,
   `keyPassword`), loaded automatically when present. The keystore lives next to it outside the
   repository and signs published local builds with the stable Persona release certificate
   (SHA-256 `a366eb00318f9c77d5fe361ec32fdfb239e1adddcf413af3d2e4f606689d8319`).
3. Android debug keystore fallback for local development only.

Do not commit `.jks`, `.keystore` or signing properties files. Android only accepts an in-place
update when the package (`com.persona.app`), signing certificate and higher `versionCode` match;
keep the stable keystore backed up. If a phone has an older Persona signed by a different
certificate, back up its data, uninstall it once, then install the new APK. Configure a real
upload key before Play Store distribution (an AAB is required by Play).

### How the Android build works

1. The frontend builds to `frontend/dist` (embedded by `main.go`). For release builds the
   production frontend build is used; debug builds use the dev frontend build.
2. `build/android/scripts/androidtool compile` locates the NDK, selects the host toolchain,
   sets `GOOS=android`, `GOARCH`, `CGO_ENABLED=1`, `CC/CXX` to the NDK API-21 clang wrapper,
   and runs `go build -buildmode=c-shared` for the root package (which includes
   `main_android.go` under the `android` tag) with `-tags debug,android,sqlite_fts5` or
   `-tags production,android,sqlite_fts5`. The output is
   `build/android/app/src/main/jniLibs/<abi>/libwails.so`. No generated overlay files are
   created or tracked.
3. Gradle (`gradlew assembleRelease` / `assembleDebug`, or `bundleRelease` for AAB) packages
   the Java host, manifest, resources, and only the ABIs present in `jniLibs`. `androidtool
   assemble` copies the result to `bin/persona.apk` (or `.aab`).
4. `androidtool` also provides cross-platform emulator/device helpers (`run-apk` installs with
   `adb install -r` so app data survives redeploys, `ensure-emulator`, `adb`, `logs`, `studio`,
   `clean`, `check-deps`).

### Branding/version locations (Android)

- `build/android/app/build.gradle`: `versionCode`, `versionName`, `applicationId "com.persona.app"`.
- `build/android/app/src/main/res/values/strings.xml`: `app_name = Persona`.
- `build/android/app/src/main/res/mipmap-*/ic_launcher*.png` generated from `build/appicon.png`.
- `build/android/Taskfile.yml`: `APP_ID` default `com.persona.app`.
- Keep Android version aligned with `internal/app/app.go`, `build/config.yml`, Windows, Linux.

Package identity note: the Java package/namespace stays `com.wails.app` because Wails' JNI
symbols are tied to `Java_com_wails_app_*`; only the Android application ID is `com.persona.app`.
The launcher component is therefore `com.persona.app/com.wails.app.MainActivity` (already used by tasks).

---

## 6. Android runtime specifics

### Data and secrets

- Data root: `application.Mobile.StoragePath()` (Android `getFilesDir()`) + `/Persona`.
  Contains `persona.db` (WAL), `attachments/`, `logs/`, `exports/`, `backups/`.
- Secrets: `application.Mobile.SecureSet/SecureGet/SecureDelete` (Keystore-backed
  `EncryptedSharedPreferences`). If unavailable (e.g. API < 23 or init failure), the store
  falls back to `secrets.fallback` with `0600` permissions. The same fallback is used on desktop
  when the OS keychain is unavailable.
- Cloud Sync Sync Key and provider credentials are stored through this same `secrets.Store`,
  so Android syncs with the exact same E2E encryption and configuration as desktop.

### Cloud Sync and auto-sync

- `internal/backupsync` and `SyncService` are unchanged. All manual actions (provider setup,
  Sync Key generate/use/clear, test connection, sync now, download pending attachments) work
  identically on Android.
- Auto-sync runs every 60 seconds while the app process is alive, gated by the same settings.
- When auto-sync is active and fully configured, Android starts `WailsForegroundService`
  (ongoing notification: "Persona Cloud Sync — Automatic sync is on") so the process is less
  likely to be killed in the background. Disabling sync/auto-sync or clearing the key stops it;
  generating or setting a Sync Key and saving provider settings refresh the service state.
  Android 13+ may ask for notification permission when the service starts; denying it does not
  disable sync while the app is open. Android 15's six-hour `dataSync` timeout stops the service
  cleanly, and resuming the app restarts it when sync is still configured and enabled.

### Backups and restore

- On Android, "Choose folder..." in Backup & Data selects the app sandbox folder
  `<dataDir>/backups` (there is no native directory picker with a filesystem path via SAF).
- Manual/scheduled backups, retention, validation, restore with safety backup, and Markdown
  exports all run the same Go code and work on Android. Temporary backup/restore staging files
  are created under `<dataDir>/persona-backup-*` / `<dataDir>/persona-restore-*` instead of
  the process temp directory, because Android does not make `/data/local/tmp` writable to apps.
- "Restore from file..." uses the Wails Android open-file dialog (SAF), which copies the chosen
  zip into app cache (bounded size/count, stale files cleaned) and returns a real path to the
  existing restore code.
- Shared restore validation rejects zip bombs and unsafe archives: at most 10,000 entries,
  2 GB per extracted entry, 8 GB total, and a compression ratio over 200 for entries above
  8 MB; symlinks and non-regular entries are refused, extraction is size-bounded, and the
  database checksum is re-checked after extraction.
- Desktop retains the native folder picker unchanged.

### Reminders and events

- In-app reminder events (`reminder:fired`) and all `persona:changed` / sync events work
  through Wails events as on desktop.
- On Android, `platform_android.go` posts local notifications for fired reminders (habits, journal,
  weekly review nudges, tasks/events, recurring bills/subscriptions, AI automation deliveries and
  focus completion/break reminders) while the app is backgrounded (permission requested by Wails
  on Android 13+ when needed); foregrounded reminders show the shared in-app toast and
  notifications, and weekly review nudges also show the shell banner. Shared reminder scanners
  (habits, journal, analysis, business bill reminders, focus session ticker) and the AI automation
  scheduler run identically on Android while the process is alive; desktop uses the Wails
  notifications service instead. Checks cover the same test suite on both targets.
- The shared local HTTP/MCP server is disabled on Android (`LocalServerSupported() == false`):
  `server.Options.Disabled` refuses to bind `127.0.0.1:11436`, `/mcp` is not mounted, and MCP
  `ServerStatus.Available` is false so the UI hides URL/token and explains that local clients
  cannot connect. Desktop behavior is unchanged.

### WebView security and bridge

- `MainActivity` serves the bundled frontend over `https://wails.localhost` via
  `WebViewAssetLoader`. Main-frame navigation is allowed only for that app origin; other
  `http`/`https` links are validated and opened in the system browser (`ExternalLinks`), and
  all other schemes are blocked.
- Wails calls use a document-start shim plus `WebViewCompat.addWebMessageListener`, scoped to
  the app origin and main frame; there is no `addJavascriptInterface` JavaScript bridge.
  Messages are length-capped, malformed/foreign-origin messages are dropped, and if the needed
  WebKit features are unavailable the bridge stays unavailable rather than falling back.
- `frontend/index.html` defines a restrictive Content Security Policy (self scripts, no remote
  scripts, `object-src 'none'`, `base-uri 'self'`, `form-action 'self'`). Markdown video
  iframes and PDF previews are sandboxed with no-referrer policies; whiteboard embeds only
  accept public `https://` URLs and drop `allow-same-origin`, blocking loopback/private hosts.
- Android permissions are limited to `INTERNET`, `ACCESS_NETWORK_STATE`, `VIBRATE`,
  `POST_NOTIFICATIONS`, `RECORD_AUDIO` (for native voice capture and audio memos, requested at
  runtime), and the foreground-service permissions used by Cloud Sync; the manifest also adds
  an Android 11+ `<queries>` entry for `android.speech.RecognitionService`. Camera, location,
  biometric, file-provider and unused queries/bridge code were removed; logs avoid
  tokens/URLs/payloads/transcripts, and notification/service text is sanitized and length-bounded.
- Native voice capture uses the origin-scoped WebMessage bridge: the document-start shim injects
  `window.personaVoice.start()/cancel()`, which posts a size-capped `personaVoice` action
  (`start`/`cancel` only) to `MainActivity`; `SpeechRecognizer` runs on the main thread, requests
  `RECORD_AUDIO` if needed, maps errors to user-readable messages, cancels/destroys on
  pause/destroy, caps transcript/error lengths, never logs transcripts, and emits
  `android:VoiceResult` JSON (`result`/`partial`/`error`/`end`) through `bridge.emitEvent`.
  `WebChromeClient.onPermissionRequest` grants only `RESOURCE_AUDIO_CAPTURE` for the app origin
  `https://wails.localhost` (denying foreign origins, camera and every other resource); pending
  requests are denied on destroy/exception. Native speech works without an AI transcription
  provider; desktop/web recordings and uploads require the configured transcription provider/model.

### Lifecycle

- Wails calls `main()` on a Go goroutine when `MainActivity` initializes; `application.New`
  creates one fullscreen WebView window.
- On shutdown `OnShutdown` closes the runtime (stops schedulers/modules, shuts down server, closes DB).
- `platform_android.go` wires Wails lifecycle events (`Common.ApplicationStarted`,
  `Android.ActivityResumed/Paused/Stopped`) to foreground tracking and the auto-sync foreground
  service, without duplicating shared app logic.

---

## 7. Mobile frontend layout

The shared Svelte UI uses `frontend/src/app.css` and `App.svelte` responsive breakpoints:

- `< 900px`: sidebar becomes an off-canvas drawer opened by the header menu button; a bottom
  navigation bar exposes Today, Planner, Todos, Schedule and a "More" drawer button. The header
  shows a compact search trigger, Ask AI button, and hides desktop-only status text. Content
  padding shrinks; page headers wrap actions; modals/drawers fit within the viewport and scroll.
- Shared mobile breakpoint module `frontend/src/lib/viewport.svelte.ts` exposes reactive
  `isMobileViewport()` (`matchMedia("(max-width: 899px)")`) for layout-specific behavior.
- Notes uses single-pane library/list/editor navigation on mobile with back controls and the
  same desktop 3-column layout at `>= 900px`.
- Whiteboard editor uses `h-dvh`, a compact header that wraps into two rows below 640 px so the
  board title stays readable and all actions remain reachable, hides the minimap on mobile,
  opens the inspector as a right overlay with a dimmed backdrop, constrains tool panels to the
  viewport, and keeps tool panels mutually exclusive with the inspector.
- Project/habit/skill detail headers stack vertically below 900px and return to side-by-side at
  desktop widths; `PageHeader` action rows wrap within the viewport.
- Pixel-perfect mobile pass: shared interactive controls meet the 32 px touch-target standard;
  hover-only row actions stay visible on touch devices; long toasts wrap within the viewport and
  keep Dismiss on-screen; project tag suggestions, Notes library notebook rows and actions,
  habit mood chips, whiteboard picker tabs/background controls/flow controls, and modal inputs
  have adequate hit areas and explicit labels; inline add-card and detail inputs are usable on
  narrow phones. Scaled whiteboard canvas content follows the canvas zoom, while canvas chrome
  and inspector controls remain full-size.
- Android hardware/gesture back dispatches `persona:back`; shared handlers close nested modals,
  navigation/drawers, mobile Notes panes, whiteboard label editing/selection/tool/inspector,
  and project/habit/skill detail views before the host exits at the root.
- `>= 900px`: the original 248 px sidebar and desktop top bar/layout are preserved.
- Safe areas (`viewport-fit=cover`, `env(safe-area-inset-*)`) are respected for notches/gesture bars.
- Backup & Data and Cloud Sync panels are verified at phone (390×844) and tablet/desktop widths.

---

## 8. Verification checklist

- `go test ./internal/...`
- `go test -tags sqlite_fts5 ./internal/...`
- `cd frontend && npm run check && npm run build`
- `wails3 task android:package` (release APK) and/or `wails3 task android:package:fat`
- `wails3 task windows:build` (regression check on shared code)
- Android emulator install/launch when virtualization/emulator is available:
  `wails3 task android:run` or `adb install -r bin/persona.apk` + launch
  `com.persona.app/com.wails.app.MainActivity`; check logcat and live UI.
- If emulator hardware acceleration is unavailable, verify the APK with `aapt2 dump badging`,
  `apkanalyzer`, unit tests/builds, and mocked-Wails headless browser QC at mobile viewport.
- Verify Cloud Sync status/setup flow renders and works in mobile layout (mock provider API in QC,
  real sync behavior covered by existing `internal/backupsync` tests).
- Record/review screenshots and inspect `adb logcat`: secure Wails bridge loads data and events, external
  `https://` links open the browser, unsafe schemes are blocked, and MCP shows local server
  unavailable with no `11436` listener.
- Check no secrets or build artifacts are tracked.

### Verified in this environment (Android 15 / API 35 x86_64 emulator)

- Debug APK built through `androidtool`/Gradle, installed and launched on `emulator-5554`.
- Mobile UI: Today card layout, bottom navigation, "More" slide-over drawer, Backup & Data and
  Cloud Sync panels at phone width; edge-to-edge status/navigation bars and IME resizing.
- Native system bars and root backdrop follow Persona's own light/dark app theme (synced through
  `window.personaTheme` + saved native prefs) instead of the phone's dark mode, so the status bar
  area never turns black over the light UI; Android 12+ splash uses the cream paper backdrop and
  the current launcher icon; WebView HTTP cache is cleared once when `versionCode` changes so
  updated builds don't show old cached images (localStorage/app data are preserved).
- App sandbox data directory and backup folder (`files/Persona/backups`); "Backup now" produces
  a valid zip; restoring it creates a safety backup in the same folder and reloads the app.
- Quick-add task persisted across `am force-stop` and relaunch.
- Cloud Sync provider/Sync Key setup stored secrets through Android Keystore-backed storage;
  status changed to ready; auto-sync foreground service started/stopped on toggle; notification
  permission flow handled by Android without crashing.
- Reminder notification and foreground-service hooks compile with the `android` build tag and
  are wired to shared app lifecycle/events.
- Mobile phone-width QC swept Projects, Todos, Schedule, Whiteboards, Habits, Skills, Business,
  AI, Updates, MCP, Analysis, Backup, Settings and Today; Notes single-pane library/list/editor
  navigation and new-note persistence verified; whiteboard library/new-board/create/editor
  overlay/tool-panel/label-edit flow verified; project, habit and skill detail headers wrap
  cleanly; hardware back verified to close drawers, modals, Notes panes, whiteboard editor
  (preserving its Database shape across force-stop/relaunch) and project detail, then exit from
  the root.
- SAF "Restore from file..." verified end-to-end with a backup zip placed in `Download/`:
  DocumentsUI selected the file, the app read the manifest/checksum confirmation, restore made
  a safety backup, replaced data and reloaded the UI without errors.
- Security audit recheck on emulator: secure `WebMessageListener` bridge loaded data and handled
  calls/events without `addJavascriptInterface`; MCP screen displayed "Local MCP server
  unavailable" with no URL/token; navigating to `https://example.com` handed off to the system
  browser while `mailto:` was blocked and the app stayed resumed; logcat contained no payloads
  or tokens.
- Production fat APK rebuilt after the security fixes with the `androidtool` fat release
  sequence (`android:package:fat` equivalent) (`bin/persona.apk`, 18,965,995 bytes, package
  `com.persona.app`, versionName `0.1.0`, ABIs `arm64-v8a` and `x86_64`, permissions limited to
  `INTERNET`, `VIBRATE`, `ACCESS_NETWORK_STATE`, `POST_NOTIFICATIONS`, `FOREGROUND_SERVICE`,
  `FOREGROUND_SERVICE_DATA_SYNC`, signed with the debug keystore until release signing env vars
  are configured). Verified with `aapt2 dump badging` and `apksigner verify --verbose
  --print-certs`, installed on `emulator-5554`, launched, and checked for crashes in logcat.
  SHA-256: `7bd66ed7215115436342c0091a30cfba87238c9b4abef50540b83ed879d22afd`
  (artifact in gitignored `bin/`).
- Final pixel-perfect mobile QC after the shared UI polish: full base-screen sweep at
  412×839 light, 360×800 dark and 320×640 light (all screens; only documented audit false
  positives remain: checkbox inputs inside >=32 px labels, intentional `line-clamp`, scrollable
  SQL `pre`, table scroll), plus dynamic modal/flow checks for Projects (new/tag suggestions,
  add card, columns, boards, cards), Todos, AI (tabs, provider add/edit/delete), MCP, Notes
  (library rows, notebook edit/delete, links panel, link record, export toast, delete confirm),
  Schedule (calendars add/edit, event detail/edit, birthday repeat interval), Whiteboards
  (create, picker tabs, templates, editor header/inspector, linked-record open), Habits
  (new/edit/delete, check-in note, log/edit/delete, mood chips), Skills (detail, edit/delete,
  goals, certificates), Business (client/deal/product/stage/invoice/money/time modals),
  Updates (report expansion), and Backup & Data/Cloud Sync (confirms, provider forms, restore
  confirm). SQLite single-connection deadlocks in Business money/time and Whiteboard directory
  hydration were fixed by reading labels after `rows.Close()`, with regression tests.
- M37 release binaries rebuilt from current source (`versionCode` 13; includes M37 budget rollover/alerts/subscription price history alongside M35+M36 features): fat release APK `bin/persona.apk` 20,808,749 bytes, versionCode 13, package `com.persona.app` versionName `0.1.0`, ABIs `arm64-v8a` + `x86_64`, permissions unchanged from M36 (including `RECORD_AUDIO` + `android.speech.RecognitionService` query), compiled via Gradle `assembleRelease`, verified with `aapt2 dump badging` and `apksigner verify --verbose` (v1/v2, debug keystore fallback), SHA-256 `7E50930386DFFF4FCFB87CBFE62AA08FDD30A486423168505F7F66AA79D9FBAA`; Windows portable `bin/persona.exe` 22,105,600 bytes SHA-256 `4FC296E12B7D6754B2B28C8F95C964DE30272493DE9A8CACA8513F31F3B6D59B` smoke-tested (`/health` 200, 17 modules).
- M36 release binaries rebuilt from current source (`versionCode` 12; includes M35 budgets/AI automations/unified FTS search and M36 voice capture/audio memos, focus sessions and Gantt timeline/dependencies): fat release APK `bin/persona.apk` 20,769,221 bytes, versionCode 12, package `com.persona.app` versionName `0.1.0`, ABIs `arm64-v8a` + `x86_64`, permissions now include `RECORD_AUDIO` plus the Android 11+ `android.speech.RecognitionService` `<queries>` entry (alongside `INTERNET`, `ACCESS_NETWORK_STATE`, `VIBRATE`, `POST_NOTIFICATIONS`, foreground-service permissions and AndroidX `DYNAMIC_RECEIVER_NOT_EXPORTED_PERMISSION`), Java speech/mic bridge compiled via Gradle `assembleRelease`, verified with `aapt2 dump badging` / manifest xmltree and `apksigner verify --verbose --print-certs` (v1/v2, debug keystore fallback), SHA-256 `CFAC1628C45DA67B1B66DFFD6FD120CEBC385BE993EEFF16C8F7C0D24F799992`; Windows portable `bin/persona.exe` 22,045,184 bytes SHA-256 `734445B984C74A9876B41CC3A158722D210088AC07BD9FFDCD9CBB80AC00577D` smoke-tested (`/health` 200, 17 modules including `focus`).
- M34 release binaries rebuilt from current source: fat release APK `bin/persona.apk` 20,168,368 bytes, versionCode 11, package `com.persona.app` versionName `0.1.0`, ABIs `arm64-v8a` + `x86_64`, permissions unchanged, verified with `aapt2 dump badging` and `apksigner verify --verbose` (v1/v2, debug keystore fallback), SHA-256 `1B218D16246727CD0F993F93EFA3045F4CBBB0D9D05688B797321350790A78A1`; Windows portable `bin/persona.exe` 21,087,744 bytes SHA-256 `19208A98089D1D28C856860C1BD87513917FF8E3732ED1E9F2A5AD8389B46E7C` smoke-tested (`/health` 200, 16 modules); Google/CalDAV sync engine compiles on Android with `platformOpenURL` using the hardened `OpenURL` bridge and `internal/secrets` Android Keystore storage.
- M32 release binaries rebuilt from current source: fat release APK `bin/persona.apk` 19,975,766 bytes, versionCode 10, package `com.persona.app` versionName `0.1.0`, ABIs `arm64-v8a` + `x86_64`, six permissions unchanged, verified with `aapt2 dump badging` and `apksigner verify --verbose --print-certs` (v1/v2, debug keystore fallback), SHA-256 `7858BC077242B4895EFD3C92A49022FC117497943DCCAAC25B6D7A2965800AD9`; Windows portable `bin/persona.exe` 20,785,152 bytes SHA-256 `3267160F9D21A19D2348CBB14ECD3F89D79C1FAFD9BF31B1EE7CBF8C6FD10B62` smoke-tested (`/health` 200, 16 modules including `planner`); Journal/weekly review scanners, desktop Wails notifications (`services/notifications` started once in `platform_desktop.go`) and Android background notifications compile on their respective targets and share the same hooks/tests.
- Final post-polish fat release APK rebuilt from committed `main` with `androidtool`
  (`arm64` + `amd64`, production tags): `bin/persona.apk`, 18,970,874 bytes, package
  `com.persona.app` versionName `0.1.0`,
  ABIs `arm64-v8a` and `x86_64`, limited to the six permissions above plus the AndroidX
  `DYNAMIC_RECEIVER_NOT_EXPORTED_PERMISSION`, signed with the debug keystore fallback.
  Verified with `aapt2` and `apksigner verify --verbose --print-certs`, installed and
  launched on `emulator-5554` (`MainActivity` displayed, no crashes).
  SHA-256: `e03082c00acd084bc1e802d1125e74a6d4d07c7cc9a88526895aaf3399ebc742`
  (release distributable committed in `bin/`).

---

## 9. Release notes

For a release build:

1. Bump version in all locations listed in `docs/RELEASE.md`.
2. Ensure `build/android/app/src/main/res/mipmap-*/` icons are current (from `build/appicon.png`).
3. Run checks above.
4. Produce artifacts:
   - Windows: `bin/persona.exe` (portable), NSIS installer.
   - Linux: `bin/persona`, `.deb`, `.AppImage`.
   - Android: `bin/persona.apk` (arm64; or fat APK for emulator+device) and optional `bin/persona.aab`.
5. Publish SHA-256 checksums for every artifact. Do not commit build artifacts; only the
   ready-to-use release distributables explicitly tracked in `bin/` (`persona.apk`,
   `persona.exe`, `persona.deb`) are committed for direct download.
