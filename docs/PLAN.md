# Persona — AI Personal Management Software

Status: **V1 + Android implemented** — see `docs/PROGRESS.md` for the current status and `docs/RELEASE.md` for packaging and release steps.

Folder: `Project-Manager` · Go module: `persona` · App ID: `com.persona.app` · Version start: `0.1.0`

---

## 1. Problem

One person runs many parts of life and work: projects, tasks, habits, skills, notes, clients, money and a calendar. These live in different apps that do not talk to each other. Nothing gives one clear view of "what is happening in my life and work", and no assistant can act on the data.

## 2. Goal

Build **Persona**, a local-first desktop app for one person (Linux + Windows), that:

1. Keeps personal management in one place: projects and kanban boards, todos, habits, skills, notes and brainstorming, business (clients, deals, products, invoices, money, time), schedule and calendar books.
2. Has a cross-module **analysis** screen and **daily/weekly progress reports** ("personal update").
3. Connects to AI through any **OpenAI-compatible API** (base URL, API key, auto-fetched model list), with an optional one-click **KeyRoute** preset.
4. Lets AI do **every operation** — create, update, move or delete any record — with an approval step and an audit log.
5. Works with **MCP in both directions**: Persona uses tools from outside MCP servers, and outside AI tools (Claude, Cursor, OpenCode, etc.) can control Persona through Persona's local MCP server.
6. Backs up all data to a folder the user chooses (for example a Google Drive or Dropbox synced folder) as one zip file, with restore.
7. Is **modular**: each feature is a self-contained module. A new feature can be added without touching other modules.
8. Is **local-first**: all data and AI keys stay on the machine. No accounts, no cloud backend, no telemetry.

---

## 3. Confirmed Decisions

| Decision | Choice |
|---|---|
| App name | **Persona** — AI Personal Management Software |
| Stack | Same as KeyRoute: **Go 1.26+ + Wails v3 + SQLite (CGO) + Svelte 5 + TypeScript + Tailwind CSS v4 + lucide-svelte** |
| Look and feel | Same design language as KeyRoute, **new accent color: indigo** |
| Database | SQLite (`github.com/mattn/go-sqlite3`), CGO enabled |
| AI keys and MCP token | OS keychain (`github.com/zalando/go-keyring`) with local fallback file, same as KeyRoute |
| V1 order | **All modules work at a basic level first**, then deepen each module |
| Top priority module | **Projects, Kanban & Todos** |
| AI actions | **Ask before each change**, with an "auto-approve" switch per chat. **Deletes always ask.** |
| AI provider | Built-in OpenAI-compatible settings (base URL, key, auto-fetch models) + optional **KeyRoute preset** (`http://127.0.0.1:11435/v1`) |
| MCP | **Both**: Persona as MCP client and Persona as MCP server (local Streamable HTTP, token protected) |
| MCP / local server port | **11436** on `127.0.0.1` (changeable in settings) |
| Backup | **Folder backup first** (user picks a folder; Drive/Dropbox desktop apps sync it). Direct Google Drive and Dropbox API connection is a later module |
| Backup shape | **One zip**: database snapshot + attachments + manifest. Restore replaces all data after confirmation |
| Notes storage | **Markdown in the database**, with `.md` import/export; attachments in data folder |
| Calendar v1 | **Local calendar books + read-only ICS subscriptions**. Google two-way sync and CalDAV are later modules |
| Business scope | Clients & contacts, income & expenses, invoices & payments, deals pipeline, products & services, time tracking |
| Habit scope | Daily yes/no, count or duration targets, weekly frequency, avoid/break habits, reminders, note/mood per check-in |
| Analysis & Update | Cross-module analytics dashboard + daily/weekly progress reports (stored reports, optional AI summary) |
| Security | No login; API keys and token in OS keychain; optional PIN lock later |
| Build targets | Linux `.deb` + AppImage; Windows portable `.exe` + NSIS installer |
| Android | Implemented as a native Wails v3 Android host that reuses the shared Go runtime and responsive Svelte UI (see `docs/ANDROID.md`) |
| UI language | English (v1). All user text is UTF-8 |

---

## 4. Modules and Core Features

