// Reactive state store for Atlas Panel.

const state = {
  user: null,
  activeView: 'dashboard',
  rootMode: {
    active: false,
    secondsLeft: 0,
  },
};

const listeners = new Set();

export function getState() {
  return state;
}

export function setState(patch) {
  Object.assign(state, patch);
  notify();
}

export function subscribe(fn) {
  listeners.add(fn);
  return () => listeners.delete(fn);
}

function notify() {
  listeners.forEach((fn) => {
    try {
      fn(state);
    } catch (err) {
      console.error('Error in state subscriber', err);
    }
  });
}
