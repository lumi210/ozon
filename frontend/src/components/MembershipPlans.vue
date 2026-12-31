<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue';
import '@fontsource/mona-sans/latin-800.css';
import AppIcon from './AppIcon.vue';

defineEmits<{ choose: [path: string] }>();

const plans = [
  { id: 'trial', name: '试用会员', audience: '适合新用户体验', price: 0, unit: '', days: 0, shops: 1, listings: '10 个（总量）', folders: 100, devices: 1 },
  { id: 'month', name: '月卡会员', audience: '适合小型商家', price: 199, unit: '月', days: 30, shops: 5, listings: '500 个/天', folders: 1000, devices: 2 },
  { id: 'quarter', name: '季卡会员', audience: '适合成长型商家', price: 499, unit: '季度', days: 90, shops: 10, listings: '1000 个/天', folders: 2000, devices: 5 },
  { id: 'year', name: '年卡会员', audience: '适合企业及大卖家', price: 1699, unit: '年', days: 365, shops: 20, listings: '不限', folders: 3000, devices: 10 },
].map(plan => ({
  ...plan,
  totalPrice: plan.price.toLocaleString('zh-CN'),
  benefits: [
    ['会员有效期', plan.days ? plan.days + ' 天' : '免费体验'],
    ['店铺数量', plan.shops + ' 个'],
    ['上品数量', plan.listings],
    ['收藏夹数量', plan.folders + ' 个'],
    ['下架重上', '支持'],
    ['同时在线设备', plan.devices + ' 台'],
    ['选品功能', plan.price ? '无限使用' : '有限使用'],
  ],
}));

const highlighted = ref<string>();
const grid = ref<HTMLElement>();
let observer: IntersectionObserver | undefined;

onMounted(() => {
  if (!grid.value || !('IntersectionObserver' in window) || matchMedia('(prefers-reduced-motion: reduce)').matches) return;
  observer = new IntersectionObserver(entries => {
    for (const entry of entries) {
      if (!entry.isIntersecting) continue;
      entry.target.classList.add('arrive');
      observer?.unobserve(entry.target);
    }
  });
  for (const card of grid.value.children) observer.observe(card);
});
onUnmounted(() => observer?.disconnect());
</script>

<template>
  <section id="membership" class="membership" aria-labelledby="membership-title">
    <h2 id="membership-title" class="plans-heading">会员套餐与权益</h2>
    <div ref="grid" class="plans-grid">
      <article v-for="plan in plans" :key="plan.id" :class="['plan', plan.id]"
        :aria-labelledby="'tier-' + plan.id">
        <span v-if="plan.id === 'quarter'" class="ribbon recommended">
          <svg width="19" height="19" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
            <path d="M2 7l5.5 3.5L12 4l4.5 6.5L22 7l-2.5 10h-15zM5 18.5h14V21H5z" />
            <circle cx="2" cy="7" r="1.6" />
            <circle cx="12" cy="4" r="1.8" />
            <circle cx="22" cy="7" r="1.6" />
          </svg>
          推荐
        </span>
        <span v-else-if="plan.days" class="ribbon" aria-hidden="true">{{ plan.days }} 天</span>
        <h3 :id="'tier-' + plan.id">{{ plan.name }}</h3>
        <p class="audience">{{ plan.audience }}</p>
        <div v-if="plan.price" class="amount">
          <strong>{{ plan.totalPrice }}</strong>
          <span>元/{{ plan.unit }}</span>
        </div>
        <div v-else class="amount free">免费体验</div>
        <button type="button" class="choose" :aria-label="plan.price ? '开通' + plan.name : '立即体验'"
          @click="$emit('choose', plan.price ? '/vip' : '/dashboard')">
          <span>{{ plan.price ? '开通会员' : '立即体验' }}</span>
          <AppIcon name="arrow-right" :size="17" />
        </button>
        <h4>会员权益</h4>
        <dl @pointerleave="highlighted = undefined">
          <div v-for="[label, value] in plan.benefits" :key="label" :class="{ compared: highlighted === label }"
            @pointerenter="event => { if (event.pointerType === 'mouse') highlighted = label }">
            <dt>{{ label }}</dt>
            <dd><AppIcon v-if="value === '支持'" name="check-circle-outline" :size="16" />{{ value }}</dd>
          </div>
        </dl>
      </article>
    </div>
  </section>
</template>