The app has a left sidebar with grouped sections. Every module below is one Go package and one frontend folder.

### 4.1 Today (Dashboard)

The first screen after launch. It answers "what should I do now?".

- Greeting with date and user name.
- **KPI strip**: active projects, todos due today (and overdue), best habit streak, income this month.
- **Today's todos**: due today + overdue, tick to complete, quick add.
- **Today's habits**: checklist with progress (for count/duration habits, show current / target).
- **Today's schedule**: next events from visible calendar books.
- **Active projects** summary with progress bars.
- **Latest report** preview and "Plan my day" AI button.
- Quick actions: new task, new note, new event, check-in, ask AI.

### 4.2 Projects & Kanban Boards

- **Project**: name, description (markdown), color, icon, status (`active`, `paused`, `completed`, `archived`), start date, due date, optional client link, tags, pinned flag, progress (from linked tasks).
- Each project has one or more **boards**.
- Each board has **columns** (default `To Do`, `Doing`, `Done`, fully editable: add, rename, reorder, delete; optional WIP limit; mark a column as "done column").
- **Cards are tasks** (same records as todos). A card shows title, labels, due date, priority, checklist progress.
- **Card detail** modal: description (markdown), checklist/subtasks, comments, due date and reminder, priority, tags, linked note, time spent, activity log.
- **Drag and drop** cards between columns and reorder inside a column. Keyboard move (move left/right/up/down) must work too.
- **List view** per project as an alternative to the board.
- Archive project keeps all data, hides it from active lists.

### 4.3 Todos

- One unified task list for **project tasks and standalone todos** (a standalone todo has no project).
- Fields: title, notes (markdown), due date and optional time, reminder, priority (`none`, `low`, `medium`, `high`, `urgent`), status (`open`, `done`, `canceled`), simple repeat (`none`, `daily`, `weekly`, `monthly`), project, board column, tags, parent task or checklist items.
- Views: **Today**, **Upcoming** (next 7 days), **Inbox** (no date), **All**, **Completed**, and filter by project/tag/priority.
- Quick add: type a title and press Enter. Full details open in a modal.
- Overdue items are highlighted. Completed items record `completed_at`.
- Reminders fire a local desktop notification while the app is running.

### 4.4 Habits

- Habit types:
  - **Check** — yes/no done today (build or avoid).
  - **Count** — target number per day with a unit (for example 8 glasses).
  - **Duration** — target minutes per day (for example 30 min reading).
  - **Weekly** — reach a number of times per week (for example 3 times per week).
- Each habit: name, icon, color, type, unit, target value, optional reminder time, start date, notes, archived flag.
- **Check-ins**: date, value, optional note, optional mood (1–5). One check-in per habit per day.
- **Streaks**: current streak and best streak. Weekly habits count weeks where target is reached. A "today not finished yet" day does not break the streak.
- **Views**: Today checklist, habit detail with month heatmap, streak stats, weekly/monthly completion chart, full history.
- Reminder via local desktop notification at the set time.

### 4.5 Skills

- **Skill**: name, category, description, color, icon, status (`learning`, `practicing`, `proficient`, `paused`, `archived`), progress 0–100 %, level 1–10 (optional), start date, target date, tags.
- **Progress log**: date, minutes practiced, progress change, note. Builds a timeline and a chart.
- **Goals / milestones**: checklist with optional due date.
- **Resources**: title, URL, type (`link`, `book`, `course`, `doc`), status, notes.
- **Certificates**: title, issuer, issue date, expiry date, credential ID, URL, file attachment (image/PDF).
- **AI assist**: suggest a learning path, suggest next steps, break a goal into milestones, summarize progress. All AI changes go through the approval flow.

### 4.6 Notes & Brainstorm

- **Notebooks** (folders) with name, color, order.
- **Note**: title, Markdown body, notebook, tags, pinned, color, type (`note` or `brainstorm`), attachments, links to other records (project, task, client, skill, event, note).
- **Editor**: Markdown with toolbar and live preview toggle. Autosave. Word count.
- **Full-text search** across title and body (SQLite FTS5).
- **Wiki links** `[[Note title]]` create two-way links (backlinks panel).
- **Import / export** `.md` files (one file or a whole folder).
- **Brainstorm board**: a canvas of idea cards (text, color, position). Convert an idea card into a note, a task, a project or a skill. AI can add and group ideas.

