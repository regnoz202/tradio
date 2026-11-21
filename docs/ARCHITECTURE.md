# Tradio — Architecture

## 1. Layers

```
┌────────────────────────── frontend/ (Vue 3 + TS) ──────────────────────────┐
│ views → components → stores (composables) → services/bindings + events    │
└────────────────────────────────────┬───────────────────────────────────────┘
                     Wails v3 bindings (method calls) + events (push)
┌────────────────────────────────────┴───────────────────────────────────────┐
│ internal/app      Wails services: DownloadService, SettingsService,          │
│                   SystemService. Translate between engine and UI DTOs.       │
├──────────────────────────────────────────────────────────────────────────────┤
│ internal/settings  internal/store  internal/paths  internal/capture          │
│ internal/bridge (extension endpoint)  internal/tray  internal/autostart      │
├──────────────────────────────────────────────────────────────────────────────┤
│ engine/   pure Go: probe, segmentation, workers, manager, limiter, retry     │
└──────────────────────────────────────────────────────────────────────────────┘
```

Dependency direction is strictly downward. `engine/` imports only the standard library and
`golang.org/x/time/rate`. Nothing below `internal/app` imports Wails.

## 2. Repository layout

```
.
├── CLAUDE.md
├── LICENSE
├── main.go                     wires everything, creates Wails app, window, tray
├── engine/
│   ├── download.go             Download aggregate: state machine, segments, run loop
│   ├── state.go                Status type + allowed transitions
│   ├── segment.go              Segment, SegmentSet (split, steal, invariants)
│   ├── worker.go               one connection filling one segment
│   ├── probe.go                range/size/validator/filename discovery
│   ├── filename.go             Content-Disposition parsing + sanitization
│   ├── category.go             extension → Category
│   ├── manager.go              queue, concurrency limit, lifecycle, event fan-out
│   ├── limiter.go              shared token bucket wrapper
│   ├── speed.go                EMA speed meter + ETA
│   ├── retry.go                backoff policy, Retry-After parsing, error classification
│   ├── transport.go            shared HTTP/1.1 client factory
│   ├── errors.go               typed errors with stable codes (e.g. CodeSourceChanged)
│   ├── persist.go              StateStore interface + snapshot types
│   └── testutil/               test HTTP server with ranges, faults, throttling
├── internal/
│   ├── app/                    Wails services (the only Wails-aware package besides main)
│   ├── settings/               Settings struct, defaults, validation/clamping, load/save
│   ├── store/                  JSON StateStore (atomic file writes) implementation
│   ├── paths/                  OS Downloads folder, config dir, collision-free names, free space
│   ├── capture/                clipboard watcher + URL detection rules
│   ├── bridge/                 localhost HTTP endpoint for the browser extension, pairing token
│   ├── autostart/              launch-at-login per OS
│   └── logging/                rotating file logger with redaction
├── extension/                  browser extension (MV3) — see EXTENSION.md
├── frontend/
│   └── src/
│       ├── main.ts
│       ├── App.vue
│       ├── router.ts           tiny hash router: list, detail/:id, settings (no vue-router needed)
│       ├── styles/tokens.css   design tokens from DESIGN.md as CSS variables
│       ├── i18n/               en.json, id.json, useI18n.ts
│       ├── stores/             downloads.ts, settings.ts, toasts.ts
│       ├── services/           thin typed wrappers over generated bindings + event subscriptions
│       ├── utils/              format.ts (bytes, speed, eta), url.ts (validation, multi-line parse)
│       ├── components/         AppSidebar, StatCard, DownloadTable, DownloadRow, SegmentBar,
│       │                       FileMap, ConnectionTable, StatusBadge, IconTile, Toast, ClipboardPrompt
│       └── views/              DownloadsView, DetailView, SettingsView, AddUrlDialog
└── docs/
```

## 3. Engine API (what `internal/app` uses)

```go
type Manager interface {
    Add(ctx context.Context, req AddRequest) (DownloadID, error)
    Start(id DownloadID) error
    Pause(id DownloadID) error
    Resume(id DownloadID) error
    Cancel(id DownloadID, deletePartFile bool) error
    Retry(id DownloadID) error
    RestartFromZero(id DownloadID) error
    PauseAll() error
    ResumeAll() error
    List() []Snapshot
    Get(id DownloadID) (Snapshot, bool)
    Probe(ctx context.Context, url string, headers http.Header) (ProbeResult, error)
    UpdateLimits(l Limits)
    Subscribe() (<-chan Event, func())
    Shutdown(ctx context.Context) error
}

type AddRequest struct {
    URL             string
    Headers         http.Header
    Directory       string
    FileName        string
    MaxConnections  int
    StartImmediately bool
    OpenFolderWhenDone bool
}

type Limits struct {
    MaxConnections         int
    MaxConcurrentDownloads int
    SpeedLimitBytesPerSec  int64
    RetryCount             int
    ReadTimeout            time.Duration
}
```

