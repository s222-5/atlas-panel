package db

// schemaDDL mirrors docs/sqlite-schema.sql (kept in sync by hand; the docs
// file is the reference copy).
const schemaDDL = `
CREATE TABLE IF NOT EXISTS schema_version (
    version INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS users (
    id             TEXT PRIMARY KEY,
    username       TEXT NOT NULL COLLATE NOCASE,
    password_hash  TEXT NOT NULL,
    salt           TEXT NOT NULL,
    totp_secret    TEXT NOT NULL DEFAULT '',
    totp_enabled   INTEGER NOT NULL DEFAULT 0,
    recovery_codes TEXT NOT NULL DEFAULT '[]',
    role           TEXT NOT NULL,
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
    active     INTEGER NOT NULL DEFAULT 0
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
    root_mode  INTEGER NOT NULL DEFAULT 0,
    event_code TEXT NOT NULL,
    params     TEXT NOT NULL DEFAULT '{}',
    target     TEXT NOT NULL,
    status     TEXT NOT NULL,
    ip_address TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_audit_seq ON audit_logs (seq);
CREATE INDEX IF NOT EXISTS idx_audit_user ON audit_logs (user_id);
CREATE INDEX IF NOT EXISTS idx_audit_ts ON audit_logs (timestamp);

CREATE TABLE IF NOT EXISTS undo_entries (
    id                TEXT PRIMARY KEY,
    audit_log_id      TEXT NOT NULL,
    type              TEXT NOT NULL,
    original_path     TEXT NOT NULL DEFAULT '',
    new_path          TEXT NOT NULL DEFAULT '',
    backup_blob_hash  TEXT NOT NULL DEFAULT '',
    original_mode     INTEGER NOT NULL DEFAULT 0,
    original_uid      INTEGER NOT NULL DEFAULT 0,
    original_gid      INTEGER NOT NULL DEFAULT 0,
    metadata          TEXT NOT NULL DEFAULT '{}',
    created_at        TEXT NOT NULL,
    expires_at        TEXT NOT NULL,
    undone            INTEGER NOT NULL DEFAULT 0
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

CREATE TABLE IF NOT EXISTS blobs (
    blob_hash  TEXT PRIMARY KEY,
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
`