### 4.7 Business

Sub-sections inside one screen:

- **Overview**: revenue, expenses, profit, outstanding invoices, pipeline value, top clients, recent activity.
- **Clients & contacts**: name, company, email, phone, address, website, kind (`person` / `company`), status (`lead`, `active`, `inactive`), tags, markdown notes. Links to projects, deals, invoices, notes and time entries.
- **Deals pipeline**: kanban by stage (`Lead`, `Contacted`, `Proposal`, `Negotiation`, `Won`, `Lost` — editable stage list with order). Deal: title, client, value, probability, expected close date, notes.
- **Products & services**: name, description, price, unit, active flag.
- **Invoices**: auto number (`INV-2026-0001`), client, issue date, due date, line items (description, quantity, unit price, optional product link), tax %, discount, notes, status (`draft`, `sent`, `partially_paid`, `paid`, `overdue`, `void`), subtotal/total/paid computed. Payments: date, amount, method, note. Printable/exportable view (PDF/print later).
- **Money (income & expenses)**: date, kind (`income`, `expense`), amount, category (user-defined, color), client/project link, account label, notes, receipt attachment. Simple monthly report.
- **Time tracking**: start/stop timer or manual entry. Entry: project (optional), task (optional), client (from project), description, start/end or duration, billable flag, hourly rate. List totals by project and client. Mark entries as invoiced.
- Currency: one base currency in settings (default `USD`). Multi-currency is a later feature.

### 4.8 Schedule & Calendar Books

- **Calendar books**: name, color, visible toggle, kind (`local` or `ics`). Users can create as many as they want (for example Personal, Work, Birthdays).
- **Events**: title, description, location, start/end date-time, all-day flag, calendar book, color override, repeat (daily/weekly/monthly with interval, weekdays, count or until date), reminders (minutes before, several allowed), links to project/task/note/client.
- **Views**: Day, Week, Month, Agenda. Click empty slot to create. Click event to view/edit. Drag to move is a polish item.
- **ICS subscriptions**: add an ICS URL (Google Calendar secret link, Outlook, etc.), name, color, refresh interval (default 60 minutes), "sync now", last sync time and error. ICS events are **read-only** and stored separately, keyed by subscription and UID.
- **Reminders**: local desktop notification at the set time.
- Later modules: Google Calendar two-way sync, CalDAV, export `.ics`.

### 4.9 AI Workspace

- **AI provider settings**: one or more OpenAI-compatible providers. Each has name, base URL, API key (keychain), default model, enabled flag. "Fetch models" calls `GET {base}/models`. Test connection button. **KeyRoute preset** button fills `http://127.0.0.1:11435/v1` and fetches models from a running KeyRoute. Tool-capable flag per model (auto-detected or manual).
- **Chat**: sessions with title and history, streaming answers, stop button, regenerate last answer, model picker, delete session.
- **AI can operate everything**: every module exposes tools (`list`, `get`, `search`, `create`, `update`, `delete`). The AI calls tools in a loop (max 8 steps per user message by default, set in settings).
- **Approval flow**:
  - Read tools run automatically.
  - Create and update tools need approval, unless "auto-approve" is ON for that chat.
  - **Delete tools always need approval**, even with auto-approve ON.
  - The approval card shows the tool name, a plain summary, and for updates a before → after diff. Buttons: Approve, Reject. "Auto-approve this chat (except deletes)" button.
- **Audit log and undo**: every AI action and MCP action is stored with before/after snapshot. User can undo an action from the AI history panel or the audit log.
- **Context**: the system prompt includes the date, user profile (name, timezone, week start, currency) and the tool list. The user can attach the current screen context (for example "this project") to a message.
- **Quick actions** (buttons in each screen):
  - Today: "Plan my day", "What did I miss?"
  - Project: "Break into tasks", "Summarize progress"
  - Note: "Extract tasks", "Summarize", "Turn ideas into a plan"
  - Skill: "Suggest next steps", "Build a learning path"
  - Habits: "Review my habits"
  - Business: "Draft follow-up for overdue invoices", "Summarize this month"
  - Analysis / Updates: "Explain this trend", "Write the weekly update"
