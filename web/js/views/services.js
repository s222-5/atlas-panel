// Services View — systemd unit controls, status, root protection & reversible undo
import { api } from '../core/api.js';
import { t, format } from '../core/i18n.js';
import { serviceStatusTag } from '../core/service-status.js';
import { canUseRootMode, getState, subscribe } from '../core/state.js';

let lastUndoAuditId = null;
let unsubscribeState = null;
const pendingLists = new WeakMap();

export async function mount(container) {
  const canUseRoot = canUseRootMode();
  const isRoot = canUseRoot && getState().rootMode.active;

  container.innerHTML = `
    <div style="display: flex; flex-direction: column; gap: 20px;">
      <!-- Root mode warning banner if not in root mode -->
      <div id="services-root-warning" style="display: ${isRoot ? 'none' : 'flex'}; align-items: center; gap: 14px; padding: 14px 20px; border: 1px solid rgba(255,155,61,.4); border-radius: 12px; background: rgba(255,155,61,.08); flex-wrap: wrap;">
        <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="#ff9b3d" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <rect x="4" y="11" width="16" height="10" rx="2"></rect>
          <path d="M8 11V7a4 4 0 0 1 8 0v4"></path>
        </svg>
        <span style="flex: 1; min-width: 240px;">${canUseRoot
          ? t('services.rootRequiredNotice', 'Service actions need root mode. Enter root mode to start, stop, restart, enable or disable a service.')
          : t('services.adminRequired', 'An administrator or superuser can manage these services.')}</span>
        <button type="button" id="services-btn-root" class="bt r sm" ${canUseRoot ? '' : 'hidden'}>${t('root.enable', 'Enter root mode')}</button>
      </div>

      <!-- Services Flush Card -->
      <div class="cd flush">
        <div class="cdh">
          <h2>${t('services.title', 'Services')}</h2>
          <button type="button" id="services-refresh" class="bt sm g">
            <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M20 12a8 8 0 1 1-2.3-5.7M20 4v5h-5"></path></svg>
            ${t('services.refresh', 'Refresh')}
          </button>
        </div>
        <div id="services-list">
          <div class="mu" style="font-size: 13px; padding: 16px 20px;">${t('services.refresh', 'Loading')}…</div>
        </div>
      </div>

      <!-- Undo Notification Toast -->
      <div id="services-undo-bar" class="toast" hidden>
        <span class="tag ok">Done</span>
        <span style="flex: 1;" id="services-undo-text"></span>
        <button type="button" id="services-undo-btn" class="bt sm">${t('activity.undo', 'Undo')}</button>
      </div>

      <p class="error" id="services-error" hidden></p>
    </div>
  `;

  // Bind Header Controls
  container.querySelector('#services-refresh')?.addEventListener('click', () => loadServices(container, true));
  container.querySelector('#services-btn-root')?.addEventListener('click', () => {
    document.getElementById('root-modal').hidden = false;
  });

  const undoBtn = container.querySelector('#services-undo-btn');
  undoBtn?.addEventListener('click', () => {
    if (lastUndoAuditId && window.atlasOpenUndoDialog) {
      window.atlasOpenUndoDialog(lastUndoAuditId, null, () => loadServices(container));
    }
  });

  // Event delegation for unit actions
  const listContainer = container.querySelector('#services-list');
  listContainer?.addEventListener('click', async (e) => {
    const btn = e.target.closest('button[data-unit]');
    if (!btn || btn.disabled) return;
    btn.disabled = true;
    showError(container, '');
    try {
      const res = await api('/api/services/action', {
        method: 'POST',
        body: JSON.stringify({ unit: btn.dataset.unit, action: btn.dataset.action }),
      });
      await loadServices(container);

      const bar = container.querySelector('#services-undo-bar');
      const text = container.querySelector('#services-undo-text');
      if (res.reversible && res.audit_id && bar && text) {
        lastUndoAuditId = res.audit_id;
        text.textContent = format('undo.barText', { unit: btn.dataset.unit }, `Last action on ${btn.dataset.unit} is reversible.`);
        bar.hidden = false;
      } else if (bar) {
        lastUndoAuditId = null;
        bar.hidden = true;
      }
    } catch (err) {
      showError(container, err.message);
      btn.disabled = !getState().rootMode.active;
    }
  });

  // Subscribe to live root state changes
  unsubscribeState = subscribe((st) => {
    const active = canUseRootMode(st.user) && st.rootMode.active;
    const warn = container.querySelector('#services-root-warning');
    if (warn) warn.style.display = active ? 'none' : 'flex';
    container.querySelectorAll('#services-list .bt').forEach((b) => {
      b.disabled = !active;
    });
  });

  await loadServices(container);
}

function showError(container, msg) {
  const errEl = container.querySelector('#services-error');
  if (errEl) {
    errEl.textContent = msg;
    errEl.hidden = !msg;
  }
}

async function loadServices(container, manualRefresh = false) {
  const box = container.querySelector('#services-list');
  if (!box) return;
  // Only repeated refresh clicks can share work. A mutation always starts
  // a new request and supersedes any pre-mutation response.
  if (manualRefresh && pendingLists.has(box)) return;
  const request = Symbol();
  pendingLists.set(box, request);
  showError(container, '');

  try {
    const data = await api('/api/services');
    if (pendingLists.get(box) !== request || !box.isConnected) return;
    const list = Array.isArray(data.services) ? data.services : [];
    if (!list.length) {
      box.innerHTML = `<div class="mu" style="font-size: 13px; padding: 16px 20px;">${t('services.empty', 'No services found.')}</div>`;
      return;
    }
    box.innerHTML = '';
    const isRoot = canUseRootMode() && getState().rootMode.active;
    for (const u of list) {
      box.appendChild(renderServiceRow(u, isRoot));
    }
  } catch (err) {
    if (pendingLists.get(box) === request && box.isConnected) showError(container, err.message);
  } finally {
    if (pendingLists.get(box) === request) pendingLists.delete(box);
  }
}

function renderServiceRow(u, isRoot) {
  const row = document.createElement('div');
  row.className = 'row';

  const info = document.createElement('div');
  info.style.flex = '1';
  info.style.minWidth = '200px';

  const title = document.createElement('div');
  title.className = 'mono';
  title.style.fontWeight = '500';
  title.textContent = u.name;

  const desc = document.createElement('div');
  desc.className = 'mu';
  desc.style.fontSize = '13px';
  desc.textContent = `${u.description || ''} · ${u.enabled ? t('services.enabled', 'enabled') : t('services.disabled', 'disabled')}`;

  info.append(title, desc);

  const actions = document.createElement('div');
  actions.style.display = 'flex';
  actions.style.gap = '8px';
  actions.style.flexWrap = 'wrap';

  for (const action of ['start', 'stop', 'restart', 'enable', 'disable']) {
    const b = document.createElement('button');
    b.type = 'button';
    const isGhost = action === 'enable' || action === 'disable';
    b.className = isGhost ? 'bt sm g' : 'bt sm';
    b.dataset.unit = u.name;
    b.dataset.action = action;
    b.textContent = t(`services.${action}`, action);
    b.disabled = !isRoot;
    actions.appendChild(b);
  }

  row.append(serviceStatusTag(u), info, actions);
  return row;
}

export function unmount() {
  if (unsubscribeState) {
    unsubscribeState();
    unsubscribeState = null;
  }
}
