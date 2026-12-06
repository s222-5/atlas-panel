-- Atlas Panel — SQLite schema reference.
--
-- The application applies schemaDDL from internal/db/schema.go on startup.
-- Timestamps use RFC3339Nano TEXT in UTC. Map and slice fields (params,
-- recovery_codes, metadata) are JSON TEXT.
--
-- Connection pragmas (applied on open):
--   PRAGMA journal_mode = WAL;
--   PRAGMA foreign_keys = ON;
--   PRAGMA busy_timeout = 5000;

-- Single-row marker for the one-time migration from JSON storage.
CREATE TABLE IF NOT EXISTS schema_version (
    version INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS users (
    id             TEXT PRIMARY KEY,
    username       TEXT NOT NULL COLLATE NOCASE,
    password_hash  TEXT NOT NULL,
    salt           TEXT NOT NULL,
    totp_secret    TEXT NOT NULL DEFAULT '',
    totp_enabled   INTEGER NOT NULL DEFAULT 0, -- 0/1
    recovery_codes TEXT NOT NULL DEFAULT '[]', -- JSON array of strings
    role           TEXT NOT NULL,              -- superuser | admin | user
    linux_user     TEXT NOT NULL DEFAULT '',
    created_at     TEXT NOT NULL,
    updated_at     TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_username ON users (username COLLATE NOCASE);

CREATE TABLE IF NOT EXISTS sessions (
    id               TEXT PRIMARY KEY,
    user_id          TEXT NOT NULL,
    token            TEXT NOT NULL,
    ip_address       TEXT NOT NULL,
    user_agent       TEXT NOT NULL,
    created_at       TEXT NOT NULL,
    expires_at       TEXT NOT NULL,
    last_activity_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_sessions_token ON sessions (token);
CREATE INDEX IF NOT EXISTS idx_sessions_user ON sessions (user_id);

CREATE TABLE IF NOT EXISTS root_sessions (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL,
    session_id TEXT NOT NULL,
    started_at TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    active     INTEGER NOT NULL DEFAULT 0 -- 0/1
);
CREATE INDEX IF NOT EXISTS idx_root_sessions_user ON root_sessions (user_id, active);

CREATE TABLE IF NOT EXISTS audit_logs (
    id         TEXT PRIMARY KEY,
    seq        INTEGER NOT NULL,
    prev_hash  TEXT NOT NULL,
    hash       TEXT NOT NULL,
    timestamp  TEXT NOT NULL,
    user_id    TEXT NOT NULL,
    username   TEXT NOT NULL,
    root_mode  INTEGER NOT NULL DEFAULT 0, -- 0/1
    event_code TEXT NOT NULL,
    params     TEXT NOT NULL DEFAULT '{}', -- JSON object of strings
    target     TEXT NOT NULL,
    status     TEXT NOT NULL,              -- success | failure | denied
    ip_address TEXT NOT NULL
);
-- Monotonic chain position; unique so a clobbered writer is detected at once.
CREATE UNIQUE INDEX IF NOT EXISTS idx_audit_seq ON audit_logs (seq);
CREATE INDEX IF NOT EXISTS idx_audit_user ON audit_logs (user_id);
CREATE INDEX IF NOT EXISTS idx_audit_ts ON audit_logs (timestamp);

CREATE TABLE IF NOT EXISTS undo_entries (
    id                TEXT PRIMARY KEY,
    audit_log_id      TEXT NOT NULL,
    type              TEXT NOT NULL, -- file_create | file_modify | file_delete | file_rename | chmod | chown | service_toggle
    original_path     TEXT NOT NULL DEFAULT '',
    new_path          TEXT NOT NULL DEFAULT '',
    backup_blob_hash  TEXT NOT NULL DEFAULT '',
    original_mode     INTEGER NOT NULL DEFAULT 0, -- os.FileMode bits
    original_uid      INTEGER NOT NULL DEFAULT 0,
    original_gid      INTEGER NOT NULL DEFAULT 0,
    metadata          TEXT NOT NULL DEFAULT '{}', -- JSON object of strings
    created_at        TEXT NOT NULL,
    expires_at        TEXT NOT NULL,
    undone            INTEGER NOT NULL DEFAULT 0  -- 0/1
);
CREATE INDEX IF NOT EXISTS idx_undo_entries_audit ON undo_entries (audit_log_id);
DROP INDEX IF EXISTS idx_undo_audit;
CREATE INDEX IF NOT EXISTS idx_undo_created ON undo_entries (created_at);

CREATE TABLE IF NOT EXISTS undo_requests (
    id                TEXT PRIMARY KEY,
    audit_log_id      TEXT NOT NULL,
    requester_id      TEXT NOT NULL,
    requester_name    TEXT NOT NULL DEFAULT '',
    reason            TEXT NOT NULL DEFAULT '',
    status            TEXT NOT NULL DEFAULT 'pending',
    strategy          TEXT NOT NULL DEFAULT 'cancel',
    decided_by        TEXT NOT NULL DEFAULT '',
    decided_at        TEXT NOT NULL DEFAULT '',
    decision_note     TEXT NOT NULL DEFAULT '',
    created_at        TEXT NOT NULL,
    decided_expires_at TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_undo_requests_status ON undo_requests (status);
CREATE UNIQUE INDEX IF NOT EXISTS idx_undo_requests_pending
    ON undo_requests (audit_log_id) WHERE status = 'pending';
DROP INDEX IF EXISTS idx_undo_requests_auditlog;

-- Blob contents are stored on disk under undo/<first-two-hex>/<sha256>.
CREATE TABLE IF NOT EXISTS blobs (
    blob_hash  TEXT PRIMARY KEY, -- sha256 hex, matches the file name
    size_bytes INTEGER NOT NULL,
    created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS snippets (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL,
    title      TEXT NOT NULL,
    command    TEXT NOT NULL,
    created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_snippets_user ON snippets (user_id);
