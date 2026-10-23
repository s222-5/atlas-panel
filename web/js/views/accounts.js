// Accounts View (Superuser account management)
import { api } from '../core/api.js';
import { t, format } from '../core/i18n.js';

let activeContainer = null;

export async function mount(container) {
  activeContainer = container;

  container.innerHTML = `
    <div class="cd">
      <div style="display: flex; align-items: center; justify-content: space-between; margin-bottom: 12px;">
        <h2 style="font-size: 18px; margin: 0;">${t('accounts.title', 'Accounts')}</h2>
        <div class="toolbar" style="margin: 0;">
          <button type="button" id="btn-show-add-user" class="bt bt-pri">${t('accounts.addUser', 'Add user')}</button>
          <button type="button" id="accounts-refresh" class="bt">${t('services.refresh', 'Refresh')}</button>
        </div>
      </div>
      <p class="hint">${t('accounts.hint', 'Manage user accounts, roles and passwords. Only the superuser can manage accounts.')}</p>

      <p class="error" id="accounts-error" hidden></p>

      <!-- Add User Modal/Box -->
      <div id="add-user-card" class="cd" style="border: 1px solid var(--bd); background: var(--bg); margin: 16px 0; padding: 16px;" hidden>
        <h3 style="margin: 0 0 12px; font-size: 15px;">${t('accounts.createUserTitle', 'Create new user')}</h3>
        <form id="form-create-user" style="display: flex; flex-direction: column; gap: 12px; max-width: 400px;">
          <div>
            <label class="mu" style="font-size: 12px; display: block; margin-bottom: 4px;">${t('accounts.username', 'Username')}</label>
            <input type="text" id="new-user-name" class="in" required minlength="3" maxlength="32" placeholder="e.g. devops" autocomplete="off" style="width: 100%;">
          </div>
          <div>
            <label class="mu" style="font-size: 12px; display: block; margin-bottom: 4px;">${t('accounts.password', 'Password')}</label>
            <input type="password" id="new-user-pass" class="in" required minlength="8" placeholder="min. 8 characters" autocomplete="new-password" style="width: 100%;">
          </div>
          <div>
            <label class="mu" style="font-size: 12px; display: block; margin-bottom: 4px;">${t('accounts.roleSelect', 'Role')}</label>
            <select id="new-user-role" class="in" style="width: 100%;">
              <option value="admin">${t('accounts.admin', 'Admin')}</option>
              <option value="user" selected>${t('accounts.user', 'User')}</option>
            </select>
          </div>
          <div style="display: flex; gap: 8px; margin-top: 6px;">
            <button type="submit" class="bt bt-pri">${t('accounts.create', 'Create')}</button>
            <button type="button" id="btn-cancel-add-user" class="bt">${t('common.cancel', 'Cancel')}</button>
          </div>
        </form>
      </div>

      <!-- Users Table Container -->
      <div id="accounts-list" style="margin-top: 16px; overflow-x: auto;"></div>
    </div>
  `;

  // Bind Events
  const addBtn = container.querySelector('#btn-show-add-user');
  const addCard = container.querySelector('#add-user-card');
  const cancelAddBtn = container.querySelector('#btn-cancel-add-user');
  const refreshBtn = container.querySelector('#accounts-refresh');
  const form = container.querySelector('#form-create-user');

  addBtn?.addEventListener('click', () => {
    addCard.hidden = !addCard.hidden;
    if (!addCard.hidden) {
      container.querySelector('#new-user-name')?.focus();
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
    const username = container.querySelector('#new-user-name').value.trim();
    const password = container.querySelector('#new-user-pass').value;
    const role = container.querySelector('#new-user-role').value;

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

export function unmount() {
  activeContainer = null;
}

async function loadAccounts(container) {
  showError(container, '');
  const listBox = container.querySelector('#accounts-list');
  if (!listBox) return;

  listBox.innerHTML = `<div class="mu" style="font-size: 13px; padding: 12px 0;">${t('services.refresh', 'Loading')}…</div>`;

  try {
    const data = await api('/api/users');
    const users = Array.isArray(data.users) ? data.users : [];

    if (!users.length) {
      listBox.innerHTML = `<p class="mu">${t('accounts.empty', 'No users found.')}</p>`;
      return;
    }

    let rowsHtml = '';
    users.forEach((u) => {
      const isSuper = u.role === 'superuser';
      const roleLabel = isSuper
        ? t('accounts.superuser', 'Superuser')
        : u.role === 'admin'
        ? t('accounts.admin', 'Admin')
        : t('accounts.user', 'User');

      const roleBadgeClass = isSuper ? 'bdg-root' : u.role === 'admin' ? 'bdg-warn' : 'bdg-norm';
      const totpText = u.totp_enabled ? '✓ Enabled' : '—';
      const createdStr = u.created_at ? new Date(u.created_at).toLocaleDateString() : '—';

      rowsHtml += `
        <tr style="border-bottom: 1px solid var(--bd);">
          <td style="padding: 10px 8px; font-weight: 500;">
            ${escapeHtml(u.username)}
          </td>
          <td style="padding: 10px 8px;">
            <span class="badge ${roleBadgeClass}">${roleLabel}</span>
          </td>
          <td style="padding: 10px 8px; font-size: 13px;" class="mu">${totpText}</td>
          <td style="padding: 10px 8px; font-size: 13px;" class="mu">${createdStr}</td>
          <td style="padding: 10px 8px; text-align: right;">
            ${
              isSuper
                ? '<span class="mu" style="font-size: 12px;">Protected</span>'
                : `
              <button type="button" class="bt btn-sm btn-role" data-id="${u.id}" data-role="${u.role}">
                ${t('accounts.changeRole', 'Change role')}
              </button>
              <button type="button" class="bt btn-sm btn-pwd" data-id="${u.id}" data-user="${escapeHtml(u.username)}">
                ${t('accounts.resetPassword', 'Reset password')}
              </button>
              <button type="button" class="bt btn-sm btn-del" style="color: var(--err);" data-id="${u.id}" data-user="${escapeHtml(u.username)}">
                ${t('accounts.deleteUser', 'Delete')}
              </button>
            `
            }
          </td>
        </tr>
      `;
    });

    listBox.innerHTML = `
      <table style="width: 100%; border-collapse: collapse; text-align: left;">
        <thead>
          <tr style="border-bottom: 1px solid var(--bd); font-size: 12px;" class="mu">
            <th style="padding: 8px;">${t('accounts.username', 'Username')}</th>
            <th style="padding: 8px;">${t('accounts.role', 'Role')}</th>
            <th style="padding: 8px;">${t('accounts.totp', '2FA')}</th>
            <th style="padding: 8px;">${t('accounts.created', 'Created')}</th>
            <th style="padding: 8px; text-align: right;">${t('accounts.actions', 'Actions')}</th>
          </tr>
        </thead>
        <tbody>
          ${rowsHtml}
        </tbody>
      </table>
    `;

    // Bind action buttons
    listBox.querySelectorAll('.btn-role').forEach((btn) => {
      btn.addEventListener('click', () => handleToggleRole(container, btn.dataset.id, btn.dataset.role));
    });

    listBox.querySelectorAll('.btn-pwd').forEach((btn) => {
      btn.addEventListener('click', () => handleResetPassword(container, btn.dataset.id, btn.dataset.user));
    });

    listBox.querySelectorAll('.btn-del').forEach((btn) => {
      btn.addEventListener('click', () => handleDeleteUser(container, btn.dataset.id, btn.dataset.user));
    });
  } catch (err) {
    if (err.status === 403) {
      listBox.innerHTML = `<div class="cd" style="padding: 24px; text-align: center;"><p class="error">${t('accounts.forbidden', 'Only the superuser can view and manage accounts.')}</p></div>`;
      container.querySelector('#btn-show-add-user').style.display = 'none';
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
  const promptMsg = format(t('accounts.newPasswordPrompt', 'Enter new password for {username} (min. 8 characters):'), { username });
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
  const confirmMsg = format(t('accounts.deleteConfirm', 'Are you sure you want to delete user {username}?'), { username });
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
