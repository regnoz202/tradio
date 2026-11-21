# Tradio

A free, open source desktop download manager — an alternative to paid tools like IDM.
Tradio splits each download across multiple HTTP connections with IDM-style dynamic
segmentation, so files arrive faster than in a browser, and it never loses or corrupts your data:
every byte is flushed to disk before it counts, pauses survive restarts and crashes, and a file
that changed on the server is never stitched together.

Built with Go + [Wails v3](https://v3.wails.io) + Vue 3. Runs on Windows 10/11, Linux
(Ubuntu/Debian, Fedora, Arch) and macOS (Intel and Apple Silicon).

## Features

- Up to 32 connections per download with dynamic splitting: connections that finish early take
  over half of the largest remaining part.
- Pause and resume, also after quitting, restarting the computer, or a crash.
- Queue with a limit on simultaneous downloads, global speed limit, automatic retries.
- Paste a link anywhere in the window to start it; clipboard detection for download links.
- Browser extension for Chrome, Edge, Brave and Firefox (see [`extension/`](extension/)).
- Files sorted into category folders, never overwriting an existing file.
- System tray: closing the window frees the web view's memory while downloads keep running.
- English and Indonesian.

## Install from source

Prerequisites on every platform:

- Go 1.26+ and Node.js LTS with npm
- Wails v3 CLI (pinned): `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`
- Task: `go install github.com/go-task/task/v3/cmd/task@latest`
- Check your setup with `wails3 doctor`

Per platform:

| OS | Install |
|---|---|
| Windows | WebView2 Runtime (preinstalled on Windows 10/11). For `go test -race` you also need a 64-bit gcc (e.g. MinGW-w64/WinLibs) on `PATH`. |
| Debian/Ubuntu | `sudo apt install build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev` |
| Fedora | `sudo dnf install gcc pkgconf-pkg-config gtk3-devel webkit2gtk4.1-devel` |
| Arch | `sudo pacman -S base-devel gtk3 webkit2gtk-4.1` |
| macOS | Xcode Command Line Tools: `xcode-select --install` |

## Develop

```sh
wails3 dev                                  # run the app with hot reload
wails3 build                                # release build -> bin/
wails3 package                              # installer/bundle for the current OS
wails3 generate bindings                    # after changing service methods
go run ./cmd/tradio-cli -c 8 -o ./out <url> # exercise the engine without the GUI

go test -race -cover ./...                  # Go tests (engine, internal packages, CLI)
go test -run TestIntegrity -count=3 ./engine/...
go vet ./... && staticcheck ./...
npm --prefix frontend run test              # Vitest
npm --prefix frontend run typecheck
npm --prefix frontend run lint
```

Set `VERSION` to stamp a release build, e.g. `wails3 build VERSION=1.0.0`.

## Project layout

```
engine/              download engine — pure Go, no Wails or UI imports
engine/testutil/     configurable test HTTP server (ranges, faults, throttling)
internal/app/        services exposed to the frontend (engine <-> UI bridge)
internal/app/shell/  Wails glue: window, tray, notifications, bootstrap
internal/settings/   settings model, defaults, clamping, atomic persistence
internal/store/      atomic JSON state and history files
internal/paths/      OS Downloads folder, config dir, free space
internal/capture/    clipboard link detection
internal/bridge/     localhost endpoint for the browser extension
internal/logging/    rotating log file with redaction
cmd/tradio-cli/      command-line downloader for testing the engine
frontend/            Vue 3 + TypeScript UI
extension/           browser extension (Manifest V3)
docs/                specification, architecture, design, testing, decisions
```

Where your data lives: settings, download state and logs are in the user config folder
(`%AppData%\Tradio`, `~/.config/Tradio`, `~/Library/Application Support/Tradio`). Downloads go
to `Downloads/Tradio Downloads` unless you choose another folder in Settings.

## License

Tradio is released under the [MIT License](LICENSE). The bundled Plus Jakarta Sans font is
licensed under the SIL Open Font License 1.1 (`frontend/src/assets/fonts/OFL.txt`).
