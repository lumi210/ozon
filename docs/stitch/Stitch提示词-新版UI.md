# Stitch 提示词 · Ozon ERP 新版 UI（2027 视觉）

> 范围：租户工作台全部页面（含规划页）、浏览器插件、平台管理后台。
> 方向：现代精致 SaaS（Linear / Vercel / Raycast 质感）+ 克制而明确的动效。
> 业务字段来源：`docs/14-UI功能说明-Stitch.md`、`frontend/src/pages.ts`、`frontend/admin/App.vue`、`extension/*.html`。

## 0. 使用方法

1. **一屏一条 Prompt**。Stitch 一次只稳定生成一个屏幕，长 Prompt 会丢细节。
2. **第一条先发「§1 设计系统 + §2.1 全局壳」**，得到满意的壳后，后续每条 Prompt 开头加一句：
   `Use the exact same design system, app shell, sidebar and top bar as the "大盘" screen.`
   不必每次重贴整段设计系统；如果风格开始漂移，再把 §1 整段贴回去。
3. **先定型 5 个母版**：大盘（看板）、在线商品（表格）、AI 创建商品（向导）、订单详情（抽屉）、定价器（表单+结果）。母版满意后再批量生成其余页面。
4. **小步修改**：生成后用短指令微调（如 `Make the table rows 44px and move batch actions into a floating bottom bar`），一次只改一两处。
5. **动效说明**：Stitch 产出的是静态稿 + HTML/Tailwind 代码，动效只会以 `transition` / hover 类名的形式部分体现。完整动效规格见 §6，交给前端实现。
6. Prompt 用英文写结构、中文写界面文案，Stitch 对英文布局指令理解更稳定；所有 Prompt 已注明 `Chinese UI text`。

---

## 1. 设计系统（首条 Prompt 必贴，后续漂移时重贴）

```text
DESIGN SYSTEM — "Ozon ERP 2027"

Product: a Simplified-Chinese operations workspace for cross-border sellers on the Ozon (Russia) marketplace. Operators manage 5–100 stores and thousands of SKUs and spend all day in tables, so the UI must be calm, dense and fast to scan. Desktop-first 1440×900.

Style: modern refined SaaS in the spirit of Linear, Vercel and Raycast. Neutral zinc canvas, one confident accent, hairline 1px borders, almost no shadows (only on floating layers), crisp typography, precise alignment. No decorative clip-art, no heavy gradients on working screens.

Colors (light): canvas #FAFAFA, surface #FFFFFF, subtle surface #F4F4F5, border #E4E4E7, strong border #D4D4D8, text primary #09090B, secondary #52525B, muted #A1A1AA. Accent "Ozon Blue" #005BFF (hover #0047CC, tint background #EBF2FF). Highlight "Ozon Magenta" #F91155 used ONLY for AI features and HOT/new badges. Semantic: success #16A34A, warning #D97706, danger #DC2626, info #0284C7, neutral #71717A.
Dark mode variant: canvas #09090B, surface #111113, border #27272A, text #FAFAFA / #A1A1AA, accent #3B82F6.

Typography: Inter or Geist for Latin, PingFang SC / HarmonyOS Sans SC for Chinese, Geist Mono / JetBrains Mono with tabular numbers for prices, SKUs, IDs and counters. Scale 12/13/14/16/20/24/32. Table text 13px, page title 20px semibold, KPI numbers 28px mono semibold.

Shape & spacing: radius 12px cards, 8px buttons/inputs, 6px tags, full-round pills and avatars. 4-pt grid; page padding 24px; card padding 20px; gaps 16px. Inputs and buttons 36px high (32px compact).

Components (shadcn/ui-like):
- Buttons: primary solid blue, secondary white with border, ghost, destructive red; icons from Lucide, 16px, 1.5 stroke.
- Status tags: soft pills = 10% tinted background + colored text + 6px leading dot.
- Status tabs: underline tabs with small count chips, e.g. 全部 1,284 · 销售中 96.
- Filters: one compact row of filter chips ("店铺：3 家 ✕", "售价 ₽1,000–5,000 ✕") + "+ 添加筛选" button + search input; advanced filters in a popover.
- Tables: sticky header on #FAFAFA, 44px rows (density toggle 36/44/52), row hover #F4F4F5, selected row #EBF2FF, checkbox first column, 40×40 rounded thumbnails, numbers right-aligned mono, fixed right action column with ghost icon buttons and a "⋯" menu, column settings icon.
- Batch actions: a floating dark pill bar at bottom center: "已选 12 项 | 改价 改库存 改重量 归档 ⋯ | ✕".
- Drawers slide from the right (720px), modals centered (560px), toasts bottom-right, command palette ⌘K.
- Empty state: small line icon, one sentence, one primary button. Loading: shimmering skeleton rows.
- Disabled-by-plan buttons: greyed with a small lock icon and tooltip ("需要 VIP 月卡" / "毛豆不足").

Data conventions: Ruble ₽ is the main currency, CNY ¥ shown as weaker secondary text; negative profit in red; dates "2026-11-20 21:48"; product titles in Russian Cyrillic with a Chinese subtitle; realistic sample data (stores like 莫斯科旗舰一店, 圣彼得堡家居馆).

Motion (render as CSS transitions in code): 150ms ease-out hover/press, 200ms drawer and modal slide+fade, tab underline slides between tabs, table rows fade in with 20ms stagger, KPI numbers count up, progress bars animate width, skeleton shimmer, respect prefers-reduced-motion.

All UI text in Simplified Chinese.
```

---

## 2. 租户工作台

### 2.1 全局壳 + 大盘（第一屏，母版）

