import {sellerOrigin} from './seller-routing.js';
// Only packaged, isolated-world scripts are initialized; no page reload or remote code.
export function createSellerTransport(browser, version, options={}) {
  const pending = new Map();
  const metricPending=new Map(),metricCache=new Map(),cooldowns=new Map();
  async function send(tabId, message, timeout = 30000) {
    let timer;
    try {
      return await Promise.race([
        browser.tabs.sendMessage(tabId, message, {frameId: 0}),
        new Promise((_, reject) => { timer = setTimeout(() => reject(Error('卖家后台通信超时，请确认该标签页可以正常操作')), timeout); }),
      ]);
    } finally { clearTimeout(timer); }
  }
  async function initialize(tab) {
    const origin = sellerOrigin(tab.url);
    if (!origin) throw Error('卖家数据来源地址无效');
    let response;
    try { response = await send(tab.id, {type: 'SELLER_CONTEXT'},options.contextTimeout??2000); } catch {}
    if (response?.bridge_version === version) return response;
    const current = await browser.tabs.get(tab.id);
    if (sellerOrigin(current.url) !== origin) throw Error('卖家后台页面已切换，请重新选择数据来源');
    try {
      await browser.scripting.executeScript({target: {tabId: tab.id, frameIds: [0]}, world: 'ISOLATED', files: ['content/parser.js', 'content/ozon-data.js', 'content/seller-data.js']});
    } catch {
      throw Error('无法初始化卖家数据通道，请在扩展管理页允许访问 Ozon / Lotmi 卖家网站，并确认后台页面已加载完成');
    }
    const fresh = await browser.tabs.get(tab.id);
    if (sellerOrigin(fresh.url) !== origin) throw Error('卖家后台页面已切换，请重新选择数据来源');
    response = await send(tab.id, {type: 'SELLER_CONTEXT'},options.contextTimeout??2000);
    if (response?.bridge_version !== version) throw Error('卖家数据通道未响应，请重新加载插件后重试');
    return response;
  }
  function context(tab) {
    if (!pending.has(tab.id)) {
      let timer;
      const task = Promise.race([initialize(tab),new Promise((_,reject)=>{timer=setTimeout(()=>reject(Error('卖家后台初始化超时，请激活并刷新该标签页')),options.initializeTimeout??6000);})]).finally(() => {clearTimeout(timer); if (pending.get(tab.id) === task) pending.delete(tab.id); });
      pending.set(tab.id, task);
    }
    return pending.get(tab.id);
  }
  return {context, async topCategories(tab,company) {
    const probe=await context(tab);if(!probe?.ok||probe.data.company!==company)throw Error('卖家公司已切换，请重新选择数据来源');
    return send(tab.id,{type:'READ_TOP_CATEGORIES',company});
  }, async topProducts(tab,company,offset,category) {
    const probe=await context(tab);if(!probe?.ok||probe.data.company!==company)throw Error('卖家公司已切换，请重新选择数据来源');
    return send(tab.id,{type:'READ_TOP_PRODUCTS',company,offset,category},45000);
  }, async categoryMarket(tab,company,category) {
    const probe=await context(tab);
    if(!probe?.ok||probe.data.company!==company)throw Error('卖家公司已切换，请重新选择数据来源');
    return send(tab.id,{type:'READ_CATEGORY_MARKET',company,category});
  }, async categoryShares(tab,company,category,dateFrom,dateTo) {
 const probe=await context(tab);if(!probe?.ok||probe.data.company!==company)throw Error('卖家公司已切换，请重新选择数据来源');
 return send(tab.id,{type:'READ_CATEGORY_SHARES',company,category,date_from:dateFrom,date_to:dateTo});
 }, async metrics(tab, sku, company, options={}) {
    const probe = await context(tab);
    if (!probe?.ok) throw Error(probe?.error || '卖家页未就绪');
    if (probe.data.company !== company) throw Error('卖家公司已切换，请重新选择卖家数据来源');
    const key=[options.account||'',tab.id,sellerOrigin(tab.url),company,sku].join('|'),companyKey=[options.account||'',tab.id,company].join('|');
    if(metricPending.has(key))return metricPending.get(key);
    const cached=metricCache.get(key);
    if(!options.force&&cached&&Date.now()-cached.at<60000)return structuredClone(cached.response);
    const blocked=cooldowns.get(companyKey);if(!options.force&&blocked&&Date.now()<blocked.until)throw Error(blocked.error+'；暂停自动重复读取，可点击重新读取重试');
    const task=(async()=>{
      const response = await send(tab.id, {type: 'READ_SELLER_METRICS', sku, company},30000);
      if (response?.bridge_version !== version) throw Error('卖家数据通道已断开，请重新读取数据');
      const fresh=await context(tab);
      if(!fresh?.ok||fresh.data.company!==company)throw Error('卖家公司已切换，已丢弃缓存数据');
      if(response.ok&&!response.data?.error){metricCache.set(key,{at:Date.now(),response:structuredClone(response)});while(metricCache.size>150)metricCache.delete(metricCache.keys().next().value);cooldowns.delete(companyKey);}
      else if(/403|429|权限|登录/.test(response.error||''))cooldowns.set(companyKey,{until:Date.now()+15000,error:response.error});
      return response;
    })().finally(()=>metricPending.delete(key));
    metricPending.set(key,task);return task;
  }, async eye(tab, company) {
    await browser.scripting.executeScript({target:{tabId:tab.id,frameIds:[0]},world:'MAIN',files:['content/eye-report.js','content/eye-capture.js']});
    const probe = await context(tab);
    if (!probe?.ok) throw Error(probe?.error || '卖家页未就绪');
    if (probe.data.company !== company) throw Error('卖家公司已切换，请重新选择卖家数据来源');
    const response = await send(tab.id, {type: 'READ_EYE', company}, 60000);
    if (response?.bridge_version !== version) throw Error('卖家数据通道已断开，请重新读取数据');
    return response;
  }};
}
