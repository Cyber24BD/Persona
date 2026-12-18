## What changed

<!-- Describe the change and which area(s) it touches. -->

## Why

<!-- Explain the problem, motivation, or linked issue. -->

Closes #

## How it was verified

<!-- List commands run and any manual checks. -->

- [ ] `go test -count=1 ./internal/...`
- [ ] `go test -tags sqlite_fts5 -count=1 ./internal/...`
- [ ] `go vet ./internal/... .`
- [ ] `cd frontend && npm run check && npm run build`
- [ ] Manual UI check (if applicable)

## Screenshots / recordings

<!-- Add before/after screenshots or clips for UI changes. Remove private data. -->

## Checklist

- [ ] The change is focused and follows the project architecture.
- [ ] Tests were added or updated for new backend behavior.
- [ ] Wails bindings were regenerated if Go service methods or models changed.
- [ ] Migrations are additive and safe for existing databases.
- [ ] Docs were updated when setup, behavior, or user-facing features changed.
- [ ] No secrets, tokens, personal data, or local build artifacts are included.
