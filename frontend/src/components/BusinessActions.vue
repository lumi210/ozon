<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue';
import { batchPromotion, promotionPrice, promotionDiscount, initialPromotionSetting, promotionSubmission, type PromotionSetting } from '../promotion-pricing';
import { api, listData, type RecordData } from '../api';
import { useWorkspace } from '../store';
import { promotionTitleText } from '../ozon-localization';
import OzonLocalizedText from './OzonLocalizedText.vue';
import { platformChoices, positive, refundPayload, skuList, splitPostings, safeURL } from '../workflows';
const props = defineProps<{ endpoint: string; row?: RecordData; selected?: RecordData[] }>();
const emit = defineEmits<{ task: [id: string]; changed: [] }>();
const store = useWorkspace();
const kind = computed(() => props.endpoint);
const canWrite = computed(() => store.user?.permissions?.includes('shop:write') === true);
const modal = ref(''), busy = ref(false), saving = ref(false), error = ref(''), form = reactive<RecordData>({});
const target = ref<RecordData>({}), items = ref<RecordData[]>([]), packs = ref<RecordData[][]>([]), choices = ref<RecordData[]>([]), reasons = ref<RecordData[]>([]);
const products = ref<RecordData[]>([]), productTotal = ref(0), productPage = ref(1), productSearch = ref(''), productIDs = ref<(string | number)[]>([]), productLoading = ref(false);
const resultURL = ref<string>(), confirmed = ref(false);
const promotionRows = reactive<Record<string,RecordData>>({}), promotionSettings = reactive<Record<string,PromotionSetting>>({});
const promotionSelectedOnly=ref(false);
const selectedPromotionRows=computed(()=>productIDs.value.map(id=>promotionRows[String(id)]).filter(Boolean) as RecordData[]);
const displayedProducts=computed(()=>modal.value==='promotion'&&promotionSelectedOnly.value?selectedPromotionRows.value:products.value);
const stockPopup=ref(false), stockValue=ref<string>('50'), stockError=ref('');
function applyStock(){try{if(!productIDs.value.length)throw Error('请先勾选需要设置库存的商品');const text=stockValue.value.trim();if(!/^\d+$/.test(text)||!Number.isSafeInteger(Number(text))||Number(text)>999999)throw Error('活动库存须为 0～999999 的整数');const selected=productIDs.value.map(id=>promotionRows[String(id)]);if(selected.some(row=>!row))throw Error('请重新加载已选择的商品');for(const row of selected)promoSetting(row!).stock=Number(text);confirmed.value=false;stockError.value='';stockPopup.value=false;}catch(e:any){stockError.value=e.message;}}
const discountPopup=ref(false), discountMode=ref<'fixed'|'multiply'>('fixed'), discountValue=ref('10'), discountError=ref('');
const promotionColumns=computed(()=>modal.value==='promotion'?[{title:'商品信息',key:'product',width:250},{title:'当前售价',key:'price',width:120},{title:'当前促销价',key:'current',width:120},{title:'本次促销折扣',key:'discount',width:180},{title:'本次活动价',key:'action',width:180},{title:'活动库存',key:'stock',width:150}]:[{title:'商品',dataIndex:'name'},{title:'货号',dataIndex:'offer_id'},{title:'当前售价',dataIndex:'price'}]);
function promoProduct(row:RecordData){return {id:row.id,offer_id:row.offer_id,price:row.price,promo_price:row.promo_price,min_price:row.min_price};}
function promoSetting(row:RecordData){const key=String(row.id);if(!promotionSettings[key])promotionSettings[key]=initialPromotionSetting(promoProduct(row));return promotionSettings[key]!;}
function editPromotion(row:RecordData,field:'discount'|'action_price',value:string){const setting=promoSetting(row);setting[field]=value;confirmed.value=false;error.value='';try{if(field==='discount')setting.action_price=promotionPrice(promoProduct(row),value);else setting.discount=promotionDiscount(promoProduct(row),value);}catch(e:any){error.value='货号 '+(row.offer_id||row.id)+' 的'+(field==='discount'?'促销折扣':'活动价')+'：'+e.message;if(field==='discount')setting.action_price='';else setting.discount='';}}
function applyDiscount(){try{const selected=productIDs.value.map(id=>promotionRows[String(id)]).filter(Boolean) as RecordData[];if(selected.length!==productIDs.value.length)throw Error('请重新加载已选择的商品');const result=batchPromotion(selected.map(promoProduct),discountMode.value,discountValue.value);for(const row of selected){const setting=promoSetting(row);setting.action_price=result[String(row.id)]!;setting.discount=promotionDiscount(promoProduct(row),setting.action_price);}confirmed.value=false;discountError.value='';discountPopup.value=false;}catch(e:any){discountError.value=e.message;}}
watch(()=>JSON.stringify([productIDs.value,promotionSettings]),()=>confirmed.value=false);

