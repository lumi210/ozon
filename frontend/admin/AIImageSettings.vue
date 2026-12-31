<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref } from 'vue';
import { message } from 'ant-design-vue';
import AppIcon from '../src/components/AppIcon.vue';
import { api, type Row } from './api';

defineProps<{ writable: boolean }>();
const busy = ref(true), saving = ref(false), loaded = ref(false), error = ref('');
const snapshot = ref<Row>({});
const protocols=[{value:'auto',label:'自动识别（闪耀模型使用JSON）'},{value:'openai_json',label:'OpenAI 图片编辑 · JSON'},{value:'openai_multipart',label:'OpenAI 图片编辑 · Multipart'},{value:'gemini',label:'Gemini 原生图片接口'},{value:'grok_json',label:'Grok Imagine · JSON'}];
const available=reactive<Row>({image_redraw:[],image_translate:[],refine_goods:[]}),querying=ref('');
const form = reactive({ enabled: false, base_url: 'https://api.openai.com/v1', redraw_model: '',redraw_protocol:'auto', translate_model: '',translate_protocol:'auto',translate_base_url:'',translate_api_key:'',clear_translate_key:false, product_model:'', product_fee:null as number|null, api_key: '', clear_key: false, image_redraw_fee: null as number | null, image_translate_fee: null as number | null, reason: '' });
const status = computed(() => !loaded.value ? '待加载' : snapshot.value.configured ? '配置已就绪' : snapshot.value.enabled ? '等待设置密钥' : '服务已停用');
async function load() {
  busy.value = true; error.value = '';
  try {
    const data = await api('/admin.api.ai_image/config');
    snapshot.value = data;
    Object.assign(form, { enabled: data.enabled, base_url: data.base_url, redraw_model: data.redraw_model ?? data.model ?? '', translate_model: data.translate_model ?? data.model ?? '', product_model:data.product_model||'',product_fee:data.product_fee??null, api_key: '', clear_key: false, image_redraw_fee: data.image_redraw_fee ?? null, image_translate_fee: data.image_translate_fee ?? null, reason: '' });
    Object.assign(form,{redraw_protocol:data.redraw_protocol||'auto',translate_protocol:data.translate_protocol||'auto',translate_base_url:data.translate_base_url||data.base_url,translate_api_key:'',clear_translate_key:false});
    loaded.value = true;
  } catch (e: any) { error.value = e.message; loaded.value = false; }
  finally { busy.value = false; }
}
async function submit() {
  if (!loaded.value || saving.value) return;
  error.value = '';
  if (!form.reason.trim()) { error.value = '请填写修改原因'; return; }
  if (!form.redraw_model.trim() || !form.translate_model.trim()) { error.value = '请分别填写主图重绘模型和图片翻译模型'; return; }
  if(!form.translate_base_url.trim()){error.value='请填写图片翻译 URL';return;}
  if(form.enabled&&(form.clear_translate_key||(!snapshot.value.translate_key_set&&!form.translate_api_key.trim()))){error.value='启用服务前请填写图片翻译 API Key';return;}
  if(form.enabled&&snapshot.value.translate_inherited&&form.translate_base_url.trim().replace(new RegExp('/+$'),'')!==snapshot.value.translate_base_url&&!form.translate_api_key.trim()){error.value='更换图片翻译服务地址时，请填写该服务的 API Key';return;}
  if(form.product_fee!=null&&!form.product_model.trim()){error.value='已设置商品资料费率，请选择商品资料文本模型';return;}
  if(form.product_model.trim()&&(form.product_fee==null||!Number.isSafeInteger(form.product_fee)||form.product_fee<0||form.product_fee>1000000)){error.value='请设置商品资料补全费率（0～1000000整数）';return;}
  if (form.enabled && (form.clear_key || (!snapshot.value.key_set && !form.api_key.trim()))) { error.value = '启用服务前请填写 API 密钥；清除密钥时请先关闭服务'; return; }
  if ([form.image_redraw_fee, form.image_translate_fee].some(n => n == null || !Number.isSafeInteger(n) || n < 0 || n > 1000000)) { error.value = '请填写 0～1000000 的整数费率，0 表示向用户免费提供'; return; }
  saving.value = true;
  try {
    await api('/admin.api.ai_image/config', { ...form, api_key: form.api_key.trim(),translate_api_key:form.translate_api_key.trim(), expected_version: snapshot.value.version }, 'POST');
    form.api_key = '';form.translate_api_key='';
    message.success('图像服务配置已保存，新的任务将使用此配置');
    await load();
  } catch (e: any) { error.value = e.message; }
  finally { saving.value = false; }
}
onMounted(load);
async function loadModels(operation:string){querying.value=operation;error.value='';try{available[operation]=(await api('/admin.api.ai_image/models',{operation})).models.map((id:string)=>({value:id}));message.success('已读取 '+available[operation].length+' 个可用模型，'+(operation==='refine_goods'?'请选择支持Chat Completions的文本模型':'请选择支持图片输出的模型'));}catch(e:any){error.value=e.message;}finally{querying.value='';}}
onUnmounted(() => { form.api_key = '';form.translate_api_key=''; });
</script>

