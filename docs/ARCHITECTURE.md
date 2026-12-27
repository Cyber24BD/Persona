# Persona — Architecture

This document describes how Persona is built. It follows the same patterns as KeyRoute (Go + Wails v3 + SQLite + Svelte 5), with a module registry so new features are easy to add. Windows, Linux, and Android are three shells around one shared Go backend and one shared Svelte UI.

---

## 1. Principles

1. **Modular monolith**: one binary, one process, one database. Each feature is a Go package with its own tables, migrations, service, tools and UI folder.
2. **Module owns its data**: a module reads and writes only its own tables. Other modules call its service methods (Go interface) instead of touching its tables.
3. **One tool registry**: every module registers its operations once. AI chat and the MCP server both use the same tools with the same rules.
4. **No Wails inside modules**: module packages use plain Go (`context`, `database/sql`, standard types). Wails adapters live at the app edge. This keeps a headless server mode possible and lets the same modules run on desktop and Android.
5. **Local-first**: SQLite + local files. Network only for AI providers, user-added MCP servers and ICS URLs.
6. **Events, not polling**: backend tells the UI when data changes; UI reloads only what changed.

---

## 2. Tech Stack

| Concern | Choice | Notes |
|---|---|---|
| Language | Go 1.26+ (module directive 1.26.0) | Same as KeyRoute |
| App shell | Wails v3 (`github.com/wailsapp/wails/v3`) | Native desktop webview and native Android WebView host (`build/android`, `libwails.so`) |
| Database | SQLite (`github.com/mattn/go-sqlite3`) | CGO, WAL mode, foreign keys, FTS5 (build tag `sqlite_fts5`; also enabled for Android) |
| Frontend | Svelte 5 + TypeScript + Vite 8 | Shared responsive UI; mobile drawer/bottom navigation below 900px |
| Styling | Tailwind CSS v4 (`@tailwindcss/vite`) | CSS variables for theme tokens, dark variant |
| Icons | `lucide-svelte` | Same as KeyRoute |
| Charts | Chart.js | Line, bar, donut; heatmaps drawn with plain HTML/CSS grid |
| Markdown | `marked` + `dompurify` | Render and sanitize note bodies; notes store Markdown with a rich contenteditable editor that round-trips to Markdown |
| Secrets | `github.com/zalando/go-keyring` + `internal/secrets` | Desktop OS keychain; Android Keystore-backed secure storage; shared 0600 fallback file |
| Paths | `internal/app/paths.go` | Windows `%APPDATA%\Persona`, Linux XDG data dir, Android `filesDir/Persona` |
| MCP | `github.com/modelcontextprotocol/go-sdk` if it works cleanly with Go 1.26+ and Wails | Otherwise a small internal JSON-RPC 2.0 implementation for Streamable HTTP server + stdio/http client |
| ICS | `github.com/arran4/golang-ical` or a small internal parser | Plus internal RRULE expansion |
| Task runner | Taskfile (same tasks as KeyRoute) | `task dev`, `task build`, `task test`, plus Windows/Linux/Android platform task namespaces |

No UI component library. Shared components are small Svelte files, like KeyRoute.

---

## 3. High-Level View

```
┌──────────────────────────────────────────────────────────────────────┐
│  Wails v3 Desktop Window  (Linux / Windows)                          │
│                                                                      │
│  ┌────────────────────────────┐   Wails bindings + events            │
│  │  Svelte 5 UI               │◄──────────────────────────────┐      │
│  │  Sidebar · Screens         │                               │      │
│  │  AI drawer · Command bar   │                               │      │
│  └────────────────────────────┘                               │      │
│                                                               │      │
│  ┌────────────────────────────────────────────────────────────┴───┐  │
│  │  Go Runtime  (internal/app.Runtime)                            │  │
│  │                                                                │  │
│  │  Wails services (appservice_*.go)                              │  │
│  │        │                                                       │  │
│  │  Module registry ── projects · todos · habits · skills ·       │  │
│  │                     notes · business · money · schedule ·      │  │
│  │                     analysis · backup                           │  │
│  │        │                                                       │  │
│  │  ┌─────┴───────┐  ┌──────────┐  ┌─────────────┐  ┌──────────┐  │  │
│  │  │ Store       │  │ AI Engine│  │ MCP Hub     │  │ Scheduler│  │  │
│  │  │ SQLite WAL  │  │ + tools  │  │ server+client│ │ jobs     │  │  │
│  │  └─────┬───────┘  └────┬─────┘  └──────┬──────┘  └────┬─────┘  │  │
│  │        │               │               │              │        │  │
│  │  SQLite file       AI providers    /mcp on 11436   reminders   │  │
│  │  + attachments     (OpenAI-compat)  stdio/http     backups     │  │
│  └────────────────────────────────────────────────────────────────┘  │
└──────────────────────────────────────────────────────────────────────┘
```

Android runs this same Go runtime and Svelte UI through a native Java WebView host (`build/android`) that loads `libwails.so`; only paths, secure storage, backup folder selection, lifecycle/foreground-service hooks, and build assets are platform-specific. See `docs/ANDROID.md`.

External connections (all user-configured, all optional):

- AI provider API (`/v1/models`, `/v1/chat/completions`) — direct or through KeyRoute at `127.0.0.1:11435/v1`.
- Outside MCP servers (stdio child process or HTTP URL) — used by Persona's AI chat.
- Outside MCP clients (Claude, Cursor, OpenCode, custom agents) - connect to Persona's desktop MCP server at `127.0.0.1:11436/mcp`.
- ICS calendar URLs — read-only subscriptions.
- Backup folder — may be inside a Google Drive / Dropbox synced folder.

---

## 4. Folder Structure

```
Persona/
├─ docs/
│  ├─ PLAN.md
│  ├─ ARCHITECTURE.md
│  ├─ ANDROID.md
│  ├─ DESIGN.md
│  └─ PROGRESS.md
├─ main.go                       # shared Wails v3 app shell, embeds frontend/dist
├─ main_android.go               # Android c-shared entrypoint registration (build tag android)
├─ platform_android.go           # Android lifecycle/foreground-service/notification hooks
├─ platform_desktop.go           # desktop no-op platform hooks
├─ go.mod / go.sum               # module persona
├─ Taskfile.yml                  # dev, build, run, package, test (includes platform tasks)
├─ build/                        # platform assets: windows (NSIS), linux (nfpm/AppImage), android (Gradle host)
│  ├─ android/                   # Android Gradle host, Java Wails host, manifest, icons, androidtool
│  ├─ windows/                   # Windows build, icon, NSIS assets
│  └─ linux/                     # Linux build, desktop entry, nfpm/AppImage assets
├─ internal/
│  ├─ app/                       # Runtime, paths, config, wiring, lifecycle
│  ├─ store/                     # SQLite open, per-module migrations, tx helpers, FTS helpers
│  ├─ secrets/                   # desktop keychain + Android Keystore-backed storage + shared fallback
│  ├─ modules/
│  │  ├─ registry.go             # Module interface, Registry type, tool registration
│  │  ├─ projects/               # projects, boards, columns, articles, updates, collaborators
│  │  ├─ todos/                  # tasks (project cards + todos), checklists, tags, activity
│  │  ├─ habits/
│  │  ├─ journal/                # daily entries, mood/energy, gratitude, highlights, reflection, stats, tags
│  │  ├─ goals/                  # goals, milestones, derived progress, stats, tags
│  │  ├─ skills/
│  │  ├─ notes/                  # notebooks, notes, links, brainstorm cards, FTS, md import/export
│  │  ├─ bookmarks/              # link bookmarks, collections, highlights, metadata/link checks, FTS, import/export
│  │  ├─ media/                  # watch/read library: books, movies, series, anime, documentary/learning, progress/history, online metadata search
│  │  ├─ business/               # clients, deals, products, invoices, payments, money, time
│  │  ├─ money/                  # personal finance: wallets, categories, transactions, transfers, budgets, plans, subscriptions, currencies/rates, analysis, import/export
│  │  ├─ schedule/               # calendar books, events, rrule, ics subscriptions
│  │  └─ whiteboards/            # whiteboards, flow nodes, templates, embeds
│  ├─ capture/                   # natural-language Quick Capture parser + service (todos/events/habits/notes)
│  ├─ analysis/                  # cross-module aggregations + reports + spend forecast
│  ├─ backup/                    # zip backup, restore, retention, BackupTarget interface
│  ├─ backupsync/                # E2E encrypted Supabase/Firebase sync engine, providers, attachments
│  ├─ ai/                        # provider client, model fetch, chat engine, tool loop, approvals, audit, automations
│  ├─ search/                    # unified FTS5 (or LIKE fallback) workspace index + triggers + ranked query
│  ├─ mcp/                       # server (streamable http) + client (stdio/http) + call log
│  └─ server/                    # local HTTP server on 127.0.0.1:11436 (/health, /mcp, later /api/v1)
├─ appservice_*.go               # thin Wails service adapters + DTOs + event emitters (root package)
├─ frontend/
│  ├─ package.json
│  ├─ vite.config.ts
│  ├─ src/
│  │  ├─ app.css                 # theme tokens (indigo accent), component classes, mobile shell rules
│  │  ├─ App.svelte              # shell: sidebar/drawer, top bar, bottom nav, screen switch, AI drawer
│  │  ├─ main.ts
│  │  └─ lib/
│  │     ├─ api/                 # wrappers around bindings, event bus, optimistic refresh
│  │     ├─ components/          # shared UI kit (Button, Modal, Drawer, Chips, Kanban, Charts, ...)
│  │     ├─ screens/             # feature screens: Today, Projects, Todos, Habits, ..., Settings
│  │     ├─ backupsync/          # Cloud Sync panel, provider setup, pending attachments, state
│  │     ├─ stores/              # runes stores: app, ai, notifications, theme, palette
│  │     └─ format.ts, toast.svelte.ts
│  └─ bindings/                  # generated by wails3 generate bindings (gitignored)
```

