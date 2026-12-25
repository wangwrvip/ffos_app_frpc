# ffos frpc 客户端应用

`com.ffos.frpc`（显示名 `frpc`，版本 `0.1.0`）是 ffos 的独立 frpc 客户端应用：

- Go 原生 HTTP 服务（`server/`）+ 原生 HTML/CSS/JS 配置界面（`ui/`，无需 node 构建链）；
- 随包分发官方 `frpc` v0.71.1（linux amd64 / arm64，Apache-2.0）；
- 多实例配置管理、服务器配置、TCP/UDP/HTTP/HTTPS/STCP/XTCP 六类代理、原始 TOML 编辑、
  日志与连接状态、校验/回滚/热重载/重启；
- 界面支持简体中文与英文（跟随 `ffos:context.locale`），支持明暗主题与 Host Bridge；
- 只依赖 ffos 公开应用契约（`manifest.json`、`.opkg`、环境变量、统一网关与 Host Bridge），
  不引用 ffos 内部 Go 包。

## 功能概览

- **配置管理**：内置 `default` 实例自动创建且不可删除；可新建（`[A-Za-z0-9_-]{1,64}`，不能为 `default`）、
  重命名显示名、启用/禁用、删除、切换；每个实例独立 `meta.json`、`frpc.toml` 与日志。
- **服务器配置**：地址/端口、协议（TCP/QUIC/KCP/WebSocket/WSS）、认证令牌（支持显示/隐藏）、
  STUN 服务器、线路协议 v1/v2、`tcpMux`、心跳间隔/超时、TCP Mux 保活间隔、日志级别与保留天数。
- **代理配置**：
  - TCP/UDP：本地 IP/端口、远程端口、加密/压缩、带宽限制；
  - HTTP/HTTPS：自定义域名（多个，逗号分隔）或子域名、路径、HTTP Basic Auth、加密/压缩、带宽；
  - STCP/XTCP：本地 IP/端口、Secret Key、加密/压缩、带宽；
  - 代理列表展示类型/名称/本地端口/远程端口/域名/延迟，支持 Ping（自定义域名测延迟，无自定义域名显示不可测）。
- **配置文件**：展示原始 `frpc.toml`，支持完整编辑；保存前经 `frpc verify` 校验，校验/启动失败自动回滚旧配置。
- **日志与状态**：日志页签展示最新 500 行、自动刷新、清空、保存日志配置；顶部状态徽标展示运行/连接状态。
- **安全默认**：结构化管理字段固定为 `webServer.addr = "127.0.0.1"`、`webServer.port = meta.webPort`、
  `loginFailExit = false`；结构化保存遇到高级字段返回 `CONFIG_HAS_ADVANCED_FIELDS`，引导改用原文编辑；
  管理端口被占用时从 `FFOS_APP_ADMIN_PORT_BASE`（默认 7400）起分配空闲端口并同步改写配置。
- **界面**：五个页签（服务器、添加代理、代理列表、配置文件、日志）、弹窗/确认框/Toast、
  中英文切换、明暗主题（跟随 `ffos:context.theme`，可在页面切换并记忆在 `localStorage`）。

## 目录结构

```text
.
├─ manifest.json           # 应用清单 schemaVersion 1（com.ffos.frpc / frpc / 0.1.0）
├─ icon.svg                # 应用图标
├─ app-key.json            # 平台方签发的公开授权文件（随包原样打入包根）
├─ go.mod / go.sum         # module example.com/ffos-frpc；依赖 BurntSushi/toml v1.6.0
├─ Makefile                # fetch-frpc / build / test / pack / clean 与跨架构目标
├─ server/                 # Go 服务：配置/存储/日志/状态/进程/管理器/API/入口与测试
├─ ui/                     # 前端：index.html、styles.css、app.js、logic.js、locales/、app_test.mjs
├─ scripts/
│  ├─ fetch-frpc.sh        # 下载并 SHA256 校验官方 frp v0.71.1（amd64/arm64）
│  ├─ pack-app.sh          # 打包 .opkg（运行时白名单，拒绝占位/缺失二进制）
│  └─ pack-arch.sh         # 按架构暂存产物后打包，不覆盖本机构建
├─ third_party/frp/...     # fetch-frpc 下载的 frpc/frps/LICENSE（构建输入，不入包）
├─ docs/                   # doc-kit 文档（需求/设计/用例/计划/测试记录/检查）
├─ dist/                   # .opkg 打包产物
├─ bin/                    # 本机构建产物 bin/server、bin/frpc
├─ build/                  # 跨架构构建产物 build/linux-<arch>/ 与暂存目录
└─ .ffos-dev/              # ffos-app dev 本地调试数据（默认）
```

## 环境要求

