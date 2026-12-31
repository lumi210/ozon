import { defineStore } from 'pinia';
import { ref } from 'vue';
import { api, session, saveSession, device, listData, type RecordData } from './api';
export const useWorkspace = defineStore('workspace', () => {
  const user = ref<RecordData | null>(session()?.user || null);
  const authenticated = ref(!!session()?.access_token);
  const shops = ref<RecordData[]>([]), selectedShop = ref<string | undefined>(), menus = ref<RecordData[]>([]);
  const unread = ref(0), running = ref(0);
  function clear() { saveSession(null); authenticated.value = false; user.value = null; shops.value = []; selectedShop.value = undefined; menus.value = []; unread.value = 0; running.value = 0; }
  async function initialize() {
    user.value = await api('/api.user/info');
    const result = await Promise.all([api('/api.shop/lists', { page_size: 200 }), api('/api.menu/all'), api('/api.notification/unread_count')]);
    shops.value = listData(result[0]); menus.value = result[1]?.menus || []; unread.value = result[2]?.count || 0;
  }
  async function login(account: string, password: string) { const data = await api('/api.auth/login', { account, password, device_id: device }, 'POST'); saveSession(data); authenticated.value = true; user.value = data.user; }
  async function logout() { await api('/api.user/logout', {}, 'POST'); clear(); }
  window.addEventListener('session-expired', clear);
  return { user, authenticated, shops, selectedShop, menus, unread, running, initialize, login, logout, clear };
});
