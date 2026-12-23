# Progress Tracker

Project: **Persona — AI Personal Management Software**
Last updated: 2026-12-23

---

## Current Status

**Phase:** M31 Android Share-to-Persona & home-screen widgets complete — share-sheet text/links into Quick Capture (cold start/locked queue, subject + multiple items, shared banner), Today/Habits/Quick Capture RemoteViews widgets in Persona light/dark palette with adaptive rows, one-tap task complete & habit toggle via headless Go JNI service snapshot/action bridge, app-pause/periodic/install refresh, previews; plus M30 Notes templates/Obsidian sync/graph, M29 Analysis deep insights & performance, M28 Journal upgrade, M27 desktop shell, M26 AI memory/RAG, M25 Analysis, M24 ICS import, M23 recurring invoices, M22 CSV exports, M21 note graph, M20 Goals, M19 exports, M18 search, M17 ICS/presets, M16 App lock, M15 Journal, M14 Quick Capture. See `docs/TODO.md` for remaining external-credential/platform backlog (multi-currency, Google/CalDAV sync).
**Code written:** Yes (app shell, Projects + Kanban boards, Todos, Habits, Notes & Brainstorm, Skills, Schedule, Business, Whiteboards, Daily Planner, AI workspace, MCP server + client, Analysis & Updates, Backup & Data, Cloud Sync, Settings, real Today data, Android native host + responsive mobile UI)
**Latest:** M34 Google Calendar OAuth two-way sync + CalDAV sync complete - shared schedule sync engine (`calendar_accounts`, `calendar_event_map`, mapping hashes, incremental Google `syncToken` with 410 full resync, CalDAV RFC 6578 sync-collection + PROPFIND discovery/fallback, `If-Match` conflict handling with newer-wins reporting, local create/edit/delete push + remote pull, background due-sync loop and immediate local-save push), Google OAuth desktop client PKCE/loopback flow with token refresh/revoke, credentials/tokens/passwords only in `internal/secrets`, Calendar manager UI for Google connect/select and CalDAV discovery/add/edit/sync/remove, synced books editable in Schedule, tests for Google/CalDAV/OAuth/discovery; versionCode 11.
**Previous:** M32 Daily Planner & reminder notifications complete - shared `internal/modules/planner` (`planner_blocks`, overlap validation, linked-task completion sync, CRUD + `planner_*` AI/MCP tools, Cloud Sync/clear/backup wiring), pixel-perfect vertical 24h timeline with drag/resize/click-slot add, quick blocks, unscheduled-task sidebar and Today preview; daily journal reminder setting + scanner, weekly review nudge setting + scanner + shell banner, once-per-day fired markers, native desktop notifications via Wails notifications service and Android background notifications; versionCode 10.

---

## Milestones

### M0 — Planning & docs
- [x] Ask product and technical questions and confirm choices
- [x] Write `docs/PLAN.md`
- [x] Write `docs/ARCHITECTURE.md`
- [x] Write `docs/DESIGN.md`
- [x] Create this progress tracker
- [x] Initialise git repository

### M1 — Skeleton & design system
- [x] Go module `persona` + Wails v3 app shell
- [x] Build config, icons, Taskfile
- [x] Svelte 5 + TS + Tailwind v4 frontend with Persona theme tokens
- [x] Shared UI kit (shell, header, buttons, inputs, modal, drawer, toast, chips)
- [x] App paths, SQLite store, per-module migrations, module registry
- [x] Wails services + bindings (AppService; one service per module starts in M2)
- [x] Today placeholder screen, sidebar, top bar, command palette
- [x] Local server `127.0.0.1:11436` with `/health`
- [x] Checks: `go test ./internal/...`, `svelte-check`, `npm run build`, `wails3 task build` pass

### M2 — Projects, Kanban & Todos
- [x] Projects CRUD, boards, columns
- [x] Unified tasks table, standalone todos
- [x] Kanban drag and drop + keyboard move
- [x] Todo views, quick add, priorities, simple repeat, reminders
- [x] Today screen with real todo data
- [x] Checks: `go test ./internal/...`, `svelte-check`, `npm run build`, `wails3 task build` pass

### M3 — Habits
- [x] Habit CRUD with check/count/duration/weekly/avoid types
- [x] Check-ins, streaks, month heatmap, Today checklist
- [x] Habit reminders
- [x] Checks: `go test ./internal/...`, `go vet ./...`, `svelte-check`, `npm run build`, `wails3 task build` pass

### M4 — Notes & Brainstorm
- [x] Notebooks, notes, Markdown editor with preview and autosave
- [x] FTS5 search, wiki links, backlinks, tags, pin
- [x] Attachments, `.md` import/export
- [x] Brainstorm board and convert actions
- [x] Checks: `go test ./internal/...`, `go test -tags sqlite_fts5 ./internal/modules/notes/`, `go vet -tags gtk3,sqlite_fts5 ./...`, `svelte-check`, `npm run build`, `wails3 task build` pass

### M5 — Skills
- [x] Skill CRUD, progress logs, timeline, chart
- [x] Goals, resources, certificates with attachments
- [x] Checks: `go test ./internal/...`, `go test -tags sqlite_fts5 ./internal/modules/notes/`, `go vet -tags gtk3,sqlite_fts5 ./...`, `svelte-check`, `npm run build`, `wails3 task build` pass

### M6 — Schedule
- [x] Calendar books, events, repeat rules, reminders
- [x] Day/Week/Month/Agenda views
- [x] ICS subscriptions with sync and read-only events
- [x] Checks: `go test ./internal/...`, `go test -tags sqlite_fts5 ./internal/modules/notes/`, `go vet -tags gtk3,sqlite_fts5 ./...`, `svelte-check`, `npm run build`, `wails3 task build` pass

### M7 — Business
- [x] Clients & contacts
- [x] Deals pipeline kanban with editable stages
- [x] Products & services
- [x] Invoices, line items, payments, status logic
- [x] Money entries and categories
- [x] Time tracking (timer + manual), billable totals
- [x] Business overview
- [x] Checks: `go test ./internal/...`, `svelte-check`, `npm run build`, `go build .` pass

### M8 — AI workspace
- [x] Provider settings, keychain storage, model fetch, KeyRoute preset
- [x] Chat with streaming, sessions, model picker, stop/regenerate
- [x] Tool registry filled from all modules
- [x] Approval flow, auto-approve switch, delete-always-asks rule
- [x] Audit log and undo
- [x] Quick actions per screen, AI drawer, screen context
- [x] Checks: `go test ./internal/...`, `go vet ./internal/... .`, `svelte-check`, `npm run build`, `go build .` pass

### M9 — MCP
- [x] MCP server on port 11436 with token auth, read-only mode, snippets, call log
- [x] MCP client (stdio + http), tool discovery, per-tool enable
- [x] Same tool registry for AI and MCP
- [x] Checks: `go test ./internal/...`, `go vet ./internal/... .`, `svelte-check`, `npm run build`, `go build .` pass

### M10 — Analysis & Updates
- [x] Analysis screen with date range and cross-module charts
- [x] Daily/weekly reports with stats + optional AI summary
- [x] Report scheduler, timeline, Markdown export
- [x] Checks: `go test ./internal/...`, `go vet ./internal/... .`, `svelte-check`, `npm run build`, `go build .` pass

### M11 — Backup & Data
- [x] Zip backup (manifest, DB snapshot, attachments, non-secret settings)
- [x] Folder picker, manual/scheduled backup, retention
- [x] Restore with validation and safety backup
- [x] Notes `.md` export
- [x] `BackupTarget` interface for Drive/Dropbox modules
- [x] Checks: `go test ./internal/...`, `go vet ./internal/... .`, `svelte-check`, `npm run build`, `go build .` pass

### M12 — Polish, QA, packaging
- [x] Deepen each module; empty/loading/error states; keyboard shortcuts
- [x] Go tests + `svelte-check`
- [x] Windows portable `.exe` (`bin/persona.exe`, icon + version resources, `production,sqlite_fts5` tags)
- [x] Linux `.deb` + AppImage (`bin/persona`, `bin/persona.deb`, `bin/persona-x86_64.AppImage` via `wails3 task linux:package` on Ubuntu 24.04 CI with GTK3 + WebKit2GTK 4.1; `dpkg-deb` metadata, AppImage extraction, and `/health` smoke test verified)
- [x] Windows NSIS installer (`bin/persona-amd64-installer.exe` via `wails3 task windows:package`; ProductVersion 0.1.0, silent per-user install/uninstall verified)
- [x] README, usage guide, release checklist
- [x] Checks: `go test ./internal/...`, `go test -tags sqlite_fts5 ./internal/...`, `go vet ./internal/... .`, `svelte-check`, `npm run build`, Windows CI portable + NSIS build and Linux CI binary + `.deb` + AppImage build + smoke test pass

