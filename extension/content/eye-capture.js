// Observe only recognized own-product reports. Never send or alter seller requests.
(() => {
  if (!['seller.ozon.ru','seller.ozonru.cn','seller.lotmi.cn'].includes(location.hostname)||globalThis.__erpEyeCapture) return;
  globalThis.__erpEyeCapture=true;
  let enabled=false, sequence=0, generation=0,recordCompany='';
  const company=()=>document.cookie.split(';').map(s=>s.trim()).find(s=>s.startsWith('sc_company_id='))?.slice('sc_company_id='.length)||'';
  const apiOrigin=({'seller.ozon.ru':'https://api.seller.ozon.ru','seller.lotmi.cn':'https://api.seller.lotmi.cn'})[location.hostname]||location.origin;
  const pathOf=value=>{
    try {
      const u=new URL(value,location.origin);
      const path=u.pathname.replace(/\/$/,'');
      return [location.origin,apiOrigin].includes(u.origin)&&/^\/api\/site\/seller-analytics\/(?:products|my|graphs)\/data(?:\/v\d+)?$/.test(path)?path:'';
    }catch{return '';}
  };
  const clean=v=>{
    if(Array.isArray(v))return v.map(clean);
    if(v&&typeof v==='object')return Object.fromEntries(Object.keys(v).sort().filter(k=>!['offset','limit','page','pageSize','page_size','cursor'].includes(k)).map(k=>[k,clean(v[k])]));
    return v;
  };
  const date=v=>typeof v==='string'&&/^\d{4}-\d{2}-\d{2}(?:T.*)?$/.test(v)?v.slice(0,10):'';
  const post=data=>window.postMessage({source:'erp-eye',...data},location.origin);
  let loadedTimer,loadedSignature='';
  function captureLoaded(){
    if(!enabled||company()!==recordCompany)return;
    try{
      post({phase:'report-state',diagnostic:globalThis.OzonERPEyeReport?.describeLoaded()||{stage:'not_initialized'}});
      const report=globalThis.OzonERPEyeReport?.readLoaded();
      if(!report)return;
      const current=company();
      if(!/^\d{1,30}$/.test(current))return;
      const body=JSON.stringify(report.filters);
      if(body.length>20000)return;
      const payload={items:report.rows,date_from:report.range?.from||'',date_to:report.range?.to||''};
      const signature=JSON.stringify([current,body,payload]);
      if(signature===loadedSignature||signature.length>4e6)return;
      loadedSignature=signature;
      const meta={...start(),url:'/app/analytics/graphs',context:JSON.stringify(['loaded-report',current,clean(report.filters)]),scope:JSON.stringify(['loaded-report',clean(report.filters)]),offset:null,limit:null,date_from:payload.date_from,date_to:payload.date_to,period:report.range?'custom':'platform'};
      post({phase:'start',meta});post({phase:'result',meta,payload});
    }catch{}
  }
  window.addEventListener('message',e=>{
    if(e.source!==window||e.origin!==location.origin||e.data?.source!=='erp-eye-control')return;
    enabled=e.data.enabled===true;recordCompany=enabled?company():'';generation++;
    post({phase:'state',enabled});
    loadedSignature='';
    if(loadedTimer)clearInterval(loadedTimer);
    if(enabled&&typeof setInterval==='function'){captureLoaded();loadedTimer=setInterval(captureLoaded,1200);}
  });
  function begin(path,body,headerCompany,request){
    if(!enabled||request.generation!==generation||!path)return null;
    const current=request.company;
    if(!/^\d{1,30}$/.test(current)||current!==company()||headerCompany&&headerCompany!==current)return null;
    let input;
    try{input=body?JSON.parse(body):{};}catch{return null;}
    if(!input||typeof input!=='object'||Array.isArray(input))return null;
    const context=JSON.stringify([path,current,clean(input)]);
    if(context.length>20000)return null;
    const scopeInput=JSON.parse(JSON.stringify(input),(k,v)=>['date_from','date_to','dateFrom','dateTo','dateRange','date_range','period'].includes(k)?undefined:v);
    const scope=JSON.stringify([path,clean(scopeInput)]);
    const filter=input.filter||input,range=input.dateRange||filter.dateRange||input.date_range||filter.date_range||{};
    const pagination=input.pagination||input;
    const meta={...request,context,scope,url:path,date_from:date(input.date_from||input.dateFrom||filter.date_from||filter.dateFrom||range.from),date_to:date(input.date_to||input.dateTo||filter.date_to||filter.dateTo||range.to),offset:pagination.offset==null?null:Number(pagination.offset),limit:pagination.limit==null?null:Number(pagination.limit)};
    post({phase:'start',meta});return meta;
  }
  const start=()=>({seq:++sequence,started:Date.now(),company:company(),generation});
  const active=m=>m&&enabled&&m.generation===generation&&company()===m.company;
  const failed=(meta,status)=>{if(active(meta))post({phase:'error',meta,status});};
  function publish(meta,text){
    if(!active(meta))return;
    if(!text||text.length>4e6)return failed(meta,text?'size':'format');
    let payload;try{payload=JSON.parse(text);}catch{return failed(meta,'format');}
    post({phase:'result',meta,payload});
  }
  const rawFetch=window.fetch;
  if(typeof rawFetch==='function')window.fetch=function(...args){
    const [input,init]=args;
    const path=enabled&&pathOf(input?.url||input);
    if(!path)return rawFetch.apply(this,args);
    let metadata;
    try{
      const request=start();
      const header=new Headers(init?.headers||input?.headers).get('x-o3-company-id');
      metadata=typeof Request!=='undefined'&&input instanceof Request&&init?.body==null
        ?input.clone().text().then(body=>begin(path,body,header,request)).catch(()=>null)
        :begin(path,init?.body,header,request);
    }catch{}
    const result=rawFetch.apply(this,args);
    // Clone immediately, before the caller can consume the original Response.
    result.then(async response=>{
      if(!metadata)return;
      try{
        if(!response.ok)return failed(await metadata,response.status);
        const copy=response.clone();
        publish(await metadata,await copy.text());
      }catch{failed(await metadata,'format');}
    },async()=>failed(await metadata,'network')).catch(()=>{});
    return result;
  };
  const open=XMLHttpRequest.prototype.open,send=XMLHttpRequest.prototype.send,setHeader=XMLHttpRequest.prototype.setRequestHeader;
  const requests=new WeakMap();
  XMLHttpRequest.prototype.open=function(method,url,...rest){
    requests.delete(this);
    const path=pathOf(url);if(path)requests.set(this,{path});
    return open.call(this,method,url,...rest);
  };
  XMLHttpRequest.prototype.setRequestHeader=function(name,value){
    const info=requests.get(this);
    if(info&&String(name).toLowerCase()==='x-o3-company-id')info.company=String(value);
    return setHeader.call(this,name,value);
  };
  XMLHttpRequest.prototype.send=function(body){
    const info=requests.get(this);
    if(enabled&&info){
      try{
        const meta=begin(info.path,body,info.company,start());
        if(meta)this.addEventListener('loadend',()=>{
          if(this.status<200||this.status>=300)return failed(meta,this.status||'network');
          try{publish(meta,this.responseType==='json'?JSON.stringify(this.response):this.responseText);}catch{failed(meta,'format');}
        },{once:true});
      }catch{}
    }
    return send.call(this,body);
  };
})();
