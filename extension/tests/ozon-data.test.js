import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import vm from 'node:vm';
import {parseHTML} from 'linkedom';
const context=vm.createContext({URL,Date,structuredClone});
for(const name of ['parser','ozon-data','enrichment'])vm.runInContext(fs.readFileSync(new URL('../content/'+name+'.js',import.meta.url),'utf8'),context);
const P=context.OzonERP,D=context.OzonERPData;
test('Ozon promotion title, original price and translated CNY do not replace product fields',()=>{
 const document=parseHTML(`<html><body><div data-index="0"><a href="/product/towel-6279062760/"><img src="/x.jpg"></a><div class="promotion-title">黑色星期五</div><div><s><span>201,04 ¥</span></s><span class="tsHeadline500Medium">77,56 ¥</span><span>-61%</span></div><a class="tile-hover-target" href="/product/towel-6279062760/"><span class="tsBody500Medium">纪念品和礼品 毛巾套装</span></a><div><span>4.9</span><span>29 评价</span></div></div></body></html>`).document;
 const item=P.pageProducts(document,'https://www.ozon.ru/category/')[0];
 assert.equal(item.title,'纪念品和礼品 毛巾套装');assert.equal(item.price,'77.56');assert.equal(item.detail.currency,'CNY');assert.equal(item.detail.metrics.rating,4.9);assert.equal(item.detail.metrics.review_count,29);assert.equal(item.detail.metrics.monthly_sales,undefined);
});
test('widget payload reads exact product, current price, gallery and rating; rejects mismatched SKU',()=>{
 const data={widgetStates:{'webProductHeading-1':JSON.stringify({title:'毛巾套装'}),'webPrice-2':{price:'77,56 ¥',originalPrice:'201,04 ¥'},'webReviewProductScore-3':{totalScore:'4.9',reviewsCount:29},'webGallery-4':{sku:6279062760,images:[{src:'https://img.example/a.jpg'}]},'webCharacteristics-5':{items:[{name:'Бренд',values:[{text:'без бренда'}]},{name:'Вес товара, г',values:[{text:'150'}]}]}}};
 const item=D.widgetProduct(data,'6279062760','https://www.ozon.ru/product/6279062760/');assert.equal(item.price,'77.56');assert.equal(item.currency,'CNY');assert.equal(item.metrics.weight_g,150);assert.equal(item.metrics.brand,'unbranded');assert.equal(item.metrics.review_count,29);
 assert.throws(()=>D.widgetProduct(data,'99999',''),/其他 SKU/);assert.throws(()=>D.widgetProduct({},'6279062760',''),/未返回/);
});
test('authorized monthly analysis is scoped to requested SKU and preserves null versus zero and RUB revenue',()=>{
 const data={items:[{sku:'12345',soldCount:64,soldSum:42500,drr:10.79,qtyViewPdp:6551,views:59400,convToCartPdp:6.59,brand:'без бренда',salesSchema:'FBS',nullableCreateDate:'2026-10-27T00:00:00Z',nullableRedemptionRate:93.7,category1:'住宅',category3:'礼品',attributes:[{key:'4497',value:'150'}],daysInPromo:0,discount:null},{sku:'23456',soldCount:999}]};
 const result=D.sellerMetrics(data,'12345',Date.parse('2026-11-24T00:00:00Z'));
 assert.equal(result.metrics.monthly_sales,64);assert.equal(result.metrics.monthly_revenue_currency,'RUB');assert.equal(result.metrics.promotion_days,0);assert.equal(result.metrics.promotion_discount_pct,undefined);assert.equal(result.metrics.return_cancel_pct,6.3);assert.equal(result.metrics.listing_days,28);assert.equal(result.metrics.weight_g,150);assert.equal(result.metrics.brand,'unbranded');assert.equal(result.metrics.card_click_pct,11.03);
 const missing=D.sellerMetrics(data,'34567');assert.deepEqual(Object.keys(missing.metrics),[]);assert.match(missing.error,/未返回/);
});
test('seller list prices retain currency and partial coverage never claims a total follower count',()=>{
 const result=D.sellerOffers({widgetStates:{'webSellerList-1':{sellers:[{price:{price:'25,77 ¥'}},{price:{cardPrice:{price:'234,39 ¥'}}}]}}});
 assert.equal(result.metrics.follower_min_price,25.77);assert.equal(result.metrics.follower_max_price_currency,'CNY');assert.equal(result.metrics.visible_seller_count,2);assert.equal(result.metrics.follower_count,undefined);assert.ok(D.sellerOffers({}).error);
});
test('seller totals require explicit count or complete pagination and never use a partial row count',()=>{
 const response=state=>D.sellerOffers({widgetStates:{'webSellerList-1':state}});
 const sellers=[{id:'1',price:{price:'25 ¥'}},{id:'2',price:{price:'30 ¥'}}];
 assert.equal(response({sellers,totalSellerCount:63}).metrics.follower_count,63);
 assert.equal(response({sellers,totalSellerCount:1}).metrics.follower_count,undefined);
 assert.equal(response({sellers,hasNext:false}).metrics.follower_count,2);
 assert.equal(response({sellers,hasNext:true}).metrics.follower_count,undefined);
});
test('live modal completeness marker yields distinct sellers instead of limiting to 25 displayed rows',()=>{
 const sellers=Array.from({length:71},(_,i)=>({id:String(5000000+i),sku:String(6000000+i),price:{price:'100 ₽'}}));
 const response={pageInfo:{url:'/modal/otherOffersFromSellers?product_id=6496725846&sort=date'},widgetStates:{'webSellerList-4723017-default-1':{sellers,limitShown:'25',isMoreButtonHidden:true,params:{limitCount:25,widgetMode:'modal'}}}};
 const result=D.sellerOffers(response,'6496725846');assert.equal(result.metrics.follower_count,71);assert.equal(result.coverage,'complete_seller_list');
 response.widgetStates['webSellerList-4723017-default-1'].sellers.push({...sellers[0],sku:'9999999'});
 assert.equal(D.sellerOffers(response,'6496725846').metrics.follower_count,71);
 response.pageInfo.url='/modal/otherOffersFromSellers?product_id=99999';assert.match(D.sellerOffers(response,'6496725846').error,/其他商品/);
});
test('incomplete or unidentified offer lists cannot become exact seller totals',()=>{
 const response=state=>({widgetStates:{'webSellerList-1':state}});
 const state={sellers:[{id:'1'},{id:'1'},{link:'/seller/2/'}],isMoreButtonHidden:true,params:{widgetMode:'modal'}};
 assert.equal(D.sellerOffers(response(state)).metrics.follower_count,2);
 assert.equal(D.sellerOffers(response({...state,sellers:[{name:'A'},{name:'A'}]})).metrics.follower_count,undefined);
 assert.equal(D.sellerOffers(response({...state,isMoreButtonHidden:false})).metrics.follower_count,undefined);
 assert.equal(D.sellerOffers(response({...state,hasNext:true})).metrics.follower_count,undefined);
 assert.equal(D.sellerOffers(response({...state,nextPage:'/modal/otherOffersFromSellers?product_id=12345&page=2'})).metrics.follower_count,undefined);
 assert.equal(D.sellerOffers(response({...state,params:{widgetMode:'inline'}})).metrics.follower_count,undefined);
});
test('monthly sales dynamics preserve negative and over-100 percentages and mark platform nulls',()=>{
 for(const value of [-69.3,465,0])assert.equal(D.sellerMetrics({items:[{sku:'12345',salesDynamics:value}]},'12345').metrics.turnover_pct,value);
 const metrics=D.sellerMetrics({items:[{sku:'12345',salesDynamics:null}]},'12345').metrics;
 assert.equal(metrics.turnover_pct,null);assert.equal(metrics.turnover_status,'not_provided');
});
test('enrichment merges actual fields, retains errors and never relabels a price with an unknown currency',()=>{
 const item={title:'旧标题',price:'77.56',errors:[],detail:{currency:'CNY',metrics:{rating:4.9}}};
 const result=P.mergeEnrichment(item,{title:'真标题',price:'1200',currency:'',metrics:{monthly_sales:64,monthly_revenue_currency:'RUB'},errors:['403'],sources:['seller-analytics'],at:'today'});
 assert.equal(result.title,'真标题');assert.equal(result.price,'77.56');assert.equal(result.detail.currency,'CNY');assert.equal(result.detail.metrics.rating,4.9);assert.equal(result.detail.metrics.monthly_sales,64);assert.equal(item.title,'旧标题');assert.equal(result.detail.enrichment_errors[0],'403');
});
test('new partial reads clear previously confirmed seller totals and unavailable dynamics',()=>{
 const item={detail:{metrics:{follower_count:120,turnover_pct:10}}};
 const fresh=P.mergeEnrichment(item,{metrics:{visible_seller_count:63,turnover_pct:null,turnover_status:'not_provided'},seller_coverage:'returned_sellers'});
 assert.equal(fresh.detail.metrics.follower_count,null);assert.equal(fresh.detail.metrics.turnover_pct,null);assert.equal(fresh.detail.metrics.visible_seller_count,63);
});

