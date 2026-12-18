# Changelog

All notable changes to Persona are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and this project uses
[Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added
- Calendar event categories with preset icons and colors, custom categories, category filtering, category search, and category-grouped plan views.
- Birthday category with yearly recurrence defaults, upcoming birthdays list, and dedicated Birthdays view.
- Project categories, tags, clients, collaborators, updates, and a rich article editor with image uploads, image URLs, and video embeds.
- Rich whiteboard shapes, charts, and embeds.
- Whiteboard flow builder: Flow tool with project, process, decision, terminator, I/O, document, database and note presets; one-click `+` child branches with instant rename; YES/NO branches and color-coded connectors on decision blocks; top-to-bottom or left-to-right growth; automatic flow arrangement; and new Project flow tree and Decision flowchart templates.
- Encrypted multi-device Cloud Sync in Backup & Data with selectable Supabase or Firebase backends, one-time Sync Key generation and entry, automatic/manual sync, per-item last-writer-wins conflict resolution, tombstones, seed/natural-key identity mapping, copy-ready provider setup SQL/rules, on-demand encrypted attachment downloads with "ready to sync" placeholders, and sync metadata excluded from zip backups/restores.
- Community health files: README refresh, MIT license, contributing guide, code of conduct, security policy, changelog, and GitHub issue/PR templates.

### Changed
- Schedule sidebar now shows category filters and upcoming birthdays alongside calendar books.
- Event form supports yearly repeats and category presets.

## [0.1.0] - 2026-12-17

### Added
- Local-first Wails v3 desktop app for Windows and Linux with embedded Svelte 5 frontend.
- Today dashboard, Projects and Kanban boards, Todos, Habits, Skills, Notes and Brainstorm, Schedule, Business, Analysis and Updates, and Backup and Data modules.
- AI chat with OpenAI-compatible providers, streaming responses, tool calls, approvals, auto-approve per chat, audit log, and undo.
- Local MCP server with bearer-token auth and read-only mode, plus MCP client for `stdio` and `http` servers.
- SQLite persistence with per-module migrations, FTS5 search support, and OS keychain secret storage.
- Zip backup and restore, scheduled backups with retention, and Markdown export for notes and reports.
- ICS calendar subscriptions with sync and read-only events.
- Windows portable build, release checklist, usage guide, architecture docs, and design docs.
