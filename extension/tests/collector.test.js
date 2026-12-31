import test from 'node:test';
import assert from 'node:assert/strict';
import {parseHTML} from 'linkedom';
import fs from 'node:fs';
import vm from 'node:vm';
const parser=fs.readFileSync(new URL('../content/parser.js',import.meta.url),'utf8');
const collector=fs.readFileSync(new URL('../content/collector.js',import.meta.url),'utf8');
const card=n=>`<article data-index="${n}" data-monthly-sales="12"><a href="/product/lamp-${n}/"><img alt="商品 ${n}" src="/lamp.jpg"></a><span class="price">299 ₽</span></article>`;
function fixture(detail=false,enrichment=false,auto=false,count=2,observe=false,geometry=false,stale=false,ruleAllowed=true,sourcePlatform='ozon',injectedError=false){
 const {document}=parseHTML('<html><head><title>Каталог</title><meta property="og:type" content="product"></head><body>'+(detail?(sourcePlatform==='pdd'?'<h1 class="goodsName">挡泥板</h1><div class="groupPrice">¥14.85</div><div class="goods-gallery"><img src="https://img.example/pdd-main.jpg"></div>':'<h1>台灯</h1><aside><div data-widget="webPrice">299 ₽</div></aside><script type="application/ld+json">{"@type":"Product","name":"台灯","image":"https://img.example/lamp.jpg","offers":{"price":299,"priceCurrency":"RUB"}}</script>'):'<main>'+Array.from({length:count},(_,i)=>card(12345+i*10000)).join('')+'</main>')+'</body></html>');
 if(stale){document.querySelector('article').insertAdjacentHTML('beforeend','<div data-ozon-erp-card>失效旧卡片</div>');document.body.insertAdjacentHTML('beforeend','<div id="ozon-erp-assistant">失效旧工具栏</div>');}
 const shadows=new Map(),original=document.createElement.bind(document);document.createElement=tag=>{const el=original(tag),attach=el.attachShadow.bind(el);el.attachShadow=opts=>{const root=attach(opts);shadows.set(el,root);return root;};return el;};
 let listener,mutation;const timers=new Map(),messages=[],observed=[],events={},deadlines=new Map();let timerID=0;
 if(geometry)for(const article of document.querySelectorAll('article'))article.getBoundingClientRect=()=>({top:100,bottom:300,width:200,height:200});
 const detailURL=sourcePlatform==='pdd'?'https://mobile.yangkeduo.com/goods.html?goods_id=962151955433':'https://www.ozon.ru/product/lamp-12345/';
 const context=vm.createContext({innerHeight:800,IntersectionObserver:observe?class{constructor(fn){this.fn=fn;}observe(target){observed.push(target);if(observe!=='silent')this.fn([{target,isIntersecting:true}]);}unobserve(){}}:undefined,document,location:{href:detail?detailURL:'https://www.ozon.ru/category/home/',hostname:detail?new URL(detailURL).hostname:'www.ozon.ru'},URL,Date,structuredClone,addEventListener:(name,fn)=>events[name]=fn,setInterval:()=>1,clearInterval:()=>{},setTimeout:(fn,ms)=>{const id=++timerID;if(ms>=10000)deadlines.set(id,{fn,ms});else timers.set(id,fn);return id;},clearTimeout:id=>{deadlines.delete(id);timers.delete(id);},MutationObserver:class{constructor(fn){mutation=fn;}observe(){}disconnect(){}},chrome:{runtime:{id:'test',getManifest:()=>({version:'1.6.1'}),onMessage:{addListener:fn=>listener=fn},sendMessage:async msg=>{messages.push(msg);if(msg.type==='PANEL_STATE')return {ok:true,data:{showPanel:true}};if(msg.type==='RULES')return {ok:true,data:[]};if(msg.type==='MATCH_COLLECTION_BATCH')return {ok:true,data:msg.items.map(()=>({allowed:ruleAllowed,reason:ruleAllowed?'匹配：灯具':'缺少品牌、月销量和上架时间',tag:ruleAllowed?'001':'',color:'#8f3d3d',autoFavorite:auto,ruleId:'rule-1'}))};if(msg.type==='AUTO_FAVORITE')return {ok:true,data:{favorited:true}};if(msg.type==='COLLECT'||msg.type==='COLLECT_MANUAL')return {ok:true,data:{id:77}};return {ok:true};}}}});
 context.AbortController=AbortController;
 vm.runInContext(parser,context);if(injectedError){const parseProduct=context.OzonERP.parseProduct;context.OzonERP.parseProduct=(...args)=>{const item=parseProduct(...args);item.errors.push({field:'image',error:'selector_miss'});item.detail.errors=item.errors;return item;};}if(enrichment){vm.runInContext(fs.readFileSync(new URL('../content/ozon-data.js',import.meta.url),'utf8'),context);vm.runInContext(fs.readFileSync(new URL('../content/enrichment.js',import.meta.url),'utf8'),context);context.OzonERP.enrich=async()=>({metrics:{monthly_sales:64,monthly_revenue:42500,monthly_revenue_currency:'RUB'},sources:['seller-analytics-monthly'],errors:[]});}vm.runInContext(fs.readFileSync(new URL('../content/detail.js',import.meta.url),'utf8'),context);vm.runInContext(collector,context);
 const flush=async()=>{await new Promise(r=>setImmediate(r));while(timers.size){const [id,fn]=timers.entries().next().value;timers.delete(id);fn();await new Promise(r=>setImmediate(r));}};
 return {document,shadows,messages,flush,observed,context,events,timers,settle:()=>new Promise(r=>setImmediate(r)),expire:ms=>{for(const [id,t] of [...deadlines])if(t.ms===ms){deadlines.delete(id);t.fn();}},refresh:showPanel=>listener({type:'ERP_PANEL_REFRESH',showPanel},{id:'test'}),mutate:()=>mutation([{type:'childList',addedNodes:[document.querySelector('main')||document.body],removedNodes:[]}])};
}
test('continuous PDD page mutations cannot postpone the pending collector scan',async()=>{
 const f=fixture(true,false,false,2,false,false,false,true,'pdd');await f.settle();
 const pending=[...f.timers.keys()];assert.equal(pending.length,1);
 for(let i=0;i<20;i++)f.mutate();
 assert.deepEqual([...f.timers.keys()],pending);
 await f.flush();assert.ok(f.document.getElementById('ozon-erp-assistant'));
 assert.equal(f.messages.filter(m=>m.type==='COLLECT_MANUAL').length,0);
});
test('hidden captcha scaffolding does not hide the PDD collector; visible challenges still block it',async()=>{
 const f=fixture(true,false,false,2,false,false,false,true,'pdd');
 f.document.body.insertAdjacentHTML('beforeend','<div hidden><iframe src="https://example.test/captcha"></iframe></div>');
 await f.flush();assert.ok(f.document.getElementById('ozon-erp-assistant'));
 f.document.querySelector('iframe').parentElement.hidden=false;f.mutate();await f.flush();
 assert.equal(f.document.getElementById('ozon-erp-assistant'),null);
 f.document.querySelector('iframe').parentElement.hidden=true;f.mutate();await f.flush();
 assert.ok(f.document.getElementById('ozon-erp-assistant'));
});
test('panels show matching tags, real metrics and unknown values; only clicks upload',async()=>{
 const f=fixture();await f.flush();const hosts=[...f.document.querySelectorAll('[data-ozon-erp-card]')];assert.equal(hosts.length,2);assert.ok(f.document.getElementById('ozon-erp-assistant'));
 const shadow=f.shadows.get(hosts[0]);assert.match(shadow.querySelector('section').textContent,/001/);assert.match(shadow.querySelector('section').textContent,/月销量：12 件/);assert.match(shadow.querySelector('section').textContent,/商品卡浏览量：未提供/);assert.equal(hosts[0].style.getPropertyValue('--erp-bg'),'#8f3d3d18');assert.equal(f.messages.filter(m=>m.type==='COLLECT').length,0);
 const button=[...shadow.querySelectorAll('button')].find(b=>b.textContent==='采集商品');assert.equal(button.disabled,false);await button.onclick({preventDefault(){},stopPropagation(){}});const payload=f.messages.find(m=>m.type==='COLLECT').payload;assert.equal(payload.item_id,'12345');assert.equal(payload.detail.metrics.monthly_sales,12);assert.match(shadow.querySelector('section').textContent,/已保存到采集箱/);
 f.mutate();await f.flush();assert.equal(f.document.querySelectorAll('[data-ozon-erp-card]').length,2);
});
test('dynamic cards and reused roots update; disabling removes all injected UI and preserves originals',async()=>{
 const f=fixture();await f.flush();f.document.querySelector('main').insertAdjacentHTML('beforeend',card(34567));f.mutate();await f.flush();assert.equal(f.document.querySelectorAll('[data-ozon-erp-card]').length,3);
 const first=f.document.querySelector('article');first.querySelector('a').setAttribute('href','/product/lamp-99999/');f.mutate();await f.flush();assert.match(f.shadows.get(first.querySelector('[data-ozon-erp-card]')).querySelector('section').textContent,/SKU：99999/);
 f.refresh(false);assert.equal(f.document.querySelectorAll('[data-ozon-erp-card]').length,0);assert.equal(f.document.getElementById('ozon-erp-assistant'),null);assert.equal(f.document.querySelectorAll('article').length,3);assert.equal(first.querySelector('.price').textContent,'299 ₽');
 f.refresh(true);await f.flush();assert.equal(f.document.querySelectorAll('[data-ozon-erp-card]').length,3);
});