```text
[Paste DESIGN SYSTEM above first]

Screen: "大盘" — the home dashboard inside the full app shell. Desktop 1440×900, light theme, Chinese UI text.

App shell:
- Left sidebar 232px, white, hairline right border, collapsible to 64px icon rail. Top: square blue logo mark "O" + "Ozon ERP" + small muted "跨境运营工作台". Nav groups with Lucide icons: 大盘, 商品 (expanded submenu: 在线商品, 商品透视, 采集箱, 收藏夹, AI 精铺, 商品刊登, 上架记录, 跟卖巡查), 订单, 促销, 广告, 贴单预报, 选品, 店铺, 货源, 工具, 会员, 设置. Active item: blue text on #EBF2FF with a 2px left indicator. Bottom: 浏览器插件 card ("v1.9.7 已连接" green dot), 帮助中心, collapse button.
- Top bar 56px, translucent white with backdrop blur, sticky: store switcher button "莫斯科旗舰一店 ▾" with green status dot; centered command search "搜索货号、订单号、功能… ⌘K"; right: chip "⚡ 1,200 毛豆", chip "VIP 月卡 · 剩余 18 天", task icon with badge 3, bell with badge 5, theme toggle, avatar "陈".

Page content:
- Header: title "运营大盘", muted line "统计范围：12 家已授权店铺 · 汇率 1 CNY = 13.70 RUB · 更新于 2 分钟前"; right: date segmented control 今日/7天/30天, secondary button "同步全店数据", primary button "+ 新建 AI 商品".
- Row 1: 5 KPI cards: 今日订单 342 (+14.2%), 今日销售额 ₽482,650 (约 ¥35,230), 预估净利润 ₽106,180 (净利率 22.0%), 待备货货件 32 (warning tag "6 单 4 小时内超时"), 任务异常 4 ("批量改价 3 · 上架失败 1"). Each card: label, big mono number, delta pill, tiny sparkline.
- Row 2 (2:1): "近 30 天订单与销售趋势" combined bar (订单) + line (销售额 ₽) chart with soft blue area; "店铺销售额 TOP5" ranking with thin horizontal bars and status dots, one store marked red "API 失效".
- Row 3 (1:1): "待办事项" list (等待备货 32, 待打印面单 18, 退货待处理 7, API 失效店铺 1, 失败任务 4) each with count and chevron; "快捷入口" 3×2 tile grid (在线商品管理, 采集箱上架, 打印面单, Ozon 定价器, 新建采购单, SKU 批量上架) with icons and one-line descriptions.
```

### 2.2 入口与公开页

**U-01 登录**
```text
Use the same design system. Screen: "登录" for Ozon ERP. 1440×900, Chinese UI text.
Split layout. Left 56%: deep near-black panel (#09090B) with a subtle animated blue-to-magenta mesh glow in one corner and a faint grid pattern; logo "Ozon ERP"; headline "把 Ozon 店铺搬进一个中文工作台"; one-line description; three feature rows with icons: AI 俄文精铺 / 智能履约打单 / 跟卖巡查踢跟; a floating glass card mock showing a mini KPI "今日销售额 ₽482,650 ↑9.8%". Footer "© 2026 Ozon ERP".
Right: centered 380px form on #FAFAFA: title "欢迎回来", muted subtitle "使用主账号或子账号登录"; segmented tabs 密码登录 / 验证码登录; inputs 手机号 / 邮箱, 密码 (show/hide icon); row "记住我 7 天" + link "忘记密码？"; full-width primary button "登录"; divider; secondary links "注册新账号 · 免费定价工具". Inline red error text under fields, not popups.
```

**U-02 注册 / U-03 找回密码**
```text
Same design system and same split layout as "登录". Screen: "注册". Right form: 手机号, 短信验证码 (inline "发送验证码" button with 60s countdown state), 密码 with a 3-segment strength meter (弱/中/强), 确认密码, collapsible "邀请码（选填）", agreement checkbox, primary "注册并登录".
Then generate a second variant "找回密码": a 3-step indicator (验证手机 › 设置新密码 › 完成) above the form; step 2 shown active.
```

**U-04 公开定价页 / U-05 公开利润页**
```text
Same design system, NO sidebar. Screen: "Ozon 定价计算器（公开版）". Minimal top bar: logo, "参考汇率 1 CNY = 13.70 RUB", button "登录工作台".
Two columns. Left 520px form card "成本与利润参数" with small "输入变更自动重算" hint: category combobox "消费电子 / 蓝牙耳机 · 售价 > 5000₽ (15.00%)", inputs with unit suffixes 采购价 ¥, 国内运费 ¥, 长/宽/高 mm in one row, 重量 g; logistics as 4 selectable cards (OGL 陆运特快 推荐 12–16 天 ¥16.40, GUOO 专线, ChinaPost 挂号, CEL 空运) with selected blue ring; 划线折扣 %, 广告占比 %, 目标利润率 slider with value bubble.
Right sticky result card: segmented control 正算售价 / 反算利润; huge mono "₽ 1,890" with copy button, struck-through 划线价 ₽2,908, "折合 ¥137.96 · 净利润 ¥34.49 (25.0%)"; a horizontal stacked cost bar (采购 / 佣金 / 物流 / 利润) with legend; logistics comparison table (方案 / 时效 / 运费 / 建议售价) with best row highlighted; amber warning callout when commission band changes.
Also produce the reverse variant "反算利润": input 目标售价, output 利润 big number (red if negative), donut of 利润率, waterfall of costs.
```

### 2.3 全局组件

**U-07 店铺切换器 + ⌘K 命令面板**
```text
Same design system and app shell. Show the dashboard dimmed with two floating layers:
1) Store switcher popover (360px) anchored to the top-bar store button: search input, row "全部店铺 (12)", grouped lists ("莫斯科分组", "家居分组") with checkboxes, status dots, Client-Id suffix in mono, one disabled row with red tag "API 失效"; footer links "管理店铺 · 新建分组".
2) Command palette (640px, centered, soft shadow, backdrop blur): input "输入货号、订单号或命令…", sections 最近 / 商品 / 订单 / 操作 (e.g. "批量改价", "同步订单", "打开定价器") with keyboard hints ↵ ⌘1 on the right.
```

**U-08 任务中心**
```text
Same design system and app shell. Screen: "任务中心" page plus an open right drawer (480px).
Drawer: tabs 进行中 3 / 已完成; stacked task cards: type tag (批量改价 / SKU 批量上架 / 打印面单 / 导出), title "批量改价 · 128 个商品", animated progress bar "66% · 成功 84 / 失败 1 / 待处理 43", status pill (执行中 blue pulsing dot, 部分失败 amber, 成功 green), actions 取消 / 重试失败项 / 下载结果.
Page behind: header "任务中心" + subtitle "超过 2 秒的批量操作都会在这里追踪"; status tabs 全部 / 排队中 / 执行中 / 成功 / 部分失败 / 失败 / 已取消; table: 任务编号 (mono #TSK-9942), 业务类型, 所属店铺, 进度 (mini bar + 84/128), 状态, 成功, 失败, 创建时间, 操作.
Also include a nested detail panel state: failed items list with target ID, reason, and collapsible raw platform error JSON.
```

**U-09 消息中心**
```text
Same design system and app shell. Screen: "消息中心". Header right: "全部标为已读". Left 220px category list with unread counts: 全部 5, 系统公告 1, 订单提醒 2, 店铺健康 1, 异步任务 1, 计费 0. Right: message list rows with unread blue dot, category icon, bold title, 2-line muted summary, time, and an action button (去处理 / 查看费率 / 前往备货). Example: "叶卡捷琳堡优选 API 密钥校验失败 — Client-Id 1094823 返回 401…". Selecting an announcement opens a right drawer with a colored importance strip and rich text.
```

### 2.4 大盘扩展

