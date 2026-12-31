import test from 'node:test';
import assert from 'node:assert/strict';
import vm from 'node:vm';
import fs from 'node:fs';
function fixture(fail=false){
 const requests=[],ctx=vm.createContext({URL,Date,Map,AbortSignal,structuredClone,location:{origin:'https://www.ozon.ru'},fetch:async url=>{
  const p=new URL(url).searchParams.get('url');requests.push(p);
  let body;if(p.includes('otherOffersFromSellers'))body={widgetStates:{'webSellerList-1':{sellers:[{id:'1'}],hasNext:false}}};
  else if(p.endsWith('/features/')){if(fail)throw Error('spec_failure');body={pageInfo:{url:p},widgetStates:{'webCharacteristics-2':{items:[{name:'Вес товара, кг',values:[{text:'1.5'}]},{name:'Длина, см',values:[{text:'35'}]},{name:'Ширина, мм',values:[{text:'120'}]},{name:'Высота, мм',values:[{text:'100'}]}]}}};}
  else {assert.equal(p,'/product/canonical-lamp-12345/');body={pageInfo:{url:p},widgetStates:{'webProductHeading-1':{title:'fixture'},'webPrice-1':{price:'100 ₽'}}};}
  return {ok:true,text:async()=>JSON.stringify(body)};
 }});for(const name of ['parser','ozon-data','enrichment'])vm.runInContext(fs.readFileSync(new URL('../content/'+name+'.js',import.meta.url),'utf8'),ctx);
 return {ctx,requests,run:(metrics={monthly_sales:12})=>ctx.OzonERP.enrich({platform:'ozon',item_id:'12345',url:'https://www.ozon.ru/product/canonical-lamp-12345/?at=tracking'},async()=>({metrics}))};
}
test('canonical product route and full features supplement preserve identity, units and other metrics',async()=>{
 const f=fixture(),data=await f.run();assert.deepEqual(f.requests.slice(0,2),['/product/canonical-lamp-12345/','/product/canonical-lamp-12345/features/']);
 assert.equal(data.metrics.weight_g,1500);assert.equal(data.metrics.length_mm,350);assert.equal(data.metrics.monthly_sales,12);assert.equal(data.metrics.follower_count,1);assert.equal(data.errors.length,0);
});
test('full specification errors do not discard successfully loaded detail, monthly analysis or sellers',async()=>{
 const f=fixture(true),data=await f.run();assert.equal(data.title,'fixture');assert.equal(data.metrics.monthly_sales,12);assert.equal(data.metrics.follower_count,1);assert.match(data.errors.join(),/spec_failure/);assert.equal(data.metrics.weight_g,undefined);
});

test('merge saves specification state and does not mislabel supplement measurements',async()=>{
 const f=fixture(),data=await f.run({weight_g:1700});
 const item=f.ctx.OzonERP.mergeEnrichment({detail:{metrics:{weight_g:1500,weight_basis:'product'}}},data);
 assert.equal(item.detail.metrics.weight_g,1700);assert.equal(item.detail.metrics.weight_basis,null);assert.equal(item.detail.specification_status,'checked');
 const failed=fixture(true),errorData=await failed.run();const errorItem=failed.ctx.OzonERP.mergeEnrichment({detail:{}},errorData);
 assert.equal(errorItem.detail.specification_status,'failed');assert.match(errorItem.detail.specification_error,/spec_failure/);
});
