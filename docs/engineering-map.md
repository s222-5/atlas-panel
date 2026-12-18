# Atlas Panel engineering map

[Türkçe](engineering-map.tr.md)

Use this map to find the runtime path and its tests. The [developer guide](development.md) has API fields, configuration and UI details. The source files linked below define the current contracts.

```mermaid
flowchart LR
    Browser -->|HTTPS and WebSocket| Panel[Atlas panel]
    Panel -->|sessions, audit, undo metadata| DB[(SQLite)]
    Panel -->|original file content| Blobs[Undo blob store]
    Panel -->|signed Unix socket| Helper[Root helper]
    Helper --> Systemd[systemd]
    Helper --> Worker[Account file worker]
    Helper --> Shell[Account PTY shell]
    Worker --> Home[(Account home)]
    Shell --> Home
```

[Panel startup](../cmd/atlas-panel/main.go) binds the store, HTTP server, IPC client and undo engine. The file worker runs under the account's Linux identity and Landlock restricts its filesystem access. The PTY runs under the account's Linux identity. Landlock in the file worker applies to that worker.

## Trace a change

| Area | Follow the request | Tests that cover the path |
| --- | --- | --- |
| Setup and account security | [Routes](../internal/server/server.go) → [login](../internal/server/auth_login.go) or [profile](../internal/server/auth_me.go) → [auth](../internal/auth/) → [users and sessions](../internal/db/) | [Login](../internal/server/login_test.go), [session and profile flows](../internal/server/me_sessions_stream_test.go), [browser authentication](../e2e/tests/auth.spec.js) |
| systemd and root mode | [Service handler](../internal/server/services.go) → [root state](../internal/rootmode/) → [signed IPC](../internal/ipc/) → [helper service handlers](../internal/services/register.go) | [Root manager](../internal/rootmode/manager_test.go), [IPC tests](../internal/ipc/ipc_test.go), [service API](../internal/server/services_flow_test.go), [browser service flow](../e2e/tests/services-audit.spec.js) |
| Workspaces and shell | [Filesystem selection](../internal/server/workspaces.go) or [terminal handler](../internal/server/terminal.go) → [workspace client and helper](../internal/workspace/) → [file operation](../internal/workspace/file_worker.go) or [shell](../internal/workspace/shell.go) | [Workspace tests](../internal/workspace/files_test.go), [file handler tests](../internal/server/files_mutate_flow_test.go), [PTY test](../internal/terminal/terminal_test.go) |
| Files and uploads | [Routes](../internal/server/server.go) → [filesystem contract](../internal/filemanager/filesystem.go) → [path and file operations](../internal/filemanager/) or [upload sessions](../internal/transfer/) | [Folder and archive flow](../internal/server/files_trash_flow_test.go), [transfer API](../internal/server/files_transfer_flow_test.go), [browser file flow](../e2e/tests/files.spec.js) |
| Audit and undo | [Mutation handlers](../internal/server/) → [audit](../internal/audit/audit.go) → [undo engine](../internal/undo/undo.go) and [entry storage](../internal/db/undo.go) → [history API](../internal/server/audit_undo.go) | [Audit chain](../internal/audit/audit_test.go), [engine API](../internal/undo/engine_api_test.go), [undo HTTP](../internal/server/audit_undo_test.go), [browser undo](../e2e/tests/services-audit.spec.js) |
| Embedded UI | [Embed patterns](../web/embed.go) → [document and import map](../web/index.html) → [app](../web/js/app.js) → [view lifecycle](../web/js/core/router.js) | [Embed and locale tests](../web/embed_test.go), [browser suites](../e2e/tests/) |

## Contracts that span packages

### Identity and privileges

- The HTTP session identifies the actor. Atlas root mode belongs to the Atlas user and can be shared across that user's sessions. It gates privileged panel operations. Only the authenticated account selects the Linux workspace for an ordinary request.
- Service mutations require root mode at the HTTP entry point and at the helper. Adding an HTTP route alone cannot authorize an IPC operation. Root mode leaves the Linux identity of files and terminals unchanged.
- The undo engine resolves file operations through the original audit owner's workspace on production Linux. Access to an audit record and the OS rights used to undo it are separate checks. [Workspace binding](../cmd/atlas-panel/main.go) · [Undo engine](../internal/undo/undo.go)

### State and lifecycle

- SQLite keeps accounts, sessions, root state, audit and undo metadata. Blob content, TLS material and upload staging live in the data directory. Upload session bookkeeping lives in memory. An E2E scenario creates a fresh set of these resources.
- The panel and `rescue` use the same exclusive data directory lock. SQLite bootstrap applies [schemaDDL](../internal/db/schema.go). The one-time legacy JSON migration verifies the audit chain before committing. Keep migrations compatible with existing installations. [Database initialization](../internal/db/) · [Migration tests](../internal/db/migrate_test.go)
- Audit entries link by sequence and hash. Undo entries reference the audit ID, and a single audit action can reference a batch. Preserve audit compatibility when editing parameters or migration logic. [Audit logger](../internal/audit/audit.go) · [Chain verification](../internal/db/chain.go)

### Undo and filesystem effects

- Writes and uploads carry content evidence. New copy, ZIP creation and extraction operations also hash the bytes being written and carry that digest through the account worker to each undo entry. Legacy create records without usable digest evidence conflict by default. A later re-read is not a substitute for write-time evidence.
- Conflict preview guides the user. Execution checks again. Worker history keeps the leaf path intact so a replacement symlink is detected. Cascades apply newer operations first. The HTTP response can include IDs already completed when a later step conflicts. External changes between a filesystem check and mutation remain a separate race limitation.
- The direct filesystem path used by local or fixture runs and the workspace worker both implement history effects. Review both when a behavior depends on file type, path, conflict or redo. [Engine](../internal/undo/undo.go) · [Worker](../internal/workspace/file_worker.go)

### Browser lifecycle

- Assets ship through `go:embed`. A path or import-map change needs an embedded target. Loading a view can install listeners, timers and WebSockets. The view's cleanup must leave navigation safe when requests are still in flight.
- The English and Turkish catalogs share keys. User-visible flows use both. Browser tests block external requests and can assert API responses and browser behavior against the same disposable server.

## What each test environment proves

| Environment | Evidence |
| --- | --- |
| Go package tests | Data and engine behavior, HTTP/status contracts, IPC framing, PTY tests where supported and embedded asset integrity |
| Playwright fixture | Actual embedded UI and HTTP handlers, temporary SQLite, signed IPC with a synthetic service runner, a simulated browser terminal connection |
| Disposable Linux deployment | Real service units, helper startup and socket permissions, UID/GID and Landlock file confinement, Linux account shells |

[Browser fixture details and coverage](../e2e/README.en.md)
