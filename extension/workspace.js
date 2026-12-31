import { send, ozonURL, nextMorning } from './shared.js';
import './content/parser.js';
import {RANGE_FIELDS,FULFILLMENTS,evaluateRules} from './collection-rules.js';
const $=id=>document.getElementById(id);
let account='', product=null, results=[], batches=0, payloads=[], importID='', job=null, running=false, paused=false, taskTab=null, fillTab=null;
let pageItems=[], tabInfo=new Map(), collecting=false;
let selectionRules=[],rulesContext='';
async function loadCollectionRules(){const d=await send({type:'GET_COLLECTION_RULES'});selectionRules=d.rules||[];rulesContext=d.context||'';$('ruleSummary').textContent='已启用 '+selectionRules.filter(r=>r.enabled).length+' 条采集规则 · 按优先级匹配';}
handle('collectionRules',()=>chrome.tabs.create({url:chrome.runtime.getURL('rules.html')}));
handle('reloadRules',async()=>{await loadCollectionRules();if(pageItems.length)renderPage();if(results.length)renderSearch();notice('采集规则已更新。');});
const notice=(text,error=false)=>{$('notice').textContent=text;$('notice').classList.toggle('error',error);};
const showPage=name=>{document.querySelectorAll('main>section').forEach(el=>el.hidden=el.id!==name);document.querySelectorAll('nav button').forEach(el=>el.classList.toggle('active',el.dataset.page===name));};
document.querySelectorAll('nav button').forEach(el=>el.onclick=()=>showPage(el.dataset.page));
function handle(id, fn){$(id).onclick=async()=>{const button=$(id);button.disabled=true;try{await fn();}catch(e){notice(e.message,true);}finally{button.disabled=false;}};}
async function guard(){const st=await send({type:'STATE'});if(!st.connected||st.accountKey!==account)throw Error('ERP 已断开或账号已变更，请重新打开工作台');return st;}
async function api(path,body={},method='POST'){await guard();return send({type:'API',path,body,method});}
function selectedTab(){const id=Number($('tab').value);if(!id)throw Error('请选择站点标签页');return id;}
function selectedShop(){const id=$('shop').value;if(!id)throw Error('请选择 ERP 店铺');return id;}
async function dom(id,msg,timeout=35000){await guard();
  if(['PARSE_PAGE','PARSE_PRODUCT'].includes(msg.type)){
    const tab=await chrome.tabs.get(id),url=new URL(tab.url);
    if(!['https:','http:'].includes(url.protocol))throw Error('请选择普通商品网页');
    if(!await chrome.permissions.contains({origins:[url.origin+'/*']}))throw Error('请先点击「授权读取所选网站」，再读取商品');
    await chrome.scripting.executeScript({target:{tabId:id},files:['content/parser.js','content/ozon-data.js','content/enrichment.js','content/detail.js','content/refine.js','content/collector.js','content/automation.js']});
  }
  let timer;try{return await Promise.race([chrome.tabs.sendMessage(id,msg).then(res=>{if(!res?.ok)throw Error(res?.error||'页面脚本尚未准备好，请刷新目标页面');return res.data;}),new Promise((_,reject)=>{timer=setTimeout(()=>reject(Error('页面操作超时，请检查目标标签页')),timeout);})]);}finally{clearTimeout(timer);}}
