import { readFile } from 'node:fs/promises';
import { join } from 'node:path';
import {
  acceptDialog, button, credentials, expect, expectMissingHome, get, nav, openDashboard, post, provision, test,
} from '../fixture/atlas.js';

test.beforeEach(({ diagnostics }) => expectMissingHome(diagnostics));

const label = (scope, name) => scope.getByText(name, { exact: true });
const contents = (context, path) => get(context.request, '/api/files/read?' + new URLSearchParams({ path }));
const list = (context, path) => get(context.request, '/api/files/list?' + new URLSearchParams({ path }));

async function openFiles(page, context, atlas) {
  await provision(context, atlas);
  await openDashboard(page);
  await nav(page, 'Files').click();
  const pane = page.locator('#paneA'); // File panes currently have no accessible names.
  await expect(label(pane, 'source')).toBeVisible();
  return pane;
}

async function fileMenu(page, item, name) {
  await item.click({ button: 'right' });
  return page.getByRole('menu').getByRole('button', { name });
}

test('labels the Linux workspace with the Atlas username and ignores unavailable favorites', async ({ page, context, atlas }) => {
  const source = join(atlas.files, 'source');
  await page.addInitScript(paths => {
    localStorage.setItem('atlas-file-favorites', JSON.stringify(paths));
  }, ['/etc', '/var/www', source]);
  // The portable fixture uses static roots. Mark its root as a Linux workspace.
  await page.route(url => url.pathname === '/api/files/list' && url.search === '?path=', async route => {
    const response = await route.fetch();
    await route.fulfill({ response, json: { ...await response.json(), workspace_root: atlas.files } });
  });
  const pane = await openFiles(page, context, atlas);
  const crumbs = pane.locator('#crumbsA');
  const favorites = page.locator('#f-favs-list');
  await expect(crumbs.getByRole('button')).toHaveText([credentials.username]);
  await expect(favorites.getByRole('button')).toHaveText([credentials.username, `${credentials.username}/source`]);
  await expect(button(page.locator('#f-tree-list'), 'source')).toBeVisible();
  await button(favorites, `${credentials.username}/source`).click();
  await expect(label(pane, 'sample.txt')).toBeVisible();
  await expect(crumbs.getByRole('button')).toHaveText([credentials.username, 'source']);
  await button(crumbs, credentials.username).click();
  await expect(label(pane, 'destination')).toBeVisible();
});

test('creates a folder and file, edits and saves, renames and searches', async ({ page, context, atlas }) => {
  const pane = await openFiles(page, context, atlas);
  const dir = join(atlas.files, 'work');
  await acceptDialog(page, () => button(page, 'New folder').click(), 'prompt', /new folder/i, 'work');
  await label(pane, 'work').dblclick();
  await expect(page.getByText('This folder is empty.').first()).toBeVisible();
  await acceptDialog(page, () => button(page, 'New file').click(), 'prompt', /new file/i, 'draft.txt');

  const draft = label(pane, 'draft.txt');
  await draft.dblclick();
  const editor = page.locator('[contenteditable="true"]').filter({ visible: true });
  await expect(editor).toBeEditable();
  await editor.fill('Saved from the browser');
  await page.getByRole('button', { name: /^Save(?: Ctrl S)?$/ }).click();
  await expect.poll(async () => (await contents(context, join(dir, 'draft.txt'))).content)
    .toBe('Saved from the browser');
  await button(page, 'Hide editor').click();

  const rename = await fileMenu(page, draft, /^Rename/);
  await acceptDialog(page, () => rename.click(), 'prompt', /new name/i, 'finished.txt');
  await expect(label(pane, 'finished.txt')).toBeVisible();
  await expect(draft).toHaveCount(0);
  expect(await contents(context, join(dir, 'finished.txt'))).toMatchObject({ content: 'Saved from the browser' });

  const search = page.getByRole('searchbox');
  await search.fill('does-not-exist');
  await expect(label(pane, 'finished.txt')).toHaveCount(0);
  await search.fill('finish');
  await expect(label(pane, 'finished.txt')).toBeVisible();
});

