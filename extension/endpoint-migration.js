import { DEFAULT_ERP, hash } from './shared.js';

export const PREVIOUS_ERP = 'https://ozon.magiczhang.ggff.net';
const legacyLocalOrigins = ['http://localhost:8080', 'http://127.0.0.1:8080', 'http://localhost:5173', 'http://127.0.0.1:5173'];

// Only the retired production host and the original, unversioned localhost
// defaults migrate. User-configured independent ERP sites stay untouched.
export async function migrateEndpoint(browser) {
  const saved = await browser.storage.local.get(['apiBase', 'endpointVersion', 'accountKey']);
  const migrate = saved.apiBase === PREVIOUS_ERP || (!saved.endpointVersion && legacyLocalOrigins.includes(saved.apiBase));
  if (migrate) {
    // Rules are account-scoped; retain the same account's saved rule settings.
    // Never carry authorization or running task state across origins.
    if (saved.accountKey) {
      const oldKey = 'collectionRules:' + await hash(saved.apiBase + '\n' + saved.accountKey);
      const newKey = 'collectionRules:' + await hash(DEFAULT_ERP + '\n' + saved.accountKey);
      const rules = await browser.storage.local.get([oldKey, newKey]);
      if (Array.isArray(rules[oldKey]) && rules[newKey] === undefined) await browser.storage.local.set({[newKey]: rules[oldKey]});
    }
    await browser.storage.session.remove(['connection', 'sellerSource']);
    await browser.storage.local.remove(['accountKey', 'patrolDetails', 'patrolJob', 'sellerJob', 'searchResults', 'events', 'reminders', 'complaintDaily']);
    await browser.alarms.clearAll();
    await browser.scripting.unregisterContentScripts({ids: ['custom-erp']}).catch(() => {});
    await browser.storage.local.set({apiBase: DEFAULT_ERP});
  }
  if ((saved.endpointVersion || 0) < 2) await browser.storage.local.set({endpointVersion: 2});
}
