# TODO_backend-architect.md — Ozon 跨境 ERP 后端架构方案（探讨稿 v0.1）

> 状态：**方案探讨，未落码**。本文件只做设计与决策记录，不产生任何代码文件。
> 关联交付物：界面功能说明（供 Stitch 生成 UI）→ [docs/14-UI功能说明-Stitch.md](docs/14-UI功能说明-Stitch.md)。
> 输入：`docs/01~13` 全部开发文档 + `docs/sql/schema.sql`（68 表）。
> 阅读结论：本系统的技术本质是 **Ozon Seller/Performance API 的编排层 + 多租户 SaaS + 重异步任务平台**。后端复杂度约 70% 在「平台限流/幂等/状态机/任务可靠性/凭证安全」，30% 在 CRUD。凡是把「上架、改价、同步、备货、面单、导出」当同步接口写的设计都会在真实流量下崩掉。

---

## 0. Context

### 0.1 项目与技术栈（源自 02 文档 + 本次设计确认项）

| 项 | 结论 | 来源 |
|---|---|---|
| 产品 | Ozon / WB 跨境卖家 SaaS 工作台（店铺授权 → 商品/订单/广告/促销/货源/选品/计费） | 01、README |
| 当前架构 | **绿地项目**：仓库仅有 `docs/`，无任何代码、无 CI、无环境 | 实测目录 |
| 后端语言 | Go 1.22 | 02 §2 |
| Web 框架 | Gin + 中间件链 | 02 §2 |
| 数据访问 | GORM v2（写）+ sqlx（读/报表） | 02 §2 |
| 迁移 | golang-migrate（版本化 DDL） | 02 §2 |
| 队列 | RabbitMQ（业务任务）+ Redis Stream（轻量定时）→ **本方案建议收敛** | 02 §2 / 待决策 BE-DEC-4 |
| 调度 | robfig/cron v3 + Redis 分布式锁 | 02、09 |
| 存储 | MySQL 8（主从）、Redis 7、RabbitMQ、OSS/MinIO | 02、05、11 |
| 前端契约 | Vue3 + Vben5，281 个接口，统一 `{code,msg,data}`，`Bearer` 鉴权 | 03、04、06 |
| 外部平台 | Ozon Seller API、Ozon Performance API、Ozon 通知、1688、PDD、微信/支付宝、阿里云短信/验证码、DeepSeek、17TRACK | 07 |
| 团队 | 13 人（后端 4 + 架构 1 + 前端 3 + 插件 1 + 数据 1 + 测试 2 + PM/Ops/UI 兼） | 13 §1 |
| 周期 | 6 个月交付 1.0（M0~M8，32 周） | 13 §2 |
| 接口规模 | 281 个（含 🔓 公开 5 组、⏱ 异步 30+） | 06 |

### 0.2 规模与 SLA（把 02 §6 的非功能指标换算成可验证的工程口径）

| 维度 | 目标值 | 工程含义 |
|---|---|---|
| 租户/店铺 | 内测 20 → 公测 200 → 1.0 目标 1000 店；架构按 **2000 店** 留余量 | 单库 + 主从可承载 |
| 商品 | 单店 2,000 → 200 万行（2000 店 400 万） | 列表 P95 < 400ms 需要覆盖索引 + 计数走 Redis |
| 订单 | 单店 300/日 → 30 万/日；2000 店 60 万/日 ≈ 峰值 3× | 订单表按月增长 1,200 万行/月，必须归档 |
| Ozon 调用 | 500 万/日（1000 店）≈ 58 QPS 均值，峰值 5~8× | 令牌桶 + 批合并 + 增量同步 |
| 读接口 | P95 < 400ms（列表）/ P99 < 1s | 深分页需上限，计数不许 `COUNT(*)` |
| 写接口 | P95 < 300ms（不含平台耗时） | 一律「落库 + Outbox + 返回 task_id」 |
| 同步吞吐 | 单 Worker ≥ 200 货件/分钟，可水平扩 | Worker 无状态，队列分片 |
| 可用性 | 99.9%（月停机 < 43min） | 至少 2 副本 + 滚动发布 + 优雅停机 |
| 一致性 | 订单/商品最终一致 ≤ 60s | webhook 触发 + 5min 兜底轮询 + 日对账 |
| 恢复 | RPO ≤ 5min、RTO ≤ 30min | binlog 增量 + 季度演练 |
| 安全 | ApiKey/Cookie AES-256-GCM、日志脱敏、审计 180 天 | 信封加密 + KEK/DEK + `key_id` 轮换 |

### 0.3 安全与合规要求

- 凭证：`api_key` / `cookie` / 1688 `refresh_token` / 广告 `client_secret` 全部信封加密，AAD 绑定 `shop_id`（04 §11）。
- 越权：所有资源查询强制 `user_id` 条件；`shop_id` 必须属于当前用户或委托关系（04 §11.3）。
- 个人信息：订单含买家姓名/电话/地址（`order.customer_address JSON`），属俄罗斯消费者个人数据 → 最小化采集、加密列、保留期限与删除流程必须可执行（**文档缺失，见 BE-SCHEMA-9**）。
- 外部输入：抓图/找货源/图片 URL 必须做 SSRF 校验；上传按 magic number 校验（04 §11.4/11.5）。
- Webhook：`/notify/ozon` 无鉴权 → 靠 `notify_id` 归属 + IP 白名单 + 3s 响应预算（07 §5）。

---

## 1. 架构总览（方案）

```mermaid
graph TB
  subgraph Edge[接入层]
    NG["Nginx/Ingress<br/>TLS·gzip·body 60m"]
    CDN["OSS+CDN 静态/图片/PDF"]
  end
  subgraph API["api 进程（无状态 ×N）"]
    MW["中间件链<br/>recover→trace→log→cors→sec-headers<br/>→ip-rate→auth→tenant→entitlement<br/>→idempotency→audit→envelope"]
    H["handler 层 281 端点"]
    S["service 层（域用例）"]
  end
  subgraph Domains[域模块（单体多模块）]
    D1["auth / user / device / delegation"]
    D2["shop / shop_group / warehouse"]
    D3["product（在线/采集/上架/巡查）"]
    D4["order（FBS/FBP/退货/OGL/预报）"]
    D5["promotion / ad"]
    D6["source（1688/PDD/采购）"]
    D7["selection / analytics"]
    D8["finance（VIP/毛豆/支付）"]
    D9["ai / watermark / tools"]
    D10["task / notification / config"]
  end
  subgraph Async[异步执行层]
    PUB["outbox publisher"]
    W["worker（按队列独立扩容）"]
    CR["cron（单副本 leader）"]
  end
  DB[("MySQL 8 主 + 只读从")]
  RD[("Redis 7")]
  MQ[("RabbitMQ 3 节点")]
  OSS[("OSS/MinIO")]
  OZ["Ozon Seller/Performance/Notify"]
  EXT["1688 / PDD / 支付 / 短信 / LLM / 17TRACK"]

  NG-->MW-->H-->S-->Domains
  S-->DB
  S-->RD
  S-->|"同事务写 outbox"|DB
  PUB-->DB
  PUB-->MQ-->W-->OZ
  W-->EXT
  W-->DB
  W-->OSS
  CR-->DB
  CR-->MQ
  OZ-->|"webhook /notify/ozon"|H
  H-->OSS
  CDN-->NG
```

**五条不可协商的架构原则**

1. **模块化单体，不拆微服务**：13 人 / 32 周 / 281 接口 / 共享强一致写（订单↔采购↔商品）。拆分只带来分布式事务、跨服务调试、运维成倍成本。
2. **写接口一律异步入队**：任何可能超过 2s 的操作只返回 `task_id`（01 §5.5）。平台写操作在 Worker 里做，API 只管校验 + 落库 + Outbox。
3. **适配器隔离平台**：业务层不得出现 `ozon_*` 字段名；`pkg/platform/{ozon,wb,ali1688,pdd}` 统一接口，可录制重放做测试。
4. **配置驱动**：佣金档位、物流价、权益矩阵、插件版本、限额 → `config_item` + 本地缓存 + 版本戳，禁止硬编码。
5. **可观测从第一天**：trace 贯穿 HTTP → MQ headers → Worker；指标/日志/审计在 M0 就位，不留到 M8。
6. **单一写路径**：平台后台不是「第二套业务逻辑」，而是租户域服务的第二个调用方——后台只能调 `Admin*` 方法，不能直写业务表（DB 权限层面也锁死）。

### 1.1 多租户分层与运营后台拓扑

```text
平台 (platform)
├── 租户 tenant = user 主账号（一个手机号一个租户，租户键 user_id）
│   ├── 店铺 shop ×N            （授权实体：唯一键 user_id + api_client_id）
│   ├── 子账号 delegation ×M     （角色 1 只读 / 2 运营 / 3 管理员 + 店铺范围）
│   └── 资源：商品 / 订单 / 广告 / 采购 / 毛豆 / 任务 / 消息
└── 运营后台 admin             （独立库 erp_admin、独立认证域、独立域名 [ADMIN_HOST]）
    ├── 角色 → 权限码 admin:<domain>:<action> + 数据范围（all / assigned / readonly）
    ├── 审批（四眼）→ 高危动作双人确认
    └── 审计 admin_audit_log（2 年，高于租户侧 180 天）
```

**四条隔离边界（设计上必须硬隔离，否则「后台管理」会变成最大越权面）**

| 边界 | 做法 |
|---|---|
| 数据 | 业务表以 `user_id` 为租户键、`shop_id` 为二级键；admin 表**不带**租户键，但每次操作必记 `target_user_id`；admin 数据落独立 schema `erp_admin` |
| 认证 | 租户 JWT `aud=app`（HS256，2h，refresh 30d）；admin JWT `aud=admin`（独立密钥，30min 空闲过期 + TOTP）；两侧 token **互不接受**，中间件不复用 |
| 网络 | `[APP_HOST]` 公网；`[ADMIN_HOST]` 内网 / VPN / 固定 IP 白名单 + 可选 mTLS |
| 进程 | `cmd/adminapi` 独立二进制与 Deployment，独立连接池配额（后台大查询不得拖垮租户 API）；Redis 前缀 `admin:`、独立限流桶 |

---

## 2. Architecture Plan（ARCH-PLAN）

- [ ] **ARCH-PLAN-1.1 [服务形态与模块边界]**
  - **Pattern**：模块化单体（Modular Monolith），**单仓库 + 单 Go module `backend` + 4 个可执行入口**：`cmd/api`、`cmd/worker`、`cmd/cron`、`cmd/migrator`（同一镜像多 command）。
  - **边界机制**：`internal/<domain>/{handler,service,repo,dto,api.go}`；跨域只能 import 对方 `api.go` 暴露的接口与 `internal/contracts`，**禁止 import 他域 `repo`**；用 `go-arch-lint` 在 CI 强制。
  - **表归属**：一张表只有一个 owner 模块（清单见 §2.1），他域只读也走 owner 的 query 接口，便于后续拆库。
  - **拆分预案**：`product`、`order` 是最可能先拆的两个域；因已按域分表 + 走事件，拆分时只需把 `api.go` 换成 gRPC + 独立 DSN。
  - **理由**：6 个月交付、团队 5 名后端；单体换来进程内事务、一次构建、一个日志流。

- [ ] **ARCH-PLAN-1.2 [API 层]**
  - **Pattern**：**REST + 兼容式点号路径**（`/api.product.online/lists`）。不做 GraphQL（281 端点均为固定形态，GraphQL 只会增加前端改造成本）；不引入 gRPC 对外（内部域接口暂用 Go interface）。
  - **Versioning**：路径保持原样作为 v1 契约；新增不兼容行为走 `/api.v2.<模块>/<动作>`；请求头 `X-API-Version: 1` 记录客户端期望，服务端可灰度按 header 路由。**前端 281 处硬编码不重写**（BE-DEC-3）。
  - **Authentication**：`Authorization: Bearer <JWT(HS256)>` + `X-Device-Id` + `Client: pc`；公开接口 5 组（06 §2 的 🔓 列表）走 IP 限流 + 结果缓存。
  - **Documentation**：代码内 `@Router` 注解 + `swag init` 生成 OpenAPI 3.1 到 `docs/openapi/openapi.yaml`；CI 用 `oasdiff` 对比 06 文档的接口清单，**契约漂移即红**。
  - **统一响应**：`{code,msg,data}`；业务失败 `code=0` + `data.err_code`；HTTP 层 401/403/429/500 用状态码 + 同结构体（04 §1/§4）。