- **AI drawer**: an assistant panel available on every screen (`Ctrl+J`), seeded with the current screen context.
- Provider errors show a clear message. API keys never go to logs.

### 4.10 MCP & Tools

- **Persona as MCP server**:
  - Local Streamable HTTP endpoint: `http://127.0.0.1:11436/mcp`.
  - Protected by a local bearer token. Token is generated on first start, stored in the keychain, and can be copied or rotated in settings.
  - Tools are the **same registry** as the AI tools. Tool names use `snake_case` with a module prefix, e.g. `projects_create`, `todos_list`, `habits_log`, `business_create_invoice`, `notes_search`.
  - Toggle: enabled/disabled, and "read-only mode" (blocks all write and delete tools).
  - Copy-ready client config snippets for common clients (JSON with URL and Authorization header).
  - Call log: recent calls with tool, status, duration, source.
- **Persona as MCP client**:
  - Add MCP servers: `stdio` (command, arguments, environment, working folder) or `http` (URL, headers).
  - Test connection, list tools, enable/disable each tool or the whole server.
  - Enabled tools become available to Persona's AI chat, named `mcp_<server>_<tool>`.
  - External tools that change data need approval like Persona's own write tools. Read tools run automatically.
- Tool descriptions are clear and short so any AI can use them. All MCP calls are logged in the audit log.

### 4.11 Analysis & Updates ("Personal Update")

- **Analysis**:
  - Date range: last 7 days, 30 days, 90 days, this month, this year, all time, custom.
  - Habits: completion rate, current/best streaks, weekly heatmap.
  - Tasks & projects: completed per week, overdue count, throughput, per-project progress.
  - Business: income vs expense by month, outstanding invoices, pipeline value, top clients, billable hours.
  - Skills: minutes/progress logged per skill.
  - Time: time distribution by project and module.
  - Charts: line, bar, donut, heatmap.
- **Updates (reports)**:
  - Daily and weekly progress reports. Each report stores stats (done tasks, habit rate, money summary, progress changes) and an optional AI-written summary.
  - Timeline of past reports. Generate now button. Export as Markdown.
  - Schedule: daily report at 21:00 and weekly report on Sunday 18:00 by default (configurable, can be off).
  - "Personal update" means the user's progress reports, not app auto-update.

### 4.12 Backup & Data

- **Folder target**: pick a folder (native dialog). Works with Google Drive, Dropbox, OneDrive desktop folders, or any synced folder.
- **Backup zip** name: `persona-backup-YYYYMMDD-HHmmss.zip`. Contents:
  - `manifest.json` — app version, schema version, created time, row counts per module, attachment count, SHA-256 of the database file.
  - `persona.db` — consistent snapshot made with `VACUUM INTO`.
  - `attachments/` — all attachment files (certificates, note images, receipts).
  - `settings.json` — non-secret settings only. No API keys, no tokens.
- **Schedule**: manual "Backup now", on app start (if the last backup is older than 24 h), daily at a set time, or weekly. Retention: keep the newest N backups (default 10), delete older Persona backup files only.
- **Restore**: choose a zip, validate manifest and checksum, check schema version (refuse newer schema), warn that all current data will be replaced, make a safety backup first, then swap, migrate and reload the app.
- **Export**: all notes as `.md` zip. JSON export of all data is a later feature.
- **Later**: direct Google Drive and Dropbox connection through OAuth, using a `BackupTarget` interface.

### 4.13 Settings

- **General**: profile name, timezone, week start day, date format, base currency, theme (light/dark/system), desktop notifications on/off.
- **AI**: providers, default model, auto-approve default (off), max tool steps per message.
- **MCP**: server on/off, port, token copy/rotate, read-only mode, connected clients list.
- **Backup**: folder, schedule, retention, backup now, restore.
- **Local server**: port (default 11436), status, copy URL.
- **Data**: data folder path, open folder, database size, schema version.
- **Keyboard shortcuts** list.
- **About**: version, open-source licenses.

---

## 5. Non-Functional Requirements

