import test from 'node:test';
import assert from 'node:assert/strict';
import { parseHTML } from 'linkedom';
import fs from 'node:fs';
import vm from 'node:vm';
import { erpOrigin, ozonURL, nextMorning } from '../shared.js';
const source=fs.readFileSync(new URL('../content/parser.js',import.meta.url),'utf8');
const context=vm.createContext({URL,Date});vm.runInContext(source,context);const P=context.OzonERP;
const doc=body=>parseHTML('<html><head><title>商品详情</title></head><body>'+body+'</body></html>').document;
test('money respects decimal/group separators and rejects missing prices',()=>{
  for(const [raw,expected] of [['1 299,90 ₽','1299.90'],['1,299.90','1299.90'],['1.299,90 €','1299.90'],['299 ₽ 399 ₽','299'],['1299','1299'],['0','0']])assert.equal(P.price(raw),expected);
  assert.equal(P.price('价格待询'),null);assert.equal(P.price('1299.23.99'),null);
});

test('1688 keeps product title separate from supplier and captures SKU images and procurement prices',()=>{
 const {document}=parseHTML('<html><head><meta property="og:title" content="跨境不锈钢清洁刷厨房工具锅底去污钢丝刷"></head><body><h1>阳江市双洁制刷有限公司</h1><div class="price-text">¥8.50</div><div class="sku-row" data-sku-id="101"><img src="https://img.example/a.jpg"><span class="sku-name">三头带铲刀螺旋弹簧刷</span><span class="price">¥10.5</span><span>库存2739个</span></div></body></html>');
 const result=P.parseProduct(document,'https://detail.1688.com/offer/695240701862.html');
 assert.equal(result.title,'跨境不锈钢清洁刷厨房工具锅底去污钢丝刷');
 assert.equal(result.detail.skus[0].name,'三头带铲刀螺旋弹簧刷');assert.equal(result.detail.skus[0].price,'10.5');assert.equal(result.detail.skus[0].image,'https://img.example/a.jpg');
});

test('1688 excludes labelled decorations even when opaque URLs also appear in structured product images',()=>{
 const urls=Array.from({length:8},(_,i)=>`https://cbu01.example/opaque-${i}.jpg`);
 const ld={'@type':'Product',name:'工业级吹风机',image:[urls[1],urls[0],urls[2],{url:urls[3],image_type:'promotion_banner'},urls[4]],offers:{price:'68',priceCurrency:'CNY'}};
 const d=doc(`<script type="application/ld+json">${JSON.stringify(ld)}</script><div class="detail-gallery"><img src="${urls[0]}" alt="商品正面"><img src="${urls[1]}" alt="严选指数"><img src="${urls[2]}" class="gallery-badge"><img src="${urls[4]}" alt="电机材质与商品参数"><img src="${urls[5]}" title="资质证书"><img src="${urls[6]}" data-image-type="decoration"></div><div class="recommend-gallery"><img src="${urls[7]}"></div>`);
 const result=P.parseProduct(d,'https://detail.1688.com/offer/695240701862.html');
 assert.deepEqual(Array.from(result.detail.images),[urls[0],urls[4]]);
 assert.equal(result.cover_image,urls[0]);
});

