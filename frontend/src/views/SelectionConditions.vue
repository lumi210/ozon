<script setup lang="ts">
import {computed,onBeforeUnmount,onMounted,reactive,ref} from 'vue';
import {message} from 'ant-design-vue';
import {api,money,session} from '../api';
import {imageSearch1688} from '../sourcing';
import {conditionPresets,conditionQuery,metric,ozonProductLink,type ConditionProduct} from '../selection-conditions';
import SelectionSync from '../components/SelectionSync.vue';
import {selectionCategoryOptions} from '../selection-sync';
import {connectPlugin,pluginRequest,pluginState} from '../plugin';
import {enrichSelection} from '../selection-enrichment';
const filters=reactive<Record<string,string>>({}),modes=ref<string[]>([]),copyable=ref(false),advanced=ref(true),preset=ref('');
const rows=ref<ConditionProduct[]>([]),meta=ref<any>({}),total=ref(0),page=ref(1),size=ref(50),sort=ref('growth:desc'),busy=ref(false),saving=ref(false),error=ref(''),selected=ref<string[]>([]);
const canWrite=!session()?.admin_view;let generation=0;const applied=ref<Record<string,string>>({});
const count=computed(()=>Object.keys(applied.value).length);
const detailsBusy=ref(false),detailsStop=ref(false),detailsStatus=ref(''),detailsError=ref('');
async function enrichProducts(items:ConditionProduct[]){
 if(detailsBusy.value)return;detailsError.value='';
 if(!items.length){detailsStatus.value='本页商品已有克重，无需补充';return;}
 detailsBusy.value=true;detailsStop.value=false;detailsStatus.value='正在连接规格读取通道…';
 try{
  if(!pluginState.value.installed||pluginState.value.version.localeCompare('1.9.38',undefined,{numeric:true})<0)throw Error('请更新至插件1.9.38并刷新本页，使用新的商品规格读取通道');
  if(!pluginState.value.sessionSent)await connectPlugin();
  const snapshot=meta.value.synced_at;
  const result=await enrichSelection({items,read:sku=>pluginRequest('TOP_PRODUCT_DETAILS',{sku}),save:data=>api('/api.selection.condition/enrich',{...data,synced_at:snapshot},'POST'),apply:(sku,data)=>{const item=items.find(row=>row.sku===sku);if(item)Object.assign(item,data);},stopped:()=>detailsStop.value,progress:text=>detailsStatus.value=text,pause:()=>new Promise(resolve=>setTimeout(resolve,3200))});
  detailsStatus.value='已尝试 '+result.attempted+'/'+items.length+' 件，取得克重 '+result.weighted+' 件，未提供 '+result.missing+' 件，失败 '+result.failed+' 件'+(result.blocked?'；读取受限，已停止':result.stopped?'；已停止':'');
  detailsError.value=result.errors.slice(0,3).join('；')+(result.errors.length>3?'；另有 '+(result.errors.length-3)+' 项提示':'');
 }catch(e:any){detailsStatus.value='规格读取未开始';detailsError.value=e.message;}finally{detailsBusy.value=false;}
}
onBeforeUnmount(()=>{detailsStop.value=true;});
const columns=[{title:'Ozon 商品',key:'product',width:330},{title:'所属类目',key:'category',width:220},{title:'月均成交价 / 克重',key:'price',width:170},{title:'月销 / 增速',key:'sales',width:160},{title:'加购 / 未赎回',key:'conversion',width:155},{title:'评分 / 上架',key:'rating',width:135},{title:'操作',key:'actions',width:200,fixed:'right'}];
const ranges=[{key:'growth_min',label:'销售额环比下限（%）',placeholder:'如 20'},{key:'card_cart_rate_min',label:'加购率下限（%）',placeholder:'如 10'},{key:'return_cancel_rate_max',label:'未赎回比例上限（%）',placeholder:'如 15'},{key:'rating_min',label:'评分下限（0–5）',placeholder:'如 4.5'}];
const sortOptions=[['growth:desc','销售额环比从高到低'],['sales:desc','月销量从高到低'],['price:asc','售价从低到高'],['price:desc','售价从高到低'],['rating:desc','评分从高到低'],['listing_days:asc','最新上架优先']].map(([value,label])=>({value,label}));
async function load(){const id=++generation;busy.value=true;error.value='';try{const [sort_field,sort_order]=sort.value.split(':');const data=await api('/api.selection.condition/lists',{...applied.value,page:page.value,page_size:size.value,sort_field,sort_order});if(id!==generation)return;rows.value=data.list||[];meta.value=data;total.value=data.total||0;}catch(e:any){if(id===generation){error.value=e.message;rows.value=[];total.value=0;}}finally{if(id===generation)busy.value=false;}}
function search(){try{applied.value=conditionQuery(filters,modes.value,copyable.value);page.value=1;selected.value=[];load();}catch(e:any){error.value=e.message;}}
function clear(){Object.keys(filters).forEach(k=>delete filters[k]);modes.value=[];copyable.value=false;preset.value='';}
function reset(){clear();sort.value='growth:desc';search();}
function choose(key:string){clear();const p=conditionPresets.find(p=>p.key===key);if(p)Object.assign(filters,p.values);preset.value=key;search();}
function tableChange(p:any){page.value=p.current;size.value=p.pageSize;load();}
async function save(skus=selected.value){if(saving.value||!skus.length)return;saving.value=true;error.value='';try{const result=await api('/api.selection.condition/save',{skus},'POST');message.success('已加入收藏夹 '+result.added+' 件'+(result.existing?'，'+result.existing+' 件已存在':''));selected.value=[];}catch(e:any){error.value=e.message;}finally{saving.value=false;}}
onMounted(load);
</script>
<template>
 <div class="page-heading"><div><span class="condition-eyebrow">选品工作台</span><h1>Ozon 条件选品</h1><p>从已同步的真实商品分析筛选候选，再核对规格与货源。</p></div><a-space wrap><router-link to="/product/favorites">查看收藏夹</router-link><SelectionSync :company="meta.company" :disabled="!canWrite" @synced="selected=[];load()"/></a-space></div>
 <a-alert v-if="error" :message="error" type="error" show-icon class="condition-alert"/>
 <section class="panel condition-filter">
  <div class="condition-presets"><span>快捷场景</span><a-button v-for="p in conditionPresets" :key="p.key" size="small" :type="preset===p.key?'primary':'default'" @click="choose(p.key)">{{p.name}}</a-button><small>筛选快照 · 不扣毛豆</small></div>
  <form @submit.prevent="search">
   <div class="condition-grid">
    <label>关键词 / SKU<a-input v-model:value="filters.keyword" placeholder="商品名称、SKU或类目" aria-label="选品关键词" allow-clear/></label>
    <label>品牌过滤<a-select v-model:value="filters.brand_mode" aria-label="品牌过滤" :options="[{value:'all',label:'不限品牌'},{value:'unbranded',label:'仅无品牌'},{value:'branded',label:'仅有品牌'},{value:'unknown',label:'品牌未提供'}]" placeholder="不限品牌"/></label>
    <label>上架时间<a-select v-model:value="filters.listing_days_max" aria-label="上架时间" allow-clear :options="[{value:'30',label:'近30天新品'},{value:'90',label:'近90天新品'},{value:'180',label:'近180天商品'}]" placeholder="不限"/></label>
    <label>月销量（件）<div class="condition-range"><a-input v-model:value="filters.sales_min" aria-label="月销量最小值" placeholder="最少" inputmode="decimal"/><span>–</span><a-input v-model:value="filters.sales_max" aria-label="月销量最大值" placeholder="最多" inputmode="decimal"/></div></label>
    <label>月均成交价（RUB）<div class="condition-range"><a-input v-model:value="filters.price_min" aria-label="售价最小值" placeholder="最低" inputmode="decimal"/><span>–</span><a-input v-model:value="filters.price_max" aria-label="售价最大值" placeholder="最高" inputmode="decimal"/></div></label>
    <label>重量上限（g）<a-input v-model:value="filters.weight_g_max" aria-label="重量上限" placeholder="如 2000" inputmode="decimal"/></label>
   </div>
   <div v-if="advanced" class="condition-grid advanced-grid">
    <label v-for="r in ranges" :key="r.key">{{r.label}}<a-input v-model:value="filters[r.key]" :aria-label="r.label" :placeholder="r.placeholder" inputmode="decimal"/></label>
    <label>评价数（条）<div class="condition-range"><a-input v-model:value="filters.review_count_min" aria-label="评价数最小值" placeholder="最少" inputmode="numeric"/><span>–</span><a-input v-model:value="filters.review_count_max" aria-label="评价数最大值" placeholder="最多" inputmode="numeric"/></div></label>
    <label>一级类目<a-select v-model:value="filters.category1" aria-label="商品类目" allow-clear show-search :options="(meta.categories||[]).map((v:string)=>({value:v,label:v}))" placeholder="全部已同步类目" @change="filters.category2='';filters.category3=''"/></label>
    <label>二级类目<a-select v-model:value="filters.category2" aria-label="二级类目" allow-clear show-search :options="selectionCategoryOptions(meta.category_paths||[],filters,2)" placeholder="全部二级类目" @change="filters.category3=''"/></label>
    <label>三级类目<a-select v-model:value="filters.category3" aria-label="三级类目" allow-clear show-search :options="selectionCategoryOptions(meta.category_paths||[],filters,3)" placeholder="全部三级类目"/></label>
   </div>
   <div v-if="advanced" class="condition-modes"><strong>配送方式</strong><a-checkbox-group v-model:value="modes" :options="['FBO','FBS','rFBS','FBP','OZON']"/><a-tooltip title="平台提供明确可跟卖标记时才可筛选；缺失不视为可跟卖"><a-checkbox v-model:checked="copyable" :disabled="!meta.available?.copyable">仅可跟卖商品</a-checkbox></a-tooltip></div>
   <div class="condition-controls"><a-button type="text" @click="advanced=!advanced">{{advanced?'收起高级条件':'展开高级条件'}}</a-button><a-select v-model:value="sort" aria-label="选品排序" :options="sortOptions" @change="page=1;load()"/><span v-if="count" class="condition-count">已应用 {{count}} 项条件</span><a-space><a-button @click="reset">重置</a-button><a-button type="primary" html-type="submit" :loading="busy">开始选品</a-button></a-space></div>
  </form>
 </section>
 <section class="panel condition-results">
  <a-alert v-if="meta.outdated_count" :message="'还有 '+meta.outdated_count+' 件旧版快照商品。请更新至插件1.9.37后重新同步，以恢复图片、月均成交价和完整类目。'" type="info" show-icon class="condition-alert"/>
  <a-alert v-if="meta.capped_scopes?.length" :message="'有 '+meta.capped_scopes.length+' 个查询范围达到平台返回上限；可选更细类目并合并同步，当前数量不是全平台总数。'" type="warning" show-icon class="condition-alert"/>
  <a-space class="condition-alert"><a-button :disabled="!canWrite||!rows.length||detailsBusy" @click="enrichProducts(rows.filter(r=>r.weight_g==null))">补充本页克重</a-button><a-button v-if="detailsBusy" @click="detailsStop=true">当前商品完成后停止</a-button><small role="status">{{detailsStatus}}</small></a-space>
  <a-alert v-if="detailsError" :message="detailsError" type="warning" show-icon class="condition-alert"/>
  <div class="condition-summary"><div><strong>匹配 {{total.toLocaleString()}} 件</strong><span> / 已同步 {{(meta.loaded||0).toLocaleString()}} 件</span><small>{{meta.synced_at?'更新于 '+new Date(meta.synced_at).toLocaleString():'尚未同步数据'}}{{meta.company?' · 公司 '+meta.company:''}}{{meta.loaded?(meta.complete?' · 本次读取完成':' · 部分快照'):''}}</small></div><a-space><span v-if="selected.length">已选 {{selected.length}} 件</span><a-button v-if="selected.length" @click="selected=[]">清空选择</a-button><a-button :disabled="!canWrite||!selected.length" :loading="saving" @click="save()">加入收藏夹</a-button></a-space></div>
  <a-table :data-source="rows" :columns="columns" row-key="sku" :loading="busy" :scroll="{x:1450}" :row-selection="{selectedRowKeys:selected,preserveSelectedRowKeys:true,onChange:(keys:any[])=>selected=keys.map(String)}" :pagination="{current:page,pageSize:size,total,showSizeChanger:true,pageSizeOptions:['20','50','100'],showTotal:(n:number)=>'共 '+n+' 件'}" @change="tableChange">
   <template #emptyText><a-empty :description="meta.loaded?'当前条件没有匹配商品，可减少筛选条件':'点击“同步商品数据”，从已登录卖家后台读取商品'"/></template>
   <template #bodyCell="{column,record}">
    <div v-if="column.key==='product'" class="condition-product"><a-image v-if="record.image" :src="record.image" :width="48" :height="62" :alt="record.title+' 商品主图，点击放大'" referrerpolicy="no-referrer"/><span v-else class="condition-image-empty">暂无图片</span><div><a :href="ozonProductLink(record)" target="_blank" rel="noopener noreferrer">{{record.title}}</a><small>SKU {{record.sku}}</small><a-tag>{{record.brand_status==='unbranded'?'无品牌':record.brand_status==='unknown'?'品牌未提供':record.brand}}</a-tag><a-tag v-if="record.fulfillment&&record.fulfillment!=='-'">{{record.fulfillment}}</a-tag></div></div>
    <div v-else-if="column.key==='category'" class="condition-cell"><template v-if="record.category1||record.category2||record.category3"><span>一级：{{record.category1||'—'}}</span><span>二级：{{record.category2||'—'}}</span><span>三级：{{record.category3||'—'}}</span></template><span v-else>{{record.category||'—'}}</span></div>
    <div v-else-if="column.key==='price'" class="condition-cell"><strong>{{record.price!=null?money(record.price,'RUB'):'—'}}</strong><small>{{record.price_kind==='monthly_average'?'月均成交价':'来源价格'}}</small><small>{{record.price_cny!=null?'约 '+money(record.price_cny,'CNY'):record.price!=null?'人民币换算不可用':'价格未提供'}}</small><small v-if="record.current_price!=null">详情售价 {{money(record.current_price,'RUB')}}</small><span>{{record.weight_g!=null?metric(record.weight_g,' g'):'重量未提供'}}{{record.weight_basis==='package'?'（含包装）':record.weight_basis==='product'?'（商品）':''}}</span><a-button v-if="record.weight_g==null" size="small" type="link" :disabled="!canWrite||detailsBusy" @click="enrichProducts([record])">读取商品规格</a-button></div>
    <div v-else-if="column.key==='sales'" class="condition-cell"><strong>{{metric(record.sales,' 件')}} <b :class="Number(record.growth)>0?'condition-positive':Number(record.growth)<0?'condition-negative':'condition-muted'">{{record.growth!=null?(Number(record.growth)>0?'+':'')+metric(record.growth,'%'):'—'}}</b></strong><small>月销售额 {{record.revenue!=null?money(record.revenue,'RUB'):'—'}}</small><small>增速为销售额环比</small></div>
    <div v-else-if="column.key==='conversion'" class="condition-cell"><span>加购 {{metric(record.card_cart_rate,'%')}}</span><a-tooltip title="根据平台赎回率换算：100%减赎回率；不等同于单独的退货率"><small>未赎回 {{metric(record.return_cancel_rate,'%')}}</small></a-tooltip></div>
    <div v-else-if="column.key==='rating'" class="condition-cell"><strong>★ {{metric(record.rating)}} <small class="inline">({{metric(record.review_count)}})</small></strong><small>上架 {{metric(record.listing_days,' 天')}}</small></div>
    <a-space v-else-if="column.key==='actions'" direction="vertical" size="small"><a-button size="small" type="primary" :href="imageSearch1688(record.image)||undefined" :disabled="!imageSearch1688(record.image)" target="_blank" rel="noopener noreferrer">找1688货源 ↗</a-button><a-space><a :href="ozonProductLink(record)" target="_blank" rel="noopener noreferrer">商品链接 ↗</a><a-button size="small" type="link" :disabled="!canWrite||record.price==null||Number(record.price)<=0" @click="save([record.sku])">收藏</a-button></a-space></a-space>
   </template>
  </a-table>
 </section>
 <p class="condition-footnote">数据范围为当前账号已同步的Ozon月度商品分析；各查询范围约1000件，按类目合并快照最多20000件，不代表全平台。金额为月均成交价，当前售价请打开商品页面核对。重量仅显示平台明确提供的克重，不由体积换算。缺失指标显示“—”，设置对应条件会排除缺失项。{{meta.fx_rate?'人民币换算：1 RUB ≈ '+meta.fx_rate+' CNY，汇率更新于 '+(meta.fx_updated_at?new Date(meta.fx_updated_at).toLocaleString():'未提供')+'。':'系统未配置有效RUBCNY汇率时不进行人民币估算。'}} 毛利需结合采购价和物流成本计算；可跟卖及商品标签以平台明确返回为准。</p>
