<div align="center">
  <img src="build/appicon.png" alt="Persona app icon" width="96" height="96" />

  <h1>Persona</h1>

  <p><strong>Your work, habits, notes, money, budgets, calendar and AI — in one private workspace on Windows, Linux and Android.</strong></p>

  <p>
    <a href="LICENSE.md"><img src="https://img.shields.io/badge/license-MIT-4f46e5.svg" alt="MIT License" /></a>
    <a href="go.mod"><img src="https://img.shields.io/badge/Go-1.26+-00ADD8?logo=go&logoColor=white" alt="Go 1.26+" /></a>
    <a href="https://v3.wails.io/"><img src="https://img.shields.io/badge/Wails-v3-E34F26" alt="Wails v3" /></a>
    <a href="frontend/package.json"><img src="https://img.shields.io/badge/Svelte-5-FF3E00?logo=svelte&logoColor=white" alt="Svelte 5" /></a>
    <a href="#-quick-start"><img src="https://img.shields.io/badge/platform-Windows%20%7C%20Linux%20%7C%20Android-0f7a7a" alt="Windows, Linux and Android" /></a>
    <img src="https://img.shields.io/badge/local--first-no%20telemetry-157f52" alt="Local-first, no telemetry" />
  </p>

  <p>
    <a href="#-why-persona"><strong>Why Persona?</strong></a> ·
    <a href="#-quick-start"><strong>Quick start</strong></a> ·
    <a href="#-features"><strong>Features</strong></a> ·
    <a href="#-architecture"><strong>Architecture</strong></a> ·
    <a href="#-contributing"><strong>Contributing</strong></a>
  </p>
</div>

---

## 💡 Why Persona?

Persona is a **local-first AI personal manager for one person**. It runs as a native app on Windows, Linux, and Android from one shared Go + Svelte codebase, keeps everything in one local SQLite database, and connects your projects, tasks, habits, notes, skills, **personal money & budgets**, business, and calendar through a single tool registry that both AI chat and MCP clients can use.

<table>
  <tr>
    <td width="33%" valign="top">
      <h3>🔒 Private by default</h3>
      <p>No accounts, no cloud backend, no telemetry. Your data stays on your machine, and API keys live in your OS keychain.</p>
    </td>
    <td width="33%" valign="top">
      <h3>🤖 AI that can act</h3>
      <p>Bring any OpenAI-compatible provider. Chat with streaming responses, approvals, an audit log, and undo for every tool call.</p>
    </td>
    <td width="33%" valign="top">
      <h3>🧩 One connected system</h3>
      <p>Projects, todos, notes, habits, schedule, and business data share one modular backend and one tool registry (with a local MCP server on desktop).</p>
    </td>
  </tr>
</table>

> [!NOTE]
> Persona makes network requests only when you configure them: AI providers, your own MCP servers, read-only ICS calendar subscriptions, and optional Cloud Sync through Supabase or Firebase.

## 🖼️ Preview

<p align="center">
  <img src="docs/assets/preview-schedule.png" alt="Persona Schedule month view with category filters and birthdays" width="49%" />
  <img src="docs/assets/preview-plan.png" alt="Persona category plan view grouped by event category" width="49%" />
</p>

<p align="center"><sub>Schedule month view and category plan view shown with sample data.</sub></p>

## ✨ Features

