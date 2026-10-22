// Transfer client for Atlas Panel (design doc §8.3).
// Uploads files in chunks with progress, speed and ETA, supports resume,
// SHA-256 integrity verification and overwrite/rename/skip conflict policies.
//
// Backend contract (internal/server/files_upload.go):
//   POST /api/files/upload/init     -> { id, chunk_size, received, total }
//   POST /api/files/upload/chunk?id=&offset=&length=  (raw body)
//   GET  /api/files/upload/status?id= -> { received, total, completed, missing }
//   POST /api/files/upload/complete -> { path, sha256, reversible, undo_id, audit_id }
//   POST /api/files/upload/cancel   -> { cancelled: true }

import { api, csrfToken } from './api.js';

// Default chunk size (4 MiB) — matches the backend default.
export const CHUNK_SIZE = 4 * 1024 * 1024;

// Transfer states.
export const STATE = {
  QUEUED: 'queued',
  HASHING: 'hashing',
  UPLOADING: 'uploading',
  DONE: 'done',
  ERROR: 'error',
  CANCELLED: 'cancelled',
  SKIPPED: 'skipped',
};

// TransferItem is one queued file transfer.
export class TransferItem {
  constructor(file, { dir = '', relPath = '', conflict = 'overwrite', label = '' } = {}) {
    this.file = file;
    this.dir = dir;
    this.relPath = relPath;
    this.conflict = conflict;
    this.label = label || file.name;
    this.state = STATE.QUEUED;
    this.sent = 0;
    this.total = file.size;
    this.speed = 0; // bytes/second
    this.eta = 0; // seconds
    this.error = '';
    this.result = null;
    this.startedAt = 0;
    this.finishedAt = 0;
    this.aborted = false;
    this.sessionId = '';
  }

  // percent returns the completion ratio (0..100).
  get percent() {
    if (!this.total) return this.state === STATE.DONE ? 100 : 0;
    return Math.min(100, Math.round((this.sent / this.total) * 100));
  }
}


// TransferQueue runs the uploads and tracks their progress.
export class TransferQueue {
  constructor({ concurrency = 2, onChange = () => {} } = {}) {
    this.items = [];
    this.concurrency = concurrency;
    this.onChange = onChange;
    this.completeHandler = null;
    this.running = 0;
  }

  // add queues a file for upload.
  add(file, opts = {}) {
    const item = new TransferItem(file, opts);
    this.items.push(item);
    this.onChange();
    this.pump();
    return item;
  }

  // addMany queues several files, preserving the folder structure when the
  // files come from a directory picker (relative paths).
  addMany(files, opts = {}) {
    const added = [];
    for (const f of files) {
      added.push(this.add(f, { ...opts, relPath: f.relativePath || opts.relPath || '' }));
    }
    return added;
  }

  // onComplete registers a callback fired after every successful upload.
  onComplete(fn) {
    this.completeHandler = fn;
  }

  // remove drops a finished item from the queue.
  remove(item) {
    const i = this.items.indexOf(item);
    if (i >= 0) this.items.splice(i, 1);
    this.onChange();
  }

  // cancel aborts an item (or the whole queue when no item is given).
  cancel(item) {
    const list = item ? [item] : this.items;
    for (const it of list) {
      if (it.state === STATE.DONE || it.state === STATE.ERROR) continue;
      it.aborted = true;
      it.state = STATE.CANCELLED;
      if (it.sessionId) {
        api('/api/files/upload/cancel', {
          method: 'POST',
          body: JSON.stringify({ id: it.sessionId }),
        }).catch(() => { /* the session expires on its own */ });
      }
    }
    this.onChange();
  }

  // clearFinished removes every finished item.
  clearFinished() {
    this.items = this.items.filter(
      (it) => it.state !== STATE.DONE && it.state !== STATE.ERROR &&
        it.state !== STATE.CANCELLED && it.state !== STATE.SKIPPED);
    this.onChange();
  }

  // pump starts pending uploads while a slot is free.
  pump() {
    while (this.running < this.concurrency) {
      const next = this.items.find((it) => it.state === STATE.QUEUED);
      if (!next) break;
      this.running++;
      this.upload(next)
        .catch(() => { /* the state is set inside upload() */ })
        .finally(() => {
          this.running--;
          this.pump();
        });
    }
  }

