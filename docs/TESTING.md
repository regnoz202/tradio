# Tradio — Testing

The goal of the test suite is simple: **no bug may corrupt, lose, or overwrite a user's file**,
and the core promise (faster than a single connection) is measured, not assumed.

## 1. Rules
- Run with the race detector: `go test -race ./...`. A data race is a failing test.
- Tests are deterministic: no real internet, no sleeps for timing (use the fake `Clock`),
  random data from a seeded `math/rand/v2` source printed on failure.
- Integration tests run against `engine/testutil` HTTP servers on `127.0.0.1` and real temp dirs (`t.TempDir()`).
- Integrity tests compare SHA-256 of the result with the source.
- Every exported engine behaviour in `SPEC.md` §3 has at least one test. Every bug fix adds a regression test first.
- Coverage gates (CI fails below): `engine/` 90%, `internal/...` 75%, frontend `stores/` + `utils/` 80%.
- Integrity tests run 3 times in CI (`-count=3`) to catch flakiness.

## 2. Test server (`engine/testutil`)
A configurable `httptest.Server` serving a deterministic random payload. Options:
- `SupportsRanges bool`, `SendContentLength bool`, `ETag string`, `LastModified time.Time`
- `PerConnectionBytesPerSec int64` (throttle each connection; used for the speed benchmark)
- `MaxConnections int` (return 503 beyond this many concurrent requests)
- Fault injection: `DropAfterBytes` (close connection mid-body), `FailFirstN` with a status code,
  `RetryAfter`, `IgnoreRangeReturn200`, `WrongContentRangeStart`, `SendExtraBytes` (more than requested),
  `ChangeContentAfterRequest(n)` (new ETag + content), `Redirects n`, `ContentDisposition string`,
  `GzipBody` (must be rejected or handled because compression is disabled).
- Records every request (method, Range, If-Range, headers) for assertions.

## 3. Mandatory engine tests

### Probe & filename
- 206 + Content-Range → size and ranges detected; 200 → no ranges, body not fully read (assert bytes sent ≤ 64 KiB).
- 416 on probe → retried without Range.
- Redirect chain → final URL used for segment requests.
- Weak ETag is not used for If-Range; Last-Modified used instead.
- Table test for Content-Disposition: `filename*=UTF-8''na%C3%AFve%20file.txt`, quoted, unquoted,
  both present (filename* wins), invalid encoding (falls back), path traversal (`../../evil.exe` → `evil.exe`).
- Sanitization table: reserved names (`con.txt` → `_con.txt`), illegal chars, trailing dots/spaces,
  200-byte limit with multi-byte runes not cut, empty → `download`.
- `FuzzSanitizeFileName`: output is never empty, never contains forbidden characters or path separators, is valid UTF-8, ≤ 200 bytes.

### Segments
- Split picks the largest remaining segment; split point is 64 KiB aligned; no split below 2 × 1 MiB remaining.
- `FuzzSegmentSet`: random sequences of claim/advance/split/release operations keep all invariants
  (disjoint, union = [0,size), start ≤ current ≤ end, ≤ 1 owner, current monotonic).
- A worker whose `end` moved down stops exactly at the new end (assert bytes written per range from the server log).

### Integrity (end-to-end through `Manager`)
For payload sizes {1 byte, 1 MiB − 1, 7 MiB + 13, 64 MiB} × connections {1, 2, 8, 32}:
- Plain download → SHA-256 equal; no `.tradio-part` left; state file deleted.
- With `DropAfterBytes` on random connections → retried → SHA-256 equal.
- Pause at random progress, resume → SHA-256 equal.
- **Crash simulation**: cancel the manager context abruptly (no graceful pause), build a new manager
  from the same `StateStore` and directory, resume → SHA-256 equal.
- Server `SendExtraBytes` → file still identical (extra bytes never written).
- Server `WrongContentRangeStart` → treated as retryable; file identical.

