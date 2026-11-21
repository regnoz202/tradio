# Tradio — Product Specification

## 1. Goal

A desktop download manager that downloads a single file over HTTP(S) **faster than a browser**
by splitting it across multiple connections, with IDM-style dynamic segmentation, reliable
pause/resume (also after the app or computer restarts), a queue, and browser/clipboard capture.

Success criteria for v1:
- On a server that supports byte ranges and limits per-connection throughput, Tradio with 8
  connections is ≥ 4× faster than a single connection (measured by the benchmark in `TESTING.md`).
- A file downloaded by Tradio is byte-identical to the source (SHA-256), including after pauses,
  network drops, and app restarts.
- Idle app with the window closed to tray: < 50 MB RAM on Windows.

Out of scope for v1: torrents, FTP, video-site grabbing (YouTube etc.), site crawling,
scheduled downloads, HTTP/3, accounts or cloud sync.

## 2. Glossary

| Term | Meaning |
|---|---|
| Download | One file being fetched from one URL into one destination path |
| Probe | The first request that discovers size, range support, filename, validators |
| Segment | A byte range `[start, end)` of the file owned by at most one worker at a time |
| Worker | A goroutine holding one HTTP connection, filling one segment |
| Part file | `<final name>.tradio-part`, the preallocated file being written |
| State file | JSON describing a download's segments and metadata, used for resume |

## 3. Download engine

### 3.1 Probe
1. Send `GET <url>` with header `Range: bytes=0-0` (not `HEAD`; many servers handle HEAD badly).
   Include user headers (cookies, referer, user agent) passed from the browser extension, if any.
2. Follow redirects (max 10). Use the **final URL** for all later requests.
3. Interpret the response:
   - `206` with `Content-Range: bytes 0-0/<total>` → ranges supported, size = total.
   - `200` → ranges **not** supported. Size = `Content-Length` if present, else unknown.
     Close the body immediately (do not download the whole file during probe).
   - `416` → retry the probe once without the `Range` header and treat as `200`.
   - Any other `4xx` → fail with a user-readable error (`errors.http_401`, `errors.http_403`, `errors.http_404`, …).
   - `5xx`, `408`, `429` → retry according to §3.7.
4. Record validators: `ETag` (strong only; ignore weak `W/` for `If-Range`), `Last-Modified`.
5. Filename resolution, first match wins:
   1. `Content-Disposition` `filename*` (RFC 5987, UTF-8, percent-decoded)
   2. `Content-Disposition` `filename`
   3. Last path segment of the final URL, percent-decoded, query string removed
   4. `download`
   Then append an extension from `Content-Type` only if the name has none and the type is known
   (`application/zip` → `.zip`, `application/pdf` → `.pdf`, `video/mp4` → `.mp4`, …).
6. Sanitize the filename (must be the same on every OS so resume works across OS reinstalls):
   - Replace `< > : " / \ | ? *` and control characters (0x00–0x1F, 0x7F) with `_`
   - Trim trailing dots and spaces; trim leading spaces
   - If the base name (case-insensitive) is a Windows reserved name (`CON`, `PRN`, `AUX`, `NUL`,
     `COM1`–`COM9`, `LPT1`–`LPT9`), prefix with `_`
   - Limit to 200 bytes of UTF-8 without cutting a multi-byte rune; keep the extension
   - Empty result → `download`

### 3.2 Destination path
- Default root: the OS Downloads folder + `/Tradio Downloads`.
  - Windows: Known Folder `FOLDERID_Downloads` (respects a relocated Downloads folder), via `golang.org/x/sys/windows`.
  - Linux: `XDG_DOWNLOAD_DIR` from `$XDG_CONFIG_HOME/user-dirs.dirs` (default `~/.config/user-dirs.dirs`),
    expanding `$HOME`; fallback `~/Downloads`.
  - macOS: `~/Downloads`.
- The user can change the root in Settings (folder picker). Store the absolute path.
- If **Sort into category folders** is on (default on), files go into
  `<root>/<Category>/` where Category ∈ `Video`, `Music`, `Documents`, `Archives`, `Programs`, `Other`
  (folder names are always English; the UI label is translated).
