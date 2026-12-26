# Persona — Design

Persona looks and feels like KeyRoute: calm warm-paper surfaces, a clear left sidebar, strong typography, 10px cards, small chips and sharp data views. The layout is made for power use: many modules, fast switching, keyboard shortcuts, and an AI that can act on every screen.

Accent color: **indigo** (new for Persona). Everything else follows KeyRoute's tokens and component patterns.

---

## 1. Design Principles

1. **Calm power**: the app can do many things, but each screen shows one clear task. Density is high on lists and tables, airy on headers and cards.
2. **One glance, one action**: every card has a main number or state and one obvious action.
3. **AI is a helper, not the page**: AI lives in a drawer, in quick-action buttons, and in one full chat screen. It never blocks normal use.
4. **Trust**: AI and MCP changes are shown with plain words and a before/after view. Deletes always ask. Undo is always near.
5. **Consistent with KeyRoute**: same fonts, radii, sidebar width, button shapes, chip colors, toast style, modal style, dark toggle in the sidebar bottom.
6. **Keyboard friendly**: `Ctrl+K` command palette, `Ctrl+J` AI drawer, `N` new item in list screens, `/` focus search, `Esc` close modal/drawer.
7. **Local-first look**: no "cloud" words, no sign-up, no badges that say "online account". Status strips show local facts (port, database, backup folder).

---

## 2. Visual Language

### 2.1 Color tokens (light / dark)

Warm paper base from KeyRoute. New accent: indigo.

| Token | Light | Dark | Use |
|---|---|---|---|
| `--bg` | `#f6f5f1` | `#0e0f11` | App background |
| `--bg-grid` | `#e9e6df` | `#1b1d21` | Subtle grid / decorations |
| `--surface` | `#ffffff` | `#16181b` | Cards, modals, sidebar |
| `--surface-2` | `#f1efe9` | `#1d2024` | Hover, inputs, nested blocks |
| `--line` | `#e3dfd6` | `#272a2f` | Borders |
| `--line-strong` | `#cfc9bc` | `#3a3e45` | Strong borders, scrollbar |
| `--ink` | `#17181a` | `#f2f1ed` | Main text |
| `--ink-2` | `#3b3e44` | `#c8c6c0` | Secondary text |
| `--muted` | `#777a80` | `#8b8f96` | Labels, hints |
| `--accent` | `#4f46e5` | `#9aa0ff` | Brand, active nav, primary highlights |
| `--accent-hover` | `#4338ca` | `#b3b8ff` | Hover |
| `--accent-soft` | `#eceafb` | `#1e1f3a` | Soft accent background, active nav pill |
| `--accent-ink` | `#ffffff` | `#12132a` | Text on solid accent (rare; buttons use soft style like KeyRoute) |
| `--ok` / `--ok-soft` | `#157f52` / `#e3f3ea` | `#4fc48c` / `#12291f` | Success, done, habits |
| `--warn` / `--warn-soft` | `#a35f05` / `#fbf0dc` | `#e0a94a` / `#2c2010` | Warning, money, skills |
| `--bad` / `--bad-soft` | `#b4291f` / `#fbe6e3` | `#f07a6e` / `#321512` | Errors, overdue, danger |
| `--info` / `--info-soft` | `#2856b8` / `#e6ecfa` | `#7ea3f2` / `#141e35` | Info, todos, schedule |
| `--violet` / `--violet-soft` | `#6d3fc0` / `#efe8fb` | `#b493f0` / `#211936` | Skills, AI tags |
| `--rose` / `--rose-soft` | `#b83a6b` / `#fbe7ef` | `#f08cb3` / `#32141f` | Notes, brainstorm |
| `--teal` / `--teal-soft` | `#0f7a7a` / `#e0f3f3` | `#5ccfcf` / `#0f2a2a` | Schedule, calendar |

Module color map (icon tiles, chips, sidebar hover accents, chart series):

| Module | Color token | Lucide icon |
|---|---|---|
| Today | `accent` | `Sunrise` |
| Projects & Kanban | `accent` | `FolderKanban` |
| Todos | `info` | `ListChecks` |
| Habits | `ok` | `Flame` |
| Skills | `violet` | `GraduationCap` |
| Business | `warn` | `Briefcase` |
| Notes & Brainstorm | `rose` | `NotebookPen` |
| Schedule | `teal` | `CalendarDays` |
| AI | `accent` | `Sparkles` |
| MCP & Tools | `violet` | `Plug` |
| Analysis | `info` | `ChartColumn` |
| Updates (reports) | `ok` | `FileClock` |
| Backup & Data | `teal` | `CloudUpload` |
| Settings | `muted` | `Settings` |

