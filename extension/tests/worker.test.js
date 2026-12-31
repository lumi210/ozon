import test from 'node:test';
import assert from 'node:assert/strict';
import { hash, DEFAULT_ERP } from '../shared.js';
let listener;const local={apiBase:'http://127.0.0.1:8080',accountKey:'old-user',patrolDetails:{old:true}},session={connection:{tabId:9,key:'old-user'}};
const store=data=>({get:async keys=>Object.fromEntries((Array.isArray(keys)?keys:[keys]).filter(key=>key in data).map(key=>[key,data[key]])),set:async patch=>Object.assign(data,patch),remove:async keys=>(Array.isArray(keys)?keys:[keys]).forEach(key=>delete data[key]),setAccessLevel:async()=>{}});
let requests=[],fetches=[],updatedTabs=[];
globalThis.chrome={runtime:{getManifest:()=>({version:'1.1.1'}),getURL:path=>'chrome-extension://test/'+path,onMessage:{addListener:fn=>listener=fn},onInstalled:{addListener:()=>{}}},storage:{local:store(local),session:store(session)},action:{setBadgeText:async()=>{},setBadgeBackgroundColor:async()=>{}},tabs:{update:async(id,options)=>updatedTabs.push({id,...options}),query:async()=>[{id:8},{id:7}],get:async()=>({url:'https://ozon.zunkeglobal.com/settings/plugin'}),sendMessage:async(_id,msg)=>{requests.push(msg);return {ok:true,ticket:'one-time-only'};},create:async()=>{}},permissions:{contains:async()=>true},scripting:{unregisterContentScripts:async()=>{},registerContentScripts:async()=>{}},alarms:{onAlarm:{addListener:()=>{}},clearAll:async()=>{}}};
globalThis.fetch=async(url,options)=>{fetches.push({url,options});return {ok:true,json:async()=>url.includes('check_update')?{code:1,data:{force:false,latest:'1.1.1'}}:{code:1,data:{id:77}}};};
await import('../background.js');
const popup={url:'chrome-extension://test/workspace.html'};
const market={url:'https://www.ozon.ru/product/12345/',frameId:0,tab:{id:8}};
const erp={url:'https://ozon.zunkeglobal.com/settings/plugin',frameId:0,tab:{id:7}};
const call=(message,sender)=>new Promise(resolve=>listener(message,sender,resolve));
test('legacy localhost settings migrate to the production domain and revoke the old connection',async()=>{
  const result=await call({type:'STATE'},popup);
  assert.equal(result.data.apiBase,DEFAULT_ERP);assert.equal(result.data.connected,false);
  assert.equal(local.apiBase,DEFAULT_ERP);assert.equal(local.accountKey,undefined);assert.equal(local.patrolDetails,undefined);
  assert.equal(session.connection,undefined);
});

test('refine only exposes scoped operations and retries saving without collecting duplicates',async()=>{
 const oldFetch=globalThis.fetch,oldUpdate=chrome.tabs.update,requestCount=requests.length,fetchCount=fetches.length;
 const seen=[];let collectCount=0;
 try{
  await call({type:'CONNECT',userId:'refine-user'},erp);
  globalThis.fetch=async(url,options)=>{
   if(url.includes('check_update'))return {ok:true,json:async()=>({code:1,data:{latest:'1.9.27',force:false}})};
   const request=JSON.parse(options.body),payload=JSON.parse(request.payload);request.path=requests.filter(r=>r.type==='REQUEST_TICKET').at(-1).request.path;seen.push({path:request.path,payload});
   const data=request.path==='/api.chrome/collect'?{id:++collectCount}:request.path==='/api.chrome/refine_draft'?{id:99,collect_id:payload.collect_id}:request.path==='/api.chrome/check_data'?{shops:[]}:request.path==='/api.ai/image_capabilities'?{configured:false,model:'fixture'}:{};
   return {ok:true,json:async()=>({code:1,data})};
  };
  for(const type of ['REFINE_CONFIG','REFINE_RUN','REFINE_SAVE','REFINE_STATUS','REFINE_PREPARE'])assert.equal((await call({type,confirmed:true},{url:'https://evil.example',frameId:1})).ok,false);
  const source={url:'https://detail.1688.com/offer/695240701862.html',frameId:0,tab:{id:98}};
  assert.equal((await call({type:'REFINE_RUN',items:[]},source)).ok,false);
  const payload={platform:'1688',title:'烧烤刷',item_id:'695240701862',price:'10.5',url:source.url,detail:{currency:'CNY'}};
  for(let i=0;i<2;i++)assert.equal((await call({type:'REFINE_SAVE',payload,editor:{form:{name:'烧烤刷'},variants:[{price:'1299'}]},shopId:'7'},source)).ok,true);
  assert.equal(collectCount,1);assert.equal(seen.filter(x=>x.path==='/api.chrome/refine_draft').length,2);
  assert.equal(seen[0].path,'/api.chrome/collect');
 }finally{globalThis.fetch=oldFetch;chrome.tabs.update=oldUpdate;await call({type:'CONNECT',userId:'1:0'},erp);requests.splice(requestCount);fetches.splice(fetchCount);}
});

