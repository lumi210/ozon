# 07 Ozon 平台集成规范

本系统本质是 **Ozon Seller API + Performance API 的编排层**。本章定义授权、适配器接口、接口映射、限流、错误处理、通知订阅与同步策略；所有 Ozon 相关代码必须落在 `pkg/platform/ozon`，业务层不得出现平台字段名。

---

## 1. 凭证与授权

### 1.1 凭证获取（用户侧）

用户在 `https://seller.ozon.ru/app/settings/api-keys` 创建 API 密钥，得到：

- `Client-Id`：店铺唯一标识（数字串）
- `Api-Key`：密钥（仅创建时可见）

系统落库：`shop.api_client_id` 明文、`shop.api_key_enc`（AES-256-GCM）、`shop.api_key_safe`（掩码）。

### 1.2 校验

```http
POST https://api-seller.ozon.ru/v1/seller/info
Headers: Client-Id: [OZON_CLIENT_ID], Api-Key: [OZON_API_KEY]
```

成功返回店铺名、货币、公司信息 → 回写 `shop.name`（可选）、`currency`、`api_status=1`、`api_expires_at`（若密钥带有效期）。
失败：
- `401/403` → `api_status=0`，`raw_msg` 落地，前端提示「密钥无效或已过期」。
- 公司封禁 → `block_type=company_blocked`，允许 `force_add` + Cookie 兜底。

### 1.3 Cookie 兜底通道

用途：网页端专属能力（识图、跟卖巡查、部分上架）。实现：用户在插件中从 `seller.ozon.ru` 提取 Cookie 字符串 → `POST /api.shop/add {cookie_import:1}` → 服务端加密存储（AAD 绑定 `shop_id`）。
健康检查：请求 `https://seller.ozon.ru/app/dashboard/main`，判断是否跳登录页；失败置 `cookie_status=0`。

---

## 2. 适配器接口（Go）

```go
package ozon

type Credentials struct {
    ClientID string
    APIKey   string
    Cookie   string // 可选
}

type Adapter interface {
    // 店铺
    SellerInfo(ctx context.Context, c Credentials) (*SellerInfo, error)
    Warehouses(ctx context.Context, c Credentials) ([]Warehouse, error)
    DeliveryMethods(ctx context.Context, c Credentials, warehouseID int64) ([]DeliveryMethod, error)

    // 商品
    ProductList(ctx context.Context, c Credentials, f ProductFilter) ([]ProductBrief, string, error) // 返回 next_last_id
    ProductInfo(ctx context.Context, c Credentials, ids []int64, offerIDs []string) ([]Product, error)
    ProductImport(ctx context.Context, c Credentials, items []ImportItem) (taskID int64, err error)
    ImportInfo(ctx context.Context, c Credentials, taskID int64) (*ImportResult, error)
    UpdatePrices(ctx context.Context, c Credentials, prices []PriceUpdate) ([]PriceResult, error)
    UpdateStocks(ctx context.Context, c Credentials, stocks []StockUpdate) ([]StockResult, error)
    UpdateImages(ctx context.Context, c Credentials, productID int64, images []string) error
    Archive(ctx context.Context, c Credentials, productIDs []int64) error
    Unarchive(ctx context.Context, c Credentials, productIDs []int64) error

    // 类目属性
    CategoryTree(ctx context.Context) ([]Category, error)
    Attributes(ctx context.Context, categoryID, typeID int64) ([]Attribute, error)
    AttributeValues(ctx context.Context, categoryID, typeID, attrID int64) ([]AttrValue, error)
    BrandSearch(ctx context.Context, keyword string) ([]Brand, error)

    // 订单
    PostingsFBS(ctx context.Context, c Credentials, f PostingFilter) ([]Posting, int64, error)
    PostingFBSGet(ctx context.Context, c Credentials, postingNumber string) (*Posting, error)
    PostingsFBP(ctx context.Context, c Credentials, f PostingFilter) ([]Posting, int64, error)
    PostingFBPGet(ctx context.Context, c Credentials, postingNumber string) (*Posting, error)
    ShipFBS(ctx context.Context, c Credentials, postingNumber string, packages []Package) error
    SplitPosting(ctx context.Context, c Credentials, postingNumber string, items []SplitItem) ([]string, error)
    CancelPosting(ctx context.Context, c Credentials, postingNumber string, reasonID int, msg string) error
    CancelReasons(ctx context.Context, c Credentials) ([]CancelReason, error)
    PackageLabel(ctx context.Context, c Credentials, postingNumbers []string) ([]byte, error) // PDF

    // 退货
    ReturnsList(ctx context.Context, c Credentials, f ReturnFilter) ([]Return, error)
    ReturnVerify(ctx context.Context, c Credentials, id int64) error
    ReturnReject(ctx context.Context, c Credentials, id int64, reason string) error
    ReturnCompensate(ctx context.Context, c Credentials, id int64, amount float64) error

    // 促销
    Actions(ctx context.Context, c Credentials) ([]Action, error)
    ActionCandidates(ctx context.Context, c Credentials, actionID int64, offset int) ([]Candidate, error)
    ActionProducts(ctx context.Context, c Credentials, actionID int64, offset int) ([]ActionProduct, error)
    ActionActivate(ctx context.Context, c Credentials, actionID int64, items []ActionItem) ([]ActionResult, error)
    ActionDeactivate(ctx context.Context, c Credentials, actionID int64, items []ActionItem) ([]ActionResult, error)

    // 分析 / 财务
    Analytics(ctx context.Context, c Credentials, req AnalyticsRequest) ([]AnalyticsRow, error)
    FinanceTransactions(ctx context.Context, c Credentials, f FinanceFilter) ([]Transaction, error)

    // 聊天
    ChatSend(ctx context.Context, c Credentials, postingNumber, text string) error

    // 通知
    NotificationEnable(ctx context.Context, c Credentials, url string) (notifyID string, err error)
    NotificationDisable(ctx context.Context, c Credentials, notifyID string) error
}
```

