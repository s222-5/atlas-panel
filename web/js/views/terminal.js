// Terminal View — vendored xterm.js via import map (design pack: no runtime downloads).
// NOTE: the PTY/RPC backend (internal/terminal) is not implemented yet; the
// console below is a live xterm instance in "disconnected" state.
import { t } from '../core/i18n.js';
import { Terminal } from '@xterm/xterm';
import { FitAddon } from '@xterm/addon-fit';
import { WebLinksAddon } from '@xterm/addon-web-links';

let term = null;
let fit = null;
let observer = null;

export async function mount(container) {
  container.innerHTML = `
    <div class="cd">
      <h2 style="font-size: 18px; margin: 0 0 8px;">${t('nav.terminal', 'Terminal')}</h2>
      <p class="hint">${t('terminal.backendPending', 'PTY backend is not wired yet — the console below is live but disconnected.')}</p>
      <div id="term-host" class="mo" style="background: var(--tmb); color: var(--tmt); border: 1px solid var(--bd); border-radius: 8px; padding: 8px; min-height: 280px; margin-top: 12px;"></div>
    </div>
  `;

  const host = container.querySelector('#term-host');
  const cs = getComputedStyle(host);
  const pick = (name, fallback) => (cs.getPropertyValue(name).trim() || fallback);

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
  } catch { /* host may be zero-sized during transition */ }

  observer = new ResizeObserver(() => {
    try {
      fit.fit();
    } catch { /* ignore transient layout sizes */ }
  });
  observer.observe(host);

  term.writeln('Atlas Panel — xterm.js (vendored, no runtime download)');
  term.writeln(t('terminal.backendPending', 'PTY backend is not wired yet — the console below is live but disconnected.'));
  term.write('\r\n$ ');
}

export function unmount() {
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

