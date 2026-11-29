// Dashboard View (Main system overview)
import { api } from '../core/api.js';
import { t, format } from '../core/i18n.js';
import { navigate } from '../core/router.js';

// Metrics are polled every 5 seconds; the collector derives CPU percent and
// network rates from two consecutive samples, so the first poll reports 0.
const METRICS_POLL_MS = 5000;

let metricsTimer = null;

export async function mount(container) {
  container.innerHTML = `
    <!-- System Metrics Row -->
    <div class="g4">
      <div class="cd">
        <div class="mu">${t('dash.cpu', 'CPU')}</div>
        <div id="dash-cpu-value" style="font-size: 22px; font-weight: 600; margin-top: 4px;">—</div>
        <div id="dash-cpu-detail" style="font-size: 12px; margin-top: 2px;"></div>
        <div class="bar"><i id="dash-cpu-bar" style="width: 0%;"></i></div>
      </div>
      <div class="cd">
        <div class="mu">${t('dash.memory', 'Memory')}</div>
        <div id="dash-memory-value" style="font-size: 22px; font-weight: 600; margin-top: 4px;">—</div>
        <div class="bar"><i id="dash-memory-bar" style="width: 0%;"></i></div>
      </div>
      <div class="cd">
        <div class="mu">${t('dash.disk', 'Disk')}</div>
        <div id="dash-disk-value" style="font-size: 22px; font-weight: 600; margin-top: 4px;">—</div>
        <div class="bar"><i id="dash-disk-bar" style="width: 0%;"></i></div>
      </div>
      <div class="cd">
        <div class="mu">${t('dash.network', 'Network')}</div>
        <div id="dash-network-value" style="font-size: 22px; font-weight: 600; margin-top: 4px;">—</div>
        <div id="dash-network-rate" style="margin-top: 10px; font-size: 12px;">—</div>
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
            <button type="button" class="bt" id="dash-btn-terminal">${t('nav.terminal', 'Terminal')}</button>
            <button type="button" class="bt" id="dash-btn-adduser">${t('dash.addUser', 'Add user')}</button>
            <button type="button" class="bt" id="dash-btn-files">${t('nav.files', 'Files')}</button>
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
  container.querySelector('#dash-btn-terminal')?.addEventListener('click', () => {
    navigate('terminal');
  });
  container.querySelector('#dash-btn-adduser')?.addEventListener('click', () => {
    navigate('accounts');
  });
  container.querySelector('#dash-btn-files')?.addEventListener('click', () => {
    navigate('files');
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

  // --- Live system metrics polling ---
  function formatGB(bytes) {
    if (bytes == null || !Number.isFinite(bytes)) return '—';
    return (bytes / 1073741824).toFixed(1) + ' GB';
  }
  function formatRate(bps) {
    if (bps == null || !Number.isFinite(bps) || bps < 0) return '—';
    return ((bps * 8) / 1e6).toFixed(1) + ' Mb/s';
  }
  function rootDisk(disks) {
    return Array.isArray(disks) ? (disks.find((d) => d.path === '/') || disks[0] || null) : null;
  }
  function netRate(net, field) {
    return Array.isArray(net) ? net.reduce((s, n) => s + (Number(n[field]) || 0), 0) : 0;
  }
  async function fetchMetrics() {
    try {
      applyMetrics(await api('/api/system/metrics'));
    } catch {}
  }
  function applyMetrics(d) {
    if (!d || typeof d !== 'object') return;
    const cpu = d.cpu || {}, mem = d.memory || {}, net = d.network || [];
    const set = (id, txt) => { const el = container.querySelector('#' + id); if (el) el.textContent = txt; };
    const bar = (id, pct) => { const el = container.querySelector('#' + id + '-bar'); if (el) el.style.width = (Number.isFinite(pct) ? Math.min(100, Math.max(0, pct)) : 0) + '%'; };
    const cpuPct = Number.isFinite(cpu.percent) ? cpu.percent : null;
    set('dash-cpu-value', cpuPct === null ? '—' : cpuPct.toFixed(0) + '%');
    bar('dash-cpu', cpuPct);
    const detail = [];
    if (Number.isFinite(cpu.load1)) detail.push(format('dash.loadAvg', { l1: cpu.load1.toFixed(2), l5: cpu.load5.toFixed(2), l15: cpu.load15.toFixed(2) }));
    if (cpu.cores != null) detail.push(cpu.cores + ' core' + (cpu.cores !== 1 ? 's' : ''));
    const dEl = container.querySelector('#dash-cpu-detail'); if (dEl) dEl.textContent = detail.join('  ·  ');
    set('dash-memory-value', (mem.total_bytes && mem.used_bytes != null) ? formatGB(mem.used_bytes) + ' / ' + formatGB(mem.total_bytes) : '—');
    bar('dash-memory', mem.percent);
    const disk = rootDisk(d.disks);
    set('dash-disk-value', (disk && disk.total_bytes && disk.used_bytes != null) ? formatGB(disk.used_bytes) + ' / ' + formatGB(disk.total_bytes) : '—');
    bar('dash-disk', disk && disk.percent);
    const rx = netRate(net, 'rx_bytes_per_sec'), tx = netRate(net, 'tx_bytes_per_sec');
    set('dash-network-value', format('dash.networkRate', { rx: formatRate(rx), tx: formatRate(tx) }));
    const nEl = container.querySelector('#dash-network-rate');
    if (nEl) nEl.textContent = net.length ? format('dash.networkIfaces', { count: net.length, names: net.map((n) => n.name).join(', ') }) : t('dash.na', '—');
  }

  fetchMetrics();
  metricsTimer = setInterval(fetchMetrics, METRICS_POLL_MS);
}

export function unmount() {
  if (metricsTimer) {
    clearInterval(metricsTimer);
    metricsTimer = null;
  }
}
