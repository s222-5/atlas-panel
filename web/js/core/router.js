// Router and dynamic view loader for Atlas Panel.
// Keeps index.html minimal and loads views as separate ES modules.

import { t } from './i18n.js';
import { setState } from './state.js';

const viewRegistry = new Map();
let currentView = null;
let currentViewName = '';

const viewTitles = {
  dashboard: 'dash.title',
  services: 'services.title',
  activity: 'activity.title',
  files: 'nav.files',
  terminal: 'nav.terminal',
  accounts: 'nav.accounts',
  setup: 'setup.title',
  login: 'login.title',
  profile: 'profile.title',
};

export function registerView(name, loader) {
  viewRegistry.set(name, loader);
}

export function getCurrentViewName() {
  return currentViewName;
}

export async function navigate(name, params = {}) {
  const container = document.getElementById('view-container');
  if (!container) return;

  const loader = viewRegistry.get(name);
  if (!loader) {
    console.error(`View "${name}" not registered.`);
    return;
  }

  // Unmount current view if it has an unmount hook
  if (currentView && typeof currentView.unmount === 'function') {
    try {
      currentView.unmount();
    } catch (err) {
      console.error('Error unmounting view', currentViewName, err);
    }
  }

  container.innerHTML = '';
  currentViewName = name;
  setState({ activeView: name });

  // Update navigation button active states in sidebar and mobile tab bar
  document.querySelectorAll('[data-view]').forEach((btn) => {
    const isActive = btn.dataset.view === name;
    btn.classList.toggle('on', isActive);
    btn.classList.toggle('active', isActive);
  });

  // Update page title for desktop and mobile
  const titleText = viewTitles[name] ? t(viewTitles[name], name) : name;
  const titleEl = document.getElementById('page-title');
  if (titleEl) titleEl.textContent = titleText;
  const mobTitleEl = document.getElementById('mobile-page-title');
  if (mobTitleEl) mobTitleEl.textContent = titleText;

  // Jump to search input is shown on dashboard
  const searchInput = document.getElementById('tp-search');
  if (searchInput) {
    searchInput.hidden = name !== 'dashboard';
  }

  try {
    const module = await loader();
    currentView = module;
    if (typeof module.mount === 'function') {
      await module.mount(container, params);
    }
  } catch (err) {
    console.error(`Failed to load view "${name}":`, err);
    container.innerHTML = `<div class="cd error"><p>Failed to load view: ${err.message}</p></div>`;
  }
}
