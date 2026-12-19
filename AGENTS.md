# Agent Guide — Persona

This file is the quick orientation for AI coding agents working in this repository.
Read `docs/ARCHITECTURE.md`, `docs/ANDROID.md`, and the relevant platform guide before changing code.

## Golden rule: one implementation per feature

Windows, Linux, and Android are three shells around **one shared implementation**:

- Shared backend: `internal/**` (modules, SQLite store, AI, MCP, backup, Cloud Sync, server).
- Shared UI: `frontend/src/**` (Svelte 5 screens, stores, components, Cloud Sync/Backup panels).
- Shared Wails service adapters: root `appservice_*.go`, `main.go`, `events.go`.
- Android entrypoint: root `main_android.go` (`//go:build android`, registers `main` with Wails
  without any generated overlay).
- Platform folders contain only platform plumbing/build assets:
  - `build/windows/` — Windows build, icon, NSIS installer assets.
  - `build/linux/` — Linux build, desktop entry, nfpm/AppImage assets.
  - `build/android/` — Android Gradle host project, Java Wails host, manifest, icons, Android build task/webview plumbing.
- Platform-specific Go files are allowed only for genuine OS differences and must use build tags:
  - `*_android.go` for Android-only code (`//go:build android`).
  - Desktop/Linux/Windows files that must not compile on Android use `//go:build linux && !android` when needed.

When you add or fix a feature, change the shared code/UI first. If an OS-specific branch is
required (paths, secure storage, dialogs, background lifecycle, notifications), implement it for
every platform in the matching platform file and add it to the parity checklist in
`docs/ANDROID.md`.

## Do not duplicate or bypass core logic

- Do not create Android-only copies of modules, sync logic, backup logic, or screens.
- Do not modify Cloud Sync providers/encryption/conflict logic for Android; reuse
  `internal/backupsync/**` and `SyncService` exactly as desktop does.
- Do not store secrets, sync keys, or provider credentials in SQLite or plain settings. Use
  `internal/secrets`, which maps to the OS keychain on desktop and Android Keystore-backed
  encrypted storage on Android (with the documented fallback).
- Keep Wails out of module packages. Wails adapters live in root `appservice_*.go`, `main.go`,
  and allowed platform files at the app/secret/path edge.

## Platform behavior map

| Concern | Windows / Linux desktop | Android |
|---|---|---|
| Data dir | `%APPDATA%\Persona` / XDG data dir | App sandbox `getFilesDir()/Persona` via Wails `application.Mobile.StoragePath()` |
| Secure storage | `go-keyring` + `secrets.fallback` | `application.Mobile.Secure*` (EncryptedSharedPreferences/Keystore) + fallback |
| UI shell | Permanent sidebar | Mobile drawer/bottom navigation, responsive screen padding |
| File open/restore | Native dialog | Wails SAF picker (returns cache copy path) |
| Folder picker | Native folder dialog | Backup folder defaults to sandbox `backups/` folder (SAF has no paths) |
| Backup/restore temp files | `<dataDir>/persona-backup-*` / `persona-restore-*` | Same shared code; never use `os.TempDir()` (`/data/local/tmp` is unwritable on Android) |
| Auto-sync | Scheduler while app runs | Same scheduler; Android foreground service keeps the process alive while auto-sync is active |
| Build | `wails3 task windows:*` / `linux:*` | `wails3 task android:*` / `build/android` Gradle project |

## Build and check commands

From the repository root unless noted:

```bash
# Backend + frontend checks
go test ./internal/...
go test -tags sqlite_fts5 ./internal/...
cd frontend && npm run check && npm run build && cd ..

# Bindings after Go service/signature changes
wails3 generate bindings -clean=true -ts -i

# Desktop builds
wails3 task windows:build       # Windows binary in bin/persona.exe
wails3 task windows:package     # NSIS installer
wails3 task linux:build         # Linux binary (on Linux)
wails3 task linux:package       # .deb + AppImage (on Linux)

# Android builds (requires JDK 21, Android SDK 35, NDK 26.3+, Go, npm)
wails3 task android:install:deps   # verify Android toolchain
wails3 task android:build          # frontend + libwails.so (no APK)
wails3 task android:package        # release APK arm64 -> bin/persona.apk
wails3 task android:package:fat     # arm64 + x86_64 release APK
wails3 task android:bundle          # release AAB
wails3 task android:run             # debug build in emulator
wails3 task android:deploy-device   # release build on connected device
```

The Android tasks are cross-platform (Windows/Linux/macOS) and compile the shared Go code
with the NDK via `build/android/scripts/androidtool`. See `docs/ANDROID.md` for prerequisites
and environment variables.

## Before finishing a change

1. Run Go tests for both plain and `sqlite_fts5` tags.
2. Run `npm run check` and `npm run build` in `frontend/`.
3. If Go service methods or models changed, regenerate bindings (`wails3 generate bindings -clean=true -ts -i`).
4. If build config/version changed, update all version locations in `docs/RELEASE.md`.
5. Keep `docs/ANDROID.md` parity matrix and `docs/PROGRESS.md` in sync.
6. Never commit build artifacts (`bin/`, APKs, `.so`, keystores, secrets), except the published
   release distributables intentionally tracked in `bin/` (`persona.apk`, `persona.exe`, `persona.deb`).