### 2.2 Typography

- Sans: `"Inter", "Segoe UI Variable Text", "Segoe UI", system-ui, -apple-system, sans-serif`
- Mono: `"JetBrains Mono", "Cascadia Code", "Cascadia Mono", ui-monospace, "SFMono-Regular", Consolas, monospace`
- Page title: 26px, 600, tracking -0.02em (same as KeyRoute `.page-title`)
- Page subtitle: 14px muted
- Eyebrow label: 11px, 600, uppercase, tracking 0.14em, muted
- Section heading: 14px, 600
- Body: 13–14px
- Small/meta: 11–12px
- Numbers: tabular nums, tracking -0.02em (`.num`)

### 2.3 Shape and depth

Same as KeyRoute: cards `rounded-[10px]`, inputs/buttons `rounded-[8px]` / `[7px]`, chips `rounded-md`, sidebar active item `rounded-xl`, modals `rounded-[10px]` with `--shadow-pop`, cards with `--shadow-card`. No heavy shadows, no glassmorphism except the top bar backdrop blur.

### 2.4 Buttons

Same classes as KeyRoute (`.btn-secondary`, `.btn-accent`, `.btn-primary`, `.btn-ghost`, `.btn-danger`, `.icon-btn`). Accent buttons use the soft-accent style (tinted background + accent border), so they look calm in both themes.

---

## 3. App Shell

```
┌──────────────┬───────────────────────────────────────────────────────────┐
│  Persona     │  Top bar:  [Ctrl K Search / Command]   [✨ AI] [🔔] [●]   │
│  AI Personal │───────────────────────────────────────────────────────────│
│  Management  │                                                           │
│              │                                                           │
│  OVERVIEW    │   Page header (eyebrow, title, subtitle, actions)        │
│   Today      │                                                           │
│   Updates    │   Page content (max-w-[1180px], px-7 py-7)               │
│              │                                                           │
│  PLAN        │                                                           │
│   Projects   │                                                           │
│   Todos      │                                                           │
│   Schedule   │                                                           │
│              │                                                           │
│  GROW        │                                                           │
│   Habits     │                                                           │
│   Skills     │                                                           │
│              │                                                           │
│  WORK        │                                                           │
│   Business   │                                                           │
│   Notes      │                                                           │
│              │                                                           │
│  INTELLIGENCE│                                                           │
│   AI Chat    │                                                           │
│   MCP & Tools│                                                           │
│   Analysis   │                                                           │
│              │                                                           │
│  SYSTEM      │                                                           │
│   Backup     │                                                           │
│   Settings   │                                                           │
│              │                                                           │
│  [local box] │                                                           │
│  [theme]     │                                                           │
└──────────────┴───────────────────────────────────────────────────────────┘
```

- **Sidebar**: 248px, `bg-surface`, right border `line`, logo (36px — very light indigo `#EEF0FF` rounded box with deep indigo `#3730A3` `P`, same in light and dark mode) + "Persona" + subtitle "AI Personal Manager". Group labels uppercase 10px muted. Active item: `bg-accentsoft text-accent`, 3px accent bar on the left, accent icon. Hover: `bg-surface2`. Fixed brand colors (no dark-mode logo variant).
- **Sidebar footer** (like KeyRoute): small status box: "Local MCP · 127.0.0.1:11436" with green dot when on, or "AI · not configured" hint. Theme toggle button below.
- **Top bar**: sticky, `bg-bg/85 backdrop-blur`, border-bottom `line`. Left: search button with `Ctrl K` hint that opens the command palette. Right: AI drawer button (Sparkles icon, accent when unread), notifications bell (reminders, backup result, server errors), network dot (Internet reachable / offline; AI features wait when offline), backup status dot (green when last backup < 24h, warning otherwise; click opens Backup).
- **Main**: scroll area, content `mx-auto max-w-[1180px] px-7 py-7`.
- **AI drawer**: right-side panel, 400px wide (resizable later), `bg-surface`, left border, opens with `Ctrl+J` or the top bar button. Shows a compact chat with the current screen context chip at the top. Full chat is the AI Chat screen.
- **Command palette**: centered modal, 560px, search input, grouped results: Go to (screens), Create (task, note, event, habit, skill, project, client, invoice), AI (ask, plan my day, weekly update), Actions (backup now, toggle theme). Arrow keys + Enter.
- **Window**: default 1360×860, minimum 960×640, background `--bg`.

