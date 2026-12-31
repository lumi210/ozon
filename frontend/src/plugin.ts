import { ref } from 'vue';
import { api, session } from './api';
export const pluginState = ref({ installed: false, version: '', sessionSent: false, connecting: false, lastSeen: 0, enabled: sessionStorage.getItem('ozon-plugin-enabled') === '1' });
let connecting: Promise<void> | null = null;
let connectionEpoch = 0;
let nextAutoConnect = 0;
const pending = new Map<string, {resolve:(value:any)=>void;reject:(error:Error)=>void;timer:number}>();
const post = (data:any) => window.postMessage({source:'erp-page',...data}, location.origin);
export function pluginRequest(type:string, payload:Record<string,any>={}) {
  if (!pluginState.value.installed) return Promise.reject(new Error('尚未检测到插件，请加载扩展并刷新本页'));
  return new Promise<any>((resolve,reject)=>{const id=crypto.randomUUID();const timer=window.setTimeout(()=>{pending.delete(id);reject(new Error(type==='CONNECT'?'插件连接未完成，请在扩展管理页重新加载插件，再刷新本页重试':'插件响应超时'));},['CATEGORY_SHARES','TOP_PRODUCTS','TOP_PRODUCT_DETAILS'].includes(type)?60000:type==='EYE_SYNC'?90000:30000);pending.set(id,{resolve,reject,timer});post({type,id,...payload});});
}
export function connectPlugin(): Promise<void> {
  if(connecting)return connecting;
  const epoch=connectionEpoch;
  pluginState.value.connecting=true;
  connecting=performConnect(epoch).finally(()=>{connecting=null;pluginState.value.connecting=false;nextAutoConnect=Date.now()+15000;});
  return connecting;
}
async function performConnect(epoch:number) {
  if(session()?.admin_view)throw new Error('管理员查看模式不能连接插件');
  const current=session(); if(!current?.user?.id) throw new Error('请先登录 ERP');
  if (!/^1\.(?:[1-9]\d*)\./.test(pluginState.value.version) && Number(pluginState.value.version.split('.')[0])<2) throw new Error('请安装 1.1.0 或以上版本插件');
  let actAs='0';try{actAs=JSON.parse(atob(current.access_token.split('.')[1].replace(/-/g,'+').replace(/_/g,'/'))).act_as||'0';}catch{}
  await pluginRequest('CONNECT',{userId:String(current.user.id)+':'+actAs});
  if(epoch!==connectionEpoch||session()?.user?.id!==current.user.id)throw new Error('账号或连接状态已变更，请重新连接');
  sessionStorage.setItem('ozon-plugin-enabled','1');pluginState.value.enabled=true;pluginState.value.sessionSent=true;
}
export async function disconnectPlugin() {
  connectionEpoch++;
  sessionStorage.removeItem('ozon-plugin-enabled');pluginState.value.enabled=false;pluginState.value.sessionSent=false;
  if(pluginState.value.installed) await pluginRequest('DISCONNECT');
}
export function initPluginBridge() {
  if (window.top!==window) return;
  window.addEventListener('message', async event=>{
    if(event.source!==window || event.origin!==location.origin || event.data?.source!=='erp-plugin')return;
    const data=event.data;
    if(data.type==='PONG' && data.ok){pluginState.value.installed=true;pluginState.value.version=data.data?.version||'';pluginState.value.lastSeen=Date.now();if(pluginState.value.enabled && !pluginState.value.sessionSent && Date.now()>=nextAutoConnect && session()?.access_token)connectPlugin().catch(()=>{pluginState.value.sessionSent=false;});}
    if(data.type==='CONNECTION_CLEARED'){connectionEpoch++;sessionStorage.removeItem('ozon-plugin-enabled');pluginState.value.enabled=false;pluginState.value.sessionSent=false;}
    if(data.type==='RESULT'){const entry=pending.get(data.id);if(entry){clearTimeout(entry.timer);pending.delete(data.id);data.ok?entry.resolve(data.data):entry.reject(new Error(data.error||'插件操作失败'));}}
    if(data.type==='TICKET_REQUEST'){
      try {
        if(!pluginState.value.enabled || !session()?.access_token)throw new Error('请在 ERP 插件中心连接当前账号');
        const grant=await api('/api.chrome/ticket',{method:data.method,path:data.path,shop_id:data.shop_id,resource_id:data.resource_id,body_hash:data.body_hash},'POST');
        post({type:'TICKET_RESULT',id:data.id,ok:true,ticket:grant.ticket});
      }catch(e:any){post({type:'TICKET_RESULT',id:data.id,ok:false,error:e.message});}
    }
  });
  window.addEventListener('session-changed',()=>{if(!session())disconnectPlugin().catch(()=>{});});
  const ping=()=>{if(Date.now()-pluginState.value.lastSeen>10000){pluginState.value.installed=false;pluginState.value.sessionSent=false;}post({type:'PING'});};ping();window.setInterval(ping,3000);
}
export function requirePlugin(_feature:string){return pluginState.value.installed && pluginState.value.sessionSent;}