<template>
  <a-spin :spinning="busy">
    <div class="image-settings-layout">
      <section class="panel image-settings-panel">
        <div class="settings-title"><div class="settings-icon"><AppIcon name="auto-awesome-outline"/></div><div><h2>GPT 图像服务</h2><p>为 AI 精铺提供主图重绘与图片文字翻译。</p></div><a-tag :color="snapshot.configured ? 'green' : 'default'">{{ status }}</a-tag></div>
        <a-alert v-if="error" :message="error" type="error" show-icon class="mb"/>
        <a-alert v-if="snapshot.source === 'environment'" message="当前沿用服务器配置。首次保存后，将统一使用后台配置。" type="info" show-icon class="mb"/>
        <a-form layout="vertical" :model="form" @finish="submit">
          <fieldset :disabled="!writable || !loaded || saving || busy">
            <div class="service-toggle"><div><b>启用图像处理</b><p>关闭后暂停接收和执行图像生成，仍可整理商品草稿。</p></div><a-switch v-model:checked="form.enabled" aria-label="启用图像服务" :disabled="!writable || !loaded || saving || busy"/></div>
            <div class="fees-heading"><h3>主图重绘服务</h3><p>独立配置重绘服务的地址、协议、模型及密钥。</p></div>
            <a-form-item label="主图重绘 URL（API 根地址）" required><a-input v-model:value="form.base_url" aria-label="图像服务地址" placeholder="https://big-model.smart-agi.com/v1" :maxlength="500"/><p class="field-hint">填写 API 根地址；闪耀模型支持 https://big-model.smart-agi.com 或带 /v1 的地址。</p></a-form-item>
            <div class="fees-grid"><a-form-item label="主图重绘协议"><a-select v-model:value="form.redraw_protocol" :options="protocols" aria-label="主图重绘协议"/></a-form-item><a-form-item label="主图重绘模型" required><a-auto-complete v-model:value="form.redraw_model" :options="available.image_redraw" aria-label="主图重绘模型" placeholder="填写或选择图片模型"/></a-form-item></div>
            <a-form-item label="主图重绘 API Key"><a-input-password v-model:value="form.api_key" aria-label="图像服务密钥" autocomplete="new-password" :visibility-toggle="false" :disabled="form.clear_key" :placeholder="snapshot.key_set ? '已设置，留空保留重绘密钥' : '填写主图重绘 API Key'" :maxlength="4096"/><div class="key-note"><span>{{snapshot.key_set?'重绘密钥已加密保存':'重绘密钥未设置'}}</span><a-checkbox v-if="snapshot.key_set" v-model:checked="form.clear_key" @change="form.api_key=''">清除重绘密钥</a-checkbox></div></a-form-item>
            <a-button v-if="writable" :loading="querying==='image_redraw'" :disabled="!!querying||saving||busy||!loaded" @click="loadModels('image_redraw')">读取已保存重绘服务的可用模型</a-button>
            <div class="fees-heading"><h3>图片翻译服务</h3><p>图片中译俄 / 中译英使用这里的 URL、模型及 Key，和主图重绘分别保存。</p></div>
            <a-form-item label="图片翻译 URL（API 根地址）" required><a-input v-model:value="form.translate_base_url" aria-label="图片翻译URL" placeholder="https://big-model.smart-agi.com/v1" :maxlength="500"/></a-form-item>
            <div class="fees-grid"><a-form-item label="图片翻译协议"><a-select v-model:value="form.translate_protocol" :options="protocols" aria-label="图片翻译协议"/></a-form-item><a-form-item label="图片翻译模型" required><a-auto-complete v-model:value="form.translate_model" :options="available.image_translate" aria-label="图片翻译模型" placeholder="填写或选择支持图片输出的模型"/></a-form-item></div>
            <a-form-item label="图片翻译 API Key"><a-input-password v-model:value="form.translate_api_key" aria-label="图片翻译API Key" autocomplete="new-password" :visibility-toggle="false" :disabled="form.clear_translate_key" :placeholder="snapshot.translate_key_set?'已设置，留空保留翻译密钥':'填写图片翻译 API Key'" :maxlength="4096"/><div class="key-note"><span>{{snapshot.translate_inherited?'当前兼容旧共用密钥；保存后独立加密保留':snapshot.translate_key_set?'翻译密钥已独立加密保存':'翻译密钥未设置'}}</span><a-checkbox v-if="snapshot.translate_key_set" v-model:checked="form.clear_translate_key" @change="form.translate_api_key=''">清除翻译密钥</a-checkbox></div></a-form-item>
            <a-button v-if="writable" :loading="querying==='image_translate'" :disabled="!!querying||saving||busy||!loaded" @click="loadModels('image_translate')">读取已保存翻译服务的可用模型</a-button>
            <p class="field-hint">模型列表包含账号允许使用的所有模型，图片翻译请选支持图片输出的模型；普通对话模型不会返回翻译后的图片。读取模型只查询配置，不生成图片。</p>
            <div class="fees-heading"><h3>商品资料生成</h3><p>沿用主图重绘的服务地址及密钥，使用独立文本模型。</p></div>
            <div class="fees-grid"><a-form-item label="商品资料模型（标题 / 类目 / 属性）"><a-auto-complete v-model:value="form.product_model" :options="available.refine_goods" aria-label="商品资料模型" placeholder="选择支持 Chat Completions 的文本模型"/><p class="field-hint">共用服务地址和密钥，生成俄文标题、描述并匹配平台类目。</p></a-form-item><a-form-item label="商品资料补全费率"><a-input-number v-model:value="form.product_fee" aria-label="商品资料补全费率" :min="0" :max="1000000" :precision="0" addon-after="毛豆 / 商品"/><p class="field-hint">包括一次商品资料任务的类目识别与文案生成；失败退款。</p></a-form-item></div>
            <a-alert v-if="!form.product_model.trim()" type="warning" message="尚未选择商品资料文本模型：类目、标题、标签及简介生成功能不可用。" show-icon class="mb"/><a-button v-if="writable" :loading="querying==='refine_goods'" :disabled="!!querying||saving||busy||!loaded" @click="loadModels('refine_goods')">读取商品资料服务的可用模型</a-button><p class="field-hint">使用已保存的重绘服务地址和密钥查询。请选择账号有权调用的文本模型；保存后用户页点击重新检查配置。</p><div class="fees-heading"><h3>用户使用费率</h3><p>单位：毛豆 / 张。0 表示免费；服务商仍可能按实际调用计费。</p></div>
            <div class="fees-grid"><a-form-item label="主图重绘" required><a-input-number v-model:value="form.image_redraw_fee" aria-label="主图重绘费率" :min="0" :max="1000000" :precision="0" placeholder="请输入费率" addon-after="毛豆 / 张"/></a-form-item><a-form-item label="图片翻译（中译俄 / 中译英）" required><a-input-number v-model:value="form.image_translate_fee" aria-label="图片翻译费率" :min="0" :max="1000000" :precision="0" placeholder="请输入费率" addon-after="毛豆 / 张"/></a-form-item></div>
            <a-form-item label="修改原因" required><a-textarea v-model:value="form.reason" aria-label="图像配置修改原因" placeholder="简要说明本次调整内容" :maxlength="160" :rows="2"/></a-form-item>
          </fieldset>
          <div class="settings-actions"><span>配置版本 {{ snapshot.version ?? '—' }}</span><a-space><a-button :disabled="saving || busy" @click="load">重新加载</a-button><a-button v-if="writable" type="primary" html-type="submit" :loading="saving" :disabled="!loaded || busy">保存配置</a-button></a-space></div>
        </a-form>
      </section>
      <aside class="settings-aside"><section class="panel"><span class="aside-label">生效方式</span><h3>一次配置，统一使用</h3><p>保存后，API 和任务服务会读取相同配置，无需重启。已经发出的模型请求会继续完成。</p><div class="aside-divider"/><h3>密钥由服务器保管</h3><p>密钥加密存储，读取配置时只返回设置状态，插件和普通用户无法获取密钥。</p><div class="aside-divider"/><h3>按实际任务确认费用</h3><p>插件会展示这里设置的费率。用户确认后提交任务，处理失败会退回冻结费用。</p><p class="verification-note">配置就绪表示字段已设置，实际可用性以模型权限、服务商额度和任务结果为准。</p></section></aside>
    </div>
  </a-spin>
