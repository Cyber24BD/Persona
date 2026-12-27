# Persona — Usage Guide

Persona is a local-first app for one person on Windows, Linux, and Android. It keeps projects, tasks, habits, skills, notes, business records, a calendar, AI chat, MCP tools and backups in one place.

## First start

1. Start Persona. It creates its data folder and database on first run:
   - Windows: `%APPDATA%\Persona`
   - Linux: `$XDG_DATA_HOME/persona` or `~/.local/share/persona`
   - Android: the app sandbox `filesDir/Persona` (shown on the **Backup & Data** screen)
2. Open **Settings** and set your name, timezone, week start and currency.
3. (Optional) Open **AI Chat → Providers** and add an OpenAI-compatible provider, or use the **KeyRoute preset** (`http://127.0.0.1:11435/v1`) when KeyRoute is running.
4. (Optional) Open **Backup & Data** and choose a backup folder, for example a Google Drive, Dropbox or OneDrive folder. On Android, backups use the app-managed `backups/` folder ("Use app folder"); you can still restore any zip picked from device storage.

On Android phones, use the bottom navigation (Today, Todos, Schedule, Notes) and the **More** button or top-left menu for every other screen; dialogs fit the screen and scroll. On Notes and Whiteboards, mobile views use a back control in the header; the Android hardware/gesture back button closes open dialogs, drawers, editors and detail views first, then exits from the main screen. Cloud Sync, backups, AI/MCP settings and modules work the same as on desktop.

### Android share sheet & home-screen widgets
- **Share to Persona**: from any Android app (browser, chat, mail, etc.), tap **Share** and choose **Persona** for plain text or links. Persona opens **Quick Capture** prefilled with the shared content (subject/title plus shared text and multiple items joined), shows a violet **Shared to Persona** banner with a note-type tip, and parses it live just like typing. Sharing works on cold start and while the app is locked (the shared item waits until unlock). Nothing leaves the device.
- **Persona Today widget** (4×3): brand header with the date and **Open** pill, three stat cards (Due today, Overdue, Habits done/total), and an adaptive focus task list (2–7 rows depending on widget height and focus count). Tap the round check button on a row to complete the task instantly without opening the app; tap a row/header/Open to open Today. Overdue meta is highlighted in red, project dots use project colors and the row count shows “+N more” when there are extra focus tasks. Repeating tasks and recurrence are handled by the same shared todos service.
- **Persona Habits widget** (4×2): header with habit completion summary and **Open** pill, accent progress bar, and adaptive habit rows (1–5 depending on height) with color dots, check symbols (✓ done, • partial, ! slipped, ○ todo), streak/weekly/target meta, and one-tap check-in via the check button; tapping a row/header opens Habits. Avoid-habit clean days and count/duration targets follow the same rules as the Today screen.
- **Persona Quick Capture widget** (4×1): brand mark, title + “Tap to capture a thought, link or task”, and an accent `+` button; tapping anywhere opens Quick Capture.
- Widgets follow the Persona palette in light and dark mode (rounded 20–22 dp cards, soft line borders, accent pills, generous but compact spacing), refresh every 30 minutes, after app install/update, when leaving the app and immediately after widget actions. Data and quick actions use the shared Go snapshot/action functions over a headless JNI bridge, so widget state always matches the database (including repeat rules, count targets, avoid slips and notes). Add widgets from the launcher’s **Widgets → Persona** entry (Today, Habits, Quick Capture are listed with previews).

All screens except AI chat and ICS calendar sync work fully offline.

## Keyboard shortcuts

| Keys | Action |
|---|---|
| `Ctrl+Shift+Space` | Open Quick Capture on any screen (one sentence → todo, event, habit or note) |
| `Ctrl+K` | Open the command palette (jump to a screen, run actions, or full-text search the workspace) |
| `/` | Open the command palette when you are not typing in a field |
| `Ctrl+J` | Open or close the quick AI drawer on any screen |
| `Ctrl+Shift+L` | Lock Persona now (when app lock is enabled) |
| `↑` / `↓` | Move through command palette results |
| `Enter` | Run the selected command |
| `Esc` | Close a modal, dialog, drawer or the command palette |

The command palette lists every screen and action, and searches your workspace as you type with ranked FTS5 results (projects, todos, journal entries, goals, notes, habits, clients and invoices; LIKE fallback if built without FTS5). Use the module filter chips (All, Projects, Todos, Journal, Goals, Notes, Habits, Business) to narrow results, read highlighted snippets, and click recent searches to rerun them. Pick a result to open a project, habit or module. Type to filter.

## Quick Capture

Quick Capture is the fastest way to put something into Persona. Press `Ctrl+Shift+Space`, click **⚡ Capture** in the top bar, or use the ⚡ button on Android, then type or **speak** one sentence. A live preview shows exactly what will be created before you press `Enter`. Use the **phone/mic** button to capture by voice: on Android it uses the system speech recognizer (works without an AI transcription provider); on desktop/web it records with your microphone (or lets you upload an audio file), sends it to your configured OpenAI-compatible `/audio/transcriptions` provider, and appends the transcript to the capture text. Everything else runs on-device and works offline; AI chat and MCP clients can also call the same `capture_quick` tool.

Examples:

| Type this | You get |
|---|---|
| `Pay rent tomorrow at 9am #finance !high` | Todo due tomorrow 09:00 with tag `finance` and high priority |
| `Meeting with Alex next tuesday 3pm for 1h` | Calendar event next Tuesday 15:00–16:00 on your first local calendar |
| `Lunch with Sam tomorrow` | Event tomorrow at 12:00 (food keywords get a smart default time) |
| `Standup every weekday at 9:30am` | Repeating event on Mon–Fri |
| `remind me 15m before meeting with Alex tomorrow at 3pm` | Event with a 15-minute reminder |
| `Habit: read 30 min every day at 9pm` | Daily habit with a 30-minute target and 21:00 reminder |
| `Gym 3x a week` | Weekly habit, 3 times per week |
| `quit: smoking` | Quit/avoid habit |
| `Note: Launch plan` + Shift+Enter + body text | Note with a title and Markdown body |
| `Goal: launch Persona 1.0 by Dec 31 #work` | Goal with target date and tag |
| `meeting in 30 minutes` | Event starting 30 minutes from now |

Syntax cheat sheet:

