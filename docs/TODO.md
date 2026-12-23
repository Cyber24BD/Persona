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
- [x] Release binaries rebuilt from current source (includes M26 AI memory/RAG, M27 desktop shell, M28 Journal settings and M29 Analysis deep insights): `bin/persona.exe` (19,850,752 bytes, SHA-256 `E03C642DF0B2A71D2BD3364D784F4CD8E8C35C0D32F7861BCE2BF59E93E9F1D0`), `bin/persona.apk` (19,706,208 bytes, versionCode 7, arm64 + x86_64, SHA-256 `1EE23F882CCF834B0CF719FEAAB0A1245FFCE1828BC87AA2E0184E56EF01F0CE`); local NSIS installer build `bin/persona-amd64-installer.exe` (9,501,900 bytes, SHA-256 `31B7988CCC89DFCC36ED70BF9DF24BF1C58A644F85942A0327FE68E7438F42F5`, not tracked in git): `bin/persona.exe` (19,706,368 bytes, SHA-256 `E96464CC735B49EB243C4B782AC27C8EA0D3139138638EB66AE1D7A38C1E000A`), `bin/persona-amd64-installer.exe` (9,451,894 bytes, SHA-256 `723A99E71FC0CBB98F40CE7734F4F77BABBD13118D426E42C2E43AA87967776A`), `bin/persona.apk` (19,612,124 bytes, versionCode 6, arm64 + x86_64, SHA-256 `063A7C41A0835A447267F074A7F43C7D5466C9D98A6A8FF90E088EC1C6BDF22C`)
- [x] Automated checks (`go test` plain + `sqlite_fts5`, `go vet`, `svelte-check`, `vite build`) and docs sync

## Requested backlog (not completed in this batch — needs external accounts/native work)
- [ ] Multi-currency rates: per-record currency + manual/remote exchange rates with converted totals in Business, Analysis and reports
- [ ] Google Calendar OAuth two-way sync + CalDAV sync (needs OAuth client credentials / CalDAV endpoint configuration from the user)
- [ ] Android home-screen widgets + share-to-Persona intent

## Notes
- OAuth/CalDAV/RAG/tray/widget items need external accounts, provider credentials, or native platform host work; they should be
  implemented as separate modules/migrations with tests rather than shortcuts, so they are tracked here rather than faked.
