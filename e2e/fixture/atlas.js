import { spawn } from 'node:child_process';
import { mkdtemp, rm } from 'node:fs/promises';
import { createInterface } from 'node:readline';
import { setTimeout as delay } from 'node:timers/promises';
import { test as base, expect } from '@playwright/test';

export const credentials = { username: 'e2e-owner', password: 'Fixture-Owner-2026!' };

async function stopProcess(child, closed) {
  child.stdin.destroy();
  const graceful = await Promise.race([closed, delay(2_000, null, { ref: false })]);
  if (!graceful) {
    child.kill('SIGKILL');
    await closed;
  }
}

export const test = base.extend({
  helperMode: ['fake', { option: true }],
  atlas: [async ({ helperMode }, use, testInfo) => {
    // Use a short path for macOS's Unix socket length limit.
    const dir = await mkdtemp('/tmp/atlas-e2e-');
    let child;
    let closed;
    let stderr = '';
    try {
      child = spawn(process.env.ATLAS_E2E_FIXTURE, [dir, helperMode], {
        cwd: dir, stdio: ['pipe', 'pipe', 'pipe'],
      });
      closed = new Promise(resolve => child.once('close', (code, signal) => resolve({ code, signal })));
      child.stdin.on('error', () => {}); // The child may exit before the parent closes its pipe.
      child.stderr.setEncoding('utf8').on('data', chunk => {
        stderr = (stderr + chunk).slice(-64_000);
      });
      const lines = createInterface({ input: child.stdout });
      let atlas;
      let timer;
      try {
        atlas = await new Promise((resolve, reject) => {
          timer = setTimeout(() => reject(new Error('Atlas fixture startup timed out')), 25_000);
          lines.once('line', line => {
            try {
              resolve(JSON.parse(line));
            } catch (error) {
              reject(error);
            }
          });
          child.once('error', reject);
          closed.then(({ code, signal }) => reject(new Error(
            `Atlas fixture exited before readiness (${code ?? signal}): ${stderr.trim()}`,
          )));
        });
      } finally {
        clearTimeout(timer);
        lines.close();
        child.stdout.resume();
      }
      const url = new URL(atlas.url);
      if (url.protocol !== 'https:' || url.hostname !== '127.0.0.1' || !url.port) {
        throw new Error('Atlas fixture must serve loopback HTTPS');
      }
      await use(atlas);
    } finally {
      try {
        if (child) await stopProcess(child, closed);
        if (stderr && testInfo.status !== testInfo.expectedStatus) {
          await testInfo.attach('fixture-stderr', { body: stderr, contentType: 'text/plain' });
        }
      } finally {
        await rm(dir, { recursive: true, force: true });
      }
    }
  }, { timeout: 30_000 }],
  baseURL: async ({ atlas }, use) => use(atlas.url),
  ignoreHTTPSErrors: true,
  diagnostics: [async ({ context, baseURL }, use, testInfo) => {
    const problems = [];
    const expected = new Set();
    const expectedConsoleURLs = new Set();
    const consoleErrors = [];
    const isFonts = url => url.origin === 'https://fonts.googleapis.com' && url.pathname === '/css2';

    await context.route('**/*', route => {
      const url = new URL(route.request().url());
      if (url.origin === baseURL) return route.continue();
      return route.abort('blockedbyclient');
    });
    context.on('response', response => {
      if (response.status() < 400) return;
      const url = new URL(response.url());
      const key = `${response.request().method()} ${url.pathname}${url.search} ${response.status()}`;
      if (expected.has(key) && url.origin === baseURL) {
        expectedConsoleURLs.add(`${response.url()} ${response.status()}`);
      } else {
        problems.push(`${key} (${url.origin})`);
      }
    });
    context.on('requestfailed', request => {
      const url = new URL(request.url());
      const error = request.failure()?.errorText;
      if (isFonts(url) && ['csp', 'net::ERR_BLOCKED_BY_CLIENT'].includes(error)) return;
      // Chromium reports an attachment navigation as aborted after handing it to the download manager.
      if (url.origin === baseURL && url.pathname === '/api/files/download' &&
          request.isNavigationRequest() && error === 'net::ERR_ABORTED') return;
      problems.push(`${request.method()} ${url.origin}${url.pathname} ${error}`);
    });
    context.on('weberror', error => problems.push(error.error().stack ?? error.error().message));
    context.on('console', message => {
      if (message.type() === 'error') consoleErrors.push({ text: message.text(), url: message.location().url });
    });

    await use({
      expectResponse(method, path, status) {
        expected.add(`${method} ${path} ${status}`);
      },
    });

    for (const { text, url } of consoleErrors) {
      const status = /^Failed to load resource: the server responded with a status of (\d{3})\b/.exec(text)?.[1];
      if (status && expectedConsoleURLs.has(`${url} ${status}`)) continue;
      // The embedded UI references one third-party stylesheet forbidden by its existing CSP.
      const fontURL = text.match(/https:\/\/fonts\.googleapis\.com\/css2\?[^'\s]+/)?.[0];
      if (fontURL && text.includes('style-src') && text.includes('Content Security Policy')) continue;
      if (url && isFonts(new URL(url)) && text === 'Failed to load resource: net::ERR_BLOCKED_BY_CLIENT') continue;
      problems.push(`Browser console: ${text}`);
    }
    if (problems.length) {
      await testInfo.attach('browser-diagnostics', { body: problems.join('\n'), contentType: 'text/plain' });
      expect(problems, 'Unexpected browser errors or failed requests').toEqual([]);
    }
  }, { auto: true }],
});

export const button = (scope, name) => scope.getByRole('button', { name, exact: true });
export const heading = (scope, name) => scope.getByRole('heading', { name, exact: true });
export const nav = (page, name) => button(page.getByRole('complementary'), name);

export function expectMissingHome(diagnostics) {
  // The UI tries the user's Linux home before falling back to the configured file roots.
  const query = new URLSearchParams({ path: '/home/' + credentials.username });
  diagnostics.expectResponse('GET', '/api/files/list?' + query, 400);
}

export async function get(client, path, status = 200) {
  const response = await client.get(path);
  expect(response.status(), `GET ${path}`).toBe(status);
  return response.json();
}

export async function post(context, path, data, status = 200) {
  const csrf = (await context.cookies()).find(cookie => cookie.name === 'atlas_csrf');
  expect(csrf, 'CSRF cookie from the fixture origin').toBeDefined();
  const response = await context.request.post(path, {
    headers: { 'X-CSRF-Token': csrf.value }, data,
  });
  expect(response.status(), `POST ${path}`).toBe(status);
  return response.json();
}

export async function provision(context, atlas) {
  expect(await get(context.request, '/api/setup/status')).toEqual({ needed: true });
  return post(context, '/api/setup', { ...credentials, token: atlas.token }, 201);
}

export async function loginForm(page, account = credentials) {
  const login = page.locator('form').filter({ has: button(page, 'Sign in') });
  await login.getByLabel('Username', { exact: true }).fill(account.username);
  await login.getByLabel('Password', { exact: true }).fill(account.password);
  await button(login, 'Sign in').click();
}

export async function openDashboard(page) {
  await page.goto('/');
  await expect(heading(page, 'Dashboard')).toBeVisible();
  // Wait for dashboard initialization to finish before navigating away.
  await expect(page.locator('#dash-cpu-value')).toHaveText(/^\d+%$/);
}

export async function acceptDialog(page, trigger, type, message, input) {
  const handled = page.waitForEvent('dialog').then(async dialog => {
    const actual = { type: dialog.type(), message: dialog.message() };
    await dialog.accept(input);
    return actual;
  });
  const [actual] = await Promise.all([handled, trigger()]);
  expect(actual.type).toBe(type);
  expect(actual.message).toMatch(message);
}

export { expect };