- Category by extension (lowercase):
  - Video: mp4 mkv webm mov avi m4v
  - Music: mp3 flac wav aac ogg m4a opus
  - Documents: pdf doc docx xls xlsx ppt pptx txt csv epub md odt ods
  - Archives: zip rar 7z tar gz tgz bz2 xz zst
  - Programs: exe msi dmg pkg deb rpm appimage apk iso
  - Other: everything else
- Create missing folders. If the folder cannot be created or is not writable, fail before downloading with `errors.destination_not_writable`.
- Collision: if `<name>` or `<name>.tradio-part` already exists (and is not this download's own part file), use `<base> (1)<ext>`, `(2)`, … Check again at completion before the final rename.
- Free space: before preallocating, check available space ≥ size + 16 MiB; otherwise fail with `errors.disk_full` (Windows: `GetDiskFreeSpaceEx`; Unix: `statfs`).

### 3.3 Part file
- Create `<final>.tradio-part` with `O_CREATE|O_EXCL` (never truncate someone else's file).
- If size is known: `Truncate(size)` to preallocate.
- Writes use `WriteAt` at the segment's current offset. No whole-segment buffering.

### 3.4 Segmentation (IDM-style dynamic)
Settings: `maxConnections` per download (1–32, default 8), `minSplitSize` = 1 MiB (constant).

- Ranges not supported or size unknown → exactly 1 segment, 1 worker, no resume across restarts
  (pause = cancel and restart from 0; the UI says "This server does not support resume").
- Ranges supported:
  1. Start with **one** segment `[0, size)` and one worker.
  2. Open workers up to `maxConnections`. Each new worker gets work by **splitting**: pick the
     segment with the largest *remaining* bytes (`end - current`); if remaining ≥ 2 × `minSplitSize`,
     split at `current + remaining/2` (rounded down to a 64 KiB boundary): the old segment's `end`
     becomes the split point, the new segment `[split, oldEnd)` goes to the new worker.
  3. When a worker finishes its segment, it immediately repeats step 2 (steal work) on the same
     keep-alive connection's client. It stops when no segment can be split.
  4. A worker whose segment `end` was moved down by a split must stop at the new `end`: it reads the
     response body only up to `end - current` bytes, then closes the body.
- Invariants (tested): segments are disjoint, their union is `[0, size)`, `start ≤ current ≤ end`,
  each segment has at most one active worker, and `current` only grows.
- All segment mutations happen under one mutex per download; workers never hold it during I/O.

### 3.5 Worker loop
For its segment:
1. Request `GET finalURL` with `Range: bytes=<current>-<end-1>`, plus `If-Range: <strong ETag>`
   (or `Last-Modified` if no strong ETag), plus user headers.
2. Expect `206` and a `Content-Range` whose start equals `current`. If the server returns `200`
   while `If-Range` was sent, the file changed → fail the download with `errors.source_changed`.
   Any other mismatch → treat as a retryable error.
3. Read into a 256 KiB buffer; for each chunk: wait for the speed limiter (§3.9), clamp the chunk
   to `end - current`, `WriteAt`, then advance `current` under the mutex.
4. A read stalled longer than `readTimeout` (default 30 s) counts as a network error.

### 3.6 Durability and state
- State file path: `<UserConfigDir>/Tradio/downloads/<downloadID>.json`
  (`os.UserConfigDir()`; ID = random 128-bit hex).
- Persist every 1 s while running, on pause, on error, on app exit:
  1. `partFile.Sync()`
  2. Atomically write state with each segment's `current`.
  Only offsets confirmed before the `Sync` call may be written into state.
- On startup, load all state files. Downloads that were `downloading` become `paused`
  (or resume automatically if Settings → **Resume unfinished downloads on start** is on, default on).
- On resume: re-probe; if size or validators differ from the stored ones → `errors.source_changed`
  with actions **Restart from zero** and **Remove**. Never continue silently.
- If the part file is missing or its size differs from the expected size → `errors.part_file_missing`
  with action **Restart from zero**.

### 3.7 Retries
- Retryable: network errors, timeouts, `408`, `429`, `500`, `502`, `503`, `504`, malformed `Content-Range`.
- Backoff per segment: `min(30s, 1s × 2^attempt)` with ±20% jitter; honour `Retry-After` (seconds or HTTP date, capped at 120 s).
- Max attempts per segment: Settings → `retryCount` (0–20, default 5). After that the worker
  releases its segment back to the pool (no owner) and exits; the download fails only when **all**
  workers are gone and segments remain.
- Non-retryable: other `4xx`, disk errors (`ENOSPC`, permission), `errors.source_changed`.

### 3.8 Completion
1. Verify every segment has `current == end` and the sum equals size.
2. `Sync`, close, resolve final collision, rename `.tradio-part` → final name (same directory, atomic).
3. Delete the state file, mark `completed`, record `completedAt`.
4. Optional notification (Settings → **Notify when a download finishes**, default on).
5. If the user ticked **Open folder when done**, reveal the file in the OS file manager.

### 3.9 Speed and limits
- Speed per download: exponential moving average of bytes per 500 ms window (α = 0.3).
  ETA = remaining / speed; show `—` when speed < 1 KiB/s or size unknown.
- Global speed limit (Settings, off by default, 0.1–1000 MB/s): one shared token bucket
  (`golang.org/x/time/rate`), burst = 256 KiB, applied per chunk in all workers.
- HTTP transport: one shared `*http.Transport`:
  - **HTTP/1.1 only**: `TLSNextProto` set to an empty non-nil map (HTTP/2 multiplexes all requests
    on one TCP connection and removes the benefit of multiple connections).
  - `MaxConnsPerHost` = `maxConnections × maxConcurrentDownloads`, `MaxIdleConnsPerHost` = same, `IdleConnTimeout` 90 s.
  - Dial timeout 10 s, TLS handshake 10 s, `ResponseHeaderTimeout` 15 s, `Proxy: http.ProxyFromEnvironment`.
  - `DisableCompression: true` (a compressed body breaks byte ranges).
- Default `User-Agent`: `Tradio/<version>` unless the browser extension supplied one.

### 3.10 Download state machine
```
queued → probing → downloading → completed
                 ↘ failed        ↗
downloading ⇄ paused
queued|probing|downloading|paused|failed → canceled (removed)
failed → queued (retry)
```
Any transition not in this graph is rejected with an error (tested).

### 3.11 Queue
- Settings → `maxConcurrentDownloads` (1–10, default 3). Others wait as `queued`, FIFO by `addedAt`.
- Pausing frees a slot; the next queued download starts.
- **Start now** on a queued item starts it even if the limit is reached (counts toward the limit afterwards).

## 4. Capturing links

### 4.1 Add URL dialog
- Opens from the toolbar button, `Ctrl/Cmd+N`, the tray menu, or the clipboard prompt.
- When opened, prefill the URL field from the clipboard if it holds a valid `http`/`https` URL.
- As soon as the URL is valid, probe it (debounced 400 ms) and show size, type, resumable yes/no,
  and the resolved filename. Probe errors are shown inline; the user can still try to start.
- Fields: URL, Save as (filename), Folder (+ Change button → native folder picker), Category,
  Connections (1–32 slider), Open folder when done (checkbox).
- Buttons: Cancel, Add to queue, Download now.
- Multiple URLs pasted (one per line) → batch mode: list them, add all with default options.

### 4.2 Paste to download
- In the main window, `Ctrl/Cmd+V` (when focus is not in a text field) with a valid URL (or
  several, one per line) **immediately starts** the download(s) with defaults (folder, category
  rules, connections) — no dialog. A toast confirms: "Downloading <filename>" with **Undo** (5 s; cancels and deletes the part file).
- Setting **Paste starts download immediately** (default on). Off → paste opens the Add URL dialog prefilled.
- Duplicate URL already active → toast "Already downloading" and focus that row.

### 4.3 Clipboard detection
- Setting **Detect download links in clipboard** (default on).
- Poll the clipboard every 1 s (Wails clipboard API). When the text changes and is a single
  `http(s)` URL whose path ends with an extension from the category table (excluding `Other`)
  or whose URL is on the "always" list, show a small non-modal prompt in the window (and an OS
  notification if the window is hidden): "Download <filename>?" [Download] [Dismiss].
- The same URL is never prompted twice in one session. Never log clipboard contents.

### 4.4 Browser extension
See `docs/EXTENSION.md`. The app side: a local HTTP endpoint on `127.0.0.1` that accepts
download requests from the paired extension and creates downloads exactly like §4.2.

## 5. System tray
- Tray icon with menu: Show Tradio, Add URL…, Pause all, Resume all, Quit.
- Tray tooltip: total speed and number of active downloads (updated every 2 s).
- Setting **Close to tray** (default on): closing the window **destroys** the window (to release the
  WebView's memory) while the engine keeps running. Opening from the tray creates the window again
  and the UI rehydrates from the services.
- Quit: pause all running downloads (persist state), stop the extension endpoint, exit.
- Single instance: launching Tradio again focuses the existing window (Wails single-instance option).
  If a URL is passed as a CLI argument, forward it to the running instance and start it like §4.2.

## 6. Settings (persisted in `<UserConfigDir>/Tradio/settings.json`)

| Key | Type | Default | UI |
|---|---|---|---|
| `language` | `en` \| `id` | `en` | Appearance |
| `downloadRoot` | path | OS Downloads + `/Tradio Downloads` | General |
| `sortIntoCategoryFolders` | bool | true | General |
| `closeToTray` | bool | true | General |
| `launchAtLogin` | bool | false | General |
| `notifyOnComplete` | bool | true | General |
| `resumeOnStart` | bool | true | General |
| `maxConnections` | int 1–32 | 8 | Connections |
| `maxConcurrentDownloads` | int 1–10 | 3 | Connections |
| `speedLimitEnabled` | bool | false | Connections |
| `speedLimitMBps` | float 0.1–1000 | 10 | Connections |
| `retryCount` | int 0–20 | 5 | Connections |
| `readTimeoutSeconds` | int 5–300 | 30 | Connections |
| `pasteStartsDownload` | bool | true | Capture |
| `clipboardDetection` | bool | true | Capture |
| `extensionEnabled` | bool | true | Capture |
| `extensionPort` | int | 0 (auto) | Capture (read-only) |
| `focusOnCapture` | bool | false | Capture ("Show window when a download is captured") |
| `rowDensity` | `comfortable` \| `compact` | `comfortable` | Appearance |
| `theme` | `dark` | `dark` | Appearance (only dark in v1; light shown disabled with "Coming soon") |

- Unknown keys are preserved when saving (forward compatibility). Invalid values are clamped to
  the allowed range and the corrected value is written back.
- Changing `language` re-renders the UI instantly without restart.
- `launchAtLogin`: Windows `HKCU\...\Run`, Linux `~/.config/autostart/tradio.desktop`, macOS LaunchAgent plist.

## 7. User-facing messages
- Default language English; Indonesian available. Keys in `frontend/src/i18n/en.json` and `id.json`
  must always have identical key sets (tested).
- Errors say what happened and what to do, without apologies. Examples:
  - `errors.source_changed`: "The file on the server changed since this download started. Restart it from zero to get the new version."
  - `errors.disk_full`: "Not enough free space in {folder}. Free up {needed} or choose another folder in Settings."
  - `errors.http_403`: "The server refused access. If the link needs a login, download it from the browser with the Tradio extension enabled."
- Numbers: format with `Intl.NumberFormat` for the active locale (en: `11.8 MB/s`, id: `11,8 MB/s`).
  Sizes use decimal units (kB, MB, GB = 1000-based), like browsers do on Windows/macOS listings.

## 8. Non-functional requirements
- Startup to interactive window < 1.5 s on a mid-range laptop.
- UI receives progress at most 10 times per second (batched event for all downloads).
- No telemetry, no network calls except the user's downloads.
- Logs: `<UserConfigDir>/Tradio/logs/tradio.log`, rotated at 5 MB × 3 files; never log cookies,
  auth headers, full query strings (log URL host + path only), or clipboard contents.
- Accessibility: every control reachable by keyboard; visible focus ring; text contrast ≥ 4.5:1.