---

## 4. Screen Designs

Each screen uses `PageHeader` (eyebrow, title, subtitle, right-side actions) like KeyRoute. All screens have loading (light skeletons), empty (icon, short text, one primary action) and error (message + retry) states.

### 4.1 Today
- **Header**: "Today", date line ("Wednesday, 17 December · week 51"), actions: [+ Quick add] [✨ Plan my day].
- **Quick add bar** (top of content): single input "Add a task…" with a type chip (Task / Note / Habit check / Event) and Enter to save. Opens the right modal for the type if needed.
- **Row 1 — 4 KPI cards**: Active projects · Todos due today (with overdue count in red) · Best habit streak (flame icon) · Income this month.
- **Row 2 — 2 columns (3/5 + 2/5)**:
  - Left: **Today's focus** — tasks due today and overdue, grouped by project; checkbox to complete; priority chip; project chip; "+ Add task" footer. Overdue items have a red left edge and "2d late" text.
  - Right: **Habits** — checklist rows for today; check habits get a round check; count/duration habits show `3 / 8` and a thin progress bar with a `+` stepper; weekly habits show `2 / 3 this week`. Footer "Manage habits →".
- **Row 3 — 2 columns**:
  - **Schedule**: next events of today (time, color dot, title, calendar name). Empty state "Nothing scheduled today · Add event".
  - **Projects**: up to 4 active projects with progress bar, due date, next task count. "All projects →".
- **Row 4**: **Latest update** card — the last daily/weekly report preview with "Generate now" if none, and "All updates →".
- **AI**: "Plan my day" builds a short plan from today's tasks, habits and events; shows a draft with Approve/Edit before creating or moving anything.

### 4.2 Projects
- **Header**: "Projects", subtitle "Boards, cards and progress for your work.", actions: [Search] [Filter: status] [+ New project].
- **View toggle**: Board grid (default) / List.
- **Project cards (grid 2–3 cols)**: color bar or icon tile, name, status chip, client chip (if any), progress bar with `%`, small stats row ("12 tasks · 3 done · due Jan 20"), pin icon. Click opens the project board.
- **Project detail** (replaces content, breadcrumb "Projects / Website Redesign"):
  - Header with icon tile, name (editable inline), status chip, pinned toggle, actions [✨ AI] [⋯ menu: edit, archive, delete].
  - Meta row: progress ring/bar, due date, client, description (collapsed markdown).
  - Tabs: **Board**, **List**, **About** (description + activity).
  - **Kanban board**: horizontal scroll of columns, each column: header with name, count, optional WIP `3/5`, `+` add, `⋯` column menu. Cards: title, labels, due chip (red if late), priority dot, checklist `2/4`, comment count. Drag handle on hover; drop indicator line; placeholder slot while dragging. "+ Add card" at column bottom. Keyboard: focus a card, `←`/`→` move column, `↑`/`↓` reorder, `Enter` open.
  - **Card modal** (wide, 2 columns inside): left = title, description (markdown editor), checklist, comments; right = project/column, due date + time, reminder, priority select, tags, linked note, time spent, created/updated.
  - **List view**: grouped table (by column), rows: checkbox, title, priority, due, tags, column select.
- **New project modal**: name, description, color dots, icon picker (small lucide set), status, start/due dates, client picker, board template (default columns To Do / Doing / Done).

### 4.3 Todos
- **Header**: "Todos", subtitle "Everything to do, with or without a project.", actions: [+ New todo].
- **Tabs (underline style)**: Today · Upcoming · Inbox · All · Completed. Right side: project filter, tag filter, priority filter, search.
- **Grouping**: by date group (Overdue, Today, Tomorrow, This week, Later) in Today/Upcoming; by project in All; flat in Inbox.
- **Todo row**: round/soft checkbox, title (strikethrough when done), description preview (1 line), chips (project, tags, priority, due, repeat icon), hover actions (edit, delete). Inline title edit on double click.
- **Quick add row** at top of each group: "Add a todo…" Enter saves; stays open for fast entry.
- **Detail modal**: title, notes markdown, due date + time, reminder, priority segmented control (None/Low/Medium/High/Urgent), repeat select, project select (or "No project"), board column (only if project has a board), tags, checklist items, comments.
- Completed items show completion time; "Clear completed" is a ghost danger button with confirm.

