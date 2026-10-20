# Atlas Panel — web/ frontend build plan (design pack v2)

Workdir: .
Target layout (per design pack): shared `core/` + `views/<feature>/` (wide.js +
compact.js); inline-screens replaced by embedded ES modules loaded by a
matchMedia-driven shell.

## Current web/ state (working P2)
- core/: api.js, i18n.js, responsive.js, router.js, state.js, theme.js
- views/: accounts.js, activity.js, auth.js, dashboard.js, files.js,
  services.js, terminal.js
- Shell: index.html (sidebar/topbar/bottomtab/dialogs), css/style.css,
  locales/en.json + tr.json
- views partially functional; vendor DONE (xterm 6.0.0 + CodeMirror 6 ESM
  closure + inline import map — see docs/vendor-prepare.md); terminal and
  files views are live library smokes pending their backends
  (internal/terminal, internal/filemanager are empty); accounts is a skeleton.

## Target structure
web/
├── core/
│   ├── api.js          (typed client for the 14 endpoints, CSRF auth)
│   ├── i18n.js         (en+tr, server-msg keys, format)
│   ├── theme.js        (.lt/.dk, preference, system fallback)
│   ├── responsive.js   (matchMedia wide/compact, re-evaluate on resize)
│   ├── state.js        (user, activeView, rootMode)
│   ├── router.js       (view registry, navigate, unload/enter hooks)
│   ├── socket.js       (file/workflow sync; skip if backend has no WS)
│   └── components.js   (Web Components: modal, sheet, tree-row, table-row, palette, etc.)
├── views/
│   ├── dashboard/wide.js + compact.js
│   ├── services/wide.js + compact.js
│   ├── activity/wide.js + compact.js
│   ├── files/wide.js + compact.js   (tree + split + archive/preview subviews)
│   ├── terminal/wide.js + compact.js (xterm.js + extra-keys row)
│   ├── accounts/wide.js + compact.js
│   ├── rootmode/wide.js + compact.js (amber banner + timer)
│   ├── more/wide.js + compact.js
│   ├── auth.js (login + setup, single file)
│   ├── undo.js (confirm/strategy modal + preview)
│   └── utils.js
├── views.html            (shell: sidebar, top bar, bottom tab bar, dialogs)
├── css/style.css         (full design tokens + components)
├── locales/en.json, tr.json
├── vendor/               (xterm.js + CodeMirror6, pinned; embed.go updates)
└── embed.go

## Open decisions (saved)
- Socket.js: backend exposes only HTTP RPC; WS deferred until file sync is
  designed (placeholder thin wrapper kept).  •  Vendor pkg is a step-by-step
  download task — DONE via `scripts/vendor-prepare.mjs` (docs/vendor-prepare.md):
  xterm 6.0.0 + CodeMirror 6 ESM closure vendored, import map generated.

## Validation gates (must pass before each commit)
- `node --check` on all JS files
- `go test ./web/ ./internal/server/`; `go build ./...`; `gofmt -l .` clean
- Live smoke on Linux target (see docs/linux-smoke.md)
