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
- [x] Release binaries rebuilt from current source (includes M26–M30: AI memory/RAG, desktop shell, Journal settings, Analysis deep insights and Notes templates/Obsidian sync/graph): `bin/persona.exe` (20,026,368 bytes, SHA-256 `3DCA6BFE4D60BB46D8B15FA3C9D7D979919116D84B63305142FE8FB9707CCBEC`), `bin/persona.apk` (19,827,166 bytes, versionCode 8, arm64 + x86_64, SHA-256 `554002F3E3C07384FF24A314F8FBAC40581B32361B8C82E041A30DC7FD94204F`); local NSIS installer build `bin/persona-amd64-installer.exe` (9,558,085 bytes, SHA-256 `35587E3C28958F4CEB40A389F9ECFB913319387472D582DACCD7F6874AB2F86E`, not tracked in git)
- [x] Automated checks (`go test` plain + `sqlite_fts5`, `go vet`, `svelte-check`, `vite build`) and docs sync

## Requested backlog (not completed in this batch — needs external accounts/native work)
- [ ] Multi-currency rates: per-record currency + manual/remote exchange rates with converted totals in Business, Analysis and reports
- [ ] Google Calendar OAuth two-way sync + CalDAV sync (needs OAuth client credentials / CalDAV endpoint configuration from the user)
- [ ] Android home-screen widgets + share-to-Persona intent

## Notes
- OAuth/CalDAV/RAG/tray/widget items need external accounts, provider credentials, or native platform host work; they should be
  implemented as separate modules/migrations with tests rather than shortcuts, so they are tracked here rather than faked.