`Snapshot` is an immutable copy (ID, URL host+path, file name, directory, category, status,
size, downloaded, speed, ETA, segment list with `start/current/end/active/speed`, error code,
timestamps, resumable flag). The UI never receives pointers to live engine structs.

`Event` kinds: `Added`, `StatusChanged`, `Progress` (batched snapshot list, ≤ 10 Hz),
`Completed`, `Failed`, `Removed`.

### Injected dependencies (for tests)
```go
type Clock interface { Now() time.Time; NewTimer(d time.Duration) Timer }
type StateStore interface { Save(SavedDownload) error; Delete(DownloadID) error; LoadAll() ([]SavedDownload, error) }
type FileOpener interface { CreateExclusive(path string) (WriteAtSyncCloser, error); OpenExisting(path string) (WriteAtSyncCloser, error) }
```
`Manager` is built with `engine.NewManager(engine.Config{Client, Clock, Store, Files, Limits, Logger})`.
Tests use fakes for `Clock`, `Store`, and `FileOpener` (e.g. a file that returns `ENOSPC` after N bytes).

## 4. Concurrency model
- One goroutine per running download (`run loop`) + one goroutine per worker.
- Each download owns a `sync.Mutex` protecting its `SegmentSet`, status, and counters.
  Workers lock only to claim/split a segment and to advance `current`; never during network or disk I/O.
- Cancellation: every download has its own `context.Context`; pause/cancel/shutdown cancel it.
  Workers must return within 2 s of cancellation (tested).
- The manager owns the queue and the concurrency limit; it serializes commands through a single
  goroutine reading a command channel, so queue logic has no data races.
- Progress events: a ticker (100 ms) in the manager collects snapshots of running downloads and
  emits one batched `Progress` event. Workers never emit events directly.
- Persistence ticker: 1 s per running download (`Sync` then `Store.Save`).

## 5. Persistence formats
`<UserConfigDir>/Tradio/`
```
settings.json
downloads/<id>.json          active / paused / failed downloads
history.json                 completed downloads (last 500), for the Completed list
pairing.json                 extension token (file mode 0600)
logs/tradio.log
```
`downloads/<id>.json`:
```json
{
  "version": 1,
  "id": "9f2c…",
  "url": "https://…",
  "finalUrl": "https://…",
  "headers": {"Cookie": ["…"], "Referer": ["…"]},
  "directory": "C:/Users/…/Downloads/Tradio Downloads/Programs",
  "fileName": "ubuntu-24.04.3-desktop-amd64.iso",
  "size": 6100000000,
  "acceptRanges": true,
  "etag": "\"abc\"",
  "lastModified": "Wed, 01 Oct 2026 10:00:00 GMT",
  "status": "paused",
  "maxConnections": 8,
  "segments": [{"start": 0, "current": 800000000, "end": 800000000}],
  "addedAt": "2026-11-14T07:31:00Z",
  "errorCode": ""
}
```
- Files containing headers (cookies) are written with mode 0600 on Unix.
- Every JSON file has a `version`; loaders migrate older versions and reject newer ones with a clear log line.
- Atomic write helper (`internal/store/atomic.go`): write `<file>.tmp` → `Sync` → close → `Rename` → sync the parent directory on Unix.

## 6. Wails services (internal/app)

| Service | Methods (exposed to TS) |
|---|---|
| `DownloadService` | `List() []DownloadDTO`, `Get(id) DownloadDTO`, `Probe(url) ProbeDTO`, `Add(AddDTO) string`, `AddMany(urls []string) []string`, `Pause(id)`, `Resume(id)`, `Cancel(id, deleteFile bool)`, `Retry(id)`, `RestartFromZero(id)`, `PauseAll()`, `ResumeAll()`, `OpenFile(id)`, `RevealInFolder(id)` |
| `SettingsService` | `Get() SettingsDTO`, `Save(SettingsDTO) SettingsDTO`, `ChooseFolder() string`, `DefaultDownloadRoot() string`, `PairingToken() string`, `ResetPairing() string` |
| `SystemService` | `ClipboardText() string`, `AppVersion() string`, `Quit()` |

Events emitted to the frontend (names are constants shared in `internal/app/events.go` and `frontend/src/services/events.ts`):
`downloads:progress`, `downloads:added`, `downloads:status`, `downloads:completed`,
`downloads:failed`, `downloads:removed`, `capture:clipboard-url`, `settings:changed`.

Check the exact Wails v3 API (service registration, `Event.Emit`, clipboard, system tray,
window create/close, single instance, notifications) against the docs of the version pinned in
`go.mod` before using it; record any deviation from this document in `docs/DECISIONS.md`.

## 7. Frontend structure rules
- `stores/downloads.ts` keeps a `Map<string, DownloadDTO>` updated from events; views read
  computed lists (filtered by status/category, sorted). No polling.
- `utils/format.ts` contains pure functions (`formatBytes`, `formatSpeed`, `formatEta`,
  `formatPercent`) taking the locale as a parameter — fully unit tested.
- Components are presentational where possible (props in, emits out); views own store access.
- One CSS file of tokens (`styles/tokens.css`); components use scoped styles referencing variables.
