<script setup lang="ts">
import {computed,ref} from 'vue';
import {message} from 'ant-design-vue';
import {sourcingImage} from '../sourcing';
import SourcingDrawer from './SourcingDrawer.vue';
const props=defineProps<{image?:string;title?:string;favoriteId:string|number}>();
const source=computed(()=>sourcingImage(props.image));const sourcingOpen=ref(false);
const help=ref(false),copyError=ref('');
async function copy(){try{await navigator.clipboard.writeText(source.value);copyError.value='';message.success('图片链接已复制');}catch{copyError.value='复制失败，可选中下方链接手动复制';}}
</script>
<template>
 <div v-if="source" class="favorite-source-image">
 <a-popover placement="rightTop" :trigger="['hover','focus']" :mouse-enter-delay="0.2" overlay-class-name="favorite-source-popover"><template #content><div class="source-preview"><img :src="source" :alt="title||'收藏商品大图'" referrerpolicy="no-referrer"/><strong>{{title||'收藏商品'}}</strong><a-button class="source-search-link" @click="sourcingOpen=true">1688 以图找货源</a-button><small>使用这张商品图片搜索相似货源</small></div></template><div class="favorite-source-thumb" tabindex="0" :aria-label="'预览商品图片：'+(title||'收藏商品')"><a-image :src="source" :width="64" :height="76" style="object-fit:contain" :alt="title||'收藏商品图片'" referrerpolicy="no-referrer"/></div></a-popover>
 <button @click="sourcingOpen=true" class="source-badge" :aria-label="'1688以图找货源：'+(title||'收藏商品')" title="用当前图片到1688查找货源">⌕ 找货源</button>
 <button class="source-help" @click="help=true" :aria-label="'搜图帮助：'+(title||'收藏商品')">搜图帮助</button>
 </div><span v-else class="no-source-image">暂无图片</span>
 <a-modal v-model:open="help" title="1688 以图找货源" :footer="null" width="560px"><p>点击“找货源”打开主体框选及搜索抽屉，可自动生成建议区域，并拖动调整。配置1688搜图授权后直接显示接口结果。</p><p>没有搜图授权时，可在抽屉下载框选后的主体图片，通过1688相机入口手动上传。</p><img :src="source" alt="待搜索商品图片" class="source-help-preview" referrerpolicy="no-referrer"/><a-input :value="source" readonly aria-label="搜图原图链接"/><a-alert v-if="copyError" :message="copyError" type="warning" style="margin-top:12px"/><a-space wrap style="margin-top:16px"><a-button @click="help=false;sourcingOpen=true">打开主体搜图</a-button><a :href="source" target="_blank" rel="noopener noreferrer">打开原图 ↗</a><a-button size="small" @click="copy">复制图片链接</a-button></a-space></a-modal>
<SourcingDrawer :open="sourcingOpen" :favorite-id="favoriteId" :title="title" @close="sourcingOpen=false"/>
</template>
<style scoped>
.favorite-source-image{position:relative;width:78px;padding-top:5px}.favorite-source-thumb{display:inline-block;border:1px solid #e9edf4;border-radius:5px;background:#fff;padding:3px;outline-offset:3px}.source-badge{border:0;cursor:pointer;position:absolute;top:0;left:0;z-index:1;background:#ff8a24;color:white;font-size:10px;line-height:18px;padding:0 5px;border-radius:4px;text-decoration:none;white-space:nowrap;box-shadow:0 1px 3px #0002}.source-badge:hover,.source-badge:focus{background:#ed6e07;color:white}.source-help{display:block;border:0;background:transparent;padding:3px 0 0;font-size:10px;color:#8b97a9;cursor:pointer}.source-help:hover{color:#1677ff}.source-preview{width:250px;display:flex;flex-direction:column;gap:9px}.source-preview img{width:250px;height:270px;object-fit:contain;background:#f8f9fc;border-radius:5px}.source-preview strong{max-width:250px;overflow-wrap:anywhere;font-size:12px}.source-preview small{color:#8b97a9;font-size:11px}.source-search-link{display:inline-block;background:#fff3e8;color:#e66d12;border:1px solid #ffd7b2;padding:5px 10px;border-radius:4px;font-size:12px}.source-help-preview{display:block;max-width:100%;height:170px;object-fit:contain;margin:12px auto}.no-source-image{font-size:11px;color:#98a1af}
</style>
