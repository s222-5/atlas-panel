// Keep the runtime status identical in the Dashboard and Services views.
import { t } from './i18n.js';

export function serviceStatus(unit) {
  // Older payloads may only expose the boolean; never override a known state.
  const state = unit.active_state || (unit.active === true ? 'active' : unit.active === false ? 'inactive' : 'unknown');
  switch (state) {
    case 'active':
      return { state, tone: 'ok', label: unit.sub_state && unit.sub_state !== 'running' ? t("services.active", "Active") : t("services.running", "Running") };
    case 'inactive':
      return { state, tone: '', label: t("services.stopped", "Stopped") };
    case 'failed':
      return { state, tone: 'er', label: t("services.failed", "Failed") };
    case 'activating':
      return { state, tone: 'rt', label: t("services.activating", "Starting") };
    case 'deactivating':
      return { state, tone: 'rt', label: t("services.deactivating", "Stopping") };
    case 'reloading':
      return { state, tone: 'rt', label: t("services.reloading", "Reloading") };
    default:
      return { state: 'unknown', tone: '', label: t("services.unknown", "Unknown") };
  }
}

export function serviceStatusTag(unit) {
  const { tone, label } = serviceStatus(unit);
  const tag = document.createElement('span');
  tag.className = tone ? `tag ${tone}` : 'tag';
  tag.style.minWidth = '88px';
  tag.style.flexShrink = '0';
  const dot = document.createElement('span');
  dot.className = 'dot';
  dot.setAttribute('aria-hidden', 'true');
  tag.append(dot, document.createTextNode(label));
  return tag;
}
