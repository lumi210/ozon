import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import vm from 'node:vm';
import {normalizeRule,evaluateRules} from '../collection-rules.js';
function fixture(pages){
 const requests=[],queue=[...pages],context=vm.createContext({URL,Date,Map,structuredClone,AbortSignal,location:{origin:'https://www.ozon.ru'},fetch:async url=>{
  const inner=new URL(url).searchParams.get('url');requests.push(inner);
  if(inner.startsWith('/product/'))return {ok:true,text:async()=>JSON.stringify({widgetStates:{'webProductHeading-1':{title:'fixture'},'webCharacteristics-1':{items:[{name:'Вес товара, г',values:[{text:'100'}]},{name:'Длина, мм',values:[{text:'200'}]},{name:'Ширина, мм',values:[{text:'100'}]},{name:'Высота, мм',values:[{text:'50'}]}]}}})};
  const next=queue.shift();if(next instanceof Error)throw next;if(!next)throw Error('unexpected_extra_request');return {ok:true,text:async()=>JSON.stringify(next)};
 }});
 for(const name of ['parser','ozon-data','enrichment'])vm.runInContext(fs.readFileSync(new URL('../content/'+name+'.js',import.meta.url),'utf8'),context);
 return {requests,run:()=>context.OzonERP.enrich({platform:'ozon',item_id:'6496725846',url:'https://www.ozon.ru/product/6496725846/'},async()=>({metrics:{monthly_sales:54}}))};
}
const page=(ids,extra={})=>({pageInfo:{url:'/modal/otherOffersFromSellers?product_id=6496725846'},widgetStates:{'webSellerList-1':{sellers:ids.map(id=>({id,price:{price:'100 ₽'}})),...extra}}});
test('exact modal count uses all 71 rows and remains available to rules without extra requests',async()=>{
 const f=fixture([page(Array.from({length:71},(_,i)=>String(i+1)),{limitShown:'25',isMoreButtonHidden:true,params:{widgetMode:'modal'}})]);
 const data=await f.run();assert.equal(data.metrics.follower_count,71);assert.equal(data.coverage,undefined);assert.equal(data.seller_coverage,'complete_seller_list');assert.equal(data.seller_pages,1);assert.equal(f.requests.length,2);
 assert.equal(data.errors.length,0);assert.equal(data.metrics.monthly_sales,54);assert.equal(data.seller_keys,undefined);
 const rule=max=>normalizeRule({name:'精确跟卖',tag:'TEST',ranges:{follower_count:{max}}});
 assert.equal(evaluateRules([rule(71)],{detail:{metrics:data.metrics}}).allowed,true);
 const failed=evaluateRules([rule(70)],{detail:{metrics:data.metrics}});assert.match(failed.reason,/不在范围/);assert.doesNotMatch(failed.reason,/缺少|未确认/);
});
test('server provided pages are followed and seller identities are deduplicated across offers',async()=>{
 const f=fixture([page(['1','2'],{nextPage:'/modal/otherOffersFromSellers?product_id=6496725846&page=2'}),page(['2','3'],{hasNext:false})]);
 const data=await f.run();assert.equal(data.metrics.follower_count,3);assert.equal(data.metrics.visible_seller_count,3);assert.equal(data.seller_pages,2);assert.equal(data.seller_coverage,'complete_seller_list');assert.equal(f.requests.length,3);
});
test('pagination failure retains permitted fields and does not promote a partial count',async()=>{
 const f=fixture([page(['1','2'],{nextPage:'/modal/otherOffersFromSellers?product_id=6496725846&page=2'}),Error('network_failed')]);
 const data=await f.run();assert.equal(data.metrics.visible_seller_count,2);assert.equal(data.metrics.follower_count,undefined);assert.equal(data.seller_coverage,'returned_sellers');assert.match(data.errors.join(),/network_failed/);
});
test('foreign endpoints, another SKU and repeated continuations are never queried indefinitely',async()=>{
 for(const nextPage of ['https://evil.example/steal?product_id=6496725846','/modal/otherOffersFromSellers?product_id=99999','/private?product_id=6496725846']){
  const f=fixture([page(['1'],{nextPage})]);const data=await f.run();assert.equal(f.requests.length,2);assert.equal(data.metrics.follower_count,undefined);assert.match(data.errors.join(),/续页地址/);
 }
 const nextPage='/modal/otherOffersFromSellers?product_id=6496725846&page=2';const f=fixture([page(['1'],{nextPage}),page(['1'],{nextPage})]);
 const data=await f.run();assert.equal(f.requests.length,3);assert.equal(data.metrics.follower_count,undefined);assert.match(data.errors.join(),/重复/);
});