| Area | Requirement |
|---|---|
| Local-first | All data in a local SQLite file and local attachments. No network call except: AI provider requests, MCP servers the user adds, ICS URLs the user adds. No telemetry. |
| Offline | Every screen, except AI chat and ICS sync, works fully offline. |
| Speed | UI screens load data in under 300 ms for 10,000 tasks. Writes are instant; list screens use SQL indexes. |
| Single user | One local user. No accounts, no roles, no sharing. |
| Modular | Every module owns its tables, migrations, services, tools and UI. Adding a module does not edit other modules; only the module registry and the sidebar list. |
| Platforms | Linux (`.deb`, AppImage) and Windows (portable `.exe`, NSIS installer). Same code base. |
| Android | Same shared Go backend and Svelte UI behind the native Wails v3 Android host; platform-specific code is limited to paths, Keystore secrets, lifecycle/foreground service, notifications and build assets. |
| Reliability | SQLite in WAL mode with foreign keys on. Migrations are versioned per module. Backup before restore. |
| Security | Bind local server to `127.0.0.1` only. API keys and tokens in OS keychain. Token required for `/mcp`. No secrets in logs or backups. |
| Accessibility | Full keyboard use, visible focus rings, ARIA labels, color contrast AA. |
| Theming | Light-first with dark toggle; all colors from CSS variables. |

---

## 6. AI Requirements (detail)

1. **Provider calls** use the OpenAI Chat Completions API (`/chat/completions` and `/models`) with streaming and tool calling. Base URL is configurable.
2. **Model list** is fetched from `GET {base}/models` and cached. Model can be picked per chat.
3. **Tool calling loop**:
   - Send messages + tool definitions.
   - If the model returns tool calls: run read tools directly; for write/delete tools, ask approval first.
   - Send tool results back to the model and continue.
   - Stop at the final text answer or at the max step limit.
4. **Approval state** is saved per chat session (`auto_approve`). Deletes ignore it.
5. **Undo**: before each write/delete, store a snapshot. Undo applies the inverse (delete created record, restore update snapshot, re-insert deleted record) and marks the audit row as undone. If the record changed after the AI action, warn before undo.
6. **Tool list** is generated from module code, so AI and MCP always see the same tools with the same rules.
7. **Safety**: AI cannot run shell commands or touch files outside Persona data. MCP stdio servers are user-configured and run as local processes.
8. **KeyRoute**: if KeyRoute is running at `127.0.0.1:11435`, the preset works like any other OpenAI-compatible provider (`model: auto` works too).

---

## 7. Milestones

Order rule: **all modules get a working basic level first**; then deepen. Projects/Kanban/Todos go first because they are the top priority.

### M0 — Planning & docs (done with this file set)
- [x] Ask questions and confirm decisions
- [x] Write `PLAN.md`, `ARCHITECTURE.md`, `DESIGN.md`, `PROGRESS.md`
- [x] Initialise git repository

### M1 — Skeleton & design system
- Go module `persona`, Wails v3 app shell, build config, Taskfile
- Svelte 5 + TS + Tailwind v4 frontend with Persona theme tokens and shared UI kit (sidebar shell, page header, buttons, inputs, modal, drawer, toast, chips)
- App paths, SQLite store with per-module migrations, module registry
- Wails services per module, bindings generation
- Empty Dashboard/Today screen, sidebar navigation, top bar, command palette basic

### M2 — Projects, Kanban & Todos (top priority)
- Projects CRUD, boards, columns, cards
- Unified tasks table, standalone todos and project tasks
- Kanban drag and drop + keyboard move
- Todo views (Today, Upcoming, Inbox, All, Completed), quick add, priorities, simple repeat, reminders
- Today screen fed by real todo data
- Tags and attachments tables available

### M3 — Habits
- Habit CRUD with all four target types and avoid habits
- Check-ins, streaks, month heatmap, stats, Today checklist
- Habit reminders

### M4 — Notes & Brainstorm
- Notebooks, notes, Markdown editor with preview, autosave, word count
- FTS5 search, wiki links and backlinks, tags, pin
- Attachments, `.md` import/export
- Brainstorm board with idea cards and convert actions

### M5 — Skills
- Skill CRUD, progress logs, timeline and chart
- Goals, resources, certificates with attachments