| Module | What you can do |
|---|---|
| **Today** | See tasks due today, overdue work, habits, schedule, active projects, goals snapshot, daily journal card, focus timer/start card, blocked-task dependency warnings, recent AI automation results banner, and the latest report in one dashboard. |
| **Quick Capture** | Press `Ctrl+Shift+Space` (or the ⚡ Capture button) on any screen and type or **speak** one sentence. On Android, native speech recognition (system recognizer, no transcription provider needed) fills the capture bar; on desktop/web, record audio or upload an audio file and transcribe it with your configured OpenAI-compatible provider. On-device parsing turns it into a todo, calendar event, habit, note or goal with live preview, dates/times, repeats, durations, priorities, tags, reminders, and instant undo for AI/MCP. Works offline on desktop and Android. On Android, share text/links from any app into Quick Capture and use home-screen widgets. |
| **Android Share & Widgets** | **Share-to-Persona** from the Android share sheet (single/multiple text/links, cold start and lock-screen safe) prefilled into Quick Capture with a Shared banner. Three home-screen widgets in the Persona palette (light/dark): **Today** (due/overdue/habit stats + adaptive task rows with one-tap complete), **Habits** (progress bar + adaptive habit rows with one-tap check-in), and **Quick Capture** (one-tap launcher). Widget data and actions run through the same shared Go services/database (headless JNI bridge), never duplicated in Java. |
| **Projects & Kanban** | Organize projects with categories, tags, clients, collaborators, updates, rich article pages, boards, editable columns, drag-and-drop cards, and list views. Add **task start/due dates and dependencies** (blocks/blocked-by, cycle and cross-project validation), then open the project **Timeline** tab for a Gantt chart with dependency arrows, critical path, projected dates and late/overdue/missing-date warnings. Blocked-task warnings also appear on Today. |
| **Todos** | Manage project tasks and standalone todos in Today, Upcoming, Inbox, All, and Completed views with priorities, start/due dates, repeats, reminders, tags and dependencies. |
| **Daily Planner** | Time-block your day on a vertical 24-hour timeline: drag blocks to move, pull edges to resize, click open slots to add, quick blocks (deep work, task sprint, admin, break, personal), link open tasks (completing the block completes the task), track planned/free/done stats and category breakdown. Blocks sync via Cloud Sync and are editable by AI/MCP tools. Start a **Focus/Pomodoro session** directly from a planner block, task or Today. |
| **Focus / Pomodoro** | Start timed focus sessions (25/50/90 or custom minutes, optional 5/10/15-minute break, or no break) from a task, planner block, Today, Todos or the Focus screen. Pause/resume/finish/cancel with a live countdown ring; completing a session auto-logs a Business time entry (idempotent), optionally logs a build habit check-in, marks the linked planner block done, and sends focus-complete/break reminders. Focus stats, streaks, daily bars and top tasks/projects appear on Today, the Focus screen and Analysis; managed by `focus_*` AI/MCP tools. |
| **Habits** | Track check, count, duration, weekly, and quit/avoid habits with streaks, heatmaps, notes, moods, and reminders. For quitting habits: log slips (time, count, duration, trigger, mood), resisted urges, clean-streak timer, and harm analysis by time of day and trigger. |
| **Reminders & nudges** | Per-habit reminders, optional daily journal reminder (skipped when today's entry exists), weekly review nudges (skipped when the week's review is saved), upcoming recurring bill/subscription reminders, **personal subscription cancellation/renewal alerts**, and **auto-show budget windows** (for example Dinner at night). Fire while Persona runs, with in-app toasts, native desktop notifications (Windows Toast, Linux D-Bus, macOS Notification Center) and Android local notifications when backgrounded; weekly nudges open a banner straight to the review wizard. |
| **Goals** | Set quarterly, yearly, monthly or custom goals with categories, dates, colors, tags and milestones. Progress is derived from completed milestones (or manual when none), completing all milestones completes the goal, and stats show active/completed, average progress, due soon/overdue and category breakdown. AI/MCP tools with undo. |
| **Journal** | Write one daily entry per day with title, mood 1–5, energy 1–5, gratitude, highlights, challenges, a Markdown reflection and tags. Record or upload **audio memos** on any entry and play them inline (stored under `attachments/journal/`, synced/backed up/cleared with the entry). Customize every mood/energy/section label and prompt, hide sections, configure autosave delay, use the completion ring + prompt shuffle/insert, browse a mood-colored calendar, click mood distributions to filter entries, and see streaks/averages. AI/MCP tools included. |
| **Analysis deep insights** | Same shared analysis engine on Windows, Linux and Android: forecasts, correlations, goal pacing, weekly review wizard, analytics covering indexes and write-version result cache; weekly reviews sync/backup as `weekly_reviews` and reports. |
| **Skills** | Log progress, set goals, collect resources, and attach certificates to the skills you are building. |
| **Notes & Brainstorm** | Write Markdown notes in notebooks with live preview, autosave, FTS5 search, wiki links (including Obsidian `[[Note|Alias]]`, `[[Note#Heading]]` and folder-path syntax), contextual backlinks, attachments (including inline **audio memos**), `.md` import/export, **7 built-in + custom note templates** with placeholders, **two-way Obsidian vault sync** (pull/push/rename/delete/conflict reporting, optional push of local notes), idea boards, and an interactive note knowledge graph with unresolved ghost nodes, entity links, filters, drag/zoom, hub stats and neighbor/backlink inspection. |
| **Whiteboards** | Plan on an infinite canvas with templates, a flow builder with `+` child branches and YES/NO decisions, rich shapes, charts, embeds, and linked Persona cards. |
| **Money (personal finance)** | A dedicated flexible money workspace: **wallets/accounts** in any currency (cash, bank, card, savings, e-wallet, investment, loan, other) with derived balances, net worth, opening balances, cross-currency **transfers** with optional fees, and multi-level **categories/subcategories** (nested to 8 levels) with a **curated category icon library** (~100 minimal icons, searchable picker, auto-suggest from name, custom emoji/symbol and custom color), shown across category rows, transactions, budgets, plans and recurring rules. **Transactions** for income/expense with wallet currency, base-currency snapshots, merchant, notes, optional budget link, filters, pagination, CSV import/export, full JSON export/restore/merge. **Flexible budgets/envelopes**: one-off events (Dinner tonight with 50 in any currency and a 18:00–23:00 auto-show window), daily/weekly/monthly/yearly/custom N-day cycles, category subtrees, wallet scope, rollover (up to 24 periods), warning threshold, under/over tracking, quick high/low actual logging and once-per-window auto-show reminders. **Flexible plan** for the next N days (1–180) projecting wallet total + planned income/expenses + subscription renewals + budget windows, with lowest balance/deficit warnings and posting planned lines with actual amounts. **Subscription handler**: cycles, next billing, cancel-by date, reminder days, auto-renew, optional auto-post charges, cancel-before-renewal notifications, pause/resume/cancel/reactivate, price/cycle/status history, monthly/yearly base totals. **Recurring rules** for personal income and expenses (salary, rent, bills, allowances): daily/weekly/monthly/quarterly/semiannual/yearly/custom schedules, auto-post with bounded catch-up, upcoming reminders, pause/resume, manual post-now, and inclusion in the flexible plan projection. **Multi-currency**: ~39 seeded currencies + custom codes, manual direct rates, automatic free-provider sync (manual always wins), inverse and multi-hop cross conversion, reporting-currency switching with base snapshot rebuilds, and a live converter. **Deep analysis**: animated income/expense/net trend, hierarchical category drill-down with shares/averages, top merchants, wallet flows, weekday patterns, daily heatmap, previous-period deltas, savings rate, largest expense and data-backed insights. Managed by `money_*` AI/MCP tools with undo, indexed for high-volume data, included in backup/Cloud Sync/Clear, and surfaced on Today with one-tap budget logging. |
| **Business** | Run clients, deals pipeline, products and services, invoices and payments (with print-ready HTML invoice export, recurring invoice series, filtered CSV exports), money entries and categories, time tracking, **monthly/weekly/yearly category budgets with rollover, custom warning thresholds, per-period threshold alerts, progress status**, **recurring income/expense rules that auto-post money entries**, upcoming bills, and a **subscription tracker** with monthly/yearly cost, renewal reminders and **price-change history** surfaced in Analysis. |
| **Schedule** | Plan with calendar books, categories, birthdays, repeating events, reminders, read-only ICS subscriptions, one-click `.ics` import into a new local calendar (merge by UID), and `.ics` export of all local events (with alarms and repeat rules). |
| **Google Calendar & CalDAV sync** | Two-way calendar sync in the shared schedule module: bring your own Google OAuth desktop client (PKCE + loopback callback, token refresh/revoke) or connect a CalDAV collection (discovery, Basic auth with app password). Incremental sync tokens, local create/edit/delete push, remote create/edit/delete pull, `If-Match` conflict checks and newer-wins conflict reporting, retry on expired tokens, and device-local sync mappings. Client secret, tokens and CalDAV passwords live only in the OS keychain / Android secure storage. |
| **AI Chat** | Chat with OpenAI-compatible providers (including KeyRoute preset and quick presets for Ollama, LM Studio, OpenAI, OpenRouter, Groq, DeepSeek, xAI and Together), stream replies, call tools across every module, approve writes, audit actions, and undo changes. |
| **AI Automations** | Schedule user-defined AI jobs (daily, weekdays, weekly or monthly at a chosen time) with their own prompt, provider/model, tool policy (`read_only`, or `auto_approve` writes with delete tools always blocked) and delivery to native notifications, the Today banner and/or a journal draft. Run now, inspect run history, dismiss results on Today, and manage everything with `automations_*` AI/MCP tools. |
| **MCP & Tools** | On desktop, run a local MCP server at `127.0.0.1:11436/mcp` with bearer-token auth and read-only mode; on every platform connect to external `stdio` or `http` MCP servers. Android disables the local listener and shows it as unavailable. |
| **Analysis & Updates** | Deep cross-module insights: mood & energy 7-day forecasts and trend slopes, habit weekly trend/forecast, goal pacing/projections, Pearson correlations across up to 180 days, data-backed highlights, a 4-step Weekly Review Wizard (with optional AI draft), a **spend forecast card** (budget progress, projected month-end spend, upcoming bills, subscription costs), a **Focus sessions card** (focus time, completion rate, daily bars, top tasks/projects, streaks), plus daily/weekly reports with AI summaries and Markdown export. Analytics use covering indexes, bounded windows and a write-version cache for large datasets. |
| **Backup & Data** | Create one zip backup with a database snapshot, attachments, manifest, and non-secret settings. Schedule backups, restore with validation, export notes as Markdown, and optionally sync devices end-to-end encrypted through Supabase or Firebase with on-demand attachment download. |
| **Settings** | Configure profile, timezone, week start, currency, theme, local server, optional PIN app lock with auto-lock, data folder, keyboard shortcuts, and app info. |