Headless server mode (`cmd/personaserver`) remains a possible future addition. Android does not require it: it embeds the shared Go runtime directly through the native Wails v3 Android host (`build/android`).

The file names and build setup copy KeyRoute conventions (`appservice.go` style, `build/config.yml`, `build/Taskfile.yml`, `Taskfile.yml`).

---

## 5. Module System

### 5.1 Module interface

```go
package modules

type Module interface {
    Name() string                       // "projects"
    Migrations() []store.Migration      // module-owned SQL, applied in order
    Tools() []ai.Tool                   // operations exposed to AI and MCP
    Start(ctx context.Context) error    // optional background jobs (scheduler tasks)
    Stop(ctx context.Context) error
}
```

- `Registry` holds modules in fixed order and starts/stops them.
- Each module package exposes a `Service` struct (for example `projects.Service`) with typed methods (`Create`, `Get`, `List`, `Update`, `Delete`, `MoveCard`, ...).
- Services return plain structs. Validation errors are typed (`ErrNotFound`, `ErrValidation` with field messages) so the UI and AI get clear errors.
- A module may depend on another module's **service** through a small interface defined where it is used (for example `projects` uses `todos.Service` to count tasks). It never queries another module's tables directly.

### 5.2 Adding a new module (steps)

1. Create `internal/modules/<name>/` with `module.go`, `migrations.go`, `service.go`, `tools.go`, `types.go`.
2. Implement `modules.Module`; register the service in the Registry in `internal/app/app.go`.
3. Add Wails adapter methods `appservice_<name>.go` and register the service in `main.go`.
4. Add `frontend/src/lib/screens/<name>/` and one sidebar entry in `App.svelte` (plus module color token in DESIGN.md).
5. Add MCP client config snippet text if the module has special tools.
6. That is all: the AI, MCP server, audit log, undo, global search and backup pick it up from the registry and migration list.

### 5.3 Tool registration

```go
type ToolKind string
const (
    KindRead   ToolKind = "read"
    KindWrite  ToolKind = "write"
    KindDelete ToolKind = "delete"
)

type Tool struct {
    Name        string          // "todos_create" — snake_case, module prefix
    Description string          // short, clear, for the LLM
    Module      string          // "todos"
    Kind        ToolKind
    InputSchema json.RawMessage // JSON Schema (object)
    Handler     func(ctx context.Context, args json.RawMessage) (any, error)
}
```

Rules for tools:

- Name pattern: `^[a-z][a-z0-9_]{2,60}$` (valid for MCP and OpenAI function calling).
- Each module provides a small standard set: `list`, `get`, `search` (read); `create`, `update` (write); `delete` (delete). Extra tools for special actions (for example `todos_complete`, `projects_move_card`, `habits_log`, `business_record_payment`).
- Input schemas are strict objects with `additionalProperties: false`. IDs are integers. Dates are ISO strings (`2026-12-17` or RFC 3339 UTC).
- Read handlers never change data. Write/delete handlers go through the same service methods as the UI, so validation is identical.
- Before any write/delete goes through the approval layer, the audit layer stores a snapshot via the module's `get` tool (for undo).
- Tool results are compact JSON (`{"ok":true,"data":...}` or `{"ok":false,"error":"..."}`) to save tokens.

---

## 6. Data Layer

### 6.1 SQLite settings

- File: `<data dir>/persona.db`.
- `PRAGMA journal_mode=WAL; PRAGMA foreign_keys=ON; PRAGMA busy_timeout=5000; PRAGMA synchronous=NORMAL;`
- One writer connection (`SetMaxOpenConns(1)`) to avoid `SQLITE_BUSY`; queries are short.
- IDs: `INTEGER PRIMARY KEY AUTOINCREMENT`.
- Dates: `YYYY-MM-DD` for dates, RFC 3339 UTC for timestamps. Display in the local timezone from settings.
- Booleans: `INTEGER 0/1`. Money: stored as integer minor units? **No** — stored as `REAL` with 2-decimal rounding in Go, same simplicity as KeyRoute; totals computed in Go/SQL with rounding helper. (Revisit if rounding issues appear.)
- Full-text search: FTS5 virtual tables (notes, plus the central `search_docs`/`search_fts` workspace index covering projects, tasks, journal entries, goals, notes, habits, clients and invoices). Requires build tag `sqlite_fts5` (set in Taskfile build flags). If a build lacks the tag, both paths fall back to `LIKE`. The central index is derived data: lazily created/rebuilt with source-table triggers, invalidated by `Store.Epoch()`/schema changes/restore, and excluded from Cloud Sync.

### 6.2 Per-module migrations

KeyRoute uses one global migration list. Persona has 10+ modules, so each module keeps its own list and the store tracks them separately:

```sql
CREATE TABLE IF NOT EXISTS schema_migrations (
    module     TEXT NOT NULL,
    version    INTEGER NOT NULL,
    applied_at TEXT NOT NULL,
    PRIMARY KEY (module, version)
);
```

- On startup, the store applies, per module, every migration with `version > max(applied version)` inside a transaction, in registry order.
- Migrations are append-only; never edit an applied migration.
- Foreign keys between modules (for example `tasks.project_id → projects.id`) are allowed; deletion behavior is defined in the owning module (normally `ON DELETE CASCADE` or set null, plus explicit service logic).

### 6.3 Tables

Core tables (owned by `store` / `ai` / `mcp` / `backup`):

| Table | Main columns |
|---|---|
| `settings` | key PK, value |
| `attachments` | id, owner_module, owner_id, file_name, mime, size, sha256, storage_path, created_at |
| `tags` | id, name UNIQUE, color |
| `tag_links` | tag_id, entity_module, entity_id (PK all three) |
| `activity_log` | id, entity_module, entity_id, kind, message, actor (`user`/`ai`/`mcp`), created_at |
| `audit_log` | id, actor, session_id, tool_name, module, kind, entity_id, args_json, before_json, after_json, status, error, created_at, undone_at |
| `ai_providers` | id, name, base_url, key_ref, default_model, enabled, is_keyroute_preset, created_at, updated_at |
| `ai_models` | id, provider_id, model_id, display_name, enabled, supports_tools, context_limit, fetched_at, UNIQUE(provider_id, model_id) |
| `ai_chat_sessions` | id, title, provider_id, model, auto_approve, created_at, updated_at |
| `ai_chat_messages` | id, session_id, role (`user`/`assistant`/`tool`), content, tool_call_id, tool_name, tool_args_json, tool_result_json, approval_status (`none`/`pending`/`approved`/`rejected`), status, created_at |
| `ai_memories` | id, content, pinned, created_at, updated_at |
| `note_embeddings` | note_id PK, model, dim, vector_json, content_hash, updated_at |
| `ai_automations` | id, name, prompt, schedule_kind (`daily`/`weekdays`/`weekly`/`monthly`), time_of_day, weekday, day_of_month, provider_id, model, approval_policy (`read_only`/`auto_approve`), deliver_notification, deliver_today, deliver_journal, enabled, last_slot, created_at, updated_at |
| `ai_automation_runs` | id, automation_id FK CASCADE, automation_name, trigger (`schedule`/`manual`), status (`running`/`ok`/`error`/`skipped`), output_md, error, tool_calls, run_date, started_at, finished_at, acknowledged |
| `search_docs` | id PK, module (`projects`/`todos`/`journal`/`goals`/`notes`/`habits`/`business_client`/`business_invoice`), entity_id, title, body, updated_at, UNIQUE(module, entity_id) — derived index, not synced |
| `search_fts` | FTS5(title, body) external content over `search_docs`, maintained by triggers on FTS-enabled builds — derived, not synced |
| `mcp_servers` | id, name, transport (`stdio`/`http`), command, args_json, env_json, cwd, url, headers_json, enabled, created_at, updated_at |
| `mcp_server_tools` | server_id, tool_name, enabled, schema_json, PK(server_id, tool_name) |
| `local_tokens` | id, name, token_ref, prefix, enabled, created_at, last_used_at |
| `mcp_call_log` | id, direction (`in`/`out`), server_name, tool_name, status, duration_ms, error, created_at |
| `reports` | id, kind (`daily`/`weekly`), period_start, period_end, title, currency, stats_json, summary_md, ai_summary, created_at |
| `weekly_reviews` | id, week_start (unique), week_end, rating, wins, challenges, lessons, next_focus, habit_plan, goal_plan, gratitude, stats_json, summary_md, report_id, created_at, updated_at |
| `backup_runs` | id, path, size_bytes, trigger (`manual`/`schedule`/`pre_restore`), status, error, created_at |

