// Files View — Explorer-like file manager (§8.2): browse, create, edit,
// preview, copy/move/rename, permissions, archive extract and upload/download.
//
// Backend contract (internal/server/files*.go):
//   GET  /api/files/list?path=        -> { roots: [...] } | { entries: [Entry] }
//   GET  /api/files/stat?path=        -> Entry
//   GET  /api/files/read?path=        -> { content, partial, entry }
//   GET  /api/files/preview?path=     -> { kind: text|image|binary|archive, ... }
//   GET  /api/files/search?path=&q=   -> { entries: [Entry] }
//   GET  /api/files/download?path=    -> raw file bytes
//   POST /api/files/write|mkdir|rename|move|copy|delete|chmod|chown|upload
//   POST /api/files/archive/create|extract
// Mutating endpoints answer with { reversible, undo_id, audit_id }.
import { api, csrfToken } from '../core/api.js';
import { t, format } from '../core/i18n.js';
import { basicSetup } from 'codemirror';
import { EditorState } from '@codemirror/state';
import { EditorView } from '@codemirror/view';
import { html } from '@codemirror/lang-html';
import { css } from '@codemirror/lang-css';
import { javascript } from '@codemirror/lang-javascript';
import { json } from '@codemirror/lang-json';

// View state (reset on every mount).
let currentDir = '';
let roots = [];
let selected = new Set();
let editor = null;
let editingPath = '';
let lastUndoAuditId = null;

const theming = EditorView.theme({
  '&': { color: 'var(--tx)', backgroundColor: 'var(--sf2)', fontSize: '13px' },
  '.cm-content': { fontFamily: 'ui-monospace, Menlo, Consolas, monospace', padding: '10px 0' },
  '.cm-gutters': { backgroundColor: 'var(--sf)', color: 'var(--mu)', border: 'none' },
  '.cm-activeLine': { backgroundColor: 'color-mix(in srgb, var(--ac) 8%, transparent)' },
});

export async function mount(container) {
  currentDir = '';
  roots = [];
  selected = new Set();
  editingPath = '';
  lastUndoAuditId = null;
  destroyEditor();

  container.innerHTML = `
    <div class="cd">
      <div style="display: flex; align-items: center; justify-content: space-between; margin-bottom: 4px;">
        <h2 style="font-size: 18px; margin: 0;">${t('files.title', 'Files')}</h2>
        <div class="toolbar" style="margin: 0;">
          <button type="button" id="f-refresh" class="bt">${t('files.refresh', 'Refresh')}</button>
          <button type="button" id="f-parent" class="bt">${t('files.parent', 'Up')}</button>
        </div>
      </div>

      <div class="crumb" id="f-crumb"></div>

      <div class="toolbar">
        <button type="button" id="f-mkdir" class="bt">${t('files.newFolder', 'New folder')}</button>
        <button type="button" id="f-create" class="bt">${t('files.create', 'Create file')}</button>
        <button type="button" id="f-upload-btn" class="bt">${t('files.upload', 'Upload')}</button>
        <input type="file" id="f-upload" hidden>
        <input type="search" id="f-search" style="min-width: 170px;"
          placeholder="${t('files.searchPh', 'Search in this folder…')}"
          aria-label="${t('files.search', 'Search files')}">
      </div>

      <div class="toolbar" id="f-selbar" hidden>
        <button type="button" id="f-download" class="bt">${t('files.download', 'Download')}</button>
        <button type="button" id="f-rename" class="bt">${t('files.rename', 'Rename')}</button>
        <button type="button" id="f-copy" class="bt">${t('files.copy', 'Copy')}</button>
        <button type="button" id="f-move" class="bt">${t('files.move', 'Move')}</button>
        <button type="button" id="f-compress" class="bt">${t('files.compress', 'Compress')}</button>
        <button type="button" id="f-chmod" class="bt">${t('files.chmod', 'Permissions')}</button>
        <button type="button" id="f-chown" class="bt">${t('files.chown', 'Owner')}</button>
        <button type="button" id="f-extract" class="bt">${t('files.extract', 'Extract to…')}</button>
        <button type="button" id="f-delete" class="bt d">${t('files.delete', 'Delete')}</button>
      </div>

      <div id="f-list"></div>

      <div id="f-preview-wrap">
        <div class="toolbar" id="f-edit-bar" hidden>
          <button type="button" id="f-edit-open" class="bt">${t('files.edit', 'Edit')}</button>
          <button type="button" id="f-edit-save" class="bt p" hidden>${t('files.save', 'Save')}</button>
        </div>
        <div id="f-preview"></div>
        <div id="f-edit-host" class="fedit" hidden></div>
      </div>

      <div id="f-undo-bar" class="undo-bar" hidden>
        <span id="f-undo-text"></span>
        <button type="button" id="f-undo-btn" class="bt">${t('activity.undo', 'Undo')}</button>
      </div>

      <p class="error" id="f-error" hidden></p>
    </div>
  `;

  wireToolbar(container);
  await loadRoots(container);
}

