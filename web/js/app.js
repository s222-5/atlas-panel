// Atlas Panel — Shell Controller
// Vanilla ES modules + Design System. Coordinates modular views, shell navigation, and root mode.

import { initTheme, getThemePreference, setThemePreference } from './core/theme.js';
import { initResponsive } from './core/responsive.js';
import { initI18n, t, format } from './core/i18n.js';
import { api } from './core/api.js';
import { canUseRootMode, setState, getState } from './core/state.js';
import { registerView, navigate } from './core/router.js';
import { onAuthSuccess } from './views/auth.js';

// Initialize core systems
initTheme();
initResponsive();
await initI18n();

// Register modular views
registerView('login', () => import('./views/auth.js'));
registerView('setup', () => import('./views/auth.js'));
registerView('dashboard', () => import('./views/dashboard.js'));
registerView('services', () => import('./views/services.js'));
registerView('activity', () => import('./views/activity.js'));
registerView('files', () => import('./views/files.js'));
registerView('terminal', () => import('./views/terminal.js'));
registerView('accounts', () => import('./views/accounts.js'));
registerView('profile', () => import('./views/profile.js'));

// Auth success hook
onAuthSuccess((me) => {
  enterDashboard(me);
});

// --- Theme Toggle -----------------------------------------------------------
document.getElementById('btn-theme')?.addEventListener('click', () => {
  const current = getThemePreference();
  const next = current === 'dark' ? 'light' : 'dark';
  setThemePreference(next);
});

// --- Root Mode State & Timers -----------------------------------------------
let rootActive = false;
let rootSeconds = 0;
let rootTimer = null;

function pad(n) {
  return n < 10 ? '0' + n : String(n);
}

function formatTime(totalSeconds) {
  const m = Math.floor(totalSeconds / 60);
  const s = totalSeconds % 60;
  return `${pad(m)}:${pad(s)}`;
}

function updateRootDisplay() {
  const app = document.getElementById('app');
  const tpRootBtn = document.getElementById('btn-root-toggle');
  const tpRootStatus = document.getElementById('tp-root-status');
  const tpRootText = document.getElementById('tp-root-text');
  const sbMode = document.getElementById('sb-mode');
  const mobileRootBtn = document.getElementById('btn-mobile-root');
  const canUseRoot = canUseRootMode();

  if (app) app.classList.toggle('root', rootActive);
  if (tpRootBtn) tpRootBtn.hidden = !canUseRoot || rootActive;
  if (mobileRootBtn) mobileRootBtn.hidden = !canUseRoot;

  if (rootActive) {
    const formatted = formatTime(rootSeconds);
    if (tpRootStatus) tpRootStatus.hidden = false;
    if (tpRootText) tpRootText.textContent = `Root ${formatted}`;
    if (sbMode) {
      sbMode.textContent = t('root.modeRoot', 'Root');
      sbMode.className = 'tag rt';
    }
    if (mobileRootBtn) {
      mobileRootBtn.classList.add('on');
    }
  } else {
    if (tpRootStatus) tpRootStatus.hidden = true;
    if (sbMode) {
      sbMode.textContent = t('root.modeNormal', 'Normal');
      sbMode.className = 'tag';
    }
    if (mobileRootBtn) {
      mobileRootBtn.classList.remove('on');
    }
  }

  setState({
    rootMode: {
      active: rootActive,
      secondsLeft: rootSeconds,
    },
  });
}

function setRootState(active, seconds) {
  rootActive = !!active;
  rootSeconds = Number(seconds) || 0;
  updateRootDisplay();

  if (rootTimer) {
    clearInterval(rootTimer);
    rootTimer = null;
  }

  if (rootActive) {
    rootTimer = setInterval(() => {
      rootSeconds = Math.max(0, rootSeconds - 1);
      updateRootDisplay();
      if (rootSeconds === 0) {
        clearInterval(rootTimer);
        rootTimer = null;
        setRootState(false, 0);
      }
    }, 1000);
  }
}

// Open Root Modal
document.getElementById('btn-root-toggle')?.addEventListener('click', () => {
  const errEl = document.getElementById('root-error');
  if (errEl) errEl.hidden = true;
  const dialog = document.getElementById('root-modal');
  if (dialog) dialog.hidden = false;
});

document.getElementById('btn-root-cancel')?.addEventListener('click', () => {
  const dialog = document.getElementById('root-modal');
  if (dialog) dialog.hidden = true;
});

// Extend Root Mode
document.getElementById('btn-root-extend')?.addEventListener('click', () => {
  const errEl = document.getElementById('root-error');
  if (errEl) errEl.hidden = true;
  const dialog = document.getElementById('root-modal');
  if (dialog) dialog.hidden = false;
});

// End Root Mode Now
document.getElementById('btn-root-end')?.addEventListener('click', async () => {
  try {
    await api('/api/root/end', { method: 'POST' });
    setRootState(false, 0);
  } catch (err) {
    console.error('Failed to end root mode', err);
  }
});