### M13 — Android platform & cross-platform architecture
- [x] Repository analysis and architecture/folder plan (`docs/ANDROID.md`, `AGENTS.md`)
- [x] Wails v3 native Android host in `build/android` (Gradle project, Java WebView host, manifest, Persona id/label/version/icons, edge-to-edge insets)
- [x] Cross-platform `build/android/scripts/androidtool` + Android Taskfile tasks (compile/assemble/run/device/AAB/check-deps/clean)
- [x] Android sandbox paths (`internal/app/paths_android.go`) and Keystore-backed secrets (`internal/secrets/platform_android.go`) with shared fallback
- [x] Android backup folder behavior, platform status indicator, SAF restore path, and app-writable backup/restore temp directories
- [x] Auto-sync foreground service integration with shared `SyncService` settings; Android 15 timeout handling
- [x] Background reminder local notification hook
- [x] Shared responsive mobile Svelte shell (drawer, bottom nav, compact top bar, mobile dialogs/toasts)
- [x] Mobile layout deep pass: single-pane Notes library/list/editor with back controls; whiteboard editor compact header, `h-dvh`, right overlay inspector with backdrop, constrained tool panels, hidden minimap; wrapped `PageHeader` actions and stacked project/habit/skill detail headers
- [x] Android system/hardware back routed through shared `frontend/src/lib/back.svelte.ts` (`persona:back` event from `MainActivity` `OnBackPressedCallback`): closes modals, drawers, mobile Notes panes, whiteboard editing/selection/tool/inspector and detail views, then exits from root
- [x] Android build tags include `sqlite_fts5`; root `main_android.go` entrypoint (no generated overlay)
- [x] Emulator QC: mobile UI, backup/restore, task persistence across force-stop, Keystore sync setup, foreground service start/stop
- [x] Mobile emulator QC: phone-width screen sweep; Notes pane flow + persistence; whiteboard editor/inspector/tool-panel flow + shape persistence after force-stop; project/habit detail headers; hardware back close/exit behavior; SAF restore from a real zip in `Download/` through confirmation, safety backup, data replacement and UI reload
- [x] Final fat release APK (`bin/persona.apk`, 19,098,186 bytes, arm64 + x86_64, SHA-256 `63b327846db84bb6a18a6ed61ae7e8c1b7e84dd6949574945a227f1c6ac37b4b`) built, verified with `aapt2`/`apksigner`, and launched on the emulator; docs synced
- [x] Android security audit: origin-scoped `WebMessageListener` + document-start bridge shim replaces `addJavascriptInterface`; main-frame navigation allowlist with validated external links; shared CSP and sandboxed/referrer-limited PDF/video/whiteboard embeds; minimal permissions and cleaned bridge/manifest; sanitized logging and capped picker/cache copies; restore archive limits; local HTTP/MCP server disabled on Android with unavailable UI; Go/frontend tests and debug emulator rechecks pass
- [x] Post-audit fat release APK rebuilt (`bin/persona.apk`, 18,965,995 bytes, arm64-v8a + x86_64, SHA-256 `7bd66ed7215115436342c0091a30cfba87238c9b4abef50540b83ed879d22afd`), verified with `aapt2`/`apksigner`, installed and launched on emulator without crashes
- [x] Pixel-perfect mobile UI/UX audit at 412×839 light, 360×800 dark and 320×640 light across every shared screen plus dynamic modals/flows (Projects tags/columns/cards, Todos, AI providers, MCP, Notes library/notebooks/links/toasts, Schedule calendars/events/birthday repeat, Whiteboards create/picker/templates/editor header/inspector/linked open, Habits check-in moods/log/edit/delete, Skills detail/goals/certificates, Business modals, Updates reports, Backup & Data/Cloud Sync); fixed touch targets, hover-only actions, toast overflow, whiteboard mobile header wrap, inspector controls/labels, Notes library rows, project tag suggestions, inline inputs, and aria labels
- [x] SQLite deadlock fixes for single-connection stores: Business money/time and Whiteboards directory hydration now read related labels after closing primary result sets, with regression tests in `internal/modules/business/service_test.go` and `internal/modules/whiteboards/service_test.go`; plain + `sqlite_fts5` Go tests and `go vet` pass
- [x] Final post-polish fat release APK (`bin/persona.apk`, 18,970,874 bytes, arm64-v8a + x86_64, SHA-256 `e03082c00acd084bc1e802d1125e74a6d4d07c7cc9a88526895aaf3399ebc742`) and Windows portable `bin/persona.exe` rebuilt from committed `main`; APK verified with `aapt2`/`apksigner`, installed and launched on emulator without crashes; both release distributables committed under `bin/` for direct download
- [x] Checks: `go test ./internal/...`, `go test -tags sqlite_fts5 ./internal/...`, `go vet`, `npm run check`, `npm run build`, Windows portable regression build, Android debug + release APK builds

### M14 — Quick Capture (universal natural-language capture)
- [x] `internal/capture`: deterministic on-device parser for kind (todo/event/habit/note), dates (relative, weekday, month name, ISO, `in N days`), times (`3pm`, `15:30`, `noon`, period words, `in N minutes`), duration (`for 1h`, `30 min`), repeats (`daily`, weekday lists, `weekdays`, `Nx a week`, intervals, monthly), priority (`!low`–`!urgent`), tags (`#tag`), reminders (`remind me N min before`), explicit prefixes (`note:`, `habit:`, `event:`, `quit:`) and smart defaults (calendar book, event food times, past-time rollover)
- [x] `capture.Service` creates records through todos/habits/notes/schedule services (no direct table access), resolves the default local calendar book, emits module changed events, and supports undo for AI/MCP
- [x] Wails `CaptureService` (`Preview` / `Create`) + `capture_quick` tool registered in the shared AI/MCP tool registry with undo
- [x] Frontend `QuickCapture.svelte`: Spotlight-style bar with `Ctrl+Shift+Space`, top-bar Capture button, mobile ⚡ button, Today Smart capture, command palette action, live preview chips, warnings, example prompts, recent captures (localStorage), offline/on-device indicator, Android back handling and Settings shortcut table entry
- [x] Tests: parser table tests (todos, events, habits, notes, reminders, repeats, relative times) + service integration tests (create serialization + undo); frontend `svelte-check` + build; docs updated (README, USAGE, ARCHITECTURE, ANDROID parity, PROGRESS)
- [x] Checks: `go test ./internal/capture ./internal/app`, `go test ./internal/...` (plain + `sqlite_fts5`), `go vet`, `npm run check`, `npm run build`

### M15 — Journal (daily check-in module)
- [x] `internal/modules/journal` (migration v1 `journal_entries`, unique per date): `SaveEntry` upsert by date, `ListEntries` range/search/tag/mood/limit, `GetEntry`, `GetEntryByDate`, `DeleteEntry`, `Summary` (current/best streak, averages, monthly progress, mood distribution, today-written)
- [x] Tags via core `tag_links`, activity log, validation limits, single-connection-safe tag hydration, tests `internal/modules/journal/service_test.go`
- [x] Wails `JournalService` + Runtime wiring + registry module + Today `journal` field; AI/MCP tools `journal_list_entries`, `journal_get_entry`, `journal_get_by_date`, `journal_summary`, `journal_save_entry` (undo restores/creates), `journal_delete_entry` (undo recreates)
- [x] Backup manifest module/table counts, Cloud Sync spec (`journal_entries` natural key by date, `journal` polymorphic tags), selective Clear data category
- [x] Frontend `Journal.svelte`: stats cards, editor with mood/energy pickers, gratitude/highlights/challenges, Markdown reflection + preview, tags, delete confirmation, auto-save on day switch, mood-colored month calendar, mood distribution, responsive entry grid with search/mood filter; `journal.ts` mood helpers; sidebar/nav entry; Today Daily journal card; AI drawer quick actions
- [x] Docs updated (README, USAGE, ARCHITECTURE, ANDROID parity, PROGRESS); checks: journal service tests + app/backup/backupsync tests, `npm run check`, `npm run build`

### M16 — App lock (PIN security)
- [x] `internal/app/lock.go`: PBKDF2-HMAC-SHA256 (100k iterations) salted PIN hash stored in `internal/secrets` under `app_lock` (OS keychain / Android Keystore / fallback), constant-time comparison, weak-PIN rejection, 4–12 digits, 5-attempt 30s lockout, lock/unlock state, timeout settings (0/1/5/15/30/60)
- [x] `SecurityService` Wails adapter (`Status`, `Unlock`, `Lock`, `SetPin`, `ClearPin`, `SetTimeout`) registered in `main.go`; Runtime lock state + atomic fields; app lock secret cleared by Clear data secrets category and excluded from backups/Cloud Sync
- [x] `internal/app/lock_test.go`: enable/PIN-hash check/wrong PIN/lockout/expiry/unlock, weak PIN rejection, change PIN old-vs-new, clear PIN requires current, timeout validation
- [x] Frontend: `lock.svelte.ts` store; full-screen `LockScreen.svelte` (PIN field, mobile numeric keypad, lockout countdown, profile greeting, auto-focus, secure-storage note); App gates shell behind lock state, blocks shortcuts while locked, idle auto-lock effect, `Ctrl+Shift+L`; sidebar Lock app button; command palette Lock Persona; Settings App lock card (enable, timeout selector, lock now, change PIN, remove PIN) + shortcut row; danger zone copy updated
- [x] Docs updated; checks: `go test ./internal/app`, full Go tests plain + `sqlite_fts5`, `go vet`, `npm run check`, `npm run build`

### M17 — Calendar export & AI provider presets
- [x] `schedule.Service.ExportICS(bookID)`: RFC 5545 VCALENDAR for all local events or one calendar book; escaping, 75-octet folding, all-day DATE values, UTC timestamps, descriptions, locations, categories, RRULE and VALARM reminders; tests `export_test.go`
- [x] Wails `ScheduleService.ExportICS(bookID)` writes `<dataDir>/exports/persona-*.ics` and returns path/file name/count; Schedule header `.ics` export button with toast feedback
- [x] AI Provider modal quick presets: Ollama, LM Studio (local, no key), OpenAI, OpenRouter, Groq, DeepSeek, xAI, Together; fills name/base URL and keeps existing model mentions
- [x] Docs updated; checks: schedule tests, `npm run check`, `npm run build`

### M18 — Universal workspace search (command palette)
- [x] `Runtime.SearchAll(query, limit)` in `internal/app/search.go` uses owning module services only (projects, todos, journal, notes, habits, business clients), per-module caps, overall limit 20/50, blank query returns empty, read-only; tests `internal/app/search_test.go`
- [x] `AppService.SearchAll` Wails binding; command palette debounced live search (2+ chars) with spinner, stale-response guard, grouped workspace results with module icons/tones, opens project/habit detail or navigates to module; keeps screen jump + actions and keyboard navigation
- [x] Docs updated; checks: app search test, full Go tests, `npm run check`, `npm run build`

### M19 — Document exports (invoice HTML + journal Markdown)
- [x] `business.Service.ExportInvoiceHTML`: self-contained print-ready A4 HTML (client/company/contact, meta, line items, subtotal/discount/tax/total/paid/balance, notes, payments) with all user fields HTML-escaped, CSP `default-src 'none'; style-src 'unsafe-inline'`, no scripts or remote URLs; `business/export_test.go` checks escaping/amounts/no remote resources
- [x] Wails `BusinessService.ExportInvoiceHTML` writes `<dataDir>/exports/invoice-<number>.html`; Invoice detail modal **Export HTML** button with toast path
- [x] `journal.Service.ExportMarkdown` (newest first, mood/energy, tags, gratitude, highlights, challenges, Markdown reflection) + Wails `JournalService.ExportMarkdown` writes `exports/journal-YYYYMMDD-HHmmss.md`; Journal header **Export .md** button; service test
- [x] Docs updated; checks: business/journal tests, full Go tests plain + `sqlite_fts5`, `go vet`, `npm run check`, `npm run build`

### M20 — Goals & milestones module
- [x] `internal/modules/goals`: `goals` + `goal_milestones` migration, validation (title, dates, periods, statuses, colors, tags), CRUD, milestone CRUD, derived progress from milestones (all done → completed; reopening → active), manual progress, due-soon/overdue/average/category summary, tags/activity; tests `service_test.go`
- [x] `GoalsService` Wails adapter + Runtime/registry/main wiring; AI/MCP tools (`goals_list/get/summary/create/update/set_progress/delete/add_milestone/update_milestone/delete_milestone`) with undo; universal search includes goals
- [x] Backup module tables/order, Cloud Sync specs (`goals`, `goal_milestones` FK, `goals` polymorphic tags), Clear data category, search test updated
- [x] Frontend `Goals.svelte`: stat cards, search/status/category/period filters, responsive goal cards with progress bar/due/overdue label/tags, create/edit modal with period/color/progress/tags, detail modal with milestone add/toggle/delete + Markdown description + manual progress slider, delete confirmation; sidebar nav, command palette result icon-action, AI drawer quick actions
- [x] Docs updated; checks: goals/app tests, full Go tests plain + `sqlite_fts5`, `go vet`, `npm run check`, `npm run build`

