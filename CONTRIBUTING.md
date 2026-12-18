# Contributing to Persona

Thanks for taking the time to contribute! Persona is a local-first app for Windows, Linux, and Android built from one shared Go + Wails v3 + SQLite + Svelte 5 codebase. Bug reports, documentation fixes, UI improvements, tests, and new module ideas are all welcome.

Please be respectful and follow our [Code of Conduct](CODE_OF_CONDUCT.md).

## Ways to contribute

- **Report bugs** with the [bug report template](https://github.com/Cyber24BD/Persona/issues/new?template=bug_report.yml).
- **Suggest features** with the [feature request template](https://github.com/Cyber24BD/Persona/issues/new?template=feature_request.yml).
- **Improve docs** — README, usage guides, architecture notes, and examples.
- **Fix issues** or implement features from the issue tracker.
- **Test builds** on Windows, Linux, and Android, especially packaging flows and responsive mobile UI.

For security vulnerabilities, **do not open a public issue**. Follow [SECURITY.md](SECURITY.md).

## Development setup

### 1. Install prerequisites

| Tool | Notes |
|---|---|
| **Go 1.26+** | With CGO enabled |
| **Wails v3 CLI** | `go install github.com/wailsapp/wails/v3/cmd/wails3@latest` |
| **Node.js 22+** | For the Svelte 5 + Vite 8 frontend |
| **Windows** | MinGW-w64 gcc (for example `C:\mingw64\bin`) on `PATH` |
| **Linux** | GTK 3 and WebKit2GTK 4.1 development packages |
| **Android** | JDK 21, Android SDK platform 35 + build-tools 35.0.0 + platform-tools, NDK 26.3+ |

### 2. Clone and install frontend dependencies

```bash
git clone https://github.com/Cyber24BD/Persona.git
cd Persona/frontend
npm install
cd ..
```

### 3. Run the app

```bash
wails3 dev -config ./build/config.yml
```

Default frontend development port is `9246`.

### 4. Generate Wails bindings

If you change Go service methods, request/response models, or exported types used by the frontend, regenerate bindings:

```bash
wails3 generate bindings -clean=true -ts -i
```

Generated files live in `frontend/bindings/` and are ignored by git. Do not edit them manually.

## Project conventions

### Backend (Go)

- Keep each feature in `internal/modules/<name>/` with its own migrations, types, service, and tool registration.
- A module owns its tables. Other modules call its service methods instead of querying its tables directly.
- Keep Wails adapters at the app edge (`appservice_*.go`). Module packages use plain Go.
- One implementation per feature: Windows, Linux, and Android share `internal/**`, `appservice_*.go`, and `frontend/src/**`. Put only genuine OS differences in tagged platform files (`*_android.go`, `platform_*.go`) and build/host assets in `build/<platform>/`. Read `AGENTS.md`, `docs/ARCHITECTURE.md`, and `docs/ANDROID.md` before platform changes.
- Validate input in service methods so the UI, AI chat, and MCP server get identical behavior.
- Use migrations for schema changes; never edit an already-released migration in place.
- Return clear validation errors and cover new behavior with tests in the module package.
- Keep secrets out of the database, logs, settings files, and backups.

### Frontend (Svelte + TypeScript)

- Use Svelte 5 runes (`$state`, `$derived`, `$effect`) and existing helpers/stores.
- Keep styling consistent with the design tokens in `frontend/src/app.css`; support both light and dark themes.
- Reuse shared components from `frontend/src/lib/components/` before creating new ones.
- Keep screens responsive and include useful loading, empty, and error states.
- Preserve keyboard accessibility and clear focus states for interactive controls.

### Tooling and docs

- Register new AI/MCP operations through the existing tool registry; do not create a separate path for them.
- Update the relevant docs in `docs/` (and `README.md` when user-facing behavior changes).
- Keep changes focused. Avoid unrelated formatting or refactors in the same pull request.

## Testing before you open a PR

Run the same checks locally:

```bash
# Go tests
go test -count=1 ./internal/...
go test -tags sqlite_fts5 -count=1 ./internal/...

# Vet
go vet ./internal/... .

# Frontend checks and production build
cd frontend
npm run check
npm run build
```

If `task` is installed, `task test` runs the Go suites and frontend checks together.

For UI or module changes, also verify the affected screen manually in the app or browser preview, including light/dark themes when possible. For Android-affecting changes, run `wails3 task android:install:deps`, `wails3 task android:package` (or `android:run` in an emulator), and update the parity matrix in `docs/ANDROID.md`.

## Pull request checklist

- [ ] The change is focused and matches the existing architecture.
- [ ] New backend behavior has tests and passes both Go test suites.
- [ ] `npm run check` and `npm run build` pass for frontend changes.
- [ ] Wails bindings were regenerated if Go signatures/models changed.
- [ ] Migrations are additive and safe for existing databases.
- [ ] No secrets, tokens, personal data, or local build artifacts are committed.
- [ ] Docs are updated when behavior or setup changes.
- [ ] The PR description explains **what changed**, **why**, and **how it was verified**.

## Commit messages

Write clear, imperative commit messages, for example:

```text
Add calendar categories and yearly birthday views
Fix overdue filter in Today task list
Document Linux packaging build steps
```

Small, coherent commits are easier to review and revert than one large commit.

## Reporting bugs

A good bug report includes:

- What you expected and what happened instead
- Steps to reproduce
- Operating system, app version/commit, and whether you used a portable build or dev mode
- Relevant screenshots, logs, or error messages with secrets removed

## Feature requests

Describe the problem you are trying to solve, not only the UI you imagine. Mention which module or workflow is affected and whether you are willing to help implement it.

## License

By contributing, you agree that your contributions will be licensed under the [MIT License](LICENSE.md).