### 4.4 Habits
- **Header**: "Habits", subtitle "Daily check-ins, targets and streaks.", actions: [+ New habit] [Today / Manage toggle].
- **Today mode**: list of habit cards/rows:
  - Left: icon tile with habit color, name, target text ("8 glasses", "30 min", "3× per week", "Avoid").
  - Middle: check button or stepper/progress bar; for avoid habits: "Stayed clean" check with green style, underline red if broken.
  - Right: current streak with flame, best streak small, week dots (M T W T F S S, filled = done).
  - Click name opens habit detail. Check-in note/mood: small "add note" button appears after check-in (popover with note + mood 1–5 emoji).
- **Manage mode**: grid of habit cards with type chip, stats (current streak, 30-day rate), mini 8-week heatmap, edit/archive menu.
- **Habit detail**: header with icon, name, edit/archive; KPI row (current streak, best streak, this week, 30-day rate); month heatmap with day cells (empty, partial for count/duration, full, missed); bar chart of weekly completion; log list (date, value, note, mood); "+ Log for another day" for past dates.
- **New/edit habit modal**: name, icon + color, kind (Build / Avoid), target type (4 options as segmented cards with short description), target value + unit (count/duration), times per week, reminder time toggle, start date, notes.

### 4.5 Skills
- **Header**: "Skills", subtitle "What you are learning, with proof of progress.", actions: [Filter: status/category] [+ New skill].
- **Skill cards (grid)**: color icon tile, name, category chip, status chip, **progress ring** (0–100%) or bar, level `Lv 4`, target date, last logged line ("2 days ago · 45 min"). Click opens detail.
- **Skill detail**:
  - Header: icon, name, category, status, actions [✨ AI] [Edit] [Archive].
  - Left column: progress card (big ring, "Set progress" slider + note → creates log entry), goals checklist, resources list (type icon, title link, status chip), certificates grid (title, issuer, dates, attachment preview button, expiry warning chip).
  - Right column: timeline of progress logs (date, +%, minutes, note) and a line/bar chart of minutes per week.
- **AI quick actions**: "Suggest next steps", "Build a learning path", "Break goal into milestones" — results appear in the approval flow as draft goals/resources/tasks.

### 4.6 Notes & Brainstorm
- **Header**: "Notes", subtitle "Notes, ideas and brainstorm boards.", actions: [Search] [+ New note ▾ (Note / Brainstorm)].
- **Layout**: full-width 3 panes — left: notebooks list + tags + smart lists (Pinned, Recent, All); middle: note list (title, snippet, date, tag dots, pin/type icon); right: editor.
- **Editor**:
  - Title input (large, borderless).
  - Toolbar: H1/H2/H3, bold, italic, code, link, bullet, numbered, checkbox, quote, code block, preview toggle, attach file, link to entity, "✨ AI ▾" (summarize, extract tasks, continue writing, turn ideas into plan).
  - Body: rich contenteditable editor rendering Markdown in place (headings, lists, quotes, code, checkboxes, links) with a `Markdown` source round-trip; no raw `##` syntax in the content area. Preview view uses `marked` + DOMPurify in the same column. Autosave indicator ("Saved · 12:04").
  - Footer meta: word count, notebook select, tags, links (backlinks panel on the right/bottom).
- **Brainstorm note**: full-width canvas, dot-grid background, idea cards (text, color, drag to move). Toolbar: add idea, group color, "Convert ▾" (to Note / Task / Project / Skill), AI (expand ideas, group ideas, pick top 3). Cards that were converted show a small linked chip.
- **Import/export**: menu in Notes header: Import `.md` files, Import folder, Export all as `.md` zip.