<style scoped>
.membership {
  --ease: cubic-bezier(.22, 1, .36, 1);
  --plum: #3d3159;
  --body: #625b56;
  max-width: 1260px;
  margin: auto;
  padding: 36px 28px 30px;
  font-family: Inter, 'Noto Sans SC', 'Microsoft YaHei', sans-serif;
  color: #2d2735;
}
.plans-heading {
  margin-bottom: 34px;
  font: 700 clamp(28px, 3vw, 40px)/1.25 'Microsoft YaHei', 'Noto Sans SC', sans-serif;
  letter-spacing: -1px;
  color: #1d2a38;
}
.plans-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: clamp(14px, 1.6vw, 22px);
}
.plan {
  --index: 0;
  --accent: #506eaa;
  --tint: #d1dcf0;
  position: relative;
  overflow: hidden;
  border-radius: 23px;
  padding: 28px clamp(17px, 1.85vw, 24px) 22px;
  border: 1px solid var(--tint);
  background: #fffefa;
  box-shadow: 0 10px 30px #46342110, 0 3px 8px #46342105, inset 0 45px 90px white;
  transition: transform .44s var(--ease), box-shadow .44s var(--ease), border-color .35s;
}
.month { --accent: #217e68; --tint: #bfdfd4; }
.quarter { --accent: #aa5907; --tint: #f1d4ae; }
.year {
  --accent: #8050ad;
  --tint: #d4b9e9;
  background: #f8f4ff;
  box-shadow: 0 12px 36px #69429512, inset -32px 50px 100px -35px #eadcf6;
}
.ribbon {
  position: absolute;
  top: 22px;
  right: -40px;
  width: 154px;
  transform: rotate(45deg);
  color: white;
  font: 600 13px/30px Inter, 'Noto Sans SC', sans-serif;
  text-align: center;
  background: var(--accent);
  box-shadow: 0 5px 14px color-mix(in srgb, var(--accent) 28%, transparent), inset 26px 0 40px #ffffff24;
}
.recommended {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  font-weight: 700;
  background: linear-gradient(100deg, #874007, #b65b06 50%, #853603);
}
.recommended svg { color: #ffe48c; filter: drop-shadow(0 1px 1px #76350080); }
.plan h3 {
  color: var(--accent);
  font: 700 23px/1.35 'Microsoft YaHei', 'Noto Sans SC', sans-serif;
}
.audience { margin-top: 10px; font-size: 15px; color: #766c64; }
.amount {
  margin: 34px 0 25px;
  color: #2b2624;
  display: flex;
  align-items: baseline;
  gap: 6px;
  line-height: 50px;
}
.amount strong { font: 800 40px/50px 'Mona Sans', Inter, sans-serif; letter-spacing: -1.3px; }
.amount span { color: #786d65; font-size: 14px; line-height: 22px; }
.amount.free { font: 700 28px/50px 'Microsoft YaHei', 'Noto Sans SC', sans-serif; }
.plan .choose {
  border: 0;
  width: 100%;
  min-height: 47px;
  display: grid;
  align-items: center;
  justify-items: center;
  border-radius: 30px;
  background: var(--plum);
  color: #ffe7b5;
  font: 700 17px/1.4 'Microsoft YaHei', 'Noto Sans SC', sans-serif;
  box-shadow: 0 8px 16px #39275026, inset 0 1px 1px #ffedbd85;
  transition: background-color .3s, box-shadow .4s, transform .28s var(--ease);
}
.choose > * { grid-area: 1 / 1; transition: transform .37s var(--ease), opacity .2s; }
.choose svg { transform: translateX(33px); opacity: 0; }
.choose:is(:hover, :focus-visible) { background: #504073; box-shadow: 0 9px 20px #37245838; }
.choose:is(:hover, :focus-visible) span { transform: translateX(-10px); }
.choose:is(:hover, :focus-visible) svg { opacity: 1; transform: translateX(40px); }
.choose:active { transform: scale(.97); }
.plan h4 { margin: 23px 0 10px; color: #51473f; font-size: 16px; font-weight: 600; }
.plan dl { margin: 0 -9px; }
.plan dl > div {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 5px 9px;
  gap: 6px;
  font-size: 14px;
  line-height: 22px;
  border-radius: 7px;
  transition: background-color .2s, box-shadow .25s;
}
.plan dt { font-weight: 400; color: var(--body); }
.plan dd {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  color: var(--accent);
  font-weight: 600;
  margin: 0;
}
.compared {
  background: color-mix(in srgb, var(--accent) 10%, transparent);
  box-shadow: inset 3px 0 var(--accent);
}
.compared dt { color: var(--accent); }
@media (min-width: 621px) {
  .plan:nth-child(even) { --index: 1; }
}
@media (min-width: 1000px) {
  .plan:nth-child(3) { --index: 2; }
  .plan:nth-child(4) { --index: 3; }
}
@media (prefers-reduced-motion: no-preference) {
  .plan.arrive { animation: arrive .72s var(--ease) calc(var(--index) * 85ms) backwards; }
  .arrive .ribbon { animation: unfold .62s var(--ease) calc(.18s + var(--index) * 85ms) backwards; }
}
@keyframes arrive {
  from { opacity: 0; transform: translateY(28px) scale(.975); }
}
@keyframes unfold {
  from { transform: rotate(45deg) translateY(-68px); }
}
@media (hover: hover) and (prefers-reduced-motion: no-preference) {
  .plan:is(:hover, :focus-within) {
    border-color: color-mix(in srgb, var(--accent) 45%, var(--tint));
    box-shadow: 0 18px 38px -12px color-mix(in srgb, var(--accent) 25%, transparent);
  }
  .plan:has(.choose:is(:hover, :focus-visible)) { transform: translateY(-5px); }
}
@media (max-width: 999px) {
  .plans-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 20px; }
  .plan { padding: 26px 24px 20px; }
}
@media (max-width: 620px) {
  .membership { padding: 24px 18px; }
  .plans-heading { text-align: center; margin-bottom: 24px; }
  .plans-grid { grid-template-columns: 1fr; }
  .plan { padding: 23px 22px 18px; }
  .amount { margin: 20px 0; }
  .plan h4 { margin-top: 20px; }
}
</style>