- **Kind**: default is a todo; use `note:`, `habit:`, `event:`, `todo:`, `task:`, `goal:`, `quit:` / `avoid:` prefixes, or let Persona infer it (event keywords like meeting/lunch/dentist; habit hints like `3x a week`, `every morning`, `30 min every day`).
- **Dates**: `today`, `tonight`, `tomorrow`, `yesterday`, weekdays (`friday`, `next monday`), `in 3 days`, `next week`, `Jan 5`, `5 Jan 2027`, `2026-12-31`.
- **Times**: `3pm`, `3:30 pm`, `15:30`, `noon`, `midnight`, `tomorrow morning`, `in 2 hours`. An event with a date but no time becomes an all-day event; a time that already passed today moves the event to tomorrow.
- **Repeats**: `daily`, `every day`, `every monday and wednesday`, `every weekday`, `3x a week` / `3 times per week`, `every 2 weeks`, `monthly`.
- **Duration**: `for 1h`, `for 45 min` (event end time or habit duration target).
- **Priority**: `!low`, `!medium`, `!high`, `!urgent`, or `!1`–`!4`.
- **Tags**: `#tag` (for todos, events and habits).
- **Reminders**: `remind me 15m before`, `reminder 1h before`.
- `Shift+Enter` adds a new line (useful for notes); `Enter` captures; `Esc` closes. Recent captures are kept locally and can be clicked to reuse.

## Daily Planner & time blocking
- Open **Planner** in the sidebar (or the **Daily plan** card on Today) and pick a date with the arrows, the date field or **Today**.
- On the vertical 24-hour timeline: **click an empty slot** to add a block (snapped to 15 minutes), **drag a block** to move it, or **drag its top/bottom edge** to resize. Click a block to edit its title, date, start/end, type (Deep focus, Task work, Admin, Personal, Break, Time block), accent color, notes and linked task.
- Blocks cannot overlap; dragging across another block is rejected with a message and the block snaps back. Blocks start at 5 minutes minimum.
- **Unscheduled tasks** lists open todos without a block on that day; click one to reserve the next free 45-minute stretch. **Quick blocks** place one-tap templates (Deep work 90m, Task sprint 45m, Admin sweep 30m, Break 15m, Personal 60m) in the next free stretch.
- Mark a block done with its circle; if it is linked to a task, the task is completed too (and reopening reopens the task). Creating a linked block with Completed on completes the task.
- Header chips show planned time, free time and completed blocks; the sidebar shows where the time goes by block type. Today's **Daily plan** card previews up to six blocks and links to the full planner.
- Blocks are stored in `planner_blocks`, included in backups/Cloud Sync and can be managed by AI/MCP tools (`planner_list_day`, `planner_open_tasks`, `planner_create_block`, `planner_update_block`, `planner_delete_block`, `planner_set_done`).