- [ ] **ARCH-PLAN-1.3 [数据层]**
  - **选型**：MySQL 8.0（utf8mb4）单主 + 1~2 只读从；**不引入第二套 OLTP 库**。Redis 7 做会话/限流/计数/锁/幂等。ClickHouse 推迟到 1.1（BE-DEC-11）。
  - **建模**：逻辑外键、无物理 FK（05 约定），规范化到 3NF，明细表（`product_sku`/`order_item`/`import_log_item`）允许冗余展示字段以避免列表 join。
  - **分区与归档**（**修正 05 文档，见 BE-SCHEMA-1/2**）：`order`、`order_item` 用 `PARTITION BY HASH(shop_id) PARTITIONS 16`；热数据保留 90 天，`order_archive` 按月归档，归档任务在 cron 内批量搬移。**不采用 `PARTITION BY RANGE(created_at)`**，因为它会迫使唯一键包含 `created_at`，`uk_shop_posting(shop_id, posting_number)` 将失效。
  - **索引**：按 §4.3 的「热点查询-索引对照表」落地，禁止 `SELECT *` 取 `*_json` 列；列表查询用 sqlx 手写 SQL 以便控制执行计划。
  - **读写分离**：GORM `dbresolver`；**写后 3s 内同一 session 强制读主**（`dbresolver` 无此能力 → 自建 `ReadRouter` 读 `ctx` 标记）。报表/导出走从库。
  - **迁移**：golang-migrate，expand-contract（先加列/加表/加索引，删列下一版本）；每个迁移必须有 `down` 且能在 staging 回滚（11 §4）。

- [ ] **ARCH-PLAN-1.4 [消息层与任务层]**
  - **选型**：RabbitMQ（单一 broker，任务语义明确）。**收敛 02 文档的双队列方案**：Redis Stream 只做「延迟重试」容器，不作为第二套业务队列（BE-DEC-4）。
  - **拓扑**：`erp.task`（direct）+ `erp.event`（topic）；每 biz 一个队列 `q.<biz>`；优先级用 **独立队列** 而非 `x-max-priority`（高位队列 `q.order.ship` 与低位 `q.product.sync` 分池消费，避免同步任务饿死履约）。
  - **可靠性**：生产端 **Outbox（同事务写库）→ publisher 扫表投递**；消费端 `manual ack` + `dedup:msg:{id}` 7 天 + `async_task_item.status` 双幂等；失败进 `q.*.dlq`（7 天，可脚本重放）。
  - **顺序性**：同店铺串行用「**分片队列 + 店铺漏桶**」，不用全局 `lock:shop`（BE-DEC-5）。
  - **进度**：Redis `task:{id}` Hash（2 天）实时进度，Worker 每 20 条或 2s 刷新；完成后一次性写 MySQL 汇总（09 §3）。
  - **调度**：`cmd/cron` 单副本 + `lock:cron:<job>`，每个任务支持 `--once` 手动补跑（09 §5）。

- [ ] **ARCH-PLAN-1.5 [缓存层]**
  - **用途分层**：① 会话/refresh/token 黑名单；② 限流滑动窗口 + 平台令牌桶；③ 计数（`prod:count:{shop_id}`）；④ 配置与字典（类目树、佣金、物流、汇率）；⑤ 任务进度；⑥ 分布式锁/幂等。
  - **失效策略**：**版本戳优先**——`ozon:category:{version}`、`config:commission:{version}`，版本变了自然换 key，不写删除逻辑；只有凭证缓存 `shop:api:{shop_id}` 用主动 `DEL` + 10min TTL 双保险。
  - **禁止**：列表结果缓存（过滤器组合爆炸 + 脏读风险）；只缓存 `counts` 与字典。
  - **单飞**：字典类 key 用 `singleflight` 防击穿；Redis 不可用时降级为「短 TTL 本地缓存 + 告警」，不让 API 全挂。

- [ ] **ARCH-PLAN-1.6 [安全层]**
  - **认证**：JWT HS256（`sub/sid/dev/act_as`，TTL 2h）+ Refresh（64B 随机，Redis，30d，**单次使用 + 复用检测**：同 token 二次使用 → 整条会话链吊销并写审计）。
  - **授权三层**：① 菜单/按钮权限码（`/api.menu/all` 下发）；② 资源归属（`user_id` / `shop_id` 归属校验中间件）；③ 权益（VIP/毛豆/额度）策略函数 `entitlement.Check(user, feature)`；三层都过才执行。
  - **凭证**：KMS/Vault 托管 KEK → 每行随机 DEK → AES-256-GCM(DEK, AAD=`shop_id|field|key_id`)；密文前缀带 `key_id` 支持轮换（BE-SCHEMA-6）。
  - **输入**：`go-playground/validator` + 白名单枚举；所有 list 的 `sort_field` 走白名单（04 §2.3）；参数化 SQL（sqlx/GORM 均不拼串）。
  - **边界防护**：公开接口 IP 限流；登录/发码/注册滑动窗口；上传 magic number + 二次编码去 EXIF + 禁 SVG；SSRF 校验（scheme、内网段、跳转 ≤2）；安全响应头（CSP/HSTS/X-Frame-Options）。
  - **审计**：所有写操作 + `act_as` 请求写 `audit_log`（含 req_digest），保留 180 天。

- [ ] **ARCH-PLAN-1.7 [可观测性]**
  - **Trace**：OpenTelemetry，`trace_id` 通过 HTTP header `X-Trace-Id` 与 MQ message header 透传；Worker 消费时续接同一 trace。
  - **Metrics**：`http_request_duration_seconds{route,status}`、`erp_task_*`、`erp_ozon_*`、`erp_queue_depth`、`erp_db_pool_*`；`route` 用模板路径而非真实路径（防基数爆炸）。
  - **Log**：结构化 JSON（`ts,level,trace_id,user_id,shop_id,task_id,biz,target_id,elapsed_ms,err`），凭证/Cookie/token 永久脱敏；Loki 30 天 / 错误 90 天。
  - **告警**：按 09 §8 + 11 §7.2 落地 P0~P3，全部写进 `deploy/prometheus/rules/*.yml` 并纳入发布门禁。

- [ ] **ARCH-PLAN-1.8 [部署与发布]**
  - **镜像**：单 Dockerfile 多 stage 产出 `erp` 二进制（`erp api|worker|cron|migrate|adminapi`），镜像 < 40MB（distroless）。
  - **编排**：本地 compose（MySQL/Redis/MQ/MinIO）；生产 K8s：`api` HPA(CPU 3~20)、`worker` **KEDA 按队列深度 2~30**、`cron` 单副本。
  - **发布**：expand-contract 迁移先行 → api 金丝雀 10%/50%/100%（按用户哈希）→ worker 先 `SIGTERM` 停消费（in-flight ≤ 30s）再滚动。
  - **回滚**：镜像回退 + 迁移 down（仅无破坏性变更时）；每次发布保留上一版镜像 tag 与 DDL 快照。
  - **健康检查**：`/healthz`（进程）、`/readyz`（DB/Redis/MQ 连通 + 迁移版本匹配）。

- [ ] **ARCH-PLAN-1.9 [运营后台层（多租户管控面）]**
  - **Pattern**：独立 `adminapi` 进程 + 独立后台 SPA（复用 Vben 基座，独立路由与权限集）；API 命名空间 `/admin.api.<模块>/<动作>`，与租户侧点号风格一致以便复用表格组件。
  - **中间件链（独立一条，不与租户共用）**：`recover → trace → adminAudit → adminAuth(TOTP) → adminPermission(ABAC) → approval → adminRateLimit → envelope`。
  - **Versioning**：路径即契约 + `X-API-Version`；后台接口不承诺对外兼容，但变更需写变更记录（13 §6 DoD）。
  - **Authentication**：账号密码 + **TOTP 强制**（可选企业微信/钉钉 SSO）；IP 白名单；30min 空闲过期；失败 5 次锁 30min；会话存 `admin_session`。
  - **Documentation**：同一 `swag` 管线输出 `docs/openapi/admin.yaml`，与租户 spec 物理分离。
  - **数据访问**：`erp_admin` 读写 + 业务库**只读副本**（排查/展示）+ 业务写入走域 `Admin*` 方法（DB 账号只授予 `SELECT ON maozi_erp.*`）。
  - **高危动作**：毛豆调整超阈值、退款、租户冻结、手机号变更、权限授予、含 PII 导出、特性开关全量放量 → 强制 `approval` 记录。
  - **扩展性**：无状态 2 副本起；跨租户导出走 `async_task(biz=admin.export)`，单账号并发 1。

---

### 2.1 表归属矩阵（节选，决定谁能写）

| 模块 | owner 表 |
|---|---|
| auth | `user`、`user_session`、`user_device`、`sms_code`、`delegation` |
| shop | `shop`、`shop_group`、`shop_group_member`、`shop_warehouse`、`shop_check_log` |
| product | `product`、`product_sku`、`collect_item`、`collect_draft`、`favorite_item`、`import_log`、`import_log_item`、`patrol_item`、`patrol_task` |
| order | `order`、`order_item`、`order_color_tag`、`customer_mark`、`order_message_template`、`order_message_record`、`refund`、`ogl_carriage`、`forecast` |
| promotion | `promotion_action`、`promotion_action_product`、`promotion_auto_add`、`auto_delete_config` |
| ad | `ad_campaign`、`ad_campaign_product`、`ad_cpo_product`、`ad_strategy`、`ad_strategy_campaign`、`ad_strategy_log`、`ad_stat_daily` |
| selection | `sel_product`、`sel_category`、`sel_keyword`、`selection_follow` |
| source | `ali_account`、`source_goods`、`purchase_order`、`purchase_order_item`、`purchase_demand`、`purchase_demand_link` |
| finance | `vip_plan`、`vip_code`、`vip_redeem_record`、`score_log`、`pay_order` |
| ai | `ai_task`、`media_record` |
| watermark | `watermark_template`、`watermark_log` |
| task | `async_task`、`async_task_item`、`outbox`、`idempotency` |
| notification | `notification` |
| config | `config_item`、`advertising`、`exchange_rate` |
| platform/webhook | `ozon_event`、`sync_cursor`（新增） |
| 跨域共享（只读） | `audit_log`（仅写，不读业务） |
| admin（独立库 `erp_admin`） | `admin_user`、`admin_role`、`admin_session`、`approval`、`admin_audit_log`、`impersonation_log` |
| admin/CRM（独立库） | `tenant_note`、`support_ticket`、`ticket_message`、`notice`、`feature_flag`、`quota_override` |
| 租户内团队 | `delegation`（auth 域）、`delegation_shop_scope`（新增，见 BE-SCHEMA-12） |

---

## 3. Architecture Items（ARCH-ITEM）

- [ ] **ARCH-ITEM-1.1 [API 接入与中间件层 `internal/middleware`]**
  - **Purpose**：统一鉴权、租户、限流、幂等、审计、异常兜底、trace/日志，281 端点共用一条链。
  - **Dependencies**：Redis（限流/幂等）、MySQL（`idempotency`/`audit_log`）、OTel。
  - **Data Store**：`idempotency`、`audit_log`（只写）。
  - **Scaling**：无状态，HPA 3~20；中间件内不做阻塞调用（限流用 Redis Lua 单次往返）。

- [ ] **ARCH-ITEM-1.2 [auth 域]**
  - **Purpose**：注册/登录/发码/SSO/找回密码/refresh 轮换/登出/设备管理/子账号切换。
  - **Dependencies**：阿里云短信+验证码（`pkg/sms`）、Redis（会话/黑名单/限流）。
  - **Data Store**：`user`、`user_session`、`user_device`、`sms_code`、`delegation`。
  - **Scaling**：无状态；短信通道限流在 Redis 维度（mobile/IP）。

