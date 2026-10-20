// Services View (systemd unit controls and status)
import { api } from '../core/api.js';
import { t, format } from '../core/i18n.js';
import { getState, subscribe } from '../core/state.js';

let lastUndoAuditId = null;
let unsubscribeState = null;

export async function mount(container) {
  const isRoot = getState().rootMode.active;

  container.innerHTML = `
    <div class="cd">
      <div style="display: flex; align-items: center; justify-content: space-between; margin-bottom: 12px;">
        <h2 style="font-size: 18px; margin: 0;">${t('services.title', 'Services')}</h2>
        <div class="toolbar" style="margin: 0;">
          <button type="button" id="services-refresh" class="bt">${t('services.refresh', 'Refresh')}</button>
        </div>
      </div>
      <p class="hint">${t('services.hint', 'systemd service status and controls. Actions are audited and reversible via undo.')}</p>
      <p id="services-root-warning" class="root-warning" ${isRoot ? 'hidden' : ''}>${t('root.required', 'Root mode is required for service actions. Enable it from the dashboard.')}</p>

      <div id="services-list" class="services-list"></div>

      <div id="services-undo-bar" class="undo-bar" hidden>
        <span id="services-undo-text"></span>
        <button type="button" id="services-undo-btn" class="bt">${t('activity.undo', 'Undo')}</button>
      </div>

      <p class="error" id="services-error" hidden></p>
    </div>
  `;

  const refreshBtn = container.querySelector('#services-refresh');
  refreshBtn?.addEventListener('click', () => loadServices(container));

  const undoBtn = container.querySelector('#services-undo-btn');
  undoBtn?.addEventListener('click', () => {
    if (lastUndoAuditId && window.atlasOpenUndoDialog) {
      window.atlasOpenUndoDialog(lastUndoAuditId, null, () => loadServices(container));
    }
  });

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

  unsubscribeState = subscribe((st) => {
    const warn = container.querySelector('#services-root-warning');
    if (warn) warn.hidden = st.rootMode.active;
    container.querySelectorAll('#services-list .bt').forEach((b) => {
      b.disabled = !st.rootMode.active;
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

async function loadServices(container) {
  const box = container.querySelector('#services-list');
  if (!box) return;
  showError(container, '');
  box.innerHTML = `<div class="mu" style="font-size: 13px;">${t('services.refresh', 'Refresh')}…</div>`;

  try {
    const data = await api('/api/services');
    const list = Array.isArray(data.services) ? data.services : [];
    if (!list.length) {
      box.innerHTML = `<div class="mu" style="font-size: 13px;">${t('services.empty', 'No services found.')}</div>`;
      return;
    }
    box.innerHTML = '';
    const isRoot = getState().rootMode.active;
    for (const u of list) {
      box.appendChild(renderServiceRow(u, isRoot));
    }
  } catch (err) {
    showError(container, err.message);
  }
}

function renderServiceRow(u, isRoot) {
  const row = document.createElement('div');
  row.className = 'cd row';
  row.style.justifyContent = 'space-between';
  row.style.padding = '12px 16px';
  row.style.marginBottom = '8px';

  const info = document.createElement('div');
  info.style.display = 'flex';
  info.style.flexDirection = 'column';
  info.style.gap = '2px';

  const titleRow = document.createElement('div');
  titleRow.className = 'row';
  titleRow.style.gap = '8px';

  const name = document.createElement('strong');
  name.className = 'mo';
  name.textContent = u.name;

  const runBadge = document.createElement('span');
  runBadge.className = 'pl ' + (u.active ? 'ok' : 'er');
  runBadge.textContent = u.active
    ? '● ' + t('services.running', 'Running')
    : '○ ' + t('services.stopped', 'Stopped');

  titleRow.append(name, runBadge);

  const desc = document.createElement('span');
  desc.className = 'mu';
  desc.style.fontSize = '12px';
  desc.textContent = u.description || (u.enabled ? t('services.enabled', 'enabled') : t('services.disabled', 'disabled'));
  info.append(titleRow, desc);

  const actions = document.createElement('div');
  actions.className = 'row';
  actions.style.gap = '6px';
  for (const action of ['start', 'stop', 'restart', 'enable', 'disable']) {
    const b = document.createElement('button');
    b.type = 'button';
    b.className = 'bt';
    b.style.minHeight = '32px';
    b.style.padding = '4px 10px';
    b.style.fontSize = '12px';
    b.dataset.unit = u.name;
    b.dataset.action = action;
    b.textContent = t(`services.${action}`, action);
    b.disabled = !isRoot;
    actions.appendChild(b);
  }

  row.append(info, actions);
  return row;
}

export function unmount() {
  if (unsubscribeState) {
    unsubscribeState();
    unsubscribeState = null;
  }
}
