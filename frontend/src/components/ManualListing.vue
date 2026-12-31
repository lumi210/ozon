<script setup lang="ts">
import { computed, nextTick, onMounted, reactive, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { api, device, session, type RecordData as Row } from '../api';
import { useWorkspace } from '../store';
import { categoryChoices, buildManualItems,onlineEditorState,pddCollectionVariants } from '../manual-listing';
import TaskResult from './TaskResult.vue';
import RichContentField from './RichContentField.vue';
import ProductImages from './ProductImages.vue';
import ListingAIField from './ListingAIField.vue';
import {isHashtagAttribute,listingAISource,listingAITarget,listingAITagValue,type ListingAIMode} from '../listing-ai';
import {isBrandDictionaryAttribute,rankDictionaryValues} from '../listing-attribute-search';
const props = defineProps<{ shopIds: string[] }>();
const route = useRoute(), router = useRouter(), store = useWorkspace();
const form = reactive<Row>({name:'',category_id:'',type_id:'',description:'',weight:undefined,depth:undefined,width:undefined,height:undefined,source_url:'',source_note:''});
const variants = ref<Row[]>([newVariant()]), attributes = ref<Row[]>([]), definitions = ref<Row[]>([]), dictionary = reactive<Row>({});
const choices = ref<Row[]>([]), category = ref<string>(), collectID = ref<string>(), requiredOnly = ref(false), attrSearch = ref('');
const busy = ref(false), saving = ref(false), error = ref(''), notice = ref(''), confirmed = ref(false), taskID = ref<string>();
const collectedFacts=ref<Row>({}),aiOpen=ref(false),aiPending=ref(false),aiSession=ref(false),aiMode=ref<ListingAIMode>('title'),aiSource=ref<Row>({}),aiEditor=ref<Row>({}),aiShop=ref(''),aiStamp=ref(''),aiDefinition=ref<Row>(),aiTool=ref<InstanceType<typeof ListingAIField>>();
const refineReview=ref<Row>();
const canWrite = computed(()=>store.user?.permissions?.includes('product:write')===true);
const onlineID=computed(()=>String(route.query.online_id||''));const onlineOffer=ref(''),onlineExtra=ref<Row>({}),onlineLoaded=ref(false);
const activeVariant = ref<string>(), attrModal = ref(false);
const editableAttributes = computed(() => activeVariant.value ? variants.value.find(v=>v.key===activeVariant.value)?.attributes || [] : attributes.value);
const visibleDefs = computed(()=>definitions.value.filter(d=>String(d.id)!=='4191' && (!requiredOnly.value || d.is_required) && (!attrSearch.value || String(d.name).toLowerCase().includes(attrSearch.value.toLowerCase()))));
const selectedCurrency = computed(()=>[...new Set(store.shops.filter(s=>props.shopIds.includes(String(s.id))).map(s=>s.currency))].join(' / '));
function newVariant() { return {key:crypto.randomUUID(),name:'',offer_id:'',price:'',old_price:'',images:'',barcode:'',video:'',video_cover:'',purchase_price:'',attributes:[]}; }
watch(()=>JSON.stringify([form,variants.value,attributes.value,props.shopIds]),()=>confirmed.value=false);
let catalogVersion=0, attributeVersion=0;
watch(()=>props.shopIds[0],()=>{catalogVersion++;attributeVersion++;choices.value=[];definitions.value=[];category.value=undefined;for(const cache of [dictionary,dictionaryVersions,dictionarySearch,noBrandLoaded])Object.keys(cache).forEach(k=>delete cache[k]);}, {flush:'sync'});
function attrKey(d:Row){return `${d.complex_id||0}:${d.id}`;}
function attrValue(d:Row) { const v=editableAttributes.value.find((a:Row)=>attrKey(a)===attrKey(d))?.values||[]; return d.dictionary_id ? d.is_collection?v.map((x:Row)=>x.dictionary_value_id):v[0]?.dictionary_value_id : d.is_collection?v.map((x:Row)=>x.value):v[0]?.value; }
function setAttr(d:Row,value:any) {
 const values=(Array.isArray(value)?value:[value]).filter(v=>v!==undefined&&v!==null&&String(v).trim()!=='').map(v=>d.dictionary_id?{dictionary_value_id:Number(v),value:(dictionary[attrKey(d)]||[]).find((o:Row)=>String(o.id)===String(v))?.value||''}:{value:String(v).trim()});
 const target=activeVariant.value?variants.value.find(v=>v.key===activeVariant.value):null;
 const updated=[...editableAttributes.value.filter((a:Row)=>attrKey(a)!==attrKey(d)),...(values.length?[{id:d.id,complex_id:d.complex_id||0,values}]:[])];
 if(target)target.attributes=updated;else attributes.value=updated;
}
async function loadCatalog(){
 error.value='';busy.value=true; const version=++catalogVersion, shop=props.shopIds[0];
 try {if(!shop)throw new Error('请先选择目标店铺');const result=await api('/api.ozon/category_tree',{shop_id:shop});if(version!==catalogVersion)return;choices.value=categoryChoices(result.result||[]);if(!choices.value.length)throw new Error('平台未返回可刊登类目');if(form.category_id&&form.type_id)category.value=`${form.category_id}:${form.type_id}`;}
 catch(e:any){error.value=e.message;}finally{busy.value=false;}
}
async function selectCategory(value:string){const selected=choices.value.find(c=>c.value===value);if(!selected)return;const changed=String(form.category_id)!==selected.category_id||String(form.type_id)!==selected.type_id;if(changed){attributes.value=[];variants.value.forEach(v=>v.attributes=[]);for(const cache of [dictionary,dictionaryVersions,dictionarySearch,noBrandLoaded])Object.keys(cache).forEach(k=>delete cache[k]);}form.category_id=selected.category_id;form.type_id=selected.type_id;await loadAttributes();}
async function loadAttributes(){
 const version=++attributeVersion;busy.value=true;error.value='';
 try {const result=await api('/api.ozon/attribute',{shop_id:props.shopIds[0],description_category_id:form.category_id,type_id:form.type_id});if(version!==attributeVersion)return;definitions.value=result.result||result.attributes||[];if(!definitions.value.length)throw new Error('平台未返回属性，请重新选择类目');}
 catch(e:any){error.value=e.message;}finally{busy.value=false;}
}
const dictionaryVersions:Row={},dictionarySearch:Row={},noBrandLoaded:Row={};
function dictionaryOptions(d:Row){const key=attrKey(d),word=String(dictionarySearch[key]||'');return rankDictionaryValues(dictionary[key]||[],word,isBrandDictionaryAttribute(d)&&!word);}
async function searchValues(d:Row,word=''){
 const key=attrKey(d),version=(dictionaryVersions[key]||0)+1;dictionaryVersions[key]=version;
 const categoryID=form.category_id,typeID=form.type_id,shop=props.shopIds[0];
 const query=word.trim(),brand=isBrandDictionaryAttribute(d);dictionarySearch[key]=query;
 try {
  let found:Row[]=[];
  if(brand&&!query&&!noBrandLoaded[key]){
   const results=await Promise.allSettled(['Без бренда','Нет бренда'].map(keyword=>api('/api.ozon/brand_search',{shop_id:shop,description_category_id:categoryID,type_id:typeID,attribute_id:d.id,keyword})));
   found=results.flatMap(result=>result.status==='fulfilled'?(result.value.result||[]):[]);noBrandLoaded[key]=true;
   if(!found.length&&results.every(result=>result.status==='rejected'))throw (results[0] as PromiseRejectedResult).reason;
  }else{
   const result=await api(query?'/api.ozon/brand_search':'/api.ozon/attribute_values',{shop_id:shop,description_category_id:categoryID,type_id:typeID,attribute_id:d.id,keyword:query});found=result.result||[];
  }
  if(dictionaryVersions[key]!==version||categoryID!==form.category_id||typeID!==form.type_id||shop!==props.shopIds[0])return;
  dictionary[key]=rankDictionaryValues([...(dictionary[key]||[]),...found],query,brand&&!query);
 }catch(e:any){error.value=e.message;}
}
function addVariant(copy?:Row){if(variants.value.length>=100){error.value='最多 100 个变体';return;}variants.value.push(copy?{...structuredClone(JSON.parse(JSON.stringify(copy))),key:crypto.randomUUID(),offer_id:''}:newVariant());}
function generateOffers(){const stamp=Date.now().toString(36).toUpperCase();variants.value.forEach((v,i)=>v.offer_id=`OZ-${stamp}-${i+1}`);}
function copyFirst(field:string){const first=variants.value[0];if(first)variants.value.slice(1).forEach(v=>v[field]=first[field]);}
function editVariant(v:Row){activeVariant.value=v.key;attrModal.value=true;}
function jump(id:string){document.getElementById(id)?.scrollIntoView({behavior:'smooth',block:'start'});}
function items(){if(!props.shopIds.length)throw new Error('请选择目标店铺');if(new Set(store.shops.filter(s=>props.shopIds.includes(String(s.id))).map(s=>s.currency)).size>1)throw new Error('请选择结算币种一致的店铺');return buildManualItems(form,variants.value,attributes.value,definitions.value);}
async function uploadMedia(event:Event,v:Row,field:string){
 const input=event.target as HTMLInputElement,files=[...(input.files||[])];error.value='';busy.value=true;
 try{if(field==='images' && String(v.images||'').split(/\r?\n/).filter(Boolean).length+files.length>15)throw new Error('每个变体最多 15 张图片');
 for(const file of files){const video=field!=='images';if(file.size>(video?50:10)*1024*1024)throw new Error(video?'视频最多50MB':'图片最多10MB');const data=new FormData();data.append('file',file);const response=await fetch(video?'/api.upload/video':'/api.upload/user',{method:'POST',headers:{Authorization:'Bearer '+session()?.access_token,Client:'pc','X-Device-Id':device},body:data,signal:AbortSignal.timeout(60000)});const body=await response.json();if(!response.ok||body.code!==1)throw new Error(body.msg||'上传失败');const links=await api('/api.upload/listing_urls',{paths:[body.data.path]},'POST');const link=links[body.data.path];if(field==='images')v.images=[v.images,link].filter(Boolean).join('\n');else v[field]=link;}
 }catch(e:any){error.value=e.message;}finally{busy.value=false;input.value='';}
}
async function save(){saving.value=true;error.value='';try{let ready:Row[]=[];try{ready=items();}catch{}const result=await api('/api.product.listing/save_draft',{collect_id:collectID.value,shop_ids:props.shopIds,editor:{form,variants:variants.value,attributes:attributes.value},items:ready},'POST');collectID.value=String(result.collect_id);await router.replace({query:{...route.query,collect_id:collectID.value}});notice.value='草稿已保存，可从采集箱重新打开；未填完的信息也已保留。';}catch(e:any){error.value=e.message;}finally{saving.value=false;}}
async function submit(){saving.value=true;error.value='';try{if(onlineID.value){if(!onlineLoaded.value||!confirmed.value)throw Error('请读取原商品并核对修改');const all=items();if(all.length!==1||all[0]!.offer_id!==onlineOffer.value)throw Error('编辑现有商品须保留原货号和单个商品');const result=await api('/api.product.online/save_product',{id:onlineID.value,confirmed:true,item:{...onlineExtra.value,...all[0]},source_url:form.source_url,source_remark:form.source_note,source_price:variants.value[0]?.purchase_price||'0'},'POST');taskID.value=result.task_id;confirmed.value=false;notice.value='原商品修改任务已提交，请查看任务结果。';return;}if(!confirmed.value)throw new Error('请先核对并确认刊登');const result=await api('/api.product.ai/submit',{shop_ids:props.shopIds,items:items(),...(route.query.favorite_id?{favorite_id:route.query.favorite_id}:{})},'POST');if(!result.task_id)throw new Error('未返回任务，请在任务中心核对');taskID.value=result.task_id;notice.value='刊登任务已提交，请在任务明细中查看平台处理结果。';confirmed.value=false;}catch(e:any){error.value=e.message;}finally{saving.value=false;}}
function openAI(mode:ListingAIMode,def?:Row){
 if(aiPending.value){aiOpen.value=true;return;}
 error.value='';try{if(!canWrite.value)throw Error('当前账号无编辑权限');if((mode==='category'||mode==='tags')&&props.shopIds.length!==1)throw Error('请先选择一个目标店铺');
 aiSource.value=listingAISource(form,variants.value,attributes.value,collectedFacts.value);aiEditor.value=JSON.parse(JSON.stringify({form,variants:variants.value,attributes:attributes.value}));aiShop.value=props.shopIds[0]||'';aiMode.value=mode;aiDefinition.value=def?{...def}:undefined;aiStamp.value=listingAITarget(mode,form,variants.value,attributes.value,props.shopIds[0]||'',def);aiTool.value?.clear();aiSession.value=true;aiOpen.value=true;
 }catch(e:any){error.value=e.message;}
}
async function applyAI(result:{mode:ListingAIMode;output:Row;stamp:string;allVariants:boolean}){
 try{if(!canWrite.value)throw Error('当前账号无编辑权限');if(result.stamp!==listingAITarget(result.mode,form,variants.value,attributes.value,props.shopIds[0]||'',aiDefinition.value))throw Error('目标字段或店铺已被修改，请保留当前编辑并重新生成');
 const out=result.output;
 if(result.mode==='category'){if(!choices.value.length)await loadCatalog();if(result.stamp!==listingAITarget(result.mode,form,variants.value,attributes.value,props.shopIds[0]||'',aiDefinition.value))throw Error('目标字段或店铺已被修改，请重新生成');const value=String(out.category_id)+':'+String(out.type_id);if(!choices.value.some(c=>c.value===value))throw Error('AI匹配类目已不可用，请刷新平台类目后重新生成');category.value=value;await selectCategory(value);}
 else if(result.mode==='title'){if(!out.title)throw Error('AI未返回标题');form.name=out.title;if(result.allVariants)variants.value.forEach(v=>v.name=out.title);}
 else if(result.mode==='description'){if(!out.description)throw Error('AI未返回简介');form.description=out.description;}
 else {const def=definitions.value.find(d=>String(d.id)===String(aiDefinition.value?.id)&&String(d.complex_id||0)===String(aiDefinition.value?.complex_id||0));if(!def)throw Error('平台标签属性已变化，请重新生成');setAttr(def,listingAITagValue(def,out));}
 aiOpen.value=false;aiSession.value=false;aiTool.value?.clear();notice.value='AI结果已回填，请核对后保存草稿。';void store.initialize();
 }catch(e:any){error.value=e.message;aiTool.value?.setError(e.message);}
}
onMounted(async()=>{
 if(onlineID.value){busy.value=true;try{
 const data=await api('/api.product.online/editor',{id:onlineID.value});if(props.shopIds.length!==1||String(data.shop_id)!==props.shopIds[0])throw Error('目标店铺不匹配，请返回在线商品重新打开');
 const state=onlineEditorState(data.item,data.product);Object.assign(form,state.form);variants.value=state.variants;attributes.value=state.attributes;onlineOffer.value=String(data.item.offer_id);onlineExtra.value=state.extra;
 for(const attr of attributes.value)dictionary[attrKey(attr)]=(attr.values||[]).filter((v:Row)=>v.dictionary_value_id).map((v:Row)=>({id:v.dictionary_value_id,value:v.value}));
 await nextTick();await loadCatalog();await loadAttributes();onlineLoaded.value=true;
 notice.value='已读取Ozon原商品资料。保存修改将更新原货号，不新建商品；未修改的平台附加字段保留。';
 }catch(e:any){error.value=e.message;}finally{busy.value=false;}return;}
 if(!route.query.collect_id)return;
 busy.value=true;
 try{collectID.value=String(route.query.collect_id);const row=await api('/api.product.collect/detail',{id:collectID.value});collectedFacts.value={title:row.title,description:row.detail_json?.description,attributes:row.detail_json?.attributes||row.detail_json?.properties||{}};form.name=row.title||'';form.source_url=row.detail_json?.url||'';form.source_note=row.remark||'';const v=variants.value[0]!;v.offer_id=row.item_id?'OZ-'+row.item_id:'';v.images=(row.detail_json?.images||[row.cover_image]).filter(Boolean).join('\n');const metrics=row.detail_json?.metrics||{};for(const [field,metric]of [['weight','weight_g'],['depth','length_mm'],['width','width_mm'],['height','height_mm']])form[field!]=Number(metrics[metric!])||undefined;
 const draft=await api('/api.product.collect/draft',{collect_id:collectID.value});const p=draft?.payload_json;if(p?.editor){Object.assign(form,p.editor.form);variants.value=p.editor.variants?.length?p.editor.variants:[newVariant()];attributes.value=p.editor.attributes||[];refineReview.value=p.editor.refine_review;}else if(p){Object.assign(form,p,{category_id:String(p.description_category_id||''),type_id:String(p.type_id||''),description:p.attributes?.find((a:Row)=>String(a.id)==='4191')?.values?.[0]?.value||''});Object.assign(v,{name:p.name||'',offer_id:p.offer_id||'',price:p.price||'',old_price:p.old_price||'',barcode:p.barcode||'',images:(p.images||[]).join('\n')});attributes.value=[...(p.attributes||[]),...(p.complex_attributes||[]).flatMap((g:Row)=>g.attributes||[])];}else if(row.platform==='pdd'){form.description=collectedFacts.value.description||'';const imported=pddCollectionVariants(row);if(imported.length)variants.value=imported.map(s=>({...newVariant(),...s}));}
 for(const attr of [...attributes.value,...variants.value.flatMap(v=>v.attributes||[])])dictionary[attrKey(attr)]=(attr.values||[]).filter((v:Row)=>v.dictionary_value_id).map((v:Row)=>({id:v.dictionary_value_id,value:v.value}));
 await nextTick();if(props.shopIds.length){await loadCatalog();if(form.category_id&&form.type_id)await loadAttributes();}
 }catch(e:any){error.value=e.message;}finally{busy.value=false;}
});
</script>
<template>
 <a-alert v-if="refineReview" type="info" show-icon class="editor-message" message="AI 精铺资料已补全，请核对后上架" :description="'匹配类目：'+(refineReview.category||'待确认')+'。生成时待确认：'+[...(refineReview.missing||[]),...(refineReview.warnings||[])].join('；')"/>
 <a-alert v-if="error" :message="error" type="error" show-icon class="editor-message"/><a-alert v-if="notice" :message="notice" type="success" show-icon class="editor-message"/>
 <a-alert v-if="aiSession" type="info" class="editor-message"><template #message>{{aiPending?'AI 正在生成':'AI 生成窗口已保留'}} <a-button type="link" size="small" @click="aiOpen=true">查看 AI 进度 / 结果</a-button></template></a-alert>
 <nav class="editor-nav"><a-button v-for="[id,label] in [['manual-main','主要信息'],['manual-attrs','产品属性'],['manual-variants','变体设置'],['manual-source','其它']]" :key="id" type="link" @click="jump(id!)">{{label}}</a-button></nav>
 <a-form layout="vertical" class="manual-editor">
 <section id="manual-main" class="editor-section"><h2>主要信息</h2>
 <details v-if="collectedFacts.title" class="collected-source"><summary>查看已采集的商品资料 · {{Object.keys(collectedFacts.attributes||{}).length}} 项来源属性</summary><p>{{collectedFacts.title}}</p><p v-if="collectedFacts.description">{{collectedFacts.description}}</p><dl v-if="Object.keys(collectedFacts.attributes||{}).length"><template v-for="(value,key) in collectedFacts.attributes" :key="key"><dt>{{key}}</dt><dd>{{value}}</dd></template></dl><p class="editor-hint">来源属性用于核对及 AI 匹配。Ozon 类目、平台属性、俄语文案和包装参数请核对后填写。</p></details>
 <a-form-item label="产品类目 / 商品类型" required><a-space class="category-picker"><a-select v-model:value="category" show-search option-filter-prop="label" :options="choices" :loading="busy" placeholder="按类目或商品类型名称搜索" aria-label="产品类目" @change="selectCategory" @dropdown-visible-change="(open:boolean)=>{if(open&&!choices.length)loadCatalog()}"/><a-button :loading="busy" @click="loadCatalog">刷新平台类目</a-button><a-button class="listing-ai-action" :disabled="busy||saving||aiPending||!canWrite" @click="openAI('category')">AI 匹配类目</a-button></a-space><div v-if="form.category_id" class="editor-hint">平台类目 {{form.category_id}} · 商品类型 {{form.type_id}}（选择后自动填写） <a-button type="link" size="small" @click="loadAttributes">重新读取属性</a-button></div></a-form-item>
 <a-form-item label="商品标题（俄文；变体留空时使用此标题）" required><div class="listing-ai-field"><a-input v-model:value="form.name" :maxlength="500" aria-label="商品标题"/><a-button class="listing-ai-action" :disabled="busy||saving||aiPending||!canWrite||!form.name" @click="openAI('title')">AI 生成俄语标题</a-button></div></a-form-item>
 <div class="form-grid"><a-form-item v-for="[key,label] in [['weight','包装重量（g）'],['depth','包装长（mm）'],['width','包装宽（mm）'],['height','包装高（mm）']]" :key="key" :label="label" required><a-input-number v-model:value="form[key!]" :min="1" :precision="0" style="width:100%"/></a-form-item></div>
 </section>
 <section id="manual-attrs" class="editor-section"><div class="editor-section-heading"><h2>产品属性</h2><a-space><a-input v-model:value="attrSearch" placeholder="搜索属性名称" allow-clear/><a-checkbox v-model:checked="requiredOnly">仅显示必填</a-checkbox></a-space></div>
 <a-alert v-if="!definitions.length" message="选择产品类目后，自动读取品牌、型号、颜色、材质等该类目的全部平台属性。" type="info"/>
 <p v-else class="editor-hint">共 {{definitions.length}} 项属性，其中 {{definitions.filter(d=>d.is_required).length}} 项必填。公共属性应用到全部变体，变体属性可单独覆盖。字典属性请搜索并选择平台提供的值。</p>
 <div class="form-grid"><a-form-item v-for="d in visibleDefs" :key="attrKey(d)" :label="d.name" :required="d.is_required" :extra="d.description||undefined"><RichContentField v-if="String(d.id)==='11254'" :value="attrValue(d)" @update:value="(value:string)=>setAttr(d,value)"/><a-select v-else-if="d.dictionary_id" :value="attrValue(d)" :mode="d.is_collection?'multiple':undefined" show-search allow-clear :filter-option="false" :options="dictionaryOptions(d).map((o:Row)=>({value:o.id,label:o.value}))" :placeholder="isBrandDictionaryAttribute(d)?'搜索品牌；无品牌列在首位':'输入后优先显示精确匹配'" @dropdown-visible-change="(open:boolean)=>{if(open)searchValues(d)}" @search="(word:string)=>searchValues(d,word)" @change="(value:any)=>setAttr(d,value)"/><a-select v-else-if="d.is_collection" mode="tags" :value="attrValue(d)" placeholder="输入后按回车，可填写多个值" @change="(value:any)=>setAttr(d,value)"/><a-input v-else :value="attrValue(d)" @update:value="(value:string)=>setAttr(d,value)"/><a-button v-if="isHashtagAttribute(d)" class="listing-ai-action listing-ai-below" :disabled="busy||saving||aiPending||!canWrite||!form.name" @click="openAI('tags',d)">AI 生成俄语标签</a-button></a-form-item></div>
 <a-form-item label="商品描述"><a-textarea v-model:value="form.description" :rows="5" aria-label="商品描述"/><a-button class="listing-ai-action listing-ai-below" :disabled="busy||saving||aiPending||!canWrite||!form.name" @click="openAI('description')">AI 生成俄语简介</a-button></a-form-item>
 </section>
 <section id="manual-variants" class="editor-section"><div class="editor-section-heading"><h2>变体设置（{{variants.length}}）</h2><a-space wrap><a-button v-if="!onlineID" @click="generateOffers">一键生成货号</a-button><a-button v-if="!onlineID" type="primary" @click="addVariant()">添加变体</a-button></a-space></div>
 <p class="editor-hint">售价 / 划线价使用目标店铺币种 {{selectedCurrency||'（请先选择店铺）'}}。图片第一张为主图，每行一个公开链接，最多 15 张；视频及封面填写公开视频链接。同款变体请在平台“型号名称”等合并属性中使用相同值。</p>
 <div class="variant-scroll"><table class="variant-table"><thead><tr><th>序号 / 变体标题</th><th>图片 <a-button type="link" size="small" @click="copyFirst('images')">同首行</a-button></th><th>视频 / 视频封面</th><th>货号 / 条形码</th><th>采购价（CNY）</th><th>售价 <a-button type="link" size="small" @click="copyFirst('price')">同首行</a-button></th><th>划线价 <a-button type="link" size="small" @click="copyFirst('old_price')">同首行</a-button></th><th>SKU 包装参数（留空继承公共值）</th><th>操作</th></tr></thead>
 <tbody><tr v-for="(v,index) in variants" :key="v.key"><td><div class="editor-hint">变体 {{index+1}}</div><a-input v-model:value="v.name" placeholder="留空使用公共标题" :maxlength="500"/></td><td><ProductImages v-model:value="v.images"/></td><td><a-input v-model:value="v.video" placeholder="视频链接"/><label class="media-upload">上传视频<input type="file" accept="video/mp4" :disabled="busy" @change="(e:Event)=>uploadMedia(e,v,'video')"/></label><a-input v-model:value="v.video_name" placeholder="视频名称（选填）"/><a-input v-model:value="v.video_cover" placeholder="视频封面链接"/><label class="media-upload">上传视频封面<input type="file" accept="video/mp4" :disabled="busy" @change="(e:Event)=>uploadMedia(e,v,'video_cover')"/></label></td><td><a-input v-model:value="v.offer_id" :disabled="!!onlineID" placeholder="唯一货号，最多50字节"/><a-input v-model:value="v.barcode" placeholder="条形码（选填）"/></td><td><a-input v-model:value="v.purchase_price" inputmode="decimal" placeholder="仅保存在草稿"/></td><td><a-input v-model:value="v.price" inputmode="decimal" :suffix="selectedCurrency" :aria-label="`变体${index+1}售价`"/></td><td><a-input v-model:value="v.old_price" inputmode="decimal" placeholder="须高于售价"/></td><td><a-input-number v-for="[key,label] in [['weight','重量 g'],['depth','长 mm'],['width','宽 mm'],['height','高 mm']]" :key="key" v-model:value="v[key!]" :min="1" :precision="0" :placeholder="label" style="width:100%;margin-bottom:6px"/></td><td><a-button type="link" @click="editVariant(v)">单独属性</a-button><a-button v-if="!onlineID" type="link" @click="addVariant(v)">复制</a-button><a-button type="link" danger :disabled="variants.length===1" @click="variants.splice(index,1)">删除</a-button></td></tr></tbody></table></div>
 </section>
 <section id="manual-source" class="editor-section"><h2>其它</h2><a-form-item label="货源地址"><a-input v-model:value="form.source_url" placeholder="供应商商品链接"/></a-form-item><a-form-item label="货源备注"><a-textarea v-model:value="form.source_note" :rows="3"/></a-form-item><p class="editor-hint">货源地址、采购价和备注保存在本系统草稿中，不发送到 Ozon 商品页面。</p></section>
 <div class="editor-footer"><a-checkbox v-model:checked="confirmed">{{onlineID?'已核对原商品、全部属性及价格，确认更新至Ozon':'已核对店铺、类目、全部变体及售价，确认刊登（需有效会员并占用每日配额）'}}</a-checkbox><a-space><a-button v-if="!onlineID" :loading="saving" :disabled="!canWrite||!props.shopIds.length" @click="save">保存草稿</a-button><a-button type="primary" :loading="saving" :disabled="!canWrite||!confirmed||busy||!props.shopIds.length" @click="submit">{{onlineID?'保存商品修改':'上架至 OZON'}}</a-button></a-space></div>
 </a-form>
 <a-modal v-model:open="attrModal" title="单独设置变体属性" width="760px" :footer="null" @after-close="activeVariant=undefined"><p>此处填写的属性覆盖同名公共属性；清空后继承公共属性。</p><a-form layout="vertical"><a-form-item v-for="d in definitions.filter(d=>String(d.id)!=='4191')" :key="attrKey(d)" :label="d.name"><RichContentField v-if="String(d.id)==='11254'" :value="attrValue(d)" @update:value="(value:string)=>setAttr(d,value)"/><a-select v-else-if="d.dictionary_id" :value="attrValue(d)" :mode="d.is_collection?'multiple':undefined" show-search allow-clear :filter-option="false" :options="dictionaryOptions(d).map((o:Row)=>({value:o.id,label:o.value}))" :placeholder="isBrandDictionaryAttribute(d)?'搜索品牌；无品牌列在首位':'输入后优先显示精确匹配'" @dropdown-visible-change="(open:boolean)=>{if(open)searchValues(d)}" @search="(word:string)=>searchValues(d,word)" @change="(value:any)=>setAttr(d,value)"/><a-select v-else-if="d.is_collection" mode="tags" :value="attrValue(d)" @change="(value:any)=>setAttr(d,value)"/><a-input v-else :value="attrValue(d)" @update:value="(value:string)=>setAttr(d,value)"/></a-form-item></a-form><a-button type="primary" block @click="attrModal=false">完成</a-button></a-modal>
 <ListingAIField ref="aiTool" v-model:open="aiOpen" :mode="aiMode" :source="aiSource" :editor="aiEditor" :shop-id="aiShop" :collect-id="collectID" :stamp="aiStamp" @apply="applyAI" @pending="aiPending=$event"/>
 <TaskResult :task-id="taskID" @close="taskID=undefined"/>
</template>
<style scoped>
.collected-source{margin-bottom:20px;border:1px solid var(--ui-border);border-radius:8px;padding:12px 16px;font-size:13px;overflow-wrap:anywhere}.collected-source summary{cursor:pointer;color:var(--ui-primary)}.collected-source p{white-space:pre-wrap}.collected-source dl{display:grid;grid-template-columns:minmax(80px,150px) 1fr;gap:6px 12px}.collected-source dt{color:var(--ui-secondary)}.collected-source dd{margin:0}
.listing-ai-field{display:flex;gap:8px;align-items:flex-start}.listing-ai-field>.ant-input{flex:1;min-width:0}.listing-ai-action{color:var(--ui-primary);border-color:var(--ui-border);font-size:12px;white-space:nowrap}.listing-ai-below{margin-top:8px}.category-picker{flex-wrap:wrap}.category-picker :deep(.ant-space-item:first-child){min-width:220px}@media(max-width:650px){.listing-ai-field{flex-wrap:wrap}.listing-ai-field>.ant-input{flex-basis:100%}}
.media-upload{display:block;color:var(--ui-primary);font-size:12px;cursor:pointer;margin:6px 0}.media-upload input{max-width:185px;font-size:11px;display:block}.editor-message{margin-bottom:16px}.editor-nav{display:flex;justify-content:flex-end;border-bottom:1px solid var(--ui-border);margin-bottom:24px;position:sticky;top:48px;background:var(--ui-surface);z-index:5}.editor-section{scroll-margin-top:110px;margin:0 auto 36px;max-width:1000px;min-width:0}.editor-section h2{font-size:18px;margin:0 0 20px}.editor-section-heading{display:flex;align-items:center;justify-content:space-between;gap:16px;margin-bottom:16px}.editor-section-heading h2{margin:0}.editor-hint{color:var(--ui-secondary);font-size:12px;margin:8px 0 16px;line-height:1.7}.category-picker{display:flex}.category-picker :deep(.ant-space-item:first-child){flex:1;min-width:0}.category-picker :deep(.ant-select){width:100%}#manual-variants{max-width:none}.variant-scroll{overflow:auto}.variant-table{width:100%;min-width:1450px;border-collapse:collapse}.variant-table th{background:var(--ui-subtle);font-size:13px;white-space:nowrap;text-align:left;padding:12px}.variant-table td{vertical-align:top;padding:12px 8px;border-bottom:1px solid var(--ui-border);min-width:150px}.variant-table td:first-child{min-width:200px}.variant-table td:nth-child(2){min-width:240px}.variant-table td:last-child{min-width:85px}.variant-table td :deep(.ant-input-affix-wrapper),.variant-table td :deep(.ant-input){margin-bottom:8px}.variant-image{width:52px;height:52px;object-fit:contain;margin-bottom:8px;border:1px solid var(--ui-border)}.editor-footer{position:sticky;bottom:0;padding:16px 0;background:var(--ui-surface);border-top:1px solid var(--ui-border);display:flex;align-items:center;justify-content:space-between;gap:20px;z-index:4}@media(max-width:800px){.editor-footer,.editor-section-heading{flex-wrap:wrap}.editor-nav{justify-content:flex-start;top:0}}
.manual-editor{min-width:0}.manual-editor .form-grid{grid-template-columns:repeat(auto-fit,minmax(min(100%,360px),1fr))}.manual-editor .form-grid>*{min-width:0}.manual-editor :deep(.ant-form-item-control),.manual-editor :deep(.ant-select),.manual-editor :deep(.ant-select-selector){min-width:0;max-width:100%}.manual-editor :deep(.ant-select-selection-item){max-width:100%;overflow:hidden;text-overflow:ellipsis}
</style>