- [ ] **ARCH-ITEM-1.3 [shop 域]**
  - **Purpose**：店铺 CRUD、API/Cookie/通知健康检查、余额/仓库/限额同步、分组与自动库存、云仓绑定。
  - **Dependencies**：`pkg/platform/ozon`、`pkg/crypto`、WMS 适配器、task/outbox。
  - **Data Store**：`shop`、`shop_group*`、`shop_warehouse`、`shop_check_log`。
  - **Scaling**：健康检查类接口走队列（`shop.check`），避免用户狂点打爆 Ozon。

- [ ] **ARCH-ITEM-1.4 [product 域]**
  - **Purpose**：在线商品列表/同步/批量改价改库存改重量/归档恢复/重上/搬家/图片修复；采集箱、草稿、收藏、SKU 批量上架、上架记录、跟卖巡查。
  - **Dependencies**：shop（凭证）、ozon adapter、task/outbox、OSS、watermark、ai。
  - **Data Store**：`product`、`product_sku`、`collect_*`、`favorite_item`、`import_log*`、`patrol_*`。
  - **Scaling**：写全走队列；列表读从库；`counts` 走 Redis（由同步任务增量维护）。

- [ ] **ARCH-ITEM-1.5 [order 域]**
  - **Purpose**：FBS/rFBS/FBP 同步与列表、备货、一键备货、拆分、取消、面单、退货四动作、消息模板与发送、买家黑名单、颜色标签、OGL 组包、贴单预报。
  - **Dependencies**：shop、ozon adapter、label worker、OSS、source（采购需求生成）、notification。
  - **Data Store**：`order`（hash 分区）、`order_item`、`refund`、`ogl_carriage`、`forecast`、`order_message_*`。
  - **Scaling**：按 shop 分片消费；面单合并 PDF 独立队列（`q.order.label` 限 4 并发，避免大文件占内存）。

- [ ] **ARCH-ITEM-1.6 [promotion 域]**
  - **Purpose**：活动同步、候选/在活动商品、参加/退出、自动添加规则、自动删促销、促销日志。
  - **Dependencies**：product、ozon adapter、cron、task。
  - **Data Store**：`promotion_action*`、`promotion_auto_add`、`auto_delete_config`。
  - **Scaling**：写走队列；自动添加按店铺串行（每店 500 条/次上限）。

- [ ] **ARCH-ITEM-1.7 [ad 域]**
  - **Purpose**：广告活动/商品/CPO/胡萝卜、出价与预算、统计聚合、**分时策略调度**。
  - **Dependencies**：Performance API（OAuth2 token 缓存）、cron（每分钟）、task。
  - **Data Store**：`ad_campaign*`、`ad_cpo_product`、`ad_strategy*`、`ad_stat_daily`。
  - **Scaling**：策略调度单实例 + 全局锁；单分钟变更上限 200 条，超出顺延（08 §10）。

- [ ] **ARCH-ITEM-1.8 [source 域（1688/PDD/采购）]**
  - **Purpose**：1688 授权与续期、1688 商品采集、采购单同步、付款链接、物流轨迹、采购需求生成/关联/到货回填、货源库导入导出。
  - **Dependencies**：1688 开放平台、PDD、`pkg/platform/ali1688`、order（只读 event）、OSS（模板/导出）。
  - **Data Store**：`ali_account`、`source_goods`、`purchase_*`。
  - **Scaling**：token 刷新单独 cron（提前 30min 刷新）+ 失败告警；同步走队列。

- [ ] **ARCH-ITEM-1.9 [labeling 域（贴单/预报/OGL）]**
  - **Purpose**：预报 precheck/submit/assert、预报记录、OGL 发运单（货件/配送方式/通行证/货位标签/拣货单 PDF）。
  - **Dependencies**：WMS（`[WMS_HOST]`）、ozon adapter、OSS、task。
  - **Data Store**：`forecast`、`ogl_carriage`。
  - **Scaling**：纯队列；PDF 生成 worker 独立池。

- [ ] **ARCH-ITEM-1.10 [selection / analytics 域]**
  - **Purpose**：榜单、类目、关键词、跟卖监控、大盘、大屏、店铺经营分析、Ozon Analytics 拉取与 ABC 计算。
  - **Dependencies**：采集管道（外部）、`/v1/analytics/data`、cron 聚合。
  - **Data Store**：`sel_product`、`sel_category`、`sel_keyword`、`selection_follow` + 日聚合表。
  - **Scaling**：读多写少；榜单读 Redis ZSet，未命中落 MySQL；1.0 不上 ClickHouse（BE-DEC-11）。

- [ ] **ARCH-ITEM-1.11 [finance 域]**
  - **Purpose**：VIP 套餐/激活码/联合会员兑换、毛豆冻结-结算-退回、充值（微信/支付宝/卡密）、邀请返利、流水。
  - **Dependencies**：微信/支付宝回调、`entitlement` 策略、notification。
  - **Data Store**：`vip_plan`、`vip_code`、`vip_redeem_record`、`score_log`、`pay_order`。
  - **Scaling**：扣费必须走「预冻结 + 结算」两阶段（08 §15），`score_log` 是唯一可信账本，`user.bean` 为缓存列（BE-DEC-9）。

- [ ] **ARCH-ITEM-1.12 [ai / watermark / tools 域]**
  - **Purpose**：AI 生成（标题/描述/图片/视频/翻译/识图）、精铺流水线与草稿、水印模板与应用、定价器/利润计算器/物流试算/汇率。
  - **Dependencies**：DeepSeek、图像供应商、OCR/CLIP、libvips、OSS、finance（扣费）。
  - **Data Store**：`ai_task`、`media_record`、`watermark_*`、`config_item`（费率/档位）。
  - **Scaling**：AI/视频队列独立（`q.ai.{text,image,video}` 4/4/2）；定价求解是纯函数，需单测覆盖佣金档位迭代。

- [ ] **ARCH-ITEM-1.13 [task 域（任务中心 + Outbox）]**
  - **Purpose**：统一 `async_task`/`async_task_item`、提交/进度/取消/重试/去重、结果文件、Outbox 投递与 DLQ 重放。
  - **Dependencies**：RabbitMQ、Redis（进度/取消标记/去重）、OSS（结果文件）。
  - **Data Store**：`async_task`、`async_task_item`、`outbox`、`idempotency`。
  - **Scaling**：publisher 单实例（或 leader），扫表 10s 一次；任务表 180 天后归档删除。

- [ ] **ARCH-ITEM-1.14 [notification / config 域]**
  - **Purpose**：站内信、未读数、公告、webhook 推送；配置中心（广告位、佣金、物流价、权益、插件版本、特性开关）。
  - **Dependencies**：Redis（未读计数）、MQ（`notify.push`）。
  - **Data Store**：`notification`、`config_item`、`advertising`、`exchange_rate`。
  - **Scaling**：配置读走本地 60s 缓存 + 版本戳；公告类全局缓存。

- [ ] **ARCH-ITEM-1.15 [webhook 接收端 `/notify/ozon`（独立路由，无鉴权）]**
  - **Purpose**：Ozon 推送落地 —— 校验 `notify_id` → 写 `ozon_event`（幂等）→ 投递 MQ → 100ms 内 200。
  - **Dependencies**：shop（notify_id 归属）、MQ、Redis（去重）。
  - **Data Store**：`ozon_event`。
  - **Scaling**：独立 Deployment（与业务 api 隔离），限流按 IP+notify_id；**绝不在此做业务处理**。

- [ ] **ARCH-ITEM-1.16 [平台适配器 `pkg/platform/*` 与基础设施 `pkg/*`]**
  - **Purpose**：Ozon/WB/1688/PDD 客户端（限流/重试/熔断/指标/录制重放）、OSS、crypto、queue、lock、excel、response、pagination、logger/trace/metrics。
  - **Dependencies**：无业务依赖（只依赖 stdlib + 少数库）。
  - **Data Store**：无（凭证由调用方解密后传入）。
  - **Scaling**：连接池 `MaxIdleConnsPerHost=50`；限流桶按 `client_id+endpoint` 存 Redis，热路径本地桶 + 定期同步。

- [ ] **ARCH-ITEM-1.17 [admin 域（平台运营后台）]**
  - **Purpose**：租户生命周期管理、店铺运维、计费财务、内容 CMS、配置中心、任务/队列运维、风控处置、平台数据看板、客服工单、管理审计。
  - **Dependencies**：所有域的 `Admin*` 接口（`user.AdminFreeze` / `finance.AdminAdjustBean` / `task.AdminReplay` / `config.AdminSet` …）、`erp_admin` DSN、业务库**只读** DSN、OSS（导出）、TOTP/SSO。
  - **Data Store**：`erp_admin` 12 张表（`admin_user/role/session/approval/admin_audit_log/impersonation_log/tenant_note/support_ticket/ticket_message/notice/feature_flag/quota_override`）。
  - **Scaling**：无状态 2 副本；跨租户导出/批量操作走队列，`biz=admin.*`，单账号并发 1；大查询强制 30s 超时 + 只读副本。
  - **权限模型**：`admin_role.permissions JSON`（权限码数组）+ `data_scope`（all/assigned/readonly）；客服类角色 `assigned` 只可见分配给他的工单租户。

---

### 3.1 多租户模型与后台管理设计（ADMIN）

#### 3.1.1 后台功能矩阵

| 域 | 功能 | 关键约束 |
|---|---|---|
| 租户管理 | 列表/详情（VIP/毛豆/设备/店铺/子账号）、冻结/解冻、功能限制、强制下线、重置密码、手机号变更、注销与数据导出 | 手机号变更/注销 → 工单 + 审批；数据导出含 PII → 审批 + 水印 + 7 天下载期 |
| 店铺运维 | API/Cookie/通知失效清单、批量重新校验、Cookie 通道平台级灰度、异常店铺标记 | 只触发域服务动作，不直接改 `shop` |
| 计费财务 | 套餐与权益、卡密批次（生成/导入/导出/作废）、充值订单查询/补单/退款、毛豆调整、渠道对账 | 毛豆调整 > 1000 需审批；`score_log` 是账本，禁止直接 `UPDATE user.bean` |
| 内容 CMS | 广告位/首页入口、公告、帮助文档、插件下载与 `min_version`、多语言文案 | 发布后靠配置版本戳失效缓存，不写主动 `DEL` |
| 配置中心 | 佣金档位、物流价目、权益矩阵、限额（每日上品/设备数）、平台限流参数、特性开关 | 变更留 before/after diff；特性开关支持按租户名单灰度 |
| 任务运维 | 跨租户任务列表、失败重放、DLQ 查看/重放、队列深度、单店铺暂停 | 重放按 shard 限速（≤ 50 条/秒），避免二次风暴 |
| 风控 | 注册/登录异常、IP 聚类、限流命中榜、阶梯处置（限流 → 限功能 → 冻结） | 处置必填原因 + 到期时间；自动解冻走 cron |
| 数据看板 | 平台大盘（DAU/店铺数/GMV/任务成功率/同步延迟）、租户分群与留存、邀请渠道效果 | 只读副本；聚合结果缓存 5min |
| 客服工单 | 工单、关联 `trace_id` 与请求快照、脱敏跨租户只读查询、内部备注 | 查看凭证需独立权限 + 审批 + 审计 |
| 管理审计 | 全量操作检索/导出、敏感动作 diff、按租户/管理员/时间多维查询 | 保留 2 年，异地只读副本 |

#### 3.1.2 审批（四眼原则）

`approval(id, action, payload_hash, payload_json, requester_id, approver_id, status, expire_at)`：
申请（`X-Admin-Reason` 必填）→ 第二人审批 → 执行接口校验 `status=approved` **且 `payload_hash` 与本次请求一致**（防审批后篡改参数）→ 写 `admin_audit_log`。审批 2h 未执行自动过期；`super_admin` 也留记录，默认不可自批自审。

#### 3.1.3 代操作（impersonation）

- 默认**只读**：以租户视角看数据、复现问题；会话 30min 强制过期。
- 写操作：需关联工单号 + 二次审批；每次进入写 `impersonation_log`，并在租户侧消息中心投递「平台客服于 x 时访问」。
- 与租户侧子账号 `act_as` 严格区分：admin token 带 `aud=admin-imp` 与 `adm=<admin_id>`，**不可调用任何 `/api.*` 租户端点**。

#### 3.1.4 后台 API 规范