<details>
<summary><strong>Recent highlights</strong></summary>

- **Android status bar, launch screen & stale-image fix (v0.3.7)**: native status/navigation bars and root backdrop now follow Persona's own light/dark theme (synced via bridge + saved natively) instead of the phone's dark mode, so the status bar no longer turns black; Android 12+ splash uses the Persona paper backdrop and current launcher icon; WebView HTTP cache clears once per APK update so old images/covers aren't shown.
- **Stable Android release signing (v0.3.6)**: APKs now use one persistent Persona release keystore outside the repo instead of a machine-specific debug key, so future versions install as in-place updates (same package, stable certificate, higher `versionCode`) with data preserved; build.gradle auto-detects env vars or `~/.persona/android/persona-release.properties`.
- **Optimized mobile headings & banners (v0.3.5)**: the auto-show budget banner and weekly review banner now stack cleanly on phones (full-width title/meta, wrapped text, action row below), so budget names no longer collapse to a single letter or show `B...`; all chips stay single-line (`Active now`, `Archived`, etc.); Money overview, budget, recurring, subscription, account, currency and Today budget/renewal headings wrap cleanly instead of truncating.
- **Readable tables & transaction rows (v0.3.4)**: data tables in Business (products, invoices, money entries, time entries) and invoice detail become labeled cards on phones instead of unreadable squeezed columns; Money transaction rows drop the cramped date column, give title/category/kind/wallet real room with wrapping + tooltips, move date/actions to a calm second row; overview recent transactions, budgets, recurring rules and plan items no longer collapse into `...`; category table header/rows aligned.
- **Custom dropdown UI (v0.3.3)**: every native `<select>` app-wide now opens a shared themed dropdown layer instead of Android WebView’s giant OS dialog — compact rounded panel, searchable long lists, grouped options, keyboard navigation, checkmark selection, fixed/anchored positioning with auto above/below/keyboard-sheet modes, custom category icons/colors in options, and full compatibility with existing `bind:value`/`onchange` handlers.
- **Wallet flows responsive fix (v0.3.2)**: Wallet flow cards now separate balance and currency clearly, truncate long names/amounts safely, and stack In/Out flow tiles automatically when the card is narrow — no more joined labels like “InBDT” or cramped overflow on phones.
- **Beautiful category icons (v0.3.1)**: Money categories now use a curated library of ~100 minimal Lucide icons with soft color-tinted tiles, searchable icon picker, auto-suggest from the category name, custom emoji/symbol support, custom color picker, and seeded icons for every default category. Icons appear in Categories, Transactions, Overview active/recent lists, Budgets, Plan items and Recurring rules.
- **Android keyboard & mobile editing (v0.3.0)**: app-wide visual-viewport keyboard handling keeps focused inputs, textareas, markdown editors and modals visible above the Android soft keyboard; modals now pin to the visible viewport with a fixed header/footer and scrollable body, bottom navigation hides while typing, Notes/AI compact their chrome during editing, Notes footer controls become a single compact scrollable row, and Markdown/Article formatting toolbars stay on one line with horizontally scrollable tools and a pinned Preview/Edit button.
- **Money workspace (v0.2.0)**: a complete personal finance module with wallets, multi-currency accounts and transfers, nested categories, income/expense ledger with pagination and CSV/JSON import/export, flexible one-off/rolling/custom budgets with under/over quick logging, auto-show Dinner budgets at night, next-N-days cash-flow planning with actual posting, subscription auto-post/cancel reminders/history, manual + auto exchange rates with multi-hop conversion, animated deep analysis, `money_*` AI/MCP tools, backup/Cloud Sync/Clear integration, and a Today money card with one-tap budget spend logging.
- **Quick Capture** (`Ctrl+Shift+Space`): one sentence becomes a task, event, habit, note or goal, with a live preview of the parsed date, time, repeat, priority, tags and reminder — no AI provider needed.
- **Journal**: a daily check-in with mood, energy, gratitude, highlights, challenges and Markdown reflection, a mood-colored month calendar, streaks and averages, search/filter timeline, and a Today prompt.
- **Goals**: OKR-style goals with periods, categories, tags, milestones, derived progress, due/overdue tracking and AI/MCP tools.
- **Note graph**: visualize notes and resolved `[[wiki]]` links in an interactive SVG graph with selection highlighting and open-note action.
- **Universal search**: `Ctrl+K` upgrades to a ranked FTS5 index across projects, todos, journal entries, goals, notes, habits, clients, invoices and **money transactions** (with LIKE fallback on builds without FTS5), module filter chips, highlighted snippets, recent search history, and a read-only `search_all` MCP/AI tool.
- **Budgets, bills & subscriptions**: category and overall budgets with progress/alert status, recurring money rules that auto-post due entries and catch up safely, upcoming bill timeline, subscription monthly/yearly totals, and native bill reminders.
- **AI Automations**: scheduled AI jobs with prompts, provider/model, read-only or auto-approve tool policy, notifications/Today banner/journal draft delivery, manual run, run history and MCP/AI management tools.
- **Voice capture & audio memos**: Android native speech into Quick Capture (system `SpeechRecognizer`, runtime `RECORD_AUDIO`), desktop/web recording or upload → configured `/audio/transcriptions` provider, plus inline audio memos on Journal entries and Notes.
- **Focus/Pomodoro**: timer sessions from tasks/planner blocks/Today, pause/resume/cancel, break reminders, automatic Business time logging and optional habit check-ins, Today/Focus/Analysis stats.
- **Project Gantt & dependencies**: task start/due dates, blocks/blocked-by dependencies with cycle/cross-project validation, project Timeline tab with critical path and late/overdue warnings, Today blocked-task card.
- **Budget upgrades**: rollover unused budget into the next period (chained, deficit resets), custom warning threshold per budget (50–99%), once-per-period warning/over native alerts, and logged subscription price/frequency changes shown as an Analysis price-change timeline with monthly delta.
- **Exports**: Schedule `.ics` calendar export, Journal Markdown export, print-ready HTML invoice export, and filtered invoices/money CSV exports (open saved files in a browser/spreadsheet; invoices print to PDF).
- **AI memory**: persistent facts/preferences injected into every system prompt, managed from AI Chat → Providers or tools (`ai_memory_list`/`add`/`update`/`delete`).
- **Notes RAG**: OpenAI-compatible embeddings indexing of active notes with semantic search + keyword fallback (`notes_semantic_search`).
- **Desktop shell**: system tray, global Quick Capture hotkey `Ctrl+Shift+Space`, start-on-login toggle, and GitHub Releases update check with startup toast and Settings card.
- **App lock**: optional salted-PIN screen lock stored in OS keychain / Android Keystore secure storage, with lock screen keypad, failed-attempt lockout, manual lock (`Ctrl+Shift+L`), and idle auto-lock (1–60 minutes).
- **Projects** now include categories, tags, clients, collaborators, project updates, and a rich article editor with image uploads, image URLs, and video embeds.
- **Schedule** now includes event categories, a dedicated Birthday category and yearly birthdays, upcoming birthday lists, category filters, and category-grouped planning views.
- **Habits** uses a calmer daily check-in layout with clearer progress and multi-habit management.
- **Whiteboards** include a flow builder with `+` child branches, YES/NO decision paths, auto-arrange, rich shapes, charts, and embeds.

