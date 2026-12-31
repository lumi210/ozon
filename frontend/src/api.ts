export type RecordData = Record<string, any>;
const sessionKey = 'ozon-workspace-session';
export const device = localStorage.getItem('ozon-workspace-device') || 'web-' + crypto.randomUUID();
localStorage.setItem('ozon-workspace-device', device);
export function session() { try { return JSON.parse(sessionStorage.getItem(sessionKey) || 'null'); } catch { return null; } }
export function saveSession(value: RecordData | null) { if (value) sessionStorage.setItem(sessionKey, JSON.stringify(value)); else sessionStorage.removeItem(sessionKey); window.dispatchEvent(new Event('session-changed')); }
let refreshing: Promise<void> | null = null;
export async function api<T = any>(path: string, params: RecordData = {}, method = 'GET', retry = true): Promise<T> {
  const url = new URL(path, location.origin);
  const headers: Record<string, string> = { Client: 'pc', 'X-Device-Id': device, 'Content-Type': 'application/json' };
  const current = session();
  if(current?.admin_view && method!=='GET' && path!=='/api.user/logout')throw new Error('管理员查看模式只能查看数据，请在平台后台执行管理操作');
  if (current?.access_token) headers.Authorization = 'Bearer ' + current.access_token;
  const options: RequestInit = { method, headers, signal: AbortSignal.timeout(60000) };
  if (method === 'GET') Object.entries(params).forEach(([key, value]) => { if (value !== '' && value != null) url.searchParams.set(key, Array.isArray(value) ? JSON.stringify(value) : String(value)); });
  else { options.body = JSON.stringify(params); headers['Idempotency-Key'] = crypto.randomUUID(); }
  const response = await fetch(url, options);
  const text = await response.text();
  const body = JSON.parse(text, ((key: string, value: any, context?: {source: string}) => {
    if (typeof value === 'number' && Number.isInteger(value) && !Number.isSafeInteger(value) && context?.source) return context.source;
    return value;
  }) as any);
  if (response.status === 401 && current?.refresh_token && retry && path !== '/api.auth/refresh') {
    try {
      if (!refreshing) refreshing = api('/api.auth/refresh', { refresh_token: current.refresh_token, device_id: device }, 'POST', false).then(tokens => { saveSession({ ...current, ...tokens }); }).finally(() => { refreshing = null; });
      await refreshing;
    }
    catch { saveSession(null); window.dispatchEvent(new Event('session-expired')); throw new Error('登录已过期，请重新登录'); }
    return api(path, params, method, false);
  }
  if (response.status === 401 && path !== '/api.auth/login') { saveSession(null); window.dispatchEvent(new Event('session-expired')); }
  if (!response.ok || body.code !== 1) { const error = new Error(body.msg || '请求失败') as Error & { detail?: any }; error.detail = body.data; throw error; }
  return body.data as T;
}
export const money = (value: any, currency = 'RUB') => new Intl.NumberFormat('zh-CN', { style: 'currency', currency, maximumFractionDigits: 2 }).format(Number(value || 0));
export const date = (value: any) => value ? String(value).replace('T', ' ').slice(0, 19) : '—';
export function listData(value: any) { return Array.isArray(value) ? value : value?.lists || value?.list || value?.items || []; }
export async function exportFile(path: string, params: RecordData, filename: string) {
  const response = await fetch(path, { method: 'POST', headers: { Authorization: 'Bearer ' + session()?.access_token, Client: 'pc', 'X-Device-Id': device, 'Content-Type': 'application/json' }, body: JSON.stringify(params), signal: AbortSignal.timeout(90000) });
  if (response.headers.get('Content-Type')?.includes('application/json')) { const body = await response.json(); if (!response.ok || body.code !== 1) throw new Error(body.msg || '导出失败'); return body.data; }
  if (!response.ok) throw new Error('导出失败，请重新登录后重试');
  const blob = await response.blob(), url = URL.createObjectURL(blob), anchor = document.createElement('a');
  anchor.href = url; anchor.download = filename; anchor.click(); setTimeout(() => URL.revokeObjectURL(url), 1000);
  return null;
}