- 路径 `/admin.api.<模块>/<动作>`；响应 `{code,msg,data}`；分页 `page_size` 上限 **100**（租户侧 200）——防一次拖库。
- 危险操作：`POST` + `X-Admin-Reason` + `Idempotency-Key` + 可选 `X-Approval-Id`；缺 reason 直接 400。
- 全局列表强制默认时间窗 30 天 + 必须有过滤条件；跨租户导出一律异步 `biz=admin.export`，写审计并限制单账号并发 1。
- 后台不提供「任意 SQL / 直连控制台」入口；所有数据变更都有语义化端点。

#### 3.1.5 租户内多用户（子账号 / 团队协作）

- `delegation.role`：1 只读 / 2 运营 / 3 管理员；叠加**店铺范围**（全部 / 分组 / 指定店铺）→ 新增 `delegation_shop_scope`（BE-SCHEMA-12）。
- 子账号 `switch_account` 得 `act_as` token（权限取交集、禁止二次切换）；计费、店铺授权、删除店铺对子账号一律 403。
- 菜单由 `/api.menu/all` 按「角色 + 权益」下发；后端每个写接口再校验「角色是否允许该 action + 店铺是否在范围」（ABAC，不只是菜单隐藏）。
- 所有 `act_as` 请求写 `audit_log(act_as_user_id)`，租户管理员可在「操作日志」看到子账号动作。

#### 3.1.6 安全基线（后台）

| 项 | 要求 |
|---|---|
| 认证 | 密码 + TOTP 强制；IP 白名单；30min 空闲过期；5 次失败锁 30min |
| 授权 | 权限码 `admin:<domain>:<action>` + 数据范围 ABAC；高危动作再叠加审批 |
| 数据最小化 | 列表默认脱敏手机号/邮箱/API Key；`admin:secret:reveal` 才能解密，且每次解密记审计 + 10/h 限速 |
| 速率 | 写操作 60/min/账号、导出 5/h、解密 10/h、跨租户搜索 30/min |
| 隔离 | admin 端点不暴露任何租户业务写接口；admin JWT 不能调 `/api.*`，租户 JWT 不能调 `/admin.api.*` |
| 审计 | 每次管理操作：who/what/target/reason/before/after/ip/ua/trace_id，2 年留存 |

---

## 4. 关键设计决策（BE-DEC）—— 待你拍板

> 下表是这次「探讨方案」的核心。每行给推荐项，回复「按推荐」即可进入 M0；要改哪条直接说编号。

- [ ] **BE-DEC-1 服务形态：模块化单体 vs 微服务**
  - 选项 A（**推荐**）：模块化单体，4 进程同镜像。代价：域间仍是进程内调用，边界靠 lint 与表归属约束维持。
  - 选项 B：按域拆 6~8 个微服务。代价：32 周内几乎不可能交付 281 接口 + 分布式事务 + 6 套部署流水线。
  - 结论：A；把 `api.go` 接口与事件契约设计好，1.x 再按需拆 `product`/`order`。

- [ ] **BE-DEC-2 ORM 组合**
  - 选项 A（**推荐**）：GORM 只用于单表 CRUD 与事务写入；**列表/报表/聚合一律 sqlx 手写 SQL**（含 `EXPLAIN` 评审），迁移用 golang-migrate，关闭 GORM AutoMigrate。
  - 选项 B：全程 GORM。代价：`product` 列表多条件 + 区间筛选会生成不可控 SQL，P95 400ms 难保证。
  - 选项 C：sqlc 全量生成。代价：多一条 codegen 链路与学习成本，281 端点收益不明显（可 1.1 再评估）。
  - 结论：A。

- [ ] **BE-DEC-3 API 路径与契约**
  - 选项 A（**推荐**）：原样保留点号路径 `/api.<模块>/<动作>` 与字段名（snake_case），零改造对接前端与插件。
  - 选项 B：改造成规范 REST（`/v1/shops/{id}/products`）+ 一层兼容映射。代价：前端 281 处调用 + 表格列定义全改，工期 +3~4 周，收益为「好看」。
  - 结论：A；在 handler 内部保持规范分层，路径只是路由表的字符串。

- [ ] **BE-DEC-4 消息中间件**
  - 选项 A（**推荐**）：RabbitMQ 单一 broker；延迟重试用 TTL+DLX（或 Redis ZSet 定时搬运），**不引入第二套业务队列**。
  - 选项 B：Kafka。代价：运维重（ZK/KRaft）、单条 ack 语义弱于 RabbitMQ、团队不熟；收益是回放能力，1.0 用不到。
  - 选项 C：Redis Stream 全量替代。代价：无原生 DLQ/路由、消费组再平衡弱、堆积时内存吃紧。
  - 结论：A；事件溯源/审计回放需求出现时再评估 Kafka。

- [ ] **BE-DEC-5 同店铺串行**
  - 选项 A（**推荐**）：`q.<biz>` 按 `shop_id` 一致性哈希到 N 个分片队列（N=8），同店天然串行；再叠加**店铺漏桶**（Redis，按 Ozon 限流配置）+ 失败指数退避。
  - 选项 B（文档原方案）：全局 `lock:shop:{shop_id}` 300s。代价：长任务持锁期间该店所有操作排队，一键备货会卡住面单；锁超时/续期逻辑易错。
  - 结论：A，锁只用于「单资源临界区」（同步游标、支付回调）。

- [ ] **BE-DEC-6 Cookie 存放边界**
  - 选项 A（**推荐**）：Cookie 默认**只存插件本地**（`chrome.storage.local`），用于网页端专属操作；仅当服务端必须发网页请求（识图解析）时，用户显式授权后上传并按 `shop_id` 加密存储，且 24h 未用自动失效。
  - 选项 B：全部上传服务端加密存储（文档原设计）。代价：一次泄露 = 全量店铺会话丢；合规与事故半径大。
  - 结论：A；`shop.cookie_status` 保留，但语义变为「服务端副本是否可用」。

- [ ] **BE-DEC-7 订单表分区与归档**
  - 选项 A（**推荐**）：`PARTITION BY HASH(shop_id) PARTITIONS 16` + 90 天热数据 + 月度归档到 `order_archive`。
  - 选项 B（文档原设计）：`PARTITION BY RANGE(TO_DAYS(created_at))`。**致命问题**：MySQL 要求每个唯一键包含分区列 → `uk_shop_posting(shop_id, posting_number)` 必须加 `created_at`，`posting_number` 全局去重失效，upsert 会插重。
  - 选项 C：不分区，靠归档 + 索引。代价：单表 2.16 亿行/年后 DDL 与备份窗口不可接受。
  - 结论：A（详见 BE-SCHEMA-1）。

- [ ] **BE-DEC-8 多租户隔离**
  - 选项 A（**推荐**）：共享库共享表 + `user_id` 列 + **repo 层强制注入**（query builder 只暴露 `WithScope(scope)`，禁止直接持有 `*gorm.DB` 给 handler）+ `MustOwnShop` 校验中间件 + 越权单测（表驱动，覆盖每个列表端点）。
  - 选项 B：每租户独立 schema。代价：2000 个 schema 的迁移/备份/连接管理不可行。
  - 结论：A；委托账号用 `act_as` 时 scope 取交集（04 §3.4）。

- [ ] **BE-DEC-9 计费扣费模型**
  - 选项 A（**推荐**）：`score_log` 为唯一账本（append-only），`user.bean` 为物化余额并在同事务更新；扣费两阶段「冻结（写 `frozen` 流水）→ 结算/退回」，余额扣成负数一律拒绝。
  - 选项 B：直接 `bean -= fee`。代价：并发下超卖、部分失败无法按条退回（08 §15 明确要求按失败数退回）。
  - 结论：A。

- [ ] **BE-DEC-10 商品名搜索**
  - 选项 A（**推荐**）：1.0 只支持 `offer_id` 精确/前缀、`ozon_product_id`/`sku` 精确、`status`/价格/重量/时间区间；名称模糊搜索**不上**（俄语 ngram + 200 万行 LIKE 会打穿从库）。
  - 选项 B：MySQL FULLTEXT ngram。代价：俄语分词差、索引膨胀、写入放大。
  - 选项 C：1.0 就上 ES。代价：多一套集群与同步链路，需求频次低。
  - 结论：A；1.1 若确有需求用 ES（异步 binlog 同步）。

- [ ] **BE-DEC-11 选品宽表与 ClickHouse**
  - 选项 A（**推荐**）：1.0 用 MySQL 宽表 + 日聚合表（`sel_product` 按 `stat_date` 冗余），榜单读 Redis ZSet；数据量超 5000 万行或聚合 P95 > 2s 再上 CH。
  - 选项 B：1.0 就引入 ClickHouse。代价：数据管道 + 双写一致性 + 运维。
  - 结论：A，但**保留 CH 的字段契约**（`sel_product` 列即 CH 表结构），迁移不改接口。

- [ ] **BE-DEC-12 对外开放 API**
  - 选项 A（**推荐**）：1.0 只做内部 `pc`/`h5`/`plugin` 三种 Client，不对外发 token；`Client` 头已预留。
  - 选项 B：1.0 同期做 OAuth2 开放平台。代价：+授权码流程、scope、限流分级、开发者文档，工期 4~6 周。
  - 结论：A；1.1 再按 13 §8.6 规划。

- [ ] **BE-DEC-13 后台部署形态**
  - 选项 A（**推荐**）：独立 `cmd/adminapi` + 独立域名 `[ADMIN_HOST]` + 独立 JWT 密钥/audience + 独立连接池配额。代价：多一个 Deployment、多一份 OpenAPI spec。
  - 选项 B：与租户 API 同进程，`/admin.api.*` 路由组隔离。代价：同一连接池/同一密钥/同一限流器 → 后台大查询能拖垮租户接口，且一次路由配置失误即全站越权。
  - 结论：A。

- [ ] **BE-DEC-14 后台写路径**
  - 选项 A（**推荐**）：后台只调域 `Admin*` 方法；DB 账号对业务库仅 `SELECT`，物理上无法直写。代价：每个后台能力都要在域服务里加一个方法（约 20~30 个），但业务不变量只维护一份。
  - 选项 B：后台直写业务表（最快）。代价：状态机/审计/缓存失效在两条路径各写一遍，两周后必然不一致。
  - 结论：A。

- [ ] **BE-DEC-15 后台认证强度**
  - 选项 A（**推荐**）：密码 + TOTP 强制 + IP 白名单；可选企业微信/钉钉 SSO 作为第二因子替代。
  - 选项 B：仅密码 + 图形验证码。代价：后台可封租户、可调毛豆，等于资金权限，弱认证不可接受。
  - 结论：A。

- [ ] **BE-DEC-16 后台代操作（impersonation）边界**
  - 选项 A（**推荐**）：默认只读；写代操作需工单 + 审批 + 30min 会话 + 租户可见。
  - 选项 B：不提供代操作，客服只能看脱敏数据。代价：排障效率极低（「用户说上架失败」无法复现）。
  - 选项 C：全权代操作（等同租户）。代价：一次内部作恶即全量租户数据失守，且无法定责。
  - 结论：A。

- [ ] **BE-DEC-17 租户内子账号权限粒度**
  - 选项 A（**推荐**）：角色（只读/运营/管理员）× 店铺范围（全部/分组/指定店铺），双维 ABAC，后端逐接口校验。
  - 选项 B：只做角色、不分店铺。代价：多店卖家无法把某个店交给运营，实际会被绕开（共用主账号）。
  - 结论：A。

---

## 5. Schema 修正清单（BE-SCHEMA）—— 落地前必须先改 DDL

> 这些是通读 `docs/sql/schema.sql` 后发现的**会导致线上事故**的问题，建议在 M0 的 `0001_init` 之前修掉，而不是等 M8「硬化」。

- [ ] **BE-SCHEMA-1 订单表分区与唯一键冲突（高危）**
  - 问题：`PARTITION BY RANGE(TO_DAYS(created_at))` 与 `UNIQUE KEY uk_shop_posting (shop_id, posting_number)` 不可共存（MySQL 8 要求唯一键包含全部分区列）。若强行加 `created_at`，upsert 语义从「按 posting 覆盖」变成「按 posting+时间插入」，webhook 重复推送会造出重复订单。
  - 修正：`PARTITION BY HASH(shop_id) PARTITIONS 16`；`order_item` 同样按 `shop_id` hash（父表 join 同分区，避免跨分区扫描）。