export function unmount() {
  destroyEditor();
  currentDir = '';
  roots = [];
  selected = new Set();
  editingPath = '';
  lastUndoAuditId = null;
}

function destroyEditor() {
  if (editor) {
    editor.destroy();
    editor = null;
  }
}

function showError(container, msg) {
  const el = container.querySelector('#f-error');
  if (el) {
    el.textContent = msg;
    el.hidden = !msg;
  }
}

// ---------------------------------------------------------------------------
// Browsing
// ---------------------------------------------------------------------------

// loadRoots fetches the configured file roots and opens the first one.
async function loadRoots(container) {
  showError(container, '');
  try {
    const data = await api('/api/files/list');
    roots = Array.isArray(data.roots) ? data.roots : [];
    if (!roots.length) {
      renderList(container, [], true);
      return;
    }
    await loadDir(container, roots[0]);
  } catch (err) {
    showError(container, err.message);
    renderList(container, [], true);
  }
}

// loadDir lists a directory and renders it.
async function loadDir(container, path) {
  showError(container, '');
  const box = container.querySelector('#f-list');
  if (box) box.innerHTML = `<div class="mu" style="font-size: 13px;">${t('files.refresh', 'Refresh')}…</div>`;
  try {
    const data = await api(`/api/files/list?path=${encodeURIComponent(path)}`);
    const entries = Array.isArray(data.entries) ? data.entries : [];
    currentDir = path;
    selected = new Set();
    renderCrumb(container);
    renderList(container, entries, false);
  } catch (err) {
    showError(container, err.message);
    if (box) box.innerHTML = '';
  }
}

function renderCrumb(container) {
  const el = container.querySelector('#f-crumb');
  if (!el) return;
  el.innerHTML = '';
  const rootIdx = roots.findIndex((r) => currentDir === r || currentDir.startsWith(r + '/'));
  const base = rootIdx >= 0 ? roots[rootIdx] : (roots[0] || '');

  const rootBtn = document.createElement('button');
  rootBtn.type = 'button';
  rootBtn.textContent = t('files.title', 'Files');
  rootBtn.addEventListener('click', () => loadDir(container, base));
  el.appendChild(rootBtn);

  if (base && currentDir.startsWith(base)) {
    const rel = currentDir.slice(base.length).split('/').filter(Boolean);
    rel.forEach((part, i) => {
      const sep = document.createElement('span');
      sep.className = 'sep';
      sep.textContent = '/';
      el.appendChild(sep);
      const b = document.createElement('button');
      b.type = 'button';
      b.textContent = part;
      const target = base + '/' + rel.slice(0, i + 1).join('/');
      b.addEventListener('click', () => loadDir(container, target));
      el.appendChild(b);
    });
  }

  // Every configured root stays reachable from the breadcrumb.
  roots.forEach((r) => {
    if (r === base) return;
    const sep = document.createElement('span');
    sep.className = 'sep';
    sep.textContent = '·';
    el.appendChild(sep);
    const b = document.createElement('button');
    b.type = 'button';
    b.textContent = r;
    b.addEventListener('click', () => loadDir(container, r));
    el.appendChild(b);
  });
}


// ---------------------------------------------------------------------------
// Listing
// ---------------------------------------------------------------------------

