// Files View — Explorer & Editor with Breadcrumb Hover, Context Menu, Split View, CM6 & Media
// Backend contract: internal/server/files*.go
import { api, csrfToken } from '../core/api.js';
import { t, format, getLanguage } from '../core/i18n.js';
import { getState } from '../core/state.js';
import { isWide } from '../core/responsive.js';
import { isLightTheme, onThemeChange } from '../core/theme.js';
import { TransferQueue, STATE, formatBytes as tfBytes, formatDuration } from '../core/transfer.js';
import { basicSetup } from 'codemirror';
import { EditorState, Compartment } from '@codemirror/state';
import { EditorView } from '@codemirror/view';
import { html } from '@codemirror/lang-html';
import { css } from '@codemirror/lang-css';
import { javascript } from '@codemirror/lang-javascript';
import { json } from '@codemirror/lang-json';

// View State
let currentDir = '';
let roots = [];
let workspaceRoot = '';
let selected = new Set();
let lastUndoAuditId = null;
let transferQueue = null;
let transferContainer = null;
let uploadConflict = 'overwrite';

// Split, Tree, Editor & Tabs State
let splitActive = false;
let viewMode = localStorage.getItem('atlas-files-view-mode') || 'grid'; // 'grid' | 'list'
let editorOppositeSide = 'right'; // 'right' (Pane B yerine) veya 'left' (Pane A yerine)
let treeActive = localStorage.getItem('atlas-tree-visible') !== 'false';
let rightDir = '';
let currentEntries = [];
let rightEntries = [];
let treeNodes = [];
let favorites = [];
let sortKey = 'name';
let sortOrder = 'asc';
let lastClickedIndex = -1;

// Tabs & Editor State
let openTabs = []; // Array of file paths
let activeTab = '';
let savedTexts = new Map(); // path -> string
let editorView = null;
let editorDirty = false;
let currentPreviewData = null;
let imageZoom = 100;
let activeAudioFile = null;
let activeAudioUrl = null;

// Audio element
let audioElement = null;

const FAVORITES_KEY = 'atlas-file-favorites';

const FOLDER_SVG = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" aria-hidden="true"><path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"></path></svg>';
const FILE_SVG = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" aria-hidden="true"><path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8zM14 3v5h5"></path></svg>';

const themeCompartment = new Compartment();
let unsubscribeTheme = null;

const darkEditorTheme = EditorView.theme({
  '&': { color: 'var(--tmt)', backgroundColor: 'var(--tmb)', fontSize: '13px' },
  '.cm-content': { fontFamily: '"IBM Plex Mono", ui-monospace, Menlo, Consolas, monospace', padding: '12px 0' },
  '.cm-gutters': { backgroundColor: 'var(--sb)', color: 'var(--mu)', borderRight: '1px solid var(--bd)' },
  '.cm-activeLine': { backgroundColor: 'var(--ac-bg)' },
  '.cm-activeLineGutter': { backgroundColor: 'var(--sf2)', color: 'var(--tx)' },
}, { dark: true });

const lightEditorTheme = EditorView.theme({
  '&': { color: 'var(--tmt)', backgroundColor: 'var(--tmb)', fontSize: '13px' },
  '.cm-content': { fontFamily: '"IBM Plex Mono", ui-monospace, Menlo, Consolas, monospace', padding: '12px 0' },
  '.cm-gutters': { backgroundColor: 'var(--sb)', color: 'var(--mu)', borderRight: '1px solid var(--bd)' },
  '.cm-activeLine': { backgroundColor: 'var(--ac-bg)' },
  '.cm-activeLineGutter': { backgroundColor: 'var(--sf2)', color: 'var(--tx)' },
}, { dark: false });

function getEditorTheme(isLight) {
  return isLight ? lightEditorTheme : darkEditorTheme;
}

function applyEditorTheme(isLight) {
  if (editorView) {
    editorView.dispatch({
      effects: themeCompartment.reconfigure(getEditorTheme(isLight)),
    });
  }
}

export async function mount(container) {
  currentDir = '';
  roots = [];
  workspaceRoot = '';
  selected = new Set();
  lastUndoAuditId = null;
  transferQueue = null;
  transferContainer = container;
  openTabs = [];
  activeTab = '';
  savedTexts.clear();
  destroyEditor();
  closeAudioPlayer();

  if (!unsubscribeTheme) {
    unsubscribeTheme = onThemeChange((isLight) => {
      applyEditorTheme(isLight);
    });
  }

  container.innerHTML = `
    <div style="display: flex; flex-direction: column; gap: 0; min-height: calc(100vh - 120px); margin: -28px -32px; flex: 1;">
      <!-- Subheader: Tree & Split Toggles, Prompt -->
      <div style="display: flex; align-items: center; gap: 8px; padding: 10px 32px; border-bottom: 1px solid var(--bd); background: var(--sb); flex-wrap: wrap;">
        <button type="button" id="f-tree-toggle" class="bt sm ${treeActive ? 'on' : ''}" aria-pressed="${treeActive}">
          <svg viewBox="0 0 24 24" aria-hidden="true"><rect x="3" y="4" width="18" height="16" rx="2"></rect><path d="M9 4v16"></path></svg>
          ${t('files.folderTree', 'Folder tree')}
        </button>
        <button type="button" id="f-split-toggle" class="bt sm ${splitActive ? 'on' : ''}" aria-pressed="${splitActive}">
          <svg viewBox="0 0 24 24" aria-hidden="true"><rect x="3" y="4" width="18" height="16" rx="2"></rect><path d="M12 4v16"></path></svg>
          ${t('files.splitView', 'Split view')}
        </button>
        <div class="bt-group" style="display: inline-flex; align-items: center; border: 1px solid var(--bd); border-radius: 8px; overflow: hidden; background: var(--sf); height: 36px;">
          <button type="button" id="f-view-grid" class="bt sm ic ${viewMode === 'grid' ? 'on' : ''}" title="${t('files.gridView', 'Grid view')}" aria-label="${t('files.gridView', 'Grid view')}" style="border: none; border-radius: 0; width: 36px; height: 100%;">
            <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><rect x="3" y="3" width="7" height="7"></rect><rect x="14" y="3" width="7" height="7"></rect><rect x="14" y="14" width="7" height="7"></rect><rect x="3" y="14" width="7" height="7"></rect></svg>
          </button>
          <button type="button" id="f-view-list" class="bt sm ic ${viewMode === 'list' ? 'on' : ''}" title="${t('files.listView', 'List view')}" aria-label="${t('files.listView', 'List view')}" style="border: none; border-radius: 0; border-left: 1px solid var(--bd); width: 36px; height: 100%;">
            <svg viewBox="0 0 24 24" width="15" height="15" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><line x1="8" y1="6" x2="21" y2="6"></line><line x1="8" y1="12" x2="21" y2="12"></line><line x1="8" y1="18" x2="21" y2="18"></line><line x1="3" y1="6" x2="3.01" y2="6"></line><line x1="3" y1="12" x2="3.01" y2="12"></line><line x1="3" y1="18" x2="3.01" y2="18"></line></svg>
          </button>
        </div>
        <input type="search" id="f-search-input" class="in sm" placeholder="${t('files.searchPh', 'Search in this folder…')}" style="height: 36px; width: 180px; margin-left: 4px;">
        <button type="button" id="f-btn-upload" class="bt sm p" style="display: inline-flex; align-items: center; gap: 6px;">
          <svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4M17 8l-5-5-5 5M12 3v12"></path></svg>
          <span>${t('files.upload', 'Upload')}</span>
        </button>
        <button type="button" id="f-btn-new-folder" class="bt sm" style="display: inline-flex; align-items: center; gap: 6px;">
          <svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M12 10v6m-3-3h6M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"></path></svg>
          <span>${t('files.newFolder', 'New folder')}</span>
        </button>
        <button type="button" id="f-btn-new-file" class="bt sm" style="display: inline-flex; align-items: center; gap: 6px;">
          <svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true"><path d="M12 5v14m-7-7h14"></path></svg>
          <span>${t('files.newFile', 'New file')}</span>
        </button>
        <button type="button" class="bt sm" id="f-trash-open">${t('files.trash', 'Trash')}</button>
        <input type="file" id="f-hidden-upload" multiple hidden>
        <div style="flex: 1;"></div>
        <span class="mu" style="font-size: 13px;">${t('files.actionsPrompt', 'Hover a folder in the path to browse it · right-click a file for actions · double-click to open')}</span>
      </div>

      <!-- Main Body: Tree Sidebar + Pane A + (Pane B or Editor) -->
      <div style="display: flex; flex: 1; min-height: 0; align-items: stretch; position: relative;">
        <!-- Tree & Favorites Sidebar -->
        <nav id="f-tree-side" style="flex: 0 0 220px; box-sizing: border-box; border-right: 1px solid var(--bd); padding: 16px 12px; display: ${treeActive ? 'flex' : 'none'}; flex-direction: column; gap: 2px; font-size: 13px; background: var(--sb); overflow-y: auto;">
          <div class="lbl" style="padding: 0 8px 8px;">${t('files.favorites', 'Favorites')}</div>
          <div id="f-favs-list" style="display: flex; flex-direction: column; gap: 2px;"></div>
          <div class="lbl" style="padding: 16px 8px 8px;">${t('files.tree', 'Tree')}</div>
          <div id="f-tree-list" style="display: flex; flex-direction: column; gap: 2px;"></div>
        </nav>

        <!-- Pane A: Primary Explorer -->
        <section id="paneA" style="flex: 1 1 360px; min-width: 0; display: flex; flex-direction: column; position: relative;">
          <!-- Breadcrumbs -->
          <div class="crumbs" id="crumbsA" aria-label="Path"></div>

          <!-- Header -->
          <div class="fh" id="fhA">
            <button type="button" class="fh-btn col-name" data-sort="name">
              <span>${t('files.name', 'Name')}</span>
              <span class="sort-icon"></span>
            </button>
            <button type="button" class="fh-btn col-mod" data-sort="mod_time">
              <span>${t('files.modified', 'Modified')}</span>
              <span class="sort-icon"></span>
            </button>
            <span class="col-type">${t('files.type', 'Type')}</span>
            <button type="button" class="fh-btn col-size" data-sort="size" style="justify-content: flex-end;">
              <span>${t('files.size', 'Size')}</span>
              <span class="sort-icon"></span>
            </button>
            <span class="col-mode">${t('files.chmod', 'Permissions')}</span>
          </div>

          <!-- File List Rows -->
          <div id="rowsA" style="flex: 1; overflow-y: auto;"></div>

          <!-- Toast & Transfer Strip -->
          <div id="paneA-bottom" style="padding: 12px 20px; display: flex; flex-direction: column; gap: 10px;">
            <div id="f-undo-toast" class="toast" hidden>
              <span class="tag ok">Done</span>
              <span id="f-undo-text" style="flex: 1;"></span>
              <button type="button" id="f-undo-btn" class="bt sm">${t('activity.undo', 'Undo')}</button>
            </div>
            <div id="f-transfer-strip" class="cd" style="padding: 10px 14px; display: flex; align-items: center; gap: 12px; flex-wrap: wrap;" hidden>
              <span id="f-transfer-name" class="mono" style="font-size: 12px; flex: 0 0 140px;">transfer</span>
              <div class="bar" style="flex: 1; min-width: 80px;"><i id="f-transfer-fill" style="width: 0%;"></i></div>
              <span id="f-transfer-pct" class="mono mu" style="font-size: 12px;">0%</span>
              <button type="button" id="f-transfer-cancel" class="bt sm g">Cancel</button>
            </div>
          </div>
        </section>

        <!-- Pane B: Secondary Explorer (Split View only) -->
        <section id="paneB" style="flex: 1 1 360px; min-width: 0; border-left: 1px solid var(--bd); display: none; flex-direction: column;">
          <div class="crumbs" id="crumbsB" aria-label="Secondary Path"></div>
          <div class="fh" id="fhB">
            <button type="button" class="fh-btn col-name" data-sort="name">
              <span>${t('files.name', 'Name')}</span>
              <span class="sort-icon"></span>
            </button>
            <button type="button" class="fh-btn col-mod" data-sort="mod_time">
              <span>${t('files.modified', 'Modified')}</span>
              <span class="sort-icon"></span>
            </button>
            <span class="col-type">${t('files.type', 'Type')}</span>
            <button type="button" class="fh-btn col-size" data-sort="size" style="justify-content: flex-end;">
              <span>${t('files.size', 'Size')}</span>
              <span class="sort-icon"></span>
            </button>
            <span class="col-mode">${t('files.chmod', 'Permissions')}</span>
          </div>
          <div id="rowsB" style="flex: 1; overflow-y: auto;"></div>
        </section>

        <!-- Editor & Preview Aside -->
        <aside id="editorPane" style="flex: 0 1 560px; min-width: 0; border-left: 1px solid var(--bd); display: none; flex-direction: column; background: var(--bg);">
          <!-- Editor Tabs -->
          <div style="display: flex; align-items: stretch; border-bottom: 1px solid var(--bd); background: var(--sb);">
            <div id="ed-tabs" style="display: flex; overflow-x: auto; flex: 1; min-width: 0;"></div>
            <div style="display: flex; align-items: center; gap: 6px; padding: 0 10px;">
              <button type="button" id="ed-btn-show-folder" class="bt sm g" style="display: none;">${t('files.showFolder', 'Show folder')}</button>
              <button type="button" id="ed-btn-close-pane" class="bt sm ic g" aria-label="Hide editor">
                <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M18 6L6 18M6 6l12 12"></path></svg>
              </button>
            </div>
          </div>

          <!-- Editor Actions Bar -->
          <div id="ed-action-bar" style="display: flex; align-items: center; gap: 8px; padding: 8px 12px; border-bottom: 1px solid var(--bd); flex-wrap: wrap;">
            <button type="button" class="bt sm p" id="ed-btn-save">
              ${t('files.save', 'Save')}<span class="kbd" style="color: var(--on); border-color: rgba(6,16,31,.35);">Ctrl S</span>
            </button>
            <button type="button" class="bt sm" id="ed-btn-revert">${t('files.revert', 'Revert')}</button>
            <div style="flex: 1;"></div>
            <span id="ed-status-tag" class="tag"><span class="dot"></span><span id="ed-status-txt">No changes</span></span>
          </div>

          <!-- Dynamic Host for CM6 / Image / Video / Binary -->
          <div id="ed-content-host" style="flex: 1; display: flex; flex-direction: column; min-height: 0; overflow: hidden;"></div>

          <!-- Editor Status Footer -->
          <div id="ed-footer" style="display: flex; gap: 16px; padding: 8px 16px; border-top: 1px solid var(--bd); font: 12px 'IBM Plex Mono', monospace; color: var(--mu); flex-wrap: wrap; background: var(--sb);">
            <span id="ed-foot-lang">Plain text</span>
            <span>UTF-8</span>
            <span>LF</span>
            <span id="ed-foot-lines">—</span>
            <span id="ed-foot-chars">—</span>
            <span id="ed-foot-path" style="margin-left: auto; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; max-width: 220px;"></span>
          </div>
        </aside>

        <!-- Context Menu Host -->
        <div id="menuHost"></div>

        <!-- Transfer Drawer Host -->
        <div id="transferHost"></div>
      </div>

      <!-- Persistent Bottom Audio Player Bar -->
      <div id="playerHost"></div>

      <!-- Mobile Action Sheet -->
      <div id="mobile-sheet-scrim" class="scrim2" hidden></div>
      <div id="mobile-sheet" class="sheet" hidden></div>

      <dialog class="md" id="f-trash-dialog" aria-label="${t('files.trash', 'Trash')}" style="margin: auto; max-height: 85vh; overflow-y: auto;">
        <h2>${t('files.trash', 'Trash')}</h2>
        <p id="f-trash-destination" class="mu"></p>
        <div id="f-trash-list" aria-live="polite"></div>
        <p id="f-trash-error" class="error" role="alert" hidden></p>
        <form method="dialog" class="modal-actions"><button class="bt g">${t('common.close', 'Close')}</button></form>
      </dialog>
      <p class="error" id="f-error" style="padding: 8px 32px;" hidden></p>
    </div>
  `;

  bindEvents(container);
  loadFavorites();
  await loadRoots(container);
}