// Root Form Submit
document.getElementById('root-form')?.addEventListener('submit', async (e) => {
  e.preventDefault();
  const errEl = document.getElementById('root-error');
  if (errEl) errEl.hidden = true;
  try {
    const formVals = {};
    new FormData(e.target).forEach((v, k) => {
      const val = String(v).trim();
      if (val !== '') formVals[k] = val;
    });
    if (formVals.duration) formVals.duration = Number(formVals.duration);
    const data = await api('/api/root/start', {
      method: 'POST',
      body: JSON.stringify(formVals),
    });
    setRootState(true, data.root_seconds || 0);
    e.target.reset();
    document.getElementById('root-totp-row').hidden = true;
    document.getElementById('root-modal').hidden = true;
  } catch (err) {
    if (err.status === 401) {
      document.getElementById('root-totp-row').hidden = false;
    }
    if (errEl) {
      errEl.textContent = err.message || t('root.failed', 'Root mode could not be started');
      errEl.hidden = false;
    }
  }
});

// --- Global Undo Dialog -----------------------------------------------------
let undoDialogAudit = '';
let undoDialogCallback = null;
let undoDialogOpener = null;
let undoDialogGeneration = 0;
let undoDialogBusy = false;

function closeUndoDialog() {
  const dialog = document.getElementById('undo-modal');
  if (dialog) dialog.hidden = true;
  undoDialogGeneration++;
  undoDialogAudit = '';
  undoDialogCallback = null;
  const opener = undoDialogOpener;
  undoDialogOpener = null;
  if (opener?.isConnected && !opener.disabled) opener.focus();
}

window.atlasOpenUndoDialog = async function (auditId, openerBtn, onComplete) {
  if (undoDialogBusy) return;
  const generation = ++undoDialogGeneration;
  undoDialogOpener = openerBtn || document.activeElement;
  undoDialogAudit = auditId;
  undoDialogCallback = onComplete;
  const dialog = document.getElementById('undo-modal');
  const conflictEl = document.getElementById('undo-conflict');
  const strategyRow = document.getElementById('undo-strategy-row');
  const strategySelect = document.getElementById('undo-strategy');
  const descEl = document.getElementById('undo-desc');
  const yesBtn = document.getElementById('undo-yes');

  if (conflictEl) conflictEl.hidden = true;
  if (strategyRow) strategyRow.hidden = true;
  if (strategySelect) strategySelect.value = 'cancel';
  if (yesBtn) yesBtn.disabled = true;
  if (descEl) descEl.textContent = t('undo.loading', 'Loading preview…');
  if (dialog) dialog.hidden = false;
  document.getElementById('undo-no')?.focus();

  try {
    const p = await api('/api/undo/preview', {
      method: 'POST',
      body: JSON.stringify({ audit_log_id: auditId }),
    });
    if (undoDialogGeneration !== generation || dialog?.hidden) return;
    const en = p.undo_entry || {};
    if (descEl) {
      descEl.textContent = format('undo.desc', {
        type: en.type || '?',
        path: p.affected_paths?.join(', ') || en.original_path || en.new_path || '—',
      }, `Undo ${en.type}: ${en.original_path || en.new_path || '—'}`);
    }

    if (p.root_required && !rootActive && conflictEl) {
      conflictEl.hidden = false;
      conflictEl.textContent = t('undo.rootRequired', 'A root session is required for this action.');
    }
    if (p.conflict && conflictEl && strategyRow) {
      conflictEl.hidden = false;
      conflictEl.textContent = format('undo.conflict', { m: p.conflict.message }, `Conflict: ${p.conflict.message}`);
      strategyRow.hidden = false;
    }
    if (yesBtn) yesBtn.disabled = !!(p.root_required && !rootActive);
  } catch (err) {
    if (undoDialogGeneration !== generation || dialog?.hidden) return;
    closeUndoDialog();
    alert(err.message);
  }
};

document.getElementById('undo-no')?.addEventListener('click', () => {
  if (!undoDialogBusy) closeUndoDialog();
});

// Keep keyboard focus inside the visible modal, including during preview.
window.addEventListener('keydown', (e) => {
  const scrim = document.getElementById('undo-modal');
  if (!scrim || scrim.hidden) return;
  const dialog = scrim.querySelector('[role="dialog"]');
  if (e.key === 'Escape') {
    e.preventDefault();
    e.stopImmediatePropagation();
    if (!undoDialogBusy) closeUndoDialog();
    return;
  }
  if (e.key !== 'Tab') {
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
      e.preventDefault();
      e.stopImmediatePropagation();
    }
    return;
  }
  const controls = [...dialog.querySelectorAll('button:not(:disabled), select:not(:disabled)')]
    .filter(el => !el.closest('[hidden]'));
  const first = controls[0], last = controls.at(-1);
  if (!first) {
    e.preventDefault();
    dialog.focus();
  } else if (!controls.includes(document.activeElement) ||
      (e.shiftKey && document.activeElement === first) ||
      (!e.shiftKey && document.activeElement === last)) {
    e.preventDefault();
    (e.shiftKey ? last : first).focus();
  }
}, true);