### 4.6.1 Bookmarks (link library)
- **Header**: "Bookmarks", subtitle "Saved links, reading queue, highlights, offline text and link health.", actions: [Check links] [Import / Export ▾] [New collection] [+ Add bookmark].
- **Summary cards**: compact stat cards — Bookmarks, Unread, Reading, Favorites, Highlights, Link health (broken + blocked and saved reading time).
- **Layout**: full-width 3 card panes — left library (smart views All/Unread/Reading/Read/Favorites/With highlights/Broken links/Needs details/Archived; nested collection tree with expand/collapse chevrons, colored icons, indentation, recursive counts, hover New subcollection/Edit/Delete actions and drag-and-drop to nest or move to top level; compact content types, tags and top domains sections); middle list (search, sort, Select mode — row checkboxes and bulk actions only appear when selecting; child-subfolder rows; quiet rows with favicon, thumbnail when available, title, domain, reading time, description, subtle status/link/highlight/tag/collection metadata — no dense badge chips); right detail. A Subfolders toggle pill appears in the filter bar for collections with children instead of a stray checkbox.
- **Detail**: compact header card with cover image when available, favicon/site/domain, quiet status/metadata/link indicators, title, URL, favorite/edit/delete icons and Open link / Refresh details / Check link actions; description; status/collection/tags controls; compact metadata facts; Saved page text with Copy/Read; rich personal Notes editor; color-coded Highlights cards with add/edit/delete and annotations.
- **Add/Edit modal**: URL with Fetch details preview (title/description/domain/reading time/word count/link status/image), title, description, hierarchical collection select (full paths), status, content type, tags, notes, favorite, "Fetch page details after saving" option. Collection modal supports Parent collection picker, nested creation ("New subcollection"), moving, icon/color; delete confirm names nested subcollection count and keeps bookmarks safe as unfiled.
- **Import/export**: Netscape browser bookmarks HTML, JSON archive (collections/bookmarks/highlights) and plain URL lists; export writes HTML or JSON to `<dataDir>/exports/`. Duplicate canonical URLs are detected and skipped; fixed-link checking never fetches local/private network addresses.

### 4.6.2 Library (watch & read history)
- **Header**: "Library", subtitle "Books, movies, series, anime, documentaries and learning — what you want, started, finished or dropped.", actions [Add manually] [Search online].
- **Summary cards**: Finished (with this-year count), In progress (with dropped count), Wishlist (with favorites count), Pages read (with total in library).
- **Sections**: three tabs — **Read** (books), **Watch** (movies, series, anime), **Documentary & Learning** (documentaries, learning). Watch/Learn show type chips; section counts come from summary by type.
- **Filters**: search across title/creator/description/notes/genres, status chips (All/Wishlist/Started/Completed/Dropped), Favorites toggle, sort (recently added/updated/finished, title, newest year, highest rated).
- **Grid**: floating cover cards (2:3) with cover fallback type tile, status chip, favorite star, rating badge, title/creator/year and compact progress bar/text for started/dropped entries (page totals or season/episode). Responsive auto-fill grid; mobile opens detail in a modal, desktop uses a sticky side detail panel.
- **Detail panel**: cover, type/section/year, title, creator, 5-star rating, favorite/edit/source/refresh/delete actions; status button group (Wishlist/Started/Completed/Dropped) with drop-reason input; book/learning page progress inputs + percent bar + +10/+1 quick button; series/anime season/episode current+total inputs + percent bar + “+1 episode”; overview/genres/tags; autosaved notes & review; lifecycle dates; history timeline from `media_events`.
- **Online search modal**: choose type, debounced search, covers/metadata results with provider label, Add (keeps modal open for multiple adds, duplicate-safe) and “Add manually instead” fallback with prefilled title. Manual entry modal supports every type, progress fields, rating stars, favorite, description, cover URL, genres, tags, drop reason and notes.
- **Providers**: Google Books for books/learning, iTunes for movie/documentary, TVmaze for series, Jikan/MyAnimeList for anime; Refresh re-fetches by stored source id without overwriting user progress/notes/rating/tags.

### 4.7 Business
- **Header**: "Business", subtitle "Clients, deals, invoices, money and time.", actions: [+ New ▾].
- **Sub-tabs**: Overview · Clients · Deals · Products · Invoices · Money · Time.
- **Overview**: 4 KPI cards (Income this month, Expenses this month, Outstanding invoices, Pipeline value); income vs expense bar chart (6–12 months); top clients table; overdue invoices list with "Draft reminder" AI action; recent activity.
- **Clients**: searchable table (name, company, status chip, open invoices, last activity) + detail panel/modal: contact fields, notes, tabs/links for projects, deals, invoices, money, time. Contact picker used in projects/invoices.
- **Deals**: kanban by stage (like project board but simpler), stage header shows count + total value; card: title, client, value, probability, close date; "Won"/"Lost" columns tinted green/red. Stage manager modal (add, rename, reorder, mark won/lost).
- **Products**: simple table with name, price, unit, active toggle; modal edit.
- **Invoices**: table (number, client, issue/due date, status chip, total, paid) with filter chips (All, Draft, Sent, Unpaid, Overdue, Paid); invoice detail: header with number, status chip (auto-overdue in red), actions [Edit] [Record payment] [Print]; line items table with add row; totals block (subtotal, discount, tax, total, paid, due); payment history list; notes.
- **Money**: month selector; KPI row (Income, Expenses, Net); category donut; entries table (date, kind icon, category chip, note, client/project, amount colored green/red) with add/edit modal; categories manager.
- **Time**: running timer bar at top (project select, description, Start/Stop, running since); manual entry button; entries grouped by day; totals by project and client; "Billable this month" KPI; mark entries invoiced.

