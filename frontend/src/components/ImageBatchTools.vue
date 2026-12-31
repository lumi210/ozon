<script setup lang="ts">
import {computed,onBeforeUnmount,reactive,ref,watch} from 'vue';
import {api,type RecordData as Row} from '../api';
import {imageBatchPlan,imageTaskItem,validImageURL,type ProductImage,type ImageReplacement} from '../product-images';
const props=defineProps<{images:ProductImage[];selected:string[];disabled:boolean}>();
const emit=defineEmits<{active:[boolean];apply:[ImageReplacement[]]}>();
const mode=ref(''),aiType=ref('image_translate'),language=ref('ru'),snapshot=ref<ProductImage[]>([]),cap=ref<Row>({}),loading=ref(false),running=ref(false),error=ref(''),status=ref(''),confirmed=ref(false),prompt=ref(''),task=ref(''),uncertain=ref(false);
type Result={id:string;source:string;url:string;error?:string;status:string};
const results=ref<Result[]>([]),chosen=ref<string[]>([]),taskRows=ref<ProductImage[]>([]),done=ref(0);
const portrait=ref(false);
let pollTimer:ReturnType<typeof setTimeout>|undefined,disposed=false;
const edit=reactive({ratio:'original',fit:'contain',background:'#ffffff',rotate:0,flip:false,brightness:0,contrast:0,saturation:0,cropEnabled:false,x:0,y:0,width:100,height:100});
const editIndex=ref(0),previewURL=ref(''),previewBusy=ref(false);
watch(edit,()=>{previewURL.value='';});
const active=computed(()=>!!mode.value);
const title=computed(()=>mode.value==='edit'?'批量手动修图':mode.value==='review'?'图片处理结果':portrait.value?'俄语 3:4 AI 主图重绘':aiType.value==='image_redraw'?'批量重绘俄语主图':'批量图片翻译');
const plan=computed(()=>{try{return imageBatchPlan(snapshot.value,snapshot.value.map(i=>i.id),aiType.value,cap.value);}catch{return null;}});
const actionable=computed(()=>results.value.filter(r=>r.status==='success'&&validImageURL(r.url)));
const editSource=computed(()=>snapshot.value[editIndex.value]);
function show(value:string){mode.value=value;emit('active',!!value);}
function reset(){snapshot.value=props.images.filter(i=>props.selected.includes(i.id)).map(i=>({...i}));error.value='';status.value='';confirmed.value=false;prompt.value='';uncertain.value=false;results.value=[];chosen.value=[];previewURL.value='';editIndex.value=0;done.value=0;}
async function openAI(type:string,threeByFour=false){reset();portrait.value=threeByFour;cap.value={};aiType.value=type;language.value='ru';show('ai');loading.value=true;try{cap.value=await api('/api.ai/image_capabilities');imageBatchPlan(snapshot.value,snapshot.value.map(i=>i.id),type,cap.value);}catch(e:any){error.value=e.message;}finally{loading.value=false;}}
function openEdit(){reset();portrait.value=false;Object.assign(edit,{ratio:'original',fit:'contain',background:'#ffffff',rotate:0,flip:false,brightness:0,contrast:0,saturation:0,cropEnabled:false,x:0,y:0,width:100,height:100});show('edit');}
function options(){
 const preserveFullImage=edit.ratio==='3:4';
 const crop=!preserveFullImage&&edit.cropEnabled?{x:edit.x,y:edit.y,width:edit.width,height:edit.height}:undefined;
 if(crop&&(!Object.values(crop).every(Number.isFinite)||crop.x<0||crop.y<0||crop.width<=0||crop.height<=0||crop.x+crop.width>100||crop.y+crop.height>100))throw Error('裁剪区域须在图片范围内，各项使用0至100的百分比');
 return{ratio:edit.ratio,fit:preserveFullImage?'contain':edit.fit,background:edit.background,rotate:edit.rotate,flip:edit.flip,brightness:edit.brightness,contrast:edit.contrast,saturation:edit.saturation,crop};
}
async function previewEdit(){if(!editSource.value)return;previewBusy.value=true;error.value='';try{const data=await api('/api.product.listing/edit_images',{images:[editSource.value.url],edit:options()},'POST');previewURL.value=data.images[0];}catch(e:any){error.value=e.message;}finally{previewBusy.value=false;}}
async function runEdit(){
 if(running.value||!snapshot.value.length)return;error.value='';let settings;try{settings=options();}catch(e:any){error.value=e.message;return;}
 running.value=true;results.value=[];chosen.value=[];done.value=0;
 try{for(const image of snapshot.value){
  if(disposed)break;status.value='正在处理 '+(done.value+1)+' / '+snapshot.value.length+' 张';
  try{const data=await api('/api.product.listing/edit_images',{images:[image.url],edit:settings},'POST');if(!validImageURL(data.images?.[0]))throw Error('未返回有效图片');results.value.push({id:image.id,source:image.url,url:data.images[0],status:'success'});}
  catch(e:any){results.value.push({id:image.id,source:image.url,url:'',status:'failed',error:e.message});}done.value++;
 }
 if(!disposed){chosen.value=actionable.value.map(r=>r.id);status.value='处理完成，成功 '+actionable.value.length+' 张，失败 '+(results.value.length-actionable.value.length)+' 张。预览后选择应用。';show('review');}
 }finally{running.value=false;}
}
async function startAI(){
 if(running.value||task.value||uncertain.value)return;error.value='';
 try{const next=imageBatchPlan(snapshot.value,snapshot.value.map(i=>i.id),aiType.value,cap.value);if(!confirmed.value)throw Error('请先核对图片数量和费用并勾选确认');
  running.value=true;taskRows.value=next.rows.map(i=>({...i}));
  let data;try{data=await api('/api.ai/image_batch',{type:aiType.value,items:taskRows.value.map(i=>imageTaskItem(i,aiType.value as 'image_translate'|'image_redraw',language.value as 'ru'|'en',prompt.value,portrait.value)),confirmed:true,expected_fee:String(next.total)},'POST');}
  catch(e:any){if(/timeout|超时|network|fetch/i.test(e.message)){uncertain.value=true;throw Error('提交结果尚未确认，请先到任务中心核对，避免重复扣费');}throw e;}
  if(!data.task_id){uncertain.value=true;throw Error('未返回任务编号，请先到任务中心核对');}
  task.value=data.task_id;results.value=[];done.value=0;confirmed.value=false;status.value='任务已提交，图片正在后台处理。';void poll();
 }catch(e:any){error.value=e.message;}finally{running.value=false;}
}
async function poll(){
 if(disposed||!task.value)return;
 try{const data=await api('/api.ai/image_results',{task_id:task.value});if(disposed)return;
  results.value=(data.results||[]).map((r:Row)=>{const src=taskRows.value.find(i=>i.id===r.key);return{id:r.key,source:src?.url||'',url:r.output?.url||'',status:r.status,error:r.error||(['failed','canceled'].includes(r.status)?'处理未成功，费用按任务结算退回':'')};});
  done.value=results.value.filter(r=>['success','failed','canceled'].includes(r.status)).length;status.value='已完成 '+done.value+' / '+taskRows.value.length+' 张';
  if(results.value.length===taskRows.value.length&&done.value===taskRows.value.length){task.value='';chosen.value=actionable.value.map(r=>r.id);status.value='生成完成，成功 '+actionable.value.length+' 张。失败项费用按任务结算退回，请核对后应用成功结果。';if(mode.value)show('review');return;}
  if(['failed','canceled'].includes(data.task?.status)&&!results.value.length){task.value='';throw Error('任务未完成，请在任务中心查看原因');}
 }catch(e:any){error.value=e.message;}
 if(task.value)pollTimer=setTimeout(poll,3000);
}
function apply(){const list=actionable.value.filter(r=>chosen.value.includes(r.id));if(!list.length){error.value='请勾选要应用的成功结果';return;}emit('apply',list.map(r=>({id:r.id,source:r.source,url:r.url})));show('');}
function toggle(id:string,checked:boolean){chosen.value=checked?[...new Set([...chosen.value,id])]:chosen.value.filter(v=>v!==id);}
function close(){if(running.value||previewBusy.value)return;show('');}
function reopen(){error.value='';show(task.value?'ai':'review');}
onBeforeUnmount(()=>{disposed=true;clearTimeout(pollTimer);emit('active',false);});
</script>
<template>
 <div class="batch-image-tools">
  <a-button :disabled="disabled||!selected.length||!!task" @click="openAI('image_translate')">批量翻译</a-button>
  
  <a-button :disabled="disabled||!selected.length||!!task" @click="openEdit()">批量手动修图</a-button>
  <a-button :disabled="disabled||!selected.length||!!task" @click="openAI('image_redraw',true)">俄语 3:4 主图重绘</a-button>
  <a-button v-if="task||results.length" :disabled="active" type="link" @click="reopen">{{task?'查看处理进度':'查看处理结果'}}</a-button>
 </div>
 <a-modal :open="active" :title="title" width="min(1100px,96vw)" :style="{top:'36px'}" :mask-closable="false" :closable="!running&&!previewBusy" :keyboard="!running&&!previewBusy" :body-style="{maxHeight:'72vh',overflow:'auto'}" @cancel="close">
  <a-alert v-if="error" type="error" :message="error" show-icon class="batch-alert"/>
  <template v-if="mode==='ai'">
