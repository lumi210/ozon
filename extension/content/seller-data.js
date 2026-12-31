(() => {
  if(!['seller.ozon.ru','seller.ozonru.cn','seller.lotmi.cn'].includes(location.hostname))return;
  const version=chrome.runtime.getManifest().version;
  // Match the application's observed API hosts (Ozon Dec 1; Lotmi Dec 8).
  // Each portal uses its own browser session; credentials never cross platforms.
  const analyticsOrigin=({'seller.ozon.ru':'https://api.seller.ozon.ru','seller.lotmi.cn':'https://api.seller.lotmi.cn'})[location.hostname]||location.origin;
  const previous=globalThis.__erpSellerData;
  if(previous?.version===version)return;
  if(previous?.listener){try{chrome.runtime.onMessage.removeListener(previous.listener);}catch{}}
  const companyCookie=()=>document.cookie.split(';').map(s=>s.trim()).find(s=>s.startsWith('sc_company_id='))?.slice('sc_company_id='.length);
  let topTreeCache;
  async function readTopCategories(company){
    if(topTreeCache?.company===company&&Date.now()-topTreeCache.at<900000)return topTreeCache.rows;
    const response=await fetch(location.origin+'/api/v1/seller-tree/get-by-company-id',{method:'POST',credentials:'include',redirect:'error',signal:AbortSignal.timeout(12000),headers:{'Content-Type':'application/json','x-o3-company-id':company,'x-o3-language':'zh-Hans'},body:JSON.stringify({company_id:company})});
    if(!response.ok)throw Error('类目目录读取失败（'+response.status+'）');
    const text=await response.text();if(text.length>8e6)throw Error('类目目录响应过大');
    const rows=globalThis.OzonERPData.topCategories(JSON.parse(text));if(!rows.length)throw Error('平台未返回可识别的类目目录');
    if(companyCookie()!==company)throw Error('卖家公司已切换，已丢弃类目目录');
    topTreeCache={company,at:Date.now(),rows};return rows;
  }
  // Store only the opt-in flag in the worker. Product data stays in this document.
  const freshEye=()=>({context:'',company:'',at:0,url:'',pages:new Map(),date_from:'',date_to:'',period:'custom',error:''});
  let eyeStore=freshEye(),eyeEnabled=false,eyeListener,eyeCompany='',eyeChanged=false,eyeStatus,eyeTimer;
  const recordState=enabled=>chrome.runtime.sendMessage?.({type:'EYE_RECORDING',company:companyCookie(),enabled});
  const funnel=globalThis.OzonERPData?.eyeFunnel||{};
  const orderedPages=()=>[...eyeStore.pages.entries()].sort((a,b)=>(a[0]??0)-(b[0]??0));
  function capturedRows(){
    const rows=new Map();
    for(const [,page] of orderedPages())for(const row of page.rows||[])rows.set(row.sku,row);
    return [...rows.values()].slice(0,2000);
  }
  let eyePreview,eyeDetails,eyeSearch,eyeTable,eyeResult,eyeDiagnostic,reportDiagnostic={stage:'waiting'};
  function renderPreview(){
    if(eyeDetails.hidden)return;
    if(!eyeEnabled||eyeCompany!==companyCookie()||Date.now()-eyeStore.at>=900000){
      eyeDetails.hidden=true;eyeTable.textContent='';return;
    }
    const query=eyeSearch.value.trim().toLowerCase();
    const list=capturedRows().filter(r=>[r.sku,r.offer_id,r.title].some(v=>v?.toLowerCase().includes(query)));
    eyeResult.textContent='匹配 '+list.length+' 件'+(list.length>50?'，显示前 50 件，请搜索缩小范围':'')+' · — 表示未提供';
    eyeTable.replaceChildren();
    const row=(values,head=false)=>{
      const tr=document.createElement('tr');
      for(const [i,value] of values.entries()){
        const cell=document.createElement(head?'th':'td');
        cell.textContent=value;
        cell.style.cssText='font:13px/1.5 system-ui,sans-serif;min-width:'+(i?'88':'160')+'px;padding:8px;border-bottom:1px solid #e5ebf2;text-align:'+(i?'right':'left')+';overflow-wrap:anywhere;white-space:pre-line;color:'+(value==='—'?'#8291a7':'#193551')+';'+(head?'position:sticky;top:0;background:#eff5fd;font-weight:600;':'');
        tr.appendChild(cell);
      }
      eyeTable.appendChild(tr);
    };
    row(['商品 / SKU',...Object.values(funnel)],true);
    for(const r of list.slice(0,50))row([r.title+'\n'+r.sku,...Object.keys(funnel).map(key=>r[key]==null?'—':String(r[key])+(key==='card_cart_rate'?'%':''))]);
  }
  function mountPreview(){
    eyePreview=document.createElement('button');eyePreview.id='ozon-erp-eye-preview';eyePreview.type='button';
    eyePreview.textContent='查看商品明细';eyePreview.hidden=true;
    eyePreview.style.cssText='position:fixed;right:206px;bottom:20px;z-index:2147483000;background:#175fae;border:1px solid #175fae;color:white;border-radius:9px;padding:9px 12px;font:500 14px/20px system-ui,sans-serif;cursor:pointer';
    eyeDetails=document.createElement('section');eyeDetails.id='ozon-erp-eye-details';eyeDetails.hidden=true;
    eyeDetails.style.cssText='position:fixed;right:20px;bottom:68px;z-index:2147483001;width:min(850px,calc(100vw - 40px));box-sizing:border-box;padding:16px;background:white;color:#193551;border:1px solid #dae4ef;border-radius:14px;box-shadow:0 12px 46px #142f5029;font:14px/1.6 system-ui,sans-serif';
    const close=document.createElement('button');close.type='button';close.textContent='关闭';
    close.style.cssText='float:right;cursor:pointer;color:#175fae;background:white;border:0;padding:5px 9px';
    close.addEventListener('click',()=>{eyeDetails.hidden=true;eyePreview.focus();});
    const title=document.createElement('strong');title.textContent='商品透视 · 销售漏斗';
    eyeSearch=document.createElement('input');eyeSearch.type='search';eyeSearch.placeholder='搜索商品名称、货号或 SKU';eyeSearch.setAttribute('aria-label',eyeSearch.placeholder);
    eyeSearch.style.cssText='margin:10px 0;display:block;box-sizing:border-box;width:100%;padding:8px;border:1px solid #dae4ef;border-radius:7px;color:#193551;background:white';
    eyeSearch.addEventListener('input',renderPreview);
    eyeResult=document.createElement('div');
    const scroll=document.createElement('div');scroll.style.cssText='max-height:45vh;overflow:auto;margin-top:8px';
    eyeTable=document.createElement('table');eyeTable.style.cssText='width:100%;border-collapse:collapse';scroll.appendChild(eyeTable);
    for(const element of [close,title,eyeSearch,eyeResult,scroll])eyeDetails.appendChild(element);
    eyePreview.addEventListener('click',()=>{
      if(eyeCompany!==companyCookie()||Date.now()-eyeStore.at>=900000){showEye();return;}
      eyeDetails.hidden=!eyeDetails.hidden;
      if(!eyeDetails.hidden){eyeSearch.value='';renderPreview();eyeSearch.focus();}
    });
    eyeDiagnostic=document.createElement('button');eyeDiagnostic.id='ozon-erp-eye-diagnostic';eyeDiagnostic.type='button';
    eyeDiagnostic.textContent='复制诊断';eyeDiagnostic.hidden=true;eyeDiagnostic.style.cssText=eyePreview.style.cssText;
    eyeDiagnostic.addEventListener('click',async()=>{
      const data={version,recording:eyeEnabled,source:location.origin,page:location.pathname,has_company:!!companyCookie(),captured:capturedRows().length,report:reportDiagnostic};
      try{await navigator.clipboard.writeText(JSON.stringify(data));eyeDiagnostic.textContent='诊断已复制';}catch{eyeDiagnostic.textContent='复制失败，请重试';}
    });
    document.body.appendChild(eyePreview);document.body.appendChild(eyeDetails);document.body.appendChild(eyeDiagnostic);
  }
  function showEye(){
    const button=document.getElementById('ozon-erp-eye-toggle');
    if(!button)return;
    button.textContent=eyeEnabled?'大白鹅 · 停止记录':'大白鹅 · 开启分析记录';
    button.setAttribute('aria-pressed',String(eyeEnabled));
    if(!eyeStatus)return;
    const available=eyeEnabled&&eyeCompany===companyCookie()&&!eyeStore.error&&Date.now()-eyeStore.at<900000&&[...eyeStore.pages.values()].some(p=>p.rows?.length)&&![...eyeStore.pages.values()].some(p=>p.pending);
    eyePreview.hidden=!available;
    eyeDiagnostic.hidden=!eyeEnabled||available;
    if(!available){eyeDetails.hidden=true;eyeTable.textContent='';eyeSearch.value='';}
    else renderPreview();
    eyeStatus.hidden=!eyeEnabled;
    if(!eyeEnabled){eyeStatus.textContent='';return;}
    let title='',hint='',color='#1765bc';
    const pages=[...eyeStore.pages.values()];
    if(!eyeCompany){title=eyeStore.error||'请先登录并选择卖家公司';hint=eyeStore.error?'':'选好后重新开启分析记录。';}
    else if(eyeCompany!==companyCookie()){title='卖家公司已切换';hint='请重新开启记录，再加载商品表。';}
    else if(eyeStore.error){title=eyeStore.error;color='#ad5010';}
    else if(!pages.length){title='等待商品表格加载';hint='先切换一次排序或翻页；也可保持开关开启后刷新。插件会读取平台当前周期，自定义日期按卖家账号权限开放。';}
    else if(pages.some(p=>p.pending)){title='正在读取商品分析…';}
    else if(Date.now()-eyeStore.at>=900000){title='记录已过期';hint='请重新加载商品表格。';}
    else {
      const rows=capturedRows();
      if(!rows.length){title='本次未识别到有效商品';hint='请检查筛选范围、SKU 和分析权限。';}
      else{
        const keys=Object.keys(funnel),covered=keys.filter(key=>rows.some(row=>row[key]!=null));
        title='已记录 '+rows.length+' 件商品 · 漏斗 '+covered.length+'/'+keys.length+' 项';
        color=covered.length?'#08765a':'#ad5010';
        hint=eyeStore.period==='platform'?'平台当前周期（未提供起止日期）\n':eyeStore.date_from+' 至 '+eyeStore.date_to+'\n';
        if(covered.length)hint+='已读取：'+covered.map(k=>funnel[k]).join('、')+'。\n';
        if(covered.length<keys.length)hint+='部分指标未返回，请检查分析权限或表格设置。\n';
        hint+='前往 ERP「商品透视」同步查看。';
      }
    }
    eyeStatus.textContent=title+(hint?'\n'+hint:'');
    eyeStatus.style.color=color;
  }
  function toggleEye(value,restore=false){
    eyeEnabled=value;eyeStore=freshEye();reportDiagnostic={stage:'waiting'};eyeCompany=value?companyCookie():'';
    if(!restore){eyeChanged=true;recordState(value)?.catch(()=>{});}
    window.postMessage({source:'erp-eye-control',enabled:value},location.origin);
    if(eyeTimer)clearInterval(eyeTimer);
    if(value&&typeof setInterval==='function')eyeTimer=setInterval(()=>{
      if(eyeCompany!==companyCookie()){
        eyeStore=freshEye();eyeCompany='';eyeStore.error='卖家公司已切换，请重新开启记录。';
        window.postMessage({source:'erp-eye-control',enabled:false},location.origin);
        recordState(false)?.catch(()=>{});showEye();clearInterval(eyeTimer);
      }
      else if(eyeStore.at&&Date.now()-eyeStore.at>=900000)showEye();
    },3000);
    showEye();
  }
  function acceptEye(event){
    const {phase,meta,payload,status}=event.data;
    if(!meta||meta.company!==eyeCompany||meta.company!==companyCookie()||!(meta.url==='/app/analytics/graphs'||/^\/api\/site\/seller-analytics\/(?:products|my|graphs)\/data(?:\/v\d+)?$/.test(meta.url))||typeof meta.context!=='string'||!Number.isInteger(meta.seq))return;
    const offset=Number.isInteger(meta.offset)&&meta.offset>=0?meta.offset:null;
    if(phase==='start'){
      if(meta.started<(eyeStore.started||0)||meta.seq<=(eyeStore.seq||0))return;
      if(eyeStore.context!==meta.context||offset===0||offset===null){
        eyeStore={...freshEye(),context:meta.context,company:meta.company,url:meta.url,scope:meta.scope||''};
      }
      eyeStore.started=meta.started;eyeStore.seq=meta.seq;eyeStore.error='';
      eyeStore.pages.set(offset,{seq:meta.seq,pending:true});return;
    }
    if(meta.context!==eyeStore.context||eyeStore.pages.get(offset)?.seq!==meta.seq)return;
    const fail=message=>{eyeStore.pages.delete(offset);eyeStore.error=message;};
    if(phase==='error'){
      if(status==='size')return fail('分析表格过大，请减少每页商品数');
      if(status==='format')return fail('未识别分析响应，请确认卖家登录状态或重新加载表格');
      if(status==='network')return fail('商品分析请求中断，请重新加载表格');
      return fail('卖家分析请求未成功（'+status+'），请检查登录和分析权限');
    }
    if(phase!=='result')return;
    let parsed;
    try{parsed=globalThis.OzonERPData.eyeRows(payload);}catch{return fail('无法解析商品表格，请重新加载');}
    if(!parsed.recognized)return fail('平台商品分析结构未识别，保留已有快照');
    if(parsed.rows.length&&!parsed.rows.some(row=>row.abc||Object.values(row).some(value=>typeof value==='number'))){
      return fail('只收到商品信息，未识别到销售或漏斗指标，保留已有快照');
    }
    const from=parsed.date_from||meta.date_from,to=parsed.date_to||meta.date_to;
    if((from&&!to)||(!from&&to)||from>to)return fail('统计起止日期不完整，请重新加载表格');
    if(eyeStore.date_from&&(eyeStore.date_from!==from||eyeStore.date_to!==to)){
      eyeStore=freshEye();return fail('平台响应日期不一致，请刷新表格后重新记录');
    }
    eyeStore.date_from=from;eyeStore.date_to=to;eyeStore.period=!from?'platform':from===to?'daily':'custom';eyeStore.at=Date.now();
    const scope=payload.result||payload.data||payload;
    const more=typeof scope.hasMore==='boolean'?scope.hasMore:typeof scope.has_more==='boolean'?scope.has_more:null;
    eyeStore.pages.set(offset,{seq:meta.seq,rows:parsed.rows,limit:meta.limit,more,skipped:parsed.skipped.length});
  }
  function installEyeCapture(){
    if(typeof window==='undefined')return;
    if(previous?.eyeListener)window.removeEventListener('message',previous.eyeListener);
    eyeListener=event=>{
      if(event.source!==window||event.origin!==location.origin||event.data?.source!=='erp-eye'||!eyeEnabled)return;
      if(event.data.phase==='report-state'){
        const d=event.data.diagnostic;
        if(d&&typeof d==='object')reportDiagnostic={stage:String(d.stage||'unknown').slice(0,40),keys:Array.isArray(d.keys)?d.keys.filter(v=>typeof v==='string').slice(0,30):[],tableKeys:Array.isArray(d.tableKeys)?d.tableKeys.filter(v=>typeof v==='string').slice(0,30):[]};
        return;
      }
      acceptEye(event);showEye();
    };
    window.addEventListener('message',eyeListener);
    const company=companyCookie();
    if(company)recordState()?.then(reply=>{
      if(!eyeChanged&&reply?.ok&&reply.data?.enabled&&companyCookie()===company)toggleEye(true,true);
    }).catch(()=>{});
    const mount=()=>{
      if(!document.body)return;
      for(const id of ['ozon-erp-eye-toggle','ozon-erp-eye-status','ozon-erp-eye-preview','ozon-erp-eye-details','ozon-erp-eye-diagnostic'])document.getElementById(id)?.remove();
      mountPreview();
      eyeStatus=document.createElement('div');eyeStatus.id='ozon-erp-eye-status';
      eyeStatus.setAttribute('role','status');
      eyeStatus.style.cssText='position:fixed;right:20px;bottom:68px;z-index:2147483000;box-sizing:border-box;width:min(286px,calc(100vw - 40px));padding:12px 14px;border:1px solid #d9e4f1;border-radius:12px;box-shadow:0 6px 24px #10295115;background:white;white-space:pre-line;font:13px/1.6 system-ui,sans-serif;pointer-events:none;text-align:left';
      const b=document.createElement('button');b.id='ozon-erp-eye-toggle';b.type='button';
      b.title='只记录已获准返回的数据。关闭后清除本页记录。';
      b.style.cssText='position:fixed;right:20px;bottom:20px;z-index:2147483000;border:1px solid #1677ff;border-radius:9px;padding:9px 13px;background:white;color:#175fae;cursor:pointer;font:500 14px/20px system-ui,sans-serif';
      b.addEventListener('click',()=>toggleEye(!eyeEnabled));
      document.body.appendChild(eyeStatus);document.body.appendChild(b);showEye();
    };
    if(document.readyState==='loading')document.addEventListener('DOMContentLoaded',mount,{once:true});else mount();
  }
  async function readEye(company){
    if(!eyeEnabled)throw Error('请在 Ozon / Lotmi 卖家后台右下角开启分析记录，再加载商品表格');
    if(companyCookie()!==company||eyeCompany!==company)throw Error('卖家公司已变化，请在当前公司重新开启记录');
    if(eyeStore.error)throw Error(eyeStore.error);
    if(!eyeStore.pages.size)throw Error('尚未收到商品表格。请在「我的商品销售」切换排序、翻页或保持记录开启后刷新，等右下角显示已记录件数再同步');
    if([...eyeStore.pages.values()].some(p=>p.pending))throw Error('分析请求仍在读取，请等待表格加载完成');
    if(!eyeStore.at||Date.now()-eyeStore.at>=900000)throw Error('分析记录已过期，请刷新卖家分析表格');
    const entries=orderedPages(),map=new Map();let expected=0,complete=true,ended=false,skipped=0;
    for(const [offset,p] of entries){if(offset===null||offset!==expected||!Number.isInteger(p.limit)||p.limit<=0)complete=false;if(ended)complete=false;for(const row of p.rows)map.set(row.sku,row);skipped+=p.skipped;expected=(offset??0)+p.rows.length;ended=p.more===false;if(p.more===null)complete=false;}
    const all=[...map.values()];if(!all.length)throw Error('当前分析没有可识别商品，保留已有ERP快照');
    complete=complete&&ended&&!skipped&&all.length<=2000;
    return {company,scope:eyeStore.scope||'',source:'page_capture',source_url:eyeStore.url,period:eyeStore.period,date_from:eyeStore.date_from,date_to:eyeStore.date_to,currency:'RUB',complete,captured_at:new Date(eyeStore.at).toISOString(),captured_pages:entries.length,items:all.slice(0,2000),coverage:complete?'complete':'partial',skipped,truncated:all.length>2000};
  }
  const listener=(msg,sender,reply)=>{
    // MV3 worker messages have an extension ID but may have no URL.
    // Content-script senders always carry a tab and must not call this bridge.
    if(sender.id!==chrome.runtime.id||sender.tab||sender.url&&!sender.url.startsWith(chrome.runtime.getURL(''))||!['READ_TOP_CATEGORIES','READ_TOP_PRODUCTS','READ_SELLER_METRICS','SELLER_CONTEXT','READ_CATEGORY_MARKET','READ_CATEGORY_SHARES','READ_EYE'].includes(msg?.type))return;
    (async()=>{
      const company=document.cookie.split(';').map(s=>s.trim()).find(s=>s.startsWith('sc_company_id='))?.slice('sc_company_id='.length);
      if(!company||!/^\d{1,30}$/.test(company))throw Error('未读取到卖家公司，请先在卖家后台登录并选择公司，再刷新页面');
      if(msg.type==='SELLER_CONTEXT')return {company,origin:location.origin};
      if(msg.type==='READ_EYE'){
        if(msg.company!==company)throw Error('卖家公司已切换，请重新选择数据来源');
        return readEye(company);
      }
      if(msg.type==='READ_TOP_CATEGORIES'){
        if(msg.company!==company)throw Error('卖家公司已切换，请重新选择数据来源');
        return {company,categories:await readTopCategories(company)};
      }
      if(msg.type==='READ_TOP_PRODUCTS'){
        if(msg.company!==company)throw Error('卖家公司已切换，请重新选择数据来源');
        const offset=Number(msg.offset);if(!Number.isInteger(offset)||offset<0||offset>1950||offset%50)throw Error('榜单分页无效');
        let categories=[],categoryWarning='';
        try{categories=await readTopCategories(company);}catch(error){if(msg.category)throw error;categoryWarning=error.message;}
        const scope=msg.category?categories.find(c=>c.id===String(msg.category)):null;
        if(msg.category&&!scope)throw Error('所选类目已变化，请重新加载类目目录');
        const response=await fetch(analyticsOrigin+'/api/site/seller-analytics/what_to_sell/data/v3',{method:'POST',credentials:'include',redirect:'error',signal:AbortSignal.timeout(20000),headers:{'Content-Type':'application/json','x-o3-company-id':company,'x-o3-language':'zh-Hans'},body:JSON.stringify({limit:'50',offset:String(offset),filter:{stock:'any_stock',period:'monthly',categories:scope?.leaf_ids||[]},sort:{key:'sum_gmv_desc'}})});
        if(!response.ok)throw Error(response.status===403?'当前公司没有榜单分析权限（403）':'榜单读取失败（'+response.status+'）');
        const text=await response.text();if(text.length>4e6)throw Error('榜单响应过大');const data=JSON.parse(text);
        if(!Array.isArray(data.items)||data.items.length>50)throw Error('平台榜单格式变化，请保留已有快照');
        const items=data.items.map(item=>globalThis.OzonERPData.topProduct(item,categories));
        const current=document.cookie.split(';').map(s=>s.trim()).find(s=>s.startsWith('sc_company_id='))?.slice(14);if(current!==company)throw Error('读取期间卖家公司已切换，已丢弃本次榜单');
        const total=/^\d+$/.test(String(data.totals))?Number(data.totals):null;
        const hasMore=typeof data.hasMore==='boolean'?data.hasMore:typeof data.has_more==='boolean'?data.has_more:items.length===50&&(total===null||offset+items.length<total);
        return {company,offset,data_version:2,scope:scope?.id||'',scope_name:scope?.path.join(' / ')||'全类目',source_total:total,source_limited:total!==null&&total>=1000,category_warning:categoryWarning,has_more:hasMore,items};
      }
      if(['READ_CATEGORY_MARKET','READ_CATEGORY_SHARES'].includes(msg.type)){
        if(msg.company!==company)throw Error('卖家公司已切换，请重新选择数据来源');
        const category=msg.category;
        if(category&&(!/^\d{1,12}$/.test(String(category.id))||![1,2,3].includes(category.level)))throw Error('市场类目参数无效');
        const headers={'Content-Type':'application/json','x-o3-company-id':company,'x-o3-language':'zh-Hans'};
        // Read the server-rendered public UI state for the analytics taxonomy and
        // exact reporting dates. Never export the surrounding account state.
        const page=await fetch(location.origin+'/app/analytics/what-to-sell/categories-comparison',{credentials:'include',redirect:'error',signal:AbortSignal.timeout(12000)});
        if(!page.ok)throw Error('无法读取市场类目页面（'+page.status+'）');
        const html=await page.text();if(html.length>5e6)throw Error('类目页面响应过大');
        const script=[...html.matchAll(/<script[^>]*>([\s\S]*?)<\/script>/g)].map(x=>x[1]).find(x=>x.startsWith('(window.__MODULE_STATE__')&&x.includes('["analytics"]='));
        if(!script)throw Error('未读取到市场分析页面，请确认卖家后台已登录且可打开「分析 → 类目」');
        const state=JSON.parse(script.slice(script.indexOf('["analytics"]=')+14).replace(/;\s*$/,''))?.analytics?.whatToSell;
        if(!state?.categoriesComparison?.categoryTree?.length)throw Error('平台未返回市场类目目录');
        const nodes=[],seen=new Set();
        const walk=(list,parent,depth)=>{if(!list.length)return;if(depth>3)throw Error('市场类目层级无效');for(const node of list){const id=Number(node.id);if(!Number.isSafeInteger(id)||id<=0)throw Error('市场类目编号无效');if(!seen.has(id)){seen.add(id);nodes.push({category_id:id,parent_id:parent,name:node.name,level:depth});walk(node.nodes||[],id,depth+1);}}};
        walk(state.categoriesComparison.categoryTree,0,1);
        if(category&&!nodes.some(n=>n.category_id===Number(category.id)&&n.level===category.level))throw Error('当前市场目录没有该类目，请刷新后重试');
        if(msg.type==='READ_CATEGORY_SHARES'){
          if(!category)throw Error('请选择补充指标的类目');
          if(msg.date_from!==state.dateFrom||msg.date_to!==state.dateTo)throw Error('平台统计周期已更新，请先重新同步当前分类');
          const filter={sex:[],brand_ids:[],seller_ids:[],category:{category_type:'category'+category.level,id:Number(category.id),is_own:false},price_segment:{from:1,to:30},seller_country:''};
          const read=async group=>{try{
            const res=await fetch(location.origin+'/api/site/exar-api/v2/gb/seller/metrics',{method:'POST',credentials:'include',redirect:'error',signal:AbortSignal.timeout(12000),headers,body:JSON.stringify({filter,group,period_slice:'slice_day',period:'period_month',sort:{direction:'direction_desc',metric:'metric_gmv'},is_premium:false})});
            if(!res.ok)throw Error('平台补充指标请求失败（'+res.status+'）');
            const text=await res.text();if(text.length>2e6)throw Error('补充指标响应过大');
            const data=JSON.parse(text);if(!Array.isArray(data.items))throw Error('平台未返回指标明细');
            // Free accounts may expose only two brands. Export only the exact
            // unbranded bucket; never sum a truncated brand list.
            return {items:data.items.filter(x=>String(x.key)===(group==='group_source'?'fbs':'0')).map(x=>({key:String(x.key),metric_items:x.metric_items,metric_category_share:x.metric_category_share}))};
          }catch(e){return {error:e.message}}};
          const [source,brand]=await Promise.all([read('group_source'),read('group_brand')]);
          const current=document.cookie.split(';').map(s=>s.trim()).find(s=>s.startsWith('sc_company_id='))?.slice(14);
          if(current!==company)throw Error('读取期间卖家公司已切换，已丢弃本次数据');
          return {company,period:'28_days',date_from:state.dateFrom,date_to:state.dateTo,items:[{category_id:Number(category.id),source,brand}]};
        }
        const filter={sex:[],brand_ids:[],seller_ids:[],price_segment:{from:1,to:30},seller_country:''};
        if(category)filter.category={category_type:'category'+category.level,id:Number(category.id),is_own:false};
        const response=await fetch(location.origin+'/api/site/exar-api/v2/gb/seller/metrics',{method:'POST',credentials:'include',redirect:'error',signal:AbortSignal.timeout(12000),headers,body:JSON.stringify({filter,group:'group_category3',period_slice:'slice_day',period:'period_month',sort:{direction:'direction_desc',metric:'metric_gmv'},is_premium:false})});
        if(!response.ok)throw Error(response.status===403?'当前公司没有类目分析权限':'市场统计请求失败（'+response.status+'）');
        const text=await response.text();if(text.length>2e6)throw Error('市场统计响应过大');const data=JSON.parse(text);
        if(!Array.isArray(data.items)||!data.items.length)throw Error('平台未返回该范围的市场统计，保留上次快照');
        if(data.has_more)throw Error('平台返回了未完整的分页结果，暂不覆盖上次快照');
        const current=document.cookie.split(';').map(s=>s.trim()).find(s=>s.startsWith('sc_company_id='))?.slice(14);
        if(current!==company)throw Error('读取期间卖家公司已切换，已丢弃本次数据');
        return {company,period:'28_days',date_from:state.dateFrom,date_to:state.dateTo,nodes,items:data.items,scope_id:category?Number(category.id):0,scope_name:category?nodes.find(n=>n.category_id===Number(category.id)).name:'平台默认返回范围',has_more:false};
      }
      if(!/^\d{5,20}$/.test(String(msg.sku)))throw Error('SKU 格式无效');
      if(msg.company!==company)throw Error('卖家公司已切换，请重新选择卖家数据来源');
      const response=await fetch(analyticsOrigin+'/api/site/seller-analytics/what_to_sell/data/v3',{method:'POST',credentials:'include',redirect:'error',signal:AbortSignal.timeout(12000),headers:{'Content-Type':'application/json','x-o3-company-id':company,'x-o3-language':'zh-Hans'},body:JSON.stringify({limit:'50',offset:'0',filter:{stock:'any_stock',period:'monthly',categories:[],sku:String(msg.sku)},sort:{key:'sum_gmv_desc'}})});
      if(!response.ok)throw Error(response.status===401?'卖家登录已失效，请重新登录':response.status===403?'当前卖家账号没有该分析接口权限（403）':'卖家分析请求失败（'+response.status+'）');
      const text=await response.text();if(text.length>2e6)throw Error('卖家数据响应过大');
      let data;try{data=JSON.parse(text);}catch{throw Error('卖家分析未返回 JSON，请检查后台登录或平台验证页面');}
      if(!Array.isArray(data?.items))throw Error('卖家分析响应格式变化，未返回商品列表；请检查后台分析页面');
      const result=globalThis.OzonERPData.sellerMetrics(data,msg.sku);
      const item=(Array.isArray(data?.items)?data.items:[]).find(x=>String(x.sku??x.id??'')===String(msg.sku));
      if(item?.variantId!=null&&/^\d{1,30}$/.test(String(item.variantId))&&['weight_g','length_mm','width_mm','height_mm'].some(key=>result.metrics[key]==null)){
        try{
          const variant=await fetch(location.origin+'/api/v1/search-variant-model',{method:'POST',credentials:'include',redirect:'error',signal:AbortSignal.timeout(8000),headers:{'Content-Type':'application/json','x-o3-company-id':company,'x-o3-language':'RU'},body:JSON.stringify({name:String(msg.sku),limit:'50'})});
          if(!variant.ok)throw Error('商品规格请求失败（'+variant.status+'）');
          const body=await variant.text();if(body.length>2e6)throw Error('商品规格响应过大');
          const details=globalThis.OzonERPData.variantMetrics(JSON.parse(body),item.variantId);Object.assign(result.metrics,details.metrics);if(details.error)result.weight_error=details.error;
        }catch(error){result.weight_error=error.message;}
      }
      const current=document.cookie.split(';').map(s=>s.trim()).find(s=>s.startsWith('sc_company_id='))?.slice('sc_company_id='.length);if(current!==company)throw Error('读取期间卖家公司已切换，已丢弃本次数据，请重新读取');
      return result;
    })().then(data=>reply({ok:true,data,bridge_version:version}),e=>reply({ok:false,error:e.message,bridge_version:version,...(msg.type==='READ_EYE'?{recording:eyeEnabled}:{})}));return true;
  };
  chrome.runtime.onMessage.addListener(listener);
  installEyeCapture();
  globalThis.__erpSellerData={version,listener,eyeListener};
})();