document.getElementById('undo-yes')?.addEventListener('click', async (e) => {
  const btn = e.currentTarget;
  if (undoDialogBusy || btn.disabled) return;
  undoDialogBusy = true;
  const cancel = document.getElementById('undo-no');
  const select = document.getElementById('undo-strategy');
  const callback = undoDialogCallback;
  btn.disabled = true;
  if (cancel) cancel.disabled = true;
  if (select) select.disabled = true;
  document.querySelector('#undo-modal [role="dialog"]')?.focus();
  const strategy = document.getElementById('undo-strategy')?.value || 'cancel';
  try {
    await api('/api/undo', {
      method: 'POST',
      body: JSON.stringify({
        audit_log_id: undoDialogAudit,
        cascade: strategy === 'cascade',
        force: strategy === 'force',
      }),
    });
    closeUndoDialog();
    if (callback) callback();
  } catch (err) {
    closeUndoDialog();
    alert(err.message);
  } finally {
    undoDialogBusy = false;
    if (cancel) cancel.disabled = false;
    if (select) select.disabled = false;
    btn.disabled = false;
  }
});

// --- Shell Navigation -------------------------------------------------------
document.querySelectorAll('[data-view]').forEach((btn) => {
  btn.addEventListener('click', (e) => {
    const target = e.currentTarget;
    const viewName = target.dataset.view;
    if (viewName) navigate(viewName);
  });
});

// Mobile root mode & profile triggers
document.getElementById('btn-mobile-root')?.addEventListener('click', () => {
  const errEl = document.getElementById('root-error');
  if (errEl) errEl.hidden = true;
  const dialog = document.getElementById('root-modal');
  if (dialog) dialog.hidden = false;
});

document.getElementById('btn-mobile-profile')?.addEventListener('click', () => {
  navigate('profile');
});

// Global shortcut for Jump to (Ctrl+K or Cmd+K)
window.addEventListener('keydown', (e) => {
  if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
    const search = document.getElementById('tp-search');
    if (search && !search.hidden) {
      e.preventDefault();
      search.focus();
      search.select?.();
    }
  }
});

// --- Session & Dashboard Entrance -------------------------------------------
async function enterDashboard(me) {
  setState({ user: me });

  const sbUser = document.getElementById('sb-user');
  const sbRole = document.getElementById('sb-role');
  const sbAvatar = document.getElementById('sb-avatar');
  const sbHost = document.getElementById('sb-host');
  const mobProfile = document.getElementById('btn-mobile-profile');

  const initials = (me.username || 'AD').slice(0, 2).toUpperCase();

  if (sbUser) sbUser.textContent = me.username;
  if (sbRole) sbRole.textContent = me.role === 'superuser' ? t('accounts.superuser', 'Superuser') : me.role;
  if (sbAvatar) sbAvatar.textContent = initials;
  if (mobProfile) {
    mobProfile.textContent = initials;
    mobProfile.hidden = false;
  }
  if (sbHost) sbHost.textContent = window.location.hostname || 'srv-eu-01';

  // Show navigation and actions for signed-in sessions
  document.getElementById('sidebar').hidden = false;
  document.getElementById('btn-logout').hidden = false;

  // Show accounts tab and admin group if superuser
  const isSuper = me.role === 'superuser';
  const accNav = document.getElementById('nav-accounts');
  const lblAdmin = document.getElementById('lbl-admin');
  if (accNav) accNav.hidden = !isSuper;
  if (lblAdmin) lblAdmin.hidden = !isSuper;

  setRootState(me.root_active, me.root_seconds || 0);
  await navigate('dashboard');
}

// --- Logout -----------------------------------------------------------------
document.getElementById('btn-logout')?.addEventListener('click', async () => {
  try {
    await api('/api/logout', { method: 'POST' });
  } catch {
    /* session may already be gone */
  }
  setRootState(false, 0);
  setState({ user: null });
  document.getElementById('sidebar').hidden = true;
  document.getElementById('btn-logout').hidden = true;
  document.getElementById('btn-root-toggle').hidden = true;
  document.getElementById('tp-root-status').hidden = true;
  const mobProfile = document.getElementById('btn-mobile-profile');
  const mobRoot = document.getElementById('btn-mobile-root');
  if (mobProfile) mobProfile.hidden = true;
  if (mobRoot) mobRoot.hidden = true;
  await navigate('login');
});

// --- Bootstrap --------------------------------------------------------------
async function boot() {
  try {
    const me = await api('/api/me');
    await enterDashboard(me);
    return;
  } catch {
    /* not signed in */
  }
  try {
    const status = await api('/api/setup/status');
    await navigate(status.needed ? 'setup' : 'login', { isSetup: status.needed });
  } catch {
    await navigate('login');
  }
}

await boot();
