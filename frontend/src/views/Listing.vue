<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import { useRoute } from 'vue-router';
import { api, type RecordData } from '../api';
import { useWorkspace } from '../store';
import TaskResult from '../components/TaskResult.vue';
import ManualListing from '../components/ManualListing.vue';
const store = useWorkspace(), route = useRoute();
const tab = ref('sku'), shopIDs = ref<string[]>(store.selectedShop ? [store.selectedShop] : []), text = ref(''), format = ref('stitch'), defaultPrice = ref('');
const preview = ref<RecordData | null>(null), error = ref(''), busy = ref(false), saving = ref(false), confirmed = ref(false), taskId = ref<string>(), notice = ref('');
const shops = computed(() => store.shops.map(s => ({ value: String(s.id), label: s.name + '（' + s.currency + '）' })));
const canWrite = computed(() => store.user?.permissions?.includes('product:write') === true);
const hasInvalid = computed(() => !preview.value?.valid?.length || preview.value?.invalid?.length > 0);
watch([text, format, defaultPrice], () => { preview.value = null; confirmed.value = false; });
watch(shopIDs, () => {confirmed.value=false;});
function skuInput() { return { text: text.value, format: format.value, ...(defaultPrice.value ? { default_price: defaultPrice.value } : {}) }; }
async function parse() {
  busy.value = true; error.value = ''; notice.value = '';
  try { preview.value = await api('/api.product.ai/parse_skus', skuInput(), 'POST'); }
  catch (e: any) { error.value = e.message; }
  finally { busy.value = false; }
}
async function readFile(event: Event) {
  const input = event.target as HTMLInputElement, file = input.files?.[0];
  if (!file) return;
  try { if (file.size > 2 * 1024 * 1024) throw new Error('文件不能超过 2MB'); text.value = (await file.text()).replace(/^\uFEFF/, ''); preview.value = null; }
  catch (e: any) { error.value = e.message; }
  finally { input.value = ''; }
}
async function submit() {
  if (!canWrite.value || saving.value) return;
  saving.value = true; error.value = ''; notice.value = '';
  try {
    if (!confirmed.value) throw new Error('请先核对并确认刊登');
    if (!shopIDs.value.length) throw new Error('请选择目标店铺');
    if (tab.value === 'sku' && hasInvalid.value) throw new Error('请先解析并修正所有无效行');
    if (tab.value === 'sku' && preview.value!.valid.length > 300) throw new Error('每次最多刊登 300 个商品，请拆分后提交');
    const payload = { ...skuInput(), shop_ids: shopIDs.value };
    const result = await api(tab.value === 'sku' ? '/api.product.ai/submit_skus' : '/api.product.ai/submit', payload, 'POST');
    if (!result.task_id) throw new Error('未返回刊登任务，请到任务中心核对提交结果');
    taskId.value = result.task_id; confirmed.value = false;
    notice.value = '刊登任务已提交。平台处理结果请查看任务明细和上架记录。';
  } catch (e: any) { error.value = e.message; }
  finally { saving.value = false; }
}
async function initialize() { if(route.query.from_top){try{const rows=JSON.parse(sessionStorage.getItem('ozon-top-listing')||'[]');text.value=rows.filter((r:any)=>/^\d{5,20}$/.test(r.sku)).slice(0,300).map((r:any)=>r.sku).join('\n');sessionStorage.removeItem('ozon-top-listing');notice.value='已带入榜单SKU。请按目标店铺币种填写售价后解析校验。';}catch{error.value='榜单选择已失效，请返回重新选择';}return;}if(route.query.online_id){tab.value='draft';shopIDs.value=[String(route.query.shop_id||store.selectedShop||'')].filter(Boolean);return;} if(route.query.collect_id) { try { const draft=await api('/api.product.collect/draft',{collect_id:route.query.collect_id}); if(draft?.shop_ids?.length)shopIDs.value=draft.shop_ids.map(String); }catch(e:any){error.value=e.message;} tab.value='draft'; } }
onMounted(initialize);
</script>
<template>
  <div class="page-heading"><div><h1>{{route.query.online_id?'编辑在线商品':'商品刊登'}}</h1><p>按 SKU 批量刊登，或编辑完整商品草稿后提交到目标店铺</p></div><router-link to="/product/import-history">查看上架记录 →</router-link></div>
  <a-alert v-if="error" :message="error" type="error" show-icon style="margin-bottom:16px" /><a-alert v-if="notice" :message="notice" type="success" show-icon style="margin-bottom:16px" />
  <section class="panel listing-panel" :class="{'sku-listing':tab==='sku'}"><a-form layout="vertical" class="listing-parameters"><h2 v-if="tab==='sku'">上架参数</h2><a-form-item label="目标店铺" required><a-select v-model:value="shopIDs" mode="multiple" :disabled="!!route.query.online_id" :options="shops" placeholder="选择一个或多个店铺" aria-label="目标店铺" /></a-form-item><p v-if="tab==='sku'" class="editor-hint">支持同时选择多个店铺。提交前请核对店铺结算币种及本次刊登内容。</p></a-form>
    <a-alert v-if="!store.shops.length" message="请先到店铺管理授权 Ozon 店铺。" type="info" show-icon />
    <a-tabs v-model:active-key="tab"><a-tab-pane v-if="!route.query.online_id" key="sku" tab="SKU 批量刊登">
      <a-form layout="vertical"><div class="form-grid"><a-form-item label="输入格式"><a-select v-model:value="format" :options="[{value:'stitch',label:'SKU,售价,划线价,货号'},{value:'docs',label:'文档格式：SKU,售价,货号'}]" /></a-form-item><a-form-item label="未填售价时的默认售价"><a-input v-model:value="defaultPrice" inputmode="decimal" /></a-form-item></div>
        <a-alert message="价格使用目标店铺结算币种。多店铺刊登会分别占用配额；当前按 SKU 刊登不支持修改重量和尺寸。" type="info" style="margin-bottom:16px" />
        <a-form-item label="SKU 数据（每行一个，最多 300 个商品/次）"><a-textarea v-model:value="text" :rows="10" placeholder="123456789,1299,1599,MY-SKU-001" aria-label="SKU 数据" class="sku-code-input" /></a-form-item>
        <a-space wrap><label>导入 CSV / 文本文件 <input type="file" accept=".csv,.txt" @change="readFile" /></label><a-button @click="parse" :loading="busy">解析与校验</a-button></a-space>
      </a-form>
      <div v-if="preview" style="margin-top:20px"><p>有效 {{ preview.valid.length }} 行 / 无效 {{ preview.invalid.length }} 行</p><a-alert v-for="row in preview.invalid" :key="row.row" type="error" :message="'第 '+row.row+' 行：'+row.reason" style="margin-top:8px" /><a-table size="small" row-key="sku" :columns="[{title:'SKU',dataIndex:'sku'},{title:'售价',dataIndex:'price'},{title:'划线价',dataIndex:'old_price'},{title:'货号',dataIndex:'offer_id'}]" :data-source="preview.valid" :pagination="{pageSize:10}" style="margin-top:12px" /></div>
    </a-tab-pane><a-tab-pane key="draft" tab="手动创建 / 编辑商品">
      <ManualListing :shop-ids="shopIDs"/>
    </a-tab-pane></a-tabs>
    <div v-if="tab==='sku'" class="workflow-submit"><a-checkbox v-model:checked="confirmed">已核对目标店铺、商品信息及售价，确认提交刊登（需有效会员并占用每日配额）</a-checkbox><a-button type="primary" :loading="saving" :disabled="!canWrite||!confirmed||!shopIDs.length||busy||(tab==='sku'&&hasInvalid)" @click="submit">提交刊登</a-button></div>
  </section><TaskResult :task-id="taskId" @close="taskId=undefined" />
</template>
