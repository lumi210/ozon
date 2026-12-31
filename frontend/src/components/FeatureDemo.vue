<script setup lang="ts">
import { computed, ref } from 'vue';
import AppIcon from './AppIcon.vue';

const titles = {
  research: '类目分析 · 近 28 天', sourcing: '采集规则预览', publishing: '售价与利润试算',
  catalog: '批量修改库存', fulfillment: '货件履约进度', marketing: '活动折扣预览', operations: '多店销售概览',
};
defineProps<{ topic: keyof typeof titles }>();

const categories = [
  { name: '保温杯', units: 8420, price: 1290, growth: 18.6 },
  { name: '运动水壶', units: 6790, price: 860, growth: 32.4 },
  { name: '咖啡随行杯', units: 5130, price: 1450, growth: 24.8 },
];
const sortBy = ref<'units' | 'growth'>('units');
const ranked = computed(() => [...categories].sort((a, b) => b[sortBy.value] - a[sortBy.value]));
const products = [
  { name: '保温杯 · 雾蓝', sales: 372, stock: 42 },
  { name: '保温杯 · 米白', sales: 183, stock: 16 },
  { name: '保温杯 · 墨绿', sales: 86, stock: 8 },
];
const minSales = ref(100);
const sellPrice = ref(99);
const profit = computed(() => sellPrice.value * .8 - 52);
const stockChange = ref(20);
const discount = ref(15);
const steps = [
  { name: '待备货', icon: 'inventory-2-outline', action: '核对商品与数量', text: '雾蓝款 2 件、米白款 1 件。需要分开发货时，先把每件商品分配到对应包裹，再确认备货。' },
  { name: '待交运', icon: 'receipt-long-outline', action: '下载面单，安排交运', text: '核对面单上的货件号，打印 PDF 并贴单。使用 OGL 时，可将同仓、同配送方式的货件合并发运。' },
  { name: '运输中', icon: 'local-shipping-outline', action: '跟踪物流状态', text: '同步订单查看最新配送进度。遇到配送问题时，按货件核对商品明细，必要时联系买家。' },
  { name: '已送达', icon: 'check-circle-outline', action: '核对签收，跟进售后', text: '核对平台返回的送达状态。收到退货申请后，进入退货申请页查看原因和当前可执行的操作。' },
];
const step = ref(steps[1]!);
const shops = [
  { name: '家居店', orders: 86, sales: 110940, profit: 24406.8 },
  { name: '户外店', orders: 58, sales: 74820, profit: 14964 },
];
const shop = ref('全部店铺');
const totals = computed(() => shops.filter(s => shop.value === '全部店铺' || shop.value === s.name)
  .reduce((sum, s) => ({ orders: sum.orders + s.orders, sales: sum.sales + s.sales, profit: sum.profit + s.profit }),
    { orders: 0, sales: 0, profit: 0 }));
const format = (value: number) => value.toLocaleString('zh-CN', { maximumFractionDigits: 2 });
</script>