// Bind Global UI Events
function bindEvents(container) {
  container.querySelector('#f-trash-open').addEventListener('click', () => openTrash(container));

  // Tree Toggle
  container.querySelector('#f-tree-toggle')?.addEventListener('click', () => {
    treeActive = !treeActive;
    localStorage.setItem('atlas-tree-visible', String(treeActive));
    const btn = container.querySelector('#f-tree-toggle');
    const side = container.querySelector('#f-tree-side');
    if (btn) btn.classList.toggle('on', treeActive);
    if (side) side.style.display = treeActive ? 'flex' : 'none';
  });

  // Split View Toggle
  container.querySelector('#f-split-toggle')?.addEventListener('click', () => {
    splitActive = !splitActive;
    updateSplitLayout(container);
    if (splitActive && !rightDir && currentDir) {
      loadRightDir(container, currentDir);
    }
  });

  // View Mode Toggles (Grid vs List)
  const btnGrid = container.querySelector('#f-view-grid');
  const btnList = container.querySelector('#f-view-list');
  const setViewMode = (mode) => {
    viewMode = mode;
    localStorage.setItem('atlas-files-view-mode', mode);
    btnGrid?.classList.toggle('on', mode === 'grid');
    btnList?.classList.toggle('on', mode === 'list');
    renderList(container, currentEntries, false);
    if (splitActive && rightDir) {
      renderList(container, rightEntries, true);
    }
  };
  btnGrid?.addEventListener('click', () => setViewMode('grid'));
  btnList?.addEventListener('click', () => setViewMode('list'));

  // Editor Close & Show Folder
  container.querySelector('#ed-btn-close-pane')?.addEventListener('click', () => {
    closeActiveTab(container, activeTab);
  });
  container.querySelector('#ed-btn-show-folder')?.addEventListener('click', () => {
    hideEditorPane(container);
  });

  // Editor Save / Revert
  container.querySelector('#ed-btn-save')?.addEventListener('click', () => saveActiveFile(container));
  container.querySelector('#ed-btn-revert')?.addEventListener('click', () => revertActiveFile(container));

  // Search input with 250ms debounce
  let searchTimer = null;
  container.querySelector('#f-search-input')?.addEventListener('input', (e) => {
    clearTimeout(searchTimer);
    const q = e.target.value.trim();
    searchTimer = setTimeout(async () => {
      if (!q) {
        loadDir(container, currentDir);
        return;
      }
      try {
        const res = await api(`/api/files/search?path=${encodeURIComponent(currentDir)}&q=${encodeURIComponent(q)}`);
        renderList(container, res.entries || [], false);
      } catch (err) {
        showError(container, err.message);
      }
    }, 250);
  });

  // Context Menu dismiss on Esc / click outside
  document.addEventListener('keydown', (e) => {
    if (!container.querySelector('#paneA') || container.querySelector('#f-trash-dialog')?.open) return;
    if (e.key === 'Escape') closeMenu(container);
    if ((e.ctrlKey || e.metaKey) && (e.key === 's' || e.key === 'S')) {
      if (activeTab && editorView) {
        e.preventDefault();
        saveActiveFile(container);
      }
    }
    if (e.key === 'F2') {
      const paths = Array.from(selected);
      if (paths.length === 1) doRename(container, paths[0]);
    }
    if (e.key === 'Delete') {
      const paths = Array.from(selected);
      if (paths.length) doDelete(container, paths);
    }
  });

  // Empty space right-click triggers container menu
  const rowsBoxA = container.querySelector('#rowsA');
  rowsBoxA?.addEventListener('contextmenu', (e) => {
    if (!e.target.closest('.fr') && !e.target.closest('.fc')) {
      e.preventDefault();
      openContextMenu(container, e.clientX, e.clientY, null, 'A');
    }
  });
  const rowsBoxB = container.querySelector('#rowsB');
  rowsBoxB?.addEventListener('contextmenu', (e) => {
    if (!e.target.closest('.fr') && !e.target.closest('.fc')) {
      e.preventDefault();
      openContextMenu(container, e.clientX, e.clientY, null, 'B');
    }
  });

  // Action Bar Buttons: Upload, New Folder, New File
  container.querySelector('#f-btn-upload')?.addEventListener('click', () => {
    container.querySelector('#f-hidden-upload')?.click();
  });
  container.querySelector('#f-btn-new-folder')?.addEventListener('click', () => {
    doMkdir(container);
  });
  container.querySelector('#f-btn-new-file')?.addEventListener('click', () => {
    doCreateFile(container);
  });

  // File Input Change Listener for Upload
  const hiddenUpload = container.querySelector('#f-hidden-upload');
  hiddenUpload?.addEventListener('change', (e) => {
    const files = Array.from(e.target.files || []);
    if (files.length > 0) {
      startUpload(container, files);
      e.target.value = '';
    }
  });

  // Drag and drop onto File Explorer (Pane A)
  const paneA = container.querySelector('#paneA');
  ['dragenter', 'dragover'].forEach((ev) => {
    paneA?.addEventListener(ev, (e) => {
      e.preventDefault();
      paneA.style.outline = '2px dashed var(--ac)';
      paneA.style.outlineOffset = '-2px';
    });
  });
  ['dragleave', 'dragend'].forEach((ev) => {
    paneA?.addEventListener(ev, () => {
      paneA.style.outline = '';
    });
  });
  paneA?.addEventListener('drop', (e) => {
    e.preventDefault();
    paneA.style.outline = '';
    const files = Array.from(e.dataTransfer?.files || []);
    if (files.length > 0) {
      startUpload(container, files);
    }
  });

  // Mobile Sheet Scrim
  container.querySelector('#mobile-sheet-scrim')?.addEventListener('click', () => closeMobileSheet(container));

  // Undo button in toast
  container.querySelector('#f-undo-btn')?.addEventListener('click', () => {
    if (lastUndoAuditId && window.atlasOpenUndoDialog) {
      window.atlasOpenUndoDialog(lastUndoAuditId, null, () => loadDir(container, currentDir));
    }
  });
}

