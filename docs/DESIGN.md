# Tradio — Design

Live canvas (4 screens, interactive): https://claude.ai/artifact/6JMKW7LFk8SaQGMRugSTFw
The canvas uses the working name "GDM" and Indonesian sample text. Build with the name
**Tradio** and English as the default language. This document is the source of truth for
values; the canvas shows composition.

## 1. Look and feel
Dark, calm, rounded. Near-black neutral background, slightly raised cards with thin borders,
one purple accent used for the primary action, the active navigation item, icon tiles, and
"downloading" progress. A soft purple glow sits in the bottom-right corner of the window.
Numbers use tabular figures so values do not jitter while updating.

## 2. Tokens (`frontend/src/styles/tokens.css`)

```css
:root {
  --font-sans: "Plus Jakarta Sans", "Segoe UI", system-ui, sans-serif;

  --bg-app: #111214;
  --bg-deep: #0F1012;
  --bg-card: #18191D;
  --bg-card-header: #1C1D21;
  --bg-input: #16171A;
  --bg-chip: #202126;
  --border-card: #26272C;
  --border-control: #2A2B30;
  --border-row: #23242A;
  --track: #2A2B31;

  --text-primary: #F2F2F4;
  --text-strong: #E4E4E8;
  --text-secondary: #C9CAD0;
  --text-muted: #A1A2AA;
  --text-faint: #8A8B93;

  --accent: #7C4DFF;
  --accent-text: #A47BFF;
  --accent-text-strong: #B794FF;
  --accent-hover: #C2A6FF;
  --accent-soft: rgba(124, 77, 255, 0.10);
  --accent-row: rgba(124, 77, 255, 0.07);
  --accent-tile: linear-gradient(135deg, #A97CFF, #7C4DFF);
  --glow: radial-gradient(700px 460px at 100% 100%, rgba(124, 77, 255, 0.16), transparent 70%);

  --status-downloading: #8B5CF6;  --status-downloading-text: #B794FF;
  --status-paused: #E08E3C;       --status-paused-text: #F4B26B;
  --status-queued: #5B5D66;       --status-queued-text: #C9CAD0;
  --status-completed: #3BAA6A;    --status-completed-text: #5FD38D;
  --status-failed: #E0565F;       --status-failed-text: #F7838A;
  --map-writing: #E9DDFF;

  --cat-video: #6D7CFF; --cat-music: #E0566F; --cat-documents: #4AA3F0;
  --cat-archives: #E08E3C; --cat-programs: #8B5CF6; --cat-other: #A1A2AA;

  --radius-card: 12px;
  --radius-control: 10px;
  --radius-tile: 8px;
  --radius-bar: 4px;

  --space-1: 4px; --space-2: 8px; --space-3: 12px; --space-4: 16px;
  --space-5: 20px; --space-6: 24px;

  --focus-ring: 0 0 0 2px var(--bg-app), 0 0 0 4px var(--accent-text);
}
```

Font: Plus Jakarta Sans 400/500/600/700, bundled locally in `frontend/src/assets/fonts/`
(SIL OFL, no runtime network). `font-variant-numeric: tabular-nums` on `body`.

Type scale: page title 19/700, section title 16–17/700, body 14/400, secondary 13/400,
stat value 28/600 (unit 14/400 in `--text-secondary`), table header 14/400 `--text-secondary`.

Contrast (computed): `--text-muted` on `--bg-card` ≈ 7:1, `--text-faint` ≈ 5.2:1,
`--accent-text` on `--bg-card` ≈ 5.7:1, white on `--accent` ≈ 4.8:1. Keep every text pair ≥ 4.5:1.

Icons: 1.6–2 px stroke line icons, round caps/joins, 15–17 px. Use inline SVG components
(`frontend/src/components/icons/`), no icon font. Never emoji.

## 3. Shared components