实现要点：

1. **独立 HTTP 客户端**：`http.Client{Timeout: 30s}`，连接池 100，`MaxIdleConnsPerHost=50`。
2. **统一重试**：仅对 `429/500/502/503/504` 与网络错误重试，指数退避 `200ms*2^n + jitter`，最多 3 次。
3. **限流**：按 `client_id + endpoint` 令牌桶（见 §4）。
4. **日志**：记录 `method/path/status/耗时/请求指纹`，**不记录 Api-Key 与完整响应体**（>4KB 截断）。

---

## 3. 接口映射表（业务动作 → Ozon 接口）

> 基础地址 `https://api-seller.ozon.ru`。Ozon 接口版本迭代较快，落地时以官方文档为准，下表的**业务语义不变**。

| 业务动作 | 方法 | Ozon 路径 | 关键字段 |
|---|---|---|---|
| 校验密钥 | POST | `/v1/seller/info` | — |
| 仓库列表 | POST | `/v1/warehouse/list` | `warehouse_id,name,is_rfbs` |
| 配送方式 | POST | `/v1/delivery-method/list` | `warehouse_id,filter` |
| 在线商品分页 | POST | `/v3/product/list` | `filter.visibility,last_id,limit(≤1000)` |
| 商品详情 | POST | `/v3/product/info/list` | `product_id[] / offer_id[] / sku[]`（≤1000） |
| 商品导入（新建/更新） | POST | `/v1/product/import` | `items[]`（≤1000），返回 `task_id` |
| 导入结果 | POST | `/v1/product/import/info` | `task_id`，`status/errors[]` |
| 改价 | POST | `/v1/product/import/prices` | `offer_id,price,old_price,min_price,currency_code` |
| 改库存 | POST | `/v1/product/import/stocks` | `offer_id,stock,warehouse_id` |
| 更新图片 | POST | `/v1/product/pictures/import` | `product_id,images[]`（公网 URL） |
| 归档 / 恢复 | POST | `/v1/product/archive` `/v1/product/unarchive` | `product_id[]` |
| 属性更新 | POST | `/v1/product/attributes/update` | `items[{offer_id,attributes[]}]` |
| 商品描述 | POST | `/v1/product/info/description` | `offer_id/product_id` |
| 类目树 | POST | `/v1/description-category/tree` | `language=RU` |
| 类目属性 | POST | `/v1/description-category/attribute` | `description_category_id,type_id,language` |
| 属性字典 | POST | `/v1/description-category/attribute/values` | `attribute_id,...,last_value_id,limit` |
| 品牌 | POST | `/v1/brand/list` | `keyword` |
| FBS 货件列表 | POST | `/v3/posting/fbs/list` | `filter{since,to,status},limit(≤1000),dir` |
| FBS 货件详情 | POST | `/v3/posting/fbs/get` | `posting_number,with{analytics,financial_data}` |
| FBP 货件列表/详情 | POST | `/v3/posting/fbp/list` `/v3/posting/fbp/get` | 同上 |
| 备货（组包） | POST | `/v2/posting/fbs/ship` | `posting_number,packages[{products[{product_id,quantity}],warehouse_id}]` |
| 拆分货件 | POST | `/v1/posting/fbs/split`（或 act 系列） | `posting_number,items` |
| 取消货件 | POST | `/v1/posting/fbs/cancel` | `posting_number,cancel_reason_id,cancel_reason_message` |
| 取消原因 | POST | `/v1/posting/fbs/cancel-reason/list` | — |
| 面单 PDF | POST | `/v2/posting/fbs/package-label` | `posting_number[]`（返回二进制 PDF） |
| 退货列表 | POST | `/v1/returns/list`（rFBS） | `filter{since,to,status}` |
| 同意退货 | POST | `/v1/returns/rfbs/verify` | `return_id` |
| 拒绝退货 | POST | `/v1/returns/rfbs/reject` | `return_id,reason` |
| 部分/全额赔偿 | POST | `/v1/returns/rfbs/compensate` | `return_id,amount` |
| 促销活动 | POST | `/v1/actions` | — |
| 活动候选商品 | POST | `/v1/actions/candidates` | `action_id,limit,offset` |
| 活动内商品 | POST | `/v1/actions/products` | `action_id,limit,offset` |
| 参加活动 | POST | `/v1/actions/products/activate` | `action_id,products[{product_id,action_price,stock}]` |
| 退出活动 | POST | `/v1/actions/products/deactivate` | `action_id,product_ids[]` |
| 分析数据 | POST | `/v1/analytics/data` | `date_from,date_to,metrics[],dimension[],filters,limit` |
| 财务流水 | POST | `/v1/finance/transaction/list` | `filter{date,operation_type},page,page_size` |
| 发送聊天消息 | POST | `/v1/chat/send/message` | `chat_id?/posting_number,text` |
| 开启通知 | POST | `/v1/notification/enable` | `url` → `notify_id` |
| 关闭通知 | POST | `/v1/notification/disable` | `notify_id` |

