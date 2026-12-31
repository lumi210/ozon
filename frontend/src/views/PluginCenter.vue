<script setup lang="ts">
import { message } from 'ant-design-vue';
import { pluginState, connectPlugin, disconnectPlugin, pluginRequest } from '../plugin';
async function connect(){if(pluginState.value.connecting)return;try{await connectPlugin();message.success('插件已连接当前账号');}catch(e:any){message.error(e.message);}}
async function disconnect(){try{await disconnectPlugin();message.success('已断开插件');}catch(e:any){message.error(e.message);}}
async function open(){try{await pluginRequest('WORKSPACE');}catch(e:any){message.error(e.message);}}
const features=[
 ['AI 精铺','在 1688、拼多多或 Ozon 商品详情页打开精铺配置，选择店铺、设置各 SKU 售价及包装参数，按张处理主图重绘或中译俄/中译英。需后台配置 GPT 图像服务和费率，生成后预览应用再保存草稿。'],
 ['详情页利润与刊登','商品详情页价格区域下方显示利润计算器和商品指标，使用系统汇率与物流配置测算；一键上架选择自有店铺并核对售价后提交任务，编辑上架打开完整草稿，图片复制受图片站点与浏览器权限限制。'],
 ['采集参数规则','在插件工作台或弹窗进入采集参数设置，配置品牌、销量、价格、重量、转化率与跟卖等条件。按优先级匹配，命中后打标签、设卡片颜色并可自动收藏；缺少受限指标时不采集。'],
 ['商品采集','详情、搜索、分类与店铺列表页：识别当前已加载商品，核对标题、价格、币种后勾选采集；其他网站在插件工作台主动授权，未识别字段可手动补充。'],
 ['识图搜同款','在可见的 Ozon 识图页上传图片，读取结果并勾选采集；批量最多 100 条，结果是否可读取决于站点当前页面。'],
 ['跟卖巡查','每批最多 200 个 SKU；打开可见商品页读取卖家与价格，明细只存插件本地，服务器接收统计摘要。'],
 ['店铺 Cookie 授权','选择店铺和当前卖家标签页后主动授权读取；只上传到本系统，由后端加密保存，上传后仍需校验。'],
 ['卖家填表辅助','读取 ERP Cookie 通道刊登任务，辅助填写文本、价格、尺寸；类目与图片需人工处理，核对后手动提交并回报结果。'],
 ['投诉辅助与诊断','打开商品页人工核对投诉依据，可安排次日 10:00 提醒；支持暂停任务和导出脱敏日志。'],
 ['商品透视','在 Ozon / Lotmi「我的商品销售」开启分析记录，按平台当前周期加载表格，无需强制选择自定义日期。右下角显示已记录件数及漏斗覆盖后，到 ERP 同步。皇冠指标以卖家账号权限为准。'],
];
</script>
<template>
 <div><div class="page-heading"><div><h1>浏览器插件</h1><p>连接浏览器中的商品页面与 ERP 工作台</p></div><a-tag :color="pluginState.sessionSent?'green':pluginState.installed?'blue':'default'">{{pluginState.sessionSent?'当前账号已连接':pluginState.installed?'插件已安装':'尚未检测到插件'}}</a-tag></div>
 <a-card title="大白鹅 助手 · 自研适配版" style="margin-bottom:20px"><a-space wrap><a-button type="primary" :loading="pluginState.connecting" :disabled="!pluginState.installed" @click="connect">{{pluginState.connecting?'正在连接…':'连接当前账号'}}</a-button><a-button :disabled="!pluginState.sessionSent" @click="open">打开插件工作台</a-button><a-button :disabled="!pluginState.sessionSent" @click="disconnect">断开连接</a-button><a-button href="/downloads/ozon-erp-extension-1.9.39.zip">下载插件 1.9.39</a-button></a-space><p style="margin-top:16px;color:#66758c">检测版本：{{pluginState.version||'—'}}。请保持这个 ERP 标签页打开；插件每次操作领取一次性授权，不保存登录令牌。未安装扩展时，此页面仍可查看安装说明。</p></a-card>
 <a-card title="首次安装" style="margin-bottom:20px"><ol style="line-height:2.2"><li>下载插件 ZIP 并解压到固定目录，或直接使用项目中的 extension 目录。</li><li>打开 Chrome 的 chrome://extensions 或 Edge 的 edge://extensions，启用开发者模式。</li><li>点击「加载已解压的扩展程序」，选择含 manifest.json 的 extension 目录。</li><li>刷新本页并点击「连接当前账号」，再打开插件工作台选择功能。</li></ol><a-alert message="插件默认连接 https://ozon.zunkeglobal.com。旧版用户请下载 1.9.39，在扩展管理页重新加载插件并刷新本页；其他域名可在插件「连接设置」中授权。支持 seller.lotmi.cn 新卖家后台，分析请求使用 api.seller.lotmi.cn；升级时允许新站点访问权限，并在同一浏览器保留已登录后台。升级后刷新 ERP 和卖家后台，商品透视请重新开启分析记录，同公司支持多个后台页，不同公司在插件中选择数据来源；1688和拼多多商品详情可点击页面浮动面板的「采集商品」保存到采集箱，采集箱可按来源平台筛选，并能兼容页面已打开的拼多多标签；如拼多多仍未显示，请在扩展详情中允许访问 mobile.yangkeduo.com 并刷新该标签页。可视商品会读取详情及月度选品分析，无权限会明确提示。插件图标中可开启商品页信息增强，在商品卡片下方展示信息、规则标签与采集按钮；关闭后恢复原页面。支持任意含商品的普通网页；其他网站先在工作台授权读取。站点登录、验证码、页面改版和卖家权限均需要在真实账号下验证。" type="info" show-icon/></a-card>
 <a-row :gutter="[16,16]"><a-col v-for="[title,description] in features" :key="title" :xs="24" :lg="12"><a-card :title="title" style="height:100%"><p style="margin:0;line-height:1.8;color:#53657c">{{description}}</p></a-card></a-col></a-row>
 </div>
</template>



