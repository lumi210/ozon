<script setup lang="ts">
import { ref, computed, watch, onMounted, onBeforeUnmount } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { message } from 'ant-design-vue';
import { useWorkspace } from '../store';
import { navigation, pages } from '../pages';
import AppIcon from '../components/AppIcon.vue';
import Dashboard from './Dashboard.vue';
import ResourcePage from './ResourcePage.vue';
import OnlineProducts from './OnlineProducts.vue';
import Settings from './Settings.vue';
import Tools from './Tools.vue';
import PluginCenter from './PluginCenter.vue';
import Listing from './Listing.vue';
import Favorites from './Favorites.vue';
import SelectionCategory from './SelectionCategory.vue';
import SelectionTop from './SelectionTop.vue';
import SelectionConditions from './SelectionConditions.vue';
import ProductEye from './ProductEye.vue';
import { pluginState } from '../plugin';
import { darkMode } from '../ui-theme';
import { session } from '../api';
const adminView=Boolean(session()?.admin_view);
const store=useWorkspace(), route=useRoute(), router=useRouter();
const error=ref(''), initializing=ref(true), collapsed=ref(false);
const commandOpen=ref(false),command=ref(''),expanded=ref<string[]>([]),mobileOpen=ref(false);
const commands=computed(()=>[...navigation.flatMap(n=>n.children?n.children.map(([title,path])=>({title,path})): [{title:n.title,path:n.path}]),{title:'浏览器插件',path:'/settings/plugin'},{title:'任务中心',path:'/tasks'},{title:'消息中心',path:'/notifications'}].filter(n=>n.title?.includes(command.value.trim())||n.path?.includes(command.value.trim())));
function toggleGroup(path:string){if(collapsed.value||window.innerWidth<=900&&!mobileOpen.value){collapsed.value=false;mobileOpen.value=window.innerWidth<=900;if(!expanded.value.includes(path))expanded.value.push(path);return;}expanded.value=expanded.value.includes(path)?expanded.value.filter(p=>p!==path):[...expanded.value,path];}
watch(()=>route.fullPath,()=>mobileOpen.value=false);
function goCommand(path:string){commandOpen.value=false;command.value='';router.push(path);}
function keydown(event:KeyboardEvent){if((event.ctrlKey||event.metaKey)&&event.key.toLowerCase()==='k'){event.preventDefault();commandOpen.value=!commandOpen.value;}if(event.key==='Escape')commandOpen.value=false;}
const menuItems=computed(()=>store.menus.length?store.menus.filter(item=>!['task','notification'].includes(item.name)).map(item=>({title:item.title,path:item.path,icon:item.icon,children:item.children as string[][]|undefined})):navigation);
const pageTitle=computed(()=>pages[route.path]?.title || ({'/selection/category':'类目分析','/dashboard':'运营大盘','/':'运营大盘','/product/favorites':'收藏夹','/product/listing':'商品刊登','/product/eye':'商品透视','/settings/plugin':'浏览器插件','/settings/profile':'账号设置','/tool/calc':'Ozon 定价器','/vip':'会员中心'} as Record<string,string>)[route.path] || '页面不存在');
const activeGroup=computed(()=>{const path=route.path==='/'?'/dashboard':route.path;return menuItems.value.find(n=>n.path===path||n.children?.some(c=>c[1]===path));});
watch(activeGroup,group=>{if(group?.children&&!expanded.value.includes(group.path))expanded.value.push(group.path);},{immediate:true});
watch(pageTitle, title=>document.title=title+' — 大白鹅',{immediate:true});
async function initialize(){initializing.value=true;error.value='';try{await store.initialize();}catch(e:any){error.value=e.message;}finally{initializing.value=false;}}
async function logout(){try{await store.logout();router.replace('/login');}catch(e:any){message.error(e.message);}}
onMounted(()=>{initialize();window.addEventListener('keydown',keydown);});
onBeforeUnmount(()=>window.removeEventListener('keydown',keydown));
</script>
<template>
 <div class="workspace" :class="{collapsed,'mobile-menu-open':mobileOpen}">
  <button v-if="mobileOpen" class="mobile-menu-scrim" aria-label="关闭导航" @click="mobileOpen=false"/>
  <aside class="sidebar"><router-link class="brand" to="/dashboard"><span class="brand-mark">鹅</span><div class="brand-caption"><strong>大白鹅</strong><small>跨境运营工作台</small></div></router-link>
  <nav aria-label="主导航"><div v-for="item in menuItems" :key="item.path"><button v-if="item.children" class="nav-item nav-group" :class="{active:activeGroup?.path===item.path}" :aria-expanded="expanded.includes(item.path)" :title="item.title" @click="toggleGroup(item.path)"><AppIcon :name="item.icon" :size="16"/><span>{{item.title}}</span><AppIcon :name="expanded.includes(item.path)?'expand-more':'chevron-right'" :size="16" class="nav-arrow"/></button><router-link v-else :to="item.path" class="nav-item" :class="{active:activeGroup?.path===item.path}" :title="item.title"><AppIcon :name="item.icon" :size="16"/><span>{{item.title}}</span></router-link><div v-if="item.children && expanded.includes(item.path) && !collapsed" class="subnav"><router-link v-for="child in item.children" :key="child[1]" :to="child[1]!" :class="{selected:route.path===child[1]}" :aria-current="route.path===child[1]?'page':undefined">{{child[0]}}</router-link></div></div></nav>
  <div class="sidebar-bottom"><router-link to="/settings/plugin" class="plugin-status-card" title="浏览器插件"><AppIcon name="extension-outline" :size="18"/><div><strong>浏览器插件</strong><small><i :class="{'is-connected':pluginState.sessionSent}"/>{{pluginState.installed?'v'+pluginState.version:'尚未检测'}} {{pluginState.sessionSent?'已连接':''}}</small></div></router-link><router-link to="/tasks" class="nav-item"><AppIcon name="assignment-outline" :size="16"/><span>任务中心</span></router-link><router-link to="/notifications" class="nav-item"><AppIcon name="notifications-outline" :size="16"/><span>消息中心</span><a-badge :count="store.unread"/></router-link><button class="nav-item nav-group sidebar-collapse" :aria-label="collapsed?'展开侧边栏':'收起侧边栏'" @click="collapsed=!collapsed"><AppIcon name="panel-close" :size="16"/><span>收起侧边栏</span></button></div></aside>
  <div class="workspace-main"><header class="topbar"><a-select v-model:value="store.selectedShop" aria-label="当前店铺" class="shop-context" placeholder="全部店铺" allow-clear show-search option-filter-prop="label" :options="store.shops.map(s=>({value:String(s.id),label:s.name}))"/><button class="command-trigger" @click="commandOpen=true"><AppIcon name="search" :size="16"/><span>搜索商品、订单、功能…</span><kbd>Ctrl K</kbd></button><div class="topbar-spacer"/><router-link to="/vip" class="beans"><AppIcon name="bolt-outline" :size="14"/>{{store.user?.bean||0}} 毛豆</router-link><router-link to="/vip" class="vip-badge">{{store.user?.vip_level?'VIP 会员':'普通账号'}}</router-link><router-link to="/tasks" class="icon-button" aria-label="任务中心"><a-badge :count="store.running"><AppIcon name="assignment-outline" :size="18"/></a-badge></router-link><router-link to="/notifications" class="icon-button" aria-label="消息中心"><a-badge :count="store.unread"><AppIcon name="notifications-outline" :size="18"/></a-badge></router-link><button class="icon-button" :aria-label="darkMode?'切换浅色模式':'切换深色模式'" @click="darkMode=!darkMode"><AppIcon :name="darkMode?'moon':'sun'" :size="18"/></button><a-dropdown :trigger="['click']"><button class="profile-button" :aria-label="'当前账号：'+(store.user?.nickname||'账号')"><a-avatar :size="32">{{store.user?.nickname?.slice(0,1)||'用'}}</a-avatar></button><template #overlay><a-menu><a-menu-item @click="router.push('/settings/profile')">{{store.user?.nickname||'账号'}} · 账号设置</a-menu-item><a-menu-item @click="logout">退出登录</a-menu-item></a-menu></template></a-dropdown></header>
   <main class="page-content"><a-alert v-if="adminView" message="管理员查看模式：当前显示该用户的数据，仅可查看，有效期30分钟。" type="warning" show-icon style="margin-bottom:16px"><template #action><a-button size="small" @click="logout">退出查看</a-button></template></a-alert><a-alert v-if="error" :message="error" type="error" show-icon><template #action><a-button size="small" @click="initialize">重新加载</a-button></template></a-alert><a-spin v-if="initializing" class="initial-loading" tip="正在加载工作台…"/>
   <template v-else-if="!error"><Dashboard v-if="route.path==='/'||route.path==='/dashboard'"/>
   <OnlineProducts v-else-if="route.path==='/product/online'"/>
   <ProductEye v-else-if="route.path==='/product/eye'"/>
   <Favorites v-else-if="route.path==='/product/favorites'"/>
   <Listing v-else-if="route.path==='/product/listing'" :key="route.fullPath"/>
   <SelectionCategory v-else-if="route.path==='/selection/category'"/>
   <SelectionTop v-else-if="route.path==='/selection/top-list'"/>
   <SelectionConditions v-else-if="route.path==='/selection/conditions'"/>
   <ResourcePage v-else-if="pages[route.path]" :key="route.path" :definition="pages[route.path]!"/>
   <Settings v-else-if="route.path==='/settings/profile'||route.path==='/vip'" :key="route.path"/>
   <PluginCenter v-else-if="route.path==='/settings/plugin'"/>
   <Tools v-else-if="route.path==='/tool/calc'"/>
   <a-result v-else status="404" title="页面不存在"><template #extra><a-button type="primary" @click="router.push('/dashboard')">返回大盘</a-button></template></a-result></template></main>
  </div>
 <a-modal v-model:open="commandOpen" :footer="null" :width="560" :closable="false" class="command-modal"><a-input v-model:value="command" placeholder="输入商品名称、订单号或功能…" aria-label="全局搜索" @press-enter="goCommand('/product/online?keyword='+encodeURIComponent(command))"><template #prefix><AppIcon name="search" :size="18"/></template><template #suffix><kbd>ESC</kbd></template></a-input><div class="command-results"><small>常用功能</small><button v-for="item in commands" :key="item.path" @click="goCommand(item.path!)">{{item.title}}<AppIcon name="arrow-right" :size="16"/></button><button v-if="command.trim()" @click="goCommand('/product/online?keyword='+encodeURIComponent(command))">搜索商品“{{command}}”<AppIcon name="search" :size="16"/></button><button v-if="command.trim()" @click="goCommand('/order/list?keyword='+encodeURIComponent(command))">搜索订单“{{command}}”<AppIcon name="search" :size="16"/></button></div></a-modal>
 </div>
</template>
