# Tradio browser extension

Sends downloads from Chrome, Edge, Brave, Opera and Firefox to the Tradio desktop app.
When Tradio is not running or not paired, the browser keeps downloading as usual.

## Build

```sh
cd extension
npm install
npm run build      # dist/chromium and dist/firefox
npm test           # Vitest
npm run typecheck
```

## Install (v1: unpacked)

- **Chrome, Edge, Brave, Opera:** open `chrome://extensions`, enable *Developer mode*, click
  *Load unpacked* and choose `extension/dist/chromium`.
- **Firefox:** open `about:debugging#/runtime/this-firefox`, click *Load Temporary Add-on* and
  choose `extension/dist/firefox/manifest.json`. Firefox treats host permissions as optional:
  open the add-on's *Permissions* tab in `about:addons` and allow *Access your data for all
  websites* so the extension can read cookies and reach Tradio on `127.0.0.1`.

## Pair with Tradio

1. In Tradio open **Settings → Capture** and copy the pairing token.
2. Click the Tradio toolbar button in the browser, paste the token, click **Save**, then **Test**.
   The status should read *Connected*.

Downloads smaller than the threshold (1 MB by default) and domains on the exclude list stay in
the browser. Right-click any link and choose **Download with Tradio** to send it regardless of
size.

## How it talks to Tradio

The extension pings `http://127.0.0.1:41733` … `41742` and remembers the port that answers.
Downloads are sent to `POST /v1/downloads` with the pairing token as a bearer token, together
with the page's cookies, referrer and user agent so login-protected files work. The endpoint is
described in [`docs/EXTENSION.md`](../docs/EXTENSION.md).
