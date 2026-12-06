import { t } from '../core/i18n.js';
import { getState } from '../core/state.js';
import { isLightTheme, onThemeChange } from '../core/theme.js';
import { Terminal } from '@xterm/xterm';
import { FitAddon } from '@xterm/addon-fit';
import { WebLinksAddon } from '@xterm/addon-web-links';

let term = null;
let fit = null;
let observer = null;
let ws = null;
let reconnectTimer = null;
let unsubscribeTheme = null;

function getTerminalTheme(isLight) {
  return isLight ? {
    background: '#fbfcfd',
    foreground: '#1b2430',
    cursor: '#1f6feb',
    selectionBackground: 'rgba(31, 111, 235, 0.2)',
    black: '#1b2430',
    green: '#0f7a54',
    yellow: '#b45309',
    blue: '#1f6feb',
    red: '#c9313d',
    white: '#6a7888',
    brightBlack: '#566274',
    brightGreen: '#0f7a54',
    brightYellow: '#b45309',
    brightBlue: '#1f6feb',
    brightRed: '#c9313d',
    brightWhite: '#17202b',
  } : {
    background: '#0a0e14',
    foreground: '#d7dde8',
    cursor: '#5fd39b',
    selectionBackground: 'rgba(47, 129, 247, 0.3)',
    black: '#0a0e14',
    green: '#3fb950',
    yellow: '#d29922',
    blue: '#2f81f7',
    red: '#f85149',
    white: '#c9d1d9',
    brightBlack: '#566274',
    brightGreen: '#5fd39b',
    brightYellow: '#ff9b3d',
    brightBlue: '#5b9cff',
    brightRed: '#f0616d',
    brightWhite: '#e7ecf3',
  };
}

function applyTerminalTheme(isLight) {
  if (!term) return;
  term.options.theme = getTerminalTheme(isLight);
}

export async function mount(container) {
  const username = getState().user?.username || 'admin';
  const hostname = window.location.hostname || 'srv-eu-01';

  container.innerHTML = `
    <div style="display: flex; flex-direction: column; gap: 16px; height: 100%; min-height: 0; flex: 1;">
      <!-- Terminal Window Card -->
      <div style="flex: 1; min-height: 520px; background: var(--tmb); border: 1px solid var(--bd); border-radius: 12px; display: flex; flex-direction: column; overflow: hidden;">
        <!-- Window title bar -->
        <div style="display: flex; align-items: center; justify-content: space-between; padding: 10px 16px; border-bottom: 1px solid var(--bd); background: var(--sb);">
          <div style="display: flex; align-items: center; gap: 10px;">
            <span id="term-account" class="mono mu" style="font-size: 12px;"></span>
            <span id="term-status" class="tag"><span class="dot"></span>${t('terminal.disconnected', 'Disconnected')}</span>
          </div>
          <div style="display: flex; gap: 6px;">
            <button type="button" id="term-btn-reconnect" class="bt sm g">
              <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M20 12a8 8 0 1 1-2.3-5.7M20 4v5h-5"></path></svg>
              ${t('terminal.reconnect', 'Reconnect')}
            </button>
            <button type="button" id="term-btn-clear" class="bt sm g">${t('terminal.clear', 'Clear')}</button>
          </div>
        </div>

        <!-- Terminal Host -->
        <div id="term-host" style="flex: 1; min-height: 440px; padding: 8px 12px; overflow: hidden;"></div>
      </div>

      <!-- Quick Keys Toolbar -->
      <div style="display: flex; gap: 8px; flex-wrap: wrap; align-items: center;">
        <span class="lbl" style="margin-right: 4px;">Quick keys</span>
        <button type="button" class="bt sm mono key-btn" data-key="">Esc</button>
        <button type="button" class="bt sm mono key-btn" data-key="	">Tab</button>
        <button type="button" class="bt sm mono key-btn" data-key="">Ctrl+C</button>
        <button type="button" class="bt sm mono key-btn" data-key="">Ctrl+D</button>
        <button type="button" class="bt sm mono key-btn" data-key="[A" aria-label="Arrow up">↑</button>
        <button type="button" class="bt sm mono key-btn" data-key="[B" aria-label="Arrow down">↓</button>
      </div>
    </div>
  `;

  const host = container.querySelector('#term-host');
  container.querySelector('#term-account').textContent = `${username}@${hostname}: ~`;
  const cs = getComputedStyle(document.documentElement);
  const pick = (name, fallback) => cs.getPropertyValue(name).trim() || fallback;

  term = new Terminal({
    convertEol: true,
    cursorBlink: true,
    fontSize: 13,
    fontFamily: '"IBM Plex Mono", ui-monospace, Menlo, Consolas, monospace',
    theme: getTerminalTheme(isLightTheme()),
  });

  unsubscribeTheme = onThemeChange((isLight) => {
    applyTerminalTheme(isLight);
  });

  fit = new FitAddon();
  term.loadAddon(fit);
  term.loadAddon(new WebLinksAddon());
  term.open(host);

  try {
    fit.fit();
  } catch {}

  observer = new ResizeObserver(() => {
    try {
      fit.fit();
      sendResize();
    } catch {}
  });
  observer.observe(host);

  term.onData((data) => {
    if (ws && ws.readyState === WebSocket.OPEN) {
      ws.send(data);
    }
  });

  container.querySelector('#term-btn-clear')?.addEventListener('click', () => {
    term?.clear();
    term?.focus();
  });

  container.querySelector('#term-btn-reconnect')?.addEventListener('click', () => {
    connectWS(container);
  });

  container.querySelectorAll('.key-btn').forEach((btn) => {
    btn.addEventListener('click', () => {
      const k = btn.dataset.key;
      if (k && ws && ws.readyState === WebSocket.OPEN) {
        ws.send(k);
        term?.focus();
      }
    });
  });

  connectWS(container);
}

