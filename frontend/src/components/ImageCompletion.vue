<script setup lang="ts">
import {computed,onBeforeUnmount,ref} from 'vue';
import {api,type RecordData as Row} from '../api';
import {appendImageCompletion,imageCompletionPlan,imageCompletionRetryPlan,imageCompletionTarget,imageCompletionThemes,validImageURL,type ProductImage,type ImageCompletionResult} from '../product-images';
const props=defineProps<{images:ProductImage[];disabled:boolean}>();
const emit=defineEmits<{active:[boolean];append:[ProductImage[]]}>();
const open=ref(false),loading=ref(false),submitting=ref(false),confirmed=ref(false),uncertain=ref(false),finished=ref(false);
const cap=ref<Row>({}),references=ref<ProductImage[]>([]),task=ref(''),lastTask=ref(''),error=ref(''),results=ref<ImageCompletionResult[]>([]),chosen=ref<string[]>([]),applied=ref<string[]>([]),preview=ref('');
let pollTimer:ReturnType<typeof setTimeout>|undefined,disposed=false;
const count=computed(()=>imageCompletionTarget-references.value.length);
const themes=computed(()=>imageCompletionThemes.slice(0,count.value));
const plan=computed(()=>{try{return imageCompletionPlan(references.value,cap.value);}catch{return null;}});
const available=computed(()=>results.value.filter(r=>r.status==='success'&&validImageURL(r.url)&&!applied.value.includes(r.key)));
const done=computed(()=>results.value.filter(r=>['success','failed','canceled'].includes(r.status)).length);
const hasWork=computed(()=>!!task.value||finished.value||uncertain.value);
const retryState=computed(()=>{try{return{plan:imageCompletionRetryPlan(props.images,references.value,results.value,applied.value),error:''};}catch(e:any){return{plan:null,error:e.message};}});
const failedCount=computed(()=>results.value.filter(r=>r.status==='failed').length);
function show(value:boolean){open.value=value;emit('active',value);}
async function start(){
 show(true);if(hasWork.value)return;
 references.value=props.images.map(i=>({...i}));error.value='';cap.value={};confirmed.value=false;loading.value=true;
 try{cap.value=await api('/api.ai/image_capabilities');imageCompletionPlan(references.value,cap.value);}catch(e:any){error.value=e.message;}finally{loading.value=false;}
}
async function submit(){
 if(submitting.value||hasWork.value)return;error.value='';
 try{
  const next=imageCompletionPlan(references.value,cap.value);
  if(!confirmed.value)throw Error('请先确认补图数量和费用');
  if(props.images.length!==references.value.length||references.value.some((r,i)=>r.id!==props.images[i]?.id||r.url!==props.images[i]?.url))throw Error('当前图片已变化，请关闭后重新打开补图');
  submitting.value=true;
  let data;try{data=await api('/api.ai/image_complete',{images:references.value.map(i=>i.url),expected_fee:String(next.total),confirmed:true},'POST');}
  catch(e:any){if(/timeout|超时|network|fetch|JSON/i.test(e.message)){uncertain.value=true;throw Error('提交结果尚未确认，请先到任务中心核对，避免重复扣费');}throw e;}
  if(!data.task_id){uncertain.value=true;throw Error('未返回任务编号，请先到任务中心核对，避免重复扣费');}
  task.value=data.task_id;lastTask.value=data.task_id;confirmed.value=false;results.value=[];applied.value=[];void poll();
 }catch(e:any){error.value=e.message;}finally{submitting.value=false;}
}
async function poll(){
 if(disposed||!task.value)return;
 try{
  const data=await api('/api.ai/image_results',{task_id:task.value});if(disposed)return;
  results.value=(data.results||[]).map((r:Row)=>({id:String(r.id),key:String(r.key),url:r.output?.url||'',status:r.status,error:r.error||'',fee:r.fee}));
  error.value='';
  const terminal=['success','failed','canceled','partial'].includes(data.task?.status);
  if((results.value.length===count.value&&done.value===count.value)||terminal){
   task.value='';finished.value=true;chosen.value=available.value.map(r=>r.key);
   if(done.value<count.value)error.value='任务已结束，部分图片未返回结果，请到任务中心核对结算。';
   return;
  }
 }catch(e:any){error.value='读取进度失败：'+e.message+'，将自动重试；也可到任务中心查看。';}
 pollTimer=setTimeout(poll,3000);
}
async function retryFailed(){
 if(submitting.value||task.value||uncertain.value||!finished.value||!lastTask.value)return;
 error.value='';
 try{
  const next=imageCompletionRetryPlan(props.images,references.value,results.value,applied.value);
  submitting.value=true;
  try{await api('/api.async_task/retry',{task_id:lastTask.value,ids:next.ids},'POST');}
  catch(e:any){if(/timeout|超时|network|fetch|JSON/i.test(e.message)){uncertain.value=true;throw Error('重试提交结果尚未确认，请先到任务中心核对，避免重复扣费');}throw e;}
  results.value=results.value.map(r=>next.ids.includes(r.id)?{...r,status:'pending',error:'',url:''}:r);
  task.value=lastTask.value;chosen.value=[];void poll();
 }catch(e:any){error.value=e.message;}finally{submitting.value=false;}
}
function toggle(key:string,checked:boolean){chosen.value=checked?[...new Set([...chosen.value,key])]:chosen.value.filter(k=>k!==key);}
function apply(){
 try{
  const selected=available.value.filter(r=>chosen.value.includes(r.key));
  const next=appendImageCompletion(props.images,references.value,selected.map(r=>({id:crypto.randomUUID(),url:r.url})));
  emit('append',next);applied.value.push(...selected.map(r=>r.key));chosen.value=[];error.value='';show(false);
 }catch(e:any){error.value=e.message;}
}
function dismissResults(){if(task.value||submitting.value)return;finished.value=false;uncertain.value=false;lastTask.value='';results.value=[];chosen.value=[];applied.value=[];show(false);}
function close(){if(!submitting.value)show(false);}
onBeforeUnmount(()=>{disposed=true;clearTimeout(pollTimer);emit('active',false);});
</script>
<template>
 <a-tooltip :title="hasWork?'查看生成进度与补图结果':!images.length?'先添加商品参考图':images.length>=8?'已有8张或更多图片，无需补图':'以当前全部图片为参考，仅生成缺少的图片'">
  <a-button :disabled="disabled||(!hasWork&&(!images.length||images.length>=8))" @click="start">{{hasWork?'查看 AI 补图':'AI 补齐至 8 张'}}</a-button>
 </a-tooltip>
 <a-modal :open="open" title="AI 补齐 3:4 营销图至 8 张" width="min(1020px,96vw)" :style="{top:'36px'}" :body-style="{maxHeight:'72vh',overflow:'auto'}" :mask-closable="false" :closable="!submitting" :keyboard="!submitting" @cancel="close">
  <a-alert v-if="error" type="error" :message="error" show-icon class="completion-alert"/>
  <div class="completion-intro"><div><h3>生成带俄语文案、场景与真实卖点的 3:4 营销图</h3><p>以第一张主图确定商品款式，结合全部参考图生成。每张分配不同主题：卖点主视觉、使用场景、细节展示等，避免只换背景。输出 900 × 1200，预览后添加，可在图片管理中设为主图。</p><p>只使用参考图能证实的信息，不编造参数、功效或配件，不添加价格、折扣及购买号召。原图及排序保持不变。</p></div><strong>{{references.length}} <span>→</span> 8 <small>补 {{count}} 张</small></strong></div>
  <div class="completion-themes"><b>本次主题</b><a-tag v-for="(theme,i) in themes" :key="theme">{{i+1}} · {{theme}}</a-tag></div>
  <div class="completion-reference-heading"><b>当前参考图 · {{references.length}} 张</b><span>第一张为主图参考</span></div>
  <div class="completion-references"><figure v-for="(image,i) in references" :key="image.id"><button class="completion-preview" @click="preview=image.url"><img :src="image.url" :alt="'参考图'+(i+1)"/></button><figcaption>{{i===0?'主图参考':'参考图 '+(i+1)}}</figcaption></figure></div>
  <template v-if="!hasWork">
   <a-spin :spinning="loading"><div class="completion-fee"><div>重绘模型<b>{{cap.models?.image_redraw||'后台尚未配置'}}</b></div><div>本次生成<b>{{count}} 张 × {{plan?.unit??'—'}} 毛豆</b></div><div>预计费用<b>{{plan?.total??'—'}} 毛豆</b><small>余额 {{cap.balance??'—'}} 毛豆</small></div></div></a-spin>
   <a-checkbox v-model:checked="confirmed" :disabled="loading||submitting||!plan">已核对参考图与费用，确认生成 {{count}} 张俄语 3:4 营销图</a-checkbox>
  </template>
  <template v-else-if="task">
   <a-alert type="info" message="正在后台生成补图" description="可以收起窗口继续编辑，稍后点击「查看 AI 补图」。离开刊登页后，可在任务中心查看生成记录。" show-icon class="completion-alert"/>
   <a-progress :percent="Math.round(done/Math.max(1,count)*100)"/><p class="completion-hint">已完成 {{done}} / {{count}} 张</p>
  </template>
  <template v-else-if="finished">
   <a-alert :type="failedCount?'warning':'success'" :message="'生成成功 '+results.filter(r=>r.status==='success').length+' / '+count+' 张，已添加 '+applied.length+' 张'" description="勾选需要的新图片，添加到原图末尾。失败项按现有任务规则退费；可确认费用后仅重试失败项，已成功和已添加的图片会保留。" show-icon class="completion-alert"/>
   <p v-if="failedCount&&!retryState.plan" class="completion-failure">{{retryState.error}}</p>
   <div class="completion-results"><article v-for="(result,i) in results" :key="result.key"><div class="completion-result-heading"><a-checkbox :checked="chosen.includes(result.key)" :disabled="!available.some(r=>r.key===result.key)" @change="(e:any)=>toggle(result.key,e.target.checked)">补图 {{i+1}}</a-checkbox><a-tag :color="applied.includes(result.key)?'blue':result.status==='success'?'green':'red'">{{applied.includes(result.key)?'已添加':result.status==='success'?'生成成功':'生成失败'}}</a-tag></div><button v-if="validImageURL(result.url)" class="completion-preview" @click="preview=result.url"><img :src="result.url" :alt="'AI补图'+(i+1)"/></button><p v-else class="completion-failure">{{result.error||'未返回有效图片，请到任务中心查看'}}</p><p class="completion-result-theme">{{themes[i]}}</p></article></div>
  </template>
  <p class="completion-hint">请逐张核对俄语文案、卖点、商品款式与场景，并确认适合商品类目后使用。比例不符则失败退费。新增图片仍需「确认图片」并保存商品草稿。<a href="/tasks" target="_blank" rel="noopener">打开任务中心</a></p>
  <template #footer><div class="completion-footer"><span>{{finished?'已选 '+chosen.length+' 张 · 仅添加新图':'仅对新生成的 '+count+' 张按重绘费率计费，失败项退费'}}</span><a-space wrap><a-button :disabled="submitting" @click="close">{{task?'收起，后台继续':'关闭'}}</a-button><a-button v-if="(finished&&!task)||uncertain" :disabled="submitting" @click="dismissResults">{{uncertain?'已核对任务，重置窗口':'结束本次补图'}}</a-button><a-popconfirm v-if="finished&&!task&&failedCount" :title="'仅重试失败的 '+failedCount+' 张，需 '+(retryState.plan?.total??'—')+' 毛豆，是否确认？'" description="失败项原费用已退回；本次按原任务单价重新计费，再次失败仍退费。" ok-text="确认费用并重试" cancel-text="取消" :disabled="submitting||uncertain||!retryState.plan" @confirm="retryFailed"><a-button :loading="submitting" :disabled="submitting||uncertain||!retryState.plan">重试失败 {{failedCount}} 张</a-button></a-popconfirm><a-button v-if="!hasWork" type="primary" :loading="submitting" :disabled="loading||!plan||!confirmed" @click="submit">确认费用并生成 {{count}} 张</a-button><a-button v-else-if="finished&&!task" type="primary" :disabled="submitting||!chosen.length" @click="apply">添加所选 {{chosen.length}} 张</a-button></a-space></div></template>
 </a-modal>
 <a-modal :open="!!preview" title="图片预览" :footer="null" width="min(900px,95vw)" @cancel="preview=''"><img :src="preview" alt="商品图片大图" style="max-width:100%;max-height:75vh;display:block;margin:auto"/></a-modal>
