import { join } from 'node:path';
import {
  button, credentials, expect, get, nav, openDashboard, post, provision, test,
} from '../fixture/atlas.js';

const unit = 'atlas-fixture.service';
const serviceAction = action => ({ unit, action });
const serviceState = async context => (await get(context.request, '/api/services')).services;

test('root dialog gates service actions and audit undo restores the previous state', async ({ page, context, atlas }) => {
  await provision(context, atlas);
  await openDashboard(page);
  await nav(page, 'Services').click();
  await expect(page.getByText(unit, { exact: true })).toBeVisible();
  await expect(page.getByText('Stopped', { exact: true })).toBeVisible();
  await expect(button(page, 'Start')).toBeDisabled();
  await post(context, '/api/services/action', serviceAction('start'), 403);
  expect(await serviceState(context)).toMatchObject([{ name: unit, active: false }]);

  const dialog = page.getByRole('dialog', { name: 'Start root mode' });
  await button(page.getByRole('banner'), 'Enter root mode').click();
  await expect(dialog).toBeVisible();
  await button(dialog, 'Cancel').click();
  await expect(dialog).toBeHidden();
  await button(page.getByRole('banner'), 'Enter root mode').click();
  await dialog.getByLabel('Password', { exact: true }).fill(credentials.password);
  await button(dialog, 'Start root mode').click();
  await expect(dialog).toBeHidden();
  await expect(page.getByText(/^Root \d{2}:\d{2}$/)).toBeVisible();

  await button(page, 'Start').click();
  await expect(page.getByText('Running', { exact: true })).toBeVisible();
  expect(await serviceState(context)).toMatchObject([{ name: unit, active: true }]);

  await nav(page, 'Audit log').click();
  const row = page.getByRole('row').filter({ hasText: unit })
    .filter({ has: page.getByRole('cell', { name: 'OK', exact: true }) });
  await expect(row.getByRole('cell', { name: credentials.username, exact: true })).toBeVisible();
  await button(row, 'Undo').click();
  const preview = page.getByRole('dialog', { name: 'Undo action' });
  await expect(preview.getByText(/Undo service_toggle:/)).toBeVisible();
  await button(preview, 'Undo').click();
  await expect(preview).toBeHidden();

  await nav(page, 'Services').click();
  await expect(page.getByText('Stopped', { exact: true })).toBeVisible();
  const { entries } = await get(context.request, '/api/audit');
  const action = entries.find(item => item.target === unit && item.status === 'success' && item.params?.action === 'start');
  expect(action).toBeDefined();
  const undo = { audit_log_id: action.id };
  expect(await post(context, '/api/undo/preview', undo)).toMatchObject({ root_required: true, redoable: true });
  await nav(page, 'Audit log').click();
  await button(page.getByRole('row').filter({ hasText: unit }), 'Redo').click();
  await expect.poll(async () => (await serviceState(context))[0].active).toBe(true);
  await nav(page, 'Services').click();
  await expect(page.getByText('Running', { exact: true })).toBeVisible();

  await nav(page, 'Profile').click();
  const ended = page.waitForResponse(r => r.url().endsWith('/api/root/end') && r.ok());
  await button(page, 'End now').click();
  await ended;
  expect(await get(context.request, '/api/me')).toMatchObject({ root_active: false });
  await openDashboard(page);
  await nav(page, 'Services').click();
  await expect(button(page, 'Stop')).toBeDisabled();
  await post(context, '/api/services/action', serviceAction('stop'), 403);
});

test('root expiry disables service operations server-side', async ({ context, atlas }) => {
  await provision(context, atlas);
  expect(await post(context, '/api/root/start', { password: credentials.password, duration: 2 }))
    .toMatchObject({ root_active: true });
  await expect.poll(async () => (await get(context.request, '/api/me')).root_active).toBe(false);
  await post(context, '/api/services/action', serviceAction('start'), 403);
  expect(await serviceState(context)).toMatchObject([{ name: unit, active: false }]);
});