- [ ] **BE-SCHEMA-2 软删除与唯一键语义错误（高危）**
  - 问题：`uk_user_client (user_id, api_client_id, deleted_at)` 在 MySQL 中**多个 NULL 互不冲突** → 同用户可无限添加同一 Client-Id；且软删后无法重建同 key 记录（旧行 deleted_at 有值，新行 NULL，实际可插入，但再删一次又冲突）。`product.uk_shop_offer(shop_id, offer_id)` 让「删除后重新上架同一 offer_id」直接报 1062。
  - 修正：`deleted_at` 改为 `NOT NULL DEFAULT '1970-01-01 00:00:00.000'`，删除时写 `NOW(3)`；唯一键改为 `(user_id, api_client_id, deleted_at)` / `(shop_id, offer_id, deleted_at)`；查询统一 `deleted_at = '1970-01-01 00:00:00.000'`（由 repo 强制，禁止裸查）。

- [ ] **BE-SCHEMA-3 缺失表 `sync_cursor`（阻塞同步断点续传）**
  - 07 §6 明确要求按游标断点续传，05 未建表。
  - 修正：新增 `sync_cursor(shop_id, resource, cursor, extra_json, updated_at)`，唯一键 `(shop_id, resource)`。

- [ ] **BE-SCHEMA-4 `order` 缺汇率快照（利润不可审计）**
  - 问题：08 §5.5 用 `fx(CNY→RUB)` 算 `source_cost`/`profit`，但不存汇率 → 汇率变动后历史利润无法复算，对账纠纷无凭据。
  - 修正：`order.fx_pair VARCHAR(16)`、`order.fx_rate DECIMAL(18,8)`、`order.fx_date DATE`；`order_item` 冗余 `fx_rate`。

- [ ] **BE-SCHEMA-5 拆分货件缺父子关系**
  - 问题：08 §5.4 要求「本地生成子单并维护 `parent_posting`」，05 的 `order` 无此列。
  - 修正：`order.parent_posting VARCHAR(64) NOT NULL DEFAULT ''` + `KEY idx_parent (parent_posting)`。

- [ ] **BE-SCHEMA-6 凭证加密缺 `key_id`（无法轮换）**
  - 问题：`api_key_enc VARBINARY(512)` 未记录使用的密钥版本，KEK 轮换时无法灰度解密。
  - 修正：`shop.cred_key_id VARCHAR(32) NOT NULL DEFAULT ''`；同时补 `ad_client_id_enc` / `ad_client_secret_enc`（07 §3.1 提到但 05 未建）。

- [ ] **BE-SCHEMA-7 `ozon_event` 缺幂等唯一键（webhook 风暴会重复入队）**
  - 修正：`payload_hash CHAR(64)` + `UNIQUE KEY uk_event_dedup (notify_id, event_type, payload_hash)` + `KEY idx_shop_time (shop_id, created_at)`；插入用 `INSERT IGNORE`。

- [ ] **BE-SCHEMA-8 越权过滤缺 `user_id` 冗余列**
  - 问题：`promotion_action`、`promotion_action_product`、`ad_campaign_product`、`ad_cpo_product`、`promotion_action` 等只有 `shop_id`，列表接口要按 `user_id` 过滤时必须 join `shop`；一旦 `shop` 被删除/迁移，历史数据归属丢失。
  - 修正：给这些表加 `user_id BIGINT UNSIGNED NOT NULL DEFAULT 0` + `KEY idx_user (user_id, ...)`，写入时由 service 填充；历史数据用一次性 backfill 迁移。

- [ ] **BE-SCHEMA-9 买家个人信息缺保留策略（合规）**
  - 问题：`order.customer_name/phone/address` 永久保留，且未加密。
  - 修正：① `customer_phone_enc`/`customer_address_enc` 或列级 AES（读时解密，列表只回显脱敏）；② 新增 cron「PII 到期清理」（订单完结 180 天后清空 PII 列，保留统计字段）；③ `audit_log` 记录 PII 访问（可选 P2）。

- [ ] **BE-SCHEMA-10 字段类型/索引小修**
  - `advertising.start_time/end_time INT` → `DATETIME NULL`（文档语义是时间区间）。
  - `async_task` 加 `KEY idx_biz_status (biz, status, created_at)`（队列监控与重试用）。
  - `idempotency` 加 `KEY idx_expire (expire_at)` 并配 cron 清理（否则表无限膨胀）。
  - `product` 加 `KEY idx_user_created (user_id, created_at)`、`KEY idx_user_offer (user_id, offer_id)`（跨店按货号查）。
  - `order` 的 `status VARCHAR(40)` 建议配 `order_status` 字典表 + 应用层枚举校验（避免脏值进入状态机）。

- [ ] **BE-SCHEMA-11 后台库 `erp_admin`（12 张表，与业务库物理分离）**

```sql
CREATE DATABASE IF NOT EXISTS erp_admin DEFAULT CHARSET utf8mb4;

-- 管理员与角色
CREATE TABLE erp_admin.admin_user (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  username VARCHAR(64) NOT NULL,
  password_hash VARCHAR(120) NOT NULL,
  totp_secret_enc VARBINARY(256) NULL,
  real_name VARCHAR(60) NOT NULL DEFAULT '',
  mobile_enc VARBINARY(256) NULL,
  email VARCHAR(120) NOT NULL DEFAULT '',
  role_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  status TINYINT NOT NULL DEFAULT 1,            -- 1 正常 0 停用 2 锁定
  ip_allowlist JSON NULL,                       -- ["10.0.0.0/8", "[OFFICE_IP]"]
  last_login_at DATETIME NULL,
  pwd_changed_at DATETIME NULL,                 -- 90 天强制改密
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  UNIQUE KEY uk_username (username)
) ENGINE=InnoDB;

CREATE TABLE erp_admin.admin_role (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  code VARCHAR(40) NOT NULL,                    -- super_admin/ops/finance/cs/risk/auditor
  name VARCHAR(60) NOT NULL,
  permissions JSON NOT NULL,                    -- ["admin:tenant:list","admin:user:freeze",...]
  data_scope ENUM('all','assigned','readonly') NOT NULL DEFAULT 'assigned',
  status TINYINT NOT NULL DEFAULT 1,
  UNIQUE KEY uk_code (code)
) ENGINE=InnoDB;

CREATE TABLE erp_admin.admin_session (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  admin_user_id BIGINT UNSIGNED NOT NULL,
  session_id CHAR(32) NOT NULL,
  ip VARCHAR(45) NOT NULL DEFAULT '',
  ua VARCHAR(255) NOT NULL DEFAULT '',
  idle_expire_at DATETIME NOT NULL,             -- 30min 滑动
  revoked_at DATETIME NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  UNIQUE KEY uk_session (session_id),
  KEY idx_admin (admin_user_id)
) ENGINE=InnoDB;

-- 审批（四眼）
CREATE TABLE erp_admin.approval (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  action VARCHAR(64) NOT NULL,                  -- finance.bean_adjust / tenant.freeze ...
  payload_hash CHAR(64) NOT NULL,
  payload_json JSON NOT NULL,
  requester_id BIGINT UNSIGNED NOT NULL,
  approver_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  status TINYINT NOT NULL DEFAULT 0,            -- 0 待审 1 通过 2 拒绝 3 已执行 4 过期
  reason VARCHAR(500) NOT NULL DEFAULT '',
  expire_at DATETIME NOT NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_status_time (status, created_at)
) ENGINE=InnoDB;

-- 管理审计（2 年）
CREATE TABLE erp_admin.admin_audit_log (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  admin_user_id BIGINT UNSIGNED NOT NULL,
  module VARCHAR(40) NOT NULL DEFAULT '',
  action VARCHAR(64) NOT NULL,
  target_type VARCHAR(40) NOT NULL DEFAULT '',  -- user/shop/order/pay_order/config
  target_id VARCHAR(64) NOT NULL DEFAULT '',
  target_user_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  before_json JSON NULL,
  after_json JSON NULL,
  reason VARCHAR(500) NOT NULL DEFAULT '',
  approval_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  ip VARCHAR(45) NOT NULL DEFAULT '',
  ua VARCHAR(255) NOT NULL DEFAULT '',
  trace_id CHAR(32) NOT NULL DEFAULT '',
  result VARCHAR(16) NOT NULL DEFAULT '',
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_admin_time (admin_user_id, created_at),
  KEY idx_target (target_type, target_id),
  KEY idx_tenant_time (target_user_id, created_at)
) ENGINE=InnoDB;

CREATE TABLE erp_admin.impersonation_log (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  admin_user_id BIGINT UNSIGNED NOT NULL,
  target_user_id BIGINT UNSIGNED NOT NULL,
  mode ENUM('read','write') NOT NULL DEFAULT 'read',
  reason VARCHAR(500) NOT NULL DEFAULT '',
  ticket_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  approval_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  started_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  ended_at DATETIME NULL,
  trace_id CHAR(32) NOT NULL DEFAULT '',
  KEY idx_admin_time (admin_user_id, started_at),
  KEY idx_tenant (target_user_id, started_at)
) ENGINE=InnoDB;

-- CRM / 运营
CREATE TABLE erp_admin.tenant_note (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  admin_user_id BIGINT UNSIGNED NOT NULL,
  content TEXT NOT NULL,
  tags JSON NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_user_time (user_id, created_at)
) ENGINE=InnoDB;

CREATE TABLE erp_admin.support_ticket (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  title VARCHAR(255) NOT NULL,
  category VARCHAR(40) NOT NULL DEFAULT '',
  priority TINYINT NOT NULL DEFAULT 2,          -- 1 P0 2 P1 3 P2
  status TINYINT NOT NULL DEFAULT 0,            -- 0 待受理 1 处理中 2 已解决 3 关闭
  assignee_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  trace_id CHAR(32) NOT NULL DEFAULT '',
  snapshot_json JSON NULL,                      -- 关联请求快照（脱敏）
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  closed_at DATETIME NULL,
  KEY idx_status_time (status, created_at),
  KEY idx_user (user_id)
) ENGINE=InnoDB;

CREATE TABLE erp_admin.ticket_message (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  ticket_id BIGINT UNSIGNED NOT NULL,
  sender_type ENUM('tenant','admin') NOT NULL,
  sender_id BIGINT UNSIGNED NOT NULL,
  content TEXT NOT NULL,
  attachments JSON NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_ticket (ticket_id, created_at)
) ENGINE=InnoDB;

CREATE TABLE erp_admin.notice (                 -- 全局公告：发布时扇出到租户 notification
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  title VARCHAR(255) NOT NULL,
  content MEDIUMTEXT NOT NULL,
  level TINYINT NOT NULL DEFAULT 1,             -- 1 普通 2 重要 3 紧急
  target ENUM('all','vip_level','tenant_list') NOT NULL DEFAULT 'all',
  target_value JSON NULL,
  publish_at DATETIME NULL,
  expire_at DATETIME NULL,
  status TINYINT NOT NULL DEFAULT 0,            -- 0 草稿 1 已发布 2 下线
  admin_user_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  KEY idx_status_time (status, publish_at)
) ENGINE=InnoDB;

CREATE TABLE erp_admin.feature_flag (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  `key` VARCHAR(80) NOT NULL,
  description VARCHAR(255) NOT NULL DEFAULT '',
  enabled TINYINT NOT NULL DEFAULT 0,
  rollout_json JSON NULL,                       -- {"percent":10} 或 {"user_ids":[...]}
  scope ENUM('global','vip','tenant_list') NOT NULL DEFAULT 'global',
  updated_by BIGINT UNSIGNED NOT NULL DEFAULT 0,
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  UNIQUE KEY uk_key (`key`)
) ENGINE=InnoDB;

CREATE TABLE erp_admin.quota_override (         -- 临时放开/收紧租户限额
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  user_id BIGINT UNSIGNED NOT NULL,
  feature VARCHAR(64) NOT NULL,                 -- listing_daily / device_limit / shop_count
  `value` INT NOT NULL,
  expire_at DATETIME NOT NULL,
  reason VARCHAR(500) NOT NULL DEFAULT '',
  admin_user_id BIGINT UNSIGNED NOT NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  UNIQUE KEY uk_user_feature (user_id, feature)
) ENGINE=InnoDB;

-- 最小权限：后台账号对业务库只读（物理上禁止直写）
CREATE USER IF NOT EXISTS 'erp_admin_app'@'%' IDENTIFIED BY '[ADMIN_DB_PWD]';
GRANT SELECT, INSERT, UPDATE, DELETE ON erp_admin.* TO 'erp_admin_app'@'%';
GRANT SELECT ON maozi_erp.* TO 'erp_admin_app'@'%';
```

