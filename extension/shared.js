export const DEFAULT_ERP = 'https://ozon.zunkeglobal.com';
export const ACTIONS = new Set([
 'GET /api.ai/image_capabilities','POST /api.ai/image_batch','GET /api.ai/image_results','POST /api.chrome/refine_draft','GET /api.ozon/category_tree',
  'GET /api.config/get_ozon_logistics', 'POST /api.tool/calc_profit', 'POST /api.tool/calc_cp_profit', 'POST /api.chrome/publish_sku',
  'GET /api.chrome/patrol_state',
  'POST /api.chrome/listing_draft',
  'GET /api.chrome/check_update', 'POST /api.chrome/check_data',
  'GET /api.selection.plugin/rule_list', 'POST /api.chrome/favorite', 'POST /api.chrome/collect',
  'GET /api.product.favorite/skus', 'POST /api.product.favorite/toggle',
  'POST /api.shop/set_cookies', 'POST /api.kick_follow_sell/create',
  'POST /api.kick_follow_sell/refresh', 'POST /api.kick_follow_sell/cancel',
  'GET /api.product.import_logs/cookie_payload', 'POST /api.product.import_logs/cookie_result',
]);
export function erpOrigin(value) {
  const u = new URL(value);
  if (u.username || u.password || (u.protocol !== 'https:' && !(u.protocol === 'http:' && ['localhost', '127.0.0.1'].includes(u.hostname)))) throw Error('ERP 地址须为 HTTPS；本机可使用 HTTP');
  if (u.pathname !== '/' || u.search || u.hash) throw Error('请填写 ERP 根地址，不含路径');
  return u.origin;
}
export function ozonURL(sku) {
  if (!/^\d{1,20}$/.test(String(sku))) throw Error('SKU 必须为 1～20 位数字');
  return 'https://www.ozon.ru/product/' + sku + '/';
}
export function nextMorning(now = new Date()) { const d = new Date(now); d.setDate(d.getDate() + 1); d.setHours(10, 0, 0, 0); return d.getTime(); }
export async function hash(value) { return Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(value))), x => x.toString(16).padStart(2, '0')).join(''); }
export async function send(message) {
  const res = await chrome.runtime.sendMessage(message);
  if (!res?.ok) throw Error(res?.error || '扩展连接已断开，请刷新页面');
  return res.data;
}
