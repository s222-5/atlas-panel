// Internationalization (i18n) module for Atlas.
// Language selection: tr or en (stored in localStorage or detected from browser).

const I18N_STORAGE_KEY = 'atlas-lang';
let currentLang = 'en';
let translations = {};

export function getLanguage() {
  return currentLang;
}

export function t(key, fallback = '') {
  return translations[key] ?? fallback;
}

export function format(key, params = {}, fallback = '') {
  let str = t(key, fallback);
  for (const [k, v] of Object.entries(params)) {
    str = str.replaceAll(`{${k}}`, v);
  }
  return str;
}

export function applyI18n(root = document) {
  root.querySelectorAll('[data-i18n]').forEach((el) => {
    const key = el.dataset.i18n;
    el.textContent = t(key, el.textContent);
  });
}

export async function setLanguage(lang) {
  if (lang !== 'tr' && lang !== 'en') {
    lang = 'en';
  }
  currentLang = lang;
  localStorage.setItem(I18N_STORAGE_KEY, lang);
  try {
    const res = await fetch(`/locales/${lang}.json`);
    if (res.ok) {
      translations = await res.json();
    }
  } catch (err) {
    console.error('Failed to load locale', lang, err);
  }
  document.documentElement.lang = currentLang;
  applyI18n();
}

export async function initI18n() {
  const stored = localStorage.getItem(I18N_STORAGE_KEY);
  const browser = (navigator.language || 'en').toLowerCase().startsWith('tr') ? 'tr' : 'en';
  currentLang = stored === 'tr' || stored === 'en' ? stored : browser;
  try {
    const res = await fetch(`/locales/${currentLang}.json`);
    if (res.ok) {
      translations = await res.json();
    }
  } catch (err) {
    console.error('Failed to load initial locale', currentLang, err);
  }
  document.documentElement.lang = currentLang;
  applyI18n();
}