</details>

## 🏗️ Architecture

Persona is a **modular monolith**: one binary (or Android shared library), one process, one local database. Each feature is a Go package that owns its tables and registers tools once for both AI chat and MCP. Windows, Linux, and Android use the same backend, Cloud Sync engine, and responsive Svelte UI; platform folders hold only build assets and native host plumbing.

```mermaid
flowchart LR
    UI["Svelte 5 UI"] <-->|"Wails bindings + events"| W["Wails services"]
    W --> R["Module registry"]
    R --> M["Projects · Todos · Habits · Skills<br/>Notes · Schedule · Business · Money<br/>Analysis · Backup"]
    R --> AI["AI engine + approvals"]
    R --> MCP["MCP server + client"]
    R --> S["Background scheduler"]
    M --> DB[("SQLite + attachments")]
    AI --> DB
    MCP --> DB
    S --> DB

    AI -.->|"optional"| LLM["OpenAI-compatible API"]
    MCP -.->|"optional"| EXT["External MCP servers"]
    M -.->|"optional"| ICS["ICS calendar feeds"]
```

- **Go 1.26 + Wails v3** for the desktop shell, native webview, and Android native WebView host (`build/android` loads the shared Go code as `libwails.so`).
- **SQLite** (`mattn/go-sqlite3`, CGO) with migrations owned per module and FTS5 under the `sqlite_fts5` build tag (enabled on desktop and Android).
- **Svelte 5 + TypeScript + Vite 8 + Tailwind CSS v4** for one responsive UI: desktop sidebar, or mobile drawer + bottom navigation below 900 px.
- **OS keychain** (`zalando/go-keyring`) on desktop and **Android Keystore-backed encrypted storage** on Android for AI keys, MCP tokens, Cloud Sync provider keys and Sync Key, with a `0600` fallback file when unavailable.
- **Local HTTP server** bound only to `127.0.0.1:11436` on desktop (disabled on Android; the shared MCP client and Cloud Sync still work).

