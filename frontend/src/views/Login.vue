<script setup lang="ts">
import { reactive, ref } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { useWorkspace } from '../store';
import AppIcon from '../components/AppIcon.vue';
import { isChunkLoadError, recoverRelease } from '../release-recovery';
const store = useWorkspace(), router = useRouter(), route = useRoute();
const form = reactive({ account: '', password: '' }), busy = ref(false), error = ref('');
async function submit() { busy.value = true; error.value = ''; try { await store.login(form.account, form.password); form.password = ''; const redirect = String(route.query.redirect || '/dashboard'); await router.replace(redirect.startsWith('/') && !redirect.startsWith('//') ? redirect : '/dashboard'); } catch (e: any) { if(isChunkLoadError(e)){if(!recoverRelease(e,'/dashboard'))error.value='工作台文件加载失败，请刷新页面后重试；无需清除浏览器数据。';}else error.value = e.message; } finally { busy.value = false; } }
</script>
<template>
  <div class="login-page">
    <section class="login-story">
      <div class="brand"><span class="brand-mark">鹅</span><strong>大白鹅</strong></div>
      <div class="login-copy"><h1>把 Ozon 店铺搬进一个中文工作台</h1><p>多店铺商品管理、AI 俄文文案与订单履约，<br>在一个工作台里安排日常运营。</p>
      <div v-for="item in [['auto-awesome-outline','AI 俄文精铺','编辑标题、描述与类目属性，核对后再刊登'],['local-shipping-outline','订单履约打单','FBS / rFBS 订单、批量面单与 OGL 组包'],['verified-user-outline','多店协同运营','店铺、商品与任务统一管理']]" :key="item[1]" class="login-feature"><AppIcon :name="item[0]!" :size="25"/><div><strong>{{ item[1] }}</strong><span>{{ item[2] }}</span></div></div><div class="login-trust"><AppIcon name="inventory-2-outline" :size="22"/><span>从连接店铺开始<br>同步商品与订单，让每一次操作都有记录。</span></div></div>
      <p class="login-copyright">© 2026 大白鹅 跨境运营工作台</p>
    </section>
    <main class="login-main"><div class="login-form"><h2>欢迎回来</h2><p>使用已开通的运营账号登录</p><div class="login-tab"><span>密码登录</span></div>
      <a-alert v-if="error" :message="error" type="error" show-icon style="margin-bottom:20px" />
      <a-alert v-if="error.includes('设备数量已达上限')" message="请在原来已登录的浏览器中打开「会员 → 设备管理」，移除不再使用的设备。若所有设备均无法登录，请联系管理员申请移除，并由另一位管理员复核。清除浏览器数据或使用无痕窗口会登记为新设备。" type="info" show-icon style="margin-bottom:20px" />
      <a-form :model="form" layout="vertical" @finish="submit"><a-form-item label="手机号 / 邮箱"><a-input v-model:value="form.account" aria-label="手机号 / 邮箱" autocomplete="username" size="large" required placeholder="请输入账号" /></a-form-item><a-form-item label="登录密码"><a-input-password v-model:value="form.password" aria-label="登录密码" autocomplete="current-password" size="large" required placeholder="请输入登录密码" /></a-form-item><p class="login-hint">登录状态在当前浏览器会话内保留</p><a-button type="primary" size="large" html-type="submit" block :loading="busy">立即登录</a-button></a-form>
      <div class="login-foot">统一工作台 · 店铺 / 商品 / 订单 / 任务</div>
    </div></main>
  </div>
</template>