### M6 — Schedule
- Calendar books, events, repeat rules, reminders
- Day/Week/Month/Agenda views
- ICS subscriptions with sync and read-only events

### M7 — Business
- Clients & contacts
- Deals pipeline kanban with editable stages
- Products & services
- Invoices, line items, payments, status logic
- Money entries and categories
- Time tracking (timer + manual), billable totals
- Business overview

### M8 — AI workspace
- Provider settings, keychain storage, model fetch, KeyRoute preset
- Chat with streaming, sessions, model picker, stop/regenerate
- Tool registry filled from all modules
- Approval flow, auto-approve switch, delete-always-asks rule
- Audit log, undo
- Quick actions per screen, AI drawer, screen context

### M9 — MCP
- MCP server on port 11436 with token auth, read-only mode, client config snippets, call log
- MCP client (stdio + http), tool discovery, per-tool enable, approval for changing tools
- Same tool registry for AI and MCP

### M10 — Analysis & Updates
- Analysis screen with date range and cross-module charts
- Daily/weekly reports with stats + optional AI summary
- Report scheduler and timeline, markdown export

### M11 — Backup & Data
- Zip backup (manifest, DB snapshot, attachments, non-secret settings)
- Folder picker, manual/scheduled backup, retention
- Restore with validation and safety backup
- Notes `.md` export
- `BackupTarget` interface ready for Drive/Dropbox modules

### M12 — Polish, QA, packaging
- Deepen each module with polish, empty/loading/error states, keyboard shortcuts
- Go tests for modules, tools, backup, MCP; `svelte-check`
- Linux `.deb` + AppImage; Windows portable `.exe` + NSIS installer (reuse KeyRoute build assets)
- README, usage guide, release checklist

### Later (roadmap, not v1)
- [x] Android app (native Wails v3 host, shared responsive mobile UI with bottom navigation) — see `docs/ANDROID.md`
- Direct Google Drive and Dropbox backup via OAuth
- Google Calendar two-way sync, CalDAV, `.ics` export
- Optional PIN lock
- Multi-currency, invoice PDF export, recurring invoices
- Advanced task recurrence, natural-language quick add
- Note graph view, richer brainstorm canvas
- App auto-update, system tray, background reminders when window is closed
- Extra modules (journal, goals/OKR, contacts sync, etc.)

---

## 8. Out of Scope for V1

- Multi-user, teams and sharing (single-user end-to-end encrypted device Cloud Sync via Supabase/Firebase is implemented; see `docs/CLOUD_SYNC.md`).
- Non-Android mobile platforms (Android is implemented; see `docs/ANDROID.md`).
- Login, roles, permissions.
- Email sending, payment gateways, bank sync.
- AI image or audio generation.
- Web hosting or public endpoints. The local server stays on `127.0.0.1`.

---

## 9. Build Environment Notes

Checked on this machine:

- Go `1.27.4`, gcc `13.3`, SQLite via CGO works.
- Wails v3 CLI is at `~/go/bin/wails3`. Add `~/go/bin` to `PATH` if missing.
- Node `22.23.5` is installed through nvm; the default shell `node` was `18.19.1`. Vite 8 needs Node ≥ 20.19, so use Node 22 (`nvm use 22`) or Bun `1.4.2`. Frontend package manager: npm with Node 22 (same lockfile style as KeyRoute).
- `task` (go-task) is not installed. Either install it, or run the Taskfile commands directly. Planned tasks: `dev`, `build`, `run`, `package`, `test`.
- Build assets for `.deb`/AppImage/NSIS can be adapted from the sibling KeyRoute project (`build/linux`, `build/windows`).

---

## 10. Done Criteria for V1

1. A user can install Persona on Linux and Windows and start it with no setup.
2. All seven requested areas work end-to-end and are usable offline.
3. AI can create, update and delete records through the approval flow, with undo.
4. Claude/Cursor/OpenCode-style clients can connect to `http://127.0.0.1:11436/mcp` with the token and manage Persona data.
5. A backup zip can be restored on another machine and all data comes back.
6. Analysis screen and daily/weekly reports show real data.
7. UI matches `DESIGN.md` and works in light and dark themes.
8. `go test ./...` and `svelte-check` pass.