test('detail calculator mounts next to price and listing actions use the current product',async()=>{
 const f=fixture(true);await f.flush();const host=f.document.querySelector('[data-ozon-erp-card]');assert.equal(host.previousElementSibling.getAttribute('data-widget'),'webPrice');const shadow=f.shadows.get(host);assert.ok(shadow.querySelector('.calculator'));assert.match(shadow.querySelector('section').textContent,/编辑上架/);
 for(const [label,type] of [['一键上架','OPEN_PUBLISH'],['编辑上架','EDIT_LISTING']]){const b=[...shadow.querySelectorAll('button')].find(b=>b.textContent===label);await b.onclick({preventDefault(){},stopPropagation(){}});assert.equal(f.messages.find(m=>m.type===type).payload.item_id,'12345');}
 const original=shadow.querySelector('.calculator');f.mutate();await f.flush();assert.equal(f.shadows.get(host).querySelector('.calculator'),original);
 f.refresh(false);assert.equal(f.document.querySelector('[data-ozon-erp-card]'),null);assert.ok(f.document.querySelector('[data-widget="webPrice"]'));
});

test('floating toolbar collects the active detail product once into the ERP collection box',async()=>{
 const f=fixture(true);await f.flush();const toolbar=f.document.getElementById('ozon-erp-assistant'),shadow=f.shadows.get(toolbar),quick=[...shadow.querySelectorAll('button')].find(b=>b.textContent==='采集商品');
 assert.ok(quick);assert.equal(quick.disabled,false);await quick.onclick({preventDefault(){},stopPropagation(){}});
 const saved=f.messages.filter(m=>m.type==='COLLECT');assert.equal(saved.length,1);assert.equal(saved[0].payload.platform,'ozon');assert.equal(saved[0].payload.item_id,'12345');
 assert.equal(quick.textContent,'已采集');assert.equal(quick.disabled,true);await quick.onclick({preventDefault(){},stopPropagation(){}});assert.equal(f.messages.filter(m=>m.type==='COLLECT').length,1);
});