## Focus & Pomodoro sessions
- Open **Focus** in the sidebar (or start from **Today**, a **Planner** block's **Start focus** button, or the timer icon on an open task in Todos). Pick a preset (25/50/90 minutes) or custom focus length, an optional break (0/5/10/15 minutes or saved default), a label, and optionally link an open task, today's planner block, or a build habit.
- While a session is running, a live countdown ring appears on Focus, Today and Planner with **Pause/Resume**, **Finish** (complete early counts the focused time) and **Cancel**. Only one session can be active at a time. Closing/reopening the app keeps the session state; the background scanner auto-completes it when the planned time is reached (accumulated time is capped at the planned length) and emits a completion notification plus a break-start reminder, then a break-end reminder when the break is over.
- Completing a session with at least one minute of focus logs a Business **time entry** automatically (one per session, idempotent; failures are recorded on the session without losing the session). If you linked a build habit, completion logs a check-in for today (duration habits add the focused minutes, count habits add one, check/weekly habits are marked done without overwriting an existing note/mood; quit/avoid habits show a non-fatal message). Completing a linked planner block marks the block done too.
- Focus sessions are stored in `focus_sessions` and included in backups and Clear data; Cloud Sync only replicates terminal (`completed`/`cancelled`) sessions so another device cannot auto-complete and duplicate time/habit side effects. Settings store default planned/break minutes (`focus_planned_min`, `focus_break_min`). AI/MCP tools: `focus_list_sessions`, `focus_get_session`, `focus_active_session`, `focus_today_summary`, `focus_stats`, `focus_get_settings`, `focus_start_session`, `focus_pause_session`, `focus_resume_session`, `focus_complete_session`, `focus_cancel_session`, `focus_update_settings`.

## Reminders & nudges
- **Habits**: set a reminder time in a habit's edit form. When due, Persona alerts you once that day unless the habit is already done/logged.
- **Journal**: open Journal → Settings and enable **Daily journal reminder** with a time (default 20:00). It fires once when the time passes if today's entry is still empty; writing an entry skips it. Changing the reminder time resets today's fired marker but an existing entry still suppresses it.
- **Weekly review**: open Updates → Schedule and enable **Weekly review reminder**, pick a weekday and time. If that week's review has not been saved, Persona shows a native/in-app notification and an accent banner in the app with **Open weekly review** (opens the review wizard). It fires once per day and is skipped when the week is already reviewed.
- **Bills & subscriptions**: active recurring money rules with a reminder window show an upcoming-bill reminder once per due occurrence (before auto-posting on the due day), with the rule name, amount and due date.
- **Budgets**: when a budget reaches its custom warning threshold or goes over its limit, an alert fires once per period (and again on escalation from warning to over), as an in-app toast and desktop/Android notification.
- **AI automations**: scheduled automations with notification delivery show a concise summary of the run result (or the error) as a toast/native notification.
- **Focus**: focus-session completion and break start/end reminders show as in-app toasts and desktop/Android notifications (break start includes the break length; break end announces focus is ready again).
- **Delivery**: in-app toasts while the app is foregrounded; on desktop, native system notifications (Windows Toast, Linux D-Bus, macOS Notification Center) through Wails notifications; on Android, local notifications while backgrounded. Reminders run while Persona is running and are not replayed after the app is closed.

## App lock (PIN)

- Open **Settings → App lock**, choose a 4–12 digit PIN (avoid `1234`, repeated digits or sequences like `12345`), and enable it. The PIN is hashed with PBKDF2-HMAC-SHA256 and a random salt, then stored in the OS keychain (desktop) or Android Keystore-backed secure storage — never in SQLite, backups, logs or Cloud Sync.
- When app lock is on, Persona starts locked and shows a full-screen lock screen with numeric keypad on mobile. `Enter` unlocks; five wrong attempts trigger a 30-second lockout. Unlock state resets on restart.
- **Auto-lock** (Settings): Manual only, 1, 5, 15, 30 or 60 minutes of inactivity. Any pointer, key, wheel or touch activity resets the timer. Locking hides the app UI immediately.
- **Lock now**: `Ctrl+Shift+L`, the **Lock app** button in the sidebar, command palette → **Lock Persona**, or the **Settings → App lock** button.
- **Change PIN** requires the current PIN; **Remove app lock** also requires the current PIN.
- **Forgot PIN**: there is no recovery code. The lock only protects the UI; data is not encrypted by the PIN. If you truly cannot unlock, remove the `app_lock` secret from your OS keychain/secure storage (or clear the fallback `secrets.fallback` entry `app_lock` on disk) — this removes the lock but does not touch data. Clearing **Settings → Danger zone → Clear all data → API keys, tokens, sync key & app lock** also removes it. Keep a backup of your data either way.

## Screens

### Today
The first screen. It shows active projects, tasks due today and overdue tasks, the habit checklist, today's events, a Goals snapshot (active/due soon and top 3 goals with progress), a Daily journal card, any unacknowledged AI automation results for today (dismiss or open Automations), a Focus timer/quick-start card with today's focus minutes, a Blocked tasks card (tasks waiting on open dependencies, linking to the project), and shortcuts to create a task, note or event. Tick a task or check a habit right on the screen. **Smart capture** opens Quick Capture from the header.

### Projects & Kanban
- Create a project with name, description, color, status, dates and optional client.
- Each project has boards with editable columns (add, rename, reorder, delete, WIP limit, done column).
- Cards are tasks. Drag cards between columns or use the keyboard move actions in the card menu.
- Open a project to switch between **Board**, **List**, **Timeline** and **About** views. Archive projects to hide them without deleting data.
- **Timeline (Gantt)**: open a task and set its **Start date** and Due date; add **Dependencies** (Blocked by / Blocks) from the Task details modal. Dependencies must be between tasks in the same project (or standalone tasks), cannot self-reference or form cycles, and blocks cross-project moves until removed. The Timeline tab plots task bars across the project window with day/week zoom, a Today marker, dependency arrows (critical edges accented, violations dashed), critical-path highlighting, projected start/end dates, and warnings for dependency date violations, projected lateness, overdue tasks, missing dates and a late project. Click a bar to open the task. Blocked open tasks also appear on Today. AI/MCP tools: `project_timeline`, `tasks_list_dependencies`, `tasks_list_blocked`, `tasks_add_dependency`, `tasks_remove_dependency`, `tasks_set_dates` (with undo for dependency/date writes).

### Todos
- One list for project cards and standalone todos.
- Views: Today, Upcoming (next 7 days), Inbox (no date), All and Completed. Filter by project, tag or priority.
- Quick add: type a title and press Enter. Open a task for notes, start date and due date/time, reminder, priority, repeat, dependencies, checklist items and comments. Open tasks also have a quick **Focus** timer button.
- Overdue tasks are highlighted. Completing a repeating task creates the next occurrence (start/due dates shift together when both are set).

### Habits
- Habit types: check, count (with unit and target), duration (minutes) and weekly frequency; build or quit/avoid.
- Check in from the Today checklist or the habit detail screen. Each check-in can have a note and a mood.
- See the current streak, best streak, month heatmap and full history.
- Quit / avoid habits (for example quitting porn or masturbation) track a clean streak with a live day/hour/minute/second timer, a "why you are quitting" note, and a harm score (points per slip + points per minute).
- Log each slip with date, time, how many times, minutes spent, severity 1–5, trigger, mood before/after and a note. Several slips per day are allowed, and a day with slips cannot be marked clean until they are removed.
- Log resisted urges (date, time, intensity, trigger, note) to see how many urges you beat.
- Harm analysis shows total/today/30-day harm, average slip, 30-day daily harm chart, high-risk times of day (morning, afternoon, evening, night), triggers ranked by harm, heaviest day, time lost, clean-day rate and clean milestones.
- Reminders show as an in-app notification at the set time while Persona is running.

### Goals
- Set goals with title, Markdown description, category, period (quarter, month, year or custom), start/target dates, status (active, paused, completed, archived), color and tags.
- Open a goal to manage **milestones**: add with optional due dates, check/uncheck, delete. Progress is derived from completed milestones; completing all milestones completes the goal, and reopening one reactivates it. Goals without milestones use a manual progress slider.
- Cards show status, period, category, progress bar, milestone counts, due/overdue label and tag preview. Filter and search by status, category, period, title, description or tags.
- Stats: active goals, completed, average progress, due soon (next 30 days), overdue and category breakdown.
- **AI/MCP**: `goals_list`, `goals_get`, `goals_summary`, `goals_create`, `goals_update`, `goals_set_progress`, `goals_delete`, `goals_add_milestone`, `goals_update_milestone`, `goals_delete_milestone` with snapshots and undo. Goals are included in universal search, Analysis (active/completed/due soon/overdue/average progress/top goals), reports stats, backups, Cloud Sync and Clear data.

### Journal
- One entry per day, saved for the date you pick (today by default). Pick **Mood** (1 Rough … 5 Great) and **Energy** (1–5), then add a title, gratitude, highlights, challenges, a Markdown reflection with preview, and tags.
- **Journal settings** (Settings button in the Journal header): customize all five mood labels and all five energy labels, section labels and placeholders for gratitude/highlights/challenges/reflection, hide the Energy picker or Challenges section, toggle **Autosave** and set its delay (1–30 seconds), edit the reflection prompt library (one per line), or reset to defaults. Settings are stored locally in SQLite.
- **Interactive editor**: completion ring in the header shows how complete the day is; autosave shows “Unsaved · autosaving…” then “Saved HH:MM”; `Ctrl+S` saves, `Alt+←/→` changes day; reflection prompt bar supports **Shuffle** and **Insert** (adds the prompt as a Markdown quote); mood/energy tiles animate on hover/selection; word count updates live.
- The **month calendar** colors days by mood; click any past or today's day to read or edit it. Future days are locked. Clicking a bar in **Mood distribution** filters the entries timeline by that mood (click again or clear to reset).
- **Entries** timeline shows recent entries with search, mood filtering, tags, word counts and delete. Unsaved edits auto-save (when enabled) and always save when you switch days.
- **Audio memos**: use the recorder or upload an audio file in the entry's **Audio memos** section (webm/ogg/wav/m4a/mp4/mp3, up to 25 MB). Memos are attached to the saved entry (draft content is saved first), play inline, download, and can be deleted with confirmation. On Android you can record via the WebView microphone permission; on desktop via your browser microphone or audio upload.
- **Stats**: total entries, current and best streak (today still open does not break a streak), average mood, average energy, entries this month and mood distribution.
- **Today** shows a Daily journal card with today's mood/energy or a prompt to write, and opens the Journal screen.
- **Export .md** in the Journal header writes all entries (newest first, with mood/energy, tags, gratitude, highlights, challenges and reflections) to `exports/journal-YYYYMMDD-HHmmss.md`.
- **Journal & mood**: Statistics/Markdown review includes journal entries, average mood and average energy; the Analysis screen also shows a mood trend bar chart for up to the last 60 entries in the selected range.
- **AI/MCP** tools: `journal_list_entries`, `journal_get_entry`, `journal_get_by_date`, `journal_summary`, `journal_save_entry` (upsert by date) and `journal_delete_entry`, with undo for saves and deletes.
- Journal entries are included in backups, Cloud Sync (encrypted rows), selective Clear data and tags.

### Skills
- Track a skill with category, status, progress (0–100 %) and level.
- Log practice sessions (minutes, progress change, note) to build a timeline and chart.
- Add goals, resources and certificates. Certificates can store an image or PDF.
- Use the AI quick actions to suggest next steps or a learning path.

### Notes & Brainstorm
- Notebooks hold notes. Notes are Markdown with a toolbar, live preview and autosave.
- Search notes with the search box (SQLite FTS5). `[[Note title]]` creates wiki links; Obsidian-style `[[Note|alias]]`, `[[Note#Heading]]`, `[[Folder/Note]]` and `[[Note.md]]` resolve to the note title, while image/file embeds like `![[photo.png]]` are ignored. Backlinks show on the note with a **context snippet** of the linking line.
- **Templates**: click **Templates** (or **New note → From template…**) to start from built-in templates — Daily Journal, Meeting Notes, Project Plan, Weekly Review, Book Notes, Decision Log and a Brainstorm Board — or custom templates. Templates support placeholders `{{title}}`, `{{date}}`, `{{time}}`, `{{datetime}}`, `{{week_start}}` and `{{weekday}}`, default tags and note/brainstorm type. Built-ins are read-only (duplicate to customize); custom templates can be created, edited and deleted. Templates are stored locally and in backups/Cloud Sync (custom templates sync across devices).
- **Obsidian vault sync**: click **Obsidian** to connect a local vault folder (desktop folder picker or manual path). **Sync now** performs two-way sync of `.md` files:
  - skipped: hidden folders/files (`.obsidian`, `.trash`, etc.), non-Markdown files; limits: 5,000 notes and 2 MB per note;
  - new vault files pull in as notes (filename becomes the title; YAML frontmatter tags are imported on first pull; folder paths are kept in the mapping for round-tripping);
  - local edits push to the mapped vault file; a Persona rename renames the vault file; vault edits pull into Persona;
  - deletes propagate in both directions (deleting a mapped Persona note removes its vault file on the next sync; deleting an unchanged vault file removes the note);
  - if both sides changed, the newer version wins and the note is listed under **Conflicts** in the sync details; file-level errors are listed too;
  - enable **Push new Persona notes into this vault** to copy unlinked Persona notes into the vault root as new `.md` files;
  - settings allow enabling automatic background sync (enabled vaults sync every 5 minutes while Persona is running), renaming, removing a vault (notes and vault files are kept), and show last sync time, scanned/pulled/updated/pushed/deleted/renamed/conflict/skipped counts and errors. Manual **Sync now** always works.
  - On Android, use **Import folder** for a one-way copy of Markdown files (frontmatter tags are imported too); native folder-path sync is desktop-only.
- **Graph** opens the note knowledge graph: active notes are nodes (colored by note/notebook color, pinned ring, small violet marker for Obsidian notes), resolved wiki links are solid arrows, entity links to notes are dotted, and unresolved wiki targets appear as dashed ghost nodes. Select a node to highlight its neighbors, inspect outgoing links and backlinks (clickable to walk the graph), notebook, tags, source, incoming/outgoing/degree counts and updated date; create a missing note directly from a ghost node; toggle **Focus neighbors**; filter by title/tag/notebook; show/hide unresolved nodes and unlinked notes; drag nodes; zoom; open the note; stats show notes, links, backlinks, unresolved targets, isolated notes and the top hub. The layout uses spatial-hash repulsion so large graphs stay responsive, and supports keyboard selection.
- Attach files to a note, including **audio memos** recorded or uploaded from the note footer (audio attachments get an inline player; non-audio attachments keep the file preview/download flow). Import `.md` files and export a single note or all notes.
- Brainstorm notes open a board of idea cards. Convert a card into a note, task, project or skill.

### Money (personal finance)
A dedicated flexible workspace for personal money, separate from Business bookkeeping. Tabs:
- **Overview**: net worth, month income/spent/net, today totals, 30-day animated cash-flow chart, top-spending donut, wallet strip, upcoming subscriptions, next-7-day plan totals and recent transactions. **Active budgets** cards appear automatically when their window is active or within the next day (for example a Dinner envelope from 18:00–23:00); click **Log actual** to record the real spend. Budgets with a display window also emit an auto-show reminder once per window.
- **Transactions**: add income/expense with amount, date, wallet (currency follows the wallet), category/subcategory, optional budget envelope, merchant and notes. Filter by kind/wallet/category/budget/date/search, sort, paginate (50 per page, API max 500), edit/delete. **CSV** exports the current filter; **Import** accepts CSV with flexible headers (`date`, `kind`/`type`, `amount`, `currency`, `wallet`/`account`, `category`, `subcategory`, `merchant`/`payee`/`description`, `notes`, `budget`, optional `base_amount`/`base_currency`), creates missing wallets/categories/subcategories, converts currencies, handles common date/amount formats, deduplicates repeated rows and reports created/skipped/failed with line messages. CSV also imports exported `base_amount` so it works before rates exist.
- **Budgets**: create one-off events (preset **Dinner tonight** fills a 18:00–23:00 auto-show window and 50 amount; change anything), daily/weekly/monthly/yearly cycles, or every-N-days custom cycles. Set amount and any currency, spending limit or income target, optional category (with include-subcategories), optional wallet, start/end dates, display window (`Shows from`/`until`, overnight supported), rollover unused, warning % and auto-show. **Log actual** opens a quick modal showing the live under/over projection; quick buttons fill remaining/half/full limit, and over-budget amounts are accepted and flagged. Cards show spent, effective limit (with rollover), remaining/over, percent, window, transactions and warnings; pause/enable via the power button; edit/delete with confirmation. Filters: All/Active/Upcoming/Near or over/Ended/Off.
- **Plan**: choose start date, any number of next days (presets 7/14/30/60/90 or custom 1–180), and display currency. The strip shows starting balance (all included wallets converted), planned in/out, ending and lowest balance; a warning appears if the plan dips below zero. Each day shows opening → closing, planned items and automatic renewal/budget-window events. Add planned income/expense with optional wallet/category/budget; **Post** opens actual posting where the real amount can be lower or higher than planned and shows the difference; posted lines create real transactions and are idempotent; skip/restore, edit, delete; clear all unposted items in the range. Deleting the linked transaction reopens the planned line.
- **Accounts**: total money in reporting currency, assets, debts, wallet cards with live balance in wallet currency and converted base value, opening balance, institution and archive handling; add/edit/delete wallets; **Move money** creates transfers between wallets with optional fee; leaving receive amount empty auto-converts at the live rate; transfers never count as income/expense.
- **Subscriptions**: monthly/yearly normalized base totals, next renewal and cancel deadlines due within 7 days. Track name, amount/currency, billing cycle + interval/custom days, next billing, start/end, cancel-by date, reminder days, wallet/category, URL, notes, auto-renew, auto-post and notify-before-end. Active cards show next billing countdown, cancel deadline (urgent highlight within 7 days), **Log charge** (posts an expense and advances one cycle), **Cancel now** (stops future charges/reminders), pause/resume, reactivate cancelled, history (price/cycle/status/charge), edit/delete. **Run due** posts all due auto-post renewals immediately; the background scanner does this automatically while Persona runs. Cancel/renewal reminders fire once per cycle, and no reminder/charge occurs after cancellation.
- **Recurring**: scheduled personal income and expenses separate from subscriptions (salary, rent, utility bills, allowances). Create rules with kind, amount/currency, wallet/category/budget, frequency (daily, weekly, monthly, quarterly, semiannual, yearly or custom days), interval, start/next/end dates, **Auto-post when due**, **Upcoming reminder** (reminds `N` days before, once per occurrence), color and notes. The strip shows normalized monthly recurring income, expenses, net and next due rule. Cards show cycle, next due countdown, last posted date, auto-post/reminder chips and monthly base equivalent; **Post now** logs the next occurrence as a real transaction and advances the schedule, Pause/Resume toggles auto-posting/reminders, Edit/Delete manage the rule. **Run due** posts all due auto-post rules immediately; the background scanner also does this every 30 seconds. Active rules appear in the flexible Plan projection (income/expense affecting each day's closing balance). Editing a rule resets its pending reminder; deleting a rule keeps already-posted transactions.
- **Insights**: range presets/custom dates, granularity auto/day/week/month, display currency, expense/income/both, wallet and category drill-down filter. Animated KPI strip with previous-period deltas and savings rate; flow-over-time chart; hierarchical category breakdown with shares, averages and subcategory drill-down (click a row), donut + largest single expense; weekday averages, top merchants and wallet flows; daily heatmap; data-backed insights. Results are cached per filter + database write version.
- **Categories**: category/subcategory tree with colored icon tiles, kind, child count, status; add/edit/archive/restore/delete; add a subcategory directly from any row. The category editor has a preview tile, **searchable icon library** (100+ minimal icons for food, shopping, home, transport, health, money and growth), **Auto** suggestion from the name, **Default**, **custom emoji/symbol** input and full color swatches + custom color. Seeded categories come with icons automatically; edits apply across Categories, Transactions, Overview active/recent lists, Budgets, Plan items and Recurring rules. Categories nest up to 8 levels; income/expense kinds must stay compatible; deleting a category removes its subtree while transactions/budgets stay uncategorized.
- **Currencies**: reporting-currency selector, auto-rate toggle, **Sync rates** (free providers, manual rates never overwritten, last sync status), live converter showing converted value, effective rate, source (manual/auto/cross) and multi-hop path; currency list with add custom currency and delete unused non-base codes; exchange-rate list with source, inverse and delete; manual rate form `1 baseCode = rate quoteCode`. Changing the base currency requires rates from every used currency and rebuilds all transaction base snapshots.
- **Today**: when Money has data, Today shows a Money card with net worth, next-7-day out, active auto-show budgets (one-tap **Log** opens the same quick actual modal) and upcoming renewals. AI/MCP `money_*` tools cover the same operations with undo; search (`Ctrl+K`) and the command palette include Money transactions via the `money` filter.

**Custom dropdowns:** every select in the app now opens Persona’s own themed dropdown instead of the native OS picker. Long lists (7+ options, such as categories) get a search field; options support group headings, disabled entries, checkmarks, keyboard arrows/Enter/Escape/Home/End/type-to-search, and Android hardware back. The panel opens below the field, flips above when needed, or becomes a compact sheet above the soft keyboard; it repositions on scroll/resize. Money category menus show each category’s icon and color.

**Android keyboard & editing:** when the Android soft keyboard opens, Persona shrinks/pins the app shell and every full-screen overlay to the visible viewport (whether the host resizes the WebView or overlays the keyboard), hides the bottom tab bar, and scrolls the focused field into view. Modals keep their header and footer fixed with a scrollable body so large textareas and forms can always scroll; Notes and AI chat hide redundant page chrome while typing and fit their editing panes to the remaining space; Markdown/Article toolbars stay on one line (tools scroll horizontally, Preview/Edit stays pinned) and the Notes footer becomes a single compact scrollable row. The page itself never scrolls sideways; choose fields or rows scroll inside their own containers.

### Business
Tabs inside one screen:
- **Overview**: revenue, expenses, profit, outstanding invoices, pipeline value, top clients and monthly bars.
- **Clients**: people and companies with contact data, status, tags and notes.
- **Deals**: pipeline board by editable stages (won and lost stages are marked).
- **Products**: products and services with price, unit and active flag.
- **Invoices**: auto numbers (`INV-YYYY-NNNN`), line items, tax, discount, payments and computed status (draft, sent, partially paid, paid, overdue, void).
- **Recurring invoices**: in the invoice form choose **Repeats** (weekly, monthly, quarterly, yearly), optional next issue date (calculated from the issue date when left empty) and optional end date. When invoices load, every due period creates a draft copy with the same client, lines, tax, discount, notes and due-date offset, assigns the next automatic number, and advances the series. Children point to the root series; ending clears the next date. The detail modal shows recurrence and next issue date; invoice CSV includes recurrence columns.
- **Invoice export**: open an invoice and click **Export HTML** to write a self-contained, print-ready `exports/invoice-<number>.html` (escaped user fields, no scripts or remote resources, CSP restricted to inline styles, A4 print CSS). Open it in any browser and print to PDF.
- **CSV export**: Invoices and Money tabs each have a **CSV** button that writes the currently filtered rows to `exports/invoices-YYYYMMDD-HHmmss.csv` or `exports/money-YYYYMMDD-HHmmss.csv` (UTF-8 BOM, RFC 4180 quoting/escaping, amounts to 2 decimals, current currency code, category/client/project/account labels).
- **Money**: income and expense entries with categories and optional receipts.
- **Budgets**: create overall or category budgets for monthly, weekly or yearly periods. The panel shows a month selector, each budget's limit, spent, remaining and percent progress with ok/warning/over status, plus overall totals. Set a **custom warning threshold** (50–99%, default 80%; amber at the threshold, red over 100%) and enable **Roll over unspent budget** so leftover budget carries into the next period (chained across prior periods, capped lookback; an overspent period resets the carry). Budget cards show base limit, rollover carry and effective available limit. Threshold alerts fire once per period when a budget enters warning and again if it escalates to over budget, as in-app/native notifications; editing the budget resets the alert marker. Progress uses expense entries in each budget's period; duplicate category+period budgets are rejected. AI/MCP tools: `budgets_list`, `budgets_get`, `budgets_create`, `budgets_update`, `budgets_delete`, `budgets_status` (accept `rollover` and `warningPct`).
- **Bills & subscriptions**: recurring money rules (weekly, monthly, quarterly, yearly) with next/end dates, optional auto-post, subscription flag and reminder days. Due auto-post rules create money entries automatically (with `recurring_rule_id`) and catch up safely on next launch; **Run now** triggers posting immediately. The panel lists upcoming bills with a days-until timeline and a subscription summary with normalized monthly/yearly totals and next renewal. Marking a rule as a subscription surfaces it in the tracker and Analysis, and any change to its amount or frequency is logged in `subscription_price_history` (create/update/name-only/date-only behavior documented); deleting the rule cascades its history. AI/MCP tools: `recurring_rules_list`, `recurring_rules_get`, `recurring_rules_create`, `recurring_rules_update`, `recurring_rules_delete`, `upcoming_bills_list`, `subscriptions_summary`, `subscription_price_history_list`.
- **Time**: start/stop timer or manual entries with billable flags, hourly rate and invoiced state. Completed Focus/Pomodoro sessions with at least one minute automatically add a time entry here (using the linked task/project and session label).

The base currency comes from Settings.

### Whiteboards
- Start from a blank board or a template such as **Project flow tree** (project → SEO/SMM → nested work) or **Decision flowchart** (start, process, decisions with YES/NO paths and review loops).
- Press `W` (or pick **Flow** in the left toolbar) to open the flow builder. Choose a block preset, pick top-to-bottom or left-to-right growth, then click the canvas to place it.
- Select any block and click its **+** handle to add a connected child branch. The new block opens ready for typing its name — just type and click away. Repeat on any child to build nested trees as deep as you need.
- On a **Decision** (`diamond`) block, the **+** handle becomes **+ YES** and **+ NO** buttons that create color-coded labeled branches and open the child for naming.
- Use **Arrange** / **Tidy flow** to automatically lay out the selected branch or the whole flow, and **Flip** to switch direction. Use the Connector tool (`C`) to draw extra links or review loops.
- Double-click any block to rename it in place, or edit the label and details in the inspector. Drag to move, resize from the corner, and use undo/redo as usual.

### Schedule
- Calendar books (local or ICS) with colors and visibility toggles.
- Events with date, time, all-day flag, location, description, repeat (daily, weekly, monthly with interval, weekdays, count or until), reminders and links to other records.
- Views: Day, Week, Month and Agenda.
- Add an ICS subscription URL to read events from Google Calendar, Outlook and similar tools. ICS events are read-only. Sync now or wait for the refresh interval.
- Click **.ics** in the Schedule header to export all local events to `exports/persona-calendar-YYYYMMDD-HHmmss.ics` in your data folder (RFC 5545 with escaping/folding, descriptions, locations, categories, RRULE and VALARM reminders). `ScheduleService.ExportICS(bookID)` also exports one book when given a book id.
- Click **Import** in the Schedule header to pick an `.ics` file (max 10 MB, max 5000 events). It creates a new local calendar named after the file (or imports into an existing local book via `ScheduleService.ImportICS`), maps VEVENT fields, descriptions, locations, categories, repeats, VALARM reminders and all-day dates, dedupes by UID (re-importing updates instead of duplicating), skips invalid blocks and reports created/updated/skipped counts. Imported events are normal editable local events.

#### Two-way Google Calendar sync
- Open **Schedule → Calendars → Google Calendar**. In Google Cloud Console enable **Google Calendar API**, create an **OAuth client ID** of type **Desktop app**, and paste the client ID + client secret into Persona. Web clients must register `http://127.0.0.1:53682/oauth/google/callback`.
- Click **Save & connect Google**: Persona opens a temporary loopback callback listener on `127.0.0.1:53682` and opens the Google consent page in your system browser. Complete sign-in; the modal updates automatically and lists your calendars. Pick a calendar, adjust local name/color/auto-sync interval and click **Add Google calendar**.
- Client secret and OAuth tokens are stored only in the OS keychain (desktop) or Android Keystore-backed secure storage — never in SQLite, backups, logs or Cloud Sync. **Disconnect** revokes the token; your local synced events stay as a normal calendar.

#### Two-way CalDAV sync
- Open **Schedule → Calendars → CalDAV**. Enter a server URL (for example a Nextcloud, Fastmail, iCloud or Radicale CalDAV URL), username and password/app password, then **Find calendars** to discover collections and pick one. You can also paste a calendar collection URL directly. Click **Add CalDAV calendar**.
- CalDAV passwords are stored only in `internal/secrets` (OS keychain / Android secure storage). Deleting the connection removes the saved password and local book; the remote calendar is never deleted.

#### How sync behaves
- Synced calendars appear as normal editable books in Schedule and its sidebar; new events can be created there. Local saves also queue an immediate background push and the auto-sync loop checks enabled connections every minute when their interval (default 15 min) is due.
- Local creates/edits/deletes push to the remote calendar. Remote creates/edits/deletes pull into Persona incrementally: Google uses `syncToken` (retrying a full sync when Google returns 410), CalDAV uses RFC 6578 `sync-collection` with `sync-token` and falls back to a full `PROPFIND` listing when the server does not support it.
- Updates send `If-Match` where supported. If both sides changed the same event, the newer edit wins and the Sync summary/toast lists the conflict titles. A remote deletion combined with a local edit keeps the local edit and recreates it remotely. All-day events, recurring rules, locations, descriptions and reminders are mapped both ways; colors and (for Google) categories stay local.
- `Sync now` in the calendar list/sidebar runs a sync immediately; errors are stored on the connection and shown under the calendar. Sync tokens and mappings are device-local (not included in Cloud Sync); the local event copies are normal synced rows in backups.

### AI Chat
- **Providers**: add an OpenAI-compatible provider with name, base URL, API key and default model. Quick presets in the Add provider dialog fill **Ollama** (`http://127.0.0.1:11434/v1`) and **LM Studio** (`http://127.0.0.1:1234/v1`) for local models with no API key, plus OpenAI, OpenRouter, Groq, DeepSeek, xAI and Together endpoints. Fetch models from `GET {base}/models`. Test the connection. Use the KeyRoute preset for `http://127.0.0.1:11435/v1`.
- **Chat**: pick a model, send a message and watch the streamed answer. Stop a message or regenerate the last answer. Delete old sessions.
- **Tools**: the AI can read and change data in every module through the shared tool registry. `search_all` runs unified ranked full-text search across all modules.
  - Read tools run at once.
  - Create and update tools ask for approval, unless "Auto-approve this chat" is on.
  - Delete tools always ask, even with auto-approve on.
- **Audit & undo**: every write or delete is stored in the audit log with before and after snapshots. Undo an action from the Activity tab or the chat panel.
- **AI memory**: persistent facts/preferences saved in local SQLite (`ai_memories`) are injected into every chat system prompt; pin memories to sort first. Manage from **AI Chat → Providers → AI memory** or with `ai_memory_list/add/update/delete` tools.
- **Notes RAG**: configure an embedding provider (default enabled provider or a specific one) and embedding model in **AI Chat → Providers → Notes RAG** (for example `text-embedding-3-small` or local Ollama `nomic-embed-text`). Click **Index notes** to embed active notes into `note_embeddings` (unchanged notes skipped, stale removed). AI chat and `notes_semantic_search` retrieve notes by cosine similarity; when not configured or not indexed it falls back to keyword search with a warning. Use **Search notes** in the card to test results, and **Settings → Desktop & updates** for desktop shell controls.
- **Voice & transcription**: in **AI Chat → Providers → Voice & transcription** pick a provider and transcription model (for example `whisper-1`, `gpt-4o-transcribe` or a local whisper model) and Save. Desktop/web voice capture and audio uploads use `POST {base}/audio/transcriptions` on that OpenAI-compatible provider (25 MB audio limit, 90-second timeout; API key stays in the keychain and is redacted from errors). Android Quick Capture uses the device's native speech recognizer and needs no transcription provider. Audio files are not stored unless you explicitly save an audio memo.
- **Automations**: open **Intelligence → Automations** to schedule AI jobs you do not want to run by hand. Each automation has a name, prompt, schedule (`daily`, `weekdays`, `weekly` with weekday, or `monthly` with day of month, clamped to the month length), local time, provider/model (defaults to your first enabled provider/default model), and a tool policy:
  - `read_only` exposes only read tools to the model and blocks write/delete tool calls.
  - `auto_approve` lets the model run write tools automatically (audited and undoable) but **delete tools are always denied** in automations.
  - Delivery can go to native/in-app notifications, the **Today** results banner, and/or today's **Journal** entry as an appended `## <automation name>` draft section. Journal drafts never overwrite your existing reflection, title, mood, energy, gratitude, highlights, challenges or tags; if your reflection is full the run records a delivery warning instead.
  - Use **Run now** to test immediately, expand recent runs to read the result or error, and dismiss Today results to acknowledge them. Scheduler scans every 30 seconds while Persona is running; missed earlier days are not replayed. Deleting an automation removes its run history; cancelling an active run hides it from Today/notifications/journal.
  - AI/MCP tools: `automations_list`, `automations_get`, `automations_create`, `automations_update`, `automations_delete`, `automations_run_now`, `automations_runs`.

API keys are stored in the OS keychain and never go to the database, logs or backups.

### MCP & Tools
- **Server**: On Windows and Linux, Persona exposes an MCP server at `http://127.0.0.1:11436/mcp`. Turn it on or off, turn on read-only mode, copy the bearer token, rotate the token and copy ready-made client config snippets. Tools are the same registry as AI chat. On Android the local server is unavailable (no loopback listener); the Server tab explains this, while the client and call log continue to work.
- **Client**: add outside MCP servers over `stdio` (command, arguments, environment, working folder) or `http` (URL, headers). Test the connection, discover tools and enable each tool. Enabled tools become available to Persona's AI chat as `mcp_<server>_<tool>`.
- **Call log**: recent calls with tool, status, duration and source.

### Analysis
Pick a date range: last 7, 30 or 90 days, this month, this year, all time or custom. See task flow, habit completion and heatmap, income and expenses by month, project progress, business totals, skill practice and time distribution.

- **What stands out**: short data-backed highlights at the top of the screen (mood direction, strongest/weakest habits, slip days, goals needing attention, strongest correlation).
- **Journal & mood**: written days, average mood/energy, share of days covered, weekly mood/energy slope chips and a 7-day linear mood forecast shown as faded bars next to logged entries.
- **Goals progress**: active/done/due-soon/overdue tiles plus a pace chip per goal (`on track`, `behind`, `at risk`, `overdue`, `paused`, `no deadline`, `done`), milestone counts, days left, required %/week, projected completion date and completed-by-month chips.
- **Habits**: weekly completion chart with a 4-week forecast, daily heatmap, best streak, avoid-habit slip-day totals, per-habit trend in percentage points per week, forecast rate next week, current/best streaks and progress bars. Avoid habits count `habit_slips` (and legacy zero logs) so clean-day rates and streaks are accurate; weekly-target habits are evaluated by week.
- **Spend forecast**: current-month budget progress bars (ok/warning/over, with custom threshold and rollover carry base + available), month-to-date expense, daily pace, projected month-end spend, next-30-day upcoming bills, subscription monthly/yearly totals and next renewal, subscription price/frequency changes inside the selected analysis range (old → new, delta, normalized monthly delta, newest first, capped list), plus budget/bill/price-change insights.
- **Focus sessions**: completed focus time and session counts for the range, completion rate (completed vs cancelled), average session, best day, today's minutes, current focus streak, daily focus bars, and top tasks/projects by focused minutes.
- **Patterns & correlations**: pairwise Pearson correlations between mood, energy, habit completion, tasks completed, tracked time and skill practice over up to the last 180 days of the selected range. Requires at least five overlapping days; shows `r`, strength, direction and an example sentence. Correlation is not causation.
- **Weekly review wizard** (Analysis header or Updates → Generate now): step through **Snapshot** (week navigation, previous-week deltas, automatic highlights, habits/goals/pattern previews), **Reflect** (1–5 star rating, wins, challenges, lessons), **Plan** (next focus, habit plan, goal plan, gratitude, optional **AI draft** from your default provider) and **Preview & save** (Markdown preview; saving creates/updates the weekly report and stores answers in `weekly_reviews`; export Markdown or open Updates).
- **Performance**: analysis results are cached per range and database write version (any write invalidates automatically); habit analytics load only active habits' date/value data, use binary-search range counts and no longer iterate every calendar day; analytics covering indexes live in the owning module migrations; SQLite uses a 16 MB cache, memory temp store and 128 MB mmap.

### Updates
- Generate a daily or weekly report now, with an optional AI summary.
- Launch the **Weekly review wizard** directly from the Generate now card; saving a review updates the week's report with your own words.
- Reports are stored and shown in a timeline. Export any report as Markdown.
- Set the daily and weekly report schedule or turn each one off.
- Scheduled reports are created while Persona is running; a missed report is created on the next launch.

### Backup & Data
- **Backup folder**: choose any folder. A synced Google Drive, Dropbox or OneDrive folder works for cloud copies. Save the path manually or pick it with the native folder picker.
- **Backup now**: writes `persona-backup-YYYYMMDD-HHmmss.zip` to the folder. The zip contains `manifest.json`, `persona.db` (consistent snapshot), `attachments/` and non-secret `settings.json`.
- **Schedule**: off, on app start (if the last backup is older than 24 hours), daily at a set time, or weekly on a set day and time. Retention keeps the newest N backups (default 10) and deletes only older `persona-backup-` files.
- **Restore**: pick a backup from the list or choose a zip file. Persona checks the manifest, the database checksum and the schema version (a newer schema is refused), rejects unsafe or oversized archives (symlinks, entry count/size or compression-ratio limits), then shows exactly what will be replaced. After you confirm, Persona makes a safety backup (`persona-safety-YYYYMMDD-HHmmss.zip`) first, swaps the data, runs migrations and reloads the window.
- **Export notes**: writes all active notes to one zip of `.md` files in `<data folder>/exports/`.
- **Cloud Sync** (optional): choose Supabase or Firebase, follow the copy-ready setup steps and SQL/rules shown in the panel, save the provider, then create a Sync Key on your first device (shown once) and enter the same key on your other devices. Turn on **Sync enabled** and **Auto-sync**, test the connection, or click **Sync now** at any time. Every row, setting and attachment is encrypted on-device with AES-256-GCM before upload; provider credentials and the Sync Key live in the OS keychain, never in the database, logs or backups.
- **Attachments on this device**: attachment metadata syncs right away. Files that have not been downloaded yet appear as **ready to sync** placeholders in notes, skill certificates and money receipts; opening a preview downloads the file on demand when Cloud Sync is connected. You can also download one file or **Download all** from the Cloud Sync panel.
- **Conflicts and changes**: edits merge per item using last-writer-wins with a deterministic device tie-breaker, deletes sync as tombstones, and seeded/natural-key rows resolve to the same identity across devices. Changing the Sync Key, provider or provider URL starts a new sync space (local data is kept and mappings reset so everything uploads fresh). Backup zips and restores exclude Cloud Sync settings and device-local sync metadata.

See [Cloud Sync](CLOUD_SYNC.md) for provider setup SQL/rules, security details and troubleshooting.

### Settings
- General: name, timezone, week start (Monday or Sunday), base currency and theme.
- Local server: status and URLs, with copy buttons.
- Data: data folder, database path, attachments folder and schema version.
- Keyboard shortcuts table.
- **Desktop & updates (Windows/Linux)**: tray icon (Show, Quick Capture, Quit), global `Ctrl+Shift+Space` Quick Capture hotkey, **Start Persona on login** toggle (Wails autostart), and **Check for updates** against GitHub Releases with release notes + browser download/release buttons. A startup check shows a toast when a newer version exists. Android hides these desktop-only controls and reports the desktop shell unavailable.
- About: version and module list.
- **Danger zone → Clear all data**: opens a dedicated page listing every data group (projects, tasks incl. dependencies, planner, focus sessions, habits, journal incl. audio memos, goals, notes, skills, schedule, business incl. budgets/recurring rules, whiteboards, AI chats, AI automations & run history, AI providers, MCP servers, analysis reports, tags, activity logs, attachments, stored secrets and settings) with a live item count for each. Tick the groups you want to remove, click **Clear selected data** and confirm. Everything chosen is deleted in one transaction, including related links, attachment files and stored secrets; everything else is left untouched. A backup is offered first because the action cannot be undone.

## Backup and restore tips

- Copy the backup zip to another disk or cloud folder to keep it safe.
- Test a restore from time to time. The restore confirmation shows the backup date, app version, schema, attachment count and row counts before you commit.
- If a restore reports an error, your data from before the restore is in the safety backup file named in the message.
- A backup made in a newer app version can be opened after you update Persona. Restoring an older backup runs the missing migrations automatically.
- Cloud Sync settings (provider, sync flags) and sync metadata are device-local and are never included in backup zips. After restoring on a device, reconnect Cloud Sync with your Sync Key if needed.

## Cloud sync tips

- Use a dedicated Supabase project or Firebase project for Persona sync. The provider only stores encrypted rows and attachment blobs, but anyone with the project URL and public key can read or overwrite ciphertext, so keep your Sync Key private.
- Generate the Sync Key on your first device and enter the exact same key on every device. Persona cannot recover a lost Sync Key.
- Attachment metadata appears on other devices immediately; files show as **ready to sync** until downloaded on demand or from the pending attachments panel.
- If two devices edit the same item while offline, the newest edit by Lamport clock and device tie-breaker wins; deletes sync as tombstones.
- Never sync secrets: API keys, MCP tokens/environment, provider credentials, the Sync Key, local backup settings and activity/audit logs are excluded automatically.
- Changing the Sync Key, provider or provider URL clears local sync mappings and starts a new sync space; local data stays on the device.

## Troubleshooting

- **Port 11436 is in use** (desktop): another program uses the port. Close it, or change `mcp_port` in the store (port must be 1024–65535) and start Persona again. Android does not open this port.
- **AI provider errors**: check the base URL, API key and model. Provider errors appear in the chat and audit log. API keys never go to logs.
- **Keychain errors**: Persona falls back to `<data folder>/secrets.fallback` (mode 0600). Keep this file private.
- **Backup folder not set**: choose a folder in Backup & Data before you use Backup now or a schedule.
- **Calendar ICS sync fails**: check the URL and your network. An error is kept in the calendar manager and cached events stay visible.
- **Cloud Sync connection fails**: check the Supabase URL/anon key, or Firebase project ID, bucket, Web API key and Anonymous auth. Re-run the provider SQL/rules from `docs/cloud-sync/` or the setup panel, then click Test connection.
- **Attachment shows ready to sync**: connect Cloud Sync with the same Sync Key and download it from the preview or the pending attachments panel.
