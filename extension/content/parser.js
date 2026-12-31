(() => {
  const q = (doc, selectors) => { for (const selector of selectors) { try { const el = doc.querySelector(selector); if (el) return el; } catch {} } return null; };
  const value = el => String(el?.getAttribute('content') || el?.getAttribute('data-price') || el?.getAttribute('src') || el?.getAttribute('href') || el?.textContent || '').trim();
  function price(raw) {
    const original=String(raw ?? '').trim();
    if(original.startsWith('-'))return null;
    const amount=original.match(/([0-9][0-9\s\u00a0\u202f.,]*)\s*(?:₽|￥|¥|€|USD|RUB|CNY)/i)?.[1];
    let s = String(amount ?? raw ?? '').replace(/[\s\u00a0\u202f]/g, '').replace(/[^\d.,]/g, '');
    if (!s) return null;
    // Respect decimal comma and grouped thousands (1.299,90 / 1,299.90).
    if (s.includes(',') && s.includes('.')) s = s.lastIndexOf(',') > s.lastIndexOf('.') ? s.replace(/\./g, '').replace(',', '.') : s.replace(/,/g, '');
    else if (s.includes(',')) s = /,\d{1,2}$/.test(s) ? s.replace(',', '.') : s.replace(/,/g, '');
    if (!/^\d+(\.\d{1,4})?$/.test(s)) return null;
    return Number.isFinite(Number(s)) ? s : null;
  }
  const unrelatedImagePath=/(?:^|[\/_.-])(?:logo|favicon|qrcode|qr[-_]?code|avatar|placeholder|spacer|sprite|icon|watermark|promo(?:tion)?(?:[-_]?banner)?|coupon|poster|banner)(?:[\/_.-]|$)/i;
  const unrelatedImageLabel=/(?:店铺二维码|商家二维码|店铺(?:头像|logo|标识)|关注店铺|好评返现|领券|优惠券|平台(?:图标|标识)|占位图|装饰图|广告海报|促销海报|扫码下载|严选指数|严选商家标识|品质保障标识|营业执照|资质证书|检测报告|qr[ -]?code|shop (?:logo|avatar)|merchant logo|store logo|coupon|promo(?:tion)? banner|subscribe to (?:the )?shop|feedback cashback)/i;
  function imageURL(raw, base) {
    const source=typeof raw==='string'?raw:raw?.url||raw?.imageUrl||raw?.image_url||raw?.src||raw?.thumbUrl||raw?.thumb_url||'';
    try { const u = new URL(source, base); if(!source||!['http:','https:'].includes(u.protocol)||u.username||u.password||unrelatedImagePath.test(decodeURIComponent(u.pathname)))return ''; return u.href; } catch { return ''; }
  }
  function currencyOf(raw, fallback='') {
    const text=String(raw||'');
    return /₽|\bRUB\b/i.test(text)?'RUB':/[¥￥]|\bCNY\b|人民币|元/i.test(text)?'CNY':/€|\bEUR\b/i.test(text)?'EUR':/\$|\bUSD\b/i.test(text)?'USD':/₸|\bKZT\b/i.test(text)?'KZT':fallback;
  }
  // Ozon's promotion labels contain "title", and old prices may precede the
  // current price in the DOM. Read semantic text styles and exclude strikeout.
  function currentPrice(root) {
    const candidates=[...root.querySelectorAll('[itemprop="price"],[data-price],[data-text-style="PRICE"],[class*="tsHeadline"],[class*="tsBodyControl"],span,ins')];
    const money=candidates.filter(el=>visible(el)&&!el.closest('del,s,strike,[data-text-style="ORIGINAL_PRICE"],[class*="oldPrice"],[class*="old-price"]')&&!/line-through/i.test(el.getAttribute('style')||'')&&(!el.children.length||el.matches('[itemprop="price"],[data-price]'))&&price(value(el))!==null&&(/₽|[¥￥€$₸]|\b(?:RUB|CNY|USD|EUR)\b/i.test(value(el))||el.matches('[itemprop="price"],[data-price]')));
    return value(money.find(el=>el.matches('[data-text-style="PRICE"],[itemprop="price"],[data-price]'))||money.find(el=>/tsHeadline|tsBodyControl/.test(el.className||''))||money[0]);
  }
  function platform(host) {
    for (const [suffix, name] of [['1688.com','1688'],['taobao.com','taobao'],['tmall.com','tmall'],['yangkeduo.com','pdd'],['pinduoduo.com','pdd'],['jd.com','jd'],['aliexpress.ru','aliexpress'],['aliexpress.com','aliexpress'],['amazon.com','amazon'],['ozon.ru','ozon'],['ozonru.cn','ozon'],['ozon.kz','ozon'],['ozon.by','ozon'],['wildberries.ru','wb']]) if (host === suffix || host.endsWith('.'+suffix)) return name;
    return 'other';
  }
  function itemID(url) {
    const u = new URL(url);
    return u.pathname.match(/\/dp\/([A-Z0-9]{10})(?:\/|$)/i)?.[1] || u.pathname.match(/\/(?:offer|item|goods|product|catalog)\/(?:[^/]*-)?(\d+)(?:\.html|\/|$)/)?.[1] || u.pathname.match(/\/(\d{5,})\.html/)?.[1] || u.searchParams.get('id') || u.searchParams.get('goods_id') || '';
  }
  function marketplaceVariants(doc,site,url){
    if(site!=='1688'&&site!=='pdd')return [];
    const nodes=[...doc.querySelectorAll('[data-sku-id],[data-sku],[class*="sku-item"],[class*="SkuItem"],[class*="sku-row"],[class*="skuRow"]')].filter(n=>!n.closest('#ozon-erp-assistant,[data-ozon-erp-card],#ozon-erp-refine')).slice(0,200);
    const found=new Map();
    for(const n of nodes){
      const title=q(n,['[class*="sku-name"]','[class*="skuName"]','[class*="name"]','[title]']);
      const text=(n.getAttribute('title')||title?.getAttribute('title')||title?.textContent||n.textContent||'').trim();
      const name=text.replace(/(?:¥|￥)\s*\d+(?:\.\d+)?[\s\S]*$/,'').replace(/库存\s*\d+[\s\S]*$/,'').trim().slice(0,200);
      if(!name)continue;
      const raw=n.getAttribute('data-price')||value(q(n,['[class*="price"]']))||text.match(/[¥￥]\s*(\d+(?:\.\d+)?)/)?.[1];
      const img=q(n,['img']);
      const row={id:n.getAttribute('data-sku-id')||n.getAttribute('data-sku')||'',name,price:price(raw),image:productImage(imageCandidate(img),url)};
      const key=row.id||row.name;if(!found.has(key))found.set(key,row);
    }
    return [...found.values()].slice(0,100);
  }
  function sourceTitle(doc,site){
    if(site==='pdd'){
      const names=[...doc.querySelectorAll('[class*="goodsName"],[class*="goods-name"],[class*="goodsTitle"],[data-testid="goods-name"],[itemprop="name"],h1')].filter(visible).map(el=>el.textContent);
      names.push(value(q(doc,['meta[property="og:title"]'])),String(doc.title||'').replace(/\s*[-_－|]\s*拼多多.*$/,''));
      return names.map(v=>String(v||'').trim()).find(v=>validProductTitle(v,site))||'';
    }
    if(site!=='1688')return '';
    const names=[value(q(doc,['meta[property="og:title"]'])),...doc.querySelectorAll('h1.d-title,[class*="title-text"],[class*="titleText"],[class*="offer-title"]')].map(v=>typeof v==='string'?v:v.textContent);
    names.push(String(doc.title||'').replace(/\s*[-_－|]\s*(?:阿里巴巴|1688)[\s\S]*$/,''));
    return names.map(v=>String(v||'').trim()).find(v=>v.length>5&&!/^(?:阿里巴巴|1688|登录)|(?:有限公司|合作社|商行|旗舰店|工厂)$/.test(v))||'';
  }
  function validProductTitle(title,site){
    const text=String(title||'').trim();
    return !!text&&(site!=='pdd'||!/^(?:拼多多(?:商城|购物|商品详情)?|商品详情|登录|Pinduoduo)$/i.test(text));
  }
  // Read only JSON already present in this product document. Never execute
  // site scripts, query private APIs, or include unrelated application state.
  function pddGoods(doc,url){
    if(platform(new URL(url).hostname)!=='pdd')return null;
    const id=itemID(url);if(!id)return null;
    const containers=['store','initDataObj','goods','goodsData','goodsInfo','goods_info','data','props','pageProps','initialState','state','detail'];
    let visited=0;
    const find=(obj,depth=0)=>{
      if(!obj||typeof obj!=='object'||depth>12||++visited>2000)return null;
      if(String(obj.goodsID??obj.goodsId??obj.goods_id??'')===id&&(obj.goodsName||obj.goods_name))return obj;
      for(const key of containers){const child=obj[key];if(child&&typeof child==='object'){const result=find(child,depth+1);if(result)return result;}}
      return null;
    };
    let budget=8e6;
    for(const script of [...doc.querySelectorAll('script')].slice(0,80)){
      const text=script.textContent||'';if(text.length>2e6||text.length>budget)continue;budget-=text.length;
      if(script.getAttribute('type')==='application/json'){try{const result=find(JSON.parse(text));if(result)return result;}catch{}}
      const pattern=/(?:^|[;\s])(?:window\.)?(?:rawData|__INITIAL_STATE__|__NEXT_DATA__)\s*=\s*(?=\{)/g;let match;
      while((match=pattern.exec(text))){
        const start=pattern.lastIndex;let depth=0,quoted=false,escaped=false;
        for(let i=start;i<text.length;i++){
          const char=text[i];
          if(quoted){if(escaped)escaped=false;else if(char==='\\')escaped=true;else if(char==='"')quoted=false;}
          else if(char==='"')quoted=true;else if(char==='{')depth++;else if(char==='}'&&--depth===0){
            try{const result=find(JSON.parse(text.slice(start,i+1)));if(result)return result;}catch{}
            pattern.lastIndex=i+1;break;
          }
        }
      }
    }
    return null;
  }
  function productImage(raw,url){
    const src=imageURL(typeof raw==='string'?raw:raw?.url||raw?.imageUrl||raw?.image_url||raw?.thumbUrl||raw?.thumb_url,url);
    if(!src)return '';
    if(raw&&typeof raw==='object'){
      if([raw.isLogo,raw.is_logo,raw.isWatermark,raw.is_watermark,raw.isPromotion,raw.is_promotion,raw.isAdvertisement,raw.is_advertisement,raw.isShopImage,raw.is_shop_image,raw.isDecoration].some(v=>v===true))return '';
      const kind=String(raw.imageType||raw.image_type||raw.role||raw.scene||raw.kind||'');
      if(/(?:logo|watermark|advert|promotion|coupon|avatar|qrcode|qr_code|placeholder|spacer|sprite|decoration)/i.test(kind))return '';
      const label=[raw.alt,raw.title,raw.label,raw.description,raw.name].filter(v=>typeof v==='string').join(' ').slice(0,600);
      if(unrelatedImageLabel.test(label))return '';
      const width=Number(raw.width||raw.image_width||0),height=Number(raw.height||raw.image_height||0);
      if(width>0&&height>0&&Math.max(width,height)<96)return '';
    }
    return src;
  }
  function imageCandidate(el){
    if(!el)return {};
    const role=[el.getAttribute('data-image-type'),el.getAttribute('data-role'),el.getAttribute('class')].filter(Boolean).join(' ');
    const decoration=/(?:^|[\s_-])(?:logo|icon|watermark|qrcode|placeholder|decoration|badge|sprite)(?:[\s_-]|$)/i.test(role);
    const outside=!!el.closest('header,footer,nav,[class*="recommend"],[class*="Recommend"],[data-ozon-erp-card],#ozon-erp-assistant,#ozon-erp-refine');
    return {url:el.getAttribute('data-original')||el.getAttribute('data-src')||el.getAttribute('data-lazy-src')||el.currentSrc||el.getAttribute('src')||el.getAttribute('content'),alt:el.getAttribute('alt')||'',title:el.getAttribute('title')||'',image_type:el.getAttribute('data-image-type')||'',isDecoration:decoration,isShopImage:outside,width:Number(el.naturalWidth)||0,height:Number(el.naturalHeight)||0};
  }
  function productImages(list,url){return [...new Set((Array.isArray(list)?list:[]).slice(0,100).map(x=>productImage(x,url)).filter(Boolean))].slice(0,30);}
  const pddImage=productImage,pddImages=productImages;
  function galleryImages(doc,url,fields,ld){
    const nodes=[...doc.querySelectorAll('[itemprop="image"], [class*="gallery"] img, [class*="Gallery"] img, #landingImage')].slice(0,150);
    // A known decoration can also appear in JSON-LD or og:image. Exclude the
    // same URL there, without changing unknown product photographs.
    const rejected=new Set([...doc.querySelectorAll('img')].slice(0,600).map(imageCandidate).filter(raw=>!productImage({...raw,isShopImage:false},url)).map(raw=>imageURL(raw,url)).filter(Boolean));
    return productImages([fields.image,...[ld.image||[]].flat(),value(q(doc,['meta[property="og:image"]'])),...nodes.map(imageCandidate)],url).filter(src=>!rejected.has(src));
  }
  function pddGallery(doc,url){
    const roots=[...doc.querySelectorAll('[class*="gallery"],[class*="Gallery"],[class*="swiper"],[class*="Swiper"],[class*="carousel"],[class*="Carousel"],[data-testid="goods-gallery"]')].filter(el=>visible(el)&&!el.closest('#ozon-erp-assistant,[data-ozon-erp-card],#ozon-erp-refine'));
    const images=roots.flatMap(el=>[...el.querySelectorAll('img')]);
    // Generated class names: large product photos above the current price are
    // usable evidence, whereas footer logos, QR codes and recommendations are not.
    const anchor=q(doc,selectors.pdd.price);
    if(anchor)for(const el of [...doc.querySelectorAll('img')].slice(0,200)){
      if(!visible(el)||el.closest('a[href],#ozon-erp-assistant,[data-ozon-erp-card]'))continue;
      const box=el.getBoundingClientRect?.(),width=box?.width||Number(el.getAttribute('width')),height=box?.height||Number(el.getAttribute('height'));
      if(width>=180&&height>=180&&(el.compareDocumentPosition(anchor)&4))images.push(el);
    }
    return pddImages(images.map(imageCandidate),url);
  }
  function pddDetails(goods,url){
    const g=goods||{},cents=raw=>/^\d+$/.test(String(raw??''))&&Number.isSafeInteger(Number(raw))&&Number(raw)>0?(Number(raw)/100).toFixed(2):null;
    const rows=g.sku||g.skus||g.skuList||g.sku_list||[];
    const skus=(Array.isArray(rows)?rows:[]).filter(s=>s&&typeof s==='object').slice(0,100).map(s=>({
      id:String(s.skuID??s.skuId??s.sku_id??''),
      name:String(s.skuName||s.sku_name||(Array.isArray(s.specs)?s.specs:[]).map(x=>x?.spec_value||x?.specValue||x?.value||'').filter(Boolean).join(' / ')).slice(0,200),
      price:cents(s.groupPrice??s.group_price),image:pddImage(s.thumbUrl||s.thumb_url||s.image,url)
    })).filter(s=>s.name||s.id);
    const attributes={};
    for(const row of (Array.isArray(g.goodsProperty||g.goods_property)?g.goodsProperty||g.goods_property:[]).slice(0,100)){
      if(!row||typeof row!=='object')continue;const key=String(row.key||row.name||'').trim(),raw=row.values??row.value;
      const val=(Array.isArray(raw)?raw:[raw]).filter(v=>typeof v==='string'||typeof v==='number').join(' / ');
      if(key&&val&&!['__proto__','constructor','prototype'].includes(key))attributes[key.slice(0,100)]=val.slice(0,500);
    }
    return {name:String(g.goodsName||g.goods_name||''),price:cents(g.minGroupPrice??g.min_group_price)??skus.map(s=>s.price).filter(Boolean).sort((a,b)=>Number(a)-Number(b))[0]??null,
      images:pddImages(g.gallery||g.topGallery||g.goodsGallery||g.goods_gallery,url),detailImages:pddImages(g.detailGallery||g.detail_gallery,url),skus,attributes,
      description:String(g.goodsDesc||g.goods_desc||g.description||'').slice(0,6000)};
  }
  function structured(doc) {
    const found = [];
    const walk = (node, depth=0) => {
      if (!node || typeof node !== 'object' || depth>10) return;
      if (Array.isArray(node)) { node.slice(0,200).forEach(x=>walk(x,depth+1)); return; }
      if ([node['@type']].flat().includes('Product')) found.push(node);
      if (node['@graph']) walk(node['@graph'],depth+1);
      if (node.mainEntity) walk(node.mainEntity,depth+1);
      if (node.itemListElement) walk(node.itemListElement,depth+1);
      if (node.item) walk(node.item,depth+1);
    };
    for (const script of [...doc.querySelectorAll('script[type="application/ld+json"]')].slice(0,30)) {
      if ((script.textContent||'').length>1e6) continue;
      try { walk(JSON.parse(script.textContent)); } catch {}
    }
    return found;
  }
  function blocked(doc, url) {
    const title = (doc.title || '').toLowerCase();
    // Marketplaces preload hidden challenge frames on normal product pages.
    // A real, visible challenge still stops all product reads and collection.
    const challenge=[...doc.querySelectorAll('#captcha,[data-widget="captcha"],iframe[src*="captcha"],[id*="challenge-running"]')].some(visible);
    if (challenge || /captcha|access denied|доступ ограничен|подтвердите.*человек/.test(title)) return '需要手动完成站点验证码，处理后重试';
    if (/\/(?:login|signin|auth)(?:\/|\?|$)/.test(new URL(url).pathname) && q(doc,['input[type="password"]','form'])) return '需要先登录当前站点，登录后重试';
    return '';
  }
  const selectors = {
    '1688': {title:['h1.d-title','[class*="title-text"]','[class*="titleText"]','h1'], price:['[class*="price-text"]','[class*="priceText"]','[class*="price-now"]','[class*="priceNow"]','[class*="price--current"]','[class*="price-current"]','[class*="priceCurrent"]','[data-role="price"]','[data-price]']},
    taobao: {title:['[class*="ItemTitle"] h1','[class*="mainTitle"]','h1'],price:['[class*="Price--priceText"]','[class*="priceInt"]']},
    tmall: {title:['.tb-detail-hd h1','[class*="ItemTitle"]','h1'],price:['.tm-price','[class*="priceText"]']},
    pdd: {title:['[class*="goodsName"]','[class*="goods-name"]','[class*="goodsTitle"]','h1'],price:['[class*="groupPrice"]','[class*="group-price"]','[class*="goods-price"]','[class*="goodsPrice"]','[class*="price--current"]','[data-price]']},
    jd: {title:['.sku-name','h1'],price:['.p-price .price','.p-price']},
    aliexpress: {title:['h1[data-pl="product-title"]','h1'],price:['[class*="price--current"]','[class*="product-price-current"]']},
    amazon: {title:['#productTitle'],price:['.a-price .a-offscreen','#priceblock_ourprice']},
    ozon: {title:['[data-widget="webProductHeading"] h1','h1'],price:['[data-widget="webPrice"] [class*="price"]','[data-widget="webPrice"]']},
    wb: {title:['.product-page__title','h1'],price:['.price-block__final-price']},
  };
  function marketplacePrice(doc,site){
    const candidates=[];
    for(const selector of selectors[site]?.price||[]){try{candidates.push(...doc.querySelectorAll(selector));}catch{}}
    // Generated marketplace class names change often. Fall back to visible
    // leaf nodes inside price-labelled elements, excluding reference prices.
    try{candidates.push(...doc.querySelectorAll('[class*="price"] span,[class*="price"] strong,[class*="price"] em,[class*="price"] b,[data-price]'));}catch{}
    const seen=new Set();
    for(const el of candidates){if(!el||seen.has(el))continue;seen.add(el);if(!visible(el)||el.closest('del,s,strike,[class*="oldPrice"],[class*="old-price"],[class*="originalPrice"],[class*="original-price"]')||/line-through/i.test(el.getAttribute('style')||''))continue;const raw=value(el);if(price(raw)!==null&&(/[¥￥₽€$₸]|\b(?:CNY|RUB|USD|EUR|KZT)\b/i.test(raw)||el.hasAttribute('data-price')))return raw;}
    return '';
  }
  function metrics(root,ld={},rules=[],url=''){
    const result={},read=selector=>value(q(root,[selector]));
    const brand=typeof ld.brand==='string'?ld.brand:ld.brand?.name;
    const rawBrand=brand||read('[itemprop="brand"]')||root.getAttribute?.('data-brand')||q(root,['[data-brand]'])?.getAttribute('data-brand');
    if(rawBrand){result.brand_name=rawBrand.trim().slice(0,200);result.brand=/^(无品牌|无牌|no brand|unbranded|без бренда|нет бренда)$/i.test(rawBrand.trim())?'unbranded':'branded';}
    const rating=ld.aggregateRating?.ratingValue??read('[itemprop="ratingValue"]');if(rating!==''&&rating!=null)result.rating=Number(rating);
    const reviews=ld.aggregateRating?.reviewCount??ld.aggregateRating?.ratingCount??read('[itemprop="reviewCount"]');if(reviews!==''&&reviews!=null)result.review_count=Number(String(reviews).replace(/[\s,]/g,''));
    const score=read('[data-widget="webReviewProductScore"]')||read('[class*="tsBodyMBold"]');
    const visibleText=[...root.querySelectorAll('span,a,div')].filter(x=>!x.children.length&&!x.closest('[data-ozon-erp-card],#ozon-erp-assistant')).slice(0,500).map(x=>x.textContent).join(' ');
    const scoreMatch=score.match(/(?:^|\s)([0-5][.,]\d)\s*(?:[·•★⭐]|\s)/)||visibleText.match(/(?:^|\s)([0-5][.,]\d)\s*[·•★⭐]?\s*([\d\s,]+)\s*(?:отзыв\S*|评价|评论|reviews?)/i);
    if(result.rating==null&&scoreMatch)result.rating=Number(scoreMatch[1].replace(',','.'));
    const countMatch=visibleText.match(/(?<![\d.,])([\d][\d\s,]*)\s*(?:отзыв\S*|评价|评论|reviews?)/i);if(result.review_count==null&&countMatch)result.review_count=Number(countMatch[1].replace(/[\s,]/g,''));
    const weight=ld.weight;const unit=String(weight?.unitCode||weight?.unitText||'').toLowerCase(),weightValue=price(weight?.value);
    if(weightValue!==null&&['grm','g','г','kg','kgm','кг'].includes(unit))result.weight_g=Number(weightValue)*(['kg','kgm','кг'].includes(unit)?1000:1);
    const fields=['rating','monthly_sales','monthly_revenue','weight_g','listing_days','turnover_pct','ad_cost_pct','promotion_days','promotion_discount_pct','promotion_conversion_pct','paid_promotion_days','card_views','card_cart_pct','search_views','search_cart_pct','exposure_conversion_pct','return_cancel_pct','follower_count','follower_min_price','follower_max_price','length_mm','width_mm','height_mm','card_click_pct'];
    for(const key of fields){const attr='data-'+key.replaceAll('_','-'),node=root.matches?.('['+attr+']')?root:q(root,['['+attr+']']);const raw=node?.getAttribute(attr);if(raw!=null&&raw.trim()!==''&&Number.isFinite(Number(raw)))result[key]=Number(raw);}
    // Metric-labelled values stay within this product/card; never borrow page-wide statistics.
    const labels={length_mm:['长，毫米','长度，毫米','Длина, мм'],width_mm:['宽，毫米','宽度，毫米','Ширина, мм'],height_mm:['高，毫米','高度，毫米','Высота, мм'],follower_max_price:['跟卖最高价'],card_click_pct:['商品点击率'],monthly_sales:['月销量','Продано за месяц'],monthly_revenue:['月销售额'],weight_g:['重量','Вес товара'],listing_days:['上架天数'],turnover_pct:['月周转动态'],ad_cost_pct:['广告费占比'],promotion_days:['参与促销天数'],promotion_discount_pct:['参与促销的折扣'],promotion_conversion_pct:['促销活动的转化率'],paid_promotion_days:['付费推广天数'],card_views:['商品卡浏览量'],card_cart_pct:['商品卡加购率'],search_views:['搜索目录浏览量'],search_cart_pct:['搜索目录加购率'],exposure_conversion_pct:['展示转化率'],return_cancel_pct:['退货取消率'],follower_count:['跟卖人数'],follower_min_price:['跟卖最低价']};
    for(const row of [...root.querySelectorAll('dl,tr,[data-metric]')].slice(0,200)){
      const label=value(q(row,['dt','th','[data-label]'])).replace(/[:：]\s*$/,'').trim(),raw=value(q(row,['dd','td','[data-value]']));if(!label||!raw)continue;
      for(const [key,names] of Object.entries(labels))if(names.includes(label)&&result[key]==null){const n=price(raw);if(n!==null){if(key==='weight_g'&&!/\bkg\b|кг|千克|公斤|\bg\b|г|克/i.test(raw))continue;result[key]=Number(n)*(key==='weight_g'&&/\bkg\b|кг|千克|公斤/i.test(raw)?1000:1);}}
      if(label==='品牌'||label==='Бренд')result.brand=/^(无品牌|无牌|no brand|unbranded|без бренда|нет бренда)$/i.test(raw)?'unbranded':'branded';
    }
    for(const key of ['listing_date','category']){const raw=root.getAttribute?.('data-'+key.replaceAll('_','-'))||q(root,['[data-'+key.replaceAll('_','-')+']'])?.getAttribute('data-'+key.replaceAll('_','-'));if(raw)result[key]=raw.slice(0,200);}
    const ship=root.getAttribute?.('data-fulfillment')||q(root,['[data-fulfillment]'])?.getAttribute('data-fulfillment');if(['FBO','FBS','rFBS'].includes(ship))result.fulfillment=ship;
    // Optional admin rules can map exact DOM fields for sites exposing extra analytics.
    for(const rule of Array.isArray(rules)?rules:[]){if(rule.enabled===false||rule.platform!==platform(new URL(url).hostname)||rule.host&&rule.host!==new URL(url).hostname)continue;
      for(const key of [...fields,'brand','fulfillment']){const spec=rule.fields?.[key],selector=typeof spec==='string'?spec:spec?.selector;if(typeof selector!=='string'||selector.length>500)continue;const raw=read(selector);if(!raw)continue;if(key==='brand'){result.brand=/^(无品牌|no brand|unbranded|без бренда)$/i.test(raw)?'unbranded':'branded';}else if(key==='fulfillment'){if(['FBO','FBS','rFBS'].includes(raw))result[key]=raw;}else{const n=price(raw);if(n!==null)result[key]=Number(n);}}
    }
    for(const key of Object.keys(result))if(typeof result[key]==='number'&&(!Number.isFinite(result[key])||result[key]<0))delete result[key];
    return result;
  }
  function parseProduct(doc, url, rules=[], productData) {
    const issue = blocked(doc,url); if (issue) throw Error(issue);
    const site = platform(new URL(url).hostname);
    const data=structured(doc);
    const ld = productData || (site==='pdd'?data.find(p=>{const ref=p.url||[p.offers||[]].flat()[0]?.url;if(!ref)return data.length===1;try{const u=new URL(ref,url);return platform(u.hostname)==='pdd'&&itemID(u.href)===itemID(url);}catch{return false;}}):data[0]) || {}, offers = [ld.offers || []].flat()[0] || {}, errors = [];
    const pdd=site==='pdd'?pddDetails(pddGoods(doc,url),url):null;
    const fields = {};
    for (const rule of Array.isArray(rules) ? rules.slice(0,100) : []) {
      if (rule.enabled===false || rule.platform!==site || (rule.host && rule.host!==new URL(url).hostname)) continue;
      // Configuration contains CSS selectors only. Never eval code or remote JS.
      for (const key of ['title','price','image']) {
        const spec = rule.fields?.[key];
        const selector = typeof spec==='string'?spec:spec?.selector;
        if (typeof selector==='string' && selector.length<=500) fields[key] = value(q(doc,[selector])) || fields[key];
      }
    }
    const titleCandidates=pdd?[fields.title,pdd.name,sourceTitle(doc,site),ld.name]:[fields.title,ld.name,sourceTitle(doc,site),value(q(doc,selectors[site]?.title||['h1'])),value(q(doc,['meta[property="og:title"]']))];
    const title=String(titleCandidates.find(v=>validProductTitle(v,site))||'').trim().slice(0,500);
    const visualPrice=site==='ozon'&&q(doc,['[data-widget="webPrice"]']);
    const rawPrice = fields.price || (visualPrice&&currentPrice(visualPrice)) || (pdd&&marketplacePrice(doc,site)) || pdd?.price || offers.price || offers.lowPrice || value(q(doc,['meta[property="product:price:amount"]','meta[itemprop="price"]'])) || marketplacePrice(doc,site);
    const parsedPrice = price(rawPrice);
    const ogTitle=value(q(doc,['meta[property="og:title"]']));
    const pddShareImage=title&&(!ogTitle||validProductTitle(ogTitle,site))?value(q(doc,['meta[property="og:image"]'])):'';
    if (!title) errors.push({field:'title',error:'selector_miss'});
    if (parsedPrice===null) errors.push({field:'price',error:'selector_miss'});
    const images = pdd? pddImages([fields.image,...pdd.images,...pddGallery(doc,url),...(validProductTitle(ld.name,site)?[ld.image||[]].flat():[]),pddShareImage],url):galleryImages(doc,url,fields,ld);
    if(pdd&&!images.length)errors.push({field:'image',error:'selector_miss'});
    const skuNodes = [...doc.querySelectorAll('[data-sku-id], [data-sku], [class*="sku-item"], [class*="SkuItem"]')].slice(0,200);
    const genericSkus = skuNodes.map(x=>({ name:(x.getAttribute('title')||x.textContent||'').trim().slice(0,200), id:x.getAttribute('data-sku-id')||x.getAttribute('data-sku')||'', price:price(x.getAttribute('data-price')) })).filter(x=>x.name||x.id);
    const richSkus=marketplaceVariants(doc,site,url);
    const skus=pdd?.skus.length?pdd.skus:richSkus.length?richSkus:genericSkus;
    const attributes = {...pdd?.attributes};
    for(const p of [ld.additionalProperty||[]].flat()){if(p&&typeof p.name==='string'&&p.value!=null)attributes[p.name.slice(0,100)]=String(p.value).slice(0,500);}
    for (const row of [...doc.querySelectorAll('dl, [class*="attribute"] tr, #productDetails_techSpec_section_1 tr')].slice(0,100)) {
      const key = value(q(row,['dt','th'])), val = value(q(row,['dd','td'])); if (key && val) attributes[key.slice(0,100)] = val.slice(0,500);
    }
    const currency = currencyOf(rawPrice,offers.priceCurrency || value(q(doc,['meta[property="product:price:currency"]','[itemprop="priceCurrency"]'])) || ({ozon:'',wb:'RUB',amazon:'USD',aliexpress:'USD',other:''}[site]??'CNY'));
    return { platform:site,item_id:identity(url),title,cover_image:images[0]||'',price:parsedPrice??'0',sku_count:skus.length||1,url,detail:{currency,images,skus,attributes,description:String(pdd?.description||ld.description||(!pdd&&value(q(doc,['meta[property="og:description"]','meta[name="description"]'])))||'').slice(0,6000),...(pdd?{detail_images:pdd.detailImages}:{}),metrics:metrics(doc,ld,rules,url),category:typeof ld.category==='string'?ld.category.slice(0,200):'',errors,parsed_at:new Date().toISOString()}, errors };
  }
  // URL identities cover slug-based independent shops as well as marketplace IDs.
  function cleanURL(raw, base) {
    try { const u=new URL(raw,base); if(!['http:','https:'].includes(u.protocol)||u.username||u.password)return ''; u.hash=''; for(const key of [...u.searchParams.keys()])if(/^(utm_|spm$|from$|ref$|referrer$|yclid$|gclid$|fbclid$)/i.test(key))u.searchParams.delete(key); return u.href; } catch { return ''; }
  }
  function identity(url) {
    const known=itemID(url);if(known&&known.length<=120)return known;
    const source=cleanURL(url,url);let a=2166136261,b=5381;
    for(let i=0;i<source.length;i++){a=Math.imul(a^source.charCodeAt(i),16777619);b=Math.imul(b,33)^source.charCodeAt(i);}
    return 'url-'+(a>>>0).toString(16).padStart(8,'0')+(b>>>0).toString(16).padStart(8,'0');
  }
  function visible(el) {
    for(let node=el;node?.getAttribute;node=node.parentElement){
      if(node.hidden||node.getAttribute('aria-hidden')==='true'||/display\s*:\s*none|visibility\s*:\s*hidden/i.test(node.getAttribute('style')||''))return false;
      if(typeof getComputedStyle==='function'){const style=getComputedStyle(node);if(style.display==='none'||style.visibility==='hidden')return false;}
    }
    return true;
  }
  function cardProduct(root, link, url, rules=[]) {
    const href=cleanURL(link?.getAttribute('href')||value(q(root,['[itemprop="url"]'])),url);if(!href)return null;
    const img=q(root,['img']), image=imageURL(img?.getAttribute('data-src')||img?.getAttribute('src'),url);
    const site=platform(new URL(href).hostname);
    const productLinks=[...root.querySelectorAll('a[href]')].filter(a=>identity(cleanURL(a.getAttribute('href'),url)||url)===identity(href));
    const ozonTitle=site==='ozon'&&(q(root,['[data-text-style="NAME"]','a.tile-hover-target [class*="tsBody"]','a[href*="/product/"] [class*="tsBody500Medium"]'])||productLinks.find(a=>a.textContent.trim()&&!a.querySelector('img')&&!/^[\d\s.,%¥￥₽€$\-]+$/.test(a.textContent.trim())));
    const heading=ozonTitle||q(root,['[itemprop="name"]','[data-product-title]','h2','h3',...(site==='ozon'?[]:['[class*="title"]','[class*="name"]'])]);
    const title=(heading?.getAttribute('content')||heading?.textContent||link?.getAttribute('title')||link?.getAttribute('aria-label')||img?.getAttribute('alt')||link?.textContent||'').trim().slice(0,500);
    const cost=(site==='ozon'&&currentPrice(root))||value(q(root,['[itemprop="price"]','[data-price]','[data-widget="price"]','[class*="price"]']))||root.textContent.match(/(?:[$€£¥￥]\s*[\d.,\s]+|[\d.,\s]+\s*(?:₽|USD|RUB|CNY|EUR|元))/i)?.[0];
    const parsed=price(cost);
    if(!title||(!image&&parsed===null))return null;
    const currency=currencyOf(cost,value(q(root,['[itemprop="priceCurrency"]']))||({ozon:'',wb:'RUB',amazon:'USD',aliexpress:'USD'}[site]||''));
    const errors=parsed===null?[{field:'price',error:'selector_miss'}]:[];
    return {platform:site,item_id:identity(href),title,url:href,price:parsed??'0',cover_image:image,sku_count:1,detail:{currency,images:image?[image]:[],skus:[],attributes:{},metrics:metrics(root,{},rules,href),source:'page-card',errors},errors};
  }
  function productCards(doc,url,rules=[]) {
    const rows=[],roots=new Set(),page=cleanURL(url,url);
    const cardSelector='[data-index], [data-product-id], [data-item-id], [data-sku], [itemtype*="schema.org/Product"], article, li, [class*="product-card"], [class*="product-item"], [class*="ProductCard"], [class*="goods-card"], [class*="tile-root"], [class*="tileRoot"]';
    for(const link of [...doc.querySelectorAll('a[href]')].slice(0,5000)){
      if(rows.length>=100)break;
      if(!visible(link)||link.closest('nav,header,footer,#ozon-erp-assistant,[data-ozon-erp-card]'))continue;
      const href=cleanURL(link.getAttribute('href'),url);if(!href||href===page)continue;
      let root=link.closest(cardSelector);
      const productLink=/\/(?:product[s]?|offer|item|goods|catalog|dp)\//i.test(new URL(href).pathname)||!!itemID(href);
      // Unknown card markup: ascend only within a small bounded card, never the whole grid.
      if(!root&&productLink){root=link;for(let depth=0;depth<6&&root.parentElement;depth++){const parent=root.parentElement;if(['BODY','HTML','MAIN'].includes(parent.tagName)||parent.querySelectorAll('a[href]').length>20)break;const ids=new Set([...parent.querySelectorAll('a[href]')].map(a=>cleanURL(a.getAttribute('href'),url)).filter(h=>h&&(/\/(?:products?|offer|item|goods|catalog|dp)\//i.test(new URL(h).pathname)||itemID(h))));if(ids.size>1)break;root=parent;}}
      if(!root||!visible(root))continue;
      if(root.tagName==='A')root=root.parentElement;
      if(!root||roots.has(root))continue;
      const distinct=new Set([...root.querySelectorAll('a[href]')].map(a=>cleanURL(a.getAttribute('href'),url)).filter(h=>h&&(/\/(?:products?|offer|item|goods|catalog|dp)\//i.test(new URL(h).pathname)||itemID(h))));
      if(distinct.size>1)continue;
      if(!productLink&&!root.matches('[data-product-id], [data-item-id], [data-sku], [itemtype*="schema.org/Product"], [class*="product-card"], [class*="product-item"], [class*="ProductCard"], [class*="goods-card"]'))continue;
      const item=cardProduct(root,link,url,rules);if(item){roots.add(root);rows.push({root,item});}
    }
    return rows;
  }
  function pageProducts(doc,url,rules=[]) {
    const issue=blocked(doc,url);if(issue)throw Error(issue);
    const rows=new Map(), page=cleanURL(url,url);
    if(platform(new URL(url).hostname)==='pdd'&&itemID(url))return [parseProduct(doc,page,rules)];
    const add=item=>{if(item&&rows.size<100){const key=cleanURL(item.url,url);if(key&&!rows.has(key))rows.set(key,item);}};
    const data=structured(doc);
    for(const ld of data){
      const offers=[ld.offers||[]].flat()[0]||{};
      const href=cleanURL(ld.url||offers.url||(data.length===1?page:''),url);if(!href)continue;
      const images=[ld.image||[]].flat().map(x=>imageURL(typeof x==='string'?x:x?.url,href)).filter(Boolean).slice(0,30);
      const title=String(ld.name||'').trim().slice(0,500), parsed=price(offers.price??offers.lowPrice);
      if(!title)continue;
      const errors=parsed===null?[{field:'price',error:'selector_miss'}]:[];
      add({platform:platform(new URL(href).hostname),item_id:identity(href),title,url:href,price:parsed??'0',cover_image:images[0]||'',sku_count:1,detail:{currency:offers.priceCurrency||'',images,skus:[],attributes:{},metrics:metrics({querySelector:()=>null,querySelectorAll:()=>[]},ld,[],href),source:'structured-product',errors},errors});
    }
    for(const {item:card} of productCards(doc,url,rules)){if(rows.has(card.url)){const stored=rows.get(card.url);stored.detail.metrics={...card.detail.metrics,...stored.detail.metrics};}else add(card);}
    const detailSignal=itemID(url)||q(doc,['meta[property="og:type"][content="product"]','meta[property="product:price:amount"]',...(selectors[platform(new URL(url).hostname)]?.price||[]).filter(s=>s.includes('webPrice')||s.includes('priceblock')||s.includes('final-price'))])||(!rows.size&&q(doc,['[itemprop="price"]']));
    if(!rows.size||detailSignal||data.length===1&&rows.has(page)){
      const item=parseProduct(doc,page,rules);
      if(item.title&&(detailSignal||data.length===1)){
        // A detail page stays first even when it also contains recommendations.
        rows.delete(page);const rest=[...rows.values()];rows.clear();add(item);rest.forEach(add);
      }
    }
    if(!rows.size)throw Error('未识别到商品。请先加载商品内容，或使用「手动补充当前页商品」。');
    return [...rows.values()].slice(0,100);
  }
  function searchResults(doc, url) {
    const issue=blocked(doc,url);if(issue)throw Error(issue);
    const container=q(doc,['[data-widget="searchResultsV2"]','[data-widget="catalogResults"]','[data-widget="searchResults"]']);
    if(!container)throw Error('selector_miss: 未找到识图结果容器，请确认 Ozon 已显示结果');
    return productCards(container,url).map(({item})=>({...item,detail:{...item.detail,source:'image-search'}}));

  }
  function patrol(doc,url) {
    const issue=blocked(doc,url);if(issue)throw Error(issue);
    const block=q(doc,['[data-widget="webSellerList"]','[data-widget="webOtherSellers"]','[data-widget="webSellerListItem"]','[data-widget="webCurrentSeller"]']);
    if(!block)throw Error('selector_miss: 未找到卖家区域，不能将空结果当成无跟卖');
    const root=block.closest('[data-widget="webSellerList"]')||block;
    const links=[...root.querySelectorAll('a[href*="/seller/"]')];
    const sellers=[...new Map(links.map(link=>{
      const row=link.closest('[data-widget="webSellerListItem"]')||link.parentElement?.parentElement||link.parentElement;
      const p=row.textContent.match(/[\d\s\u00a0]+(?:[,.]\d{1,2})?\s*₽/)?.[0];
      const u=new URL(link.getAttribute('href'),url);u.search='';u.hash='';
      return [u.href,{name:link.textContent.trim().slice(0,150),url:u.href,price:price(p)}];
    })).values()];
    if(!sellers.length || sellers.some(s=>s.price===null))throw Error('selector_miss: 卖家名称或价格未完整识别，请展开其他卖家后重试');
    const prices=sellers.map(s=>Number(s.price));
    return {sku:itemID(url),sellers,count:sellers.length,min_price:String(Math.min(...prices)),max_price:String(Math.max(...prices)),captured_at:new Date().toISOString(),coverage:root===block&&block.getAttribute('data-widget')==='webCurrentSeller'?'current_seller_only':'visible_sellers'};
  }
  // Workspace reads may inject the parser again into an already enhanced tab.
  // Keep the object used by the collector and its enrichment methods alive.
  Object.assign(globalThis.OzonERP ||= {}, { q, price, currencyOf, metrics, platform, itemID, blocked, validProductTitle, parseProduct, productCards, pageProducts, cleanURL, identity, searchResults, patrol });
})();