<template>
  <div class="demo-stage">
    <section class="demo" :aria-label="titles[topic] + '示例'">
      <header><h4>{{ titles[topic] }}</h4><small>示例数据</small></header>
      <template v-if="topic === 'research'">
        <div class="options" role="group" aria-label="类目排序">
          <button :aria-pressed="sortBy === 'units'" @click="sortBy = 'units'">按订购量</button>
          <button :aria-pressed="sortBy === 'growth'" @click="sortBy = 'growth'">按金额增长率</button>
        </div>
        <table>
          <thead><tr><th>类目</th><th>订购量</th><th>均价</th><th>金额增长</th></tr></thead>
          <TransitionGroup tag="tbody" name="rank">
            <tr v-for="row in ranked" :key="row.name"><th>{{ row.name }}</th><td>{{ format(row.units) }}</td><td>₽{{ format(row.price) }}</td><td class="hit">+{{ row.growth }}%</td></tr>
          </TransitionGroup>
        </table>
        <p class="result" aria-live="polite"><AppIcon name="trending-up" :size="19" />{{ ranked[0]!.name }}{{ sortBy === 'units' ? '的订购量最高' : '的订购金额增长最快' }}</p>
      </template>
      <template v-else-if="topic === 'sourcing'">
        <label>最低月销量 <b>{{ minSales }} 件</b><input type="range" min="50" max="400" step="10" v-model.number="minSales" aria-label="最低月销量" /></label>
        <table>
          <thead><tr><th>商品</th><th>月销量</th><th>规则匹配</th></tr></thead>
          <tbody><tr v-for="item in products" :key="item.name"><th>{{ item.name }}</th><td>{{ item.sales }} 件</td><td :class="{ hit: item.sales >= minSales }">{{ item.sales >= minSales ? '已命中' : '未达标' }}</td></tr></tbody>
        </table>
        <p class="result" aria-live="polite"><AppIcon name="filter-alt-outline" :size="18" />筛出 {{ products.filter(p => p.sales >= minSales).length }} 件商品</p>
      </template>
      <template v-else-if="topic === 'publishing'">
        <label>售价（人民币）<b>¥{{ sellPrice }}</b><input type="range" min="55" max="165" step="1" v-model.number="sellPrice" aria-label="商品售价（人民币）" /></label>
        <dl>
          <div><dt>采购成本</dt><dd>¥32.00</dd></div>
          <div><dt>国内运费与跨境物流</dt><dd>¥20.00</dd></div>
          <div><dt>佣金 15% + 广告费 5%</dt><dd>¥{{ (sellPrice * .2).toFixed(2) }}</dd></div>
        </dl>
        <p class="result" aria-live="polite" :class="{ loss: profit < 0 }">单件预估利润 <strong>¥{{ profit.toFixed(2) }}</strong></p>
      </template>
      <template v-else-if="topic === 'catalog'">
        <div class="options" role="group" aria-label="每款库存调整量">
          <button v-for="amount in [-5, 10, 20]" :key="amount" :aria-pressed="stockChange === amount" @click="stockChange = amount">{{ amount > 0 ? '+' : '' }}{{ amount }} 件</button>
        </div>
        <table>
          <thead><tr><th>主仓 · 商品</th><th>当前库存</th><th>调整后</th></tr></thead>
          <tbody><tr v-for="item in products" :key="item.name"><th>{{ item.name }}</th><td>{{ item.stock }}</td><td class="hit">{{ item.stock + stockChange }}</td></tr></tbody>
        </table>
        <p class="result" aria-live="polite">调整后库存合计 <strong>{{ products.reduce((sum, p) => sum + p.stock + stockChange, 0) }} 件</strong></p>
      </template>
      <template v-else-if="topic === 'fulfillment'">
        <div class="options stages" role="group" aria-label="查看货件状态">
          <button v-for="item in steps" :key="item.name" :aria-pressed="step.name === item.name" @click="step = item">
            <AppIcon :name="item.icon" :size="19" />{{ item.name }}
          </button>
        </div>
        <div :key="step.name" class="shipment" aria-live="polite">
          <small>FBS · 货件 1042-01</small>
          <strong>{{ step.action }}</strong><p>{{ step.text }}</p>
        </div>
      </template>
      <template v-else-if="topic === 'marketing'">
        <label>降价幅度<b>{{ discount }}%</b><input type="range" min="5" max="40" step="5" v-model.number="discount" aria-label="降价幅度" /></label>
        <dl>
          <div><dt>商品原价</dt><dd>₽1,200</dd></div>
          <div><dt>活动最低价</dt><dd>₽900</dd></div>
          <div><dt>活动售价</dt><dd>₽{{ format(1200 - 12 * discount) }}</dd></div>
        </dl>
        <p class="result" aria-live="polite" :class="{ loss: discount > 25 }">
          <AppIcon :name="discount > 25 ? 'info-outline' : 'check-circle-outline'" :size="18" />
          {{ discount > 25 ? '低于最低价，请减小降价幅度' : '符合最低价要求' }}
        </p>
      </template>
      <template v-else>
        <div class="options" role="group" aria-label="选择示例店铺">
          <button v-for="name in ['全部店铺', ...shops.map(s => s.name)]" :key="name" :aria-pressed="shop === name" @click="shop = name">{{ name }}</button>
        </div>
        <dl :key="shop" class="demo-totals" aria-live="polite">
          <div><dt>累计货件</dt><dd>{{ totals.orders }} 件</dd></div>
          <div><dt>累计销售额</dt><dd>₽{{ format(totals.sales) }}</dd></div>
          <div><dt>预估净利润</dt><dd>₽{{ format(totals.profit) }}</dd></div>
        </dl>
        <p class="result"><AppIcon name="bar-chart" :size="19" />按已同步订单汇总 · RUB</p>
      </template>
    </section>
  </div>
