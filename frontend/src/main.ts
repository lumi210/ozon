import { initPluginBridge } from './plugin';
import { createApp } from 'vue';
import { createPinia } from 'pinia';
import Antd from 'ant-design-vue';
import { message } from 'ant-design-vue';
import 'ant-design-vue/dist/reset.css';
import './style.css';
import './stitch-fonts.css';
import './stitch-ui.css';
import { router } from './router';
import App from './App.vue';
import { recoverRelease } from './release-recovery';
import { api, saveSession } from './api';
window.addEventListener('vite:preloadError', event => {
  if (recoverRelease((event as Event & {payload:unknown}).payload)) event.preventDefault();
});
async function start(){
 const ticket=new URLSearchParams(location.hash.slice(1)).get('admin_view');
 if(ticket){
  history.replaceState({},'','/login');
  saveSession(null);
  try { const tokens=await api('/api.auth/admin_view',{ticket},'POST');saveSession({...tokens,admin_view:true});history.replaceState({},'','/dashboard'); }
  catch(e:any){sessionStorage.setItem('admin-view-error',e.message||'进入用户页面失败');}
 }
 createApp(App).use(createPinia()).use(router).use(Antd).mount('#app');
 initPluginBridge();
 const failure=sessionStorage.getItem('admin-view-error');if(failure){sessionStorage.removeItem('admin-view-error');message.error(failure,8);}
}
void start();
