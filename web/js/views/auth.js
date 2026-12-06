// Auth View (Login and First-time Setup) — split layout & 2FA support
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
  const hostname = window.location.hostname || 'srv-eu-01';

  if (isSetup) {
    container.innerHTML = `
      <div style="min-height: calc(100vh - 120px); display: flex; flex-wrap: wrap; align-items: stretch; margin: -28px -32px;">
        <div style="flex: 1 1 380px; min-width: 0; padding: 48px 40px; display: flex; flex-direction: column; justify-content: space-between; background: var(--sb); border-right: 1px solid var(--bd);">
          <div class="brand" style="padding: 0;">
            <span class="mark" aria-hidden="true">A</span>
            <span style="font-weight: 600; font-size: 18px;">Atlas</span>
          </div>
          <div style="margin: 32px 0;">
            <h2 style="font-size: 36px; line-height: 1.15; font-weight: 600; letter-spacing: -.02em;">${t('setup.title', 'First-time setup')}</h2>
            <p class="mu" style="margin-top: 14px; font-size: 15px;">${t('setup.hint', 'Enter setup token and create superuser credentials.')}</p>
          </div>
          <div class="mono mu" style="font-size: 12px;">${hostname} · setup</div>
        </div>

        <div style="flex: 1 1 400px; min-width: 0; display: flex; align-items: center; justify-content: center; padding: 32px;">
          <form id="setup-form" style="width: 100%; max-width: 380px; display: flex; flex-direction: column; gap: 16px;">
            <div>
              <h1 style="font-size: 22px; font-weight: 600;">${t('setup.title', 'First-time setup')}</h1>
              <p class="mu" style="margin-top: 4px; font-size: 13px;">${t('setup.hint', 'Enter the token printed in server log.')}</p>
            </div>
            <div class="field">
              <label for="st-token">${t('setup.token', 'Setup token')}</label>
              <input id="st-token" name="token" class="in mono" required autocomplete="off" spellcheck="false" style="height: 44px;">
            </div>
            <div class="field">
              <label for="st-user">${t('setup.username', 'Username')}</label>
              <input id="st-user" name="username" class="in" required minlength="3" autocomplete="username" style="height: 44px;">
            </div>
            <div class="field">
              <label for="st-pass">${t('setup.password', 'Password')}</label>
              <input id="st-pass" name="password" class="in" type="password" required minlength="12" autocomplete="new-password" style="height: 44px;">
            </div>
            <p class="error" id="setup-error" hidden></p>
            <button type="submit" class="bt p" style="height: 44px; margin-top: 4px;">${t('setup.submit', 'Create superuser')}</button>
          </form>
        </div>
      </div>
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
      <div style="min-height: calc(100vh - 120px); display: flex; flex-wrap: wrap; align-items: stretch; margin: -28px -32px;">
        <div style="flex: 1 1 380px; min-width: 0; padding: 48px 40px; display: flex; flex-direction: column; justify-content: space-between; background: var(--sb); border-right: 1px solid var(--bd);">
          <div class="brand" style="padding: 0;">
            <span class="mark" aria-hidden="true">A</span>
            <span style="font-weight: 600; font-size: 18px;">Atlas</span>
          </div>
          <div style="margin: 32px 0;">
            <h2 style="font-size: 38px; line-height: 1.15; font-weight: 600; letter-spacing: -.02em;">Run your server from one calm place.</h2>
            <p class="mu" style="margin-top: 14px; font-size: 15px; max-width: 400px;">Files, services, terminal and an audit trail you can undo, behind two-factor sign-in.</p>
          </div>
          <div class="mono mu" style="font-size: 12px;">${hostname} · panel</div>
        </div>

        <div style="flex: 1 1 400px; min-width: 0; display: flex; align-items: center; justify-content: center; padding: 32px;">
          <form id="login-form" style="width: 100%; max-width: 380px; display: flex; flex-direction: column; gap: 16px;">
            <div>
              <h1 style="font-size: 24px; font-weight: 600;">${t('login.title', 'Sign in')}</h1>
              <p class="mu" style="margin-top: 4px; font-size: 13px;">Use your Atlas account.</p>
            </div>
            <div class="field">
              <label for="li-user">${t('login.username', 'Username')}</label>
              <input id="li-user" name="username" class="in" required autocomplete="username" style="height: 44px;">
            </div>
            <div class="field">
              <label for="li-pass">${t('login.password', 'Password')}</label>
              <input id="li-pass" name="password" class="in" type="password" required autocomplete="current-password" style="height: 44px;">
            </div>
            <div class="field" id="totp-row" hidden>
              <label for="li-totp">${t('login.totp', 'Authentication code')}</label>
              <input id="li-totp" name="totp" class="in mono" autocapitalize="characters" autocomplete="one-time-code" maxlength="8" pattern="[0-9]{6}|[A-Za-z2-9]{8}" style="height: 44px; letter-spacing: .2em;">
              <span class="mu" style="font-size: 12px;">${t('login.totpHint', 'Enter a 6-digit authenticator code or an 8-character recovery code.')}</span>
            </div>
            <p class="error" id="login-error" hidden></p>
            <button type="submit" class="bt p" style="height: 44px; margin-top: 4px;">${t('login.submit', 'Sign in')}</button>
          </form>
        </div>
      </div>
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
          authSuccessCallback(me);
        }
      } catch (err) {
        if (err.status === 401) {
          totpRow.hidden = false;
        }
        errEl.textContent = err.message;
        errEl.hidden = false;
      }
    });
  }
}

export function unmount() {}