test('manual PDD collection remains enabled when selection rules reject unavailable metrics',async()=>{
 const f=fixture(true,false,false,2,false,false,false,false,'pdd');await f.flush();
 const toolbar=f.document.getElementById('ozon-erp-assistant'),shadow=f.shadows.get(toolbar),quick=[...shadow.querySelectorAll('button')].find(b=>b.textContent==='采集商品');
 assert.equal(quick.disabled,false);await quick.onclick({preventDefault(){},stopPropagation(){}});
 assert.equal(f.messages.find(m=>m.type==='COLLECT_MANUAL').payload.platform,'pdd');assert.equal(quick.textContent,'已采集');
});
test('PDD detail toolbar uses marketplace title anchor when standard h1 is absent',async()=>{
 const f=fixture(true,false,false,2,false,false,false,false,'pdd');f.document.querySelector('h1').outerHTML='<div class="goodsName">挡泥板</div>';await f.flush();
 const toolbar=f.document.getElementById('ozon-erp-assistant'),shadow=f.shadows.get(toolbar),quick=[...shadow.querySelectorAll('button')].find(b=>b.textContent==='采集商品');
 assert.equal(f.document.querySelector('[data-ozon-erp-card]')?.hidden,true);assert.ok(f.document.querySelector('.goodsName')); assert.equal(quick.disabled,false);
});
test('PDD detail toolbar mounts safely when product data has no standard anchor',async()=>{
 const f=fixture(true,false,false,2,false,false,false,false,'pdd');
 f.document.querySelector('h1').remove();f.document.querySelector('.groupPrice').outerHTML='<div class="market-price"><span>¥14.85</span></div>';
 f.document.querySelector('meta[property="og:type"]').insertAdjacentHTML('afterend','<meta property="og:title" content="挡泥板">');await f.flush();
 const toolbar=f.document.getElementById('ozon-erp-assistant'),shadow=f.shadows.get(toolbar),quick=[...shadow.querySelectorAll('button')].find(b=>b.textContent==='采集商品');
 assert.equal(quick.disabled,false);assert.ok(f.document.documentElement.querySelector('[data-ozon-erp-card]'));assert.equal(f.document.querySelector('[data-ozon-erp-card]').hidden,true);
 await quick.onclick({preventDefault(){},stopPropagation(){}});assert.equal(f.messages.find(m=>m.type==='COLLECT_MANUAL').payload.platform,'pdd');
});
test('PDD toolbar stays clickable and offers manual title/price entry when parsing fails',async()=>{
 const f=fixture(true,false,false,2,false,false,false,false,'pdd');
 f.context.OzonERP.pageProducts=()=>{throw Error('selector_miss');};f.context.OzonERP.parseProduct=()=>{throw Error('selector_miss');};await f.flush();
 const toolbar=f.document.getElementById('ozon-erp-assistant'),shadow=f.shadows.get(toolbar),quick=[...shadow.querySelectorAll('button')].find(b=>b.textContent==='采集商品');
 assert.equal(quick.disabled,false);await quick.onclick({preventDefault(){},stopPropagation(){}});
 const form=shadow.querySelector('[data-pdd-manual-form]');assert.ok(form);const inputs=form.querySelectorAll('input');inputs[0].value='拼多多手动补充商品';inputs[1].value='14.85';
 await [...form.querySelectorAll('button')].find(b=>b.textContent==='确认采集').onclick({preventDefault(){},stopPropagation(){}});
 const saved=f.messages.find(m=>m.type==='COLLECT_MANUAL').payload;assert.equal(saved.platform,'pdd');assert.equal(saved.title,'拼多多手动补充商品');assert.equal(saved.price,'14.85');
});
test('manual PDD confirmation reports successful save instead of closing without feedback',async()=>{
 const f=fixture(true,false,false,2,false,false,false,false,'pdd');f.context.OzonERP.pageProducts=()=>{throw Error('selector_miss');};f.context.OzonERP.parseProduct=()=>{throw Error('selector_miss');};await f.flush();
 const toolbar=f.document.getElementById('ozon-erp-assistant'),shadow=f.shadows.get(toolbar),quick=[...shadow.querySelectorAll('button')].find(b=>b.textContent==='采集商品');await quick.onclick({preventDefault(){},stopPropagation(){}});
 const form=shadow.querySelector('[data-pdd-manual-form]'),inputs=form.querySelectorAll('input');inputs[0].value='提交反馈测试';inputs[1].value='14';const confirm=[...form.querySelectorAll('button')].find(b=>b.textContent==='确认采集');
 await confirm.onclick({preventDefault(){},stopPropagation(){}});assert.match(form.textContent,/采集成功，记录编号：77/);assert.equal(confirm.textContent,'已采集');
});
test('PDD with no main image requires an explicit incomplete-data confirmation',async()=>{
 const f=fixture(true,false,false,2,false,false,false,true,'pdd');f.document.querySelector('.goods-gallery').remove();await f.flush();
 const shadow=f.shadows.get(f.document.getElementById('ozon-erp-assistant'));
 await [...shadow.querySelectorAll('button')].find(b=>b.textContent==='采集商品').onclick({preventDefault(){},stopPropagation(){}});
 const form=shadow.querySelector('[data-pdd-manual-form]');assert.ok(form);assert.match(form.textContent,/未读取到商品主图/);
 assert.equal(f.messages.filter(m=>m.type==='COLLECT'||m.type==='COLLECT_MANUAL').length,0);
 await [...form.querySelectorAll('button')].find(b=>b.textContent==='确认采集').onclick({preventDefault(){},stopPropagation(){}});
 assert.equal(f.messages.filter(m=>m.type==='COLLECT_MANUAL').length,1);
});
test('PDD generic share title cannot be collected as a product even with a valid price',async()=>{
 const f=fixture(true,false,false,2,false,false,false,true,'pdd');
 f.document.title='拼多多商城';
 f.document.querySelector('h1').remove();f.document.head.insertAdjacentHTML('beforeend','<meta property="og:title" content="拼多多商城"><meta property="og:image" content="https://pddpic.com/static/share.png">');await f.flush();
 const shadow=f.shadows.get(f.document.getElementById('ozon-erp-assistant'));
 await [...shadow.querySelectorAll('button')].find(b=>b.textContent==='采集商品').onclick({preventDefault(){},stopPropagation(){}});
 const form=shadow.querySelector('[data-pdd-manual-form]');assert.ok(form);assert.equal(form.querySelector('input').value,'');
 assert.equal(f.messages.filter(m=>m.type==='COLLECT'||m.type==='COLLECT_MANUAL').length,0);
});
test('manual PDD form drops stale nested title and price parse errors before submission',async()=>{
 const f=fixture(true,false,false,2,false,false,false,false,'pdd'),pageProducts=f.context.OzonERP.pageProducts;
 f.context.OzonERP.pageProducts=(...args)=>pageProducts(...args).map(item=>({...item,title:'拼多多商城',price:'0',errors:[{field:'title',error:'selector_miss'},{field:'price',error:'selector_miss'}],detail:{...item.detail,errors:[{field:'title',error:'selector_miss'},{field:'price',error:'selector_miss'}]}}));
 await f.flush();const shadow=f.shadows.get(f.document.getElementById('ozon-erp-assistant')),quick=[...shadow.querySelectorAll('button')].find(b=>b.textContent==='采集商品');
 await quick.onclick({preventDefault(){},stopPropagation(){}});const form=shadow.querySelector('[data-pdd-manual-form]');assert.ok(form,shadow.textContent);const inputs=form.querySelectorAll('input');inputs[0].value='真实商品标题';inputs[1].value='27';
 const confirm=[...form.querySelectorAll('button')].find(b=>b.textContent==='确认采集');await confirm.onclick({preventDefault(){},stopPropagation(){}});
 const saved=f.messages.find(m=>m.type==='COLLECT_MANUAL').payload;assert.equal(saved.title,'真实商品标题');assert.equal(saved.price,'27');assert.equal(saved.errors,undefined);assert.deepEqual(saved.detail.errors,[]);assert.match(form.textContent,/采集成功/);
});
test('manual PDD collection ignores unrelated parse warnings when title and price are valid',async()=>{
 const f=fixture(true,false,false,2,false,false,false,false,'pdd',true);await f.flush();
 const toolbar=f.document.getElementById('ozon-erp-assistant'),shadow=f.shadows.get(toolbar),quick=[...shadow.querySelectorAll('button')].find(b=>b.textContent==='采集商品');
 assert.equal(quick.disabled,false);await quick.onclick({preventDefault(){},stopPropagation(){}});
 assert.equal(f.messages.find(m=>m.type==='COLLECT_MANUAL').payload.platform,'pdd');assert.equal(quick.textContent,'已采集');
});

