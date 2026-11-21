# Tradio — Build Plan

Work through the phases in order. A phase is done only when its acceptance criteria hold,
`go test -race ./...` and `npm --prefix frontend run test` pass, and coverage gates from
`TESTING.md` are met for the packages touched. Tick the boxes as you go.

Status notes in *italics* record what was verified and what still needs a person or another OS
(see also `DECISIONS.md`).

## Phase 0 — Project hygiene
- [x] Rename module, app name, window title, binary, bundle IDs to **Tradio** (`io.tradio.app` or the owner's domain; record in DECISIONS).
- [x] Remove template sample service and its frontend usage.
- [x] Create folder layout from `ARCHITECTURE.md` §2; add `LICENSE` (MIT), `.gitignore`, `docs/DECISIONS.md`.
- [x] Frontend: strict TS, Vitest + @vue/test-utils + jsdom, `typecheck` script, ESLint (vue + ts) with `@typescript-eslint/no-explicit-any` as an error.
- [x] Bundle Plus Jakarta Sans locally; add `styles/tokens.css` from `DESIGN.md`.
- [ ] CI (GitHub Actions): matrix Windows/Ubuntu/macOS → `go vet`, `staticcheck`, `go test -race -cover`, coverage gate script, frontend typecheck + tests, `wails3 build`.
  *Deferred by the owner (GitHub Actions account issue). All steps run locally on Windows.*
**Accept:** `wails3 dev` opens an empty "Tradio" window styled with the tokens; CI green on 3 OSes.
*Window verified on Windows with `wails3 build`; CI pending.*

## Phase 1 — Engine foundations (no UI)
- [x] `errors.go`, `state.go` (status + transitions), `category.go`, `filename.go`, `speed.go`, `retry.go`, `limiter.go`, `transport.go`.
- [x] `engine/testutil` server with all options from `TESTING.md` §2.
**Accept:** all unit/fuzz tests for these files pass (fuzzers run ≥ 30 s locally without findings).
*`FuzzSanitizeFileName` and `FuzzSegmentSet` each ran 30 s with no findings.*

## Phase 2 — Single download end-to-end
- [x] `probe.go`, `segment.go` (SegmentSet with split/steal), `worker.go`, `download.go`, part file handling, completion & rename, collision naming via `internal/paths`.
  *Collision naming lives in `engine/naming.go` because the engine may not import `internal/*`.*
- [x] `persist.go` interface + `internal/store` JSON implementation with atomic writes.
**Accept:** integrity, data-safety, and retry tests from `TESTING.md` §3 pass, including crash simulation; benchmark shows 8 connections ≥ 4× faster than 1 against the throttled server.
*Measured speedup: 7.8× (1 connection 5.05 s, 8 connections 0.65 s).*

## Phase 3 — Manager, queue, settings, paths
- [x] `manager.go` (command loop, queue, limits, batched events, shutdown), `internal/settings`, `internal/paths` (OS Downloads detection, `Tradio Downloads`, category folders, free space), `internal/logging`.
**Accept:** queue/limit/state-machine tests pass; default folder resolves correctly on all 3 OSes in CI.
*Tests pass on Windows; Linux/macOS folder detection is unit-tested with fixtures but not yet run on those OSes.*

## Phase 4 — Wails services and the Downloads screen
- [x] `internal/app` services + events; generate bindings.
- [x] Frontend: i18n (en default, id), `utils/format.ts`, `stores/downloads.ts`, `stores/settings.ts`, toasts.
- [x] Downloads view per `DESIGN.md` §4.1: sidebar filters, stat cards, table with SegmentBar, selection, row context menu, empty state, keyboard shortcuts (`Ctrl/Cmd+N`, `Ctrl/Cmd+V`, `Delete`, `Space` = pause/resume selected).
- [x] Add URL dialog per §4.3 with live probe, batch URLs, paste-to-download (SPEC §4.2) with Undo toast.
**Accept:** a real download can be added, paused, resumed, canceled from the UI; restarting the app restores the list and resumes; Vitest suites from `TESTING.md` §5 pass.
*Verified on Windows: download through the UI (SHA-256 match), process killed mid-download, restarted, resumed, SHA-256 match.*

## Phase 5 — Detail and Settings screens
- [x] Detail view per §4.2 with the File map (≤ 4 Hz updates), connections table, information card, cancel confirmation.
- [x] Settings view per §4.4: instant save, folder picker, reset to default folder, language switch without restart, limits applied live to running downloads.
**Accept:** changing speed limit while downloading changes measured speed within 3 s; language toggle switches every visible string.
*`TestSpeedLimitChangeAppliesToRunningDownload` covers the first; the i18n tests check identical key sets and that every key used in `src/` exists.*

## Phase 6 — Tray, clipboard, single instance, notifications, autostart
- [x] System tray menu and tooltip; close-to-tray destroys the window and recreates it on Show.
- [x] Clipboard watcher (`internal/capture`) + in-app prompt + OS notification when hidden.
- [x] Single instance with URL forwarding from CLI args; completion notifications; launch at login per OS (Wails `AutostartManager`).
**Accept:** RAM with window closed to tray < 50 MB on Windows (measure and record in DECISIONS); copying a `.zip` link shows the prompt once.
*Working set 39–42 MB with the window closed; WebView2 processes exit. URL forwarding from a second instance verified on Windows. The clipboard prompt is unit-tested; a manual check on each OS is still useful.*

## Phase 7 — Browser extension
- [x] `internal/bridge` endpoint with token, origin, CORS, rate limit, tests.
- [x] `extension/` per `EXTENSION.md`, Chromium + Firefox manifests, popup, context menu, tests.
- [x] Settings → Capture shows pairing token, Copy, Reset, connection status.
**Accept:** in Chrome and Firefox, clicking a download link of a 50 MB file sends it to Tradio; a cookie-protected download works; with Tradio closed, the browser downloads normally.
*Needs a manual run in Chrome and Firefox; the decision logic, request building, port discovery and fallback are covered by Vitest.*

## Phase 8 — Hardening and release
- [ ] Run the manual QA checklist (`TESTING.md` §6) on all OSes; fix findings with regression tests.
  *Windows: real download, crash/resume and tray RAM done. Linux and macOS not yet run.*
- [x] Error copy review in en/id; accessibility pass (keyboard only, focus rings, contrast).
  *Every control is a native button/input with a visible focus ring; menus support arrow keys and Escape; dialogs trap focus. A screen-reader pass is still recommended.*
- [ ] `wails3 package` installers per OS; app icon; version from git tag; release workflow on tag `v*` uploading artifacts.
  *Icon and version stamping (`git describe` → `main.version`) are done; installers need to be built on each OS; the release workflow waits for CI.*
**Accept:** v1.0.0 artifacts built by CI for Windows, Linux, macOS.