</template>
<style scoped>
.completion-themes{display:flex;align-items:center;gap:6px;flex-wrap:wrap;margin:-6px 0 18px;font-size:12px}.completion-themes b{margin-right:4px}.completion-themes :deep(.ant-tag){margin:0}.completion-result-theme{margin:8px 0 0;text-align:center;color:var(--ui-secondary);font-size:12px}.completion-results .completion-preview img{height:auto;aspect-ratio:3/4}
.completion-alert{margin:12px 0}.completion-intro{display:flex;align-items:center;justify-content:space-between;gap:24px;padding:22px;background:#f5f8ff;border:1px solid #dfe9ff;border-radius:10px;margin-bottom:20px}.completion-intro h3{font-size:19px;margin:0 0 8px}.completion-intro p,.completion-hint{font-size:12px;line-height:1.8;color:var(--ui-secondary);margin:0}.completion-intro strong{color:var(--ui-primary);font-size:32px;white-space:nowrap}.completion-intro strong span{font-size:22px}.completion-intro strong small{display:block;font-size:12px;text-align:right;font-weight:400}.completion-reference-heading{display:flex;justify-content:space-between;gap:16px;font-size:13px;margin-bottom:10px}.completion-reference-heading span{color:var(--ui-secondary);font-size:12px}.completion-references{display:grid;grid-template-columns:repeat(7,minmax(0,1fr));gap:10px;margin-bottom:20px}.completion-references figure{margin:0;min-width:0}.completion-preview{padding:0;width:100%;border:1px solid var(--ui-border);border-radius:7px;background:var(--ui-subtle);cursor:zoom-in;overflow:hidden}.completion-preview img{width:100%;height:110px;object-fit:contain;display:block}.completion-references figcaption{text-align:center;font-size:11px;color:var(--ui-secondary);margin-top:5px}.completion-fee{display:grid;grid-template-columns:2fr 1fr 1fr;gap:16px;padding:16px;background:var(--ui-subtle);border-radius:8px;margin-bottom:16px;font-size:12px;color:var(--ui-secondary)}.completion-fee b{display:block;margin-top:6px;font-size:15px;color:var(--ui-text);overflow-wrap:anywhere}.completion-fee>div:last-child b{color:var(--ui-primary)}.completion-fee small{display:block;margin-top:4px}.completion-hint{margin-top:16px}.completion-hint a{margin-left:8px}.completion-results{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:14px}.completion-results article{border:1px solid var(--ui-border);border-radius:8px;padding:10px;min-width:0}.completion-result-heading{display:flex;align-items:center;justify-content:space-between;margin-bottom:10px;gap:8px}.completion-results img{height:220px}.completion-failure{color:#b74e37;min-height:160px;overflow-wrap:anywhere;font-size:12px}.completion-footer{display:flex;align-items:center;justify-content:space-between;gap:14px;flex-wrap:wrap}.completion-footer>span{font-size:12px;color:var(--ui-secondary)}@media(max-width:720px){.completion-intro{padding:16px}.completion-intro h3{font-size:16px}.completion-references{grid-template-columns:repeat(4,minmax(0,1fr))}.completion-fee{grid-template-columns:1fr 1fr}.completion-fee>div:first-child{grid-column:1/-1}.completion-results{grid-template-columns:repeat(2,minmax(0,1fr))}.completion-results img{height:160px}}
</style>
