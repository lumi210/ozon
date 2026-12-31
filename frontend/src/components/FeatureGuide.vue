<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue';
import AppIcon from './AppIcon.vue';
import FeatureDemo from './FeatureDemo.vue';

const groups = [
  {
    id: 'research', name: '选品分析', icon: 'trending-up', tone: 'blue',
    title: '先看类目需求，再挑具体商品',
    tools: [
      ['类目分析', '按三级类目逐层查看近 28 天的订购量、均价和销售额增幅，比较不同市场的需求。'],
      ['榜单选品', '按品牌、价格、月销量和加购率筛选热销商品，跨页勾选后带入刊登页。'],
      ['商品透视', '通过插件同步本店商品数据，按 SKU 对比曝光、访问、加购和下单转化，导出 CSV。'],
    ],
  },
  {
    id: 'sourcing', name: '采集找货', icon: 'search', tone: 'green',
    title: '收集候选商品，对比采购成本',
    tools: [
      ['货源采集箱', '用插件读取商品详情和列表页，核对标题、图片与原币种价格。按规则标签查找商品，继续编辑草稿。'],
      ['收藏夹找同款', '框选商品图片的主体，接入 1688 搜图服务后，比较供应商、起订量和报价，也可下载裁图自行搜款。'],
      ['货源库', '按货号记录供应商、采购价、货源链接和包裹重量，后续调价时有据可查。'],
      ['采购订单', '查询已关联货件的采购记录，核对采购金额与物流状态。'],
    ],
  },
  {
    id: 'publishing', name: '定价刊登', icon: 'edit-outline', tone: 'amber',
    title: '算好利润，再把商品发到多家店',
    tools: [
      ['Ozon 定价器', '计入采购价、包裹尺寸、物流、佣金和广告费，按目标利润测算售价，也能从实际售价反算利润。'],
      ['SKU 批量刊登', '粘贴 SKU 或导入 CSV、TXT，每次最多 300 件。逐行校验，核对店铺币种和售价后再提交。'],
      ['AI 文案与多变体', '在「手动创建」中确认毛豆费用后生成俄文标题和描述，设置颜色、尺码、变体图片、水印与图文详情。'],
      ['上架记录', '按店铺和货号核对刊登状态，找到失败的商品并查看具体原因。'],
    ],
  },
  {
    id: 'catalog', name: '商品库存', icon: 'inventory-2-outline', tone: 'violet',
    title: '跨店查商品，按仓库改库存',
    tools: [
      ['在线商品', '按店铺、货号、SKU、重量或销售状态筛选。同步最新资料，编辑图片、属性与货源链接。'],
      ['批量改价与改库存', '按统一售价、倍数或增减金额预览改价结果。选择同一店铺的仓库，统一设置库存或增减数量。'],
      ['商品维护', '批量修复图片、归档或取消归档。将销售中的 SKU 加入插件跟卖巡查，核对可见卖家及其报价。'],
    ],
  },
  {
    id: 'fulfillment', name: '订单售后', icon: 'local-shipping-outline', tone: 'blue',
    title: '从待备货到退货，按货件跟进',
    tools: [
      ['FBS / rFBS 履约', '同步订单，按 SKU 拆分包裹、批量备货，生成并下载每个货件的 PDF 面单。需要确认细节时可联系买家。'],
      ['OGL 组包', '从订单页勾选同店、同仓、同配送方式的待交运货件，创建发运单，再到组包页下载交接单和容器标签。'],
      ['退货申请', '核对退货原因，按平台当前允许的操作处理申请，填写拒绝说明或部分补偿金额。'],
      ['FBP 订单', '单独同步、查询和导出平台配送订单，核对货件状态与金额。'],
    ],
  },
  {
    id: 'marketing', name: '促销广告', icon: 'campaign-outline', tone: 'amber',
    title: '核对活动价，管好投放预算',
    tools: [
      ['促销报名', '同步 Ozon 活动，核对报名时间和参与资格。按商品设置活动价和库存，批量应用折扣后再检查最低价。'],
      ['广告管理', '通过 Performance 单独授权后，同步或新建推广活动，设置周预算，按需要启动或暂停投放。'],
      ['手动出价', '在手动出价活动中添加或移除 SKU，以卢布调整每次点击出价。'],
    ],
  },
  {
    id: 'operations', name: '多店经营', icon: 'dashboard-outline', tone: 'green',
    title: '对比各店业绩，跟进未完成的任务',
    tools: [
      ['店铺管理', '连接 Ozon 店铺，检查 API 授权状态、结算币种和余额，选择要同步商品与订单的店铺。'],
      ['店铺分组', '按业务或团队给店铺分组，为不同组设置默认库存。'],
      ['运营大盘', '按店铺和原币种查看货件数、销售额与预估净利润，比较订单趋势及销售额排名前五的店铺。'],
      ['任务中心', '跟进同步、改价、刊登和导出进度，查看每个失败项的原因，选择重试或下载结果文件。'],
    ],
  },
] as const;

