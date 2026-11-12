# Tradio

Lightweight, open source desktop download manager with multi-connection HTTP Range
downloads. Built with Go + [Wails v3](https://v3.wails.io) + Vue 3.

Targets Windows 10/11, Linux (Ubuntu/Debian, Fedora, Arch) and macOS (Intel + Apple Silicon).

> Status: project setup phase — no download features yet.

## Prerequisites

All platforms:

- Go 1.26+ (stable)
- Node.js LTS + npm
- Wails v3 CLI (pinned version):
  ```sh
  go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
  ```
- Task:
  ```sh
  go install github.com/go-task/task/v3/cmd/task@latest
  ```
- Verify with `wails3 doctor`.

Per platform:

| OS | Install |
|---|---|
| Windows | WebView2 Runtime (preinstalled on Win10/11). Tip: exclude the project folder and `%LocalAppData%\go-build` from Windows Defender for faster builds. |
| Debian/Ubuntu | `sudo apt install build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev` |
| Fedora | `sudo dnf install gcc pkgconf-pkg-config gtk3-devel webkit2gtk4.1-devel` |
| Arch | `sudo pacman -S base-devel gtk3 webkit2gtk-4.1` |
| macOS | Xcode Command Line Tools: `xcode-select --install` |

## Development

```sh
wails3 dev                     # dev mode with frontend hot reload
wails3 build                   # release build -> bin/
wails3 package                 # installer/bundle for the current OS
wails3 generate bindings       # regenerate TS bindings after changing service methods
go run ./cmd/tradio-cli <url>  # exercise the engine without the GUI
go test ./...
go vet ./...
```

## Project layout

```
engine/          core download engine — pure Go, no Wails/UI imports
internal/app/    services exposed to the frontend (engine <-> UI bridge)
internal/config/ user settings (JSON in the user config dir)
cmd/tradio-cli/  CLI for testing the engine without the GUI
frontend/        Vue 3 + TypeScript + Vite
build/           per-OS build config and icons (Wails v3)
```

## License

Tradio is released under the [MIT License](LICENSE).
