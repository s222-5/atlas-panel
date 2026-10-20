// Files View — placeholder; CodeMirror 6 smoke test via vendored ESM + import map.
// The file manager backend (internal/filemanager) is not implemented yet; the
// editor below proves the vendored CodeMirror closure loads and renders.
import { t } from '../core/i18n.js';
import { basicSetup } from 'codemirror';
import { EditorState } from '@codemirror/state';
import { EditorView } from '@codemirror/view';
import { html } from '@codemirror/lang-html';

let view = null;

const theming = EditorView.theme({
  '&': { color: 'var(--tx)', backgroundColor: 'var(--sf2)', fontSize: '13px' },
  '.cm-content': { fontFamily: 'ui-monospace, Menlo, Consolas, monospace', padding: '10px 0' },
  '.cm-gutters': { backgroundColor: 'var(--sf)', color: 'var(--mu)', border: 'none' },
  '.cm-activeLine': { backgroundColor: 'color-mix(in srgb, var(--ac) 8%, transparent)' },
});

export async function mount(container) {
  container.innerHTML = `
    <div class="cd">
      <h2 style="font-size: 18px; margin: 0 0 8px;">${t('nav.files', 'Files')}</h2>
      <p class="hint">${t('files.backendPending', 'File manager backend is not wired yet; CodeMirror 6 below is a live smoke test of the vendored editor.')}</p>
      <div id="files-editor-host" style="border: 1px solid var(--bd); border-radius: 8px; overflow: hidden; min-height: 240px; margin-top: 12px;"></div>
    </div>
  `;

  const host = container.querySelector('#files-editor-host');
  view = new EditorView({
    parent: host,
    state: EditorState.create({
      doc: [
        '<!-- Atlas Panel — CodeMirror 6 (vendored, no runtime download) -->',
        '<p>File tree, split panes, upload/download and previews arrive with the</p>',
        '<p>file manager backend (internal/filemanager).</p>',
        '',
      ].join('\n'),
      extensions: [basicSetup, theming, html()],
    }),
  });
}

export function unmount() {
  if (view) {
    view.destroy();
    view = null;
  }
}