// renderList paints the directory entries (or the root list).
function renderList(container, entries, isRoots) {
  const box = container.querySelector('#f-list');
  if (!box) return;
  box.innerHTML = '';

  if (isRoots) {
    if (!roots.length) {
      box.innerHTML = `<div class="mu" style="font-size: 13px;">${t('files.empty', 'This folder is empty.')}</div>`;
    } else {
      for (const r of roots) {
        const row = document.createElement('div');
        row.className = 'frow';
        const ic = document.createElement('span');
        ic.className = 'ic';
        ic.textContent = '📁';
        const nm = document.createElement('span');
        nm.className = 'nm';
        nm.textContent = r;
        nm.addEventListener('click', () => loadDir(container, r));
        row.append(ic, nm);
        box.appendChild(row);
      }
    }
    updateSelBar(container);
    return;
  }

  if (!entries.length) {
    box.innerHTML = `<div class="mu" style="font-size: 13px;">${t('files.empty', 'This folder is empty.')}</div>`;
    updateSelBar(container);
    return;
  }

  for (const e of entries) {
    box.appendChild(renderRow(container, e));
  }
  updateSelBar(container);
}

function renderRow(container, e) {
  const row = document.createElement('div');
  row.className = 'frow';
  row.dataset.path = e.path;

  const cb = document.createElement('input');
  cb.type = 'checkbox';
  cb.checked = selected.has(e.path);
  cb.setAttribute('aria-label', e.name);
  cb.addEventListener('change', () => {
    if (cb.checked) selected.add(e.path);
    else selected.delete(e.path);
    row.classList.toggle('sel', cb.checked);
    updateSelBar(container);
  });

  const ic = document.createElement('span');
  ic.className = 'ic';
  ic.textContent = e.is_dir ? '📁' : '📄';

  const nm = document.createElement('span');
  nm.className = 'nm';
  nm.textContent = e.name;
  nm.title = e.path;
  nm.addEventListener('click', () => {
    if (e.is_dir) loadDir(container, e.path);
    else openPreview(container, e.path);
  });

  const mode = document.createElement('span');
  mode.className = 'mu fmode';
  mode.style.fontSize = '12px';
  mode.textContent = e.mode;

  const size = document.createElement('span');
  size.className = 'mu';
  size.style.fontSize = '12px';
  size.textContent = e.is_dir ? '—' : formatBytes(e.size);

  const mtime = document.createElement('span');
  mtime.className = 'mu fmtime';
  mtime.style.fontSize = '12px';
  mtime.textContent = e.mod_time ? e.mod_time.replace('T', ' ').slice(0, 16) : '';

  row.append(cb, ic, nm, mode, size, mtime);
  return row;
}

function formatBytes(n) {
  const num = Number(n) || 0;
  if (num < 1024) return `${num} B`;
  if (num < 1024 * 1024) return `${(num / 1024).toFixed(1)} KB`;
  if (num < 1024 * 1024 * 1024) return `${(num / 1024 / 1024).toFixed(1)} MB`;
  return `${(num / 1024 / 1024 / 1024).toFixed(1)} GB`;
}

function updateSelBar(container) {
  const bar = container.querySelector('#f-selbar');
  if (bar) bar.hidden = selected.size === 0;
}

// selectedPaths returns the selected paths.
function selectedPaths() {
  return Array.from(selected);
}



// ---------------------------------------------------------------------------
// Preview & editing
// ---------------------------------------------------------------------------

// openPreview loads the preview of a file and shows it below the listing.
async function openPreview(container, path) {
  showError(container, '');
  const box = container.querySelector('#f-preview');
  const bar = container.querySelector('#f-edit-bar');
  const host = container.querySelector('#f-edit-host');
  destroyEditor();
  if (host) host.hidden = true;
  if (bar) bar.hidden = true;
  if (!box) return;
  box.innerHTML = `<div class="mu" style="font-size: 13px;">${t('files.refresh', 'Refresh')}…</div>`;

  try {
    const data = await api(`/api/files/preview?path=${encodeURIComponent(path)}`);
    editingPath = path;
    renderPreview(container, data, path);
  } catch (err) {
    showError(container, err.message);
    box.innerHTML = '';
  }
}