**U-11 数据大屏**
```text
Same design system, DARK mode, full screen, no sidebar. Screen: "数据大屏". Canvas #050608 with subtle grid and blue glow. Top: title "Ozon ERP 实时经营大屏", live clock, "退出全屏". Three columns: left — 今日订单 / 今日销售额 / 今日利润 big glowing mono counters + Russia region heat map placeholder (买家地域分布); center — large real-time trend chart + a scrolling live order feed (each new row fades in from the top: 货件号, 店铺, 金额 ₽, 时间); right — 商品 TOP10, 品类 TOP, 店铺 TOP as horizontal bars. Thin animated borders on cards.
```

### 2.5 商品

**U-12 在线商品（表格母版）**
```text
Same design system and app shell, sidebar "商品 › 在线商品" active. Screen: "在线商品". 1440×900.
Header: title "在线商品" + muted chip "今日上品额度 142 / 500"; right buttons: 同步店铺, 批量工具 ▾, 导出, column-settings icon.
Status underline tabs with count chips: 全部 1,284 · 销售中 96 · 准备出售 12 · 待修改 8 · 错误·无SKU 3 · 已下架 40 · 已归档 12.
Filter row: chip "店铺：3 家 ✕", search "货号 / 标题 / SKU", chip "售价 ₽1,000–5,000 ✕", "+ 添加筛选", sort dropdown "按创建时间倒序", text button 重置.
Table: checkbox, 主图 40×40, 商品名称 / 货号 (Russian title 2-line clamp + Chinese subtitle + mono "OZ-2026-8841 · SKU 88412031"), 店铺 (with dot), 状态 pill, 售价 ₽, 划线价 ₽ (struck muted), 库存 (red when 0), 重量 g, 佣金率 %, 货源价 ¥ (muted), 创建时间, action icons 编辑 / 同步 / 货源 / ⋯. Two rows selected.
Floating dark batch bar at bottom center: "已选 2 项 | 改价 改库存 改重量 下架重上 搬家 更新图片 加入巡查 归档 | ✕".
Pagination footer "共 1,284 条 · 每页 20 条".
```

**U-13 批量操作弹窗族**
```text
Same design system. Generate one screen showing 4 modals side by side on a dimmed canvas (each 520px):
1) "批量改价" — segmented mode 固定价 / 按比例 / 差额, value input with ₽ or %, 划线价比例 %, 最低价策略 radio (按售价 90% / 手动填写), info callout "将修改 128 个商品，其中 6 个正在参加促销", footer 取消 / 提交任务.
2) "批量改库存" — mode 按值 / 增量 / 覆盖, stock input, warehouse multi-select grouped by store.
3) "更新图片" — draggable thumbnail grid with "主图" badge on the first, add tile (本地上传 / URL), hint "首图必填，建议 ≥ 1000×1000".
4) "商品搬家" — target store radio list, conflict strategy (货号加后缀 / 跳过并报错), preview table of conflicts.
```

**商品透视（/product/eye）**
```text
Same design system and app shell. Screen: "商品透视" — per-product sales analytics synced from Ozon. Header right: "同步商品销售分析" button. Filters: 商品名称, 商品 SKU, ABC 分类 (A/B/C chips), date range, metric range inputs. KPI strip: 曝光, 访客, 加购转化, 下单量, 销售额 ₽. Table: product cell, ABC class badge (A green / B amber / C grey), 曝光, 点击率, 加购率, 订单, 销售额, 均价, 退货率, a 14-day sparkline column; row click expands a history chart panel (EyeHistory) with multi-metric lines.
```

**U-14 采集箱**
```text
Same design system and app shell. Screen: "采集箱". Header: title + buttons "链接采集", primary "一键导入 Ozon (已选 2)". Platform tabs with counts: 全部 186 · 1688 94 · 淘宝/天猫 42 · 拼多多 28 · Ozon 跟卖 22. Toolbar: search, rule-tag filter, view toggle 卡片 / 表格.
Card grid (4 per row): image 1:1 with platform badge top-left and colored rule tag (e.g. "高利润"), title 2 lines, price ¥38.50 mono, "3 个 SKU", "已导入" green badge on one card; hover reveals overlay actions 导入 Ozon / AI 编辑 / 删除 with smooth fade.
Empty state variant text: "采集箱是空的 — 安装浏览器插件，在 1688 商品页点「采集」".
```

**U-15 收藏夹 + 一键上架弹窗**
```text
Same design system and app shell. Screen: "收藏夹". Filters: "搜索 SKU 或商品标题", 选品规则标签, 上架提交状态. Header actions: 批量上架, 导出, destructive "清空". Table: 商品 (image + title), SKU, 售价 ₽, 月销量, 跟卖最低价, 规则标签, 上架状态, 收藏时间, actions.
Open modal "一键上架到 OZON" (640px): 目标店铺, 品牌, 图片顺序 (保持 / 打乱), 水印 template select with "+ 新建水印模板", 货号字母前缀, a per-item price table, footer "预计消耗 0 毛豆 · 提交上架".
```

**U-16 AI 精铺任务列表**
```text
Same design system and app shell. Screen: "AI 精铺". AI features use the magenta highlight. Header: chip "预计消耗：标题 2 · 每图 5 毛豆", primary "✦ 新建 AI 商品" (magenta-to-blue subtle gradient border). Tabs: 草稿 · 生成中 · 已刊登 · 失败. Card grid: source thumbnail, Russian title with toggle 俄/中, status (草稿 / 生成中 45% with shimmering progress / 待确认刊登 / 已刊登 / 失败), 毛豆 cost, actions 继续编辑 / 查看失败 / 删除.
```

**U-17 AI 创建商品（向导母版）**
```text
Same design system and app shell. Screen: "AI 创建商品". Top stepper: ✓ 选择货源 › ✓ 类目与属性 › 3 AI 俄文文案 (active) › 4 图片处理 › 5 价格与刊登; connecting line animates as steps complete.
Left main card "步骤 3：AI 俄文标题与描述": field "俄文商品标题 *" with counter 74/200 and magenta "✦ AI 重写" button; muted 中文对照 line; textarea "俄文详情描述" with Russian text and a shimmer overlay state while regenerating; keyword tag input (наушники беспроводные, TWS шумоподавление, Bluetooth 5.3); button "重新生成全部文案（消耗 2 毛豆）".
Right sticky "Ozon 前台商品卡预览": product image, price "1 890 ₽" with struck "2 990 ₽", Russian title, rating stars, category line.
Sticky bottom bar: 上一步, 保存草稿, primary "下一步：图片处理".
Also render step 2 variant: category cascader + dynamic attribute form with required asterisks, dictionary selects, missing fields highlighted amber.
```

**U-18 AI 编辑**
```text
Same design system and app shell. Screen: "AI 编辑商品". Split view: left 40% read-only "原始数据" (collapsible sections: 标题, 描述, 属性, 图片); right 60% editable fields with inline diff highlights (green added text). Top toolbar: "✦ 重新生成全部", "仅标题", "仅描述", cost hint in 毛豆, primary 保存.
```

