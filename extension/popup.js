import { send } from './shared.js';
const $=id=>document.getElementById(id);
async function refresh(){try{const st=await send({type:'STATE'});$('panelToggle').checked=st.showPanel!==false;$('version').textContent='v'+st.version;$('dot').classList.toggle('on',st.connected);$('apiBase').textContent=st.apiBase;$('collectCount').textContent=st.collectCount||0;$('loginState').textContent=st.connected?'ERP 已连接；每次操作单独授权':'请在 ERP 插件中心点击「连接当前账号」';if(st.connected){const d=await send({type:'API',path:'/api.chrome/check_data',method:'POST',body:{}});$('shops').textContent=`${d.shop_total} 家 / ${d.daily_quota}`;} }catch(e){$('notice').textContent=e.message;}}
$('workspace').onclick=()=>send({type:'WORKSPACE'}).catch(e=>$('notice').textContent=e.message);
$('openErp').onclick=async()=>{const st=await send({type:'STATE'});chrome.tabs.create({url:st.apiBase+'/settings/plugin'});};
$('options').onclick=()=>chrome.runtime.openOptionsPage();
$('clear').onclick=async()=>{await send({type:'DISCONNECT'});await refresh();};
refresh();

$('collectionRules').onclick=()=>chrome.tabs.create({url:chrome.runtime.getURL('rules.html')});

$('panelToggle').onchange=async()=>{try{await send({type:'SET_PANEL',showPanel:$('panelToggle').checked});$('notice').textContent=$('panelToggle').checked?'商品卡片信息已开启':'页面附加信息已关闭';}catch(e){$('notice').textContent=e.message;}};