test('weight and dimensions use the exact analytics variant, never the first unrelated model',()=>{
 const data={items:[{variant_id:'999',attributes:[{key:'4497',value:'9999'}]},{variant_id:'42',attributes:[{key:'4497',value:'150'},{key:'9454',value:'200'},{key:'9455',value:'150'},{key:'9456',value:'50'}]}]};
 const result=D.variantMetrics(data,'42');assert.equal(result.metrics.weight_g,150);assert.equal(result.metrics.length_mm,200);assert.equal(result.metrics.width_mm,150);assert.equal(result.metrics.height_mm,50);
 assert.equal(D.variantMetrics(data,'123').metrics.weight_g,undefined);assert.match(D.variantMetrics(data,'123').error,/匹配/);
});
test('live December detail shape reads SKU-scoped JSON-LD brand/specifications and short rich text',()=>{
 const data={seo:{script:[{type:'application/ld+json',innerHTML:JSON.stringify({'@type':'Product',sku:'3595082047',brand:{name:'FAFA LIN'},additionalProperty:[{name:'商品重量，克',value:['480']},{name:'长度，毫米',value:['200']},{name:'宽度，毫米',value:['90']}]})}]},widgetStates:{'webProductHeading-3385933-default-1':JSON.stringify({title:'FAFA LIN 温室加热器'}),'webPrice-1':{price:'67,45 ¥',cardPrice:{price:'63,08 ¥'}},'webShortCharacteristics-1':{characteristics:[{title:{textRs:[{type:'text',content:'高度，毫米'}]},values:[{textRs:[{type:'text',content:'100'}]}]}]},'breadCrumbs-1':{breadcrumbs:[{title:'住宅和花园'},{title:'温室'}]}}};
 const item=D.widgetProduct(data,'3595082047','');assert.equal(item.metrics.brand_name,'FAFA LIN');assert.equal(item.metrics.weight_g,480);assert.equal(item.metrics.length_mm,200);assert.equal(item.metrics.width_mm,90);assert.equal(item.metrics.height_mm,100);assert.equal(item.metrics.category,'住宅和花园 / 温室');assert.equal(item.price,'63.08');assert.equal(item.currency,'CNY');
 data.seo.script[0].innerHTML=JSON.stringify({'@type':'Product',sku:'99999',brand:{name:'Wrong'},additionalProperty:[{name:'商品重量，克',value:['999']}]});assert.equal(D.widgetProduct(data,'3595082047','').metrics.weight_g,undefined);
});
test('product measurements convert explicit kg and cm units and retain their meaning',()=>{
 const data={widgetStates:{'webCharacteristics-2':{items:[{name:'Вес товара, кг',values:[{text:'1,5'}]},{name:'Длина упаковки, см',values:[{text:'35'}]},{name:'包装宽度，厘米',values:[{text:'12.5'}]},{name:'Высота, мм',values:[{text:'100'}]}]}}};
 const result=D.widgetProduct(data,'12345','https://www.ozon.ru/product/lamp-12345/');
 assert.equal(result.metrics.weight_g,1500);assert.equal(result.metrics.length_mm,350);assert.equal(result.metrics.width_mm,125);assert.equal(result.metrics.height_mm,100);
 assert.equal(result.metrics.weight_basis,'product');assert.equal(result.metrics.length_basis,'package');
});
test('unknown platform fulfillment has a status and mixed schemes remain explicit',()=>{
 assert.equal(D.sellerMetrics({items:[{sku:'12345',salesSchema:'-'}]},'12345').metrics.fulfillment_status,'not_provided');
 assert.equal(D.sellerMetrics({items:[{sku:'12345',salesSchema:'FBO, FBS'}]},'12345').metrics.fulfillment,'FBO / FBS');
 assert.equal(D.sellerMetrics({items:[{sku:'12345',salesSchema:'rfbs'}]},'12345').metrics.fulfillment,'rFBS');
});