function updateSplitLayout(container) {
  const btnSplit = container.querySelector('#f-split-toggle');
  const paneA = container.querySelector('#paneA');
  const paneB = container.querySelector('#paneB');
  const edPane = container.querySelector('#editorPane');
  const showFolderBtn = container.querySelector('#ed-btn-show-folder');

  if (btnSplit) {
    btnSplit.classList.toggle('on', splitActive);
    btnSplit.setAttribute('aria-pressed', splitActive);
  }

  const hasEditor = openTabs.length > 0 && edPane && edPane.style.display !== 'none';

  if (splitActive) {
    if (hasEditor) {
      if (showFolderBtn) showFolderBtn.style.display = 'inline-flex';
      edPane.style.display = 'flex';
      edPane.style.flex = '1 1 360px';

      if (editorOppositeSide === 'left') {
        // Karşı taraf SOL: paneA gizlenir, editorPane solda (order: 1), paneB sağda (order: 2)
        if (paneA) paneA.style.display = 'none';
        if (paneB) {
          paneB.style.display = 'flex';
          paneB.style.order = '2';
          paneB.style.flex = '1 1 360px';
          paneB.style.borderLeft = '1px solid var(--bd)';
        }
        edPane.style.order = '1';
        edPane.style.borderLeft = 'none';
        edPane.style.borderRight = '1px solid var(--bd)';
      } else {
        // Karşı taraf SAĞ: paneB gizlenir, paneA solda (order: 1), editorPane sağda (order: 2)
        if (paneB) paneB.style.display = 'none';
        if (paneA) {
          paneA.style.display = 'flex';
          paneA.style.order = '1';
          paneA.style.flex = '1 1 360px';
        }
        edPane.style.order = '2';
        edPane.style.borderLeft = '1px solid var(--bd)';
        edPane.style.borderRight = 'none';
      }
    } else {
      // Editör yokken iki klasör listesi yan yana
      if (paneA) {
        paneA.style.display = 'flex';
        paneA.style.order = '1';
        paneA.style.flex = '1 1 360px';
      }
      if (paneB) {
        paneB.style.display = 'flex';
        paneB.style.order = '2';
        paneB.style.flex = '1 1 360px';
        paneB.style.borderLeft = '1px solid var(--bd)';
      }
      if (edPane) edPane.style.display = 'none';
      if (showFolderBtn) showFolderBtn.style.display = 'none';
    }
  } else {
    // Normal tek panel modu
    if (paneB) paneB.style.display = 'none';
    if (paneA) {
      paneA.style.display = 'flex';
      paneA.style.order = '1';
      paneA.style.flex = '1 1 360px';
    }
    if (showFolderBtn) showFolderBtn.style.display = 'none';
    if (edPane) {
      edPane.style.order = '2';
      edPane.style.flex = '0 1 560px';
      edPane.style.borderLeft = '1px solid var(--bd)';
      edPane.style.borderRight = 'none';
      edPane.style.display = hasEditor ? 'flex' : 'none';
    }
  }
}

function hideEditorPane(container) {
  const edPane = container.querySelector('#editorPane');
  if (edPane) edPane.style.display = 'none';
  updateSplitLayout(container);
}

// ---------------------------------------------------------------------------
// Roots & Directories
// ---------------------------------------------------------------------------
function isWithinRoot(path, root) {
  return typeof path === 'string' && (path === root || path.startsWith(root === '/' ? root : root + '/'));
}

function displayPath(path) {
  const username = getState().user?.username;
  return username && workspaceRoot && isWithinRoot(path, workspaceRoot)
    ? username + path.slice(workspaceRoot.length)
    : path;
}

async function loadRoots(container) {
  try {
    const data = await api('/api/files/list?path=');
    roots = Array.isArray(data.roots) ? data.roots : [];
    workspaceRoot = roots.includes(data.workspace_root) ? data.workspace_root : '';
    if (workspaceRoot) {
      await loadDir(container, workspaceRoot);
      return;
    }

    // Prioritize logged-in user's home folder
    const user = getState().user;
    let userHome = '';
    if (user && user.username) {
      userHome = user.username === 'root' ? '/root' : `/home/${user.username}`;
    }

    if (userHome && roots.some(root => isWithinRoot(userHome, root))) {
      try {
        const testHome = await api(`/api/files/list?path=${encodeURIComponent(userHome)}`);
        if (Array.isArray(testHome.entries)) {
          await loadDir(container, userHome);
          return;
        }
      } catch {
        // Fallback if home directory is not accessible
      }
    }

    if (roots.length > 0) {
      await loadDir(container, roots[0]);
    } else {
      currentDir = '/';
      await loadDir(container, '/');
    }
  } catch (err) {
    showError(container, err.message);
  }
}

async function loadDir(container, path) {
  showError(container, '');
  const rowsBox = container.querySelector('#rowsA');
  if (rowsBox) rowsBox.innerHTML = `<div class="mu" style="padding: 24px;">${t('services.refresh', 'Loading')}…</div>`;

  try {
    const data = await api(`/api/files/list?path=${encodeURIComponent(path)}`);
    currentDir = path;
    selected = new Set();
    currentEntries = sortEntries(Array.isArray(data.entries) ? data.entries : []);
    renderBreadcrumb(container, '#crumbsA', currentDir, (p) => loadDir(container, p));
    renderList(container, currentEntries, false);
    renderFavorites(container);
    loadTree(container);
  } catch (err) {
    showError(container, err.message);
  }
}

async function loadRightDir(container, path) {
  const rowsBox = container.querySelector('#rowsB');
  if (rowsBox) rowsBox.innerHTML = `<div class="mu" style="padding: 24px;">${t('services.refresh', 'Loading')}…</div>`;

  try {
    const data = await api(`/api/files/list?path=${encodeURIComponent(path)}`);
    rightDir = path;
    rightEntries = sortEntries(Array.isArray(data.entries) ? data.entries : []);
    renderBreadcrumb(container, '#crumbsB', rightDir, (p) => loadRightDir(container, p));
    renderList(container, rightEntries, true);
  } catch (err) {
    showError(container, err.message);
  }
}

function sortEntries(entries) {
  const list = entries.slice();
  const dirFirst = (a, b) => (a.is_dir === b.is_dir ? 0 : a.is_dir ? -1 : 1);
  list.sort((a, b) => dirFirst(a, b) || String(a.name).localeCompare(String(b.name), undefined, { numeric: true }));
  return list;
}

// ---------------------------------------------------------------------------
// Interactive Cascading Breadcrumbs (Flyout Menus on Folder Hover)
// ---------------------------------------------------------------------------
const breadcrumbCache = new Map();
let breadcrumbCloseTimer = null;
let activeBreadcrumbDoms = []; // array of { level, dd, targetPath }
let subOpenTimer = null;

function closeBreadcrumbsFromLevel(level) {
  activeBreadcrumbDoms = activeBreadcrumbDoms.filter((item) => {
    if (item.level >= level) {
      item.dd.remove();
      return false;
    }
    return true;
  });
}

function closeAllBreadcrumbs() {
  if (breadcrumbCloseTimer) {
    clearTimeout(breadcrumbCloseTimer);
    breadcrumbCloseTimer = null;
  }
  if (subOpenTimer) {
    clearTimeout(subOpenTimer);
    subOpenTimer = null;
  }
  closeBreadcrumbsFromLevel(0);
}

function scheduleBreadcrumbClose(delay = 250) {
  if (breadcrumbCloseTimer) clearTimeout(breadcrumbCloseTimer);
  breadcrumbCloseTimer = setTimeout(() => {
    closeAllBreadcrumbs();
  }, delay);
}

function cancelBreadcrumbClose() {
  if (breadcrumbCloseTimer) {
    clearTimeout(breadcrumbCloseTimer);
    breadcrumbCloseTimer = null;
  }
}

// Global click-outside listener
if (typeof window !== 'undefined' && !window._atlasBcGlobalListenerAttached) {
  window._atlasBcGlobalListenerAttached = true;
  document.addEventListener('pointerdown', (e) => {
    if (!e.target.closest('.dd[data-bc-level]') && !e.target.closest('.cw')) {
      closeAllBreadcrumbs();
    }
  });
}

