# Ozon 跨境 ERP 系统开发文档（对标 maozierp 毛子ERP）

> 版本：v1.0
> 目标：复刻 `https://ozon.maozierp.com`（毛子ERP 5.5.6）的全部业务功能，交付一套可落地的自研系统。
> 文档性质：工程实施文档（需求 → 架构 → 接口 → 数据模型 → 流程 → 部署 → 计划）。

> 当前系统使用与运维入口：[系统说明书](./系统说明书.md)。该说明区分当前页面、后端 API、待实现功能和待外部验收事项；本文下方原始方案中的功能与快速开始不应直接视为当前已交付能力，实际启动方式以系统说明书和后端 README 为准。

> 平台管理员登录与用户管理：[平台管理后台使用说明](./平台管理后台使用说明.md)，独立入口为本机 8081。

---

## 0. 一句话定位

面向中国卖家的 **Ozon / Wildberries 跨境电商 SaaS 工作台**：以「店铺授权」为入口，把 Ozon 卖家后台的商品、订单、广告、促销、物流、退货、消息全部搬到一套中文界面里，并叠加 **货源采集（1688/PDD/淘宝等）→ AI 生成俄文 Listing → 批量上架 → 订单履约 → 采购闭环 → 数据分析** 的完整链路。

原站技术指纹（本次调研实测）：

| 项目 | 实测值 |
|---|---|
| 前端框架 | Vue 3 + Vite + TypeScript，基于 **Vben Admin 5.5.6**（`/_app.config.js`、`js/bootstrap-*.js`） |
| 前端托管 | 阿里云 OSS + CDN（响应头 `x-oss-*`、`Server: Tengine`、`X-Cache: HIT`） |
| 前端入口 | `/jse/index-index-*.js`，业务分包 `/js/*.js`（实测 280+ 个 chunk） |
| API 域名 | `https://api.maozierp.com`（`window._VBEN_ADMIN_PRO_APP_CONF_.VITE_GLOB_API_URL`） |
| SSO | `https://sso.maozierp.com/` |
| Ozon 通知回调 | `https://notify.maozierp.com/notify/ozon` |
| 图片/文件 CDN | `https://img.maozierp.com` |
| 兄弟站点 | `wb.maozierp.com`（Wildberries）、`wh.maozierp.com`（云仓）、`www.maozierp.com` |
| 统一响应 | `{"code":1,"msg":"...","data":...}`，`code=1` 为成功 |
| 鉴权 | `Authorization: Bearer <access_token>`，附加 `Client: pc`、`Accept-Language` |
| 验证码 | 阿里云验证码 v4（`static.alicaptcha.com/v4/ct4.js`） |
| 统计 | 百度统计 `hm.baidu.com` |
| 支付 | 微信 / 支付宝 / 卡密（`/api.pay/create`、`/api.pay/query`） |

---

> 单文件合订本：[完整开发文档.md](./完整开发文档.md)（15 篇合并，含全文 DDL 附录，约 6200 行）

## 1. 文档索引

| 编号 | 文档 | 内容 | 主要读者 |
|---|---|---|---|
| 01 | [产品规格与功能清单](./01-产品规格与功能清单.md) | 模块树、角色权限、逐页功能点、业务状态机、边界规则 | PM / 全员 |
| 02 | [系统架构与技术选型](./02-系统架构与技术选型.md) | 分层架构、服务划分、技术栈、第三方依赖、非功能指标 | 架构 / 后端 |
| 03 | [前端开发规范](./03-前端开发规范.md) | 工程结构、路由菜单、页面范式、表格/表单/弹窗规范、插件桥接 | 前端 |
| 04 | [后端规范与 API 契约](./04-后端规范与API契约.md) | 响应体、鉴权、错误码、分页、幂等、限流、上传下载、导出 | 后端 |
| 05 | [数据库设计](./05-数据库设计.md) | 40+ 张核心表 DDL、索引、分表策略、Redis Key 规划 | 后端 / DBA |
| 06 | [API 接口清单](./06-API接口清单.md) | 281 个接口分组表 + 核心接口请求/响应示例 | 前后端 |
| 07 | [Ozon 平台集成规范](./07-Ozon平台集成规范.md) | 授权、Seller API 映射、通知订阅、限流、错误码、数据同步 | 后端 |
| 08 | [业务模块详细设计](./08-业务模块详细设计.md) | 10 条主流程时序、状态机、定价/佣金/利润算法 | 后端 / PM |
| 09 | [异步任务与调度系统](./09-异步任务与调度系统.md) | 任务中心、队列、分布式锁、定时同步、重试与补偿 | 后端 |
| 10 | [浏览器插件规范](./10-浏览器插件规范.md) | MV3 插件、站点注入、识图/踢跟卖/采集通信协议 | 前端 / 插件 |
| 11 | [部署运维与监控](./11-部署运维与监控.md) | 环境拓扑、容器化、CI/CD、日志指标告警、备份 | DevOps |
| 12 | [测试与验收](./12-测试与验收.md) | 测试分层、用例矩阵、压测指标、上线验收清单 | QA |
| 13 | [开发计划与里程碑](./13-开发计划与里程碑.md) | 迭代拆分、人力配置、依赖排序、风险清单 | PM / 技术负责人 |
| 15 | [插件适配方案](./15-插件适配方案.md) | 自研 MV3 1.1.0、单次票据、安装与实际验收边界 | 前端 / 后端 |
| 14 | [附录：对标站点调研记录](./附录-对标站点调研记录.md) | 技术指纹、路由清单、接口规模、第三方依赖、业务常量 | 全员 |
| 15 | [schema.sql](./sql/schema.sql) | 由 05 文档抽取的 68 张表完整 DDL（可直接导入 MySQL 8） | 后端 / DBA |

