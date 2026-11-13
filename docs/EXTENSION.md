# Tradio — Browser Extension

A Manifest V3 extension for Chromium browsers (Chrome, Edge, Brave, Opera) and Firefox that
hands downloads to Tradio, like IDM's browser integration. Lives in `extension/` of the same repo.
Distribution in v1: "Load unpacked" (Chromium) / temporary add-on or signed XPI (Firefox).
Store publishing is out of scope.

## 1. App side (`internal/bridge`)
- HTTP server bound to `127.0.0.1` only, started when `extensionEnabled` is on.
- Port: try 41733, then 41734 … 41742; the chosen port is saved to `settings.extensionPort` and shown in Settings.
- Pairing token: 32 random bytes, base64url, stored in `pairing.json` (0600). Shown in Settings → Capture
  with Copy and Reset. Reset invalidates the old token immediately.
- Endpoints (JSON, max body 64 KiB, `Content-Type: application/json` required):
  - `GET /v1/ping` → `{"app":"tradio","version":"x.y.z","paired":true|false}`; no token needed, never reveals the token.
  - `POST /v1/downloads` with `Authorization: Bearer <token>`:
    ```json
    {"url":"https://…","referrer":"https://…","cookies":"a=b; c=d","userAgent":"Mozilla/5.0 …",
     "fileName":"suggested.zip","fileSize":123456}
    ```
    → `201 {"id":"…"}`. The app creates the download exactly like paste-to-download (SPEC §4.2),
    using `cookies`, `referrer`, `userAgent` as request headers for probe and all segments, and
    brings the window to front only if `focusOnCapture` is on (SPEC §6).
- Security:
  - Missing/invalid token → 401. Token compared in constant time (`crypto/subtle`).
  - `Origin` must start with `chrome-extension://` or `moz-extension://` → otherwise 403 (blocks web pages).
  - CORS: answer `OPTIONS` preflight; `Access-Control-Allow-Origin` echoes only allowed extension origins.
  - Only `http`/`https` URLs accepted → otherwise 400.
  - Rate limit: 20 requests per 10 s → 429.
  - Cookies are kept in the download's state file (0600) only while the download is unfinished, and are never logged.

## 2. Extension behaviour (`extension/`)
- Permissions: `downloads`, `cookies`, `contextMenus`, `storage`; host permissions `<all_urls>`
  (for cookies) and `http://127.0.0.1/*`.
- **Intercept downloads**: on `downloads.onCreated` (Chromium) / `downloads.onCreated` (Firefox):
  1. Skip if interception is off, the URL is not http(s), the domain is in the exclude list,
     or the known size is below the threshold (default 1 MB; unknown size → intercept).
  2. Ping Tradio (cached 30 s). If unreachable or unpaired → do nothing (browser keeps downloading).
  3. Cancel and erase the browser download, gather cookies for the URL (`cookies.getAll({url})`),
     referrer, `navigator.userAgent`, suggested filename, size; POST to Tradio.
  4. If the POST fails → restart the download in the browser (`downloads.download({url})`) and show a badge "!" with the error in the popup.
- **Context menu** on links: "Download with Tradio" → same POST, no size threshold.
- **Popup**: connection status (Connected / Tradio not running / Not paired), pairing token input
  with Save + Test, toggle "Send downloads to Tradio", threshold (MB), exclude list (one domain per line).
- Port discovery: ping 41733–41742 in order, remember the working one.
- Code: TypeScript, bundled with esbuild into `extension/dist/` (`npm run build`), one shared source
  with a tiny `browserApi` wrapper (`chrome` vs `browser`), two manifests (`manifest.chromium.json`,
  `manifest.firefox.json` with `browser_specific_settings.gecko.id`).
- Tests (Vitest): `shouldIntercept` decision table, request body builder, cookie header formatting,
  port discovery with mocked `fetch`, fallback restart when POST fails.
- Identifiers in English; UI strings via `_locales/en` and `_locales/id` (default `en`).