**U-19 识图上架**
```text
Same design system and app shell. Screen: "识图上架". Large dashed drop zone with camera icon "拖拽或点击上传，支持 jpg/png，单张 ≤10MB，可多选". Below, uploaded image cards in a grid: each card shows the image and a result area that animates from "识别中…" skeleton to match result (匹配商品名, 相似度 92% bar, 类目, 预估售价 ₽); actions 加入草稿 / 重新识别 / 删除. Sticky footer "已选 6 张 · 批量加入 AI 草稿".
```

**U-20 SKU 批量上架 / 商品刊登**
```text
Same design system and app shell. Screen: "商品刊登 · SKU 批量上架". Header right: "下载模板".
Left 60%: tabs 文本粘贴 / 上传 CSV·Excel; monospace code-style textarea with line numbers ("258846372,1890,OZ-2026-001" …); a format help card listing 4 formats (SKU | SKU,售价 | SKU,售价,货号 | SKU,售价,划线价,货号) and "单次 ≤ 300 个，提交间隔 3 分钟".
Right 40% "上架参数": 目标店铺 multi-select, 售价模式 segmented (固定价 / 原价×倍数 / 浮动), 划线价比例 %, 货号规则 (前缀+SKU / SKU+随机码), 水印模板, 默认库存, 默认重量 g.
Validation section: pills "有效 128" green, "无效 2" red + small table (行号, SKU, 售价, 货号, 原因).
Sticky bottom bar: "预计消耗 0 毛豆", primary "提交上架 (128)"; disabled variant with countdown "2:41 后可再次提交".
```

**U-21 上架记录**
```text
Same design system and app shell. Screen: "上架记录". Header: "刷新状态". Table: 批次 / 标题 (e.g. "SKU 批量上架 #IMP-4021"), 目标店铺, 通道 tag (API / Cookie / 插件 / 搬家), 状态 pill, 进度 126/128 mini bar, 失败原因 (truncated, hover shows popover with raw error), 耗时, 创建时间, actions 查看明细 / 修复图片 / 重试 / 删除. Right drawer variant: per-SKU result table + collapsible raw JSON response.
```

**U-22 跟卖巡查**
```text
Same design system and app shell. Screen: "跟卖巡查". Three stat cards: 巡查商品 148, 今日巡查 420, 今日成功踢跟 19. Toolbar: "加入巡查", "巡查配置", primary "创建巡查任务". Running task banner: "巡查中 12 / 40" with progress and 停止 button, note "明细保存在浏览器本地". Table: 主图, 商品 / SKU, 我的价格 ₽, 跟卖最低价 ₽ (red if lower than mine), 跟卖最高价, 跟卖人数, 已踢次数, 最后巡查时间, actions 单次巡查 / 立即踢跟 / 移出.
Modal "创建巡查任务": 店铺, SKU list textarea, 踢跟模式 秒踢 / 隔天踢, read-only 并发与间隔 "随机 3–8 秒".
```

**U-23 下架重上**
```text
Same design system and app shell. Screen: "下架重上". An explainer card at top (what it does, impact), amber notice "重上后约 5 分钟内可见审核结果". Store select + status filter, product table with checkboxes, sticky footer primary "一键重上（提交任务）".
```

### 2.6 订单

**U-24 我的订单 + U-25 订单详情抽屉（抽屉母版）**
```text
Same design system and app shell, "订单 › 我的订单" active. Screen: "我的订单（FBS / rFBS）" with an open detail drawer.
Header buttons: 同步订单, 拉取最新待备货, 导出 ▾. Status tabs: 全部 335 · 等待备货 32 · 等待发运 18 · 运输中 64 · 已签收 210 · 已取消 9 · 仲裁 2. Filters: 店铺, 取消原因, 下单时间, keyword 货件号/订单号/买家.
Table rows have a 4px colored left marker (user color label); columns: 货件号 / 订单号 (mono 48219044-0021-1), 店铺, 状态 pill + muted sub-status, 履约 tag FBS/rFBS, 金额 ₽, 佣金, 物流费, 预估利润 (green +₽412 / red −₽85), 买家 / 仓库, 追踪号, 下单时间, actions 备货 / 打印面单 / 详情 / ⋯.
Right drawer 720px "货件 48219044-0021-1" with status pill and "汇率 2026-11-20 · 1 CNY = 13.70 RUB": tabs 概览 / 商品明细 / 买家（脱敏）/ 金额与利润 / 物流轨迹 / 消息记录 / 操作日志. 概览 shows a horizontal timeline 下单 → 备货 → 发运 → 签收 (current step pulsing), 4 metric tiles (货件金额 ₽1,890.00, 平台佣金 −₽283.50, 物流费用 −₽224.68, 预估净利润 +₽412.00), warehouse and tracking number, sticky footer buttons 备货 / 拆分 / 发消息 / 取消订单 (destructive).
```

**订单操作弹窗**
```text
Same design system. One screen with 3 modals: "一键备货" (store → default warehouse mapping table editable, exception list: 无仓库 / 无库存 / 状态不符); "拆分货件" (product rows with quantity steppers); "取消订单" (required reason select, note, red confirm "此操作不可恢复，影响 1 个货件").
```

**U-26 FBP 订单**
```text
Same design system and app shell. Screen: "FBP 订单（平台仓履约）". Same structure as "我的订单" but without 备货/拆分. Header: 同步 FBP 订单, 导出. Table: 货件号, 店铺, 平台仓 (e.g. 霍鲁格里诺仓), 状态, 金额 ₽, 下单时间, actions 货源 / 详情 / color label.
```

**U-27 退货申请**
```text
Same design system and app shell. Screen: "退货申请" with an open processing drawer. Table: 退货号 RF-882910, 货件号, 店铺, 原因, 买家, 金额 ₽, 申请时间, 状态 pill (待处理 amber / 已同意 green / 已拒绝 grey / 部分退款 / 全额退款 blue).
Drawer "处理退货 RF-882910": buyer message in a quote block (Russian text with Chinese translation toggle), evidence photo gallery thumbnails with lightbox, 补偿/退款金额 ₽ input, action buttons only for platform-allowed actions: 同意退货, 部分退款, 全额退款, 拒绝 (requires reason select + note).
```

**U-28 OGL 组包**
```text
Same design system and app shell. Screen: "OGL 组包" with a 3-step create drawer (900px). List table: 发运单号 CAR-20261120-08, 仓库, 状态, 货件/容器 "42 件 / 3 箱", 出发日期, 配送方式, 打印状态, actions 下载货位标签 / 拣货单 / 打印.
Drawer steps: ① 选择仓库 + 出发日期 ② 勾选待组包货件 (table with select-all, selected count) ③ 配送方式 cards + 车辆信息 + 通行证 (到达时间 HH:mm, 货位数) and a pre-submit checklist with green ✓ / red ✗ rows. Documents area with PDF thumbnails (交接单, 容器标签).
```

