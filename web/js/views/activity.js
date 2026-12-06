// Activity / Audit Log View — Table layout with Undo & Redo
// Two tabs: "Panel events" (existing audit log) and "System events"
// (SSH logins, sudo, commands, file changes from auditd/last/sudo via helper IPC).
import { api } from '../core/api.js';
import { t, format, getLanguage } from '../core/i18n.js';

let activityPage = 1;
let systemPage = 1;
let activeTab = 'panel'; // 'panel' | 'system'

export async function mount(container) {
  container.innerHTML = `
    <div style="display: flex; flex-direction: column; gap: 20px;">
      <!-- Tabs -->
      <div style="display: flex; gap: 8px; border-bottom: 1px solid var(--bd); padding-bottom: 8px;">
        <button type="button" id="activity-tab-panel" class="bt sm on" data-tab="panel">${t('activity.tab.panel', 'Panel events')}</button>
        <button type="button" id="activity-tab-system" class="bt sm" data-tab="system">${t('activity.tab.system', 'System events')}</button>
      </div>

      <!-- Panel Events Card (existing audit log) -->
      <div id="activity-panel-card" class="cd flush">
        <div class="cdh">
          <div>
            <h2>${t('activity.title', 'Audit log')}</h2>
            <p class="mu" style="font-size: 13px; margin-top: 2px;">${t('activity.hint', 'Every change is recorded and can be undone.')}</p>
          </div>
          <button type="button" id="activity-refresh" class="bt sm g">
            <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M20 12a8 8 0 1 1-2.3-5.7M20 4v5h-5"></path></svg>
            ${t('activity.refresh', 'Refresh')}
          </button>
        </div>

        <div style="overflow-x: auto;">
          <table class="tb">
            <thead>
              <tr>
                <th style="width: 90px;">Status</th>
                <th>Event</th>
                <th>User</th>
                <th>Target</th>
                <th>Time</th>
                <th style="text-align: right; width: 100px;">Action</th>
              </tr>
            </thead>
            <tbody id="activity-table-body">
              <tr><td colspan="6" class="mu" style="text-align: center; padding: 24px;">${t('activity.refresh', 'Loading')}…</td></tr>
            </tbody>
          </table>
        </div>
      </div>

      <!-- Pagination Footer -->
      <div style="display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap;">
        <span class="mu" id="activity-page-info" style="font-size: 13px;"></span>
        <div style="display: flex; gap: 8px;">
          <button type="button" id="activity-prev" class="bt sm">${t('activity.prev', 'Previous')}</button>
          <button type="button" id="activity-next" class="bt sm">${t('activity.next', 'Next')}</button>
        </div>
      </div>

      <!-- System Events Card -->
      <div id="activity-system-card" class="cd flush" hidden>
        <div class="cdh">
          <div>
            <h2>${t('activity.tab.system', 'System events')}</h2>
            <p class="mu" style="font-size: 13px; margin-top: 2px;">${t('system-events.hint', 'SSH logins, sudo usage, executed commands and watched file changes from the host.')}</p>
          </div>
          <div style="display: flex; gap: 8px; flex-wrap: wrap; align-items: center;">
            <button type="button" id="activity-system-refresh" class="bt sm g">
              <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M20 12a8 8 0 1 1-2.3-5.7M20 4v5h-5"></path></svg>
              ${t('activity.refresh', 'Refresh')}
            </button>
          </div>
        </div>

        <!-- Filters -->
        <div class="cd" style="padding: 12px 16px; gap: 12px; display: flex; flex-direction: column;">
          <div style="display: flex; gap: 10px; flex-wrap: wrap; align-items: center;">
            <label class="mu" style="font-size: 13px; white-space: nowrap;">${t('system-events.filter.user', 'User')}</label>
            <input type="text" id="activity-system-user" class="in sm" placeholder="${t('system-events.filter.user-placeholder', 'all users')}" style="max-width: 160px;">
            <label class="mu" style="font-size: 13px; white-space: nowrap;">${t('system-events.filter.type', 'Type')}</label>
            <select id="activity-system-type" class="in sm" style="max-width: 130px;">
              <option value="all">${t('system-events.type.all', 'All')}</option>
              <option value="command">${t('system-events.type.command', 'Command')}</option>
              <option value="login">${t('system-events.type.login', 'Login')}</option>
              <option value="sudo">${t('system-events.type.sudo', 'Sudo')}</option>
            </select>
            <label class="mu" style="font-size: 13px; white-space: nowrap;">${t('system-events.filter.privileged', 'Privilege')}</label>
            <select id="activity-system-privileged" class="in sm" style="max-width: 140px;">
              <option value="all">${t('system-events.privileged.all', 'All')}</option>
              <option value="privileged">${t('system-events.privileged.yes', 'Privileged')}</option>
              <option value="unprivileged">${t('system-events.privileged.no', 'Unprivileged')}</option>
            </select>
          </div>
          <div style="display: flex; gap: 10px; flex-wrap: wrap; align-items: center; margin-top: 6px;">
            <label class="mu" style="font-size: 13px; white-space: nowrap;">${t('system-events.filter.date', 'Date range')}</label>
            <input type="text" id="activity-system-start" class="in sm" placeholder="${t('system-events.filter.start', 'Start')}" style="max-width: 150px;">
            <input type="text" id="activity-system-end" class="in sm" placeholder="${t('system-events.filter.end', 'End')}" style="max-width: 150px;">
          </div>
        </div>

        <div style="overflow-x: auto;">
          <table class="tb">
            <thead>
              <tr>
                <th style="width: 150px;">${t('system-events.column.time', 'Time')}</th>
                <th style="width: 100px;">${t('system-events.column.type', 'Type')}</th>
                <th>${t('system-events.column.user', 'User')}</th>
                <th>${t('system-events.column.command', 'Command')}</th>
                <th style="width: 100px;">${t('system-events.column.status', 'Status')}</th>
              </tr>
            </thead>
            <tbody id="activity-system-table-body">
              <tr><td colspan="5" class="mu" style="text-align: center; padding: 24px;">${t('activity.refresh', 'Loading')}…</td></tr>
            </tbody>
          </table>
        </div>

        <!-- System Pagination -->
        <div style="display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap; margin-top: 8px;">
          <span class="mu" id="activity-system-page-info" style="font-size: 13px;"></span>
          <div style="display: flex; gap: 8px;">
            <button type="button" id="activity-system-prev" class="bt sm">${t('activity.prev', 'Previous')}</button>
            <button type="button" id="activity-system-next" class="bt sm">${t('activity.next', 'Next')}</button>
          </div>
        </div>
      </div>

      <p class="error" id="activity-error" hidden></p>
      <p class="error" id="activity-system-error" hidden></p>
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

  const tbody = container.querySelector('#activity-table-body');
  tbody?.addEventListener('click', async (e) => {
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
        await loadActivity(container);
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

  // --- Tab switching ---
  const tabPanel = container.querySelector('#activity-tab-panel');
  const tabSystem = container.querySelector('#activity-tab-system');
  const cardPanel = container.querySelector('#activity-panel-card');
  const cardSystem = container.querySelector('#activity-system-card');

  function showTab(name) {
    activeTab = name;
    if (tabPanel) tabPanel.classList.toggle('on', name === 'panel');
    if (tabSystem) tabSystem.classList.toggle('on', name === 'system');
    if (cardPanel) cardPanel.hidden = name !== 'panel';
    if (cardSystem) cardSystem.hidden = name !== 'system';
    if (name === 'panel') loadActivity(container);
    if (name === 'system') loadSystemEvents(container);
  }

  tabPanel?.addEventListener('click', () => showTab('panel'));
  tabSystem?.addEventListener('click', () => showTab('system'));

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

  // --- System events controls ---
  container.querySelector('#activity-system-refresh')?.addEventListener('click', () => loadSystemEvents(container));
  container.querySelector('#activity-system-prev')?.addEventListener('click', () => {
    if (systemPage > 1) {
      systemPage -= 1;
      loadSystemEvents(container);
    }
  });
  container.querySelector('#activity-system-next')?.addEventListener('click', () => {
    systemPage += 1;
    loadSystemEvents(container);
  });

  // Re-run query when filters change
  ['activity-system-user', 'activity-system-type', 'activity-system-privileged', 'activity-system-start', 'activity-system-end'].forEach((id) => {
    const el = container.querySelector('#' + id);
    if (el) el.addEventListener('change', () => {
      systemPage = 1;
      loadSystemEvents(container);
    });
    if (el.tagName === 'INPUT') {
      el.addEventListener('input', () => {
        systemPage = 1;
        loadSystemEvents(container);
      });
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
  if (isNaN(d.getTime())) return String(iso);
  const now = new Date();
  const isToday = d.toDateString() === now.toDateString();
  const timeStr = d.toLocaleTimeString(getLanguage(), { hour: '2-digit', minute: '2-digit' });
  if (isToday) return `Today ${timeStr}`;
  return `${d.toLocaleDateString(getLanguage(), { month: 'short', day: 'numeric' })} ${timeStr}`;
}

async function loadActivity(container) {
  const tbody = container.querySelector('#activity-table-body');
  if (!tbody) return;
  showError(container, '');

  try {
    const res = await api(`/api/audit?page=${activityPage}&page_size=25&actions=true`);
    const entries = Array.isArray(res.entries) ? res.entries : [];
    if (!entries.length) {
      tbody.innerHTML = `<tr><td colspan="6" class="mu" style="text-align: center; padding: 24px;">${t('activity.empty', 'No activity yet.')}</td></tr>`;
    } else {
      tbody.innerHTML = '';
      for (const entry of entries) {
        tbody.appendChild(renderActivityRow(entry, res.actions?.[entry.id]));
      }
    }

    const pageInfo = container.querySelector('#activity-page-info');
    if (pageInfo) {
      pageInfo.textContent = format('activity.page', {
        p: String(res.page || 1),
        n: String(res.total_pages || 1),
        c: String(res.total_count || 0),
      }, `Page ${res.page} of ${res.total_pages} · ${res.total_count} entries`);
    }

    const prevBtn = container.querySelector('#activity-prev');
    const nextBtn = container.querySelector('#activity-next');
    if (prevBtn) prevBtn.disabled = (res.page || 1) <= 1;
    if (nextBtn) nextBtn.disabled = (res.page || 1) >= (res.total_pages || 1);
  } catch (err) {
    showError(container, err.message);
  }
}

function renderActivityRow(entry, mode) {
  const tr = document.createElement('tr');
  const isSuccess = entry.status === 'success';
  const tagClass = isSuccess ? 'tag ok' : 'tag er';
  const tagText = isSuccess ? 'OK' : 'Failed';

  const values = [entry.event_code, entry.username, entry.target || '—', fmtTime(entry.timestamp)];
  tr.innerHTML = `<td><span class="${tagClass}">${tagText}</span></td>`;
  for (const [index, value] of values.entries()) {
    const cell = tr.insertCell();
    cell.className = ['mono', '', 'mono mu', 'mu'][index];
    cell.textContent = value;
  }
  const action = tr.insertCell();
  action.style.textAlign = 'right';
  if (mode === 'undo' || mode === 'redo') {
    const button = document.createElement('button');
    button.type = 'button';
    button.className = 'bt sm';
    button.dataset.auditId = entry.id;
    button.dataset.mode = mode;
    button.textContent = mode === 'redo' ? t('activity.redo', 'Redo') : t('activity.undo', 'Undo');
    action.append(button);
  } else {
    action.className = 'mu';
    action.textContent = '—';
  }

  return tr;
}

export function unmount() {}

async function loadSystemEvents(container) {
  const tbody = container.querySelector('#activity-system-table-body');
  if (!tbody) return;
  showSystemError(container, '');

  const userEl = container.querySelector('#activity-system-user');
  const typeEl = container.querySelector('#activity-system-type');
  const privEl = container.querySelector('#activity-system-privileged');
  const startEl = container.querySelector('#activity-system-start');
  const endEl = container.querySelector('#activity-system-end');

  const params = new URLSearchParams();
  params.set('page', String(systemPage));
  params.set('page_size', '50');
  if (userEl && userEl.value) params.set('user', userEl.value);
  if (typeEl && typeEl.value && typeEl.value !== 'all') params.set('type', typeEl.value);
  if (privEl && privEl.value && privEl.value !== 'all') params.set('privileged', privEl.value);
  if (startEl && startEl.value) params.set('start', startEl.value);
  if (endEl && endEl.value) params.set('end', endEl.value);

  try {
    const res = await api(`/api/system-events?${params.toString()}`);
    const entries = Array.isArray(res.entries) ? res.entries : [];
    if (!entries.length) {
      tbody.innerHTML = `<tr><td colspan="5" class="mu" style="text-align: center; padding: 24px;">${t('system-events.empty', 'No system events found.')}</td></tr>`;
    } else {
      tbody.innerHTML = '';
      for (const entry of entries) {
        tbody.appendChild(renderSystemEventRow(entry));
      }
    }

    const pageInfo = container.querySelector('#activity-system-page-info');
    if (pageInfo) {
      pageInfo.textContent = format('activity.page', {
        p: String(res.page || 1),
        n: String(res.total_pages || 1),
        c: String(res.total_count || 0),
      }, `Page ${res.page} of ${res.total_pages} · ${res.total_count} entries`);
    }

    const prevBtn = container.querySelector('#activity-system-prev');
    const nextBtn = container.querySelector('#activity-system-next');
    if (prevBtn) prevBtn.disabled = (res.page || 1) <= 1;
    if (nextBtn) nextBtn.disabled = (res.page || 1) >= (res.total_pages || 1);
  } catch (err) {
    showSystemError(container, err.message);
  }
}

function renderSystemEventRow(entry) {
  const tr = document.createElement('tr');
  const isPriv = entry.privileged === true;
  const privClass = isPriv ? 'tag rt' : 'tag';
  const privText = isPriv ? t('system-events.privileged.yes', 'Privileged') : t('system-events.privileged.no', 'Unprivileged');
  const isSuccess = entry.success !== false;
  const statusClass = isSuccess ? 'tag ok' : 'tag er';
  const statusText = isSuccess ? t('system-events.status.success', 'Success') : t('system-events.status.failure', 'Failure');

  tr.innerHTML = `
    <td class="mu mono"></td>
    <td class="mu mono"></td>
    <td class="mu"></td>
    <td class="mu mono"></td>
    <td style="text-align: center;">
      <span class="${privClass}" style="font-size: 11px; padding: 2px 6px; border-radius: 4px; display: inline-block; margin-right: 4px;">${privText}</span>
      <span class="${statusClass}" style="font-size: 11px; padding: 2px 6px; border-radius: 4px; display: inline-block;">${statusText}</span>
    </td>
  `;

  const values = [fmtTime(entry.time), entry.type, entry.user || '—', entry.command || entry.args || '—'];
  values.forEach((value, index) => { tr.cells[index].textContent = value; });
  return tr;
}

function showSystemError(container, msg) {
  const errEl = container.querySelector('#activity-system-error');
  if (errEl) {
    errEl.textContent = msg;
    errEl.hidden = !msg;
  }
}