async function tabs(){
  const current=$('tab').value;const all=await chrome.tabs.query({});tabInfo=new Map(all.map(tab=>[tab.id,tab]));$('tab').replaceChildren();
  const empty=document.createElement('option');empty.value='';empty.textContent='选择已打开的商品 / 卖家 / 识图页';$('tab').appendChild(empty);
  for(const tab of all){if(!/^https?:\/\//.test(tab.url||''))continue;const option=document.createElement('option');option.value=String(tab.id);option.textContent=(tab.title||tab.url).slice(0,70);$('tab').appendChild(option);}
  $('tab').value=current;
}
async function refresh(){
  const st=await send({type:'STATE'});if(account&&account!==st.accountKey)throw Error('ERP 账号已变更，请重新打开工作台');
  account=st.accountKey||'';$('connection').textContent=st.connected?'ERP 已连接 · v'+st.version:'ERP 未连接';
  if(!st.connected){notice('请先打开 ERP 插件中心，点击连接当前账号。',true);return;}
  const d=await api('/api.chrome/check_data');const current=$('shop').value;$('shop').replaceChildren();
  const empty=document.createElement('option');empty.value='';empty.textContent='请选择店铺';$('shop').appendChild(empty);
  for(const shop of d.shops){const option=document.createElement('option');option.value=String(shop.id);option.textContent=shop.name;$('shop').appendChild(option);}
  $('shop').value=current;
  $('health').textContent=`店铺 ${d.shop_total} 家 · API 异常 ${d.api_invalid} 家 · 缺少 Cookie ${d.cookie_missing} 家\n会员 VIP ${d.user.vip_level} · 毛豆 ${d.user.bean} · 日刊登额度 ${d.daily_quota}`;
  notice('已连接 ERP。所有上传均发送到 '+st.apiBase+'。');
}
handle('tabs',tabs);handle('refresh',refresh);handle('settings',()=>chrome.runtime.openOptionsPage());
handle('authorize',async()=>{
  const tab=tabInfo.get(selectedTab());if(!tab)throw Error('请刷新标签页列表');
  const origin=new URL(tab.url).origin;
  if(!await chrome.permissions.request({origins:[origin+'/*']}))throw Error('网站访问未获授权');
  notice('已授权 '+origin+'，点击「读取本页商品」开始预览。');
});
function preview(item){product=item;$('productPreview').hidden=false;$('title').value=item.title;$('price').value=item.errors?.some(e=>e.field==='price')?'':item.price;$('currency').value=item.detail.currency||'';$('productURL').textContent=item.url;
  $('productDetail').textContent=JSON.stringify({平台:item.platform,商品ID:item.item_id,图片:item.detail.images,SKU:item.detail.skus,属性:item.detail.attributes,未识别字段:item.errors},null,2);
  renderMetrics(item);$('singleMatch').textContent=evaluateRules(selectionRules,item).reason;
}
function renderMetrics(item){$('metricFields').replaceChildren();
 const metrics=item.detail.metrics||={};
 for(const [key,label,unit,max] of RANGE_FIELDS.filter(([key])=>key!=='price')){const group=document.createElement('div'),caption=document.createElement('label'),input=document.createElement('input');caption.textContent=label+(unit?'（'+unit+'）':'');input.type='number';input.min='0';input.step='any';if(max)input.max=String(max);input.value=metrics[key]??'';input.placeholder='未读取，可核对后补充';input.setAttribute('aria-label',label);input.oninput=()=>{if(input.value.trim()==='')delete metrics[key];else metrics[key]=Number(input.value);$('singleMatch').textContent=evaluateRules(selectionRules,item).reason;if(pageItems.length)renderPage();};group.append(caption,input);$('metricFields').appendChild(group);}
 for(const [key,label,options] of [['brand','品牌',[['','未读取'],['branded','有品牌'],['unbranded','无品牌']]],['fulfillment','发货模式',[['','未读取'],...FULFILLMENTS.filter(([v])=>v!=='any')]]]){const group=document.createElement('div'),caption=document.createElement('label'),select=document.createElement('select');caption.textContent=label;select.setAttribute('aria-label',label);for(const [value,label] of options){const option=document.createElement('option');option.value=value;option.textContent=label;select.appendChild(option);}select.value=metrics[key]||'';select.onchange=()=>{if(select.value)metrics[key]=select.value;else delete metrics[key];$('singleMatch').textContent=evaluateRules(selectionRules,item).reason;if(pageItems.length)renderPage();};group.append(caption,select);$('metricFields').appendChild(group);}
}
for(const id of ['title','price','currency'])$(id).oninput=()=>{if(!product)return;product.title=$('title').value;product.price=$('price').value;product.detail.currency=$('currency').value.trim().toUpperCase();product.errors=(product.errors||[]).filter(e=>e.field!=='price'||!/^\d+(\.\d{1,4})?$/.test(product.price));if(pageItems.length)renderPage();};
function renderPage(){
  $('pageList').hidden=false;$('pageRows').replaceChildren();$('pageAll').checked=false;
  pageItems.forEach((item,index)=>{
    const match=evaluateRules(selectionRules,item);
    const tr=document.createElement('tr'),cell=()=>{const td=document.createElement('td');tr.appendChild(td);return td;};
    if(match.rule?.color)tr.style.backgroundColor=match.rule.color;
    const check=document.createElement('input');check.type='checkbox';check.dataset.index=String(index);check.disabled=!!item.collected_id||!match.allowed;check.setAttribute('aria-label','选择 '+item.title);cell().appendChild(check);
    const imgCell=cell();if(item.cover_image){const img=document.createElement('img');img.src=item.cover_image;img.alt='';img.referrerPolicy='no-referrer';imgCell.appendChild(img);}
    const titleCell=cell(),input=document.createElement('input');input.value=item.title;input.maxLength=500;input.setAttribute('aria-label','商品标题 '+(index+1));input.oninput=()=>item.title=input.value;titleCell.appendChild(input);
    const link=document.createElement('a');link.href=item.url;link.target='_blank';link.rel='noreferrer';link.textContent='查看来源';titleCell.appendChild(link);
    const matchText=document.createElement('small');matchText.className='rule-match';matchText.textContent=(match.rule?'标签 '+match.rule.tag+' · ':'')+match.reason;titleCell.appendChild(matchText);
    const refreshMatch=()=>{const m=evaluateRules(selectionRules,item);check.disabled=!!item.collected_id||!m.allowed;if(check.disabled)check.checked=false;tr.style.backgroundColor=m.rule?.color||'';matchText.textContent=(m.rule?'标签 '+m.rule.tag+' · ':'')+m.reason;};
    const price=document.createElement('input');price.value=item.errors?.some(e=>e.field==='price')?'':item.price;price.inputMode='decimal';price.style.width='120px';price.setAttribute('aria-label','商品价格 '+(index+1));price.oninput=()=>{item.price=price.value;item.errors=(item.errors||[]).filter(e=>e.field!=='price');refreshMatch();};cell().appendChild(price);
    const currency=document.createElement('input');currency.value=item.detail.currency||'';currency.maxLength=8;currency.style.width='80px';currency.setAttribute('aria-label','商品币种 '+(index+1));currency.oninput=()=>{item.detail.currency=currency.value.trim().toUpperCase();refreshMatch();};cell().appendChild(currency);
    const button=document.createElement('button');button.textContent=item.collected_id?'已采集 #'+item.collected_id:'编辑详情';button.disabled=!!item.collected_id;button.onclick=()=>preview(item);cell().appendChild(button);$('pageRows').appendChild(tr);
  });const accepted=pageItems.filter(item=>evaluateRules(selectionRules,item).allowed).length;$('pageStatus').textContent=`本页识别 ${pageItems.length} 个商品，符合规则 ${accepted} 个，不符合或缺失指标 ${pageItems.length-accepted} 个。最多读取 100 个；可编辑字段或在详情中补充指标后重新匹配。`;
}
handle('parse',async()=>{
  await loadCollectionRules();
  product=null;pageItems=[];$('productPreview').hidden=true;$('pageList').hidden=true;
  let rules=[];try{rules=await api('/api.selection.plugin/rule_list',{},'GET');}catch{}
  pageItems=await dom(selectedTab(),{type:'PARSE_PAGE',rules});renderPage();if(pageItems.length===1)preview(pageItems[0]);
  notice('读取完成，请勾选需要的商品并核对标题、价格和币种。');
});
handle('manual',async()=>{await guard();const tab=await chrome.tabs.get(selectedTab()),P=globalThis.OzonERP,url=P.cleanURL(tab.url,tab.url);if(!url)throw Error('请选择普通商品网页');
  product={platform:P.platform(new URL(url).hostname),item_id:P.identity(url),title:'',price:'0',url,cover_image:'',sku_count:1,detail:{currency:'',images:[],skus:[],attributes:{},source:'manual'},errors:[{field:'price',error:'manual'}]};preview(product);notice('请补充当前页商品标题、原币种价格和币种，核对来源后保存。');
});
function validProduct(item){const title=item.title.trim(),price=String(item.price).trim();if(!title||!/^\d+(\.\d{1,4})?$/.test(price)||item.errors?.some(e=>e.field==='price'))throw Error('请补齐所选商品的标题和有效价格');const match=evaluateRules(selectionRules,item);if(!match.allowed)throw Error('不符合采集规则：'+match.reason);const data={...item,title,price,detail:{...item.detail,errors:[]}};delete data.errors;delete data.collected_id;return data;}
function editedProduct(){if(!product)throw Error('请先读取商品');return validProduct({...product,title:$('title').value,price:$('price').value,detail:{...product.detail,currency:$('currency').value.trim().toUpperCase()},errors:[]});}
handle('save',async()=>{if(collecting||product?.collected_id)throw Error('该商品已采集或正在批量采集');const payload=editedProduct();await guard();const d=await send({type:'COLLECT',payload});Object.assign(product,payload,{collected_id:d.id});if(pageItems.length)renderPage();notice('已保存到 ERP 采集箱，编号 '+d.id);});
$('pageAll').onchange=()=>document.querySelectorAll('#pageRows input[type=checkbox]:not(:disabled)').forEach(el=>el.checked=$('pageAll').checked);
handle('collectPage',async()=>{
  await loadCollectionRules();
  const chosen=[...document.querySelectorAll('#pageRows input[type=checkbox]')].filter(el=>el.checked&&!el.disabled).map(el=>pageItems[Number(el.dataset.index)]);if(!chosen.length)throw Error('请勾选商品');
  const payloads=chosen.map(validProduct);collecting=true;const controls=[...document.querySelectorAll('#collect input,#collect button,#tab,#tabs')];controls.forEach(el=>el.disabled=true);let count=0;
  try{for(const [index,payload] of payloads.entries()){await guard();const d=await send({type:'COLLECT',payload});chosen[index].collected_id=d.id;count++;notice(`已采集 ${count}/${chosen.length}`);}}
  catch(e){throw Error(`已成功采集 ${count}/${chosen.length}，其余尚未采集：${e.message}`);}
  finally{collecting=false;controls.forEach(el=>el.disabled=false);renderPage();}
});
handle('favorite',async()=>{const payload=editedProduct();const d=await api('/api.product.favorite/toggle',{...payload,image:payload.cover_image});notice(d.favorited?'已收藏':'已取消收藏');});
handle('openSearch',async()=>{const tab=await chrome.tabs.create({url:'https://www.ozon.ru/search-by-image/'});await tabs();$('tab').value=String(tab.id);notice('请在 Ozon 标签页按站点流程上传图片，显示结果后回到工作台读取。');});
function renderSearch(){
  $('searchRows').replaceChildren();
  for(const [index,item] of results.entries()){
    const match=evaluateRules(selectionRules,item);
    const tr=document.createElement('tr'),check=document.createElement('input');check.type='checkbox';check.dataset.index=String(index);check.setAttribute('aria-label','选择 '+item.title);
    const first=document.createElement('td');first.appendChild(check);tr.appendChild(first);
    check.disabled=!!item.collected_id||!match.allowed;if(match.rule?.color)tr.style.backgroundColor=match.rule.color;
    const imgCell=document.createElement('td');if(item.cover_image){const img=document.createElement('img');img.src=item.cover_image;img.alt='';img.referrerPolicy='no-referrer';imgCell.appendChild(img);}tr.appendChild(imgCell);
    const title=document.createElement('td');title.className='title';const a=document.createElement('a');a.href=item.url;a.target='_blank';a.rel='noreferrer';a.textContent=item.title;title.appendChild(a);tr.appendChild(title);
    const hint=document.createElement('small');hint.className='rule-match';hint.textContent=(match.rule?'标签 '+match.rule.tag+' · ':'')+match.reason;title.appendChild(hint);const price=document.createElement('td');price.textContent=item.price;tr.appendChild(price);$('searchRows').appendChild(tr);
  }
  $('searchStatus').textContent=`已读 ${batches}/5 批 · ${results.length}/100 条。价格为 0 的商品须在采集箱补充核对。`;
}
handle('readSearch',async()=>{
  await loadCollectionRules();
  if(batches>=5)throw Error('本次已读取 5 批，请清空后重新开始');
  const rows=await dom(selectedTab(),{type:'PARSE_SEARCH'});
  const map=new Map(results.map(x=>[x.item_id,x]));rows.forEach(x=>{if(map.size<100||map.has(x.item_id))map.set(x.item_id,x);});results=[...map.values()];batches++;
  await guard();await chrome.storage.local.set({searchResults:{account,rows:results,batches}});renderSearch();notice(`已读取 ${rows.length} 条可见结果，去重后共 ${results.length} 条。`);
});
handle('resetSearch',async()=>{results=[];batches=0;await chrome.storage.local.remove('searchResults');renderSearch();});
$('selectAll').onchange=()=>document.querySelectorAll('#searchRows input').forEach(el=>el.checked=!el.disabled&&$('selectAll').checked);
handle('collectSearch',async()=>{
  await loadCollectionRules();const chosen=[...document.querySelectorAll('#searchRows input')].filter(el=>el.checked&&!el.disabled);if(!chosen.length)throw Error('请勾选商品');chosen.forEach(box=>validProduct(results[Number(box.dataset.index)]));
  let count=0;for(const box of chosen){await guard();const item=results[Number(box.dataset.index)];const d=await send({type:'COLLECT',payload:item});item.collected_id=d.id;box.checked=false;box.disabled=true;count++;notice(`已采集 ${count}/${chosen.length}`);if(count<chosen.length)await new Promise(r=>setTimeout(r,3000));}
});
async function waitLoaded(id,signal){
  const tab=await chrome.tabs.get(id);if(tab.status==='complete')return;
  await new Promise((resolve,reject)=>{const clean=()=>{clearTimeout(timer);chrome.tabs.onUpdated.removeListener(listener);signal?.removeEventListener('abort',abort);};const listener=(tabId,change)=>{if(tabId===id&&change.status==='complete'){clean();resolve();}};const abort=()=>{clean();reject(Error('巡查已暂停'));};const timer=setTimeout(()=>{clean();reject(Error('页面加载超时'));},30000);chrome.tabs.onUpdated.addListener(listener);signal?.addEventListener('abort',abort,{once:true});});
}
function jobStatus(){ $('patrolStatus').textContent=job?`${job.task_id} · ${job.status} · 已完成 ${job.index}/${job.skus.length} · 成功 ${job.summary.checked} · 失败 ${job.summary.failed}${job.error?'\n'+job.error:''}`:'没有执行中的任务'; }
async function saveJob(){await guard();await chrome.storage.local.set({patrolJob:job});jobStatus();}
async function report(status){await api('/api.kick_follow_sell/refresh',{shop_id:job.shop_id,task_id:job.task_id,done:job.index,summary:job.summary,status});}
let runController=null;
async function runPatrol(){
  if(running)throw Error('巡查正在执行');if(!job||['success','failed','stopped'].includes(job.status))throw Error('没有可继续的任务');
  if(job.account!==account)throw Error('此任务属于另一个 ERP 账号');
  await navigator.locks.request('erp-patrol',{ifAvailable:true},async lock=>{
    if(!lock)throw Error('另一个插件工作台正在巡查，请先停止该任务');
	const server=await api('/api.chrome/patrol_state',{task_id:job.task_id},'GET');
	job.index=server.done;job.summary=server.result_json.summary||job.summary;
	if(['success','failed','stopped'].includes(server.status)){job.status=server.status;await saveJob();notice('服务器任务已结束，状态：'+server.status);return;}
    running=true;paused=false;runController=new AbortController();job.status='running';job.error='';
    try{
      while(job.index<job.skus.length&&!paused){
        await guard();const sku=job.skus[job.index];
        try{
          if(taskTab===null){const tab=await chrome.tabs.create({url:ozonURL(sku),active:true});taskTab=tab.id;}
          else {const tab=await chrome.tabs.get(taskTab);if(!tab.url?.includes('/product/'+sku+'/'))await chrome.tabs.update(taskTab,{url:ozonURL(sku),active:true});}
          await waitLoaded(taskTab,runController.signal);if(paused)break;
          const detail=await dom(taskTab,{type:'PARSE_PATROL'},20000);if(paused)break;
          if(detail.sku!==sku)throw Error('商品页 SKU 与任务不一致');
          if(detail.coverage!=='visible_sellers')throw Error('仅识别到当前卖家，请在商品页展开其他卖家后继续');
          const saved=(await chrome.storage.local.get('patrolDetails')).patrolDetails||{};
          saved[job.shop_id] ||= {};saved[job.shop_id][sku]={...detail,task_id:job.task_id};
          await guard();await chrome.storage.local.set({patrolDetails:saved});
          const s=job.summary;s.checked++;s.seller_count+=detail.count;
          s.min_price=s.checked===1?detail.min_price:String(Math.min(Number(s.min_price),Number(detail.min_price)));
          s.max_price=String(Math.max(Number(s.max_price),Number(detail.max_price)));
          job.index++;job.consecutive=0;job.error='';await report('running');await saveJob();
        }catch(e){
          if(paused)break;
          job.consecutive++;job.error=e.message;job.status='paused';paused=true;
          if(job.consecutive>=3){job.summary.failed++;job.index++;job.status='failed';await report('failed');}
          await saveJob();notice('巡查已暂停：'+e.message+'。处理目标页面后点击继续。',true);
        }
        if(!paused&&job.index<job.skus.length){await new Promise(resolve=>{const timer=setTimeout(resolve,3000+Math.random()*5000);runController.signal.addEventListener('abort',()=>{clearTimeout(timer);resolve();},{once:true});});}
      }
      if(job.index===job.skus.length&&job.status!=='failed'){job.status='success';await saveJob();notice('巡查完成，明细仅保存在本机，ERP 已接收统计摘要。');}
      else if(job.status==='running'){job.status='paused';await saveJob();}
    }finally{running=false;jobStatus();}
  });
}
handle('startPatrol',async()=>{
  if(running||job&&!['success','failed','stopped'].includes(job.status))throw Error('请先停止当前任务');
  const shop_id=selectedShop(),skus=[...new Set($('skus').value.split(/[\s,，]+/).filter(Boolean))];
  if(!skus.length||skus.length>200)throw Error('单次需要 1～200 个 SKU');skus.forEach(ozonURL);
  const created=await api('/api.kick_follow_sell/create',{shop_id,skus,kick_mode:'instant'});
  job={account,shop_id,skus,task_id:created.task_id,index:0,status:'waiting',consecutive:0,summary:{checked:0,failed:0,seller_count:0,min_price:'0',max_price:'0'}};taskTab=null;await saveJob();await runPatrol();
});
handle('resumePatrol',runPatrol);
handle('pausePatrol',async()=>{paused=true;runController?.abort();if(taskTab!==null)await chrome.tabs.sendMessage(taskTab,{type:'CANCEL_DOM'}).catch(()=>{});notice('已请求暂停，当前页面会停止解析。');});
handle('cancelPatrol',async()=>{
  if(!job||['success','failed','stopped'].includes(job.status))throw Error('没有可停止的任务');
  paused=true;runController?.abort();if(taskTab!==null)await chrome.tabs.sendMessage(taskTab,{type:'CANCEL_DOM'}).catch(()=>{});
  await api('/api.kick_follow_sell/cancel',{shop_id:job.shop_id,task_id:job.task_id});job.status='stopped';await saveJob();notice('任务已停止。');
});
function download(filename,data){const url=URL.createObjectURL(new Blob([JSON.stringify(data,null,2)],{type:'application/json'}));const a=document.createElement('a');a.href=url;a.download=filename;a.click();setTimeout(()=>URL.revokeObjectURL(url),1000);}
handle('exportPatrol',async()=>{await guard();const shop=selectedShop();const data=(await chrome.storage.local.get('patrolDetails')).patrolDetails||{};download('ozon-patrol-shop-'+shop+'.json',data[shop]||{});});
handle('openSeller',async()=>{const tab=await chrome.tabs.create({url:'https://seller.ozon.ru/'});await tabs();$('tab').value=String(tab.id);});
handle('uploadCookies',async()=>{
  const shopId=selectedShop(),tabId=selectedTab();if(!$('cookieConsent').checked)throw Error('请核对店铺并勾选授权');
  if(!await chrome.permissions.request({permissions:['cookies']}))throw Error('Cookie 权限未获授权');
  await guard();await send({type:'REPORT_COOKIES',shopId,tabId});$('cookieConsent').checked=false;await refresh();notice('Cookie 已加密保存，状态为待校验；本版本未接入 Ozon 在线 Cookie 有效性校验，请在卖家页面确认会话仍有效。');
});
handle('fromProduct',async()=>{const item=editedProduct();$('draftJSON').value=JSON.stringify({name:item.title,offer_id:'ERP-'+item.item_id,price:item.price,description_category_id:0,type_id:0,images:item.detail.images,attributes:[]},null,2);notice('已生成初稿，请补齐实际类目、类型与必填属性，并按目标店铺币种重新确认售价。');});
handle('createDraft',async()=>{const shop_id=selectedShop();let item;try{item=JSON.parse($('draftJSON').value);}catch{throw Error('草稿 JSON 格式错误');}if(!item||typeof item!=='object'||Array.isArray(item))throw Error('请填写一个完整商品草稿');const data=await api('/api.chrome/listing_draft',{shop_id,items:[item]});$('importId').value=String(data.ids[0]);notice('网页刊登任务已创建，日志 ID '+data.ids.join(', ')+'。点击读取 ERP 草稿后填表。');});
handle('loadPayload',async()=>{
  const id=$('importId').value.trim();if(!/^\d+$/.test(id))throw Error('请填写有效的刊登日志 ID');
  const data=await api('/api.product.import_logs/cookie_payload',{id},'GET');
  payloads=data.items;importID=id;$('payloadIndex').replaceChildren();
  payloads.forEach((_,i)=>{const option=document.createElement('option');option.value=String(i);option.textContent=String(i+1);$('payloadIndex').appendChild(option);});
  $('payloadPreview').textContent=JSON.stringify(payloads[0]||{},null,2);notice(`已读取 ${payloads.length} 个商品草稿，店铺 ID ${data.shop_id}`);
});
$('payloadIndex').onchange=()=>$('payloadPreview').textContent=JSON.stringify(payloads[Number($('payloadIndex').value)]||{},null,2);
handle('fillSeller',async()=>{
  if(!payloads.length||importID!==$('importId').value.trim())throw Error('请先读取本日志草稿');
  fillTab=selectedTab();const item=payloads[Number($('payloadIndex').value)];
  let rules=[];try{rules=await api('/api.selection.plugin/rule_list',{},'GET');}catch{}
  const rule=Array.isArray(rules)?rules.find(r=>r.platform==='seller'&&r.enabled!==false):null;
  const result=await dom(fillTab,{type:'FILL_SELLER',payload:item,selectors:rule?.fields||{}},90000);
  $('fieldResults').textContent=JSON.stringify(result,null,2);notice(result.message);
});
handle('stopFill',async()=>{if(fillTab!==null)await chrome.tabs.sendMessage(fillTab,{type:'CANCEL_DOM'});notice('已请求中断填表。');});
async function sellerResult(success){
  if(!payloads.length||importID!==$('importId').value.trim())throw Error('请先读取本日志草稿');
  if(!$('resultConfirm').checked||!$('resultMessage').value.trim())throw Error('请填写站点结果并确认已核对全部商品');
  await api('/api.product.import_logs/cookie_result',{id:importID,success,message:$('resultMessage').value.trim(),confirmed:true});
  notice(success?'已回报人工确认成功，后续请同步平台商品状态。':'已回报失败。');payloads=[];
}
handle('sellerSuccess',()=>sellerResult(true));handle('sellerFailure',()=>sellerResult(false));
handle('complaintNow',async()=>{
  await guard();const sku=$('complaintSku').value.trim(),url=ozonURL(sku);
  if(!$('evidenceConsent').checked||!$('evidence').value.trim())throw Error('请填写并核对有效投诉依据');
  await navigator.locks.request('erp-complaint',async()=>{
    const today=new Date().toLocaleDateString('sv-SE');let daily=(await chrome.storage.local.get('complaintDaily')).complaintDaily;
    if(!daily||daily.day!==today||daily.account!==account)daily={account,day:today,skus:[]};
    if(daily.skus.length>=200||daily.skus.includes(sku))throw Error('已达到每日上限，或此 SKU 今日已打开过投诉辅助');
    daily.skus.push(sku);await chrome.storage.local.set({complaintDaily:daily});await chrome.tabs.create({url});
  });notice('已打开商品，请在站点核对证据并通过官方投诉入口处理。插件未提交投诉。');
});
handle('complaintLater',async()=>{await guard();const sku=$('complaintSku').value.trim();ozonURL(sku);if(!$('evidenceConsent').checked||!$('evidence').value.trim())throw Error('请先填写并核对投诉依据');const at=nextMorning();await send({type:'REMIND',sku,at});$('reminderStatus').textContent='提醒时间：'+new Date(at).toLocaleString();notice('已安排本机次日提醒，届时请重新核对并手动提交。');});
window.addEventListener('beforeunload',e=>{if(running){e.preventDefault();e.returnValue='';}});
async function init(){
  await tabs();await refresh();
  await loadCollectionRules();
  const pageTab=new URLSearchParams(location.search).get('tab');if(pageTab&&tabInfo.has(Number(pageTab)))$('tab').value=pageTab;
  const saved=await chrome.storage.local.get(['searchResults','patrolJob']);
  if(saved.searchResults?.account===account){results=saved.searchResults.rows;batches=saved.searchResults.batches;renderSearch();}
  if(saved.patrolJob?.account===account){job=saved.patrolJob;if(job.status==='running')job.status='paused';jobStatus();}
  if(location.hash.startsWith('#complaint=')){$('complaintSku').value=decodeURIComponent(location.hash.slice(11));showPage('complaint');notice('投诉提醒已到，请重新核对证据后再操作。');}
}
init().catch(e=>notice(e.message,true));
