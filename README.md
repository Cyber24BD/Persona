# Persona

Persona is an AI personal manager for one person. It is a local-first desktop app for Linux and Windows. Your data and AI keys stay on your machine. There are no accounts, no cloud backend and no telemetry.

## What it does

- **Today**: one dashboard for tasks due today, overdue tasks, habits, schedule, active projects and the latest report.
- **Projects & Kanban**: projects with boards, editable columns, cards, drag and drop, keyboard moves and a list view.
- **Todos**: one unified task list for project tasks and standalone todos, with views (Today, Upcoming, Inbox, All, Completed), priorities, repeat, reminders and tags.
- **Habits**: check, count, duration, weekly and avoid habits, with check-ins, notes, moods, streaks, heatmap and reminders.
- **Skills**: skills with progress logs, goals, resources and certificate attachments.
- **Notes & Brainstorm**: Markdown notes in notebooks, live preview, autosave, FTS5 search, wiki links, backlinks, attachments, `.md` import/export and brainstorm idea boards with convert actions.
- **Business**: clients, deals pipeline, products and services, invoices with payments, money entries and categories, time tracking and an overview.
- **Schedule**: local calendar books, events with repeat rules and reminders, read-only ICS subscriptions, and Day/Week/Month/Agenda views.
- **AI Chat**: OpenAI-compatible providers (with a KeyRoute preset), streaming chat, tool calls for every module, approval cards, auto-approve per chat, audit log and undo.
- **MCP & Tools**: local MCP server on `127.0.0.1:11436/mcp` with a bearer token and read-only mode, plus an MCP client for `stdio` and `http` servers.
- **Analysis & Updates**: cross-module analysis screen with charts and daily/weekly progress reports with an optional AI summary and Markdown export.
- **Backup & Data**: one zip backup (database snapshot, attachments, manifest, non-secret settings), scheduled backups with retention, restore with checks and a safety backup, and a notes Markdown zip export.
- **Settings**: profile name, timezone, week start, currency, theme, local server, data folder, keyboard shortcuts and app info.

## Local-first and security

- All data is in one local SQLite database and a local attachments folder.
- AI API keys and the MCP token are stored in the OS keychain. If the keychain is not available, Persona uses a local fallback file with mode 0600.
- No secret keys, tokens or passwords enter backups, `settings.json`, logs or the database.
- The local server binds only to `127.0.0.1`.

## Tech stack

Go 1.27, Wails v3, SQLite (`mattn/go-sqlite3`, CGO), Svelte 5, TypeScript, Vite 8, Tailwind CSS v4 and `lucide-svelte`.

## Requirements

- Go 1.27 with CGO enabled
- Wails v3 CLI: `go install github.com/wailsapp/wails/v3/cmd/wails3@latest` (add `~/go/bin` to `PATH`)
- Node 22 or newer for the frontend
- Windows: MinGW-w64 gcc (for example `C:\mingw64\bin`) on `PATH`
- Linux: GTK 3 and WebKit2GTK 4.1 development packages (the build uses the `gtk3` tag)
- Optional: NSIS (`makensis`) for the Windows installer; `nfpm` (through `wails3 tool package`) and `linuxdeploy` for Linux packages

## Build and run

```bash
# Generate Wails bindings (after Go service changes)
wails3 generate bindings -clean=true -ts -i

# Frontend checks and build
cd frontend
npm install
npm run check
npm run build
cd ..

# Tests
go test ./internal/...
go test -tags sqlite_fts5 ./internal/...
go vet ./internal/... .

# Run in development mode (hot reload)
wails3 dev -config ./build/config.yml

# Production build for the host OS
wails3 build
# or: go build -tags "production,sqlite_fts5" -trimpath -buildvcs=false -o bin/persona .
```

Windows builds use `-tags production,sqlite_fts5 -ldflags="-w -s -H windowsgui"` and the generated `wails_windows_amd64.syso` for the icon and version info. Linux builds use `-tags gtk3,production,sqlite_fts5`.

If `task` is installed, `task test` runs the Go tests (plain and `sqlite_fts5`) and the frontend checks.

## Packaging

- **Windows portable**: `bin/persona.exe` (single file, assets embedded).
- **Windows installer**: `wails3 task windows:package` (needs `makensis` on `PATH`).
- **Linux**: `wails3 task linux:package` builds the binary, a `.deb` package and an AppImage.

See [docs/RELEASE.md](docs/RELEASE.md) for the full release checklist.

## Data locations

- Windows: `%APPDATA%\Persona`
- Linux: `$XDG_DATA_HOME/persona` or `~/.local/share/persona`
- Override: set `PERSONA_DATA_DIR` to any folder

Inside the data folder: `persona.db` (SQLite), `attachments/`, `exports/`, `logs/`, and `secrets.fallback` when the OS keychain is not available.

## Documentation

- [docs/USAGE.md](docs/USAGE.md): how to use each screen, AI, MCP, backup and restore
- [docs/PLAN.md](docs/PLAN.md): product plan and scope
- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md): technical design
- [docs/DESIGN.md](docs/DESIGN.md): UI design language
- [docs/RELEASE.md](docs/RELEASE.md): release checklist
- [docs/PROGRESS.md](docs/PROGRESS.md): milestone status and decisions