test('root mode is shared by the same account and survives logout', async ({ context, atlas, browser }) => {
  await provision(context, atlas);
  const other = await browser.newContext({ baseURL: atlas.url, ignoreHTTPSErrors: true });
  try {
    await get(other.request, '/api/setup/status');
    await post(other, '/api/login', credentials);
    expect(await get(other.request, '/api/me')).toMatchObject({ root_active: false });

    await post(context, '/api/root/start', { password: credentials.password });
    expect(await get(other.request, '/api/me')).toMatchObject({ root_active: true });
    await post(context, '/api/logout');
    expect(await get(other.request, '/api/me')).toMatchObject({ root_active: true });

    await get(context.request, '/api/setup/status');
    await post(context, '/api/login', credentials);
    await post(other, '/api/root/end');
    expect(await get(context.request, '/api/me')).toMatchObject({ root_active: false });
  } finally {
    await other.close();
  }
});

test('service controls enable, disable, restart and stop only the simulated unit', async ({ page, context, atlas }) => {
  await provision(context, atlas);
  await post(context, '/api/root/start', { password: credentials.password });
  await openDashboard(page);
  await nav(page, 'Services').click();
  for (const [action, outcome, label] of [
    ['Enable', { enabled: true }, 'Atlas Fixture Service · enabled'],
    ['Disable', { enabled: false }, 'Atlas Fixture Service · disabled'],
    ['Restart', { active: true }, 'Running'],
    ['Stop', { active: false }, 'Stopped'],
  ]) {
    const response = page.waitForResponse(r => r.url().endsWith('/api/services/action') && r.request().method() === 'POST');
    await button(page, action).click();
    const result = await response;
    expect(result.status()).toBe(200);
    expect(await result.json()).toMatchObject({ after: outcome, reversible: action !== 'Restart' });
    await expect(page.getByText(label, { exact: true })).toBeVisible();
    expect(await serviceState(context)).toMatchObject([{ name: unit, ...outcome }]);
  }
});

test('a normal account cannot use owner privileges or undo the owner’s changes', async ({ page, context, atlas, browser }) => {
  await provision(context, atlas);
  const member = { username: 'e2e-member', password: 'Fixture-Member-2026!' };
  await post(context, '/api/users', { ...member, role: 'user' }, 201);
  const ownerPath = join(atlas.files, 'owner.txt');
  const change = await post(context, '/api/files/write', { path: ownerPath, content: 'owner fixture' });
  expect(change.audit_id).toBeTruthy();
  await post(context, '/api/root/start', { password: credentials.password });

  const owner = await browser.newContext({ baseURL: atlas.url, ignoreHTTPSErrors: true, storageState: await context.storageState() });
  try {
    await context.clearCookies();
    await get(context.request, '/api/setup/status');
    await post(context, '/api/login', member);
    expect(await get(context.request, '/api/me')).toMatchObject({ username: member.username, root_active: false });
    await get(context.request, '/api/users', 403);
    await post(context, '/api/root/start', { password: member.password }, 403);
    await post(context, '/api/services/action', serviceAction('start'), 403);
    for (const path of ['/api/undo/preview', '/api/undo', '/api/redo']) {
      await post(context, path, { audit_log_id: change.audit_id }, 403);
    }

    const memberAudit = await get(context.request, '/api/audit');
    expect(memberAudit.entries.length).toBeGreaterThan(0);
    expect(memberAudit.entries.every(entry => entry.username === member.username)).toBe(true);
    expect((await get(owner.request, '/api/audit')).entries).toEqual(expect.arrayContaining([
      expect.objectContaining({ id: change.audit_id, username: credentials.username }),
      expect.objectContaining({ username: member.username, status: 'denied' }),
    ]));
    await openDashboard(page);
    await expect(nav(page, 'Accounts')).toHaveCount(0);
    await expect(button(page.getByRole('banner'), 'Enter root mode')).toHaveCount(0);
    await nav(page, 'Services').click();
    await expect(button(page, 'Start')).toBeDisabled();
    await expect(button(page, 'Enter root mode')).toHaveCount(0);
    await nav(page, 'Profile').click();
    await expect(button(page, 'Start root mode')).toHaveCount(0);
    await nav(page, 'Audit log').click();
    await expect(page.getByRole('cell', { name: member.username, exact: true }).first()).toBeVisible();
    await expect(page.getByRole('cell', { name: credentials.username, exact: true })).toHaveCount(0);
  } finally {
    await owner.close();
  }
});