| Component | Spec |
|---|---|
| Card | `--bg-card`, 1px `--border-card`, radius 12, padding 18–20 |
| IconTile | 30×30, radius 8, `--accent-tile` background, white 16 px icon. Inactive variant: transparent, 1px `--border-control`, icon `--text-secondary` |
| Primary button | height 42, padding 0 18, radius 10, `--accent` bg, white 600 text, optional 16 px icon left |
| Secondary button | height 42, radius 10, `--bg-input` bg, 1px `--border-control`, `--text-strong` |
| Danger button | transparent, 1px `#4A2A30`, text `--status-failed-text` |
| Round icon button | 42×42 circle, `--bg-input`, 1px `--border-control`, needs `aria-label` |
| Input / select | height 40–42, radius 10, `--bg-input` (inside cards: `--bg-app`), 1px `--border-control`, focus ring |
| Search | input with 17 px magnifier icon left, placeholder "Search file name" |
| StatusBadge | 8 px dot in status color + 600 label in status text color (no pill) |
| SegmentBar | row of N segments, gap 3, height 8, radius 4, track `--track`, fill = status color, width % = segment progress |
| FileTypeBadge | 40×40, radius 10, `--bg-chip`, 1px `--border-control`, extension 11/700 in category color |
| Stat card | Card + IconTile + label (`--text-muted`) + value/unit + sub line (muted, or green for positive) |
| Toast | bottom-right stack, Card style, 14 px, max width 380, optional action button (accent text), auto-dismiss 5 s |
| Checkbox / radio / range | native inputs with `accent-color: var(--accent)`, 17 px |

Focus: every interactive element shows `--focus-ring` on `:focus-visible`.

## 4. Screens

### 4.1 Downloads (main window, default 1280×800, min 960×600)
```
┌ sidebar 236 ─────────┬ content ──────────────────────────────────────────────┐
│ [tile] Tradio         │ [Search……………]            (▶) (❚❚) [+ Add URL]        │
│        Download Mgr   │ ┌Stat┐ ┌Stat┐ ┌Stat┐ ┌Stat┐                          │
│ [■] All downloads  9  │ └────┘ └────┘ └────┘ └────┘                          │
│ [↓] Downloading    3  │ ┌ Card ─────────────────────────────────────────────┐ │
│ [‖] Paused         1  │ │ All downloads  9 files          Sort by [Newest▾] │ │
│ [◷] Queued         1  │ │ ☐ │ File name │ Progress │ Speed │ Time left │ Status │
│ [✓] Completed      3  │ │ rows…                                             │ │
│ [!] Failed         1  │ └───────────────────────────────────────────────────┘ │
│ File types            │                                                       │
│ ● Video … (counts)    │                                                       │
│ ⚙ Settings            │                                                       │
│ ⇥ Quit Tradio         │                                                       │
└───────────────────────┴───────────────────────────────────────────────────────┘
```
- Sidebar: transparent over `--bg-app`; nav item height 42, radius 10; active item `--accent-soft`
  background, `--accent-text-strong` 600 text, filled IconTile. File types use 10 px colored dots.
- Stat cards (auto-fit, min 200 px): Total speed (`MB/s`, sub: "No speed limit" / "Limited to X MB/s"),
  Downloading (count, sub: "N connections open"), Queued and paused (count, sub: "N paused, N waiting"),
  Completed today (count, sub green: "X MB saved").
- Table columns: 44 checkbox · file (badge + name 600 + sub line 13 muted) · progress 220 (SegmentBar + %)
  · speed 110 right · time left 110 right · status 130. Header row `--bg-card-header` with an icon per column.
  Row padding 14 (comfortable) / 8 (compact density setting). Selected row `--accent-row`.
  Sub line: "3.78 of 6.1 GB, 16 connections" while downloading; error message in failed color when failed.
