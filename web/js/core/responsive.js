// Screen class detection for Atlas: Wide (desktop & landscape tablet) vs Compact (phone & portrait tablet).
// Selected strictly with matchMedia (never User-Agent) and re-evaluated on resize/rotation.

const WIDE_QUERY = '(min-width: 768px)';
let isWideScreen = true;
const listeners = new Set();

export function isWide() {
  return isWideScreen;
}

export function onLayoutChange(callback) {
  listeners.add(callback);
  return () => listeners.delete(callback);
}

function evaluateLayout() {
  const mql = window.matchMedia(WIDE_QUERY);
  const nowWide = mql.matches;
  if (nowWide !== isWideScreen) {
    isWideScreen = nowWide;
    updateDOMClasses();
    listeners.forEach((fn) => {
      try {
        fn(isWideScreen);
      } catch (err) {
        console.error('Error in layout change listener', err);
      }
    });
  }
}

function updateDOMClasses() {
  const root = document.documentElement;
  if (isWideScreen) {
    root.classList.remove('layout-compact');
    root.classList.add('layout-wide');
  } else {
    root.classList.remove('layout-wide');
    root.classList.add('layout-compact');
  }
}

export function initResponsive() {
  const mql = window.matchMedia(WIDE_QUERY);
  isWideScreen = mql.matches;
  updateDOMClasses();
  if (mql.addEventListener) {
    mql.addEventListener('change', evaluateLayout);
  } else {
    window.addEventListener('resize', evaluateLayout);
  }
}