- [ ] **BE-SCHEMA-12 租户内子账号的店铺范围**

```sql
CREATE TABLE delegation_shop_scope (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  delegation_id BIGINT UNSIGNED NOT NULL,
  scope_type ENUM('all','group','shops') NOT NULL DEFAULT 'all',
  group_ids JSON NULL,
  shop_ids JSON NULL,
  UNIQUE KEY uk_delegation (delegation_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
```

- [ ] **BE-SCHEMA-13 租户生命周期字段**

```sql
ALTER TABLE `user`
  ADD COLUMN frozen_at DATETIME NULL,
  ADD COLUMN frozen_reason VARCHAR(255) NOT NULL DEFAULT '',
  ADD COLUMN frozen_by BIGINT UNSIGNED NOT NULL DEFAULT 0,   -- admin_user_id
  ADD COLUMN limit_flags JSON NULL;                            -- {"ai":false,"listing":true}
```

---

## 6. API 契约落实（BE-API）

- [ ] **BE-API-1 统一响应与错误映射**：单一 `response.Render(c, err)`；`AppError{HTTP, Code, ErrCode, Msg, Data, Cause}`；HTTP 401/403/429/500 与 `code=0` 业务码并存；`raw_msg` 一律折叠到 `data.raw_msg`（01 §5.6 要求不得吞错）。
- [ ] **BE-API-2 幂等中间件**：读 `Idempotency-Key` → Redis `SET NX` 占位（短 TTL）→ 查 `idempotency` 表命中即回放 → 成功后写响应体，24h 过期；未带 key 的写接口按「user+biz+参数摘要」做 5s 去重（防连点）。
- [ ] **BE-API-3 分页规范化**：`page/page_size`（默认 10，最大 200，超出截断）、`sort_field` 白名单、`*_range` 双值校验；**offset 上限 20,000**，超过返回 400 并要求加筛选（或走导出）；导出走异步不受限（04 §2.3/§9）。
- [ ] **BE-API-4 契约文档与漂移检查**：handler 注解 → `swag` → `docs/openapi/openapi.yaml`；CI 用 `oasdiff` 比对「06 文档接口清单快照」，新增/删除端点必须显式更新快照。
- [ ] **BE-API-5 上传下载**：multipart → magic number 校验 → 二次编码去 EXIF → OSS 私有 bucket → 5min 签名 URL；导出返回 `{url, expire_at}`；禁止前端拼 bucket 域名（04 §6）。
- [ ] **BE-API-6 公开接口保护**：🔓 5 组接口 IP 限流 120/min + 结果缓存（佣金表 1h、物流 1h、汇率 5min、插件版本 10min），并加 `Cache-Control: public, max-age` 让 CDN 兜住。
- [ ] **BE-API-7 Webhook 端点**：`POST /notify/ozon` 单独路由组，跳过 auth 但走「notify_id 归属 + IP 白名单 + body 大小限制」；返回体固定 `200 {"ok":true}`；处理预算 100ms。
- [ ] **BE-API-8 请求头契约**：`Client`（pc/h5/plugin 白名单）、`X-Device-Id`（登录时绑定，后续校验与会话一致，防伪造绕设备上限）、`Accept-Language`、`X-Trace-Id`。
- [ ] **BE-API-9 后台 API 命名空间与网关**：`/admin.api.<模块>/<动作>` 独立路由组挂在 `adminapi` 进程；Ingress 仅放行 `[ADMIN_HOST]` + IP 白名单（可选 mTLS）；独立 rate-limit 桶与独立连接池；`/admin.api.*` 与 `/api.*` **不共享中间件实例**。
- [ ] **BE-API-10 配置下发链路**：后台写 `config_item`/`advertising`/`vip_plan` → 版本号 +1 → 租户公开接口（`/api.config/*`、`/api.ozon/category`）按版本读缓存，10s 内全量生效；后台「变更预览」用同一读路径渲染，避免所见非所得。

---

## 7. 数据与一致性（BE-DATA）

- [ ] **BE-DATA-1 状态计数**：`counts` 不查 `COUNT(*)`；同步任务结束时重算并写 `prod:count:{shop_id}` Hash（5min TTL + 同步后主动刷新）；`get_counts` 直读 Redis。
- [ ] **BE-DATA-2 热点查询与索引对照**（落地时逐条 `EXPLAIN` 验收）

| # | 查询 | 建议索引 |
|---|---|---|
| 1 | 商品列表 `user_id + status + shop_ids + 价格区间 + 排序` | `idx_user_status_created (user_id,status,created_at)` + `idx_shop_status (shop_id,status)` |
| 2 | 商品计数（状态页签） | 不查表 → Redis |
| 3 | 订单列表 `user_id + status + in_process_at 区间` | `idx_user_status_time (user_id,status,in_process_at)` |
| 4 | 订单按货件号 | `uk_shop_posting (shop_id,posting_number)` |
| 5 | 退款待处理 | `idx_user_state (user_id,state,created_at)` |
| 6 | 任务列表/进度 | `idx_user_time (user_id,created_at)`、`uk_task (task_id)` |
| 7 | 未读消息 | `idx_user_read (user_id,is_read,created_at)` |
| 8 | 广告统计 | `uk_dim (shop_id,campaign_id,ozon_sku,stat_date)` |
| 9 | 采购需求 | `idx_user_status (user_id,status)` |
| 10 | webhook 去重 | `uk_event_dedup (notify_id,event_type,payload_hash)` |

- [ ] **BE-DATA-3 连接池与并发**：`api` 每副本 `MaxOpen=30/MaxIdle=10/ConnMaxLifetime=30m`；`worker` 每副本 20；MySQL `max_connections=1000`，api 6 副本 + worker 6 副本 ≈ 300 连接，留 3× 余量；慢查询阈值 200ms 入 `slow.log` 并每日巡检 Top10。
- [ ] **BE-DATA-4 归档与清理**：`order/order_item` 90 天搬 `order_archive`；`async_task` 180 天清理；`ozon_event` 90 天清理；`audit_log` 180 天；`idempotency` 过期即删；全部 cron + 限速批量（每批 ≤ 5000 行 + sleep）。
- [ ] **BE-DATA-5 读一致性**：写请求后 3s 内同 session 读主（`ctx` 打标）；`/api.user/info`、`batch_status` 这类「写完立刻读」的接口**固定读主**。
- [ ] **BE-DATA-6 对账**：每日 06:00 比对 `ozon_event` 与本地订单/商品差异，写 `audit_log` + P2 告警（09 §7.4）。

---

## 8. 异步与调度（BE-ASYNC）

- [ ] **BE-ASYNC-1 提交事务模板**：`service` 内单事务写 `async_task` + `async_task_item` + `outbox`，提交后返回 `task_id`；**禁止先投 MQ 再写库**。
- [ ] **BE-ASYNC-2 队列拓扑落地**：`erp.task` 直连交换机，`q.<biz>` 队列，`x-dead-letter-exchange=erp.dlx`；高位队列（`order.ship`/`order.label`）与低位（`product.sync`/`export`）分池，worker 进程按 `WORKER_QUEUES` 环境变量订阅，同一镜像可起多个池。
- [ ] **BE-ASYNC-3 重试矩阵**：网络/5xx 3 次（200ms×2^n+jitter）；429 3 次（1s/3s/9s + 读 `Retry-After`）；401 不重试并暂停店铺任务 + 站内信；422 不重试逐条回写；409 先同步再重试 1 次（09 §6）。
- [ ] **BE-ASYNC-4 取消与重试**：取消写 Redis `cancel:{task_id}`，Worker 每批检查；重试只重跑失败项，新 `task_id` + `payload.retry_of`。
- [ ] **BE-ASYNC-5 平台限流**：`pkg/platform/ozon` 内按 `client_id+endpoint` 令牌桶（Redis Lua，本地桶定期回填）；配置来自 `configs/base.yaml`（07 §4）；429 激增触发 P2 告警。
- [ ] **BE-ASYNC-6 Cron 清单**：按 09 §5 全量落地（订单 5min、FBP 15min、商品 30min、促销 30/10min、广告统计 10 * * *、分时策略每分钟、自动库存 30min、汇率每小时、类目 05:00、退货 15min、余额 2h、清理 03:00、对账 06:00），每个任务 `--once` 可手动补跑。
- [ ] **BE-ASYNC-7 进度与结果**：Redis `task:{id}` 实时进度；结果文件（xlsx/pdf）写 OSS，30 天后清理，元数据 180 天。

---

## 9. 安全（BE-SEC）

- [ ] **BE-SEC-1 认证与会话**：JWT 2h + refresh 30d 轮换 + 复用检测；登出写 `token:black:{jti}`；设备上限按 VIP 套餐，登录时校验 `X-Device-Id` 与会话绑定。
- [ ] **BE-SEC-2 授权矩阵**：权限码表 + 资源归属 + 权益检查三层；`act_as` 取权限交集且禁止二次切换；所有 `act_as` 请求写审计。
- [ ] **BE-SEC-3 凭证加密**：KEK(Vault/KMS) → DEK(每行) → AES-256-GCM，AAD=`shop_id|field|key_id`；列表只回显 `api_key_safe`；日志过滤 `api_key|cookie|authorization|password|refresh_token`。
- [ ] **BE-SEC-4 输入校验**：validator + 枚举白名单 + SQL 参数化 + 排序字段白名单 + 上传 magic number + SSRF 校验；禁止把用户输入拼进 Ozon 请求体以外的任何地方。
- [ ] **BE-SEC-5 限流与防刷**：04 §7 表全量落地（登录 10/10min、发码 1/60s+5/天、注册 20/天、公开 120/min、列表 60/min、批量 20/min、同步 6/min、上传 30/min、支付 10/min）。
- [ ] **BE-SEC-6 响应头与 CORS**：CSP `default-src 'self'` + 白名单 CDN/alicaptcha；HSTS；`X-Content-Type-Options`；CORS 只放行 `[APP_HOST]` 与插件 `chrome-extension://<id>`。
- [ ] **BE-SEC-7 依赖与镜像**：`govulncheck` + `trivy` 进 CI；镜像 distroless、非 root；密钥只从环境/Secret 注入。
- [ ] **BE-SEC-8 后台认证/授权/审批**：密码 + TOTP、IP 白名单、30min 空闲、5 次锁定、90 天强制改密；权限码 + 数据范围 ABAC；高危动作强制 `approval` 且校验 `payload_hash`；`super_admin` 不可自批；审计 2 年。
- [ ] **BE-SEC-9 敏感数据查看与代操作**：手机号/邮箱/API Key 列表默认脱敏；`admin:secret:reveal` 才能解密（审批 + 审计 + 10/h 限速）；impersonation 默认只读、写需工单 + 审批、30min 过期、租户侧可见。
- [ ] **BE-SEC-10 双向隔离验证**：租户 JWT 打 `/admin.api.*` → 401；admin JWT 打 `/api.*` → 401；`act_as` token 不可再 `switch_account`；写进集成测试，每次发布必跑。

---

## 10. 运维与发布（BE-OPS）