function renderPreview(container, data, path) {
  const box = container.querySelector('#f-preview');
  const bar = container.querySelector('#f-edit-bar');
  if (!box) return;
  box.innerHTML = '';

  if (data.kind === 'image') {
    const img = document.createElement('img');
    img.src = `data:image/*;base64,${data.data_base64}`;
    img.alt = path;
    box.appendChild(img);
    if (bar) bar.hidden = true;
    return;
  }

  if (data.kind === 'binary') {
    box.innerHTML = `<div class="mu" style="font-size: 13px;">${t('files.binary', 'Binary file')}</div>`;
    return;
  }

  if (data.kind === 'archive') {
    const title = document.createElement('div');
    title.className = 'mo';
    title.style.fontSize = '13px';
    title.textContent = `${t('files.previewArchive', 'Archive contents')} (${data.entries?.length || 0})`;
    box.appendChild(title);
    for (const e of data.entries || []) {
      const line = document.createElement('div');
      line.className = 'fprev';
      line.style.marginTop = '4px';
      line.textContent = e.name + (e.size ? ` — ${formatBytes(e.size)}` : '');
      box.appendChild(line);
    }
    return;
  }

  // text
  const pre = document.createElement('div');
  pre.className = 'fprev';
  pre.textContent = data.content || '';
  box.appendChild(pre);
  if (bar) bar.hidden = false;
}

// languageFor picks a CodeMirror language extension by file extension.
function languageFor(path) {
  const ext = String(path).split('.').pop().toLowerCase();
  switch (ext) {
    case 'html':
    case 'htm':
    case 'xml':
    case 'svg':
      return html();
    case 'css':
      return css();
    case 'js':
    case 'mjs':
    case 'cjs':
    case 'ts':
    case 'jsx':
    case 'tsx':
      return javascript();
    case 'json':
      return json();
    default:
      return [];
  }
}

// openEditor mounts CodeMirror for the currently previewed text file.
async function openEditor(container) {
  if (!editingPath) return;
  showError(container, '');
  const host = container.querySelector('#f-edit-host');
  const saveBtn = container.querySelector('#f-edit-save');
  if (!host) return;
  try {
    const data = await api(`/api/files/read?path=${encodeURIComponent(editingPath)}`);
    destroyEditor();
    host.innerHTML = '';
    host.hidden = false;
    editor = new EditorView({
      parent: host,
      state: EditorState.create({
        doc: data.content || '',
        extensions: [basicSetup, theming, languageFor(editingPath)],
      }),
    });
    if (saveBtn) saveBtn.hidden = false;
  } catch (err) {
    showError(container, err.message);
  }
}

// saveEditor writes the editor buffer back through the write endpoint.
async function saveEditor(container) {
  if (!editor || !editingPath) return;
  showError(container, '');
  try {
    const res = await api('/api/files/write', {
      method: 'POST',
      body: JSON.stringify({ path: editingPath, content: editor.state.doc.toString() }),
    });
    showUndo(container, res);
    await loadDir(container, currentDir);
    await openPreview(container, editingPath);
  } catch (err) {
    showError(container, err.message);
  }
}


// ---------------------------------------------------------------------------
// Mutations
// ---------------------------------------------------------------------------

// showUndo reveals the undo bar when the last action was reversible.
function showUndo(container, res) {
  const bar = container.querySelector('#f-undo-bar');
  const text = container.querySelector('#f-undo-text');
  if (!bar) return;
  if (res && res.reversible && res.audit_id) {
    lastUndoAuditId = res.audit_id;
    if (text) {
      text.textContent = format('undo.barText', { unit: t('files.title', 'Files') },
        'The last file action is reversible.');
    }
    bar.hidden = false;
  } else {
    lastUndoAuditId = null;
    bar.hidden = true;
  }
}

// postJSON sends a JSON body to a file endpoint.
async function postJSON(path, body) {
  return api(path, { method: 'POST', body: JSON.stringify(body) });
}

// joinPath concatenates a directory and a name.
function joinPath(dir, name) {
  if (!dir) return name;
  return dir.endsWith('/') ? dir + name : dir + '/' + name;
}

// baseName returns the last path segment.
function baseName(p) {
  const parts = String(p).split('/');
  return parts[parts.length - 1] || '';
}

// promptName asks for a name and returns it (null when cancelled).
function promptName(title, initial) {
  const name = window.prompt(title, initial || '');
  if (name === null) return null;
  const trimmed = name.trim();
  return trimmed === '' ? null : trimmed;
}