test('undo preview reports a newer file change and default undo preserves it', async ({ page, context, atlas }) => {
  await provision(context, atlas);
  const path = join(atlas.files, 'source', 'sample.txt');
  const change = await post(context, '/api/files/write', { path, content: 'first revision' });
  expect(change.audit_id).toBeTruthy();
  const initialPreview = await post(context, '/api/undo/preview', { audit_log_id: change.audit_id });
  expect(initialPreview.conflict).toBeFalsy();
  await post(context, '/api/files/write', { path, content: 'newer revision' });
  const undo = { audit_log_id: change.audit_id };
  const preview = await post(context, '/api/undo/preview', undo);
  expect(preview.conflict).toBeTruthy();
  expect((await post(context, '/api/undo', undo, 409)).conflict.type).toBe(preview.conflict.type);
  const read = '/api/files/read?' + new URLSearchParams({ path });
  expect(await get(context.request, read)).toMatchObject({ content: 'newer revision' });

  await openDashboard(page);
  await nav(page, 'Audit log').click();
  const older = page.getByRole('row').filter({ has: page.locator(`[data-audit-id="${change.audit_id}"]`) });
  await button(older, 'Undo').click();
  const dialog = page.getByRole('dialog', { name: 'Undo action' });
  await expect(dialog.getByText(/^Conflict:/)).toBeVisible();
  await expect(dialog.getByLabel('Conflict strategy')).toHaveValue('cancel');
  await button(dialog, 'Cancel').click();
  await expect(dialog).toBeHidden();
});

test('previews and undoes both files from one directory copy', async ({ page, context, atlas }) => {
  await provision(context, atlas);
  const from = join(atlas.files, 'source');
  const to = join(atlas.files, 'destination');
  await post(context, '/api/files/write', { path: join(from, 'second.txt'), content: 'second' });
  const copied = await post(context, '/api/files/copy', { from, to });
  expect(copied.reversible).toBe(true);
  const request = { audit_log_id: copied.audit_id };
  const preview = await post(context, '/api/undo/preview', request);
  expect(preview.affected_paths.sort()).toEqual([join(to, 'sample.txt'), join(to, 'second.txt')]);

  await openDashboard(page);
  await nav(page, 'Audit log').click();
  const row = page.getByRole('row').filter({ has: page.locator(`[data-audit-id="${copied.audit_id}"]`) });
  await button(row, 'Undo').click();
  const dialog = page.getByRole('dialog', { name: 'Undo action' });
  await expect(dialog.getByText(join(to, 'sample.txt'), { exact: false })).toBeVisible();
  await expect(dialog.getByText(join(to, 'second.txt'), { exact: false })).toBeVisible();
  const undoResponse = page.waitForResponse(r => r.url().endsWith('/api/undo') && r.request().method() === 'POST');
  await button(dialog, 'Undo').click();
  const result = await undoResponse;
  expect(result.status()).toBe(200);
  expect((await result.json()).undone_ids).toHaveLength(2);
  await expect(dialog).toBeHidden();
  const list = await get(context.request, '/api/files/list?' + new URLSearchParams({ path: to }));
  expect(list.entries || []).toHaveLength(0);
});

test.describe('helper unavailable', () => {
  test.use({ helperMode: 'unavailable' });

  test('shows an error on the dashboard and the Services view without a host helper', async ({ page, context, atlas, diagnostics }) => {
    diagnostics.expectResponse('GET', '/api/services', 503);
    await provision(context, atlas);
    let release;
    const paused = new Promise(resolve => { release = resolve; });
    await page.route('**/api/services', async route => {
      await paused;
      await route.continue();
    }, { times: 1 });
    try {
      await page.goto('/');
      await expect(page.locator('#dash-services-list')).toContainText(/Loading|Refresh/);
    } finally {
      release();
    }
    await expect(page.getByText('Services could not be loaded.', { exact: true })).toBeVisible();
    await expect(page.locator('#dash-cpu-value')).toHaveText(/^\d+%$/);
    await nav(page, 'Services').click();
    await expect(page.getByText('helper unavailable', { exact: true })).toBeVisible();
    await expect(button(page, 'Start')).toHaveCount(0);
    await get(context.request, '/api/services', 503);
  });
});