Analysis (`internal/analysis`) reads the other modules' tables read-only, aggregates in Go with bounded windows (habit heatmap ≤ 121 days, correlations ≤ 180 days, weekly habit trend ≤ 52 weeks, completion trend ≤ range), and caches `GetAnalysis` results keyed by range + `Store.DataVersion()` (`total_changes()` + reopen epoch). Analytics covering indexes are owned by the modules whose tables they cover (habits v3, journal v2, goals v2, todos v2, business v3, skills v2). Weekly reviews live in `weekly_reviews`; saving one upserts the matching `reports` weekly row with user-authored Markdown. Forecasts use least-squares linear fits over ≥ 3 points and clamp mood/energy to 1–5 and habit rates to 0–100. `SpendForecast` (current month) joins budget status (with rollover and custom warning threshold), month-to-date expense/daily pace/projected month-end, upcoming 30-day bills, subscription monthly/yearly totals and next renewal, plus subscription price/frequency changes inside the selected range (old/new amount, delta, normalized monthly delta); it uses cached grouped aggregations per period window and is independent of the selected analysis range except the price-change list.

Projects module:

| Table | Main columns |
|---|---|
| `projects` | id, name, description_md, color, icon, status, start_date, due_date, client_id (soft ref to business), pinned, archived_at, created_at, updated_at |
| `boards` | id, project_id FK, name, position |
| `board_columns` | id, board_id FK, name, position, wip_limit, is_done |

Todos module (owns tasks; project cards live here too):

| Table | Main columns |
|---|---|
| `tasks` | id, project_id (NULL for standalone todo), board_id, column_id, title, description_md, start_date (YYYY-MM-DD, empty allowed), due_date, due_time, reminder_at, priority (0–3), status (`open`/`done`/`canceled`), repeat_rule, completed_at, position (rank among siblings), created_at, updated_at, archived_at |
| `task_dependencies` | id, task_id FK CASCADE, depends_on_task_id FK CASCADE, created_at, UNIQUE(task_id, depends_on_task_id), CHECK(task_id != depends_on_task_id); same-project (or standalone) edges only; cycle detection in service; indexed both directions |
| `task_checklist_items` | id, task_id FK, title, done, position |
| `task_comments` | id, task_id FK, body, actor, created_at |
| `planner_blocks` | id, date, start_min (0..1440), end_min, title, notes_md, kind (`focus`/`task`/`admin`/`personal`/`break`/`block`), color, task_id (0 for none), done, created_at, updated_at |

Focus module (`internal/modules/focus`, registered after planner):

| Table | Main columns |
|---|---|
| `focus_sessions` | id, label, task_id (soft ref todos), project_id, planner_block_id, habit_id (all soft refs, 0 = none), planned_min (5..480), break_min (0..120), focus_seconds (capped at planned), state (`running`/`paused`/`completed`/`cancelled`), started_at (current running segment), ended_at, paused_at, time_entry_id (idempotent auto-log), time_log_error, habit_logged, habit_log_error, break_due_at, break_fired_at (device-local marker), created_at, updated_at; indexes on state/started, state/created, task, project, planner_block, partial break_due |

Focus sessions run a 15 s background scanner: auto-completes due running/paused sessions, emits completion/break-start/break-end `FocusEvent`s, caps accumulated time, logs one Business time entry (≥60 s) and optional build-habit check-in, marks a linked planner block done, and never lets side-effect failures lose the completed session. Only terminal (`completed`/`cancelled`) sessions replicate through Cloud Sync.

Budget rollover chains unspent budget across up to 24 prior periods (weekly/monthly/yearly windows) with a deficit resetting the carry; `BudgetStatus` reports base, rollover and effective `amount`. `CheckBudgetAlertsAt` fires once per period on warning and again on escalation to over (atomic device-local markers, no `updated_at` change); editing a budget resets markers. Subscription price/frequency changes are logged in `subscription_price_history` and exposed by `ListSubscriptionPriceHistory`, the `subscription_price_history_list` tool, and the Analysis spend forecast range slice.

Habits module:

| Table | Main columns |
|---|---|
| `habits` | id, name, icon, color, kind (`build`/`avoid`), target_type (`check`/`count`/`duration`/`weekly`), unit, target_value, times_per_week, reminder_time, start_date, notes, quit_reason, harm_per_slip, harm_per_minute, archived_at, created_at, updated_at |
| `habit_logs` | id, habit_id FK, date, value, note, mood, created_at, updated_at, UNIQUE(habit_id, date) |
| `habit_slips` | id, habit_id FK, date, time, amount, duration_min, severity (1–5), trigger, mood_before, mood_after, note, created_at, updated_at |
| `habit_urges` | id, habit_id FK, date, time, intensity (1–5), trigger, note, created_at |

| `journal_entries` | id, entry_date UNIQUE, title, mood (0–5), energy (0–5), gratitude, highlights, challenges, reflection_md, created_at, updated_at |
| `goals` | id, title, description_md, category, period (`year`/`quarter`/`month`/`custom`), start_date, target_date, status (`active`/`completed`/`paused`/`archived`), progress (0–100 manual), color, created_at, updated_at |
| `goal_milestones` | id, goal_id FK, title, done, due_date, position |

Skills module:

| Table | Main columns |
|---|---|
| `skills` | id, name, category, description_md, color, icon, status, progress (0–100), level (0–10), start_date, target_date, archived_at, created_at, updated_at |
| `skill_logs` | id, skill_id FK, date, minutes, progress_delta, note, created_at |
| `skill_goals` | id, skill_id FK, title, done, due_date, position |
| `skill_resources` | id, skill_id FK, title, url, kind (`link`/`book`/`course`/`doc`), status, notes |
| `skill_certificates` | id, skill_id FK, title, issuer, issued_on, expires_on, credential_id, url, attachment_id |

Notes module:

| Table | Main columns |
|---|---|
| `notebooks` | id, name, color, position |
| `notes` | id, title, body_md, notebook_id, pinned, color, type (`note`/`brainstorm`), source (`''`/`obsidian`), source_ref (vault-id:relative-path for Obsidian mapping), created_at, updated_at, archived_at |
| `note_links` | id, from_note_id FK, kind (`wiki`/`entity`), to_note_id (NULL for unresolved/non-note links), to_module, to_id, to_title, created_at |
| `brainstorm_cards` | id, note_id FK, text, color, x, y, converted_to_module, converted_to_id, created_at, updated_at |
| `note_templates` | id, name (unique, case-insensitive), description, icon, color, type, body_md, tags JSON, built_in, position, created_at, updated_at — 7 built-in templates seeded in migration v2; built-ins are read-only and local presets |
| `obsidian_vaults` | id, name, path (unique), enabled, push_local, last_sync_at, last_error, last_stats_json, created_at, updated_at — local device config (not synced) |
| `obsidian_files` | vault_id FK, rel_path, note_id, last_file_hash, last_note_hash, last_title, last_file_mod_time, synced_at, PK(vault_id, rel_path) — local sync mapping (not synced) |
| `notes_fts` | FTS5(title, body_md), synced by triggers or service on save |

Bookmarks module:

| Table | Main columns |
|---|---|
| `bookmark_collections` | id, name (unique per sibling parent case-insensitive), description, color, icon, position, parent_id (self FK CASCADE; nested subfolders), created_at, updated_at |
| `bookmarks` | id, url, canonical_url (unique partial index for duplicate detection), title, description, notes_md, site_name, author, favicon_url, image_url, domain, content_type (`article`/`video`/`image`/`document`/`code`/`social`/`product`/`audio`/`other`), reading_time_min, word_count, content_text, collection_id FK SET NULL, favorite, status (`unread`/`reading`/`read`/`archived`), source (`manual`/`import`/`ai`/`mcp`), metadata_status (`pending`/`ok`/`error`), metadata_error, fetched_at, link_status (`unknown`/`ok`/`redirect`/`broken`/`blocked`), link_status_code, link_final_url, link_checked_at, opened_count, last_opened_at, created_at, updated_at — tags use core `tags`/`tag_links` with module `bookmarks` |
| `bookmark_highlights` | id, bookmark_id FK CASCADE, quote, note, color, position, created_at, updated_at |
| `bookmarks_fts` | lazy FTS5(title, url, description, site_name, notes_md, content_text) external content over `bookmarks`, synced by triggers; LIKE fallback; central workspace search also indexes bookmarks |

Metadata/link fetches use HTTP GET with a 15s timeout, 2 MB HTML cap, readable-text extraction (word count/reading time), canonical tracking-parameter stripping, and SSRF protection that blocks loopback/LAN/link-local/multicast addresses by DNS + dial checks (including redirects). Link checks probe concurrently (4 workers) and store ok/redirect/broken/blocked status; import accepts Netscape HTML, JSON archive and plain URL lists; export writes Netscape HTML or JSON (collections, bookmarks, highlights) to `<dataDir>/exports/`. Collections form a nested tree (`parent_id`): names are unique among siblings, cycles/self-parenting/deep nesting are rejected, `ListCollections` returns direct and recursive bookmark totals, `BookmarkFilter.CollectionID` can include descendants via `IncludeSubcollections`, and deleting a collection deletes its nested subtree while unfiling every bookmark inside it.

Media library module:

| Table | Main columns |
|---|---|
| `media_entries` | id, title, media_type (`book`/`movie`/`series`/`anime`/`documentary`/`learning`), status (`wishlist`/`started`/`completed`/`dropped`), creator, year, description, cover_url, genres JSON, rating 0–5, favorite, notes_md, pages_total, pages_current, seasons_total, episodes_total, current_season, current_episode, duration_minutes, drop_reason, source/provider + source_id + source_url for metadata refresh, started_at, completed_at, dropped_at, created_at, updated_at; indexed by type/status, completion/drop dates, favorite and source; tags use core `tags`/`tag_links` with module `media` |
| `media_events` | id, entry_id FK CASCADE, kind (`created`/`status`/`progress`/`metadata`), from_status, to_status, message, created_at — per-entry watch/read history timeline |