function openBreadcrumbMenu(container, targetPath, anchorEl, level, onNavigate) {
  cancelBreadcrumbClose();
  closeBreadcrumbsFromLevel(level);

  const dd = document.createElement('div');
  dd.className = 'dd';
  dd.dataset.bcLevel = String(level);
  dd.style.position = 'fixed';
  dd.style.display = 'block';
  dd.style.zIndex = String(9000 + level);
  dd.setAttribute('role', 'menu');

  // Positioning
  const rect = anchorEl.getBoundingClientRect();
  let top, left;
  if (level === 0) {
    top = rect.bottom;
    left = rect.left;
    if (left + 240 > window.innerWidth) {
      left = Math.max(8, window.innerWidth - 248);
    }
  } else {
    top = rect.top - 4;
    left = rect.right + 2;
    if (left + 240 > window.innerWidth) {
      left = Math.max(8, rect.left - 236);
    }
  }
  if (top + 340 > window.innerHeight) {
    top = Math.max(8, window.innerHeight - 350);
  }
  dd.style.top = `${top}px`;
  dd.style.left = `${left}px`;

  document.body.appendChild(dd);
  activeBreadcrumbDoms.push({ level, dd, targetPath });

  dd.addEventListener('mouseenter', cancelBreadcrumbClose);
  dd.addEventListener('mouseleave', () => scheduleBreadcrumbClose(250));

  dd.innerHTML = '<span class="mu" style="font-size: 12px; padding: 6px 10px;">…</span>';

  const loadItems = async () => {
    try {
      let entries = breadcrumbCache.get(targetPath);
      if (!entries) {
        const res = await api(`/api/files/list?path=${encodeURIComponent(targetPath)}`);
        entries = Array.isArray(res.entries) ? res.entries : [];
        breadcrumbCache.set(targetPath, entries);
      }
      // Check if dd is still active in DOM
      if (!activeBreadcrumbDoms.some((it) => it.dd === dd)) return;

      dd.innerHTML = '';
      if (!entries.length) {
        dd.innerHTML = `<span class="mu" style="font-size: 12px; padding: 6px 10px;">${t('files.empty', 'Empty')}</span>`;
        return;
      }

      const dirs = entries.filter((x) => x.is_dir);
      const files = entries.filter((x) => !x.is_dir);

      dirs.forEach((d) => {
        const item = document.createElement('button');
        item.type = 'button';
        item.innerHTML = `${FOLDER_SVG}<span class="dd-name">${escapeHtml(d.name)}</span><span class="dd-arr">›</span>`;

        item.addEventListener('mouseenter', () => {
          cancelBreadcrumbClose();
          if (subOpenTimer) clearTimeout(subOpenTimer);
          subOpenTimer = setTimeout(() => {
            openBreadcrumbMenu(container, d.path, item, level + 1, onNavigate);
          }, 140);
        });

        item.addEventListener('mouseleave', () => {
          if (subOpenTimer) {
            clearTimeout(subOpenTimer);
            subOpenTimer = null;
          }
        });

        item.addEventListener('click', (ev) => {
          ev.stopPropagation();
          closeAllBreadcrumbs();
          onNavigate(d.path);
        });
        dd.appendChild(item);
      });

      if (dirs.length && files.length) {
        const sep = document.createElement('div');
        sep.className = 'sep';
        dd.appendChild(sep);
      }

      files.forEach((f) => {
        const item = document.createElement('button');
        item.type = 'button';
        item.innerHTML = `${FILE_SVG}<span class="dd-name">${escapeHtml(f.name)}</span>`;

        item.addEventListener('mouseenter', () => {
          cancelBreadcrumbClose();
          if (subOpenTimer) clearTimeout(subOpenTimer);
          closeBreadcrumbsFromLevel(level + 1);
        });

        item.addEventListener('click', (ev) => {
          ev.stopPropagation();
          closeAllBreadcrumbs();
          openFileItem(container, f.path);
        });
        dd.appendChild(item);
      });
    } catch {
      if (activeBreadcrumbDoms.some((it) => it.dd === dd)) {
        dd.innerHTML = '<span class="mu" style="font-size: 12px; padding: 6px 10px;">Failed to load</span>';
      }
    }
  };

  loadItems();
}

function renderBreadcrumb(container, selector, path, onNavigate) {
  const el = container.querySelector(selector);
  if (!el) return;
  el.innerHTML = '';

  let root = '/';
  for (const candidate of roots) {
    if (candidate.length > root.length && isWithinRoot(path, candidate)) {
      root = candidate;
    }
  }
  const parts = path.slice(root.length).split('/').filter(Boolean);
  const segments = [{ name: displayPath(root), target: root }];
  let accum = root === '/' ? '' : root;
  parts.forEach((p) => {
    accum += '/' + p;
    segments.push({ name: p, target: accum });
  });

  segments.forEach((seg, i) => {
    const isLast = i === segments.length - 1;
    const cw = document.createElement('div');
    cw.className = 'cw';

    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = isLast ? 'cur' : '';
    btn.textContent = seg.name;
    btn.addEventListener('click', () => {
      closeAllBreadcrumbs();
      onNavigate(seg.target);
    });
    cw.appendChild(btn);

    cw.addEventListener('mouseenter', () => {
      cancelBreadcrumbClose();
      openBreadcrumbMenu(container, seg.target, cw, 0, onNavigate);
    });
    cw.addEventListener('mouseleave', () => {
      scheduleBreadcrumbClose(250);
    });
    cw.addEventListener('focusin', () => {
      cancelBreadcrumbClose();
      openBreadcrumbMenu(container, seg.target, cw, 0, onNavigate);
    });

    el.appendChild(cw);

    if (!isLast) {
      const sep = document.createElement('i');
      sep.textContent = '›';
      el.appendChild(sep);
    }
  });
}

// ---------------------------------------------------------------------------
// File Rows, Cards & List/Grid Rendering
// ---------------------------------------------------------------------------
function getFileIcon(e) {
  if (e.is_dir) return FOLDER_SVG;
  const k = kindOf(e.path);
  if (k === 'image') return `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7"><rect x="3" y="3" width="18" height="18" rx="2"></rect><circle cx="8.5" cy="8.5" r="1.5"></circle><polyline points="21 15 16 10 5 21"></polyline></svg>`;
  if (k === 'video') return `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7"><polygon points="23 7 16 12 23 17 23 7"></polygon><rect x="1" y="5" width="15" height="14" rx="2" ry="2"></rect></svg>`;
  if (k === 'audio') return `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7"><path d="M9 18V5l12-2v13"></path><circle cx="6" cy="18" r="3"></circle><circle cx="18" cy="16" r="3"></circle></svg>`;
  if (k === 'archive') return `<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7"><polyline points="21 8 21 21 3 21 3 8"></polyline><rect x="1" y="3" width="22" height="5"></rect><line x1="10" y1="12" x2="14" y2="12"></line></svg>`;
  return FILE_SVG;
}

function renderList(container, entries, isRight = false) {
  const box = container.querySelector(isRight ? '#rowsB' : '#rowsA');
  const header = container.querySelector(isRight ? '#paneB .fh' : '#paneA .fh');
  if (!box) return;
  box.innerHTML = '';

  if (header) {
    header.style.display = viewMode === 'grid' ? 'none' : 'grid';
  }
  box.classList.toggle('f-grid', viewMode === 'grid');

  if (!entries.length) {
    box.innerHTML = `<div class="mu" style="padding: 24px;">${t('files.empty', 'This folder is empty.')}</div>`;
    return;
  }

  entries.forEach((e) => {
    if (viewMode === 'grid') {
      box.appendChild(createCard(container, e, isRight));
    } else {
      box.appendChild(createRow(container, e, isRight));
    }
  });
}

function createCard(container, e, isRight = false) {
  const card = document.createElement('button');
  card.type = 'button';
  card.className = `fc ${e.is_dir ? 'is-folder' : ''}`;
  card.dataset.path = e.path;

  const isSel = selected.has(e.path);
  if (isSel) card.classList.add('sel');

  const iconSvg = getFileIcon(e);
  const metaStr = e.is_dir ? t('files.title', 'Folder') : formatBytes(e.size);

  card.innerHTML = `
    <div class="fc-icon">
      ${iconSvg}
    </div>
    <div class="fc-name" title="${escapeHtml(e.name)}">
      ${escapeHtml(e.name)}
    </div>
    <div class="fc-meta">
      ${metaStr}
    </div>
  `;

  // Selection on click
  card.addEventListener('click', (ev) => {
    if (ev.metaKey || ev.ctrlKey) {
      if (selected.has(e.path)) selected.delete(e.path);
      else selected.add(e.path);
    } else {
      selected = new Set([e.path]);
    }
    paintSelection(container);
  });

  // Double Click opens
  card.addEventListener('dblclick', () => {
    if (e.is_dir) {
      if (isRight) loadRightDir(container, e.path);
      else loadDir(container, e.path);
    } else {
      openFileItem(container, e.path, isRight ? 'B' : 'A');
    }
  });

  // Right-click Context Menu
  card.addEventListener('contextmenu', (ev) => {
    ev.preventDefault();
    ev.stopPropagation();
    selected = new Set([e.path]);
    paintSelection(container);
    if (!isWide()) {
      openMobileSheet(container, e);
    } else {
      openContextMenu(container, ev.clientX, ev.clientY, e, isRight ? 'B' : 'A');
    }
  });

  return card;
}

