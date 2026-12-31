# Ozon ERP

**许可证：[PolyForm Noncommercial 1.0.0](LICENSE) — 允许非商业使用，商业使用须另行获得授权。**

面向 Ozon 卖家的 ERP 项目，包含卖家工作台、独立平台管理后台、Go API、异步任务服务和浏览器扩展。

前端使用 Vue 3、TypeScript、Vite、Ant Design Vue 和 Pinia；后端使用 Go、Gin 和 GORM。本地开发支持 SQLite，容器部署使用 MySQL、Redis 和 RabbitMQ。

## 目录

| 目录 | 内容 |
| --- | --- |
| [`backend/`](backend/README.md) | API、管理后台服务、任务执行器、迁移和测试 |
| [`frontend/`](frontend/README.md) | 卖家工作台及独立管理后台前端 |
| [`extension/`](extension/README.md) | 浏览器扩展源码及测试 |
| [`docs/`](docs/README.md) | 产品设计、接口契约、操作说明和验收记录 |

## 本地运行

准备 Node.js 24、npm、Python 3 和兼容 `backend/go.mod` 的 Go 环境。当前 Dockerfile 与 CI 使用 Go 1.27.4。

在 Windows 上，新增工具、依赖和缓存应存放在 `D:\HJ`。本项目位于其他目录时，请将 `frontend/node_modules`、`extension/node_modules` 通过目录联接指向 `D:\HJ` 下各自独立的依赖目录，再执行安装；不要搬移已有依赖。Go 使用 `GOPATH=D:\HJ\go-workspace`、`GOMODCACHE=D:\HJ\cache\go-mod`、`GOCACHE=D:\HJ\cache\go-build`，npm 缓存使用 `D:\HJ\cache\npm`。Python 如需安装额外依赖，应使用 `D:\HJ\venvs` 下的项目独立环境。

从项目根目录先打包扩展并构建前端：

```sh
npm --prefix extension ci
python extension/scripts/package.py
npm --prefix frontend ci
npm --prefix frontend run build
```

前端资源会输出到后端的 `webdist` 目录，由 Go 嵌入可执行文件。首次运行 Go 测试、编译或启动服务前，需要完成上述构建。扩展 ZIP 和前端构建结果由源码生成，不纳入版本控制。

在 PowerShell 中初始化开发账号并启动 API：

```powershell
$env:BOOTSTRAP_PASSWORD = Read-Host '设置开发账号密码' -MaskInput
go -C backend run ./cmd/bootstrap -mobile 13800138000 -nickname 开发账号
Remove-Item Env:BOOTSTRAP_PASSWORD
go -C backend run ./cmd/api
```

默认访问 `http://127.0.0.1:8080/`。账号初始化不赠送余额，也不自动填充业务数据。管理后台的初始化和启动方式见 [后端说明](backend/README.md) 与 [平台管理后台使用说明](docs/平台管理后台使用说明.md)。

## 验证

完成前端构建后，在根目录运行：

```sh
npm --prefix extension test
npm --prefix frontend test
go -C backend test ./...
go -C backend vet ./...
```

MySQL 集成测试需要显式配置指向独立测试库的 `MYSQL_TEST_DSN`。现有 GitHub Actions 工作流包含 MySQL 服务、Go race 检查及冒烟验证；以实际运行结果为准。

## 部署与配置

容器配置位于 [`backend/compose.yaml`](backend/compose.yaml)。先完成扩展打包和前端构建，再生成运行配置：

```sh
cd backend
python scripts/init_env.py
# 在本地编辑 .env，设置域名和实际使用的外部服务参数
docker compose up -d --build
```

`.env.example` 仅包含配置模板。真实密钥、数据库、上传文件和 `backend/data` 不纳入版本控制，需要单独备份。恢复业务数据时必须保留匹配的加密密钥。

项目仍有外部平台联调及功能验收待完成，详见 [集成与验收说明](docs/backend/集成与验收说明.md) 和 [接口实现清单](docs/backend/接口实现清单.md)。GitHub 上传只发布源码；线上服务器发布按现有运维流程执行。

## 许可证与商业使用

本项目采用 [PolyForm Noncommercial License 1.0.0](LICENSE)，版权声明见 [NOTICE](NOTICE)。

- 在协议允许的非商业用途下，可以使用、修改和分发本项目；个人学习、研究、实验和测试须符合协议规定的适用条件。
- 本协议不授予商业使用权限。将本项目或其衍生版本用于商业 SaaS、收费服务或销售等商业用途，须事先获得著作权人的另行书面授权。商业授权可通过 [GitHub 账号 lumi210](https://github.com/lumi210) 联系。
- 分发本项目或其修改版本时，须按照协议保留许可证原文或其官方链接，并向接收者提供 [NOTICE](NOTICE) 中以 `Required Notice:` 开头的版权声明。
- 第三方依赖、字体及其他已注明独立许可证的内容，继续适用其各自的许可证。

这是一项带有非商业限制的源码可用许可证，不属于 OSI 定义的开源许可证。以上中文说明仅供理解，具体权利、适用条件及责任限制以 [LICENSE](LICENSE) 的英文原文为准。