</template>
<style scoped>
.condition-eyebrow{font-size:11px;color:var(--ui-secondary);letter-spacing:1px}.condition-alert{margin-bottom:16px}.condition-filter{padding:22px 24px;margin-bottom:18px}.condition-presets{display:flex;align-items:center;gap:9px;flex-wrap:wrap;margin-bottom:22px}.condition-presets>span{font-size:12px;color:var(--ui-secondary);margin-right:4px}.condition-presets small{margin-left:auto;font-size:11px;color:var(--ui-secondary)}.condition-grid{display:grid;grid-template-columns:repeat(6,minmax(0,1fr));gap:18px 14px}.condition-grid label{display:flex;flex-direction:column;gap:7px;font-size:12px;font-weight:500}.condition-grid .ant-select{width:100%}.condition-range{display:flex;gap:7px;align-items:center}.condition-range>span{color:var(--ui-secondary)}.advanced-grid{margin-top:20px}.condition-modes{display:flex;gap:16px;align-items:center;flex-wrap:wrap;margin:22px 0 4px;font-size:12px}.condition-modes strong{font-size:12px}.condition-controls{display:flex;align-items:center;gap:14px;margin-top:22px;border-top:1px solid var(--ui-border);padding-top:16px}.condition-controls>.ant-select{width:205px}.condition-controls>.ant-space{margin-left:auto}.condition-count{font-size:11px;color:var(--ui-secondary)}.condition-results{padding:20px 24px}.condition-summary{display:flex;align-items:center;justify-content:space-between;gap:12px;margin-bottom:20px;font-size:12px}.condition-summary>div>span{color:var(--ui-secondary)}.condition-summary small{display:block;margin-top:6px;font-size:11px;color:var(--ui-secondary)}.condition-product{display:flex;gap:13px;align-items:center}.condition-product>img,.condition-image-empty{width:48px;height:62px;object-fit:contain;flex:none;border-radius:5px}.condition-image-empty{display:grid;place-content:center;font-size:10px;color:var(--ui-secondary);background:var(--ui-bg)}.condition-product a{color:var(--ui-text);font-weight:500;line-height:1.5}.condition-product a:hover{color:var(--ui-primary)}.condition-product small{display:block;margin:5px 0;color:var(--ui-secondary);font-size:10px}.condition-product .ant-tag{font-size:10px;margin-right:3px;padding:0 4px}.condition-cell{display:flex;flex-direction:column;gap:5px;font-size:12px;line-height:1.5}.condition-cell strong{font-weight:600}.condition-cell small{color:var(--ui-secondary);font-size:11px}.condition-cell b{font-size:11px;margin-left:5px}.condition-cell small.inline{display:inline}.condition-positive{color:#16976d}.condition-negative{color:#d84d56}.condition-muted{color:var(--ui-secondary)}.condition-footnote{margin:16px 4px;color:var(--ui-secondary);font-size:11px;line-height:1.9}.condition-results :deep(.ant-table){font-size:12px}.condition-results :deep(.ant-table-thead>tr>th){background:transparent!important;color:var(--ui-secondary);font-weight:500}.condition-results :deep(.ant-table-tbody>tr>td){padding-top:16px;padding-bottom:16px}@media(max-width:1400px){.condition-grid{grid-template-columns:repeat(3,minmax(0,1fr))}}@media(max-width:750px){.condition-grid{grid-template-columns:repeat(2,minmax(0,1fr))}.condition-filter,.condition-results{padding:16px}.condition-controls,.condition-summary{flex-wrap:wrap}.condition-count{display:none}.condition-presets small{width:100%;margin-left:0}}@media(max-width:480px){.condition-grid{grid-template-columns:1fr}.condition-controls>.ant-space{margin-left:0}}
.condition-results :deep(.ant-table-cell-fix-right){background:var(--ui-surface)!important}.condition-product :deep(.ant-image){flex:none}.condition-product :deep(.ant-image-img){height:62px;object-fit:contain;border-radius:5px}</style>
