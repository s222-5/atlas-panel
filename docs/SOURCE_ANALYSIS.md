# Source analysis — Atlas Panel

[Türkçe](SOURCE_ANALYSIS.tr.md)

Snapshot: 2026-12-14, main commit `757718731cd576eaf5d9fad5feef064a0d34f356`. This is a maintainer-oriented, partial static review, not a complete audit or a production-readiness certificate. This section preserves the historical baseline. The follow-up integrity, UI and CI changes are collected in [PR #8](https://github.com/s222-5/atlas-panel/pull/8); see [current verification evidence](VERIFICATION.md) before treating an item below as still open.

## Scope and inventory

The recursive Git tree was not truncated. Excluding vendor/, web/vendor/ and docs/media/ gives 172 tracked files, including 115 Go files (36 test files), 16 application JavaScript modules and four Playwright spec files. Counts describe the snapshot, not coverage or quality.

## Architecture

See [engineering map](engineering-map.md) for request paths. The Go panel embeds the UI and uses SQLite; signed Unix-socket IPC separates privileged helper operations from HTTP. File workers run with Linux account identity and Landlock; PTY shells run with Linux account identity, not the file-worker Landlock policy. Runtime target is Linux with systemd and Landlock ABI >= 3 for file workspaces. Go module baseline is 1.26.12.

| Component | Evidence | Review disposition |
| --- | --- | --- |
| Authentication | [crypto](../internal/auth/crypto.go), [session](../internal/auth/session.go), [middleware](../internal/server/middleware.go) | Argon2id, legacy compatibility, CSRF; review session expiry, rate limits and concurrent logins |
| Helper / services | [IPC signer](../internal/ipc/signer.go), [services](../internal/services/services.go) | Signed messages and typed service actions; verify replay handling, socket permissions and privilege gates in Linux |
| Workspaces | [Landlock](../internal/workspace/landlock_linux.go), [worker](../internal/workspace/file_worker.go) | Review path boundaries, symlinks, archive extraction and account isolation on real Linux |
| Audit / recovery | [engine](../internal/undo/undo.go), [audit](../internal/audit/audit.go) | Hash-chain and blob store; known batch undo safety gap, highest priority |
| Database | [initialization](../internal/db/db.go), [migrations](../internal/db/migrate.go) | WAL, foreign keys, busy timeout; verify restore, interrupted migration and consistency |
| UI / lifecycle | [dashboard](../web/js/views/dashboard.js), [router](../web/js/core/router.js) | Known status and metrics defects addressed in pending PRs; review stale requests and teardown |
| Terminal | [handler](../internal/server/terminal.go), [PTY](../internal/terminal/pty.go) | HTTPS origin check; verify real identity, session revocation and child process cleanup |

## Defects confirmed in the baseline

- Copy and extraction use path-only batch undo records ([copy](../internal/server/files_mutate.go), [extract](../internal/server/files_transfer.go), [recorder](../internal/undo/undo.go)). Later edits may be lost; documented in README and starter issues. Fix needs both direct and worker execution paths and old-record compatibility.
- Dashboard and Services collapse failed and inactive into the same red Stopped label on the reviewed main. Proposed fix: [PR #4](https://github.com/s222-5/atlas-panel/pull/4).
- Dashboard begins with synthetic metric history and a hardcoded disk label; HTML references a CSP-blocked font stylesheet. Proposed fix: [PR #5](https://github.com/s222-5/atlas-panel/pull/5).
- Undo dialog keyboard focus is an existing documented defect; see [starter issues](starter-issues.md).

## Baseline verification status

Baseline CI [run](https://github.com/s222-5/atlas-panel/actions/runs/47622060418) succeeded. Pending PRs #4 and #5 also passed their configured CI. That workflow checks Go formatting, modules, vet, tests, race detection, JS syntax and Linux build; it does not run Playwright. At the original static-review stage, no fresh local suite, complete security audit, production deployment, coverage percentage or performance benchmark had been recorded. The follow-up local reproductions and CI browser job are documented separately in [verification](VERIFICATION.md). No production audit or benchmark is claimed.

## Direction

Preserve the current architecture and existing working behavior during stabilization. After release gates pass, continue development through small reviewed changes, measured resource budgets and contributor-friendly tasks. See [stabilization](STABILIZATION.md), [security review](SECURITY_ANALYSIS.md) and [performance protocol](PERFORMANCE.md).