</template>

<style scoped>
.demo-stage {
  background: var(--soft);
  padding: clamp(18px, 3.2vw, 44px);
  border-radius: 22px;
  min-width: 0;
}
.demo {
  padding: 23px 25px;
  background: #fff;
  border-radius: 15px;
  box-shadow: 0 12px 28px -14px #1e374128, 0 1px 4px #162d4210;
  color: #23394b;
  font-size: 14px;
  font-variant-numeric: tabular-nums;
}
header, label, dl div, .result { display: flex; align-items: center; justify-content: space-between; gap: 5px; }
h4 { font-size: 17px; font-weight: 600; margin: 0; color: inherit; }
small { font-size: 12px; color: #637486; }
label { flex-wrap: wrap; margin: 22px 0 5px; font-size: 14px; }
label b, .hit, .result { color: var(--accent); font-weight: 600; }
input { width: 100%; margin: 0; height: 32px; accent-color: var(--accent); cursor: pointer; }
input:focus-visible { outline: 2px solid var(--accent); outline-offset: 1px; }
.options { display: flex; gap: 4px; margin: 20px 0 12px; padding: 4px; background: #f3f6f9; border-radius: 10px; }
.options button {
  display: flex;
  align-items: center;
  justify-content: center;
  flex: 1;
  font-weight: 500;
  font-size: 13px;
  color: #4b6276;
  border-radius: 7px;
  min-height: 40px;
  background: transparent;
  border: 0;
  padding: 6px 2px;
  transition: color .2s, background-color .2s, box-shadow .2s;
}
.options button:hover { color: var(--accent); }
.options button[aria-pressed=true] { background: #fff; color: var(--accent); box-shadow: 0 2px 6px #2840541c; font-weight: 600; }
table { width: 100%; border-collapse: collapse; text-align: right; font-size: 13px; }
th, td { padding: 11px 0; font-weight: 500; }
th:first-child { text-align: left; }
thead th { color: #617487; font-weight: 400; font-size: 12px; }
tbody tr, dl div + div { border-top: 1px solid #ebeff2; }
.rank-move { transition: transform .46s cubic-bezier(.22,1,.36,1); }
dl { margin: 0; }
dl div { padding: 13px 0; }
dt { color: #516477; font-weight: 400; }
dd { margin: 0; font-size: 16px; font-weight: 600; }
.result {
  margin-top: 14px;
  min-height: 48px;
  padding: 10px 14px;
  justify-content: flex-start;
  gap: 8px;
  background: color-mix(in srgb, var(--soft) 55%, white);
  font-size: 13px;
  border-radius: 9px;
  transition: background-color .22s, color .22s;
}
.result.loss { color: #b13325; background: #fff2ee; }
.result strong { font-size: 18px; margin-left: auto; }
.stages button { flex-direction: column; gap: 7px; padding-block: 12px; }
.shipment { margin-top: 22px; min-height: 151px; }
.shipment strong { display: block; font-size: 19px; margin: 10px 0; color: var(--accent); }
.shipment p { line-height: 1.85; color: #506374; }
.shipment,.demo-totals { animation: show-detail .36s ease-out; }
@keyframes show-detail { from { opacity: .35; transform: translateY(5px); } }
@media (max-width: 1050px) {
  .demo-stage { padding: 18px; }
  .demo { padding: 20px; }
}
@media (max-width: 480px) {
  .demo-stage { padding: 10px; }
  .demo { font-size: 13px; padding: 16px 12px; }
  .demo h4 { font-size: 15px; }
  table, thead th, .options button, .result { font-size: 12px; }
  .result { padding: 9px; }
  .result strong { font-size: 16px; }
  .shipment { min-height: 164px; }
}
</style>