test('analysis recording preference belongs to one seller tab, company and origin',async()=>{
 const seller={url:'https://seller.lotmi.cn/app/analytics/graphs',frameId:0,tab:{id:55}};
 const msg={type:'EYE_RECORDING',company:'42'};
 assert.equal((await call({...msg,enabled:true},erp)).ok,false);
 assert.equal((await call({...msg,enabled:true},seller)).data.enabled,true);
 assert.equal((await call(msg,seller)).data.enabled,true);
 assert.equal((await call(msg,{...seller,tab:{id:57}})).data.enabled,false);
 assert.equal((await call({...msg,company:'43'},seller)).data.enabled,false);
 assert.equal((await call(msg,seller)).data.enabled,false);
 await call({...msg,enabled:true},seller);
 assert.equal((await call(msg,{...seller,url:'https://seller.ozon.ru/app/analytics/graphs'})).data.enabled,false);
});

test('an unrelated seller tab does not hide a recording error from the graphs tab',async()=>{
 const orig=[chrome.tabs.query,chrome.tabs.sendMessage,chrome.scripting.executeScript];
 const origin='https://seller.lotmi.cn';
 try{
  await call({type:'CONNECT',userId:'eye-user'},erp);
  chrome.tabs.query=async()=>[{id:61,url:origin+'/app/analytics/graphs',active:true},{id:62,url:origin+'/app/dashboard'}];
  chrome.scripting.executeScript=async()=>{};
  chrome.tabs.sendMessage=async(id,msg)=>msg.type==='SELLER_CONTEXT'?{bridge_version:'1.1.1',ok:true,data:{company:'42',origin}}:{bridge_version:'1.1.1',ok:false,recording:id===61,error:id===61?'403 分析权限':'请开启记录'};
  const source=(await call({type:'CATEGORY_SOURCES'},erp)).data.sources[0];
  assert.match((await call({type:'EYE_SYNC',company:source.key},erp)).error,/403/);
 }finally{[chrome.tabs.query,chrome.tabs.sendMessage,chrome.scripting.executeScript]=orig;}
});
test('marketplaces and ERP pages cannot use unrestricted API or cookie capture',async()=>{
  for(const sender of [market,erp,{...erp,frameId:1}])for(const type of ['API','REPORT_COOKIES','SETTINGS'])assert.equal((await call({type,path:'/api.user/info'},sender)).ok,false);
  assert.equal((await call({type:'CONNECT',userId:'1'},market)).ok,false);
  assert.equal((await call({type:'CONNECT',userId:'1'},{...erp,url:'https://evil.example'})).ok,false);
});
test('seller analytics routing rejects foreign sites, subframes, invalid SKUs and missing seller tabs',async()=>{
 await call({type:'CONNECT',userId:'1:0'},erp);
 for(const sender of [popup,erp,{...market,frameId:1},{...market,url:'https://evil.example/product/12345/'}])assert.equal((await call({type:'READ_ANALYTICS',sku:'12345'},sender)).ok,false);
 assert.equal((await call({type:'READ_ANALYTICS',sku:'../private'},market)).ok,false);
 const response=await call({type:'READ_ANALYTICS',sku:'12345'},market);assert.equal(response.ok,false);assert.match(response.error,/未发现 Ozon \/ Lotmi/);
});
test('seller analytics reads through multiple pages for one company and requires selection across companies',async()=>{
 const oldQuery=chrome.tabs.query,oldSend=chrome.tabs.sendMessage;
 let companies=['42','42'],metricCalls=[];
 chrome.tabs.query=async()=>companies.map((company,index)=>({id:20+index,url:'https://seller.ozon.ru/app/dashboard',active:index===1}));
 chrome.tabs.sendMessage=async(id,msg)=>{
  if(msg.type==='SELLER_CONTEXT')return {ok:true,bridge_version:'1.1.1',data:{company:companies[id-20],origin:'https://seller.ozon.ru'}};
  if(msg.type==='READ_SELLER_METRICS'){metricCalls.push({id,msg});return {ok:true,bridge_version:'1.1.1',data:{metrics:{monthly_sales:64}}};}
  return {ok:true};
 };
 try{
  await call({type:'CONNECT',userId:'routing-user'},erp);
  const result=await call({type:'READ_ANALYTICS',sku:'12345'},market);assert.equal(result.ok,true);assert.equal(result.data.metrics.monthly_sales,64);assert.equal(result.data.seller_source.tab_count,2);assert.equal(metricCalls[0].id,21);assert.equal(metricCalls[0].msg.company,'42');
  companies=['42','43'];metricCalls=[];
  const ambiguous=await call({type:'READ_ANALYTICS',sku:'12345'},market);assert.equal(ambiguous.ok,false);assert.match(ambiguous.error,/选择卖家数据来源/);assert.equal(metricCalls.length,0);
  assert.equal((await call({type:'GET_SELLER_SOURCES'},market)).ok,false);
  const sources=(await call({type:'GET_SELLER_SOURCES'},popup)).data;
  assert.equal((await call({type:'SET_SELLER_SOURCE',context:sources.context,key:sources.sources[1].key},market)).ok,false);
  assert.equal((await call({type:'SET_SELLER_SOURCE',context:sources.context,key:sources.sources[1].key},popup)).ok,true);
  assert.equal((await call({type:'READ_ANALYTICS',sku:'12345'},market)).data.seller_source.company,'43');
  companies=['42'];assert.match((await call({type:'READ_ANALYTICS',sku:'12345'},market)).error,/已退出或已切换/);
  await call({type:'CONNECT',userId:'routing-other-user'},erp);
  assert.equal((await call({type:'READ_ANALYTICS',sku:'12345'},market)).data.seller_source.company,'42');
 }finally{chrome.tabs.query=oldQuery;chrome.tabs.sendMessage=oldSend;await call({type:'CONNECT',userId:'1:0'},erp);}
});
test('collect gets an exact-payload ticket via the connected ERP and stores no tokens',async()=>{
  assert.equal((await call({type:'CONNECT',userId:'1:0'},erp)).ok,true);
  const payload={platform:'ozon',title:'样例商品',price:'299.90',sku_count:1};
  const res=await call({type:'COLLECT',payload},market);assert.equal(res.ok,true);assert.equal(res.data.id,77);
  const request=requests.find(x=>x.type==='REQUEST_TICKET').request;assert.equal(request.body_hash,await hash(JSON.stringify(payload)));assert.equal(request.path,'/api.chrome/collect');
  const posted=JSON.parse(fetches.find(x=>x.url.endsWith('/api.chrome/execute')).options.body);assert.equal(posted.payload,JSON.stringify(payload));assert.equal(posted.ticket,'one-time-only');
  const serialized=JSON.stringify({local,session});assert.equal(serialized.includes('one-time-only'),false);assert.equal(serialized.includes('refreshToken'),false);
  const state=await call({type:'STATE'},popup);assert.equal(state.data.connected,true);assert.equal(state.data.token,undefined);
  assert.equal((await call({type:'API',path:'https://evil.example',method:'POST'},popup)).ok,false);
});

