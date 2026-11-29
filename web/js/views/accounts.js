// Accounts View — Superuser account management (modern table & creation card)
import { api } from '../core/api.js';
import { t, format, getLanguage } from '../core/i18n.js';
import { getState } from '../core/state.js';

export async function mount(container) {
  container.innerHTML = `
    <div style="display: flex; flex-direction: column; gap: 20px;">
      <!-- Create New User Form Card -->
      <div id="add-user-card" class="cd" hidden>
        <h2 style="font-size: 15px; font-weight: 600; margin-bottom: 16px;">${t('accounts.createUserTitle', 'New user')}</h2>
        <form id="form-create-user" style="display: flex; gap: 16px; flex-wrap: wrap; align-items: flex-end;">
          <div class="field" style="flex: 1 1 200px;">
            <label for="nu">${t('accounts.username', 'Username')}</label>
            <input id="nu" class="in" required minlength="3" maxlength="32" placeholder="3–32 characters" autocomplete="off">
          </div>
          <div class="field" style="flex: 1 1 200px;">
            <label for="np">${t('accounts.password', 'Password')}</label>
            <input id="np" class="in" type="password" required minlength="8" placeholder="At least 8 characters" autocomplete="new-password">
          </div>
          <div class="field" style="flex: 0 1 160px;">
            <label for="nr">${t('accounts.roleSelect', 'Role')}</label>
            <select id="nr" class="in">
              <option value="user" selected>${t('accounts.user', 'User')}</option>
              <option value="admin">${t('accounts.admin', 'Admin')}</option>
            </select>
          </div>
          <div style="display: flex; gap: 8px;">
            <button type="submit" class="bt p">${t('accounts.create', 'Create')}</button>
            <button type="button" id="btn-cancel-add-user" class="bt g">${t('common.cancel', 'Cancel')}</button>
          </div>
        </form>
      </div>

      <!-- Users Flush Table Card -->
      <div class="cd flush">
        <div class="cdh">
          <div>
            <h2>${t('accounts.title', 'Accounts')}</h2>
            <p class="mu" style="font-size: 13px; margin-top: 2px;">${t('accounts.hint', 'Only the superuser can manage accounts.')}</p>
          </div>
          <div style="display: flex; gap: 8px;">
            <button type="button" id="btn-show-add-user" class="bt sm p">
              <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 5v14M5 12h14"></path></svg>
              ${t('accounts.addUser', 'Add user')}
            </button>
            <button type="button" id="accounts-refresh" class="bt sm g">${t('services.refresh', 'Refresh')}</button>
          </div>
        </div>

        <div style="overflow-x: auto;">
          <table class="tb">
            <thead>
              <tr>
                <th>${t('accounts.username', 'Username')}</th>
                <th>${t('accounts.role', 'Role')}</th>
                <th>${t('accounts.totp', '2FA')}</th>
                <th>${t('accounts.created', 'Created')}</th>
                <th style="text-align: right;">${t('accounts.actions', 'Actions')}</th>
              </tr>
            </thead>
            <tbody id="accounts-tbody">
              <tr><td colspan="5" class="mu" style="text-align: center; padding: 24px;">${t('services.refresh', 'Loading')}…</td></tr>
            </tbody>
          </table>
        </div>
      </div>

      <p class="error" id="accounts-error" hidden></p>
    </div>
  `;

  const addBtn = container.querySelector('#btn-show-add-user');
  const addCard = container.querySelector('#add-user-card');
  const cancelAddBtn = container.querySelector('#btn-cancel-add-user');
  const refreshBtn = container.querySelector('#accounts-refresh');
  const form = container.querySelector('#form-create-user');

  addBtn?.addEventListener('click', () => {
    addCard.hidden = !addCard.hidden;
    if (!addCard.hidden) {
      container.querySelector('#nu')?.focus();
    }
  });

  cancelAddBtn?.addEventListener('click', () => {
    addCard.hidden = true;
    form.reset();
  });

  refreshBtn?.addEventListener('click', () => loadAccounts(container));

  form?.addEventListener('submit', async (e) => {
    e.preventDefault();
    showError(container, '');
    const username = container.querySelector('#nu').value.trim();
    const password = container.querySelector('#np').value;
    const role = container.querySelector('#nr').value;

    try {
      await api('/api/users', {
        method: 'POST',
        body: JSON.stringify({ username, password, role }),
      });
      form.reset();
      addCard.hidden = true;
      await loadAccounts(container);
    } catch (err) {
      showError(container, err.message || 'Failed to create user');
    }
  });

  await loadAccounts(container);
}