- Clicking a file name opens Detail. Double-click a completed row opens the file.
- Toolbar round buttons: Resume selected (or all if none selected), Pause selected/all.
  Delete via `Delete` key or row context menu (Open, Show in folder, Copy link, Pause/Resume, Retry, Remove…, Remove and delete file…).
- Empty state (no downloads): centered in the table card — "No downloads yet. Paste a link (Ctrl+V) or click Add URL."

### 4.2 Detail
- Header: round back button, FileTypeBadge, filename 19/700, line with StatusBadge + "to <folder>",
  actions: Pause/Resume, Open folder, Cancel download (danger; confirm dialog if > 0 bytes).
- Four stat cards: Progress (value % + thin bar + "3.78 of 6.1 GB"), Speed, Time left ("3 min 12 s", sub: "2.32 GB left"), Connections ("14 active", sub: "2 finished").
- **File map** card (signature element): grid of 240 blocks, 48 columns, gap 3, block height 16, radius 3.
  Block colors: downloaded `--status-downloading`, being written (contains a worker's `current`) `--map-writing`,
  not yet `--track`. Legend top-right. Caption below: "Each block is about {size}. Connections that finish early help split the largest remaining part."
  Render from `segments` (map each block's byte range to segment state); update ≤ 4 Hz.
- **Connections** card: table No. · Range ("0 MB to 800 MB") · Segment progress (bar + %) · Speed · Status (Active / Finished / Retrying in Xs / Waiting).
- **Information** card (right column, 280–360): Source address (host + path, full URL on hover/copy button),
  Size ("6.1 GB in 16 segments"), Resumable (green check + "Yes, the server supports partial downloads" / "No — pausing restarts from zero"),
  Protocol, Category, Added.

### 4.3 Add URL dialog (modal, max-width 580, radius 16, shadow `0 18px 40px rgba(0,0,0,.5)`)
- Title "Add download", close button.
- URL field (prefilled from clipboard) → under it a 3-column info strip after probing:
  Size · Type · Resumable. While probing: skeleton shimmer is NOT used; show "Checking link…" text.
- Save as, Folder (input + Change button joined), Category select, Connections slider (value in accent,
  scale 1/8/16/24/32, hint text changes: ≤4 "Fewer connections are gentler on the server but slower for distant servers.";
  5–16 "Works well for most servers."; >16 "More than 16 rarely adds speed. Some servers limit connections per IP address."),
  checkbox "Open folder when done".
- Footer (`--bg-input`): Cancel (text), Add to queue (secondary), Download now (primary with download icon).

### 4.4 Settings
- Same sidebar pattern on the left with sections: General, Connections, Capture, Appearance.
- Each section is a Card with a 16/700 title.
- General: Download folder (input + Change + "Reset to default"), Sort into category folders,
  Close to tray, Launch at login, Notify when a download finishes, Resume unfinished downloads on start.
- Connections: Connections per download (number 1–32), Downloads at the same time (1–10),
  Speed limit (toggle + MB/s number), Retry on failure (times), Connection timeout (seconds).
- Capture: Paste starts download immediately, Detect download links in clipboard,
  Browser extension (toggle, status "Connected"/"Not paired", pairing token with Copy and Reset buttons, links to install pages).
- Appearance: Language (English / Bahasa Indonesia), Theme (Dark selected; Light disabled "Coming soon"), Row density (Comfortable / Compact).
- Settings save instantly on change (no Save button); show a small "Saved" toast.

### 4.5 Clipboard prompt
Small card anchored bottom-right above toasts: FileTypeBadge + "Download {filename}?" + host in muted text,
buttons Download (primary small, height 34) and Dismiss (text). Auto-hide after 15 s.

### 4.6 Tray
Monochrome tray icon (download arrow in a rounded square). Windows/Linux: white glyph; macOS: template image.

## 5. Copy (English defaults; Indonesian in `id.json`)
Use sentence case, plain verbs, consistent action names ("Download now" button → toast "Download started").
Never use "Submit", never apologize in errors.
