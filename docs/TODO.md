# Persona — Delivery TODO

Last updated: 2026-12-23

## Done in current loop
- [x] M23 Recurring invoice series (weekly/monthly/quarterly/yearly, auto drafts, end dates)
- [x] M22 Filtered CSV exports for invoices and money entries
- [x] M24 Calendar `.ics` import (merge by UID, new local calendar) + `goal:` Quick Capture
- [x] M25 Analysis mood & goals insights: Journal avg mood/energy + trend chart, Goals progress/top goals, report stats + Markdown review lines, Updates report grid
- [x] Analysis journal mood + goals charts & report review stats
- [x] Rebuilt release binaries: Windows portable `bin/persona.exe` (19,514,368 bytes, SHA-256 `4DA3265029EB97C61BF796C9D7C0B05118F13E2CAF3589580997C34F136DCA79`) and Android fat APK `bin/persona.apk` (19,526,831 bytes, versionCode 5, arm64 + x86_64, SHA-256 `651F1BCEC32EEE3261EE2A34182726F062163E13FF1BC8A9894C3C8581F9148D`)
- [x] Automated checks (`go test` plain + `sqlite_fts5`, `go vet`, `svelte-check`, `vite build`) and docs sync

## Requested backlog (not completed in this batch — needs external accounts/native work)
- [ ] Multi-currency rates: per-record currency + manual/remote exchange rates with converted totals in Business, Analysis and reports
- [ ] Google Calendar OAuth two-way sync + CalDAV sync (needs OAuth client credentials / CalDAV endpoint configuration from the user)
- [ ] AI memory + notes RAG (needs embedding model/provider configuration; local Ollama or OpenAI-compatible embeddings)
- [ ] Desktop system tray / start-on-login / global hotkey / auto-update check
- [ ] Android home-screen widgets + share-to-Persona intent

## Notes
- OAuth/CalDAV/RAG/tray/widget items need external accounts, provider credentials, or native platform host work; they should be
  implemented as separate modules/migrations with tests rather than shortcuts, so they are tracked here rather than faked.
