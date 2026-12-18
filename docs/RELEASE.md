# Persona — Release Checklist

Use this list for each release of Persona.

## 1. Version

Set the same version in all places:

- `internal/app/app.go` — `const Version`
- `build/config.yml` — `info.version`
- `build/windows/info.json` — `fixed.file_version` and both `ProductVersion` fields
- `build/linux/nfpm/nfpm.yaml` — `version`
- `build/linux/persona.desktop` — optional `Version` field

Keep the semantic version format `MAJOR.MINOR.PATCH`.

## 2. Code checks

Run from the project root. On Windows, set `CC` to your MinGW gcc and add MinGW to `PATH` first. Add `~/go/bin` to `PATH` for `wails3`.

```bash
go test ./internal/...
go test -tags sqlite_fts5 ./internal/...
go vet ./internal/... .
cd frontend && npm run check && npm run build && cd ..
go build -o /tmp/persona-check.exe .   # or: go build -o /tmp/persona-check .
rm -f /tmp/persona-check.exe
```

All checks must pass with zero errors.

If you changed Go service methods, regenerate bindings first:

```bash
wails3 generate bindings -clean=true -ts -i
```

## 3. Manual smoke test

Run the app (`wails3 dev -config ./build/config.yml` or the built binary) and check:

- [ ] Today loads real data; quick add task, check a habit, open a note.
- [ ] Projects: create project, board column, card, drag a card, keyboard move.
- [ ] Todos: views, filters, complete task, repeat creates next occurrence, reminder fires.
- [ ] Habits and Skills: create, log, delete; attachments/preview work.
- [ ] Notes: create Markdown note, wiki link, search, import and export, brainstorm convert.
- [ ] Business: client, deal move, invoice with payment, money entry, time timer.
- [ ] Schedule: event with repeat and reminder, ICS sync, day/week/month/agenda views.
- [ ] AI: provider setup, model fetch, chat stream, tool approval, delete always asks, undo works.
- [ ] MCP: server on with token, `tools/list` and `tools/call` work; read-only mode blocks writes; client server test and tool call.
- [ ] Analysis and Updates: date ranges, charts, daily/weekly report, Markdown export, report schedule.
- [ ] Backup & Data: pick folder, Backup now, zip contents correct, restore with validation and safety backup, reload works, notes Markdown export.
- [ ] Settings: save profile, timezone, week start, currency; theme toggle; shortcuts `Ctrl+K`, `/`, `Ctrl+J`, `Esc`.
- [ ] Light and dark themes look correct. No text is cut off at 960 px width and at 1360 px width.
- [ ] `http://127.0.0.1:11436/health` returns `status: ok`.

Check that no secrets are stored in the database, logs, `settings.json` or backup zips. API keys and the MCP token belong only in the OS keychain or `secrets.fallback`.

## 4. Windows packages

Requirements: Go 1.27, MinGW-w64 gcc, Node 22+, Wails v3 CLI. For the installer, install NSIS so `makensis` is on `PATH`.

### Portable `.exe`

```bash
cd frontend && npm run build && cd ..
cd build
wails3 generate syso -arch amd64 -icon windows/icon.ico -manifest windows/wails.exe.manifest -info windows/info.json -out ../wails_windows_amd64.syso
cd ..
go build -tags "production,sqlite_fts5" -trimpath -buildvcs=false -ldflags="-w -s -H windowsgui" -o bin/persona.exe .
rm -f wails_windows_amd64.syso
```

Output: `bin/persona.exe`. Rename to `persona-<version>-windows-amd64-portable.exe` for the release.

### NSIS installer

With `makensis` installed:

```bash
wails3 task windows:package
```

Or run the steps by hand from `build/windows/nsis`:

```bash
wails3 generate webview2bootstrapper -dir build/windows/nsis
makensis -DARG_WAILS_AMD64_BINARY=<full path to bin/persona.exe> project.nsi
```

Output: `bin/persona-amd64-installer.exe`. The installer is per-user (`WAILS_INSTALL_SCOPE "user"`), so it needs no admin rights. It downloads WebView2 when it is missing.

## 5. Linux packages

Run these on a Linux machine (or Linux CI) with Go 1.27, gcc, GTK 3 and WebKit2GTK 4.1 development packages, Node 22+, Wails v3 CLI, and network access (linuxdeploy downloads the AppImage tool).

```bash
cd frontend && npm run build && cd ..
wails3 task linux:build
wails3 task linux:create:deb
wails3 task linux:create:appimage
```

Or in one step:

```bash
wails3 task linux:package
```

Outputs in `bin/`:
- `persona` — Linux binary
- `persona_<version>_amd64.deb` — Debian package (depends on `libgtk-3-0` and `libwebkit2gtk-4.1-0`)
- `persona.AppImage` — portable AppImage

Test the packages on a clean Linux system: install the `.deb`, start Persona, and run an AppImage directly.

The package assets live in `build/linux/nfpm/nfpm.yaml`, `build/linux/persona.desktop`, `build/linux/appimage/build.sh` and `build/linux/nfpm/scripts/`.

## 6. Documentation and tracker

- [ ] Update `README.md` and `docs/USAGE.md` for any new feature.
- [ ] Update `docs/PROGRESS.md` (status, checkboxes, decision log).
- [ ] Check `docs/PLAN.md` done criteria for v1.

## 7. Artifacts

Do not commit build output. `.gitignore` excludes `bin/`, `*.exe`, `*.deb`, `*.AppImage` and other artifacts.

For a release, attach these files:
- `persona-<version>-windows-amd64-portable.exe`
- `persona-<version>-windows-amd64-installer.exe`
- `persona_<version>_amd64.deb`
- `persona-<version>-x86_64.AppImage`

Add SHA-256 checksums for each file.
