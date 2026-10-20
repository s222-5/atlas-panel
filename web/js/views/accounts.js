// Accounts View (Superuser account management)
import { t } from '../core/i18n.js';

export async function mount(container) {
  container.innerHTML = `
    <div class="cd">
      <h2 style="font-size: 18px; margin: 0 0 8px;">${t('nav.accounts', 'Accounts')}</h2>
      <p class="hint">Manage Superuser, Admin and User access levels and session limits.</p>
      <div class="cd" style="padding: 24px; text-align: center; border-style: dashed; margin-top: 16px;">
        <p class="mu" style="margin: 0;">Account management interface will be loaded here.</p>
      </div>
    </div>
  `;
}

export function unmount() {}
