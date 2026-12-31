# Ozon ERP 后端

实现依据：仓库 `docs/04`、`06`、`07`、`08`、`09` 与 Stitch **Doc2UI Generator**（项目 ID `10639690261979902214`，29 个页面）。界面文本快照保存在 `docs/stitch/screens.json`。代码使用 Go、Gin、GORM、MySQL、Redis、RabbitMQ；本地可用 SQLite 单进程启动。

当前交付包含可运行的后端、业务管理前端及自动化验证。具体路由状态见 [接口实现清单](../docs/backend/接口实现清单.md)，其中“已接入处理器”仅表示代码已实现，不表示外部平台已完成生产联调。未实现的接口返回 501，已实现但缺少外部服务配置的接口返回 503。还不能将整个产品标为生产验收完成。

## 本地启动（Windows PowerShell）

仓库已下载并校验便携 Go，位置为项目根目录 `.tools/go/bin/go.exe`。下面命令从 `D:\git\ozon` 执行：

```powershell
# 设置你自己的密码；系统不会创建默认账号或赠送余额。
$env:BOOTSTRAP_PASSWORD = '请替换为自己的长密码'
& .tools/go/bin/go.exe -C backend run ./cmd/bootstrap -mobile 13800138000 -nickname 开发账号
Remove-Item Env:BOOTSTRAP_PASSWORD

& .tools/go/bin/go.exe -C backend run ./cmd/api
```

默认监听 `127.0.0.1:8080`，数据保存在 `backend/data`。本地自动创建 SQLite 表及随机持久密钥，默认同时运行任务执行器和定时器。`RUN_WORKER=false` 可只启动 HTTP。不要删除已有 `encryption.key`，否则历史店铺凭证和 TOTP 无法解密。

启动后，浏览器访问 `http://127.0.0.1:8080/` 打开业务登录页；登录后进入运营大盘，可管理店铺、商品、订单、货源、任务、消息和个人资料。页面与 API 共用 8080 端口，前端资源嵌入 Go 可执行文件；刷新深层页面也可直接访问。更换监听地址时应同步设置 `PUBLIC_URL`，以允许页面同源请求。原接口测试台移至 `/dev/api`，仅在 `APP_ENV=local` 时开放。

前端源码见 `../frontend`。修改界面后必须先执行 `npm ci`、`npm run build`，再重新构建并启动 Go 服务；前端构建输出到 `internal/httpapi/webdist`。详细页面范围和限制见 [前端说明](../frontend/README.md)。

```powershell
Invoke-RestMethod http://127.0.0.1:8080/healthz
Invoke-RestMethod http://127.0.0.1:8080/readyz
$login = Invoke-RestMethod -Method Post -ContentType application/json `
  -Uri http://127.0.0.1:8080/api.auth/login `
  -Body '{"account":"13800138000","password":"你设置的密码","device_id":"dev-pc"}'
