// Profile View — User info, Root mode launcher, Preferences, Security & Active Sessions
import { api } from '../core/api.js';
import { t, format, getLanguage, setLanguage } from '../core/i18n.js';
import { canUseRootMode, getState, subscribe, setState } from '../core/state.js';
import { getThemePreference, setThemePreference } from '../core/theme.js';

let unsubscribeState = null;

function escapeHtml(str) {
  if (!str) return '';
  return String(str)
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

function parseUserAgent(ua) {
  if (!ua) return 'Unknown device';
  let browser = 'Browser';
  let os = 'Device';

  if (/iPhone|iPad|iPod/i.test(ua)) os = 'iOS';
  else if (/Macintosh|Mac OS X/i.test(ua)) os = 'macOS';
  else if (/Windows/i.test(ua)) os = 'Windows';
  else if (/Android/i.test(ua)) os = 'Android';
  else if (/Linux/i.test(ua)) os = 'Linux';

  if (/Edg\//i.test(ua)) browser = 'Edge';
  else if (/Chrome\//i.test(ua)) browser = 'Chrome';
  else if (/Firefox\//i.test(ua)) browser = 'Firefox';
  else if (/Safari\//i.test(ua) && !/Chrome/i.test(ua)) browser = 'Safari';

  return `${browser} on ${os}`;
}

function fmtDate(iso) {
  if (!iso) return '';
  const d = new Date(iso);
  if (isNaN(d.getTime())) return String(iso);
  const now = new Date();
  const isToday = d.toDateString() === now.toDateString();
  const lang = getLanguage();
  const timeStr = d.toLocaleTimeString(lang, { hour: '2-digit', minute: '2-digit' });
  if (isToday) return `${t('profile.today', 'today')} ${timeStr}`;
  return `${d.toLocaleDateString(lang, { month: 'short', day: 'numeric', year: 'numeric' })} ${timeStr}`;
}

export async function mount(container) {
  // 1. Fetch fresh user details from /api/me
  let me = getState().user || { username: '', totp_enabled: false };
  try {
    const res = await api('/api/me');
    me = { ...me, ...res };
    setState({ user: me });
  } catch (err) {
    console.warn('Failed to refresh /api/me', err);
  }

  const initials = (me.username || 'AD').slice(0, 2).toUpperCase();
  const isSuper = me.role === 'superuser';
  const canUseRoot = canUseRootMode(me);
  const roleLabel = isSuper
    ? t('accounts.superuser', 'Superuser')
    : me.role === 'admin'
    ? t('accounts.admin', 'Admin')
    : t('accounts.user', 'User');

  const curLang = getLanguage();
  const curTheme = getThemePreference();
  const memberSince = me.created_at ? fmtDate(me.created_at) : 'Oct 12, 2026';

  container.innerHTML = `
    <div style="display: flex; flex-direction: column; gap: 20px;">
      <!-- Profile Header Card -->
      <div class="cd" style="display: flex; align-items: center; gap: 20px; flex-wrap: wrap;">
        <span class="av" style="width: 72px; height: 72px; font-size: 24px;">${initials}</span>
        <div style="flex: 1; min-width: 220px;">
          <div style="display: flex; align-items: center; gap: 10px; flex-wrap: wrap;">
            <h2 style="font-size: 22px; font-weight: 600;">${escapeHtml(me.username)}</h2>
            <span class="tag ac">${roleLabel}</span>
            <span class="tag ${me.totp_enabled ? 'ok' : ''}" id="prof-totp-badge">
              <span class="dot"></span>${me.totp_enabled ? t('profile.twoFactorEnabled', '2FA on') : t('profile.twoFactorOff', '2FA off')}
            </span>
          </div>
          <div class="mu" style="margin-top: 4px; font-size: 13px;">
            ${format('profile.memberSince', { created: memberSince, login: t('profile.today', 'today') }, `Member since ${memberSince}`)}
          </div>
        </div>
        <button type="button" id="prof-btn-change-pwd" class="bt">${t('profile.changePassword', 'Change password')}</button>
      </div>

      <!-- Two Column Layout -->
      <div style="display: flex; flex-wrap: wrap; gap: 20px; align-items: flex-start;">
        <!-- Left Column: Root Mode & Preferences -->
        <div style="flex: 1 1 420px; min-width: 0; display: flex; flex-direction: column; gap: 20px;">
          <!-- Root Mode Launcher Card -->
          <div class="cd" id="prof-root-card" ${canUseRoot ? '' : 'hidden'}>
            <div style="display: flex; align-items: center; gap: 10px; margin-bottom: 4px;">
              <h2 style="font-size: 15px; font-weight: 600;">${t('profile.rootMode', 'Root mode')}</h2>
              <span id="prof-root-tag" class="tag">Off</span>
            </div>
            <p class="mu" style="margin-bottom: 16px; font-size: 13px;">
              ${t('profile.rootDesc', 'Time-limited elevated access. Needed for service actions and protected files. Every action is logged.')}
            </p>

            <!-- Root Off Form -->
            <form id="prof-root-off" style="display: flex; flex-direction: column; gap: 14px;">
              <div class="field">
                <label for="prof-root-dur">${t('profile.duration', 'Duration')}</label>
                <select id="prof-root-dur" name="duration" class="in">
                  <option value="300">${t('profile.5min', '5 minutes')}</option>
                  <option value="900">${t('profile.15min', '15 minutes')}</option>
                  <option value="1800">${t('profile.30min', '30 minutes')}</option>
                </select>
              </div>
              <div class="field">
                <label for="prof-root-pass">${t('profile.password', 'Password')}</label>
                <input id="prof-root-pass" name="password" class="in" type="password" required autocomplete="current-password">
              </div>
              <div class="field" id="prof-root-totp-row" ${me.totp_enabled ? '' : 'hidden'}>
                <label for="prof-root-totp">${t('profile.authCode', 'Authentication code')}</label>
                <input id="prof-root-totp" name="totp" class="in mono" inputmode="numeric" placeholder="${t('profile.authCodePlaceholder', '6 digits')}" pattern="[0-9]{6}" style="letter-spacing: .2em;">
              </div>
              <p class="error" id="prof-root-error" hidden></p>
              <button type="submit" class="bt p" style="background: var(--rt); border-color: var(--rt); align-self: flex-start;">
                ${t('profile.startRoot', 'Start root mode')}
              </button>
            </form>

            <!-- Root On Controls -->
            <div id="prof-root-on" hidden>
              <div style="display: flex; align-items: center; gap: 16px; flex-wrap: wrap;">
                <div class="mono" id="prof-root-time" style="font-size: 22px; font-weight: 600;">00:00</div>
                <span class="mu" style="font-size: 13px;">${t('profile.remaining', 'remaining')}</span>
                <div style="flex: 1;"></div>
                <button type="button" id="prof-root-extend" class="bt g">${t('root.extend', 'Extend')}</button>
                <button type="button" id="prof-root-end" class="bt g" style="color: var(--er);">${t('root.end', 'End now')}</button>
              </div>
            </div>
          </div>

          <!-- Preferences Card -->
          <div class="cd">
            <h2 style="font-size: 15px; font-weight: 600; margin-bottom: 12px;">${t('profile.preferences', 'Preferences')}</h2>
            <div class="kv">
              <span>${t('profile.language', 'Language')}</span>
              <select id="pref-lang-select" class="in" style="height: 36px;">
                <option value="en" ${curLang === 'en' ? 'selected' : ''}>English</option>
                <option value="tr" ${curLang === 'tr' ? 'selected' : ''}>Türkçe</option>
              </select>
            </div>
            <div class="kv">
              <span>${t('profile.theme', 'Theme')}</span>
              <div style="display: flex; gap: 6px;">
                <button type="button" class="bt sm ${curTheme === 'dark' ? 'on' : ''}" data-theme="dark">${t('profile.dark', 'Dark')}</button>
                <button type="button" class="bt sm ${curTheme === 'light' ? 'on' : ''}" data-theme="light">${t('profile.light', 'Light')}</button>
                <button type="button" class="bt sm ${curTheme === 'system' ? 'on' : ''}" data-theme="system">${t('profile.system', 'System')}</button>
              </div>
            </div>
          </div>
        </div>

        <!-- Right Column: Security & Active Sessions -->
        <div style="flex: 1.2 1 460px; min-width: 0; display: flex; flex-direction: column; gap: 20px;">
          <!-- Security Card -->
          <div class="cd">
            <h2 style="font-size: 15px; font-weight: 600; margin-bottom: 12px;">${t('profile.security', 'Security')}</h2>
            <div class="kv">
              <div>
                <div>${t('profile.password', 'Password')}</div>
                <div class="mu" style="font-size: 13px;">${me.updated_at ? format('profile.lastChanged', { date: fmtDate(me.updated_at) }, `Changed ${fmtDate(me.updated_at)}`) : '••••••••'}</div>
              </div>
              <button type="button" id="btn-sec-change-pwd" class="bt sm">${t('profile.change', 'Change')}</button>
            </div>
            <div class="kv">
              <div>
                <div>${t('profile.twoFactor', 'Two-factor authentication')}</div>
                <div class="mu" style="font-size: 13px;">${t('profile.authenticatorApp', 'Authenticator app')}</div>
              </div>
              <div style="display: flex; gap: 8px; align-items: center; flex-wrap: wrap;">
                <span class="tag ${me.totp_enabled ? 'ok' : ''}" id="sec-totp-status">
                  ${me.totp_enabled ? t('profile.twoFactorEnabled', 'Enabled') : t('profile.twoFactorOff', 'Off')}
                </span>
                ${me.totp_enabled
                  ? `<button type="button" id="btn-backup-codes" class="bt sm">${t('profile.backupCodes', 'Backup codes')}</button>
                     <button type="button" id="btn-disable-totp" class="bt sm d">${t('profile.disable2FA', 'Disable 2FA')}</button>`
                  : `<button type="button" id="btn-setup-totp" class="bt sm p">${t('profile.setup2FA', 'Set up 2FA')}</button>`
                }
              </div>
            </div>
          </div>

          <!-- Active Sessions Flush Card -->
          <div class="cd flush">
            <div class="cdh">
              <h2>${t('profile.activeSessions', 'Active sessions')}</h2>
              <button type="button" id="btn-signout-others" class="bt sm d">${t('profile.signOutOthers', 'Sign out other sessions')}</button>
            </div>
            <div id="prof-sessions-list">
              <div style="padding: 24px; text-align: center;" class="mu">${t('activity.refresh', 'Loading')}…</div>
            </div>
          </div>
        </div>
      </div>

      <!-- Modals Container -->
      <div id="prof-modals-host"></div>
    </div>
  `;

  // ---------------------------------------------------------------------------
  // Preferences: Language & Theme
  // ---------------------------------------------------------------------------
  container.querySelector('#pref-lang-select')?.addEventListener('change', async (e) => {
    await setLanguage(e.target.value);
    mount(container);
  });

  container.querySelectorAll('[data-theme]').forEach((btn) => {
    btn.addEventListener('click', (e) => {
      const chosenTheme = e.currentTarget.dataset.theme;
      setThemePreference(chosenTheme);
      container.querySelectorAll('[data-theme]').forEach((b) => b.classList.toggle('on', b.dataset.theme === chosenTheme));
    });
  });

  // ---------------------------------------------------------------------------
  // Root Mode Logic
  // ---------------------------------------------------------------------------
  const rootForm = container.querySelector('#prof-root-off');
  const rootErr = container.querySelector('#prof-root-error');
  rootForm?.addEventListener('submit', async (e) => {
    e.preventDefault();
    rootErr.hidden = true;
    try {
      const formVals = {};
      new FormData(rootForm).forEach((v, k) => {
        const val = String(v).trim();
        if (val !== '') formVals[k] = val;
      });
      if (formVals.duration) formVals.duration = Number(formVals.duration);
      const res = await api('/api/root/start', {
        method: 'POST',
        body: JSON.stringify(formVals),
      });
      setState({
        rootMode: {
          active: true,
          secondsLeft: res.root_seconds || 300,
        },
      });
      rootForm.reset();
      container.querySelector('#prof-root-totp-row').hidden = true;
    } catch (err) {
      if (err.status === 401) {
        container.querySelector('#prof-root-totp-row').hidden = false;
      }
      rootErr.textContent = err.message || t('root.failed', 'Root mode could not be started');
      rootErr.hidden = false;
    }
  });

  container.querySelector('#prof-root-extend')?.addEventListener('click', () => {
    document.getElementById('root-modal').hidden = false;
  });

  container.querySelector('#prof-root-end')?.addEventListener('click', async () => {
    try {
      await api('/api/root/end', { method: 'POST' });
      setState({
        rootMode: { active: false, secondsLeft: 0 },
      });
    } catch (err) {
      console.error('Failed to end root mode', err);
    }
  });

  function syncRootUI(st) {
    const isAct = st.rootMode.active;
    const sec = st.rootMode.secondsLeft || 0;
    const offBox = container.querySelector('#prof-root-off');
    const onBox = container.querySelector('#prof-root-on');
    const tag = container.querySelector('#prof-root-tag');
    const timeEl = container.querySelector('#prof-root-time');

    if (tag) {
      tag.textContent = isAct ? 'On' : 'Off';
      tag.className = isAct ? 'tag rt' : 'tag';
    }
    if (offBox) offBox.hidden = isAct;
    if (onBox) onBox.hidden = !isAct;
    if (timeEl) {
      const m = Math.floor(sec / 60);
      const s = sec % 60;
      timeEl.textContent = `${m < 10 ? '0' + m : m}:${s < 10 ? '0' + s : s}`;
    }
  }

  syncRootUI(getState());
  unsubscribeState = subscribe(syncRootUI);

  // ---------------------------------------------------------------------------
  // Change Password Modal
  // ---------------------------------------------------------------------------
  const modalsHost = container.querySelector('#prof-modals-host');

  function openPasswordModal() {
    modalsHost.innerHTML = `
      <div class="scrim" id="pwd-modal">
        <form class="md" role="dialog" aria-label="${t('profile.changePassword', 'Change password')}">
          <h2>${t('profile.changePassword', 'Change password')}</h2>
          <div class="field">
            <label for="pwd-cur">${t('profile.currentPassword', 'Current password')}</label>
            <input id="pwd-cur" name="current_password" type="password" class="in" required autocomplete="current-password">
          </div>
          <div class="field">
            <label for="pwd-new">${t('profile.newPassword', 'New password')}</label>
            <input id="pwd-new" name="new_password" type="password" class="in" minlength="8" required autocomplete="new-password">
          </div>
          <div class="field">
            <label for="pwd-conf">${t('profile.confirmPassword', 'Confirm new password')}</label>
            <input id="pwd-conf" name="confirm_password" type="password" class="in" minlength="8" required autocomplete="new-password">
          </div>
          <p class="error" id="pwd-err" hidden></p>
          <div class="modal-actions" style="display:flex; justify-content:flex-end; gap:8px; margin-top:8px;">
            <button type="button" class="bt g" id="pwd-cancel">${t('common.cancel', 'Cancel')}</button>
            <button type="submit" class="bt p" id="pwd-submit">${t('profile.savePassword', 'Update password')}</button>
          </div>
        </form>
      </div>
    `;

    const modal = modalsHost.querySelector('#pwd-modal');
    const form = modal.querySelector('form');
    const errEl = modal.querySelector('#pwd-err');

    modal.querySelector('#pwd-cancel').onclick = () => {
      modalsHost.innerHTML = '';
    };

    form.onsubmit = async (e) => {
      e.preventDefault();
      errEl.hidden = true;
      const cur = form.current_password.value;
      const nw = form.new_password.value;
      const conf = form.confirm_password.value;

      if (nw !== conf) {
        errEl.textContent = t('profile.passwordMismatch', 'New passwords do not match');
        errEl.hidden = false;
        return;
      }
      if (nw.length < 8) {
        errEl.textContent = t('profile.passwordMinLength', 'Password must be at least 8 characters');
        errEl.hidden = false;
        return;
      }

      const submitBtn = modal.querySelector('#pwd-submit');
      submitBtn.disabled = true;
      try {
        await api('/api/me/password', {
          method: 'POST',
          body: JSON.stringify({ current_password: cur, new_password: nw }),
        });
        modalsHost.innerHTML = '';
        mount(container);
      } catch (err) {
        errEl.textContent = err.message || 'Failed to update password';
        errEl.hidden = false;
        submitBtn.disabled = false;
      }
    };
  }

  container.querySelector('#prof-btn-change-pwd')?.addEventListener('click', openPasswordModal);
  container.querySelector('#btn-sec-change-pwd')?.addEventListener('click', openPasswordModal);

  // ---------------------------------------------------------------------------
  // Two-Factor Authentication (2FA) Setup / Codes / Disable
  // ---------------------------------------------------------------------------
  container.querySelector('#btn-setup-totp')?.addEventListener('click', async () => {
    try {
      const data = await api('/api/me/totp/setup');
      openTotpSetupModal(data);
    } catch (err) {
      alert(err.message || 'Failed to initialize 2FA setup');
    }
  });

  function openTotpSetupModal(data) {
    modalsHost.innerHTML = `
      <div class="scrim" id="totp-setup-modal">
        <form class="md" style="max-width: 480px;" role="dialog" aria-label="${t('profile.totpSetupTitle', 'Set up two-factor authentication')}">
          <h2 style="font-size: 17px; margin-bottom: 6px;">${t('profile.totpSetupTitle', 'Set up two-factor authentication')}</h2>
          <p class="mu" style="font-size: 13px; margin-bottom: 12px;">${t('profile.totpSetupDesc', 'Add this secret to your authenticator app, or click the link below if your device supports it:')}</p>

          <div style="background: var(--sb); border: 1px solid var(--bd); border-radius: 8px; padding: 12px; margin-bottom: 12px;">
            <div class="mu" style="font-size: 11px; text-transform: uppercase; margin-bottom: 4px;">${t('profile.secretKey', 'Secret key')}</div>
            <div style="display: flex; align-items: center; justify-content: space-between; gap: 8px;">
              <code class="mono" style="font-size: 14px; font-weight: 600; letter-spacing: .08em; word-break: break-all;">${escapeHtml(data.secret)}</code>
              <button type="button" class="bt sm g" id="totp-copy-secret">${t('profile.copyCodes', 'Copy')}</button>
            </div>
            ${data.uri ? `<div style="margin-top: 8px;"><a href="${escapeHtml(data.uri)}" class="mu" style="font-size: 12px; text-decoration: underline;">${t('profile.openInAuthApp', 'Open in authenticator app')}</a></div>` : ''}
          </div>

          <div class="field">
            <label for="totp-code">${t('profile.authCode', 'Authentication code')}</label>
            <input id="totp-code" name="code" class="in mono" inputmode="numeric" placeholder="6 digits" pattern="[0-9]{6}" required style="letter-spacing: .2em; font-size: 16px;">
          </div>
          <p class="error" id="totp-setup-err" hidden></p>

          <div class="modal-actions" style="display:flex; justify-content:flex-end; gap:8px; margin-top:12px;">
            <button type="button" class="bt g" id="totp-setup-cancel">${t('common.cancel', 'Cancel')}</button>
            <button type="submit" class="bt p" id="totp-setup-submit">${t('profile.verifyAndEnable', 'Verify & Enable')}</button>
          </div>
        </form>
      </div>
    `;

    const modal = modalsHost.querySelector('#totp-setup-modal');
    const form = modal.querySelector('form');
    const errEl = modal.querySelector('#totp-setup-err');

    modal.querySelector('#totp-setup-cancel').onclick = () => {
      modalsHost.innerHTML = '';
    };

    modal.querySelector('#totp-copy-secret').onclick = (e) => {
      navigator.clipboard?.writeText(data.secret);
      e.target.textContent = t('profile.copied', 'Copied!');
      setTimeout(() => (e.target.textContent = t('profile.copyCodes', 'Copy')), 2000);
    };

    form.onsubmit = async (e) => {
      e.preventDefault();
      errEl.hidden = true;
      const code = form.code.value.trim();
      const submitBtn = modal.querySelector('#totp-setup-submit');
      submitBtn.disabled = true;

      try {
        const result = await api('/api/me/totp/enable', {
          method: 'POST',
          body: JSON.stringify({ secret: data.secret, code }),
        });
        await mount(container);
        openBackupCodesModal(result.recovery_codes);
      } catch (err) {
        errEl.textContent = err.message || 'Invalid authentication code';
        errEl.hidden = false;
        submitBtn.disabled = false;
      }
    };
  }

  container.querySelector('#btn-backup-codes')?.addEventListener('click', () => {
    modalsHost.innerHTML = `
      <div class="scrim">
        <form class="md" role="dialog" aria-label="${t('profile.backupCodes', 'Backup codes')}">
          <h2>${t('profile.backupCodes', 'Backup codes')}</h2>
          <p class="mu">${t('profile.rotateRecoveryHint', 'Generating new codes replaces all unused codes.')}</p>
          <div class="field">
            <label for="recovery-password">${t('profile.password', 'Password')}</label>
            <input id="recovery-password" name="password" class="in" type="password" autocomplete="current-password" required>
          </div>
          <div class="field">
            <label for="recovery-code">${t('profile.authCode', 'Authentication code')}</label>
            <input id="recovery-code" name="code" class="in" inputmode="numeric" pattern="[0-9]{6}" required>
          </div>
          <p class="error" role="alert" hidden></p>
          <div class="modal-actions">
            <button type="button" class="bt g" data-cancel>${t('common.cancel', 'Cancel')}</button>
            <button type="submit" class="bt p">${t('profile.rotateRecoveryCodes', 'Generate new codes')}</button>
          </div>
        </form>
      </div>
    `;
    const form = modalsHost.querySelector('form');
    const error = form.querySelector('[role=alert]');
    const submit = form.querySelector('[type=submit]');
    form.querySelector('[data-cancel]').onclick = () => { modalsHost.replaceChildren(); };
    form.onsubmit = async (event) => {
      event.preventDefault();
      error.hidden = true;
      submit.disabled = true;
      try {
        const data = Object.fromEntries(new FormData(form));
        const result = await api('/api/me/totp/codes', { method: 'POST', body: JSON.stringify(data) });
        openBackupCodesModal(result.recovery_codes);
      } catch (err) {
        error.textContent = err.message;
        error.hidden = false;
        submit.disabled = false;
      }
    };
  });

  function openBackupCodesModal(codes) {
    const modalsHost = container.querySelector('#prof-modals-host');
    const codesHtml = codes
      .map((c) => `<div style="padding: 6px 8px; background: var(--bg); border: 1px solid var(--bd); border-radius: 6px; font-family: var(--mo); text-align: center; font-size: 13px;">${escapeHtml(c)}</div>`)
      .join('');

    modalsHost.innerHTML = `
      <div class="scrim" id="backup-codes-modal">
        <div class="md" style="max-width: 440px;" role="dialog" aria-label="${t('profile.backupCodes', 'Backup codes')}">
          <h2>${t('profile.backupCodes', 'Backup codes')}</h2>
          <p class="mu" style="font-size: 13px; margin-bottom: 12px;">${t('profile.saveBackupCodesNotice', 'Save these recovery codes in a safe place. Each code can only be used once:')}</p>
          <div style="display: grid; grid-template-columns: 1fr 1fr; gap: 8px; margin-bottom: 16px;">
            ${codesHtml}
          </div>
          <div style="display: flex; justify-content: space-between; align-items: center; gap: 8px;">
            <button type="button" class="bt sm g" id="btn-copy-all-codes">${t('profile.copyCodes', 'Copy codes')}</button>
            <button type="button" class="bt p" id="btn-close-backup-codes">${t('common.close', 'Close')}</button>
          </div>
        </div>
      </div>
    `;

    const modal = modalsHost.querySelector('#backup-codes-modal');
    modal.querySelector('#btn-close-backup-codes').onclick = () => {
      modalsHost.innerHTML = '';
    };
    modal.querySelector('#btn-copy-all-codes').onclick = (e) => {
      navigator.clipboard?.writeText(codes.join('\n'));
      e.target.textContent = t('profile.copied', 'Copied!');
      setTimeout(() => (e.target.textContent = t('profile.copyCodes', 'Copy codes')), 2000);
    };
  }

  // Disable 2FA
  container.querySelector('#btn-disable-totp')?.addEventListener('click', () => {
    modalsHost.innerHTML = `
      <div class="scrim" id="disable-totp-modal">
        <form class="md" role="dialog" aria-label="${t('profile.disable2FA', 'Disable 2FA')}">
          <h2>${t('profile.disable2FA', 'Disable 2FA')}</h2>
          <p class="mu" style="font-size: 13px; margin-bottom: 12px;">${t('profile.disableTotpConfirm', 'Enter your password to disable two-factor authentication:')}</p>
          <div class="field">
            <label for="dis-pwd">${t('profile.password', 'Password')}</label>
            <input id="dis-pwd" name="password" type="password" class="in" required autocomplete="current-password">
          </div>
          <p class="error" id="dis-err" hidden></p>
          <div class="modal-actions" style="display:flex; justify-content:flex-end; gap:8px; margin-top:12px;">
            <button type="button" class="bt g" id="dis-cancel">${t('common.cancel', 'Cancel')}</button>
            <button type="submit" class="bt p" style="background:var(--er); border-color:var(--er);">${t('profile.disable2FA', 'Disable 2FA')}</button>
          </div>
        </form>
      </div>
    `;

    const modal = modalsHost.querySelector('#disable-totp-modal');
    const form = modal.querySelector('form');
    const errEl = modal.querySelector('#dis-err');

    modal.querySelector('#dis-cancel').onclick = () => {
      modalsHost.innerHTML = '';
    };

    form.onsubmit = async (e) => {
      e.preventDefault();
      errEl.hidden = true;
      try {
        await api('/api/me/totp/disable', {
          method: 'POST',
          body: JSON.stringify({ password: form.password.value }),
        });
        modalsHost.innerHTML = '';
        mount(container);
      } catch (err) {
        errEl.textContent = err.message || 'Incorrect password';
        errEl.hidden = false;
      }
    };
  });

  // ---------------------------------------------------------------------------
  // Active Sessions
  // ---------------------------------------------------------------------------
  async function loadSessions() {
    const listEl = container.querySelector('#prof-sessions-list');
    if (!listEl) return;

    try {
      const data = await api('/api/sessions');
      const sessions = data.sessions || [];
      if (sessions.length === 0) {
        listEl.innerHTML = `<div style="padding: 24px; text-align: center;" class="mu">${t('profile.noOtherSessions', 'No other active sessions')}</div>`;
        return;
      }

      listEl.innerHTML = sessions
        .map((s) => {
          const clientDesc = parseUserAgent(s.user_agent);
          const timeDesc = s.last_seen_at ? fmtDate(s.last_seen_at) : fmtDate(s.created_at);
          const ipDesc = s.ip ? ` · ${escapeHtml(s.ip)}` : '';

          return `
            <div class="row" style="display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 12px 16px; border-bottom: 1px solid var(--bd);">
              <div style="flex: 1; min-width: 200px;">
                <div style="display: flex; align-items: center; gap: 8px;">
                  <span style="font-weight: 500;">${escapeHtml(clientDesc)}</span>
                  ${s.is_current ? `<span class="tag ok">${t('profile.thisDevice', 'This device')}</span>` : ''}
                </div>
                <div class="mu" style="font-size: 12px; margin-top: 2px;">
                  ${timeDesc}${ipDesc}
                </div>
              </div>
              ${
                !s.is_current
                  ? `<button type="button" class="bt sm btn-revoke-session" data-session-id="${escapeHtml(s.id)}">${t('profile.revoke', 'Revoke')}</button>`
                  : ''
              }
            </div>
          `;
        })
        .join('');

      // Bind individual revoke buttons
      listEl.querySelectorAll('.btn-revoke-session').forEach((btn) => {
        btn.addEventListener('click', async () => {
          const sessId = btn.dataset.sessionId;
          if (!confirm(t('profile.revokeConfirm', 'Revoke this session?'))) return;
          btn.disabled = true;
          try {
            await api('/api/sessions/revoke', {
              method: 'POST',
              body: JSON.stringify({ id: sessId }),
            });
            await loadSessions();
          } catch (err) {
            alert(err.message || 'Failed to revoke session');
            btn.disabled = false;
          }
        });
      });
    } catch (err) {
      listEl.innerHTML = `<div style="padding: 20px; color: var(--er); text-align: center;">${escapeHtml(err.message)}</div>`;
    }
  }

  container.querySelector('#btn-signout-others')?.addEventListener('click', async (e) => {
    const btn = e.currentTarget;
    btn.disabled = true;
    try {
      await api('/api/sessions/revoke_others', { method: 'POST' });
      await loadSessions();
    } catch (err) {
      alert(err.message || 'Failed to revoke other sessions');
    } finally {
      btn.disabled = false;
    }
  });

  await loadSessions();
}

export function unmount() {
  if (unsubscribeState) {
    unsubscribeState();
    unsubscribeState = null;
  }
}