## 🚀 Quick start

### Requirements

| Tool | Version / notes |
|---|---|
| **Go** | 1.26 or newer with CGO enabled |
| **Wails v3 CLI** | `go install github.com/wailsapp/wails/v3/cmd/wails3@latest` — add `~/go/bin` (or `%USERPROFILE%\go\bin`) to `PATH` |
| **Node.js** | 22 or newer for the Svelte/Vite frontend |
| **Windows** | MinGW-w64 gcc, for example `C:\mingw64\bin`, on `PATH` |
| **Linux** | GTK 3 and WebKit2GTK 4.1 development packages (`gtk3` build tag) |
| **Android** | JDK 21 (`JAVA_HOME`), Android SDK platform 35 + build-tools 35.0.0 + platform-tools, NDK 26.3+ (`ANDROID_HOME`; optional emulator + API 35 system image) |
| **Optional packaging** | NSIS (`makensis`) for the Windows installer; Linux AppImage tooling is downloaded by the Wails CLI |

### Clone and run

```bash
git clone https://github.com/Cyber24BD/Persona.git
cd Persona

cd frontend
npm install
cd ..

# Run in development mode with hot reload
wails3 dev -config ./build/config.yml
```

> [!TIP]
> Run `wails3 generate bindings -clean=true -ts -i` whenever you change Go service methods or models that the frontend calls.

