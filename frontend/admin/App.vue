<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue';
import zhCN from 'ant-design-vue/es/locale/zh_CN';
import { message } from 'ant-design-vue';
import AppIcon from '../src/components/AppIcon.vue';
import DistributorManagement from './DistributorManagement.vue';
import DistributorPortal from './DistributorPortal.vue';
import AIImageSettings from './AIImageSettings.vue';
import { api, session, save, date, pretty, type Row } from './api';

const me=ref<Row|null>(null), ready=ref(false), busy=ref(false), error=ref(''), page=ref(pathPage()), rows=ref<Row[]>([]), total=ref(0), pageNo=ref(1), overview=ref<Row>({});
const expiringUsers=ref<Row[]>([]), expiringTotal=ref(0), expiringPage=ref(1);
const distributorOptions=ref<Row[]>([]),entering=ref(''),distributorRevision=ref(0);
const distributorEntry=location.pathname.startsWith('/distributor');
const expiringColumns=[{title:'用户',key:'user'},{title:'手机号',dataIndex:'mobile'},{title:'账号状态',key:'status'},{title:'会员等级',key:'vip_level'},{title:'会员到期时间',key:'vip_expire_at'},{title:'操作',key:'actions'}];
const filters=reactive({keyword:'',status:'',user_id:'',action:''});
const setup=ref(false);
const login=reactive({username:'',password:''});
const detail=ref<Row|null>(null), detailOpen=ref(false), detailTab=ref('profile'), detailRows=ref<Row[]>([]), detailLoading=ref(false), detailPage=ref(1), detailTotal=ref(0), selectedUser=ref('');
const modal=ref(''), form=reactive<Row>({}), saving=ref(false), formError=ref(''), plans=ref<Row[]>([]), configs=ref<Row[]>([]), generated=ref<Row[]>([]);
const nav=[
 {key:'distributors',title:'渠道分销商',icon:'group-outline',desc:'管理分销商等级、渠道折扣、独立后台账号与用户归属'},
 {key:'overview',title:'平台总览',icon:'dashboard-outline',desc:'查看用户、店铺与平台运行概况'},
 {key:'users',title:'用户管理',icon:'group-outline',desc:'管理前端注册用户、会员权益与账号状态'},
 {key:'shops',title:'店铺概览',icon:'storefront-outline',desc:'查看各用户授权店铺与 API 状态'},
 {key:'plans',title:'会员套餐',icon:'workspace-premium-outline',desc:'配置前端展示的会员价格与权益'},
 {key:'codes',title:'会员激活码',icon:'confirmation-number-outline',desc:'发行、查询与停用会员激活码'},
 {key:'ledger',title:'毛豆流水',icon:'account-balance-wallet-outline',desc:'追踪用户毛豆变动与计费记录'},
 {key:'payments',title:'支付订单',icon:'receipt-long-outline',desc:'查询充值支付订单与交易状态'},
 {key:'feedback',title:'意见及建议',icon:'edit-outline',desc:'查看门户访客的留言和联系方式，最新留言排在最前面'},
 {key:'approvals',title:'审批中心',icon:'fact-check-outline',desc:'由另一位管理员复核并执行用户变更'},
 {key:'configs',title:'系统配置',icon:'settings-outline',desc:'维护 AI 计费、物流与系统参数'},
 {key:'ai-images',title:'GPT 图像服务',icon:'auto-awesome-outline',desc:'管理 AI 精铺的图像模型、服务密钥与图片处理费率'},
 {key:'audits',title:'操作审计',icon:'history',desc:'追踪管理员操作、目标与执行结果'},
 {key:'operators',title:'管理员',icon:'admin-panel-settings-outline',desc:'查看管理员与创建独立审批账号'},
];
const current=computed(()=>nav.find(n=>n.key===page.value)||nav.find(n=>n.key==='overview')!);
const actions:Record<string,string>={'tenant.freeze':'冻结账号','tenant.unfreeze':'解冻账号','tenant.profile':'修改资料','tenant.membership':'开通 / 续期会员','tenant.membership_revoke':'取消会员','tenant.revoke_sessions':'撤销全部登录','tenant.remove_device':'移除设备','finance.bean_adjust':'调整毛豆'};
const configLabels:Record<string,string>={ai_fees:'AI 功能计费',bean_per_cny:'充值毛豆换算',logistics:'物流渠道',logistics_tariff:'物流报价档位',category_commission:'类目佣金展示',commission_bands:'佣金计算档位',plugin_url:'插件下载地址',plugin_version:'插件版本',plugin_rules:'插件规则',ozon_category:'Ozon 类目',ozon_category_version:'Ozon 类目版本'};
const can=(permission:string)=>!me.value?.distributor_id&&me.value?.permissions?.includes(permission);
const menus=computed(()=>nav.filter(n=>['operators','distributors'].includes(n.key)?can('admin:config:write'):['plans','codes','configs','ai-images'].includes(n.key)?can('admin:config:read'):n.key==='audits'?can('admin:audit:read'):n.key==='approvals'?can('admin:approval:read'):can('admin:tenant:read')));
function pathPage(){const p=location.pathname.split('/')[2]||'overview';return p;}
function navigate(key:string){history.pushState({},'',`/admin/${key}`);page.value=key;}
function popped(){page.value=pathPage();}
function expired(){me.value=null;error.value='管理会话已过期，请重新登录';history.replaceState({},'','/login');}
function resetFilters(){Object.assign(filters,{keyword:'',status:'',user_id:'',action:''});pageNo.value=1;}
watch(page,()=>{resetFilters();expiringPage.value=1;error.value='';rows.value=[];total.value=0;void load();});
const endPoints:Record<string,string>={users:'/admin.api.tenant/lists',feedback:'/admin.api.feedback/lists',plans:'/admin.api.vip/plans',codes:'/admin.api.vip/codes',approvals:'/admin.api.approval/lists',configs:'/admin.api.config/lists',audits:'/admin.api.audit/lists',operators:'/admin.api.operator/lists'};
let loadRevision=0;
async function load(){
 const revision=++loadRevision;
 if(me.value?.distributor_id)return;
 if(['distributors','ai-images'].includes(page.value)){busy.value=false;distributorRevision.value++;return;}
 if(!me.value)return;busy.value=true;error.value='';
 try{
  if(can('admin:tenant:read')&&page.value!=='feedback') overview.value=await api('/admin.api.dashboard/index');
  if(revision!==loadRevision)return;
  if(page.value==='overview'){
   const result=await api('/admin.api.tenant/lists',{membership:'expiring_soon',page:expiringPage.value,page_size:10});
   if(revision!==loadRevision)return;
   expiringUsers.value=result.list||[];expiringTotal.value=result.total||0;
   return;
  }
  const record=['shops','ledger','payments'].includes(page.value);
  const result=await api(record?'/admin.api.tenant/records':endPoints[page.value]||endPoints.users,{page:pageNo.value,page_size:20,...filters,...(record?{kind:page.value}:{})});
  if(revision!==loadRevision)return;
  rows.value=result.list||[];total.value=result.total||0;
  if(page.value==='configs'){configs.value=rows.value;rows.value=Object.keys(configLabels).map(key=>({key,label:configLabels[key],value:configs.value.find(r=>r.key===key)?.value,version:configs.value.find(r=>r.key==='_version.'+key)?.value||0}));total.value=rows.value.length;}
 }catch(e:any){if(revision===loadRevision)error.value=e.message;}finally{if(revision===loadRevision)busy.value=false;}
}
async function authenticate(){
 busy.value=true;error.value='';
 try{
  if(setup.value){await api('/admin.api.setup/create',login,'POST');setup.value=false;}
  const result=await api('/admin.api.auth/login',login,'POST');save(result);me.value=result.user;login.password='';
  history.replaceState({},'',me.value?.distributor_id?'/distributor':'/admin/overview');page.value='overview';await load();
 }catch(e:any){error.value=e.message;}finally{busy.value=false;}
}
async function logout(){try{await api('/admin.api.auth/logout',{},'POST');save(null);me.value=null;history.replaceState({},'','/login');}catch(e:any){message.error(e.message);}}
async function getPlans(){try{plans.value=(await api('/admin.api.vip/plans')).list||[];}catch(e:any){message.error(e.message);}}
async function userDetail(row:Row){
 detailOpen.value=true;detail.value=null;detailLoading.value=true;detailTab.value='profile';selectedUser.value=String(row.id);detailPage.value=1;detailRows.value=[];
 try{detail.value=await api('/admin.api.tenant/detail',{id:row.id});}catch(e:any){message.error(e.message);detailOpen.value=false;}finally{detailLoading.value=false;}
}
async function loadDetailRecords(){if(detailTab.value==='profile'||detailTab.value==='devices')return;detailLoading.value=true;try{const r=await api('/admin.api.tenant/records',{kind:detailTab.value,user_id:selectedUser.value,page:detailPage.value,page_size:10});detailRows.value=r.list||[];detailTotal.value=r.total||0;}catch(e:any){message.error(e.message);}finally{detailLoading.value=false;}}
watch(detailTab,()=>{detailPage.value=1;detailRows.value=[];void loadDetailRecords();});
function openModal(name:string,values:Row={}){Object.keys(form).forEach(k=>delete form[k]);Object.assign(form,values);formError.value='';modal.value=name;}
async function userAction(action:string,device=''){
 if(!detail.value)return;
 openModal('action',{action,user_id:detail.value.user.id,nickname:detail.value.user.nickname,email:detail.value.user.email,amount:null,plan_code:undefined,device_id:device,reason:''});
 if(action==='tenant.membership')await getPlans();
}
async function editPlan(row?:Row){openModal('plan',{code:'',name:'',level:1,days:30,join_wb:0,device_limit:2,listing_quota:100,sort:0,status:1,...row,price:Number(row?.price||0),origin_price:Number(row?.origin_price||0),privileges:Array.isArray(row?.privileges)?[...row.privileges]:[],reason:''});}
async function generate(){await getPlans();openModal('generate',{plan_code:undefined,count:1,valid_days:30,reason:''});}
function newOperator(){openModal('operator',{username:'',password:''});}
function newUser(){openModal('user',{mobile:'',password:'',confirm_password:'',nickname:'',email:'',reason:''});}
async function getDistributors(keyword=''){try{distributorOptions.value=(await api('/admin.api.distributor/lists',{page_size:200,status:1,keyword})).list;}catch(e:any){message.error(e.message);}}
async function assignUser(row:Row){await getDistributors();if(row.distributor_id&&!distributorOptions.value.some(d=>d.id===row.distributor_id))distributorOptions.value.push({id:row.distributor_id,name:row.distributor_name});openModal('assign-distributor',{user_id:row.id,distributor_id:row.distributor_id||0,nickname:row.nickname,reason:''});}
async function enterUser(row:Row){if(entering.value)return;const target=window.open('about:blank','_blank');if(!target){message.error('请允许本站打开新窗口后重试');return;}target.opener=null;entering.value=String(row.id);try{const r=await api('/admin.api.tenant/enter',{user_id:row.id},'POST');target.location.replace(r.url);}catch(e:any){target.close();message.error(e.message);}finally{entering.value='';}}
function configEdit(row:Row){openModal('config',{key:row.key,value:row.value===undefined?'{}':pretty(row.value),expected_version:Number(row.version),reason:''});}
async function submit(){
 saving.value=true;formError.value='';
 try{
  if(['action','user','plan','delete-plan','generate','config','disable'].includes(modal.value)&&!String(form.reason||'').trim())throw new Error('请填写操作原因');
  if(modal.value==='action'){
   const payload:Row={user_id:form.user_id};
   if(form.action==='finance.bean_adjust'){if(!Number.isSafeInteger(form.amount)||!form.amount)throw new Error('请填写非零整数调整额');payload.amount=form.amount;payload.reason=form.reason;}
   if(form.action==='tenant.profile'){payload.nickname=form.nickname;payload.email=form.email;}
   if(form.action==='tenant.membership'){if(!form.plan_code)throw new Error('请选择会员套餐');payload.plan_code=form.plan_code;}
   if(form.action==='tenant.remove_device')payload.device_id=form.device_id;
   await api('/admin.api.approval/request',{action:form.action,payload,reason:form.reason},'POST');message.success('申请已提交，请由另一位管理员在审批中心处理');
  }else if(modal.value==='plan'){await api('/admin.api.vip/save_plan',form,'POST');message.success('会员套餐已保存');}
  else if(modal.value==='assign-distributor'){if(!String(form.reason||'').trim())throw new Error('请填写操作原因');await api('/admin.api.tenant/distributor',{user_id:form.user_id,distributor_id:form.distributor_id,reason:form.reason},'POST');message.success('用户归属已更新');if(detail.value&&String(detail.value.user.id)===String(form.user_id))await userDetail({id:form.user_id});}
  else if(modal.value==='delete-plan'){await api('/admin.api.vip/delete_plan',{id:form.id,reason:form.reason},'POST');message.success('会员套餐已删除，相关未使用激活码已停用');}
  else if(modal.value==='generate'){if(!form.plan_code)throw new Error('请选择会员套餐');const r=await api('/admin.api.vip/generate_codes',form,'POST');generated.value=r.list;message.success('激活码已生成');}
  else if(modal.value==='disable'){await api('/admin.api.vip/disable_code',form,'POST');message.success('激活码已停用');}
  else if(modal.value==='config'){let value;try{value=JSON.parse(form.value);}catch{throw new Error('配置值必须是有效 JSON');}await api('/admin.api.config/save',{...form,value},'POST');message.success('配置已保存');}
  else if(modal.value==='operator'){await api('/admin.api.operator/create',form,'POST');message.success('管理员已创建，可使用独立账号登录审批');form.password='';}
  else if(modal.value==='user'){
   const mobile=String(form.mobile||'').trim(), password=String(form.password||'');
   if(!/^\+?[0-9]{8,20}$/.test(mobile)||mobile.length>20)throw new Error('请输入有效手机号，国际号码可带 + 号');
   const passwordBytes=new TextEncoder().encode(password).length;
   if(passwordBytes<8||passwordBytes>72)throw new Error('密码长度须为 8～72 字节');
   if(password!==form.confirm_password)throw new Error('两次输入的密码不一致');
   const user=await api('/admin.api.tenant/create',{mobile,password,nickname:String(form.nickname||'').trim(),email:String(form.email||'').trim(),reason:form.reason},'POST');
   form.password='';form.confirm_password='';resetFilters();filters.keyword=user.mobile;message.success('用户已创建，可使用手机号和密码登录');
  }
  modal.value='';await load();
 }catch(e:any){formError.value=e.message;}finally{saving.value=false;}
}
async function approve(row:Row,approve:boolean){saving.value=true;try{await api('/admin.api.approval/approve',{id:row.id,approve},'POST');message.success(approve?'审批已执行':'申请已拒绝');await load();}catch(e:any){message.error(e.message);}finally{saving.value=false;}}
async function copy(value:string){try{await navigator.clipboard.writeText(value);message.success('已复制');}catch{message.error('复制失败，请手动选择文本复制');}}
function exportCodes(){const content=['激活码,套餐,批次,有效期',...generated.value.map(r=>[r.code,r.plan_code,r.batch_no,r.expire_at].join(','))].join('\r\n');const url=URL.createObjectURL(new Blob(['\ufeff'+content],{type:'text/csv;charset=utf-8'}));const a=document.createElement('a');a.href=url;a.download='会员激活码.csv';a.click();setTimeout(()=>URL.revokeObjectURL(url),1000);}
const columns=computed(()=>{
 const c=(title:string,dataIndex:string)=>({title,dataIndex,key:dataIndex});
 const maps:Record<string,any[]>={
 feedback:[{...c('编号','id'),width:90},c('留言内容','content'),{...c('联系方式','contact'),width:220},{...c('提交时间','created_at'),width:190}],
 users:[c('用户','user'),c('手机号','mobile'),c('所属分销商','distributor_name'),c('账号状态','status'),c('会员','vip_level'),c('毛豆余额','bean'),c('注册时间','created_at'),c('操作','actions')],
 shops:[c('店铺 ID','id'),c('用户 ID','user_id'),c('店铺名称','name'),c('API 状态','api_status'),c('币种','currency'),c('授权时间','created_at')],
 plans:[c('套餐名称','name'),c('编码','code'),c('等级','level'),c('天数','days'),c('售价 (CNY)','price'),c('原价 (CNY)','origin_price'),c('WB 支持','join_wb'),c('设备数','device_limit'),c('日刊登额度','listing_quota'),c('权益说明','privileges'),c('排序','sort'),c('状态','status'),c('操作','actions')],
 codes:[c('激活码','code'),c('套餐','plan_code'),c('批次','batch_no'),c('状态','status'),c('使用者','used_by'),c('到期时间','expire_at'),c('操作','actions')],
 ledger:[c('流水 ID','id'),c('用户 ID','user_id'),c('变动数量','change_amount'),c('变动后余额','balance'),c('业务类型','biz_type'),c('业务编号','biz_id'),c('备注','remark'),c('时间','created_at')],
 payments:[c('支付单号','pay_no'),c('用户 ID','user_id'),c('渠道','channel'),c('金额 (CNY)','amount'),c('毛豆数量','bean_amount'),c('状态','status'),c('支付时间','paid_at'),c('创建时间','created_at')],
 approvals:[c('编号','id'),c('操作','action'),c('用户 ID','target_user'),c('申请人','requester_id'),c('原因','reason'),c('状态','status'),c('申请时间','created_at'),c('操作','actions')],
 configs:[c('配置名称','label'),c('配置键','key'),c('版本','version'),c('当前配置','value'),c('操作','actions')],
 audits:[c('管理员 ID','admin_user_id'),c('操作','action'),c('目标','target_id'),c('结果','result'),c('来源 IP','ip'),c('时间','created_at')],
 operators:[c('管理员','username'),c('ID','id'),c('状态','status'),c('权限','permissions'),c('创建时间','created_at')],
 };return maps[page.value]||[];
});
const recordColumns=computed(()=>detailTab.value==='shops'?[{title:'店铺',dataIndex:'name'},{title:'API 状态',dataIndex:'api_status'},{title:'币种',dataIndex:'currency'}]:detailTab.value==='ledger'?[{title:'变动',dataIndex:'change_amount'},{title:'余额',dataIndex:'balance'},{title:'类型',dataIndex:'biz_type'},{title:'备注',dataIndex:'remark'},{title:'时间',dataIndex:'created_at'}]:detailTab.value==='payments'?[{title:'支付单',dataIndex:'pay_no'},{title:'金额',dataIndex:'amount'},{title:'状态',dataIndex:'status'},{title:'时间',dataIndex:'created_at'}]:[{title:'套餐',dataIndex:'plan_code'},{title:'类型',dataIndex:'type'},{title:'天数',dataIndex:'days'},{title:'时间',dataIndex:'created_at'}]);
function statusLabel(v:any){if(page.value==='approvals')return ({pending:'待审批',executed:'已执行',rejected:'已拒绝'} as Row)[v]||v;if(page.value==='codes')return ['未使用','已使用','已停用'][v]||v;if(page.value==='payments')return ['待支付','已支付','已关闭'][v]||v;return Number(v)===1?'正常 / 启用':'冻结 / 停用';}
const modalTitle=computed(()=>modal.value==='action'?actions[form.action]:({'assign-distributor':'设置用户所属分销商',user:'新增用户',plan:form.id?'编辑会员套餐':'新建会员套餐','delete-plan':'删除会员套餐',generate:'生成会员激活码',config:'编辑系统配置',operator:'新增管理员',disable:'停用激活码',payload:'审批详情'} as Row)[modal.value]||'');
const summaryCards=[['users','注册用户','group-outline'],['active_users','正常账号','verified-user-outline'],['vip_users','有效会员','workspace-premium-outline'],['shops','授权店铺','storefront-outline'],['pending_approvals','待审批申请','fact-check-outline'],['running_tasks','待执行 / 运行中任务','pending-actions']];
onMounted(async()=>{window.addEventListener('popstate',popped);window.addEventListener('admin-expired',expired);try{if(session()){me.value=await api('/admin.api.auth/info');await load();}else{const r=await api('/admin.api.setup/status');setup.value=r.enabled;}}catch(e:any){error.value=e.message;}finally{ready.value=true;}});
onUnmounted(()=>{window.removeEventListener('popstate',popped);window.removeEventListener('admin-expired',expired);});
</script>