const active = ref<string>(groups[0].id);
const list = ref<HTMLElement>();
let watcher: IntersectionObserver | undefined;
onMounted(() => {
  if (!list.value || !('IntersectionObserver' in window)) return;
  watcher = new IntersectionObserver(entries => {
    for (const entry of entries) {
      if (entry.isIntersecting) active.value = entry.target.id;
    }
  }, { rootMargin: '-15% 0px -65% 0px' });
  for (const group of list.value.children) watcher.observe(group);
});
onUnmounted(() => watcher?.disconnect());
</script>

<template>
  <section id="capabilities" class="feature-guide" aria-labelledby="capabilities-title">
    <div class="guide-inner">
      <header class="guide-heading">
        <span class="section-eyebrow">大白鹅 ERP · 产品功能</span>
        <h2 id="capabilities-title">Ozon 店铺的日常运营</h2>
      </header>
      <nav aria-label="产品功能目录" class="guide-nav">
        <a v-for="group in groups" :key="group.id" :href="'#' + group.id"
          :aria-current="active === group.id ? 'location' : undefined">
          <AppIcon :name="group.icon" :size="18" />{{ group.name }}
        </a>
      </nav>
      <div ref="list">
        <article v-for="(group, index) in groups" :id="group.id" :key="group.id"
          :class="['feature-row', group.tone]" :aria-labelledby="group.id + '-title'">
          <div class="feature-text">
            <div class="feature-label"><AppIcon :name="group.icon" :size="18" />0{{ index + 1 }} · {{ group.name }}</div>
            <h3 :id="group.id + '-title'">{{ group.title }}</h3>
            <dl class="feature-details">
              <div v-for="[name, detail] in group.tools" :key="name">
                <dt>{{ name }}</dt>
                <dd>{{ detail }}</dd>
              </div>
            </dl>
          </div>
          <FeatureDemo :topic="group.id" />
        </article>
      </div>
    </div>
  </section>
</template>

<style scoped>
.feature-guide {
  background: #f0f5f9;
  font-family: Inter, 'Noto Sans SC', 'Microsoft YaHei', sans-serif;
}
.guide-inner { max-width: 1260px; margin: auto; padding: 84px 28px 32px; }
.guide-heading h2 {
  font: 700 clamp(29px, 3.6vw, 44px)/1.25 'Microsoft YaHei', 'Noto Sans SC', sans-serif;
  letter-spacing: -1px;
  margin: 12px 0 27px;
  color: #1b2e41;
}
.guide-nav {
  position: sticky;
  top: 0;
  z-index: 5;
  display: grid;
  grid-template-columns: repeat(7, minmax(0, 1fr));
  gap: 4px;
  padding: 10px 0;
  background: #f0f5f9f7;
  border-bottom: 1px solid #d5e0e9;
}
.guide-nav a {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  min-height: 46px;
  color: #465d70;
  border-radius: 10px;
  font-size: 15px;
  font-weight: 600;
  transition: background-color .25s, color .25s;
}
.guide-nav a:hover { background: #e3edf6; color: var(--blue); }
.guide-nav a[aria-current], .guide-nav a[aria-current]:hover { color: white; background: var(--blue); }
.feature-row {
  scroll-margin-top: 68px;
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1.04fr);
  align-items: center;
  gap: clamp(32px, 6vw, 88px);
  padding-block: 60px;
  border-bottom: 1px solid #d7e3eb;
  --accent: #135fc6;
  --soft: #dcebf9;
}
.feature-row:last-child { border: 0; }
.green { --accent: #117861; --soft: #dbefe9; }
.amber { --accent: #a95615; --soft: #f8e9d7; }
.violet { --accent: #7154b3; --soft: #eae5f8; }
.feature-label { display: flex; align-items: center; gap: 8px; color: var(--accent); font-size: 14px; font-weight: 600; }
.feature-text h3 {
  margin: 15px 0 14px;
  font: 700 clamp(23px, 2.18vw, 31px)/1.4 'Microsoft YaHei', 'Noto Sans SC', sans-serif;
  color: #162b3d;
  text-wrap: balance;
  letter-spacing: -.6px;
}
.feature-details { margin: 0; }
.feature-details > div { padding: 10px 0; }
.feature-details dt { color: #24394d; font-size: 16px; font-weight: 600; line-height: 1.55; }
.feature-details dd { margin: 4px 0 0; color: #53687b; font-size: 14px; line-height: 1.75; }
@media (max-width: 960px) {
  .guide-nav a { font-size: 13px; gap: 4px; }
  .feature-row { gap: 32px; }
}
@media (max-width: 840px) {
  .guide-inner { max-width: 690px; padding: 60px 20px 10px; }
  .feature-row { grid-template-columns: minmax(0, 1fr); padding-block: 40px; gap: 20px; }
  .guide-nav { grid-template-columns: repeat(4,minmax(0,1fr)); padding-block: 6px; }
  .guide-nav a { min-height: 40px; }
  .feature-row { scroll-margin-top: 96px; }
}
@media (max-width: 495px) {
  .guide-nav a { font-size: 12px; }
  .guide-nav svg { display: none; }
}
@media (max-height: 480px) {
  .guide-nav { position: static; }
  .feature-row { scroll-margin-top: 0; }
}
</style>
