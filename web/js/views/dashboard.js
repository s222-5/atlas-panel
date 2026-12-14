// Dashboard View — Modern system overview with live sparklines & quick actions
import { api } from '../core/api.js';
import { t, format, getLanguage } from '../core/i18n.js';
import { navigate } from '../core/router.js';

const METRICS_POLL_MS = 5000;
let metricsTimer = null;

const HISTORY_LIMIT = 13;

function generatePoints(values, maxVal = 100) {
  const width = 120;
  const height = 28;
  const step = width / (values.length - 1 || 1);
  return values
    .map((v, i) => {
      const x = Math.round(i * step);
      const ratio = Math.max(0, Math.min(1, (v || 0) / (maxVal || 1)));
      const y = Math.round(height - ratio * (height - 6) - 3);
      return `${x},${y}`;
    })
    .join(' ');
}

export async function mount(container) {
  // History begins with actual samples and is scoped to this dashboard visit.
  const cpuHistory = [], memHistory = [], diskHistory = [], netHistory = [];
  container.innerHTML = `
    <p id="dash-metrics-error" class="error" role="status" hidden></p>
    <!-- Top System Metrics Row -->
    <div style="display: grid; grid-template-columns: repeat(auto-fit, minmax(220px, 1fr)); gap: 16px;">
      <!-- CPU Card -->
      <div class="cd">
        <div style="display: flex; justify-content: space-between; align-items: center;">
          <span class="lbl">${t('dash.cpu', 'CPU')}</span>
          <span id="dash-cpu-detail" class="mono mu" style="font-size: 12px;">—</span>
        </div>
        <div id="dash-cpu-value" style="font-size: 30px; font-weight: 600; letter-spacing: -.02em; margin: 8px 0;">—</div>
        <svg id="dash-cpu-chart" viewBox="0 0 120 28" preserveAspectRatio="none" style="width: 100%; height: 28px; display: block; margin-bottom: 8px;" aria-hidden="true">
          <polyline fill="none" stroke="var(--ac)" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" points="${generatePoints(cpuHistory)}"></polyline>
        </svg>
        <div class="bar"><i id="dash-cpu-bar" style="width: 0%;"></i></div>
        <div id="dash-cpu-cores" class="mu" style="font-size: 13px; margin-top: 10px;">—</div>
      </div>

      <!-- Memory Card -->
      <div class="cd">
        <div style="display: flex; justify-content: space-between; align-items: center;">
          <span class="lbl">${t('dash.memory', 'Memory')}</span>
          <span id="dash-memory-swap" class="mono mu" style="font-size: 12px;">—</span>
        </div>
        <div id="dash-memory-value" style="font-size: 30px; font-weight: 600; letter-spacing: -.02em; margin: 8px 0;">—</div>
        <svg id="dash-memory-chart" viewBox="0 0 120 28" preserveAspectRatio="none" style="width: 100%; height: 28px; display: block; margin-bottom: 8px;" aria-hidden="true">
          <polyline fill="none" stroke="var(--ac)" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" points="${generatePoints(memHistory)}"></polyline>
        </svg>
        <div class="bar"><i id="dash-memory-bar" style="width: 0%;"></i></div>
        <div id="dash-memory-used" class="mu" style="font-size: 13px; margin-top: 10px;">—</div>
      </div>

      <!-- Disk Card -->
      <div class="cd">
        <div style="display: flex; justify-content: space-between; align-items: center;">
          <span class="lbl">${t('dash.disk', 'Disk')}</span>
          <span id="dash-disk-mount" class="mono mu" style="font-size: 12px;">—</span>
        </div>
        <div id="dash-disk-value" style="font-size: 30px; font-weight: 600; letter-spacing: -.02em; margin: 8px 0;">—</div>
        <svg id="dash-disk-chart" viewBox="0 0 120 28" preserveAspectRatio="none" style="width: 100%; height: 28px; display: block; margin-bottom: 8px;" aria-hidden="true">
          <polyline fill="none" stroke="var(--ac)" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" points="${generatePoints(diskHistory)}"></polyline>
        </svg>
        <div class="bar"><i id="dash-disk-bar" style="width: 0%;"></i></div>
        <div id="dash-disk-used" class="mu" style="font-size: 13px; margin-top: 10px;">—</div>
      </div>

      <!-- Network Card -->
      <div class="cd">
        <div style="display: flex; justify-content: space-between; align-items: center;">
          <span class="lbl">${t('dash.network', 'Network')}</span>
          <span id="dash-network-iface" class="mono mu" style="font-size: 12px;">—</span>
        </div>
        <div id="dash-network-value" style="font-size: 30px; font-weight: 600; letter-spacing: -.02em; margin: 8px 0;">—</div>
        <svg id="dash-network-chart" viewBox="0 0 120 28" preserveAspectRatio="none" style="width: 100%; height: 28px; display: block; margin-bottom: 8px;" aria-hidden="true">
          <polyline fill="none" stroke="var(--ac)" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round" points="${generatePoints(netHistory)}"></polyline>
        </svg>
        <div class="bar"><i id="dash-network-bar" style="width: 0%;"></i></div>
        <div id="dash-network-rate" class="mu" style="font-size: 13px; margin-top: 10px;">—</div>
      </div>
    </div>

    <!-- Main Content: Services (Left) & Quick Actions + Activity (Right) -->
    <div style="display: flex; flex-wrap: wrap; gap: 20px; align-items: flex-start;">
      <!-- Services Section -->
      <div class="cd flush" style="flex: 1.4 1 460px; min-width: 0;">
        <div class="cdh">
          <h2>${t('dash.recentServices', 'Services')}</h2>
          <button type="button" id="dash-manage-services" class="bt sm g">${t('dash.manageAll', 'Manage all')}</button>
        </div>
        <div id="dash-services-list">
          <div class="mu" style="font-size: 13px; padding: 16px 20px;">${t('services.refresh', 'Loading')}…</div>
        </div>
      </div>

      <!-- Right Column: Quick actions & Recent activity -->
      <div style="flex: 1 1 320px; min-width: 0; display: flex; flex-direction: column; gap: 20px;">
        <!-- Quick actions -->
        <div class="cd">
          <h2 style="font-size: 15px; font-weight: 600; margin-bottom: 14px;">${t('dash.quickActions', 'Quick actions')}</h2>
          <div style="display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px;">
            <button type="button" class="bt" id="dash-btn-services">${t('dash.restartService', 'Restart service')}</button>
            <button type="button" class="bt" id="dash-btn-terminal">${t('nav.terminal', 'Terminal')}</button>
            <button type="button" class="bt" id="dash-btn-adduser">${t('dash.addUser', 'Add user')}</button>
            <button type="button" class="bt" id="dash-btn-files">${t('nav.files', 'Files')}</button>
          </div>
        </div>

        <!-- Recent activity -->
        <div class="cd flush">
          <div class="cdh">
            <h2>${t('dash.recentActivity', 'Recent activity')}</h2>
            <button type="button" id="dash-view-activity" class="bt sm g">${t('dash.viewLog', 'View log')}</button>
          </div>
          <div id="dash-activity-list">
            <div class="mu" style="font-size: 13px; padding: 16px 20px;">${t('activity.refresh', 'Loading')}…</div>
          </div>
        </div>
      </div>
    </div>
  `;

  // Bind Quick Navigation
  container.querySelector('#dash-manage-services')?.addEventListener('click', () => navigate('services'));
  container.querySelector('#dash-btn-services')?.addEventListener('click', () => navigate('services'));
  container.querySelector('#dash-btn-terminal')?.addEventListener('click', () => navigate('terminal'));
  container.querySelector('#dash-btn-adduser')?.addEventListener('click', () => navigate('accounts'));
  container.querySelector('#dash-btn-files')?.addEventListener('click', () => navigate('files'));
  container.querySelector('#dash-view-activity')?.addEventListener('click', () => navigate('activity'));

  const metricsError = container.querySelector('#dash-metrics-error');
  const sBox = container.querySelector('#dash-services-list');
  const aBox = container.querySelector('#dash-activity-list');

  // Load Services preview
  try {
    const data = await api('/api/services');
    const list = Array.isArray(data.services) ? data.services.slice(0, 5) : [];
    if (sBox) {
      if (!list.length) {
        sBox.innerHTML = `<div class="mu" style="font-size: 13px; padding: 16px 20px;">${t('services.empty', 'No services found.')}</div>`;
      } else {
        sBox.innerHTML = '';
        list.forEach((u) => {
          const row = document.createElement('div');
          row.className = 'row';
          const isRunning = !!u.active;
          const statusTag = isRunning
            ? `<span class="tag ok" style="width: 88px;"><span class="dot"></span>${t('services.running', 'Running')}</span>`
            : `<span class="tag er" style="width: 88px;"><span class="dot"></span>${t('services.stopped', 'Stopped')}</span>`;

          row.innerHTML = `
            ${statusTag}
            <div style="flex: 1; min-width: 140px;">
              <div class="mono" style="font-weight: 500;"></div>
              <div class="mu" style="font-size: 13px;"></div>
            </div>
            <span class="mu mono" style="font-size: 12px;">${isRunning ? 'up' : 'inactive'}</span>
          `;
          row.querySelector('div.mono').textContent = u.name;
          row.querySelector('div.mu').textContent = u.description ||
            (u.enabled ? t('services.enabled', 'enabled') : t('services.disabled', 'disabled'));
          sBox.appendChild(row);
        });
      }
    }
  } catch {
    if (sBox) sBox.innerHTML = `<div class="error" role="status" style="font-size: 13px; padding: 16px 20px;">${t('dash.servicesUnavailable', 'Services could not be loaded.')}</div>`;
  }

  if (!metricsError.isConnected) return;

  // Load Recent Activity preview
  try {
    const data = await api('/api/audit?page=1&page_size=3');
    const entries = Array.isArray(data.entries) ? data.entries : [];
    if (aBox) {
      if (!entries.length) {
        aBox.innerHTML = `<div class="mu" style="font-size: 13px; padding: 16px 20px;">${t('activity.empty', 'No activity yet.')}</div>`;
      } else {
        aBox.innerHTML = '';
        entries.forEach((e) => {
          const row = document.createElement('div');
          row.className = 'row';
          row.style.gap = '10px';
          const isSuccess = e.status === 'success';
          const tagClass = isSuccess ? 'tag ok' : 'tag er';
          const statusLabel = isSuccess ? 'OK' : 'Failed';
          const timeStr = formatRelativeTime(e.timestamp);

          row.innerHTML = `
            <span class="${tagClass}">${statusLabel}</span>
            <div style="flex: 1; min-width: 0;">
              <div class="mono" style="font-size: 13px;"></div>
              <div class="mu" style="font-size: 12px;"></div>
            </div>
            <span class="mu" style="font-size: 12px;">${timeStr}</span>
          `;
          row.querySelector('div.mono').textContent = e.event_code;
          row.querySelector('div.mu').textContent = `${e.username} → ${e.target || '—'}`;
          aBox.appendChild(row);
        });
      }
    }
  } catch {
    if (aBox) aBox.innerHTML = `<div class="error" role="status" style="font-size: 13px; padding: 16px 20px;">${t('dash.activityUnavailable', 'Recent activity could not be loaded.')}</div>`;
  }

  // --- Metrics Polling & Dynamic Sparkline Updates ---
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
    if (!Array.isArray(net) || !net.length || !net.every(n => Number.isFinite(n[field]) && n[field] >= 0)) return null;
    return net.reduce((s, n) => s + n[field], 0);
  }
  function updateChart(svgId, buffer, newVal, maxVal = 100) {
    if (Number.isFinite(newVal)) {
      buffer.push(newVal);
      if (buffer.length > HISTORY_LIMIT) buffer.shift();
    } else {
      // Do not plot missing observations as zero or bridge missing intervals.
      buffer.length = 0;
    }
    const polyline = container.querySelector(`#${svgId} polyline`);
    if (polyline) polyline.setAttribute('points', generatePoints(buffer, maxVal));
  }

  async function fetchMetrics() {
    try {
      const sample = await api('/api/system/metrics');
      if (!metricsError.isConnected) return;
      applyMetrics(sample);
      metricsError.hidden = true;
    } catch {
      metricsError.textContent = t('dash.metricsUnavailable', 'Live metrics could not be refreshed. Retrying…');
      metricsError.hidden = false;
    }
  }

  function applyMetrics(d) {
    if (!d || typeof d !== 'object') return;
    const cpu = d.cpu || {}, mem = d.memory || {}, net = d.network || [];
    const set = (id, txt) => { const el = container.querySelector('#' + id); if (el) el.textContent = txt; };
    const bar = (id, pct) => { const el = container.querySelector('#' + id + '-bar'); if (el) el.style.width = (Number.isFinite(pct) ? Math.min(100, Math.max(0, pct)) : 0) + '%'; };

    // CPU
    const cpuPct = Number.isFinite(cpu.percent) ? Math.round(cpu.percent) : null;
    set('dash-cpu-value', cpuPct === null ? '—' : cpuPct + '%');
    bar('dash-cpu', cpuPct);
    updateChart('dash-cpu-chart', cpuHistory, cpuPct, 100);

    const load1 = Number.isFinite(cpu.load1) ? cpu.load1.toFixed(2) : '—';
    set('dash-cpu-detail', `load ${load1}`);
    if (cpu.cores != null) {
      set('dash-cpu-cores', `${cpu.cores} cores`);
    }

    // Memory
    const memPct = Number.isFinite(mem.percent) ? Math.round(mem.percent) : null;
    set('dash-memory-value', memPct === null ? '—' : memPct + '%');
    bar('dash-memory', memPct);
    updateChart('dash-memory-chart', memHistory, memPct, 100);
    if (mem.total_bytes && mem.used_bytes != null) {
      set('dash-memory-used', `${formatGB(mem.used_bytes)} of ${formatGB(mem.total_bytes)} used`);
    }

    // Disk
    const disk = rootDisk(d.disks);
    const diskPct = disk && Number.isFinite(disk.percent) ? Math.round(disk.percent) : null;
    set('dash-disk-value', diskPct === null ? '—' : diskPct + '%');
    bar('dash-disk', diskPct);
    updateChart('dash-disk-chart', diskHistory, diskPct, 100);
    if (disk && disk.total_bytes && disk.used_bytes != null) {
      set('dash-disk-used', `${formatGB(disk.used_bytes)} of ${formatGB(disk.total_bytes)} used`);
      if (disk.path) set('dash-disk-mount', disk.path + (disk.fs_type ? ` (${disk.fs_type})` : ''));
    }

    // Network
    const rx = netRate(net, 'rx_bytes_per_sec');
    const tx = netRate(net, 'tx_bytes_per_sec');
    const rxFormatted = formatRate(rx);
    const txFormatted = formatRate(tx);
    set('dash-network-value', rxFormatted);
    set('dash-network-rate', `↓ ${rxFormatted} · ↑ ${txFormatted}`);
    if (net[0]?.name) {
      set('dash-network-iface', net[0].name);
    }
    const netTotalMb = rx === null || tx === null ? null : ((rx + tx) * 8) / 1e6;
    bar('dash-network', netTotalMb);
    updateChart('dash-network-chart', netHistory, netTotalMb, 100);
  }

  if (metricsError.isConnected) {
    fetchMetrics();
    metricsTimer = setInterval(fetchMetrics, METRICS_POLL_MS);
  }
}

function formatRelativeTime(iso) {
  const d = new Date(iso);
  if (isNaN(d.getTime())) return '—';
  const diffSec = Math.floor((Date.now() - d.getTime()) / 1000);
  if (diffSec < 60) return 'just now';
  if (diffSec < 3600) return `${Math.floor(diffSec / 60)} min ago`;
  if (diffSec < 86400) return `${Math.floor(diffSec / 3600)} h ago`;
  return d.toLocaleDateString(getLanguage(), { month: 'short', day: 'numeric' });
}

export function unmount() {
  if (metricsTimer) {
    clearInterval(metricsTimer);
    metricsTimer = null;
  }
}