### 3.1 Performance API（广告）

- 认证：`POST https://api-performance.ozon.ru/api/client/token`，body `{client_id, client_secret, grant_type:"client_credentials"}`，token 有效期约 30min，缓存至 Redis。
- 常用：`/api/client/campaign`（活动列表）、`/api/client/campaign/{id}`（详情）、`/api/client/campaign/{id}/objects`（商品）、`/api/client/statistics`（汇总）、`/api/client/statistics/daily`（日统计）、`/api/client/campaign/{id}/v2/products`（商品出价）。
- 广告凭证与 Seller 凭证分开存：`shop.ad_client_id_enc` / `shop.ad_client_secret_enc`（扩展字段）。
- CPO（按订单付费）与「胡萝卜」走独立开关接口，业务侧抽象为 `SetCPO(sku, enabled, bid)`。

---

## 4. 限流与并发

| 维度 | 策略 |
|---|---|
| 每 Client-Id | 令牌桶，按接口配置 QPS（导入类 2/s、查询类 10/s、面单 5/s） |
| 全局 | 网关侧保护，单实例连接池上限 |
| 批大小 | 商品导入 ≤ 1000/批；库存 ≤ 500/批；价格 ≤ 1000/批；面单 ≤ 50/批 |
| 并发 Worker | 同店铺串行（避免写冲突），跨店铺并行（默认 8 并发） |
| 429 处理 | 读取 `Retry-After`（若有），退避 1s/3s/9s，超 3 次入延迟队列 5min 后重试 |
| 每日配额 | 记录 `import_log` 日计数，超出用户套餐额度直接拒绝 |