function createRow(container, e, isRight = false) {
  const row = document.createElement('button');
  row.type = 'button';
  row.className = `fr ${e.is_dir ? 'is-folder' : ''}`;
  row.dataset.path = e.path;

  const isSel = selected.has(e.path);
  if (isSel) row.classList.add('sel');

  const iconSvg = getFileIcon(e);
  const modDate = e.mod_time ? new Date(e.mod_time).toLocaleDateString(getLanguage(), { month: 'short', day: 'numeric' }) : '—';
  const sizeStr = e.is_dir ? '—' : formatBytes(e.size);

  row.innerHTML = `
    <span class="fr-name-col">
      <span class="fr-icon">${iconSvg}</span>
      <span class="fr-name-txt" title="${escapeHtml(e.name)}">${escapeHtml(e.name)}</span>
    </span>
    <span class="fr-mod">${modDate}</span>
    <span class="fr-type">${t(e.is_dir ? 'files.title' : 'files.file', e.is_dir ? 'Folder' : 'File')}</span>
    <span class="fr-size" style="text-align: right;">${sizeStr}</span>
    <span class="fr-mode">${e.mode || '—'}</span>
    <button type="button" class="bt ic g btn-mobile-3dots" aria-label="Actions">⋯</button>
  `;

  // Selection on click
  row.addEventListener('click', (ev) => {
    if (ev.target.closest('.btn-mobile-3dots')) {
      ev.stopPropagation();
      openMobileSheet(container, e);
      return;
    }
    if (ev.metaKey || ev.ctrlKey) {
      if (selected.has(e.path)) selected.delete(e.path);
      else selected.add(e.path);
    } else {
      selected = new Set([e.path]);
    }
    paintSelection(container);
  });

  // Double Click opens
  row.addEventListener('dblclick', () => {
    if (e.is_dir) {
      if (isRight) loadRightDir(container, e.path);
      else loadDir(container, e.path);
    } else {
      openFileItem(container, e.path, isRight ? 'B' : 'A');
    }
  });

  // Right-click Context Menu
  row.addEventListener('contextmenu', (ev) => {
    ev.preventDefault();
    ev.stopPropagation();
    selected = new Set([e.path]);
    paintSelection(container);
    if (!isWide()) {
      openMobileSheet(container, e);
    } else {
      openContextMenu(container, ev.clientX, ev.clientY, e, isRight ? 'B' : 'A');
    }
  });

  return row;
}

function paintSelection(container) {
  container.querySelectorAll('#rowsA .fr, #rowsA .fc, #rowsB .fr, #rowsB .fc').forEach((r) => {
    const p = r.dataset.path;
    r.classList.toggle('sel', selected.has(p));
  });
}

// ---------------------------------------------------------------------------
// Context Menu & Mobile Action Sheet
// ---------------------------------------------------------------------------
function openContextMenu(container, x, y, entry, sourcePane = 'A') {
  const host = container.querySelector('#menuHost');
  if (!host) return;

  const paths = entry ? [entry.path] : Array.from(selected);
  const single = paths.length === 1 ? paths[0] : '';
  const isFile = entry && !entry.is_dir;

  const posX = Math.max(8, Math.min(x, window.innerWidth - 260));
  const posY = Math.max(8, Math.min(y, window.innerHeight - 380));

  let menuHtml = '';
  if (entry) {
    menuHtml = `
      <div class="cm" role="menu" style="position: fixed; left: ${posX}px; top: ${posY}px; z-index: 100;">
        <div class="mono mu" style="font-size: 12px; padding: 6px 10px 8px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap;">${escapeHtml(entry.name)}</div>
        <button class="mi" data-act="open">${isFile ? t('files.openInEditor', 'Open in editor') : t('files.open', 'Open')}<span>Enter</span></button>
        ${splitActive ? '<button class="mi" data-act="open-split">' + t('files.openInOtherPane', 'Open in other pane') + '</button>' : ''}
        <div class="sep"></div>
        <button class="mi" data-act="rename">${t('files.rename', 'Rename')}<span>F2</span></button>
        <button class="mi" data-act="copy">${t('files.copy', 'Copy')}<span>Ctrl C</span></button>
        <button class="mi" data-act="move">${t('files.moveTo', 'Move to…')}</button>
        <div class="sep"></div>
        <button class="mi" data-act="chmod">${t('files.permissions', 'Permissions…')}</button>
        <button class="mi" data-act="chown">${t('files.owner', 'Owner…')}</button>
        <button class="mi" data-act="compress">${t('files.compress', 'Compress')}</button>
        <button class="mi" data-act="download">${t('files.download', 'Download')}</button>
        <div class="sep"></div>
        <button class="mi d" data-act="delete">${t('files.delete', 'Delete')}<span>Del</span></button>
      </div>
    `;
  } else {
    // Blank area right-click
    menuHtml = `
      <div class="cm" role="menu" style="position: fixed; left: ${posX}px; top: ${posY}px; z-index: 100;">
        <button class="mi" data-act="new-folder">${t('files.newFolder', 'New folder')}</button>
        <button class="mi" data-act="new-file">${t('files.newFile', 'New file')}</button>
        <button class="mi" data-act="upload">${t('files.upload', 'Upload')}</button>
        <div class="sep"></div>
        <button class="mi" data-act="refresh">${t('files.refresh', 'Refresh')}</button>
      </div>
    `;
  }

  host.innerHTML = `<div id="menu-backdrop" style="position: fixed; inset: 0; z-index: 99;"></div>` + menuHtml;

  container.querySelector('#menu-backdrop')?.addEventListener('click', () => closeMenu(container));
  container.querySelector('#menu-backdrop')?.addEventListener('contextmenu', (e) => { e.preventDefault(); closeMenu(container); });

  host.querySelectorAll('.mi').forEach((btn) => {
    btn.addEventListener('click', () => {
      const act = btn.dataset.act;
      closeMenu(container);
      handleMenuAction(container, act, entry, sourcePane);
    });
  });
}

function closeMenu(container) {
  const host = container.querySelector('#menuHost');
  if (host) host.innerHTML = '';
}

function handleMenuAction(container, act, entry, sourcePane = 'A') {
  const path = entry ? entry.path : (sourcePane === 'B' ? rightDir : currentDir);
  switch (act) {
    case 'open':
      if (entry?.is_dir) {
        if (sourcePane === 'B') loadRightDir(container, path);
        else loadDir(container, path);
      } else {
        openFileItem(container, path, sourcePane);
      }
      break;
    case 'open-split':
      if (entry?.is_dir) {
        if (sourcePane === 'B') loadDir(container, path);
        else loadRightDir(container, path);
      } else {
        openFileItem(container, path, sourcePane === 'B' ? 'A' : 'B');
      }
      break;
    case 'rename':
      doRename(container, path);
      break;
    case 'copy':
      doCopy(container, [path]);
      break;
    case 'move':
      doMove(container, [path]);
      break;
    case 'chmod':
      doChmod(container, path);
      break;
    case 'chown':
      doChown(container, path);
      break;
    case 'compress':
      doCompress(container, [path]);
      break;
    case 'download':
      window.location.href = `/api/files/download?path=${encodeURIComponent(path)}`;
      break;
    case 'delete':
      doDelete(container, [path]);
      break;
    case 'new-folder':
      doMkdir(container);
      break;
    case 'new-file':
      doCreateFile(container);
      break;
    case 'upload':
      container.querySelector('#f-hidden-upload')?.click();
      break;
    case 'refresh':
      loadDir(container, currentDir);
      break;
  }
}

// Mobile Sheet Bottom Menu
function openMobileSheet(container, entry) {
  const scrim = container.querySelector('#mobile-sheet-scrim');
  const sheet = container.querySelector('#mobile-sheet');
  if (!scrim || !sheet) return;

  sheet.innerHTML = `
    <div class="grab"></div>
    <div class="mono mu" style="font-size: 12px; padding: 4px 14px 8px;">${escapeHtml(entry.name)}</div>
    <button class="si" data-act="open">${entry.is_dir ? t('files.open', 'Open') : t('files.openInEditor', 'Open in editor')}</button>
    <button class="si" data-act="rename">${t('files.rename', 'Rename')}</button>
    <button class="si" data-act="copy">${t('files.copy', 'Copy')}</button>
    <button class="si" data-act="move">${t('files.moveTo', 'Move to…')}</button>
    <button class="si" data-act="chmod">${t('files.permissions', 'Permissions…')}</button>
    <button class="si" data-act="compress">${t('files.compress', 'Compress')}</button>
    <button class="si" data-act="download">${t('files.download', 'Download')}</button>
    <button class="si d" data-act="delete">${t('files.delete', 'Delete')}</button>
  `;

  scrim.hidden = false;
  sheet.hidden = false;

  sheet.querySelectorAll('.si').forEach((b) => {
    b.addEventListener('click', () => {
      closeMobileSheet(container);
      handleMenuAction(container, b.dataset.act, entry);
    });
  });
}

function closeMobileSheet(container) {
  const scrim = container.querySelector('#mobile-sheet-scrim');
  const sheet = container.querySelector('#mobile-sheet');
  if (scrim) scrim.hidden = true;
  if (sheet) sheet.hidden = true;
}

// ---------------------------------------------------------------------------
// File Opening: Audio Player, CodeMirror 6, Image, Video, Binary
// ---------------------------------------------------------------------------
function kindOf(path) {
  const ext = String(path).split('.').pop().toLowerCase();
  if (['png', 'jpg', 'jpeg', 'gif', 'webp', 'svg'].includes(ext)) return 'image';
  if (['mp4', 'webm', 'mov', 'mkv'].includes(ext)) return 'video';
  if (['mp3', 'wav', 'ogg', 'm4a', 'flac'].includes(ext)) return 'audio';
  if (['gz', 'zip', 'tar', 'bz2', 'xz'].includes(ext)) return 'archive';
  return 'text';
}

async function openFileItem(container, path, sourcePane = 'A') {
  const kind = kindOf(path);

  // Audio files play in bottom fixed player bar!
  if (kind === 'audio') {
    playAudioFile(container, path);
    return;
  }

  // Split view'da preview tıklandığı panelin TAM KARŞISINDA açılmalı:
  // - Sol panelden (Pane A) açıldıysa -> Karşı taraf SAĞ (Pane B yerine)
  // - Sağ panelden (Pane B) açıldıysa -> Karşı taraf SOL (Pane A yerine)
  if (splitActive) {
    editorOppositeSide = (sourcePane === 'B') ? 'left' : 'right';
  } else {
    editorOppositeSide = 'right';
  }

  // Text, image, video, archive open in the editor/preview pane
  if (!openTabs.includes(path)) {
    openTabs.push(path);
  }
  activeTab = path;

  const edPane = container.querySelector('#editorPane');
  if (edPane) edPane.style.display = 'flex';
  updateSplitLayout(container);

  renderTabs(container);
  await loadTabContent(container, path);
}

