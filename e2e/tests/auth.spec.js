import { createHmac } from 'node:crypto';
import {
  acceptDialog, button, credentials, expect, get, heading, loginForm, nav,
  openDashboard, post, provision, test,
} from '../fixture/atlas.js';

test('first-time setup needs a valid token and is single-use', async ({ page, context, atlas, diagnostics }) => {
  diagnostics.expectResponse('GET', '/api/me', 401); // Anonymous SPA bootstrap.
  diagnostics.expectResponse('POST', '/api/setup', 403);
  await page.goto('/');
  await expect(heading(page, 'First-time setup').first()).toBeVisible();
  const token = page.getByLabel('Setup token');
  await token.fill('invalid-fixture-token');
  await page.getByLabel('Username', { exact: true }).fill(credentials.username);
  await page.getByLabel('Password (min. 12 characters)').fill(credentials.password);
  await button(page, 'Create superuser').click();
  await expect(page.getByText('invalid setup token', { exact: true })).toBeVisible();

  await token.fill(atlas.token);
  await button(page, 'Create superuser').click();
  await expect(page.locator('#dash-cpu-value')).toHaveText(/^\d+%$/);
  expect(await get(context.request, '/api/me')).toMatchObject({ username: credentials.username, role: 'superuser' });
  expect(await get(context.request, '/api/setup/status')).toEqual({ needed: false });
  await post(context, '/api/setup', { ...credentials, token: atlas.token }, 409);
});

test('invalid credentials, login, reload and logout enforce the session boundary', async ({ page, context, atlas, diagnostics }) => {
  await provision(context, atlas);
  await post(context, '/api/logout', {});
  for (const path of ['/api/me', '/api/files/list', '/api/audit', '/api/terminal/ws']) {
    expect((await context.request.get(path)).status(), path).toBe(401);
  }
  expect((await context.request.post('/api/login', { data: credentials })).status()).toBe(403);
  diagnostics.expectResponse('GET', '/api/me', 401);
  diagnostics.expectResponse('POST', '/api/login', 401);
  await page.goto('/');
  await loginForm(page, { ...credentials, password: 'wrong-fixture-password' });
  await expect(page.getByText('invalid credentials', { exact: true })).toBeVisible();
  await loginForm(page);
  await expect(page.locator('#dash-cpu-value')).toHaveText(/^\d+%$/);

  const cookies = await context.cookies();
  expect(cookies).toEqual(expect.arrayContaining([
    expect.objectContaining({ name: 'atlas_session', httpOnly: true, secure: true, sameSite: 'Strict' }),
    expect.objectContaining({ name: 'atlas_csrf', httpOnly: false, secure: true, sameSite: 'Strict' }),
  ]));
  await openDashboard(page);
  const logout = page.waitForResponse(response => response.url().endsWith('/api/logout') && response.status() === 200);
  await button(page, 'Sign out').click();
  await logout;
  await expect(button(page, 'Sign in')).toBeVisible();
  await get(context.request, '/api/me', 401);
});

test('profile revokes a second login while keeping the current session', async ({ browser, page, context, atlas }) => {
  await provision(context, atlas);
  const other = await browser.newContext({ baseURL: atlas.url, ignoreHTTPSErrors: true });
  try {
    await get(other.request, '/api/setup/status');
    await post(other, '/api/login', credentials);
    await openDashboard(page);
    await nav(page, 'Profile').click();
    await expect(page.getByText('This device', { exact: true })).toBeVisible();
    await acceptDialog(page, () => button(page, 'Revoke').click(), 'confirm', /revoke this session/i);
    await expect(button(page, 'Revoke')).toHaveCount(0);
    await get(other.request, '/api/me', 401);
    expect(await get(context.request, '/api/me')).toMatchObject({ username: credentials.username });
  } finally {
    await other.close();
  }
});

function totp(secret) {
  // RFC 6238 with SHA-1 and a 30-second step, using only the temporary account's secret.
  const alphabet = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567';
  const bits = [...secret].map(char => alphabet.indexOf(char).toString(2).padStart(5, '0')).join('');
  const key = Buffer.from((bits.match(/.{8}/g) ?? []).map(byte => parseInt(byte, 2)));
  const counter = Buffer.alloc(8);
  counter.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30_000)));
  const digest = createHmac('sha1', key).update(counter).digest();
  const offset = digest.at(-1) & 15;
  return String((digest.readUInt32BE(offset) & 0x7fffffff) % 1_000_000).padStart(6, '0');
}

test('TOTP enrollment, login challenge and disable use a disposable account', async ({ page, context, atlas, diagnostics }) => {
  await provision(context, atlas);
  await openDashboard(page);
  await nav(page, 'Profile').click();
  await button(page, 'Set up 2FA').click();
  const enrollment = page.getByRole('dialog', { name: 'Set up two-factor authentication' });
  const key = enrollment.locator('code');
  await expect(key).toHaveText(/^[A-Z2-7]+$/);
  const secret = await key.innerText();
  await enrollment.getByLabel('Authentication code').fill(totp(secret));
  await button(enrollment, 'Verify & Enable').click();
  const backup = page.getByRole('dialog', { name: 'Backup codes' });
  const firstCode = backup.getByText(/^[A-Z2-9]{8}$/).first();
  await expect(firstCode).toBeVisible();
  const recoveryCode = await firstCode.innerText();
  await button(backup, 'Close').click();
  await expect(button(page, 'Disable 2FA')).toBeVisible();
  await button(page, 'Sign out').click();
  await expect(button(page, 'Sign in')).toBeVisible();

  diagnostics.expectResponse('POST', '/api/login', 401);
  await loginForm(page);
  const challenge = page.locator('form').filter({ has: button(page, 'Sign in') }).getByLabel(/^(2FA|Authentication) code$/);
  await expect(challenge).toBeVisible();
  await expect(page.getByText('invalid credentials', { exact: true })).toBeVisible();
  await challenge.fill(recoveryCode);
  await button(page, 'Sign in').click();
  await expect(page.locator('#dash-cpu-value')).toHaveText(/^\d+%$/);
  await button(page, 'Sign out').click();
  await loginForm(page);
  await challenge.fill(recoveryCode);
  await button(page, 'Sign in').click();
  await expect(page.getByText('invalid credentials', { exact: true })).toBeVisible();
  await challenge.fill(totp(secret));
  await button(page, 'Sign in').click();
  await expect(page.locator('#dash-cpu-value')).toHaveText(/^\d+%$/);

  await nav(page, 'Profile').click();
  await button(page, 'Disable 2FA').click();
  const disable = page.getByRole('dialog', { name: 'Disable 2FA' });
  await disable.getByLabel('Password', { exact: true }).fill(credentials.password);
  await button(disable, 'Disable 2FA').click();
  await expect(button(page, 'Set up 2FA')).toBeVisible();
});
