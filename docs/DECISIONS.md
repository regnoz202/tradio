# Tradio — Decisions

Choices made where the other documents were silent, conflicting, or had to bend to the
pinned Wails version. Newest decisions are appended at the end of each section.

## Project and process

- **Guiding documents.** The owner confirmed (2026-11-14) that `tradio-docs/CLAUDE.md` and its
  `docs/` replace the earlier setup-phase `CLAUDE.md`. The docs now live in `docs/`, the old
  `setup.md` was removed, `internal/config` became `internal/settings`, and source files carry no
  license header comments (the MIT `LICENSE` at the root covers the repository).
- **No CI yet.** The owner's GitHub Actions account has problems, so no workflow files exist. The
  CI items in `BUILD_PLAN.md` stay unchecked; verification is local (`go vet`, `staticcheck`,
  `go test -race -cover`, Vitest, `wails3 build`).
- **Identifiers.** Bundle/product ID `io.tradio.app` (macOS plist, MSIX, Windows manifest, single
  instance ID). Firefox add-on ID `extension@tradio.io`.
- **Icon.** A simple original icon (white download arrow in a purple rounded square) generated as
  `build/appicon.png`, `.ico`, `.icns`, plus monochrome tray icons in `build/tray/`. The template's
  compiled `build/darwin/Assets.car` was removed; on macOS run `wails3 task common:generate:icons`
  to rebuild it from `build/appicon.icon`.
- **Desktop only.** The template's `build/ios` and `build/android` scaffolding was removed.
- **Bindings** are generated the way the Taskfile does it (`-ts -i`, interfaces), so the frontend
  never instantiates generated model classes.

## Dependencies (licenses checked)

- Go: `wailsapp/wails/v3` (MIT), `golang.org/x/time/rate` and `golang.org/x/sys` (BSD-3),
  `go.uber.org/goleak` (MIT, tests only — approved by the owner for goroutine-leak checks).
  Transitive through Wails: `go-toast` (Unlicense OR MIT), `go-ole` (MIT), `purego` (Apache-2.0),
  `godbus/dbus` (BSD-2), `coder/websocket` (ISC).
- Frontend dev only: `vitest`, `@vitest/coverage-v8`, `@vue/test-utils`, `jsdom`, `eslint`,
  `@eslint/js`, `typescript-eslint`, `eslint-plugin-vue`, `vue-eslint-parser`, `globals`,
  `@types/node` (all MIT/BSD/ISC).
- Plus Jakarta Sans (SIL OFL 1.1) woff2 files were copied from `@fontsource/plus-jakarta-sans`
  into `frontend/src/assets/fonts/` with `OFL.txt`; the npm package itself is not a dependency.

## Engine

- **Clock lives in `engine/clock`.** Tests in `engine` need a fake clock that other packages can
  reuse; a sub-package avoids an import cycle with `engine/testutil`.
- **Manager serialization uses one mutex**, not a command goroutine (ARCHITECTURE §4). It gives the
  same race-free queue logic with fewer moving parts. Lock order is always manager → download, and
  no lock is held during network or disk I/O.
- **State machine additions** to SPEC §3.10: `queued → paused` and `probing → paused` (Pause all
  must also hold the queue), and `paused → queued` (Resume when the concurrency limit is full, and
  Restart from zero). Every other transition is rejected (tested).
- **Resume re-probes while the status is `downloading`** (the graph has `paused → downloading`).
- **Quit persists running downloads as `downloading`**, exactly like a crash, so the next start
  resumes them when *Resume unfinished downloads on start* is on, and marks them `paused` otherwise.
- **Transport:** `MaxConnsPerHost` and `MaxIdleConnsPerHost` are fixed at 32 × 10 (the maximum
  possible product) so changing limits live never rebuilds the shared transport; the worker count
  per download enforces the real limit.
- **Retry counter resets after progress.** A fetch that wrote bytes before failing resets the
  per-segment attempt counter, so a long download with rare drops does not exhaust its retries.
- **Content-Range total ≠ stored size** on a segment request is treated as `source_changed`.
  A `206` whose total is `*` (unknown) means ranges are not usable: single connection.
- **Compression:** requests send `Accept-Encoding: identity`. If a server still sends a
  `Content-Encoding`, the bytes are saved exactly as served (like `curl` without `--compressed`);
  ranges then consistently address the encoded representation.
- **Final rename never overwrites:** `os.Link` + remove gives an atomic "no replace"; on file
  systems without hard links (FAT/exFAT) it falls back to an existence check + `os.Rename`.
- **Preallocation** uses `Truncate(size)`. Free-space checks that fail (unsupported file system)
  are logged and skipped rather than blocking the download.
- **Read-timeout watchdog** uses wall-clock time (not the injected clock) and is paused while a
  worker waits for the speed limiter, so a strict limit is never mistaken for a stall.
