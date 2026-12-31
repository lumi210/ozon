(() => {
  const P=globalThis.OzonERP;if(!P)return;
  const number=v=>{if(v==null||v==='')return null;if(typeof v==='number')return Number.isFinite(v)?v:null;const text=String(v).trim(),n=P.price(text.replace(/^-/,''));return n===null?null:Number(n)*(text.startsWith('-')?-1:1);};
  function measurement(label,raw){
    const name=String(label||'').trim().toLowerCase().replace(/[，：]/g,',').replace(/\s+/g,' ');
    const amount=String(raw||'').trim().match(/^([0-9]+(?:[.,][0-9]+)?)\s*(kg|кг|千克|公斤|g|г|克|mm|мм|毫米|cm|см|厘米)?$/i);
    if(!amount)return null;
    const weight=/^(?:вес(?: товара| с упаковкой)?|(?:商品|产品|包装|含包装)?重量)(?:,|\s|$)/.test(name);
    const key=weight?'weight_g':/^(?:длина(?: упаковки)?|(?:包装)?长[度]?)(?:,|\s|$)/.test(name)?'length_mm':/^(?:ширина(?: упаковки)?|(?:包装)?宽[度]?)(?:,|\s|$)/.test(name)?'width_mm':/^(?:высота(?: упаковки)?|(?:包装)?高[度]?)(?:,|\s|$)/.test(name)?'height_mm':'';
    if(!key)return null;
    const unit=(amount[2]||name.match(/(?:,|\s)(kg|кг|千克|公斤|g|г|克|mm|мм|毫米|cm|см|厘米)$/i)?.[1]||'').toLowerCase();
    const factor=weight?({kg:1000,кг:1000,千克:1000,公斤:1000,g:1,г:1,克:1}[unit]):({mm:1,мм:1,毫米:1,cm:10,см:10,厘米:10}[unit]);
    const value=Number(amount[1].replace(',','.'))*factor;if(!Number.isFinite(value)||value<=0)return null;
    return {key,value,basis:/упаков|包装/.test(name)?'package':'product'};
  }
  function assignMeasurement(metrics,entry){if(!entry)return;const basisKey=entry.key==='weight_g'?'weight_basis':entry.key.replace('_mm','_basis');if(metrics[basisKey]==='package'&&entry.basis!=='package')return;metrics[entry.key]=entry.value;metrics[basisKey]=entry.basis;}
  function normalizedFulfillment(value){
    const raw=String(value||'').trim().toUpperCase();
    const parts=raw.split(/[,/;|+\s]+/).filter(Boolean);
    if(!parts.length||parts.some(p=>!['FBO','FBS','RFBS','REALFBS'].includes(p)))return null;
    return [...new Set(parts.map(p=>p==='RFBS'||p==='REALFBS'?'rFBS':p))].join(' / ');
  }
  function sellerMetrics(data,sku,now=Date.now()) {
    const items=Array.isArray(data?.items)?data.items:[];
    const item=items.find(x=>String(x.sku??x.id??'')===String(sku));
    if(!item)return {metrics:{},error:'卖家分析未返回该 SKU；请检查当前公司、分析权限或商品覆盖范围'};
    const metrics={},map={soldCount:'monthly_sales',soldSum:'monthly_revenue',salesDynamics:'turnover_pct',drr:'ad_cost_pct',daysInPromo:'promotion_days',discount:'promotion_discount_pct',promoRevenueShare:'promotion_conversion_pct',daysWithTrafarets:'paid_promotion_days',qtyViewPdp:'card_views',convToCartPdp:'card_cart_pct',sessionCountSearch:'search_views',convToCartSearch:'search_cart_pct',convViewToOrder:'exposure_conversion_pct',rating:'rating'};
    for(const [source,target] of Object.entries(map)){const n=number(item[source]);if(n!==null)metrics[target]=n;}
    // A missing comparison base is a platform null, not zero growth. Keep an
    // explicit null so a fresh read cannot leave a previous value on the card.
    metrics.turnover_pct=number(item.salesDynamics);
    metrics.turnover_status=metrics.turnover_pct===null?'not_provided':'available';
    if(metrics.monthly_revenue!=null)metrics.monthly_revenue_currency='RUB';
    if(typeof item.brand==='string'&&item.brand.trim()){metrics.brand_name=item.brand.slice(0,200);metrics.brand=/^(без бренда|无品牌|no brand|unbranded)$/i.test(item.brand.trim())?'unbranded':'branded';}
    const category=[item.category1,item.category2,item.category3].filter(x=>typeof x==='string'&&x);if(category.length)metrics.category=category.join(' / ').slice(0,500);
    metrics.fulfillment=normalizedFulfillment(item.salesSchema);
    metrics.fulfillment_status=metrics.fulfillment?'available':'not_provided';
    const date=Date.parse(item.nullableCreateDate);if(Number.isFinite(date)&&date<=now){metrics.listing_date=new Date(date).toISOString().slice(0,10);metrics.listing_days=Math.floor((now-date)/86400000);}
    const redemption=number(item.nullableRedemptionRate);if(redemption!==null&&redemption>=0&&redemption<=100)metrics.return_cancel_pct=Math.round((100-redemption)*100)/100;
    const views=number(item.views);if(views>0&&metrics.card_views!=null)metrics.card_click_pct=Math.round(metrics.card_views/views*10000)/100;
    for(const attr of Array.isArray(item.attributes)?item.attributes:[]){const key={'4497':'weight_g','9454':'length_mm','9455':'width_mm','9456':'height_mm'}[String(attr.key)],n=number(attr.value);if(key&&n!==null&&n>0)metrics[key]=n;}
    return {metrics,source:'seller-analytics',period:'monthly'};
  }
  function variantMetrics(data,variantId) {
    const item=(Array.isArray(data?.items)?data.items:[]).find(x=>String(x.variant_id??'')===String(variantId));
    if(!item)return {metrics:{},error:'商品规格未返回匹配的型号，重量暂不可用'};
    const metrics={};
    for(const attr of Array.isArray(item.attributes)?item.attributes:[]){const key={'4497':'weight_g','9454':'length_mm','9455':'width_mm','9456':'height_mm'}[String(attr.key)],n=number(attr.value);if(key&&n>0)metrics[key]=n;}
    return {metrics,source:'seller-variant'};
  }
  function widgetProduct(data,sku,url) {
    if(!data?.widgetStates||typeof data.widgetStates!=='object')throw Error('商品数据接口未返回商品内容，可能需要登录或完成验证码');
    if(data.pageInfo?.url){try{const u=new URL(data.pageInfo.url,'https://www.ozon.ru');const id=P.itemID(u.href);if(id&&id!==String(sku))throw Error('商品接口返回了其他 SKU，已停止合并');}catch(error){throw Error(error.message);}}
    const widget=prefix=>{const key=Object.keys(data.widgetStates).find(k=>k===prefix||k.startsWith(prefix+'-'));try{const v=data.widgetStates[key];return typeof v==='string'?JSON.parse(v):v||{};}catch{return {};}};
    const heading=widget('webProductHeading'),cost=widget('webPrice'),score=widget('webReviewProductScore'),gallery=widget('webGallery');
    if(gallery.sku!=null&&String(gallery.sku)!==String(sku))throw Error('商品接口返回了其他 SKU，已停止合并');
    const raw=cost.cardPrice||cost.price,amount=P.price(typeof raw==='object'?raw?.price:raw),metrics={};
    for(const [key,v] of [['rating',score.totalScore],['review_count',score.reviewsCount]]){const n=number(v);if(n!==null)metrics[key]=n;}
    const images=[gallery.coverImage,...(Array.isArray(gallery.images)?gallery.images.map(x=>typeof x==='string'?x:x.src):[])].filter(x=>typeof x==='string'&&/^https?:\/\//.test(x)).slice(0,30);
    // Product characteristics are exact labels, not arbitrary numeric JSON keys.
    const richText=value=>typeof value==='string'?value:Array.isArray(value)?value.map(richText).join(''):value&&typeof value==='object'?richText(value.text||value.textRs||value.content||value.value||''):'';
    const walk=(node,depth=0)=>{if(!node||typeof node!=='object'||depth>7)return;if(Array.isArray(node)){node.slice(0,100).forEach(x=>walk(x,depth+1));return;}
      const label=richText(node.name||node.title||''),values=Array.isArray(node.values)?node.values:Array.isArray(node.value)?node.value:node.value!=null?[node.value]:[];
      const text=values.map(richText).join(' ');
      if(/^(Бренд|品牌)$/.test(label)&&text){metrics.brand_name=text.slice(0,200);metrics.brand=/^(без бренда|无品牌|no brand)$/i.test(text)?'unbranded':'branded';}
      assignMeasurement(metrics,measurement(label,text));
      Object.values(node).forEach(x=>{if(x&&typeof x==='object')walk(x,depth+1);});};
    // Current first-page payload carries specifications in JSON-LD and short
    // characteristics, even when the full webCharacteristics widget is absent.
    for(const script of Array.isArray(data.seo?.script)?data.seo.script:[]){
      if(script.type!=='application/ld+json'||typeof script.innerHTML!=='string')continue;
      let product;try{product=JSON.parse(script.innerHTML);}catch{continue;}
      if(product?.['@type']!=='Product'||String(product.sku)!==String(sku))continue;
      const brand=richText(product.brand?.name||product.brand);
      if(brand){metrics.brand_name=brand.slice(0,200);metrics.brand=/^(без бренда|无品牌|no brand|unbranded)$/i.test(brand)?'unbranded':'branded';}
      walk(product.additionalProperty);
    }
    walk(widget('webShortCharacteristics'));walk(widget('webCharacteristics'));
    const crumbs=widget('breadCrumbs').breadcrumbs;
    if(Array.isArray(crumbs)){const names=crumbs.map(x=>richText(x.text||x.title||x.name)).filter(Boolean);if(names.length)metrics.category=names.join(' / ').slice(0,500);}
    return {item_id:String(sku),url,title:typeof heading.title==='string'?heading.title.slice(0,500):'',price:amount,currency:P.currencyOf(typeof raw==='object'?raw.price:raw),images:[...new Set(images)],metrics};
  }
  function sellerOffers(data,sku) {
    if(sku&&data?.pageInfo?.url){try{const id=new URL(data.pageInfo.url,'https://www.ozon.ru').searchParams.get('product_id');if(id&&id!==String(sku))return {metrics:{},error:'卖家列表属于其他商品，已停止合并'};}catch{return {metrics:{},error:'卖家列表商品地址无效'};}}
    const key=Object.keys(data?.widgetStates||{}).find(k=>k.startsWith('webSellerList-'));if(!key)return {metrics:{},error:'卖家列表未返回，未将空响应当作零跟卖'};
    let state;try{state=typeof data.widgetStates[key]==='string'?JSON.parse(data.widgetStates[key]):data.widgetStates[key];}catch{return {metrics:{},error:'卖家列表格式无效'};}
    if(!Array.isArray(state?.sellers))return {metrics:{},error:'卖家列表为空，未确认完整覆盖范围'};
    const observed=state.sellers.length;
    const sellerKeys=state.sellers.map(s=>{const id=String(s?.id??s?.sellerId??'');if(/^\d+$/.test(id))return id;try{const link=new URL(s?.link,'https://www.ozon.ru');return /(?:^|\.)ozon\.(?:ru|kz|by)$/.test(link.hostname)?link.pathname.match(/^\/seller\/(?:[^/]*-)?(\d+)\/?$/)?.[1]||'':'';}catch{return '';}});
    const allIdentified=sellerKeys.every(Boolean),unique=[...new Set(sellerKeys.filter(Boolean))];
    const nextPage=state.nextPage||state.pagination?.nextPage||data.nextPage||'';
    const total=[state.totalSellerCount,state.totalSellers,state.sellersCount].map(number).find(n=>n!==null&&Number.isSafeInteger(n)&&n>=observed);
    // The current modal returns the whole sellers array but initially displays
    // only limitShown=25. isMoreButtonHidden is its actual terminal marker.
    const complete=!nextPage&&state.hasNext!==true&&state.pagination?.hasNext!==true&&(state.hasNext===false||state.pagination?.hasNext===false||(state.params?.widgetMode==='modal'&&state.isMoreButtonHidden===true));
    if(!observed&&total!==0&&!complete)return {metrics:{},error:'卖家列表为空，未确认完整覆盖范围'};
    const prices=state.sellers.map(s=>s.price?.cardPrice?.price||s.price?.price||s.price?.cardPrice).filter(x=>typeof x==='string'),currencies=new Set(prices.map(p=>P.currencyOf(p)).filter(Boolean));
    const values=prices.map(P.price).filter(x=>x!==null).map(Number),metrics={};
    // This endpoint can paginate. Expose the number actually returned with coverage.
    metrics.visible_seller_count=allIdentified?unique.length:observed;
    if(total!==undefined||complete&&allIdentified)metrics.follower_count=total??unique.length;
    if(values.length&&values.length===state.sellers.length&&currencies.size===1){metrics.follower_min_price=Math.min(...values);metrics.follower_max_price=Math.max(...values);metrics.follower_min_price_currency=[...currencies][0];metrics.follower_max_price_currency=[...currencies][0];}
    return {metrics,coverage:total!==undefined?'total_reported':complete&&allIdentified?'complete_seller_list':'returned_sellers',seller_keys:unique,all_identified:allIdentified,complete,next_page:typeof nextPage==='string'?nextPage:''};
  }
  // 商品透视：把卖家后台「我的商品销售」响应映射为 ERP 指标。
  // 别名覆盖英文/俄文后台可能出现的字段名；未识别的指标不猜测，保持未提供。
  const EYE_ALIASES={
    ordered_amount:['soldSum','sold_sum','orderedAmount','ordered_amount','revenue','gmv','sumGmv','sum_gmv'],
    ordered_amount_min:['soldSumMinPrice','soldSumMin','orderedAmountMin','ordered_amount_min','gmvMinPrice','sumGmvMinPrice'],
    gmv_share:['gmvShare','gmv_share','shareInGmv','share_in_gmv','share'],
    abc:['abc','abcCategory','abc_category','abcGroup','abc_group'],
    total_views:['views','qtyView','qty_view','totalViews','total_views','viewCount'],
    view_ctr:['convViewToClick','conv_view_to_click','ctr','clickRate','click_rate'],
    search_position:['positionCategory','position_category','searchPosition','search_position','positionSearch','position_search','avgPosition','avg_position'],
    search_views:['qtyViewSearch','qty_view_search','hitsViewSearch','hits_view_search','searchViews','search_views','sessionCountSearch','session_count_search'],
    search_cart_rate:['convToCartSearch','conv_to_cart_search','searchCartRate','search_cart_rate','convSearchToCart'],
    search_cart_count:['qtySearchToCart','qty_search_to_cart','searchCartCount','search_cart_count','qtyCartSearch'],
    search_card_rate:['convSearchToCard','conv_search_to_card','searchCardRate','search_card_rate','convViewToCardSearch'],
    card_views:['qtyViewPdp','qty_view_pdp','hitsViewPdp','hits_view_pdp','cardViews','card_views','pdpViews'],
    card_cart_rate:['convToCartPdp','conv_to_cart_pdp','conv_tocart_pdp','cardCartRate','card_cart_rate','convPdpToCart'],
    canceled_qty:['canceledQty','canceled_qty','cancelledQty','canceledCount','cancelledCount','canceled_count','qtyCanceled','qtyCancelled','qty_canceled','cancellations','cancels'],
    returned_qty:['returnedQty','returned_qty','returnedCount','returned_count','qtyReturned','qty_returned','returns'],
    cart_count:['qtyCart','qty_cart','cartCount','cart_count','qtyAddToCart'],
    ordered_qty:['soldCount','sold_count','orderedQty','ordered_qty','qtyOrdered'],
    conversion_rate:['convViewToOrder','conv_view_to_order','conversionRate','conversion_rate'],
    rating:['rating','ratingValue'],
  };
  const EYE_TEXT={title:['name','title','itemName','item_name'],image:['image','imageUrl','image_url','primaryImage'],brand:['brand','brandName'],offer_id:['offerId','offer_id','sellerSku'],fulfillment:['salesSchema','sales_schema','fulfillment','scheme'],suggestion:['recommendation','suggestion','advice','recommendationText']};
  const eyeFunnel={search_position:'搜索与目录位置',search_views:'搜索与目录展示',card_views:'商品卡访问量',card_cart_rate:'卡片加购率',canceled_qty:'已取消商品',returned_qty:'已退货商品'};
  const eyeValue=v=>{
    if(v && typeof v==='object' && !Array.isArray(v)){
      if(v.locked||v.hidden||v.masked||v.isLocked||v.isHidden||v.available===false)return null;
      v=v.value;
    }
    if(typeof v==='number')return Number.isFinite(v)&&v>=0?v:null;
    if(typeof v!=='string')return null;
    const raw=v.replace(/\s/g,'').replace(/[%₽]$/,'').replace(',','.');
    if(!/^\d+(?:\.\d+)?$/.test(raw))return null;
    const n=Number(raw);return Number.isFinite(n)?n:null;
  };
  const eyeText=(item,keys,limit)=>keys.map(k=>item[k]).find(v=>typeof v==='string'&&v.trim())?.trim().slice(0,limit)||'';
  function eyeRows(data){
    const envelope=data?.result||data?.data||data;
    const list=[envelope?.items,envelope?.rows,envelope?.products,data?.items,data?.rows].find(Array.isArray);
    const items=list||[];
    const rows=[],skipped=[];
    const sample=items.length&&items[0]&&typeof items[0]==='object'?Object.keys(items[0]).slice(0,200):[];
    const pick=(keys)=>{for(const obj of [data,envelope])for(const key of keys){if(typeof obj?.[key]==='string'&&obj[key])return obj[key];}return '';};
    const range=envelope?.dateRange||envelope?.date_range||data?.dateRange||data?.date_range;
    const day=v=>typeof v==='string' && /^\d{4}-\d{2}-\d{2}(?:T.*)?$/.test(v)?v.slice(0,10):'';
    const period=pick(['period','periodSlice','period_slice']),date_from=day(pick(['dateFrom','date_from'])||range?.from),date_to=day(pick(['dateTo','date_to'])||range?.to);
    for(const item of items){
      if(!item||typeof item!=='object'){skipped.push('非对象明细');continue;}
      const product=item.product && typeof item.product==='object'?{...item.product,...item}:item;
      const sku=String(product.sku??product.id??product.item_id??product.itemId??'');
      if(!/^\d{5,20}$/.test(sku)){skipped.push('无效SKU');continue;}
      const row={sku,title:eyeText(product,EYE_TEXT.title,500),image:eyeText(product,EYE_TEXT.image,500),brand:eyeText(product,EYE_TEXT.brand,200),offer_id:eyeText(product,EYE_TEXT.offer_id,200),fulfillment:eyeText(product,EYE_TEXT.fulfillment,20),suggestion:eyeText(item,EYE_TEXT.suggestion,200)};
      if(row.image&&!/^https:\/\//.test(row.image))row.image='';
      const category=[item.category1,item.category2,item.category3].filter(x=>typeof x==='string'&&x);
      row.category=category.join(' / ').slice(0,500);
      row.category1=typeof item.category1==='string'?item.category1.slice(0,200):'';
      const abc=eyeText(item,EYE_ALIASES.abc,8).toUpperCase();
      row.abc=/^[ABC]$/.test(abc)?abc:'';
      const fields={...item.metrics,...item.sales,...item.salesFunnel,...item.sales_funnel,...item};
      for(const [target,aliases] of Object.entries(EYE_ALIASES)){
        if(target==='abc')continue;
        for(const alias of aliases){const value=eyeValue(fields[alias]);if(value!==null){row[target]=value;break;}}
      }
      if(!row.title)row.title='SKU '+sku;
      rows.push(row);
    }
    return {rows,sample_keys:sample,period,date_from,date_to,skipped,recognized:!!list};
  }
  // The analytics taxonomy uses type IDs at the leaves, category IDs above them.
  function topCategories(data){
    const rows=[];
    function walk(nodes,parent='',path=[]){
      for(const [key,node] of Object.entries(nodes||{})){
        if(!node||typeof node!=='object')continue;
        const children=node.nodes&&Object.keys(node.nodes).length>0;
        const id=String(children?node.descriptionCategoryId||key:node.descriptionTypeId&&node.descriptionTypeId!=='0'?node.descriptionTypeId:key);
        const name=String(children?node.descriptionCategoryName||'':node.descriptionTypeName||node.descriptionCategoryName||'').trim();
        if(!/^\d{1,30}$/.test(id)||!name||path.length>=3)continue;
        const row={id,parent_id:parent,name,path:[...path,name],leaf_ids:[]};rows.push(row);
        if(children)walk(node.nodes,id,row.path);else row.leaf_ids=[id];
        if(children)row.leaf_ids=[...new Set(rows.filter(r=>r.parent_id===id).flatMap(r=>r.leaf_ids))];
      }
    }
    walk(data?.result);return rows;
  }
  function topProduct(item,categories=[]){
    const sku=String(item.sku??item.id??'');if(!/^\d{5,20}$/.test(sku))throw Error('平台返回无效SKU');
    const metrics=sellerMetrics({items:[item]},sku).metrics;
    const leaf=categories.find(c=>c.id===String(item.category3Id)&&c.path.length===3);
    const path=leaf?.path||[item.category1,item.category2,item.category3].map(v=>typeof v==='string'?v.trim():'');
    const row={sku,title:typeof item.name==='string'?item.name:typeof item.title==='string'?item.title:'SKU '+sku,image:'',brand:typeof item.brand==='string'?item.brand:'',category1:path[0]||'',category2:path[1]||'',category3:path[2]||'',category:path.filter(Boolean).join(' / '),fulfillment:metrics.fulfillment||'',listing_date:metrics.listing_date||'',variant_id:String(item.variantId||'')};
    for(const key of ['category1','category2','category3'])row[key+'_id']=String(item[key+'Id']||'');
    for(const value of [item.photo,item.image]){try{const u=new URL(value);if(u.protocol==='https:'&&!u.username&&!u.password){row.image=u.href;break;}}catch{}}
    const fields={soldCount:'sales',soldSum:'revenue',salesDynamics:'growth',qtyViewPdp:'card_views',avgOrdersOnAccDays:'daily_sales',avgGmvOnAccDays:'daily_revenue',convToCartPdp:'card_cart_rate',convToCartSearch:'search_cart_rate',convViewToOrder:'conversion_rate',avgDeliveryDays:'delivery_days',volume:'volume'};
    for(const [raw,key] of Object.entries(fields))row[key]=number(item[raw]);
    row.price=number(item.avgPrice)??number(item.price);row.price_kind=number(item.avgPrice)!==null?'monthly_average':'reported';
    row.rating=metrics.rating??null;row.review_count=number(item.reviews)??number(item.reviewCount);
    row.click_rate=metrics.card_click_pct??null;row.weight_g=metrics.weight_g??null;row.return_cancel_rate=metrics.return_cancel_pct??null;
    if(typeof(item.link||item.url)==='string')row.url=item.link||item.url;
    return row;
  }
  globalThis.OzonERPData={sellerMetrics,variantMetrics,widgetProduct,sellerOffers,eyeRows,eyeFunnel,topCategories,topProduct};
})();