Sections map types as Read (`book`), Watch (`movie`/`series`/`anime`) and Documentary & Learning (`documentary`/`learning`). Status transitions manage started/completed/dropped timestamps automatically, completion fills book page totals/season totals when known, dropped keeps page/season/episode progress plus an optional reason and logs a readable history message (for example “Dropped after page 120 of 300 · too slow” or “Dropped after S2 E2”). Online search uses free providers with 12s timeouts and 4 MB response caps: Google Books (books/learning), iTunes Search API (movies/documentaries), TVmaze (series) and Jikan/MyAnimeList (anime); results include cover/creator/year/description/genres and page/season/episode totals, and `RefreshEntryMetadata` refetches by stored provider/source id while preserving user progress/notes. Duplicate provider+source ids are rejected. Manual entry works for every type; the UI includes three section tabs, type/status/favorite/search filters, a cover grid, a reusable detail panel with progress controls, autosaved notes and history timeline, mobile modal detail, and online search/manual modals.

Business module:

| Table | Main columns |
|---|---|
| `clients` | id, name, company, email, phone, website, address, kind (`person`/`company`), status (`lead`/`active`/`inactive`), notes_md, archived_at, created_at, updated_at |
| `deal_stages` | id, name, position, is_won, is_lost (seeded: Lead, Contacted, Proposal, Negotiation, Won, Lost) |
| `deals` | id, title, client_id, stage_id, value, probability, expected_close_date, notes_md, position, closed_at, created_at, updated_at |
| `products` | id, name, description, price, unit, active, created_at, updated_at |
| `invoices` | id, number UNIQUE, client_id, issue_date, due_date, status, tax_percent, discount_amount, notes, subtotal, total, amount_paid, currency, created_at, updated_at |
| `invoice_items` | id, invoice_id FK, product_id, description, qty, unit_price, position |
| `invoice_payments` | id, invoice_id FK, date, amount, method, note, created_at |
| `money_categories` | id, name, kind (`income`/`expense`), color |
| `money_entries` | id, kind, date, amount, category_id, client_id, project_id, account_label, notes, attachment_id, recurring_rule_id (0 = manual), created_at, updated_at |
| `budgets` | id, name, category_id (NULL = overall), period (`monthly`/`weekly`/`yearly`), amount, rollover, warning_pct (50–99, default 80), alert_fired_period, alert_fired_status (device-local markers), enabled, created_at, updated_at |
| `recurring_money_rules` | id, name, kind (`income`/`expense`), amount, category_id, client_id, account_label, notes_md, frequency (`weekly`/`monthly`/`quarterly`/`yearly`), next_date, end_date, auto_post, is_subscription, reminder_days, active, last_posted_date, reminder_fired_for (device-local marker), created_at, updated_at |
| `subscription_price_history` | id, rule_id FK CASCADE, rule_name snapshot, old_amount, new_amount, old_frequency, new_frequency, changed_at; initial snapshot logged on create/conversion to subscription, rows logged on amount/frequency change only; indexed by (rule_id, id DESC) and changed_at |
| `time_entries` | id, project_id, task_id, client_id, description, started_at, ended_at, duration_minutes, billable, hourly_rate, invoiced, created_at, updated_at |

Money module (`internal/modules/money`, dedicated personal finance workspace; all tables prefixed `finance_` so they never collide with Business `money_*`):

| Table | Main columns |
|---|---|
| `finance_currencies` | code PK, name, symbol, decimals, created_at, updated_at — ~39 seeded common currencies, custom codes 3–6 letters supported |
| `finance_rates` | id, base_code FK, quote_code FK, rate (>0), source (`manual`/`auto`), fetched_at, updated_at, UNIQUE(base_code, quote_code) — manual overrides win |
| `finance_wallets` | id, name, kind, currency FK, opening_balance, institution, color, icon, include_in_total, archived, notes, sort_order, timestamps — live balance = opening + income − expenses − outgoing transfers + incoming transfers |
| `finance_categories` | id, name, kind (`expense`/`income`/`both`), parent_id self-FK CASCADE, color, icon (library key or short emoji, seeded by migration v3), sort_order, archived, timestamps — nested up to 8 levels, cycle/kind validation, natural-key sync |
| `finance_budgets` | id, name, amount, currency FK, kind (`expense`/`income`), category_id FK SET NULL, include_children, wallet_id FK SET NULL, period (`once`/`daily`/`weekly`/`monthly`/`yearly`/`custom`), period_days, start_date, end_date, start_time, end_time, rollover, warning_pct, auto_show, color, icon, notes, enabled, local-only `show_fired_key`/`alert_fired_key`, timestamps |
| `finance_transactions` | id, kind (`income`/`expense`), date, amount, currency FK, base_amount, base_rate, wallet_id FK CASCADE, category_id FK SET NULL, budget_id FK SET NULL, merchant, notes_md, import_hash, timestamps — indexed for date/wallet/category/kind/budget/currency/import dedupe |
| `finance_transfers` | id, date, from_wallet_id/to_wallet_id FK CASCADE, from_amount, to_amount, fee, from_currency, to_currency, notes, timestamps |
| `finance_subscriptions` | id, name, amount, currency FK, cycle (`weekly`/`monthly`/`quarterly`/`semiannual`/`yearly`/`custom`), interval_count, custom_days, next_billing_date, start_date, end_date, cancel_by_date, reminder_days, auto_renew, auto_post, notify_before_end, status (`active`/`paused`/`cancelled`/`ended`), wallet_id/category_id FK SET NULL, url, notes, color, icon, local-only `reminder_fired_for`, cancelled_at, timestamps |
| `finance_subscription_history` | id, subscription_id FK CASCADE, kind (`created`/`price_change`/`status`/`charged`), old/new amount, old/new cycle, message, created_at |
| `finance_recurring_rules` | migration v2: id, name, kind (`income`/`expense`), amount, currency FK, wallet_id/category_id/budget_id FK SET NULL, frequency (`daily`/`weekly`/`monthly`/`quarterly`/`semiannual`/`yearly`/`custom`), interval_count, custom_days, start_date, next_date, end_date, auto_post, reminder_days, notify, active, notes, color, icon, local-only `reminder_fired_for`, last_posted_date, timestamps; `finance_transactions.recurring_rule_id` FK SET NULL + index |
| `finance_plan_items` | id, date, kind (`income`/`expense`), title, amount, currency FK, wallet_id/category_id/budget_id FK SET NULL, notes, status (`planned`/`done`/`skipped`), posted_transaction_id FK SET NULL, timestamps |

Money behavior: every transaction stores a base-currency snapshot (`base_amount`, `base_rate`) used by all fast aggregates. Changing the reporting currency requires a rate path for every used currency and rebuilds snapshots; saving/deleting rates or auto-sync also refreshes snapshots. Rate resolution is a manual-first shortest-path graph: direct manual, direct auto, inverse, then multi-hop cross paths (e.g. USD → EUR → BDT). Auto sync calls configurable free provider templates (Frankfurter then open.er-api) from the 30-second money scheduler; manual pairs are never overwritten. Budget windows are computed for the current/scheduled/ended period in the budget's own currency with custom display windows (`start_time`/`end_time`, overnight supported), category-subtree and wallet scoping, explicit `budget_id` links or untagged fallback matching, chained rollover up to 24 prior periods (deficit resets carry), under/over status and max 8 active/upcoming auto-show envelopes on Overview. `QuickLogBudgetSpend` posts a real transaction against the envelope in one step, converting from budget to wallet currency when needed, accepting over-budget amounts. `GetPlan(start,days,currency)` (1–180 days) projects every active included wallet converted into the display currency, groups planned items, active subscription renewals and auto-show budget window openings per day, and reports lowest balance/deficit; posting a plan line creates a transaction and is idempotent, deleting that transaction reopens the line. Subscriptions auto-post due active `auto_post` renewals (bounded 24 cycles per run) and emit one cancel/renewal reminder per cycle when reaching the cancel deadline (`cancel_by_date` or `next_billing_date − reminder_days`); reminders stop after cancel/pause. Recurring rules (money migration v2) schedule personal income/expenses independently of subscriptions: due active `auto_post` occurrences post through the same transaction service with bounded 24-occurrence catch-up, log `recurring_rule_id`, advance by frequency/interval (clamped months), stop at end date, emit one upcoming reminder per occurrence in the `reminder_days` window (`notify` + local-only marker), and are projected in `GetPlan` as `recurring_income` / `recurring_expense` auto items that affect the daily balance. Deep `GetAnalysis` returns daily/weekly/monthly series, previous-period deltas, hierarchical category drill-down, merchants, wallet flows, weekday averages, ≤366-day heatmap, largest expense and insights, cached by Store.DataVersion + filter. Category icons: `icon` stores a frontend library key (validated to ≤40 chars on save) or a short emoji/symbol; money migration v3 seeds icons on all default categories without touching user customization, and `categoryIcon` is joined into transaction, budget, subscription, recurring-rule and plan-item payloads for consistent shared rendering. JSON export/import supports `replace` (ID-preserving full restore) and duplicate-safe `merge`; CSV import auto-creates missing wallets/categories/subcategories and uses exported `base_amount` fallback, dedupes via import_hash. JSON/CSV export files write to `<dataDir>/exports/`.

Schedule module:

| Table | Main columns |
|---|---|
| `calendar_books` | id, name, color, visible, kind (`local`/`ics`/`google`/`caldav`), created_at, updated_at |
| `ics_subscriptions` | id, book_id FK, url, refresh_minutes, etag, last_synced_at, last_error, created_at, updated_at |
| `calendar_accounts` | id, provider (`google`/`caldav`), name, book_id FK UNIQUE, calendar_id, server_url, username, sync_enabled, refresh_minutes, color, last_synced_at, last_error, sync_token, delta_token, created_at, updated_at (device-local; not Cloud Synced; credentials never stored here) |
| `calendar_event_map` | account_id FK, event_id (kept after local delete until remote delete propagates), remote_id, remote_etag, remote_updated_at, local_hash, last_synced_at, UNIQUE(account_id, remote_id) (device-local) |
| `events` | id, book_id FK, uid, source (`local`/`ics`/`google`/`caldav`), title, description, location, category, start_at, end_at, all_day, color, rrule, rrule_until, reminder_minutes_json, created_at, updated_at, UNIQUE(book_id, uid) |
| `event_links` | id, event_id FK, module, entity_id |

Derived data (project progress, streaks, invoice totals) is computed in Go/SQL and never stored stale. Exceptions: invoice totals are snapshotted on save for history.

---

## 7. AI Engine

### 7.1 Provider client (`internal/ai`)

- OpenAI-compatible: `GET {base_url}/models`, `POST {base_url}/chat/completions` (stream + non-stream, `tools`, `tool_choice: auto`), and `POST {base_url}/audio/transcriptions` (multipart audio upload for desktop/web voice capture and audio uploads; configured provider/model in `ai_transcription_provider_id` [device-local] / `ai_transcription_model`, 25 MB audio MIME allowlist, 90 s timeout, 4 MB response cap, errors redact the API key before truncation; audio bytes are never persisted by transcription). Android Quick Capture uses the native system speech recognizer instead and needs no transcription provider.
- API key read from keychain by `key_ref`; sent only in the `Authorization` header.
- One shared HTTP client with timeout; context cancellation stops streaming when the user presses Stop.
- Model fetch stores enabled/by-default-visible models in `ai_models`. Tool-capable flag: from model metadata if present, else name heuristic, else manual override in settings.
- KeyRoute preset row: `base_url = http://127.0.0.1:11435/v1`, default model `auto` (or any listed model), marked `is_keyroute_preset`.

### 7.2 Chat and tool loop

```
User message
  → save to ai_chat_messages (role=user)
  → build request: system prompt + history + enabled tool schemas (+ MCP client tools)
  → stream response; emit "ai:delta" events to UI
  → model returns tool calls?
       read tool  → run now, append result
       write tool → if auto_approve: run now; else: emit "ai:approval-request",
                    wait for UI decision (Approve/Reject), then run or skip
       delete tool → ALWAYS emit "ai:approval-request" and wait
  → append tool results; continue loop (max N steps, default 8)
  → final answer → save (role=assistant), emit "ai:done"
```

- Approval requests carry an id; the engine has a pending map `id → chan Decision`. A rejected call returns `{"ok":false,"error":"User rejected this action"}` to the model so it can respond politely.
- If the app closes or the user stops the message, pending approvals are canceled.
- Approval timeout: none (waits until the user decides or stops the message).
- System prompt includes: product name, today's date/time with timezone, user profile (name, week start, currency), short list of enabled modules, rules ("Ask for clear values; prefer tools over guessing; never invent IDs; respect user's language").
- Screen context (optional) is sent as an extra system note, e.g. `Current screen: project #12 "Website Redesign"`.

### 7.3 Audit and undo

- Every AI and MCP-invoked write/delete tool call inserts an `audit_log` row:
  - `before_json`: result of the module `get` tool before the change (NULL for create).
  - `after_json`: result after the change (NULL for delete, or full record for undo of delete).
  - `status`: `pending`, `applied`, `rejected`, `failed`, `undone`.
- Undo:
  - create → delete the created record (if it still exists unchanged; compare updated_at).
  - update → apply `before_json` through the module's update tool.
  - delete → re-create from `before_json` (same ID when possible; re-link tags/links).
- Undo also writes an audit log entry (`actor=user`, `kind=undo`).
- UI shows AI history per chat and a global audit list in Settings → AI (later: dedicated activity screen).

---

## 8. MCP

### 8.1 Persona as MCP server

- Hosted by the same local HTTP server (`internal/server`) on `127.0.0.1:11436` on desktop (settings key `mcp_port`). Android disables the local server through `LocalServerSupported() == false` and reports MCP unavailable.
- Endpoint: `/mcp` using MCP Streamable HTTP transport (JSON-RPC 2.0 over POST, optional SSE stream for server messages).
- Auth: `Authorization: Bearer <token>`. Token is 32 random bytes (base64url), stored in OS keychain (`local_tokens`), shown/copied/rotated in Settings → MCP. Missing/wrong token → 401. Requests are rate-limited lightly per token.
- Server info: name `persona`, version = app version. Capabilities: `tools` (and `resources` later for read-only pages).
- `tools/list` returns the registry tools (excluding tools disabled by config; none in read-only mode except read tools).
- `tools/call` executes the same handlers as the AI, with:
  - read-only mode: write/delete tools are rejected with a clear error.
  - audit: writes/deletes are logged with `actor=mcp`, snapshot before/after, no approval prompt (the outside AI client handles its own confirmation).
  - `mcp_call_log` row with duration and status.
- Delete confirmations: none on the server side, but every call is visible in the call log and audit log and can be undone from the UI.
- Settings shows ready-to-copy snippets, for example:

```json
{
  "mcpServers": {
    "persona": {
      "type": "http",
      "url": "http://127.0.0.1:11436/mcp",
      "headers": { "Authorization": "Bearer <token>" }
    }
  }
}
```

### 8.2 Persona as MCP client

- Config rows in `mcp_servers`:
  - `stdio`: `command`, `args_json`, `env_json`, `cwd`. Process started on demand (first use) and kept alive; restarted once on crash; stopped on app close. Logs (stderr) kept in memory ring buffer for debugging.
  - `http`: `url`, `headers_json` (supports bearer token/API key headers).
- On "Test connection": initialize, `tools/list`, store tools in `mcp_server_tools` (new tools enabled by default, removed tools dropped, existing keep their enabled flag).
- Enabled client tools are added to the AI tool list as `mcp_<server>_<tool>` (name sanitized to `[a-z0-9_]`, max 60 chars). Their kind is decided by annotations (`readOnlyHint`) or default to `write` (needs approval) when unknown.
- Tool results from outside servers are passed back to the model as text/JSON. Large results are truncated to a safe size (e.g. 50k chars) with a note.

### 8.3 Tool name map (examples)

| Module | Read tools | Write tools | Delete tools |
|---|---|---|---|
| projects | `projects_list`, `projects_get` | `projects_create`, `projects_update`, `projects_move_card` | `projects_delete` |
| todos | `todos_list`, `todos_get`, `todos_search` | `todos_create`, `todos_update`, `todos_complete`, `todos_move` | `todos_delete` |
| habits | `habits_list`, `habits_get` | `habits_create`, `habits_update`, `habits_log`, `habits_log_slip`, `habits_log_urge` | `habits_delete` |
| skills | `skills_list`, `skills_get` | `skills_create`, `skills_update`, `skills_log_progress`, `skills_add_resource`, `skills_add_certificate`, `skills_add_goal` | `skills_delete` |
| notes | `notes_list`, `notes_get`, `notes_search`, `notes_graph` | `notes_create`, `notes_update`, `notes_convert_idea` | `notes_delete` |
| bookmarks | `bookmarks_list`, `bookmarks_get`, `bookmarks_search`, `bookmarks_summary`, `bookmarks_collections_list/get`, `bookmarks_list_highlights` | `bookmarks_create`, `bookmarks_update`, `bookmarks_set_status`, `bookmarks_favorite`, `bookmarks_refresh_metadata`, `bookmarks_check_link`, `bookmarks_collections_create/update`, `bookmarks_add_highlight`, `bookmarks_update_highlight` | `bookmarks_delete`, `bookmarks_collections_delete`, `bookmarks_delete_highlight` |
| media library | `media_list`, `media_get`, `media_search`, `media_search_online`, `media_summary` | `media_create`, `media_update`, `media_set_status`, `media_refresh_metadata` | `media_delete` |
| business | `business_list_clients`, `business_get_client`, `business_list_invoices`, `business_list_deals`, `business_money_summary`, `business_time_summary` | `business_create_client`, `business_update_client`, `business_create_deal`, `business_move_deal`, `business_create_invoice`, `business_record_payment`, `business_add_money_entry`, `business_log_time`, `business_create_product` | `business_delete_client`, `business_delete_deal`, `business_delete_invoice`, `business_delete_money_entry`, `business_delete_time_entry` |
| schedule | `schedule_list_events`, `schedule_get_event`, `schedule_list_calendars` | `schedule_create_event`, `schedule_update_event`, `schedule_add_calendar`, `schedule_add_ics` | `schedule_delete_event`, `schedule_delete_calendar` |
| capture | — | `capture_quick` (natural-language todo/event/habit/note creation with undo) | — |
| journal | `journal_list_entries`, `journal_get_entry`, `journal_get_by_date`, `journal_summary` | `journal_save_entry` | `journal_delete_entry` |
| goals | `goals_list`, `goals_get`, `goals_summary` | `goals_create`, `goals_update`, `goals_set_progress`, `goals_add_milestone`, `goals_update_milestone` | `goals_delete`, `goals_delete_milestone` |
| analysis | `analysis_overview`, `analysis_trends`, `updates_list`, `updates_get` | `updates_generate` | `updates_delete` |
| search | `search_all` (query, optional module filter/limit; ranked FTS/LIKE workspace results) | — | — |
| business budgets & bills | `budgets_list/get/status`, `recurring_rules_list/get`, `upcoming_bills_list`, `subscriptions_summary`, `subscription_price_history_list` | `budgets_create/update` (rollover, warningPct), `recurring_rules_create/update` | `budgets_delete`, `recurring_rules_delete` |
| money (personal finance) | `money_get_settings`, `money_overview`, `money_analysis`, `money_convert_currency`, `money_list_currencies/rates/wallets/categories/transactions/budgets/subscriptions/plan_items`, `money_get_transaction`, `money_budget_statuses`, `money_get_budget_status`, `money_subscription_summary`, `money_subscription_history`, `money_list_recurring_rules`, `money_get_plan` | `money_update_settings`, `money_create/update_currency`, `money_save_rate`, `money_sync_rates`, `money_create/update_wallet`, `money_create/update_transfer`, `money_create/update_category`, `money_create/update_transaction`, `money_create/update_budget`, `money_quick_log_budget_spend`, `money_create/update_subscription`, `money_cancel_subscription`, `money_set_subscription_status`, `money_post_subscription_charge`, `money_create/update_recurring_rule`, `money_set_recurring_rule_active`, `money_post_recurring_rule`, `money_create/update_plan_item`, `money_post_plan_item`, `money_clear_plan_items` | `money_delete_currency`, `money_delete_rate`, `money_delete_wallet`, `money_delete_transfer`, `money_delete_category`, `money_delete_transaction`, `money_delete_budget`, `money_delete_subscription`, `money_delete_recurring_rule`, `money_delete_plan_item` |
| ai automations | `automations_list/get/runs` | `automations_create/update/run_now` | `automations_delete` |
| focus | `focus_list_sessions`, `focus_get_session`, `focus_active_session`, `focus_today_summary`, `focus_stats`, `focus_get_settings` | `focus_start_session`, `focus_pause_session`, `focus_resume_session`, `focus_complete_session`, `focus_cancel_session`, `focus_update_settings` | — |
| todos timeline | `project_timeline`, `tasks_list_dependencies`, `tasks_list_blocked` | `tasks_add_dependency`, `tasks_set_dates` | `tasks_remove_dependency` |
| backup | `backup_list`, `backup_status` | `backup_now` | — |

