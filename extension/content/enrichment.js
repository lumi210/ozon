(() => {
  const P=globalThis.OzonERP,D=globalThis.OzonERPData;if(!P||!D)return;
  const requestSignal=(ms,signal)=>signal?AbortSignal.any([signal,AbortSignal.timeout(ms)]):AbortSignal.timeout(ms);
  function abortable(promise,signal){
    if(!signal)return promise;
    return new Promise((resolve,reject)=>{
      const abort=()=>reject(signal.reason||Error('读取已取消'));
      if(signal.aborted){abort();return;}
      signal.addEventListener('abort',abort,{once:true});
      Promise.resolve(promise).then(value=>{signal.removeEventListener('abort',abort);resolve(value);},error=>{signal.removeEventListener('abort',abort);reject(error);});
    });
  }
  async function json(path,signal){const response=await fetch(location.origin+'/api/entrypoint-api.bx/page/json/v2?url='+encodeURIComponent(path),{credentials:'include',redirect:'error',signal});if(!response.ok)throw Error('商品接口请求失败（'+response.status+'）');const text=await response.text();if(text.length>5e6)throw Error('商品响应过大');try{return JSON.parse(text);}catch{throw Error('商品接口未返回 JSON，请检查登录、验证码或网络限制');}}
  // Share public product requests on the same page. Seller metrics stay in the
  // account/company-scoped worker and are never reused by this public cache.
  const cache=new Map(),inflight=new Map();
  function publicRead(key,read,force,signal){
    signal?.throwIfAborted();
    const existing=inflight.get(key);if(existing&&!existing.signal?.aborted)return existing.promise;
    const hit=cache.get(key);if(!force&&hit&&Date.now()-hit.at<60000)return Promise.resolve(structuredClone(hit.value));
    const entry={signal};entry.promise=abortable(read(),signal).then(value=>{signal?.throwIfAborted();cache.set(key,{at:Date.now(),value:structuredClone(value)});while(cache.size>120)cache.delete(cache.keys().next().value);return value;}).finally(()=>{if(inflight.get(key)===entry)inflight.delete(key);});inflight.set(key,entry);return entry.promise;
  }
  function productPath(item){
    try{const u=new URL(item.url,location.origin);const id=u.pathname.match(/\/product\/(?:[^/]*-)?(\d+)\/?$/)?.[1];
      if(u.origin===location.origin&&!u.username&&!u.password&&id===String(item.item_id))return u.pathname.replace(/\/?$/,'/');
    }catch{}
    return '/product/'+item.item_id+'/';
  }
  async function productDetails(item,signal){
    const path=productPath(item),product=D.widgetProduct(await json(path,requestSignal(18000,signal)),item.item_id,item.url);
    const keys=['weight_g','length_mm','width_mm','height_mm'];
    if(keys.some(key=>product.metrics[key]==null)){
      try{
        const extra=D.widgetProduct(await json(path+'features/',requestSignal(10000,signal)),item.item_id,item.url);
        for(const key of keys)if(product.metrics[key]==null&&extra.metrics[key]!=null){product.metrics[key]=extra.metrics[key];const basis=key==='weight_g'?'weight_basis':key.replace('_mm','_basis');if(extra.metrics[basis])product.metrics[basis]=extra.metrics[basis];}
        product.specification_status='checked';
      }catch(error){product.specification_status='failed';product.specification_error='完整规格读取失败：'+error.message;}
    }else product.specification_status='checked';
    return product;
  }
  async function sellerList(sku,signal){
    let path='/modal/otherOffersFromSellers?product_id='+sku+'&sort=date&page_changed=true';
    const seen=new Set(),ids=new Set(),started=Date.now(),metrics={};let identified=true,rows=0,pages=0,currency='';
    const result={metrics,coverage:'returned_sellers',pages:0};
    for(let page=0;page<8;page++){
      try{
        const remaining=24000-(Date.now()-started);if(remaining<=0){result.error='卖家列表读取超时，完整人数尚未确认';break;}
        signal?.throwIfAborted();
        const part=D.sellerOffers(await json(path,requestSignal(Math.min(12000,remaining),signal)),sku);
        pages++;result.pages=pages;
        if(part.error){result.error=part.error;break;}
        const oldSize=ids.size;for(const id of part.seller_keys||[])ids.add(id);
        identified=identified&&part.all_identified===true;rows+=part.metrics.visible_seller_count||0;
        metrics.visible_seller_count=identified?ids.size:rows;
        const unit=part.metrics.follower_min_price_currency;
        if(unit&&(!currency||currency===unit)){currency=unit;for(const key of ['follower_min_price','follower_max_price']){const value=part.metrics[key];if(value!=null)metrics[key]=metrics[key]==null?value:(key==='follower_min_price'?Math.min:Math.max)(metrics[key],value);metrics[key+'_currency']=unit;}}
        else if(unit&&currency!==unit){currency='mixed';metrics.follower_min_price=null;metrics.follower_max_price=null;}
        if(part.coverage==='total_reported'){metrics.follower_count=part.metrics.follower_count;result.coverage=part.coverage;break;}
        if(part.complete&&identified){metrics.follower_count=ids.size;result.coverage='complete_seller_list';break;}
        if(!part.next_page){result.error=identified?'平台未确认列表完整，精确人数尚不可用':'部分报价缺少卖家编号，精确人数尚不可用';break;}
        // Follow only continuation links actually returned by this SKU modal.
        // Never invent page numbers or forward requests to another endpoint.
        const next=new URL(part.next_page,location.origin);
        if(next.origin!==location.origin||next.pathname!=='/modal/otherOffersFromSellers'||next.username||next.password||next.hash||next.searchParams.getAll('product_id').length!==1||next.searchParams.get('product_id')!==String(sku)){result.error='卖家续页地址与当前商品不符，已停止读取';break;}
        next.searchParams.sort();const key=next.pathname+next.search;
        if(seen.has(key)||page>0&&identified&&oldSize===ids.size){result.error='卖家续页重复，完整人数尚未确认';break;}
        seen.add(key);path=key;
      }catch(error){result.error=error.message;break;}
    }
    if(result.coverage==='returned_sellers'&&!result.error)result.error='卖家列表超出本次读取范围，精确人数尚未确认';
    return result;
  }
  P.enrich=async(item,send,options={})=>{
    const signal=options.signal;signal?.throwIfAborted();
    if(item.platform!=='ozon'||!/^\d{5,20}$/.test(item.item_id))return {metrics:{},errors:['当前站点不支持 Ozon 数据补全']};
    const parts={};
    const out={metrics:{},errors:[],sources:[],stage_errors:{},completed:[],total_stages:3};
    const emit=()=>{out.metrics={...parts.product,...parts.analytics,...parts.sellers};for(const key of ['weight_g','length_mm','width_mm','height_mm']){const basis=key==='weight_g'?'weight_basis':key.replace('_mm','_basis');if(parts.analytics?.[key]!=null)out.metrics[basis]=parts.analytics[basis]||null;}try{options.onProgress?.(structuredClone(out));}catch{}};
    const stage=async(name,read,apply)=>{try{signal?.throwIfAborted();const data=await abortable(read(),signal);signal?.throwIfAborted();delete out.stage_errors[name];apply(data);}catch(e){if(signal?.aborted)throw e;out.stage_errors[name]=e.message;}finally{if(!signal?.aborted){out.completed.push(name);out.errors=Object.entries(out.stage_errors).map(([key,value])=>key+'：'+value);emit();}}};
    // Use the 1.9.1 source order and request budgets. A slow seller tab must
    // not compete with both consumer endpoints or lose its response early.
    await stage('商品详情',()=>publicRead('product:'+item.item_id,()=>productDetails(item,signal),options.force,signal),product=>{parts.product=product.metrics;Object.assign(out,product);out.sources.push('ozon-product');if(product.specification_error)out.stage_errors['商品规格']=product.specification_error;});
    await stage('卖家分析',()=>send({type:'READ_ANALYTICS',sku:item.item_id,force:options.force===true}),analytics=>{parts.analytics=analytics.metrics;out.seller_source=analytics.seller_source;if(analytics.error)out.stage_errors['卖家分析']=analytics.error;else out.sources.push('seller-analytics-monthly');if(analytics.weight_error)out.stage_errors['商品规格']=analytics.weight_error;});
    await stage('跟卖列表',()=>publicRead('sellers:'+item.item_id,()=>sellerList(item.item_id,signal),options.force,signal),sellers=>{parts.sellers=sellers.metrics;out.seller_coverage=sellers.coverage;out.seller_pages=sellers.pages;if(sellers.error)out.stage_errors['跟卖列表']=sellers.error;else out.sources.push('ozon-sellers');});
    return out;
  };
  P.mergeEnrichment=(item,data)=>{
    if(!data)return item;const result=structuredClone(item);result.detail||={};
    if(data.title)result.title=data.title;
    if(data.price!=null&&data.currency){result.price=data.price;result.detail.currency=data.currency;result.errors=(result.errors||[]).filter(e=>e.field!=='price');result.detail.errors=result.errors;}
    if(data.images?.length){result.detail.images=data.images;result.cover_image=data.images[0];}
    result.detail.metrics={...result.detail.metrics,...data.metrics};
    for(const key of ['weight_g','length_mm','width_mm','height_mm'])if(data.metrics?.[key]!=null){const basis=key==='weight_g'?'weight_basis':key.replace('_mm','_basis');result.detail.metrics[basis]=data.metrics[basis]||null;}
    if(data.seller_coverage==='returned_sellers'&&data.metrics?.follower_count==null)result.detail.metrics.follower_count=null;
    if(data.metrics?.category)result.detail.category=data.metrics.category;
    result.detail.data_sources=data.sources;result.detail.enrichment_errors=data.errors;result.detail.enriched_at=data.at;result.detail.seller_coverage=data.seller_coverage;result.detail.seller_pages=data.seller_pages;result.detail.seller_source=data.seller_source;
    result.detail.specification_status=data.specification_status;
    result.detail.specification_error=data.specification_error;
    return result;
  };
})();
