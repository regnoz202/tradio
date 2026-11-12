# CLAUDE.md — Tradio

Panduan untuk Claude Code saat bekerja di repo ini. **Fase saat ini: setup project saja.**
Fitur aplikasi (segmentasi dinamis, resume, UI download list, integrasi browser) akan
dijelaskan di dokumen terpisah — jangan implementasikan fitur di luar scope setup.

## Ringkasan Project

Download manager desktop ala IDM: multi-koneksi HTTP Range, ringan, open source.

- **Target OS:** Windows 10/11, Linux (distro mayor: Ubuntu/Debian, Fedora, Arch), macOS (Intel + Apple Silicon)
- **Prioritas:** ringan (RAM & binary kecil) > fitur. Minim dependensi pihak ketiga.
- **Pemakaian:** pribadi, open source.

## Stack

| Layer | Pilihan | Catatan |
|---|---|---|
| Bahasa backend | Go ≥ 1.26 (dituntut Wails v3.1.0, set di `go.mod`) | |
| Desktop framework | Wails **v3** | Pin versi pasti di `go.mod`, jangan `@latest` |
| Frontend | Vue 3 + TypeScript + Vite | Template `vue` (Vue + TS) dari Wails |
| Package manager JS | npm | |
| Task runner | Taskfile (`task`) | Bawaan template Wails v3 |
| CI | — | Ditunda. Jangan buat `.github/workflows/` sampai owner minta |

**Jangan** menambahkan: Electron, Tauri, framework CSS berat, state management library
(Pinia baru boleh jika memang dibutuhkan nanti), atau ORM/database server.

## Prasyarat Lingkungan

Semua OS:
- Go (stable terbaru)
- Node.js LTS + npm
- Wails v3 CLI: `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`
- Task: `go install github.com/go-task/task/v3/cmd/task@latest`
- Verifikasi: `wails3 doctor`

Per OS:
- **Windows:** WebView2 Runtime (sudah ada di Win10/11). Tambahkan folder project & `%LocalAppData%\go-build` ke exclusion Windows Defender agar build tidak lambat.
- **Linux (Debian/Ubuntu):** `sudo apt install build-essential pkg-config libgtk-3-dev libwebkit2gtk-4.1-dev`
- **Linux (Fedora):** `sudo dnf install gcc pkgconf-pkg-config gtk3-devel webkit2gtk4.1-devel`
- **Linux (Arch):** `sudo pacman -S base-devel gtk3 webkit2gtk-4.1`
- **macOS:** Xcode Command Line Tools (`xcode-select --install`)

## Inisialisasi Project (sudah dilakukan — arsip)

```sh
wails3 init -n tradio -t vue
cd tradio
go mod edit -module github.com/regnoz202/tradio
```

Setelah init:
1. Hapus contoh service bawaan template (mis. `greetservice.go`) dan pemakaiannya di frontend.
2. Buat struktur folder di bawah (folder kosong diberi `.gitkeep` / `doc.go`).
3. Pastikan `wails3 dev` jalan dan menampilkan jendela kosong berjudul "Tradio".

## Struktur Folder Target

```
tradio/
├── CLAUDE.md
├── LICENSE                 # MIT
├── README.md
├── go.mod / go.sum
├── main.go                 # entry Wails: bikin app, window, tray, register service
├── Taskfile.yml            # bawaan Wails v3
├── build/                  # config build & icon per OS (bawaan Wails v3)
├── engine/                 # CORE download — Go murni, TANPA import Wails/UI
│   └── doc.go
├── internal/
│   ├── app/                # service yang di-expose ke frontend (jembatan engine ↔ UI)
│   └── config/             # load/save setting user (JSON di user config dir)
├── cmd/
│   └── tradio-cli/            # CLI untuk menguji engine tanpa GUI
│       └── main.go
├── frontend/               # Vue 3 + TS (bawaan template)
    └── src/
```

### Aturan Arsitektur (wajib)

- `engine/` **tidak boleh** import `github.com/wailsapp/...` atau apa pun dari `internal/app`.
  Engine harus bisa dipakai dari CLI, GUI, atau sidecar lain tanpa perubahan.
- Komunikasi engine → UI lewat channel/callback event yang didefinisikan di `engine/`;
  `internal/app` yang meneruskannya ke frontend via event Wails.
- Frontend hanya memanggil method service di `internal/app` (bindings hasil generate),
  tidak ada logika download di JS.