<details>
<summary><strong>Windows build notes</strong></summary>

Make sure MinGW and CGO are available:

```powershell
$env:CC = "C:\mingw64\bin\gcc.exe"
$env:PATH = "C:\mingw64\bin;C:\Users\$env:USERNAME\go\bin;" + $env:PATH
$env:CGO_ENABLED = "1"
```

Generate the Windows icon/version resource with `wails3 generate syso`, then build with `-tags production,sqlite_fts5` and `-ldflags="-w -s -H windowsgui"`.

</details>

<details>
<summary><strong>Linux build notes</strong></summary>

Install GTK 3 and WebKit2GTK 4.1 development packages, then build with `-tags gtk3,production,sqlite_fts5`. The `wails3 task linux:package` workflow produces a binary, `.deb` package, and AppImage on a Linux host.

</details>

<details>
<summary><strong>Android build notes</strong></summary>

Set `JAVA_HOME` to JDK 21, `ANDROID_HOME` to the Android SDK, and install platform 35,
build-tools 35.0.0, platform-tools and NDK 26.3+. `wails3 task android:install:deps` checks the
toolchain. Then:

```bash
wails3 task android:run            # debug build in emulator/device
wails3 task android:package:fat    # release APK (arm64 + x86_64) -> bin/persona.apk
wails3 task android:package        # release APK (arm64) -> bin/persona.apk
wails3 task android:bundle         # release AAB -> bin/persona.aab
```

Release builds use the debug keystore unless `ANDROID_KEYSTORE_FILE` (absolute path),
`ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS` and `ANDROID_KEY_PASSWORD` are set. See
[docs/ANDROID.md](docs/ANDROID.md) for architecture, runtime behavior, and release signing.

</details>

## 📦 Build, test, and package

```bash
# Frontend type check and production build
cd frontend
npm run check
npm run build
cd ..

# Go tests (plain and with FTS5)
go test -count=1 ./internal/...
go test -tags sqlite_fts5 -count=1 ./internal/...

# Vet
go vet ./internal/... .

# Production build for the host OS
wails3 build
# Or directly:
go build -tags production,sqlite_fts5 -trimpath -buildvcs=false -o bin/persona .
```

| Command | Purpose |
|---|---|
| `task test` | Runs both Go test suites and frontend checks |
| `task dev` | Starts Wails development mode |
| `task build` | Builds the app for the host OS |
| `wails3 task windows:package` | Builds the Windows installer (needs `makensis`) |
| `wails3 task linux:package` | Builds the Linux binary, `.deb`, and AppImage |
| `wails3 task android:package` | Builds a release Android APK (arm64) |
| `wails3 task android:package:fat` | Builds a release Android APK (arm64 + x86_64) |
| `wails3 task android:run` | Builds and runs the debug Android app in an emulator |

**Packaging outputs**

Current release binaries are **v0.3.7** (`versionCode` 22). Ready-to-use release builds for non-developers are kept in `bin/`: `persona.exe` (Windows portable, 23,657,984 bytes, SHA-256 `3C1F6FFF57D5039BC218169F8148AE83E6506C1273E47301F07443A727CA4B65`), `persona.apk` (Android fat release, 21,443,855 bytes, SHA-256 `32A9D6E3D00E55EC61E4162E700BED226E6D4AA0998DCB495C2DC8B296106569`) and `persona.deb` when generated.

