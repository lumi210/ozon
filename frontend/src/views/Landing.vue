<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue';
import AppIcon from '../components/AppIcon.vue';
import FeatureGuide from '../components/FeatureGuide.vue';
import MembershipPlans from '../components/MembershipPlans.vue';
import PortalFeedback from '../components/PortalFeedback.vue';
import { router } from '../router';
import { session } from '../api';
import './landing.css';

const menuOpen = ref(false);
const workspacePath = '/dashboard';
const closeMenu = () => { menuOpen.value = false; };
function enterWorkspace(path = workspacePath) {
  closeMenu();
  const current = session();
  void router.push(current?.access_token ? path : { path: '/login', query: { redirect: path } });
}
function onKey(event: KeyboardEvent) {
  if (event.key === 'Escape') closeMenu();
}
onMounted(() => {
  document.title = '大白鹅 ERP｜Ozon 跨境运营工作台';
  document.documentElement.classList.add('landing-document');
  window.addEventListener('keydown', onKey);
  const target = document.getElementById(location.hash.slice(1));
  if (target?.closest('.landing-page')) target.scrollIntoView({ behavior: 'instant' });
});
onUnmounted(() => {
  document.documentElement.classList.remove('landing-document');
  window.removeEventListener('keydown', onKey);
});

const workflow = [
  { number: '01', title: '找出热销商品', description: '从类目看市场需求，用热销榜筛选价格和销量，再把候选 SKU 带入刊登页。', icon: 'search', target: '#research' },
  { number: '02', title: '采集商品，寻找货源', description: '按规则采集商品，框选主图在 1688 找同款，记录采购价和供应商。', icon: 'inventory-2-outline', target: '#sourcing' },
  { number: '03', title: '测算利润，批量刊登', description: '用定价器核算成本，准备俄文文案和变体图片，校验后提交到目标店铺。', icon: 'sell-outline', target: '#publishing' },
  { number: '04', title: '备货发运，处理售后', description: '按货件拆单、批量备货和打印面单，跟进 OGL 交运及退货申请。', icon: 'local-shipping-outline', target: '#fulfillment' },
];
const audiences = [
  { label: '选品人员', title: '比较类目和热销商品', description: '对比近 28 天的市场需求和增长，按店铺定位缩小选品范围。', icon: 'search', target: '/selection/category' },
  { label: '店铺负责人', title: '管理店铺授权与同步', description: '检查各店的授权状态、币种和余额，再安排商品与订单同步。', icon: 'storefront-outline', target: '/shop/list' },
  { label: '发货人员', title: '处理待备货订单', description: '按店铺和状态筛选货件，核对商品数量，批量生成面单。', icon: 'local-shipping-outline', target: '/order/list' },
];
</script>