- [ ] **BE-OPS-1 健康检查**：`/healthz`、`/readyz`（含迁移版本校验，避免新旧版本混跑）。
- [ ] **BE-OPS-2 优雅停机**：`SIGTERM` → 停止接新请求 → MQ `Cancel` 消费 → 等 in-flight（≤30s）→ 释放锁。
- [ ] **BE-OPS-3 迁移纪律**：expand-contract；每个迁移带 `down` 与 staging 演练记录；破坏性变更（删列/改类型）单独版本、延后一版执行。
- [ ] **BE-OPS-4 扩容**：`worker` 用 KEDA 按队列深度（阈值 200/副本）；`cron` 单副本；`api` CPU HPA。
- [ ] **BE-OPS-5 监控告警**：09 §8 + 11 §7.2 全量规则入库；Grafana 四块看板（业务/接口/平台/资源）。
- [ ] **BE-OPS-6 备份演练**：每日全备 + binlog；季度「主库切换 + MQ 堆积恢复」演练写入 `docs/runbook.md`。
- [ ] **BE-OPS-7 Runbook**：队列积压、店铺 API 失效、webhook 洪峰、导出堆积、主从延迟、插件版本不兼容、误删恢复（11 §8）。
- [ ] **BE-OPS-8 后台发布与运维**：`adminapi` 独立 Deployment（2 副本）+ 独立 Ingress 与证书；发布走「迁移 → adminapi → api」顺序（后台契约先行，避免后台先行调用未上线的域方法）；后台故障不影响租户侧可用性（前端只显示「后台维护中」，租户 API 不受影响）。
- [ ] **BE-OPS-9 后台监控**：独立看板（管理操作量/审批积压/解密次数/导出量/失败率）；审批超 2h 未处理、单账号解密频率异常、非白名单 IP 尝试登录 → P1 告警。

---

## 11. 测试与验收（BE-TEST）

- [ ] **BE-TEST-1 单测分层**：纯函数（定价求解、计费、状态机、解析器）覆盖率 ≥ 80%；service 用 fake repo；**禁止**单测连真实 MySQL。
- [ ] **BE-TEST-2 平台录制重放**：`pkg/platform/ozon` 内置 `Recorder`，按 `testdata/ozon/<endpoint>_<case>.json` 回放；CI 跑「成功/429/401/422/5xx」五类分支。
- [ ] **BE-TEST-3 契约测试**：`06` 清单 → 表驱动 golden test，校验路径/方法/必填参数/响应字段名（防重构改名）。
- [ ] **BE-TEST-4 集成测试**：testcontainers 起 MySQL/Redis/RabbitMQ；覆盖「提交任务 → Outbox → 消费 → 回写 → 查进度」全链路。
- [ ] **BE-TEST-5 压测**：k6 场景（商品列表 200 并发、订单列表 100、批量改价 50、webhook 500/s）；指标门槛：列表 P95 < 400ms、webhook 3s 内 100% 200、无 5xx。
- [ ] **BE-TEST-6 安全测试**：越权矩阵（每个列表/详情端点换 user/act_as）、SSRF、上传绕过、限流穿透、JWT 篡改。
- [ ] **BE-TEST-7 后台测试**：① 租户 token 打后台端点、后台低权限打高危动作、审批后篡改 payload、过期 approval 复用、impersonation 超时；② 后台列表脱敏断言；③ 审计记录完整性（before/after/reason/trace 必填）；④ 后台不影响租户侧可用的故障注入（adminapi 挂掉，`/api.*` 压测指标不变）。

---

## 12. 分期落地（BE-SEQ，对齐 13 §2）

- [ ] **BE-SEQ-1 M0（W1~W2）**：仓库骨架、`go-arch-lint`、迁移框架、统一响应/错误码、日志/trace/指标、compose 环境、CI 门禁、**Schema 修正版 0001_init**。
- [ ] **BE-SEQ-2 M1（W3~W6）**：auth（JWT+refresh+设备+SSO+短信）、shop（CRUD+三类健康检查+通知订阅+Cookie 通道）、menu 权限、task 中心（含 Outbox/进度/取消/重试）、notification；**同 Sprint 交付「后台最小集」**：`super_admin` 单角色 + 租户列表/详情 + 冻结/解冻 + 配置中心读写 + 审计检索（BE-SEQ-10）。
- [ ] **BE-SEQ-3 M2（W7~W11）**：product 同步（游标）、在线商品列表/计数、批量写四类、上架三通道、采集箱/草稿/收藏、SKU 批量、上架记录、图片修复、搬家。
- [ ] **BE-SEQ-4 M3（W12~W16）**：order 同步（webhook + 增量）、列表/计数、备货/一键备货/拆分/取消、面单、退货四动作、消息模板、FBP、颜色标签/黑名单、金额利润计算。
- [ ] **BE-SEQ-5 M4（W17~W19）**：ad（Performance OAuth2、活动/商品/统计/CPO/分时策略）、promotion（活动/自动添加/自动删）。
- [ ] **BE-SEQ-6 M5（W20~W23）**：source（1688 授权/采集/采购单/需求/货源库/PDD）、labeling（预报 + OGL）。
- [ ] **BE-SEQ-7 M6（W24~W26）**：selection（榜单/类目/关键词/跟卖）、analytics（大盘/大屏/店铺分析/ABC）。
- [ ] **BE-SEQ-8 M7（W27~W29）**：tools（定价/利润/物流/汇率）、watermark、ai（精铺流水线+扣费）、finance（VIP/毛豆/支付/卡密）。
- [ ] **BE-SEQ-9 M8（W30~W32）**：压测与索引调优、安全加固、归档任务、告警全量、灰度、UAT。
- [ ] **BE-SEQ-10 后台分阶段（与主里程碑并行，不单独排期）**：
  - **M1（必须有）**：`erp_admin` 库 + admin 认证（密码+TOTP）+ 角色/权限码 + 租户列表/详情 + 冻结/解冻 + 配置中心（佣金/物流/权益/限额）+ 审计检索 + 审批骨架。理由：没有后台，租户问题只能改库，M1 之后必然失控。
  - **M2~M3**：店铺运维（失效清单/批量校验）、任务与 DLQ 运维、公告与广告位 CMS、插件版本下发。
  - **M5**：财务（卡密批次、充值订单、毛豆调整 + 审批、渠道对账）。
  - **M6**：平台大盘、租户分群、风控处置。
  - **M7~M8**：工单 + impersonation、导出审计、审批 SLA 告警。

---

## 13. Proposed Code Changes（骨架提案，尚未创建）

> 只为说明分层与关键机制，全部是**提案文件块**；`先不动手`——确认后再落盘。

**backend/ 目录骨架**

```text
backend/
  cmd/{api,worker,cron,migrator,adminapi}/main.go   # 同一镜像多命令；adminapi 独立 Deployment
  internal/
    contracts/{events.go,errors.go,enums.go}  # 跨域事件契约 + 错误码
    middleware/{auth.go,tenant.go,entitlement.go,idempotency.go,ratelimit.go,audit.go,recover.go,trace.go}
    adminmiddleware/{auth.go,permission.go,approval.go,audit.go,ratelimit.go}   # 后台专用链，不复用租户链
    auth/{handler,service,repo,dto,api.go}
    shop/{...}
    product/{...}
    order/{...}
    promotion/{...}  ad/{...}  source/{...}  labeling/{...}
    selection/{...}  analytics/{...}  finance/{...}  ai/{...}  watermark/{...}  tools/{...}
    task/{service.go,repo,outbox/publisher.go,handler}
    notification/{...}  config/{...}
    webhook/{ozon.go}
    admin/{                                   # 运营后台域（独立库 erp_admin）
      handler/  service/  repo/  dto/
      approval.go  audit.go  impersonation.go  quota.go
      client.go                               # 调各域 Admin* 方法的唯一入口
    }
  migrations/{0001_init.up.sql, 0002_schema_fix.up.sql, 0003_admin.up.sql}
  pkg/
    platform/ozon/{client.go,adapter.go,types.go,ratelimit.go,recorder.go}
    platform/{ali1688,pdd,wb,wms}/
    crypto/{envelope.go}
    queue/{rabbit.go,topology.go,dedupe.go}
    lock/{redis.go}
    response/{response.go}
    excel/{import.go,export.go}
    httpx/ logger/ trace/ metrics/ storage/
  configs/{base.yaml,local.yaml,prod.yaml}
  testdata/ozon/*.json
deploy/{docker-compose.yml,Dockerfile,k8s/,prometheus/,grafana/}
```

**`internal/contracts/errors.go`（错误模型）**

```go
package contracts

type AppError struct {
    HTTP    int            // 400/401/403/404/409/422/429/500
    Code    int            // 1=成功 0=业务失败 401/403/...=HTTP 透传
    ErrCode string         // SHOP_API_INVALID / VIP_REQUIRED / ...
    Msg     string         // 面向用户的中文
    Data    map[string]any // raw_msg / can_add_total / block_type ...
    Cause   error
}

func (e *AppError) Error() string { return e.Msg }
func (e *AppError) Unwrap() error { return e.Cause }

func Biz(errCode, msg string, kv ...any) *AppError // code=0
func Platform(rawMsg string) *AppError             // 422 + data.raw_msg
```

**`pkg/response/response.go`（统一信封，兼容 code=1）**

```go
package response

type Envelope struct {
    Code        int    `json:"code"`
    Msg         string `json:"msg"`
    Data        any    `json:"data,omitempty"`
    NeedCaptcha bool   `json:"need_captcha,omitempty"`
}

func OK(c *gin.Context, data any)      { c.JSON(200, Envelope{1, "ok", data, false}) }
func Fail(c *gin.Context, err error)   { /* AppError → HTTP+Envelope；未知错误 500+trace_id */ }
```

**`internal/middleware/idempotency.go`（幂等：Redis 占位 + 表回放）**

```go
func Idempotency(rdb *redis.Client, store IdemStore) gin.HandlerFunc {
    return func(c *gin.Context) {
        key := c.GetHeader("Idempotency-Key")
        if c.Request.Method == http.MethodGet || key == "" { c.Next(); return }
        uid := TenantFrom(c).UserID
        if !rdb.SetNX(c, "idem:lock:"+key, 1, 10*time.Second).Val() {
            if resp, ok := store.Get(c, uid, key); ok { c.Data(200, "application/json", resp); c.Abort(); return }
            c.AbortWithStatusJSON(409, /* TASK_DUPLICATED 风格 */ )
            return
        }
        bw := &bodyWriter{ResponseWriter: c.Writer}
        c.Writer = bw
        c.Next()
        if bw.status == 200 { store.Save(c, uid, key, bw.body, 24*time.Hour) }
    }
}
```

**`internal/task/service.go`（提交即落库 + Outbox，单事务）**

```go
type SubmitInput struct {
    Scope   contracts.Scope
    Biz     string            // product.price / order.ship / export ...
    Targets []Target          // {TargetID, Payload}
    Dedup   string            // 参数摘要，用于 TASK_DUPLICATED
}

func (s *Service) Submit(ctx context.Context, in SubmitInput) (taskID string, err error) {
    return taskID, s.tx.Do(ctx, func(tx *gorm.DB) error {
        if id, ok := s.repo.FindRunning(tx, in.Scope, in.Biz, in.Dedup); ok { return ErrTaskDuplicated(id) }
        t := s.repo.CreateTask(tx, in)                  // async_task
        s.repo.CreateItems(tx, t.TaskID, in.Targets)    // async_task_item
        return s.outbox.Publish(tx, in.Biz, contracts.TaskEvent{TaskID: t.TaskID, Targets: in.Targets})
    })
}
```

**`internal/order/repo/repo.go`（租户强制注入）**

```go
type Repo struct{ db *gorm.DB }

// 唯一对外入口：scope 必填，handler 拿不到 *gorm.DB
func (r *Repo) List(ctx context.Context, sc contracts.Scope, f ListFilter) ([]Order, int64, error) {
    q := r.db.WithContext(ctx).Model(&Order{}).
        Where("user_id = ?", sc.EffectiveUserID())   // 越权防线
    // ... 白名单排序、区间、shop_ids
    return page(q, f)
}

func (r *Repo) MustOwnShop(ctx context.Context, sc contracts.Scope, shopID uint64) error { /* 403 */ }
```

**`pkg/platform/ozon/client.go`（限流 + 重试 + 指标，业务层零平台字段）**

```go
func (c *Client) Do(ctx context.Context, ep string, creds Credentials, in, out any) error {
    for attempt := 0; ; attempt++ {
        if err := c.bucket.Wait(ctx, creds.ClientID, ep); err != nil { return err }
        resp, err := c.send(ctx, ep, creds, in, out)
        status := statusOf(resp)
        c.metrics.Observe(ep, status)
        switch {
        case err == nil && status < 300: return nil
        case status == 401: return ErrCredentialInvalid
        case status == 429 && attempt < 3: sleep(retryAfter(resp, 1, 3, 9))
        case status >= 500 && attempt < 3: sleep(backoff(attempt))
        default: return errOf(status, resp)
        }
    }
}
```

