// API client for Atlas Panel.
// Typed requests, automatic CSRF token injection and JSON error parsing.

export function csrfToken() {
  const row = document.cookie
    .split('; ')
    .find((c) => c.startsWith('atlas_csrf='));
  return row ? row.split('=')[1] : '';
}

export async function api(path, options = {}) {
  const headers = {
    'Content-Type': 'application/json',
    'X-CSRF-Token': csrfToken(),
    ...(options.headers || {}),
  };
  // Multipart uploads set their own boundary; never force JSON there.
  if (options.body instanceof FormData) {
    delete headers['Content-Type'];
  }

  const res = await fetch(path, {
    credentials: 'same-origin',
    ...options,
    headers,
  });

  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    const err = new Error(data.error || `HTTP ${res.status}`);
    err.status = res.status;
    err.data = data;
    if (res.status === 401 && /session expired/i.test(err.message)) {
      window.dispatchEvent(new CustomEvent('atlas:session-expired'));
    }
    throw err;
  }
  return data;
}