test('an unresponsive marketplace refresh cannot block connecting or disconnecting ERP',async()=>{
 const oldSend=chrome.tabs.sendMessage;
 const waiting=[];let timer;
 chrome.tabs.sendMessage=async(_id,msg)=>msg.type==='ERP_PANEL_REFRESH'?new Promise(resolve=>waiting.push(resolve)):oldSend(_id,msg);
 try{
  const result=await Promise.race([call({type:'CONNECT',userId:'refresh-pending-user'},erp),new Promise(resolve=>{timer=setTimeout(()=>resolve({timeout:true}),250);})]);
  clearTimeout(timer);
  assert.equal(result.ok,true,'CONNECT must acknowledge persisted connection without waiting for unrelated tabs');
  assert.equal(session.connection.key,'refresh-pending-user');
  const disconnected=await Promise.race([call({type:'DISCONNECT'},erp),new Promise(resolve=>{timer=setTimeout(()=>resolve({timeout:true}),250);})]);
  clearTimeout(timer);assert.equal(disconnected.ok,true);assert.equal(session.connection,undefined);
 }finally{clearTimeout(timer);for(const resolve of waiting)resolve({ok:true});chrome.tabs.sendMessage=oldSend;await call({type:'CONNECT',userId:'1:0'},erp);}
});
test('migrated Lotmi tabs are discovered and routed without requiring an old Ozon tab',async()=>{
 const oldQuery=chrome.tabs.query,oldSend=chrome.tabs.sendMessage;let queried,metricCalls=0;
 chrome.tabs.query=async input=>{queried=input;return [{id:50,url:'https://seller.lotmi.cn/app/analytics/what-to-sell'}];};
 chrome.tabs.sendMessage=async(_id,msg)=>msg.type==='SELLER_CONTEXT'?{ok:true,bridge_version:'1.1.1',data:{company:'6341570',origin:'https://seller.lotmi.cn'}}:msg.type==='READ_SELLER_METRICS'?(metricCalls++,{ok:true,bridge_version:'1.1.1',data:{metrics:{monthly_sales:5790}}}):{ok:true};
 try{
  await call({type:'CONNECT',userId:'lotmi-routing-user'},erp);
  const result=await call({type:'READ_ANALYTICS',sku:'1749245323'},market);
  assert.equal(result.ok,true);assert.equal(result.data.metrics.monthly_sales,5790);assert.equal(result.data.seller_source.origin,'https://seller.lotmi.cn');assert.equal(metricCalls,1);assert.ok(queried.url.includes('https://seller.lotmi.cn/*'));
 }finally{chrome.tabs.query=oldQuery;chrome.tabs.sendMessage=oldSend;await call({type:'CONNECT',userId:'1:0'},erp);}
});
test('disconnect and account switch clear authorization and private local data',async()=>{
  local.patrolDetails={shop:{secret:true}};local.searchResults={private:true};local.complaintDaily={skus:['1']};
  await call({type:'CONNECT',userId:'2:0'},erp);assert.equal(local.patrolDetails,undefined);assert.equal(local.searchResults,undefined);assert.equal(local.complaintDaily,undefined);
  await call({type:'DISCONNECT'},popup);assert.equal((await call({type:'COLLECT',payload:{}},market)).ok,false);
});