**`go-arch-lint.yml`（模块边界门禁）**

```yaml
version: 3
workdir: backend
components:
  auth:    { in: internal/auth/** }
  product: { in: internal/product/** }
  order:   { in: internal/order/** }
  anyRepo: { in: internal/*/repo/** }
  contracts: { in: internal/contracts/** }
commonComponents: [pkg/**, internal/middleware/**]
deps:
  product: { mayDependOn: [contracts, anyDomainAPI] }   # 不得 import 他域 repo
  order:   { mayDependOn: [contracts, anyDomainAPI] }
```

**`internal/adminmiddleware/permission.go`（权限码 + 数据范围 + 审批校验）**

```go
func Permission(code string) gin.HandlerFunc {
    return func(c *gin.Context) {
        a := AdminFrom(c)
        if !a.Has(code) { // admin_role.permissions
            response.Fail(c, contracts.Forbidden("无权限执行该操作")); c.Abort(); return
        }
        if !a.ScopeAllows(c.Param("user_id")) { // data_scope=assigned 仅放行名下租户
            response.Fail(c, contracts.Forbidden("无权访问该租户")); c.Abort(); return
        }
        c.Next()
    }
}

func RequireApproval(action string, payloadOf func(*gin.Context) any) gin.HandlerFunc {
    return func(c *gin.Context) {
        ap, err := approvalRepo.Get(c, c.GetHeader("X-Approval-Id"))
        if err != nil || ap.Status != approval.Approved || ap.Action != action {
            response.Fail(c, contracts.Biz("APPROVAL_REQUIRED", "该操作需审批通过后执行")); c.Abort(); return
        }
        if ap.PayloadHash != hashPayload(payloadOf(c)) { // 防「审批 A 执行 B」
            response.Fail(c, contracts.Biz("APPROVAL_MISMATCH", "审批内容与本次请求不一致")); c.Abort(); return
        }
        c.Set("approval_id", ap.ID)
        c.Next()
    }
}
```

**`internal/admin/service.go`（后台只调域 `Admin*`，业务不变量仍在域内）**

```go
func (s *Service) FreezeTenant(ctx context.Context, a AdminCtx, userID uint64, reason string, days int) error {
    if err := s.users.AdminFreeze(ctx, userID, a.ID, reason, days); err != nil { return err }
    return s.audit.Write(ctx, AuditEntry{
        AdminID: a.ID, Action: "tenant.freeze", TargetType: "user",
        TargetID: strconv.FormatUint(userID, 10), TargetUserID: userID,
        Reason: reason, ApprovalID: a.ApprovalID, TraceID: a.TraceID, Result: "ok",
    })
}

// 域侧（internal/user/api.go）暴露给后台的写方法，状态机与不变量只有一份
type AdminAPI interface {
    AdminFreeze(ctx context.Context, userID, adminID uint64, reason string, days int) error
    AdminUnfreeze(ctx context.Context, userID, adminID uint64) error
    AdminResetPassword(ctx context.Context, userID, adminID uint64) (tmpPwd string, err error)
}
```

**`migrations/0002_schema_fix.up.sql`（BE-SCHEMA 汇总补丁，摘要）**

```sql
-- 1) 软删除 + 唯一键
ALTER TABLE shop
  MODIFY deleted_at DATETIME(3) NOT NULL DEFAULT '1970-01-01 00:00:00.000',
  DROP INDEX uk_user_client,
  ADD UNIQUE KEY uk_user_client (user_id, api_client_id, deleted_at);

ALTER TABLE product
  MODIFY deleted_at DATETIME(3) NOT NULL DEFAULT '1970-01-01 00:00:00.000',
  DROP INDEX uk_shop_offer,
  ADD UNIQUE KEY uk_shop_offer (shop_id, offer_id, deleted_at);

-- 2) 订单 hash 分区（唯一键含分区列，语义不变）
ALTER TABLE `order`
  ADD COLUMN parent_posting VARCHAR(64) NOT NULL DEFAULT '',
  ADD COLUMN fx_pair VARCHAR(16) NOT NULL DEFAULT '',
  ADD COLUMN fx_rate DECIMAL(18,8) NOT NULL DEFAULT 0,
  ADD COLUMN fx_date DATE NULL,
  ADD KEY idx_parent (parent_posting),
  PARTITION BY HASH(shop_id) PARTITIONS 16;

ALTER TABLE order_item PARTITION BY HASH(shop_id) PARTITIONS 16;

-- 3) 凭证轮换 + 广告凭证
ALTER TABLE shop
  ADD COLUMN cred_key_id VARCHAR(32) NOT NULL DEFAULT '',
  ADD COLUMN ad_client_id_enc VARBINARY(256) NULL,
  ADD COLUMN ad_client_secret_enc VARBINARY(256) NULL;

-- 4) 同步游标
CREATE TABLE sync_cursor (
  id BIGINT UNSIGNED PRIMARY KEY AUTO_INCREMENT,
  shop_id BIGINT UNSIGNED NOT NULL,
  resource VARCHAR(40) NOT NULL,
  cursor VARCHAR(128) NOT NULL DEFAULT '',
  extra_json JSON NULL,
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  UNIQUE KEY uk_shop_res (shop_id, resource)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- 5) webhook 幂等
ALTER TABLE ozon_event
  ADD COLUMN payload_hash CHAR(64) NOT NULL DEFAULT '',
  ADD UNIQUE KEY uk_event_dedup (notify_id, event_type, payload_hash),
  ADD KEY idx_shop_time (shop_id, created_at);

-- 6) 归档表（示例）
CREATE TABLE order_archive LIKE `order`;
ALTER TABLE order_archive REMOVE PARTITIONING;
```

**`configs/base.yaml`（限流/重试/队列，可被环境变量覆盖）**

```yaml
ozon:
  base_url: https://api-seller.ozon.ru
  perf_base_url: https://api-performance.ozon.ru
  ratelimit:
    default:        { qps: 8, burst: 16 }
    product.import: { qps: 2, burst: 4 }
    posting.list:   { qps: 6, burst: 12 }
    label:          { qps: 3, burst: 6 }
  retry: { max: 3, base_ms: 200, max_ms: 5000 }
db:
  max_open: 30
  max_idle: 10
  conn_max_lifetime: 30m
  read_after_write_primary: 3s
queue:
  shards: 8
  worker_queues: [q.product.price, q.product.stock]
```

---

## 14. Commands（环境就绪后执行；当前仅第 1 条可跑）

```bash
# 0) 现在就能做：校验文档 DDL 能否导入 MySQL 8（暴露 BE-SCHEMA-1/2 类问题）
docker run --rm -d --name erp-mysql -e MYSQL_ROOT_PASSWORD=pass -p 3306:3306 mysql:8.0
mysql -h127.0.0.1 -uroot -ppass -e "CREATE DATABASE maozi_erp" && mysql -h127.0.0.1 -uroot -ppass maozi_erp < docs/sql/schema.sql
#    预期：RANGE 分区 + uk_shop_posting 相关语句会报 1503/1075 —— 即 BE-SCHEMA-1

# 1) 迁移
go run ./cmd/migrator -dir migrations up        # 或 make migrate
make seed

# 2) 本地起服务
make run                # api :8080
make worker             # worker
make cron               # cron（单实例）
make adminapi           # 后台 :8090，仅内网/VPN 可达

# 2.1) 后台库与最小权限账号
mysql -uroot -p < migrations/0003_admin.up.sql     # 建 erp_admin + 12 表 + erp_admin_app 账号
mysql -uroot -p -e "SHOW GRANTS FOR 'erp_admin_app'@'%'"   # 必须只有 erp_admin 读写 + 业务库 SELECT

# 3) 质量门禁
go vet ./... && go test ./... -race -coverprofile=cover.out
golangci-lint run
go-arch-lint check                      # 域边界
govulncheck ./...
swag init -g cmd/api/main.go -o docs/openapi
oasdiff breaking docs/openapi/openapi.baseline.yaml docs/openapi/openapi.yaml

# 4) 契约/压测
go test ./internal/contracts/... -run TestContractGolden
k6 run deploy/load/product_list.js --vus 200 --duration 5m
k6 run deploy/load/webhook_ozon.js  --rate 500

# 5) 生产
kubectl apply -k deploy/k8s/overlays/prod
kubectl rollout status deploy/api && kubectl rollout status deploy/worker
```

---

## 15. Quality Assurance Task Checklist

- [ ] **QA-1** 所有 281 端点都过鉴权/租户/权益三层校验（越权矩阵测试覆盖每个列表与详情端点）。
- [ ] **QA-2** Schema 修正（BE-SCHEMA-1~10）已合入 `0001_init`，且 `schema.sql` 与迁移一致（CI 校验 diff）。
- [ ] **QA-3** 写接口 100% 走 Outbox，无「先投 MQ 后写库」路径（AST 检查 `queue.Publish` 调用点）。
- [ ] **QA-4** 列表接口 P95 < 400ms、写接口 P95 < 300ms、webhook 3s 内 100% 200（压测报告归档）。
- [ ] **QA-5** 状态计数不走 `COUNT(*)`；深分页有上限；导出 > 5000行走异步。
- [ ] **QA-6** 凭证密文含 `key_id`，日志脱敏规则经 gitleaks/自检样例验证。
- [ ] **QA-7** 迁移具备 `down` 并在 staging 演练；发布流程支持金丝雀与一键回退。
- [ ] **QA-8** 告警规则（P0~P3）全部落地并与压测/故障演练联动验证。
- [ ] **QA-9** 备份恢复演练完成（主库切换 + MQ 堆积），记录于 runbook。
- [ ] **QA-10** 归档/清理任务上线并验证：90 天订单搬移后列表仍可查（走归档查询接口）。
- [ ] **QA-11** 后台与租户双向隔离验证：token 互不接受、`/admin.api.*` 仅白名单 IP 可达、adminapi 宕机不影响 `/api.*`。
- [ ] **QA-12** 后台高危动作全部有审批与审计：无 `X-Admin-Reason` 400、审批 payload 不一致 403、审计记录含 before/after/trace；`erp_admin_app` 无法 UPDATE 业务表（实测拒绝）。

---

## 16. 待确认问题（Decision Log）

| # | 问题 | 推荐 | 你的决定 |
|---|---|---|---|
| 1 | 服务形态 | 模块化单体（4 进程） | |
| 2 | ORM 组合 | GORM 写 + sqlx 读，关 AutoMigrate | |
| 3 | API 路径 | 保留点号路径，零改造 | |
| 4 | MQ | 仅 RabbitMQ | |
| 5 | 同店串行 | 分片队列 + 店铺漏桶 | |
| 6 | Cookie 存放 | 插件本地为主，服务端仅授权副本 | |
| 7 | 订单分区 | `HASH(shop_id)` 16 分区 + 90 天归档 | |
| 8 | 多租户 | 共享库 + repo 强制 scope | |
| 9 | 计费 | 冻结/结算两阶段，`score_log` 为账本 | |
| 10 | 商品名搜索 | 1.0 不做模糊搜索 | |
| 11 | ClickHouse | 1.1 再上，保留字段契约 | |
| 12 | 开放 API | 1.1 再做 | |
| 13 | Schema 修正 | M0 一并改，不等 M8 | |
| 14 | 是否先出 M0 骨架代码 | 待你点头 | |
| 15 | 后台部署形态 | 独立 `adminapi` + `[ADMIN_HOST]` 内网 | |
| 16 | 后台写路径 | 经域 `Admin*`，DB 账号对业务库只读 | |
| 17 | 后台认证 | 密码 + TOTP 强制 + IP 白名单 | |
| 18 | 代操作（impersonation） | 默认只读，写需工单 + 审批 | |
| 19 | 子账号权限粒度 | 角色 × 店铺范围（双维 ABAC） | |
| 20 | 后台最小集发布时间 | M1 就上（租户列表/冻结/配置/审计） | |
