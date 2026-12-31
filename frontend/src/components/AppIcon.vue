<script setup lang="ts">
import { Icon } from '@iconify/vue';
import icons from '../icons.json';
import stitchIcons from '../stitch-icons.json';
defineProps<{ name: string; size?: number }>();
const glyphs = { ...icons, ...stitchIcons } as Record<string, any>;
</script>
<template><Icon :icon="glyphs[name] || glyphs['grid-view-outline']" :width="size || 20" :height="size || 20" aria-hidden="true" /></template>