test('explicit local development and custom HTTPS settings remain configurable',async()=>{
 for(const apiBase of ['http://127.0.0.1:8080','https://another-erp.example',DEFAULT_ERP]){
  assert.equal((await call({type:'SETTINGS',apiBase},popup)).ok,true);
  assert.equal((await call({type:'STATE'},popup)).data.apiBase,apiBase);
 }
});
test('generic HTTP websites collect only through ERP tickets and cannot impersonate ERP or subframes',async()=>{
 await call({type:'SETTINGS',apiBase:DEFAULT_ERP},popup);await call({type:'CONNECT',userId:'1:0'},erp);
 const website={url:'http://shop.example/products/lamp',frameId:0,tab:{id:88}};
 const result=await call({type:'COLLECT',payload:{platform:'other',item_id:'url-test',title:'Lamp',price:'29.99',url:website.url}},website);assert.equal(result.ok,true);
 for(const type of ['STATE','CONNECT','API','REPORT_COOKIES','SETTINGS'])assert.equal((await call({type,userId:'123'},website)).ok,false);
 assert.equal((await call({type:'COLLECT',payload:{}},{...website,frameId:1})).ok,false);
 assert.equal((await call({type:'COLLECT',payload:{}},{...website,url:'file:///tmp/goods.html'})).ok,false);
});
test('saved collection parameters enforce all entry points and stay isolated by account',async()=>{
 const current=(await call({type:'GET_COLLECTION_RULES'},popup)).data;
 const rule={id:'rules-test',name:'价格筛选',tag:'灯具',priority:2,autoFavorite:true,color:'#8f3d3d',currency:'CNY',ranges:{price:{min:40,max:100}}};
 assert.equal((await call({type:'SAVE_COLLECTION_RULES',context:current.context,rules:[rule]},market)).ok,false);
 assert.equal((await call({type:'SAVE_COLLECTION_RULES',context:'old',rules:[rule]},popup)).ok,false);
 assert.equal((await call({type:'SAVE_COLLECTION_RULES',context:current.context,rules:[rule]},popup)).ok,true);
 const payload={platform:'ozon',item_id:'test-rule',title:'台灯',price:'39',detail:{currency:'CNY'}};
 const before=fetches.length;assert.equal((await call({type:'COLLECT',payload},market)).ok,false);assert.equal(fetches.length,before);
 assert.equal((await call({type:'API',path:'/api.chrome/collect',method:'POST',body:payload},popup)).ok,false);
 payload.price='40';assert.equal((await call({type:'COLLECT',payload},market)).ok,true);
 const posted=JSON.parse(fetches.at(-1).options.body);assert.equal(JSON.parse(posted.payload).detail.collection_rule.tag,'灯具');assert.equal(JSON.parse(posted.payload).detail.collection_rule.auto_favorite,true);
 await call({type:'CONNECT',userId:'another-user'},erp);assert.equal((await call({type:'GET_COLLECTION_RULES'},popup)).data.rules.length,0);
 assert.equal((await call({type:'SAVE_COLLECTION_RULES',context:current.context,rules:[rule]},popup)).ok,false);
 await call({type:'CONNECT',userId:'1:0'},erp);assert.equal((await call({type:'GET_COLLECTION_RULES'},popup)).data.rules.length,1);
});