test('1688 keeps genuine thumbnail photos and unknown product artwork while rejecting tiny source icons',()=>{
 const main='https://cbu01.example/product-a.jpg',detail='https://cbu01.example/product-b.jpg';
 const d=doc(`<h1>工业级吹风机</h1><div class="price-text">¥68</div><div class="detail-gallery"><img src="${main}" width="40" height="40" alt="带品牌印字的产品"><img src="${detail}" alt="产品尺寸及包装"><img id="tiny-source" src="https://cbu01.example/opaque-c.jpg"></div><footer><div class="gallery"><img src="${main}"></div></footer>`);
 Object.assign(d.querySelector('#tiny-source'),{naturalWidth:32,naturalHeight:32});
 const result=P.parseProduct(d,'https://detail.1688.com/offer/695240701862.html');
 assert.deepEqual(Array.from(result.detail.images),[main,detail]);
});
test('structured product data across eight documented platforms',()=>{
  const sites=[['https://detail.1688.com/offer/123456.html','1688','123456'],['https://item.taobao.com/item.htm?id=123456','taobao','123456'],['https://detail.tmall.com/item.htm?id=123456','tmall','123456'],['https://mobile.yangkeduo.com/goods.html?goods_id=123456','pdd','123456'],['https://item.jd.com/123456.html','jd','123456'],['https://www.aliexpress.com/item/123456.html','aliexpress','123456'],['https://www.amazon.com/dp/B012345678','amazon','B012345678'],['https://www.ozon.ru/product/tovar-123456/','ozon','123456']];
  for(const [url,platform,id] of sites){const d=doc(`<script type="application/ld+json">${JSON.stringify({'@graph':[{'@type':'Product',name:'测试商品',image:['https://images.example/a.jpg'],offers:{price:'1299.91',priceCurrency:'RUB'}}]})}</script><dl><dt>材质</dt><dd>棉</dd></dl>`);const result=P.parseProduct(d,url);assert.equal(result.platform,platform);assert.equal(result.item_id,id);assert.equal(result.price,'1299.91');assert.equal(result.detail.attributes['材质'],'棉');assert.equal(result.detail.images.length,1);assert.equal(result.errors.length,0);}
});
test('1688 and Pinduoduo detail pages expose the source platform and current price for collection',()=>{
 const cases=[
  ['https://detail.1688.com/offer/778425835093.html?spm=collector','1688','778425835093','<h1 class="d-title">定制跨境专供多功能长柄杯刷</h1><div class="price-text">¥1.70</div><meta property="og:image" content="https://img.example/brush.jpg">'],
  ['https://mobile.yangkeduo.com/goods.html?goods_id=962151955433','pdd','962151955433','<h1 class="goodsName">适用于 Eclipse Cross 汽车挡泥板</h1><div class="groupPrice">大促价 ¥14.85</div><meta property="og:image" content="https://img.example/mudguard.jpg">'],
 ];
 for(const [url,platform,id,body] of cases){const item=P.pageProducts(doc('<meta property="og:type" content="product">'+body),url)[0];assert.equal(item.platform,platform);assert.equal(item.item_id,id);assert.notEqual(item.price,'0');assert.equal(item.detail.currency,'CNY');assert.equal(item.errors.length,0);assert.ok(item.cover_image.startsWith('https://img.example/'));}
});
test('1688 and Pinduoduo price parsing tolerates generated class names and ignores strike-through prices',()=>{
 const cases=[
  ['https://detail.1688.com/offer/778425835093.html','<h1>杯刷</h1><div class="price--currentPrice__4Q9">¥1.70</div><del class="price--original__ab1">¥2.50</del>','1.70'],
  ['https://mobile.yangkeduo.com/goods.html?goods_id=962151955433','<h1>挡泥板</h1><div class="goodsPrice__x"><span>¥14.85</span><del>¥29.90</del></div>','14.85'],
 ];
 for(const [url,body,expected] of cases){const item=P.pageProducts(doc('<meta property="og:type" content="product">'+body),url)[0];assert.equal(item.price,expected);assert.equal(item.errors.some(e=>e.field==='title'||e.field==='price'),false);}
});
test('PDD reads current goods hydration without executing scripts or borrowing recommendation data',()=>{
 const url='https://mobile.yangkeduo.com/goods.html?goods_id=962151955433';
 const goods={goodsID:962151955433,goodsName:'适用于 Eclipse Cross 2018 2019 2020 三菱挡泥板',minGroupPrice:1485,goodsDesc:'四片装挡泥板，附安装螺丝',gallery:[{url:'https://img.pddpic.com/goods/main.jpg'},{url:'//img.pddpic.com/goods/side.jpg'}],detailGallery:[{url:'https://img.pddpic.com/goods/detail.jpg'}],goodsProperty:[{key:'材质',values:['塑料']},{key:'适用车型',values:['Eclipse Cross']}],sku:[{skuID:123456,specs:[{spec_key:'颜色',spec_value:'黑色四片装'}],groupPrice:1485,thumbUrl:'https://img.pddpic.com/goods/sku.jpg'}]};
 const d=doc('<meta property="og:title" content="拼多多商城"><meta property="og:image" content="https://pddpic.com/static/pdd-logo.png"><script>window.rawData = '+JSON.stringify({store:{initDataObj:{goods,recommendations:[{goodsID:'222',goodsName:'错误推荐',gallery:[{url:'https://img.pddpic.com/wrong.jpg'}]}]}}})+'; throw new Error("MUST NOT EXECUTE");</script>');
 const result=P.pageProducts(d,url)[0];assert.equal(result.title,goods.goodsName);assert.equal(result.price,'14.85');
 assert.deepEqual(Array.from(result.detail.images),['https://img.pddpic.com/goods/main.jpg','https://img.pddpic.com/goods/side.jpg']);
 assert.equal(result.cover_image,result.detail.images[0]);assert.equal(result.detail.description,goods.goodsDesc);
 assert.equal(result.detail.attributes['材质'],'塑料');assert.equal(result.detail.skus[0].name,'黑色四片装');assert.equal(result.detail.skus[0].price,'14.85');
 assert.equal(result.detail.skus[0].image,'https://img.pddpic.com/goods/sku.jpg');assert.equal(result.detail.detail_images[0],'https://img.pddpic.com/goods/detail.jpg');assert.equal(result.errors.length,0);
});
test('PDD product collection excludes explicitly unrelated logos, QR codes and promotion artwork',()=>{
 const url='https://mobile.yangkeduo.com/goods.html?goods_id=962151955433';
 const goods={goodsID:962151955433,goodsName:'家用宠物吹水机',minGroupPrice:6800,gallery:[
  {url:'https://img.pddpic.com/goods/product-main.jpg',width:900,height:900},
  {url:'https://img.pddpic.com/static/shop-logo.png',width:600,height:600},
  {url:'https://img.pddpic.com/goods/qr-code.png',width:600,height:600},
  {url:'https://img.pddpic.com/goods/merchant-artwork.jpg',image_type:'promotion_banner'},
  {url:'https://img.pddpic.com/goods/side.webp',width:800,height:800,alt:'商品侧面'}
 ]};
 const item=P.parseProduct(doc('<script type="application/json">'+JSON.stringify({store:{initDataObj:{goods}}})+'</script>'),url);
 assert.deepEqual(Array.from(item.detail.images),['https://img.pddpic.com/goods/product-main.jpg','https://img.pddpic.com/goods/side.webp']);
 assert.equal(item.cover_image,item.detail.images[0]);
});
test('PDD hydration is ID scoped, handles snake case JSON, and rejects executable object literals',()=>{
 const url='https://mobile.yangkeduo.com/goods.html?goods_id=962151955433';
 const goods={goods_id:'962151955433',goods_name:'挡泥板套装',min_group_price:1485,goods_gallery:[{image_url:'https://img.pddpic.com/goods/main.jpg'}],goods_property:[{name:'材质',value:'塑料'}]};
 const d=doc('<script id="__NEXT_DATA__" type="application/json">'+JSON.stringify({props:{pageProps:{goods}}})+'</script>');
 assert.equal(P.parseProduct(d,url).title,'挡泥板套装');assert.equal(P.parseProduct(d,url).detail.attributes['材质'],'塑料');
 const other=doc('<meta property="og:title" content="拼多多商城"><script>window.rawData='+JSON.stringify({goods:{...goods,goods_id:'999'}})+'</script>');
 assert.equal(P.parseProduct(other,url).title,'');assert.equal(P.parseProduct(other,url).detail.images.length,0);
 const executable=doc('<meta property="og:title" content="拼多多商城"><script>window.rawData={goodsID:962151955433,goodsName:(()=>{throw 1})()};</script>');
 assert.equal(P.parseProduct(executable,url).title,'');
});
test('PDD reads visible lazy gallery and real document title instead of platform share defaults',()=>{
 const d=doc('<meta property="og:title" content="拼多多商城"><meta property="og:image" content="https://pddpic.com/static/pdd-logo.png"><div class="goods-gallery"><img src="data:image/gif;base64,abc" data-src="//img.pddpic.com/goods/main.webp"><img data-original="https://img.pddpic.com/goods/side.jpg"></div><div class="goodsPrice">¥14.85</div>');
 d.title='适用于 Eclipse Cross 三菱挡泥板 - 拼多多';
 const result=P.parseProduct(d,'https://mobile.yangkeduo.com/goods.html?goods_id=962151955433');
 assert.equal(result.title,'适用于 Eclipse Cross 三菱挡泥板');assert.equal(result.detail.images.length,2);assert.match(result.cover_image,/main.webp/);
 const empty=P.parseProduct(doc('<meta property="og:title" content="拼多多商城"><meta property="og:image" content="https://pddpic.com/static/share.png"><div class="goodsPrice">¥14.85</div>'),'https://mobile.yangkeduo.com/goods.html?goods_id=962151955433');
 assert.equal(empty.title,'');assert.equal(empty.cover_image,'');assert.ok(empty.errors.some(e=>e.field==='title'));assert.ok(empty.errors.some(e=>e.field==='image'));
});
test('selector config overrides builtins without evaluating executable fields',()=>{
  const d=doc('<h1>旧标题</h1><div id="custom">新标题</div><span id="cost">199,50 ₽</span>');
  const result=P.parseProduct(d,'https://www.ozon.ru/product/12345/',[{enabled:true,platform:'ozon',fields:{title:'#custom',price:'#cost',script:'throw Error("should not run")'}}]);
  assert.equal(result.title,'新标题');assert.equal(result.price,'199.50');
  const missing=P.parseProduct(doc('<h1>只有标题</h1>'),'https://www.ozon.ru/product/12345/');
  assert.equal(missing.errors[0].field,'price');assert.equal(missing.errors[0].error,'selector_miss');
  assert.throws(()=>P.parseProduct(doc('<div id="captcha"></div>'),'https://www.ozon.ru/product/12345/'),/验证码/);
});
test('only visible captcha nodes block parsing, including later visible matches',()=>{
 const url='https://mobile.yangkeduo.com/goods.html?goods_id=962151955433';
 for(const hidden of ['hidden','aria-hidden="true"','style="display:none"','style="visibility:hidden"']){
  const d=doc(`<h1>挡泥板</h1><div class="groupPrice">¥14.85</div><div ${hidden}><iframe src="https://example.test/captcha"></iframe></div>`);
  assert.equal(P.blocked(d,url),'');assert.equal(P.parseProduct(d,url).price,'14.85');
  d.body.insertAdjacentHTML('beforeend','<div id="captcha">请完成验证</div>');
  assert.match(P.blocked(d,url),/验证码/);
 }
 const titled=doc('<title>Captcha</title>');titled.title='Captcha';assert.match(P.blocked(titled,url),/验证码/);
});
test('image results deduplicate cards and never infer a successful empty list',()=>{
  const d=doc('<div data-widget="searchResultsV2"><article data-index="0"><a href="/product/title-12345/">A title</a><a href="/product/title-12345/">duplicate</a><div class="price">299 ₽</div><img src="https://images.example/a.jpg"></article></div>');
  const rows=P.searchResults(d,'https://www.ozon.ru/search-by-image/');assert.equal(rows.length,1);assert.equal(rows[0].item_id,'12345');assert.equal(rows[0].price,'299');
  assert.throws(()=>P.searchResults(doc(''), 'https://www.ozon.ru/search-by-image/'),/selector_miss/);
});
test('normal Ozon catalog pages collect cards without requiring a detail URL',()=>{
 const d=doc('<h1>Товары из-за рубежа</h1><div data-widget="searchResultsV2"><div data-index="0"><a href="/product/lamp-12345/?utm_source=test"><img src="/lamp.jpg" alt="台灯"></a><a href="/product/lamp-12345/">台灯</a><span class="price">299 ₽</span></div><div data-index="1"><a href="/product/chair-23456/"><img src="/chair.jpg" alt="椅子"></a><span class="price">1 299 ₽</span></div></div>');
 const rows=P.pageProducts(d,'https://www.ozon.ru/category/');assert.equal(rows.length,2);assert.equal(rows[0].title,'台灯');assert.equal(rows[0].price,'299');assert.equal(rows[1].price,'1299');assert.equal(rows[0].url,'https://www.ozon.ru/product/lamp-12345/');
});
test('independent shop ItemList products keep separate prices images and currency',()=>{
 const products=[{name:'Desk',url:'/products/desk',image:'/desk.jpg',offers:{price:'99.50',priceCurrency:'USD'}},{name:'Chair',url:'/products/chair',image:'/chair.jpg',offers:{price:'49',priceCurrency:'EUR'}}].map(p=>({'@type':'ListItem',item:{'@type':'Product',...p}}));
 const rows=P.pageProducts(doc(`<script type="application/ld+json">${JSON.stringify({'@type':'ItemList',itemListElement:products})}</script>`),'https://shop.example/collections/all');
 assert.equal(rows.length,2);assert.equal(rows[0].platform,'other');assert.match(rows[0].item_id,/^url-/);assert.equal(rows[0].price,'99.50');assert.equal(rows[1].detail.currency,'EUR');assert.equal(rows[1].cover_image,'https://shop.example/chair.jpg');
});
test('generic cards and microdata work on HTTP shops and report missing prices',()=>{
 const d=doc('<div class="product-card"><a href="/products/red-shoe"><img src="/shoe.jpg" alt="Red shoe"></a><span class="price">$ 29.99</span></div><div itemscope itemtype="https://schema.org/Product"><a href="/products/blue-shoe"><img src="/blue.jpg" alt="Blue shoe"></a></div>');
 const rows=P.pageProducts(d,'http://shop.example/shop');assert.equal(rows.length,2);assert.equal(rows[0].price,'29.99');assert.equal(rows[0].detail.currency,'USD');assert.equal(rows[1].errors[0].field,'price');assert.equal(rows[1].detail.currency,'');
});
test('empty nonproduct pages fail and hidden cards are excluded; lists stop at 100',()=>{
 assert.throws(()=>P.pageProducts(doc('<h1>News</h1><a href="/about">About us</a>'),'https://example.org/'),/未识别到商品/);
 const card=(n,attrs='')=>`<article ${attrs}><a href="/product/item-${n}/"><img src="/x.jpg" alt="商品 ${n}"></a><span class="price">10 ₽</span></article>`;
 const rows=P.pageProducts(doc(card(9999,'hidden')+Array.from({length:110},(_,i)=>card(10000+i)).join('')),'https://www.ozon.ru/category/a/');assert.equal(rows.length,100);assert.equal(rows[0].item_id,'10000');
});
test('slug detail Product and microdata produce stable URL IDs and do not require numeric IDs',()=>{
 const d=doc('<h1>Handmade bowl</h1><meta property="og:type" content="product"><meta property="product:price:amount" content="24.50"><meta property="og:image" content="/bowl.jpg">');
 const rows=P.pageProducts(d,'https://craft.example/products/handmade-bowl?utm_source=x');assert.equal(rows.length,1);assert.equal(rows[0].title,'Handmade bowl');assert.equal(rows[0].price,'24.50');assert.equal(rows[0].item_id,P.identity('https://craft.example/products/handmade-bowl'));
});
test('metrics extraction keeps each card isolated and converts only explicit known units',()=>{
 const d=doc('<article data-monthly-sales="12" data-fulfillment="FBS"><a href="/product/lamp-12345/"><img src="/a.jpg" alt="灯"></a><span class="price">299 ₽</span><dl><dt>重量</dt><dd>0.8 kg</dd></dl><dl><dt>品牌</dt><dd>无品牌</dd></dl><dl><dt>跟卖人数</dt><dd>5</dd></dl></article><article><a href="/product/chair-23456/"><img src="/b.jpg" alt="椅子"></a><span class="price">500 ₽</span></article>');
 const rows=P.pageProducts(d,'https://www.ozon.ru/category/');assert.equal(rows[0].detail.metrics.monthly_sales,12);assert.equal(rows[0].detail.metrics.weight_g,800);assert.equal(rows[0].detail.metrics.brand,'unbranded');assert.equal(rows[0].detail.metrics.fulfillment,'FBS');assert.equal(rows[0].detail.metrics.follower_count,5);assert.equal(rows[1].detail.metrics.weight_g,undefined);assert.equal(rows[1].detail.metrics.monthly_sales,undefined);
 const ld=doc('<script type="application/ld+json">{"@type":"Product","name":"Lamp","brand":{"name":"Brand X"},"aggregateRating":{"ratingValue":"4.8"},"weight":{"value":2,"unitCode":"KGM"},"offers":{"price":42,"priceCurrency":"USD"}}</script>');const item=P.parseProduct(ld,'https://shop.example/products/lamp');assert.equal(item.detail.metrics.rating,4.8);assert.equal(item.detail.metrics.weight_g,2000);assert.equal(item.detail.metrics.brand,'branded');
});
test('patrol extracts visible prices and distinguishes current-seller-only coverage',()=>{
  const d=doc('<div data-widget="webSellerList"><div data-widget="webSellerListItem"><a href="/seller/a-11/">A</a><span>1 299 ₽</span></div><div data-widget="webSellerListItem"><a href="/seller/b-12/">B</a><span>1 450 ₽</span></div></div>');
  const result=P.patrol(d,'https://www.ozon.ru/product/title-12345/');assert.equal(result.count,2);assert.equal(result.min_price,'1299');assert.equal(result.max_price,'1450');assert.equal(result.coverage,'visible_sellers');
  assert.throws(()=>P.patrol(doc('<h1>No sellers</h1>'),'https://www.ozon.ru/product/12345/'),/selector_miss/);
});
test('settings rejects credentials, remote HTTP and invalid SKU routes',()=>{
  assert.equal(erpOrigin('https://erp.example/'),'https://erp.example');assert.equal(erpOrigin('http://127.0.0.1:8080'),'http://127.0.0.1:8080');
  for(const value of ['http://erp.example','https://user:pass@erp.example','javascript:alert(1)','https://erp.example/admin'])assert.throws(()=>erpOrigin(value));
  assert.throws(()=>ozonURL('../seller/'));const now=new Date(2026,10,21,15);const next=new Date(nextMorning(now));assert.equal(next.getDate(),22);assert.equal(next.getHours(),10);
});