**U-29 买家黑名单 / U-30 消息模板 / U-31 发送记录**
```text
Same design system and app shell. Generate "消息模板": left 300px template list (name, enable switch, "适用 4 家店铺"); right editor: 俄文正文 rich text with variable chips {posting_number} {buyer_name} insertable from a menu, 中文对照 panel, 自动发送 switch, 适用店铺 multi-select, primary 保存.
Then variant "买家黑名单": table 买家 ID, 买家名, 标记原因 (multiple tags), 备注, 标记时间, actions; header "+ 添加买家" and a gear for reason dictionary.
Then variant "消息发送记录": table 货件号, 店铺, 模板, 状态 (待发/成功/失败), 发送方式 (手动/自动), 失败原因, 时间, action 重发.
```

### 2.7 促销 / 广告

**U-32 促销活动（+ U-33 / U-34）**
```text
Same design system and app shell. Screen: "促销活动". Header: "同步平台活动". Tabs: 平台活动 8 · 自动添加规则 · 促销中商品 142 · 自动删促销.
Activity card grid: type tag (官方大促 / 加购折扣), status (进行中 green / 即将开始 blue), title "黑色星期五 · 冬季大促专场", date range "2026-11-18 ~ 11-30", "折扣 ≥ 15%", stats "已参加 42 · 可参加候选 128", buttons 查看候选 / 一键参加 / 退出.
Open drawer "候选商品": table 主图, 名称, 现价 ₽, 活动价 ₽ (editable), 活动库存, 最大折扣, 评分, 可参加 ✓; batch "加入活动".
Also render "促销中商品" tab: table 商品, 活动, 活动价, 原价, 折扣, 加入方式 (手动/自动/插件), 状态, 退出.
```

**U-35 广告活动 / U-36 广告详情**
```text
Same design system and app shell. Screen: "广告活动". If Performance API not authorized, show an inline connect card "授权 Ozon Performance 账户" at top. KPI row: 今日花费 ₽12,480, 曝光 184,200, 点击 6,447, CTR 3.50%, 广告订单 89, ACOS 7.4%. Table: 活动名称, 店铺, 状态 switch (投放中/已暂停), 投放位置, 策略, 周预算 / 已花费 with progress bar, 曝光, 点击, CTR, 订单, actions 调预算 / 详情. Header primary "+ 创建广告活动".
Then variant "广告详情": title + status switch + inline-editable budget, metric tiles, two charts (花费与订单, 曝光与点击), product table (SKU, 名称, 出价 editable, 竞争出价, 曝光, 点击, 订单), right card "分时策略" with select and 绑定/解绑.
```

**U-37 CPO 列表 / U-38 分时策略**
```text
Same design system and app shell. Screen: "分时策略". Left 300px strategy list (name, "已绑定 4 个活动", enable switch, "+ 新建"). Right editor: name input, enable switch, a 24-hour timeline bar (MSK) split into draggable colored segments labeled "00:00–08:00 ×0.70", "08:00–17:00 ×1.00", "17:00–24:00 ×1.35" with drag handles; slot table (时段 / 出价系数 / 动作 关闭广告 toggle); bound campaigns table (店铺 / 活动 / 基准出价); collapsible 执行日志. Disabled note "自动策略活动不支持改出价". Header primary 保存策略.
Variant "CPO 列表": table SKU, 商品, 店铺, CPO 开关, 出价, 胡萝卜开关 (mutually exclusive warning tooltip), 更新时间; batch toggle "最多 500 个".
```

### 2.8 贴单预报

**U-39 待预报订单 / U-40 预报记录**
```text
Same design system and app shell. Screen: "待预报订单". Header primary "批量校验并预报". Table: 货件号, 店铺, 履约方式 tag (采购直发 / 库存直出 / 云仓), 目标云仓, 商品数, 预检状态 (可预报 green / 不可预报 red with reason), action 立即预报.
Drawer "预报 48219044-0021-1": precheck checklist (店铺云仓开关 ✓, 仓库 ✓, 余额 ✓, 货件状态 ✗ with reason), 快递单号 input, submit; result state with 预报号 or failure reason.
Variant "预报记录": table 预报号, 货件号, 店铺, 履约方式, 目标仓库, 状态, 失败原因, 时间, actions 查看 / 重试.
```

### 2.9 选品

**U-41 榜单选品**
```text
Same design system and app shell. Screen: "榜单选品". Filter row: 类目 tree select, sort segmented GMV / 销量 / 增速, date range, price range, 履约方式. Table: rank badge (1–3 gold/silver/bronze), 主图, 商品名 (Russian + Chinese), 类目, 品牌, 售价 ₽, 30 日销量, 30 日销售额 ₽, 增速 (↑42.6% green / ↓ red), 浏览量, 加购转化, 配送天数, 上架日期, actions 采集 / 收藏 / 加入监控. One row expanded showing a 7-day mini trend chart.
```

**U-42 类目分析 / U-43 关键词查询 / U-44 跟卖监控**
```text
Same design system and app shell. Screen: "类目分析". Header: 类目同步店铺 select, 统计日期, buttons "同步市场统计", "导入市场统计文件". Left 280px searchable category tree with revenue badges. Right: KPI cards 销售额 / 销量 / 均价 / 卖家数 / 品牌集中度 / 退货率; metric filter chips; category comparison table with inline bars; button "进入榜单".
Variant "关键词查询": big search input (俄文/中文, auto-translate shown), result table 关键词, 中文释义, 搜索量, 趋势 sparkline, 竞争度 meter, 相关商品数, actions 复制 / 加入监控.
Variant "跟卖监控": table SKU, 商品, 来源店铺, 平台售价, 我的价格, 我的划线价, 状态 switch, actions; header "批量导入" (粘贴 SKU+目标价 / xlsx) and "导出".
```

### 2.10 店铺

**U-45 店铺列表 + 添加店铺弹窗**
```text
Same design system and app shell. Screen: "店铺" with "授权店铺" modal open. Header: 批量校验, 同步余额, 同步仓库, primary "+ 授权店铺". Stat strip (5 compact cards): 店铺总数 12, API 异常 1 (red), 密钥将过期 2 (amber), Cookie 失效 3, 可添加额度 8.
Table: ★ default store star, 店铺名称, Client-Id (mono), API 状态 dot+text, Cookie 状态, 币种, 余额 ₽ (mono), 仓库数, 商品限额, 水印, 备注, 添加时间, actions 校验 API / 编辑 / ⋯ (通知订阅, 绑定水印, 分组, 删除).
Modal "授权店铺" 560px: 店铺名称, Client-Id, Api-Key (masked with paste button), 结算币种 select (RUB/CNY/USD/EUR/KZT/BYN), 设为默认 switch, collapsible "Cookie 导入（可从浏览器插件获取）", 备注; footer primary "校验并保存"; error state showing raw Ozon error in a collapsible code block + "仍然添加".
```

