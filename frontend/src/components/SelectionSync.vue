<script setup lang="ts">
import {computed,onBeforeUnmount,ref} from 'vue';
import {api} from '../api';
import {connectPlugin,pluginRequest,pluginState} from '../plugin';
import {selectionSyncScopes,syncSelection,type SelectionRange,type SelectionScope,type SelectionSyncMode} from '../selection-sync';
const props=defineProps<{company?:string;disabled?:boolean}>();
const emit=defineEmits<{synced:[]}>();
const open=ref(false),busy=ref(false),loadingCategories=ref(false),sources=ref<any[]>([]),company=ref('');
const error=ref(''),categoryError=ref(''),progress=ref(''),stop=ref(false),categories=ref<SelectionScope[]>([]);
const range=ref<SelectionRange>('expanded'),selected=ref<string[]>([]),mode=ref<SelectionSyncMode>('continue');
const expandCapped=ref(true);
let disposed=false,categoryGeneration=0;
const categoryTree=computed(()=>categories.value.map(c=>({
 id:c.id,pId:c.parent_id||undefined,value:c.id,title:c.name,label:(c.path||[c.name]).join(' / '),
})));
const scopes=computed(()=>selectionSyncScopes(categories.value,range.value,selected.value));
const canSync=computed(()=>!!company.value&&!loadingCategories.value&&!!sources.value.length&&!!scopes.value.length);
async function loadCategories(){
 const generation=++categoryGeneration;categories.value=[];selected.value=[];categoryError.value='';error.value='';progress.value='';
 if(!company.value){loadingCategories.value=false;return;}
 loadingCategories.value=true;
 try{
  const data=await pluginRequest('TOP_CATEGORIES',{company:company.value});
  if(generation!==categoryGeneration)return;
  if(!data.categories?.length)throw Error('平台未返回可选类目，请重新读取类目或选择全类目热门商品');
  categories.value=data.categories;
 }catch(e:any){if(generation===categoryGeneration)categoryError.value=e.message;}
 finally{if(generation===categoryGeneration)loadingCategories.value=false;}
}
async function prepare(){
 error.value='';categoryError.value='';progress.value='';sources.value=[];company.value='';categories.value=[];selected.value=[];categoryGeneration++;
 try{
  if(!pluginState.value.installed||pluginState.value.version.localeCompare('1.9.37',undefined,{numeric:true})<0)throw Error('本次同步修复需要插件1.9.37或更新版本，请更新插件并刷新本页');
  if(!pluginState.value.sessionSent)await connectPlugin();
  const result=await pluginRequest('CATEGORY_SOURCES');sources.value=result.sources||[];
  if(!sources.value.length)throw Error(result.errors?.[0]||'请在同一浏览器打开并登录Ozon卖家后台');
  company.value=sources.value.find(s=>s.company===props.company)?.key||(sources.value.length===1?sources.value[0].key:'');
  mode.value='continue';open.value=true;await loadCategories();
 }catch(e:any){error.value=e.message;open.value=true;}
}
async function sync(){
 if(busy.value||!canSync.value)return;
 const requestedScopes=scopes.value;
 busy.value=true;error.value='';stop.value=false;
 try{
  progress.value='正在读取已保存的采集进度…';
  const history=mode.value==='replace'?undefined:await api('/api.selection.top/progress');
  if(history?.company&&history.company!==sources.value.find(s=>s.key===company.value)?.company)throw Error('已有快照属于其他公司，请选择“重新同步”后开始');
  const result=await syncSelection({
   scopes:requestedScopes,categories:categories.value,expandCapped:range.value!=='quick'&&expandCapped.value,mode:mode.value,history,
   read:(category,offset)=>pluginRequest('TOP_PRODUCTS',{company:company.value,category,offset}),
   save:data=>api('/api.selection.top/import',data,'POST'),stopped:()=>stop.value||disposed,
   progress:text=>progress.value=text,pause:()=>new Promise(resolve=>setTimeout(resolve,3200)),
  });
  progress.value=(result.stopped?'已停止':'本次读取结束')+'：新增 '+result.added+' 件，更新已有 '+result.updated+' 件，累计 '+result.count+' 件（SKU去重）'+(result.skipped?'；跳过 '+result.skipped+' 个已读范围':'')+(result.expanded?'；已自动细分 '+result.expanded+' 个类目范围':'')+(result.capped?'；'+result.capped+' 个范围仍触及平台返回上限':'');
  if(result.warnings.length)error.value=result.warnings.join('；');
 }catch(e:any){error.value=e.message;progress.value+='；已保存分页仍可查看';}
 finally{busy.value=false;emit('synced');}
}
onBeforeUnmount(()=>{disposed=true;stop.value=true;categoryGeneration++;});
</script>
<template>
 <a-button type="primary" :disabled="disabled" @click="prepare">同步商品数据</a-button>
 <a-modal v-model:open="open" title="同步Ozon月度商品数据" :closable="!busy" :mask-closable="!busy" :keyboard="!busy" :footer="null">
  <p>一次同步可累计采集超过1000件。平台单个范围约返回前1000件，达到上限后可自动细分下级类目继续采集，按SKU去重合并；快照最多保存20000件。</p>
  <a-alert v-if="error" type="warning" show-icon :message="error" style="margin-bottom:12px"/>
  <label class="sync-field">卖家公司<a-select v-model:value="company" :disabled="busy" :options="sources.map(s=>({value:s.key,label:'公司 '+s.company+' · '+s.origin}))" placeholder="选择卖家公司" aria-label="选品数据公司" @change="loadCategories"/></label>
  <label class="sync-field">读取范围<a-select v-model:value="range" :disabled="busy||loadingCategories" :options="[{value:'expanded',label:'按一级类目逐批扩展（耗时较长）'},{value:'selected',label:'自选类目（可多选）'},{value:'quick',label:'全类目热门商品（约1000件）'}]" aria-label="读取范围"/></label>
  <div v-if="categoryError" class="sync-category-error">
   <a-alert type="warning" show-icon :message="categoryError"/>
   <a-button size="small" :disabled="busy||!company" :loading="loadingCategories" @click="loadCategories">重新读取类目</a-button>
  </div>
  <label v-if="range==='selected'" class="sync-field">自选类目
   <a-tree-select v-model:value="selected" multiple allow-clear show-search tree-data-simple-mode tree-node-label-prop="label" tree-node-filter-prop="label" :disabled="busy||loadingCategories||!categories.length" :tree-data="categoryTree" :max-tag-count="3" :dropdown-style="{maxHeight:'320px',overflow:'auto'}" placeholder="搜索或展开选择一级、二级、三级类目" aria-label="同步自选类目"/>
   <small class="sync-category-note">可跨类目多选；选择父类目会读取其下全部子类目范围。</small>
   <small v-if="selected.length" class="sync-category-note" role="status">已选 {{selected.length}} 项，将按 {{scopes.length}} 个类目范围读取{{scopes.length<selected.length?'（已合并重复的父子范围）':''}}。</small>
  </label>
  <div v-if="range!=='quick'" class="sync-field">
   <a-checkbox v-model:checked="expandCapped" :disabled="busy">达到1000件时自动采集下级类目（推荐）</a-checkbox>
   <small class="sync-category-note">逐级细分所选范围，直到未达到上限或已无下级类目；采集量更大，耗时也更长。</small>
  </div>
  <label class="sync-field">采集方式<a-select v-model:value="mode" :disabled="busy" :options="[{value:'continue',label:'继续采集新范围（跳过已读，自动去重）'},{value:'merge',label:'刷新已采集范围（去重更新并补充新品）'},{value:'replace',label:'重新同步（首批替换已有快照）'}]" aria-label="采集方式"/></label>
  <small class="sync-category-note">默认记住采集进度，下次从未完成分页和未读类目继续；平台没有新增或未读范围时，新增数可能为0。</small>
  <p class="sync-note">需要插件1.9.37。各类目仍有平台返回上限，不代表全平台商品。图片和月均成交价来自平台；未提供的重量保留缺失。支持随时停止，已保存的分页不会丢失。</p><p role="status">{{loadingCategories?'正在读取官方类目目录…':progress}}</p>
  <a-space><a-button type="primary" :loading="busy" :disabled="!canSync" @click="sync">开始同步</a-button><a-button v-if="busy" @click="stop=true">当前页完成后停止</a-button><a-button v-else @click="open=false">关闭</a-button></a-space>
 </a-modal>
</template>
<style scoped>
.sync-field{display:flex;flex-direction:column;gap:6px;margin:14px 0}
.sync-note,.sync-category-note{color:var(--ui-secondary);font-size:12px;line-height:1.7}
.sync-note{margin-top:14px}
.sync-category-error{display:flex;flex-direction:column;align-items:flex-start;gap:8px}
</style>