### M21 — Note graph & Today goals snapshot
- [x] `notes.Service.Graph`: active note nodes with notebook, effective color (note color or notebook color), pinned flag and degree; deduplicated directed resolved wiki-link edges between active notes; link and isolated counts; single-connection-safe queries; tests `graph_test.go`
- [x] Wails `NotesService.Graph` + AI/MCP read tool `notes_graph`; Notes header **Graph** opens `NoteGraphModal.svelte` (force-directed SVG layout, edge arrows, selection highlights neighbors, pinned ring, stats, keyboard/touch nodes, Refresh, Open note action wired to `openNoteById`, responsive height, empty/error/loading states)
- [x] Today `goalsActive`, `goalsDueSoon`, top 3 active goals in `TodayView`; Today Goals snapshot card with progress bars and deep link to Goals; Today refresh listens to `goals` changes
- [x] Docs updated; checks: notes/app tests, full Go tests plain + `sqlite_fts5`, `go vet`, `npm run check`, `npm run build`

### M22 — Business CSV exports
- [x] `business.Service.ExportInvoicesCSV(filter)` and `ExportMoneyCSV(filter)` reuse module list methods, emit UTF-8 BOM + RFC 4180 rows with quoting/escaping, amounts to 2 decimals, currency code and related labels; tests cover escaping, filters and headers
- [x] Wails `BusinessService.ExportInvoicesCSV` / `ExportMoneyCSV` write timestamped `invoices-*.csv` / `money-*.csv` to the exports folder; Business Invoices and Money toolbars add **CSV** buttons using current filters with toast feedback
- [x] Docs updated; checks: business/app tests, full Go tests plain + `sqlite_fts5`, `go vet`, `npm run check`, `npm run build`

### M23 — Recurring invoices
- [x] Business migration v2 adds `recurrence`, `recurrence_next`, `recurrence_end`, `recurrence_parent_id` + index; `Invoice`/`InvoiceInput` fields; validation for weekly/monthly/quarterly/yearly recurrence, optional default next date from issue date, end date validation
- [x] `business.Service.GenerateRecurringInvoices(today)` creates draft copies for due root series (client, lines, tax, discount, notes, due-date offset, parent link), advances root next date, stops at end date, caps loops; `ListInvoices` catches up due series before listing; tests `recurring_test.go`
- [x] Invoice form Repeats/Next issue/End date fields; detail modal recurrence + next/ended chip + helper `recurrenceLabel`; invoice CSV export includes recurrence columns
- [x] Docs updated; checks: business/app tests, full Go tests plain + `sqlite_fts5`, `go vet`, `npm run check`, `npm run build`

### M24 — Calendar `.ics` import + goal Quick Capture
- [x] `schedule.Service.ImportICS(raw, bookID, bookName, color)`: parses existing ICS parser, 10 MB / 5000 event limits, creates a local calendar or targets an existing local book, rejects ICS read-only books, normalizes events, merges by UID (update existing events + reset fired reminders), inserts new editable local events, logs activity, skips invalid/duplicate blocks, returns created/updated/skipped/total; tests `import_test.go`
- [x] Wails `ScheduleService.ImportICS` + Schedule header **Import** button (hidden `.ics` input via `readFileText`), toast summary, reload books/events; mobile-friendly header wrap
- [x] Quick Capture `goal:`/`okr:` kind: parser prefix + target date/tags, summary, `capture.Service` creates goals through `goals.API`, undo deletes goal, module change hook notifies `goals`, AI/MCP `capture_quick` description updated, frontend Goal kind badge/chips/example prompt
- [x] Docs updated; checks: schedule/capture/app tests, full Go tests plain + `sqlite_fts5`, `go vet`, `npm run check`, `npm run build`

### M25 — Analysis mood & goals insights
- [x] `analysis.JournalAnalysis` (entries, written days, avg mood/energy, ordered mood trend in range) and `GoalsAnalysis` (counts, 30-day due soon, overdue, average active progress, top 6 goals with milestone-derived progress) added to `GetAnalysis`
- [x] Report stats gain journal entries, average mood/energy, active goals and goals completed in range; report Markdown includes journal and goal lines; Updates report grid shows them conditionally
- [x] Analysis screen adds responsive Journal & mood card (average badge, written days, energy, up-to-60-point mood bar chart with tooltips) and Goals progress card (active/done/due-soon/overdue tiles + top-goal progress bars)
- [x] Analysis test setup includes journal/goals modules; checks pass plain + `sqlite_fts5`, `go vet`, `npm run check`, `npm run build`

### M26 — AI memory & notes RAG
- [x] AI migration v2 `ai_memories` + `note_embeddings`; memory CRUD (`ListMemories`/`GetMemory`/`SaveMemory`/`DeleteMemory`), pinned ordering, 4000-char limit, injected into `systemPrompt`; AI/MCP tools `ai_memory_list/add/update/delete` with snapshots/undo
- [x] NoteSource adapter wired in app (`ListActiveNotes`/`SearchNotes`/`GetNoteBrief`); `EmbeddingConfig`/`SetEmbeddingConfig` (default or chosen provider + model), `IndexNotes` (SHA-256 content hash, batches of 8, upsert vectors, skip unchanged, delete stale), `SearchNotesRAG` (cosine similarity + keyword fallback with warning), AI/MCP `notes_semantic_search`
- [x] Frontend AI Providers tab: **AI memory** card (add/pin/delete/list) and **Notes RAG** card (provider select, model input, Save, Index notes, test search results with mode/warning); tests `internal/ai/memory_test.go` with mock embeddings server
### M27 — Desktop shell: tray, autostart, global hotkey, update check
- [x] `platform_desktop.go`: Wails v3 system tray (Show Persona, Quick Capture, Quit; click toggles window), global `CmdOrCtrl+Shift+Space` Quick Capture hotkey, autostart enable/disable/status, startup update check emitting `app:update-available`; Android stubs return unsupported
- [x] `internal/app/update.go` GitHub Releases check (timeout, size cap, https validation, platform asset match, semver compare, release notes); `DesktopService` (`Status`/`SetAutostart`/`CheckForUpdates`) + main registration; `update_test.go`
- [x] Frontend App events (`app:quick-capture`, `app:update-available` toasts), Settings **Desktop & updates** card (tray/hotkey chips, start-on-login toggle, Check for updates with notes + download/release buttons), Android unavailable note
- [x] Checks: full Go tests plain + `sqlite_fts5`, `go vet`, `npm run check`, `npm run build`, production Windows temp build

### M28 — Journal interactive & flexible upgrade
- [x] Backend `journal.Settings` stored in `settings.journal_settings`: custom 5 mood labels, 5 energy labels, section labels + placeholders, reflection prompt library (1–20), show/hide energy/challenges, autosave toggle + 1–30s delay; validation + defaults/merge; `GetSettings`/`SaveSettings`; Wails methods; tests
- [x] Journal UI: settings modal (labels, placeholders, prompts, toggles, autosave delay, reset), completion ring, debounced autosave + status, Ctrl+S save, Alt+←/→ day switch, prompt Shuffle/Insert, clickable mood distribution filtering synced with timeline filter, animated mood/energy tiles, custom labels applied across stats/calendar/timeline/editor
- [x] Docs updated; checks: journal/app tests, full Go tests plain + `sqlite_fts5`, `go vet`, `npm run check`, `npm run build`

### M29 - Analysis deep insights, weekly review wizard & analytics performance
- [x] Correlations: bounded 180-day pairwise Pearson analysis (`mood_energy`, `mood_habits`, `mood_tasks`, `mood_time`, `mood_skills`, `energy_habits`, `habits_tasks`, etc.), minimum 5 overlapping samples, strength/direction/insight strings, capped at top 6 sorted by |r|
- [x] Trends & forecasts: journal/energy slopes per week + 7-day linear forecasts clamped 1–5; habit weekly completion series (capped ~52 weeks) + 4-week forecast and per-habit trend/forecast rate; goal pacing (`on_track`/`behind`/`at_risk`/`overdue`/`paused`/`no_deadline`/`done`), days left, velocity, required %/week, projected date, completion by month
- [x] Avoid-habit analysis fixed to count `habit_slips` (plus legacy zero logs) for slip/clean days, current/best clean streaks and slip totals; weekly-target habits counted by week
- [x] Weekly Review Wizard backend: analysis migration v2 `weekly_reviews`; `GetWeeklyReview` (week snapshot, previous-week stats, habits/journal/goals/correlations, auto highlights, prompts, saved answers), `SaveWeeklyReview` (validation, upsert answers + weekly report summary), `DraftWeeklyReview` (default-provider JSON draft with safe parse/truncation); Wails methods + bindings
- [x] High-volume optimizations: new analytics covering indexes in habits v3, journal v2, goals v2, todos v2, business v3, skills v2; `loadHabitsData` joins active habits and loads only date/value columns; streak computation walks logged dates, not every calendar day; range counts use binary search; SQLite cache/temp/mmap tuning; `Store.DataVersion()` + analysis result cache keyed by range + write version
- [x] UI: highlights strip, correlation cards with strength/r bars, journal forecast bars + slope chips + range coverage, habit weekly trend/forecast chart + avoid slips/trend/forecast labels, goal pace chips + pacing meta + completion chips, 4-step `WeeklyReviewWizard` modal (week navigation, previous-week deltas, rating, prompts, AI draft, preview, save/export/Open Updates) mounted globally with Analysis + Updates entry points, mobile responsive
- [x] Tests: `insights_test.go` covers journal slopes/forecasts/correlations, goal pacing/projections/completion trend, avoid & weekly habits, 1000-log high-volume analysis, weekly review save/update/reload/validation, cache invalidation, applied indexes
- [x] Backup manifest row counts include `weekly_reviews`; Cloud Sync `weekly_reviews` spec (`weekly|<week_start>` natural key with report ref); selective clear Reports & updates category clears both `reports` and `weekly_reviews`
- [x] Docs updated; checks: full Go tests plain + `sqlite_fts5`, `go vet`, `npm run check`, `npm run build`
- [x] Release binaries rebuilt after M29 from current source (`versionCode` 7): `task windows:build` -> `bin/persona.exe` (19,850,752 bytes, SHA-256 `E03C642DF0B2A71D2BD3364D784F4CD8E8C35C0D32F7861BCE2BF59E93E9F1D0`), `task windows:package` -> `bin/persona-amd64-installer.exe` (9,501,900 bytes, SHA-256 `31B7988CCC89DFCC36ED70BF9DF24BF1C58A644F85942A0327FE68E7438F42F5`, local build not tracked), `task android:package:fat` -> `bin/persona.apk` (19,706,208 bytes, versionCode 7, arm64 + x86_64, SHA-256 `1EE23F882CCF834B0CF719FEAAB0A1245FFCE1828BC87AA2E0184E56EF01F0CE`), verified with `aapt2 dump badging` (com.persona.app 0.1.0/7, SDK 35, min 21) and apksigner

---