test('navigates two independent panes and copies and moves between directories', async ({ page, context, atlas }) => {
  const left = await openFiles(page, context, atlas);
  const right = page.locator('#paneB');
  const split = button(page, 'Split view');
  await split.click();
  await expect(split).toHaveAttribute('aria-pressed', 'true');
  await label(right, 'destination').dblclick();
  await expect(label(right, 'This folder is empty.')).toBeVisible();
  await label(left, 'source').dblclick();
  const sample = label(left, 'sample.txt');
  await expect(sample).toBeVisible();

  const destination = join(atlas.files, 'destination');
  const copy = await fileMenu(page, sample, /^Copy\b/);
  const copied = page.waitForResponse(r => r.url().endsWith('/api/files/copy') && r.ok());
  await acceptDialog(page, () => copy.click(), 'prompt', /destination/i, destination);
  await copied;
  expect(await contents(context, join(destination, 'sample.txt'))).toMatchObject({ content: 'Atlas fixture\n' });
  await expect(sample).toBeVisible();

  const move = await fileMenu(page, sample, /^Move to/);
  const target = join(atlas.files, 'moved');
  await post(context, '/api/files/mkdir', { path: target });
  await acceptDialog(page, () => move.click(), 'prompt', /destination/i, target);
  await expect(sample).toHaveCount(0);
  expect(await contents(context, join(target, 'sample.txt'))).toMatchObject({ content: 'Atlas fixture\n' });

  await split.click();
  await expect(split).toHaveAttribute('aria-pressed', 'false');
  await expect(right).toBeHidden();
});

test('uploads from the browser picker and downloads exactly the uploaded bytes', async ({ page, context, atlas }) => {
  const pane = await openFiles(page, context, atlas);
  const bytes = Buffer.from('Atlas upload\nwith UTF-8: Türkçe\n', 'utf8');
  const pickerEvent = page.waitForEvent('filechooser');
  await button(page, 'Upload').click();
  const picker = await pickerEvent;
  await picker.setFiles({ name: 'transfer.txt', mimeType: 'text/plain', buffer: bytes });
  const uploaded = label(pane, 'transfer.txt');
  await expect(uploaded).toBeVisible();
  const download = await fileMenu(page, uploaded, /^Download$/);
  const downloadedEvent = page.waitForEvent('download');
  await download.click();
  const downloaded = await downloadedEvent;
  expect(downloaded.suggestedFilename()).toBe('transfer.txt');
  expect(await readFile(await downloaded.path())).toEqual(bytes);
});

test('moves a file to trash and restores it through undo or the trash dialog', async ({ page, context, atlas }) => {
  const pane = await openFiles(page, context, atlas);
  await label(pane, 'source').dblclick();
  const sample = label(pane, 'sample.txt');
  const remove = await fileMenu(page, sample, /^Delete/);
  await acceptDialog(page, () => remove.click(), 'confirm', /move 1 selected item.*trash/i);
  await expect(sample).toHaveCount(0);
  await button(pane, 'Undo').click();
  const dialog = page.getByRole('dialog', { name: 'Undo action' });
  await expect(dialog.getByText(/Undo file_rename:/)).toBeVisible();
  await button(dialog, 'Undo').click();
  await expect(dialog).toBeHidden();
  await expect(sample).toBeVisible();

  const source = join(atlas.files, 'source');
  const path = join(source, 'sample.txt');
  expect(await contents(context, path)).toMatchObject({ content: 'Atlas fixture\n' });
  const moveAgain = await fileMenu(page, sample, /^Delete/);
  await acceptDialog(page, () => moveAgain.click(), 'confirm', /move 1 selected item.*trash/i);
  await expect(sample).toHaveCount(0);
  await button(page, 'Trash').click();
  const trash = page.getByRole('dialog', { name: 'Trash', exact: true });
  await expect(trash.getByText('sample.txt', { exact: true })).toBeVisible();
  await button(trash, 'Restore').click();
  await expect(trash.getByText('Trash is empty.')).toBeVisible();
  await button(trash, 'Close').click();
  await expect(sample).toBeVisible();
  expect(await contents(context, path)).toMatchObject({ content: 'Atlas fixture\n' });
});
