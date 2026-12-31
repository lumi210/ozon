<script setup lang="ts">
import { ref } from 'vue';
import { api } from '../api';
import AppIcon from './AppIcon.vue';

const content = ref('');
const contact = ref('');
const sending = ref(false);
const sent = ref(false);
const error = ref('');

async function submit() {
  if (sending.value || !content.value.trim()) return;
  sending.value = true;
  error.value = '';
  try {
    await api('/api.feedback/submit', { content: content.value.trim(), contact: contact.value.trim() }, 'POST');
    content.value = '';
    contact.value = '';
    sent.value = true;
  } catch (e) {
    error.value = e instanceof Error && 'detail' in e ? e.message : '暂时无法确认提交结果，请稍后再试。';
  } finally {
    sending.value = false;
  }
}
</script>

<template>
  <form class="feedback-form" aria-labelledby="feedback-title" @submit.prevent="submit" @input="sent = false; error = ''">
    <div class="feedback-heading">
      <h2 id="feedback-title"><label for="feedback-content">意见及建议</label></h2>
      <span role="status">
        <template v-if="sent"><AppIcon name="check-circle-outline" :size="16" />已收到，感谢您的建议！</template>
      </span>
    </div>
    <div class="feedback-message">
      <textarea id="feedback-content" v-model="content" rows="3" maxlength="1000" required :disabled="sending"
        placeholder="您遇到了什么问题，或希望我们改进哪些功能？" />
      <span aria-hidden="true">{{ content.length }} / 1000</span>
    </div>
    <div class="feedback-actions">
      <input v-model="contact" aria-label="您的联系方式（选填）" placeholder="您的手机、微信或邮箱（选填）" maxlength="120" :disabled="sending" />
      <button type="submit" :disabled="sending || !content.trim()">
        {{ sending ? '提交中…' : '提交建议' }}
      </button>
    </div>
    <p v-if="error" role="alert">{{ error }}</p>
  </form>
</template>

<style scoped>
.feedback-form { display: grid; gap: 12px; min-width: 0; }
.feedback-heading, .feedback-actions { display: flex; align-items: center; gap: 12px; }
.feedback-heading { justify-content: space-between; flex-wrap: wrap; gap: 6px; }
.feedback-heading h2 { margin: 0; font-size: 19px; line-height: 1.4; font-weight: 700; }
.feedback-heading span { display: inline-flex; align-items: center; gap: 5px; color: #11765b; font-size: 13px; }
.feedback-message { position: relative; }
.feedback-form textarea, .feedback-form input {
  width: 100%;
  min-width: 0;
  display: block;
  border: 1px solid #d6e0e9;
  background: white;
  border-radius: 12px;
  padding: 11px 14px;
  color: var(--ink);
  font: inherit;
  font-size: 14px;
  line-height: 1.6;
  transition: border-color .2s, box-shadow .2s;
}
.feedback-form textarea { resize: vertical; min-height: 96px; padding-bottom: 25px; }
.feedback-form :is(textarea, input):focus {
  outline: none;
  border-color: var(--blue);
  box-shadow: 0 0 0 3px #0e63ce14;
}
.feedback-form :is(textarea, input)::placeholder { color: #728294; }
.feedback-message span { position: absolute; right: 17px; bottom: 8px; font-size: 12px; color: #697888; pointer-events: none; }
.feedback-actions button {
  flex: none;
  min-height: 46px;
  border: 0;
  border-radius: 12px;
  padding: 0 26px;
  color: white;
  font-size: 14px;
  font-weight: 600;
  background: var(--blue);
  transition: background-color .2s, transform .2s;
}
.feedback-actions button:hover:enabled { background: #0956b9; transform: translateY(-1px); }
.feedback-actions button:disabled { background: #536f90; cursor: default; }
.feedback-form p { color: #aa352d; font-size: 13px; margin: 0; }
@media (max-width: 520px) {
  .feedback-actions { flex-direction: column; align-items: stretch; }
  .feedback-form textarea, .feedback-form input { font-size: 16px; }
}
</style>