### 4.8 Schedule
- **Header**: "Schedule", subtitle "Calendar books, events and read-only subscriptions.", actions: [Today] [◀ ▶] [Month/Week/Day/Agenda] [+ New event] [Calendars ▾].
- **Layout**: calendar area + optional right sidebar list of calendar books with checkboxes, color dots, ICS "sync" icon and error badge.
- **Month view**: 7-column grid, day numbers, event chips (colored by book, time + title; "+3 more" opens day popover). Today cell has accent ring. Click cell = new event on that day; click event = detail popover.
- **Week view**: 7 columns with hour rows (today highlight column, current-time line); all-day row at top; events as blocks.
- **Day view**: single column, good for editing, shows linked entities and reminder.
- **Agenda**: upcoming list grouped by day (next 14 days), ICS events tagged with a small "ICS" chip.
- **Event modal**: title, calendar book select (color dot), all-day toggle, start/end date-time, repeat select (None, Daily, Weekly + weekdays, Monthly, with "ends" option), location, description, reminders (chips: at time, 5m, 15m, 30m, 1h, 1d; add custom), linked project/task/note/client, color override.
- **Calendars manager**: list of books with rename, color, visible toggle, delete; "Add calendar book"; "Add ICS subscription" (URL, name, color, refresh interval, Test & sync). ICS books shown with lock icon and "Read-only" chip in the manager.

### 4.9 AI Chat (screen)
- **Header**: "AI Chat", subtitle "Ask Persona to do anything. Changes wait for your OK.", actions: [Model picker ▾] [Auto-approve toggle] [New chat].
- **Layout**: left session list (240px: title, last message time, delete on hover), right conversation.
- **Empty state**: big Sparkles tile, sample prompt chips ("Plan my week", "Add a habit for reading 30 minutes", "Create a project for my new client", "Summarize this month's business") and provider status ("Using KeyRoute · auto" or "Set up AI provider →").
- **Messages**: user bubbles (surface2, right aligned), assistant messages plain text with Markdown rendering. Streaming cursor while receiving. Tool calls render as compact cards inside the assistant flow:
  - Read tool: neutral card "Checked habits · 3 found" (expandable JSON summary).
  - Write/delete pending: accent/bad bordered card with tool label, plain summary, before → after diff for updates, buttons [Approve] [Reject], and for writes [Approve all in this chat]. Delete cards use the `bad` color and show "This cannot be auto-approved".
  - Resolved: chip Approved / Rejected / Undone.
- **Composer**: auto-growing textarea, context chip ("Project: Website Redesign ×", "Today"), attach context button, send button, hint "Enter to send · Shift+Enter new line". Stop button replaces send while streaming.
- **Undo**: small "Undo" link on applied tool cards; also in chat history panel.
- **Provider missing state**: clear card with "Open AI settings" button.
- **Errors**: red inline banner under the message with retry.

### 4.10 MCP & Tools
- **Header**: "MCP & Tools", subtitle "Connect Persona to outside AI tools, and use outside tools inside Persona.", actions: [Docs / snippet].
- **Section 1 — Persona MCP server**:
  - Status card: toggle Enabled, endpoint `http://127.0.0.1:11436/mcp` with copy button, token masked with [Copy] [Rotate], read-only mode toggle, last call time, call count today.
  - Client config snippet with tabs (JSON / HTTP header) and copy button.
  - Call log table: time, tool, status chip, duration, result size. Live updates.
- **Section 2 — Connected MCP servers (client)**:
  - Cards/list: name, transport chip (`stdio` / `http`), tool count, enabled toggle, last test status, [Test] [Edit] [Delete].
  - Add server modal: name, transport segmented (stdio command + args + env + folder; or URL + headers), Test connection button, tool list with checkboxes after test.