- Linux/bash；Go 1.22+（`go.mod` 为 `go 1.22`，`CGO_ENABLED=0`）；
- Node.js 18+（可选，仅运行 `ui/app_test.mjs` 前端逻辑/静态测试）；
- `ffos-app` CLI（本地校验、调试与打包验证）。

Go 第三方依赖仅 `github.com/BurntSushi/toml v1.6.0`（模块缓存已有时可离线整理 `go.sum`）。
本仓库未配置 `GOPROXY`；如默认代理不可用，可在命令行显式指定镜像后再执行 Go 命令。

## 构建、测试与打包

```bash
make fetch-frpc    # 下载并校验 frp v0.71.1 amd64/arm64 到 third_party/frp/v0.71.1/linux-<arch>/
make test          # CGO_ENABLED=0 go test ./...；存在真实 frpc/frps 时启用集成测试；再跑 node --test ui/app_test.mjs
make build         # 生成 bin/server 与 bin/frpc
make pack          # make build 后生成 dist/com.ffos.frpc.opkg
make clean         # 删除 bin/、dist/、build/
ffos-app validate . # 校验清单/界面/服务命令/app-key（通过则输出 校验通过：com.ffos.frpc@0.1.0（service））
```

### 跨架构构建与打包

```bash
make build-linux-amd64     # 输出 build/linux-amd64/{server,frpc}
make build-linux-arm64     # 输出 build/linux-arm64/{server,frpc}
make pack-linux-amd64      # 生成 dist/com.ffos.frpc-linux-amd64.opkg（含暂存目录 build/stage-linux-amd64）
make pack-linux-arm64      # 生成 dist/com.ffos.frpc-linux-arm64.opkg
```

- 产物为 `CGO_ENABLED=0` 静态 ELF；用 `file` 核对架构（amd64 为 x86-64，arm64 为 ARM aarch64）。
- 本机有 qemu-user 时可先验证 arm64 产物（`qemu-aarch64-static build/linux-arm64/frpc --version`，
  以及以临时 `FFOS_APP_PORT`/`FFOS_APP_CONFIG_DIR`/`FFOS_APP_DATA_DIR` 启动 arm64 `server` 后 curl `/api/healthz`）。
- 工具链路径只通过命令行/环境变量传入，不写入构建文件；目标产物位于隔离的 `build/linux-<arch>/`，不覆盖 `bin/`。
- 打包只含运行时白名单：`manifest.json`、`icon.svg`、`ui/`、`bin/server`、扩展运行时文件 `bin/frpc`，以及存在时的 `app-key.json`；
  `server/` 源码、`scripts/`、`Makefile`、`go.mod`/`go.sum`、`README.md`、`CHANGELOG.md`、`docs/`、`third_party/` 与 `ui/app_test.mjs` 等测试脚本均不进入 `.opkg`。

### 测试说明

- `server/` 含配置往返/校验、存储权限、日志与状态分类、进程生命周期与回滚、HTTP API、
  真实 `frpc/frps` 集成测试；`Makefile` 在 `third_party/frp/v0.71.1/linux-<GOARCH>/{frpc,frps}` 存在时注入 `FRPC_TEST_BIN/FRPS_TEST_BIN`。
- `ui/app_test.mjs` 校验带宽/代理/实例 id 校验、语言包键一致性、配置 payload 构造、页面核心元素 ID、
  相对路径与外链约束、Host Bridge 字段与 `data-i18n` 键完整性。
- 格式与静态检查：`gofmt -l server`（应为空）、`go vet ./...`、`python3 tools/doc_kit/doc_lint.py`。

## 环境变量

| 变量 | 默认值 | 说明 |
| --- | --- | --- |
| `FFOS_APP_SOCKET` | 空 | ffos 注入的 Unix socket 路径；设置时优先监听它，不监听 TCP |
| `FFOS_APP_PORT` | `18090` | 未设置 `FFOS_APP_SOCKET` 时监听 `127.0.0.1:$FFOS_APP_PORT` |
| `FFOS_APP_CONFIG_DIR` | `.ffos-dev/config` | 配置目录（实例元数据、`frpc.toml`、备份） |
| `FFOS_APP_DATA_DIR` | `.ffos-dev/data` | 运行数据目录（frpc 日志、pid、frpc 工作目录） |
| `FFOS_APP_UI_DIR` | `ui` | 前端静态目录 |
| `FFOS_APP_FRPC_BIN` | `bin/frpc` | frpc 可执行文件路径 |
| `FFOS_APP_ADMIN_PORT_BASE` | `7400` | 实例本地管理端口起始值（仅绑定 `127.0.0.1`） |

服务只监听 `FFOS_APP_SOCKET` 或 `127.0.0.1:$FFOS_APP_PORT`，禁止绑定公网地址；收到 `SIGINT/SIGTERM`
时停止子进程并优雅退出。

