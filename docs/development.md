# Atlas Panel technical reference

[Türkçe](development.tr.md)

Atlas manages one Linux host from a browser. The same Go binary runs the HTTPS panel, privileged helper or local recovery command. The UI provides live metrics, systemd controls, files, a PTY terminal, accounts and activity history. It embeds directly alongside the SQLite-backed server.

[Architecture](engineering-map.md) · [API](#5-api-map) · [Verification](#8-verification-and-local-startup) · [Contributing](../CONTRIBUTING.md)

## 1. Source guide

| Source | Purpose |
| --- | --- |
| [cmd/atlas-panel/main.go](../cmd/atlas-panel/main.go) | Commands, dependency wiring and process startup |
| [internal/server/server.go](../internal/server/server.go) | HTTP methods, routes, middleware order and static assets |
| [internal/models/models.go](../internal/models/models.go) | Roles, event codes and shared types |
| [internal/db/schema.go](../internal/db/schema.go) | SQLite startup schema |
| [web/embed.go](../web/embed.go), [web/index.html](../web/index.html) | Embedded UI and browser entry point |
| [config.example.yaml](../config.example.yaml), [internal/config/config.go](../internal/config/config.go) | Configuration example and supported keys |
| [README.md](../README.md), [Installation](install.md), [Browser tests](../e2e/README.en.md) | Overview, Linux installation and browser regressions |

Go embeds web/. The root vendor/ holds Go packages and web/vendor/ holds browser dependencies. Local builds go to dist/.

## 2. Processes, platform and storage

See the [architecture diagram](engineering-map.md) for connections between the panel, helper and stores.

- **Panel** loads configuration, locks the data directory and initializes SQLite, setup, sessions, audit, root mode, undo, files and uploads before serving HTTPS. Maintenance runs every five minutes for sessions, root records, undo and transfer data.
- **Helper** runs as `atlas-panel helper` using the panel’s ipc.key. Newline-delimited JSON messages over a Unix socket carry HMAC-SHA256, timestamp and request ID verification. Only registered types are handled. HTTP sessions remain a panel responsibility. Both processes gate service mutations. [IPC](../internal/ipc) · [Handlers](../internal/services/register.go) · [System events](../internal/system/syslog.go)
- **Linux** runs the [panel unit](../systemd/atlas-panel.service) as atlas-panel and the [helper](../systemd/atlas-panel-helper.service) as root. The helper provisions [account workspaces](../internal/workspace) and starts file and terminal operations under the assigned Linux user. Landlock confines the file worker to the home directory.
- **CLI** reports its build version with `version`. After the panel stops, `rescue` takes the same lock, resets the first superuser with a temporary password and 10 new recovery codes, disables TOTP, ends sessions and root access, and records the event. `--yes` skips confirmation.
- **Platform** targets Linux with systemd. Separate macOS implementations for PTY and metrics cannot validate Linux systemd, auditd or permissions. The module github.com/atlas-panel/atlas requires Go 1.26.12 and uses modernc.org/sqlite v1.60.1 and golang.org/x/crypto v0.58.0.

### Data lifecycle

| Path or table | Contents |
| --- | --- |
| `<data_dir>/panel.lock` | Exclusive lock shared by panel and rescue |
| `<data_dir>/atlas.db` and SQLite sidecars | Primary store with WAL, foreign keys and five-second busy timeout |
| `users`, `sessions`, `root_sessions` | Accounts, cookie sessions and temporary root status |
| `audit_logs`, `undo_entries`, `undo_requests` | Chained events, inverse operation metadata and approval requests |
| `blobs`, `snippets`, `schema_version` | Blob inventory, snippet storage and schema version. No snippet HTTP route |
| `<data_dir>/undo/`, `<data_dir>/uploads/` | SHA-256 keyed originals and upload staging. Session metadata stays in memory |
| `<data_dir>/ipc.key`, `/run/atlas-panel-setup/setup.token`, `<data_dir>/tls/` | Helper signing key, one-time setup token and generated TLS pair |

When no schema version exists, [migrate.go](../internal/db/migrate.go) and [migration.go](../internal/db/migration.go) detect legacy `<data_dir>/db/*.json`, make timestamped copies and import into SQLite in one transaction. They verify the chain and import and roll back on failure. [SQL reference](sqlite-schema.sql) documents the Go DDL for version 1.

## 3. Configuration and deployment

Linux searches /etc/atlas-panel/config.yaml, /etc/atlas-panel/config.yml, ./config.yaml and ./config.yml in order. macOS uses the last two. Nonempty environment variables override the first existing file. Write flat `key: value` lines. Keep comments on separate lines because inline comments become part of the value.

| Key | Environment | Code default |
| --- | --- | --- |
| `listen_addr` | `ATLAS_LISTEN_ADDR` | `:2024`, HTTPS |
| `tls_cert_file`, `tls_key_file` | `ATLAS_TLS_CERT`, `ATLAS_TLS_KEY` | Self-signed when blank |
| `data_dir` | `ATLAS_DATA_DIR` | Linux `/var/lib/atlas-panel`, macOS `./data` |
| `socket_path` | `ATLAS_SOCKET_PATH` | Linux `/var/run/atlas-panel.sock`, macOS `./data/atlas-panel.sock`. Installed units use `/var/run/atlas-panel/atlas-panel.sock` |
| `file_roots` | `ATLAS_FILE_ROOTS` | Comma-separated absolute paths. Empty defaults to `/` |
| `session_lifetime`, `inactivity_timeout` | `ATLAS_SESSION_LIFETIME`, `ATLAS_INACTIVITY_TIMEOUT` | `12h`, `30m` |
| `root_mode_default_duration` | `ATLAS_ROOT_MODE_DURATION` | `10m` |
| `undo_retention_days`, `undo_max_size_bytes` | `ATLAS_UNDO_RETENTION_DAYS`, `ATLAS_UNDO_MAX_SIZE` | `7`, `5368709120` bayt |
| `log_level`, `language` | `ATLAS_LOG_LEVEL`, `ATLAS_LANGUAGE` | `info`, `en`. The browser maintains its own language preference. |

SystemEventsEnabled, MonitoredPaths, ExcludePaths, AllowSelfUndo and RequireSecondApprover are Go fields without YAML or environment mappings. Undo requests default to 14 days.

[scripts/build.sh](../scripts/build.sh) builds with CGO_ENABLED=0 and prints the local version. Follow the [Linux installation guide](install.md) for systemd.

## 4. Identity and authorization

- **Setup** creates a single-use token if no superuser exists. Under systemd it lives in `/run/atlas-panel-setup/setup.token` for 15 minutes. GET /api/setup/status selects setup or login. POST /api/setup creates the first superuser and session.
- **Passwords and sessions** use Argon2id PHC with legacy PBKDF2 verification and possible upgrade after success. Both atlas_session and atlas_csrf use Secure and SameSite Strict. Only the session is HttpOnly. POST sends X-CSRF-Token matching the readable CSRF cookie. Expired and idle sessions fail. Login and root checks have separate limits of five failures per 15 minutes.
- **TOTP** setup returns a secret and otpauth URI. Activation needs a valid code and returns eight recovery codes. The profile shows the remaining count. Codes can be regenerated, stored as hashes and consumed once through the login TOTP field. Disabling TOTP requires a password.
- **Roles** include superuser, admin, operator, user and viewer. Only superusers manage accounts. Creation and role changes accept admin and user. System events allow superuser, admin and operator. Request handlers use superuser and operator. Verify each endpoint independently.
- **Root mode** needs a session, password and TOTP when enabled. duration accepts seconds as a number or numeric string. Responses include root_active and root_seconds. root_sessions stores a session ID but checks activity by user ID. Service changes and approval require active root mode. Workspace OS permissions still apply.
- **Terminal** checks the session and HTTPS origin before upgrading the [WebSocket](../internal/server/terminal.go). Linux PTYs use the assigned account. Local development without a workspace uses the panel user. Open and close audit metadata include root state. xterm.js sends raw data and resize frames with type, rows and cols.
- **HTTP** [middleware](../internal/server/middleware.go) sets headers and CSP. [TLS](../internal/server/tls.go) prepares certificates. Most errors use `{"error":"..."}`. Streams and failed upgrades can return plain HTTP.

## 5. API map

[Routes](../internal/server/server.go) expose GET /api/health and GET /api/setup/status publicly. POST uses CSRF and requires a session except for setup and login.

| Method and route | Contract and access | Source |
| --- | --- | --- |
| `GET /api/health`, `GET /api/setup/status`, `POST /api/setup` | Health, setup state and first account via token, username and password | [auth_setup.go](../internal/server/auth_setup.go) |
| `POST /api/login`, `POST /api/logout` | Username, password and optional totp. Logout ends the session | [auth_login.go](../internal/server/auth_login.go) |
| `GET /api/me`, `POST /api/me/password` | Identity, TOTP and root status. Password change takes current_password and new_password | [auth_me.go](../internal/server/auth_me.go) |
| `GET /api/me/totp/setup`, `GET /api/me/totp/codes`, `POST /api/me/totp/codes`, `POST /api/me/totp/enable`, `POST /api/me/totp/disable` | Enroll, enable or disable TOTP, count or renew recovery codes | [auth_me.go](../internal/server/auth_me.go) |
| `POST /api/root/start`, `POST /api/root/end` | Password and TOTP if enabled. No separate /api/root/extend route | [root.go](../internal/server/root.go) |
| `GET /api/sessions`, `POST /api/sessions/revoke`, `POST /api/sessions/revoke_others` | Own sessions only. sessions[] returns id, ip_address, user_agent, created_at, last_activity_at and is_current. Revoke by id or log out the current session | [sessions.go](../internal/server/sessions.go) |
| `GET /api/users`, `POST /api/users`, `POST /api/users/role`, `POST /api/users/password`, `POST /api/users/delete` | Superuser only. List, create, change role or password and delete accounts | [users.go](../internal/server/users.go) |
| `GET /api/services`, `POST /api/services/action` | Listing requires a session. Changes require unit, action and root mode | [services.go](../internal/server/services.go) |
| `GET /api/terminal/ws`, `GET /api/system/metrics`, `GET /api/system-events` | PTY WebSocket, live metric sample and role-gated OS events | [terminal.go](../internal/server/terminal.go), [system_events.go](../internal/server/system_events.go) |
| `GET /api/audit`, `GET /api/audit/chain-export` | Superusers see all events, others their own. Export includes last_hash and last_seq | [audit_undo.go](../internal/server/audit_undo.go) |
| `POST /api/undo/preview`, `POST /api/undo`, `POST /api/redo` | Use audit_log_id. Owner or superuser only. Service changes require root | [audit_undo.go](../internal/server/audit_undo.go) |
| `GET /api/undo/requests`, `POST /api/undo/request`, `POST /api/undo/cancel`, `POST /api/undo/approve`, `POST /api/undo/reject` | Request with audit ID and reason. Decide or cancel by request ID. Approval needs superuser and root, rejection needs superuser, cancellation needs requester | [audit_undo.go](../internal/server/audit_undo.go) |

### File routes

Routes below share `/api/files`. Check input validation in the Go handler and usage in [files.js](../web/js/views/files.js).

| Method | Routes | Contract |
| --- | --- | --- |
| GET | `/list`, `/stat`, `/tree`, `/search` | Roots, listing, metadata, tree and search by path and q |
| GET | `/read`, `/preview`, `/stream`, `/download`, `/download/folder` | Read, preview, Range streaming and download by path. Repeat path to stream a folder ZIP |
| GET | `/archive`, `/trash` | Archive contents and trash listing |
| POST | `/write`, `/mkdir`, `/rename`, `/move`, `/copy`, `/delete` | Write with path and content, move or rename with from and to, create a directory or delete by path |
| POST | `/chmod`, `/chown` | Path with octal mode or numeric uid and gid. OS permissions apply |
| POST | `/trash`, `/trash/restore`, `/trash/empty` | Trash, restore or empty. Permanent deletion is separate |
| POST | `/archive/extract`, `/archive/create`, `/upload` | Extract with archive, dest and optional members. Create with paths and dest. Single upload uses multipart |
| POST | `/upload/init`, `/upload/chunk`, `/upload/complete`, `/upload/cancel` | Initialize with dir, name, size and optional rel_path, chunk_size, sha256, conflict. Send raw chunks with id, offset and length in the query. Complete or cancel with JSON id |
| GET | `/upload/status` | Check progress and missing byte ranges by id |

## 6. Subsystems

### Files and transfers

[File management](../internal/filemanager) normalizes absolute paths, resolves existing parent symlinks and checks configured roots alongside handler and OS permissions. Review roots, paths, archive members and upload destinations together. Trash lives in `.atlas-trash`. Listing and extraction support ZIP and TAR variants. Creation uses ZIP. Size, member and nesting limits apply.

Defaults are 64 KiB for previews, 4 MiB for full editing, 64 MiB for undo content, 256 MiB for copies, 1 GiB expanded archives, 10,000 members, 32 directory levels and 500 search results. The JSON helper has a separate 64 KiB limit. Check each handler’s decoder. Audio and video use /stream with http.ServeContent Range responses.

[Uploads](../internal/transfer/upload.go) belong to a user. Chunks default to 4 MiB with a 16 MiB maximum. Sessions last 24 hours. Initialize, send chunks, query gaps and complete. Final size and optional SHA-256 are checked. In-memory metadata makes resumption after restart uncertain. The [browser queue](../web/js/core/transfer.js) tracks progress, errors, pause and cancel.

### Services and metrics

[Service handlers](../internal/services) validate unit names and invoke systemctl for start, stop, restart, enable and disable. Audit records capture before and after states. Only real changes with a defined inverse get undo entries. Restart has no inverse. A shared [collector](../internal/sysinfo) tracks CPU, memory, disk, network and uptime. CPU and network rates use successive samples.

### Two event sources

- [Panel audit](../internal/audit/audit.go) chains each increasing seq with the previous hash and a SHA-256 digest, beginning at GENESIS. Field order, timestamps and params key order match the [migration verifier](../internal/db/chain.go). This checks integrity without guaranteeing immutable storage. Filters include user_id, event_code, search, root, RFC3339 start/end and pagination.
- **System events** at /api/system-events use helper messages audit.search, logins.list and sudo.list to parse Linux command, login and sudo records. Filters include type, privileged, user, RFC3339 start/end, page and page_size. The panel combines bounded results, sorts and paginates. Automatic import of all OS events and active file monitoring have not been verified.

### Undo, redo and approval

[Undo](../internal/undo/undo.go) captures prior state and file content when needed. After audit insertion, one or more entries reference its ID. Folder copies and extraction group created files under one ID. Preview lists affected_paths. New copies, ZIP creation and extraction hash the written stream with SHA-256. Changed content or legacy creation records without usable evidence conflict by default. The worker inspects a leaf symlink without following it. Execution rechecks after preview, but external writes can still race. The UI uses reversible, undo_id and audit_id when available. Some operations and large files lack recovery data.

- Preview, undo and redo use audit_log_id and require the owner or a superuser. Reversing service toggles also requires root mode.
- Conflicts normally stop execution with HTTP 409. `cascade` reverses newer dependencies first. `force` proceeds despite conflicts. Direct calls use booleans. Approvals use a strategy string. Partial results include completed undone_ids.
- Redo covers service toggles, creation with an after-blob, deletion and renaming. Content edits, chmod and chown cannot be redone.
- Only one pending request may exist per audit entry. Expired requests cannot be approved. A new request may follow denial or cancellation. Approval runs the inverse action. Notification routines log messages. No notification table or web approval queue was found.

## 7. Browser interface

[index.html](../web/index.html) contains navigation, mobile tabs, dialogs and the import map. [app.js](../web/js/app.js) initializes theme, language and layout, queries /api/me and opens the workspace, setup or login. The [router](../web/js/core/router.js) dynamically imports ES modules, calls unmount() on the previous view and mount(container, params) on the next. [State](../web/js/core/state.js) publishes user, view and root countdown updates.

| View | Behavior |
| --- | --- |
| [auth.js](../web/js/views/auth.js) | Setup, login and TOTP field |
| [dashboard.js](../web/js/views/dashboard.js) | CPU, RAM, disk, network, services and recent audit records. Five-second polling adds only successful samples to charts. Quick actions open relevant views |
| [files.js](../web/js/views/files.js) | Roots, tree, list/grid, dual panes, context and mobile menus, tabbed CodeMirror, media, archives and transfer queue |
| [terminal.js](../web/js/views/terminal.js) | xterm.js, resizing, status, reconnect and mobile input |
| [services.js](../web/js/views/services.js) | Service list, filters, root state, actions and undo |
| [activity.js](../web/js/views/activity.js) | Atlas Audit and System Events tabs, filters, pagination, undo and redo |
| [accounts.js](../web/js/views/accounts.js) | Superuser account creation, roles, passwords and removal |
| [profile.js](../web/js/views/profile.js) | Identity, root mode, theme, language, password, TOTP and session revocation |

- [API client](../web/js/core/api.js) handles same-origin cookies, CSRF and JSON errors. The browser sets multipart boundaries. Media, downloads and WebSockets use separate mechanisms.
- [Responsive layout](../web/js/core/responsive.js) uses matchMedia at 768 px for layout-wide or layout-compact. [Styles](../web/css/style.css) define layout and themes. [Theme handling](../web/js/core/theme.js) stores light/dark/system in atlas-theme, sets .lt/.dk and data-theme, then broadcasts atlas-theme-change to xterm and CodeMirror.
- CSS uses --bg for pages, --sb for sidebar, --sf/--sf2 for surfaces, --tx/--mu for text, --ac/--on for accents, --ok/--er/--rt for success/error/root and --tmb/--tmt for terminal colors. An early script sets the theme. CodeMirror Compartment preserves open text during theme changes.
- [Localization](../web/js/core/i18n.js) uses atlas-lang or browser language. Update [English](../web/locales/en.json) and [Turkish](../web/locales/tr.json) together. Use data-i18n in HTML and t() or format() in JavaScript.
- Browser preferences include atlas-files-view-mode, atlas-tree-visible and atlas-file-favorites.
- [Manifest](../web/vendor/MANIFEST.json) and [import map](../web/vendor/import-map.json) track browser dependencies. Production needs no npm bundler or runtime CDN. System fonts replace external font requests. See [dependency preparation](vendor-prepare.en.md).

## 8. Verification and local startup

~~~bash
go test ./...
go vet ./...
go test -race ./...
find web/js -type f -name '*.js' -exec sh -c 'node --input-type=module --check < "$1"' sh {} \;
python3 scripts/verify_wcag_contrast.py
~~~

After checking the build, use a temporary data directory for local HTTPS. Outside systemd, read setup.token in that directory. The local certificate is self-signed. Without the helper, some systemd and event operations are unavailable.

~~~bash
atlas_data="$(mktemp -d)"
ATLAS_DATA_DIR="$atlas_data" \
  ATLAS_SOCKET_PATH="$atlas_data/atlas-panel.sock" \
  ATLAS_FILE_ROOTS="$atlas_data" \
  ATLAS_LISTEN_ADDR=127.0.0.1:2024 \
  go run ./cmd/atlas-panel
~~~

| Change | Related tests |
| --- | --- |
| Setup, accounts and sessions | [flow_test.go](../internal/server/flow_test.go), [login_test.go](../internal/server/login_test.go), [users_test.go](../internal/server/users_test.go), [me_sessions_stream_test.go](../internal/server/me_sessions_stream_test.go), [rescue_test.go](../cmd/atlas-panel/rescue_test.go) |
| Services, root, IPC and terminal | [services_flow_test.go](../internal/server/services_flow_test.go), [root_test.go](../internal/server/root_test.go), [ipc_test.go](../internal/ipc/ipc_test.go), [terminal_test.go](../internal/terminal/terminal_test.go), then Linux smoke tests |
| Files, media and transfers | `internal/server/files*_test.go`, [filemanager](../internal/filemanager), [transfer](../internal/transfer), [me_sessions_stream_test.go](../internal/server/me_sessions_stream_test.go) |
| SQLite, audit and undo | [internal/db](../internal/db), [audit_test.go](../internal/audit/audit_test.go), [audit_undo_test.go](../internal/server/audit_undo_test.go), [internal/undo](../internal/undo) |
| System event parsers | [sysmon_test.go](../internal/system/sysmon_test.go), then end-to-end checks with Linux tools |
| Frontend | [embed_test.go](../web/embed_test.go) covers embedded files, import map and locales. Exercise desktop and mobile flows separately. |

Follow the [browser guide](../e2e/README.en.md) for Chromium scenarios. Verify real Linux workspaces and systemd separately on an installed test host.

## 9. Where to start

1. Trace one view through core/api.js, server.go, the handler, authorization, store, audit, undo and tests.
2. Compare status codes, JSON fields and access constraints with tests. A role or option in a model alone does not establish an active feature.
3. Review DDL, migrations, SQL reference and fixtures together. For audit format changes check writes and migration verification.
4. Start UI work in web/. Update both catalogs and clean up timers and listeners on exit. Test both layouts and themes.
5. Review the systemd unit, panel identity, socket access, helper method and handler together. Use temporary data and a synthetic runner.
6. Separate source observations from automated, Linux and browser results. Historical completion labels are not test evidence.
