<script setup lang="ts">
import type { OzonText } from '../ozon-localization';
withDefaults(defineProps<{ value: OzonText; expandable?: boolean }>(), { expandable: false });
</script>
<template>
  <span v-if="expandable" class="ozon-localized-text">
    <span>{{value.text}}</span>
    <details v-if="value.original" class="ozon-original"><summary>查看平台原文</summary><span>{{value.original}}</span></details>
  </span>
  <a-tooltip v-else-if="value.original" :title="'平台原文：'+value.original"><span>{{value.text}}</span></a-tooltip>
  <span v-else>{{value.text}}</span>
</template>
<style scoped>
.ozon-localized-text,.ozon-original{overflow-wrap:anywhere;white-space:normal}
.ozon-original{margin-top:4px;color:var(--ui-secondary,#6b7280);font-size:12px}
.ozon-original summary{cursor:pointer;color:var(--ui-primary,#1677ff)}
</style>