**U-46 店铺分组 / U-47 经营分析 / U-48 OZON 分析**
```text
Same design system and app shell. Screen: "经营分析". Header: store multi-select, date range "2026-10-21 ~ 2026-11-20", metric switch. KPI row: 30 日销售额 ₽12,480,900, 订单数 8,420, 客单价 ₽1,482, 退款率 2.4%, 广告费占比 7.8%. Charts: 销售额与订单趋势 (area+bar), 类目占比 donut. Bottom: "热销商品 TOP 20 利润核算" table (商品, 销量, 销售额, 净利率 with colored bar).
Variant "店铺分组": table 分组名称, 店铺数, 默认库存, 自动库存 switch, 默认 tag, 备注, actions 编辑 / 成员 / 设为默认 / 删除; members drawer with two-column transfer list (可选店铺 ⇄ 已选店铺).
Variant "OZON 分析": metric chips multi-select (ordered_units, revenue, session_view, conv_tocart_pdp…), dimension switch (日期 / 类目 / 商品), chart, ABC table with A/B/C color blocks and cumulative % bar.
```

### 2.11 货源

**U-49 1688 授权 / U-50 1688 选品铺货**
```text
Same design system and app shell. Screen: "1688 选品铺货". Search bar with tabs 关键词 / 以图搜 / 链接, primary "搜索 1688". Result grid cards: image, title, price range "¥35.00 ~ 42.00", "起订量 2 件 · 月销 1.2w+", supplier with badge, button "采集到采集箱" (turns to ✓ 已采集 with a check animation). Floating cart-style chip at right bottom "已加入采集箱 8 →".
Variant "1688 授权账号": account cards (账号名, memberId mono, 授权状态, 到期时间, actions 重新授权 / 校验 / 删除), header "+ 授权新账号" and an info card with copyable callback URL.
```

**U-51 采购单 / U-52 采购需求 / U-53 货源库**
```text
Same design system and app shell. Screen: "货源库". Header: 新增, 导入 xlsx, 下载模板, 批量保存. Table: 商品货号 (mono), 商品名称, 来源平台 tag (1688/淘宝/拼多多/其他), 采购价 ¥, 供应商, 货源链接 (external-link icon), 包裹重量 g, 备注, 更新时间, actions. Modal "新增货源" with fields 商品货号*, 商品名称*, 货源平台, 采购价 (CNY)*, 供应商, 货源链接 (https validation), 包裹重量 g, 备注.
Variant "采购订单": table 采购单号, 平台, 供应商, 状态, 总金额 ¥, 实付, 物流单号, 下单时间, 关联货件数, actions 详情 / 关联货件 / 催发货 / 物流轨迹; drawer with items, linked postings and a vertical logistics timeline.
Variant "采购需求": status tabs 待采购 / 部分采购 / 已采购 / 已到货 / 已取消; table 货件号, SKU, 商品, 需求数量, 已采购, 货源价, 关联采购单, actions; header "按店铺生成采购单".
```

### 2.12 工具

**U-54 定价器 / U-55 利润计算器**
```text
Same design system and app shell, "工具 › 定价器" active. Screen: "Ozon 定价器". Same two-column form + sticky result layout as the public pricing page, plus: result card footer buttons "保存为定价方案" and "按方案批量改价"; small "RUB / CNY 汇率 13.70" chip. Include tabs at top: 定价器 · 利润计算器 · 物流查询 · AI 对话 · 水印管理.
```

**U-56 17TRACK / U-57 DeepSeek 对话 / U-58 水印管理**
```text
Same design system and app shell. Screen: "水印管理". Left 280px template list (thumbnail preview, name, type tag 文字/图片). Right editor: large checkerboard canvas preview with a sample product photo and live watermark; controls: 类型 segmented, 文字内容 / 图片地址 (HTTPS), 3×3 position picker grid, 不透明度 slider, 相对宽度比例 slider, 字号, 颜色 swatch; primary 保存. Bottom: "批量应用到商品" + 处理日志 table.
Variant "物流查询": multi-line tracking number input, results list with carrier logo, status pill, latest event, update time, expandable vertical timeline.
Variant "AI 对话": left conversation list (新建/重命名/删除), right chat stream (user bubbles right in blue, AI left on #F4F4F5 with code blocks and copy buttons), top bar model name + "本次消耗 3 毛豆", bottom composer with attachment and send.
```

### 2.13 会员与设置

**U-59 会员中心**
```text
Same design system and app shell. Screen: "会员中心". Top row: current plan card (dark #09090B card with subtle blue glow, "VIP 月卡", 剩余 18 天 progress ring, 权益 list: 20 家店铺 · 每日上品 500 · 2 台设备) + 毛豆 balance card (1,200 毛豆, "今日 AI 已消耗 48", primary 立即充值).
Plan cards row (5): 试用, 小月卡 ¥99, 专业月卡 ¥199 (推荐, accent border, slight lift), 季卡 ¥499, 企业年卡 ¥1,699 — price, struck original price, feature checklist, CTA (当前套餐 / 升级). Below: 权益对照表 with checkmarks; "卡密 / 激活码兑换" segmented input XXXX-XXXX-XXXX-XXXX + 兑换 button + 兑换记录 table. Recharge modal variant: amount tiles, 微信 / 支付宝 / 卡密, QR code with countdown.
```

**U-60 设备管理 / U-61 账号设置 / 浏览器插件中心**
```text
Same design system and app shell. Screen: "设置". Left vertical tabs: 个人资料, 修改密码, 设备管理, 浏览器插件, 邀请, 关于.
Active tab "设备管理": amber banner "当前设备数已达上限 2 / 2"; table 设备名称 (MacBook Pro · Chrome + "当前设备" tag), 设备 ID (mono truncated), 最近 IP (+ city), 最后活跃, action 移除设备.
Variant tab "浏览器插件": hero card "Ozon ERP 助手 · v1.9.7" with connection status (已连接 green / 未连接), buttons 下载安装包 / 连接插件; 4-step install guide with numbered circles (下载 → 解压 → 开发者模式加载 → 在此页点击连接); capability cards (商品采集, 识图同款, 跟卖巡查, 店铺授权, 卖家填表, 投诉辅助).
Variant tab "个人资料": avatar upload, 昵称, 手机号 masked with 改绑, 邀请码 copy, password form with strength meter.
```

---

## 3. 浏览器插件（Chrome / Edge MV3）

插件界面尺寸小、在别人的网站上出现，风格要更紧凑：同一套色板与字体，圆角缩到 8/6，高度 32px 控件。