<template>
<a-config-provider :locale="zhCN" :theme="{token:{colorPrimary:'#005bff',colorText:'#09090b',colorTextSecondary:'#52525b',colorBorder:'#e4e4e7',borderRadius:8,borderRadiusLG:12,controlHeight:36,fontFamily:'Inter, Noto Sans SC, Microsoft YaHei, sans-serif'}}">
 <div v-if="!ready" class="boot"><a-spin size="large"/><p>正在连接管理后台…</p></div>
 <div v-else-if="!me" class="auth-page">
  <aside class="auth-story"><a class="brand" href="/"><span class="brand-mark">鹅</span><span>大白鹅<small>PLATFORM ADMIN</small></span></a><div><span class="eyebrow">平台运营中心</span><h1>每一位用户，<br>都在掌握之中。</h1><p>统一管理用户、会员权益与平台配置，<br>让每一次运营变更都有据可查。</p><div class="story-lines"><span>独立管理员身份</span><span>独立账号密码登录</span><span>敏感操作双人审批</span></div></div><small>大白鹅 · 平台管理后台</small></aside>
  <main class="auth-form"><div class="login-box"><span class="eyebrow">{{setup?'首次配置':'欢迎回来'}}</span><h2>{{setup?'创建平台管理员':distributorEntry?'分销商登录':'管理员登录'}}</h2><p class="subtle">{{setup?'设置独立账号和密码，完成后即可管理前端用户。':'使用平台或分销商独立账号和密码登录。'}}</p>
   <a-alert v-if="error" :message="error" type="error" show-icon class="mb"/>
   <a-form :model="login" layout="vertical" @finish="authenticate">
    <a-form-item label="管理员账号"><a-input v-model:value="login.username" aria-label="管理员账号" placeholder="请输入管理员账号" autocomplete="username" :maxlength="64" required size="large"/></a-form-item>
    <a-form-item label="密码"><a-input-password v-model:value="login.password" aria-label="密码" :placeholder="setup?'设置12至72字节的独立密码':'请输入密码'" :autocomplete="setup?'new-password':'current-password'" required size="large"/></a-form-item>
    <a-button type="primary" html-type="submit" size="large" block :loading="busy">{{setup?'创建并进入后台':'登录管理后台'}}</a-button>
   </a-form><p class="login-note">这是管理前端用户的平台后台。卖家账号请访问运营工作台。</p>
  </div></main>
 </div>
 <DistributorPortal v-else-if="me.distributor_id" @logout="logout"/><div v-else class="admin-shell">
  <aside class="sidebar"><a class="brand" href="/admin/overview" @click.prevent="navigate('overview')"><span class="brand-mark">鹅</span><span>大白鹅<small>平台管理后台</small></span></a><div class="nav-label">平台运营</div><nav><button v-for="item in menus" :key="item.key" :class="{active:page===item.key}" @click="navigate(item.key)"><AppIcon :name="item.icon"/><span>{{item.title}}</span><i v-if="item.key==='approvals'&&overview.pending_approvals">{{overview.pending_approvals}}</i></button></nav><div class="sidebar-foot"><span class="green-dot"/>独立管理员会话</div></aside>
  <div class="main-shell"><header class="topbar"><span>平台管理 <span class="slash">/</span> {{current.title}}</span><div><span class="admin-avatar">{{me.username.slice(0,1).toUpperCase()}}</span><b>{{me.username}}</b><a-button type="text" @click="logout">退出登录</a-button></div></header>
   <main class="content"><div class="heading"><div><span class="eyebrow">PLATFORM / {{page.toUpperCase()}}</span><h1>{{current.title}}</h1><p>{{current.desc}}</p></div><a-space wrap><a-button @click="load" :loading="busy">刷新数据</a-button><a-button v-if="page==='users'&&can('admin:config:write')" type="primary" @click="newUser">新增用户</a-button><a-button v-if="page==='plans'&&can('admin:config:write')" type="primary" @click="editPlan()">新建套餐</a-button><a-button v-if="page==='codes'&&can('admin:config:write')" type="primary" @click="generate">生成激活码</a-button><a-button v-if="page==='operators'&&can('admin:config:write')" type="primary" @click="newOperator">新增管理员</a-button></a-space></div>
    <a-alert v-if="error" :message="error" type="error" show-icon class="mb"/>
    <DistributorManagement :key="distributorRevision" v-if="page==='distributors'&&can('admin:config:write')"/><AIImageSettings v-else-if="page==='ai-images'&&can('admin:config:read')" :key="distributorRevision" :writable="Boolean(can('admin:config:write'))"/><template v-else-if="page==='overview'">
     <a-spin :spinning="busy"><div class="stats"><article v-for="card in summaryCards" :key="card[0]" class="stat-card"><span class="stat-icon"><AppIcon :name="card[2]!"/></span><p>{{card[1]}}</p><strong>{{overview[card[0]!]??'—'}}</strong><span class="subtle">平台实时数据</span></article></div></a-spin>
     <section class="panel table-panel expiring-panel">
      <div class="expiring-heading"><div><h2>近七天到期用户 <a-tag color="orange">{{expiringTotal}} 人</a-tag></h2><p class="subtle">未来 7 天内会员到期的用户，按到期时间从近到远排列。</p></div></div>
      <a-table :columns="expiringColumns" :data-source="expiringUsers" :loading="busy" row-key="id" :scroll="{x:800}" :pagination="{current:expiringPage,pageSize:10,total:expiringTotal,showSizeChanger:false,showTotal:(n:number)=>`共 ${n} 人`}" @change="(p:any)=>{expiringPage=p.current;load()}">
       <template #bodyCell="{column,record}">
        <template v-if="column.key==='user'"><div class="user-cell"><span class="user-avatar">{{(record.nickname||'用').slice(0,1)}}</span><div><b>{{record.nickname||'未命名用户'}}</b><small>ID: {{record.id}}</small></div></div></template>
        <template v-else-if="column.key==='status'"><a-tag :color="record.status===1?'green':'orange'">{{record.status===1?'正常':'冻结'}}</a-tag></template>
        <template v-else-if="column.key==='vip_level'"><a-tag color="blue">VIP {{record.vip_level}}</a-tag></template>
        <template v-else-if="column.key==='vip_expire_at'">{{date(record.vip_expire_at)}}</template>
        <template v-else-if="column.key==='actions'"><a-button type="link" @click="userDetail(record)">管理用户</a-button></template>
        <template v-else>{{record[column.dataIndex]??'—'}}</template>
       </template>
       <template #emptyText><a-empty description="未来 7 天内暂无会员到期用户"/></template>
      </a-table>
     </section>
     <div class="overview-grid"><section class="panel"><h2>开始管理平台</h2><p class="subtle">从用户信息到会员权益，集中处理日常运营工作。</p><div class="quick-actions"><button @click="navigate('users')"><AppIcon name="group-outline"/><b>查看前端用户</b><span>查询账号、会员和设备</span></button><button @click="navigate('approvals')"><AppIcon name="fact-check-outline"/><b>处理待审批申请</b><span>复核毛豆与账号变更</span></button><button @click="navigate('plans')"><AppIcon name="workspace-premium-outline"/><b>配置会员套餐</b><span>维护价格与使用权益</span></button></div></section><section class="panel"><h2>管理操作说明</h2><ol class="guide"><li>在用户管理中打开用户详情。</li><li>选择会员、毛豆或账号操作并填写原因。</li><li>由另一位管理员在审批中心复核执行。</li></ol><a-button @click="navigate('operators')">管理审批账号</a-button></section></div>
    </template>
    <template v-else>
     <a-alert v-if="page==='approvals'" message="申请人不能审批自己的操作。请使用另一位管理员账号复核，申请有效期为24小时。" type="info" show-icon class="mb"/>
     <a-alert v-if="page==='operators'" message="新增管理员拥有平台现有全部管理权限；新管理员应使用自己的独立账号和密码。" type="info" show-icon class="mb"/>
     <div v-if="generated.length&&page==='codes'" class="generated panel"><div><b>本次已生成 {{generated.length}} 个激活码</b><p class="subtle">请妥善交付给对应用户，也可在列表中再次查询。</p></div><a-button @click="exportCodes">导出本批激活码</a-button></div>
     <section class="panel table-panel"><div class="filters" v-if="!['plans','configs','operators'].includes(page)">
      <a-input v-if="page==='users'" v-model:value="filters.keyword" aria-label="搜索用户" placeholder="手机号或用户昵称" allow-clear @pressEnter="pageNo=1;load()"/>
      <a-input v-if="page==='feedback'" v-model:value="filters.keyword" aria-label="搜索留言" placeholder="搜索留言内容或联系方式" style="width:280px;max-width:100%" allow-clear @pressEnter="pageNo=1;load()"/>
      <a-input v-if="['shops','ledger','payments'].includes(page)" v-model:value="filters.user_id" aria-label="用户ID筛选" placeholder="按用户 ID 筛选" allow-clear @pressEnter="pageNo=1;load()"/>
      <a-input v-if="page==='audits'" v-model:value="filters.action" placeholder="操作名称，如 config.save" allow-clear @pressEnter="pageNo=1;load()"/>
      <a-select v-if="['users','codes','approvals'].includes(page)" v-model:value="filters.status" aria-label="状态筛选" style="width:150px" :options="[{value:'',label:'全部状态'},...(page==='approvals'?[{value:'pending',label:'待审批'},{value:'executed',label:'已执行'},{value:'rejected',label:'已拒绝'}]:page==='codes'?[{value:'0',label:'未使用'},{value:'1',label:'已使用'},{value:'2',label:'已停用'}]:[{value:'1',label:'正常'},{value:'0',label:'冻结'}])]"/>
      <a-button type="primary" @click="pageNo=1;load()">查询</a-button><a-button @click="resetFilters();load()">重置</a-button><span class="result-count">共 {{total}} 条记录</span>
     </div>
     <a-table :columns="columns" :data-source="rows" :loading="busy" :row-key="(r:Row)=>r.id||r.key" :scroll="{x:page==='plans'?1600:1000}" :pagination="['plans','configs','operators'].includes(page)?false:{current:pageNo,pageSize:20,total,showSizeChanger:false,showTotal:(n:number)=>`共 ${n} 条`}" @change="(p:any)=>{pageNo=p.current;load()}">
      <template #bodyCell="{column,record,text}">
       <template v-if="column.key==='user'"><div class="user-cell"><span class="user-avatar">{{(record.nickname||'用').slice(0,1)}}</span><div><b>{{record.nickname||'未命名用户'}}</b><small>ID: {{record.id}}</small></div></div></template>
       <template v-else-if="page==='feedback'&&column.key==='content'">
        <div class="feedback-copy">{{text}}</div>
       </template>
       <template v-else-if="page==='feedback'&&column.key==='contact'">
        <span v-if="text" class="feedback-copy">{{text}}</span><span v-else class="subtle">未填写</span>
       </template>
       <template v-else-if="column.key==='status'"><a-tag :color="text===1||text==='executed'?'green':text===0||text==='pending'?'orange':'default'">{{statusLabel(text)}}</a-tag><small v-if="page==='approvals'&&text==='pending'&&new Date(record.expires_at)<new Date()" class="danger">已过期</small></template>
       <template v-else-if="column.key==='api_status'"><a-tag :color="text===1?'green':'orange'">{{text===1?'正常':'异常 / 未校验'}}</a-tag></template>
       <template v-else-if="column.key==='vip_level'"><a-tag :color="text>0&&new Date(record.vip_expire_at)>new Date()?'blue':'default'">{{text>0?'VIP '+text:'普通用户'}}</a-tag><small v-if="text>0">{{date(record.vip_expire_at)}}</small></template>
       <template v-else-if="column.key==='action'">{{actions[text]||text}}</template>
       <template v-else-if="column.key==='target_user'">{{record.payload?.user_id}}</template>
       <template v-else-if="column.key==='distributor_name'">{{text||'平台直营'}}<small v-if="record.distributor_level_name">{{record.distributor_level_name}}</small></template><template v-else-if="column.key==='permissions'"><span class="subtle">{{text?.length||0}} 项平台权限</span></template>
       <template v-else-if="column.key==='join_wb'">{{text===1?'支持':'不支持'}}</template>
       <template v-else-if="column.key==='privileges'"><span class="plan-privileges" :title="Array.isArray(text)?text.join('、'):''">{{Array.isArray(text)&&text.length?text.join('、'):'—'}}</span></template>
       <template v-else-if="column.key==='value'"><code class="config-preview">{{text===undefined?'尚未配置':JSON.stringify(text)}}</code></template>
       <template v-else-if="column.key==='actions'">
        <template v-if="page==='users'"><a-button type="link" @click="userDetail(record)">管理用户</a-button><a-button v-if="can('admin:config:write')" type="link" @click="assignUser(record)">设置分销商</a-button><a-button v-if="can('admin:config:write')&&record.status===1" type="link" :loading="entering===String(record.id)" @click="enterUser(record)">进入用户页面</a-button></template>
        <a-button v-if="page==='plans'&&can('admin:config:write')" type="link" @click="editPlan(record)">编辑</a-button>
        <a-button v-if="page==='plans'&&can('admin:config:write')" type="link" danger @click="openModal('delete-plan',{id:record.id,name:record.name,code:record.code,reason:''})">删除</a-button>
        <a-button v-if="page==='codes'&&record.status===0&&can('admin:config:write')" type="link" danger @click="openModal('disable',{id:record.id,reason:''})">停用</a-button>
        <a-button v-if="page==='configs'&&can('admin:config:write')" type="link" @click="configEdit(record)">配置</a-button>
        <template v-if="page==='approvals'"><a-button type="link" @click="openModal('payload',record)">详情</a-button><template v-if="record.status==='pending'&&new Date(record.expires_at)>new Date()&&String(record.requester_id)!==String(me.id)&&can('admin:approval:approve')"><a-popconfirm title="确认审批通过并执行该变更？" @confirm="approve(record,true)"><a-button type="link" :disabled="saving">通过</a-button></a-popconfirm><a-popconfirm title="确认拒绝该申请？" @confirm="approve(record,false)"><a-button type="link" danger :disabled="saving">拒绝</a-button></a-popconfirm></template><small v-else-if="record.status==='pending'&&String(record.requester_id)===String(me.id)" class="subtle">等待其他管理员</small></template>
       </template>
       <template v-else-if="column.dataIndex?.endsWith('_at')">{{date(text)}}</template>
       <template v-else-if="column.key==='change_amount'"><b :class="text>0?'positive':'danger'">{{text>0?'+':''}}{{text}}</b></template>
       <template v-else>{{text??'—'}}</template>
      </template>
      <template #emptyText><a-empty description="暂无符合条件的记录"/></template>
     </a-table></section>
    </template>
    <footer>大白鹅 · 平台管理后台 <span>当前操作账号：{{me.username}}</span></footer>
   </main>
  </div>
 </div>
 <a-drawer v-model:open="detailOpen" title="用户详情与管理" :width="840" class="user-drawer"><a-spin :spinning="detailLoading"><template v-if="detail"><div class="detail-identity"><span class="user-avatar large">{{(detail.user.nickname||'用').slice(0,1)}}</span><div><h2>{{detail.user.nickname}}</h2><p>{{detail.user.mobile}} · 用户 ID {{detail.user.id}}</p></div><a-tag :color="detail.user.status===1?'green':'red'">{{detail.user.status===1?'正常':'已冻结'}}</a-tag></div><a-tabs v-model:active-key="detailTab"><a-tab-pane key="profile" tab="账号与权益"/><a-tab-pane key="devices" tab="登录设备"/><a-tab-pane key="shops" tab="授权店铺"/><a-tab-pane key="ledger" tab="毛豆流水"/><a-tab-pane key="payments" tab="支付订单"/><a-tab-pane key="redemptions" tab="会员记录"/></a-tabs>
  <template v-if="detailTab==='profile'"><a-descriptions bordered :column="2" size="small"><a-descriptions-item label="所属分销商">{{detail.user.distributor_name||'平台直营'}}</a-descriptions-item><a-descriptions-item label="分销商等级 / 折扣">{{detail.user.distributor_level_name||'—'}} {{detail.user.distributor_discount_percent?detail.user.distributor_discount_percent/10+'折':''}}</a-descriptions-item><a-descriptions-item label="邮箱">{{detail.user.email||'—'}}</a-descriptions-item><a-descriptions-item label="店铺数">{{detail.shop_count}}</a-descriptions-item><a-descriptions-item label="会员等级">{{detail.user.vip_level||'普通用户'}}</a-descriptions-item><a-descriptions-item label="会员到期">{{date(detail.user.vip_expire_at)}}</a-descriptions-item><a-descriptions-item label="毛豆余额">{{detail.user.bean}}</a-descriptions-item><a-descriptions-item label="日刊登额度">{{detail.user.daily_listing_quota}}</a-descriptions-item><a-descriptions-item label="注册时间">{{date(detail.user.created_at)}}</a-descriptions-item><a-descriptions-item label="最近登录">{{date(detail.user.last_login_at)}}</a-descriptions-item></a-descriptions><h3 class="section-title">用户管理操作</h3><a-alert message="用户变更需填写原因并经另一位管理员审批，提交申请不会立即修改用户数据。" type="info" show-icon class="mb"/><a-space wrap v-if="can('admin:approval:request')"><a-button @click="userAction('tenant.profile')">修改用户资料</a-button><a-button @click="userAction('tenant.membership')">开通 / 续期会员</a-button><a-button @click="userAction('finance.bean_adjust')">调整毛豆</a-button><a-button @click="userAction('tenant.membership_revoke')">取消会员</a-button><a-button danger @click="userAction(detail.user.status===1?'tenant.freeze':'tenant.unfreeze')">{{detail.user.status===1?'冻结账号':'解冻账号'}}</a-button><a-button danger @click="userAction('tenant.revoke_sessions')">撤销全部登录</a-button></a-space></template>
  <template v-else-if="detailTab==='devices'"><a-list :data-source="detail.devices" item-layout="horizontal"><template #renderItem="{item}"><a-list-item><a-list-item-meta :title="item.device_name||item.device_id" :description="`${item.ip||''} · 最近活跃 ${date(item.last_active_at)}`"/><template #actions><a-button v-if="can('admin:approval:request')" type="link" danger @click="userAction('tenant.remove_device',item.device_id)">申请移除</a-button></template></a-list-item></template></a-list></template>
  <a-table v-else :columns="recordColumns" :data-source="detailRows" row-key="id" :scroll="{x:650}" :pagination="{current:detailPage,pageSize:10,total:detailTotal,showSizeChanger:false}" @change="(p:any)=>{detailPage=p.current;loadDetailRecords()}"><template #bodyCell="{column,text}">{{column.dataIndex.endsWith('_at')?date(text):text}}</template></a-table>
 </template></a-spin></a-drawer>
 <a-modal :open="Boolean(modal)" :title="modalTitle" :width="modal==='config'?760:600" :confirm-loading="saving" :ok-text="modal==='delete-plan'?'确认删除':modal==='user'?'创建用户':'确定'" :ok-button-props="{danger:modal==='delete-plan'}" :footer="modal==='payload'?null:undefined" @ok="submit" @cancel="modal='';form.password='';form.confirm_password=''">
  <a-alert v-if="formError" :message="formError" type="error" show-icon class="mb"/>
  <a-form :model="form" layout="vertical">
   <template v-if="modal==='assign-distributor'"><p>用户：{{form.nickname}}（ID {{form.user_id}}）</p><a-form-item label="所属分销商"><a-select v-model:value="form.distributor_id" show-search :filter-option="false" @search="getDistributors" :options="[{value:0,label:'平台直营（无分销商）'},...distributorOptions.map(d=>({value:d.id,label:d.name}))]"/></a-form-item><a-form-item label="操作原因"><a-textarea v-model:value="form.reason" :maxlength="500"/></a-form-item></template><template v-if="modal==='user'">
    <div class="form-grid">
     <a-form-item label="手机号" required><a-input v-model:value="form.mobile" aria-label="新用户手机号" placeholder="输入用于登录的手机号" autocomplete="off" :maxlength="20"/></a-form-item>
     <a-form-item label="昵称"><a-input v-model:value="form.nickname" aria-label="新用户昵称" placeholder="选填，留空自动生成" :maxlength="60"/></a-form-item>
     <a-form-item label="登录密码" required><a-input-password v-model:value="form.password" aria-label="新用户登录密码" placeholder="8～72 字节" autocomplete="new-password" :maxlength="72"/></a-form-item>
     <a-form-item label="确认密码" required><a-input-password v-model:value="form.confirm_password" aria-label="确认新用户密码" placeholder="再次输入登录密码" autocomplete="new-password" :maxlength="72"/></a-form-item>
    </div>
    <a-form-item label="邮箱"><a-input v-model:value="form.email" aria-label="新用户邮箱" placeholder="选填" :maxlength="120"/></a-form-item>
    <p class="subtle mb">创建后可使用手机号和密码登录。账号默认为普通用户，会员权益和毛豆可在用户详情中另行申请。</p>
   </template>
   <template v-if="modal==='action'"><p class="subtle">目标用户 ID：{{form.user_id}} · {{actions[form.action]}}</p><a-alert v-if="form.action!=='tenant.profile'" message="提交后进入双人审批，另一位管理员通过后执行。" type="info" class="mb"/>
    <template v-if="form.action==='tenant.profile'"><a-form-item label="昵称"><a-input v-model:value="form.nickname" aria-label="用户昵称" :maxlength="60"/></a-form-item><a-form-item label="邮箱"><a-input v-model:value="form.email" :maxlength="120"/></a-form-item></template>
    <a-form-item v-if="form.action==='finance.bean_adjust'" label="毛豆调整数量（正数增加，负数扣减）"><a-input-number v-model:value="form.amount" aria-label="毛豆调整数量" :min="-100000000" :max="100000000" :precision="0" style="width:100%"/></a-form-item>
    <a-form-item v-if="form.action==='tenant.membership'" label="会员套餐"><a-select v-model:value="form.plan_code" aria-label="会员套餐" placeholder="请选择已启用套餐" :options="plans.filter(p=>p.status===1).map(p=>({value:p.code,label:`${p.name} · ${p.days}天 · 等级${p.level}`}))"/><p class="subtle">按套餐天数开通；已有有效期会顺延。有效会员不能直接降级。</p></a-form-item>
    <a-form-item v-if="form.action==='tenant.remove_device'" label="设备标识"><a-input :value="form.device_id" disabled/></a-form-item>
   </template>
   <template v-if="modal==='plan'">
    <div class="form-grid">
     <a-form-item label="套餐名称"><a-input v-model:value="form.name" aria-label="套餐名称" :maxlength="60"/></a-form-item>
     <a-form-item label="套餐编码"><a-input v-model:value="form.code" aria-label="套餐编码" :maxlength="32"/></a-form-item>
     <a-form-item label="会员等级"><a-input-number v-model:value="form.level" aria-label="会员等级" :min="1" :max="100" :precision="0"/></a-form-item>
     <a-form-item label="有效天数"><a-input-number v-model:value="form.days" aria-label="有效天数" :min="1" :max="3650" :precision="0"/></a-form-item>
     <a-form-item label="售价 (CNY)"><a-input-number v-model:value="form.price" aria-label="套餐售价" :min="0" :max="1000000" :precision="2"/></a-form-item>
     <a-form-item label="原价 (CNY)"><a-input-number v-model:value="form.origin_price" aria-label="套餐原价" :min="0" :max="1000000" :precision="2"/></a-form-item>
     <a-form-item label="设备上限"><a-input-number v-model:value="form.device_limit" aria-label="设备上限" :min="1" :max="100" :precision="0"/></a-form-item>
     <a-form-item label="每日刊登额度"><a-input-number v-model:value="form.listing_quota" aria-label="每日刊登额度" :min="0" :max="1000000" :precision="0"/></a-form-item>
     <a-form-item label="WB 支持"><a-select v-model:value="form.join_wb" aria-label="WB 支持" :options="[{value:1,label:'支持'},{value:0,label:'不支持'}]"/></a-form-item>
     <a-form-item label="排序"><a-input-number v-model:value="form.sort" aria-label="套餐排序" :min="-2147483648" :max="2147483647" :precision="0"/></a-form-item>
     <a-form-item label="状态"><a-select v-model:value="form.status" aria-label="套餐状态" :options="[{value:1,label:'启用'},{value:0,label:'停用'}]"/></a-form-item>
    </div>
    <a-form-item label="权益说明"><a-select v-model:value="form.privileges" mode="tags" aria-label="套餐权益说明" placeholder="输入一项权益后按回车添加" :max-tag-count="4" :token-separators="['，',';','；']"/></a-form-item>
    <p class="subtle mb">同等级启用套餐的设备上限须一致。修改编码后，待审批的会员开通申请需重新发起。</p>
   </template>
   <template v-if="modal==='delete-plan'"><a-alert type="warning" show-icon class="mb" :message="`确认删除「${form.name}」（${form.code}）？`" description="删除后该套餐不再可用，相关未使用激活码将停用。已开通会员的等级、到期时间和历史记录会保留。"/></template>
   <template v-if="modal==='generate'"><a-form-item label="会员套餐"><a-select v-model:value="form.plan_code" aria-label="生成码套餐" placeholder="请选择套餐" :options="plans.filter(p=>p.status===1).map(p=>({value:p.code,label:p.name}))"/></a-form-item><div class="form-grid"><a-form-item label="生成数量"><a-input-number v-model:value="form.count" :min="1" :max="100" :precision="0"/></a-form-item><a-form-item label="激活码有效天数"><a-input-number v-model:value="form.valid_days" :min="1" :max="3650" :precision="0"/></a-form-item></div></template>
   <template v-if="modal==='config'"><a-form-item label="配置键"><a-input :value="form.key" disabled/></a-form-item><a-form-item label="配置值 (JSON)"><a-textarea v-model:value="form.value" aria-label="配置JSON" :rows="12" class="json-editor"/></a-form-item><p class="subtle">当前版本 {{form.expected_version}}；保存时将校验版本，防止覆盖其他管理员修改。</p></template>
   <template v-if="modal==='operator'"><a-form-item label="新管理员账号"><a-input v-model:value="form.username" aria-label="新管理员账号" :maxlength="64" autocomplete="off"/></a-form-item><a-form-item label="独立密码（12至72字节）"><a-input-password v-model:value="form.password" aria-label="新管理员密码" autocomplete="new-password"/></a-form-item></template>
   <template v-if="modal==='payload'"><a-descriptions :column="1" bordered><a-descriptions-item label="操作">{{actions[form.action]||form.action}}</a-descriptions-item><a-descriptions-item label="申请人">{{form.requester_id}}</a-descriptions-item><a-descriptions-item label="审批人">{{form.approver_id||'尚未审批'}}</a-descriptions-item><a-descriptions-item label="原因">{{form.reason}}</a-descriptions-item><a-descriptions-item label="到期时间">{{date(form.expires_at)}}</a-descriptions-item></a-descriptions><pre class="payload">{{pretty(form.payload)}}</pre></template>
   <a-form-item v-if="['action','user','plan','delete-plan','generate','config','disable'].includes(modal)" label="操作原因"><a-textarea v-model:value="form.reason" aria-label="操作原因" placeholder="填写真实操作原因或工单编号" :maxlength="500" :rows="3"/></a-form-item>
  </a-form>
 </a-modal>
</a-config-provider>
</template>

<style scoped>
.feedback-copy {
  display: block;
  max-height: 10rem;
  overflow: auto;
  overflow-wrap: anywhere;
  white-space: pre-wrap;
  line-height: 1.75;
}
</style>