function renderTabs(container) {
  const tabsBox = container.querySelector('#ed-tabs');
  if (!tabsBox) return;
  tabsBox.innerHTML = '';

  openTabs.forEach((p) => {
    const filename = p.split('/').pop();
    const isAct = p === activeTab;
    const tabEl = document.createElement('div');
    tabEl.className = `tab ${isAct ? 'on' : ''}`;

    const dirtyMark = editorDirty && isAct ? '● ' : '';
    tabEl.innerHTML = `
      <button type="button">${dirtyMark}${escapeHtml(filename)}</button>
      <button type="button" class="x" aria-label="Close tab">✕</button>
    `;

    tabEl.querySelector('button')?.addEventListener('click', () => {
      activeTab = p;
      renderTabs(container);
      loadTabContent(container, p);
    });

    tabEl.querySelector('.x')?.addEventListener('click', (ev) => {
      ev.stopPropagation();
      closeActiveTab(container, p);
    });

    tabsBox.appendChild(tabEl);
  });
}

function closeActiveTab(container, path) {
  openTabs = openTabs.filter((x) => x !== path);
  savedTexts.delete(path);
  if (activeTab === path) {
    activeTab = openTabs[0] || '';
  }
  if (!openTabs.length) {
    destroyEditor();
    hideEditorPane(container);
  } else {
    renderTabs(container);
    loadTabContent(container, activeTab);
  }
}

async function loadTabContent(container, path) {
  const host = container.querySelector('#ed-content-host');
  const actionBar = container.querySelector('#ed-action-bar');
  const footer = container.querySelector('#ed-footer');
  if (!host) return;

  destroyEditor();
  host.innerHTML = `<div class="mu" style="padding: 32px; text-align: center;">${t('services.refresh', 'Loading')}…</div>`;

  const kind = kindOf(path);
  container.querySelector('#ed-foot-path').textContent = displayPath(path);

  if (kind === 'text') {
    actionBar.style.display = 'flex';
    footer.style.display = 'flex';
    try {
      let content = savedTexts.get(path);
      if (content === undefined) {
        const res = await api(`/api/files/read?path=${encodeURIComponent(path)}`);
        content = res.content || '';
        savedTexts.set(path, content);
      }
      host.innerHTML = '';
      editorDirty = false;
      updateEditorStatus(container, false);

      editorView = new EditorView({
        parent: host,
        state: EditorState.create({
          doc: content,
          extensions: [
            basicSetup,
            themeCompartment.of(getEditorTheme(isLightTheme())),
            languageFor(path),
            EditorView.updateListener.of((update) => {
              if (update.docChanged) {
                const curText = editorView.state.doc.toString();
                editorDirty = curText !== savedTexts.get(path);
                updateEditorStatus(container, editorDirty);
                renderTabs(container);
              }
            }),
          ],
        }),
      });

      const lines = content.split('\n').length;
      container.querySelector('#ed-foot-lines').textContent = `${lines} lines`;
      container.querySelector('#ed-foot-chars').textContent = `${content.length} chars`;
      container.querySelector('#ed-foot-lang').textContent = languageNameFor(path);
    } catch (err) {
      host.innerHTML = `<div class="error" style="padding: 24px;">${escapeHtml(err.message)}</div>`;
    }
  } else if (kind === 'image') {
    actionBar.style.display = 'none';
    footer.style.display = 'flex';
    imageZoom = 100;
    try {
      const res = await api(`/api/files/preview?path=${encodeURIComponent(path)}`);
      host.innerHTML = `
        <div style="display: flex; align-items: center; gap: 6px; padding: 8px 12px; border-bottom: 1px solid var(--bd); background: var(--sb);">
          <button type="button" class="bt sm ic" id="img-zoom-out">−</button>
          <span class="mono" id="img-zoom-val" style="min-width: 56px; text-align: center; font-size: 13px;">100%</span>
          <button type="button" class="bt sm ic" id="img-zoom-in">+</button>
          <button type="button" class="bt sm" id="img-zoom-fit">Fit</button>
        </div>
        <div style="flex: 1; overflow: auto; display: flex; align-items: center; justify-content: center; padding: 24px; background: var(--tmb);">
          <img id="img-preview" src="data:image/*;base64,${res.data_base64}" alt="${escapeHtml(path)}" style="max-width: 100%; border-radius: 8px; border: 1px solid var(--bd); transition: width .12s;">
        </div>
      `;
      container.querySelector('#img-zoom-in')?.addEventListener('click', () => {
        imageZoom = Math.min(300, imageZoom + 25);
        updateImageZoom(container);
      });
      container.querySelector('#img-zoom-out')?.addEventListener('click', () => {
        imageZoom = Math.max(25, imageZoom - 25);
        updateImageZoom(container);
      });
      container.querySelector('#img-zoom-fit')?.addEventListener('click', () => {
        imageZoom = 100;
        updateImageZoom(container);
      });
      container.querySelector('#ed-foot-lang').textContent = 'Image';
      container.querySelector('#ed-foot-lines').textContent = formatBytes(res.size || 0);
      container.querySelector('#ed-foot-chars').textContent = '';
    } catch (err) {
      host.innerHTML = `<div class="error" style="padding: 24px;">${escapeHtml(err.message)}</div>`;
    }
  } else if (kind === 'video') {
    actionBar.style.display = 'none';
    footer.style.display = 'flex';
    host.innerHTML = `
      <div style="flex: 1; min-height: 400px; display: flex; align-items: center; justify-content: center; padding: 20px; background: var(--tmb);">
        <video controls style="max-width: 100%; max-height: 480px; border-radius: 10px; border: 1px solid var(--bd); background: #000;" src="/api/files/stream?path=${encodeURIComponent(path)}"></video>
      </div>
    `;
    container.querySelector('#ed-foot-lang').textContent = 'Video';
    container.querySelector('#ed-foot-lines').textContent = 'Stream';
  } else {
    // Archive or generic binary
    actionBar.style.display = 'none';
    footer.style.display = 'flex';
    host.innerHTML = `
      <div style="flex: 1; display: flex; align-items: center; justify-content: center; padding: 32px; text-align: center; background: var(--tmb); color: var(--mu);">
        <div>
          <div style="font-weight: 600; color: var(--tx); margin-bottom: 6px; font-size: 16px;">${t('files.binaryFile', 'Binary file')}</div>
          <p style="max-width: 360px;">${t('files.binaryDesc', 'This archive or binary file cannot be edited as text. Download it or extract it from the right-click menu.')}</p>
        </div>
      </div>
    `;
    container.querySelector('#ed-foot-lang').textContent = 'Binary';
  }
}

function updateImageZoom(container) {
  const val = container.querySelector('#img-zoom-val');
  const img = container.querySelector('#img-preview');
  if (val) val.textContent = `${imageZoom}%`;
  if (img) img.style.width = `${imageZoom}%`;
}

function updateEditorStatus(container, dirty) {
  const tag = container.querySelector('#ed-status-tag');
  const txt = container.querySelector('#ed-status-txt');
  const saveBtn = container.querySelector('#ed-btn-save');
  const revBtn = container.querySelector('#ed-btn-revert');

  if (saveBtn) saveBtn.disabled = !dirty;
  if (revBtn) revBtn.disabled = !dirty;

  if (dirty) {
    if (tag) tag.className = 'tag rt';
    if (txt) txt.textContent = t('files.unsaved', 'Unsaved changes');
  } else {
    if (tag) tag.className = 'tag ok';
    if (txt) txt.textContent = t('files.saved', 'Saved');
  }
}

async function saveActiveFile(container) {
  if (!editorView || !activeTab) return;
  const content = editorView.state.doc.toString();
  try {
    const res = await api('/api/files/write', {
      method: 'POST',
      body: JSON.stringify({ path: activeTab, content }),
    });
    savedTexts.set(activeTab, content);
    editorDirty = false;
    updateEditorStatus(container, false);
    renderTabs(container);
    showUndoToast(container, res, `Saved ${activeTab.split('/').pop()}`);
    loadDir(container, currentDir);
  } catch (err) {
    showError(container, err.message);
  }
}

function revertActiveFile(container) {
  if (!editorView || !activeTab) return;
  const saved = savedTexts.get(activeTab) || '';
  editorView.dispatch({
    changes: { from: 0, to: editorView.state.doc.length, insert: saved },
  });
  editorDirty = false;
  updateEditorStatus(container, false);
  renderTabs(container);
}

// ---------------------------------------------------------------------------
// Audio Player Bar
// ---------------------------------------------------------------------------
function playAudioFile(container, path) {
  activeAudioFile = path;
  const playerBox = container.querySelector('#playerHost');
  if (!playerBox) return;

  const filename = path.split('/').pop();
  activeAudioUrl = `/api/files/stream?path=${encodeURIComponent(path)}`;

  playerBox.innerHTML = `
    <div role="region" aria-label="${t('files.audioPlayer', 'Audio player')}" style="display: flex; align-items: center; gap: 16px; padding: 10px 32px; border-top: 1px solid var(--bd); background: var(--sb); flex-wrap: wrap;">
      <button type="button" class="bt ic p" id="player-toggle" aria-label="Play or pause" style="border-radius: 50%;">
        <svg viewBox="0 0 24 24" width="18" height="18" fill="currentColor" stroke="none" aria-hidden="true"><path d="M8 5v14l11-7z"></path></svg>
      </button>
      <div style="min-width: 170px;">
        <div class="mono" style="font-size: 13px; font-weight: 500;">${escapeHtml(filename)}</div>
        <div class="mu" style="font-size: 12px;">Audio</div>
      </div>
      <span class="mono mu" id="player-time-cur" style="font-size: 12px;">00:00</span>
      <div class="bar" id="player-seek" style="flex: 1; min-width: 160px; cursor: pointer;">
        <i id="player-seek-fill" style="width: 0%;"></i>
      </div>
      <span class="mono mu" id="player-time-total" style="font-size: 12px;">--:--</span>
      <button type="button" class="bt sm ic g" id="player-close" aria-label="Close player">✕</button>
      <audio id="active-audio-el" src="${activeAudioUrl}"></audio>
    </div>
  `;

  audioElement = container.querySelector('#active-audio-el');
  const toggleBtn = container.querySelector('#player-toggle');
  const curTimeEl = container.querySelector('#player-time-cur');
  const totalTimeEl = container.querySelector('#player-time-total');
  const fillBar = container.querySelector('#player-seek-fill');
  const seekBar = container.querySelector('#player-seek');

  audioElement?.addEventListener('loadedmetadata', () => {
    totalTimeEl.textContent = formatSec(audioElement.duration);
  });

  audioElement?.addEventListener('timeupdate', () => {
    if (!audioElement.duration) return;
    const pct = (audioElement.currentTime / audioElement.duration) * 100;
    fillBar.style.width = `${pct}%`;
    curTimeEl.textContent = formatSec(audioElement.currentTime);
  });

  audioElement?.addEventListener('ended', () => {
    toggleBtn.innerHTML = '<svg viewBox="0 0 24 24" width="18" height="18" fill="currentColor" stroke="none"><path d="M8 5v14l11-7z"></path></svg>';
  });

  toggleBtn?.addEventListener('click', () => {
    if (audioElement.paused) {
      audioElement.play();
      toggleBtn.innerHTML = '<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2"><path d="M8 5v14M16 5v14"></path></svg>';
    } else {
      audioElement.pause();
      toggleBtn.innerHTML = '<svg viewBox="0 0 24 24" width="18" height="18" fill="currentColor" stroke="none"><path d="M8 5v14l11-7z"></path></svg>';
    }
  });

  seekBar?.addEventListener('click', (ev) => {
    const rect = seekBar.getBoundingClientRect();
    const ratio = Math.max(0, Math.min(1, (ev.clientX - rect.left) / rect.width));
    if (audioElement.duration) {
      audioElement.currentTime = ratio * audioElement.duration;
    }
  });

  container.querySelector('#player-close')?.addEventListener('click', () => {
    closeAudioPlayer();
    playerBox.innerHTML = '';
  });

  audioElement.play().catch(() => {});
  toggleBtn.innerHTML = '<svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="2"><path d="M8 5v14M16 5v14"></path></svg>';
}

