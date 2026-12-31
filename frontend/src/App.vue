<script setup lang="ts">
import zhCN from 'ant-design-vue/es/locale/zh_CN';
import { stitchTheme } from './ui-theme';
</script>
<template><a-config-provider :locale="zhCN" :theme="stitchTheme"><router-view /></a-config-provider></template>
