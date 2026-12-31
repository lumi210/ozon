# 14 UI 功能说明（供 Stitch 生成界面使用）

> 用途：把 `01-产品规格` / `03-前端开发规范` / `06-API接口清单` 翻译成**可直接喂给 Google Stitch 的界面需求**。
> 读法：§2 全局规范是所有页面的共同前提；§4/§5 每页给「布局 / 组件 / 字段 / 操作 / 状态 / Prompt」。
> 生成建议：**先喂 §2 生成全局壳（U-06）**，再一页一条 Prompt 生成，最后统一 design system；生成的是静态稿，交互按每页「操作」段落标注即可。

---

## 1. 产品与角色

**一句话**：Ozon / Wildberries 跨境卖家的中文运营工作台 —— 授权店铺后，把平台商品、订单、广告、促销、退货、消息搬进一套界面，并叠加「货源采集 → AI 俄文 Listing → 批量上架 → 履约 → 采购闭环」。

| 角色 | 能看到的界面 | 说明 |
|---|---|---|
| 游客 | 登录/注册/找回、公开定价页 `/calculate` | 免登录，只有定价器与公开配置 |
| 租户主账号 | 全部业务页 | 受 VIP 套餐与毛豆余额约束（功能置灰 + 引导购买） |
| 子账号（只读/运营/管理员） | 按角色 + 店铺范围裁剪菜单与按钮 | 计费、店铺授权对子账号隐藏 |
| 平台运营（后台） | `/admin` 独立站点 | 租户管控、计费、配置、审计；与租户界面完全分离 |

**术语（界面文案直接用）**：店铺、货件（posting）、货号（offer_id）、履约模式 FBS/rFBS/FBP/FBO、毛豆（虚拟积分）、VIP、采集箱、选品榜单、跟卖巡查、分时策略、云仓预报、OGL 组包。

---

## 2. 全局设计规范（Stitch 必读）

### 2.1 信息架构

```text
顶栏（56px）：Logo · 店铺切换器 · 全局搜索 · 毛豆余额 · VIP 标识 · 任务中心 · 消息铃铛 · 帮助 · 头像
侧边栏（220px，可收起到 64px）：大盘 / 商品 / 订单 / 促销 / 广告 / 贴单预报 / 选品 / 店铺 / 货源 / 工具 / 会员 / 设置
内容区：页头（标题 + 面包屑 + 主操作）· 筛选区 · 批量操作条 · 表格/内容 · 分页
```

### 2.2 设计令牌

| 项 | 值 |
|---|---|
| 品牌色 | `#1677ff`（主按钮、选中态、链接） |
| 状态色 | 成功 `#52c41a` · 处理中/信息 `#1677ff` · 警告 `#faad14` · 错误 `#ff4d4f` · 中性 `#8c8c8c` |
| 背景 | 页面 `#f5f7fa`，卡片 `#ffffff`，表头 `#fafafa`，选中行 `#e6f4ff` |
| 文字 | 主 `#1f1f1f` / 次 `#595959` / 弱 `#8c8c8c` / 反白 `#ffffff` |
| 字体 | 14px 基准，标题 16/18/20，表格 13px；数字等宽（`tabular-nums`），金额右对齐 |
| 间距 | 4/8/12/16/24；内容区 padding 16；区块间距 16 |
| 圆角 | 卡片 8，按钮/输入 6，Tag 4 |
| 表格密度 | 紧凑 36 / 默认 44 / 宽松 52（右上角切换） |
| 主题 | 亮色为主，支持暗色（同一套令牌换色） |

### 2.3 通用组件（每页复用，不重复设计）

| 组件 | 规格 |
|---|---|
| 状态页签 | 文本 + 计数徽标（`全部 1284 / 销售中 96 / 待修改 12`），选中下划线 |
| 筛选区 | 2 行网格，超出折叠「展开更多」；右侧「查询 / 重置」；已选条件以 Tag 形式回显可单删 |
| 店铺多选 | 顶部固定，支持「全选/分组选择/搜索」，显示店铺状态点（绿=API 正常，红=失效） |
| 批量操作条 | 勾选后页面顶部浮出：`已选 N 项` + 操作按钮 + 「取消选择」 |
| 表格 | 首列勾选、列可配置/可排序、固定操作列、行悬停高亮、主图缩略 40×40 |
| 抽屉详情 | 右侧 720px，分区块（基本信息 / 明细表 / 时间线 / 操作日志） |
| 异步任务提示 | toast「已提交，请在任务中心查看」+ 进度条卡片 |
| 二次确认 | 危险操作用红色确认弹窗，正文说明「不可恢复」并列出影响数量 |
| 空态 | 插图 + 一句说明 + 主操作按钮（如「去采集」「去上架」） |
| 骨架屏 | 表格 8 行骨架，图表灰块 |
| 权限不足 | 按钮置灰 + tooltip 说明原因（VIP 不足 / 毛豆不足 / 设备超限 / 子账号无权限） |

### 2.4 交互范式（统一，避免每页各写一套）

1. **列表页** = 页头 + 状态页签 + 筛选 + 批量条 + 表格 + 分页；单行操作用文字按钮，超过 4 个折叠进「更多」。
2. **写操作**：≤2s 直接执行；>2s 一律「提交任务 → toast → 任务中心看进度 → 失败项可重试」。
3. **危险操作**：归档/恢复/删除/取消订单/清空采集箱/退出促销/取消发运单 → 二次确认。
4. **跨店铺**：未筛选店铺时禁止批量，提示「请先筛选店铺」；同店约束类操作（改库存/搬家）在弹窗内再校验。
5. **错误透传**：平台原始错误折叠在「查看详情」里（不吞错）。
6. **金额**：主显卢布 `₽`，hover 显示人民币估算；利润为负标红。

### 2.5 状态 → 文案 / 颜色映射（全站统一）

| 域 | 状态 | 文案 | 颜色 |
|---|---|---|---|
| 商品 | `selling` / `ready_to_sell` / `errors` / `errors_nosku` / `not_selling` / `archived` / `created` | 销售中 / 准备出售 / 待修改 / 错误·无SKU / 已下架 / 已归档 / 创建中 | 成功 / 信息 / 警告 / 错误 / 中性 / 中性 / 处理中 |
| 订单 | `awaiting_packaging` / `awaiting_deliver` / `delivering` / `delivered` / `cancelled` / `arbitration` | 等待备货 / 等待发运 / 运输中 / 已签收 / 已取消 / 仲裁中 | 警告 / 信息 / 处理中 / 成功 / 中性 / 错误 |
| 任务 | `queued` / `running` / `success` / `partial` / `failed` / `canceled` | 排队中 / 执行中 / 成功 / 部分失败 / 失败 / 已取消 | 中性 / 处理中 / 成功 / 警告 / 错误 / 中性 |
| 上架 | `pending` / `processing` / `success` / `partial` / `failed` | 待上架 / 上架中 / 成功 / 部分失败 / 失败 | 中性 / 处理中 / 成功 / 警告 / 错误 |
| 退货 | `action=0..4` | 待处理 / 已同意 / 已拒绝 / 部分退款 / 全额退款 | 警告 / 成功 / 中性 / 信息 / 信息 |
| 店铺健康 | `api_status` / `cookie_status` | 正常 / 失效 / 未知 | 成功 / 错误 / 中性 |

---

## 3. 页面清单总表

