# Atlas – instructions for AI coding agents

Atlas is a Linux-only web panel (one install manages one server) with file manager, terminal, system management, audit log and undo, three account levels and timed root mode.

## Read in this order
1. `PROJE.md` - the full design document (source of truth). Items marked (Karar) are the owner's decisions; (Oneri) are accepted recommendations.
2. `DESIGN-SYSTEM.md` - tokens, layout and components.
3. `screens/index.html` - visual references for every screen in light and dark (desktop and phone).

## Rules
- Do NOT start coding until the owner says "basla". Until then only plan and ask questions.
- Stack is fixed: Go (single binary, `atlas-panel` + systemd service), SQLite, vanilla JavaScript (ES modules + Web Components, no framework, no build step), xterm.js and CodeMirror 6 vendored with pinned versions. No runtime downloads, no telemetry.
- UI is served as separate files per screen class, not one big file: shared `core/` (API client, WebSocket, i18n, theme, state, router) + `views/<feature>/wide.js` and `compact.js` only where behavior really differs. The layout class is chosen in the browser with matchMedia (never by User-Agent) and re-evaluated on resize/rotation. All variants call the same backend API; authorization is enforced only on the server.
- The screens are visual references, not production code: rebuild them with the tokens and components from DESIGN-SYSTEM.md; do not copy inline styles or sample data.
- Every screen must work in light and dark themes and respect the touch-target sizes.
- All user-facing text goes through i18n keys. Audit events are stored language-neutral.
- Security is a core requirement: unprivileged panel process plus a small root helper with typed requests, argon2id + TOTP, hash-chained append-only audit log, path-traversal and zip-slip checks, archive limits.
- Build in the order of the roadmap in `PROJE.md` section 17. When a decision is missing or ambiguous, ask the owner; when a decision changes, update `PROJE.md`.
