import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import vm from 'node:vm';
const tick=()=>new Promise(r=>setImmediate(r));
const source=fs.readFileSync(new URL('../content/enrichment.js',import.meta.url),'utf8');
function setup(){
 const waits=[],requests=[],updates=[],signals=[];let analytics;
 const P={},context=vm.createContext({OzonERP:P,OzonERPData:{widgetProduct:()=>({title:'真实标题',metrics:{weight_g:100,length_mm:200,width_mm:150,height_mm:50}}),sellerOffers:()=>({metrics:{visible_seller_count:2}})},location:{origin:'https://www.ozon.ru'},URL,AbortSignal:{timeout:ms=>{signals.push(ms);return AbortSignal.timeout(ms);}},structuredClone,Date,Map,fetch:url=>{requests.push(url);return new Promise(resolve=>waits.push(resolve));}});
 context.AbortSignal.any=AbortSignal.any;
 vm.runInContext(source,context);
 return {P,requests,waits,updates,signals,send:()=>new Promise(resolve=>analytics=resolve),analytics:data=>analytics(data)};
}
test('compatibility mode keeps 1.9.1 source order and budgets while streaming results',async()=>{
 const f=setup(),task=f.P.enrich({platform:'ozon',item_id:'12345'},f.send,{onProgress:v=>f.updates.push(v)});
 assert.equal(f.requests.length,1);assert.deepEqual(f.signals,[18000]);
 f.waits.shift()({ok:true,text:async()=>'{}'});await tick();assert.equal(f.updates.length,1);assert.equal(f.updates[0].title,'真实标题');assert.equal(f.requests.length,1,'seller list must wait for analysis');
 f.analytics({metrics:{weight_g:200,monthly_sales:12}});await tick();assert.equal(f.requests.length,2);assert.deepEqual(f.signals,[18000,12000]);
 f.waits.shift()({ok:true,text:async()=>'{}'});const result=await task;assert.equal(result.metrics.weight_g,200);assert.equal(result.metrics.visible_seller_count,2);assert.equal(result.completed.length,3);
 const cached=await f.P.enrich({platform:'ozon',item_id:'12345'},async()=>({metrics:{monthly_sales:13}}));assert.equal(f.requests.length,2);assert.equal(cached.metrics.monthly_sales,13);
});
test('a failed detail request still proceeds to analytics and seller list with partial results',async()=>{
 const P={},context=vm.createContext({OzonERP:P,OzonERPData:{widgetProduct:()=>{throw Error('详情超时');},sellerOffers:()=>({metrics:{visible_seller_count:1}})},location:{origin:'https://www.ozon.ru'},AbortSignal,structuredClone,Date,Map,fetch:async()=>({ok:true,text:async()=>'{}'})});vm.runInContext(source,context);
 const r=await P.enrich({platform:'ozon',item_id:'12345'},async()=>({metrics:{monthly_sales:64}}));assert.equal(r.metrics.monthly_sales,64);assert.equal(r.metrics.visible_seller_count,1);assert.match(r.errors[0],/详情超时/);
});

test('canceled product reads cannot pin a replacement request or populate its cache',async()=>{
 const f=setup(),item={platform:'ozon',item_id:'12345'},oldController=new AbortController(),current=new AbortController();
 const old=f.P.enrich(item,f.send,{signal:oldController.signal,onProgress:v=>f.updates.push(v)}),canceled=assert.rejects(old,{name:'AbortError'});
 oldController.abort();await canceled;
 const read=f.P.enrich(item,async()=>({metrics:{monthly_sales:27}}),{signal:current.signal});assert.equal(f.requests.length,2);
 f.waits.shift()({ok:true,text:async()=>'{}'});await tick();
 const duplicate=f.P.enrich(item,async()=>({metrics:{monthly_sales:27}}),{signal:current.signal});
 assert.equal(f.requests.length,2,'late cleanup from the old request must preserve current deduplication');
 f.waits.shift()({ok:true,text:async()=>'{}'});await tick();assert.equal(f.requests.length,3);
 f.waits.shift()({ok:true,text:async()=>'{}'});
 for(const result of await Promise.all([read,duplicate]))assert.equal(result.metrics.monthly_sales,27);
 assert.equal(f.updates.length,0,'canceled stages must not publish late progress');
});

test('canceling a pending analytics stage stops its remaining work and late progress',async()=>{
 const f=setup(),controller=new AbortController(),task=f.P.enrich({platform:'ozon',item_id:'12345'},f.send,{signal:controller.signal,onProgress:v=>f.updates.push(v)});
 f.waits.shift()({ok:true,text:async()=>'{}'});await tick();assert.equal(f.updates.length,1);
 const canceled=assert.rejects(task,{name:'AbortError'});controller.abort();await canceled;
 f.analytics({metrics:{monthly_sales:999}});await tick();
 assert.equal(f.requests.length,1,'a discarded analytics response must not start a seller-list request');assert.equal(f.updates.length,1);
});