function formatSec(s) {
  if (!Number.isFinite(s)) return '--:--';
  const m = Math.floor(s / 60);
  const sec = Math.floor(s % 60);
  return `${m < 10 ? '0' + m : m}:${sec < 10 ? '0' + sec : sec}`;
}

function closeAudioPlayer() {
  if (audioElement) {
    audioElement.pause();
    audioElement.src = '';
    audioElement = null;
  }
}

// ---------------------------------------------------------------------------
// File Mutations: Mkdir, Create, Rename, Copy, Move, Delete, Permissions
// ---------------------------------------------------------------------------
async function doMkdir(container) {
  const name = window.prompt(t('files.newFolder', 'New folder'));
  if (!name || !name.trim()) return;
  try {
    const res = await api('/api/files/mkdir', {
      method: 'POST',
      body: JSON.stringify({ path: currentDir.endsWith('/') ? currentDir + name.trim() : currentDir + '/' + name.trim() }),
    });
    showUndoToast(container, res, `Created folder ${name}`);
    loadDir(container, currentDir);
  } catch (err) {
    showError(container, err.message);
  }
}

async function doCreateFile(container) {
  const name = window.prompt(t('files.newFile', 'New file'));
  if (!name || !name.trim()) return;
  try {
    const res = await api('/api/files/write', {
      method: 'POST',
      body: JSON.stringify({
        path: currentDir.endsWith('/') ? currentDir + name.trim() : currentDir + '/' + name.trim(),
        content: '',
      }),
    });
    showUndoToast(container, res, `Created file ${name}`);
    loadDir(container, currentDir);
  } catch (err) {
    showError(container, err.message);
  }
}

async function doRename(container, path) {
  const oldName = path.split('/').pop();
  const newName = window.prompt(t('files.newName', 'New name'), oldName);
  if (!newName || newName.trim() === oldName) return;
  const dir = path.substring(0, path.lastIndexOf('/'));
  const target = dir ? `${dir}/${newName.trim()}` : newName.trim();
  try {
    const res = await api('/api/files/rename', {
      method: 'POST',
      body: JSON.stringify({ from: path, to: target }),
    });
    showUndoToast(container, res, `Renamed ${oldName} → ${newName.trim()}`);
    loadDir(container, currentDir);
  } catch (err) {
    showError(container, err.message);
  }
}

async function doCopy(container, paths) {
  const dest = window.prompt(t('files.to', 'Destination'), currentDir);
  if (!dest) return;
  try {
    let last = null;
    for (const p of paths) {
      const name = p.split('/').pop();
      last = await api('/api/files/copy', {
        method: 'POST',
        body: JSON.stringify({ from: p, to: dest.endsWith('/') ? dest + name : dest + '/' + name }),
      });
    }
    showUndoToast(container, last, `Copied ${paths.length} item(s)`);
    loadDir(container, currentDir);
  } catch (err) {
    showError(container, err.message);
  }
}

async function doMove(container, paths) {
  const dest = window.prompt(t('files.to', 'Destination'), currentDir);
  if (!dest) return;
  try {
    let last = null;
    for (const p of paths) {
      const name = p.split('/').pop();
      last = await api('/api/files/move', {
        method: 'POST',
        body: JSON.stringify({ from: p, to: dest.endsWith('/') ? dest + name : dest + '/' + name }),
      });
    }
    showUndoToast(container, last, `Moved ${paths.length} item(s)`);
    loadDir(container, currentDir);
  } catch (err) {
    showError(container, err.message);
  }
}

async function doDelete(container, paths) {
  const msg = format('files.confirmDelete', { n: paths.length }, `Move ${paths.length} selected item(s) to trash?`);
  if (!window.confirm(msg)) return;
  let last = null;
  let moved = 0;
  let failure = '';
  for (const path of paths) {
    try {
      last = await api('/api/files/trash', {
        method: 'POST',
        body: JSON.stringify({ path }),
      });
      moved += 1;
    } catch (err) {
      failure = err.message;
      break;
    }
  }
  if (moved) {
    showUndoToast(container, last, format('files.movedToTrash', { n: moved }, `Moved ${moved} item(s) to trash`));
    await loadDir(container, currentDir);
    if (splitActive && rightDir) await loadRightDir(container, rightDir);
  }
  if (failure) showError(container, failure);
}

async function openTrash(container) {
  const dialog = container.querySelector('#f-trash-dialog');
  const list = dialog.querySelector('#f-trash-list');
  const error = dialog.querySelector('#f-trash-error');
  const dest = currentDir || roots[0];
  const destLabel = displayPath(dest) || '—';
  dialog.querySelector('#f-trash-destination').textContent =
    format('files.trashRestoreTo', { path: destLabel }, `Restore to ${destLabel}`);
  if (!dialog.open) dialog.showModal();
  list.textContent = t('common.loading', 'Loading…');
  error.hidden = true;

  try {
    const { entries } = await api('/api/files/trash');
    list.replaceChildren();
    if (!entries?.length) {
      list.textContent = t('files.trashEmpty', 'Trash is empty.');
      return;
    }
    for (const entry of entries) {
      const row = document.createElement('div');
      row.className = 'row';
      const name = document.createElement('span');
      name.textContent = entry.name;
      name.style.flex = '1';
      const restore = document.createElement('button');
      restore.type = 'button';
      restore.className = 'bt sm';
      restore.textContent = t('files.trashRestore', 'Restore');
      restore.disabled = !dest;
      restore.addEventListener('click', async () => {
        restore.disabled = true;
        try {
          await api('/api/files/trash/restore', {
            method: 'POST',
            body: JSON.stringify({ path: entry.path, dest }),
          });
          row.remove();
          if (!list.childElementCount) list.textContent = t('files.trashEmpty', 'Trash is empty.');
          await loadDir(container, currentDir);
          if (splitActive && rightDir) await loadRightDir(container, rightDir);
        } catch (err) {
          error.textContent = err.message;
          error.hidden = false;
          restore.disabled = false;
        }
      });
      row.append(name, restore);
      list.append(row);
    }
  } catch (err) {
    list.replaceChildren();
    error.textContent = err.message;
    error.hidden = false;
  }
}

async function doChmod(container, path) {
  const modeStr = window.prompt(t('files.mode', 'Mode (octal, e.g. 0644)'), '0644');
  if (!modeStr) return;
  const mode = parseInt(modeStr, 8);
  if (isNaN(mode)) {
    alert('Invalid octal mode');
    return;
  }
  try {
    const res = await api('/api/files/chmod', {
      method: 'POST',
      body: JSON.stringify({ path, mode }),
    });
    showUndoToast(container, res, `Changed permissions on ${path.split('/').pop()}`);
    loadDir(container, currentDir);
  } catch (err) {
    showError(container, err.message);
  }
}

async function doChown(container, path) {
  const uidStr = window.prompt(t('files.ownerUid', 'User ID (UID)'), '1000');
  if (uidStr === null) return;
  const gidStr = window.prompt(t('files.ownerGid', 'Group ID (GID)'), '1000');
  if (gidStr === null) return;
  const uid = parseInt(uidStr, 10);
  const gid = parseInt(gidStr, 10);
  try {
    const res = await api('/api/files/chown', {
      method: 'POST',
      body: JSON.stringify({ path, uid, gid }),
    });
    showUndoToast(container, res, `Changed owner on ${path.split('/').pop()}`);
    loadDir(container, currentDir);
  } catch (err) {
    showError(container, err.message);
  }
}

async function doCompress(container, paths) {
  const outName = window.prompt('Archive name (e.g. backup.tar.gz)', 'archive.tar.gz');
  if (!outName) return;
  const dest = currentDir.endsWith('/') ? currentDir + outName : currentDir + '/' + outName;
  try {
    const res = await api('/api/files/archive/create', {
      method: 'POST',
      body: JSON.stringify({ sources: paths, destination: dest }),
    });
    showUndoToast(container, res, `Created archive ${outName}`);
    loadDir(container, currentDir);
  } catch (err) {
    showError(container, err.message);
  }
}

function showUndoToast(container, res, textMsg) {
  const toast = container.querySelector('#f-undo-toast');
  const txt = container.querySelector('#f-undo-text');
  if (!toast || !txt) return;
  if (res && res.reversible && res.audit_id) {
    lastUndoAuditId = res.audit_id;
    txt.textContent = textMsg || 'Action complete.';
    toast.hidden = false;
  } else {
    lastUndoAuditId = null;
    toast.hidden = true;
  }
}

