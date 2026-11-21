# CLAUDE.md — Tradio

Tradio is a cross-platform desktop download manager (Windows, Linux, macOS) built with
**Go + Wails v3 + Vue 3 + TypeScript**. Its core job: download files **faster than a web
browser** by using multiple HTTP connections with IDM-style dynamic segmentation, and never
lose or corrupt the user's data.

The project skeleton already exists (created with Wails v3, Vue + TS template). Build the app
inside it. Do not re-initialize the project.

## Read these first, in this order

1. `docs/SPEC.md` — what the app does, every feature and edge case
2. `docs/ARCHITECTURE.md` — packages, interfaces, data flow, persistence
3. `docs/DESIGN.md` — visual design: tokens, layouts, every screen
4. `docs/TESTING.md` — mandatory tests (a feature is not done until its tests pass)
5. `docs/BUILD_PLAN.md` — the phases to implement, in order, with acceptance criteria
6. `docs/EXTENSION.md` — the browser extension (built in phase 7)

If two documents disagree, the priority is: SPEC > TESTING > ARCHITECTURE > DESIGN > BUILD_PLAN.
If something is unspecified, choose the simplest option that keeps user data safe, then add a
line to `docs/DECISIONS.md` (create it) describing the choice.

## Design reference

- Live design canvas: https://claude.ai/artifact/6JMKW7LFk8SaQGMRugSTFw
- The canvas may be private or need a browser to render. `docs/DESIGN.md` contains everything
  needed to build the UI without opening the link. If screenshots exist in `docs/design/`, use them too.
- The canvas still shows the working name "GDM". The product name is **Tradio** everywhere.

## Non-negotiable rules

### Data safety (highest priority)
- Never overwrite an existing user file. Resolve name collisions (`name (1).ext`).
- Never mark bytes as downloaded unless they were written **and** flushed (`fsync`) to disk.
- Never write outside a segment's byte range, even if the server sends extra bytes.
- If the remote file changed (ETag / Last-Modified / size mismatch, or `If-Range` returns 200),
  stop and report; never stitch two different versions into one file.
- Partial files use the suffix `.tradio-part`; the final name appears only after the file is complete
  and verified.
- All state/settings files are written atomically (write temp → fsync → rename).

### Code style
- **All identifiers in English**: Go packages, types, functions, variables, constants, file names,
  TypeScript/Vue names, CSS classes, i18n keys, event names, JSON fields.
- **No documentation comments in code.** Explanations live in `docs/*.md`. Code must be readable
  through naming and small functions. Allowed exceptions only: build tags (`//go:build`),
  `//go:generate`, and `// eslint-disable-next-line <rule>` with a concrete reason in `docs/DECISIONS.md`.
- Go: `gofmt`, `go vet`, and `staticcheck` clean. Functions ≤ ~50 lines; files ≤ ~400 lines.
  Wrap errors with context: `fmt.Errorf("open part file: %w", err)`. No `panic` on user input or I/O.
  Every network/disk operation takes a `context.Context`.
- Prefer the standard library. Allowed extra Go modules: Wails v3, `golang.org/x/time/rate`,
  `golang.org/x/sys`. Anything else needs a line in `docs/DECISIONS.md` with the reason.
- Frontend: Vue 3 `<script setup lang="ts">`, Composition API, strict TypeScript (`"strict": true`,
  no `any`). No UI component library, no CSS framework. State in small composables/stores in
  `frontend/src/stores/` (Pinia is allowed if state grows; justify in DECISIONS).
- User-facing text never hard-coded in components: always through i18n keys (`en` default, `id` second).

### Architecture boundaries
- `engine/` is pure Go: no Wails imports, no knowledge of UI, settings files, or the OS tray.
- Wails-specific code lives only in `internal/app/` (services) and `main.go`.
- The frontend never contains download logic; it calls services and listens to events.

### Tests
- `go test -race ./...` and `npm run test` (Vitest) must pass before any phase is considered done.
- Coverage: `engine/` ≥ 90% statements, other Go packages ≥ 75%, frontend stores/utils ≥ 80%.
- Every bug fix starts with a failing test that reproduces it.

## Commands

```sh
wails3 dev                         # run the app with hot reload
wails3 build                       # release build → bin/
wails3 package                     # installers per OS
wails3 generate bindings           # after changing service methods
go test -race -cover ./...         # all Go tests
go test -run TestIntegrity -count=3 ./engine/...   # repeat integrity tests to catch flakiness
npm --prefix frontend run test     # Vitest
npm --prefix frontend run typecheck
go vet ./... && staticcheck ./...
```

## Working agreement

- Work phase by phase from `docs/BUILD_PLAN.md`. Finish a phase (code + tests green) before starting the next.
- After each phase, update the checklist in `docs/BUILD_PLAN.md` and add any decisions to `docs/DECISIONS.md`.
- Do not add features that are not in `docs/SPEC.md`. Suggest them in `docs/DECISIONS.md` under "Ideas".
- License: MIT (`LICENSE` at repo root). No license header comments in source files.