配置示例（`configs/base.yaml`）：

```yaml
ozon:
  base_url: https://api-seller.ozon.ru
  perf_base_url: https://api-performance.ozon.ru
  ratelimit:
    default: {qps: 8, burst: 16}
    product.import: {qps: 2, burst: 4}
    posting.list: {qps: 6, burst: 12}
    label: {qps: 3, burst: 6}
  retry: {max: 3, base_ms: 200, max_ms: 5000}
```

---

## 5. 通知订阅（Webhook）

### 5.1 开通方式

1. 用户点击「开启 OZON 通知」→ 后端调用 `/v1/notification/enable {url: "https://notify.[DOMAIN]/notify/ozon"}` → 得到 `notify_id` → 存 `shop.notify_id`。
2. 用户也可在 Ozon 后台手动填写该 URL（与原站一致，页面提供复制按钮 + 图文指引）。
3. `check_notify` 批量校验订阅有效性（查询或发 ping）。

### 5.2 接收端

```http
POST /notify/ozon
Content-Type: application/json
{ "notify_id": "[NOTIFY_ID]", "type": "TYPE_NEW_POSTING", "payload": { ... } }
```

处理流程：

1. 校验 `notify_id` 存在且归属有效 → 否则记日志丢弃（200 返回，避免 Ozon 重试风暴）。
2. 原始事件写 `ozon_event`（`processed=0`）。
3. 按 `type` 投递 MQ：
   - `TYPE_PING` → 直接 200。
   - `TYPE_NEW_POSTING` / `TYPE_POSTING_CANCELLED` / `TYPE_ORDER_DELIVERED` → `order.sync`
   - `TYPE_STOCK_CHANGED` / `TYPE_PRICE_CHANGED` → `product.sync`
   - `TYPE_CREATE_ITEM` / `TYPE_UPDATE_ITEM` / `TYPE_DELETE_ITEM` → `product.sync`
   - `TYPE_CHAT_MESSAGE_NEW/UPDATED` → `chat.sync`
4. **必须 3s 内返回 200**：只做落库 + 投递，不做重业务。

### 5.3 幂等与补偿

- 事件去重键：`(notify_id, type, payload 摘要)`，Redis 7 天。
- 漏推补偿：每店铺每 5 分钟增量同步「近 2 小时」订单；每 30 分钟增量同步商品状态。

---

## 6. 数据同步策略

| 数据 | 触发 | 频率 | 说明 |
|---|---|---|---|
| 订单（FBS） | webhook + 定时 | 5min 增量 / 每日 03:00 全量补 | `since = now-2h`，按 `posting_number` upsert |
| 订单（FBP） | webhook + 定时 | 15min | `posting_number` 去重 |
| 商品状态/价格/库存 | webhook + 定时 | 30min | 用 `/v3/product/list` 拉 `last_id` 游标遍历 |
| 促销活动 | 定时 | 30min（活动期 10min） | 活动开始/结束前后加密 |
| 广告统计 | 定时 | 每小时 | 拉 T-1 日统计入 `ad_stat_daily` |
| 退货 | 定时 | 15min | 只拉待处理 |
| 余额 | 定时 | 2h | `/v1/finance/cash-flow-statement/list` |
| 类目/属性 | 定时 | 每日 | 版本号比对 `category_version` |

游标与断点：`sync_cursor(shop_id, resource, cursor, updated_at)` 表；中断后从游标继续。

---

## 7. 错误处理矩阵

| Ozon 响应 | 归因 | 系统动作 | 用户可见文案 |
|---|---|---|---|
| 401 | 密钥错误/失效 | `api_status=0`，暂停该店任务 | 「店铺 API 已失效，请更新密钥」 |
| 403 + 封禁信息 | 公司/店铺被封 | `block_type` 落地，允许 Cookie 兜底 | 展示 `raw_msg` + 「仍要添加」 |
| 404 | 商品/货件不存在 | 标记本地记录失效 | 「商品已不存在，请同步」 |
| 409 | 状态冲突（重复备货/已取消） | 先同步再重试一次 | 「当前状态不允许该操作」 |
| 422 | 校验失败（属性/价格/图片） | 逐条回写 `errors[]` | 展示字段级错误 |
| 429 | 限流 | 退避重试；任务转延迟队列 | 「平台繁忙，任务已排队」 |
| 5xx | 平台故障 | 重试 3 次后置 `failed` | 「平台异常，请稍后重试」 |