test('reading actual data updates panel and collection payload before matching rules again',async()=>{
 const f=fixture(false,true);await f.flush();const host=f.document.querySelector('[data-ozon-erp-card]'),shadow=f.shadows.get(host);
 await [...shadow.querySelectorAll('button')].find(b=>b.textContent==='重新读取数据').onclick({preventDefault(){},stopPropagation(){}});await f.flush();
 assert.match(shadow.querySelector('section').textContent,/月销量：64 件/);assert.match(shadow.querySelector('section').textContent,/42500 RUB/);assert.ok(f.messages.some(m=>m.type==='MATCH_COLLECTION_BATCH'&&m.items.some(item=>item.detail.metrics.monthly_sales===64)));
});
test('cards distinguish unavailable growth, confirmed total and returned seller count',async()=>{
 const f=fixture(false,true,false,2,true);
 f.context.OzonERP.enrich=async()=>({metrics:{turnover_pct:null,turnover_status:'not_provided',follower_count:120,visible_seller_count:63},seller_coverage:'total_reported',sources:[],errors:[]});
 await f.flush();const text=f.shadows.get(f.document.querySelector('[data-ozon-erp-card]')).querySelector('section').textContent;
 assert.match(text,/月周转动态：平台本周期未提供/);assert.match(text,/跟卖总数：120 人/);assert.match(text,/已返回卖家数：63/);
});