The exact list is finalized per module in M2–M11. Every tool has a one-line description and a strict JSON schema.

---

## 9. Local Server & Events

### 9.1 Local HTTP server (`internal/server`)

- Listen: `127.0.0.1:<port>`, default `11436`. Port conflict: show clear error and allow changing port in Settings.
- Android passes `Options.Disabled` so `Start()` refuses to bind and `/mcp` is not mounted; `ServerStatus.Available` is false and URL/token stay hidden. Desktop behavior is unchanged.
- Routes v1: `GET /health` (no auth, `{status, version, name}`), `/mcp` (MCP Streamable HTTP, bearer auth), `GET /api/v1/...` REST for the future mobile/headless client (design now, implement later).
- The desktop UI uses Wails bindings, not HTTP. HTTP is for outside tools and future clients.

### 9.2 Wails services

One Wails service per module plus core services. Each lives in `internal/appservice/` and is re-exported from root `appservice_*.go` files (KeyRoute pattern). Names: `TodayService`, `ProjectsService`, `TodosService`, `HabitsService`, `JournalService`, `GoalsService`, `SkillsService`, `NotesService`, `BusinessService`, `MoneyService`, `ScheduleService`, `CaptureService`, `AIService`, `MCPService`, `AnalysisService`, `BackupService`, `SyncService`, `SecurityService`, `DesktopService`, `SettingsService`, `SystemService`.

Rules:

- Methods take plain DTOs and return `(result, error)`. No Go `context` parameters (Wails limitation); the adapter uses `context.Background()` or the runtime context.
- No DB work in adapters; they call module services.
- After a mutation, the adapter emits `persona:changed` with `{module, action, ids}` so open screens refresh. Mutation methods also return the fresh record so the caller can update local state right away.

### 9.3 Events

| Event | Payload | When |
|---|---|---|
| `persona:changed` | `{module, action, ids}` | Any mutation (UI, AI, MCP, scheduler) |
| `ai:delta` | `{sessionId, messageId, text}` | Streaming token chunk |
| `ai:tool` | `{sessionId, call}` | Tool call started/finished |
| `ai:approval-request` | `{requestId, sessionId, tool, kind, summary, diff}` | Write/delete needs a decision |
| `ai:approval-resolved` | `{requestId, approved}` | Decision made |
| `ai:done` | `{sessionId, messageId, status}` | Answer finished/stopped/failed |
| `reminder:fired` | `{module, entityId, title, message, dueDate, dueTime}` | Reminder time reached (todos, habits, schedule, journal, weekly_review, business bills/subscriptions, **money subscription cancel/renewal + auto-show budget windows**, automation delivery, focus completion/breaks) |
| `analysis:weekly-nudge` | `{weekStart, weekEnd, day, time}` | Weekly review nudge claimed for the current week |
| `automation:changed` | `{action, id?, runId?, status?}` | Automation created/updated/deleted/run/acknowledged (UI refresh) |
| `automation:result` | `AutomationResult` | Automation run finished (Today banner/banner refresh; manual results toast) |
| `android:VoiceResult` | `{status: result/partial/error/end, transcript, error}` | Android native speech recognition result/error emitted by MainActivity (transcript/error length-capped) |
| `backup:progress` | `{runId, stage, percent}` | Backup/restore progress |
| `sync:changed` | `{action, status?, summary?}` | Cloud Sync status, sync cycle or attachment changes |
| `server:status` | `{running, port, error}` | Local server state changed |

Screens subscribe to `persona:changed` for their module and reload their lists (debounced ~150 ms). AI actions and MCP actions go through the same services, so every screen updates live.

---

## 10. Scheduler (`internal/scheduler`)

A small in-process job runner (ticker + job list, no external dependency):

| Job | Default | Owner |
|---|---|---|
| Task/event reminders | every 30 s scan | todos, schedule |
| Habit reminders | every 30 s scan | habits |
| Journal reminder | every 30 s scan; once/day after set time when no entry exists | journal |
| Weekly review nudge | every 30 s scan; configured weekday/time, skipped if week review saved | analysis |
| ICS refresh | per subscription `refresh_minutes` (default 60) | schedule |
| Google Calendar / CalDAV sync | every 60 s poll; each enabled connection syncs when `refresh_minutes` (default 15, min 5) elapsed | schedule |
| Google/CalDAV local save push | immediate best-effort background sync after event create/update/delete in a synced book | schedule/appservice |
| Auto backup | daily at set time (default 02:00) + on start if stale | backup |
| Daily report | 21:00 local | analysis |
| Weekly report | Sunday 18:00 local | analysis |
| Business recurring money | every 60 s tick: bill/subscription reminders (once per due occurrence, before posting) then auto-post due money entries with catch-up caps, then budget threshold/over alerts (once per period) | business |
| Personal money | every 30 s tick: auto-post due personal subscriptions and recurring income/expense rules (bounded catch-up), cancel/renewal + recurring-due reminders (once per cycle/occurrence), auto-show budget window reminders (once per window), and periodic auto exchange-rate sync (6 h, 1 h retry on error) | money |
| AI automations | every 30 s tick: claim due slot once and run with timeout/step cap; deliver notification/Today/journal | ai |
| Focus sessions | every 15 s tick: auto-complete due running/paused sessions (capped elapsed), emit completion/break reminders, log Business time and optional habit check-in | focus |
| Cloud Sync | every 60 s while open (enabled + auto + configured only) | backupsync |

- AI automations (`internal/ai/automations.go`, `automation_run.go`) run headless tool loops with a policy filter and bounded timeout (2 min) / steps (min of max steps and 12). `read_only` exposes and permits only `KindRead`; `auto_approve` executes writes (audited with `actor=automation`, undoable) but always denies `KindDelete`. Delivery hooks are wired in `main.go`/`automation_hooks.go` (`emitReminder` for notifications, shared journal draft merge that preserves existing fields/tags and never truncates user reflection). Cancelled/deleted runs are acknowledged and never delivered; Stop waits briefly for active runs. Schedules use local time with atomic `last_slot` claims and no catch-up for missed days.
- Business recurring rules expand upcoming occurrences with bounded caps; due auto-posting uses a mutex and per-rule/run occurrence caps; reminder markers are device-local and claimed atomically.