**导入类任务特有**：`/v1/product/import` 返回 `task_id` 后必须轮询 `/v1/product/import/info`；轮询间隔 3s/5s/10s 递增，最多 20 次（约 3 分钟）；超时置 `processing` 并交给补偿任务继续跟踪。

---

## 8. 上架（Import）细则

```json
POST /v1/product/import
{
  "items": [{
    "offer_id": "MZ-258846372",
    "name": "Набор для кухни 5 предметов",
    "category_id": 17028922,
    "price": "1299",
    "old_price": "1899",
    "currency_code": "RUB",
    "vat": "0",
    "weight": 420,
    "weight_unit": "g",
    "depth": 200, "width": 200, "height": 100, "dimension_unit": "mm",
    "images": ["https://[CDN_HOST]/uploads/...jpg"],
    "primary_image": "https://[CDN_HOST]/uploads/...jpg",
    "attributes": [{ "id": 85, "values": [{"value": "无品牌"}] }],
    "complex_attributes": [],
    "description_category_id": 17028922,
    "type_id": 95874516
  }]
}
```

校验清单（提交前本地拦截，减少 422）：

1. `offer_id` 唯一（同店铺）；长度 ≤ 50。
2. 价格 > 0，`old_price > price`，`min_price < price`。
3. 图片 ≥ 1 张、公网可访问、jpeg/png、≤ 10MB、宽高 ≥ 200px。
4. 必填属性齐全（按 `attribute.is_required`），字典属性值必须在 `values` 中。
5. 重量/尺寸单位统一（g / mm），尺寸三项要么全填要么全空。
6. 类目 `description_category_id` + `type_id` 必须匹配。
7. 商品数不超过店铺 `product_limit` 余额。

---

## 9. 面单与标签

1. `package-label` 返回 **多个 PDF 合并的二进制流**（一个货件一页或多页）。
2. 服务端：落 OSS → 生成签名 URL → 前端用 `pdf-lib` 按页拆分、合并、加页码。
3. 批量上限：单次 ≤ 50 货件；超出拆分任务。
4. 失败重试：若部分货件无标签（状态不符），返回 `partial` 并列出原因。

---

## 10. 与分析/财务的字段映射

| 系统字段 | Ozon Analytics metric | 说明 |
|---|---|---|
| `ordered_units` | `ordered_units` | 订购商品数量 |
| `revenue` | `revenue` | 订购金额（₽） |
| `session_view` | `session_view` | 唯一访问者 |
| `session_view_pdp` | `session_view_pdp` | 商品卡访问者 |
| `conv_tocart_pdp` | `conv_tocart_pdp` | 卡片加购转化率 |
| `hits_view_search` | `hits_view_search` | 搜索/目录展示 |
| `hits_view_pdp` | `hits_view_pdp` | 卡片展示 |
| `hits_tocart_pdp` | `hits_tocart_pdp` | 加购次数 |
| `position_category` | `position_category` | 类目排名 |
| `cancellations` / `returns` | 同名 | 取消/退货 |
| `ordered_units_grade` / `revenue_grade` | 由本地 ABC 计算 | ABC 分析结论 |

ABC 计算（本地）：按 `revenue` 降序累计占比 ≤ 80% 为 A，80%~95% 为 B，其余 C；`ordered_units_grade` 同法按销量。

---

## 11. 平台兼容性检查清单（上线前必过）

- [ ] 单店铺 1 万商品全量同步 < 15min
- [ ] 100 货件批量备货成功率 ≥ 99%
- [ ] 面单 50 货件合并打印无错页
- [ ] 导入 300 SKU 任务 3min 内完成并可查逐条结果
- [ ] 429 场景自动退避，不产生雪崩
- [ ] 密钥失效店铺自动暂停任务并通知
- [ ] webhook 3s 内响应，事件零丢失（对账 `ozon_event` 与本地订单数）
- [ ] 广告 token 过期自动刷新，策略调度不中断