test('explicit marketplace collection can save a valid 1688/PDD item when metrics rules do not match',async()=>{
 await call({type:'SETTINGS',apiBase:DEFAULT_ERP},popup);await call({type:'CONNECT',userId:'1:0'},erp);
 const current=(await call({type:'GET_COLLECTION_RULES'},popup)).data,originalRules=current.rules;
 const rule={id:'manual-market-rule',name:'销量筛选',tag:'高销量',priority:1,currency:'CNY',ranges:{monthly_sales:{min:10,max:100}}};
 await call({type:'SAVE_COLLECTION_RULES',context:current.context,rules:[rule]},popup);
 const pdd={platform:'pdd',item_id:'962151955433',title:'挡泥板',price:'14.85',url:'https://mobile.yangkeduo.com/goods.html?goods_id=962151955433',detail:{currency:'CNY',metrics:{}}};
 const result=await call({type:'COLLECT_MANUAL',payload:pdd},{url:pdd.url,frameId:0,tab:{id:81}});assert.equal(result.ok,true);
 const manualRequest=requests.findLast(m=>m.type==='REQUEST_TICKET').request;assert.equal(manualRequest.path,'/api.chrome/collect');
 const posted=JSON.parse(fetches.at(-1).options.body);assert.equal(JSON.parse(posted.payload).detail.collection_rule,undefined);
 assert.equal((await call({type:'COLLECT_MANUAL',payload:{...pdd,platform:'ozon'}},{url:pdd.url,frameId:0,tab:{id:81}})).ok,false);
 assert.equal((await call({type:'COLLECT_MANUAL',payload:{...pdd,price:'0'}},{url:pdd.url,frameId:0,tab:{id:81}})).ok,false);
 for(const type of ['COLLECT','COLLECT_MANUAL']){
  const before=fetches.length;const bad=await call({type,payload:{...pdd,title:'拼多多商城'}},{url:pdd.url,frameId:0,tab:{id:81}});
  assert.equal(bad.ok,false);assert.match(bad.error,/真实商品资料/);assert.equal(fetches.length,before);
 }
 assert.equal((await call({type:'COLLECT_MANUAL',payload:pdd},popup)).ok,false);
 const latest=(await call({type:'GET_COLLECTION_RULES'},popup)).data;await call({type:'SAVE_COLLECTION_RULES',context:latest.context,rules:originalRules},popup);
 await call({type:'CONNECT',userId:'1:0'},erp);
});