> **Android updates:** the APK is now signed with a stable Persona release key (cert SHA-256 `a366eb00318f9c77d5fe361ec32fdfb239e1adddcf413af3d2e4f606689d8319`) stored outside the repository under `~/.persona/android/`, so newer releases install over existing Persona builds without signature conflicts or data loss. Earlier v0.1.x-v0.3.x APKs used debug/early keys; if your phone reports a package conflict when installing this release, back up your data (Backup & Data or Cloud Sync), uninstall the old Persona once, install this APK, and all future updates will install in place.

- **Windows portable**: `bin/persona.exe` — single file with embedded assets.
- **Windows installer**: `bin/persona-amd64-installer.exe` via `wails3 task windows:package` (per-user NSIS installer; needs `makensis`).
- **Linux**: `bin/persona`, `bin/persona.deb`, and `bin/persona-x86_64.AppImage` via `wails3 task linux:package`.
- **Android**: `bin/persona.apk` (release APK) via `wails3 task android:package` / `android:package:fat`, and `bin/persona.aab` via `wails3 task android:bundle`.

The `Desktop Packages` GitHub Actions workflow (`.github/workflows/desktop-packages.yml`) builds the Windows portable/NSIS and Linux binary/`.deb`/AppImage packages on hosted runners, runs a Linux `/health` smoke test, and uploads the artifacts with SHA-256 checksums. Trigger it manually or by pushing a `v*` tag.

See [docs/RELEASE.md](docs/RELEASE.md) for the full release checklist.

## 🗂️ Data locations

| Platform | Default data folder |
|---|---|
| **Windows** | `%APPDATA%\Persona` |
| **Linux** | `$XDG_DATA_HOME/persona` or `~/.local/share/persona` |
| **Android** | App sandbox `filesDir/Persona` (shown in Backup & Data) |
| **Custom** | Set `PERSONA_DATA_DIR` to any folder |

Inside the data folder you will find `persona.db` (SQLite), `attachments/`, `backups/`, `exports/`, `logs/`, and `secrets.fallback` when OS secure storage is unavailable. On Android, backups are stored in the app-managed `backups/` folder and can be restored from there or from a zip picked through Android's file picker.

## 🔐 Local-first and security

- All app data lives in one local SQLite database and a local attachments folder.
- AI API keys, the MCP token, Cloud Sync provider credentials and the Sync Key are stored in the OS keychain on desktop or Android Keystore-backed storage on Android; the fallback file uses mode `0600`.
- Secrets never enter backups, `settings.json`, logs, or the database.
- Android disables app data backup (`allowBackup="false"`) so secrets and the database are not copied by Android cloud backup.
- The local server binds only to `127.0.0.1`.
- No accounts, cloud backend, or telemetry.

Found a security issue? Please follow [SECURITY.md](SECURITY.md) instead of opening a public issue.

## 📚 Documentation

| Document | What it covers |
|---|---|
| [docs/USAGE.md](docs/USAGE.md) | How to use every screen, AI chat, MCP, backup, and restore |
| [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) | Technical design, module system, and data flow |
| [docs/ANDROID.md](docs/ANDROID.md) | Android architecture, platform parity, build and release guide |
| [docs/CLOUD_SYNC.md](docs/CLOUD_SYNC.md) | End-to-end encrypted Supabase/Firebase device sync |
| [docs/DESIGN.md](docs/DESIGN.md) | UI design language and tokens |
| [docs/PLAN.md](docs/PLAN.md) | Product plan and scope |
| [docs/PROGRESS.md](docs/PROGRESS.md) | Milestones and decisions |
| [docs/RELEASE.md](docs/RELEASE.md) | Release checklist |

## 🧭 Project structure

```text
.
├── appservice_*.go        # Thin Wails service adapters
├── main.go                # Wails app shell, embeds frontend/dist
├── main_android.go        # Android c-shared entrypoint registration
├── platform_*.go          # Android/desktop lifecycle, service, notification hooks
├── internal/
│   ├── app/               # Runtime, paths, config, module wiring
│   ├── ai/                # Provider client, chat engine, approvals, audit, automations
│   ├── search/            # Unified FTS5/LIKE workspace search index + ranked queries
│   ├── mcp/               # Local MCP server + stdio/http client
│   ├── analysis/          # Cross-module analytics and reports
│   ├── modules/           # One Go package per feature module (incl. money, business, focus, media)
│   ├── store/             # SQLite open, migrations, helpers
│   ├── secrets/           # OS keychain / Android Keystore + fallback
│   ├── backup/            # Shared zip backup/restore
│   ├── backupsync/        # Shared encrypted Cloud Sync engine
│   └── server/            # Local HTTP server (127.0.0.1:11436)
├── frontend/src/
│   ├── lib/components/    # Shared UI components
│   ├── lib/screens/       # Feature screens
│   ├── lib/               # Helpers, stores, API bindings
│   └── app.css            # Theme tokens, component classes, mobile layout
├── build/                 # Platform assets: windows/, linux/, android/
└── docs/                  # Usage, architecture, Android, cloud sync, release docs
```

