export type Row = Record<string, any>;
const key = 'ozon-platform-admin-session';
export function session(): Row | null { try { return JSON.parse(sessionStorage.getItem(key) || 'null'); } catch { return null; } }
export function save(value: Row | null) { if (value) sessionStorage.setItem(key, JSON.stringify(value)); else sessionStorage.removeItem(key); }
export async function api(path: string, params: Row = {}, method = 'GET') {
  const headers: Record<string,string> = {'Content-Type':'application/json'};
  if (session()?.access_token) headers.Authorization = 'Bearer '+session()!.access_token;
  const url = new URL(path, location.origin), options: RequestInit = {method, headers, signal:AbortSignal.timeout(30000)};
  if (method === 'GET') Object.entries(params).forEach(([k,v]) => { if (v !== '' && v != null) url.searchParams.set(k,String(v)); });
  else options.body = JSON.stringify(params);
  let response: Response, text: string;
  try {
    response = await fetch(url,options);
    text = await response.text();
  } catch (error) {
    if (options.signal?.aborted || (error instanceof Error && ['TimeoutError','AbortError'].includes(error.name))) {
      throw new Error(method === 'GET' ? '管理服务响应超时，请稍后刷新。' : '请求超时，尚不能确认是否保存成功。请先刷新列表核对，再决定是否重试。');
    }
    throw new Error(method === 'GET' ? '无法连接管理服务，请检查网络或稍后刷新。' : '管理服务连接中断，尚不能确认操作结果。请先刷新列表核对，避免重复提交。');
  }
  let body: Row;
  try { body = JSON.parse(text, ((_k:string,v:any,ctx?:{source:string}) => typeof v==='number' && Number.isInteger(v) && !Number.isSafeInteger(v) && ctx?.source ? ctx.source : v) as any); }
  catch { throw new Error('服务返回了无效响应，请检查管理端是否正常运行'); }
  if (response.status===401 && path!=='/admin.api.auth/login') { save(null); window.dispatchEvent(new Event('admin-expired')); }
  if (!response.ok || body.code!==1) throw new Error(body.msg || '操作失败');
  return body.data;
}
export const date = (v:any) => v ? new Date(v).toLocaleString('zh-CN',{hour12:false}) : '—';
export const pretty = (v:any) => JSON.stringify(v,null,2);