**P-01 插件弹窗 popup（360×560）**
```text
Use the same design system but compact (32px controls, 13px text). Screen: Chrome extension popup 360×560 "Ozon ERP 助手". Header: blue logo mark, name, version "v1.9.7", connection dot. Status card: "已连接 · 陈志远跨境" (or "未连接" amber state). Info rows (label left, mono value right): ERP 地址 erp.example.com, 已采集 186, 店铺 / 日刊登额度 12 · 142/500. Toggle row "商品页信息增强". Buttons stacked: primary "打开插件工作台", secondary "打开 ERP 插件中心", "采集参数设置", "连接设置与诊断", text link red "断开当前账号". Subtle fade-in of rows.
```

**P-02 商品页浮层（内容脚本，注入到 Ozon / 1688 商品页）**
```text
Same design system, compact. Screen: a mock Ozon product page (light, blurred/greyed host page) with our floating panel docked at right edge, 320px wide, rounded 12px, soft shadow, draggable header "Ozon ERP" with minimize button.
Panel content: product thumbnail + title; colored rule tag "高利润" matching collection rule; metrics grid (月销量 1,240, 月销售额 ₽2.3M, 跟卖最低价 ₽1,750, 跟卖人数 3, 上架天数 86, 重量 180g, 佣金 15%); price in ₽ with ¥ estimate; buttons primary "采集到采集箱", "收藏", "一键上架" (opens confirm window), "识图同款". Also show a small collapsed pill state "O · 采集" at the bottom-right.
Second variant: the same panel on a 1688 product page showing 价格区间 ¥, 起订量, SKU 列表 checkboxes, and "采集 3 个 SKU".
```

**P-03 插件工作台（独立标签页）**
```text
Same design system. Screen: "Ozon ERP / 浏览器工作台" full browser tab 1440×900, no ERP sidebar. Header: title + subtitle "商品采集 · 识图同款 · 跟卖巡查 · 卖家辅助", connection badge, button 连接设置.
Horizontal pill tabs: 商品采集 (active), 识图同款, 跟卖巡查, 店铺授权, 卖家填表, 投诉辅助.
Context row: "站点标签页" select (favicon + page title), 刷新标签页, "ERP 店铺" select, 刷新店铺; rule summary "已加载 4 条采集规则".
Active card "采集本页商品": explanation text, buttons 授权读取所选网站 / primary 读取本页商品 / 手动补充; result table (checkbox, 图片, 标题 / 来源, 原币种价格, 币种, 详情) with 24 rows read; sticky footer "确认采集勾选商品 (18)".
```

**P-03 变体：其余五个页签**
```text
Same screen as "浏览器工作台", generate separate variants for each tab:
- 识图同款: steps card (打开 Ozon 识图页 → 上传图片 → 读取结果), buttons, results grid with similarity checkboxes, "已读取 3 批 / 最多 5 批 · 62 条".
- 跟卖巡查: SKU textarea (每行一个, ≤200), buttons 创建并开始 / 继续 / 暂停 / 停止 (destructive) / 导出明细; live status card "巡查中 SKU 88412031 · 12/40 · 下一次 5s" with countdown ring; warning "遇到验证码会自动暂停".
- 店铺授权: numbered 3-step guide, consent checkbox, buttons 打开 Ozon 卖家后台 / primary 授权读取并加密保存, health result code block.
- 卖家填表: 刊登日志 ID input + 读取草稿, payload preview code block, per-field result list (✓ 已填 / ⚠ 需手动), result report form with confirm checkbox.
- 投诉辅助: SKU, evidence textarea, consent checkbox, buttons 打开商品人工核对 / 次日 10:00 提醒, limits note "每账号每日 ≤ 200 次".
```

**P-04 采集参数设置 / P-05 一键上架确认 / P-06 连接设置**
```text
Same design system, compact, 960px centered page. Screen: "采集参数设置". Left rule list (colored tag chip, name, priority, enabled switch, drag handle). Right form: 规则名称* (≤15 字), 标签名称* (≤6 字), 优先级, 卡片背景颜色 swatches, 是否启用, 是否自动收藏, 品牌选项, 金额条件币种, 发货模式, metric range rows (价格, 月销量, 月销售额, 跟卖最低价, 跟卖人数, 重量, 上架天数) as min–max inputs; preview of how the tag looks on a product card.
Variant "一键上架确认" (small 480×600 popup window): product preview, 目标店铺, 售价（目标店铺币种）, 货号（选填）, quota hint "今日剩余 358 · 3 分钟后可再次提交", primary 确认上架.
Variant "连接设置": sections 连接你的 ERP (ERP 根地址 input + 授权域名 button + test result), 卖家数据来源 (Ozon 卖家公司 select), 采集参数 link, 本地数据与诊断 (storage usage, export logs, clear data destructive).
```

---

## 4. 平台管理后台（/admin，8081）

与租户端同一设计系统，但更克制、更“内部工具”：深色侧栏、无毛豆/VIP 元素、显眼的环境标识、所有高危操作带「需审批」盾牌。

**A-00 后台壳 + 平台总览（后台母版）**
```text
Use the same design system with an internal-tool variation. Screen: "平台总览" of "Ozon ERP 运营后台". 1440×900, Chinese UI text.
Shell: dark sidebar 232px (#0B0B0E, text #A1A1AA, active item white on #18181B with blue left indicator). Top of sidebar: logo "A" + "ERP Admin" + red environment pill "生产". Nav: 平台总览, 用户管理, 店铺概览, 会员套餐, 会员激活码, 毛豆流水, 支付订单, 审批中心 (badge 2), 系统配置, 操作审计, 管理员. Top bar (white): page title + description, right: "审批中心 (2)", "审计日志", admin menu "ops_admin_01".
Content: KPI cards 用户总数 1,284, 活跃用户 962, 试用中 120, 已冻结 8, 今日新增 24, 授权店铺 3,410, API 异常店铺 37; charts 注册与活跃趋势, 会员等级分布 donut; lists "失败任务 TOP 用户", "API 失效店铺".
```

**A-01 后台登录（含首次初始化）**
```text
Same admin variation. Screen: "运营后台登录". Dark canvas #09090B with faint grid, centered 400px card: logo "Ozon ERP 运营后台", red pill "生产", subtitle "平台内部管理与风控审计"; inputs 管理员账号, 登录密码, TOTP 动态口令 as 6 separated digit boxes; primary "验证并进入后台"; footnote with shield icon "已启用 IP 白名单校验 · 仅限内部人员". Variant "首次初始化": same card titled "创建首个管理员" with 账号, 密码, 确认密码, TOTP QR code to scan + verify code.
```