</template>

<style scoped>
.model-note{margin:-8px 0 24px}
.image-settings-layout{display:grid;grid-template-columns:minmax(0,820px) minmax(240px,320px);gap:24px;align-items:start}.image-settings-panel{padding:28px}.settings-title{display:flex;align-items:center;gap:14px;margin-bottom:28px;flex-wrap:wrap}.settings-title h2{margin:0;font-size:18px}.settings-title p{margin:6px 0 0;color:#71717a;font-size:13px}.settings-title .ant-tag{margin-left:auto}.settings-icon{width:46px;height:46px;display:grid;place-items:center;background:#ebf2ff;border-radius:12px;color:#005bff;font-size:24px}.settings-icon svg{width:24px;height:24px}fieldset{border:0;padding:0;margin:0;min-width:0}.service-toggle{display:flex;align-items:center;justify-content:space-between;gap:20px;padding:18px;background:#fafafa;border:1px solid #e4e4e7;border-radius:10px;margin-bottom:24px}.service-toggle b{font-size:14px}.service-toggle p,.field-hint,.fees-heading p{color:#71717a;font-size:12px;line-height:1.7;margin:6px 0 0}.key-note{display:flex;align-items:center;justify-content:space-between;gap:12px;flex-wrap:wrap;color:#71717a;font-size:12px;margin-top:10px}.fees-heading{margin:28px 0 18px;padding-top:24px;border-top:1px solid #e4e4e7}.fees-heading h3,.settings-aside h3{font-size:14px;margin:0}.fees-grid{display:grid;grid-template-columns:1fr 1fr;gap:18px}.fees-grid :deep(.ant-input-number-group-wrapper){width:100%}.settings-actions{padding-top:20px;border-top:1px solid #e4e4e7;display:flex;align-items:center;justify-content:space-between;gap:16px;flex-wrap:wrap}.settings-actions>span{font-size:12px;color:#71717a}.settings-aside .panel{padding:24px}.aside-label{display:block;color:#005bff;font-size:11px;letter-spacing:1px;margin-bottom:18px}.settings-aside p{color:#71717a;font-size:13px;line-height:1.9;margin:10px 0 0}.aside-divider{height:1px;background:#e4e4e7;margin:24px 0}.settings-aside .verification-note{font-size:12px;padding-top:18px;color:#a1a1aa}@media(max-width:1200px){.image-settings-layout{grid-template-columns:minmax(0,1fr)}.settings-aside{max-width:820px}}@media(max-width:600px){.image-settings-panel{padding:18px}.fees-grid{grid-template-columns:1fr;gap:0}.settings-title{gap:10px}.settings-title .ant-tag{margin-left:0}.settings-title p{font-size:12px}}
</style>