| ID | 页面 | 路由 | 优先级 | 接口组 |
|---|---|---|---|---|
| U-01 | 登录 | `/auth/login` | P0 | `auth` |
| U-02 | 注册 | `/auth/register` | P0 | `auth` |
| U-03 | 找回密码 | `/auth/forget` | P0 | `auth` |
| U-04 | 公开定价页 | `/calculate` | P0 | `tool` |
| U-05 | 公开利润页 | `/calculate2` | P1 | `tool` |
| U-06 | 全局壳（侧栏+顶栏） | 全站 | P0 | `menu`,`user`,`notification` |
| U-07 | 店铺切换器（顶栏组件） | 组件 | P0 | `shop` |
| U-08 | 任务中心（抽屉+页面） | `/task` | P0 | `async_task` |
| U-09 | 消息中心 | `/notifications` | P0 | `notification` |
| U-10 | 大盘 | `/` | P0 | `dashboard` |
| U-11 | 数据大屏 | `/datascreen` | P1 | `datascreen` |
| U-12 | 在线商品 | `/product/online` | P0 | `product.online` |
| U-13 | 批量写弹窗族（改价/库存/重量/图片） | 组件 | P0 | `product.online` |
| U-14 | 采集箱 | `/product/collect/box` | P0 | `product.collect` |
| U-15 | 收藏夹 | `/product/favorite` | P1 | `product.favorite` |
| U-16 | AI 精铺任务列表 | `/product/ai-listing` | P1 | `ailisting`,`ai` |
| U-17 | AI 创建商品（向导） | `/product/ai/add` | P1 | `ai`,`ozon` |
| U-18 | AI 编辑（单商品） | `/product/ai/edit` | P1 | `ai` |
| U-19 | 识图上架 | `/product/image-listing` | P1 | `ai`,`product.collect` |
| U-20 | SKU 批量上架 | `/product/sku-upload` | P0 | `product.ai` |
| U-21 | 上架记录 | `/product/import-history` | P0 | `product.import_logs` |
| U-22 | 跟卖巡查 | `/product/patrol` | P1 | `kick_follow_sell` |
| U-23 | 下架重上 | `/product/online/reshelf` | P1 | `product.online` |
| U-24 | 我的订单（FBS/rFBS） | `/order/list` | P0 | `order.ozon` |
| U-25 | 订单详情抽屉 | 组件 | P0 | `order.ozon` |
| U-26 | FBP 订单 | `/order/fbp` | P0 | `order.ozon_fbp` |
| U-27 | 退货申请 | `/order/refund` | P0 | `order.refund` |
| U-28 | OGL 组包 | `/order/ogl-package` | P1 | `order.ozonCarriage` |
| U-29 | 买家黑名单 | `/order/customer-blacklist` | P1 | `order.ozon_customer_mark` |
| U-30 | 消息模板 | `/order/message-template` | P1 | `order.message` |
| U-31 | 消息发送记录 | `/order/message/send-record` | P2 | `order.message` |
| U-32 | 促销活动 | `/actions/activity` | P1 | `product.ozon_action` |
| U-33 | 自动删促销 | `/actions/auto-delete` | P2 | `product.actions` |
| U-34 | 促销中商品 | `/actions/participating-products` | P2 | `product.actions` |
| U-35 | 广告活动 | `/ad/campaign` | P1 | `ozon_ad` |
| U-36 | 广告详情 | `/ad/campaign/:id` | P1 | `ozon_ad` |
| U-37 | CPO 列表 | `/ad/cpo` | P2 | `ozon_ad` |
| U-38 | 分时策略 | `/ad/schedule` | P1 | `ozon_ad` |
| U-39 | 待预报订单 | `/labeling/pending-forecast-orders` | P1 | `order.ozon` |
| U-40 | 预报记录 | `/labeling/forecast-records` | P2 | `order.ozonCloudForecast` |
| U-41 | 榜单选品 | `/selection/top-list` | P1 | `selection.top` |
| U-42 | 类目分析 | `/selection/category` | P1 | `selection.category` |
| U-43 | 关键词查询 | `/selection/keyword-lookup` | P2 | `selection.keyword` |
| U-44 | 跟卖监控 | `/selection/follow` | P2 | `selection.follow` |
| U-45 | 店铺列表 | `/shop/list` | P0 | `shop` |
| U-46 | 店铺分组 | `/shop/group` | P1 | `shop_group` |
| U-47 | 经营分析 | `/shop/analytics` | P1 | `shop.seller_analytics` |
| U-48 | OZON 分析 | `/shop/analytics/ozon` | P2 | `shop.seller_analytics` |
| U-49 | 1688 授权账号 | `/source/1688/account` | P1 | `source.ali1688` |
| U-50 | 1688 选品铺货 | `/source/1688/product` | P1 | `source.ali1688` |
| U-51 | 采购单 | `/source/purchase/order` | P1 | `source.purchase` |
| U-52 | 采购需求 | `/source/purchase/demand` | P1 | `source.demand` |
| U-53 | 货源库 | `/source/goods` | P1 | `source.goods` |
| U-54 | 定价器 | `/tool/calc` | P0 | `tool` |
| U-55 | 利润计算器 | `/tool/calc2` | P1 | `tool` |
| U-56 | 17TRACK 物流查询 | `/tool/17track` | P2 | `tool` |
| U-57 | DeepSeek 对话 | `/tool/deepseek` | P2 | `ai` |
| U-58 | 水印管理 | `/tool/watermark` | P2 | `watermark` |
| U-59 | 会员中心 | `/vip` | P0 | `user`,`pay`,`vip_plan` |
| U-60 | 设备管理 | `/settings/device` | P0 | `device` |
| U-61 | 账号设置（资料/密码） | `/settings/profile` | P0 | `user` |
| A-01 | 后台登录（账号+TOTP） | `/admin/login` | P0 | `admin.auth` |
| A-02 | 租户列表 | `/admin/tenant` | P0 | `admin.tenant` |
| A-03 | 租户详情 | `/admin/tenant/:id` | P0 | `admin.tenant` |
| A-04 | 店铺运维 | `/admin/shop-ops` | P1 | `admin.shop` |
| A-05 | 套餐与权益 | `/admin/plan` | P1 | `admin.finance` |
| A-06 | 卡密批次 | `/admin/card` | P1 | `admin.finance` |
| A-07 | 充值订单与退款 | `/admin/pay` | P1 | `admin.finance` |
| A-08 | 毛豆调整（审批） | `/admin/bean` | P1 | `admin.finance` |
| A-09 | 渠道对账 | `/admin/reconcile` | P2 | `admin.finance` |
| A-10 | 广告位 CMS | `/admin/banner` | P2 | `admin.cms` |
| A-11 | 公告管理 | `/admin/notice` | P1 | `admin.cms` |
| A-12 | 插件版本 | `/admin/plugin` | P2 | `admin.cms` |
| A-13 | 配置中心 | `/admin/config` | P0 | `admin.config` |
| A-14 | 特性开关 | `/admin/flag` | P1 | `admin.config` |
| A-15 | 任务与队列运维 | `/admin/task` | P1 | `admin.task` |
| A-16 | 风控处置 | `/admin/risk` | P2 | `admin.risk` |
| A-17 | 平台看板 | `/admin/dashboard` | P1 | `admin.stats` |
| A-18 | 工单 | `/admin/ticket` | P1 | `admin.crm` |
| A-19 | 审计日志 | `/admin/audit` | P0 | `admin.audit` |
| A-20 | 审批中心 | `/admin/approval` | P1 | `admin.approval` |

---

## 4. 租户端页面说明

