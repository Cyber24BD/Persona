# Persona — Release Checklist

Use this list for each release of Persona.

## 1. Version

Set the same version in all places:

- `internal/app/app.go` — `const Version`
- `build/config.yml` — `info.version`
- `build/windows/info.json` — `fixed.file_version` and both `ProductVersion` fields
- `build/linux/nfpm/nfpm.yaml` — `version`
- `build/linux/persona.desktop` — optional `Version` field
- `build/android/app/build.gradle` — `versionName` (same semantic version) and increment `versionCode` for every release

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

Android smoke test (emulator or device, see `docs/ANDROID.md` for prerequisites):

- [ ] `wails3 task android:install:deps` reports the toolchain is present.
- [ ] `wails3 task android:run` installs and launches `com.persona.app/com.wails.app.MainActivity`.
- [ ] Phone layout: bottom navigation, More drawer, compact top bar, modals/dialogs fit and scroll; desktop layout unchanged at >= 900 px.
- [ ] Quick add task, force-stop and relaunch: task persists in `files/Persona/persona.db`.
- [ ] Backup & Data: "Use app folder" sets `files/Persona/backups`; Backup now creates a zip; Restore validates it, creates a `persona-safety-*.zip` and reloads.
- [ ] Cloud Sync provider/Sync Key saves through Android Keystore-backed secure storage, status becomes ready; auto-sync starts/stops `WailsForegroundService` and notification permission denial does not crash.
- [ ] MCP screen shows local server unavailable with no URL/token and no `11436` listener; client/call log still render.
- [ ] An external `https://` link opens the system browser, non-`http(s)` schemes stay blocked, and embedded PDF/whiteboard previews remain sandboxed.
- [ ] No crashes in `adb logcat` (`FATAL EXCEPTION`, `AndroidRuntime`) and no unredacted secrets in logs or backups.

Check that no secrets are stored in the database, logs, `settings.json` or backup zips. API keys and the MCP token belong only in the OS keychain, Android Keystore-backed storage, or `secrets.fallback`.

## 4. Windows packages

Requirements: Go 1.26+ (matching `go.mod`), MinGW-w64 gcc, Node 22+, Wails v3 CLI. For the installer, install NSIS so `makensis` is on `PATH`.

The `Desktop Packages` GitHub Actions workflow (`.github/workflows/desktop-packages.yml`) builds both Windows packages on `windows-latest` on manual dispatch or a `v*` tag, and uploads `persona.exe`, `persona-amd64-installer.exe`, and `SHA256SUMS-windows.txt` as artifacts.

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

`wails3 task windows:package` builds the portable `.exe`, generates the WebView2 bootstrapper (`wails3 generate webview2bootstrapper`), and runs `makensis` on `build/windows/nsis/project.nsi`. Verify before publishing:

```powershell
(Get-Item bin\persona-amd64-installer.exe).VersionInfo | Format-List ProductVersion,FileVersion,ProductName,CompanyName
# Silent per-user install to a temporary directory
$tdir = "$env:TEMP\persona-install-check"
Start-Process bin\persona-amd64-installer.exe -ArgumentList "/S", "/D=$tdir" -Wait
Test-Path "$tdir\persona.exe"
Start-Process "$tdir\uninstall.exe" -ArgumentList "/S" -Wait
```

## 5. Linux packages

Run these on a Linux machine (or Linux CI) with Go 1.26+, gcc, GTK 3 and WebKit2GTK 4.1 development packages, Node 22+, Wails v3 CLI (`go install -tags gtk3 github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0`), and network access (the Wails CLI downloads the AppImage tooling).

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
- `persona.deb` — Debian package (Version 0.1.0, amd64; depends on `libgtk-3-0` and `libwebkit2gtk-4.1-0`)
- `persona-x86_64.AppImage` — portable AppImage

The `Desktop Packages` CI workflow runs the same steps on `ubuntu-24.04` (manual dispatch or `v*` tag), verifies `dpkg-deb --info/--contents`, extracts the AppImage (`--appimage-extract`), starts the binary under `xvfb-run` and checks `http://127.0.0.1:11436/health` for `"status":"ok"`, then uploads `persona`, `persona.deb`, `persona-x86_64.AppImage`, and `SHA256SUMS-linux.txt`.

To verify a local build on Linux:

```bash
file bin/persona bin/persona.deb bin/persona-x86_64.AppImage
dpkg-deb --info bin/persona.deb
dpkg-deb --contents bin/persona.deb
./bin/persona-x86_64.AppImage --appimage-extract >/dev/null
test -x squashfs-root/AppRun && test -x squashfs-root/usr/bin/persona
rm -rf squashfs-root
sha256sum bin/persona bin/persona.deb bin/persona-x86_64.AppImage
```