<div class="ai-image-intro"><div><span class="tool-eyebrow">AI 图片工作台</span><h3>{{portrait?'俄语重绘并排版为 3:4 主图':aiType==='image_redraw'?'保留商品细节，重绘俄语主图':'翻译图片文字，保留原有商品'}}</h3><p>{{portrait?'在一次重绘任务中将现有非俄语说明翻为俄语，并重排商品与图文为真正的 3:4 全幅主图。保留商品比例和所有事实，不裁切、不拉伸、不加白边。':aiType==='image_redraw'?'优化背景和光线，将已有商品说明转为俄语，保留尺寸、型号和品牌。':'支持中文图片转为俄语或英语，保留布局、数字、型号和品牌标识。'}}</p></div><strong>{{snapshot.length}} <small>张图片</small></strong></div>
   <a-spin :spinning="loading"><div class="image-ai-settings"><a-form layout="vertical"><a-form-item label="处理模型"><div class="model-name">{{cap.models?.[aiType]||'后台尚未配置'}}<small>由平台后台管理</small></div></a-form-item><a-form-item v-if="portrait" label="目标语言"><div class="model-name">俄语 · 与 3:4 排版在同一个重绘任务中完成</div></a-form-item><a-form-item v-if="!portrait" label="目标语言"><a-select v-model:value="language" aria-label="图片目标语言" :disabled="!!task||running||aiType==='image_redraw'" :options="aiType==='image_redraw'?[{value:'ru',label:'俄语'}]:[{value:'ru',label:'俄语'},{value:'en',label:'英语'}]"/></a-form-item><a-form-item v-if="!portrait" label="补充处理要求（选填）"><a-textarea v-model:value="prompt" :maxlength="500" :rows="3" :disabled="!!task||running" placeholder="例如：保持白底，保留产品尺寸和品牌，不增加未经证实的卖点"/></a-form-item></a-form><div class="selected-image-strip"><figure v-for="(i,n) in snapshot" :key="i.id"><img :src="i.url" :alt="'待处理图片'+(n+1)"/><figcaption>图片 {{n+1}}</figcaption></figure></div></div></a-spin>
   <a-alert v-if="portrait" type="info" message="一次任务完成俄语重绘与 3:4 排版，只按重绘费率计费" description="输出为 900 × 1200。模型须支持 3:4。AI 可能改变文字细节，请逐张检查后应用；比例不符则失败退费，不会强行裁切、补边或拉伸。" show-icon class="batch-alert"/><div class="image-fee-summary"><span>单张 {{plan?.unit??'—'}} 毛豆 × {{snapshot.length}} 张</span><strong>预计 {{plan?.total??'—'}} 毛豆</strong><small>当前余额 {{cap.balance??'—'}} 毛豆 · 失败项退回费用</small></div>
   <a-checkbox v-model:checked="confirmed" :disabled="!!task||running||!plan">已核对图片和预计费用，确认提交处理</a-checkbox>
   <a-alert v-if="task" :message="status" description="可以收起窗口继续编辑。结果只在手动应用后替换，关闭刊登页后可在任务中心查看。" type="info" show-icon class="batch-alert"/>
   <a-progress v-if="task" :percent="Math.round(done/Math.max(1,taskRows.length)*100)"/>
   <p class="batch-hint">生成图片请检查文字、商品细节与品牌，再应用到草稿。<a href="/tasks" target="_blank" rel="noopener">打开任务中心</a></p>
  </template>
  <template v-else-if="mode==='edit'">
   <div class="edit-workspace"><section class="edit-preview-area"><div class="edit-navigation"><b>所选图片 {{editIndex+1}} / {{snapshot.length}}</b><a-space><a-button size="small" :disabled="editIndex===0||previewBusy||running" @click="editIndex--;previewURL=''">上一张</a-button><a-button size="small" :disabled="editIndex>=snapshot.length-1||previewBusy||running" @click="editIndex++;previewURL=''">下一张</a-button></a-space></div><div class="edit-compare"><figure><img :src="editSource?.url" alt="编辑前原图"/><figcaption>原图</figcaption></figure><figure><img v-if="previewURL" :src="previewURL" alt="修图效果预览"/><div v-else class="empty-edit-preview">处理效果<small>调整后点击「预览当前图片」</small></div><figcaption>效果预览</figcaption></figure></div><a-button :loading="previewBusy" :disabled="running" @click="previewEdit">预览当前图片</a-button><p class="batch-hint">同一套设置将应用到勾选的 {{snapshot.length}} 张图片。处理完成后可逐张核对，只应用需要的结果。</p></section>
   <a-form class="edit-controls" layout="vertical" :disabled="running||previewBusy" @change="previewURL=''">
    <a-form-item label="输出比例"><a-select v-model:value="edit.ratio" aria-label="输出比例"  :options="[{value:'original',label:'保留原比例'},{value:'1:1',label:'1:1 · 1200 × 1200'},{value:'4:3',label:'4:3 · 1200 × 900'}]"/></a-form-item>
    <a-form-item v-if="edit.ratio==='3:4'" label="适配方式"><a-alert type="info" message="完整保留图文" description="原图等比缩放到 900 × 1200 画布内，空白区域自动补边，保留四周文字与商品。" show-icon/></a-form-item>
    <a-form-item v-else-if="edit.ratio!=='original'" label="适配方式"><a-radio-group v-model:value="edit.fit" aria-label="适配方式"><a-radio value="contain">留白适配</a-radio><a-radio value="cover">居中裁剪</a-radio></a-radio-group><p class="batch-hint">留白适配保留完整商品；居中裁剪会移除超出边缘的部分。</p></a-form-item>
    <a-form-item label="背景颜色"><input v-model="edit.background" type="color" aria-label="修图背景颜色"/></a-form-item>
    <template v-if="mode==='edit'"><div class="edit-two-columns"><a-form-item label="顺时针旋转"><a-select v-model:value="edit.rotate" aria-label="旋转角度" :options="[0,90,180,270].map(value=>({value,label:value+'°'}))"/></a-form-item><a-form-item label="水平翻转"><a-switch v-model:checked="edit.flip" aria-label="水平翻转"/></a-form-item></div>
    <a-form-item v-for="[key,label] in [['brightness','亮度'],['contrast','对比度'],['saturation','饱和度']] as const" :key="key" :label="label+' '+edit[key]"><a-slider v-model:value="edit[key]" :min="-100" :max="100" :aria-label="label"/></a-form-item>
    <template v-if="edit.ratio!=='3:4'"><a-checkbox v-model:checked="edit.cropEnabled">自定义裁剪区域（百分比）</a-checkbox><div v-if="edit.cropEnabled" class="edit-two-columns crop-fields"><a-form-item v-for="[key,label] in [['x','左侧起点'],['y','顶部起点'],['width','保留宽度'],['height','保留高度']] as const" :key="key" :label="label"><a-input-number v-model:value="edit[key]" :min="0" :max="100" :aria-label="label" addon-after="%"/></a-form-item></div></template></template>
   </a-form></div>
   <a-alert v-if="running" :message="status" type="info" show-icon/><p class="batch-hint">手动修图与比例转换不收取 AI 毛豆费用。原图保持可用，最长边超过 2400 像素时会等比缩小处理。</p>
  </template>
  <template v-else-if="mode==='review'"><a-alert :type="actionable.length?'success':'warning'" :message="status" show-icon class="batch-alert"/><div class="batch-results"><article v-for="(r,n) in results" :key="r.id"><div class="result-heading"><a-checkbox :checked="chosen.includes(r.id)" :disabled="r.status!=='success'||!r.url" @change="(e:any)=>toggle(r.id,e.target.checked)">图片 {{n+1}}</a-checkbox><a-tag :color="r.status==='success'?'green':'red'">{{r.status==='success'?'处理成功':'处理失败'}}</a-tag></div><div class="edit-compare"><figure><img :src="r.source" alt="原图"/><figcaption>原图</figcaption></figure><figure v-if="r.url"><img :src="r.url" alt="图片处理结果"/><figcaption>处理后</figcaption></figure><p v-else class="image-result-error">{{r.error||'未返回图片'}}</p></div></article></div></template>
  <template #footer><div class="batch-footer"><span>{{mode==='review'?'已选择 '+chosen.length+' 张结果，应用后仍需确认图片并保存商品草稿。':'只处理所选图片，保留图片顺序和主图位置。'}}</span><a-space><a-button :disabled="running||previewBusy" @click="close">{{task?'收起，后台继续':'取消'}}</a-button><a-button v-if="mode==='ai'" type="primary" :loading="running" :disabled="loading||!!task||!plan||!confirmed||uncertain" @click="startAI">确认费用并开始处理</a-button><a-button v-else-if="mode==='edit'" type="primary" :loading="running" :disabled="previewBusy||!snapshot.length" @click="runEdit">处理所选 {{snapshot.length}} 张</a-button><a-button v-else type="primary" :disabled="!chosen.length" @click="apply">应用所选结果</a-button></a-space></div></template>
 </a-modal>