**A-02 用户管理 + 用户详情抽屉**
```text
Same admin shell. Screen: "用户管理" with user detail drawer open. Filters: 手机号 / 用户 ID, 会员等级, 状态, 注册时间. Table: 用户 ID (mono T-10482), 手机号 (masked 138****8000) / 昵称, 会员等级 tag, 毛豆, 店铺数, 设备数, 状态 (正常 / 冻结), 最近登录, 注册时间, actions 详情 / "🛡 冻结（需审批）".
Drawer 760px: summary header (ID, 昵称, 会员, 毛豆, 状态, action buttons 开通/续期会员, 调整毛豆, 冻结, 撤销全部登录 — each with shield icon meaning approval required); tabs 资料 / 店铺 / 设备 / 毛豆流水 / 支付 / 审计; 设备 tab shows table with "移除设备".
Modal "调整毛豆": 类型 赠送/扣减, 数量, 原因* , info "提交后需另一位管理员审批".
```

**A-03 店铺概览 / 毛豆流水 / 支付订单**
```text
Same admin shell. Screen: "店铺概览": filters (状态: API 失效 / Cookie 失效 / 正常, 用户 ID), table 店铺, 所属用户, Client-Id, API 状态, Cookie 状态, 最后校验, 商品数, 订单数.
Variant "毛豆流水": table 时间, 用户, 类型 (充值/赠送/扣减/AI 消耗), 变动 (+500 green / −5 red mono), 变动后余额, 关联业务, 备注.
Variant "支付订单": table 支付单号, 用户, 渠道 (微信/支付宝/卡密), 金额 ¥, 毛豆数, 状态, 第三方单号, 创建/支付时间, actions 详情 / 补单 / 退款（需审批）.
```

**A-04 会员套餐 / A-05 会员激活码**
```text
Same admin shell. Screen: "会员套餐": table 名称, 天数, 价格 ¥, 原价, 店铺上限, 每日上品, 设备上限, 赠送毛豆, 排序, 状态 switch, 编辑. Edit drawer with entitlement matrix checkboxes and numeric limits; live preview of the plan card as tenants will see it.
Variant "会员激活码": table 批次号, 套餐, 数量, 已用/未用/作废 (mini stacked bar), 有效期, 生成时间, actions 导出 / 作废 / 详情; modal "生成激活码" (套餐, 数量, 有效期) and a success state listing generated codes in mono with copy-all.
```

**A-06 审批中心**
```text
Same admin shell. Screen: "审批中心". Tabs 待我审批 2 / 我发起的 / 已处理. Approval cards: action (冻结账号 / 调整毛豆 +500 / 开通会员), 申请人 ops_admin_01, 目标 T-10482, 原因, payload summary in a small mono diff block (bean_balance 700 → 1200), remaining validity "23 小时后过期"; buttons 通过 (primary) / 拒绝 (requires comment). Note: "发起人不能审批自己的申请".
```

**A-07 系统配置**
```text
Same admin shell. Screen: "系统配置". Left list of config keys with Chinese labels: AI 功能计费, 充值毛豆换算, 物流渠道, 物流报价档位, 类目佣金展示, 佣金计算档位, 插件下载地址, 插件版本, 插件规则, Ozon 类目, Ozon 类目版本 — each with version chip "v14". Right: editor for "类目佣金展示" as an editable table (类目名称, 售价区间, FBS 佣金率, FBO 佣金率) with a toggle to raw JSON code editor; header button "🛡 保存并发布 (v2.14)" opens a before/after diff modal (two columns, red/green highlights) with conflict warning if version changed.
```

**A-08 操作审计 / A-09 管理员**
```text
Same admin shell. Screen: "操作审计". Filters: 管理员, 动作, 目标用户, 时间, 结果. Table: 时间 (mono 2026-11-20 21:10:04), 管理员, 动作 "调整毛豆余额 (+500)", 目标, 原因 "大客户活动补偿（审批 #APR-881）", 结果 pill, IP. Expanded row / drawer shows Before / After JSON side by side with diff highlighting. Subtitle "全量不可篡改审计追踪".
Variant "管理员": table 账号, 角色, 权限 (chips: admin:tenant:read, admin:config:write …), TOTP 状态, 最近登录, 状态; primary "+ 创建审批账号" modal.
```

---

## 5. 生成后自检清单

- [ ] 所有列表页：状态页签、筛选条、浮动批量条、表格、分页、空态、骨架屏齐全
- [ ] 金额：₽ 主显、¥ 弱化、等宽数字、右对齐；负利润标红
- [ ] 状态色全站一致（销售中=成功绿、待修改=警告橙、错误=红、处理中=蓝）
- [ ] AI 相关元素统一用洋红高亮，其他地方不出现洋红
- [ ] 受会员 / 毛豆限制的按钮有锁图标与 tooltip
- [ ] 危险操作红色确认弹窗，写明影响数量和「不可恢复」
- [ ] 后台：环境标识、审批盾牌、审计入口三者齐全
- [ ] 插件：紧凑尺寸、在宿主页面上视觉独立但不刺眼
- [ ] 至少导出一张暗色版本（大盘 / 在线商品）检查令牌是否成立

---

## 6. 动效规格（交给前端实现，Stitch 不会完整生成）

| 场景 | 规格 |
|---|---|
| 悬停 / 按压 | 背景与边框 150ms ease-out；按钮按下 scale 0.98 |
| 页面切换 | 内容区 fade + 4px 上移 180ms；支持时用 View Transitions API |
| 抽屉 / 弹窗 | 抽屉从右 slide 220ms `cubic-bezier(0.32,0.72,0,1)`；弹窗 scale 0.96→1 + fade 180ms；遮罩 fade 150ms |
| 页签 | 下划线在页签之间滑动 200ms，计数变化时数字翻滚 |
| 表格 | 首次加载行 20ms 级联淡入（最多前 20 行）；排序/筛选后行位移用 FLIP 动画；勾选后浮动批量条从底部弹起 240ms spring |
| 数字 | KPI 与金额 600ms count-up；进度条宽度过渡 300ms |
| 加载 | 骨架屏 1.4s shimmer；任务执行中蓝点 pulse |
| AI 生成 | 文本区洋红-蓝渐变 shimmer 边框；结果逐段淡入 |
| 拖拽 | 图片排序、分时段拖拽时元素抬起 + 阴影，其他元素让位动画 |
| 无障碍 | `prefers-reduced-motion` 下关闭位移与 count-up，仅保留透明度变化 |

技术建议：项目当前为 Vue 3 + Ant Design Vue。设计令牌可以直接映射到 Ant Design Vue 的 `ConfigProvider` theme token，这是改动最小的路线。如果要完整贴近这版视觉，可以评估迁移到 Tailwind CSS v4 + shadcn-vue（Reka UI）；动效用 `@vueuse/motion` 或 Motion for Vue，列表增删用 AutoAnimate。