$headers = @{Authorization="Bearer $($login.data.access_token)";Client='pc';'X-Device-Id'='dev-pc'}
Invoke-RestMethod http://127.0.0.1:8080/api.user/info -Headers $headers
```

在已安装 Go 的环境下，也可进入 `backend` 直接执行 `go run ./cmd/api`。`go.mod` 的最低版本为 Go 1.25.11；本机和构建文件使用 Go 1.27.4。

## 管理端

独立进程、独立数据库、独立 JWT 密钥、账号密码登录、网络白名单、权限校验。默认只允许本机地址。管理端默认端口为 `8081`。

浏览器访问 **http://127.0.0.1:8081/** 打开独立平台管理后台。已接入用户搜索/详情、会员与毛豆变更审批、冻结/解冻、设备与会话管理、套餐与激活码、系统配置、审计以及管理员创建。与 8080 卖家工作台使用独立账号。本地首次启动且管理库为空时，可在网页创建首个管理员，使用独立密码登录；生产使用下面的 CLI 初始化。详细步骤见 [平台管理后台使用说明](../docs/平台管理后台使用说明.md)。

```powershell
$env:ADMIN_BOOTSTRAP_PASSWORD = '请设置至少12字节的独立管理员密码'
& .tools/go/bin/go.exe -C backend run ./cmd/adminbootstrap -username operator1
Remove-Item Env:ADMIN_BOOTSTRAP_PASSWORD
# 使用独立管理员账号和密码登录，无需动态验证码。
# 若需双人审批，另建第二名管理员。
& .tools/go/bin/go.exe -C backend run ./cmd/adminapi
```

登录：`POST /admin.api.auth/login {username,password}`。配置读写、审计和租户查询使用 `/admin.api.config/*`、`/admin.api.audit/lists`、`/admin.api.tenant/*`。资金调整及冻结租户须先创建审批：

```json
POST /admin.api.approval/request
{"action":"finance.bean_adjust","payload":{"user_id":1,"amount":100,"reason":"人工补偿"},"reason":"补偿工单"}

POST /admin.api.approval/approve
{"id":1,"approve":true}
```

申请人不能审批自己的申请。用户资料、会员、毛豆、账号冻结/解冻、会话撤销、设备移除均通过审批执行。会员申请保存权益快照，套餐变化后需重新申请。业务数据库通过 `admin_command` 记录执行结果，后台数据库在业务操作提交后失败时，重新执行不会重复记账。后台账号连续失败五次锁定 30 分钟。

## 容器部署

```powershell
Set-Location D:\git\ozon\backend
python scripts/init_env.py
# 编辑 .env 的 PUBLIC_URL、CORS_ORIGINS 和所需外部服务参数。
docker compose up -d --build
# 需要管理端时：
docker compose --profile admin up -d --build
```

`init_env.py` 为应用、加密、管理端、数据库、缓存、队列分别生成密钥，不覆盖已有 `.env`，也不打印密钥。Compose 在 API 启动前执行 MySQL migration，再启动 API、worker、cron；数据库、缓存和队列没有映射公网端口。API 只映射宿主机环回端口，需通过 HTTPS 反向代理提供服务。

后台放在 VPN/内网入口。容器中的实际连接源地址可能是 Docker 网关，需按部署网络设置 `ADMIN_ALLOWED_CIDRS`，不要无条件信任转发的 IP 请求头。应用与后台入口应分开限制网络访问。

Compose 共享 `files` 私有卷供 API 和 worker 访问。多主机部署需换成共享私有对象存储适配或共享文件系统，不能在每台机器上各用独立本地目录。备份业务数据库、后台数据库、私有文件及加密密钥；恢复时保持匹配。

生产环境不会执行 GORM AutoMigrate。迁移使用单独命令，启动时会核对迁移版本及 dirty 状态：

```powershell
$env:MIGRATION_URL = 'mysql://user:password@tcp(host:3306)/erp?multiStatements=true'
go run ./cmd/migrator
go run ./cmd/migrator -direction version
# 后台：使用后台数据库的 MIGRATION_URL
go run ./cmd/migrator -admin
```

`down-one` 为单版本回退，可能删除该版本数据，只用于已确认的回滚。生产应用数据库账户建议在迁移完成后移除 DDL 权限。

## 接口与任务约定

- 路径使用文档中的点分格式，如 `/api.product.online/lists`。响应为 `{code,msg,data}`，成功 `code=1`。
- 受保护请求需要 `Authorization: Bearer ...`、`Client: pc|h5|plugin`、`X-Device-Id`。
- 修改请求可带 `Idempotency-Key`；相同租户/键/请求重放返回原结果，不同载荷返回 409。建议前端为每次提交生成唯一键。
- 商品、订单、促销、广告等外部修改由任务执行：提交返回 `task_id`，查询 `/api.async_task/batch_status?task_id=...`。支持部分失败、取消与失败项重试。取消阻止后续项，已经提交给外部平台的操作仍可能完成。
- 本地数据库队列仅用于开发。生产使用 RabbitMQ quorum 队列、手动确认、死信队列、publisher confirm 和事务 outbox；worker 中断通过租约恢复。外部系统不具备通用的 exactly-once 保证，创建结果不确定时会要求核对平台记录，不盲目重复创建。
- 租户归属在服务端验证。店铺凭证和原始 Webhook 载荷使用 AES-GCM 加密。下载链接为五分钟有效的签名链接。
- XLSX 货源模板：`POST /api.source.goods/import_template` 返回下载链接；`/import` 接受 multipart `file`，也接受 `rows[]` JSON。导入不执行公式，1000 行上限，失败整批回滚。
- 水印使用 `/api.watermark/apply {template_id,media_ids:[...]}` 或 `product_ids`。结果通过任务状态 `images[].url` 获取。内置字体支持拉丁/西里尔文字；中文文字需配置有对应字形的 `WATERMARK_FONT_PATH`。
- `/api.order.ozon/split_order` 接受 `{id,postings:[{products:[{product_id,quantity}]}]}`；这里 `product_id` 是平台 SKU，拆分总数量必须守恒。
- 退货动作使用平台详情返回的 `available_actions[].id`，提交 `action_id`；拒绝还需 `rejection_reason_id,remark`；补偿需 `compensation_amount`。不再猜测旧版 verify/reject/compensate 路径。
- SKU 解析 `/api.product.ai/parse_skus` 默认采用文档列顺序；`format=stitch` 采用 Stitch 的 `SKU,售价,划线价,货号`。平台按 SKU 导入不接受重量和尺寸；需要这些字段时使用完整商品草稿导入。

## 运营配置

使用后台 `/admin.api.config/save` 写入 `{key,value,expected_version,reason}`，比较版本后保存，防止覆盖其他人的修改。初次 `expected_version=0`。

```json
{"key":"ai_fees","value":{"goods_info":10,"translate":2},"expected_version":0,"reason":"初始计费"}
```

费用均为整数毛豆。AI 批量任务先冻结，成功结算，失败/未执行取消退款，重试重新冻结。未配置 AI 密钥或计费表返回 503。

物流配置示例（示例数值仅说明格式，运营应填写真实报价）：

```json
{"key":"logistics","value":[{"code":"GUOO","name":"GUOO","volume_divisor":"6000","eta_days":12}],"expected_version":0,"reason":"渠道配置"}
{"key":"logistics_tariff","value":[{"code":"GUOO","min_price":"0","max_price":"1500","min_kg":"0","max_kg":"2","first_kg":"0.5","first_fee":"10","step_kg":"0.1","step_fee":"2","pickup_fee":"0","door_fee":"0"}],"expected_version":0,"reason":"价格表"}
{"key":"commission_bands","value":{"category-1":[{"min_price":"0","max_price":"1500","rate":"12"},{"min_price":"1500","max_price":"5000","rate":"18"},{"min_price":"5000","max_price":"0","rate":"20.5"}]},"expected_version":0,"reason":"佣金档位"}
```

区间下限不包含、上限包含；下限为零代表从零开始，上限为零代表不限。重量 kg，尺寸 cm，报价 RUB。未配置档位时可使用渠道的 `base_fee + price_per_kg × 计费重` 规则。定价使用十进制金额，最多迭代五次，并在档位不匹配或不收敛时提示。`exchange_rate` 中 `RUBCNY` 表示 1 RUB 对应 CNY；未提供真实汇率不生成虚构利润。

## 外部连接与验收边界

| 服务 | 当前支持 | 配置/剩余条件 |
|---|---|---|
| Stitch | 已读取 Doc2UI Generator，快照及同步脚本已保存 | `STITCH_API_KEY` 仅通过用户环境提供，不进仓库 |
| Ozon Seller | 商品/订单/退货/促销/仓库/通知/OGL 适配代码 | 添加有权限的店铺，生产店铺联调及 API 权限核验尚未进行 |
| Ozon Performance | 独立 OAuth、活动/商品/出价/CPO、分时策略 | 独立 Client ID/Secret；未进行真实广告账户联调 |
| DeepSeek | 文本生成、翻译、计费与任务 | `AI_API_KEY`；真实提供商联调尚未进行 |
| SMS | 可配置 HTTP 网关；本地返回 dev_code | 网关合同见 `docs/backend/集成与验收说明.md` |
| 支付 | 可配置支付聚合网关、HMAC 回调、一笔一次入账 | 并非微信/支付宝官方直连 SDK；需接入经过支付平台验签的网关 |
| AI 图片/视频、1688 OAuth、WMS、SSO、易可图/美图、积分卡 | 尚未完成 | 需要选定服务和对应协议/凭证；对应路由明确为 501 |

参考 Ozon 结构时使用了公开 OpenAPI 镜像 `MissiaL/ozon-api`，并修复了原文档中的旧路径/方法差异。镜像并非官方兼容性保证。部署前应以账户可用的官方 API 文档与实测结果为准。

广告分时策略使用莫斯科时区，基础出价来自同步快照，最多每分钟安排 200 个商品变更，仅支持 `TARGET_BIDS`。分组自动库存每 30 分钟对零库存且未归档商品提交默认库存任务。API 返回的统计是已有本地数据；广告日报自动拉取、订单利润成本完整对账及部分运营流程仍需补齐，不能仅凭路由覆盖率验收。

## 验证

```powershell
& .tools/go/bin/go.exe -C backend test ./...
& .tools/go/bin/go.exe -C backend vet ./...
python backend/scripts/smoke.py --go D:/git/ozon/.tools/go/bin/go.exe
& .tools/go/bin/go.exe -C backend run ./cmd/inspect
```

自动测试覆盖租户隔离、幂等重放、任务部分失败、AI 退款/重试、刷新令牌复用、Webhook 去重、支付重复通知、媒体签名下载、XLSX、加密绑定、SSRF、外部调用重试、分时规则、管理端密码锁定/双审批/配置版本、水印及 OGL。冒烟脚本编译并启动真实进程，用临时数据验证登录、导入、导出等后清理。

MySQL 集成测试仅在 `MYSQL_TEST_DSN` 显式指向空的 `*_test` 数据库时执行。CI 使用 MySQL 8.0 容器运行迁移、业务事务和回退，并运行 Linux race 检查。当前 Windows 机器没有 Docker/MySQL，因此不能将 CI 配置本身算作已通过的 MySQL 验证。

运行时入口：`/healthz`、`/readyz`、`/metrics`、`/openapi.json`。反向代理应限制 `/metrics` 给监控网络。`/api-manifest` 仅本地可用。OpenAPI 当前是路由、认证和响应清单，完整请求字段参照原始接口文档及本 README。

## 浏览器插件 1.1.0

租户工作台新增 `/settings/plugin` 入口。插件安装包通过 `/downloads/ozon-erp-extension-1.1.0.zip` 下载。扩展使用一次性任务票据，不接收 ERP 登录令牌。构建前先执行 `python extension/scripts/package.py`（仓库根目录），再构建前端与 API。详细功能与真实站点待验收项见 [插件适配方案](../docs/15-插件适配方案.md)。