test('dashboard and Services distinguish systemd runtime states', async ({ page, context, atlas }) => {
  await provision(context, atlas);
  const cases = [
    ['active', 'running', 'Running', 'tag ok'],
    ['inactive', 'dead', 'Stopped', 'tag'],
    ['failed', 'failed', 'Failed', 'tag er'],
    ['activating', 'start', 'Starting', 'tag rt'],
    ['deactivating', 'stop', 'Stopping', 'tag rt'],
    ['reloading', 'reload', 'Reloading', 'tag rt'],
    ['active', 'exited', 'Active', 'tag ok'],
    ['future-state', '', 'Unknown', 'tag'],
  ];
  const services = cases.map(([active_state, sub_state], i) => ({
    name: `atlas-status-${i}.service`, description: 'Status fixture',
    active_state, sub_state, active: active_state === 'active', enabled: false,
  }));
  await page.route('**/api/services', route => route.fulfill({ json: { services } }));
  await openDashboard(page);
  for (const [i, [state, , label, className]] of cases.slice(0, 5).entries()) {
    const row = page.locator('#dash-services-list .row').filter({ hasText: services[i].name });
    await expect(row.locator('.tag')).toHaveText(label);
    await expect(row.locator('.tag')).toHaveClass(className);
    await expect(row.locator('span.mu.mono')).toHaveText(state);
  }
  await nav(page, 'Services').click();
  for (const [i, [, , label, className]] of cases.entries()) {
    const row = page.locator('#services-list .row').filter({ hasText: services[i].name });
    await expect(row.locator('.tag')).toHaveText(label);
    await expect(row.locator('.tag')).toHaveClass(className);
    await expect(button(row, 'Start')).toBeDisabled();
  }
});

test('undo dialog traps keyboard focus during preview and restores the opener', async ({ page, context, atlas }) => {
  await provision(context, atlas);
  const path = join(atlas.files, 'source', 'sample.txt');
  const change = await post(context, '/api/files/write', { path, content: 'focus fixture' });
  await openDashboard(page);
  await nav(page, 'Audit log').click();
  const opener = button(page.getByRole('row').filter({
    has: page.locator(`[data-audit-id="${change.audit_id}"]`),
  }), 'Undo');
  let release;
  const paused = new Promise(resolve => { release = resolve; });
  await page.route('**/api/undo/preview', async route => {
    await paused;
    await route.continue();
  }, { times: 1 });
  const dialog = page.getByRole('dialog', { name: 'Undo action' });
  const cancel = button(dialog, 'Cancel');
  const confirm = button(dialog, 'Undo');
  try {
    await opener.click();
    await expect(cancel).toBeFocused();
    await expect(confirm).toBeDisabled();
    await page.keyboard.press('Tab');
    await expect(cancel).toBeFocused();
    await page.keyboard.press('Shift+Tab');
    await expect(cancel).toBeFocused();
  } finally {
    release();
  }
  await expect(confirm).toBeEnabled();
  await page.keyboard.press('Shift+Tab');
  await expect(confirm).toBeFocused();
  await page.keyboard.press('Tab');
  await expect(cancel).toBeFocused();
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
  await expect(opener).toBeFocused();
  await opener.click();
  await cancel.click();
  await expect(dialog).toBeHidden();
  await expect(opener).toBeFocused();
});

test('overlapping service refreshes share a request and render the full list', async ({ page, context, atlas }) => {
  await provision(context, atlas);
  await openDashboard(page);
  await expect(page.locator('#dash-services-list')).toContainText(unit);
  await nav(page, 'Services').click();
  await expect(page.locator('#services-list')).toContainText(unit);
  const services = Array.from({ length: 244 }, (_, i) => ({
    name: `sample-${i}.service`, active: false, active_state: 'inactive', load_state: 'unloaded',
  }));
  let calls = 0;
  let release;
  const paused = new Promise(resolve => { release = resolve; });
  await page.route('**/api/services', async route => {
    calls++;
    await paused;
    await route.fulfill({ json: { services } });
  });
  const refresh = page.locator('#services-refresh');
  try {
    await refresh.click();
    await expect.poll(() => calls).toBe(1);
    await refresh.evaluate(button => { button.click(); button.click(); });
  } finally {
    release();
  }
  await expect(page.locator('#services-list .row')).toHaveCount(244);
  await expect(page.locator('#services-list')).toContainText('sample-243.service');
  expect(calls).toBe(1);
  await refresh.click();
  await expect.poll(() => calls).toBe(2);
});
