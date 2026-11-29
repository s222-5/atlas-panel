// Theme management for Atlas: Light (.lt), Dark (.dk), or System.
const THEME_KEY = 'atlas-theme';

export function getThemePreference() {
  return localStorage.getItem(THEME_KEY) || 'system';
}

export function setThemePreference(theme) {
  if (theme !== 'light' && theme !== 'dark' && theme !== 'system') {
    theme = 'system';
  }
  localStorage.setItem(THEME_KEY, theme);
  applyTheme();
}

export function isLightTheme() {
  const root = document.documentElement;
  if (root.classList.contains('lt')) return true;
  if (root.classList.contains('dk')) return false;
  const pref = getThemePreference();
  const prefersDark = window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches;
  return !(pref === 'dark' || (pref === 'system' && prefersDark));
}

export function onThemeChange(callback) {
  const handler = (e) => {
    callback(e.detail.isLight, e.detail.theme);
  };
  window.addEventListener('atlas-theme-change', handler);
  return () => window.removeEventListener('atlas-theme-change', handler);
}

export function applyTheme() {
  const pref = getThemePreference();
  const prefersDark = window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches;
  const isDark = pref === 'dark' || (pref === 'system' && prefersDark);
  const isLight = !isDark;

  const root = document.documentElement;
  if (isDark) {
    root.classList.remove('lt');
    root.classList.add('dk');
    root.setAttribute('data-theme', 'dark');
  } else {
    root.classList.remove('dk');
    root.classList.add('lt');
    root.setAttribute('data-theme', 'light');
  }

  window.dispatchEvent(new CustomEvent('atlas-theme-change', {
    detail: { isLight, isDark, theme: pref }
  }));
}

export function initTheme() {
  applyTheme();
  if (window.matchMedia) {
    window.matchMedia('(prefers-color-scheme: dark)').addEventListener('change', () => {
      if (getThemePreference() === 'system') {
        applyTheme();
      }
    });
  }
}

