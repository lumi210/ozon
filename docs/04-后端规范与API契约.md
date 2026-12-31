# 04 后端规范与 API 契约

统一契约是复刻的前提：前端 281 个接口全部依赖 `code=1` 解包与 `Bearer` 鉴权，后端任何偏离都会导致联调返工。

---

## 1. 统一响应体

```json
{ "code": 1, "msg": "获取成功", "data": { } }
```

| 字段 | 类型 | 说明 |
|---|---|---|
| `code` | int | `1` = 成功；`0` = 业务失败；`401/403/429/500` 用 HTTP 状态码 + 同结构体返回 |
| `msg` | string | 面向用户的中文提示；平台原始错误放 `data.raw_msg` |
| `data` | any | 业务数据；分页为 `{ list: [], total: number, ... }` |

**实测样例（原站）**

```json
{"code":1,"msg":"获取成功","data":{"version":"3.4.0"}}
{"code":1,"msg":"ok","data":{"RUBCNY":{"value":0.0816,"change":"+0.6200%","name":"俄罗斯卢布兑人民币","updated_at":"2026-11-20 20:40:04"}}}
```

特殊扩展字段（前端会读）：

| 字段 | 位置 | 用途 |
|---|---|---|
| `need_captcha: true` | 响应根 | 触发阿里云验证码弹窗，用户完成后再重试 |
| `allow_force_add: true` | `data` | 店铺被禁时允许「强制添加」 |
| `raw_msg` | `data` | Ozon 原始错误，前端折叠展示 |
| `can_add_total` | `data` | 店铺可添加数量 |
| `block_type: "company_blocked"` | `data` | 区分「公司封禁」与「API 禁用」 |

---

## 2. 分页与筛选

### 2.1 请求

| 参数 | 类型 | 说明 |
|---|---|---|
| `page` | int | 从 1 开始 |
| `page_size` | int | 默认 10，最大 200（导出走异步不受限） |
| `sort_field` | string | 可选，白名单字段 |
| `sort_order` | `asc\|desc` | 可选 |
| `*_range` | `[string,string]` | 区间筛选，如 `created_at_range`、`price_range`、`weight_range` |
| `shop_ids[]` | array | 店铺多选 |
| `keyword` | string | 模糊搜索 |
| `status` | string | 状态；`all` 表示不筛选 |

### 2.2 响应

```json
{ "code": 1, "msg": "ok", "data": { "list": [], "total": 128, "counts": { "all": 128, "selling": 96 } } }
```

`counts` 仅在状态页签需要时返回（对应 `get_counts` 接口可单独调用）。

### 2.3 校验

- 区间 `min > max` → `code=0, msg="售价的最小值不能大于最大值"`（前端也有前置校验）。
- `page_size > 200` → 截断为 200，不报错。
- 未知 `sort_field` → 忽略排序，不报错。

---

## 3. 鉴权与会话

### 3.1 登录

`POST /api.auth/login`

```json
{ "account": "13800000000", "password": "******", "captcha_token": "[ALI_CAPTCHA_TOKEN]", "device_id": "uuid" }
```

响应：

```json
{ "code": 1, "msg": "登录成功", "data": {
  "access_token": "[ACCESS_TOKEN]",
  "refresh_token": "[REFRESH_TOKEN]",
  "expires_in": 7200,
  "user": { "id": 1001, "nickname": "卖家A", "vip_level": 3, "bean": 1200, "mobile": "138****0000" }
}}
```

### 3.2 请求头

| Header | 必填 | 说明 |
|---|---|---|
| `Authorization` | 是（除公开接口） | `Bearer <access_token>` |
| `Client` | 是 | 固定 `pc`（预留 `h5`/`plugin`） |
| `Accept-Language` | 否 | `zh-CN` / `ru-RU` / `en-US` |
| `X-Device-Id` | 是 | 设备指纹，用于设备上限与风控 |
| `Idempotency-Key` | 写接口建议 | UUID，服务端 24h 去重 |
| `X-Trace-Id` | 否 | 链路追踪，缺省服务端生成 |

### 3.3 Token

- Access Token：JWT（HS256），`sub=user_id`、`sid=session_id`、`dev=device_id`，TTL 2h。
- Refresh Token：随机 64 字节，Redis `refresh:{token}` → `{user_id,sid,dev}`，TTL 30d，单次使用后轮换。
- 401 处理：前端用 refresh 换新 token 并重放原请求（仅一次）；失败则清会话跳登录。
- 主动登出：`POST /api.user/logout` 删除 session + 拉黑 jti 至过期。

### 3.4 子账号（委托）