---

## 2. 术语表

| 术语 | 含义 |
|---|---|
| 店铺（shop） | 一个 Ozon 卖家账号在系统中的授权实体，主键 `shop_id`，唯一键 `(user_id, api_client_id)` |
| Client-Id / Api-Key | Ozon Seller API 凭证，用户在 `seller.ozon.ru/app/settings/api-keys` 生成 |
| Cookie 兜底 | 部分接口（上架、识图、跟卖）走 Ozon 网页端，用店铺 Cookie 而非 API |
| 通知订阅（notify） | 在 Ozon 后台把通知地址指向本系统 webhook，实现商品/订单/库存实时推送 |
| FBO / FBS / rFBS / FBP / OGL | Ozon 履约模式：平台仓 / 卖家仓发货 / 跨境卖家发货 / 平台跨境仓 / Ozon 全球物流组包 |
| 货件（posting） | Ozon 订单的发运单元，`posting_number`，可拆分 |
| 货号（offer_id） | 卖家自定义 SKU 编码 |
| 毛豆 | 系统虚拟积分，AI 生成、图片处理、批量操作等按次扣费 |
| VIP | 会员套餐（试用/小月卡/月卡/季卡/年卡/联合会员），控制上品数量、设备数、高级功能 |
| 采集箱 | 从 1688/淘宝/天猫/拼多多/京东/速卖通/亚马逊/Ozon 抓取的商品暂存区 |
| 选品榜单 | 平台侧商品/类目/关键词排行数据（第三方数据源 + 自采） |
| 跟卖巡查 | 监控 Ozon 上同 SKU 的其他卖家价格与人数，支持「踢跟卖」 |
| 分时策略 | 广告按时段自动调价/开关的策略配置 |
| 云仓预报 | 把订单预报到毛子云仓（`wh.maozierp.com`）完成出库与面单 |

---

## 3. 复刻范围声明

**必须 1:1 对齐（P0）**
1. 注册/登录/找回密码/短信验证码/SSO/设备管理
2. 店铺授权与店铺分组、Ozon 通知订阅、API/Cookie 健康检查
3. 在线商品全量管理（列表、批量改价/库存/重量、归档、重上、搬家、图片修复、货源信息）
4. 订单中心（FBS/FBP、备货、面单打印、拆分、取消、退货申请、买家黑名单、颜色标签、消息）
5. 促销活动（参加/退出/自动添加/自动删除）与广告（CPC/CPO/分时策略）
6. 采集箱 + AI 上架 + SKU 批量上架 + 上架记录 + 收藏夹 + 识图上架
7. 货源与采购（1688 授权、采购单、采购需求、PDD 导入、货源库）
8. 贴单/预报 + OGL 组包 + 云仓
9. 选品（榜单、类目、关键词、跟卖巡查）与数据（大盘、店铺分析、大屏）
10. 工具（定价器、利润计算器、物流查询、DeepSeek、水印）
11. 会员与计费（VIP、毛豆、充值、卡密、邀请）
12. 消息中心、任务中心、导出中心

**可分期（P1/P2）**
- Wildberries 站点（`wb.maozierp.com`）复用同一套商品/订单内核
- 云仓 WMS（`wh.maozierp.com`）独立子系统
- 多语言（ru/en）与多币种结算

---

## 4. 快速开始（本地跑通）

```bash
# 1) 依赖
node >= 20.10  pnpm >= 9
go >= 1.22
mysql >= 8.0   redis >= 7.2   rabbitmq >= 3.13

# 2) 数据库
mysql -uroot -p < docs/sql/schema.sql      # 由 05-数据库设计.md 生成

# 3) 后端
cp .env.example .env
make migrate && make seed && make run      # :8080

# 4) 前端
pnpm i && pnpm dev                         # :5173，代理 /api.* -> :8080

# 5) 插件
npm --prefix extension ci
npm --prefix extension test
python extension/scripts/package.py          # extension/dist/ ZIP，解压后侧载
```

环境变量最小集：

```ini
APP_ENV=local
HTTP_ADDR=:8080
MYSQL_DSN=root:pass@tcp(127.0.0.1:3306)/maozi_erp?charset=utf8mb4&parseTime=true
REDIS_ADDR=127.0.0.1:6379
RABBITMQ_URL=amqp://guest:guest@127.0.0.1:5672/
OSS_ENDPOINT=oss-cn-hangzhou.aliyuncs.com
OSS_BUCKET=maozi-erp
JWT_SECRET=[JWT_SECRET]
OZON_WEBHOOK_BASE=https://notify.[DOMAIN]/notify/ozon
```

---

## 5. 与原站的差异约定

| 项 | 原站 | 本系统 |
|---|---|---|
| 域名 | ozon.maozierp.com | `[APP_HOST]` |
| 品牌 | 毛子ERP | `[BRAND]` |
| 云仓 | wh.maozierp.com | `[WMS_HOST]`，接口协议保持一致以便复用 |
| 邮件/短信 | 阿里云短信 + 阿里云验证码 | 同（可替换为腾讯云） |
| 数据源（选品） | 自建采集集群 | 自建采集集群（合规前提下） |

> 所有外部域名、密钥、凭证在本文档中统一使用占位符：`[APP_HOST]`、`[API_HOST]`、`[OSS_BUCKET]`、`[JWT_SECRET]`、`[OZON_KEY]`。
