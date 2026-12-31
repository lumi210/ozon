import { send, erpOrigin, DEFAULT_ERP } from './shared.js';
const $=id=>document.getElementById(id);const notice=(s,error=false)=>{$('notice').textContent=s;$('notice').classList.toggle('error',error);};
// Bind controls before any asynchronous request. A stalled worker must never
// leave an apparently usable settings page with no click handlers.
async function request(message,timeout=15000){let timer;try{return await Promise.race([send(message),new Promise((_,reject)=>{timer=setTimeout(()=>reject(Error('插件后台未在 '+timeout/1000+' 秒内响应（'+message.type+'）。请在扩展管理页查看本插件的错误记录。')),timeout);})]);}finally{clearTimeout(timer);}}
$('base').value=DEFAULT_ERP;
$('save').onclick=async()=>{try{const apiBase=erpOrigin($('base').value.trim());if(!await chrome.permissions.request({origins:[apiBase+'/*']}))throw Error('域名访问未获授权');await send({type:'SETTINGS',apiBase,showPanel:$('panel').checked});notice('已保存，请打开并刷新 ERP 页面后连接当前账号。');}catch(e){notice(e.message,true);}};
$('open').onclick=async()=>{const st=await send({type:'STATE'});await chrome.tabs.create({url:st.apiBase+'/settings/plugin'});};
$('export').onclick=async()=>{const {events=[]}=await chrome.storage.local.get('events');const url=URL.createObjectURL(new Blob([JSON.stringify({version:chrome.runtime.getManifest().version,events},null,2)],{type:'application/json'}));const a=document.createElement('a');a.href=url;a.download='ozon-erp-diagnostics.json';a.click();setTimeout(()=>URL.revokeObjectURL(url),1000);};
$('delete').onclick=async()=>{if(!confirm('清除插件本地任务、巡查明细、识图结果和提醒？服务器采集箱记录保留。'))return;await send({type:'DISCONNECT'});await chrome.storage.local.remove(['patrolJob','sellerJob','patrolDetails','searchResults','events','accountKey','reminders','complaintDaily']);await chrome.alarms.clearAll();notice('本地任务与明细已清除。');};

let sellerContext='';
let sellerLoading=false;
async function loadSellerSources(){
 if(sellerLoading)return;
 sellerLoading=true;$('loadSellerSources').disabled=true;$('saveSellerSource').disabled=true;
 $('sellerSourceStatus').textContent='正在检查插件后台和卖家标签页，请稍候（最多15秒）…';
 try{
 const result=await request({type:'GET_SELLER_SOURCES'});sellerContext=result.context;
 const select=$('sellerSource');select.replaceChildren();
 const automatic=document.createElement('option');automatic.value='';automatic.textContent='自动（仅一个公司时）';select.appendChild(automatic);
 for(const source of result.sources){const option=document.createElement('option');option.value=source.key;option.textContent='公司 '+source.company+' · '+new URL(source.origin).hostname+' · '+source.tab_count+' 个页面';select.appendChild(option);}
 select.value=result.selected||'';
 $('sellerSourceStatus').textContent='识别到 '+result.sources.length+' 个公司。'+(result.errors?.length?result.errors.join('；'):'同公司多个页面可正常读取。');
 $('saveSellerSource').disabled=!result.sources.length;
 }catch(e){sellerContext='';$('sellerSourceStatus').textContent=e.message;notice(e.message,true);}
 finally{sellerLoading=false;$('loadSellerSources').disabled=false;}
}
$('loadSellerSources').onclick=()=>loadSellerSources();
$('saveSellerSource').onclick=async()=>{try{await send({type:'SET_SELLER_SOURCE',context:sellerContext,key:$('sellerSource').value});notice('卖家数据来源已保存，商品面板已清除旧数据并重新读取。');}catch(e){notice(e.message,true);}};
request({type:'STATE'},8000).then(state=>{$('base').value=state.apiBase;$('panel').checked=state.showPanel!==false;}).catch(e=>notice(e.message,true));
loadSellerSources();
