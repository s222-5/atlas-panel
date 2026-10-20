// Activity / Audit Log View with Undo & Redo
import { api } from '../core/api.js';
import { t, format, getLanguage } from '../core/i18n.js';

let activityPage = 1;

export async function mount(container) {
  container.innerHTML = `
    <div class="cd">
      <div style="display: flex; align-items: center; justify-content: space-between; margin-bottom: 12px;">
        <h2 style="font-size: 18px; margin: 0;">${t('activity.title', 'Activity & undo')}</h2>
        <div class="toolbar" style="margin: 0;">
          <button type="button" id="activity-refresh" class="bt">${t('activity.refresh', 'Refresh')}</button>
        </div>
      </div>
      <p class="hint">${t('activity.hint', 'Every state change is recorded here. Reversible actions can be previewed and undone; superusers see the full trail.')}</p>

      <div id="activity-list" class="activity-list"></div>

      <div style="display: flex; align-items: center; justify-content: space-between; margin-top: 14px;">
        <span class="mu" id="activity-page-info"></span>
        <div class="toolbar" style="margin: 0;">
          <button type="button" id="activity-prev" class="bt">${t('activity.prev', 'Previous')}</button>
          <button type="button" id="activity-next" class="bt">${t('activity.next', 'Next')}</button>
        </div>
      </div>

      <p class="error" id="activity-error" hidden></p>
    </div>
  `;

  container.querySelector('#activity-refresh')?.addEventListener('click', () => loadActivity(container));
  container.querySelector('#activity-prev')?.addEventListener('click', () => {
    if (activityPage > 1) {
      activityPage -= 1;
      loadActivity(container);
    }
  });
  container.querySelector('#activity-next')?.addEventListener('click', () => {
    activityPage += 1;
    loadActivity(container);
  });

  const listContainer = container.querySelector('#activity-list');
  listContainer?.addEventListener('click', async (e) => {
    const btn = e.target.closest('button[data-audit-id]');
    if (!btn || btn.disabled) return;
    const auditId = btn.dataset.auditId;

    if (btn.dataset.mode === 'redo') {
      btn.disabled = true;
      try {
        await api('/api/redo', {
          method: 'POST',
          body: JSON.stringify({ audit_log_id: auditId }),
        });
        showError(container, '');
        btn.dataset.mode = 'undo';
        btn.textContent = t('activity.undo', 'Undo');
        btn.disabled = false;
      } catch (err) {
        showError(container, err.message);
        btn.disabled = false;
      }
      return;
    }

    if (btn.dataset.mode === 'undo' && window.atlasOpenUndoDialog) {
      window.atlasOpenUndoDialog(auditId, btn, () => loadActivity(container));
    }
  });

  await loadActivity(container);
}

function showError(container, msg) {
  const errEl = container.querySelector('#activity-error');
  if (errEl) {
    errEl.textContent = msg;
    errEl.hidden = !msg;
  }
}

function fmtTime(iso) {
  const d = new Date(iso);
  return isNaN(d) ? String(iso) : d.toLocaleString(getLanguage());
}

async function loadActivity(container) {
  const box = container.querySelector('#activity-list');
  if (!box) return;
  showError(container, '');
  box.innerHTML = `<div class="mu" style="font-size: 13px;">${t('activity.refresh', 'Refresh')}…</div>`;

  try {
    const res = await api(`/api/audit?page=${activityPage}&page_size=25`);
    const entries = Array.isArray(res.entries) ? res.entries : [];
    if (!entries.length) {
      box.innerHTML = `<div class="mu" style="font-size: 13px;">${t('activity.empty', 'No activity yet.')}</div>`;
    } else {
      box.innerHTML = '';
      for (const entry of entries) {
        box.appendChild(renderActivityRow(entry));
      }
    }

    const pageInfo = container.querySelector('#activity-page-info');
    if (pageInfo) {
      pageInfo.textContent = format('activity.page', {
        p: String(res.page || 1),
        n: String(res.total_pages || 1),
        c: String(res.total_count || 0),
      }, `Page ${res.page} of ${res.total_pages} — ${res.total_count} entries`);
    }

    const prevBtn = container.querySelector('#activity-prev');
    const nextBtn = container.querySelector('#activity-next');
    if (prevBtn) prevBtn.disabled = (res.page || 1) <= 1;
    if (nextBtn) nextBtn.disabled = (res.page || 1) >= (res.total_pages || 1);
  } catch (err) {
    showError(container, err.message);
  }
}

function renderActivityRow(entry) {
  const row = document.createElement('div');
  row.className = 'cd row';
  row.style.justifyContent = 'space-between';
  row.style.padding = '10px 14px';
  row.style.marginBottom = '6px';

  const info = document.createElement('div');
  info.style.display = 'flex';
  info.style.flexDirection = 'column';
  info.style.gap = '2px';

  const titleRow = document.createElement('div');
  titleRow.className = 'row';
  titleRow.style.gap = '8px';

  const code = document.createElement('strong');
  code.className = 'mo';
  code.textContent = entry.event_code;

  const statusBadge = document.createElement('span');
  statusBadge.className = 'pl ' + (entry.status === 'success' ? 'ok' : 'er');
  statusBadge.textContent = t(`activity.status.${entry.status}`, entry.status || '?');

  titleRow.append(code, statusBadge);

  const meta = document.createElement('span');
  meta.className = 'mu';
  meta.style.fontSize = '12px';
  meta.textContent = `${entry.username} → ${entry.target || '—'} · ${fmtTime(entry.timestamp)}`;
  info.append(titleRow, meta);

  const actions = document.createElement('div');
  actions.className = 'row';
  const btn = document.createElement('button');
  btn.type = 'button';
  btn.className = 'bt';
  btn.style.minHeight = '30px';
  btn.style.padding = '3px 8px';
  btn.style.fontSize = '12px';
  btn.dataset.auditId = entry.id;

  const isSuccess = entry.status === 'success';
  btn.dataset.mode = isSuccess ? 'undo' : 'none';
  btn.hidden = !isSuccess;
  btn.textContent = t('activity.undo', 'Undo');

  actions.appendChild(btn);
  row.append(info, actions);
  return row;
}

export function unmount() {}