### U-01 登录 · `/auth/login`

- **布局**：左侧品牌插画区（品牌名 + 一句定位「把 Ozon 店铺搬进一个中文工作台」+ 三个卖点图标），右侧 380px 卡片。
- **卡片内容**：Logo → 页签「密码登录 / 验证码登录 / 扫码登录」→ 表单 → 主按钮 → 底部「注册账号 · 忘记密码 · 定价工具」。
- **字段**：手机号/邮箱、密码、图形/滑块验证码（失败 3 次后出现）、短信验证码（60s 倒计时）、扫码二维码（刷新/有效期提示）、「记住我」。
- **状态**：错误红字在输入框下（不弹窗）；账号被冻结 → 顶部橙色警示条「账号已冻结，请联系客服」；成功后跳 `/`。
- **Prompt**：`Login page for a cross-border e-commerce ERP. Left 55% brand illustration panel with dark blue gradient and three small feature icons; right 380px white card with logo, three text tabs (密码登录/验证码登录/扫码登录), phone input, password input, captcha row, primary blue button, and small footer links. Clean, light theme, 1440×900.`

### U-02 注册 · `/auth/register`

- **布局**：同 U-01 的右卡片（单步表单，不做多步）。
- **字段**：手机号、短信验证码（发送按钮在输入框内右侧）、密码（强度条：弱/中/强）、确认密码、邀请码（选填，可折叠）、协议勾选。
- **校验**：手机号格式、验证码 6 位、密码 ≥8 位含字母数字；提交后 toast「注册成功，正在登录」。

### U-03 找回密码 · `/auth/forget`

- **布局**：单卡片；字段：手机号 → 验证码 → 新密码 → 确认；三行步骤指示（`1 验证手机 › 2 设置新密码 › 3 完成`）。

### U-04 公开定价页 · `/calculate`

- **布局**：顶部极简导航（Logo + 「登录」按钮）；主体左右两栏（左表单 480px / 右结果卡 sticky）。
- **左表单**：类目选择（级联 + 佣金档位下拉，显示 `售价 > 5000₽ (20.50%)`）、采购价（CNY）、包装长宽高（mm）、重量（g）、物流商（卡片选择：OGL/GUOO/ChinaPost/CEL，带 logo 与时效）、划线折扣（%）、国内运费、广告占比、其他费率、目标利润率（数值+滑动条）。
- **右结果卡**：建议售价（大号 ₽，可「复制」）、划线价、佣金/物流/其他成本拆解条形图、利润与利润率（负数标红）、各物流商对比表（价格/时效）、黄色警告条（类目佣金不符时）。
- **交互**：任一输入变化 300ms 防抖自动重算；结果区 loading 用骨架。
- **Prompt**：`Public pricing calculator page: minimal top bar, left form column with cascading category select, numeric inputs with unit suffixes, four selectable logistics cards with logos, profit margin slider; right sticky result card with large suggested price in rubles, cost breakdown bars, logistics comparison table. Business SaaS, light theme, airy spacing.`

### U-05 公开利润页 · `/calculate2`

- **布局**：与 U-04 同壳，逻辑反算：输入「目标售价 + 成本参数」→ 输出利润、利润率、各项成本占比；右侧结果卡顶部切换「正算 / 反算」分段控件。
- **字段**：类目、采购价、包装尺寸重量、物流商、售价（目标）、广告占比、其他费率、划线折扣。
- **结果**：利润（大号，负数红）、利润率环形图、成本瀑布条、`售价低于类目最低价` 警告条。

### U-06 全局壳 · 全站

- **侧边栏**：Logo → 12 个一级菜单（图标 + 文字）→ 底部「帮助中心 / 插件下载」；支持二级折叠（商品下有 10 个子项）；收起态只留图标 + tooltip。
- **顶栏**：店铺切换器（左侧，显示当前店铺名 + 状态点）、全局搜索（商品货号/订单号，`⌘K`）、毛豆余额（`1,200 毛豆` 点击去充值）、VIP 徽标（`月卡 · 剩余 18 天`）、任务中心（带进行中数量气泡）、消息铃铛（未读数）、头像菜单（资料/设备/退出）。
- **内容区**：页头（标题 + 可选面包屑 + 右侧主操作按钮）、内容容器（卡片或表格）。
- **状态**：店铺为空 → 全站顶部黄色条「还没有店铺，去添加」；VIP 过期 → 紫色条「会员已过期，部分功能受限」。
- **Prompt**：`SaaS app shell for an e-commerce ERP: 220px left sidebar with 12 icon+label nav items in Chinese and a collapsible submenu, 56px top bar with store switcher dropdown, global search, virtual-credit chip, VIP badge, task-bell with badge, notification bell, avatar menu; light background, content area with page header and card container. Compact professional density, 1440×900.`

### U-07 店铺切换器（组件）

- **形态**：顶栏按钮 `店铺名 ▾`；下拉面板 360px：搜索框 → 「全店铺（N）」→ 分组标题下的店铺列表（勾选态、状态点、Client-Id 后缀）→ 底部「管理店铺 / 新建分组」。
- **状态**：单店铺时仍显示但直接展示；失效店铺置灰 + 红色「API 失效」Tag。

### U-08 任务中心 · `/task`（+ 全局抽屉）

- **抽屉**：480px 右侧，标题「任务中心」+ 页签「进行中 / 已完成」；每条任务卡：业务类型（改价/上架/备货/导出…）、描述（`批量改价 · 128 个商品`）、进度条（`66% · 成功 84 / 失败 1 / 待处理 43`）、状态 Tag、操作（查看 / 取消 / 重试失败项 / 下载结果）。
- **页面版**：表格（任务ID/类型/进度/状态/创建时间/结果/操作）+ 时间范围筛选 + 状态筛选。
- **明细**：点「查看」进抽屉二级：失败项列表（目标 ID + 原因 + 原始错误折叠）、成功项折叠。
- **Prompt**：`Task center drawer (480px right panel) with tabs 进行中/已完成, stacked task cards each showing type badge, description line, progress bar with success/fail/pending counters, status tag and action links; a compact task table page variant. Light theme.`

### U-09 消息中心 · `/notifications`

- **布局**：左侧分类（全部/系统公告/订单/商品/店铺/任务/计费，带未读数），右侧消息列表（未读圆点 + 标题 + 摘要 + 时间 + 跳转按钮）、顶部「全部已读」。
- **公告详情**：抽屉，富文本渲染 + 顶部重要级别色条。

### U-10 大盘 · `/`

- **布局**：顶部 5 张 KPI 卡（今日订单 / 今日销售额₽ / 预估利润 / 待备货 / 任务失败数），每卡带同比小箭头与迷你折线；第二行左侧「近 30 天订单与销售趋势」双轴折线/柱状图（可切 7/30/90 天），右侧「店铺排行 TOP5」（销售额横条 + 状态点）；第三行左侧「待办清单」（待备货/待打印/退货待处理/API 失效店铺/任务失败，可点击跳转），右侧「快捷入口」宫格（采集上架 / 批量改价 / 打印面单 / 定价器 / 新建采购）。
- **状态**：无店铺 → 空态引导添加店铺；数据加载 → 卡片骨架。
- **Prompt**：`ERP home dashboard: 5 KPI stat cards with delta arrows and sparklines, large dual-axis trend chart card, store ranking card with horizontal bars, todo checklist card with counts and arrows, quick-action tile grid. Light theme, blue accent, 1440×900.`