## Perintah Harian

```sh
wails3 dev                  # dev mode + hot reload frontend
wails3 build                # build release → bin/
wails3 package              # installer/bundle sesuai OS
wails3 generate bindings    # regenerate binding TS setelah ubah method service
go run ./cmd/tradio-cli <url>  # uji engine tanpa GUI (setelah engine ada)
go test ./...               # test semua package Go
go vet ./...
```

Build release ringan:
- Windows: `-ldflags="-H windowsgui -s -w"` (sudah diatur via Taskfile; cek jangan sampai hilang)
- Semua OS: flag `-s -w` untuk strip symbol.

## Lisensi

Seluruh repo (engine, app, frontend) berlisensi **MIT**.
- `LICENSE` di root berisi teks standar MIT License (https://opensource.org/license/mit)
  dengan baris `Copyright (c) 2026 regnoz202`. Jangan ubah isi teks lainnya.
- Setiap file source baru (`.go`, `.ts`, `.vue`, `.js`) diawali header SPDX:
  ```go
  // SPDX-License-Identifier: MIT
  // Copyright (c) 2026 regnoz202
  ```
  Untuk `.vue`, taruh dalam komentar HTML di baris pertama: `<!-- SPDX-License-Identifier: MIT -->`.
- `package.json` set `"license": "MIT"`.
- Sebelum menambah dependensi baru, cek lisensinya agar seluruh project tetap bisa dirilis sebagai MIT:
  - **OK:** MIT, BSD-2/3-Clause, Apache-2.0, ISC, Zlib, Unlicense/CC0
  - **Hati-hati (tanya dulu):** MPL-2.0 (boleh dipakai, tapi modifikasi file MPL tetap MPL);
    LGPL (Go link statis → kewajiban LGPL sulit dipenuhi, hindari)
  - **TIDAK:** GPL, AGPL, SSPL, lisensi proprietary / non-komersial
- README mencantumkan bagian "License" yang menyebut MIT.

## Konvensi Kode

- Go: `gofmt` + `go vet` wajib bersih. Error dibungkus dengan konteks: `fmt.Errorf("open segment %d: %w", i, err)`.
- Tidak ada panic di jalur normal; panic hanya untuk bug programmer.
- Semua operasi jaringan/disk menerima `context.Context`.
- Nama package pendek, lowercase, tanpa underscore.
- Frontend: Vue `<script setup lang="ts">`, Composition API, tanpa library UI besar.
- Komentar & commit message boleh bahasa Indonesia atau Inggris, konsisten per file.

## Aturan Teknis yang Sudah Diputuskan (untuk fase berikutnya)

Dicatat sekarang supaya tidak dilanggar saat setup dasar `http.Client`:
- **Paksa HTTP/1.1** di `http.Transport` (`TLSNextProto` = map kosong). HTTP/2 menggabungkan
  semua request ke 1 koneksi TCP dan menghilangkan manfaat multi-koneksi.
- Reuse koneksi: set `MaxConnsPerHost` & `MaxIdleConnsPerHost` ≥ jumlah koneksi maksimum.
- Tulis data **streaming langsung ke disk** (`io.CopyBuffer` + `WriteAt`), jangan tampung segmen di RAM.
- Event progress ke UI di-throttle (±10x/detik).
- Saat jendela ditutup ke tray: **destroy** window WebView (bukan hide) agar RAM turun; engine tetap jalan.

## CI

Ditunda — GitHub Actions di akun owner masih bermasalah. Jangan tambahkan workflow CI
sampai owner meminta. Verifikasi dilakukan lokal (`go vet ./...`, `go test ./...`, `wails3 build`).

## Definition of Done — Fase Setup

- [ ] `wails3 doctor` bersih di mesin dev
- [ ] `wails3 dev` membuka jendela "Tradio" kosong tanpa error
- [ ] Struktur folder sesuai di atas, contoh `greetservice` sudah dihapus
- [ ] `go vet ./...` dan `go test ./...` lulus
- [ ] `wails3 build` menghasilkan binary di `bin/`
- [ ] `README.md` berisi cara install prasyarat & menjalankan dev mode
- [ ] `LICENSE` (MIT) ada di root, header SPDX ada di semua file source

## Yang Belum Diputuskan (jangan diasumsikan)

- Penyimpanan state download (file JSON vs SQLite)
- Integrasi browser (extension + native messaging / HTTP localhost)
- Nama final aplikasi & icon