Also install the `.deb` on a clean Linux system, start Persona, and run the AppImage directly.

The package assets live in `build/linux/nfpm/nfpm.yaml`, `build/linux/persona.desktop`, `build/linux/appimage/build.sh` and `build/linux/nfpm/scripts/`.

## 6. Android packages

Run on Windows, Linux, or macOS with Go 1.26+, Node 22+, JDK 21 (`JAVA_HOME`), Android SDK
platform 35, build-tools 35.0.0, NDK 26.3+ (`ANDROID_HOME` or `ANDROID_NDK_HOME`), and
`wails3`/Task on `PATH`. `build/android/scripts/androidtool` handles NDK/Gradle/adb across hosts.

```bash
wails3 task android:install:deps
wails3 task android:package          # release APK for arm64 -> bin/persona.apk
wails3 task android:package:fat      # release APK arm64 + x86_64 (device + emulator) -> bin/persona.apk
wails3 task android:bundle           # release AAB arm64 -> bin/persona.aab (Play Store)
wails3 task android:bundle:fat       # release AAB arm64 + x86_64
```

Optional release signing. Priority in `build/android/app/build.gradle`:
1. Environment variables (`ANDROID_KEYSTORE_FILE` absolute path, `ANDROID_KEYSTORE_PASSWORD`,
   `ANDROID_KEY_ALIAS`, `ANDROID_KEY_PASSWORD`).
2. `~/.persona/android/persona-release.properties` (`storeFile`, `storePassword`, `keyAlias`,
   `keyPassword`), auto-detected if present. The keystore is kept outside the repository; published
   builds use it so the certificate stays identical across releases.
3. Debug keystore fallback for local testing only.

Android requires the same package (`com.persona.app`), the **same signing certificate**, and a
higher `versionCode` for an APK to update an installed app and keep its data. Losing/changing the
certificate produces "App not installed as package conflicts with an existing package"; the user
must then back up, uninstall once, and reinstall. Back up the release keystore and never commit it.

```bash
ANDROID_KEYSTORE_FILE=/abs/path/persona-release.jks \
ANDROID_KEYSTORE_PASSWORD=... \
ANDROID_KEY_ALIAS=persona \
ANDROID_KEY_PASSWORD=... \
wails3 task android:package:fat
```

The release build runs the production frontend build, compiles the shared Go code with
`GOOS=android CGO_ENABLED=1 -buildmode=c-shared -tags production,android,sqlite_fts5` into
`build/android/app/src/main/jniLibs/<abi>/libwails.so`, and packages only the compiled ABIs.
Verify before publishing:

```bash
"$ANDROID_HOME/build-tools/35.0.0/aapt2" dump badging bin/persona.apk
"$ANDROID_HOME/build-tools/35.0.0/apksigner" verify --print-certs bin/persona.apk
sha256sum bin/persona.apk
```

Check package `com.persona.app`, label `Persona`, versionName matching this release, expected
`native-code` ABIs, and launcher activity `com.wails.app.MainActivity`. Existing app data
survives `adb install -r` / `wails3 task android:deploy-device` updates.

## 7. Documentation and tracker

- [ ] Update `README.md` and `docs/USAGE.md` for any new feature.
- [ ] Update `docs/PROGRESS.md` (status, checkboxes, decision log).
- [ ] Check `docs/PLAN.md` done criteria for v1.

## 8. Artifacts

Do not commit build output. `.gitignore` excludes `bin/`, `*.exe`, `*.deb`, `*.AppImage`,
`*.apk`, `*.aab`, Android Gradle outputs (`build/android/app/build/`, `build/android/build/`),
`jniLibs/`, and other artifacts. The exception is the ready-to-use distributables tracked for
direct download: `bin/persona.apk`, `bin/persona.exe`, and `bin/persona.deb`.

For a release, rename the build outputs and attach these files:
- `bin/persona.exe` → `persona-<version>-windows-amd64-portable.exe`
- `bin/persona-amd64-installer.exe` → `persona-<version>-windows-amd64-installer.exe`
- `bin/persona.deb` → `persona_<version>_amd64.deb`
- `bin/persona-x86_64.AppImage` → `persona-<version>-x86_64.AppImage`
- `bin/persona.apk` → `persona-<version>-android-arm64.apk` (or `persona-<version>-android-universal.apk` for the fat build)
- `bin/persona.aab` → `persona-<version>-android.aab` when publishing to Google Play

Add SHA-256 checksums for each file.