## 🗺️ Roadmap

- [x] Local-first desktop shell with SQLite and module registry
- [x] Projects, Kanban, Todos, Habits, Notes, Skills, Schedule, Business
- [x] AI chat with tool calls, approvals, audit log, and undo
- [x] Local MCP server and external MCP client
- [x] Analysis, reports, backup/restore, and Markdown exports
- [x] Rich project article editor and category-based schedule planning
- [x] Cloud Sync (end-to-end encrypted Supabase/Firebase sync with on-demand attachments)
- [x] Windows NSIS installer (`bin/persona-amd64-installer.exe`, per-user install, built locally and in CI)
- [x] Linux `.deb` + AppImage (`persona.deb` + `persona-x86_64.AppImage`, built and smoke-tested in Linux CI)
- [x] Android app (native Wails v3 host, responsive mobile layout, Keystore secrets, backups, Cloud Sync + foreground auto-sync)
- [x] Business budgets, recurring bills & subscriptions, Analysis spend forecast, AI Automations and unified full-text workspace search
- [x] Voice Quick Capture & audio memos, Focus/Pomodoro sessions, and Project timeline/Gantt with task dependencies
- [x] Personal Money workspace: multi-currency wallets/transfers, flexible budgets (one-off/auto-show/rollover/custom cycles), next-N-days plans, subscription handler with cancel alerts, manual/auto rates, deep analysis, import/export, AI/MCP tools and release `v0.2.0`
- [x] Money next step + Android keyboard/editing polish (`v0.3.0`, `versionCode` 15): recurring income/expense rules (auto-post, reminders, pause/resume, manual posting, plan projection), app-wide visual-viewport keyboard handling, modal body/footer layout, compact mobile panes and single-row scrollable markdown footers
- [x] Android status bar / launch / stale images (`v0.3.7`, `versionCode` 22): native theme sync for system bars/root background, cream splash with current icon, one-time WebView cache clear on APK update.
- [x] Stable Android release signing (`v0.3.6`, `versionCode` 21): persistent Persona release keystore + auto-detected `~/.persona/android/persona-release.properties`; future APK updates install in place.
- [x] Optimized mobile headings & banners (`v0.3.5`, `versionCode` 20): stacked responsive Money auto-show budget banner/weekly review banner, single-line chips, wrapped heading/meta text across Money/Today cards with tooltips.
- [x] Readable tables & rows (`v0.3.4`, `versionCode` 19): responsive `stack-table` labeled cards for Business/invoice tables on <900px, redesigned Money transaction rows (wrapping title/kind/category/wallet, date/actions second row, tooltips), aligned category table columns, no more `...` collapse in overview/budget/recurring/plan items.
- [x] Custom dropdown UI (`v0.3.3`, `versionCode` 18): global pretty-select layer intercepting all native selects, anchored compact panel with search/groups/checkmarks/keyboard nav, above/below/sheet modes, Money category icons/colors in options.
- [x] Wallet flows responsive fix (`v0.3.2`, `versionCode` 17): separated balance/currency, safe truncation titles, auto-stacking In/Out tiles via `repeat(auto-fit, minmax(132px,1fr))`, fixed joined “InBDT/OutBDT” labels and phone overflow in Money Insights.
- [x] Money category icons (`v0.3.1`, `versionCode` 16): curated 100+ Lucide icon library with searchable picker, auto-suggest, custom emoji/symbols, custom color, migration v3 seeded icons, icon rendering across categories/transactions/overview/budgets/plans/recurring

Have an idea? [Open a feature request](https://github.com/Cyber24BD/Persona/issues/new/choose).

## 🤝 Contributing

Contributions are welcome — bug fixes, new modules, UI polish, documentation, and testing help.

1. Read [CONTRIBUTING.md](CONTRIBUTING.md) for setup, coding conventions, and the PR checklist.
2. Follow the [Code of Conduct](CODE_OF_CONDUCT.md).
3. Check open [issues](https://github.com/Cyber24BD/Persona/issues) or start a discussion before large changes.
4. Run the full check suite before opening a pull request:

```bash
go test -count=1 ./internal/...
go test -tags sqlite_fts5 -count=1 ./internal/...
cd frontend && npm run check && npm run build
```

Please do not report security vulnerabilities in public issues — see [SECURITY.md](SECURITY.md).

## 📄 License

Persona is open source under the [MIT License](LICENSE.md).

<p align="center">
  <a href="https://github.com/Cyber24BD/Persona/graphs/contributors">
    <img src="https://contrib.rocks/image?repo=Cyber24BD/Persona" alt="Contributors" />
  </a>
</p>

<p align="center"><sub>Built with Go, Wails, Svelte, and a local-first mindset.</sub></p>
