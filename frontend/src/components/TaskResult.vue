<script setup lang="ts">
import { ref, watch, onBeforeUnmount, computed } from 'vue';
import { api, type RecordData } from '../api';
import { statusText } from '../pages';
import { safeURL } from '../workflows';
import { useWorkspace } from '../store';
const props = defineProps<{ taskId?: string }>();
const emit = defineEmits<{ close: []; changed: [] }>();
const task = ref<RecordData>({}), error = ref(''), busy = ref(false), mutating = ref(false);
const store = useWorkspace();
const canWrite = computed(() => store.user?.permissions?.includes('task:write') === true);
let timer: ReturnType<typeof setTimeout> | undefined, generation = 0;
const active = computed(() => ['queued', 'running'].includes(task.value.status));
async function load() {
  const id = props.taskId, current = generation;
  if (!id || busy.value) return;
  clearTimeout(timer);
  busy.value = true; error.value = '';
  try { const result = await api('/api.async_task/batch_status', { task_id: id }); if (current !== generation) return; const previous = task.value.status; task.value = result; if (previous !== result.status && !active.value) emit('changed'); }
  catch (e: any) { if (current === generation) error.value = e.message; }
  finally { if (current === generation) { busy.value = false; if (active.value) timer = setTimeout(load, 5000); } }
}
async function action(name: string) {
  if (!canWrite.value || mutating.value) return;
  mutating.value = true; error.value = '';
  try { await api('/api.async_task/' + name, { task_id: props.taskId }, 'POST'); clearTimeout(timer); await load(); emit('changed'); }
  catch (e: any) { error.value = e.message; }
  finally { mutating.value = false; }
}
watch(() => props.taskId, () => { generation++; clearTimeout(timer); busy.value = false; task.value = {}; if (props.taskId) load(); }, { immediate: true });
onBeforeUnmount(() => { generation++; clearTimeout(timer); });
</script>
<template>
  <a-drawer :open="!!taskId" title="任务执行结果" width="min(640px,100vw)" @close="emit('close')">
    <a-alert v-if="error" :message="error" type="error" show-icon style="margin-bottom:16px" />
    <a-spin :spinning="busy"><p class="muted">{{ taskId }}</p><a-progress :percent="Number(task.progress || 0)" :status="task.status === 'failed' ? 'exception' : undefined" />
      <a-descriptions :column="2" bordered size="small"><a-descriptions-item label="状态">{{ statusText[task.status] || '正在读取' }}</a-descriptions-item><a-descriptions-item label="总数">{{ task.total ?? '—' }}</a-descriptions-item><a-descriptions-item label="成功">{{ task.success ?? 0 }}</a-descriptions-item><a-descriptions-item label="失败">{{ task.failed ?? 0 }}</a-descriptions-item></a-descriptions>
      <p v-if="active" style="margin:16px 0">任务每 5 秒更新。可以关闭此面板，稍后在任务中心查看。</p>
      <a-alert v-for="(waiting, index) in task.waiting || []" :key="'waiting-' + index" type="info" :message="'目标 ' + waiting.target_id + '：' + waiting.msg" style="margin-top:12px" />
      <a-alert v-for="(warning, index) in task.warnings || []" :key="'warning-' + index" type="warning" :message="'目标 ' + warning.target_id + '：' + warning.msg" style="margin-top:12px" />
      <a-alert v-for="(failure, index) in task.errors || []" :key="index" type="error" :message="'目标 ' + failure.target_id + '：' + failure.msg" style="margin-top:12px" />
      <a v-if="safeURL(task.result_url)" :href="safeURL(task.result_url)" target="_blank" rel="noopener noreferrer" class="download-result">下载任务结果</a>
      <div v-for="(file, index) in task.files || []" :key="index"><a v-if="safeURL(file.url)" :href="safeURL(file.url)" target="_blank" rel="noopener noreferrer" class="download-result">下载面单 {{ Number(index) + 1 }}</a></div>
      <div v-for="(image, index) in task.images || []" :key="index"><a v-if="safeURL(image.url)" :href="safeURL(image.url)" target="_blank" rel="noopener noreferrer">下载图片 {{ Number(index) + 1 }}</a></div>
    </a-spin>
    <a-space style="margin-top:20px"><a-button @click="load" :loading="busy">刷新结果</a-button><a-popconfirm v-if="active && canWrite" title="取消后续处理？已提交平台的操作仍可能完成。" @confirm="action('cancel')"><a-button danger :loading="mutating">取消任务</a-button></a-popconfirm><a-button v-if="canWrite && ['partial','failed'].includes(task.status)" @click="action('retry')" :loading="mutating">重试失败项</a-button></a-space>
  </a-drawer>
</template>