### M30 — Notes templates, Obsidian vault sync & backlink graph enhancements
- [x] Notes migration v2: `notes.source`/`source_ref` (+ partial unique index), `note_templates` (unique name, 7 seeded read-only built-ins), `obsidian_vaults` (unique path), `obsidian_files` sync mapping (hash/title/modtime per vault path)
- [x] Templates backend (`templates.go`): `ListNoteTemplates`/`SaveNoteTemplate`/`DeleteNoteTemplate`/`CreateNoteFromTemplate`; placeholders `{{title}}`/`{{date}}`/`{{time}}`/`{{datetime}}`/`{{week_start}}`/`{{weekday}}` (case-insensitive); tags/type/color/icon validation; built-ins protected; `ImportMarkdown` parses YAML frontmatter tags into note tags
- [x] Obsidian sync backend (`obsidian.go`): vault CRUD + desktop folder picker; two-way sync with bounded scan (5,000 `.md`, 2 MB each, skip hidden/config dirs, UTF-8 check, symlink skip), persisted hash+mapping conflict detection, pull new/changed files, push local edits, rename detection by content hash/title + local title rename of vault files, bidirectional delete propagation, newer-wins conflict reporting with names, optional `pushLocal` for unlinked Persona notes, per-file errors, last sync stats stored; safe vault path resolution + atomic writes; background 5-minute auto-sync loop for enabled vaults (notifies UI via changed hook); unit tests
- [x] Wiki link normalization: `[[Note|Alias]]`, `[[Note#Heading]]`, `[[Note^block]]`, `[[Folder/Note]]`, `[[Note.md]]` resolve by title; image/PDF/audio/video/canvas embeds ignored; backlink `Context` captures the linking line; graph includes unresolved targets as synthetic ghost nodes and note-to-note entity links, tags/source/hub/isolated/backlink stats
- [x] Frontend: `NoteTemplatesModal` (list, preview, use, create/edit/duplicate/delete, read-only built-ins), `ObsidianVaultsModal` (vault list/form, Browse via native picker, Save, Sync now, enabled/pushLocal toggles, last stats/errors/conflicts, Remove vault confirmation), Notes header Templates/Obsidian buttons + menu/empty-state entry points, Obsidian source badges, contextual backlinks, enhanced `NoteGraphModal` (filters by text/notebook, show unresolved/hide isolated/focus neighbors, drag/zoom, spatial-hash layout, hub chip, selected node outgoing/backlinks lists, ghost create-note action, tooltips/legend/keyboard access)
- [x] Backup row counts + Clear Notes category include templates/vaults/mappings; Cloud Sync `note_templates` spec syncs custom templates only (built-ins are local presets), vault config/mappings stay device-local; docs updated
- [x] Tests: `advanced_test.go` covers built-in/custom template CRUD/validation/render/apply/frontmatter tags; Obsidian pull/clean sync/push/pull edit/rename/pushLocal/delete both directions/conflicts/vault removal; graph unresolved ghosts, entity/mixed edges, tags/source/hub/backlinks context, resolving ghost by creating note
- [x] Checks: full Go tests plain + `sqlite_fts5`, `go vet`, `npm run check`, `npm run build`
- [x] Release binaries rebuilt after M30 (`versionCode` 8): `bin/persona.exe` 20,026,368 bytes SHA-256 `3DCA6BFE4D60BB46D8B15FA3C9D7D979919116D84B63305142FE8FB9707CCBEC`; `bin/persona.apk` 19,827,166 bytes versionCode 8 arm64+x86_64 SHA-256 `554002F3E3C07384FF24A314F8FBAC40581B32361B8C82E041A30DC7FD94204F`; local NSIS `persona-amd64-installer.exe` 9,558,085 bytes SHA-256 `35587E3C28958F4CEB40A389F9ECFB913319387472D582DACCD7F6874AB2F86E` (untracked); APK verified with aapt2 (com.persona.app 0.1.0/8, SDK 35, min 21) and apksigner

---

### M31 — Android Share-to-Persona & home-screen widgets
- [x] Shared Go widget snapshot/action layer (`internal/app/widget.go`): `WidgetSnapshot` from existing todos/habits/journal services (profile, date/weekday, due/overdue/completed, focus tasks up to 7 with project color/overdue meta, habits done/total/best streak with done/partial/slipped/todo states + count/duration/weekly/avoid meta, journal-written flag), `ApplyWidgetAction` (`complete_task` via todos service, `toggle_habit` via habits service preserving notes/mood and matching Today rules for build/count/duration/weekly/avoid), `WidgetSnapshotJSON`/`WidgetActionJSON` headless store open + graceful not-ready/error envelopes; unit tests `widget_test.go`
- [x] Android headless JNI: `PersonaNative` Java class + cgo `//export` bridges (`android_widget_jni.go`, `android_widget_jni_helpers.go`) calling shared Go snapshot/action without starting the Wails UI; widget providers/ActionReceiver call them off the main thread
- [x] Android share intent: `ACTION_SEND` / `ACTION_SEND_MULTIPLE` text/plain filters; `MainActivity` parses single/multiple/clip data, subject + clamped text, writes `Persona/pending_share.json` atomically; cold-start and locked-state queuing; emits `android:ShareReceived`; `AppService.ConsumeSharedContent` validates/clamps/removes payload; App.svelte consumes on event/focus/unlock, combines subject, opens Quick Capture prefilled with violet **Shared to Persona** banner + note tip; Quick Capture draft/source store support
- [x] Android widgets (light/dark Persona colors, rounded cards, line borders, accent pills): `PersonaTodayWidgetProvider` (4x3; header/date/Open, 3 stat cards, adaptive 2-7 focus rows with check-button complete + row open, +N more, overdue meta), `PersonaHabitsWidgetProvider` (4x2; summary, progress bar, adaptive 1-5 rows with check-button toggle + color dot/state/meta), `PersonaQuickWidgetProvider` (4x1 launcher); adaptive height from AppWidget options; previews, 30-min update, MY_PACKAGE_REPLACED + app onStop refresh, widget-data-dirty resume sync to open screens; `PersonaWidgetActionReceiver` headless actions with toast feedback; `PersonaWidgets` helper
- [x] Verified on Android API 35 emulator: share sheet warm and cold start opens prefilled Quick Capture with subject/text; Quick widget tap opens Quick Capture; Habits widget shows all 5 habits from live DB snapshot; Today widget shows due/overdue/stats + 5-6 tasks and one-tap check completes a task headlessly (overdue 6->5, row removed, snapshot refreshed); widgets add cleanly from launcher picker
- [x] Docs updated (`README`, `USAGE`, `ANDROID` parity, `PROGRESS`, `TODO`); versionCode 9
- [x] Checks: full Go tests plain + `sqlite_fts5`, `go vet`, `npm run check`, `npm run build`, Android fat APK build + install; final binaries rebuilt (`versionCode` 9): `bin/persona.exe` 20,033,024 bytes SHA-256 `869C2DB4B3241FCA74FFBA2BA2E556EB9081F0C6006CBCB6D455666DA4D53924`; `bin/persona.apk` 19,892,477 bytes versionCode 9 arm64+x86_64 SHA-256 `AC59AED2F4E83A71E87B5D25B731B24F57C00FFB3C7598BA49542F9975306864`; local NSIS `persona-amd64-installer.exe` 9,560,502 bytes SHA-256 `25F5452C4826D9FF3A84B0360B052B34ABF132E63326D7D357E3B96A285ADD99` (untracked); APK verified with aapt2 (com.persona.app 0.1.0/9, SDK 35, min 21), manifest share filters/widget providers and apksigner

---

### M32 - Daily Planner (time blocking) & reminder notifications
- [x] Shared planner module `internal/modules/planner` (migration v1 `planner_blocks` + date/task indexes): `Block`/`BlockInput`/`DayPlan`/`TaskBrief`, validation (date, 0..1440 minute bounds, 5-minute minimum, title/notes lengths, hex color, known kind, task link), overlap rejection with helpful message, ListDay stats (planned/free/block/done/task-linked/earliest/latest), CRUD + `SetDone`/`GetBlock`/`ListOpenTasks`
- [x] Linked-task bridge `TaskDirectory` (`internal/app/planner_directory.go`) maps todos to briefs and syncs complete/reopen; creating a done linked block or marking a block done completes the task, reopening reopens it; `SetDone` is idempotent; tests `internal/modules/planner/service_test.go` cover CRUD/stats/bounds/overlap/validation/task sync
- [x] Wails `PlannerService` + runtime/registry wiring + changed events; `TodayView.PlannerDay` preview; Cloud Sync `planner_blocks` spec with optional task ref, Clear data category, backup/registry coverage; AI/MCP tools `planner_list_day`, `planner_open_tasks`, `planner_create_block`, `planner_update_block`, `planner_delete_block` (undo re-creates), `planner_set_done` (undo restores prior done state)
- [x] Frontend `Planner.svelte` + `PlannerBlockModal.svelte` + `lib/planner.ts`: vertical 24-hour timeline (60 px/hour, hour + half-hour lines, live current-time line), 15-minute snap click-to-add, drag-to-move + edge resize with live preview and server-side overlap guard, done toggle, block modal (date/start/end/type presets/color swatches+custom/linked task/notes/delete/done), day nav (prev/today/next/date picker), planned/free/done chips + day fill bar, unscheduled tasks (filter/search, hides tasks already blocked today, next-free-slot scheduling), quick block presets, kind breakdown bars, empty/skeleton/error states, fully responsive for mobile
- [x] Planner navigation (`Planner` screen id/nav item/icon M32), mobile bottom tabs Today/Planner/Todos/Schedule, AI drawer planner prompts, Today Daily plan card with up to 6 blocks and stats
- [x] Journal reminder: `Settings.reminderEnabled`/`reminderTime` (default off/20:00, HH:MM validation, merge/default handling; changing time/enabled resets fired marker), `journal.Service` reminder scanner (`Start`/`Stop` in module, 30 s tick, `CheckReminderAt`), `journal_reminder_fired_date` once-per-day marker, skips days with an existing entry, `journal.Reminder` hook; tests `reminders_test.go`
- [x] Weekly review nudge: `ReportSettings.weeklyNudgeEnabled`/`WeeklyNudgeDay`/`WeeklyNudgeTime` (default off/saturday/17:00, legacy empty fields normalize), analysis scheduler runs `runWeeklyReviewNudge` after reports, `weekly_review_nudge_fired_date` marker, skips weeks with saved `weekly_reviews`, hook emits `ReminderEvent{module:"weekly_review"}` + `analysis:weekly-nudge`; `CheckWeeklyNudgeAt` exposed; tests `weekly_nudge_test.go`
- [x] Notification delivery: `ReminderEvent.message`; desktop `platform_desktop.go` starts Wails `services/notifications` once and sends native notifications (Windows Toast/Linux D-Bus/macOS Notification Center) with title/body/thread; Android `platformNotifyReminder` uses custom message body and background-only `Android.Notify`; journal/weekly hooks wired in `main.go`
- [x] Frontend reminders UI: `<ReminderEvent>` message toast handling, weekly nudge shell banner (Sparkles, title/message/week end, Open weekly review -> wizard, dismiss), Journal header reminder chip + Settings modal reminder card, Updates Schedule weekly review reminder controls, Settings Reminders & nudges card showing dynamic journal/nudge status (habit per-habit), Habit form helper text
- [x] Docs synced (`README`, `USAGE`, `ARCHITECTURE`, `ANDROID` parity/mobile/reminders, `PROGRESS`, `TODO`); checks: full Go tests plain + `sqlite_fts5`, `go vet`, `npm run check`, `npm run build`
- [x] Release binaries rebuilt after M32 from current source (`versionCode` 10): `task windows:build` -> `bin/persona.exe` (20,785,152 bytes, SHA-256 `3267160F9D21A19D2348CBB14ECD3F89D79C1FAFD9BF31B1EE7CBF8C6FD10B62`); `task windows:package` NSIS -> local/untracked `bin/persona-amd64-installer.exe` (9,832,688 bytes, SHA-256 `23DF575064B3028C9BE196F2316463C0C98FD86BE7763FEA77A9BEF4646B9926`); `task android:package:fat` -> `bin/persona.apk` (19,975,766 bytes, versionCode 10, arm64-v8a + x86_64, SHA-256 `7858BC077242B4895EFD3C92A49022FC117497943DCCAAC25B6D7A2965800AD9`), verified with `aapt2 dump badging` (com.persona.app 0.1.0/10, minSdk 21, targetSdk 35, fat libs) and `apksigner verify` (v1/v2, debug cert fallback); Windows portable smoke-tested with temp data dir (`/health` 200, 16 modules including `planner`)