- Jobs are registered by modules in `Start(ctx)`.
- Google Calendar and CalDAV two-way sync live in the shared schedule module (`google.go`, `caldav.go`, `sync.go`, `accounts.go`). Google uses user-supplied OAuth desktop client credentials with PKCE S256 + a loopback callback on `127.0.0.1:53682`, `access_type=offline` and `prompt=consent`; access tokens refresh automatically, disconnect revokes the token. Google `events.list` uses `syncToken` incrementally (410 triggers a full resync), and create/update/delete push with `If-Match` ETags. CalDAV discovers collections via PROPFIND principal/calendar-home-set, reads via RFC 6578 `sync-collection` REPORT with `sync-token` (legacy PROPFIND fallback when unsupported), and writes events as iCalendar PUT/DELETE with `If-Match`; passwords use HTTP Basic auth. Local event changes hash the synced fields; conflicts compare local `updated_at` with remote `updated/last-modified` (newer wins, titles reported); remote deletion of a locally edited event keeps the local copy and recreates it remotely. Client ID/secret, Google tokens and per-account CalDAV passwords are stored only in `internal/secrets`; sync tokens and mapping rows are device-local and excluded from Cloud Sync. OAuth URLs are opened through `platformOpenURL` (desktop Wails browser manager, Android `OpenURL` bridge).
- Reminders emit `reminder:fired` (+ `analysis:weekly-nudge` for review nudges) and show an in-app toast. Desktop also sends a native notification through Wails `services/notifications` (Windows Toast, Linux D-Bus, macOS Notification Center) started once in `platform_desktop.go`; Android posts `application.Android.Notify` while backgrounded. Habit reminders check once per day per habit (`reminder_fired_date`), journal reminders once per day via `journal_reminder_fired_date` only when today's entry is missing, and weekly review nudges once per day via `weekly_review_nudge_fired_date` only when the current week has no `weekly_reviews` row. Missed reminders while the app was closed are not replayed in v1 (they are shown as "overdue" in Today instead).
- Job failures are logged and shown in Settings as last error; they never crash the app.

---

## 11. Backup & Restore

### 11.1 Backup engine (`internal/modules/backup`)

```
1. Open a read transaction. Run `VACUUM INTO '<tmp>/persona.db'` (consistent snapshot).
2. Copy attachments folder from data dir into '<tmp>/attachments/'.
3. Write manifest.json: app_version, schema_version, created_at, counts (rows per table),
   attachment_count, db_sha256.
4. Write settings.json: settings minus secret-like keys.
5. Zip '<tmp>' into <target folder>/persona-backup-YYYYMMDD-HHmmss.zip (deflate).
6. Apply retention: list persona-backup-*.zip in target folder, keep newest N (default 10), delete older.
7. Insert backup_runs row.
```

- Target interface for future providers:

```go
type Target interface {
    Name() string
    Save(ctx context.Context, localZipPath string) (remotePath string, err error)
    List(ctx context.Context) ([]Entry, error)
    Delete(ctx context.Context, remotePath string) error
}
```

`FolderTarget` is the v1 implementation. `GoogleDriveTarget` and `DropboxTarget` are added later as modules; they reuse the same zip builder and restore code.

### 11.2 Restore

1. User picks a zip. Read `manifest.json`, check `db_sha256` and schema version (refuse if schema is newer than the app).
2. Confirmation modal: "This replaces all current data." Offer a safety backup first (automatic `pre_restore` backup to the same folder).
3. Stop scheduler jobs, close AI streams, close DB connections.
4. Extract to a temp folder, replace `persona.db` (+ `-wal`/`-shm` removed) and `attachments/`, restore non-secret settings.
   Archive validation refuses symlinks/non-regular entries and enforces limits: 10,000 entries,
   2 GB per entry, 8 GB total, and compression ratio 200 above 8 MB. Extraction is
   size-bounded and the database checksum is re-checked after extraction.
5. Re-open DB, run migrations (if backup schema is older), restart modules/jobs.
6. Emit `persona:changed` for all modules; UI reloads. Errors roll back from the safety backup.

Backup staging directories and temp zip files are created inside the data folder
(`<dataDir>/persona-backup-*` / `<dataDir>/persona-restore-*`), not the process temp directory,
so the same code works on Android where `/data/local/tmp` is not writable.

Backup snapshots exclude Cloud Sync configuration settings (`sync_*`), device-local
sync metadata tables (`sync_local`, `sync_attachments`, `sync_meta`) and secrets.
Restore filters those keys as well. New M36 tables (`focus_sessions`, `task_dependencies`,
`tasks.start_date`) are migrated when restoring older backups; journal audio memos live under
the shared attachments folder and table and restore with the data folder. See `docs/CLOUD_SYNC.md`.

### 11.3 Cloud Sync (`internal/backupsync`)

Optional multi-device sync reusing a generic encrypted row-replication model:

1. User configures Supabase or Firebase in **Backup & Data → Cloud Sync**. Provider
   settings live in `settings` (`sync_*`); provider keys and the user-held Sync Key live
   in `internal/secrets`.
2. The Sync Key derives a space ID and AES-256-GCM key (PBKDF2-HMAC-SHA256). All row
   payloads, settings, tombstones and attachment blobs are encrypted client-side with
   AAD binding the space and key.
3. Each sync cycle lists remote objects for the space, adapts local rows/settings,
   converts foreign keys and polymorphic references to global sync UUIDs, resolves
   seed/natural-key identities, merges using per-item hashes plus Lamport clock LWW
   `(clock, deviceId)`, and writes with compare-and-swap (retry up to 5 on conflict).
4. Remote adapters (`providers.go`, `remote.go`) use space-scoped keys
   `<spaceID>/<table>/<uid>` and blobs `<spaceID>/<sha256>`; Supabase stores objects/blobs
   in two RLS-protected tables, Firebase uses Firestore REST with Auth + Storage. URLs,
   keys and response sizes are validated and errors redact secrets.
5. Attachment metadata syncs as rows (excluding device-local `stored_name`); missing files
   become placeholders and encrypted content-addressed blobs download on demand via the
   notes/skills/business preview getters or pending-attachment APIs.
6. Device-local tables `sync_local`, `sync_attachments`, `sync_meta` and
   `<dataDir>/sync/device.json` track mappings, hashes, clocks, blob status and device id.
   Changing key/provider/location resets mappings so data uploads fresh into the new space.
   Terminal-only `focus_sessions` sync (`completed`/`cancelled`; running/paused stay local)
   prevents duplicate time-entry/habit side effects across devices; `task_dependencies`
   uses natural key `taskUID|dependsOnTaskUID`; journal audio memos sync as `attachments`
   rows with `owner_module='journal'` and blobs under `attachments/journal/`.
   `ai_transcription_provider_id` and `ai_embedding_provider_id` are device-local settings
   (local provider row IDs never replicate); the model names still sync.

The engine is Wails-free and shared by desktop and Android. See `docs/ANDROID.md` for Android's Keystore-backed secret storage and auto-sync foreground service.

### 11.4 Selective clear data (`internal/app/clear.go`)

**Settings → Danger zone → Clear all data** deletes only user-selected data groups.

1. `clearSpecs()` defines 22 ordered categories: `projects`, `todos`,
   `planner`, `focus`, `habits`, `journal`, `goals`, `notes`, `skills`, `schedule`, `business`,
   `whiteboards`, `ai_chats`, `ai_automations`, `ai_providers`, `mcp`,
   `reports`, `tags`, `logs`, `attachments`, `secrets`, `settings`. Each spec lists its
   tables, optional `LIKE` patterns (business tables use `business%`), attachment owner
   folders and whether it clears settings, secrets or provider key references. Business
   includes `budgets`/`recurring_money_rules`/`subscription_price_history`; `ai_automations` clears run history and
   automations and stops active automation runs before deleting; todos clear includes
   `task_dependencies`; journal clears its audio memos (`owner_module='journal'`, files under
   `attachments/journal/`, path-sanitized); the global attachments category also covers
   journal memos and emits the `journal` change module; `focus` clears session history while
   keeping Business time entries and habit check-ins; AI categories also stop active streams.
2. `Runtime.ClearCategories()` counts rows per table plus attachment files, secret
   entries and non-system settings, returning `ClearCategory{Key,Label,Description,Count}`.
3. `Runtime.ClearData(keys)` validates keys, stops AI streams for AI categories, then in
   one transaction deletes the selected tables, cascades orphan `tag_links`,
   `activity_log`, `event_links` and attachment rows, and clears chosen secrets/settings.
   After commit it removes attachment files from disk, clears secrets, resets provider
   `key_ref` values when providers are kept but secrets cleared, and re-syncs MCP tools.
4. `DataService` exposes `ClearCategories` / `ClearData` over Wails and emits
   `emitChanged(module,"cleared")`, `ai:*`, `mcp:servers`, `mcp:calls` and
   `analysis:reports` events so open screens refresh. Tests use
   `secrets.NewFallback(path)` to avoid touching the real OS keychain.

---

## 12. Security