## 配置与数据目录

```text
$FFOS_APP_CONFIG_DIR/instances/<id>/meta.json       # 实例元数据（id/name/enabled/webPort/时间）
$FFOS_APP_CONFIG_DIR/instances/<id>/frpc.toml       # frpc 配置（0600，原子写入）
$FFOS_APP_CONFIG_DIR/instances/<id>/frpc.toml.bak   # 保存前备份，用于失败回滚/恢复
$FFOS_APP_DATA_DIR/instances/<id>/frpc.log          # frpc 日志（超过 2MiB 自动裁剪保留后半）
$FFOS_APP_DATA_DIR/instances/<id>/frpc.pid          # frpc 进程 pid（启动时清理陈旧 pid）
```

- 页面与 API 位于 `/apps/com.ffos.frpc/` 子路径，所有前端请求与资源使用相对路径（`api/...`、`./locales/zh-CN.json`）。
- API：`GET/POST /api/instances`、`PATCH/DELETE /api/instances/{id}`、`GET/PUT .../config`、
  `GET/PUT .../raw`、`PUT .../log-config`、`GET .../status`、`POST .../restart`、`POST .../reload`、
  `GET/DELETE .../logs`、`GET /api/healthz`。
- 日志不输出 `auth.token` 与代理密码；平台私钥绝不进入仓库或应用包。

## 本地调试（ffos-app dev）

```bash
ffos-app dev . --listen 127.0.0.1:18090 --user dev --role admin --no-browser
# 浏览器访问 http://127.0.0.1:18090/apps/com.ffos.frpc/
```

`ffos-app dev` 会校验应用目录、启动 `bin/server`（注入 `FFOS_APP_*` 与 Unix socket）、
把 `/apps/<id>/*` 代理到上游并注入模拟身份头；仅限本机开发调试。可用 curl 检查：

```bash
curl -sS http://127.0.0.1:18090/apps/com.ffos.frpc/api/healthz
curl -sS http://127.0.0.1:18090/apps/com.ffos.frpc/api/instances
```

页面也可独立打开（不依赖宿主上下文）：默认 `zh-CN` + 浅色主题；在 iframe 中会发送
`ffos:context` 请求并按返回的 `locale`/`theme` 切换界面，同时用 `ffos:window.setTitle` 同步窗口标题。

## 应用授权 key（app-key.json）

`app-key.json` 由平台方用 Ed25519 私钥签发，绑定 `manifest.json` 的 `id` 与 `name`（逐字节匹配）；
`make pack` 会把它原样打入包根。**平台私钥绝不能提交到仓库或发给开发者**。
本工程已放入由平台方生成的 `app-key.json`（`appId=com.ffos.frpc`、`appName=frpc`）。

## 常见错误

| 现象 | 处理 |
| --- | --- |
| `make build` 提示缺少 `third_party/frp/.../frpc` | 先执行 `make fetch-frpc`（脚本校验官方 SHA256，失败时检查网络/镜像） |
| `make pack` 拒绝打包 | `bin/server` 仍是占位脚本或 `bin/frpc` 缺失/不可执行，先执行 `make build` |
| `ffos-app validate` 报 `app-key` 不匹配 | 确认 `app-key.json` 的 `appId`/`appName` 与 `manifest.json` 一致，必要时重新向平台方申请 |
| 页面资源/API 404 | 前端必须用相对路径（`./app.js`、`api/instances`）；服务需在应用安装目录运行以读取 `ui/` |
| 保存配置报 `CONFIG_HAS_ADVANCED_FIELDS` | 原文含高级字段，请到「配置文件」页签完整编辑并保存 |
| 保存配置报 `INSTANCE_BUSY` | 同实例有操作进行中，稍后重试 |
| 保存/启动失败 | 后端已自动回滚到上一版配置并恢复旧进程；查看日志页签定位 frpc 报错 |
| `frpc verify` 失败 | 检查 `frpc.toml` 语法与代理字段（端口范围、HTTP 域名、带宽单位 KB/MB） |
| 客户端已连接但代理端口未在服务端出现，`proxy [name] already exists` | frps 上代理名全局唯一：在界面把代理改名后保存/重载，或停掉占用同名代理的其他 frpc 客户端（旧实例/fnOS 等） |
| 本机无图形浏览器 | 可用 `node --test ui/app_test.mjs` 与 `ffos-app dev` + curl 做页面/接口冒烟 |

## 文档

- 文档入口：`docs/开发文档/index.md`
- 需求：`docs/开发文档/需求分析/REQ-001-ffos-frpc-app.md`
- 详细设计：`docs/开发文档/详细设计/frpc/README.md`
- 测试设计与用例：`docs/开发文档/详细设计/测试设计/`
- 任务与计划：`docs/开发文档/任务列表/`
