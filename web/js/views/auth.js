// Auth View (Login and First-time Setup)
import { api } from '../core/api.js';
import { t } from '../core/i18n.js';
import { getState } from '../core/state.js';

let authSuccessCallback = null;

export function onAuthSuccess(fn) {
  authSuccessCallback = fn;
}

function formValues(form) {
  const out = {};
  new FormData(form).forEach((v, k) => (out[k] = String(v)));
  return out;
}

export async function mount(container, params = {}) {
  const isSetup = params.isSetup || getState().activeView === 'setup';

  if (isSetup) {
    container.innerHTML = `
      <section class="cd" style="max-width: 440px; margin: 40px auto;">
        <h2 style="font-size: 18px; margin-bottom: 8px;">${t('setup.title', 'First-time setup')}</h2>
        <p class="hint">${t('setup.hint', 'Enter setup token and create superuser credentials.')}</p>
        <form id="setup-form">
          <label>
            <span>${t('setup.token', 'Setup token')}</span>
            <input name="token" required autocomplete="off" spellcheck="false">
          </label>
          <label>
            <span>${t('setup.username', 'Username')}</span>
            <input name="username" required minlength="3" autocomplete="username">
          </label>
          <label>
            <span>${t('setup.password', 'Password')}</span>
            <input name="password" type="password" required minlength="12" autocomplete="new-password">
          </label>
          <button type="submit" class="bt p">${t('setup.submit', 'Create superuser')}</button>
        </form>
        <p class="error" id="setup-error" hidden></p>
      </section>
    `;

    const form = container.querySelector('#setup-form');
    const errEl = container.querySelector('#setup-error');
    form.addEventListener('submit', async (e) => {
      e.preventDefault();
      errEl.hidden = true;
      try {
        const values = formValues(form);
        await api('/api/setup', {
          method: 'POST',
          body: JSON.stringify(values),
        });
        if (authSuccessCallback) {
          authSuccessCallback({ username: values.username, role: 'superuser', root_active: false });
        }
      } catch (err) {
        errEl.textContent = err.message;
        errEl.hidden = false;
      }
    });
  } else {
    container.innerHTML = `
      <section class="cd" style="max-width: 400px; margin: 40px auto;">
        <h2 style="font-size: 18px; margin-bottom: 12px;">${t('login.title', 'Sign in')}</h2>
        <form id="login-form">
          <label>
            <span>${t('login.username', 'Username')}</span>
            <input name="username" required autocomplete="username">
          </label>
          <label>
            <span>${t('login.password', 'Password')}</span>
            <input name="password" type="password" required autocomplete="current-password">
          </label>
          <label id="totp-row" hidden>
            <span>${t('login.totp', '2FA code')}</span>
            <input name="totp" inputmode="numeric" autocomplete="one-time-code" pattern="[0-9]{6}">
          </label>
          <button type="submit" class="bt p">${t('login.submit', 'Sign in')}</button>
        </form>
        <p class="error" id="login-error" hidden></p>
      </section>
    `;

    const form = container.querySelector('#login-form');
    const errEl = container.querySelector('#login-error');
    const totpRow = container.querySelector('#totp-row');

    form.addEventListener('submit', async (e) => {
      e.preventDefault();
      errEl.hidden = true;
      try {
        const values = formValues(form);
        const me = await api('/api/login', {
          method: 'POST',
          body: JSON.stringify(values),
        });
        if (authSuccessCallback) {
          authSuccessCallback({ ...me, root_active: false });
        }
      } catch (err) {
        if (err.status === 401 && err.message === 'invalid credentials') {
          totpRow.hidden = false;
        }
        errEl.textContent = err.message;
        errEl.hidden = false;
      }
    });
  }
}

export function unmount() {}