test('batch matching agrees with collect and page display switches broadcast immediately',async()=>{
 const payload={price:'40',detail:{currency:'CNY'}};
 const batch=await call({type:'MATCH_COLLECTION_BATCH',items:[payload,{...payload,price:'1'}]},market);
 assert.equal(batch.ok,true);assert.equal(batch.data[0].tag,'灯具');assert.equal(batch.data[1].allowed,false);
 assert.equal((await call({type:'MATCH_COLLECTION_BATCH',items:Array(101).fill(payload)},market)).ok,false);
 assert.equal((await call({type:'SET_PANEL',showPanel:true},market)).ok,false);
 await call({type:'SET_PANEL',showPanel:false},popup);assert.equal((await call({type:'PANEL_STATE'},market)).data.showPanel,false);
 assert.ok(requests.some(m=>m.type==='ERP_PANEL_REFRESH'&&m.showPanel===false));
 await call({type:'SET_PANEL',showPanel:true},popup);assert.equal((await call({type:'PANEL_STATE'},market)).data.showPanel,true);
});

test('one-click listing requires an internal confirmation, one target shop and single-use preview',async()=>{
 const current=(await call({type:'GET_COLLECTION_RULES'},popup)).data;await call({type:'SAVE_COLLECTION_RULES',context:current.context,rules:[]},popup);
 const payload={platform:'ozon',item_id:'12345',title:'灯',price:'40',detail:{currency:'RUB'}};
 assert.equal((await call({type:'OPEN_PUBLISH',payload},market)).ok,true);
 const key=Object.keys(session).find(k=>k.startsWith('publish:')),id=key.slice(8);
 assert.equal((await call({type:'PUBLISH_CONFIRM',id,shopId:'1',price:'50',confirmed:true},market)).ok,false);
 assert.equal((await call({type:'PUBLISH_CONFIRM',id,shopId:'1',price:'50'},popup)).ok,false);
 assert.equal((await call({type:'PUBLISH_CONFIRM',id,shopId:'1',price:'50',confirmed:true},popup)).ok,true);
 const request=requests.findLast(m=>m.type==='REQUEST_TICKET').request;assert.equal(request.path,'/api.chrome/publish_sku');assert.equal(request.shop_id,'1');
 assert.equal((await call({type:'PUBLISH_CONFIRM',id,shopId:'1',price:'50',confirmed:true},popup)).ok,false);
 assert.equal((await call({type:'OPEN_PUBLISH',payload:{...payload,platform:'other'}},market)).ok,false);
});

test('edit listing opens the collected product in the connected ERP tab',async()=>{
 const payload={platform:'ozon',item_id:'12345',title:'灯',price:'40',detail:{currency:'RUB'}};
 const response=await call({type:'EDIT_LISTING',payload},market);assert.equal(response.ok,true);
 assert.equal(updatedTabs.at(-1).id,7);assert.equal(updatedTabs.at(-1).url,DEFAULT_ERP+'/product/listing?collect_id=77');
});

test('automatic favorite requires an enabled matching rule and uses an exact-payload ERP ticket',async()=>{
 await call({type:'CONNECT',userId:'auto-fav-user'},erp);const current=(await call({type:'GET_COLLECTION_RULES'},popup)).data;
 const payload={platform:'ozon',item_id:'12345',title:'灯',price:'40',detail:{currency:'CNY'}};
 assert.equal((await call({type:'AUTO_FAVORITE',payload},market)).data.favorited,false);
 await call({type:'SAVE_COLLECTION_RULES',context:current.context,rules:[{id:'fav',name:'自动收藏',tag:'001',autoFavorite:true,ranges:{price:{min:40,max:100}}}]},popup);
 assert.equal((await call({type:'AUTO_FAVORITE',payload},popup)).ok,false);
 assert.equal((await call({type:'AUTO_FAVORITE',payload:{...payload,price:'1'}},market)).ok,false);
 assert.equal((await call({type:'AUTO_FAVORITE',payload},market)).ok,true);
 const posted=JSON.parse(fetches.at(-1).options.body);assert.equal(JSON.parse(posted.payload).detail.collection_rule.auto_favorite,true);
 assert.ok(requests.some(r=>r.type==='REQUEST_TICKET'&&r.request.path==='/api.chrome/favorite'));
});