### U-11 数据大屏 · `/datascreen`

- **布局**：深色（`#0b1526`）全屏无侧栏；顶部标题 + 实时时钟 + 退出全屏；左列（今日订单/销售额/利润/买家地域分布地图占位）、中列（大尺寸趋势图 + 滚动订单流）、右列（商品 TOP10 / 品类 TOP / 店铺 TOP 横向条）。
- **数据节奏**：订单流逐条滚动淡入；数字变化带数字滚动动画。

### U-12 在线商品 · `/product/online`

```text
[页头: 在线商品]                         [同步店铺][批量工具▾][导出][列设置]
[状态页签: 全部 1284 | 销售中 96 | 准备出售 12 | 待修改 8 | 错误·无SKU 3 | 已下架 40 | 已归档 12]
[筛选: 店铺▾ | 货号 | 关键词类型▾ | 售价区间 | 重量区间 | 创建时间 | 排序▾ | 查询 重置]
[批量条(选中后): 已选 12 项 | 改价 | 改库存 | 改重量 | 归档 | 恢复 | 下架重上 | 搬家 | 更新图片 | 修复图片 | 加入巡查 | 导出 | 取消选择]
[表格: ☑ | 主图 | 商品名称/货号 | 店铺 | 状态 | 售价 | 划线价 | 最低价 | 库存 | 重量 | 佣金率 | 货源价 | SKU | 创建时间 | 操作]
[分页: 每页 20/50/100 · 共 1284 条]
```

- **列**：主图 40×40（hover 放大）、名称两行截断 + 货号副行、店铺名 + 状态点、状态 Tag、价格（₽，右对齐）、库存（负数红）、佣金率（`12.0%`）、货源价（CNY，弱色）、SKU 数、创建时间、操作（`编辑 / 同步 / 货源 / 图片 / 更多▾`）。
- **行内操作**：编辑（抽屉）、立即同步、货源信息弹窗（采购价/链接/快递单号/备注）、更多（归档/删除/搬家/改价/加入巡查）。
- **状态**：空态「暂无商品：去采集箱 或 SKU 批量上架」；额度不足顶部条「今日上品额度已用完（VIP 月卡 500/日）」；加载骨架 8 行。
- **Prompt**：`Product management table page: page header with sync/export/toolbar buttons, status tabs with count badges (7 states), two-row filter bar with store multi-select and range inputs, batch action bar that appears on selection, dense data table with 40px thumbnail column, two-line product name with offer-id subline, colored status tags, right-aligned ruble prices, stock and weight columns, fixed action column. VXE-style pro table, compact density, light theme, light blue selected rows.`

### U-13 批量写弹窗族（组件）

| 弹窗 | 内容 | 校验/提示 |
|---|---|---|
| 批量改价 560px | 模式分段控件（固定价 / 按比例 / 差额）、数值输入、划线价比例（%）、最低价策略（按比例 90% / 手填）、影响预览「将修改 128 个商品」、促销提示条 | 最低价 < 售价；负数拦截；提交后转任务 |
| 批量改库存 | 模式（按值 / 增量 / 全量覆盖）、库存值、仓库选择（多店铺时提示分组） | 0~999999 |
| 批量改重量 | 重量（g）、是否同步 SKU | — |
| 更新图片 | 已选图片排序（拖拽缩略图）、主图标记、来源（本地上传/URL） | 首图必填 |
| 搬家 | 目标店铺单选、货号冲突策略（加后缀 / 报错）、预览冲突清单 | 仅同店商品 |

### U-14 采集箱 · `/product/collect/box`

- **布局**：顶部平台页签（1688 / 淘宝 / 天猫 / 拼多多 / 京东 / 速卖通 / 亚马逊 / Ozon，带计数）+ 搜索 + 视图切换（卡片 / 表格）。
- **卡片**：封面图、标题两行、价格（CNY）、SKU 数、平台角标、已导入标记、hover 出现「导入 Ozon / 编辑草稿 / 删除」。
- **导入流程**：选中 → 「一键导入 Ozon」弹窗（目标店铺多选、类目匹配预览、货号规则、价格加价率、水印、图片顺序）→ 提交后转任务。
- **空态**：「采集箱是空的 —— 安装浏览器插件，在 1688 商品页点『采集』」。

### U-15 收藏夹 · `/product/favorite`

- 表格 + 平台列 + 「批量导入」「导出收藏」「清空」；同 U-14 的导入弹窗复用。

### U-16 AI 精铺任务列表 · `/product/ai-listing`

- **布局**：页签「草稿 / 生成中 / 已刊登 / 失败」+ 顶部「新建 AI 商品」按钮 + 卡片网格（或表格切换）。
- **卡片**：源商品缩略图、AI 生成的中文/俄文标题（可切换预览）、状态 Tag（草稿/处理中 45%/待确认刊登/已刊登/失败）、毛豆消耗、操作（继续编辑 / 查看失败 / 删除）。
- **费用提示**：右上「预计消耗：标题 2 / 每图 5 毛豆」。

### U-17 AI 创建商品（向导） · `/product/ai/add`

- **布局**：顶部 5 步步骤条（`1 选择货源 › 2 类目与属性 › 3 AI 文案 › 4 图片 › 5 价格与刊登`），中部表单，右侧固定「预览卡」（商品卡样式：主图 + 俄文标题 + 价格 + 属性摘要），底部「上一步 / 下一步 / 保存草稿」。
- **步骤 1**：从采集箱选 / 粘贴链接 / 上传图片（三入口 Tab）。
- **步骤 2**：类目级联 + 属性动态表单（必填星号、字典属性下拉/多选、缺失项标黄）。
- **步骤 3**：俄文标题（可编辑 + 「重新生成」+ 字数计数 ≤200）、描述富文本、关键词标签；中文对照折叠。
- **步骤 4**：图片网格（拖拽排序、AI 去背景/水印/翻译按钮、主图标记）。
- **步骤 5**：售价/划线价/最低价、库存、重量尺寸、目标店铺、水印模板、提交（转任务）。
- **Prompt**：`5-step AI product creation wizard: top stepper, left main form area with category cascader and dynamic attribute fields, right sticky preview card showing a marketplace product card; bottom sticky action bar with save-draft and next buttons; inline AI regenerate buttons next to title field; light theme, generous spacing.`

### U-18 AI 编辑 · `/product/ai/edit`

- 单商品分栏：左侧原数据（只读折叠）、右侧可编辑（标题/描述/属性/图片/价格），顶部「重新生成全部 / 仅标题 / 仅描述」与毛豆消耗提示。

### U-19 识图上架 · `/product/image-listing`

- **布局**：大面积拖拽上传区（虚线框 + 相机图标 + 「支持 jpg/png，单张 ≤10MB，可多选」）；上传后网格卡片，每张卡片下方「识别中 → 匹配结果」（匹配商品名 + 相似度 + 类目 + 预估售价）+ 操作「加入草稿 / 重新识别 / 删除」。
- **结果确认**：批量「加入 AI 草稿」→ 跳 U-16。

### U-20 SKU 批量上架 · `/product/sku-upload`

```text
[页头: SKU 批量上架]                                   [下载模板]
[左 60%: 输入区]
  页签: 文本粘贴 | 上传 Excel
  文本域(等宽字体, 行号): 258846372,16.88
  说明卡: 支持 4 种格式 + 示例
[右 40%: 参数区]
  目标店铺(多选) | 售价模式(固定/倍数/浮动) | 划线价% | 货号规则(前缀/前缀+SKU/SKU+随机)
  水印模板 | 图片顺序(主图不变/打乱) | 库存 | 重量
[校验结果区: 有效 128 / 无效 2 | 表格: 行号, SKU, 售价, 货号, 原因]
[底部: 预计消耗 0 毛豆 · 提交上架 (128)]
```

