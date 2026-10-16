// Atlas Panel — bootstrap script: i18n, setup/login/dashboard switching.
// Plain ES module; no framework (design doc §3, §11).

const lang = (navigator.language || "en").toLowerCase().startsWith("tr") ? "tr" : "en";
let T = {};
try {
  T = await fetch(`/locales/${lang}.json`).then((r) => r.json());
} catch {
  T = {};
}

function t(key, fallback = "") {
  return T[key] ?? fallback;
}

document.querySelectorAll("[data-i18n]").forEach((el) => {
  el.textContent = t(el.dataset.i18n, el.textContent);
});

function csrfToken() {
  const row = document.cookie
    .split("; ")
    .find((c) => c.startsWith("atlas_csrf="));
  return row ? row.split("=")[1] : "";
}

async function api(path, options = {}) {
  const res = await fetch(path, {
    credentials: "same-origin",
    ...options,
    headers: {
      "Content-Type": "application/json",
      "X-CSRF-Token": csrfToken(),
      ...(options.headers || {}),
    },
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    const err = new Error(data.error || `HTTP ${res.status}`);
    err.status = res.status;
    throw err;
  }
  return data;
}

const views = {
  setup: document.getElementById("view-setup"),
  login: document.getElementById("view-login"),
  dashboard: document.getElementById("view-dashboard"),
  services: document.getElementById("view-services"),
};

function show(name) {
  Object.entries(views).forEach(([k, el]) => {
    el.hidden = k !== name;
  });
  document.querySelectorAll(".nav-btn").forEach((b) => {
    b.classList.toggle("active", b.dataset.view === name);
  });
}

function showError(id, message) {
  const el = document.getElementById(id);
  el.textContent = message;
  el.hidden = !message;
}

function formValues(form) {
  const out = {};
  new FormData(form).forEach((v, k) => (out[k] = String(v)));
  return out;
}

// --- root mode state --------------------------------------------------------
let rootActive = false;
let rootSeconds = 0;
let rootTimer = null;

function updateRootBadge() {
  if (!rootActive) return;
  document.getElementById("dash-root").textContent =
    t("root.active", "ROOT MODE — {s}s left").replace("{s}", String(rootSeconds));
}

function setRootState(active, seconds) {
  rootActive = !!active;
  rootSeconds = Number(seconds) || 0;
  document.getElementById("dash-root").hidden = !rootActive;
  document.getElementById("btn-root-show").hidden = rootActive;
  document.getElementById("btn-root-end").hidden = !rootActive;
  document.getElementById("root-form").hidden = true;
  document.getElementById("services-root-warning").hidden = rootActive;
  updateRootBadge();
  updateServiceButtons();
  if (rootTimer) {
    clearInterval(rootTimer);
    rootTimer = null;
  }
  if (rootActive) {
    rootTimer = setInterval(() => {
      rootSeconds = Math.max(0, rootSeconds - 1);
      updateRootBadge();
      if (rootSeconds === 0) {
        clearInterval(rootTimer);
        rootTimer = null;
        setRootState(false, 0);
      }
    }, 1000);
  }
}

// --- root mode controls -----------------------------------------------------
document.getElementById("btn-root-show").addEventListener("click", () => {
  showError("root-error", "");
  document.getElementById("root-form").hidden = false;
});

document.getElementById("root-form").addEventListener("submit", async (e) => {
  e.preventDefault();
  showError("root-error", "");
  try {
    const data = await api("/api/root/start", {
      method: "POST",
      body: JSON.stringify(formValues(e.target)),
    });
    setRootState(true, data.root_seconds || 0);
    e.target.reset();
    document.getElementById("root-totp-row").hidden = true;
  } catch (err) {
    if (err.status === 401) {
      // TOTP may be required for this account; reveal the field.
      document.getElementById("root-totp-row").hidden = false;
    }
    showError("root-error", err.message || t("root.failed", "Root mode could not be started"));
  }
});

document.getElementById("btn-root-end").addEventListener("click", async () => {
  showError("root-error", "");
  try {
    await api("/api/root/end", { method: "POST" });
    setRootState(false, 0);
    if (!views.services.hidden) await loadServices();
  } catch (err) {
    showError("root-error", err.message);
  }
});

// --- navigation -------------------------------------------------------------
document.getElementById("nav").addEventListener("click", async (e) => {
  const btn = e.target.closest(".nav-btn");
  if (!btn) return;
  show(btn.dataset.view);
  if (btn.dataset.view === "services") await loadServices();
});

// --- services ---------------------------------------------------------------
async function loadServices() {
  const box = document.getElementById("services-list");
  showError("services-error", "");
  box.textContent = "";
  try {
    const data = await api("/api/services");
    const list = Array.isArray(data.services) ? data.services : [];
    if (!list.length) {
      box.textContent = t("services.empty", "No services found.");
      return;
    }
    for (const u of list) box.appendChild(serviceRow(u));
    updateServiceButtons();
  } catch (err) {
    showError("services-error", err.message);
  }
}

function serviceRow(u) {
  const row = document.createElement("div");
  row.className = "service-row";

  const info = document.createElement("div");
  info.className = "service-info";
  const name = document.createElement("strong");
  name.textContent = u.name;
  const desc = document.createElement("span");
  desc.className = "muted";
  desc.textContent = u.description || "";
  info.append(name, desc);

  const badges = document.createElement("div");
  badges.className = "badges";
  const run = document.createElement("span");
  run.className = "badge" + (u.active ? " badge-ok" : "");
  run.textContent = u.active
    ? t("services.running", "running")
    : t("services.stopped", "stopped");
  const en = document.createElement("span");
  en.className = "badge" + (u.enabled ? " badge-ok" : "");
  en.textContent = u.enabled
    ? t("services.enabled", "enabled")
    : t("services.disabled", "disabled");
  badges.append(run, en);

  const actions = document.createElement("div");
  actions.className = "service-actions";
  for (const action of ["start", "stop", "restart", "enable", "disable"]) {
    const b = document.createElement("button");
    b.type = "button";
    b.className = "svc-btn";
    b.dataset.unit = u.name;
    b.dataset.action = action;
    b.textContent = t(`services.${action}`, action);
    b.disabled = !rootActive;
    actions.appendChild(b);
  }

  row.append(info, badges, actions);
  return row;
}

function updateServiceButtons() {
  document.querySelectorAll(".svc-btn").forEach((b) => {
    b.disabled = !rootActive;
  });
}

document.getElementById("services-list").addEventListener("click", async (e) => {
  const btn = e.target.closest(".svc-btn");
  if (!btn || btn.disabled) return;
  btn.disabled = true;
  showError("services-error", "");
  try {
    await api("/api/services/action", {
      method: "POST",
      body: JSON.stringify({ unit: btn.dataset.unit, action: btn.dataset.action }),
    });
    await loadServices();
  } catch (err) {
    showError("services-error", err.message);
    btn.disabled = !rootActive;
  }
});

document.getElementById("services-refresh").addEventListener("click", loadServices);

async function enterDashboard(me) {
  document.getElementById("dash-user").textContent = me.username;
  document.getElementById("dash-role").textContent = me.role;
  document.getElementById("who").textContent = me.username;
  document.getElementById("nav").hidden = false;
  setRootState(me.root_active, me.root_seconds || 0);
  show("dashboard");
}

// --- setup -----------------------------------------------------------------
document.getElementById("setup-form").addEventListener("submit", async (e) => {
  e.preventDefault();
  showError("setup-error", "");
  try {
    await api("/api/setup", {
      method: "POST",
      body: JSON.stringify(formValues(e.target)),
    });
    enterDashboard({ username: formValues(e.target).username, role: "superuser", root_active: false });
  } catch (err) {
    showError("setup-error", err.message);
  }
});

// --- login -----------------------------------------------------------------
document.getElementById("login-form").addEventListener("submit", async (e) => {
  e.preventDefault();
  showError("login-error", "");
  const values = formValues(e.target);
  try {
    const me = await api("/api/login", {
      method: "POST",
      body: JSON.stringify(values),
    });
    enterDashboard({ ...me, root_active: false });
  } catch (err) {
    if (err.status === 401 && err.message === "invalid credentials") {
      // Reveal the TOTP field on the next attempt once 2FA may be required.
      document.getElementById("totp-row").hidden = false;
    }
    showError("login-error", err.message);
  }
});

// --- logout ----------------------------------------------------------------
document.getElementById("logout").addEventListener("click", async () => {
  try {
    await api("/api/logout", { method: "POST" });
  } catch {
    /* session may already be gone */
  }
  setRootState(false, 0);
  document.getElementById("nav").hidden = true;
  document.getElementById("who").textContent = "";
  show("login");
});

// --- bootstrap -------------------------------------------------------------
async function boot() {
  try {
    const me = await api("/api/me");
    await enterDashboard(me);
    return;
  } catch {
    /* not signed in */
  }
  try {
    const status = await api("/api/setup/status");
    show(status.needed ? "setup" : "login");
  } catch {
    show("login");
  }
}

await boot();
