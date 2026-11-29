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
import { TransferQueue, STATE, formatBytes as tfBytes, formatDuration } from '../core/transfer.js';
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
let transferQueue = null;
let transferContainer = null;
let uploadConflict = 'overwrite';

// Panel state (§8.2): folder tree, favorites, trash, split view, sorting and
// the list/grid view mode.
let rightDir = '';
let treeNodes = [];
let favorites = [];
let sortKey = 'name';
let sortOrder = 'asc';
let viewMode = 'list';
let lastClickedIndex = -1;
let menuPaths = [];
let currentEntries = [];
let rightEntries = [];
let expandedTree = new Set();
let dragPaths = [];
let archiveState = null;
let hoverTimer = null;

// FAVORITES_KEY persists the favorite folder list in localStorage.
const FAVORITES_KEY = 'atlas-file-favorites';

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
  uploadConflict = 'overwrite';
  transferQueue = null;
  transferContainer = container;
  destroyEditor();

  container.innerHTML = `
    <div class="cd fmanager">
      <div class="fm-head">
        <h2>${t('files.title', 'Files')}</h2>
        <div class="toolbar" style="margin: 0;">
          <button type="button" id="f-refresh" class="bt">${t('files.refresh', 'Refresh')}</button>
          <button type="button" id="f-parent" class="bt">${t('files.parent', 'Up')}</button>
          <button type="button" id="f-tree-toggle" class="bt"
            aria-expanded="true" title="${t('files.tree', 'Folder tree')}">☰</button>
          <button type="button" id="f-split-toggle" class="bt"
            aria-expanded="false" title="${t('files.split', 'Split view')}">◫</button>
          <button type="button" id="f-sort" class="bt"
            title="${t('files.sort', 'Sort')}">↕</button>
          <button type="button" id="f-view-toggle" class="bt"
            title="${t('files.viewToggle', 'List / grid view')}">▤</button>
        </div>
      </div>

      <div class="fm-body">
        <aside class="fm-side" id="f-side">
          <div class="fm-side-head">
            <span class="mo">${t('files.tree', 'Folders')}</span>
          </div>
          <div id="f-tree" class="ftree"></div>
          <div class="fm-side-head">
            <span class="mo">${t('files.favorites', 'Favorites')}</span>
          </div>
          <div id="f-favs" class="ftree"></div>
          <div class="fm-side-head">
            <span class="mo">${t('files.trash', 'Trash')}</span>
            <button type="button" id="f-trash-empty" class="bt fm-mini"
              title="${t('files.trashEmptyAction', 'Empty trash')}">🗑</button>
          </div>
          <div id="f-trash" class="ftree"></div>
        </aside>

        <div class="fm-panes">
          <section class="fm-pane" id="f-pane-l">
            <div class="crumb" id="f-crumb"></div>
            <div class="toolbar">
              <button type="button" id="f-mkdir" class="bt">${t('files.newFolder', 'New folder')}</button>
              <button type="button" id="f-create" class="bt">${t('files.create', 'Create file')}</button>
              <button type="button" id="f-upload-btn" class="bt">${t('files.upload', 'Upload')}</button>
              <input type="file" id="f-upload" multiple hidden>
              <input type="file" id="f-upload-dir" webkitdirectory multiple hidden>
              <label class="ftsel" title="${t('files.conflictPolicy', 'On existing file')}">
                <select id="f-conflict" aria-label="${t('files.conflictPolicy', 'On existing file')}">
                  <option value="overwrite">${t('files.conflictOverwrite', 'Overwrite')}</option>
                  <option value="rename">${t('files.conflictRename', 'Rename')}</option>
                  <option value="skip">${t('files.conflictSkip', 'Skip')}</option>
                </select>
              </label>
              <input type="search" id="f-search" style="min-width: 150px;"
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
              <button type="button" id="f-trash-btn" class="bt">${t('files.moveToTrash', 'Move to trash')}</button>
              <button type="button" id="f-delete" class="bt d">${t('files.delete', 'Delete')}</button>
            </div>
            <div id="f-list" class="flist"></div>
          </section>

          <section class="fm-pane" id="f-pane-r" hidden>
            <div class="crumb" id="f-crumb-r"></div>
            <div class="toolbar">
              <span class="mu" style="font-size: 12px;">${t('files.splitTarget', 'Copy/move target')}</span>
              <button type="button" id="f-copy-right" class="bt">${t('files.copyToRight', 'Copy to right')}</button>
              <button type="button" id="f-move-right" class="bt">${t('files.moveToRight', 'Move to right')}</button>
              <button type="button" id="f-split-close" class="bt">✕</button>
            </div>
            <div id="f-list-r" class="flist"></div>
          </section>
        </div>
      </div>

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

      <div id="f-transfer" class="xfer" hidden>
        <div class="xf-head">
          <span class="mo">${t('files.transfers', 'Transfers')}</span>
          <span id="f-transfer-summary" class="mu" style="font-size: 12px;"></span>
          <div class="xf-actions">
            <button type="button" id="f-transfer-cancel" class="bt">${t('files.transferCancelAll', 'Cancel all')}</button>
            <button type="button" id="f-transfer-clear" class="bt">${t('files.transferClear', 'Clear finished')}</button>
            <button type="button" id="f-transfer-toggle" class="bt" aria-expanded="true">▾</button>
          </div>
        </div>
        <div id="f-transfer-list"></div>
      </div>

      <div id="f-menu" class="fmenu" hidden></div>
      <div id="f-hover" class="fhover" hidden></div>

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
  // Cancel the running transfers so no orphaned upload sessions survive.
  if (transferQueue) {
    transferQueue.cancel();
    transferQueue = null;
  }
  transferContainer = null;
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
    archiveState = null;
    currentEntries = sortEntries(entries);
    renderCrumb(container);
    renderList(container, currentEntries, false);
    loadTree(container);
  } catch (err) {
    showError(container, err.message);
    if (box) box.innerHTML = '';
  }
}

// loadRightDir loads the second pane of the split view.
async function loadRightDir(container, path) {
  const box = container.querySelector('#f-list-r');
  try {
    const data = await api(`/api/files/list?path=${encodeURIComponent(path)}`);
    rightDir = path;
    rightEntries = sortEntries(Array.isArray(data.entries) ? data.entries : []);
    const crumb = container.querySelector('#f-crumb-r');
    if (crumb) crumb.textContent = path;
    if (box) {
      box.innerHTML = '';
      if (!rightEntries.length) {
        box.innerHTML = `<div class="mu" style="font-size: 13px;">${t('files.empty', 'This folder is empty.')}</div>`;
      } else {
        rightEntries.forEach((e) => box.appendChild(renderRow(container, e, true)));
      }
      // Dropping onto the pane itself targets the pane's directory.
      box.addEventListener('dragover', (ev) => {
        ev.preventDefault();
        ev.dataTransfer.dropEffect = 'move';
        box.classList.add('dragover');
      });
      box.addEventListener('dragleave', () => box.classList.remove('dragover'));
      box.addEventListener('drop', async (ev) => {
        box.classList.remove('dragover');
        ev.preventDefault();
        ev.stopPropagation();
        const paths = dragPaths.length ? dragPaths : Array.from(selected);
        dragPaths = [];
        if (!paths.length || !rightDir) return;
        await moveInto(container, paths, rightDir);
      });
    }
  } catch (err) {
    showError(container, err.message);
  }
}

// sortEntries orders entries by the active sort key; folders always come first.
function sortEntries(entries) {
  const list = entries.slice();
  const dirFirst = (a, b) => (a.is_dir === b.is_dir ? 0 : a.is_dir ? -1 : 1);
  const cmp = {
    name: (a, b) => String(a.name).localeCompare(String(b.name), undefined,
      { numeric: true, sensitivity: 'base' }),
    size: (a, b) => (Number(a.size) || 0) - (Number(b.size) || 0),
    mtime: (a, b) => String(a.mod_time || '').localeCompare(String(b.mod_time || '')),
    type: (a, b) => String(a.name).split('.').pop()
      .localeCompare(String(b.name).split('.').pop(), undefined, { numeric: true }),
  }[sortKey] || ((a, b) => 0);
  list.sort((a, b) => dirFirst(a, b) || cmp(a, b));
  if (sortOrder === 'desc') list.reverse();
  return list;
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

  box.classList.toggle('fgrid', viewMode === 'grid');
  for (const e of entries) {
    box.appendChild(renderRow(container, e));
  }
  updateSelBar(container);
}

function renderRow(container, e, isRight = false) {
  const row = document.createElement('div');
  row.className = `frow${viewMode === 'grid' ? ' fgrid-item' : ''}`;
  row.dataset.path = e.path;
  row.draggable = true;

  const cb = document.createElement('input');
  cb.type = 'checkbox';
  cb.checked = selected.has(e.path);
  cb.setAttribute('aria-label', e.name);
  cb.addEventListener('click', (ev) => ev.stopPropagation());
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
  nm.addEventListener('click', (ev) => {
    if (isRight) {
      // In the split view the right pane only navigates (it is the drop
      // target for copy/move), it never opens a preview.
      if (e.is_dir) loadRightDir(container, e.path);
      return;
    }
    if (ev.metaKey || ev.ctrlKey) {
      // Ctrl/Cmd click toggles a single entry in the selection.
      if (selected.has(e.path)) selected.delete(e.path);
      else selected.add(e.path);
      lastClickedIndex = currentEntries.findIndex((x) => x.path === e.path);
      refreshSelection(container);
      return;
    }
    if (ev.shiftKey && lastClickedIndex >= 0) {
      // Shift click selects the range between the anchor and this entry.
      const idx = currentEntries.findIndex((x) => x.path === e.path);
      if (idx >= 0) {
        const [from, to] = lastClickedIndex <= idx
          ? [lastClickedIndex, idx] : [idx, lastClickedIndex];
        selected = new Set(currentEntries.slice(from, to + 1).map((x) => x.path));
        refreshSelection(container);
        return;
      }
    }
    lastClickedIndex = currentEntries.findIndex((x) => x.path === e.path);
    if (e.is_dir) loadDir(container, e.path);
    else if (isArchivePath(e.path)) openArchive(container, e.path);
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

  // Right click opens the context menu for the clicked row.
  row.addEventListener('contextmenu', (ev) => {
    ev.preventDefault();
    if (!selected.has(e.path)) {
      selected = new Set([e.path]);
      refreshSelection(container);
    }
    openContextMenu(container, ev.clientX, ev.clientY, Array.from(selected));
  });

  // Drag & drop: dragging a row copies/moves it into a folder target.
  row.addEventListener('dragstart', (ev) => {
    dragPaths = selected.has(e.path) ? Array.from(selected) : [e.path];
    ev.dataTransfer.effectAllowed = 'copyMove';
    ev.dataTransfer.setData('text/plain', dragPaths.join('\n'));
  });
  row.addEventListener('dragover', (ev) => {
    if (!e.is_dir) return;
    ev.preventDefault();
    ev.dataTransfer.dropEffect = 'move';
    row.classList.add('dragover');
  });
  row.addEventListener('dragleave', () => row.classList.remove('dragover'));
  row.addEventListener('drop', async (ev) => {
    row.classList.remove('dragover');
    if (!e.is_dir) return;
    ev.preventDefault();
    ev.stopPropagation();
    const paths = dragPaths.length ? dragPaths : Array.from(selected);
    dragPaths = [];
    if (!paths.length) return;
    await moveInto(container, paths, e.path);
  });

  // Hover preview (§8.2): a small tooltip with the file metadata.
  row.addEventListener('mouseenter', (ev) => {
    clearTimeout(hoverTimer);
    hoverTimer = setTimeout(() => showHoverPreview(container, e, ev), 450);
  });
  row.addEventListener('mouseleave', () => {
    clearTimeout(hoverTimer);
    hideHoverPreview(container);
  });

  return row;
}

// refreshSelection re-syncs the checkbox states of the rendered rows.
function refreshSelection(container) {
  container.querySelectorAll('#f-list .frow, #f-list-r .frow').forEach((r) => {
    const on = selected.has(r.dataset.path);
    r.classList.toggle('sel', on);
    const cb = r.querySelector('input[type=checkbox]');
    if (cb) cb.checked = on;
  });
  updateSelBar(container);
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
// Folder tree, favorites and trash (§8.2)
// ---------------------------------------------------------------------------

// loadTree fetches the folder tree of the current root and renders it.
async function loadTree(container) {
  const box = container.querySelector('#f-tree');
  if (!box) return;
  const root = roots.find((r) => currentDir === r || currentDir.startsWith(r + '/')) || roots[0];
  if (!root) return;
  try {
    const data = await api(`/api/files/tree?path=${encodeURIComponent(root)}&depth=4`);
    treeNodes = Array.isArray(data.tree) ? data.tree : [];
    renderTree(container);
  } catch (err) {
    box.innerHTML = `<div class="mu" style="font-size: 12px;">${err.message}</div>`;
  }
}

// renderTree draws the folder tree with expandable nodes.
function renderTree(container) {
  const box = container.querySelector('#f-tree');
  if (!box) return;
  box.innerHTML = '';
  const root = roots.find((r) => currentDir === r || currentDir.startsWith(r + '/')) || roots[0];
  if (root && !treeNodes.length) {
    treeNodes = [{ name: baseName(root), path: root, is_dir: true, children: [] }];
  }
  const list = document.createElement('div');
  list.className = 'ftree-list';
  treeNodes.forEach((n) => list.appendChild(renderTreeNode(container, n, 0)));
  box.appendChild(list);
  renderFavorites(container);
  renderTrash(container);
}

// renderTreeNode renders one tree node and its children.
function renderTreeNode(container, node, depth) {
  const wrap = document.createElement('div');
  const row = document.createElement('div');
  row.className = 'ftree-row';
  row.style.paddingLeft = `${depth * 12 + 4}px`;
  if (node.path === currentDir) row.classList.add('cur');

  const caret = document.createElement('button');
  caret.type = 'button';
  caret.className = 'ftree-caret';
  const kids = node.children || [];
  caret.textContent = kids.length ? (expandedTree.has(node.path) ? '▾' : '▸') : '';
  caret.addEventListener('click', (ev) => {
    ev.stopPropagation();
    if (!kids.length) return;
    if (expandedTree.has(node.path)) expandedTree.delete(node.path);
    else expandedTree.add(node.path);
    renderTree(container);
  });

  const label = document.createElement('button');
  label.type = 'button';
  label.className = 'ftree-label';
  label.textContent = node.name || baseName(node.path);
  label.title = node.path;
  label.addEventListener('click', () => loadDir(container, node.path));

  row.append(caret, label);
  wrap.appendChild(row);

  if (kids.length && expandedTree.has(node.path)) {
    kids.forEach((k) => wrap.appendChild(renderTreeNode(container, k, depth + 1)));
  }
  return wrap;
}

// loadFavorites reads the favorite folders from localStorage.
function loadFavorites() {
  try {
    const raw = localStorage.getItem(FAVORITES_KEY);
    const parsed = raw ? JSON.parse(raw) : [];
    favorites = Array.isArray(parsed) ? parsed.filter((x) => typeof x === 'string') : [];
  } catch (err) {
    favorites = [];
  }
}

// saveFavorites persists the favorite folders.
function saveFavorites() {
  try {
    localStorage.setItem(FAVORITES_KEY, JSON.stringify(favorites));
  } catch (err) {
    // Ignore quota errors; favorites are a convenience feature.
  }
}

// renderFavorites draws the favorites list.
function renderFavorites(container) {
  const box = container.querySelector('#f-favs');
  if (!box) return;
  box.innerHTML = '';
  loadFavorites();
  if (!favorites.length) {
    const hint = document.createElement('div');
    hint.className = 'mu fm-hint';
    hint.textContent = t('files.favoritesEmpty', 'Right click a folder to pin it.');
    box.appendChild(hint);
    return;
  }
  favorites.forEach((p) => {
    const row = document.createElement('div');
    row.className = 'ftree-row';
    const label = document.createElement('button');
    label.type = 'button';
    label.className = 'ftree-label';
    label.textContent = baseName(p) || p;
    label.title = p;
    label.addEventListener('click', () => loadDir(container, p));
    const rm = document.createElement('button');
    rm.type = 'button';
    rm.className = 'ftree-caret';
    rm.textContent = '✕';
    rm.title = t('files.favoriteRemove', 'Remove from favorites');
    rm.addEventListener('click', () => {
      favorites = favorites.filter((x) => x !== p);
      saveFavorites();
      renderFavorites(container);
    });
    row.append(rm, label);
    box.appendChild(row);
  });
}

// toggleFavorite adds or removes a folder from the favorites.
function toggleFavorite(container, path) {
  loadFavorites();
  if (favorites.includes(path)) {
    favorites = favorites.filter((x) => x !== path);
  } else {
    favorites.push(path);
  }
  saveFavorites();
  renderFavorites(container);
}

// ---------------------------------------------------------------------------
// Trash (§8.2)
// ---------------------------------------------------------------------------

// renderTrash lists the entries of the trash box.
async function renderTrash(container) {
  const box = container.querySelector('#f-trash');
  if (!box) return;
  try {
    const res = await api('/api/files/trash');
    const entries = Array.isArray(res.entries) ? res.entries : [];
    box.innerHTML = '';
    if (!entries.length) {
      const hint = document.createElement('div');
      hint.className = 'mu fm-hint';
      hint.textContent = t('files.trashEmpty', 'Trash is empty.');
      box.appendChild(hint);
      return;
    }
    entries.forEach((e) => {
      const row = document.createElement('div');
      row.className = 'ftree-row';
      const label = document.createElement('button');
      label.type = 'button';
      label.className = 'ftree-label';
      label.textContent = e.name;
      label.title = e.path;
      label.addEventListener('click', () => restoreFromTrash(container, e.path));
      const rm = document.createElement('button');
      rm.type = 'button';
      rm.className = 'ftree-caret';
      rm.textContent = '🗑';
      rm.title = t('files.trashDelete', 'Delete permanently');
      rm.addEventListener('click', () => deleteForever(container, e.path));
      row.append(rm, label);
      box.appendChild(row);
    });
  } catch (err) {
    box.innerHTML = '';
  }
}

// moveToTrash moves the given paths into the trash box.
async function moveToTrash(container, paths) {
  showError(container, '');
  for (const p of paths) {
    try {
      const res = await postJSON('/api/files/trash', { path: p });
      showUndo(container, res);
    } catch (err) {
      showError(container, err.message);
      return;
    }
  }
  await loadDir(container, currentDir);
}

// restoreFromTrash moves a trashed entry back to the root folder.
async function restoreFromTrash(container, path) {
  showError(container, '');
  try {
    const res = await postJSON('/api/files/trash/restore', { path, dest: roots[0] || '' });
    showUndo(container, res);
  } catch (err) {
    showError(container, err.message);
  }
  await loadDir(container, currentDir);
}

// deleteForever removes a trashed entry permanently.
async function deleteForever(container, path) {
  showError(container, '');
  try {
    await postJSON('/api/files/delete', { path });
  } catch (err) {
    showError(container, err.message);
  }
  await loadDir(container, currentDir);
}

// emptyTrash removes every trashed entry.
async function emptyTrash(container) {
  showError(container, '');
  try {
    const res = await postJSON('/api/files/trash/empty', {});
    const n = Number(res.removed) || 0;
    showError(container, format('files.trashEmptied', { n },
      `Trash emptied (${n} items).`));
  } catch (err) {
    showError(container, err.message);
  }
  await loadDir(container, currentDir);
}

// moveInto moves the given paths into the target folder (drag & drop).
async function moveInto(container, paths, destDir) {
  showError(container, '');
  for (const p of paths) {
    if (p === destDir || p.startsWith(destDir + '/')) continue;
    try {
      await postJSON('/api/files/move', { from: p, to: joinPath(destDir, baseName(p)) });
    } catch (err) {
      showError(container, err.message);
      return;
    }
  }
  await loadDir(container, currentDir);
}

// copyToRight copies the selection into the folder of the right pane.
async function copyToRight(container) {
  const paths = selectedPaths();
  const dest = rightDir || currentDir;
  if (!paths.length || !dest) return;
  showError(container, '');
  try {
    let last = null;
    for (const p of paths) {
      last = await postJSON('/api/files/copy', { from: p, to: joinPath(dest, baseName(p)) });
    }
    showUndo(container, last);
    await loadDir(container, currentDir);
    await loadRightDir(container, dest);
  } catch (err) {
    showError(container, err.message);
  }
}

// moveToRight moves the selection into the folder of the right pane.
async function moveToRight(container) {
  const paths = selectedPaths();
  const dest = rightDir || currentDir;
  if (!paths.length || !dest) return;
  showError(container, '');
  try {
    let last = null;
    for (const p of paths) {
      last = await postJSON('/api/files/move', { from: p, to: joinPath(dest, baseName(p)) });
    }
    showUndo(container, last);
    await loadDir(container, currentDir);
    await loadRightDir(container, dest);
  } catch (err) {
    showError(container, err.message);
  }
}

// ---------------------------------------------------------------------------
// Context menu, hover preview and split view (§8.2)
// ---------------------------------------------------------------------------

// openContextMenu shows the right click menu at the given position.
function openContextMenu(container, x, y, paths) {
  const menu = container.querySelector('#f-menu');
  if (!menu) return;
  menuPaths = paths;
  const single = paths.length === 1 ? paths[0] : '';
  const items = [
    { label: t('files.open', 'Open'), act: () => {
      if (!single) return;
      const e = currentEntries.find((x) => x.path === single);
      if (e && e.is_dir) loadDir(container, single);
      else if (e) openPreview(container, single);
    }, disabled: !single },
    { label: t('files.download', 'Download'), act: () => doDownload(container) },
    { label: t('files.downloadZip', 'Download as ZIP'),
      act: () => doDownloadZip(container, paths),
      disabled: paths.length === 0 },
    { label: t('files.rename', 'Rename'), act: () => doRename(container), disabled: !single },
    { label: t('files.copy', 'Copy'), act: () => doCopy(container) },
    { label: t('files.move', 'Move'), act: () => doMove(container) },
    { label: t('files.compress', 'Compress'), act: () => doCompress(container) },
    { label: t('files.extract', 'Extract to…'), act: () => doExtract(container),
      disabled: paths.length !== 1 || !isArchivePath(single) },
    { sep: true },
    { label: t('files.favoriteAdd', 'Add to favorites'), act: () => {
      if (single) toggleFavorite(container, single);
    }, disabled: !single },
    { label: t('files.moveToTrash', 'Move to trash'), act: () => moveToTrash(container, paths) },
    { label: t('files.delete', 'Delete'), act: () => doDelete(container), danger: true },
  ];
  menu.innerHTML = '';
  items.forEach((it) => {
    if (it.sep) {
      const hr = document.createElement('div');
      hr.className = 'fmenu-sep';
      menu.appendChild(hr);
      return;
    }
    const b = document.createElement('button');
    b.type = 'button';
    b.className = `fmenu-item${it.danger ? ' d' : ''}`;
    b.textContent = it.label;
    b.disabled = !!it.disabled;
    b.addEventListener('click', () => {
      hideContextMenu(container);
      it.act();
    });
    menu.appendChild(b);
  });
  menu.hidden = false;
  // Keep the menu inside the viewport.
  const rect = menu.getBoundingClientRect();
  const maxX = window.innerWidth - rect.width - 8;
  const maxY = window.innerHeight - rect.height - 8;
  menu.style.left = `${Math.max(8, Math.min(x, maxX))}px`;
  menu.style.top = `${Math.max(8, Math.min(y, maxY))}px`;
}

// hideContextMenu closes the right click menu.
function hideContextMenu(container) {
  const menu = container.querySelector('#f-menu');
  if (menu) menu.hidden = true;
}

// showHoverPreview renders the small metadata tooltip for a row.
function showHoverPreview(container, e, ev) {
  const box = container.querySelector('#f-hover');
  if (!box) return;
  const rows = [
    [t('files.hovName', 'Name'), e.name],
    [t('files.hovType', 'Type'), e.is_dir
      ? t('files.hovFolder', 'Folder')
      : (e.name.split('.').pop() || 'file')],
    [t('files.hovSize', 'Size'), e.is_dir ? '—' : formatBytes(e.size)],
    [t('files.hovModified', 'Modified'),
      e.mod_time ? e.mod_time.replace('T', ' ').slice(0, 16) : '—'],
    [t('files.hovMode', 'Mode'), e.mode || '—'],
    [t('files.hovPath', 'Path'), e.path],
  ];
  box.innerHTML = rows.map(([k, v]) =>
    `<div class="fhrow"><span class="fhk">${escapeHTML(k)}</span>` +
    `<span class="fhv">${escapeHTML(String(v))}</span></div>`).join('');
  box.hidden = false;
  const rect = box.getBoundingClientRect();
  const x = Math.min(ev.clientX + 14, window.innerWidth - rect.width - 8);
  const y = Math.min(ev.clientY + 14, window.innerHeight - rect.height - 8);
  box.style.left = `${Math.max(8, x)}px`;
  box.style.top = `${Math.max(8, y)}px`;
}

// hideHoverPreview hides the metadata tooltip.
function hideHoverPreview(container) {
  const box = container.querySelector('#f-hover');
  if (box) box.hidden = true;
}

// escapeHTML escapes a string for safe HTML insertion.
function escapeHTML(s) {
  return String(s).replace(/[&<>"']/g, (c) => ({
    '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;',
  })[c]);
}

// isArchivePath reports whether the path looks like a supported archive.
function isArchivePath(path) {
  return /\.(zip|tar|tar\.gz|tgz|tar\.bz2|tbz2|tar\.xz|txz|gz)$/i.test(path || '');
}

// toggleSplit opens or closes the second pane.
function toggleSplit(container, on) {
  const pane = container.querySelector('#f-pane-r');
  const btn = container.querySelector('#f-split-toggle');
  if (!pane) return;
  const show = on === undefined ? pane.hidden : on;
  pane.hidden = !show;
  if (btn) btn.setAttribute('aria-expanded', String(show));
  if (show) loadRightDir(container, rightDir || currentDir);
}

// cycleSort switches the sort key and re-renders the current listing.
function cycleSort(container) {
  const keys = ['name', 'size', 'mtime', 'type'];
  const idx = keys.indexOf(sortKey);
  sortKey = keys[(idx + 1) % keys.length];
  if (idx === keys.length - 1) sortOrder = sortOrder === 'asc' ? 'desc' : 'asc';
  currentEntries = sortEntries(currentEntries);
  renderList(container, currentEntries, false);
  if (rightDir) loadRightDir(container, rightDir);
}

// toggleViewMode switches between the list and the grid layout.
function toggleViewMode(container) {
  viewMode = viewMode === 'list' ? 'grid' : 'list';
  renderList(container, currentEntries, false);
}

// ---------------------------------------------------------------------------
// Archive browsing (§8.2)
// ---------------------------------------------------------------------------

// openArchive browses the members of an archive as a virtual folder tree.
async function openArchive(container, path) {
  showError(container, '');
  try {
    const data = await api(`/api/files/archive?path=${encodeURIComponent(path)}`);
    const entries = Array.isArray(data.entries) ? data.entries : [];
    archiveState = { path, prefix: '' };
    renderArchive(container, entries);
  } catch (err) {
    showError(container, err.message);
  }
}

// renderArchive draws the archive members of the current virtual prefix.
function renderArchive(container, entries) {
  const box = container.querySelector('#f-list');
  const crumb = container.querySelector('#f-crumb');
  if (!box || !archiveState) return;
  box.innerHTML = '';
  box.classList.remove('fgrid');

  if (crumb) {
    crumb.innerHTML = '';
    const root = document.createElement('button');
    root.type = 'button';
    root.textContent = baseName(archiveState.path);
    root.addEventListener('click', () => openArchive(container, archiveState.path));
    crumb.appendChild(root);
    archiveState.prefix.split('/').filter(Boolean).forEach((part, i, arr) => {
      const sep = document.createElement('span');
      sep.className = 'sep';
      sep.textContent = '/';
      crumb.appendChild(sep);
      const b = document.createElement('button');
      b.type = 'button';
      b.textContent = part;
      b.addEventListener('click', () => {
        archiveState.prefix = arr.slice(0, i + 1).join('/') + '/';
        renderArchive(container, entries);
      });
      crumb.appendChild(b);
    });
  }

  // Show only the direct children of the current prefix.
  const prefix = archiveState.prefix;
  const children = [];
  const seen = new Set();
  for (const e of entries) {
    if (!e.name.startsWith(prefix)) continue;
    const rest = e.name.slice(prefix.length);
    if (!rest) continue;
    const slash = rest.indexOf('/');
    if (slash === -1) {
      children.push({ name: rest, path: e.name, is_dir: false, size: e.size });
      seen.add(rest);
    } else {
      const dir = rest.slice(0, slash);
      if (seen.has(dir)) continue;
      seen.add(dir);
      children.push({
        name: dir, path: `${prefix}${dir}`, is_dir: true, size: 0,
      });
    }
  }

  if (prefix) {
    const back = document.createElement('div');
    back.className = 'frow fm-back';
    back.textContent = `📁 ${t('files.archiveUp', 'Up one level')}`;
    back.addEventListener('click', () => {
      const parts = prefix.split('/').filter(Boolean);
      parts.pop();
      archiveState.prefix = parts.length ? `${parts.join('/')}/` : '';
      renderArchive(container, entries);
    });
    box.appendChild(back);
  }

  if (!children.length) {
    box.innerHTML = `<div class="mu" style="font-size: 13px;">${t('files.archiveEmpty', 'This archive is empty.')}</div>`;
    return;
  }

  children.forEach((e) => {
    const row = document.createElement('div');
    row.className = 'frow';
    row.dataset.path = e.path;
    const cb = document.createElement('input');
    cb.type = 'checkbox';
    cb.checked = selected.has(e.path);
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
      if (e.is_dir) {
        archiveState.prefix = `${e.path}/`;
        renderArchive(container, entries);
      }
    });
    const size = document.createElement('span');
    size.className = 'mu';
    size.style.fontSize = '12px';
    size.textContent = e.is_dir ? '—' : formatBytes(e.size);
    row.append(cb, ic, nm, size);
    box.appendChild(row);
  });
}

// extractSelectedMembers extracts only the selected members of the archive
// that is currently open (§8.2: seçili üyeleri çıkar).
async function extractSelectedMembers(container) {
  if (!archiveState) return;
  const members = selectedPaths().filter((p) => p.startsWith(archiveState.prefix));
  if (!members.length) return;
  const dest = window.prompt(t('files.to', 'Destination'), currentDir);
  if (dest === null) return;
  showError(container, '');
  try {
    const res = await postJSON('/api/files/archive/extract', {
      archive: archiveState.path, dest, members,
    });
    showUndo(container, res);
    await loadDir(container, currentDir);
  } catch (err) {
    showError(container, err.message);
  }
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
  if (paths.length === 0) return;
  showError(container, '');
  try {
    // Directories (and multi-selections) are streamed as a zip archive via
    // the folder endpoint; single regular files use the plain download route.
    if (paths.length > 1 || await isDirPath(paths[0])) {
      await downloadAsZip(container, paths);
      return;
    }
    const res = await fetch(`/api/files/download?path=${encodeURIComponent(paths[0])}`, {
      credentials: 'same-origin',
      headers: { 'X-CSRF-Token': csrfToken() },
    });
    if (!res.ok) {
      const data = await res.json().catch(() => ({}));
      throw new Error(data.error || `HTTP ${res.status}`);
    }
    const blob = await res.blob();
    saveBlob(blob, baseName(paths[0]));
  } catch (err) {
    showError(container, err.message);
  }
}

// isDirPath reports whether the given path is a directory. It consults the
// currently listed entries first and falls back to the stat endpoint.
async function isDirPath(path) {
  const e = currentEntries.find((x) => x.path === path);
  if (e) return !!e.is_dir;
  try {
    const res = await fetch(`/api/files/stat?path=${encodeURIComponent(path)}`, {
      credentials: 'same-origin',
      headers: { 'X-CSRF-Token': csrfToken() },
    });
    if (!res.ok) return false;
    const data = await res.json();
    return !!data.is_dir;
  } catch (err) {
    return false;
  }
}

// doDownloadZip downloads the given paths as a zip archive and reports errors
// in the file view. It is safe to call from a context menu callback.
async function doDownloadZip(container, paths) {
  if (!paths || !paths.length) return;
  showError(container, '');
  try {
    await downloadAsZip(container, paths);
  } catch (err) {
    showError(container, err.message);
  }
}

// downloadAsZip streams the given paths as a zip archive and saves it.
async function downloadAsZip(container, paths) {
  const query = paths
    .map((p) => `path=${encodeURIComponent(p)}`)
    .join('&');
  const res = await fetch(`/api/files/download/folder?${query}`, {
    credentials: 'same-origin',
    headers: { 'X-CSRF-Token': csrfToken() },
  });
  if (!res.ok) {
    const data = await res.json().catch(() => ({}));
    throw new Error(data.error || `HTTP ${res.status}`);
  }
  const blob = await res.blob();
  saveBlob(blob, zipNameFor(paths));
}

// zipNameFor derives the download name for a zipped selection, mirroring the
// server-side naming (base name of the first path plus ".zip").
function zipNameFor(paths) {
  if (!paths.length) return 'download.zip';
  const base = baseName(paths[0]);
  return (base && base !== '/' ? base : 'download') + '.zip';
}

// saveBlob triggers a browser download for the given blob.
function saveBlob(blob, name) {
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = name;
  document.body.appendChild(a);
  a.click();
  a.remove();
  URL.revokeObjectURL(url);
}

// ---------------------------------------------------------------------------
// Transfers (§8.3) — chunked upload queue with progress, speed and ETA.
// ---------------------------------------------------------------------------

// ensureQueue lazily creates the transfer queue and wires its change handler.
function ensureQueue(container) {
  transferContainer = container;
  if (transferQueue) return transferQueue;
  transferQueue = new TransferQueue({
    concurrency: 2,
    onChange: () => renderTransfers(transferContainer),
  });
  // Refresh the listing and surface the undo entry after each upload.
  transferQueue.onComplete((item, result) => {
    if (result?.reversible) {
      showUndo(transferContainer, result);
    }
    loadDir(transferContainer, currentDir);
  });
  return transferQueue;
}

// renderTransfers paints the transfer strip.
function renderTransfers(container) {
  const box = container.querySelector('#f-transfer');
  const list = container.querySelector('#f-transfer-list');
  const summary = container.querySelector('#f-transfer-summary');
  if (!box || !list || !transferQueue) return;

  const items = transferQueue.items;
  box.hidden = items.length === 0;
  list.innerHTML = '';
  if (!items.length) return;

  let active = 0;
  let done = 0;
  for (const it of items) {
    if (it.state === STATE.UPLOADING || it.state === STATE.HASHING ||
      it.state === STATE.QUEUED) active++;
    if (it.state === STATE.DONE || it.state === STATE.SKIPPED) done++;
  }
  if (summary) {
    summary.textContent = format('files.transferSummary',
      { active: active, done: done, total: items.length },
      `${active} active · ${done} done · ${items.length} total`);
  }

  for (const it of items) {
    list.appendChild(renderTransferRow(container, it));
  }
}

// renderTransferRow paints one transfer item.
function renderTransferRow(container, it) {
  const row = document.createElement('div');
  row.className = 'xf-row';
  row.dataset.state = it.state;

  const nm = document.createElement('span');
  nm.className = 'xf-name';
  nm.textContent = it.label;
  nm.title = it.relPath ? `${it.relPath}/${it.label}` : it.label;
  row.appendChild(nm);

  const bar = document.createElement('span');
  bar.className = 'xf-bar';
  const fill = document.createElement('span');
  fill.className = 'xf-fill';
  fill.style.width = `${it.percent}%`;
  bar.appendChild(fill);
  row.appendChild(bar);

  const pct = document.createElement('span');
  pct.className = 'mu fxf';
  pct.style.fontSize = '12px';
  pct.textContent = `${it.percent}%`;
  row.appendChild(pct);

  const meta = document.createElement('span');
  meta.className = 'mu fxf';
  meta.style.fontSize = '12px';
  if (it.state === STATE.ERROR) {
    meta.textContent = it.error;
  } else if (it.state === STATE.DONE) {
    meta.textContent = tfBytes(it.total);
  } else if (it.state === STATE.SKIPPED) {
    meta.textContent = t('files.transferSkipped', 'Skipped');
  } else if (it.state === STATE.CANCELLED) {
    meta.textContent = t('files.transferCancelled', 'Cancelled');
  } else if (it.state === STATE.HASHING) {
    meta.textContent = t('files.transferHashing', 'Hashing…');
  } else {
    const speed = it.speed > 0 ? `${tfBytes(it.speed)}/s` : '—';
    const eta = it.eta > 0 ? ` · ${formatDuration(it.eta)}` : '';
    meta.textContent = `${tfBytes(it.sent)} / ${tfBytes(it.total)} · ${speed}${eta}`;
  }
  row.appendChild(meta);

  if (it.state !== STATE.DONE && it.state !== STATE.ERROR &&
    it.state !== STATE.SKIPPED) {
    const cancel = document.createElement('button');
    cancel.type = 'button';
    cancel.className = 'bt xf-cancel';
    cancel.textContent = '✕';
    cancel.setAttribute('aria-label', t('files.transferCancelAll', 'Cancel'));
    cancel.addEventListener('click', () => {
      transferQueue.cancel(it);
      renderTransfers(container);
    });
    row.appendChild(cancel);
  }
  return row;
}

// startUploads queues the given files for the current directory.
function startUploads(container, files, opts = {}) {
  if (!files || !files.length) return;
  const queue = ensureQueue(container);
  queue.addMany(files, {
    dir: currentDir,
    conflict: uploadConflict,
    ...opts,
  });
  renderTransfers(container);
}

// collectDirectoryFiles walks a directory FileList and attaches the relative
// path of every file to it (folder upload support, §8.3).
async function collectDirectoryFiles(fileList) {
  const out = [];
  const entries = Array.from(fileList);
  for (const entry of entries) {
    const path = entry.webkitRelativePath || entry.name;
    out.push(Object.assign(entry, { relativePath: path }));
  }
  return out;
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

  // Panel controls (§8.2).
  on('#f-trash-btn', () => moveToTrash(container, selectedPaths()));
  on('#f-trash-empty', () => {
    if (window.confirm(t('files.trashConfirmEmpty', 'Empty the trash box?'))) {
      emptyTrash(container);
    }
  });
  on('#f-tree-toggle', () => {
    const side = container.querySelector('#f-side');
    const btn = container.querySelector('#f-tree-toggle');
    if (!side) return;
    side.hidden = !side.hidden;
    btn?.setAttribute('aria-expanded', String(!side.hidden));
  });
  on('#f-split-toggle', () => toggleSplit(container));
  on('#f-split-close', () => toggleSplit(container, false));
  on('#f-sort', () => cycleSort(container));
  on('#f-view-toggle', () => toggleViewMode(container));
  on('#f-copy-right', () => copyToRight(container));
  on('#f-move-right', () => moveToRight(container));

  // Close the context menu when clicking elsewhere or pressing Escape.
  container.addEventListener('click', (ev) => {
    const menu = container.querySelector('#f-menu');
    if (menu && !menu.hidden && !menu.contains(ev.target)) hideContextMenu(container);
  });
  document.addEventListener('keydown', (ev) => {
    if (ev.key === 'Escape') {
      hideContextMenu(container);
      hideHoverPreview(container);
    }
  });

  on('#f-undo-btn', () => {
    if (lastUndoAuditId && window.atlasOpenUndoDialog) {
      window.atlasOpenUndoDialog(lastUndoAuditId, null, () => loadDir(container, currentDir));
    }
  });

  const uploadBtn = container.querySelector('#f-upload-btn');
  const uploadInput = container.querySelector('#f-upload');
  const uploadDirInput = container.querySelector('#f-upload-dir');
  uploadBtn?.addEventListener('click', () => uploadInput?.click());
  uploadInput?.addEventListener('change', async () => {
    const files = Array.from(uploadInput.files || []);
    uploadInput.value = '';
    if (!files.length) return;
    startUploads(container, files);
  });
  // Folder upload: the picker is opened with a long press / right click on
  // the upload button (the design doc requires folder support).
  uploadBtn?.addEventListener('contextmenu', (ev) => {
    ev.preventDefault();
    uploadDirInput?.click();
  });
  uploadDirInput?.addEventListener('change', async () => {
    const files = await collectDirectoryFiles(uploadDirInput.files || []);
    uploadDirInput.value = '';
    if (!files.length) return;
    // The relative path includes the picked folder name; strip it so the
    // folder contents land directly inside the current directory.
    const first = files[0]?.relativePath || '';
    const prefix = first.includes('/') ? `${first.split('/')[0]}/` : '';
    for (const f of files) {
      f.relativePath = prefix && f.relativePath.startsWith(prefix)
        ? f.relativePath.slice(prefix.length)
        : f.relativePath;
    }
    startUploads(container, files);
  });

  const conflictSel = container.querySelector('#f-conflict');
  conflictSel?.addEventListener('change', () => {
    uploadConflict = conflictSel.value;
  });

  // Transfer strip controls.
  container.querySelector('#f-transfer-cancel')?.addEventListener('click', () => {
    if (transferQueue) {
      transferQueue.cancel();
      renderTransfers(container);
    }
  });
  container.querySelector('#f-transfer-clear')?.addEventListener('click', () => {
    if (transferQueue) {
      transferQueue.clearFinished();
      renderTransfers(container);
    }
  });
  container.querySelector('#f-transfer-toggle')?.addEventListener('click', (ev) => {
    const list = container.querySelector('#f-transfer-list');
    const btn = ev.currentTarget;
    if (!list) return;
    const collapsed = list.hidden;
    list.hidden = !collapsed;
    btn.setAttribute('aria-expanded', String(collapsed));
    btn.textContent = collapsed ? '▾' : '▸';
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
