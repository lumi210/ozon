(() => {
  if (globalThis.__erpCollector || location.hostname === 'seller.ozon.ru') return;
  globalThis.__erpCollector = true;
  // Reloading an unpacked extension invalidates its old isolated world but can
  // leave its shadow DOM behind. Never keep buttons owned by that dead world.
  for(const old of document.querySelectorAll('[data-ozon-erp-card],#ozon-erp-assistant'))old.remove();
  const P=globalThis.OzonERP, cards=new Map();
  const send=async msg=>{let timeout;try{const res=await Promise.race([chrome.runtime.sendMessage(msg),new Promise((_,reject)=>{timeout=setTimeout(()=>reject(Error(msg.type==='READ_ANALYTICS'?'卖家分析通信超时，请检查卖家后台后重试':'插件通信超时，请刷新ERP并重新连接账号')),msg.type==='READ_ANALYTICS'?120000:msg.type?.startsWith('REFINE_')?60000:10000);})]);if(!res?.ok)throw Error(res?.error||'插件连接失败');return res.data;}finally{clearTimeout(timeout);}};
  let enabled=false,epoch=0,timer,toolbar,observer,selectorRules=[],activeDetail=null,quickCollectButton=null,quickProfitButton=null,quickListingButton=null,quickRefineButton=null;
  const autoSaved=new Set(),autoPending=new Set();
  const enriched=new Map(),pending=new Map(),queue=[],activeReads=new Set();
  // Observe the product itself: injected panels can be pushed below the viewport
  // by the site's grid, lazy layout or a previous row's expanded panel.
  const viewport=typeof IntersectionObserver==='function'?new IntersectionObserver(entries=>{for(const e of entries)if(e.isIntersecting){const entry=cards.get(e.target);if(entry){requestData(entry);viewport.unobserve(e.target);}}},{rootMargin:'100px'}):null;
  function readVisible(entry){
    if(entry.detail)return requestData(entry);
    if(typeof entry.root.getBoundingClientRect!=='function')return;
    const box=entry.root.getBoundingClientRect(),height=globalThis.innerHeight||document.documentElement.clientHeight;
    if(height>0&&box.bottom>=-100&&box.top<=height+100&&box.width>0&&box.height>0)requestData(entry);
  }
  async function requestData(entry,force=false){
    if(entry.item.platform!=='ozon')return;
    if(!P.enrich){entry.dataStatus='数据补全脚本未加载，请刷新商品页面后重试';render(entry);return;}
    const key=entry.item.item_id,existing=pending.get(key);
    if(existing){if(force&&!existing.started){const index=queue.indexOf(existing);if(index>=0){queue.splice(index,1);queue.unshift(existing);}existing.force=true;entry.dataStatus='已优先排队，等待前面的读取结束…';render(entry);pump();}return;}
    if(!force&&(enriched.has(key)||entry.readFailed))return;
    const job={entry,key,stamp:epoch,force};pending.set(key,job);if(force)queue.unshift(job);else queue.push(job);entry.dataStatus=force?'已优先排队，等待空闲读取名额…':'已加入读取队列…';render(entry);pump();
  }
  function pump(){while(enabled&&activeReads.size<2&&queue.length){const job=queue.shift();const current=cards.get(job.entry.root);if(current?.item.item_id===job.key)job.entry=current;if(job.stamp!==epoch||!job.entry.host.isConnected){if(pending.get(job.key)===job)pending.delete(job.key);continue;}activeReads.add(job);
    job.started=true;const before=job.entry;before.readFailed=false;before.dataStatus='正在按兼容模式读取详情、分析和跟卖列表…';render(before);
    let active=true,deadline;const controller=new AbortController();
    const canceled=new Promise((_,reject)=>{job.cancel=()=>{active=false;controller.abort();reject(Error('读取已取消'));};});
    let updates=Promise.resolve();
    const update=(data,final=false)=>{updates=updates.then(async()=>{
      if(!active||!enabled||job.stamp!==epoch)return;data.at=new Date().toISOString();enriched.set(job.key,data);while(enriched.size>120)enriched.delete(enriched.keys().next().value);
      const entries=[...cards.values()].filter(e=>e.item.item_id===job.key&&e.host.isConnected);
      const items=entries.map(entry=>{entry.item=P.mergeEnrichment(entry.item,data);entry.readFailed=false;entry.dataStatus=(final?'读取完成':'已完成 '+(data.completed?.length||0)+' / 3 项，其他数据继续读取中')+(data.errors?.length?'；'+data.errors.join('；'):'');render(entry);return entry.item;});
      // One rule message per stage for every duplicate card of this SKU.
      let matches;try{matches=await send({type:'MATCH_COLLECTION_BATCH',items});}catch(e){matches=items.map(()=>({allowed:false,reason:e.message}));}
      entries.forEach((entry,i)=>{if(!active||!enabled||job.stamp!==epoch||cards.get(entry.root)!==entry||entry.item!==items[i])return;entry.match=matches?.[i];render(entry);if(final)autoFavorite(entry);});
    });return updates;};
    Promise.race([Promise.resolve().then(()=>{if(active)return P.enrich(before.item,send,{force:job.force,signal:controller.signal,onProgress:data=>{if(active)update(data);}});}).then(data=>{if(active)return update(data,true);}),canceled,new Promise((_,reject)=>{deadline=setTimeout(()=>{controller.abort();reject(Error('读取超时，已释放队列；可以点击重新读取数据重试'));},180000);})]).catch(e=>{if(active&&enabled&&job.stamp===epoch)for(const entry of cards.values())if(entry.item.item_id===job.key&&entry.host.isConnected){entry.dataStatus=e.message;entry.readFailed=true;render(entry);}}).finally(()=>{const wasActive=active;active=false;controller.abort();clearTimeout(deadline);if(pending.get(job.key)===job)pending.delete(job.key);if(wasActive&&enabled&&job.stamp===epoch)for(const entry of cards.values())if(entry.item.item_id===job.key&&entry.host.isConnected){render(entry);if(!entry.readFailed)autoFavorite(entry);}activeReads.delete(job);pump();});
  }}
  async function autoFavorite(entry){
    if(entry.readFailed||pending.has(entry.item.item_id)||!enabled||!entry.match?.allowed||!entry.match.autoFavorite||(entry.item.errors||[]).length)return;
    const key=entry.item.platform+':'+entry.item.item_id+':'+entry.match.ruleId+':'+JSON.stringify(entry.item.detail?.metrics||{});
    if(autoSaved.has(key)||autoPending.has(key))return;
    autoPending.add(key);const stamp=epoch;
    try{const result=await send({type:'AUTO_FAVORITE',payload:entry.item});if(enabled&&stamp===epoch&&result?.favorited){autoSaved.add(key);entry.autoFavorited=true;if(entry.host.isConnected)render(entry);}}
    catch(error){if(enabled&&stamp===epoch){entry.favoriteError=error.message;if(entry.host.isConnected)render(entry);}}
    finally{autoPending.delete(key);}
  }
  const fields=[['rating','评分',''],['monthly_sales','月销量',' 件'],['monthly_revenue','月销售额',''],['turnover_pct','月周转动态','%'],['ad_cost_pct','广告费占比','%'],['promotion_days','参与促销天数',' 天'],['promotion_discount_pct','参与促销折扣','%'],['promotion_conversion_pct','促销转化率','%'],['paid_promotion_days','付费推广天数',' 天'],['card_views','商品卡浏览量',''],['card_cart_pct','商品卡加购率','%'],['search_views','搜索目录浏览量',''],['search_cart_pct','搜索目录加购率','%'],['exposure_conversion_pct','展示转化率','%'],['card_click_pct','商品点击率','%'],['return_cancel_pct','退货取消率','%'],['weight_g','重量',' g'],['listing_days','上架时间',' 天'],['follower_count','跟卖人数',' 人'],['follower_min_price','跟卖最低价','']];
  const css=`:host{all:initial;display:block;width:100%;min-width:0;font:12px/1.65 system-ui,'Microsoft YaHei',sans-serif;color:#09090b;box-sizing:border-box}*{box-sizing:border-box}section{margin:10px 0 4px;padding:14px;border:1px solid #e4e4e7;border-radius:12px;background:var(--erp-bg,#fafafa);text-align:left;overflow-wrap:anywhere}header{display:flex;align-items:center;justify-content:space-between;gap:8px;margin-bottom:10px}b{font-size:14px;color:#09090b}button{cursor:pointer;font:inherit;border:1px solid #e4e4e7;border-radius:8px;background:#fff;color:#005bff;padding:5px 9px}button:disabled{opacity:.5;cursor:default}.primary{background:#005bff;border-color:#005bff;color:#fff}.tag{display:inline-block;background:#ebf2ff;color:#005bff;border-radius:4px;padding:1px 6px;margin-bottom:7px}.title{font-weight:600;margin-bottom:7px}.row{display:flex;gap:4px;margin:2px 0}.label{color:#52525b;flex-shrink:0}.value{color:#005bff;font-weight:600}.unknown{color:#a1a1aa;font-weight:400}.actions{display:flex;gap:6px;margin-top:10px}.status{margin:8px 0 0;color:#52525b;font-size:11px}.blocked{color:#b34b25}.note{border-top:1px solid #e4e4e7;margin-top:9px;padding-top:8px;color:#71717a;font-size:10px}`;
  const node=(tag,text,parent,cls)=>{const el=document.createElement(tag);if(text!=null)el.textContent=text;if(cls)el.className=cls;parent?.appendChild(el);return el;};
  function button(parent,text,action,cls){const el=node('button',text,parent,cls);el.type='button';el.onclick=async e=>{e.preventDefault();e.stopPropagation();try{await action(el);}catch(error){const status=parent.getRootNode().querySelector('[role="status"]');if(status)status.textContent=error.message;}};return el;}
  function shell(host){const shadow=host.attachShadow({mode:'open'});node('style',css,shadow);host.addEventListener('click',e=>e.stopPropagation());host.addEventListener('pointerdown',e=>e.stopPropagation());return shadow;}
  function row(parent,label,value){const r=node('div',null,parent,'row');node('span',label+'：',r,'label');node('span',value==null||value===''?'未提供':String(value),r,value==null||value===''?'unknown':'value');}
  function manuallyCollectable(item){return !!item&&['1688','pdd'].includes(item.platform)&&P.validProductTitle(item.title,item.platform)&&!!item.item_id&&/^\d+(?:\.\d{1,4})?$/.test(String(item.price))&&Number(item.price)>0&&![...(item.errors||[]),...(item.detail?.errors||[])].some(e=>e.field==='title'||e.field==='price');}
  function canCollect(entry){return !!entry&&(entry.manualConfirmed||entry.item.platform!=='pdd'||entry.item.detail?.images?.length>0)&&((entry.match?.allowed===true&&!(entry.item.errors||[]).length)||manuallyCollectable(entry.item))&&!entry.collecting&&!entry.collected;}
  function isPddDetail(){return P.platform(location.hostname)==='pdd'&&!!P.itemID(location.href);}
  function updateQuickCollect(){if(!quickCollectButton)return;if(quickRefineButton)quickRefineButton.disabled=!activeDetail||!['1688','pdd','ozon'].includes(activeDetail.item.platform);quickCollectButton.disabled=!canCollect(activeDetail)&&!isPddDetail();quickCollectButton.textContent=activeDetail?.collected?'已采集':'采集商品';if(quickProfitButton){quickProfitButton.hidden=!!activeDetail&&activeDetail.item.platform!=='ozon';quickProfitButton.disabled=!activeDetail?.calculator;}if(quickListingButton){quickListingButton.hidden=!!activeDetail&&activeDetail.item.platform!=='ozon';quickListingButton.disabled=!activeDetail||activeDetail.item.platform!=='ozon'||activeDetail.match?.allowed!==true||(activeDetail.item.errors||[]).length>0;}}
  async function collectEntry(entry,btn){if(!entry)throw Error('请先打开商品详情页');if(entry.collected)return;if(!canCollect(entry))throw Error(entry.match?.reason||'商品信息未完整识别，请核对标题和价格后重试');entry.collecting=true;btn.disabled=true;if(entry.collectionStatus)entry.collectionStatus.textContent='正在保存…';updateQuickCollect();try{const payload=structuredClone(entry.item);delete payload.errors;const manual=['1688','pdd'].includes(payload.platform)&&entry.match?.allowed!==true;const data=await send({type:manual?'COLLECT_MANUAL':'COLLECT',payload});entry.collected=true;entry.collectionID=data.id;if(entry.collectionStatus)entry.collectionStatus.textContent=(manual?'已手动采集（未匹配筛选规则）· ':'已保存到采集箱 · ')+data.id;btn.textContent='已采集';}catch(error){if(entry.collectionStatus)entry.collectionStatus.textContent=error.message;throw error;}finally{entry.collecting=false;btn.disabled=entry.collected||!canCollect(entry);updateQuickCollect();}}
  async function copyImages(item,status){
    const urls=(item.detail?.images||[item.cover_image]).filter(u=>/^https?:\/\//.test(u)).slice(0,30);
    if(!urls.length)throw Error('未读取到商品图片');
    try{
      if(typeof ClipboardItem==='undefined'||!navigator.clipboard?.write)throw Error('剪贴板图片不可用');
      const png=fetch(urls[0],{credentials:'omit',signal:AbortSignal.timeout(10000)}).then(async res=>{if(!res.ok)throw Error('图片读取失败');const blob=await res.blob();if(blob.size>10*1024*1024)throw Error('图片超过 10MB');const bitmap=await createImageBitmap(blob);if(bitmap.width*bitmap.height>25000000){bitmap.close();throw Error('图片尺寸过大');}const canvas=document.createElement('canvas');canvas.width=bitmap.width;canvas.height=bitmap.height;canvas.getContext('2d').drawImage(bitmap,0,0);bitmap.close();return new Promise((resolve,reject)=>canvas.toBlob(b=>b?resolve(b):reject(Error('图片转换失败')),'image/png'));});
      await navigator.clipboard.write([new ClipboardItem({'image/png':png})]);status.textContent='已复制商品主图';
    }catch{try{await navigator.clipboard.writeText(urls.join('\n'));status.textContent='图片站点限制读取，已改为复制 '+urls.length+' 张图片链接';}catch{const area=node('textarea',urls.join('\n'),status.parentElement);area.readOnly=true;area.setAttribute('aria-label','商品图片链接');area.select();status.textContent='浏览器未授予剪贴板权限，请复制下方图片链接';}}
  }
  function openManualPddForm(){
    const section=toolbar?.shadowRoot?.querySelector('section');if(!section)return;
    section.querySelector('[data-pdd-manual-form]')?.remove();
    let parsed;try{parsed=activeDetail?.item||P.parseProduct(document,location.href,selectorRules);}catch{}
    const form=node('div',null,section,'pdd-manual-form');form.setAttribute('data-pdd-manual-form','');node('style','input{display:block;width:100%;box-sizing:border-box;margin:4px 0 8px;padding:7px;border:1px solid #d4d4d8;border-radius:6px;font:inherit;color:#09090b;background:#fff}',form);
    node('label','商品标题',form,'status');const title=node('input',null,form);title.type='text';title.maxLength=500;title.placeholder='请输入商品标题';title.value=P.validProductTitle(parsed?.title,'pdd')?parsed.title:'';
    node('label','商品售价（CNY）',form,'status');const priceInput=node('input',null,form);priceInput.type='number';priceInput.min='0.0001';priceInput.step='0.0001';priceInput.placeholder='请输入当前售价';priceInput.value=parsed?.errors?.some(e=>e.field==='price')?'':String(parsed?.price||'');
    const status=node('p',parsed?.detail?.images?.length?'请核对商品标题和售价后提交。':'未读取到商品主图，请先等待页面图片加载后重试；继续手动采集只保存已填写的信息，图片需在刊登页补充。',form,'status');status.setAttribute('role','status');
    button(form,'确认采集',async btn=>{const item={...(parsed||{}),platform:'pdd',item_id:P.itemID(location.href),url:location.href,title:title.value.trim(),price:P.price(priceInput.value)||'0',detail:{...(parsed?.detail||{}),currency:'CNY',images:parsed?.detail?.images||[],skus:parsed?.detail?.skus||[],attributes:parsed?.detail?.attributes||{},metrics:parsed?.detail?.metrics||{},errors:[]},errors:[]};const entry={item,manualConfirmed:true,match:{allowed:false,reason:'手动采集'},collecting:false,collected:false};if(!manuallyCollectable(item)){status.textContent='请填写商品标题和大于 0 的有效售价。';return;}status.textContent='正在提交到 ERP 采集箱…';btn.disabled=true;try{await collectEntry(entry,btn);status.textContent='采集成功，记录编号：'+entry.collectionID;btn.textContent='已采集';}catch(error){status.textContent='采集失败：'+error.message;btn.disabled=false;throw error;}},'primary');
  }
  async function quickCollect(btn){if(canCollect(activeDetail))return collectEntry(activeDetail,btn);if(isPddDetail())return openManualPddForm();throw Error('请先打开可采集的商品详情页');}
  function render(entry){
    const {host,item,match}=entry,shadow=entry.shadow;
    if(entry.detail&&item.platform!=='ozon'){
      host.hidden=true;shadow.replaceChildren();
      const section=node('section',null,shadow);node('strong',item.title,section);row(section,'SKU',item.item_id);row(section,'来源价格',item.price+' '+(item.detail?.currency||''));
      entry.collectionStatus=node('p',entry.collected?'已保存到采集箱':'',section);entry.collectionStatus.setAttribute('role','status');return;
    }
    const savedCalculator=shadow.querySelector('.calculator');savedCalculator?.remove();shadow.querySelector('section')?.remove();shadow.querySelector('style[data-detail-style]')?.remove();
    host.style.setProperty('--erp-bg',/^#[0-9a-f]{6}$/i.test(match?.color||'')?match.color+'18':'#fafafa');
    const section=node('section',null,shadow);if(entry.detail&&item.platform=='ozon'){const detailStyle=node('style',`:host{display:block;width:320px;max-width:100%;margin:10px 0}section{background:#fff7f7}.calculator{padding:12px;background:#f0f7ff;border:1px solid #dce9fc;border-radius:12px;margin-bottom:14px}.calc-grid{display:grid;grid-template-columns:1fr 1fr;gap:7px}.calculator label{display:block;color:#69778b;font-size:10px;margin-top:6px}.calculator input,.calculator select{width:100%;min-width:0;padding:7px;border:1px solid #d5e0ef;border-radius:6px;background:#fff;color:#142f52;font:12px system-ui}.calculator form>button{margin-top:10px;width:100%}.profit-summary{padding:12px;background:white;border:1px solid #1677ff;border-radius:8px;color:#13a36b;font-weight:700}.profit-summary.loss{color:#d64545}.breakdown{font-size:11px}.breakdown .row{justify-content:space-between}.actions{display:grid;grid-template-columns:1fr 1fr}.danger{background:#ff4b58;color:white;border-color:#ff4b58}`,shadow);detailStyle.setAttribute('data-detail-style','');if(savedCalculator)section.appendChild(savedCalculator);else entry.calculator=globalThis.OzonERPDetail?.mount(section,item,send);}const head=node('header',null,section);node('b','大白鹅 · '+chrome.runtime.getManifest().version,head);button(head,'参数设置',()=>send({type:'OPEN_RULES'}));
    node('div',match?.tag?'选品标签 · '+match.tag:'商品采集信息',section,'tag');
    if(entry.autoFavorited)node('div','已自动加入收藏夹',section,'status');if(entry.favoriteError)node('div','自动收藏：'+entry.favoriteError,section,'status blocked');node('div',item.title,section,'title');row(section,'SKU',item.item_id);
    row(section,'价格',(item.errors||[]).some(e=>e.field==='price')?null:item.price+' '+(item.detail?.currency||'（币种未提供）'));
    const m=item.detail?.metrics||{};
    row(section,'类目',item.detail?.category||m.category);row(section,'品牌',m.brand_name||(m.brand==='unbranded'?'无品牌':m.brand==='branded'?'有品牌':null));row(section,'评论数',m.review_count);
    const missingSpec=item.detail?.specification_status==='checked'?'已查规格，未提供':item.detail?.specification_status==='failed'?'完整规格读取失败':null;
    for(const [key,label,unit] of fields){let v=m[key];if(key==='weight_g'){row(section,m.weight_basis==='package'?'包装重量':m.weight_basis==='product'?'商品重量':label,v!=null?v+unit:missingSpec);continue;}if(key==='turnover_pct'&&v==null&&m.turnover_status==='not_provided'){row(section,label,'平台本周期未提供');continue;}if(key==='follower_count'){row(section,'跟卖总数',v!=null?v+' 人'+(item.detail?.seller_coverage==='complete_seller_list'?'（完整列表去重）':item.detail?.seller_coverage==='total_reported'?'（平台确认）':''):m.visible_seller_count!=null?'未确认（已返回 '+m.visible_seller_count+' 人）':null);continue;}if(v!=null&&v!=='')v=String(v)+unit+(key==='monthly_revenue'||key==='follower_min_price'?' '+(m[key+'_currency']||item.detail?.currency||''): '');row(section,label,v);}
    row(section,'发货模式',m.fulfillment||(m.fulfillment_status==='not_provided'?'平台未提供':null));
    const dimensions=['length_mm','width_mm','height_mm'],known=dimensions.filter(key=>m[key]!=null),bases=new Set(known.map(key=>m[key.replace('_mm','_basis')]||'unknown'));
    if(bases.size>1){for(const [i,label] of ['长','宽','高'].entries()){const key=dimensions[i],basis=m[key.replace('_mm','_basis')];row(section,(basis==='package'?'包装':basis==='product'?'商品':'')+label,m[key]!=null?m[key]+' mm':null);}}
    else row(section,(bases.has('package')?'包装':bases.has('product')?'商品':'')+'长 × 宽 × 高',known.length?dimensions.map(key=>m[key]??'—').join(' × ')+' mm':missingSpec);
    row(section,'上架日期',m.listing_date);row(section,'跟卖最高价',m.follower_max_price!=null?m.follower_max_price+' '+(m.follower_max_price_currency||item.detail?.currency||''):null);
    const status=node('p',entry.collected?'已保存到采集箱 · '+entry.collectionID:match?.reason||'正在检查采集规则…',section,'status'+(match?.allowed===false?' blocked':''));status.setAttribute('role','status');entry.collectionStatus=status;
    if(item.platform==='ozon'){if(item.detail?.seller_source)row(section,'分析来源','公司 '+item.detail.seller_source.company+' · 月度');node('p',entry.dataStatus||item.detail?.enrichment_errors?.join('；')||'进入可视区域后自动读取详情及已登录卖家后台的月度分析数据。',section,'status');const queued=pending.get(item.item_id);const reread=button(section,queued?.started?'读取中…':queued?'优先读取':'重新读取数据',()=>requestData(entry,true));reread.disabled=queued?.started===true;button(section,'选择卖家数据来源',()=>send({type:'OPEN_SELLER_SOURCE'}));if(m.visible_seller_count!=null)row(section,'已返回卖家数',m.visible_seller_count+'（接口已返回范围）');}
    const actions=node('div',null,section,'actions');if(entry.detail){const publish=button(actions,'一键上架',()=>send({type:'OPEN_PUBLISH',payload:entry.item}),'danger');publish.disabled=item.platform!=='ozon'||match?.allowed!==true||(item.errors||[]).length>0;button(actions,'编辑上架',()=>send({type:'EDIT_LISTING',payload:entry.item}),'primary');button(actions,'复制图片',()=>copyImages(entry.item,status));}
    const collect=button(actions,entry.collected?'已采集':'采集商品',btn=>collectEntry(entry,btn),'primary');entry.collectButton=collect;
    collect.disabled=!canCollect(entry);
    button(actions,'补充 / 批量采集',()=>send({type:'WORKSPACE'}));
    node('div',entry.detail?'一键上架需选择店铺并确认售价；编辑上架会保存到采集箱并打开 ERP 草稿。':'仅显示本页真实数据；未提供的指标不推算。点击采集才会保存。',section,'note');
  }
  function makeToolbar(){
    if(toolbar?.isConnected)return;
    toolbar=document.createElement('div');toolbar.id='ozon-erp-assistant';
    const shadow=shell(toolbar);node('style',`:host{position:fixed;right:16px;bottom:22px;z-index:2147483646;width:152px}section{background:white;box-shadow:0 8px 32px #17375924;padding:12px;border-radius:14px}button{display:block;width:100%;margin-top:7px;transition:background .15s,transform .15s}button:active{transform:translateY(1px)}header{margin:0}.collapse{width:auto;margin:0;border:0;color:#7b8798;font-size:10px;padding:3px}.refine{background:#eaf2ff;color:#285dad;border-color:#d2e1fa;font-weight:600}.collapsed>button,.collapsed>p{display:none}header b{font-size:13px}`,shadow);
    const section=node('section',null,shadow);const barHead=node('header',null,section);node('b','大白鹅',barHead);const collapse=button(barHead,'收起',()=>{const reduced=section.classList.toggle('collapsed');collapse.textContent=reduced?'展开':'收起';collapse.setAttribute('aria-expanded',String(!reduced));},'collapse');collapse.setAttribute('aria-expanded','true');quickProfitButton=button(section,'计算利润',()=>{if(!activeDetail?.calculator)throw Error('请先进入 Ozon 商品详情页');activeDetail.calculator.focus();});quickListingButton=button(section,'一键上架',()=>{if(!activeDetail)throw Error('请先进入商品详情页');return send({type:'OPEN_PUBLISH',payload:activeDetail.item});});quickCollectButton=button(section,'采集商品',quickCollect,'primary');
    button(section,'复制图片',()=>{if(!activeDetail)throw Error('请先打开商品详情');return copyImages(activeDetail.item,section.querySelector('[role="status"]'));});
    quickRefineButton=button(section,'AI 精铺',()=>{if(!activeDetail)throw Error('请先打开商品详情');if(!globalThis.OzonERPRefine)throw Error('请重新加载新版插件并刷新商品页');globalThis.OzonERPRefine.open(activeDetail.item,send);},'refine');
    updateQuickCollect();button(section,'打开工作台',()=>send({type:'WORKSPACE'}),'primary');button(section,'采集参数设置',()=>send({type:'OPEN_RULES'}));button(section,'进入 ERP',()=>send({type:'OPEN_ERP'}));button(section,'关闭页面增强',async()=>{setEnabled(false);await send({type:'HIDE_PANEL'});});node('p','商品信息增强已开启',section,'status').setAttribute('role','status');document.documentElement.appendChild(toolbar);
  }
  function clear(){for(const entry of cards.values()){viewport?.unobserve(entry.root);entry.host.remove();}cards.clear();queue.length=0;pending.clear();enriched.clear();autoSaved.clear();autoPending.clear();activeDetail=null;toolbar?.remove();
    // A new account/source/panel must not wait for discarded jobs' 180s deadline.
    // Track jobs by identity so late cleanup cannot release a newer read's slot.
    for(const job of activeReads)job.cancel();activeReads.clear();
  }
  async function scan(){
    if(!enabled)return;
    const stamp=epoch;
    if(P.blocked(document,location.href)){clear();return;}
    makeToolbar();
    activeDetail=null;
    const rows=P.productCards(document,location.href,selectorRules),seen=new Set();
    // Detail pages can also contain recommendation cards. Keep the current product separate.
    try{const current=P.pageProducts(document,location.href,selectorRules).find(item=>item.url===P.cleanURL(location.href,location.href));const anchor=document.querySelector('[data-widget="webPrice"]')||document.querySelector('h1')||document.querySelector('[class*="goodsName"],[class*="goods-name"],[class*="goodsTitle"],[class*="groupPrice"],[class*="group-price"],[class*="goods-price"],[class*="goodsPrice"]')||(P.platform(location.hostname)==='pdd'?document.body:null);if(current&&anchor&&!rows.some(r=>r.root===anchor))rows.unshift({root:anchor,item:current,detail:true});}catch{}
    for(const {root,item:originalItem,detail=false} of rows.slice(0,100)){
      const item=P.mergeEnrichment?P.mergeEnrichment(originalItem,enriched.get(originalItem.item_id)):originalItem;
      // Compare source DOM only. Enrichment changes must not replace a queued
      // panel or lose its observer/status on the next DOM mutation.
      seen.add(root);const fingerprint=JSON.stringify({...originalItem,detail:{...originalItem.detail,parsed_at:undefined},isDetail:detail});
      let entry=cards.get(root);
      if(entry?.fingerprint===fingerprint&&entry.host.isConnected){if(detail)activeDetail=entry;readVisible(entry);continue;}
      if(entry?.item.item_id===item.item_id&&entry.host.isConnected){entry.item=item;entry.fingerprint=fingerprint;render(entry);if(detail)activeDetail=entry;readVisible(entry);continue;}
      if(entry){viewport?.unobserve(root);entry.host.remove();}
      const host=document.createElement('div');host.setAttribute('data-ozon-erp-card','');
      entry={host,item,root,detail,fingerprint,shadow:shell(host),match:null};cards.set(root,entry);render(entry);if(detail){if(item.platform!=='ozon')document.documentElement.appendChild(host);else if(root===document.body)root.appendChild(host);else root.insertAdjacentElement('afterend',host);activeDetail=entry;}else root.appendChild(host);viewport?.observe(root);readVisible(entry);
    }
    for(const [root,entry] of cards)if(!seen.has(root)||!root.isConnected){viewport?.unobserve(root);entry.host.remove();cards.delete(root);}
    const entries=[...cards.values()].slice(0,100);if(!entries.length){updateQuickCollect();return;}const checkedItems=entries.map(e=>e.item);
    let matches;try{matches=await send({type:'MATCH_COLLECTION_BATCH',items:entries.map(e=>e.item)});}catch(error){matches=entries.map(()=>({allowed:false,reason:error.message}));}
    if(!enabled||stamp!==epoch)return;
    entries.forEach((entry,i)=>{if(cards.get(entry.root)!==entry||entry.item!==checkedItems[i])return;const next=matches[i];if(JSON.stringify(entry.match)!==JSON.stringify(next)){entry.match=next;render(entry);autoFavorite(entry);}});updateQuickCollect();
  }
  // Keep the first deadline: countdowns, carousels and live prices can mutate
  // more often than 350ms and must not starve the initial scan indefinitely.
  function schedule(){if(!enabled||timer!=null)return;timer=setTimeout(()=>{timer=null;scan().catch(()=>{});},350);}
  function setEnabled(value){enabled=value;epoch++;clearTimeout(timer);timer=null;clear();if(enabled)schedule();}
  observer=new MutationObserver(records=>{if(records.some(r=>r.type==='attributes'||r.type==='characterData'||[...r.addedNodes,...r.removedNodes].some(n=>n.nodeType===1&&!n.matches?.('[data-ozon-erp-card],#ozon-erp-assistant'))))schedule();});
  observer.observe(document.documentElement,{childList:true,characterData:true,subtree:true,attributes:true,attributeFilter:['href','src','data-price','hidden','aria-hidden']});
  addEventListener('popstate',schedule);addEventListener('pageshow',schedule);
  addEventListener('scroll',()=>{if(enabled)for(const entry of cards.values())readVisible(entry);},{passive:true});
  addEventListener('resize',()=>{if(enabled)for(const entry of cards.values())readVisible(entry);});
chrome.runtime.onMessage.addListener((msg,sender)=>{if(sender.id!==chrome.runtime.id||msg?.type!=='ERP_PANEL_REFRESH')return;setEnabled(msg.showPanel!==false);});
  let pageURL=location.href;const lifecycle=setInterval(()=>{if(!chrome.runtime?.id){setEnabled(false);observer.disconnect();clearInterval(lifecycle);}else if(pageURL!==location.href){pageURL=location.href;schedule();}},2000);
  send({type:'PANEL_STATE'}).then(s=>setEnabled(s.showPanel)).catch(()=>{});
  send({type:'RULES'}).then(r=>{selectorRules=r||[];schedule();}).catch(()=>{});
})();