</template>
<style scoped>
.batch-image-tools{display:contents}.batch-alert{margin:12px 0}.ai-image-intro{display:flex;justify-content:space-between;align-items:center;gap:24px;padding:24px;border:1px solid #dfe9ff;background:#f5f8ff;border-radius:12px;margin-bottom:24px}.tool-eyebrow{font-size:11px;color:#2464d9;letter-spacing:1px}.ai-image-intro h3{margin:8px 0;font-size:21px}.ai-image-intro p,.batch-hint{font-size:12px;color:#738095;line-height:1.8}.ai-image-intro p{margin:0}.ai-image-intro>strong{font-size:34px;white-space:nowrap;color:#2464d9}.ai-image-intro small{font-size:12px;font-weight:400}.image-ai-settings{display:grid;grid-template-columns:1fr 1fr;gap:28px}.model-name{display:flex;flex-direction:column;gap:4px;padding:10px 12px;background:#f5f7fa;border-radius:6px;overflow-wrap:anywhere}.model-name small{color:#8792a3}.selected-image-strip{display:grid;grid-template-columns:repeat(4,1fr);gap:8px;align-content:start;max-height:300px;overflow:auto}.selected-image-strip figure{margin:0;min-width:0}.selected-image-strip img{width:100%;height:90px;object-fit:contain;border:1px solid #e6eaf0;border-radius:6px;background:#fafbfc}.selected-image-strip figcaption,.edit-compare figcaption{font-size:12px;color:#8a94a5;text-align:center;padding:6px}.image-fee-summary{display:flex;align-items:center;gap:20px;flex-wrap:wrap;padding:16px;background:#f6f8fc;border-radius:8px;margin:12px 0 16px}.image-fee-summary strong{margin-left:auto;color:#2464d9}.image-fee-summary small{color:#7a8798}.edit-workspace{display:grid;grid-template-columns:minmax(0,1fr) 300px;gap:28px}.edit-navigation{display:flex;justify-content:space-between;gap:12px;align-items:center;margin-bottom:14px}.edit-compare{display:grid;grid-template-columns:1fr 1fr;gap:12px;align-items:start}.edit-compare figure{margin:0;min-width:0}.edit-compare img{width:100%;height:300px;object-fit:contain;background:repeating-conic-gradient(#f7f8fa 0 25%,#fff 0 50%) 0 0/18px 18px;border:1px solid #e6eaf0;border-radius:8px}.empty-edit-preview{height:300px;border:1px dashed #d2dae6;border-radius:8px;display:flex;align-items:center;justify-content:center;flex-direction:column;color:#6682b4;font-size:22px;gap:12px;background:#f8faff}.empty-edit-preview small{font-size:12px;color:#8a94a5}.edit-controls{border-left:1px solid #e6eaf0;padding-left:24px}.edit-two-columns{display:grid;grid-template-columns:1fr 1fr;gap:12px}.crop-fields{margin-top:16px}.edit-controls input[type=color]{height:32px;width:62px;border:1px solid #dbe2eb;border-radius:5px;padding:3px;background:white}.edit-controls :deep(.ant-input-number-group-wrapper){width:100%}.batch-footer{display:flex;justify-content:space-between;align-items:center;gap:16px;flex-wrap:wrap;text-align:left}.batch-footer>span{font-size:12px;color:#8993a2;max-width:440px}.batch-results{display:grid;grid-template-columns:1fr 1fr;gap:16px}.batch-results article{border:1px solid #e4e9f1;border-radius:10px;padding:14px}.batch-results .edit-compare img{height:220px}.result-heading{display:flex;justify-content:space-between;align-items:center;margin-bottom:12px}.image-result-error{color:#bd5b3e;font-size:12px;overflow-wrap:anywhere}@media(max-width:800px){.image-ai-settings,.edit-workspace,.batch-results{grid-template-columns:1fr}.edit-controls{border-left:0;border-top:1px solid #e6eaf0;padding:20px 0 0}.ai-image-intro{padding:16px}.ai-image-intro h3{font-size:18px}.edit-compare img,.empty-edit-preview{height:220px}.selected-image-strip img{height:80px}}
</style>
