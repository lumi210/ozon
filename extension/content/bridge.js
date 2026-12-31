(() => {
  if (window.top !== window || globalThis.__erpBridge) return;
  globalThis.__erpBridge = true;
  const origin = location.origin, pending = new Map();
  const post = data => window.postMessage({ source: 'erp-plugin', ...data }, origin);
  window.addEventListener('message', async event => {
    if (event.source !== window || event.origin !== origin || event.data?.source !== 'erp-page') return;
    const data = event.data;
    if (data.type === 'TICKET_RESULT') {
      const entry = pending.get(data.id);
      if (entry) { clearTimeout(entry.timer); pending.delete(data.id); entry.reply({ ok: data.ok, ticket: data.ticket, error: data.error }); }
      return;
    }
    const types = { PING: 'PING', CONNECT: 'CONNECT', DISCONNECT: 'DISCONNECT', WORKSPACE: 'WORKSPACE', TOP_PRODUCTS:'TOP_PRODUCTS', TOP_CATEGORIES:'TOP_CATEGORIES', CATEGORY_SOURCES:'CATEGORY_SOURCES', CATEGORY_MARKET:'CATEGORY_MARKET', CATEGORY_SHARES:'CATEGORY_SHARES', EYE_SYNC:'EYE_SYNC' };
    if (!types[data.type] && data.type!=='TOP_PRODUCT_DETAILS') return;
    try {
      const res = await chrome.runtime.sendMessage({ type: data.type==='TOP_PRODUCT_DETAILS'?'TOP_PRODUCT_DETAILS':types[data.type], sku:data.sku, userId: data.userId, company:data.company, category:data.category, offset:data.offset, date_from:data.date_from, date_to:data.date_to });
      post({ type: data.type === 'PING' ? 'PONG' : 'RESULT', id: data.id, ...res });
    } catch { post({ type: 'RESULT', id: data.id, ok: false, error: '请刷新页面重新连接插件' }); }
  });
  chrome.runtime.onMessage.addListener((msg, _sender, reply) => {
    if(msg.type==='CONNECTION_CLEARED'){post({type:'CONNECTION_CLEARED'});return;}
    if (msg.type !== 'REQUEST_TICKET') return;
    const id = msg.request.id;
    const timer = setTimeout(() => { pending.delete(id); reply({ ok: false, error: 'ERP 授权超时，请保持登录页面打开' }); }, 25000);
    pending.set(id, { timer, reply });
    post({ type: 'TICKET_REQUEST', ...msg.request });
    return true;
  });
})();