- **Section 3 — Tool catalog**: table of all Persona tools grouped by module (name, description, kind chip Read/Write/Delete, used by AI ✓ / MCP ✓).

### 4.11 Analysis
- **Header**: "Analysis", subtitle "How your habits, tasks, skills, money and time are going.", actions: [Date range ▾] [Export?]
- **Date range** options: 7d, 30d, 90d, this month, this year, all, custom.
- **Sections**:
  - **KPI strip**: Habit completion %, Tasks completed, Best streak, Net money, Billable hours.
  - **Habits**: weekday/weekly heatmap + completion line.
  - **Tasks & projects**: completed vs created bar chart, overdue count, project progress list.
  - **Business**: income vs expense bars, category donut, outstanding invoices list, top clients bars.
  - **Skills**: minutes per skill bar, progress change list.
  - **Time**: time by project donut + table.
- Charts: one `Chart` component wrapping Chart.js; colors from module tokens; tooltips with plain values. Empty states say "Not enough data yet".

### 4.12 Updates (reports)
- **Header**: "Updates", subtitle "Your daily and weekly progress reports.", actions: [✨ Generate now ▾ (Daily / Weekly)] [Schedule].
- **Layout**: timeline list grouped by month. Each report card: kind chip (Daily / Weekly), date range, short stats row (tasks done, habit rate, money summary, progress changes), narrative paragraph (AI-written, editable via note-style edit), [Open] [Delete].
- **Report detail modal/page**: full stats tables + narrative + "Ask AI to rewrite" + "Export Markdown".
- **Empty state**: "No updates yet. Generate your first daily update." with schedule defaults note.

### 4.13 Backup & Data
- **Header**: "Backup & Data", subtitle "Back up everything to one zip file in a folder you choose.", actions: [Backup now] [Restore…].
- **Status card**: last backup time + size + green check, or warning if older than 24h; retention and schedule summary; folder path with [Change folder] (native picker) [Open folder].
- **Schedule card**: auto backup toggle (on start if > 24h / daily at time / weekly), retention count stepper.
- **Backup list table**: time, size, trigger chip (Manual / Scheduled / Pre-restore), status, [Restore] [Delete].
- **Restore modal**: drop/pick zip, validation result (version, schema, counts, checksum ✓/✗), clear warning "This replaces all current data. A safety backup will be made first.", confirm button in danger style.
- **Export card**: Export all notes as `.md` zip.
- **Google Drive / Dropbox**: small "Coming soon" info card explaining the folder method works now with their desktop apps.

### 4.14 Settings
- **Header**: "Settings", actions: [Save] when dirty; sections in a left sub-nav or stacked cards:
  - **General**: profile name, timezone select, week starts on (Mon/Sun), date format, base currency, theme (Light / Dark / System).
  - **AI providers**: provider cards (name, base URL, key masked with edit, default model, enabled, test, delete); [+ Add provider]; [Use KeyRoute preset] button; models table with tool-capable toggle per model; "fetch models" button. Auto-approve default toggle (off), max tool steps (8).
  - **MCP server**: same controls as MCP screen (link to full screen).
  - **Backup**: link to Backup screen summary.
  - **Notifications**: desktop notifications on/off, test notification button.
  - **Local server**: status, port input, copy URL.
  - **Data**: data folder path (copy, open), DB size, schema version, attachments count.
  - **Keyboard shortcuts**: table.
  - **About**: version, Wails/Go/Svelte versions, licenses.

---

## 5. Component Inventory