async function loadAccounts(container) {
  showError(container, '');
  const tbody = container.querySelector('#accounts-tbody');
  if (!tbody) return;

  try {
    const data = await api('/api/users');
    const users = Array.isArray(data.users) ? data.users : [];

    if (!users.length) {
      tbody.innerHTML = `<tr><td colspan="5" class="mu" style="text-align: center; padding: 24px;">${t('accounts.empty', 'No users found.')}</td></tr>`;
      return;
    }

    tbody.innerHTML = '';
    const currentUsername = getState().user?.username;

    users.forEach((u) => {
      const isSuper = u.role === 'superuser';
      const isCurrent = u.username === currentUsername;
      const initials = (u.username || 'AD').slice(0, 2).toUpperCase();

      const roleBadge = isSuper
        ? `<span class="tag ac">${t('accounts.superuser', 'Superuser')}</span>`
        : u.role === 'admin'
        ? `<span class="tag">${t('accounts.admin', 'Admin')}</span>`
        : `<span class="tag">${t('accounts.user', 'User')}</span>`;

      const totpTag = u.totp_enabled
        ? `<span class="tag ok">${t('profile.twoFactorEnabled', 'Enabled')}</span>`
        : `<span class="tag">${t('profile.twoFactorOff', 'Off')}</span>`;

      const createdStr = u.created_at
        ? new Date(u.created_at).toLocaleDateString(getLanguage(), { month: 'short', day: 'numeric', year: 'numeric' })
        : '—';

      const tr = document.createElement('tr');
      const actionCol = (isSuper || isCurrent)
        ? `<span class="mu" style="font-size: 13px;">${isCurrent ? 'You' : 'Protected'}</span>`
        : `
          <div style="display: inline-flex; gap: 8px; justify-content: flex-end;">
            <button type="button" class="bt sm btn-role" data-id="${u.id}" data-role="${u.role}">
              ${u.role === 'admin' ? 'Make user' : 'Make admin'}
            </button>
            <button type="button" class="bt sm btn-pwd" data-id="${u.id}" data-user="${escapeHtml(u.username)}">
              ${t('accounts.resetPassword', 'Reset password')}
            </button>
            <button type="button" class="bt sm d btn-del" data-id="${u.id}" data-user="${escapeHtml(u.username)}">
              ${t('accounts.deleteUser', 'Delete')}
            </button>
          </div>
        `;

      tr.innerHTML = `
        <td>
          <div style="display: flex; align-items: center; gap: 10px;">
            <span class="av" style="width: 30px; height: 30px; font-size: 11px;">${initials}</span>
            <b style="font-weight: 500;">${escapeHtml(u.username)}</b>
          </div>
        </td>
        <td>${roleBadge}</td>
        <td>${totpTag}</td>
        <td class="mu">${createdStr}</td>
        <td style="text-align: right;">${actionCol}</td>
      `;

      tbody.appendChild(tr);
    });

    tbody.querySelectorAll('.btn-role').forEach((btn) => {
      btn.addEventListener('click', () => handleToggleRole(container, btn.dataset.id, btn.dataset.role));
    });
    tbody.querySelectorAll('.btn-pwd').forEach((btn) => {
      btn.addEventListener('click', () => handleResetPassword(container, btn.dataset.id, btn.dataset.user));
    });
    tbody.querySelectorAll('.btn-del').forEach((btn) => {
      btn.addEventListener('click', () => handleDeleteUser(container, btn.dataset.id, btn.dataset.user));
    });
  } catch (err) {
    if (err.status === 403) {
      tbody.innerHTML = `<tr><td colspan="5" class="error" style="text-align: center; padding: 24px;">${t('accounts.forbidden', 'Only the superuser can view and manage accounts.')}</td></tr>`;
      container.querySelector('#btn-show-add-user')?.remove();
      return;
    }
    showError(container, err.message || 'Failed to load accounts');
  }
}

async function handleToggleRole(container, id, currentRole) {
  const newRole = currentRole === 'admin' ? 'user' : 'admin';
  try {
    await api('/api/users/role', {
      method: 'POST',
      body: JSON.stringify({ id, role: newRole }),
    });
    await loadAccounts(container);
  } catch (err) {
    showError(container, err.message || 'Failed to change role');
  }
}

async function handleResetPassword(container, id, username) {
  const promptMsg = format('accounts.newPasswordPrompt', { username }, `Enter new password for ${username} (min. 8 characters):`);
  const newPass = window.prompt(promptMsg);
  if (!newPass) return;
  if (newPass.length < 8) {
    alert('Password must be at least 8 characters');
    return;
  }
  try {
    await api('/api/users/password', {
      method: 'POST',
      body: JSON.stringify({ id, password: newPass }),
    });
    alert('Password successfully reset.');
    await loadAccounts(container);
  } catch (err) {
    showError(container, err.message || 'Failed to reset password');
  }
}

async function handleDeleteUser(container, id, username) {
  const confirmMsg = format('accounts.deleteConfirm', { username }, `Are you sure you want to delete user ${username}?`);
  if (!window.confirm(confirmMsg)) return;
  try {
    await api('/api/users/delete', {
      method: 'POST',
      body: JSON.stringify({ id }),
    });
    await loadAccounts(container);
  } catch (err) {
    showError(container, err.message || 'Failed to delete user');
  }
}

function showError(container, msg) {
  const el = container.querySelector('#accounts-error');
  if (!el) return;
  el.textContent = msg;
  el.hidden = !msg;
}

function escapeHtml(str) {
  return String(str || '')
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;');
}

export function unmount() {}