- **限额提示**：单次 ≤300 SKU、3 分钟间隔、单日上限；超限按钮置灰 + 倒计时。
- **Prompt**：`Bulk SKU upload page split 60/40: left textarea with monospace line numbers and format examples card, right parameter panel with store multi-select, price mode segmented control, offer-id rule select, watermark select; bottom validation summary bar with valid/invalid counts and a submit button; light theme.`

### U-21 上架记录 · `/product/import-history`

- 表格：主图、标题、店铺、类型（API/Cookie/插件/搬家）、状态、进度、失败原因（hover 折叠原始错误）、耗时、时间、操作（查看明细 / 修复图片 / 重试 / 删除）。
- 明细抽屉：逐条 SKU 结果表 + 原始响应 JSON 折叠。

### U-22 跟卖巡查 · `/product/patrol`

- **布局**：顶部三卡「巡查商品数 / 今日巡查 / 今日踢跟」；工具栏「加入巡查（选择商品）」「创建巡查任务」「巡查配置」；表格：主图、SKU、商品名、我的价格、跟卖最低价/最高价、跟卖人数、已踢次数、最后巡查时间、操作（单次巡查 / 踢跟 / 移出）。
- **创建任务弹窗**：店铺、SKU 列表（粘贴/多选）、踢跟模式（秒踢 / 隔天踢）、并发与间隔（读配置，只读展示）。
- **进度**：任务卡片「巡查中 12/40」+ 停止按钮；结果回填需提示「明细保存在浏览器本地」。

### U-23 下架重上 · `/product/online/reshelf`

- 简页：说明卡（做什么、影响）+ 店铺选择 + 「按状态筛选」+ 商品表 + 「一键重上（转任务）」；风险提示条「重上后 5 分钟内审核结果可见」。

### U-24 我的订单 · `/order/list`

```text
[页头: 我的订单]                      [同步订单][拉取最新待备货][导出▾][列设置]
[状态页签: 全部 | 等待备货 32 | 等待发运 18 | 运输中 64 | 已签收 210 | 已取消 9 | 仲裁 2]
[筛选: 店铺▾ | 取消原因▾ | 下单时间 | 关键词(货件号/订单号/买家) | 分组▾ | 查询 重置]
[批量条: 已选 8 项 | 一键备货 | 打印面单 | 导出 | 标记颜色 | 取消订单 | 取消选择]
[表格: ☑ | 颜色条 | 货件号/订单号 | 店铺 | 状态 | 履约 | 金额₽ | 佣金 | 物流费 | 利润 | 买家 | 仓库 | 追踪号 | 下单时间 | 操作]
[分页]
```

- **行**：左侧 4px 颜色标签条（可点开调色板）、货件号主行 + 订单号副行、状态 Tag + 子状态弱文本、利润负数红。
- **操作**：备货（选仓库弹窗）/ 打印（转任务，完成后弹 PDF 预览）/ 拆分（勾选商品与数量）/ 取消（原因必选 + 备注）/ 详情 / 发消息 / 货源。
- **一键备货弹窗**：店铺→默认仓库映射表（可改）、异常单据列表（无仓库/无库存/状态不符）。
- **空态**：「暂无订单，点击同步拉取」。

### U-25 订单详情抽屉（组件）

- 720px 抽屉，页签：`概览 / 商品明细 / 买家（脱敏） / 金额与利润 / 物流轨迹 / 消息记录 / 操作日志`。
- 概览：状态时间线（下单→备货→发运→签收）、关键指标卡（金额/佣金/物流/利润）、仓库与追踪号、操作按钮组。
- 金额页签：明细表（商品/数量/单价/佣金/货源成本）+ 合计行 + `fx_rate` 标注「汇率 2026-11-20」。

### U-26 FBP 订单 · `/order/fbp`

- 与 U-24 同构，去掉备货/拆分（平台仓），保留「同步 / 导出 / 颜色 / 货源 / 详情」。

### U-27 退货申请 · `/order/refund`

- 表格：退货号、货件号、店铺、状态、原因、买家、金额、申请时间、处理状态、操作（处理）。
- 处理抽屉：买家说明 + 图片证据（缩略图画廊）+ 金额输入 + 四个动作按钮（同意退货 / 拒绝 / 部分退款 / 全额退款）+ 拒绝原因必选 + 备注。
- 状态色按 §2.5。

### U-28 OGL 组包 · `/order/ogl-package`

- **列表**：发运单号、仓库、状态、货件数、容器数、出发日期、配送方式、打印状态、操作（详情 / 下载货位标签 / 拣货单 / 打印）。
- **创建向导抽屉**（宽 900px，三步）：① 选仓库 + 出发日期；② 勾选待组包货件（表格 + 全选 + 已选计数）；③ 配送方式卡选择 + 车辆信息 + 通行证（到达时间 HH:mm、货位数）→ 提交前校验清单（红/绿项）。
- **文档区**：PDF 缩略图 + 下载/打印。

### U-29 买家黑名单 · `/order/customer-blacklist`

- 表格：买家 ID、买家名、标记原因（多 Tag）、备注、标记时间、操作（编辑/移除）；顶部「添加买家」+ 原因字典管理（小齿轮）。

### U-30 消息模板 · `/order/message-template`

- 左列表（模板名 + 启用开关 + 适用店铺数），右编辑区：俄文正文（富文本 + 变量插入 `{posting_number}` `{buyer_name}`）、中文对照（只读/可编辑）、自动发送开关、适用店铺多选、保存。

### U-31 消息发送记录 · `/order/message/send-record`

- 表格：货件号、店铺、模板、状态（待发/成功/失败）、发送方式（手动/自动）、失败原因、时间、操作（重发）。

### U-32 促销活动 · `/actions/activity`

- **布局**：顶部三页签「平台活动 / 自动添加规则 / 促销中商品」中的前两个在此页；活动以卡片网格展示更直观：活动名、类型 Tag、折扣力度、起止时间、已参加/潜在数、状态、操作（查看候选 / 参加 / 退出）。
- **候选商品抽屉**：表格（主图/名称/现价/活动价/最大折扣/评分/类目/可参加）+ 批量勾选 + 「加入活动」。
- **自动添加规则弹窗**：折扣上限、价格区间、评分下限、类目多选、开启开关。

### U-33 自动删促销 · `/actions/auto-delete`

- 简页：说明 + 店铺维度开关表（店铺/开关/上次执行/操作）+ 执行日志折叠。

### U-34 促销中商品 · `/actions/participating-products`

- 表格：商品、活动、活动价、原价、折扣、加入方式（手动/自动/插件）、状态、操作（退出）。

### U-35 广告活动 · `/ad/campaign`

- **布局**：KPI 行（今日花费/曝光/点击/CTR/订单/ACOS）；表格：活动名、店铺、状态、投放位置、策略、周预算、已花费、曝光、点击、CTR、订单、操作（启停/调预算/详情）。
- **创建活动抽屉**：店铺、活动名、投放位置（卡片多选）、策略、周预算、商品选择（搜索 + 勾选）。
- **空态**：「还没有广告活动，创建第一个」+ 帮助链接。

### U-36 广告详情 · `/ad/campaign/:id`