const contextRows = ref<RecordData[]>([]);
const shops = computed(() => store.shops.map(s => ({ value: String(s.id), label: s.name })));
const titles: Record<string, string> = { ship: '确认备货', cancel: '取消订单', split: '拆分包裹', label: '生成面单', message: '联系买家', refund: '处理退货', archive: '归档商品', unarchive: '恢复商品', credentials: '广告授权', campaign: '创建广告', budget: '调整周预算', switch: '调整广告状态', bid: '修改 SKU 出价', add: '添加广告商品', remove: '移除广告商品', promotion: '报名促销', exit: '退出促销', carriage: '创建 OGL 发运单', document: '获取发运文档', sync: '同步数据' };
const selectedRows = computed(() => modal.value ? contextRows.value : props.selected?.length ? props.selected : props.row ? [props.row] : []);
const needsShop = computed(() => ['credentials', 'campaign', 'carriage', 'sync'].includes(modal.value));
const destructive = computed(() => ['ship','cancel','split','message','refund','archive','unarchive','campaign','budget','switch','bid','add','remove','promotion','exit','carriage'].includes(modal.value));
function newPack() { return items.value.map(i => ({ ...i, quantity: 0 })); }
async function open(name: string) {
  contextRows.value = (props.selected?.length ? props.selected : props.row ? [props.row] : []).map(r => ({ ...r }));
  modal.value = name; error.value = ''; resultURL.value = undefined; confirmed.value = false; busy.value = true;
  target.value = { ...(props.row || selectedRows.value[0] || {}) }; choices.value = []; reasons.value = []; items.value = []; packs.value = []; products.value = []; productIDs.value = []; productSearch.value = ''; productPage.value = 1;
  Object.keys(promotionRows).forEach(k=>delete promotionRows[k]);Object.keys(promotionSettings).forEach(k=>delete promotionSettings[k]);discountPopup.value=false;discountError.value='';stockPopup.value=false;stockError.value='';promotionSelectedOnly.value=false;
  Object.keys(form).forEach(k => delete form[k]);
  Object.assign(form, { shop_id: String(target.value.shop_id || store.selectedShop || ''), weekly_budget: target.value.weekly_budget || '', state: 'paused', placement: 'PLACEMENT_SEARCH_AND_CATEGORY', strategy: 'TARGET_BIDS', stock: 0, containers_count: 1, departure_date: '', document_type: 'act', remark: '' });
  try {
    if (name === 'cancel') {
      const raw = await api('/api.order.ozon/cancel_reasons', { shop_id: target.value.shop_id, posting_number: target.value.posting_number });
      choices.value = platformChoices(raw, 'cancel_reasons');
      if (!choices.value.length) choices.value = platformChoices(raw, 'reasons');
      if (!choices.value.length) throw new Error('平台未返回可用取消原因，请同步订单后重试');
    }
    if (name === 'split') {
      const detail = await api('/api.order.ozon/detail', { id: target.value.id });
      items.value = detail.items || [];
      if (!items.value.length) throw new Error('订单没有商品明细，请先同步');
      packs.value = [newPack(), newPack()];
    }
    if (['bid','remove'].includes(name)) {
      const raw = await api('/api.ozon_ad/campaign_products', { shop_id: target.value.shop_id, campaign_id: target.value.campaign_id, page_size: 200 });
      products.value = listData(raw);
    }
    if (name === 'carriage' && (!contextRows.value.length || contextRows.value.some(r => r.status !== 'awaiting_deliver' || String(r.shop_id) !== String(target.value.shop_id) || String(r.warehouse_id) !== String(target.value.warehouse_id) || String(r.delivery_method_id) !== String(target.value.delivery_method_id)))) throw new Error('请选择同一店铺、仓库、配送方式的待交运订单');
    if (name === 'refund') {
      const raw = await api('/api.order.refund/detail', { id: target.value.id });
      target.value = raw.refund;
      choices.value = platformChoices(raw.platform, 'available_actions'); reasons.value = platformChoices(raw.platform, 'rejection_reason');
      if (!choices.value.length) throw new Error('平台当前没有可执行的退货操作');
    }
    if (['promotion','exit'].includes(name)) await loadProducts();
  } catch (e: any) { error.value = e.message; }
  finally { busy.value = false; }
}
async function loadProducts() {
  productLoading.value = true; error.value = '';
  try {
    const data = await api('/api.product.online/lists', { shop_id: target.value.shop_id, page: productPage.value, page_size: 20, keyword: productSearch.value });
    products.value = listData(data); productTotal.value = data.total;
    if(modal.value==='promotion')for(const row of products.value){promotionRows[String(row.id)]={...row};promoSetting(row);}
  } catch (e: any) { error.value = e.message; }
  finally { productLoading.value = false; }
}
async function submit() {
  if (!canWrite.value || busy.value || saving.value) return;
  saving.value = true; error.value = '';
  try {
    if (destructive.value && !confirmed.value) throw new Error('请先核对参数并勾选确认');
    let path = '', method = 'POST', body: RecordData = {};
    const ids = selectedRows.value.map(row => row.id);
    const campaign = { shop_id: target.value.shop_id, campaign_id: target.value.campaign_id };
    switch (modal.value) {
      case 'ship': if (!ids.length || selectedRows.value.some(r => r.status !== 'awaiting_packaging')) throw new Error('仅待备货订单可备货'); path = '/api.order.ozon/ship_order'; body = { ids }; break;
      case 'label': path = '/api.order.ozon/print_label_create'; body = { ids }; break;
      case 'cancel': {
        const reason = choices.value.find(r => String(r.id ?? r.cancel_reason_id) === String(form.cancel_reason_id));
        if (!reason) throw new Error('请选择平台返回的取消原因');
        path = '/api.order.ozon/cancel_order'; body = { ids: [target.value.id], cancel_reason_id: form.cancel_reason_id, cancel_reason_message: form.remark }; break;
      }
      case 'split': path = '/api.order.ozon/split_order'; body = { id: target.value.id, postings: splitPostings(items.value, packs.value) }; break;
      case 'message': if (!form.content?.trim()) throw new Error('请填写买家消息'); path = '/api.order.message/send'; body = { posting_numbers: [target.value.posting_number], content: form.content.trim() }; break;
      case 'refund': path = '/api.order.refund/action'; body = refundPayload(target.value, form, choices.value, reasons.value); break;
      case 'archive': case 'unarchive': path = '/api.product.online/' + modal.value; body = { ids }; break;
      case 'credentials': if (!form.client_id?.trim() || !form.client_secret?.trim()) throw new Error('请填写广告凭证'); path = '/api.shop/save_ad_credentials'; body = { shop_id: form.shop_id, client_id: form.client_id.trim(), client_secret: form.client_secret.trim() }; break;
      case 'campaign': if (!form.title?.trim()) throw new Error('请填写广告标题'); path = '/api.ozon_ad/campaign_create'; body = { shop_id: form.shop_id, title: form.title.trim(), placement: form.placement, strategy: form.strategy, weekly_budget: positive(form.weekly_budget, '周预算') }; break;
      case 'budget': path = '/api.ozon_ad/campaign_budget'; body = { ...campaign, weekly_budget: positive(form.weekly_budget, '周预算') }; break;
      case 'switch': path = '/api.ozon_ad/campaign_switch'; body = { ...campaign, state: form.state }; break;
      case 'bid': path = '/api.ozon_ad/product_bid'; { const skus = skuList(form.skus || ''); if (skus.length !== 1) throw new Error('修改出价时请选择一个 SKU'); body = { ...campaign, sku: skus[0], bid: positive(form.bid, '出价') }; } break;
      case 'add': case 'remove': path = '/api.ozon_ad/product_' + modal.value; body = { ...campaign, skus: skuList(form.skus || ''), ...(modal.value === 'add' ? { bid: positive(form.bid, '出价') } : {}) }; break;
      case 'promotion': case 'exit':
        if (!productIDs.value.length) throw new Error('请选择商品');
        path = '/api.product.ozon_action/' + (modal.value === 'promotion' ? 'activate' : 'deactivate');
        body = { shop_id: target.value.shop_id, action_id: target.value.action_id, ids: productIDs.value };
        if (modal.value === 'promotion') { try { body.items=promotionSubmission(productIDs.value.map(id=>{const row=promotionRows[String(id)];if(!row)throw Error('商品 '+id+'：请重新加载已选商品');return promoProduct(row);}),promotionSettings); } catch(e) {promotionSelectedOnly.value=true;throw e;} } break;
      case 'carriage': {
        const rows = selectedRows.value;
        if (!rows.length || rows.some(r => String(r.shop_id) !== String(form.shop_id) || String(r.warehouse_id) !== String(rows[0]!.warehouse_id) || String(r.delivery_method_id) !== String(rows[0]!.delivery_method_id) || r.status !== 'awaiting_deliver')) throw new Error('请选择同一店铺、仓库、配送方式的待交运订单');
        if (!/^\d{4}-\d{2}-\d{2}$/.test(form.departure_date)) throw new Error('请选择发运日期');
        path = '/api.order.ozonCarriage/submit'; body = { shop_id: form.shop_id, warehouse_id: rows[0]!.warehouse_id, delivery_method_id: rows[0]!.delivery_method_id, departure_date: form.departure_date + 'T00:00:00Z', containers_count: form.containers_count, posting_numbers: rows.map(r => r.posting_number) };
        await api('/api.order.ozonCarriage/check', body, 'POST'); break;
      }
      case 'document': path = '/api.order.ozonCarriage/documents'; body = { id: target.value.id, type: form.document_type || 'act' }; method = 'GET'; break;
      case 'sync':
        if (!form.shop_id) throw new Error('请选择店铺');
        path = kind.value === '/api.ozon_ad/campaigns' ? '/api.ozon_ad/campaign_sync' : kind.value === '/api.order.refund/list' ? '/api.order.refund/sync' : kind.value === '/api.order.ozonCarriage/lists' ? '/api.order.ozonCarriage/sync_shop' : '/api.product.actions/sync_actions';
        body = { shop_id: form.shop_id, shop_ids: [form.shop_id] }; break;
    }
    if (needsShop.value && !form.shop_id) throw new Error('请选择店铺');
    if (!path) throw new Error('操作不可用');
    const result = await api(path, body, method);
    if (modal.value === 'document') { resultURL.value = safeURL(result.url); if (!resultURL.value) throw new Error('未返回有效文档链接'); return; }
    form.client_secret = ''; modal.value = ''; emit('changed');
    if (result?.task_id) emit('task', result.task_id);
  } catch (e: any) { error.value = e.message + (e.detail?.raw_msg ? '：' + e.detail.raw_msg : ''); }
  finally { saving.value = false; }
}
</script>
<template>
  <a-space v-if="canWrite" wrap>
    <template v-if="row">
      <template v-if="kind === '/api.order.ozon/lists'">
        <a-button v-if="row.status === 'awaiting_packaging'" type="link" size="small" @click="open('ship')">备货</a-button>
        <a-dropdown :trigger="['click']"><a-button size="small">更多操作</a-button><template #overlay><a-menu>
          <a-menu-item v-if="row.status === 'awaiting_packaging'" @click="open('split')">拆单</a-menu-item><a-menu-item v-if="!['cancelled','delivering','delivered'].includes(row.status)" @click="open('cancel')">取消订单</a-menu-item><a-menu-item @click="open('label')">生成面单</a-menu-item><a-menu-item @click="open('message')">联系买家</a-menu-item>
        </a-menu></template></a-dropdown>
      </template>
      <a-button v-if="kind === '/api.order.refund/list'" type="link" size="small" @click="open('refund')">处理退货</a-button>
      <a-button v-if="kind === '/api.product.online/lists'" type="link" size="small" @click="open(row.archived ? 'unarchive' : 'archive')">{{ row.archived ? '恢复' : '归档' }}</a-button>
      <template v-if="kind === '/api.ozon_ad/campaigns'"><a-dropdown :trigger="['click']"><a-button size="small">管理广告</a-button><template #overlay><a-menu><a-menu-item @click="open('switch')">启用 / 暂停</a-menu-item><a-menu-item @click="open('budget')">调整周预算</a-menu-item><a-menu-item :disabled="row.strategy !== 'TARGET_BIDS'" @click="open('add')">添加商品</a-menu-item><a-menu-item :disabled="row.strategy !== 'TARGET_BIDS'" @click="open('bid')">修改出价</a-menu-item><a-menu-item @click="open('remove')">移除商品</a-menu-item></a-menu></template></a-dropdown></template>
      <template v-if="kind === '/api.product.actions/action_list'"><a-button type="link" size="small" @click="open('promotion')">报名</a-button><a-button type="link" size="small" @click="open('exit')">退出</a-button></template>
      <a-button v-if="kind === '/api.order.ozonCarriage/lists'" type="link" size="small" @click="open('document')">下载文档</a-button>
    </template>
    <template v-else>
      <template v-if="kind === '/api.order.ozon/lists' && selected?.length"><a-button @click="open('ship')">批量备货</a-button><a-button @click="open('label')">批量面单</a-button><a-button @click="open('carriage')">创建 OGL 发运单</a-button></template>
      <template v-if="kind === '/api.ozon_ad/campaigns'"><a-button @click="open('credentials')">广告授权</a-button><a-button type="primary" @click="open('campaign')">创建广告</a-button></template>
      <a-button v-if="['/api.ozon_ad/campaigns','/api.product.actions/action_list','/api.order.refund/list','/api.order.ozonCarriage/lists'].includes(kind)" @click="open('sync')">同步店铺</a-button>
    </template>
  </a-space>
  <a-modal :open="!!modal" :title="titles[modal]" :width="modal==='promotion'?'min(1500px,96vw)':'min(780px,96vw)'" :style="modal==='promotion'?{top:'24px'}:{}" :body-style="{maxHeight:'calc(100vh - 180px)',overflowY:'auto'}" :confirm-loading="saving" :ok-text="resultURL ? '重新获取' : destructive ? '确认提交' : '提交'" :ok-button-props="{disabled: busy || (destructive && !confirmed)}" :mask-closable="!saving" :closable="!saving" :keyboard="!saving" :cancel-button-props="{disabled:saving}" @cancel="modal='';form.client_secret=''" @ok="submit">
    <a-alert v-if="error" :message="error" type="error" show-icon style="margin-bottom:16px" />
    <a-spin :spinning="busy"><a-form layout="vertical">
      <p v-if="target.posting_number || target.title || target.name" style="margin-bottom:16px"><OzonLocalizedText v-if="['promotion','exit'].includes(modal)" :value="promotionTitleText(target.title)"/><template v-else>{{ target.posting_number || target.title || target.name }}</template></p>
      <a-form-item v-if="needsShop" label="操作店铺" required><a-select v-model:value="form.shop_id" :options="shops" aria-label="操作店铺" :disabled="modal==='carriage'" /></a-form-item>
      <p v-if="['ship','label','archive','unarchive'].includes(modal)">已选择 {{ selectedRows.length }} 条记录。{{ modal === 'ship' ? '确认已完成实物备货，提交后将在 Ozon 确认备货。' : modal === 'label' ? '任务完成后可下载各货件 PDF 面单。' : '操作将同步到 Ozon，结果请查看任务明细。' }}</p>
      <template v-if="modal==='cancel'"><a-form-item label="平台取消原因" required><a-select v-model:value="form.cancel_reason_id" :options="choices.map(r=>({value:r.id??r.cancel_reason_id,label:r.name||r.title||r.cancel_reason||String(r.id??r.cancel_reason_id)}))" /></a-form-item><a-form-item label="取消说明"><a-textarea v-model:value="form.remark" :maxlength="1000" /></a-form-item></template>
      <template v-if="modal==='split'"><p>将每个商品的数量分配到包裹中；分配总数须与原订单一致。</p><div v-for="(pack,index) in packs" :key="index" class="workflow-pack"><a-space><strong>包裹 {{ index+1 }}</strong><a-button v-if="packs.length>2" size="small" @click="packs.splice(index,1)">移除包裹</a-button></a-space><div v-for="item in pack" :key="item.id" class="workflow-item"><span>{{ item.name || item.offer_id }} · SKU {{ item.ozon_sku }}（原 {{ items.find(i=>i.id===item.id)?.quantity }} 件）</span><a-input-number v-model:value="item.quantity" :min="0" :precision="0" :aria-label="'包裹'+(index+1)+' '+item.offer_id" /></div></div><a-button :disabled="packs.length>=100" @click="packs.push(newPack())">添加包裹</a-button></template>
      <a-form-item v-if="modal==='message'" label="发送给买家的消息" required><a-textarea v-model:value="form.content" :rows="5" :maxlength="4000" show-count placeholder="请使用买家可理解的语言填写" /></a-form-item>
      <template v-if="modal==='refund'"><a-form-item label="平台当前允许的操作" required><a-select v-model:value="form.action_id" :options="choices.map(a=>({value:a.id,label:a.name||String(a.id)}))" /></a-form-item><a-form-item v-if="[-1,-10].includes(Number(form.action_id))" label="拒绝原因" required><a-select v-model:value="form.rejection_reason_id" :options="reasons.map(a=>({value:a.id,label:a.name||a.title||String(a.id)}))" /></a-form-item><a-form-item v-if="Number(form.action_id)===1020" :label="'补偿金额（'+(target.currency||'RUB')+'，上限 '+target.amount+'）'" required><a-input v-model:value="form.compensation_amount" inputmode="decimal" /></a-form-item><a-form-item label="处理说明"><a-textarea v-model:value="form.remark" :maxlength="2000" /></a-form-item></template>
      <template v-if="modal==='credentials'"><a-alert message="广告使用独立 Performance 凭证，保存时会向平台校验。" type="info" style="margin-bottom:16px" /><a-form-item label="广告 Client ID" required><a-input v-model:value="form.client_id" autocomplete="off" /></a-form-item><a-form-item label="广告 Client Secret" required><a-input-password v-model:value="form.client_secret" autocomplete="new-password" /></a-form-item></template>
      <template v-if="modal==='campaign'"><a-form-item label="广告标题" required><a-input v-model:value="form.title" :maxlength="255" /></a-form-item><a-form-item label="投放位置"><a-select v-model:value="form.placement" :options="[{value:'PLACEMENT_SEARCH_AND_CATEGORY',label:'搜索与类目'},{value:'PLACEMENT_TOP_PROMOTION',label:'置顶推广'}]" /></a-form-item><a-form-item label="出价策略"><a-select v-model:value="form.strategy" :options="[{value:'TARGET_BIDS',label:'手动出价'},{value:'MAX_CLICKS',label:'最大点击'},{value:'TARGET_CIR',label:'目标广告费率'}]" /></a-form-item></template>
      <a-form-item v-if="['campaign','budget'].includes(modal)" label="周预算（RUB）" required><a-input v-model:value="form.weekly_budget" inputmode="decimal" /></a-form-item>
      <a-form-item v-if="modal==='switch'" label="目标状态"><a-radio-group v-model:value="form.state"><a-radio value="active">启用</a-radio><a-radio value="paused">暂停</a-radio></a-radio-group></a-form-item>
      <template v-if="['bid','add','remove'].includes(modal)"><a-form-item v-if="products.length" label="从已同步的广告商品中选择（最近200条）"><a-select show-search option-filter-prop="label" :options="products.map(p=>({value:String(p.ozon_sku),label:(p.name||p.offer_id||'商品')+' · SKU '+p.ozon_sku+' · 出价 '+p.bid}))" @change="(value:any)=>form.skus=String(value)" /></a-form-item><a-form-item :label="modal==='bid'?'商品 SKU（一个）':'商品 SKU（每行一个，最多500个）'" required><a-textarea v-model:value="form.skus" :rows="4" /></a-form-item><a-form-item v-if="modal!=='remove'" label="每次点击出价（RUB）" required><a-input v-model:value="form.bid" inputmode="decimal" /></a-form-item></template>
      <template v-if="['promotion','exit'].includes(modal)"><p>活动编号 {{ target.action_id }} · 店铺 {{ target.shop_name }}</p><a-input-search v-model:value="productSearch" placeholder="搜索店铺商品" style="margin:12px 0" @search="productPage=1;loadProducts()" />
      <a-alert v-if="modal==='promotion'" message="折扣按当前售价计算，10% 表示降价 10%。可逐件修改活动价和库存，或先勾选商品再通过 ƒx 批量设置。库存 0 的含义以平台活动规则为准。" type="info" style="margin-bottom:12px"/>
      <a-space v-if="modal==='promotion'" style="margin-bottom:12px"><a-switch v-model:checked="promotionSelectedOnly" aria-label="仅查看已选商品"/><span>仅查看已选 {{productIDs.length}} 件商品（含其他分页）</span></a-space>
      <a-table size="small" row-key="id" :loading="productLoading" :data-source="displayedProducts" :columns="promotionColumns" :scroll="modal==='promotion'?{x:1050}:undefined" :row-selection="{selectedRowKeys:productIDs,preserveSelectedRowKeys:true,onChange:(keys:any[])=>productIDs=keys}" :pagination="promotionSelectedOnly&&modal==='promotion'?false:{current:productPage,pageSize:20,total:productTotal}" @change="(p:any)=>{productPage=p.current;loadProducts()}">
      <template #headerCell="{column}"><span v-if="column.key==='discount'">本次促销折扣 <a-popover v-model:open="discountPopup" trigger="click" placement="bottom"><template #content><div class="promotion-batch"><strong>批量设置促销折扣</strong><a-radio-group v-model:value="discountMode" :options="[{value:'fixed',label:'固定折扣'},{value:'multiply',label:'当前折扣倍数'}]"/><a-input v-model:value="discountValue" aria-label="批量促销折扣参数" inputmode="decimal" :suffix="discountMode==='fixed'?'%':'倍'"/><small>应用到已选 {{productIDs.length}} 件商品，包括其他分页。当前折扣指已同步的当前促销价相对售价的降幅。</small><a-alert v-if="discountError" :message="discountError" type="error"/><a-space><a-button type="primary" size="small" @click="applyDiscount">应用</a-button><a-button size="small" @click="discountPopup=false">取消</a-button></a-space></div></template><a-button type="link" size="small" aria-label="批量设置促销折扣" @click="discountError=''">ƒx</a-button></a-popover></span><span v-else-if="column.key==='stock'">活动库存 <a-popover v-model:open="stockPopup" trigger="click" placement="bottomRight"><template #content><div class="promotion-batch"><strong>批量设置活动库存</strong><a-input v-model:value="stockValue" aria-label="批量活动库存" inputmode="numeric" suffix="件"/><small>应用到已选 {{productIDs.length}} 件商品，包括其他分页。填写 0～999999 的整数；库存 0 的含义以平台活动规则为准。</small><a-alert v-if="stockError" :message="stockError" type="error"/><a-space><a-button type="primary" size="small" @click="applyStock">应用</a-button><a-button size="small" @click="stockPopup=false">取消</a-button></a-space></div></template><a-button type="link" size="small" aria-label="批量设置活动库存" @click="stockError=''">ƒx</a-button></a-popover></span></template>
      <template #bodyCell="{column,record}"><template v-if="modal==='promotion'"><div v-if="column.key==='product'" class="promotion-product"><img v-if="record.primary_image" :src="record.primary_image" alt=""/><div>{{record.name}}<small>货号：{{record.offer_id}}</small><small v-if="record.category_name">{{record.category_name}}</small></div></div><span v-else-if="column.key==='price'">{{record.price}} {{record.currency}}</span><span v-else-if="column.key==='current'">{{Number(record.promo_price)>0?record.promo_price:'—'}} {{Number(record.promo_price)>0?record.currency:''}}</span><a-input v-else-if="column.key==='discount'" :value="promoSetting(record).discount" :aria-label="'促销折扣 '+record.offer_id" suffix="%" inputmode="decimal" @update:value="(value:string)=>editPromotion(record,'discount',value)"/><a-input v-else-if="column.key==='action'" :value="promoSetting(record).action_price" :aria-label="'活动价 '+record.offer_id" :suffix="record.currency" inputmode="decimal" @update:value="(value:string)=>editPromotion(record,'action_price',value)"/><a-input-number v-else-if="column.key==='stock'" v-model:value="promoSetting(record).stock" :min="0" :max="999999" :precision="0" :aria-label="'活动库存 '+record.offer_id" style="width:100%"/></template></template>
      </a-table><p>已选择 {{ productIDs.length }} 个商品{{modal==='promotion'?'，将按每件商品的活动价和库存提交':''}}</p></template>
      <template v-if="modal==='carriage'"><p>已选择 {{ selectedRows.length }} 个货件；仓库 {{ target.warehouse_id }}，配送方式 {{ target.delivery_method_id }}。</p><a-form-item label="发运日期" required><a-input v-model:value="form.departure_date" type="date" /></a-form-item><a-form-item label="货位数" required><a-input-number v-model:value="form.containers_count" :min="1" :max="10000" :precision="0" /></a-form-item></template>
      <template v-if="modal==='document'"><a-form-item label="文档类型"><a-select v-model:value="form.document_type" :options="[{value:'act',label:'交接单 PDF'},{value:'labels',label:'容器标签 PDF'}]" /></a-form-item><a v-if="resultURL" :href="resultURL" target="_blank" rel="noopener noreferrer">下载 PDF 文档</a></template>
      <a-checkbox v-if="destructive" v-model:checked="confirmed" style="margin-top:16px">已核对店铺、记录和参数，确认向 Ozon 提交此操作</a-checkbox>
    </a-form></a-spin>
  </a-modal>
</template>

<style scoped>
.promotion-batch{display:flex;flex-direction:column;gap:12px;width:290px}.promotion-batch small{color:#8793a5}.promotion-product{display:flex;gap:10px;align-items:center}.promotion-product img{width:44px;height:54px;object-fit:contain}.promotion-product small{display:block;color:#8793a5;margin-top:4px}
</style>