test('cards retain partial dimensions with units, source basis and platform missing status',async()=>{
 const f=fixture(false,true,false,2,true);
 f.context.OzonERP.enrich=async()=>({metrics:{weight_g:1500,weight_basis:'product',length_mm:350,length_basis:'package',height_mm:100,height_basis:'package',fulfillment:null,fulfillment_status:'not_provided'},specification_status:'checked',sources:[],errors:[]});
 await f.flush();const text=f.shadows.get(f.document.querySelector('[data-ozon-erp-card]')).querySelector('section').textContent;
 assert.match(text,/商品重量：1500 g/);assert.match(text,/包装长 × 宽 × 高：350 × — × 100 mm/);assert.match(text,/发货模式：平台未提供/);
});

test('different measurement bases never appear together as a single dimension set',async()=>{
 const f=fixture(false,true,false,2,true);
 f.context.OzonERP.enrich=async()=>({metrics:{length_mm:350,length_basis:'package',width_mm:120,width_basis:'product'},specification_status:'failed',sources:[],errors:[]});
 await f.flush();const text=f.shadows.get(f.document.querySelector('[data-ozon-erp-card]')).querySelector('section').textContent;
 assert.match(text,/包装长：350 mm/);assert.match(text,/商品宽：120 mm/);assert.match(text,/重量：完整规格读取失败/);assert.doesNotMatch(text,/350 × 120/);
});

