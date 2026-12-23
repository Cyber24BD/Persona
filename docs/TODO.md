# Persona — Delivery TODO

Last updated: 2026-12-23

## Done in current loop
- [x] M23 Recurring invoice series (weekly/monthly/quarterly/yearly, auto drafts, end dates)
- [x] M22 Filtered CSV exports for invoices and money entries
- [x] M24 Calendar `.ics` import (merge by UID, new local calendar) + `goal:` Quick Capture
- [x] M25 Analysis mood & goals insights: Journal avg mood/energy + trend chart, Goals progress/top goals, report stats + Markdown review lines, Updates report grid
- [x] Analysis journal mood + goals charts & report review stats
- [x] M26 AI memory + Notes RAG: persistent encrypted-DB memories injected into AI system prompt, `ai_memory_list/add/update/delete` tools, provider/model embeddings config, note embedding index (`note_embeddings`), semantic search with keyword fallback, `notes_semantic_search` tool, AI Providers tab Memory + Notes RAG cards
- [x] M27 Desktop shell: system tray (Show, Quick Capture, Quit), global `Ctrl+Shift+Space` Quick Capture hotkey, start-on-login via Wails Autostart, GitHub Releases update check (startup toast + Settings → Desktop & updates card with release/download buttons), Android-safe no-op stubs
- [x] M28 Journal upgrade: flexible journal settings (labels/prompts/sections/autosave), settings modal, completion ring, debounced autosave, shortcuts, prompt shuffle/insert, clickable mood filtering
- [x] M29 Analysis deep insights & performance: mood/energy 7-day forecasts + slopes, habit weekly trend/4-week forecast + accurate avoid slips, goal pacing/projections/completion trend, bounded Pearson correlations + highlights, weekly review wizard (`weekly_reviews`, AI draft, save to weekly report), covering indexes in habits/journal/goals/todos/business/skills, rewritten bounded habit/log aggregation, SQLite cache/mmap tuning, write-version analysis cache, tests + docs
- [x] M30 Notes templates + Obsidian vault sync + graph enhancements: 7 read-only built-in + custom `note_templates` with placeholders/tags/type and Templates modal; Obsidian-style wiki link normalization (`[[Note|alias]]`, `[[Note#Heading]]`, `[[Folder/Note]]`, `.md`, skips embeds) + contextual backline snippets; two-way `obsidian_vaults`/`obsidian_files` sync with pull/update/push/rename/delete/conflict reporting, optional local push, frontmatter tag import, limits/errors and desktop folder picker (Android one-way Import folder); graph gains unresolved ghost nodes, note-to-note entity edges, tags/source/hub stats, recursive neighbor/backlink inspection, create-missing-note, filters, focus mode, drag/zoom and spatial-hash layout; backup/clear/sync specs updated; tests + docs
- [x] M31 Android Share-to-Persona + home-screen widgets: share-sheet text/links into prefilled Quick Capture (single/multiple/clip data, subject + shared banner, cold-start/locked queue, `pending_share.json` backed by `AppService.ConsumeSharedContent`), Today/Habits/Quick Capture RemoteViews widgets in Persona light/dark palette with adaptive rows, previews, one-tap task complete & habit toggle via headless Go JNI snapshot/action bridge, app-stop/periodic/install refresh + resume sync; emulator verified add widgets, share warm/cold, complete-task widget action; tests + docs
- [x] Release binaries rebuilt from current source (includes M26–M31: AI memory/RAG, desktop shell, Journal settings, Analysis deep insights, Notes templates/Obsidian sync/graph and Android share/widgets): `bin/persona.exe` (20,033,024 bytes, SHA-256 `869C2DB4B3241FCA74FFBA2BA2E556EB9081F0C6006CBCB6D455666DA4D53924`), `bin/persona.apk` (19,892,477 bytes, versionCode 9, arm64 + x86_64, SHA-256 `AC59AED2F4E83A71E87B5D25B731B24F57C00FFB3C7598BA49542F9975306864`); local NSIS installer build `bin/persona-amd64-installer.exe` (9,560,502 bytes, SHA-256 `25F5452C4826D9FF3A84B0360B052B34ABF132E63326D7D357E3B96A285ADD99`, not tracked in git)
- [x] Automated checks (`go test` plain + `sqlite_fts5`, `go vet`, `svelte-check`, `vite build`) and docs sync

## Requested backlog (not completed in this batch — needs external accounts/native work)
- [ ] Multi-currency rates: per-record currency + manual/remote exchange rates with converted totals in Business, Analysis and reports
- [ ] Google Calendar OAuth two-way sync + CalDAV sync (needs OAuth client credentials / CalDAV endpoint configuration from the user)

## Notes
- OAuth/CalDAV/RAG/tray/widget items need external accounts, provider credentials, or native platform host work; they should be
  implemented as separate modules/migrations with tests rather than shortcuts, so they are tracked here rather than faked.