  // upload performs the whole init/chunk/complete cycle for one item.
  async upload(item) {
    item.startedAt = Date.now();
    item.state = STATE.HASHING;
    this.onChange();

    let hash = '';
    try {
      hash = await sha256Hex(item.file);
    } catch {
      // A hash failure is not fatal: the upload continues without integrity
      // verification (the backend simply skips the check).
      hash = '';
    }
    if (item.aborted) return;

    item.state = STATE.UPLOADING;
    this.onChange();

    let session;
    try {
      session = await api('/api/files/upload/init', {
        method: 'POST',
        body: JSON.stringify({
          dir: item.dir,
          name: item.file.name,
          rel_path: item.relPath,
          size: item.file.size,
          chunk_size: CHUNK_SIZE,
          sha256: hash,
          conflict: item.conflict,
        }),
      });
    } catch (err) {
      item.state = STATE.ERROR;
      item.error = err.message;
      this.onChange();
      return;
    }

    item.sessionId = session.id || '';
    const chunkSize = session.chunk_size || CHUNK_SIZE;
    item.total = item.file.size;

    // Resume: ask the server which ranges are still missing.
    let offset = 0;
    try {
      const status = await api(
        `/api/files/upload/status?id=${encodeURIComponent(item.sessionId)}`);
      const missing = Array.isArray(status.missing) ? status.missing : [];
      if (missing.length === 1 && missing[0][0] === 0) {
        offset = status.received || 0;
      }
    } catch {
      offset = 0;
    }
    item.sent = offset;
    this.onChange();

    try {
      while (offset < item.file.size) {
        if (item.aborted) return;
        const slice = item.file.slice(offset, Math.min(offset + chunkSize, item.file.size));
        const buf = await slice.arrayBuffer();
        await this.sendChunk(item, buf, offset);
        offset += buf.byteLength;
        item.sent = offset;
        this.updateSpeed(item);
        this.onChange();
      }
    } catch (err) {
      if (item.aborted) return;
      item.state = STATE.ERROR;
      item.error = err.message;
      this.onChange();
      return;
    }

    if (item.aborted) return;

    try {
      const result = await api('/api/files/upload/complete', {
        method: 'POST',
        body: JSON.stringify({ id: item.sessionId }),
      });
      item.result = result;
      item.state = result.skipped ? STATE.SKIPPED : STATE.DONE;
      item.finishedAt = Date.now();
      this.onChange();
      if (this.completeHandler) {
        try {
          this.completeHandler(item, result);
        } catch {
          /* the completion callback must never break the queue */
        }
      }
    } catch (err) {
      item.state = STATE.ERROR;
      item.error = err.message;
      this.onChange();
    }
  }

  // sendChunk uploads one raw chunk body.
  async sendChunk(item, buf, offset) {
    const url = `/api/files/upload/chunk?id=${encodeURIComponent(item.sessionId)}` +
      `&offset=${offset}&length=${buf.byteLength}`;
    const res = await fetch(url, {
      method: 'POST',
      credentials: 'same-origin',
      headers: {
        'Content-Type': 'application/octet-stream',
        'X-CSRF-Token': csrfToken(),
      },
      body: buf,
    });
    if (!res.ok) {
      const data = await res.json().catch(() => ({}));
      throw new Error(data.error || `HTTP ${res.status}`);
    }
  }

  // updateSpeed recomputes the transfer speed and the remaining time.
  updateSpeed(item) {
    const elapsed = (Date.now() - item.startedAt) / 1000;
    if (elapsed <= 0 || item.sent <= 0) return;
    item.speed = item.sent / elapsed;
    const remaining = item.total - item.sent;
    item.eta = item.speed > 0 ? Math.round(remaining / item.speed) : 0;
  }
}

// sha256Hex computes the SHA-256 of a File as a lowercase hex string.
export async function sha256Hex(file) {
  if (!globalThis.crypto?.subtle) return '';
  const buf = await file.arrayBuffer();
  const digest = await crypto.subtle.digest('SHA-256', buf);
  return Array.from(new Uint8Array(digest))
    .map((b) => b.toString(16).padStart(2, '0'))
    .join('');
}

// formatBytes renders a byte count in human readable units.
export function formatBytes(n) {
  const num = Number(n) || 0;
  if (num < 1024) return `${num} B`;
  if (num < 1024 * 1024) return `${(num / 1024).toFixed(1)} KB`;
  if (num < 1024 * 1024 * 1024) return `${(num / 1024 / 1024).toFixed(1)} MB`;
  return `${(num / 1024 / 1024 / 1024).toFixed(2)} GB`;
}

// formatDuration renders a second count as a compact duration.
export function formatDuration(seconds) {
  const s = Math.max(0, Math.round(Number(seconds) || 0));
  if (s < 60) return `${s}s`;
  const m = Math.floor(s / 60);
  if (m < 60) return `${m}m ${s % 60}s`;
  return `${Math.floor(m / 60)}h ${m % 60}m`;
}