// ---------------------------------------------------------------------------
// Tree & Favorites
// ---------------------------------------------------------------------------
async function loadTree(container) {
  const treeBox = container.querySelector('#f-tree-list');
  if (!treeBox) return;

  try {
    const treePath = roots[0] || '/';
    const res = await api(`/api/files/tree?path=${encodeURIComponent(treePath)}&depth=2`);
    treeBox.innerHTML = '';
    const rootNodes = Array.isArray(res.tree) ? res.tree : (Array.isArray(res.nodes) ? res.nodes : (res.name ? [res] : []));
    if (rootNodes.length === 0) {
      treeBox.innerHTML = `<div class="mu" style="padding: 6px 10px; font-size: 12px;">${t('files.empty', 'No subfolders')}</div>`;
      return;
    }
    rootNodes.forEach((node) => {
      renderTreeNode(container, treeBox, node, 0);
    });
  } catch (err) {
    console.warn('loadTree failed:', err);
    treeBox.innerHTML = `<div class="mu" style="padding: 6px 10px; font-size: 12px;">Tree unavailable</div>`;
  }
}

function renderTreeNode(container, parentEl, node, depth) {
  const hasChildren = Array.isArray(node.children) && node.children.length > 0;
  const isCurrent = node.path === currentDir;

  const row = document.createElement('div');
  row.style.display = 'flex';
  row.style.flexDirection = 'column';

  const item = document.createElement('div');
  item.style.display = 'flex';
  item.style.alignItems = 'center';
  item.style.paddingLeft = `${depth * 10}px`;
  item.style.borderRadius = '6px';
  if (isCurrent) {
    item.style.background = 'var(--ac-bg)';
    item.style.color = 'var(--ac)';
    item.style.fontWeight = '500';
  }

  const caretBtn = document.createElement('button');
  caretBtn.type = 'button';
  caretBtn.className = 'bt ic sm g';
  caretBtn.style.width = '20px';
  caretBtn.style.height = '28px';
  caretBtn.style.padding = '0';
  caretBtn.style.border = 'none';
  caretBtn.style.background = 'transparent';
  caretBtn.style.color = 'var(--mu)';
  caretBtn.style.cursor = hasChildren ? 'pointer' : 'default';
  caretBtn.textContent = hasChildren ? '▾' : '·';

  const linkBtn = document.createElement('button');
  linkBtn.type = 'button';
  linkBtn.className = 'nv';
  linkBtn.style.flex = '1';
  linkBtn.style.height = '28px';
  linkBtn.style.padding = '0 6px';
  linkBtn.style.fontSize = '12px';
  linkBtn.style.textAlign = 'left';
  linkBtn.style.display = 'flex';
  linkBtn.style.alignItems = 'center';
  linkBtn.style.gap = '6px';
  linkBtn.style.border = 'none';
  linkBtn.style.background = 'transparent';
  linkBtn.style.cursor = 'pointer';
  linkBtn.innerHTML = `
    <svg viewBox="0 0 24 24" width="14" height="14" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true" style="flex-shrink:0;">
      <path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"></path>
    </svg>
    <span style="overflow:hidden; text-overflow:ellipsis; white-space:nowrap;">${escapeHtml(node.name)}</span>
  `;

  linkBtn.onclick = () => loadDir(container, node.path);

  item.appendChild(caretBtn);
  item.appendChild(linkBtn);
  row.appendChild(item);

  if (hasChildren) {
    const childrenContainer = document.createElement('div');
    childrenContainer.style.display = 'flex';
    childrenContainer.style.flexDirection = 'column';

    caretBtn.onclick = () => {
      const isHidden = childrenContainer.style.display === 'none';
      childrenContainer.style.display = isHidden ? 'flex' : 'none';
      caretBtn.textContent = isHidden ? '▾' : '▸';
    };

    node.children.forEach((child) => {
      renderTreeNode(container, childrenContainer, child, depth + 1);
    });

    row.appendChild(childrenContainer);
  }

  parentEl.appendChild(row);
}

function loadFavorites() {
  const user = getState().user;
  const userHome = user && user.username ? (user.username === 'root' ? '/root' : `/home/${user.username}`) : '/home';
  favorites = [userHome, '/etc', '/var/www', '/tmp'];
  try {
    const stored = JSON.parse(localStorage.getItem(FAVORITES_KEY));
    if (Array.isArray(stored)) favorites = stored;
  } catch {
    // Keep the defaults if local storage is unavailable or invalid.
  }
}

function renderFavorites(container) {
  const favBox = container.querySelector('#f-favs-list');
  if (!favBox) return;
  favBox.innerHTML = '';
  const visible = new Set(workspaceRoot ? [workspaceRoot, ...favorites] : favorites);
  visible.forEach((favPath) => {
    if (!roots.some(root => isWithinRoot(favPath, root))) return;
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'nv';
    btn.style.height = '34px';
    btn.style.padding = '0 8px';
    btn.textContent = displayPath(favPath);
    if (favPath === currentDir) btn.classList.add('on');
    btn.addEventListener('click', () => loadDir(container, favPath));
    favBox.appendChild(btn);
  });
}

// ---------------------------------------------------------------------------
// Upload & Transfers
// ---------------------------------------------------------------------------
function startUpload(container, files) {
  if (!transferQueue) {
    transferQueue = new TransferQueue({
      concurrency: 2,
      onChange: () => renderTransferDrawer(container),
    });
    transferQueue.onComplete(() => {
      loadDir(container, currentDir);
    });
  }
  transferQueue.addMany(files, { dir: currentDir, conflict: uploadConflict });
  renderTransferDrawer(container);
}

function renderTransferDrawer(container) {
  const host = container.querySelector('#transferHost');
  if (!host) return;

  if (!transferQueue || transferQueue.items.length === 0) {
    host.innerHTML = '';
    return;
  }

  const items = transferQueue.items;
  const activeCount = items.filter((i) => i.state === STATE.UPLOADING || i.state === STATE.QUEUED).length;

  const itemsHtml = items.slice(-5).map((it) => {
    const stateColor = it.state === STATE.DONE ? 'var(--ok)' : it.state === STATE.ERROR ? 'var(--er)' : 'var(--ac)';
    const stateLabel = it.state === STATE.DONE ? '✓' : it.state === STATE.ERROR ? '✕' : `${it.percent}%`;
    const speedStr = it.speed > 0 ? ` · ${tfBytes(it.speed)}/s` : '';

    return `
      <div style="display: flex; flex-direction: column; gap: 4px; padding: 6px 0; border-bottom: 1px solid var(--bd);">
        <div style="display: flex; justify-content: space-between; font-size: 12px;">
          <span class="mono" style="overflow: hidden; text-overflow: ellipsis; white-space: nowrap; max-width: 180px;">${escapeHtml(it.label)}</span>
          <span style="color: ${stateColor}; font-weight: 500;">${stateLabel}</span>
        </div>
        <div class="bar" style="height: 4px;">
          <i style="width: ${it.percent}%; background: ${stateColor};"></i>
        </div>
        <div class="mu" style="font-size: 11px;">
          ${tfBytes(it.sent)} / ${tfBytes(it.total)}${speedStr}
        </div>
      </div>
    `;
  }).join('');

  host.innerHTML = `
    <div style="position: fixed; right: 24px; bottom: 24px; z-index: 80; width: 320px; background: var(--sf); border: 1px solid var(--bd); border-radius: 10px; box-shadow: var(--sh-md); padding: 12px;">
      <div style="display: flex; align-items: center; justify-content: space-between; margin-bottom: 8px;">
        <span style="font-weight: 600; font-size: 13px;">${activeCount > 0 ? `${t('files.upload', 'Uploading')} (${activeCount})` : 'Uploads complete'}</span>
        <button type="button" class="bt sm ic g" id="f-close-transfer" style="border: none; padding: 0 4px;">✕</button>
      </div>
      <div style="max-height: 220px; overflow-y: auto;">
        ${itemsHtml}
      </div>
    </div>
  `;

  host.querySelector('#f-close-transfer')?.addEventListener('click', () => {
    host.innerHTML = '';
  });
}

// ---------------------------------------------------------------------------
// Helpers & Utilities
// ---------------------------------------------------------------------------
function languageFor(path) {
  const ext = String(path).split('.').pop().toLowerCase();
  switch (ext) {
    case 'html': case 'htm': case 'xml': case 'svg': return html();
    case 'css': return css();
    case 'js': case 'mjs': case 'cjs': case 'ts': case 'jsx': case 'tsx': return javascript();
    case 'json': return json();
    default: return [];
  }
}

function languageNameFor(path) {
  const ext = String(path).split('.').pop().toLowerCase();
  const map = { html: 'HTML', css: 'CSS', js: 'JavaScript', ts: 'TypeScript', json: 'JSON', md: 'Markdown', sh: 'Shell' };
  return map[ext] || 'Plain text';
}

function formatBytes(bytes) {
  if (bytes == null || !Number.isFinite(bytes)) return '—';
  if (bytes < 1024) return bytes + ' B';
  if (bytes < 1048576) return (bytes / 1024).toFixed(1) + ' KB';
  if (bytes < 1073741824) return (bytes / 1048576).toFixed(1) + ' MB';
  return (bytes / 1073741824).toFixed(1) + ' GB';
}

function escapeHtml(str) {
  return String(str || '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');
}

function destroyEditor() {
  if (editorView) {
    editorView.destroy();
    editorView = null;
  }
}

function showError(container, msg) {
  const el = container.querySelector('#f-error');
  if (!el) return;
  el.textContent = msg;
  el.hidden = !msg;
}

export function unmount() {
  if (unsubscribeTheme) {
    unsubscribeTheme();
    unsubscribeTheme = null;
  }
  destroyEditor();
  closeAudioPlayer();
  currentDir = '';
  roots = [];
  workspaceRoot = '';
  selected = new Set();
  openTabs = [];
  activeTab = '';
  savedTexts.clear();
  breadcrumbCache.clear();
  closeAllBreadcrumbs();
  // Remove any breadcrumb dropdowns appended to body
  document.querySelectorAll('body > .dd').forEach((el) => el.remove());
  if (transferQueue) {
    transferQueue.cancel();
    transferQueue = null;
  }
}