function connectWS(container) {
  if (ws) {
    try { ws.close(); } catch {}
    ws = null;
  }

  const statusEl = container.querySelector('#term-status');
  if (statusEl) {
    statusEl.className = 'tag';
    statusEl.innerHTML = '<span class="dot"></span>… ' + t('terminal.disconnected', 'Connecting');
  }

  const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
  const url = `${proto}//${window.location.host}/api/terminal/ws`;

  try {
    ws = new WebSocket(url);
    ws.binaryType = 'arraybuffer';
  } catch (err) {
    if (statusEl) {
      statusEl.className = 'tag er';
      statusEl.innerHTML = '<span class="dot"></span>⚠ Error';
    }
    return;
  }

  ws.onopen = () => {
    if (statusEl) {
      statusEl.className = 'tag ok';
      statusEl.innerHTML = '<span class="dot"></span>' + t('terminal.connected', 'Connected');
    }
    try {
      fit?.fit();
      sendResize();
    } catch {}
    term?.focus();
  };

  ws.onmessage = (event) => {
    if (event.data instanceof ArrayBuffer) {
      term?.write(new Uint8Array(event.data));
    } else {
      term?.write(event.data);
    }
  };

  ws.onclose = () => {
    if (statusEl) {
      statusEl.className = 'tag';
      statusEl.innerHTML = '<span class="dot"></span>' + t('terminal.disconnected', 'Disconnected');
    }
  };

  ws.onerror = () => {
    if (statusEl) {
      statusEl.className = 'tag er';
      statusEl.innerHTML = '<span class="dot"></span>' + t('terminal.disconnected', 'Disconnected');
    }
  };
}

function sendResize() {
  if (ws && ws.readyState === WebSocket.OPEN && term) {
    ws.send(
      JSON.stringify({
        type: 'resize',
        rows: term.rows,
        cols: term.cols,
      })
    );
  }
}

export function unmount() {
  if (unsubscribeTheme) {
    unsubscribeTheme();
    unsubscribeTheme = null;
  }
  if (reconnectTimer) {
    clearTimeout(reconnectTimer);
    reconnectTimer = null;
  }
  if (ws) {
    try { ws.close(); } catch {}
    ws = null;
  }
  if (observer) {
    observer.disconnect();
    observer = null;
  }
  if (term) {
    term.dispose();
    term = null;
    fit = null;
  }
}