- 顶部：活动名 + 状态开关 + 预算编辑（行内）+ 关键指标卡。
- 中部：双图（花费与订单趋势 / 曝光点击趋势）+ 商品表（SKU、名称、出价、竞争出价、曝光、点击、订单、操作改出价）。
- 右侧：策略绑定卡（分时策略下拉 + 绑定/解绑）。

### U-37 CPO 列表 · `/ad/cpo`

- 表格：SKU、商品、店铺、CPO 状态开关、出价、胡萝卜开关（互斥校验提示）、更新时间；批量开关（≤500）。

### U-38 分时策略 · `/ad/schedule`

- **布局**：左策略列表（名称 + 启用开关 + 绑定活动数），右编辑器。
- **编辑器**：策略名、启用开关、**24 小时时段条**（可拖拽分段的横向时间轴，每段显示 `00:00-08:00 ×0.7`）、时段表（起/止/系数/关闭广告）、绑定活动表（店铺/活动/基准出价）、执行日志折叠。
- **提示**：自动策略活动不支持改出价（灰显 + 说明）。
- **Prompt**：`Ad scheduling strategy editor: left list of strategies with toggles, right editor with a draggable 24-hour timeline split into colored segments each labeled with time range and bid multiplier, a slot table below, bound campaigns table, and a collapsible execution log. Light theme, blue/violet accents.`

### U-39 待预报订单 · `/labeling/pending-forecast-orders`

- 表格：货件号、店铺、履约方式（采购直发/库存直出/云仓）、目标仓库、商品数、状态、操作（预报）。
- 预报抽屉：precheck 结果清单（店铺云仓开关 ✓/✗、仓库、余额、货件状态）+ 快递单号输入 + 提交 + 结果确认（预报号/失败原因）。

### U-40 预报记录 · `/labeling/forecast-records`

- 表格：预报号、货件号、店铺、履约方式、目标仓库、状态、失败原因、时间、操作（查看 / 重试）。

### U-41 榜单选品 · `/selection/top-list`

- **布局**：筛选条（类目树下拉、排序：GMV/销量/增速、日期区间、价格区间、履约方式）+ 指标说明 tooltip + 表格。
- **表格列**：排名徽标（前三彩色）、主图、商品名、类目、品牌、价格、销量、销售额、增速（↑↓ 百分比着色）、浏览量、加购转化、配送天数、上架日期、操作（加入跟卖监控 / 收藏 / 采集）。
- **交互**：列头排序、行展开显示迷你趋势（7 日折线）。

### U-42 类目分析 · `/selection/category`

- 左侧类目树（可展开，显示销售额徽标），右侧：KPI 卡（销售额/销量/均价/卖家数/品牌集中度/退货率）+ 类目对比表 + 「进入榜单」按钮。

### U-43 关键词查询 · `/selection/keyword-lookup`

- 搜索框（俄文/中文，自动翻译展示）+ 结果表：关键词、中文释义、搜索量、趋势 sparkline、竞争度、相关商品数、操作（复制/加入监控）。

### U-44 跟卖监控 · `/selection/follow`

- 表格：SKU、商品、来源店铺、平台售价、我的价格、我的划线价、状态开关、操作（编辑/删除）；顶部「批量导入」（粘贴 SKU+目标价 / xlsx）+ 「导出」。

### U-45 店铺列表 · `/shop/list`

```text
[页头: 店铺]                          [+ 添加店铺][批量校验][同步余额][同步仓库]
[统计条: 店铺总数 12 | API 异常 1 | 密钥将过期 2 | Cookie 失效 3 | 可添加数 8]
[筛选: 店铺名 | Client-Id | 状态(正常/失效/封禁) | 查询 重置]
[表格: ☑ | 店铺名(默认星标) | Client-Id | 密钥过期 | API状态 | 通知 | 商品限额 | 货币 | 余额 | 仓库数 | 水印 | Cookie | 备注 | 添加时间 | 操作]
```

- **添加/编辑弹窗**：店铺名、Client-Id、Api-Key（密文显示 + 粘贴）、货币、默认店铺开关、Cookie 导入（粘贴 Cookie 文本域 + 说明 + 「从插件获取」）、备注；「校验并保存」触发健康检查，失败展示原始错误 + 「强制添加」。
- **行操作**：校验 API / 校验 Cookie / 通知订阅（开关 + 复制回调地址）/ 同步余额 / 同步仓库 / 商品限额 / 绑定水印 / 分组 / 编辑 / 删除。
- **Prompt**：`Store management page: header with add-store and batch-check buttons, a 5-item stat strip, filter bar, table with default-star store names, Client-Id monospace column, API status and cookie status dots, product limit, currency, balance, watermark column and actions; add-store modal with a masked API key field, currency select, default toggle and a cookie textarea. Light theme, dense table.`

### U-46 店铺分组 · `/shop/group`

- 表格：分组名、店铺数、默认库存、自动库存开关、是否默认、备注、操作（编辑/成员/设为默认/删除）；成员抽屉（双列穿梭框：可选店铺 / 已选店铺）。
- 自动库存日志抽屉：店铺、执行时间、结果、失败原因、重试按钮。

### U-47 经营分析 · `/shop/analytics`

- 顶部：店铺多选 + 日期区间 + 指标切换；KPI 行（销售额/订单数/客单价/退款率/广告占比）；两块图（销售额与订单趋势、类目占比环形）；底部商品表（TOP 20，含销量/销售额/利润率）。

### U-48 OZON 分析 · `/shop/analytics/ozon`

- 指标选择器（多选 chips：ordered_units / revenue / session_view / conv_tocart_pdp …）+ 维度（日期/类目/商品）+ 图表 + ABC 分级表（A/B/C 色块 + 累计占比）。

### U-49 1688 授权账号 · `/source/1688/account`

- 卡片列表：账号名、memberId、授权状态、到期时间、操作（重新授权/校验/删除）；顶部「+ 授权新账号」跳外部授权页（说明卡 + 复制回调地址）。

### U-50 1688 选品铺货 · `/source/1688/product`

- 搜索条（关键词 / 图片搜 / 链接）+ 结果网格卡（图、标题、价格区间、销量、起订量、供应商）+ 「采集到采集箱」「批量采集」；右侧购物车式「已采集 8」。

### U-51 采购单 · `/source/purchase/order`

- 表格：采购单号、平台、供应商、状态、总金额、实付、物流单号、下单时间、关联货件数、操作（详情/关联货件/催发货/物流轨迹）；同步按钮（1688/PDD 导入）。
- 详情抽屉：商品明细 + 关联货件表 + 物流时间线。

### U-52 采购需求 · `/source/purchase/demand`

- 表格：货件号、SKU、商品、需求数量、已采购、状态（待采购/部分/已采购/已到货/已取消）、货源价、关联采购单、操作（关联 / 取消 / 补货源）。
- 顶部筛选：状态页签 + 店铺 + 时间；「按店铺生成采购单」批量入口。

### U-53 货源库 · `/source/goods`

- 表格：货号、标题、平台、货源价、供应商、链接（外链图标）、包装重量、备注、更新时间、操作（编辑/删除）；顶部「新增」「导入（xlsx）」「下载模板」「批量保存」。

### U-54 定价器 · `/tool/calc`

- 同 U-04 的结构（登录态版本），额外：结果可「保存为定价方案」、批量定价入口（选商品 → 按方案批量改价）。
- 右卡底部：`物流对比表`（4 行进价/时效/推荐标记）+ 黄色警告区。