<template>
  <div class="landing-page">
    <header class="landing-header">
      <a class="landing-brand" href="/" aria-label="大白鹅 ERP 首页" @click.prevent="router.push('/')">
        <span class="brand-mark">鹅</span>
        <span class="brand-wordmark"><strong>大白鹅</strong><small>跨境运营工作台</small></span>
      </a>
      <button class="mobile-menu-toggle" :aria-label="menuOpen ? '关闭导航菜单' : '打开导航菜单'" :aria-expanded="menuOpen" @click="menuOpen = !menuOpen"><span/><span/></button>
      <nav class="landing-nav" :class="{ 'landing-nav-open': menuOpen }" aria-label="门户导航">
        <a href="#workflow" @click="closeMenu">运营流程</a>
        <a href="#capabilities" @click="closeMenu">产品功能</a>
        <a href="#who-its-for" @click="closeMenu">适合谁用</a>
        <a href="#membership" @click="closeMenu">会员套餐</a>
        <a class="mobile-login" href="/login" @click.prevent="closeMenu(); enterWorkspace()">账号登录</a>
      </nav>
      <button class="header-login" @click="enterWorkspace()">进入工作台 <span aria-hidden="true">↗</span></button>
    </header>

    <main>
      <section class="landing-hero" aria-labelledby="hero-title">
        <div class="hero-copy">
          <div class="hero-kicker"><span class="status-pip"/>为 Ozon 卖家打造的中文运营工作台</div>
          <h1 id="hero-title">从选品到发货，<br>管好每家 <span class="hero-highlight">Ozon 店铺</span></h1>
          <p>用热销榜找商品，在 1688 以图找货源。算好利润后，用 AI 准备俄文文案，批量刊登到多家店铺，再集中处理库存、订单和退货。</p>
          <div class="hero-actions">
            <button class="primary-action" @click="enterWorkspace()">进入运营工作台 <span aria-hidden="true">↗</span></button>
            <a class="secondary-action" href="#capabilities">查看产品功能 <span aria-hidden="true">↓</span></a>
          </div>
          <div class="hero-notes"><span><i>✓</i> 多店管理</span><span><i>✓</i> 俄文文案生成</span><span><i>✓</i> 插件批量采集</span></div>
        </div>

        <div class="hero-preview" aria-label="大白鹅运营工作台界面示意">
          <div class="preview-orbit orbit-one"/><div class="preview-orbit orbit-two"/>
          <div class="floating-label floating-top"><span class="floating-icon"><AppIcon name="storefront-outline" :size="17"/></span><span><strong>店铺运营</strong><small>商品与订单集中管理</small></span><span class="floating-dot"/></div>
          <div class="preview-window">
            <div class="preview-topbar"><div class="preview-brand"><span class="mini-brand">鹅</span><b>大白鹅</b></div><span class="preview-store"><i/> 全部店铺</span><span class="preview-user">运</span></div>
            <div class="preview-content">
              <div class="preview-greeting"><div><small>工作台 / 商品</small><strong>全部店铺 · 商品概览</strong></div><span>示例数据</span></div>
              <div class="preview-summary"><div><small>授权店铺</small><strong>3 <b>家</b></strong><i class="summary-line summary-line-blue"/></div><div><small>在线商品</small><strong>1,286 <b>件</b></strong><i class="summary-line summary-line-green"/></div><div><small>待备货</small><strong>42 <b>单</b></strong><i class="summary-line summary-line-orange"/></div></div>
              <div class="preview-module"><div class="preview-module-heading"><span>在线商品</span><small>售价 / 库存</small><span class="mini-filter">RUB</span></div>
                <div v-for="item in [{name:'Спортивная сумка',shop:'旅行用品 · Ozon',tone:'bag',price:'1,290',stock:42},{name:'Органайзер для дома',shop:'家居收纳 · Ozon',tone:'home',price:'860',stock:16},{name:'Ланч-бокс',shop:'厨房用品 · Ozon',tone:'lunch',price:'690',stock:8}]" :key="item.name" class="preview-product">
                  <div class="product-thumb" :class="'thumb-'+item.tone"><svg v-if="item.tone==='bag'" viewBox="0 0 48 48" aria-hidden="true"><path d="M10 18h28l3 21H7l3-21Z"/><path d="M17 19v-5a7 7 0 0 1 14 0v5"/><path d="M17 27h14"/></svg><svg v-else-if="item.tone==='home'" viewBox="0 0 48 48" aria-hidden="true"><path d="M8 21 24 9l16 12v19H8V21Z"/><path d="M19 40V27h10v13M15 23h3m12 0h3"/></svg><svg v-else viewBox="0 0 48 48" aria-hidden="true"><rect x="8" y="18" width="32" height="23" rx="6"/><path d="M7 23h34M18 18v-4h12v4M19 29h10"/></svg></div>
                  <span class="product-name"><strong>{{item.name}}</strong><small>{{item.shop}}</small></span><span class="product-state">₽{{ item.price }} · {{ item.stock }} 件</span>
                </div>
              </div>
              <div class="preview-foot"><span><i/> 店铺已连接</span><span>商品、刊登、履约</span></div>
            </div>
          </div>
          <div class="floating-label floating-bottom"><span class="scan-mark"><AppIcon name="auto-awesome-outline" :size="18"/></span><span><strong>浏览器插件</strong><small>从商品页面整理货源</small></span><span class="label-arrow">↗</span></div>
          <span class="preview-side-note">商品管理 · 界面示意</span>
        </div>
      </section>

      <section id="workflow" class="workflow-section" aria-labelledby="workflow-title">
        <div class="section-heading workflow-heading"><div><span class="section-eyebrow">运营流程</span><h2 id="workflow-title">一件商品，怎样从选品走到发货？</h2></div><p>选择一个环节，查看操作步骤和示例。</p></div>
        <div class="workflow-track"><div class="track-baseline"/>
          <a v-for="step in workflow" :key="step.number" class="workflow-step" :href="step.target">
            <span class="step-node"><AppIcon :name="step.icon" :size="19"/></span><span class="step-number">{{ step.number }}</span><strong>{{ step.title }}</strong><span class="step-description">{{ step.description }}</span><span class="step-link">查看功能示例 <span aria-hidden="true">↓</span></span>
          </a>
        </div>
      </section>

      <FeatureGuide />

      <section class="extension-section" aria-labelledby="extension-title">
        <div class="extension-art" aria-label="浏览器插件连接工作台的示意图"><div class="extension-browser"><div class="browser-chrome"><span/><span/><span/><div>商品详情页 · Ozon</div></div><div class="browser-product"><div class="browser-product-photo"><svg viewBox="0 0 116 116" aria-hidden="true"><path d="M24 42h68l8 58H16l8-58Z"/><path d="M37 44V30a21 21 0 0 1 42 0v14m-42 27h42"/></svg></div><div class="browser-product-info"><b>Спортивная сумка</b><span>旅行商品 · 商品详情</span><small>已识别 · 价格与商品信息</small></div></div><div class="browser-extension-pop"><span class="ext-logo"><AppIcon name="extension-outline" :size="15"/></span><span><b>大白鹅 助手</b><small>商品已加入采集箱</small></span><i>✓</i></div></div><div class="extension-connection"><span/><i/><span/><small>浏览器插件</small></div><div class="extension-workbench"><div class="workbench-mark">鹅</div><small>采集箱</small><strong>整理商品草稿</strong><div class="workbench-lines"><i/><i/><i/></div><span>已同步到工作台</span></div></div>
        <div class="extension-copy"><span class="section-eyebrow">浏览器插件 · 与网页协同</span><h2 id="extension-title">浏览 Ozon 时，<br>直接采集、比价和试算利润。</h2><p>把浏览器插件连接到当前 ERP 账号，在商品详情页查看指标、测算利润，核对目标店铺与售价后再提交刊登任务。</p><div class="extension-benefit"><span><AppIcon name="auto-awesome-outline" :size="18"/></span><div><b>按规则批量采集</b><small>设定品牌、月销量、重量和价格范围，给符合条件的商品打标签，也可自动收藏。</small></div></div><div class="extension-benefit"><span><AppIcon name="fact-check-outline" :size="18"/></span><div><b>识图搜款与跟卖巡查</b><small>上传图片查找相似商品。巡查时每批可选 200 个 SKU，查看商品页可见的卖家和价格。</small></div></div><div class="extension-actions"><button class="primary-action" @click="enterWorkspace('/settings/plugin')">查看插件与安装说明 <span aria-hidden="true">↗</span></button><a class="version-link" href="/downloads/ozon-erp-extension-1.9.39.zip" download="ozon-erp-extension-1.9.39.zip">下载浏览器插件</a></div></div>
      </section>

      <section id="who-its-for" class="audience-section" aria-labelledby="audience-title"><div class="section-heading audience-heading"><div><span class="section-eyebrow">适用场景</span><h2 id="audience-title">按工作分工进入对应工具</h2></div><p>登录后会直接打开所选功能。</p></div><div class="audience-list"><button v-for="item in audiences" :key="item.label" class="audience-row" @click="enterWorkspace(item.target)"><span class="audience-icon"><AppIcon :name="item.icon" :size="21"/></span><span class="audience-name"><small>{{ item.label }}</small><strong>{{ item.title }}</strong></span><span class="audience-description">{{ item.description }}</span><span class="audience-arrow" aria-hidden="true">↗</span></button></div></section>

      <MembershipPlans @choose="enterWorkspace" />

      <section class="closing-section" aria-labelledby="closing-title"><div class="closing-note"><span>为日常经营准备</span><i/>大白鹅跨境运营工作台</div><div class="closing-content"><div><h2 id="closing-title">让每一天的运营，<br>从一个工作台开始。</h2><p>登录账号，回到熟悉的工作流程。</p></div><button class="closing-action" @click="enterWorkspace()">进入运营工作台 <span aria-hidden="true">↗</span></button></div><div class="closing-geometry" aria-hidden="true"><span/><span/><i/></div></section>
    </main>

    <footer id="feedback" class="landing-footer">
      <div class="footer-main">
        <PortalFeedback />
        <div class="footer-contact">
          <a class="landing-brand" href="/" @click.prevent="router.push('/')">
            <span class="brand-mark">鹅</span>
            <span class="brand-wordmark"><strong>大白鹅</strong><small>跨境运营工作台</small></span>
          </a>
          <p>联系方式：<a href="tel:18037395196">18037395196</a></p>
          <nav class="footer-links" aria-label="平台入口">
            <a href="/admin/overview">平台管理</a>
            <a href="/distributor">渠道入口</a>
            <button class="footer-login" @click="enterWorkspace()">工作台登录</button>
          </nav>
        </div>
      </div>
      <div class="footer-bottom"><span>© 大白鹅 ERP · Ozon 跨境运营工作台</span><a href="https://ozon.zunkeglobal.com" rel="noreferrer">ozon.zunkeglobal.com</a></div>
    </footer>
  </div>
</template>