### Data safety
- Existing `file.zip` in the destination → download saved as `file (1).zip`; original unchanged (hash).
- Existing `file.zip.tradio-part` not owned by this download → not truncated; new name used.
- `ChangeContentAfterRequest` + resume → status failed with `CodeSourceChanged`, part file untouched, no final file.
- `IgnoreRangeReturn200` while If-Range sent → `CodeSourceChanged`.
- Fake file returning `ENOSPC` after N bytes → status failed with `CodeDiskFull`, state saved, no panic, no final file.
- Free-space check below needed size → fails before creating any file.
- Saved offsets never exceed bytes actually synced: fake file records `Sync` calls; assert every persisted `current` ≤ the offset synced before that save.
- State and settings writes are atomic: simulate a crash between temp write and rename (inject failure) → previous valid file still loads.
- Corrupted state JSON → that download is reported as `CodeStateCorrupt`, others still load.

### Retries and errors
- 503 ×3 then 206 → succeeds; backoff durations follow `1s, 2s, 4s` ±20% (fake clock).
- 429 with `Retry-After: 7` → waits 7 s; with an HTTP date → waits until then; capped at 120 s.
- 404/403/401 → no retry, correct error code.
- Retry count exhausted on one worker → segment released and finished by another worker.
- Stalled read beyond `readTimeout` → counted as network error and retried.

### State machine, queue, limits
- Table test of every (from, action) pair → allowed transitions succeed, others return `ErrInvalidTransition`.
- `maxConcurrentDownloads = 2` with 5 added → exactly 2 running; pausing one starts the next (FIFO).
- "Start now" on a queued item starts it beyond the limit.
- Cancel with `deletePartFile=true` removes the part file and state; workers exit within 2 s (`goleak`-style check with `runtime.NumGoroutine` before/after or `go.uber.org/goleak` if allowed in DECISIONS).
- Speed limit 2 MB/s over 3 s of fake time → total bytes within ±10% of 6 MB.
- Speed meter EMA and ETA math; ETA `0`/unknown handling.
- HTTP client: assert HTTP/2 is disabled (`TLSNextProto` non-nil and empty) and `DisableCompression` is true.

### Performance benchmark (`engine/bench_test.go`)
- Server with `PerConnectionBytesPerSec = 2 MB/s`, 40 MB payload.
- 1 connection vs 8 connections: assert 8 connections is ≥ 4× faster (generous margin for CI).
- Report bytes/sec with `b.ReportMetric`. Also run `scripts/compare-curl.sh <url>` manually
  against a real server to compare with a single-connection `curl` download.

## 4. Internal packages
- `paths`: Downloads folder per OS (parse a fixture `user-dirs.dirs`, `$HOME` expansion, fallback);
  collision naming `(1)`, `(2)`; category folder mapping.
- `settings`: defaults, clamping of every field, unknown keys preserved, version migration.
- `capture`: URL detection table (with/without extension, uppercase scheme, trailing whitespace,
  multiple lines, `javascript:` and `file:` rejected, same URL not prompted twice).
- `bridge`: requests without the token → 401; wrong Origin → 403; body > 64 KiB → 413; valid request
  calls `Manager.Add` with headers; server binds only to 127.0.0.1.
- `logging`: redaction of `Cookie`, `Authorization`, query strings.
- `store`: atomic write, parent dir sync, 0600 permission on Unix.

## 5. Frontend (Vitest + @vue/test-utils, jsdom)
- `utils/format.ts`: bytes/speed/ETA/percent in `en` and `id` (e.g. `11.8 MB/s` vs `11,8 MB/s`), edge values 0, 999, 1000, 1e12, unknown.
- `utils/url.ts`: validation and multi-line parsing; rejects non-http(s).
- i18n: `en.json` and `id.json` have identical key sets; no empty strings; every `t('…')` key used in `src/` exists (scan source files).
- `stores/downloads.ts`: applying event sequences (added → progress → completed) yields the right lists and counts per filter.
- Components: `SegmentBar` widths, `StatusBadge` label per status, `AddUrlDialog` validation (disabled Download now until URL valid; probe error shown), paste handler starts download when setting on / opens dialog when off.

## 6. Manual QA checklist (before each release)
- Download a 1+ GB file from a real mirror on each OS; compare SHA-256 with the published checksum.
- Pull the network cable mid-download; reconnect; download finishes and checksum matches.
- Kill the process from the task manager mid-download; restart; resume; checksum matches.
- Close to tray → RAM check in the OS task manager (< 50 MB on Windows target).
- Change language, download folder, speed limit while downloads run.
- Browser extension: intercept a download, a login-protected download (cookies), and "Download with Tradio" from the context menu.
