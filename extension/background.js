import { ACTIONS, DEFAULT_ERP, erpOrigin, hash, ozonURL } from './shared.js';
import { normalizeRules, applyRules, evaluateRules } from './collection-rules.js';
import { sellerGroups, chooseSellerGroup, sellerOrigin, SELLER_PATTERNS } from './seller-routing.js';
import { createSellerTransport } from './seller-transport.js';
import { migrateEndpoint } from './endpoint-migration.js';
import { createSelectionDetailsReader } from './selection-details.js';
const version = chrome.runtime.getManifest().version;
const sellerTransport = createSellerTransport(chrome, version);
const readSelectionDetails = createSelectionDetailsReader(chrome);
const internal = sender => sender.url?.startsWith(chrome.runtime.getURL(''));
const originOf = value => { try { return new URL(value).origin; } catch { return ''; } };
const legacyLocalOrigins = ['http://localhost:8080', 'http://127.0.0.1:8080', 'http://localhost:5173', 'http://127.0.0.1:5173'];
let endpointMigration;
async function state() {
  if (!endpointMigration) endpointMigration = migrateEndpoint(chrome).catch(error => { endpointMigration = null; throw error; });
  await endpointMigration;
  return { apiBase: DEFAULT_ERP, ...(await chrome.storage.local.get(['apiBase', 'collectCount', 'showPanel'])) };
}
const connection = async () => (await chrome.storage.session.get('connection')).connection;
async function collectionRules(){
 const st=await state(),conn=await connection();if(!conn)throw Error('请先在 ERP 插件中心连接账号');
 const context=await hash(st.apiBase+'\n'+conn.key),key='collectionRules:'+context;
 const stored=(await chrome.storage.local.get(key))[key]||[];
 return {rules:normalizeRules(stored),context,key,account:conn.key};
}
async function collectItem(item){
 validateMarketplaceTitle(item);
 const {rules,context}=await collectionRules();const {payload}=applyRules(rules,item);
 if((await collectionRules()).context!==context)throw Error('ERP 账号已切换，采集已取消');
 const data=await execute('/api.chrome/collect','POST',payload);
 await locked(async()=>{const st=await state(),count=(st.collectCount||0)+1;await chrome.storage.local.set({collectCount:count});await chrome.action.setBadgeText({text:String(Math.min(count,99))});});return data;
}
async function collectMarketplaceManually(item){
 if(!item||!['1688','pdd'].includes(item.platform))throw Error('手动采集仅支持 1688 和拼多多商品详情页');
 validateMarketplaceTitle(item);
 if(!String(item.title||'').trim()||!String(item.item_id||'').trim()||!/^\d+(?:\.\d{1,4})?$/.test(String(item.price||''))||Number(item.price)<=0||[...(item.errors||[]),...(item.detail?.errors||[])].some(e=>e.field==='title'||e.field==='price'))throw Error('商品标题或当前价格未识别，请等待页面加载后刷新重试');
 const {rules,context}=await collectionRules(),match=evaluateRules(rules,item);let payload;
 if(match.allowed)payload=applyRules(rules,item).payload;
 else{payload=structuredClone(item);delete payload.collected_id;if(payload.detail)delete payload.detail.collection_rule;}
 if((await collectionRules()).context!==context)throw Error('ERP 账号已切换，采集已取消');
 const data=await execute('/api.chrome/collect','POST',payload);
 await locked(async()=>{const st=await state(),count=(st.collectCount||0)+1;await chrome.storage.local.set({collectCount:count});await chrome.action.setBadgeText({text:String(Math.min(count,99))});});
 return data;
}
function validateMarketplaceTitle(item){
 if(item?.platform==='pdd'&&/^(?:拼多多(?:商城|购物|商品详情)?|商品详情|登录|Pinduoduo)$/i.test(String(item.title||'').trim()))throw Error('尚未读取到真实商品资料，请等待商品页面加载完成后重试，或手动补充商品信息');
}
let sellerSourcePending;
async function sellerSources(){
 if(sellerSourcePending)return sellerSourcePending;
 sellerSourcePending=readSellerSources().finally(()=>{sellerSourcePending=null;});return sellerSourcePending;
}
async function readSellerSources(){
  const tabs=(await chrome.tabs.query({url:SELLER_PATTERNS})).filter(t=>sellerOrigin(t.url));
  const probes=await Promise.all(tabs.map(async tab=>{let timer;try{
    const response=await Promise.race([sellerTransport.context(tab),new Promise((_,reject)=>{timer=setTimeout(()=>reject(Error('该卖家标签页未响应，请激活并刷新后台页面后重试')),7000);})]);
    return response?.ok?{tab,context:response.data}:{tab,error:'卖家页 '+tab.id+'：'+(response?.error||'卖家页未就绪')};
  }catch(error){return {tab,error:'卖家页 '+tab.id+'：'+error.message};}finally{clearTimeout(timer);}}));
  return {groups:sellerGroups(probes),errors:probes.filter(x=>x.error).map(x=>x.error),tabCount:tabs.length};
}
async function selectedSeller(context){return (await chrome.storage.session.get('sellerSource')).sellerSource?.[context]||'';}
async function broadcastPanel(){
 const data={type:'ERP_PANEL_REFRESH',showPanel:(await state()).showPanel!==false};
 const tabs=await chrome.tabs.query({});
 // This is a notification, not part of the connection handshake. A frozen
 // or discarded marketplace tab may keep its message channel open forever.
 for(const tab of tabs){
  if(tab.id==null||tab.discarded)continue;
  void chrome.tabs.sendMessage(tab.id,data,{frameId:0}).catch(()=>{});
 }
}
let updateCache=null;
async function checkVersion(base){
  if(!updateCache||updateCache.base!==base||Date.now()-updateCache.at>60000){
    const res=await fetch(base+'/api.chrome/check_update?version='+encodeURIComponent(version),{credentials:'omit',redirect:'error',signal:AbortSignal.timeout(10000)});
    const envelope=await res.json();if(!res.ok||envelope.code!==1)throw Error('无法检查插件版本，请确认 ERP 在线');
    updateCache={base,at:Date.now(),data:envelope.data};
  }
  if(updateCache.data.force)throw Error('插件版本过低，请安装 '+updateCache.data.min_version+' 或更高版本后继续');
}
let serial = Promise.resolve();
function locked(fn) { const result = serial.then(fn); serial = result.catch(() => {}); return result; }
async function diagnostic(action, code) {
  await locked(async () => {
    const events = (await chrome.storage.local.get('events')).events || [];
    events.push({ time: new Date().toISOString(), action: String(action).replace(/[^A-Z_]/g, '').slice(0, 40), code });
    await chrome.storage.local.set({ events: events.slice(-200) });
  });
}
async function connected(sender) {
  const st = await state();
  return sender.tab && originOf(sender.url) === st.apiBase && (sender.frameId || 0) === 0;
}
async function execute(path, method = 'GET', body = {}) {
  if (!ACTIONS.has(method + ' ' + path)) throw Error('不支持的插件操作');
  const st = await state(), conn = await connection();
  if (!conn) throw Error('请先在 ERP 插件中心连接当前账号，并保持该标签页打开');
  await checkVersion(st.apiBase);
  const payload = JSON.stringify(body);
  if (new TextEncoder().encode(payload).length > 2 * 1024 * 1024) throw Error('请求超过 2MB，请分批处理');
  const request = { id: crypto.randomUUID(), method, path, shop_id: String(body.shop_id || '0'), resource_id: String(body.task_id || body.id || ''), body_hash: await hash(payload) };
  const grant = await chrome.tabs.sendMessage(conn.tabId, { type: 'REQUEST_TICKET', request });
  if (!grant?.ok || !grant.ticket) throw Error(grant?.error || 'ERP 未授权，请刷新并连接 ERP 插件中心');
  const fresh = await connection();
  if (fresh?.key !== conn.key) throw Error('ERP 账号已切换，操作已取消');
  const res = await fetch(st.apiBase + '/api.chrome/execute', {
    method: 'POST', credentials: 'omit', redirect: 'error', signal: AbortSignal.timeout(30000),
    headers: { 'Content-Type': 'application/json', Client: 'plugin' }, body: JSON.stringify({ ticket: grant.ticket, payload }),
  });
  const envelope = await res.json();
  if (!res.ok || envelope.code !== 1) throw Error(envelope.msg || '后端请求失败');
  return envelope.data;
}
chrome.runtime.onMessage.addListener((msg, sender, reply) => {
  (async () => {
    const own = internal(sender), erp = await connected(sender);
    const source = sender.tab && (sender.frameId || 0) === 0 && /^https?:$/.test(new URL(sender.url).protocol) && originOf(sender.url)!==(await state()).apiBase;
    switch (msg?.type) {
      case 'PING': return { version };
      case 'TOP_PRODUCT_DETAILS': {
        if(!erp||!await connection())throw Error('请先连接当前 ERP 账号');
        const conn=await connection();const result=await readSelectionDetails(msg.sku);
        if((await connection())?.key!==conn.key)throw Error('ERP账号已切换，本次数据已丢弃');
        return result;
      }
      case 'CATEGORY_SOURCES': {
        if(!erp||!await connection())throw Error('请先连接当前 ERP 账号');
        const sources=await sellerSources();
        return {sources:sources.groups.map(g=>({company:g.company,origin:g.origin,key:g.key})),errors:[...new Set(sources.errors)]};
      }
      case 'TOP_PRODUCTS':
      case 'TOP_CATEGORIES':
      case 'CATEGORY_SHARES':
      case 'CATEGORY_MARKET': {
        if(!erp||!await connection())throw Error('请先连接当前 ERP 账号');
        const conn=await connection(),sources=await sellerSources();
        const group=sources.groups.find(g=>g.key===msg.company);
        if(!group)throw Error('卖家公司已退出或切换，请重新选择');
        const response=msg.type==='TOP_CATEGORIES'?await sellerTransport.topCategories(group.tabs[0],group.company):msg.type==='TOP_PRODUCTS'?await sellerTransport.topProducts(group.tabs[0],group.company,msg.offset,msg.category):msg.type==='CATEGORY_SHARES'?await sellerTransport.categoryShares(group.tabs[0],group.company,msg.category,msg.date_from,msg.date_to):await sellerTransport.categoryMarket(group.tabs[0],group.company,msg.category);
        if((await connection())?.key!==conn.key)throw Error('ERP 账号已切换，本次数据已丢弃');
        if(!response?.ok)throw Error(response?.error||'市场统计读取失败');
        return response.data;
      }
      case 'EYE_RECORDING': {
        // Only the extension's top-level seller content script can opt its own tab in.
        const origin=sellerOrigin(sender.url);
        if(!origin||!Number.isInteger(sender.tab?.id)||sender.frameId!==0)throw Error('分析记录来源无效');
        const key='eye:'+sender.tab.id;
        if(msg.enabled===false){await chrome.storage.session.remove(key);return {enabled:false};}
        if(!/^\d{1,30}$/.test(msg.company))throw Error('卖家公司无效');
        if(msg.enabled===true){
          await chrome.storage.session.set({[key]:{origin,company:msg.company,expires:Date.now()+900000}});
          return {enabled:true};
        }
        const saved=(await chrome.storage.session.get(key))[key];
        const enabled=saved?.origin===origin&&saved.company===msg.company&&saved.expires>Date.now();
        if(saved&&!enabled)await chrome.storage.session.remove(key);
        return {enabled};
      }
      case 'EYE_SYNC': {
        if(!erp||!await connection())throw Error('请先连接当前 ERP 账号');
        const conn=await connection(),sources=await sellerSources();
        const group=sources.groups.find(g=>g.key===msg.company);
        if(!group)throw Error('卖家公司已退出或切换，请重新选择');
        let response,lastError;
        for(const tab of group.tabs){
          try{
            const result=await sellerTransport.eye(tab,group.company);
            if(result?.ok){response=result;break;}
            if(!response||result?.recording&&!response.recording)response=result;
          }catch(error){lastError=error;}
        }
        if((await connection())?.key!==conn.key)throw Error('ERP 账号已切换，本次数据已丢弃');
        if(!response?.ok)throw Error(response?.error||lastError?.message||'商品分析读取失败');
        return response.data;
      }
      case 'READ_ANALYTICS': {
        if(!source||!/^https:\/\/(?:[^/]+\.)?ozon\.(?:ru|kz|by)\//.test(sender.url)&&!/^https:\/\/(?:[^/]+\.)?ozonru\.cn\//.test(sender.url))throw Error('仅 Ozon 商品页面可读取分析指标');
        if(!/^\d{5,20}$/.test(String(msg.sku)))throw Error('SKU 格式无效');
        const {context}=await collectionRules(),sources=await sellerSources();
        if(!sources.tabCount)throw Error('未发现 Ozon / Lotmi 卖家标签页。请在安装本插件的同一浏览器打开已登录后台，再点击「重新读取数据」');
        if(!sources.groups.length&&sources.errors.length)throw Error(sources.errors[0]);
        const group=chooseSellerGroup(sources.groups,await selectedSeller(context));
        let response,lastError;
          for(const tab of group.tabs){try{response=await sellerTransport.metrics(tab,String(msg.sku),group.company,{force:msg.force===true,account:context});if(response?.ok)break;}catch(error){lastError=error;}}
        if((await collectionRules()).context!==context)throw Error('ERP 账号已切换，请重新读取数据');
        if(!response?.ok)throw Error(response?.error||lastError?.message||'卖家数据通道未响应，请重新读取数据');
        return {...response.data,seller_source:{company:group.company,origin:group.origin,tab_count:group.tabs.length}};
      }
      case 'GET_SELLER_SOURCES': {
        if(!own)throw Error('仅插件设置页可读取卖家公司列表');
        const {context}=await collectionRules(),sources=await sellerSources();
        return {context,selected:await selectedSeller(context),sources:sources.groups.map(g=>({key:g.key,company:g.company,origin:g.origin,tab_count:g.tabs.length})),errors:[...new Set(sources.errors)]};
      }
      case 'SET_SELLER_SOURCE': {
        if(!own)throw Error('仅插件设置页可选择卖家公司');
        const {context}=await collectionRules();if(msg.context!==context)throw Error('ERP 账号已切换，请刷新设置页');
        const key=String(msg.key||'');if(key&&!((await sellerSources()).groups.some(g=>g.key===key)))throw Error('卖家公司已退出或已切换，请刷新列表');
        if((await collectionRules()).context!==context)throw Error('ERP 账号已切换，请刷新设置页');
        await chrome.storage.session.set({sellerSource:{[context]:key}});await broadcastPanel();return null;
      }
      case 'OPEN_SELLER_SOURCE': {
        if(!own&&!source)throw Error('不支持的页面');await chrome.tabs.create({url:chrome.runtime.getURL('options.html')+'#seller-source'});return null;
      }
      case 'CONNECT': {
        if (!erp || !msg.userId) throw Error('只允许已配置的 ERP 页面连接');
        const key = String(msg.userId);
        const previous = (await chrome.storage.local.get('accountKey')).accountKey;
        if (previous && previous !== key) { await chrome.storage.local.remove(['patrolJob', 'sellerJob', 'patrolDetails', 'searchResults', 'reminders', 'events', 'complaintDaily']); await chrome.alarms.clearAll(); }
        await chrome.storage.local.set({ accountKey: key });
        await chrome.storage.session.set({ connection: { tabId: sender.tab.id, key } });
        await broadcastPanel();
        return { version };
      }
      case 'DISCONNECT': {
        const conn = await connection();
        if (!own && !(erp && sender.tab.id === conn?.tabId)) throw Error('无权断开其他页面');
        await chrome.storage.session.remove('connection'); if(own && conn) await chrome.tabs.sendMessage(conn.tabId,{type:'CONNECTION_CLEARED'}).catch(()=>{}); await broadcastPanel(); return null;
      }
      case 'STATE': {
        if (!own && !erp) throw Error('无权访问连接信息');
        const st = await state(), conn = await connection();
        let live = false;
        if (conn) { try { const tab = await chrome.tabs.get(conn.tabId); live = originOf(tab.url) === st.apiBase; } catch {} }
        return { ...st, version, connected: live, accountKey: live ? conn.key : '' };
      }
      case 'SETTINGS': {
        if (!own) throw Error('仅设置页可修改连接地址');
        const base = erpOrigin(msg.apiBase);
        if (!(await chrome.permissions.contains({ origins: [base + '/*'] }))) throw Error('请先授权此 ERP 域名');
        const st = await state();
        if (base !== st.apiBase) {
          await chrome.storage.session.remove('connection');
          await chrome.storage.local.remove(['accountKey', 'patrolDetails', 'patrolJob', 'sellerJob', 'searchResults', 'events', 'reminders', 'complaintDaily']);
          await chrome.alarms.clearAll();
        }
        await chrome.storage.local.set({ apiBase: base, showPanel: msg.showPanel !== false });
        await chrome.scripting.unregisterContentScripts({ ids: ['custom-erp'] }).catch(() => {});
        const defaults = [DEFAULT_ERP, ...legacyLocalOrigins];
        if (!defaults.includes(base)) await chrome.scripting.registerContentScripts([{ id: 'custom-erp', matches: [base + '/*'], js: ['content/bridge.js'], runAt: 'document_start', persistAcrossSessions: true }]);
        await broadcastPanel();
        return null;
      }
      case 'API': {
        if (!own) throw Error('API 仅供插件内部工作台使用');
        if(msg.path==='/api.chrome/collect'&&msg.method==='POST')return collectItem(msg.body);
        return execute(msg.path, msg.method, msg.body);
      }
      case 'RULES': {
        if (!own && !source) throw Error('不支持的页面');
        return execute('/api.selection.plugin/rule_list');
      }
      case 'GET_COLLECTION_RULES': {
        if(!own)throw Error('仅插件设置页可读取采集规则');
        const {rules,context,account}=await collectionRules();return {rules,context,account};
      }
      case 'SAVE_COLLECTION_RULES': {
        if(!own)throw Error('仅插件设置页可修改采集规则');
        const current=await collectionRules();if(msg.context!==current.context)throw Error('ERP 账号已切换，请刷新规则页面');
        const rules=normalizeRules(msg.rules);await chrome.storage.local.set({[current.key]:rules});await broadcastPanel();return {rules};
      }
      case 'MATCH_COLLECTION_BATCH': {
        if(!own&&!source)throw Error('无权检查采集规则');
        if(!Array.isArray(msg.items)||msg.items.length>100)throw Error('每批最多 100 个商品');
        const {rules}=await collectionRules();return msg.items.map(item=>{const r=evaluateRules(rules,item);return {allowed:r.allowed,reason:r.reason,tag:r.rule?.tag||'',color:r.rule?.color||'',autoFavorite:r.rule?.autoFavorite===true,ruleId:r.rule?.id||''};});
      }
      case 'MATCH_COLLECTION': {
        if(!own&&!source)throw Error('无权检查采集规则');
        const {rules}=await collectionRules();const r=evaluateRules(rules,msg.payload);return {allowed:r.allowed,reason:r.reason,tag:r.rule?.tag||'',color:r.rule?.color||'',autoFavorite:r.rule?.autoFavorite===true,ruleId:r.rule?.id||''};
      }
      case 'AUTO_FAVORITE': {
        if(!source)throw Error('仅商品页面可自动收藏');
        const {rules,context}=await collectionRules(),{payload,result}=applyRules(rules,msg.payload);
        if(!result.rule?.autoFavorite)return {favorited:false};
        if((await collectionRules()).context!==context)throw Error('ERP 账号已切换');
        return execute('/api.chrome/favorite','POST',payload);
      }
      case 'COLLECT': {
        if (!own && !source) throw Error('不支持的采集页面');
        return collectItem(msg.payload);
      }
      case 'COLLECT_MANUAL': {
        if(!source)throw Error('手动采集仅允许从商品页面发起');
        return collectMarketplaceManually(msg.payload);
      }
      case 'REFINE_CONFIG': {
        if(!source&&!own)throw Error('仅商品页可打开精铺');
        const [cap,profile]=await Promise.all([execute('/api.ai/image_capabilities'),execute('/api.chrome/check_data','POST',{})]);
        return {...cap,shops:profile.shops||[]};
      }
      case 'REFINE_CATEGORIES': {
        if(!source&&!own)throw Error('仅商品页可读取类目');
        return execute('/api.ozon/category_tree','GET',{shop_id:msg.shopId});
      }
      case 'REFINE_RUN': {
        if(!source&&!own||msg.confirmed!==true)throw Error('请核对图片与费用后提交');
        return execute('/api.ai/image_batch','POST',{type:msg.operation,items:msg.items,expected_fee:msg.expectedFee,confirmed:true});
      }
      case 'REFINE_PREPARE': {
        if(!source&&!own||msg.confirmed!==true)throw Error('请确认商品资料生成费用');
        return execute('/api.chrome/refine_prepare','POST',{mode:msg.mode,source:msg.source,editor:msg.editor,collect_id:msg.collectId,shop_id:msg.shopId,expected_fee:msg.expectedFee,confirmed:true});
      }
      case 'REFINE_STATUS': {
        if(!source&&!own)throw Error('不支持的页面');
        return execute('/api.ai/image_results','GET',{task_id:msg.taskId});
      }
      case 'REFINE_SAVE': {
        if(!source&&!own)throw Error('不支持的页面');
        const conn=await connection();if(!conn)throw Error('请先连接 ERP');
        const payload=msg.payload;
        if(!payload||!['1688','pdd','ozon'].includes(payload.platform))throw Error('不支持的商品来源');
        const draftKey='refine:'+await hash(conn.key+'\n'+String(sender.tab?.id||'internal')+'\n'+payload.platform+'\n'+payload.item_id);
        const prior=(await chrome.storage.session.get(draftKey))[draftKey];
        const saved=msg.collectId||prior?.id;
        const collected=saved?{id:saved}:['1688','pdd'].includes(payload.platform)?await collectMarketplaceManually(payload):await collectItem(payload);
        await chrome.storage.session.set({[draftKey]:{id:collected.id}});
        if((await connection())?.key!==conn.key)throw Error('ERP账号已切换');
        const data=await execute('/api.chrome/refine_draft','POST',{collect_id:collected.id,shop_id:msg.shopId,editor:msg.editor});
        if(msg.openEditor===true)await chrome.tabs.update(conn.tabId,{url:(await state()).apiBase+'/product/listing?collect_id='+encodeURIComponent(data.collect_id),active:true});
        return data;
      }
      case 'DETAIL_CONFIG': {
        if(!own&&!source)throw Error('不支持的页面');
        return execute('/api.config/get_ozon_logistics');
      }
      case 'CALCULATE': {
        if(!own&&!source)throw Error('不支持的页面');
        return execute(msg.mode==='forward'?'/api.tool/calc_profit':'/api.tool/calc_cp_profit','POST',msg.params);
      }
      case 'EDIT_LISTING': {
        if(!own&&!source)throw Error('不支持的页面');
        const data=await collectItem(msg.payload);
        const url=(await state()).apiBase+'/product/listing?collect_id='+encodeURIComponent(data.id),conn=await connection();
        // Reuse the connected ERP tab so its tab-scoped login session survives.
        if(conn)await chrome.tabs.update(conn.tabId,{url,active:true});else await chrome.tabs.create({url});return data;
      }
      case 'OPEN_PUBLISH': {
        if(!own&&!source)throw Error('不支持的页面');
        const item=msg.payload;
        if(item?.platform!=='ozon'||!/^\d{1,20}$/.test(item.item_id))throw Error('一键上架仅支持 Ozon 商品，其他来源请使用编辑上架');
        const {rules,context}=await collectionRules();applyRules(rules,item);
        const id=crypto.randomUUID();await chrome.storage.session.set({['publish:'+id]:{item,context,at:Date.now()}});
        await chrome.tabs.create({url:chrome.runtime.getURL('publish.html')+'?id='+id});return null;
      }
      case 'PUBLISH_PREVIEW': {
        if(!own)throw Error('仅刊登确认页可读取商品');
        const entry=(await chrome.storage.session.get('publish:'+msg.id))['publish:'+msg.id];
        const current=await collectionRules();if(!entry||entry.context!==current.context||Date.now()-entry.at>1800000)throw Error('商品预览已失效，请从商品页重新打开');
        const data=await execute('/api.chrome/check_data','POST',{});return {item:entry.item,shops:data.shops||[]};
      }
      case 'PUBLISH_CONFIRM': {
        if(!own||msg.confirmed!==true)throw Error('请在刊登确认页核对后提交');
        return locked(async()=>{
        const key='publish:'+msg.id,entry=(await chrome.storage.session.get(key))[key];
        const current=await collectionRules();if(!entry||entry.context!==current.context||Date.now()-entry.at>1800000)throw Error('商品预览已失效');
        applyRules(current.rules,entry.item);
        if(!/^[1-9]\d*$/.test(String(msg.shopId))||!/^\d+(\.\d{1,4})?$/.test(String(msg.price))||Number(msg.price)<=0)throw Error('请选择店铺并填写有效售价');
        // Consume before submission so a repeated click cannot create a second task.
        await chrome.storage.session.remove(key);
        return execute('/api.chrome/publish_sku','POST',{shop_id:msg.shopId,sku:entry.item.item_id,price:msg.price,offer_id:msg.offerId||''});
        });
      }
      case 'FAVORITE': {
        if (!own && !source) throw Error('不支持的页面');
        return execute('/api.product.favorite/toggle', 'POST', msg.payload);
      }
      case 'REPORT_COOKIES': {
        if (!own) throw Error('Cookie 只能由插件授权按钮发起');
        if (!(await chrome.permissions.contains({ permissions: ['cookies'] }))) throw Error('尚未授权读取 Cookie');
        const tab = await chrome.tabs.get(msg.tabId);
        if (originOf(tab.url) !== 'https://seller.ozon.ru') throw Error('请选择已登录的 seller.ozon.ru 标签页');
        const stores=await chrome.cookies.getAllCookieStores();
        const cookieStore=stores.find(store=>store.tabIds.includes(msg.tabId));
        if(!cookieStore)throw Error('未找到该卖家标签页的 Cookie 存储区');
        const cookies = await chrome.cookies.getAll({ url: 'https://seller.ozon.ru/', storeId: cookieStore.id });
        const cookie = cookies.map(c => c.name + '=' + c.value).join('; ');
        if (!cookie) throw Error('该标签页没有可用 Cookie，请先登录卖家后台');
        return execute('/api.shop/set_cookies', 'POST', { shop_id: msg.shopId, cookie });
      }
      case 'HIDE_PANEL':
        if (!own && !source) throw Error('无权修改设置');
        await chrome.storage.local.set({ showPanel: false }); await broadcastPanel(); return null;
      case 'SET_PANEL':
        if(!own)throw Error('仅插件设置页可修改显示开关');
        await chrome.storage.local.set({showPanel:msg.showPanel===true});await broadcastPanel();return null;
      case 'PANEL_STATE': return { showPanel: (await state()).showPanel !== false };
      case 'OPEN_RULES':
        if(!own&&!source)throw Error('不支持的页面');
        await chrome.tabs.create({url:chrome.runtime.getURL('rules.html')});return null;
      case 'OPEN_ERP':
        if(!own&&!source)throw Error('不支持的页面');
        await chrome.tabs.create({url:(await state()).apiBase+'/settings/plugin'});return null;
      case 'REMIND': {
        if (!own) throw Error('仅工作台可安排投诉提醒');
        const url = ozonURL(msg.sku), at = Number(msg.at);
        if (!Number.isFinite(at) || at < Date.now() || at > Date.now() + 2 * 86400000) throw Error('提醒时间无效');
        const id = 'complaint-' + msg.sku;
        const saved = (await chrome.storage.local.get('reminders')).reminders || {};
        saved[id] = { sku: String(msg.sku), url, at };
        await chrome.storage.local.set({ reminders: saved });
        await chrome.alarms.create(id, { when: at }); return { at };
      }
      case 'WORKSPACE':
        if (!own && !erp && !source) throw Error('无权打开工作台');
        await chrome.tabs.create({ url: chrome.runtime.getURL('workspace.html') + (source ? '?tab='+sender.tab.id : '') }); return null;
      default: throw Error('未知插件消息');
    }
  })().then(data => { reply({ ok: true, data }); diagnostic(msg.type, 'OK'); }, e => { reply({ ok: false, error: e.message || '插件操作失败' }); diagnostic(msg?.type || 'UNKNOWN', 'FAILED'); });
  return true;
});
chrome.tabs.onRemoved?.addListener(tabId=>chrome.storage.session.remove('eye:'+tabId));
chrome.alarms.onAlarm.addListener(async alarm => {
  if (!alarm.name.startsWith('complaint-')) return;
  const reminders = (await chrome.storage.local.get('reminders')).reminders || {};
  const reminder = reminders[alarm.name];
  if (reminder) {
    await chrome.tabs.create({ url: chrome.runtime.getURL('workspace.html') + '#complaint=' + encodeURIComponent(reminder.sku) });
    delete reminders[alarm.name]; await chrome.storage.local.set({ reminders });
  }
});
chrome.runtime.onInstalled.addListener(async details => {
  await chrome.storage.local.remove(['token', 'refreshToken', 'user', 'deviceId']);
  await chrome.storage.local.setAccessLevel({ accessLevel: 'TRUSTED_CONTEXTS' });
  await state();
  await chrome.action.setBadgeBackgroundColor({ color: '#1677ff' });
  // Existing marketplace tabs do not receive newly-added content scripts when
  // the extension updates. Reinject the supported panel into already-open PDD
  // pages so the user does not have to discover and reload each tab manually.
  if(details?.reason==='update'){
    const tabs=await chrome.tabs.query({url:['https://mobile.yangkeduo.com/*','https://*.yangkeduo.com/*','https://*.pinduoduo.com/*']});
    await Promise.all(tabs.filter(tab=>tab.id&&/^https:\/\/(?:[^/]+\.)?(?:yangkeduo\.com|pinduoduo\.com)\//i.test(tab.url||'' )).map(tab=>chrome.scripting.executeScript({target:{tabId:tab.id},files:['content/parser.js','content/ozon-data.js','content/enrichment.js','content/detail.js','content/refine.js','content/collector.js','content/automation.js']}).catch(()=>{})));
  }
});