test('matching rules with automatic favorite save without a collect click and avoid duplicate scans',async()=>{
 const f=fixture(false,false,true);await f.flush();assert.equal(f.messages.filter(m=>m.type==='AUTO_FAVORITE').length,2);assert.equal(f.messages.filter(m=>m.type==='COLLECT').length,0);
 const host=f.document.querySelector('[data-ozon-erp-card]');assert.match(f.shadows.get(host).querySelector('section').textContent,/已自动加入收藏夹/);
 f.mutate();await f.flush();assert.equal(f.messages.filter(m=>m.type==='AUTO_FAVORITE').length,2);
});

 test('visible automatic enrichment continues past 30 SKUs with bounded concurrency',async()=>{const f=fixture(false,true,false,35,true);await f.flush();await f.flush();const updated=f.messages.filter(m=>m.type==='MATCH_COLLECTION_BATCH').flatMap(m=>m.items).filter(i=>i.detail.metrics.monthly_sales===64);assert.equal(new Set(updated.map(i=>i.item_id)).size,35);f.refresh(false);await f.flush();assert.equal(f.document.querySelectorAll('[data-ozon-erp-card]').length,0);});

test('visible source cards load even if injected panels receive no intersection callback',async()=>{
 const f=fixture(false,true,false,2,'silent',true);await f.flush();
 assert.ok(f.observed.length);assert.ok(f.observed.every(el=>el.tagName==='ARTICLE'));
 for(const host of f.document.querySelectorAll('[data-ozon-erp-card]'))assert.match(f.shadows.get(host).querySelector('section').textContent,/月销量：64 件/);
 const host=f.document.querySelector('[data-ozon-erp-card]');f.mutate();await f.flush();assert.equal(f.document.querySelector('[data-ozon-erp-card]'),host);assert.match(f.shadows.get(host).querySelector('section').textContent,/读取完成/);
});

test('queued cards survive live DOM price updates and parser reinjection',async()=>{
 const f=fixture(false,true,false,5,'silent',true),waiters=[];f.context.OzonERP.enrich=()=>new Promise(resolve=>waiters.push(resolve));
 await f.flush();assert.equal(waiters.length,2);const hosts=[...f.document.querySelectorAll('[data-ozon-erp-card]')];
 vm.runInContext(parser,f.context);assert.equal(typeof f.context.OzonERP.enrich,'function');assert.equal(typeof f.context.OzonERP.mergeEnrichment,'function');
 f.document.querySelectorAll('.price')[4].textContent='310 ₽';f.mutate();await f.flush();assert.equal(f.document.querySelectorAll('[data-ozon-erp-card]')[4],hosts[4]);
 const result={metrics:{monthly_sales:99},sources:['test'],errors:[]};
 while(waiters.length){for(const resolve of waiters.splice(0))resolve(result);await f.flush();}
 for(const host of hosts)assert.match(f.shadows.get(host).querySelector('section').textContent,/月销量：99 件/);
});

