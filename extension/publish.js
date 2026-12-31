import {send} from './shared.js';
const $=id=>document.getElementById(id),id=new URLSearchParams(location.search).get('id');
let shops=[],submitted=false;
try{const data=await send({type:'PUBLISH_PREVIEW',id});shops=data.shops.filter(s=>s.platform==='ozon'&&Number(s.api_status)===1);$('title').textContent=data.item.title;$('source').textContent='来源 SKU：'+data.item.item_id+' · '+data.item.url;
for(const shop of shops){const option=document.createElement('option');option.value=String(shop.id);option.textContent=shop.name+'（'+shop.currency+'）';$('shop').appendChild(option);}
$('notice').textContent=shops.length?'选择目标店铺并填写实际售价。':'暂无 API 可用的 Ozon 店铺，请先到 ERP 店铺管理授权。';
$('price').value=data.item.detail?.currency==='RUB'?data.item.price:'';
$('shop').onchange=()=>{$('price').value='';$('notice').textContent='目标币种：'+(shops.find(s=>String(s.id)===$('shop').value)?.currency||'—')+'。请填写已核对的售价。';};$('submit').disabled=!shops.length;
}catch(e){$('notice').textContent=e.message;}
$('form').onsubmit=async event=>{event.preventDefault();if(submitted)return;const shop=shops.find(s=>String(s.id)===$('shop').value);if(!shop||!$('confirm').checked){$('notice').textContent='请选择店铺并确认刊登';return;}$('submit').disabled=true;try{const data=await send({type:'PUBLISH_CONFIRM',id,shopId:String(shop.id),price:$('price').value.trim(),offerId:$('offer').value.trim(),confirmed:true});submitted=true;$('result').textContent='刊登任务已提交 · '+(data.task_id||data.ids?.join(', ')||'请到任务中心查看')+'。提交任务不代表平台已上架。';const st=await send({type:'STATE'});const a=document.createElement('a');a.href=st.apiBase+'/product/import-history';a.textContent='查看上架记录';a.target='_blank';a.rel='noopener';$('result').appendChild(a);}catch(e){$('notice').textContent=e.message+'。如需重试，请从商品页重新打开一键上架。';} };