| Component | Notes |
|---|---|
| `PageHeader` | eyebrow, title, subtitle, actions snippet (KeyRoute style) |
| `Button`, `IconButton` | KeyRoute button classes |
| `Input`, `Textarea`, `Select`, `Checkbox`, `Switch` | Styled with `.input` tokens; native date/time inputs |
| `Modal` | KeyRoute `Modal.svelte` pattern; sizes sm/md/lg/xl/wide; Escape closes; focus trap |
| `Drawer` | Right panel (AI drawer, entity pickers) |
| `ConfirmDialog` | Danger variant for deletes/restore |
| `ToastHost` + `toasts` | Same pattern as KeyRoute (`toast.svelte.ts`) |
| `Chip` | ok/warn/bad/info/violet/rose/teal/neutral/accent |
| `Tabs` | Underline and pill variants |
| `Table` | `.th` / `.td` styles, sortable header, row hover |
| `ProgressBar`, `ProgressRing` | Token-colored, animated width only |
| `Heatmap` | Month and week grids for habits; HTML/CSS cells |
| `KanbanBoard` | Columns + cards, HTML5 drag/drop, keyboard move, used by projects and deals |
| `MarkdownEditor` | Rich contenteditable Markdown editor + toolbar + preview toggle + attach + AI menu |
| `MarkdownView` | `marked` + DOMPurify |
| `Chart` | Chart.js wrappers: `LineChart`, `BarChart`, `DonutChart` |
| `EmptyState` | Icon tile, title, one-line hint, action |
| `CommandPalette` | Global search + commands |
| `EntityPicker` | Search + select project/task/note/client/tag |
| `TagPicker` | Create/select chips |
| `AttachmentList` | Upload (button/drop), preview, remove |
| `AIToolCallCard` | Read / pending approval / resolved states |
| `QuickAdd` | Today quick-add bar |
| `StatCard` | Eyebrow, icon, big number, sub-line |

---

## 6. Interaction, Motion, Feedback

- Transitions: 150–200 ms ease for hover, modal fade/scale, drawer slide, tab underline. `prefers-reduced-motion` disables motion.
- Active buttons scale to 0.98 (KeyRoute pattern). No decorative animation loops.
- Drag and drop: kanban cards lift with shadow, columns highlight, drop slot line in accent. Escape cancels drag.
- Optimistic UI for checkboxes and toggles; revert with toast on error.
- Toasts: bottom-right, 3.5 s, with Undo link for delete when possible.
- Destructive actions: always a confirm dialog naming the item and what will be removed. Deleting a project asks about its tasks ("Also delete 12 tasks" vs "Keep tasks as standalone todos").
- AI actions: approval card in chat, never a silent change. After approval, affected screen refreshes and shows the new record.
- Autosave: notes and card descriptions save after 800 ms idle, with a small "Saved" indicator.

---

## 7. Responsive and Mobile

- Content max width 1180px. Desktop layout (permanent 248 px sidebar) starts at 900px.
- Below 900px the shared Svelte shell switches to the mobile/Android layout: a compact sticky top bar with menu/search/Ask AI, a slide-over navigation drawer with all screens, a bottom bar (Today, Todos, Schedule, Notes, More), reduced screen padding, wrapping headers/actions, and full-width bottom-sheet dialogs that scroll. Safe-area insets are respected.
- Components are designed for this in mind (no fixed pixel widths on content blocks); Kanban boards and tables stay horizontally scrollable inside their cards rather than causing page overflow.
- Android system back/gesture closes modals via Escape handling where applicable; keyboard shortcuts remain desktop-first and work when a hardware keyboard is attached.

---

## 8. Accessibility

- Contrast AA for all text on surfaces in both themes; muted text is never used for essential info alone.
- Visible focus ring (`ring-2 ring-ink/10` + border) on all controls.
- Kanban has keyboard move; drag is not the only way.
- Icon-only buttons have `aria-label`. Modals and drawers have `role="dialog"`, `aria-modal`, labelled titles, Escape close, focus return.
- Status is never shown by color only: overdue has text, ICS has a chip, read-only has a lock icon.
- Live regions: toasts and AI approval requests announce via `aria-live="polite"`.

---

## 9. Copy and Tone

- Short, direct, calm. "Add task", "Backup now", "Approve", "Reject".
- No jargon in the UI: use "AI", "MCP tools", "backup folder", "calendar book".
- Empty states give one next action and one example.
- Errors say what happened and what to do next: "Could not reach the AI provider. Check the base URL and key in Settings → AI."
- Dates in the user's selected format; relative time ("2 days ago") for recent activity; absolute for due dates and reports.

---

## 10. Design Checklist per Screen

Before a screen counts as done:

1. Light and dark theme both look correct.
2. Loading, empty and error states exist.
3. Main action is visible in the header; Escape closes modals; keyboard shortcuts work.
4. Mutations refresh the screen and emit `persona:changed`.
5. Destructive actions have a confirm dialog with clear wording.
6. AI quick action (if the screen has one) goes through approval and shows results live.
7. No horizontal scroll at 960px width; sidebar collapse works.
8. All numbers use tabular numerals and module color tokens match this document.
