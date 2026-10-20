// Dashboard View (Main system overview)
import { api } from '../core/api.js';
import { t } from '../core/i18n.js';
import { navigate } from '../core/router.js';

export async function mount(container) {
  container.innerHTML = `
    <!-- System Metrics Row -->
    <div class="g4">
      <div class="cd">
        <div class="mu">${t('dash.cpu', 'CPU')}</div>
        <div style="font-size: 22px; font-weight: 600; margin-top: 4px;">23%</div>
        <div class="bar"><i style="width: 23%;"></i></div>
      </div>
      <div class="cd">
        <div class="mu">${t('dash.memory', 'Memory')}</div>
        <div style="font-size: 22px; font-weight: 600; margin-top: 4px;">5.1 / 16 GB</div>
        <div class="bar"><i style="width: 32%;"></i></div>
      </div>
      <div class="cd">
        <div class="mu">${t('dash.disk', 'Disk')}</div>
        <div style="font-size: 22px; font-weight: 600; margin-top: 4px;">212 / 500 GB</div>
        <div class="bar"><i style="width: 42%;"></i></div>
      </div>
      <div class="cd">
        <div class="mu">${t('dash.network', 'Network')}</div>
        <div style="font-size: 22px; font-weight: 600; margin-top: 4px;">↓ 12 Mb/s · ↑ 3 Mb/s</div>
        <div class="mu" style="margin-top: 10px; font-size: 12px;">Last 5 minutes</div>
      </div>
    </div>

    <!-- Services & Quick Actions -->
    <div class="g2" style="margin-top: 20px;">
      <div class="cd">
        <h2 style="margin: 0 0 12px;">${t('dash.recentServices', 'Services')}</h2>
        <div id="dash-services-list">
          <div class="mu" style="font-size: 13px;">${t('services.refresh', 'Refresh')}…</div>
        </div>
      </div>

      <div style="display: flex; flex-direction: column; gap: 16px;">
        <div class="cd">
          <h2 style="margin: 0 0 12px;">${t('dash.quickActions', 'Quick actions')}</h2>
          <div style="display: grid; grid-template-columns: 1fr 1fr; gap: 10px;">
            <button type="button" class="bt" id="dash-btn-services">${t('dash.restartService', 'Restart service')}</button>
            <button type="button" class="bt">${t('dash.openPort', 'Open port')}</button>
            <button type="button" class="bt">${t('dash.addUser', 'Add user')}</button>
            <button type="button" class="bt">${t('dash.createBackup', 'Create backup')}</button>
          </div>
        </div>

        <div class="cd">
          <h2 style="margin: 0 0 12px;">${t('dash.recentActivity', 'Recent activity')}</h2>
          <div id="dash-activity-list">
            <div class="mu" style="font-size: 13px;">${t('activity.refresh', 'Refresh')}…</div>
          </div>
        </div>
      </div>
    </div>
  `;

  // Quick action navigation
  container.querySelector('#dash-btn-services')?.addEventListener('click', () => {
    navigate('services');
  });

  // Populate services summary
  try {
    const data = await api('/api/services');
    const list = Array.isArray(data.services) ? data.services.slice(0, 5) : [];
    const sBox = container.querySelector('#dash-services-list');
    if (sBox) {
      if (!list.length) {
        sBox.innerHTML = `<div class="mu" style="font-size: 13px;">${t('services.empty', 'No services found.')}</div>`;
      } else {
        sBox.innerHTML = '';
        list.forEach((u) => {
          const row = document.createElement('div');
          row.className = 'row';
          row.style.justifyContent = 'space-between';
          row.style.padding = '10px 0';
          row.style.borderTop = '1px solid var(--bd)';
          row.innerHTML = `
            <span class="mo">${u.name}</span>
            <span class="${u.active ? 'ok' : 'mu'}">${u.active ? '● ' + t('services.running', 'Running') : '○ ' + t('services.stopped', 'Stopped')}</span>
          `;
          sBox.appendChild(row);
        });
      }
    }
  } catch {
    const sBox = container.querySelector('#dash-services-list');
    if (sBox) {
      sBox.innerHTML = `<div class="mu" style="font-size: 13px;">${t('services.empty', 'No services found.')}</div>`;
    }
  }

  // Populate recent activity summary
  try {
    const data = await api('/api/audit?page=1&page_size=3');
    const entries = Array.isArray(data.entries) ? data.entries : [];
    const aBox = container.querySelector('#dash-activity-list');
    if (aBox) {
      if (!entries.length) {
        aBox.innerHTML = `<div class="mu" style="font-size: 13px;">${t('activity.empty', 'No activity yet.')}</div>`;
      } else {
        aBox.innerHTML = '';
        entries.forEach((e) => {
          const row = document.createElement('div');
          row.style.padding = '8px 0';
          row.style.borderTop = '1px solid var(--bd)';
          row.innerHTML = `
            <div style="font-weight: 500;"><span class="mo">${e.event_code}</span></div>
            <div class="mu" style="font-size: 12px;">${e.username} → ${e.target || '—'} · <span class="${e.status === 'success' ? 'ok' : 'er'}">${e.status}</span></div>
          `;
          aBox.appendChild(row);
        });
      }
    }
  } catch {
    const aBox = container.querySelector('#dash-activity-list');
    if (aBox) {
      aBox.innerHTML = `<div class="mu" style="font-size: 13px;">${t('dash.hint', 'File manager, terminal and system modules will appear here.')}</div>`;
    }
  }
}

export function unmount() {}