---

### M34 - Google Calendar OAuth two-way sync & CalDAV sync
- [x] Schedule migration v3 `calendar_accounts` (provider google/caldav, book mapping, remote calendar/URL, username, sync enabled, refresh minutes, last sync/error, sync_token/delta_token) and `calendar_event_map` (account/event mapping, remote id/etag/updated, local hash, last sync); device-local tables excluded from Cloud Sync, included in backups, cleared with Schedule data + account passwords deleted with Secrets clear
- [x] Account CRUD `CreateCalendarAccount` / `UpdateCalendarAccount` / `DeleteCalendarAccount` (keep book as local copy or delete local book) / `ListCalendarAccounts` / `SyncCalendarAccount` / `SyncCalendarBook` / `SyncAllCalendarAccounts` / `QueueAccountSyncForBook`; calendar books gain `google`/`caldav` kinds and events in them are editable (`source` google/caldav; ICS stays read-only); account secrets are per-account `calendar_password_<id>` only in `internal/secrets`
- [x] Shared two-way sync engine (`sync.go`): provider interface, event mapping upsert/delete, field sync hash, local-delete orphan propagation with remote delete, incremental tokens, snapshot deletion detection, remote create/update/delete mapping, conflict detection using local `updated_at` vs remote `updated`/`Last-Modified` (newer wins, conflict titles reported; remote-delete vs local-edit recreates remote), If-Match push with conflict fetch/resolve/retry, local creates/updates pushed after remote apply, per-account 60s timeout and last_error recording
- [x] Google provider (`google.go`): OAuth desktop client flow with PKCE S256 + state validation on `127.0.0.1:53682/oauth/google/callback`, offline access/consent, code exchange, userinfo email, token refresh with secret preservation, revoke on disconnect, status without secrets; calendarList; events.list incremental `syncToken` with 410 full resync and pagination; events.create/update/delete/get with `If-Match`; mapping of timed/all-day events, recurring RRULEs, descriptions, locations, popup reminders; native browser open via `platformOpenURL` (desktop Wails BrowserManager, Android OpenURL bridge)
- [x] CalDAV provider (`caldav.go`): PROPFIND discovery chain (current-user-principal, calendar-home-set, Depth 1 calendar collections), RFC 6578 sync-collection REPORT with sync-token + initial sync, 404 tombstones, fallback to PROPFIND Depth 1 listing when unsupported, per-event GET/PUT/DELETE with Basic auth + If-Match/If-None-Match, iCalendar VEVENT build/parse reusing ICS helpers (timed/all-day, RRULE, alarms, categories), Calendar collection URL validation, password storage only in secrets
- [x] Wails `ScheduleService` methods + bindings: calendar accounts, Google OAuth status/start/cancel/disconnect/save client/clear client, Google calendar list, CalDAV discovery, create/update/delete/sync accounts; local event save/delete queues immediate background push for synced books; platform `platformOpenURL` desktop/Android
- [x] Frontend `CalendarManagerModal.svelte`: Google connect flow (client ID/secret fields with secure-storage note + redirect URI, connect/wait polling/reconnect/disconnect, calendar picker with Primary badge, local name/color/interval), CalDAV flow (server/calendar URL, username/password with show/hide, Find calendars picker, direct URL support, add), synced book rows with Two-way/connected badges, last sync/error, sync now, edit connection (name/color/interval/visible/auto-sync, rotate CalDAV password) and disconnect/remove confirm; Schedule screen allows creating events in synced books, sync buttons for synced books, sidebar status; EventDetail displays Google/CalDAV labels
- [x] Tests (`internal/modules/schedule/sync_test.go`): mock Google API full two-way cycle (initial pull incl all-day, local push, remote pull, remote-newer conflict local-wins conflict, local create/delete push, remote delete pull, expired 410 resync, token refresh, secrets-not-in-DB, delete keep-book), Google OAuth client validation/revoke + PKCE loopback flow (state reject, code exchange form, token+email storage), mock CalDAV discovery + two-way cycle (initial sync incl all-day, local PUT, remote GET, conflicts both directions, local create/delete, remote delete, invalid token fallback, legacy PROPFIND fallback, password rotation), all passing plain + `sqlite_fts5`
- [x] Docs synced (`README`, `USAGE`, `ARCHITECTURE`, `ANDROID` parity, `PROGRESS`, `TODO`); checks: full Go tests plain + `sqlite_fts5`, `go vet`, `npm run check`, `npm run build`
- [x] Release binaries rebuilt after M34 from current source (`versionCode` 11): `task windows:build` -> `bin/persona.exe` (21,087,744 bytes, SHA-256 `19208A98089D1D28C856860C1BD87513917FF8E3732ED1E9F2A5AD8389B46E7C`), smoke-tested with temp data dir (`/health` 200, 16 modules); local NSIS build `bin/persona-amd64-installer.exe` (9,932,702 bytes, SHA-256 `3B6791EE9A00565A2614B62BDEA6CC474D010A647E09AE52DADCBF3D0BA10215`, untracked); Android fat APK `bin/persona.apk` (20,168,368 bytes, versionCode 11, arm64-v8a + x86_64, SHA-256 `1B218D16246727CD0F993F93EFA3045F4CBBB0D9D05688B797321350790A78A1`) verified with `aapt2 dump badging` (com.persona.app 0.1.0/11, minSdk 21, targetSdk 35, fat libs) and `apksigner verify` (v1/v2, debug cert fallback)

---

## Later Roadmap

- [ ] Direct Google Drive and Dropbox backup via OAuth
- [x] Google Calendar two-way sync, CalDAV, `.ics` export
- [ ] Optional PIN lock
- [ ] Multi-currency, invoice PDF export, recurring invoices
- [x] Natural-language Quick Capture (`internal/capture`, `Ctrl+Shift+Space`): on-device parser and live preview for todos, events, habits and notes (dates, times, durations, repeats, priorities, tags, reminders), quick-capture service + AI/MCP `capture_quick` tool with undo, responsive modal with example prompts and recent captures, Today/top-bar/mobile entry points, docs and tests
- [ ] Advanced recurrence (RRULE editor polish), richer natural-language parsing (multi-record sentences, @project mentions)
- [ ] Note graph view, richer brainstorm canvas
- [ ] App auto-update, system tray, background reminders
- [ ] Extra modules (journal, OKR/goals, etc.)

---

## Decision Log

