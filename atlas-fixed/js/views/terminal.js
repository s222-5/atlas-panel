// Terminal View — interactive PTY session via WebSocket (design doc §8.5).
import { t } from '../core/i18n.js';
import { Terminal } from '@xterm/xterm';
import { FitAddon } from '@xterm/addon-fit';
import { WebLinksAddon } from '@xterm/addon-web-links';

let term = null;
let fit = null;
let observer = null;
let ws = null;
let reconnectTimer = null;

export async function mount(container) {
  container.innerHTML = `
    <div class="cd">
      <div style="display: flex; align-items: center; justify-content: space-between; margin-bottom: 8px;">
        <div style="display: flex; align-items: center; gap: 10px;">
          <h2 style="font-size: 18px; margin: 0;">${t('nav.terminal', 'Terminal')}</h2>
          <span id="term-status" class="badge bdg-norm" style="font-size: 11px;">○ ${t('terminal.disconnected', 'Disconnected')}</span>
        </div>
        <div class="toolbar" style="margin: 0;">
          <button type="button" id="term-btn-reconnect" class="bt btn-sm">${t('terminal.reconnect', 'Reconnect')}</button>
          <button type="button" id="term-btn-clear" class="bt btn-sm">${t('terminal.clear', 'Clear')}</button>
        </div>
      </div>
      <p class="hint">${t('terminal.hint', 'Interactive shell terminal. Every session start/end is audited.')}</p>

      <!-- Terminal Host Element -->
      <div id="term-host" class="mo" style="background: var(--tmb); color: var(--tmt); border: 1px solid var(--bd); border-radius: 8px; padding: 8px; min-height: 380px; margin-top: 10px;"></div>

      <!-- Quick keys toolbar (useful for tablet/mobile: §8.5) -->
      <div id="term-quick-keys" style="display: flex; flex-wrap: wrap; gap: 6px; margin-top: 10px;">
        <button type="button" class="bt btn-sm key-btn" data-key="\x1b">Esc</button>
        <button type="button" class="bt btn-sm key-btn" data-key="\t">Tab</button>
        <button type="button" class="bt btn-sm key-btn" data-key="\x03">Ctrl+C</button>
        <button type="button" class="bt btn-sm key-btn" data-key="\x04">Ctrl+D</button>
        <button type="button" class="bt btn-sm key-btn" data-key="\x1b[A">↑</button>
        <button type="button" class="bt btn-sm key-btn" data-key="\x1b[B">↓</button>
      </div>
    </div>
  `;

  const host = container.querySelector('#term-host');
  const cs = getComputedStyle(host);
  const pick = (name, fallback) => cs.getPropertyValue(name).trim() || fallback;

  term = new Terminal({
    convertEol: true,
    cursorBlink: true,
    fontSize: 13,
    fontFamily: 'ui-monospace, Menlo, Consolas, monospace',
    theme: {
      background: pick('--tmb', '#0a0e14'),
      foreground: pick('--tmt', '#d7dde8'),
      cursor: pick('--tmg', '#5fd39b'),
    },
  });

  fit = new FitAddon();
  term.loadAddon(fit);
  term.loadAddon(new WebLinksAddon());
  term.open(host);

  try {
    fit.fit();
  } catch {
    /* transient size */
  }

  observer = new ResizeObserver(() => {
    try {
      fit.fit();
      sendResize();
    } catch {
      /* ignore */
    }
  });
  observer.observe(host);

  // Send terminal typing to websocket
  term.onData((data) => {
    if (ws && ws.readyState === WebSocket.OPEN) {
      ws.send(data);
    }
  });

  // Action buttons
  container.querySelector('#term-btn-clear')?.addEventListener('click', () => {
    term?.clear();
    term?.focus();
  });

  container.querySelector('#term-btn-reconnect')?.addEventListener('click', () => {
    connectWS(container);
  });

  // Quick keys buttons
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
    try {
      ws.close();
    } catch {
      /* ignore */
    }
    ws = null;
  }

  const statusEl = container.querySelector('#term-status');
  if (statusEl) {
    statusEl.className = 'badge bdg-norm';
    statusEl.textContent = '… Connecting';
  }

  const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
  const url = `${proto}//${window.location.host}/api/terminal/ws`;

  try {
    ws = new WebSocket(url);
    ws.binaryType = 'arraybuffer';
  } catch (err) {
    if (statusEl) {
      statusEl.className = 'badge bdg-root';
      statusEl.textContent = '⚠ Error';
    }
    return;
  }

  ws.onopen = () => {
    if (statusEl) {
      statusEl.className = 'badge bdg-ok';
      statusEl.textContent = '● ' + t('terminal.connected', 'Connected');
    }
    try {
      fit?.fit();
      sendResize();
    } catch {
      /* ignore */
    }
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
      statusEl.className = 'badge bdg-norm';
      statusEl.textContent = '○ ' + t('terminal.disconnected', 'Disconnected');
    }
  };

  ws.onerror = () => {
    if (statusEl) {
      statusEl.className = 'badge bdg-root';
      statusEl.textContent = '⚠ ' + t('terminal.disconnected', 'Disconnected');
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
  if (reconnectTimer) {
    clearTimeout(reconnectTimer);
    reconnectTimer = null;
  }
  if (ws) {
    try {
      ws.close();
    } catch {
      /* ignore */
    }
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