### U-55 利润计算器 · `/tool/calc2`

- 反算模式：输入目标售价 → 输出利润/利润率/成本结构；与 U-54 共用组件，字段顺序相反。

### U-56 17TRACK 物流查询 · `/tool/17track`

- 输入框支持多行单号（每行一个）+ 「查询」；结果列表：单号、承运商（logo）、当前状态 Tag、最新节点、更新时间、展开查看完整时间线（垂直 timeline）。

### U-57 DeepSeek 对话 · `/tool/deepseek`

- 左：会话列表（新建/删除/重命名）；右：消息流（用户右对齐蓝底、AI 左对齐灰底、代码块、复制按钮）+ 底部输入框（附件/发送）+ 顶部模型与「消耗毛豆」提示。

### U-58 水印管理 · `/tool/watermark`

- 左：模板列表（缩略预览 + 名称 + 类型）；右：编辑器（画布预览 + 文字/图片类型、内容、九宫格位置选择器、透明度/缩放滑杆、字号/颜色）+ 保存；底部「批量应用」（选商品 → 转任务）+ 处理日志表。

### U-59 会员中心 · `/vip`

- 顶部：当前套餐卡（等级、到期时间、剩余天数进度条、权益列表）+ 毛豆余额卡（余额、今日消耗、充值按钮）。
- 套餐区：5 张套餐卡（试用/小月卡/月卡/季卡/年卡/联合会员），显示价格、原价划线、权益对照勾选表、推荐角标。
- 兑换区：激活码输入（`XXXX-XXXX-XXXX-XXXX`）+ 兑换记录表。
- 充值：金额档位卡 + 支付方式（微信/支付宝/卡密）+ 支付二维码弹窗（倒计时 + 轮询状态）。
- 设备：见 U-60。

### U-60 设备管理 · `/settings/device`

- 表格：设备名、设备 ID（截断）、IP、最后活跃、当前设备标记、操作（移除）；顶部「设备上限 2/2」+ 「发送验证短信」；超限提示条。

### U-61 账号设置 · `/settings/profile`

- 左页签（资料 / 密码 / 邀请 / 关于），右表单：昵称、头像上传、手机号（脱敏，改绑走验证）、邀请码（复制 + 邀请记录）、修改密码（旧/新/确认 + 强度条）。

---

## 5. 运营后台（`/admin`，与租户端视觉同源但更克制）

**整体差异**：无毛豆/VIP 元素；顶栏右侧为「审批中心 · 审计 · 管理员菜单」；全局左侧加**环境标识**（`生产` 红色 Tag）；所有危险操作按钮旁有盾牌图标提示「需审批」。

### A-01 后台登录 · `/admin/login`

- 极简居中卡（400px）：账号、密码、TOTP 6 位分格输入、IP 白名单提示文案；无注册/找回，底部「仅限内部人员」。

### A-02 租户列表 · `/admin/tenant`

```text
[页头: 租户管理]                         [导出(审批)][+ 新建备注]
[KPI: 租户总数 1,284 | 活跃 962 | 试用 120 | 冻结 8 | 今日新增 24]
[筛选: 手机号/租户ID | VIP等级▾ | 状态▾ | 注册时间 | 店铺数区间 | 查询 重置]
[表格: ☑ | 租户ID | 手机号(脱敏) | 昵称 | VIP | 毛豆 | 店铺数 | 设备数 | 状态 | 最近登录 | 注册时间 | 操作]
```

- 行操作：详情 / 冻结 / 解冻 / 重置密码 / 发站内信 / 加备注。
- 冻结弹窗：原因（必填，模板下拉：违规采集/欠费/风控）、期限（7/30/永久）、影响说明、二次确认。

### A-03 租户详情 · `/admin/tenant/:id`

- 顶部：租户摘要卡（ID、昵称、VIP、毛豆、注册时间、状态、操作按钮组）+ 风险提示条（如有）。
- 页签：`概览（趋势图 + 关键指标）/ 店铺 / 子账号 / 设备 / 计费流水 / 任务 / 工单 / 备注 / 审计`。
- 店铺页签：表格 + 健康状态 + 「代操作（只读）」按钮（进入 impersonation 前弹说明与原因输入）。

### A-04 店铺运维 · `/admin/shop-ops`

- 顶部筛选（状态：API 失效 / Cookie 失效 / 通知未订阅 / 密钥将过期）+ 批量「重新校验」；表格：店铺、租户、Client-Id、失效类型、最后校验、操作（校验/通知开关/代操作）。

### A-05 套餐与权益 · `/admin/plan`

- 套餐表（名称、天数、价格、权益 JSON 摘要、状态、排序）+ 编辑抽屉（权益勾选矩阵 + 每日上品数 + 设备上限）。

### A-06 卡密批次 · `/admin/card`

- 表格：批次号、套餐、数量、已用/未用/作废、生成时间、操作（导出/作废/详情）；「+ 生成批次」弹窗（套餐、数量、有效期）。

### A-07 充值订单与退款 · `/admin/pay`

- 表格：支付单号、租户、渠道（微信/支付宝/卡密）、金额、毛豆数、状态、第三方单号、创建/支付时间、操作（详情/补单/退款）。
- 退款走审批：弹「需审批」提示 → 提交申请 → 审批中心处理。

### A-08 毛豆调整 · `/admin/bean`

- 表单：租户搜索选择、调整类型（赠送/扣减）、数量、原因（必填）、到期？→ 提交审批；下方「调整记录」表（审批人/执行时间/前后余额）。

### A-09 渠道对账 · `/admin/reconcile`

- 日期选择 + 渠道 Tab；对比卡（渠道流水 / 系统订单 / 差异）；差异表（单号、金额、原因、处理状态）。

### A-10 广告位 CMS · `/admin/banner`

- 位置分组（首页 banner / 首页跨境入口 / 侧栏 …）+ 卡片列表（缩略图、标题、链接、排序、状态）+ 编辑抽屉（图上传、链接、起止时间、排序、平台）。

### A-11 公告管理 · `/admin/notice`

- 表格：标题、级别、目标（全部/VIP等级/指定租户）、发布时间、状态、操作；编辑器：标题、富文本、级别、目标选择器、定时发布。

### A-12 插件版本 · `/admin/plugin`

- 表单：最新版本号、最低强制版本、下载地址、更新说明（Markdown）；右侧「版本历史」表。

### A-13 配置中心 · `/admin/config`

- 左导航（类目佣金 / 物流商与价目 / 权益矩阵 / 限额 / 平台限流 / 系统参数）；右侧表格化编辑器 + 「保存并发布」（对比视图：变更前/后 diff）+ 版本号与生效时间。

### A-14 特性开关 · `/admin/flag`

- 表格：Key、说明、状态开关、灰度（全局/百分比/租户名单）、更新人、更新时间；编辑抽屉含「影响预览」。

### A-15 任务与队列运维 · `/admin/task`

- 上半：队列卡（队列名、深度、消费速率、DLQ 数、健康色）；下半：跨租户任务表（任务ID、租户、业务、状态、进度、耗时、操作：查看/重放/取消）；DLQ 抽屉（消息列表 + 单条/批量重放）。

### A-16 风控处置 · `/admin/risk`

- 页签：注册异常 / 登录异常 / 限流命中 / 处置记录；表格 + 「处置」弹窗（阶梯：限流 / 限制功能 / 冻结 + 期限 + 原因）。

### A-17 平台看板 · `/admin/dashboard`