- `GET /api.delegation/list` 返回被委托关系。
- `POST /api.delegation/switch_account {target_user_id}`：服务端签发**带 `act_as` 声明的新 access token**，权限取交集，禁止再切换（防循环）。
- 审计：所有 `act_as` 请求写 `audit_log`（操作人 = 主账号，上下文 = 目标账号）。

### 3.5 公开接口（免登录）

`/api.auth/*`、`/api.config/get_ozon_cate_commission`、`/api.config/get_ozon_logistics`、`/api.config/get_advertising`、`/api.config/get_plugin_version`、`/api.exchange_rate/index`、`/api.tool/calc_*`、`/api.tool/get_category_by_sku`。
这些接口必须做 **IP 限流 + 结果缓存**，避免被刷。

---

## 4. 错误码

HTTP 层：

| HTTP | 场景 | 响应体 |
|---|---|---|
| 400 | 参数校验失败 | `{code:0,msg:"参数错误: xxx"}` |
| 401 | 未登录 / token 失效 | `{code:401,msg:"登录已过期，请重新登录"}` |
| 403 | 无权限 / 权益不足 / 设备超限 | `{code:403,msg:"..."}` |
| 404 | 资源不存在 | `{code:404,msg:"资源不存在"}` |
| 409 | 幂等冲突 / 状态不允许 | `{code:409,msg:"当前状态不允许该操作"}` |
| 422 | 平台校验失败（属性/价格/图片） | `{code:422,msg:"...",data:{raw_msg:"..."}}` |
| 429 | 限流 | `{code:429,msg:"请求过于频繁，请稍后再试"}` |
| 500 | 未捕获异常 | `{code:500,msg:"系统繁忙，请稍后重试",data:{trace_id}}` |

业务错误码（`code=0` 时用 `msg` 文本 + `data.err_code` 细分，供前端分支）：

| err_code | 含义 | 前端动作 |
|---|---|---|
| `SHOP_API_INVALID` | 店铺 API 失效 | 引导「去校验 API」 |
| `SHOP_COOKIE_INVALID` | Cookie 失效 | 引导重新导入 Cookie |
| `SHOP_BLOCKED` | 店铺被封禁 | 展示 `raw_msg` + 强制添加入口 |
| `PRODUCT_LIMIT_REACHED` | 商品限额已满 | 提示限额与清理建议 |
| `VIP_REQUIRED` | 需 VIP | 打开会员购买弹窗 |
| `BEAN_NOT_ENOUGH` | 毛豆不足 | 打开充值 |
| `DEVICE_LIMIT` | 设备超限 | 打开设备管理 |
| `TASK_DUPLICATED` | 相同任务进行中 | 跳转任务中心 |
| `PLUGIN_REQUIRED` | 该功能依赖插件 | 展示插件引导 |

---

## 5. 写接口通用约束

1. **幂等**：`Idempotency-Key` + 表 `idempotency(key, user_id, resp_json, expire_at)`；命中直接回放响应。
2. **审计**：所有写操作落 `audit_log`（`user_id, act_as, module, action, target_id, ip, ua, req_digest, result`）。
3. **事务**：本地写 + 任务投递使用「本地事务 + Outbox 表」，Worker 消费 Outbox 保证不丢；禁止先投递后写库。
4. **限流维度**：用户、店铺、Client-Id、IP 四级；平台侧限流用令牌桶按接口配置（见 07 文档）。
5. **软删**：业务主表统一 `deleted_at`，查询默认过滤；删除店铺/商品后 30 天可恢复。
6. **金额**：一律 `DECIMAL(18,4)`，禁止 float；卢布/人民币分别存储并带 `currency` 字段。
7. **时间**：DB 存 UTC `DATETIME(3)`，接口输出 `YYYY-MM-DD HH:mm:ss`（按用户时区，默认 Asia/Shanghai）。

---

## 6. 文件与媒体

### 6.1 上传

`POST /api.upload/user`（multipart）

```json
{ "code": 1, "msg": "上传成功", "data": { "url": "https://[OSS_BUCKET].oss.../uploads/user/2026/11/x.jpg", "path": "uploads/user/2026/11/x.jpg", "size": 82311, "mime": "image/jpeg" } }
```

| 接口 | 用途 | 限制 |
|---|---|---|
| `/api.upload/user` | 通用图片 | ≤ 10MB，jpeg/png/webp |
| `/api.upload/video` | 商品视频 | ≤ 50MB，mp4 |
| `/api.upload/ozon_json_video` | Ozon 视频 JSON 封装 | 由后端转码后提交 |
| `/api.upload/meitu` | 美图秀秀 SDK 回传 | 需签名校验 |
| `/api.upload/yiketu` | 抠图服务回传 | 需签名校验 |

### 6.2 下载