- **Persistence and progress intervals** default to 1 s and 100 ms and are configurable in
  `engine.Config` only so tests can run quickly.
- **Corrupt state files** load as failed downloads with `state_corrupt`; only Remove is offered.
- **History** (`history.json`, last 500) never stores request headers or segment lists, so
  cookies disappear once a download completes.

## App, capture and extension

- **Paste/extension start rules.** Pasting one link starts it immediately even above the
  concurrency limit ("Start now"); pasting several links queues them so the limit is respected.
  Extension captures start immediately. In the Add dialog, *Download now* starts immediately and
  *Add to queue* waits for a free slot.
- **Autostart** uses Wails v3's built-in `AutostartManager` (HKCU `Run` key, `~/.config/autostart`
  desktop file, LaunchAgent/SMAppService), which matches SPEC §6, instead of a hand-written
  `internal/autostart` package. Login launches pass `--background` so Tradio starts in the tray.
- **Notifications** use the Wails notifications service; macOS asks for permission on first use.
- **Native strings** (tray menu, tray tooltip, notifications, folder dialog title) are translated
  in `internal/app/strings.go` (en/id). Everything in the web UI goes through the i18n JSON files.
- **Service errors** are returned as i18n keys (`errors.<code>`), which the UI translates.
- **Wails glue is isolated in `internal/app/shell`** (window lifecycle, tray, bootstrap, reveal in
  file manager). It needs a running GUI, so it is excluded from the 75% coverage gate and is
  verified manually (see "Measurements"). `internal/app` itself (services, core, bridge runner) is
  unit-tested with a fake `Platform`.
- **Reveal in folder** uses `explorer /select,`, `open -R`, and the freedesktop `FileManager1`
  D-Bus call with an `xdg-open` fallback; Wails has no API for it.
- **Close behaviour:** the tray icon's left click shows the window (right click opens the menu).
  With *Close to tray* off, closing the window quits Tradio.
- **Clipboard detection** ignores whatever is on the clipboard at startup, skips links that are
  already downloading, and — when the window is closed — shows an OS notification and keeps the
  prompt until the window opens again.
- **Extension endpoint Origin check:** a request with an `Origin` that is not
  `chrome-extension://` or `moz-extension://` is rejected (403). A request without `Origin` is
  allowed because browsers always attach `Origin` to cross-origin requests from web pages, and some
  extension contexts omit it; `POST /v1/downloads` still requires the bearer token. A non-JSON
  `Content-Type` returns 415. The extension counts as "Connected" when it made an authorized
  request in the last two minutes.

- **Extension packaging:** one TypeScript source bundled by esbuild into `dist/chromium`
  (service worker, ES module) and `dist/firefox` (background script). When a handoff fails the
  extension restarts the download in the browser and ignores that URL for 60 s so it is not
  intercepted again. Firefox treats host permissions as optional, so the user must allow them once
  (documented in `extension/README.md`).
- **Installers:** `wails3 package` on Windows needs NSIS (`makensis`), which is not installed on the
  development machine; installers are still to be built per OS.

- **Folder picker start folder:** Wails' Windows dialog refuses to open when its start folder
  does not exist, and `Tradio Downloads` only exists after the first download. The picker now
  starts at the nearest existing parent folder.
- **Moving downloads when the download folder changes** (requested by the owner, 2026-11-14;
  not in SPEC v1). After a new folder is chosen, Tradio asks before moving. It moves only what it
  owns under the old folder — completed files and `.tradio-part` files of unfinished downloads —
  keeping the same sub-folders (`Video`, `Music`, …). Running downloads are paused, moved and
  resumed; nothing starts while the move runs. Names never overwrite (`name (1)`), moves across
  drives copy, fsync and compare sizes before deleting the original, and emptied old folders are
  removed. Files Tradio did not create stay where they are.

## Measurements

- **RAM with the window closed to tray** (Windows 10 Pro 22H2, 1280×800 window, two finished
  downloads in the list): process working set 41.7 MB, private bytes 59.6 MB; the WebView2 browser
  processes exit when the window closes. Target (< 50 MB) met. Measured 2026-11-14.
- **Extension endpoint on the running app:** web-page Origin → 403, missing token → 401, valid
  request with cookies/referrer/user agent → 201 and the file downloaded.
- **Real download through the UI** (local server limited to 1 MB/s per connection, 60 MB):
  8 connections, SHA-256 identical to the source. Killing the process mid-download and restarting
  resumed from the saved offsets.

## Ideas (not in SPEC v1)

- Sparse or `fallocate`-style preallocation on NTFS/ext4 to avoid zero-filling on first write at
  high offsets.
- Optional checksum field in the Add dialog to verify SHA-256 after completion.
- Per-host connection caps learned from `503`/`429` responses.
- Light theme (shown as "Coming soon").
