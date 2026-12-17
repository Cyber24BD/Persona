# Progress Tracker

Project: **Persona — AI Personal Management Software**
Last updated: 2026-12-17

---

## Current Status

**Phase:** M6 complete — ready to begin M7 (Business)
**Code written:** Yes (app shell, Projects + Kanban boards, Todos, Habits, Notes & Brainstorm, Skills, Schedule, real Today data)

---

## Milestones

### M0 — Planning & docs
- [x] Ask product and technical questions and confirm choices
- [x] Write `docs/PLAN.md`
- [x] Write `docs/ARCHITECTURE.md`
- [x] Write `docs/DESIGN.md`
- [x] Create this progress tracker
- [ ] Initialise git repository (waiting for user confirm)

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
- [ ] Clients & contacts
- [ ] Deals pipeline kanban with editable stages
- [ ] Products & services
- [ ] Invoices, line items, payments, status logic
- [ ] Money entries and categories
- [ ] Time tracking (timer + manual), billable totals
- [ ] Business overview

### M8 — AI workspace
- [ ] Provider settings, keychain storage, model fetch, KeyRoute preset
- [ ] Chat with streaming, sessions, model picker, stop/regenerate
- [ ] Tool registry filled from all modules
- [ ] Approval flow, auto-approve switch, delete-always-asks rule
- [ ] Audit log and undo
- [ ] Quick actions per screen, AI drawer, screen context

### M9 — MCP
- [ ] MCP server on port 11436 with token auth, read-only mode, snippets, call log
- [ ] MCP client (stdio + http), tool discovery, per-tool enable
- [ ] Same tool registry for AI and MCP

### M10 — Analysis & Updates
- [ ] Analysis screen with date range and cross-module charts
- [ ] Daily/weekly reports with stats + optional AI summary
- [ ] Report scheduler, timeline, Markdown export

### M11 — Backup & Data
- [ ] Zip backup (manifest, DB snapshot, attachments, non-secret settings)
- [ ] Folder picker, manual/scheduled backup, retention
- [ ] Restore with validation and safety backup
- [ ] Notes `.md` export
- [ ] `BackupTarget` interface for Drive/Dropbox modules

### M12 — Polish, QA, packaging
- [ ] Deepen each module; empty/loading/error states; keyboard shortcuts
- [ ] Go tests + `svelte-check`
- [ ] Linux `.deb` + AppImage
- [ ] Windows portable `.exe` + NSIS installer
- [ ] README, usage guide, release checklist

---

## Later Roadmap

- [ ] Android APK (headless server + WebView wrapper; mobile layout)
- [ ] Direct Google Drive and Dropbox backup via OAuth
- [ ] Google Calendar two-way sync, CalDAV, `.ics` export
- [ ] Optional PIN lock
- [ ] Multi-currency, invoice PDF export, recurring invoices
- [ ] Advanced recurrence, natural-language quick add
- [ ] Note graph view, richer brainstorm canvas
- [ ] App auto-update, system tray, background reminders
- [ ] Extra modules (journal, OKR/goals, etc.)

---

## Decision Log

| Date | Decision |
|---|---|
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
