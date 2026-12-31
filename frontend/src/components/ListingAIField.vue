<script setup lang="ts">
import {computed,onBeforeUnmount,ref,watch} from 'vue';
import {api,type RecordData as Row} from '../api';
import {listingAILabels,type ListingAIMode} from '../listing-ai';
const props=defineProps<{open:boolean;mode:ListingAIMode;source:Row;editor:Row;shopId:string;collectId?:string;stamp:string}>();
const emit=defineEmits<{'update:open':[boolean];apply:[{mode:ListingAIMode;output:Row;stamp:string;allVariants:boolean}];pending:[boolean]}>();
const cap=ref<Row>({}),loading=ref(false),submitting=ref(false),error=ref(''),confirmed=ref(false),task=ref(''),output=ref<Row>(),resultStamp=ref(''),uncertain=ref(false),allVariants=ref(false);
let timer:ReturnType<typeof setTimeout>|undefined,disposed=false;
const label=computed(()=>listingAILabels[props.mode]);
const available=computed(()=>cap.value.configured===true&&Number.isSafeInteger(cap.value.fee)&&cap.value.fee>=0&&cap.value.fee<=1000000&&Number.isFinite(Number(cap.value.balance))&&Number(cap.value.balance)>=cap.value.fee);
watch(()=>props.open,value=>{if(value&&!task.value&&!output.value&&!uncertain.value)void loadCapabilities();});
async function loadCapabilities(){
 cap.value={};error.value='';confirmed.value=false;allVariants.value=false;loading.value=true;
 try{cap.value=await api('/api.product.listing/ai_capabilities');if(!cap.value.configured)throw Error(cap.value.configuration_error||'后台商品资料文本模型尚未配置，请管理员在GPT图像服务→商品资料生成中选择模型并保存');if(cap.value.fee==null)throw Error('请管理员先设置商品资料生成费率');if(!available.value)throw Error('费率或余额不可用，请核对后重试');}
 catch(e:any){error.value=e.message;}finally{loading.value=false;}
}
async function submit(){
 if(submitting.value||task.value||uncertain.value||!available.value||!confirmed.value)return;
 submitting.value=true;error.value='';resultStamp.value=props.stamp;
 try{const data=await api('/api.product.listing/ai_prepare',{mode:props.mode,source:props.source,editor:props.editor,collect_id:props.collectId,shop_id:props.shopId,confirmed:true,expected_fee:String(cap.value.fee)},'POST');
  if(!data.task_id){uncertain.value=true;throw Error('未返回任务编号，请到任务中心核对，避免重复提交');}
  task.value=data.task_id;emit('pending',true);void poll();
 }catch(e:any){if(/timeout|超时|network|fetch|JSON/i.test(e.message))uncertain.value=true;if(uncertain.value)emit('pending',true);error.value=uncertain.value?'提交结果尚未确认，请先到任务中心核对，避免重复扣费':e.message;}finally{submitting.value=false;}
}
async function poll(){
 if(disposed||!task.value)return;
 try{const data=await api('/api.ai/image_results',{task_id:task.value});if(disposed)return;const row=data.results?.[0];
  if(row?.status==='success'){output.value=row.output;task.value='';emit('pending',false);return;}
  if(['failed','canceled'].includes(row?.status)||['failed','canceled'].includes(data.task?.status)){task.value='';emit('pending',false);throw Error(row?.error||'生成未完成，费用按任务结算退回');}
 }catch(e:any){error.value=e.message;}
 if(task.value)timer=setTimeout(poll,2500);
}
function close(){if(submitting.value)return;emit('update:open',false);}
function apply(){if(!output.value)return;emit('apply',{mode:props.mode,output:output.value,stamp:resultStamp.value,allVariants:allVariants.value});}
function clear(){if(task.value||submitting.value)return;output.value=undefined;error.value='';uncertain.value=false;confirmed.value=false;}
defineExpose({clear,setError:(message:string)=>{error.value=message;}});
onBeforeUnmount(()=>{disposed=true;clearTimeout(timer);});
</script>
<template>
 <a-modal :open="open" :title="label" width="640px" :mask-closable="false" :closable="!submitting" @cancel="close">
  <a-alert v-if="error" type="error" :message="error" show-icon class="field-alert"/>
  <template v-if="output">
   <p class="field-caption">生成结果 · 核对后回填当前字段</p>
   <div class="field-output">{{mode==='category'?output.category:mode==='title'?output.title:mode==='tags'?output.tags?.join(' '):output.description}}</div>
   <a-alert v-if="mode==='category'" type="warning" message="切换类目后会重新读取平台属性，原类目的公共与变体属性将清空，请重新核对。" class="field-alert"/>
   <a-checkbox v-if="mode==='title'" v-model:checked="allVariants">同时将此标题应用到全部变体</a-checkbox>
   <p class="field-caption">{{mode==='tags'?'标签基于商品资料生成，未使用实时搜索量或流量数据。':'请核对类目、品牌、型号及商品事实。'}}回填后仍需保存草稿。</p>
  </template>
  <template v-else>
   <p>根据当前商品与采集资料{{mode==='category'?'识别目标店铺的真实平台类目':'生成俄语内容'}}，只回填所选字段。</p>
   <a-alert v-if="!loading&&!cap.configured" type="info" message="后台设置位置：GPT 图像服务 → 商品资料生成" description="填写支持 Chat Completions 的文本模型并保存，模型与图片重绘/图片翻译分别选择。配置完成后点击重新检查。" class="field-alert"/><a-button v-if="!task&&!uncertain" size="small" :loading="loading" @click="loadCapabilities">重新检查配置</a-button><a-spin :spinning="loading"><div class="field-fee"><span>商品资料模型 <b>{{cap.model||'未配置'}}</b></span><strong>本次 {{cap.fee??'—'}} 毛豆</strong><small>当前余额 {{cap.balance??'—'}} 毛豆 · 失败项按任务结算退回</small></div></a-spin>
   <a-checkbox v-model:checked="confirmed" :disabled="!available||!!task||uncertain||submitting">已核对本次费用，确认提交生成</a-checkbox>
   <a-alert v-if="task" type="info" message="正在生成，可收起窗口继续编辑" description="结果需手动回填；生成期间若修改目标字段，系统会阻止覆盖。关闭刊登页后可在任务中心查看。" show-icon class="field-alert"/>
   <a href="/tasks" target="_blank" rel="noopener" class="field-task">打开任务中心</a>
  </template>
  <template #footer><a-button :disabled="submitting" @click="close">{{task?'收起':'关闭'}}</a-button><a-button v-if="output" type="primary" @click="apply">确认回填</a-button><a-button v-else type="primary" :loading="submitting" :disabled="loading||!!task||uncertain||!available||!confirmed" @click="submit">确认费用并生成</a-button></template>
 </a-modal>
</template>
<style scoped>
.field-alert{margin:12px 0}.field-fee{display:flex;flex-direction:column;gap:12px;padding:20px;background:var(--ui-subtle,#f5f8fc);border:1px solid var(--ui-border,#e3eaf3);border-radius:8px;margin:16px 0}.field-fee b{display:block;overflow-wrap:anywhere;margin-top:5px}.field-fee strong{color:var(--ui-primary,#1677ff);font-size:20px}.field-fee small,.field-caption{color:var(--ui-secondary,#748195);font-size:12px;line-height:1.8}.field-output{white-space:pre-wrap;overflow-wrap:anywhere;max-height:350px;overflow:auto;background:var(--ui-subtle,#f5f8fc);padding:20px;border-radius:8px;margin-bottom:16px}.field-task{display:block;margin:16px 0 0;font-size:12px}
</style>