test('hung reads release slots and a queued manual read gets visible priority',async()=>{
 const f=fixture(false,true,false,5,'silent',true),started=[];
 f.context.OzonERP.enrich=async item=>{started.push(item.item_id);if(started.length<=2)return new Promise(()=>{});return {metrics:{monthly_sales:77},errors:[],sources:['test']};};
 await f.flush();assert.equal(started.length,2);
 const hosts=[...f.document.querySelectorAll('[data-ozon-erp-card]')],last=f.shadows.get(hosts[4]);
 assert.match(last.querySelector('section').textContent,/已加入读取队列/);
 await [...last.querySelectorAll('button')].find(b=>b.textContent==='优先读取').onclick({preventDefault(){},stopPropagation(){}});
 assert.match(last.querySelector('section').textContent,/已优先排队/);
 f.expire(180000);await f.flush();assert.equal(started[2],'52345');assert.equal(started.length,5);
 assert.match(last.querySelector('section').textContent,/月销量：77 件/);
 const first=f.shadows.get(hosts[0]);assert.match(first.querySelector('section').textContent,/读取超时，已释放队列/);
 assert.equal([...first.querySelectorAll('button')].find(b=>b.textContent==='重新读取数据').disabled,false);
 f.mutate();await f.flush();assert.equal(started.length,5,'failed automatic reads must not restart forever');
});

test('synchronous read errors are displayed and cannot strand the queue',async()=>{
 const f=fixture(false,true,false,5,'silent',true);let started=0;
 f.context.OzonERP.enrich=()=>{started++;throw Error('通道异常测试');};await f.flush();
 assert.equal(started,5);for(const host of f.document.querySelectorAll('[data-ozon-erp-card]'))assert.match(f.shadows.get(host).querySelector('section').textContent,/通道异常测试/);
});

test('ERP refresh releases old reads immediately and ignores their late results',async()=>{
 const f=fixture(false,true,false,5,'silent',true),old=[],current=[],started=[];let refreshed=false;
 f.context.OzonERP.enrich=item=>{started.push(item.item_id);return new Promise(resolve=>(refreshed?current:old).push(resolve));};
 await f.flush();assert.equal(started.length,2);
 refreshed=true;f.refresh(true);await f.flush();
 assert.equal(started.length,4,'new panels must start without waiting 180 seconds for discarded reads');
 const obsolete={metrics:{monthly_sales:999},sources:['old-account'],errors:[]};
 for(const resolve of old)resolve(obsolete);await f.flush();
 assert.equal(started.length,4,'late cleanup must not release the current reads or exceed two concurrent jobs');
 const result={metrics:{monthly_sales:88},sources:['current-account'],errors:[]};
 while(current.length){for(const resolve of current.splice(0))resolve(result);await f.flush();}
 assert.equal(started.length,7);
 for(const host of f.document.querySelectorAll('[data-ozon-erp-card]')){const text=f.shadows.get(host).querySelector('section').textContent;assert.match(text,/月销量：88 件/);assert.doesNotMatch(text,/999/);}
});

test('turning enhancement off and on does not leave every new panel queued',async()=>{
 const f=fixture(false,true,false,4,'silent',true);let started=0;
 f.context.OzonERP.enrich=async()=>{if(++started<=2)return new Promise(()=>{});return {metrics:{monthly_sales:55},sources:[],errors:[]};};
 await f.flush();assert.equal(started,2);
 f.refresh(false);await f.flush();f.refresh(true);await f.flush();
 assert.equal(started,6);
 for(const host of f.document.querySelectorAll('[data-ozon-erp-card]'))assert.match(f.shadows.get(host).querySelector('section').textContent,/月销量：55 件/);
});

test('reloaded extension replaces orphaned cards and their dead buttons',async()=>{
 const f=fixture(false,true,false,2,'silent',true,true);await f.flush();
 assert.equal(f.document.querySelectorAll('[data-ozon-erp-card]').length,2);
 assert.equal(f.document.querySelectorAll('#ozon-erp-assistant').length,1);
 for(const host of f.document.querySelectorAll('[data-ozon-erp-card]'))assert.ok(f.shadows.has(host));
});



