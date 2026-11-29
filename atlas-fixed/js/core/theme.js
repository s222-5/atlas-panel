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

export function applyTheme() {
  const pref = getThemePreference();
  const prefersDark = window.matchMedia && window.matchMedia('(prefers-color-scheme: dark)').matches;
  const isDark = pref === 'dark' || (pref === 'system' && prefersDark);

  const root = document.documentElement;
  if (isDark) {
    root.classList.remove('lt');
    root.classList.add('dk');
  } else {
    root.classList.remove('dk');
    root.classList.add('lt');
  }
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