async function doMkdir(container) {
  const name = promptName(t('files.newFolder', 'New folder'), '');
  if (!name) return;
  showError(container, '');
  try {
    const res = await postJSON('/api/files/mkdir', { path: joinPath(currentDir, name) });
    showUndo(container, res);
    await loadDir(container, currentDir);
  } catch (err) {
    showError(container, err.message);
  }
}

async function doCreateFile(container) {
  const name = promptName(t('files.create', 'Create file'), '');
  if (!name) return;
  showError(container, '');
  try {
    const res = await postJSON('/api/files/write', { path: joinPath(currentDir, name), content: '' });
    showUndo(container, res);
    await loadDir(container, currentDir);
  } catch (err) {
    showError(container, err.message);
  }
}

async function doRename(container) {
  const paths = selectedPaths();
  if (paths.length !== 1) return;
  const old = paths[0];
  const name = promptName(t('files.newName', 'New name'), baseName(old));
  if (!name) return;
  showError(container, '');
  try {
    const res = await postJSON('/api/files/rename', { from: old, to: joinPath(currentDir, name) });
    showUndo(container, res);
    await loadDir(container, currentDir);
  } catch (err) {
    showError(container, err.message);
  }
}

async function doCopy(container) {
  const paths = selectedPaths();
  if (!paths.length) return;
  const dest = window.prompt(t('files.to', 'Destination'), currentDir);
  if (dest === null) return;
  showError(container, '');
  try {
    let last = null;
    for (const p of paths) {
      last = await postJSON('/api/files/copy', { from: p, to: joinPath(dest, baseName(p)) });
    }
    showUndo(container, last);
    await loadDir(container, currentDir);
  } catch (err) {
    showError(container, err.message);
  }
}

async function doMove(container) {
  const paths = selectedPaths();
  if (!paths.length) return;
  const dest = window.prompt(t('files.to', 'Destination'), currentDir);
  if (dest === null) return;
  showError(container, '');
  try {
    let last = null;
    for (const p of paths) {
      last = await postJSON('/api/files/move', { from: p, to: joinPath(dest, baseName(p)) });
    }
    showUndo(container, last);
    await loadDir(container, currentDir);
  } catch (err) {
    showError(container, err.message);
  }
}


async function doDelete(container) {
  const paths = selectedPaths();
  if (!paths.length) return;
  const msg = format('files.confirmDelete', { n: paths.length },
    `Delete ${paths.length} selected item(s)? Undo is available afterwards.`);
  if (!window.confirm(msg)) return;
  showError(container, '');
  try {
    let last = null;
    for (const p of paths) {
      last = await postJSON('/api/files/delete', { path: p });
    }
    showUndo(container, last);
    await loadDir(container, currentDir);
  } catch (err) {
    showError(container, err.message);
  }
}

async function doChmod(container) {
  const paths = selectedPaths();
  if (paths.length !== 1) return;
  const current = await statOf(paths[0]);
  const mode = window.prompt(t('files.mode', 'Mode (octal)'), current?.mode || '0644');
  if (mode === null) return;
  showError(container, '');
  try {
    const res = await postJSON('/api/files/chmod', { path: paths[0], mode: mode.trim() });
    showUndo(container, res);
    await loadDir(container, currentDir);
  } catch (err) {
    showError(container, err.message);
  }
}

async function doChown(container) {
  const paths = selectedPaths();
  if (paths.length !== 1) return;
  const current = await statOf(paths[0]);
  const uid = window.prompt(t('files.ownerUid', 'User ID'), String(current?.uid ?? 0));
  if (uid === null) return;
  const gid = window.prompt(t('files.ownerGid', 'Group ID'), String(current?.gid ?? 0));
  if (gid === null) return;
  showError(container, '');
  try {
    const res = await postJSON('/api/files/chown', {
      path: paths[0],
      uid: Number(uid) || 0,
      gid: Number(gid) || 0,
    });
    showUndo(container, res);
    await loadDir(container, currentDir);
  } catch (err) {
    showError(container, err.message);
  }
}

async function doCompress(container) {
  const paths = selectedPaths();
  if (!paths.length) return;
  const name = promptName(t('files.compress', 'Compress'), 'archive.zip');
  if (!name) return;
  showError(container, '');
  try {
    const res = await postJSON('/api/files/archive/create', {
      paths,
      dest: joinPath(currentDir, name),
    });
    showUndo(container, res);
    await loadDir(container, currentDir);
  } catch (err) {
    showError(container, err.message);
  }
}

