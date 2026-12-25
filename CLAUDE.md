<!-- doc-kit:claude begin -->
@AGENTS.md

> 上面一行把 `AGENTS.md` 的规则引进本文件；这个块由 doc-kit 维护，安装后不再改动。下面是这个项目自己的补充内容。
<!-- doc-kit:claude end -->

# ffos_frpc

本文件只放这个项目的补充内容。通用规则在 `AGENTS.md`，不要在这里重复。

## 构建与测试速查

- `make fetch-frpc`：下载并校验官方 frp v0.71.1（`third_party/frp/v0.71.1/linux-{amd64,arm64}/`）
- `make test`：`CGO_ENABLED=0 go test ./...`（存在真实 frpc/frps 时启用集成测试），随后 `node --test ui/app_test.mjs`
- `make build`：生成 `bin/server` 与 `bin/frpc`
- `make pack`：先 `make build`，再打包 `dist/com.ffos.frpc.opkg`
- `make build-linux-amd64`/`build-linux-arm64`、`make pack-linux-amd64`/`pack-linux-arm64`：隔离目录 `build/linux-<arch>/` 交叉构建与打包
- `ffos-app validate .` 校验应用；`ffos-app dev . --listen 127.0.0.1:18090 --user dev --role admin --no-browser` 本地调试
- 代码格式化：Go 使用 gofmt（`gofmt -w .` 或 `go fmt ./...`）
- 文档自检：`python3 tools/doc_kit/doc_lint.py`、`python3 tools/doc_kit/doc_symbols.py`
- 新需求编码前先走 `superpowers:brainstorming`

## 架构速览

- 应用标识 `com.ffos.frpc` / 显示名 `frpc` / 版本 `0.1.0`；Go module `example.com/ffos-frpc`，依赖 `github.com/BurntSushi/toml v1.6.0`（TOML 解析/编码），`CGO_ENABLED=0`。
- `server/`：`main.go`（环境变量加载、socket/127.0.0.1 监听、优雅退出）、`config.go`（`FrpcConfig`/`ProxyConfig`、TOML 编解码、校验、管理字段保护、`PatchLogConfig`）、`store.go`（`meta.json`/`frpc.toml`/备份、0600/0700 原子写）、`logs.go`（日志writer/截断/尾部读取）、`status.go`（日志状态分类）、`process.go`（frpc verify/启动/停止/reload、pid、管理端口选择）、`manager.go`（多实例生命周期、`ApplyResult`、保存→校验→应用→失败回滚、`INSTANCE_BUSY`）、`api.go`（`/api/healthz`、`/api/instances...` 与静态资源）、`errors.go`（错误码/`AppError`）。
- `ui/`：原生 HTML/CSS/ES Module 单页（`index.html`、`styles.css`、`app.js`、`logic.js`、`locales/{zh-CN,en-US}.json`、`app_test.mjs`、`package.json` 仅声明 `type: module`）；相对路径访问 `api/...`、`./locales/...`；Host Bridge `v: 1`；五页签（服务器/添加代理/代理列表/配置文件/日志）与多实例管理。
- 构建与打包：`Makefile`、`scripts/fetch-frpc.sh`（官方 SHA256 校验，镜像回退）、`scripts/pack-app.sh`（运行时白名单：manifest/icon/ui/bin/server/bin/frpc/可选 app-key，拒绝占位/缺失二进制）、`scripts/pack-arch.sh`；`third_party/frp/` 为构建输入，不入包。
- 文档入口：`docs/开发文档/index.md`（需求 `需求分析/REQ-001-ffos-frpc-app.md`、设计 `详细设计/frpc/README.md`、计划 `任务列表/plans/TASK-001.md`）。

## 最容易违反的硬约束

- 服务只监听 `FFOS_APP_SOCKET` 或 `127.0.0.1:$FFOS_APP_PORT`，禁止绑定公网地址。
- 页面与接口位于 `/apps/<id>/` 子路径；前端资源与 API 请求必须使用相对路径（如 `./app.js`、`api/instances`），不能以 `/` 开头。
- 应用数据写入 `FFOS_APP_DATA_DIR`，配置写入 `FFOS_APP_CONFIG_DIR`，禁止写入程序目录；配置文件权限 0600。
- 只依赖 ffos 公开应用契约，不引用 ffos 内部 Go 包；第三方 Go 依赖须经用户确认（当前仅 `github.com/BurntSushi/toml v1.6.0`）。
- 保存结构化配置遇到高级字段返回 `CONFIG_HAS_ADVANCED_FIELDS`，不得静默丢弃；保存失败必须回滚并恢复旧进程；管理字段（`webServer.addr/port`、`loginFailExit`、`log.to`）固定不可由用户改。
- 日志不输出 `auth.token`/代理密码；`bin/server` 未执行 `make build` 时 `make pack` 会拒绝打包。
- 平台私钥绝不能提交到仓库或发给开发者；`app-key.json` 是公开签名文件（已由平台方签发并打入包根）。
- 修改文档后同步 `docs/开发文档/index.md` 与对应目录索引；禁止自动 git 提交；升版本前必须向用户确认。