- Local server binds `127.0.0.1` only. Never `0.0.0.0`. On Android it is disabled entirely (no listener, no `/mcp`).
- AI keys and MCP tokens: OS keychain via `go-keyring` on desktop or Android Keystore-backed encrypted storage on Android through `internal/secrets`; fallback protected local file with a warning in UI.
- API keys and tokens are never written to logs, backups, exports, or the database (only a `key_ref`). When the local server is unavailable, MCP status hides URL/token.
- MCP server requires bearer token. Token can be rotated; old token stops working at once.
- Markdown rendering is sanitized (DOMPurify) before insert. Video iframes are sandboxed with a referrer policy, PDF previews use sandboxed `data:` iframes with no referrer, and whiteboard embeds accept only public `https://` URLs without `allow-same-origin`.
- File attachments: stored under `<data dir>/attachments/<module>/<generated-name>`; original name kept in DB. MIME sniffed; size limit setting (default 25 MB per file). Restore validates archive limits before and during extraction.
- AI cannot run shell commands or read arbitrary files. MCP stdio servers run as local user processes chosen by the user; this is stated in the UI.
- Optional app lock PIN: PBKDF2-HMAC-SHA256 (100,000 iterations) with a random 16-byte salt stored in `internal/secrets` (never in SQLite, backups, logs or Cloud Sync), constant-time verification, 5-attempt/30s lockout, locked shell on startup/restart and idle auto-lock. The PIN protects the UI, not database encryption; there is no recovery code.
- Clear data → secrets includes `app_lock` (along with API keys, MCP token, Sync key and sync provider keys) so a full secrets wipe also removes app lock.
- Frontend CSP (`frontend/index.html`): self scripts/styles, no remote scripts, `object-src 'none'`, `base-uri 'self'`, `form-action 'self'`; only self connections, with images/media restricted to self/data/blob and explicit remote media sources.
- Android WebView: main-frame navigation is allowlisted to `https://wails.localhost`; external `http`/`https` links open in the validated system browser and other schemes are rejected. The Wails bridge uses an origin-scoped `WebMessageListener` + document-start shim (no `addJavascriptInterface`), with message size limits. Manifest permissions and logging are minimized and sanitized.

---

## 13. Frontend Architecture

- **Shell** (`App.svelte`): sidebar (grouped sections), top bar (global search/command palette trigger, AI drawer toggle, notifications bell, network dot), main content area, AI drawer, toast host, modal host. On widths below 900px the sidebar becomes a slide-over drawer, a compact top bar appears, and a bottom navigation bar exposes Today, Planner, Todos, Schedule and More; desktop layout is unchanged at >= 900px. Weekly review nudges show a dismissible shell banner with a direct **Open weekly review** action.
- **Navigation**: one active screen state, plus sub-route state per screen (for example Business tab, open project id, note id). Simple history stack for Back/Forward inside the app; deep links not needed in v1.
- **State**: Svelte 5 runes in `lib/stores/`:
  - `app.svelte.ts` — theme, screen, current entity, server status, user profile.
  - `ai.svelte.ts` — current chat, streaming text, pending approvals, drawer open state.
  - `palette.svelte.ts` — command palette open state and commands.
  - `notifications.svelte.ts` — reminder/server notifications feed.
- **Data loading**: each screen loads its data in `onMount` / `$effect` through `lib/api/<module>.ts`, listens to `persona:changed`, and applies local updates from mutation results. No global cache library.
- **Shared component kit** (`lib/components/`): `Button`, `IconButton`, `Input`, `Select`, `Textarea`, `Checkbox`, `DatePicker` (native date/time inputs styled), `Modal`, `Drawer`, `ConfirmDialog`, `Toast`, `Chip`, `Tabs`, `Table`, `ProgressBar`, `ProgressRing`, `Heatmap`, `KanbanBoard`, `MarkdownEditor`, `MarkdownView`, `Chart` (line/bar/donut), `EmptyState`, `PageHeader`, `SearchInput`, `CommandPalette`, `AttachmentList`, `EntityPicker`, `TagPicker`, `AIToolCallCard`.
- **AI drawer**: mounted once in the shell; reads the active screen's `context` store value (e.g. `{module:"projects", id:12, label:"Website Redesign"}`) and sends it with new messages.
- **Error handling**: every API call wrapped in `try/catch`; errors shown as toasts; empty states show a clear next action; loading uses light skeletons.
- **Charts**: Chart.js with theme colors read from CSS variables; re-render on theme change.

---

## 14. Platform & Build

Windows, Linux, and Android share all `internal/**` logic, root `appservice_*.go` adapters, and
`frontend/src/**`. Platform folders hold only build assets and host plumbing:

- `build/windows/` — Windows build, icon, NSIS installer assets.
- `build/linux/` — Linux build, desktop entry, nfpm/AppImage assets.
- `build/android/` — Gradle host project, Java Wails host, manifest/icons, `scripts/androidtool`
  cross-platform build/device helper.

Platform-specific Go files are limited to genuine OS differences and use build tags:
`internal/app/paths_android.go` / `paths_desktop.go`, `internal/secrets/platform_android.go` /
`platform_keyring.go`, root `platform_android.go` / `platform_desktop.go`, and `main_android.go`.
Android implies the Go `android` and `linux` build tags; desktop-Linux-only files use
`//go:build linux && !android`.

| Target | Method | Output |
|---|---|---|
| Linux dev/run | `task dev` / `task run` | window with WebKitGTK |
| Linux package | `wails3 task linux:package` | `bin/persona`, `bin/persona.deb` (nfpm), `bin/persona-x86_64.AppImage` |
| Windows portable | `wails3 task windows:build` (on Windows) | `bin/persona.exe` (single file, embeds UI) |
| Windows installer | `wails3 task windows:package` (NSIS) | `bin/persona-amd64-installer.exe` |
| Android debug | `wails3 task android:run` (or `android:build` + `android:assemble:apk`) | debug APK installed in emulator/device |
| Android release APK | `wails3 task android:package` (arm64) or `android:package:fat` (arm64 + x86_64) | `bin/persona.apk` |
| Android Play bundle | `wails3 task android:bundle` / `android:bundle:fat` | `bin/persona.aab` |
| Headless (planned, not implemented) | future `cmd/personaserver` | UI + `/mcp` without a GUI |

- CGO is required (`gcc` on Linux, MinGW-w64 on Windows, NDK clang for Android) for `mattn/go-sqlite3`.
- Build tag `sqlite_fts5` is enabled in desktop and Android build flags for matching search behavior.
- Linux builds add the Wails `gtk3` tag (GTK 3 + WebKit2GTK 4.1). Remove it only on machines with GTK 4 + WebKitGTK 6.0.
- Android builds use `GOOS=android`, `CGO_ENABLED=1`, `-buildmode=c-shared`, NDK r26+, JDK 21,
  Android SDK platform 35 and build-tools 35; `androidtool` handles NDK discovery, compiler
  selection, Gradle wrapping, adb/emulator helpers on Windows/Linux/macOS. See `docs/ANDROID.md`.
- Frontend toolchain: Node 22+, `npm run build`, `npm run check` (`svelte-check`).
- Desktop packaging CI: `.github/workflows/desktop-packages.yml` runs on manual dispatch and `v*`
  tags, builds the Windows portable `.exe` + NSIS installer and Linux binary + `.deb` + AppImage
  on GitHub-hosted runners, verifies the Linux packages and `/health` smoke test, and uploads the
  artifacts with SHA-256 checksums.
- Release versions are kept aligned across `internal/app/app.go`, `build/config.yml`, Windows
  `build/windows/info.json`, Linux `build/linux/nfpm/nfpm.yaml`, and Android
  `build/android/app/build.gradle` (`versionName`/`versionCode`). See `docs/RELEASE.md`.

---

## 15. Testing

- Go unit tests next to packages: store migrations, module services (with temp SQLite DB), tool schemas/handlers, approval rules (auto-approve never bypasses delete), audit/undo round-trips, backup zip create → restore, ICS parsing, RRULE expansion, MCP server auth and `tools/list`/`tools/call`.
- `go test ./...` and `svelte-check` are the two required checks per milestone.
- No browser automation by default.

---

## 16. Risks and Mitigations

| Risk | Mitigation |
|---|---|
| Large scope (7 modules + AI + MCP) | Basic version of every module first; each module has a fixed checklist; deepen later |
| AI tool misuse (wrong deletes) | Approval step; deletes always ask; audit log with snapshots; undo; read-only mode for MCP |
| Edit conflicts between UI and AI | Services validate; `updated_at` check before undo; live refresh via `persona:changed` |
| SQLite + CGO build issues on Windows | Same toolchain as KeyRoute; MinGW-w64 documented; CI/Windows build on Windows |
| FTS5 missing in some builds | `sqlite_fts5` build tag in Taskfile; `LIKE` fallback |
| MCP SDK changes | Keep a thin `internal/mcp` layer; JSON-RPC types isolated so the SDK or a hand-written transport can swap |
| ICS feeds with odd recurrence | Support common RRULE subset (DAILY/WEEKLY/MONTHLY, INTERVAL, BYDAY, COUNT, UNTIL); unknown rules show first occurrence only and a notice in the subscription; never fail the whole sync |
| Backup size with attachments | Skip attachments over a size limit? No — include all, zip deflate; show size before backup; retention limits disk growth |
| Frontend/backend drift | Single tool registry; DTOs generated via bindings; `svelte-check` each milestone |
| Port 11436 in use | Configurable port; clear error; MCP stays off until resolved |

---

## 17. Key Defaults Reference

| Item | Default |
|---|---|
| Data folder | Windows `%APPDATA%\Persona`; Linux XDG data dir; Android `filesDir/Persona` (override with `PERSONA_DATA_DIR`) |
| Database | `persona.db`, attachments in `attachments/`, logs in `logs/` |
| MCP / local server | Desktop only: `127.0.0.1:11436`, path `/mcp`; disabled on Android |
| Dev Vite port | `9246` |
| KeyRoute preset | `http://127.0.0.1:11435/v1`, model `auto` |
| AI max tool steps | 8 per user message |
| Auto-approve | Off by default; deletes always ask |
| Backup retention | 10 backups; daily auto backup at 02:00 |
| Reports | Daily 21:00, weekly Sunday 18:00 |
| ICS refresh | 60 minutes |
| Activity statuses | Tasks: `open`, `done`, `canceled` |
| Task priorities | 0 none, 1 low, 2 medium, 3 high, 4 urgent |