async function doExtract(container) {
  const paths = selectedPaths();
  if (paths.length !== 1) return;
  const dest = window.prompt(t('files.to', 'Destination'), currentDir);
  if (dest === null) return;
  showError(container, '');
  try {
    const res = await postJSON('/api/files/archive/extract', { archive: paths[0], dest });
    showUndo(container, res);
    await loadDir(container, currentDir);
  } catch (err) {
    showError(container, err.message);
  }
}

async function doDownload(container) {
  const paths = selectedPaths();
  if (paths.length !== 1) return;
  showError(container, '');
  try {
    const res = await fetch(`/api/files/download?path=${encodeURIComponent(paths[0])}`, {
      credentials: 'same-origin',
      headers: { 'X-CSRF-Token': csrfToken() },
    });
    if (!res.ok) {
      const data = await res.json().catch(() => ({}));
      throw new Error(data.error || `HTTP ${res.status}`);
    }
    const blob = await res.blob();
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = baseName(paths[0]);
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  } catch (err) {
    showError(container, err.message);
  }
}

async function doUpload(container, file) {
  if (!file) return;
  showError(container, '');
  const fd = new FormData();
  fd.append('file', file);
  fd.append('dir', currentDir);
  try {
    const res = await api('/api/files/upload', { method: 'POST', body: fd });
    showUndo(container, res);
    await loadDir(container, currentDir);
  } catch (err) {
    showError(container, err.message);
  }
}

// statOf fetches metadata for a path (null on failure).
async function statOf(path) {
  try {
    return await api(`/api/files/stat?path=${encodeURIComponent(path)}`);
  } catch {
    return null;
  }
}

// ---------------------------------------------------------------------------
// Wiring
// ---------------------------------------------------------------------------

// wireToolbar binds the toolbar buttons of the files view.
function wireToolbar(container) {
  const on = (sel, fn) => container.querySelector(sel)?.addEventListener('click', fn);

  on('#f-refresh', () => loadDir(container, currentDir));
  on('#f-parent', () => {
    const parent = currentDir.replace(/\/+$/, '').split('/').slice(0, -1).join('/');
    if (parent) loadDir(container, parent);
  });
  on('#f-mkdir', () => doMkdir(container));
  on('#f-create', () => doCreateFile(container));
  on('#f-download', () => doDownload(container));
  on('#f-rename', () => doRename(container));
  on('#f-copy', () => doCopy(container));
  on('#f-move', () => doMove(container));
  on('#f-compress', () => doCompress(container));
  on('#f-chmod', () => doChmod(container));
  on('#f-chown', () => doChown(container));
  on('#f-extract', () => doExtract(container));
  on('#f-delete', () => doDelete(container));
  on('#f-edit-open', () => openEditor(container));
  on('#f-edit-save', () => saveEditor(container));

  on('#f-undo-btn', () => {
    if (lastUndoAuditId && window.atlasOpenUndoDialog) {
      window.atlasOpenUndoDialog(lastUndoAuditId, null, () => loadDir(container, currentDir));
    }
  });

  const uploadBtn = container.querySelector('#f-upload-btn');
  const uploadInput = container.querySelector('#f-upload');
  uploadBtn?.addEventListener('click', () => uploadInput?.click());
  uploadInput?.addEventListener('change', async () => {
    const file = uploadInput.files?.[0];
    uploadInput.value = '';
    await doUpload(container, file);
  });

  const search = container.querySelector('#f-search');
  let timer = null;
  search?.addEventListener('input', () => {
    clearTimeout(timer);
    timer = setTimeout(() => doSearch(container, search.value.trim()), 250);
  });
}

// doSearch runs a name search under the current directory.
async function doSearch(container, q) {
  showError(container, '');
  if (!q) {
    await loadDir(container, currentDir);
    return;
  }
  const box = container.querySelector('#f-list');
  try {
    const data = await api(
      `/api/files/search?path=${encodeURIComponent(currentDir)}&q=${encodeURIComponent(q)}`);
    const entries = Array.isArray(data.entries) ? data.entries : [];
    renderList(container, entries, false);
    if (box) box.dataset.search = q;
  } catch (err) {
    showError(container, err.message);
  }
}
