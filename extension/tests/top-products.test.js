import test from 'node:test';import assert from 'node:assert/strict';import fs from 'node:fs';import vm from 'node:vm';
const tree={result:{10:{descriptionCategoryId:'10',descriptionCategoryName:'住宅',nodes:{20:{descriptionCategoryId:'20',descriptionCategoryName:'收纳',nodes:{30:{descriptionTypeId:'30',descriptionTypeName:'收纳盒',nodes:{}}}}}}}};
function fixture({switchCompany=false,status=200,item={},total,offsetItems,treeStatus=200}={}){
 let listener;const requests=[],document={cookie:'sc_company_id=42'};
 const context=vm.createContext({URL,Date,document,location:{hostname:'seller.ozon.ru',origin:'https://seller.ozon.ru'},AbortSignal,chrome:{runtime:{id:'test',getManifest:()=>({version:'1.9.37'}),getURL:p=>'chrome-extension://test/'+p,onMessage:{addListener:f=>listener=f}}},fetch:async(url,options)=>{requests.push({url,options});const isTree=url.includes('seller-tree');if(switchCompany&&!isTree)document.cookie='sc_company_id=43';const code=isTree?treeStatus:status;return{ok:code===200,status:code,text:async()=>JSON.stringify(isTree?tree:{items:offsetItems||[{sku:'12345',name:'收纳盒',soldCount:0,soldSum:null,category1:'住宅',category3:'收纳盒',category1Id:'10',category2Id:'20',category3Id:'30',...item}],...(total===undefined?{hasMore:false}:{totals:String(total)})})}}});
 for(const name of ['parser','ozon-data','seller-data'])vm.runInContext(fs.readFileSync(new URL('../content/'+name+'.js',import.meta.url),'utf8'),context);
 return{requests,call:msg=>new Promise(resolve=>listener(msg,{id:'test'},resolve))};
}
test('monthly data preserves zeros, uses explicit source fields and expands category IDs to leaf IDs',async()=>{
 const f=fixture({item:{photo:'https://ir.ozone.ru/a.jpg',avgPrice:123.45,reviews:0,rating:0,link:'https://www.ozon.ru/product/12345/'},total:1000});
 const r=await f.call({type:'READ_TOP_PRODUCTS',company:'42',offset:0,category:'10'});assert.equal(r.ok,true);const row=r.data.items[0];
 assert.equal(row.sales,0);assert.equal(row.revenue,null);assert.equal(row.price,123.45);assert.equal(row.price_kind,'monthly_average');assert.equal(row.image,'https://ir.ozone.ru/a.jpg');assert.equal(row.review_count,0);assert.equal(row.rating,0);assert.equal(row.category,'住宅 / 收纳 / 收纳盒');assert.equal(row.category2,'收纳');assert.equal(row.weight_g,null);
 const body=JSON.parse(f.requests.find(r=>r.url.includes('data/v3')).options.body);assert.deepEqual(body.filter.categories,['30']);assert.equal(body.sort.key,'sum_gmv_desc');assert.equal(body.filter.sku,undefined);assert.equal(r.data.source_limited,true);assert.equal(r.data.has_more,false);assert.equal(JSON.stringify(r).includes('sc_company'),false);
 assert.equal((await f.call({type:'READ_TOP_PRODUCTS',company:'42',offset:1})).ok,false);
});
test('thousandth item is a capped source, not a complete global inventory',async()=>{
 const items=Array.from({length:50},(_,i)=>({sku:String(10000+i),name:'商品'}));const f=fixture({total:1000,offsetItems:items});
 const r=await f.call({type:'READ_TOP_PRODUCTS',company:'42',offset:950});assert.equal(r.data.has_more,false);assert.equal(r.data.source_limited,true);assert.equal(r.data.source_total,1000);
});
test('company changes and permission failures are rejected',async()=>{for(const options of [{switchCompany:true},{status:403}])assert.equal((await fixture(options).call({type:'READ_TOP_PRODUCTS',company:'42',offset:0})).ok,false);});
test('missing category directory keeps quick mode usable without inventing level two',async()=>{const f=fixture({treeStatus:403});const r=await f.call({type:'READ_TOP_PRODUCTS',company:'42',offset:0});assert.equal(r.ok,true);assert.equal(r.data.items[0].category2,'');assert.match(r.data.category_warning,/403/);assert.equal((await f.call({type:'READ_TOP_PRODUCTS',company:'42',offset:0,category:'10'})).ok,false);});
test('explicit ratings and unredeemed ratios are exported and copy eligibility is never invented',async()=>{
 const f=fixture({item:{rating:4.8,reviews:0,nullableRedemptionRate:92.5,attributes:[{key:'4497',value:'150'}]}});const r=await f.call({type:'READ_TOP_PRODUCTS',company:'42',offset:0});
 assert.equal(r.data.items[0].return_cancel_rate,7.5);assert.equal(r.data.items[0].weight_g,150);assert.equal(r.data.items[0].copyable,undefined);
});
