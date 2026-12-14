import { button, expect, expectMissingHome, get, heading, nav, openDashboard, provision, test } from '../fixture/atlas.js';

test('dashboard renders live metrics and navigates through its quick actions', async ({ page, context, atlas }) => {
  await provision(context, atlas);
  const metrics = page.waitForResponse(r => r.url().endsWith('/api/system/metrics') && r.ok());
  await openDashboard(page);
  const sample = await (await metrics).json();
  expect(sample.cpu.cores).toBeGreaterThan(0);
  expect(sample.memory.total_bytes).toBeGreaterThan(0);
  await expect(page.locator('#dash-memory-value')).toHaveText(/^\d+%$/);
  await expect(page.locator('#dash-network-value')).toHaveText(/^\d+\.\d Mb\/s$/);
  await expect(page.getByText('atlas-fixture.service', { exact: true })).toBeVisible();
  await button(page, 'Manage all').click();
  await expect(page.getByRole('heading', { name: 'Services', level: 1, exact: true })).toBeVisible();
  await expect(button(page, 'Start')).toBeDisabled();
});

test('dashboard retries metrics after a failed poll', async ({ page, context, atlas, diagnostics }) => {
  await provision(context, atlas);
  diagnostics.expectResponse('GET', '/api/system/metrics', 503);
  await page.route('**/api/system/metrics', route => route.fulfill({
    status: 503,
    json: { error: 'fixture metrics outage' },
  }), { times: 1 });
  const first = page.waitForResponse(r => r.url().endsWith('/api/system/metrics'));
  await page.goto('/');
  expect((await first).status()).toBe(503);
  const error = page.getByText('Live metrics could not be refreshed. Retrying…', { exact: true });
  await expect(error).toBeVisible();
  await expect(page.locator('#dash-cpu-value')).toHaveText('—');
  for (const id of ['cpu', 'memory', 'disk', 'network']) {
    await expect(page.locator(`#dash-${id}-chart polyline`)).toHaveAttribute('points', '');
  }
  await expect(page.locator('#dash-disk-mount')).toHaveText('—');
  await expect(page.locator('#dash-cpu-value')).toHaveText(/^\d+%$/, { timeout: 12_000 });
  await expect(page.locator('#dash-cpu-chart polyline')).toHaveAttribute('points', /^\d+,\d+$/);
  await expect(error).toBeHidden();
});

test('desktop theme and Turkish-English preferences survive reload', async ({ page, context, atlas }) => {
  await provision(context, atlas);
  await openDashboard(page);
  await nav(page, 'Profile').click();
  await button(page, 'Dark').click();
  const html = page.locator('html');
  await expect(html).toHaveAttribute('data-theme', 'dark');
  await page.getByRole('combobox').filter({ has: page.getByRole('option', { name: 'Türkçe' }) }).selectOption('tr');
  await expect(html).toHaveAttribute('lang', 'tr');
  await expect(nav(page, 'Dosyalar')).toBeVisible();
  await expect(page.getByText('Bu cihaz', { exact: true })).toBeVisible();
  await page.reload();
  await expect(heading(page, 'Kontrol paneli')).toBeVisible();
  await expect(html).toHaveAttribute('data-theme', 'dark');
  await expect(html).toHaveAttribute('lang', 'tr');
  await nav(page, 'Profil').click();
  await button(page, 'Açık').click();
  await page.getByRole('combobox').filter({ has: page.getByRole('option', { name: 'English' }) }).selectOption('en');
  await expect(html).toHaveAttribute('lang', 'en');
  await expect(nav(page, 'Files')).toBeVisible();
  await expect(page.getByText('This device', { exact: true })).toBeVisible();
  await expect(html).toHaveAttribute('data-theme', 'light');
});

test('compact navigation opens files and profile at a phone viewport', async ({ page, context, atlas, diagnostics }) => {
  expectMissingHome(diagnostics);
  await page.setViewportSize({ width: 390, height: 844 });
  await provision(context, atlas);
  await openDashboard(page);
  const mobileNav = page.getByRole('navigation', { name: 'Main navigation' });
  await expect(mobileNav).toBeVisible();
  await expect(page.getByRole('complementary')).toHaveCount(0);
  await button(mobileNav, 'Files').click();
  await expect(heading(page, 'Files')).toBeVisible();
  await expect(button(page, 'New file')).toBeVisible();
  await expect(page.locator('#crumbsA button').first()).toHaveText(atlas.files);
  await expect(button(page.locator('#crumbsA'), '/')).toHaveCount(0);
  await button(page.getByRole('banner'), 'Profile').click();
  await expect(heading(page, 'Profile')).toBeVisible();
  await expect(button(page, 'Set up 2FA')).toBeVisible();
});

test('terminal connects, disconnects, reconnects and closes on navigation (simulated transport)', async ({ page, context, atlas }) => {
  await provision(context, atlas);
  await openDashboard(page);
  const sockets = [];
  await page.routeWebSocket('**/api/terminal/ws', socket => {
    const connection = { socket, closed: false, messages: [] };
    sockets.push(connection);
    socket.onMessage(message => connection.messages.push(String(message)));
    socket.onClose(() => { connection.closed = true; });
  });

  await nav(page, 'Terminal').click();
  await expect(page.getByText('Connected', { exact: true })).toBeVisible();
  await expect.poll(() => sockets[0]?.messages.some(message => {
    if (!message.startsWith('{')) return false;
    const resize = JSON.parse(message);
    return resize.type === 'resize' && resize.rows > 0 && resize.cols > 0;
  })).toBe(true);
  await button(page, 'Esc').click();
  await expect.poll(() => sockets[0].messages).toContain('\x1b');

  await sockets[0].socket.close({ code: 1001, reason: 'fixture disconnect' });
  await expect(page.getByText('Disconnected', { exact: true })).toBeVisible();
  await button(page, 'Reconnect').click();
  await expect(page.getByText('Connected', { exact: true })).toBeVisible();
  expect(sockets).toHaveLength(2);
  await nav(page, 'Dashboard').click();
  await expect(heading(page, 'Dashboard')).toBeVisible();
  await expect.poll(() => sockets[1].closed).toBe(true);
  await expect(button(page, 'Reconnect')).toHaveCount(0);
  expect(await get(context.request, '/api/me')).toMatchObject({ role: 'superuser' });
});
