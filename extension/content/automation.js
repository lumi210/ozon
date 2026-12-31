(() => {
  if (globalThis.__erpAutomation) return;
  globalThis.__erpAutomation=true;
  const P=globalThis.OzonERP;
  let active=null;
  function waitFor(test,ms,signal) {
    return new Promise((resolve,reject)=>{
      let observer,timer;
      const clean=()=>{observer?.disconnect();clearTimeout(timer);signal?.removeEventListener('abort',abort);};
      const abort=()=>{clean();reject(Error('任务已中断'));};
      const check=()=>{try{const result=test();if(result){clean();resolve(result);}}catch(e){clean();reject(e);}};
      if(signal?.aborted)return abort();
      observer=new MutationObserver(check);observer.observe(document.documentElement,{childList:true,subtree:true,attributes:true});
      timer=setTimeout(()=>{clean();reject(Error('selector_miss: 等待页面内容超时'));},ms);
      signal?.addEventListener('abort',abort,{once:true});check();
    });
  }
  const supported={
    name:['input[name="name"]','textarea[name="name"]','input[name="title"]'],
    offer_id:['input[name="offer_id"]','input[name="offerId"]','input[name="article"]'],
    price:['input[name="price"]'],old_price:['input[name="old_price"]','input[name="oldPrice"]'],
    description:['textarea[name="description"]'],barcode:['input[name="barcode"]'],
    weight:['input[name="weight"]'],depth:['input[name="depth"]','input[name="length"]'],width:['input[name="width"]'],height:['input[name="height"]'],
  };
  const labels={name:['название товара','product name','商品名称'],offer_id:['артикул','offer id','货号'],price:['цена','price','价格'],old_price:['цена до скидки','old price'],description:['описание','description','描述'],barcode:['штрихкод','barcode','条码'],weight:['вес','weight','重量'],depth:['длина','length','长度'],width:['ширина','width','宽度'],height:['высота','height','高度']};
  function field(key,custom) {
    const spec=custom?.[key],selector=typeof spec==='string'?spec:spec?.selector;
    const hit=P.q(document,typeof selector==='string'&&selector.length<500?[selector,...supported[key]]:supported[key]);
    if(hit)return hit;
    for(const el of document.querySelectorAll('input,textarea,select')) {
      const label=el.labels?.[0]?.textContent||el.getAttribute('aria-label')||el.getAttribute('placeholder')||'';
      if(labels[key].some(text=>label.trim().toLowerCase()===text))return el;
    }
    return null;
  }
  function assign(el,value) {
    if(!['INPUT','TEXTAREA','SELECT'].includes(el.tagName)||el.type==='file'||el.disabled||el.readOnly)throw Error('字段不能填写');
    const prototype=el.tagName==='TEXTAREA'?HTMLTextAreaElement.prototype:el.tagName==='SELECT'?HTMLSelectElement.prototype:HTMLInputElement.prototype;
    Object.getOwnPropertyDescriptor(prototype,'value').set.call(el,String(value));
    el.dispatchEvent(new Event('input',{bubbles:true}));el.dispatchEvent(new Event('change',{bubbles:true}));el.dispatchEvent(new Event('blur',{bubbles:true}));
    if(el.value!==String(value))throw Error('站点未接受字段值');
  }
  async function run(msg,signal) {
    const issue=P.blocked(document,location.href);if(issue)throw Error(issue);
    if(msg.type==='PARSE_PRODUCT')return P.parseProduct(document,location.href,msg.rules);
    if(msg.type==='PARSE_PAGE')return P.pageProducts(document,location.href,msg.rules);
    if(msg.type==='PARSE_SEARCH') {
      if(!/\/search-by-image/.test(location.pathname))throw Error('请先在 Ozon 识图页面上传图片并显示结果');
      let last;
      for(let attempt=0;attempt<2;attempt++){
        try{return await waitFor(()=>{const issue=P.blocked(document,location.href);if(issue)throw Error(issue);try{const rows=P.searchResults(document,location.href);return rows.length?rows:null;}catch(e){if(!e.message.startsWith('selector_miss'))throw e;}},15000,signal);}catch(e){last=e;if(signal.aborted||!e.message.includes('超时'))throw e;}
      }
      throw last;
    }
    if(msg.type==='PARSE_PATROL') {
      if(!/\/product\//.test(location.pathname))throw Error('巡查仅支持 Ozon 商品详情页');
      return waitFor(()=>{const issue=P.blocked(document,location.href);if(issue)throw Error(issue);try{return P.patrol(document,location.href);}catch(e){if(!e.message.startsWith('selector_miss'))throw e;}},15000,signal);
    }
    if(msg.type==='FILL_SELLER') {
      if(location.hostname!=='seller.ozon.ru')throw Error('只能在 Ozon 卖家后台填表');
      const payload=msg.payload;
      if(!payload||typeof payload!=='object'||Array.isArray(payload))throw Error('商品草稿格式无效');
      const results=[];
      for(const [key,value] of Object.entries(payload)) {
        if(signal.aborted)throw Error('填表已中断');
        if(!Object.hasOwn(supported,key)||!['string','number'].includes(typeof value)){results.push({field:key,status:'manual',error:'该字段需要在站点手动选择或上传'});continue;}
        try { const el=await waitFor(()=>field(key,msg.selectors),3000,signal);assign(el,value);results.push({field:key,status:'filled'}); }
        catch(e){if(signal.aborted)throw e;results.push({field:key,status:'failed',error:e.message});}
      }
      return {fields:results,submitted:false,message:'填写结束，请在卖家页面核对所有字段并手动提交。填写成功不代表已上架。'};
    }
    throw Error('未知页面任务');
  }
  chrome.runtime.onMessage.addListener((msg,sender,reply)=>{
    if(sender.id!==chrome.runtime.id || !sender.url?.startsWith(chrome.runtime.getURL('')))return;
    if(msg.type==='CANCEL_DOM'){active?.abort();reply({ok:true});return;}
    if(!['PARSE_PRODUCT','PARSE_PAGE','PARSE_SEARCH','PARSE_PATROL','FILL_SELLER'].includes(msg.type))return;
    if(active){reply({ok:false,error:'当前标签页已有任务，请先停止'});return;}
    active=new AbortController();
    run(msg,active.signal).then(data=>reply({ok:true,data}),e=>reply({ok:false,error:e.message})).finally(()=>{active=null;});
    return true;
  });
})();