- KPI（DAU、租户数、店铺数、GMV、任务成功率、同步延迟 P95）+ 趋势图 + 渠道漏斗（邀请码）+ 异常榜单（失败任务 TOP 租户 / API 失效店铺）。

### A-18 工单 · `/admin/ticket`

- 左列表（状态/优先级/指派人筛选），右详情：租户信息、关联 trace_id、消息流（租户/客服气泡）、内部备注（仅内部可见）、操作（指派/解决/关闭/发起代操作）。

### A-19 审计日志 · `/admin/audit`

- 筛选（管理员、模块、动作、目标租户、时间、结果）+ 表格（时间、管理员、动作、目标、原因、结果、IP）+ 详情抽屉（before/after JSON diff 双栏高亮）。

### A-20 审批中心 · `/admin/approval`

- 页签「待我审批 / 我发起的 / 已处理」；卡片：动作、申请人、目标、原因、payload 摘要、剩余有效期；操作（通过/拒绝 + 意见）；拒绝必填意见。

---

## 6. Stitch 使用说明与提示词模板

### 6.1 生成顺序

1. 先喂 §2 + U-06 → 得到全局壳（含侧栏/顶栏）。
2. 再按「表格页 / 表单页 / 看板页 / 向导页 / 抽屉」五类模板逐个生成，每类先做 1 页定型，再批量套用。
3. 每次生成在 Prompt 末尾固定追加：`Desktop 1440×900, light theme, Chinese UI text, compact enterprise density, Ant Design-like components, blue #1677ff accent.`
4. 生成后在 Stitch 里统一 Design System（色板/字号/圆角），再导出 Figma 交前端。

### 6.2 五类页面模板（把 `{{}}` 替换成 §4 的页面要点）

**表格页**
`{{Page title}} page of a cross-border e-commerce ERP. Page header with title and 3 action buttons on the right. A row of status tabs with count badges. A two-row filter bar (multi-select store dropdown, keyword input, date range, range inputs, query/reset buttons). A data table with checkbox column, thumbnail column, two-line name cell with offer-id subline, colored status tags, right-aligned numeric columns, and a fixed action column. Pagination at the bottom. {{Page-specific columns/actions}}.`

**表单页**
`{{Page title}} form page. Two-column layout: left main form card with grouped fields ({{fields}}), labeled left-aligned, required asterisks, help text under hints; right sticky summary/preview card. Sticky bottom action bar with secondary and primary buttons. Inline validation messages under fields.`

**看板页**
`{{Page title}} analytics dashboard. Top row of 5 KPI cards with delta arrows and sparklines. Two chart cards side by side (dual-axis trend chart, category donut). A ranking list card with horizontal bars and a table card with progress columns. Date range picker and store multi-select in the header.`

**向导页**
`{{Page title}} multi-step wizard ({{n}} steps). Top stepper with numbered circles. Center form area for the current step. Right sticky preview card. Sticky bottom bar with 上一步/下一步/保存草稿. Step-specific content: {{step content}}.`

**抽屉 / 弹窗**
`{{Title}} side drawer (720px) with {{tabs}} tabs. Header with title, meta line and close icon. Body sections with small section titles and definition lists / tables. Sticky footer with action buttons. {{Special blocks}}.`

### 6.3 生成后自检清单

- [ ] 每个列表页都有：状态页签 + 筛选 + 批量条 + 表格 + 分页 + 空态
- [ ] 每个写操作都有：结果反馈（toast / 任务卡）+ 危险操作二次确认
- [ ] 金额列右对齐、货币符号 `₽`、数字等宽
- [ ] 状态 Tag 颜色与 §2.5 一致（同一状态全站同色）
- [ ] 权限/权益不足的按钮有置灰 + tooltip 说明
- [ ] 子账号视角：隐藏计费、店铺授权、删除店铺
- [ ] 后台页：环境标识、审批提示、审计入口三者齐全
- [ ] 移动端不做（除登录页可自适应到 768px）

---

## 7. 页面→接口映射（联调时直接用）

| 页面 | 主要接口 |
|---|---|
| U-01/U-02/U-03 | `POST /api.auth/login`、`send_sms_code`、`register`、`forget_password`、`sso_login` |
| U-06/U-07 | `GET /api.menu/all`、`/api.user/info`、`/api.shop/lists`、`/api.shop_group/simple_lists` |
| U-08 | `GET /api.async_task/lists`、`batch_status`、`POST cancel`、`retry` |
| U-10/U-11 | `GET /api.dashboard/index`、`/api.datascreen/*` |
| U-12/U-13 | `GET /api.product.online/lists`、`get_counts`、`POST update_prices/update_stock/batch_update_stock/batch_update_weight/archive/unarchive/delete_products/reshelf/sync_product/update_images/repair_images/save_source_info` |
| U-14/U-15 | `GET /api.product.collect/lists`、`detail`、`POST import_ozon/save_draft`、`DELETE del`；`/api.product.favorite/*` |
| U-16/U-18 | `GET /api.ailisting.draft/lists`、`fee_info`、`POST /api.ai/generate_batch`、`generate_goods_info` |
| U-19 | `POST /api.ai/generate_product_from_image`、`GET /api.ai/batch_status` |
| U-20 | `POST /api.product.online/*`（SKU 通道）、`/api.ai/generate_goods_info` |
| U-21 | `GET /api.product.import_logs/index`、`POST repair_images`、`DELETE delete` |
| U-22 | `GET /api.kick_follow_sell/watch_list`、`POST create/refresh/cancel`、`GET config` |
| U-24/U-25 | `GET /api.order.ozon/lists`、`get_counts`、`cancel_reasons`、`POST ship_order/one_click_ship/split_order/cancel_order/print_label_create`、`print_label_get`、`export` |
| U-27 | `GET /api.order.refund/list`、`detail`、`POST sync/action` |
| U-28 | `GET /api.order.ozonCarriage/lists`、`postings`、`delivery_list`、`POST check/submit` |
| U-32/U-34 | `POST /api.product.ozon_action/actions`、`candidates`、`activate/deactivate`、`autoAddProductsList` |
| U-35~U-38 | `GET /api.ozon_ad/campaigns`、`campaign_detail`、`product_bid`、`cpo_list`、`schedule_strategy_list`、`POST schedule_strategy_save` |
| U-39/U-40 | `GET /api.order.ozon/cloud_forecast_lists`、`POST precheck/submit/assert` |
| U-41~U-44 | `GET /api.selection.top/lists`、`category/lists`、`POST keyword/reverse`、`selection.follow/edit` |
| U-45/U-46 | `GET /api.shop/lists`、`stats`、`POST add/check_api/check_cookie/set_notify`、`/api.shop_group/*` |
| U-47/U-48 | `GET /api.shop/seller_analytics(_chart)` |
| U-49~U-53 | `/api.source.ali1688/*`、`purchase/*`、`demand/*`、`goods/*` |
| U-54/U-55 | `POST /api.tool/calc_profit`、`calc_cp_profit`、`calc_logistics`、`GET /api.config/get_ozon_cate_commission`、`get_ozon_logistics`、`/api.exchange_rate/index` |
| U-59 | `GET /api.user/info`、`score_logs`、`POST redeem_vip_code/redeem_score_card`、`/api.pay/create`、`query` |
| U-60/U-61 | `/api.device/*`、`/api.user/update_user_info`、`change_password`、`set_referrer` |
| A-* | `/admin.api.*`（见 `TODO_backend-architect.md` §3.1） |
