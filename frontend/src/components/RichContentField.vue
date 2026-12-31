<script setup lang="ts">
import {computed,ref} from 'vue';
import RichContentEditor from './RichContentEditor.vue';
const props=defineProps<{value?:string}>();const emit=defineEmits<{'update:value':[string]}>();const open=ref(false),advanced=ref(false);
const count=computed(()=>{try{return JSON.parse(props.value||'{}').content?.length||0;}catch{return null;}});
</script>
<template><div class="rich-field"><div class="rich-field-actions"><a-button type="primary" @click="open=true">{{value?'编辑图文富内容':'创建图文富内容'}}</a-button><span>{{count===null?'现有 JSON 待校验':count?'已设置 '+count+' 个模块':'选择模板、上传图片，无需手写 JSON'}}</span></div><a-button type="link" size="small" @click="advanced=!advanced">{{advanced?'收起 JSON':'查看 / 编辑 JSON'}}</a-button><a-textarea v-if="advanced" :value="value" :rows="5" placeholder="平台富内容 JSON" @update:value="(v:string)=>emit('update:value',v)"/><RichContentEditor v-model:open="open" :value="value" @save="(v:string)=>emit('update:value',v)"/></div></template>
<style scoped>.rich-field{border:1px solid #e5e9f2;border-radius:7px;padding:12px;background:#fbfcff}.rich-field-actions{display:flex;flex-wrap:wrap;gap:12px;align-items:center}.rich-field-actions span{font-size:12px;color:#8a96aa}.rich-field :deep(textarea){margin-top:8px;font-family:monospace}</style>