| Date | Decision |
|---|---|
| 2026-12-23 | M34: calendar sync accounts/mappings are device-local tables (not in Cloud Sync) while local synced event copies sync/back up normally; credentials never touch the database (Google client id/secret/token + CalDAV password in `internal/secrets`, account rows only store non-secret config) |
| 2026-12-23 | M34: Google OAuth uses user-supplied desktop client with PKCE S256 + state-checked loopback callback `127.0.0.1:53682/oauth/google/callback`, offline access + consent, token refresh preserves refresh token, disconnect revokes best-effort; native browser open goes through `platformOpenURL` (desktop BrowserManager / Android OpenURL) |
| 2026-12-23 | M34: sync conflict policy is newer-wins comparing local `updated_at` to remote `updated` / `Last-Modified`; remote deletion with local edits keeps local and recreates remote; mapping hash excludes local-only color/category; pushes use `If-Match` and resolve 412 by fetching remote |
| 2026-12-23 | M34: Google incremental `syncToken` with 410 full resync; CalDAV RFC 6578 `sync-collection` with fallback to legacy PROPFIND listing and discovery via principal/calendar-home-set; all-day remote windows normalized as exclusive-end midnights; sync runs on a 60s poll when `refresh_minutes` due plus immediate best-effort push after local event saves |
| 2026-12-23 | Release after M34: `versionCode` 11; `bin/persona.exe` 21,087,744 bytes SHA-256 `19208A98089D1D28C856860C1BD87513917FF8E3732ED1E9F2A5AD8389B46E7C`; `bin/persona.apk` 20,168,368 bytes fat arm64+x86_64 SHA-256 `1B218D16246727CD0F993F93EFA3045F4CBBB0D9D05688B797321350790A78A1`; local NSIS `bin/persona-amd64-installer.exe` 9,932,702 bytes SHA-256 `3B6791EE9A00565A2614B62BDEA6CC474D010A647E09AE52DADCBF3D0BA10215` (untracked) |
| 2026-12-23 | M32: planner blocks are minute-based (0..1440) with no overlaps allowed; validations clamp edges and reject <5 min; linked task completion is bidirectional through `TaskDirectory`; `task_id=0` means unlinked and sync spec treats it as optional ref |
| 2026-12-23 | M32: planner timeline uses 1 px per minute (60 px per hour), 15-min snap for drag/resize/create; blocks can be edited precisely via modal (5-min minimum); drag/resize conflicts show a toast and reload server truth |
| 2026-12-23 | M32: journal + weekly review reminders are opt-in, fire at most once per day via fired-date setting markers, skip already-written journal days / already-saved review weeks; weekly nudge also emits `analysis:weekly-nudge` and opens wizard from a dismissible shell banner |
| 2026-12-23 | M32: desktop native notifications use Wails `services/notifications` started once in `platform_desktop.go` (not registered in shared `Services` so Android never compiles desktop notification code); Android continues using `application.Android.Notify` only while backgrounded |
| 2026-12-23 | Release after M32: `versionCode` 10; `bin/persona.exe` 20,785,152 bytes SHA-256 `3267160F9D21A19D2348CBB14ECD3F89D79C1FAFD9BF31B1EE7CBF8C6FD10B62`; `bin/persona.apk` 19,975,766 bytes fat arm64+x86_64 SHA-256 `7858BC077242B4895EFD3C92A49022FC117497943DCCAAC25B6D7A2965800AD9`; local NSIS `bin/persona-amd64-installer.exe` 9,832,688 bytes SHA-256 `23DF575064B3028C9BE196F2316463C0C98FD86BE7763FEA77A9BEF4646B9926` (untracked) |
| 2026-12-17 | Stack: Go + Wails v3 + SQLite + Svelte 5 + TS + Tailwind v4 (same as KeyRoute) |
| 2026-12-17 | Look: KeyRoute design language, new indigo accent |
| 2026-12-17 | V1 order: all modules basic first, then deepen; Projects/Kanban/Todos first |
| 2026-12-17 | AI actions ask approval, auto-approve switch per chat, deletes always ask |
| 2026-12-17 | AI providers: OpenAI-compatible settings + KeyRoute preset |
| 2026-12-17 | MCP: both client and server; local server port 11436 with token |
| 2026-12-17 | Backup: folder zip (db + attachments + manifest) first; Drive/Dropbox API later |
| 2026-12-17 | Notes: Markdown in DB, `.md` import/export |
| 2026-12-17 | Calendar: local books + read-only ICS first; Google two-way sync later |
| 2026-12-17 | Business, habit features and analysis scope confirmed with user |
| 2026-12-17 | No login; keys in OS keychain; PIN lock later |
| 2026-12-17 | Targets: Linux `.deb` + AppImage; Windows portable `.exe` + NSIS installer |
| 2026-12-17 | M1 built: Linux build uses Wails `gtk3` tag (machine has GTK3 + WebKit2GTK 4.1);/icons from `build/appicon.png` |
| 2026-12-17 | M2: one unified `tasks` table for standalone todos and project board cards; empty string / id 0 mean "none" |
| 2026-12-17 | M2: board rules — moving into a done column completes the task, completing moves the card to the done column, reopening returns it to the first column; repeating tasks spawn the next occurrence |
| 2026-12-17 | M2: modules stay decoupled — projects calls `todos` through `CardStore`, todos calls `projects` through `ProjectDirectory`; tags and activity use core helpers |
| 2026-12-17 | M2: reminders are scanned every 20 s and shown as an in-app toast (`reminder:fired`); board columns shrink to fit four across at 1360 px, "Add column" sits in the board toolbar |
| 2026-12-17 | M3: one `habit_logs` row per habit per day (unique `habit_id,date`); avoid habits store value 1 = stayed clean, 0 = slipped; check/weekly succeed at value ≥ 1, count/duration at value ≥ target |
| 2026-12-17 | M3: streaks — today's unfinished or partial log does not break a streak; scheduled past days without a success break it; avoid days without a log count as clean; weekly habits use Mon–Sun weeks and the open week does not break it |
| 2026-12-17 | M3: habit reminders scan every 30 s and fire once per day (`reminder_fired_date`) only when the habit is not done that day; shown as an in-app toast until the habit is checked in |
| 2026-12-17 | M3: month heatmap cells capped at 420 px width; screen scroll resets to the top on route, project or habit change; modal panel caps at 90 vh and scrolls inside |
| 2026-12-17 | M4: notes store Markdown in SQLite; FTS5 index is created lazily with triggers and falls back to `LIKE` search when the `sqlite_fts5` build tag is absent |
| 2026-12-17 | M4: wiki links `[[Title]]` are stored unresolved by title and resolved on save/create/rename; backlinks merge wiki links with entity links (projects, tasks, notes) |
| 2026-12-17 | M4: attachments live under `<dataDir>/attachments/notes/` (max 25 MB each) through the core `attachments` table; Markdown exports go to `<dataDir>/exports/` |
| 2026-12-17 | M4: brainstorm cards store text, color and x/y (0..20000); convert creates a note, task or project via small module interfaces — skill conversion reports "available in M5" until Skills exists |
| 2026-12-17 | M4: Markdown preview uses `marked` + DOMPurify with `[[Wiki]]` links rendered outside code fences; autosave debounces editor changes and flushes before switching or closing |
| 2026-12-17 | M5: progress logs store the effective clamped delta (0..100) and update the skill inside one transaction; deleting a log reverses its effective delta; archived skills reject new logs until restored |
| 2026-12-17 | M5: certificate attachments reuse the core `attachments` table (`owner_module='skills'`) under `<dataDir>/attachments/skills/`, limited to images/PDF up to 25 MB; expiry is flagged 30 days ahead and files are cleaned on replace/remove/certificate/skill delete |
| 2026-12-17 | M5: brainstorm idea → skill conversion is wired through `notes.SkillCreator` to `skills.Service.CreateSkillFromIdea`; converted skill chips open the skill detail |
| 2026-12-17 | M5: Skills deliberately omits AI quick actions (learning path / next steps) until M8 provides the shared AI workspace |
| 2026-12-17 | M6: schedule owns `calendar_books`, `ics_subscriptions`, `events`, `event_links` and `event_reminder_fires`; a "Personal" local book is seeded on first migration; ICS books hold read-only events |
| 2026-12-17 | M6: repeat rules stored as canonical RRULE (`FREQ`, `INTERVAL`, `BYDAY` for weekly, `COUNT`/`UNTIL`) plus normalized `rrule_until`; views query a range and the backend expands occurrences server-side; edits apply to the whole series |
| 2026-12-17 | M6: reminders scan every 30 s, skip occurrences that ended over an hour ago, and fire once per occurrence + minutes; changing start/end/repeat/reminders resets fired state, title-only edits do not |
| 2026-12-17 | M6: ICS sync uses ETag/If-None-Match, a 20 s timeout and 10 MB cap, updates retained UIDs in place, deletes removed UIDs, and stores `last_error` without discarding cached events; hidden books are excluded from range queries unless `includeHidden` is set |
| 2026-12-17 | M6: event links (projects, todos, notes, skills, business) resolve labels through an app-level `LinkDirectory`; Schedule has Month/Week/Day/Agenda plus a calendar sidebar/manager, and Today shows today's events from `TodayView.Events` |
| 2026-12-17 | M7: business owns `clients`, `deal_stages`, `deals`, `products`, `invoices`, `invoice_items`, `payments`, `money_categories`, `money_entries`, `time_entries`; six pipeline stages seeded (Lead, Contacted, Proposal, Negotiation, Won, Lost) |
| 2026-12-17 | M7: invoice status is stored as base (`draft`, `sent`, `void`) and computed on read as `paid`, `partially_paid` or `overdue` from payments and due date; invoice numbers auto-increment per issue year (`INV-YYYY-NNNN`) |
| 2026-12-17 | M7: money entries store REAL amounts rounded to 2 decimals in Go; revenue/expenses come from money entries only, invoice payments are tracked separately so nothing is counted twice |
| 2026-12-17 | M7: receipts reuse the core `attachments` table (`owner_module='business_money'`) under `<dataDir>/attachments/business/`, images and PDF only up to 25 MB; time tracking allows one running timer at a time |
| 2026-12-17 | M7: deleting a client keeps deals, invoices, money and time rows and clears their client link; deleting a deal stage is refused while it still holds deals; uncategorized money entries are allowed |
| 2026-12-17 | M8: providers, models, chat sessions, messages and `audit_log` live in `internal/ai` (module name `ai`); API keys go to the OS keychain via `go-keyring` under `persona` / `ai_provider_<id>`, with a local `secrets.fallback` file (mode 0600) only when the keychain fails; keys never enter the DB, logs or backups |
| 2026-12-17 | M8: chat uses the OpenAI-compatible `/chat/completions` SSE stream with a non-stream JSON fallback; tool calls are replayed to the model with `tool_calls_json` and `tool_call_id`; one turn is limited by the `ai_max_steps` setting (default 8) |
| 2026-12-17 | M8: one shared tool registry (`internal/ai.Registry`, filled in `internal/app/tools.go`) holds ~50 read/write/delete tools for all seven modules; read tools run at once, write tools ask unless the chat has `auto_approve`, delete tools always ask |
| 2026-12-17 | M8: every tool call is written to `audit_log` with args, before/after JSON and status (`ok`, `rejected`, `error`); undo applies the tool's inverse (create → delete, update → restore snapshot, delete → re-create from snapshot). Limit: undo of a delete creates a record with a new id, and undo does not warn on later manual edits |
| 2026-12-17 | M8: tool updates merge only the supplied fields over the current record, so the model can send partial updates; write/delete tool results emit `persona:changed` for the tool's real module so open screens reload |
| 2026-12-17 | M8: UI has the AI screen (Chat / Providers / Activity & tools tabs), the Ctrl+J quick-action drawer with per-screen prompts, and inline approval cards in the chat panel; `ai:delta`, `ai:done`, `ai:tool`, `ai:approval`, `ai:providers`, `ai:sessions`, `ai:audit` events drive the UI |
| 2026-12-17 | M9: local MCP server is Streamable HTTP (POST `/mcp`, JSON-RPC `initialize`, `tools/list`, `tools/call`, `ping`) on the existing 127.0.0.1:11436 server; bearer token (`mcp_token`, 64 hex chars) lives in the keychain/fallback store, generated on first start, rotatable; `mcp_enabled` and `mcp_readonly` settings block the endpoint and block/hide write+delete tools |
| 2026-12-17 | M9: MCP server uses the same `internal/ai.Registry`; calls run through `ai.Service.Invoke` (actor `mcp`) so every call is in `audit_log` with before/after snapshots and can be undone; blocked read-only calls are logged in `mcp_call_log` only |
| 2026-12-17 | M9: MCP client supports `http` (Streamable HTTP, session header, JSON or SSE response) and `stdio` (newline-delimited JSON, env, cwd, 30 s timeout); tools are discovered into `mcp_server_tools` with `readOnlyHint` mapping to read vs write kind |
| 2026-12-17 | M9: enabled tools of enabled client servers are registered in the shared registry as `mcp_<server>_<tool>` via `Registry.ReplaceModule("mcp", …)`; client writes need chat approval, reads run at once, client calls are logged in `mcp_call_log` (source `client`), external tools have no undo |
| 2026-12-17 | M9: UI adds the MCP & Tools screen with Server (on/off, read-only, URL/token copy, rotate, client config snippets for `mcpServers` and OpenCode), Client (servers, test, discover, per-tool enable, edit/delete) and Call log tabs; `mcp:servers`, `mcp:calls` and `ai:tools` events refresh the UI |
| 2026-12-17 | M10: `internal/analysis` (module `analysis`) reads the other modules' tables read-only for cross-module analysis; ranges: 7d, 30d, 90d, this month, this year, all time, custom; task flow is weekly (up to 52 weeks), money series are monthly (up to 12 months), habit heatmap shows up to the last 120 days |
| 2026-12-17 | M10: reports (`reports` table, unique `kind + period_start`) store stats JSON, currency and an optional AI summary; regenerating updates the same row and keeps the old summary unless a new AI summary is written; AI summary uses `ai.Service.Complete` (default provider, no tools); a summary error keeps the saved report |
| 2026-12-17 | M10: report scheduler runs every 30 s while Persona is running; settings `report_daily_enabled` (on), `report_daily_time` (21:00), `report_weekly_enabled` (on), `report_weekly_time` (18:00), `report_weekly_day` (sunday), `report_auto_ai` (off); a missed report is created on the next check after its time; each period gets one report |
| 2026-12-17 | M10: Markdown export writes `exports/update-<kind>-<periodStart>.md` in the data folder; the Analysis screen shows KPI cards, task flow bars, monthly money bars, habit heatmap, project progress, business totals, skill bars and a time donut using plain CSS/SVG (no chart library); the Updates screen has Generate now, Schedule and the report timeline with Markdown export |
| 2026-12-17 | M11: `internal/backup` (module `backup`) writes `persona-backup-YYYYMMDD-HHmmss.zip` with `manifest.json` (app version, schema version = applied migration count, created time, row counts per module, attachment count, SHA-256 of `persona.db`), a `VACUUM INTO` snapshot `persona.db`, `attachments/` and non-secret `settings.json` (keys containing token/secret/password/api_key/etc. are excluded); zip is saved through the `Target` (BackupTarget) interface; the folder target writes through a temp file and rename |
| 2026-12-17 | M11: settings `backup_folder`, `backup_schedule` (off/on_start/daily/weekly), `backup_time` (10:00), `backup_weekday` (sunday), `backup_retention` (10, 1..100), `backup_last_at`; scheduler checks every 60 s; on_start backs up when the last backup is missing or older than 24 h; daily/weekly back up once per day/week after the set local time; retention deletes only older `persona-backup-` zips, never safety backups or other files |
| 2026-12-17 | M11: restore validates zip paths (no zip-slip), manifest, database SHA-256 and schema version (newer schema refused before any change), makes a `persona-safety-YYYYMMDD-HHmmss.zip` first (configured folder, else `<dataDir>/backups`), then swaps the DB (atomic copy + WAL/SHM clear + reopen on the same Store), runs module migrations, replaces attachments and settings; restore of a backup with no folder setting uses the restored settings; the UI reloads after restore |
| 2026-12-17 | M11: folder picker uses the native Wails v3 OpenFile dialog (directories only for the backup folder, `*.zip` filter for restore) and stores the absolute path; notes Markdown export reuses `notes.Service.ExportAllMarkdown()` (zip in `<dataDir>/exports/`); Backup screen has folder card, schedule card, notes export card, backup list with Restore, restore-from-file, manifest confirmation dialog with data-replaced warning, and backup contents summary |
| 2026-12-17 | M12: Settings screen replaces the last placeholder: General (`profile_name`, `timezone`, `week_start`, `currency`), Appearance, Local server, Data folder info, keyboard shortcuts table and About; `AppService.SetSetting` validates `week_start` (monday/sunday), `currency` (3-letter code, uppercased) and `mcp_port` (1024–65535) |
| 2026-12-17 | M12: global `/` shortcut opens the command palette when focus is not in a field; `Ctrl+K`, `Ctrl+J`, `Esc`, arrows and Enter stay; shortcuts listed in Settings and `docs/USAGE.md` |
| 2026-12-17 | M12: `internal/server` health and shutdown tests added; `Taskfile.yml` `test` runs plain + `sqlite_fts5` Go tests and `svelte-check` + frontend build |
| 2026-12-17 | M12: Windows portable `bin/persona.exe` built with syso resources and `production,sqlite_fts5`; NSIS `project.nsi` set to per-user install (`WAILS_INSTALL_SCOPE "user"`); `docs/RELEASE.md` covers Windows portable/NSIS and Linux deb/AppImage commands (those packages were not built on this Windows host) |
| 2026-12-17 | M12: `README.md` and `docs/USAGE.md` written for v1 (features, build, data locations, every screen, AI, MCP, backup/restore, troubleshooting) |
| 2026-12-19 | M13 Android: Wails v3 native Android host in `build/android` loads the same `main.go`/`internal/**`/`frontend/**` code as `libwails.so`; no Android fork of modules, sync, backup or screens |
| 2026-12-19 | M13 Android: application ID `com.persona.app`, Java/Wails host package stays `com.wails.app` (JNI symbols), label `Persona`, version aligned with desktop; root `main_android.go` registers `main` with `application.RegisterAndroidMain` |
| 2026-12-19 | M13 Android: app sandbox data dir `filesDir/Persona`; Keystore-backed `application.Mobile.Secure*` secrets with shared fallback; SAF open-file picker for restore; backup folder defaults to `<dataDir>/backups` |
| 2026-12-19 | M13 Android: auto-sync uses shared scheduler + `WailsForegroundService` (`dataSync`) while enabled/auto/configured; foreground/background lifecycle tracked via Wails Android activity events; background reminders post local notifications |
| 2026-12-19 | M13 Android: responsive UI switches below 900px to a slide-over navigation drawer, compact top bar and bottom navigation (Today/Todos/Schedule/Notes/More); safe areas and dialogs adapted; desktop layout preserved |
| 2026-12-19 | M13 Android: backup/restore staging temp dirs moved from process temp (`/data/local/tmp`, unwritable on Android) to `<dataDir>/persona-backup-*` / `<dataDir>/persona-restore-*`; fixes "Backup now" and restore on Android for all platforms |
| 2026-12-19 | M13 Android: `androidtool` provides cross-platform NDK/Gradle/adb/emulator helpers; `android:package` builds arm64 APK, `android:package:fat` builds arm64+x86_64, `android:bundle` builds AAB; release signing uses `ANDROID_KEYSTORE_*` or debug keystore fallback; installs use `adb install -r` to preserve app data |
| 2026-12-19 | M13 Android: mobile QC fixes in shared UI — Notes single-pane library/list/editor with back controls; whiteboard editor `h-dvh` compact header, right-overlay inspector/backdrop, viewport-constrained tool panels, hidden minimap; `PageHeader` wrapping and stacked project/habit/skill detail headers; reactive `isMobileViewport()` breakpoint helper |
| 2026-12-19 | M13 Android: system back via shared handler stack (`frontend/src/lib/back.svelte.ts`) + cancelable `persona:back` event dispatched by `MainActivity` `OnBackPressedCallback`; closes modals/drawers/Notes panes/whiteboard editor state/detail views before falling back to WebView history or finish |
| 2026-12-19 | M13 Android: final fat APK `bin/persona.apk` (19,098,186 bytes, `com.persona.app` 0.1.0, arm64-v8a + x86_64) verified with `aapt2`/`apksigner`; emulator QC verified mobile screen sweep, Notes persistence, whiteboard shape persistence across force-stop, hardware back behavior, and SAF restore from a real zip in `Download/` through confirmation/safety backup/restore/reload; SHA-256 `63b327846db84bb6a18a6ed61ae7e8c1b7e84dd6949574945a227f1c6ac37b4b` |
| 2026-12-18 | M12 packaging: `.github/workflows/desktop-packages.yml` builds Windows portable + NSIS installer and Linux binary + `.deb` + AppImage on GitHub-hosted runners (manual dispatch and `v*` tags); Linux CI installs GTK3/WebKit2GTK 4.1 dev packages before installing Wails CLI (`-tags gtk3`), then runs `dpkg-deb` metadata checks, AppImage extraction, and an `xvfb-run` `/health` smoke test; artifacts include SHA-256 checksum files |
| 2026-12-18 | M12 packaging fixes: Linux build outputs are `bin/persona.deb` and `bin/persona-x86_64.AppImage`; Windows CI resolves `makensis` into `PATH` explicitly; `.gitignore` credential rules are anchored to `/secrets/` and `/.secrets/` so `internal/secrets` is tracked (commit `efca576`) |
| 2026-12-18 | M12 packaging verified (CI run `50404391001` @ `67d151a`): Windows `persona.exe` 17,918,464 bytes SHA-256 `71034198038e5f32212961a10bc1a28d5b5ce504e3b2306cbf0f459371461274` (local `/health` ok, 13 modules); `persona-amd64-installer.exe` 8,759,350 bytes SHA-256 `e7e30d9ea44ffb2a3cabb1729aa4c47eeb98f97a89ccff7022efef2c3a5eadea` ProductVersion/FileVersion 0.1.0, silent per-user install + uninstall verified; Linux `persona` 17,401,176 bytes SHA-256 `3f0b8059f6d84152eb67ef46e070b4887a5f009fe178656163a856fa039fb96c`; `persona.deb` 7,015,106 bytes SHA-256 `d2960fbda0c21371c8746db6b8cfde22056854a9bca37d7bc00252a3f97c1bf6` (persona 0.1.0 amd64, Depends `libgtk-3-0, libwebkit2gtk-4.1-0`); `persona-x86_64.AppImage` 80,194,040 bytes SHA-256 `901e9387c81cfbbad37d9f726898dc3e4f810879259c4b32c477f43caafd43bd` (extraction verified); Linux `/health` smoke test returned `status: ok` |
| 2026-12-19 | Security audit: Android WebView bridge no longer uses `addJavascriptInterface`; document-start shim forwards through `WebViewCompat.addWebMessageListener` scoped to `https://wails.localhost`/main frame with size caps. Main-frame navigation only keeps the app origin; validated `http`/`https` links open in the system browser and other schemes are blocked. Unused permissions (camera/location/biometric), camera queries, FileProvider and biometric dependency removed; logs/notification text sanitized; SAF/cache copies capped and cleaned. CORS restricted and `nosniff` enabled. |
| 2026-12-19 | Security audit: shared CSP added (`frontend/index.html`); PDF previews use sandboxed no-referrer `data:` iframes; Markdown video iframes sandboxed with referrer policy; whiteboard embeds accept only public `https://` URLs and drop `allow-same-origin`; all external links use `noopener noreferrer`. Restore rejects symlink/large/zip-bomb archives (10k entries, 2 GB/entry, 8 GB total, ratio 200 above 8 MB) with bounded extraction and checksum recheck. |
| 2026-12-19 | Security audit: local HTTP/MCP server is disabled on Android via `LocalServerSupported() == false` + `server.Options.Disabled`; `/mcp` is not mounted, MCP status reports `Available=false` and hides URL/token, and UI shows an unavailable state. Desktop keeps `127.0.0.1:11436` and existing MCP behavior. |
| 2026-12-19 | Mobile pixel-perfect pass: shared UI touch targets at least 32 px, mobile-visible hover actions, wrapping toasts with on-screen Dismiss, wrapping whiteboard editor header with labeled inspector controls, Notes library rows/actions, habit mood chips, project tag suggestions, inline inputs, and explicit aria labels; canvas content still scales with whiteboard zoom |
| 2026-12-19 | SQLite single-connection deadlock fix: business money/time and whiteboards services hydrate related labels only after closing the primary `rows`, preventing nested queries from blocking on `SetMaxOpenConns(1)`; regression tests added for both modules |
| 2026-12-23 | Release binaries rebuilt after M28: `versionCode` 6; `bin/persona.exe` 19,706,368 bytes SHA-256 `E96464CC735B49EB243C4B782AC27C8EA0D3139138638EB66AE1D7A38C1E000A`; `bin/persona-amd64-installer.exe` 9,451,894 bytes SHA-256 `723A99E71FC0CBB98F40CE7734F4F77BABBD13118D426E42C2E43AA87967776A`; `bin/persona.apk` 19,612,124 bytes (fat arm64+x86_64) SHA-256 `063A7C41A0835A447267F074A7F43C7D5466C9D98A6A8FF90E088EC1C6BDF22C`; APK verified with aapt2 (com.persona.app 0.1.0/6) and apksigner; all contain M26–M28 plus earlier features. |
| 2026-12-23 | M30: note templates store tags as JSON; 7 built-ins seeded in notes migration v2 with built_in=1 and protected from edit/delete (duplicate to customize); custom templates use a case-insensitive unique name and sync via `note_templates` spec (built-ins are local presets with CanSync=false) |
| 2026-12-23 | M30: Obsidian vaults/mappings are device-local (`obsidian_vaults`, `obsidian_files` not in Cloud Sync table order; included in backups/clear). Sync detects changes via SHA-256 of normalized LF content + last title/note hash, preserves folder paths in mappings, matches Obsidian renames by old hash or title, and when both sides changed to identical content/title does not count a conflict; real conflicts use newer-wins comparing note `updated_at` to file mod time and report conflicting titles; vault path validation rejects traversal/absolute escapes, symlinks are skipped, writes are atomic temp+rename, max 5000 files and 2 MB per note |
| 2026-12-23 | M30: wiki link targets are normalized (alias after `|`, heading/block after `#`/`^`, `.md` suffix, folder prefix to basename, skip image/PDF/audio/video/canvas embeds); unresolved targets become synthetic negative-ID graph nodes with dashed UI edges; note-to-note entity links join the graph as dotted edges; graph stats add notes/missing/unresolvedLinks/entityLinks/backlinks/hub and the client layout uses spatial-hash repulsion for large graphs |
| 2026-12-23 | M29: Analysis correlations pair daily series over at most the last 180 days of the selected range and require at least 5 overlapping days with non-zero variance; they are descriptive only (UI states correlation is not causation) |
| 2026-12-23 | M29: habit analytics join only active habits, load date/value columns up to today, skip archived logs, use binary-search date ranges for counts and walk logged dates for streaks; avoid habits treat `habit_slips` (plus legacy `habit_logs.value < 1`) as slip days, fixing avoid completion/streak accuracy |
| 2026-12-23 | M29: journal/energy forecasts use least-squares linear fit over >= 3 dated values, clamp mood/energy to 1-5 and show a 7-day projection; habit forecasts use weekly completion rates (capped to ~52 weeks) clamped 0-100; goal projections derive velocity from progress since start and cap projections beyond 10 years |
| 2026-12-23 | M31 Android share/widget native bridge uses a headless JNI export (`PersonaNative.widgetSnapshot/widgetAction`) implemented in root cgo files; loading `libwails.so` runs the Go runtime but not the Wails UI, and opens the same SQLite store through shared `internal/app` snapshot/action helpers. Share payloads persist to `Persona/pending_share.json` and are consumed once by `AppService.ConsumeSharedContent`; widget providers stay `exported=false`, actions validate record IDs, and refreshes/actions run off the main thread via a single daemon executor. Widget heights come from `OPTION_APPWIDGET_MIN/MAX_HEIGHT` to choose 1–7 adaptive rows |
| 2026-12-23 | M29: analysis results are cached in memory keyed by preset/from/to/today plus `Store.DataVersion()` (`SELECT total_changes()` on the single connection + reopen epoch); any write or restore invalidates automatically; SQLite connection uses 16 MB cache + memory temp store + 128 MB mmap and new covering indexes owned by the respective modules |
| 2026-12-28 | M28: Journal settings are a JSON document in settings (`journal_settings`) merged over defaults so empty labels/prompts normalize safely; booleans honor explicit false; autosave timer resets on edits and respects 1-30s clamp; existing entries remain valid when sections are hidden because backend fields stay unchanged (empty values saved) |
| 2026-12-23 | M26: AI memory/RAG live in the ai module; `note_embeddings` stores float32 vectors as JSON with model/dim/content SHA-256; indexing batches 8 notes with 6000-rune cap, skips unchanged hashes, deletes embeddings for notes no longer active; semantic search compares cosine similarity for the configured model then falls back to notes keyword search with a warning; embeddings only use explicit user-configured provider/model and never log keys/vectors |
| 2026-12-23 | M27: desktop tray/hotkey/autostart use Wails v3 native managers in `//go:build !android` files; Android parity provides no-op stubs and reports `Desktop=false`; update check queries the public GitHub Releases API with 12s timeout, 1 MB cap, HTTPS-only links, and only surfaces release/download URLs for browser opening (no silent install) |
| 2026-12-23 | M25: Analysis reads journal and goals tables read-only like other cross-module aggregations; journal averages ignore unset values (0), goals progress is recalculated from milestones when present, and Updates report stats JSON gains optional fields without changing existing stored reports (older reports decode with zero defaults) |
| 2026-12-23 | Release: Android `versionCode` bumped to 5; Windows portable `bin/persona.exe` and fat `bin/persona.apk` rebuilt from current source (all M14–M25 features) and committed under `bin/`. External-credential/platform backlog tracked in `docs/TODO.md` (multi-currency, Google/CalDAV sync, AI RAG/memory, tray/auto-update/Android widgets). |
| 2026-12-23 | M24: ICS import reuses the feed parser, keeps original UIDs so re-imports update the same local events, writes through a transaction after normalizing each event, caps 10 MB and 5000 events, never imports into read-only ICS books, and reports skipped invalid blocks; Quick Capture goals reuse target dates/tags and delegate creation/deletion to the goals service with undo + proper `goals` change event |
| 2026-12-23 | M23: recurring invoice series are rooted on invoices with `recurrence_parent_id` NULL; only roots generate on `ListInvoices` catch-up (children never generate), each generated draft copies lines/tax/discount/notes/due-date offset with automatic number, root `recurrence_next` advances, next date past `recurrence_end` clears the root series; generation is capped (60/root, 200/run) and uses sequential service calls to stay single-connection safe |
| 2026-12-23 | M22: CSV exports call existing invoice/money list methods with the user's filter so exported rows match the visible filtered list; CSV uses UTF-8 BOM for spreadsheet apps, RFC 4180 quotes and doubles embedded quotes, escapes commas/newlines, writes CRLF and timestamped files in the shared exports folder |
| 2026-12-23 | M21: Note graph uses only the notes module tables (`notes`, `notebooks`, `note_links`) with two sequential queries (nodes, then edges) to avoid nested single-connection queries; only active notes and resolved non-self wiki links become nodes/edges; UI computes a deterministic force layout client-side with no external graph library |
| 2026-12-23 | M20: Goals owns `goals` and `goal_milestones`; effective progress is derived from completed milestones when any exist (all done sets status completed, reopening re-activates), otherwise manual `progress` applies; completed status normalizes progress to 100; summary computes active/completed/paused/archived, 30-day due-soon, overdue, average active progress and category breakdown from ListGoals |
| 2026-12-23 | M19: invoice HTML export escapes every user-controlled string, embeds CSP `default-src 'none'; style-src 'unsafe-inline'`, contains zero script tags or remote resources, uses print CSS and writes to the shared exports folder; journal Markdown export uses the module's own `ListEntries` (no cross-module SQL) and writes timestamped files |
| 2026-12-23 | M18: universal search lives in the app layer and only calls module services (never cross-module SQL); results are capped per module (5) and overall (limit 20 default, 50 max), blank queries return an empty list immediately; command palette runs it with a 180ms debounce for 2+ characters and ignores stale responses via a request sequence |
| 2026-12-23 | M17: ICS export builds RFC 5545 lines with CRLF, escapes `\\ ; , newline`, folds at 75 octets without splitting UTF-8 runes, writes all-day dates from local day boundaries, emits UTC times for timed events, includes RRULE/VALARM; `bookID=0` exports all local events while a book id exports that calendar including subscribed feeds |
| 2026-12-23 | M17: calendar exports go to `<dataDir>/exports/persona-*.ics` like notes exports (no platform path differences; works on Android sandbox); AI provider presets are UI-only fills of the OpenAI-compatible base URL so no backend credential handling changes |
| 2026-12-23 | M16: App lock is a UI screen lock, not database encryption; PIN hashed with PBKDF2-HMAC-SHA256 + 16-byte random salt, stored only in `internal/secrets` (`app_lock`, JSON v1 with bound iterations) so backups and Cloud Sync never contain it; wrong attempts rate-limited in memory (5 attempts → 30s lockout), constant-time compare, weak PINs rejected |
| 2026-12-23 | M16: lock state lives in Runtime (starts locked whenever the secret exists; unlock state resets on restart); frontend hides the entire shell until `lock.status` loads and while locked, so shortcuts/overlays cannot open behind the lock screen; idle auto-lock resets on pointer/key/wheel/touch, manual lock via `Ctrl+Shift+L`, sidebar, palette or Settings |
| 2026-12-23 | M15: Journal is a full module with one entry per date (`entry_date` unique); `SaveEntry` with ID 0 upserts by date so quick daily saving never duplicates; mood and energy are 0 (unset) or 1–5; a completely empty entry is rejected; current streak counts back from today or yesterday when today is still open |
| 2026-12-23 | M15: journal entries sync as `journal_entries` with natural key `journal|<date>` and tag links resolve `journal` to `journal_entries`; backup counts include the module; Clear data has a Journal category; single-connection stores hydrate tags after closing result rows |
| 2026-12-23 | M15: Today's `TodayView` includes optional today's journal entry; frontend shows a Daily journal card; AI/MCP journal save/delete tools record snapshots so undo restores the previous entry or deletes a newly created one |
| 2026-12-23 | M14: Quick Capture lives in `internal/capture` (no new tables); one deterministic parser builds a `Parsed` preview and `Service.Create` delegates to the todos/habits/notes/schedule services; book resolution picks the first visible local calendar, creating `Personal` only if none exists |
| 2026-12-23 | M14: parser is regex-based and offline (RE2, no network); extraction order is kind prefix/probe → tags/priority → repeats/reminders/relative times → duration → dates/periods → clock times; events default to all-day or smart times (`lunch` 12:00, `dinner` 18:30), habit hints infer duration/weekly targets, and notes split title/body on the first newline |
| 2026-12-23 | M14: `capture_quick` is a write tool (`module=capture`) with undo deleting the created record; `capture.Service` owns the changed hook so UI refreshes use the real module (`todos`/`schedule`/`habits`/`notes`) even when AI or MCP invokes capture |
| 2026-12-23 | M14: Quick Capture UI is a shared overlay (`QuickCapture.svelte`) opened from `Ctrl+Shift+Space`, desktop top bar, Android ⚡ top-bar button, Today header, and command palette; live preview debounces `Preview`, recent captures stay in localStorage only, and no platform-specific code is needed |
| 2026-12-19 | Published ready-to-use release distributables in `bin/` (tracked exceptions in `.gitignore`): `persona.apk` (fat arm64-x86_64 release), `persona.exe` (Windows portable), and `persona.deb` once built; other build output remains ignored |