- 私有资源统一签发 URL（5min 有效），前端不得拼接 bucket 公网地址。
- 导出文件：Worker 生成 xlsx → OSS → 返回 `{url, expire_at}`；前端 `a` 标签下载。

### 6.3 打印标签

`print_label_create` → 返回 `{task_id}`；`print_label_get {task_id}` → `{status, files:[{url,page}]}`；前端用 pdf-lib 合并多 PDF 后 `window.print`。

---

## 7. 限流策略

| 场景 | 维度 | 限额（建议） |
|---|---|---|
| 登录 | IP + 账号 | 10 次/10min，超限强制验证码 |
| 发短信 | 手机号 + IP | 1 次/60s，5 次/天 |
| 注册 | IP | 20 次/天 |
| 公开配置接口 | IP | 120 次/min |
| 列表查询 | 用户 | 60 次/min |
| 批量写 | 用户 + 店铺 | 20 次/min |
| 同步类（手动触发） | 店铺 | 6 次/min（防打爆 Ozon） |
| 上传 | 用户 | 30 次/min |
| 支付创建 | 用户 | 10 次/min |

实现：Redis 滑动窗口（ZSET）+ 令牌桶（平台侧）；超限返回 429 + `Retry-After`。

---

## 8. 异步任务模型（对外契约）

```json
// 提交
POST /api.product.online/update_prices
{ "ids": [1,2,3], "mode": "fixed", "price": 1299, "old_price_rate": 150 }
→ { "code":1, "msg":"任务已提交", "data": { "task_id": "T20261120-0001", "total": 3 } }

// 查询
GET /api.async_task/batch_status?task_id=T20261120-0001
→ { "code":1, "data": { "status":"running", "total":3, "success":1, "failed":1, "pending":1,
      "progress": 66, "errors":[{"id":2,"msg":"价格低于最低价","raw_msg":"..."}],
      "result_url": null } }

// 取消 / 重试
POST /api.async_task/cancel { "task_id": "..." }
POST /api.async_task/retry  { "task_id": "...", "ids": [2] }
```

任务状态：`queued → running → success | partial | failed | canceled`；`partial` 表示有失败项但整体完成。
任务过期：30 天后结果文件清理，元数据保留 180 天。

---

## 9. 导出规范

- `GET /api.order.ozon/export_fields` → `[{key,title,default,sort}]`。
- `POST /api.order.ozon/export {ids?, filters?, export_fields?[]}`：
  - 行数 ≤ 5000 → 同步返回 blob（`Content-Type: application/vnd.openxmlformats-officedocument.spreadsheetml.sheet`）；
  - 行数 > 5000 → 返回 `{task_id}`，Worker 生成后给 `result_url`。
- 表头中文、列顺序按 `export_fields`；金额保留 2 位；时间 `YYYY-MM-DD HH:mm:ss`；长文本不加引号转义问题由 xlsx 库处理。
- 文件名：`{模块}_{yyyyMMddHHmmss}.xlsx`。

---

## 10. 导入规范

| 场景 | 模板 | 校验 |
|---|---|---|
| SKU 批量上架 | `[OSS]/docs/SKU批量上架模板.xlsx` | 4 种行格式；SKU 必填、价格 > 0；≤ 1000 行 |
| 货源库导入 | 同上风格 | 按货号合并，已存在不覆盖 |
| 跟卖监控导入 | 简单两列 | SKU + 目标价 |

解析流程：上传 → 存临时文件 → Worker 解析 → 逐行校验 → 返回 `{valid, invalid:[{row,reason}]}` → 用户确认后提交任务。

---

## 11. 安全要求

1. **凭证加密**：`api_key`、`cookie`、`1688 refresh_token` 使用 AES-256-GCM（KMS 托管 DEK），AAD 绑定 `shop_id`。
2. **脱敏**：列表只回显 `api_key_safe`（前 4 + `****` + 后 4）；日志禁止打印完整凭证与 Cookie。
3. **越权防护**：所有资源查询强制 `user_id` 条件；`shop_id` 必须属于当前用户（或委托关系），否则 403。
4. **SSRF**：抓图/链接类接口（`找货源`、图片链接）必须校验 scheme=http(s)、解析后 IP 不得为内网段、跟随跳转 ≤ 2 次。
5. **上传**：校验 magic number 而非扩展名；图片二次编码去除 EXIF；禁止 SVG。
6. **Webhook**：`/notify/ozon` 校验 `notify_id` 合法性 + 来源 IP 白名单 + 签名（若平台支持），未知来源记日志丢弃。
7. **CSP**：前端 `default-src 'self'`，白名单 `img.maozierp.com` → `[CDN_HOST]`、`alicaptcha.com`。
