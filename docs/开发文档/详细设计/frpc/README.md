# frpc 模块详细设计

更新日期：2026-12-22

## 模块概述

`frpc` 是 ffos 的独立应用模块（应用 id `com.ffos.frpc`，显示名 `frpc`），为 ffos 桌面用户提供
浏览器内管理 frpc 客户端的能力：在 iframe 页面里配置 frps 服务器与代理、查看连接状态与日志、
编辑原始 TOML 配置，并由 Go 服务端管理随包分发的官方 `frpc` 子进程。

本模块参考飞牛 fnOS 的第三方 frpc 应用功能，整体结构为：

- `server/`：Go HTTP 服务（仅监听 ffos 注入的 Unix socket 或 `127.0.0.1:$FFOS_APP_PORT`），
  负责配置存储、frpc 进程生命周期、校验/回滚/热重载、日志与 API；
- `ui/`：原生 HTML/CSS/JS 单页前端（无 node 构建链），经 ffos 网关以相对路径访问 API；
- 随包资源：`bin/server`（本模块 Go 服务）、`bin/frpc`（官方 frp v0.71.1 静态二进制）、
  `manifest.json`、`icon.svg`、`ui/`。

相邻模块：ffos 统一网关与桌面 Host Bridge（外部，按 `schemaVersion: 1` 契约对接）、
`scripts/pack-app.sh` 与 `Makefile`（构建打包；运行时白名单为 `manifest.json`、`icon.svg`、`ui/`、`bin/server`、扩展运行时文件 `bin/frpc` 与可选 `app-key.json`）。

## 职责与边界

- 负责：
  - 实例（配置）元数据与 `frpc.toml` 的增删改查、启用/禁用、显示名重命名；
  - 结构化服务器/代理配置与 TOML 文本互转，原始 TOML 编辑；
  - frpc 子进程的 verify、启动、停止、热重载、重启、失败回滚、陈旧进程清理；
  - 本地管理端口分配（`127.0.0.1:7400` 起，持久化到 `meta.json`）与冲突避让；
  - 日志采集（最近 500 行接口）、清空、日志级别与保留天数保存；
  - 连接状态计算（进程存活 + 日志状态解析）；
  - 静态前端托管、中英文界面、Host Bridge（设置窗口标题、读取上下文）。
- 不负责：
  - frps 服务端实现、frp 协议实现（由随包 `bin/frpc` 完成）；
  - 修改 ffos 核心、统一网关、桌面壳或 manifest schema；
  - 用户登录与权限（由 ffos 网关完成）；
  - 公网监听与 root 特权操作；
  - 多用户隔离、云端同步、操作审计；
  - 飞牛参考应用的多实例迁移/旧版 config 目录兼容（本应用从干净目录开始）。

## 接口定义

### HTTP API（经网关 `/apps/com.ffos.frpc/`，前端用相对路径 `api/...`）

统一返回 JSON：成功带 `success: true`，失败返回对应 HTTP 状态码与
`{"success":false,"code":"<错误码>","error":"<可读信息>"}`。
错误码：`INVALID_REQUEST`、`INSTANCE_ID_INVALID`、`INSTANCE_NAME_EMPTY`、`INSTANCE_EXISTS`、
`INSTANCE_NOT_FOUND`、`DEFAULT_NOT_DELETABLE`、`INSTANCE_BUSY`、`CONFIG_INVALID`、
`CONFIG_HAS_ADVANCED_FIELDS`、`VERIFY_FAILED`、`FRPC_BINARY_MISSING`、`FRPC_START_FAILED`、
`INTERNAL_ERROR`。

| 方法与路径 | 请求 | 响应 | 说明 |
| --- | --- | --- | --- |
| `GET /api/instances` | — | `{success, instances:[{id,name,enabled,isDefault,hasConfig}]}` | 列出实例（`default` 永远存在） |
| `POST /api/instances` | `{id, name?}` | `{success, instance}` | 新建实例；`id` 仅允许 `[A-Za-z0-9_-]+`，不能为 `default`；首次保存才生成 `frpc.toml` |
| `PATCH /api/instances/{id}` | `{name?, enabled?}` | `{success, message}` | 重命名显示名（不改 id/路径）；启用时启动、禁用时停止 |
| `DELETE /api/instances/{id}` | — | `{success, message}` | 删除实例；`default` 返回 `DEFAULT_NOT_DELETABLE`；先停进程再删除配置与日志 |
| `GET /api/instances/{id}/config` | — | 结构化配置对象（见「数据结构」） | 读取 `frpc.toml` 并转换；文件不存在时返回默认配置 |
| `PUT /api/instances/{id}/config` | 结构化配置 + `applyMode`（`reload`/`restart`） | `{success, message, appliedBy}` | 生成 TOML → verify → 备份 → 写入 → 应用到进程；失败回滚 |
| `GET /api/instances/{id}/raw` | — | `text/plain` 原始 `frpc.toml` | 保留注释与格式 |
| `PUT /api/instances/{id}/raw` | `{config, applyMode}` | `{success, message, appliedBy}` | 原文保存，同样走 verify/回滚流程 |
| `PUT /api/instances/{id}/log-config` | `{logLevel, logMaxDays}` | `{success, message}` | 只更新 `log.level`/`log.maxDays`，保留其余原文；启用实例按重启生效 |
| `GET /api/instances/{id}/status` | — | `{success, running, connected, level, message, loadingSeconds?}` | 每 3 秒轮询；`level` 取 `success/warning/offline/error` |
| `POST /api/instances/{id}/restart` | — | `{success, message}` | 停止后启动；禁用实例返回错误 |
| `POST /api/instances/{id}/reload` | — | `{success, message}` | 运行中尝试 `frpc reload`，失败或未运行回退到重启 |
| `GET /api/instances/{id}/logs` | — | `text/plain` 最近 500 行 | 无日志返回空文本 |
| `DELETE /api/instances/{id}/logs` | — | `{success}` | 清空日志文件 |
| `GET /api/healthz` | — | `{success:true}` | 静态/服务就绪探活 |

### 服务端核心函数

```text
func NewManager(configDir, dataDir, frpcBin, uiDir string, adminPortBase int) (*Manager, error)
  参数：configDir 为实例配置根目录（FFOS_APP_CONFIG_DIR）；dataDir 为运行态根目录
        （FFOS_APP_DATA_DIR）；frpcBin 为 frpc 可执行文件路径（默认 bin/frpc）；uiDir 为前端目录
        （默认 ui）；adminPortBase 为本地管理端口起始值（默认 7400）。
  返回：已加载实例并完成默认实例初始化的 Manager；配置目录不可写等错误返回 error。
  错误码：无（返回错误文本由调用方记录并退出）。
```

```text
func (m *Manager) SaveStructuredConfig(id string, cfg FrpcConfig, applyMode string) (ApplyResult, error)
  参数：id 为实例 id；cfg 为结构化配置（含代理列表）；applyMode 为 "reload" 或 "restart"，
        空值按 "restart" 处理。
  返回：ApplyResult{AppliedBy, Message}，AppliedBy 为 "reload"/"restart"/"disabled"/"saved"。
  错误码：INSTANCE_NOT_FOUND / CONFIG_INVALID / VERIFY_FAILED / FRPC_BINARY_MISSING /
          FRPC_START_FAILED / INSTANCE_BUSY / INTERNAL_ERROR。
```

```text
func (m *Manager) SaveRawConfig(id, raw, applyMode string) (ApplyResult, error)
  参数：raw 为用户编辑的 TOML 原文；其余同上。
  返回：同 SaveStructuredConfig；校验失败时旧配置保持不变。
  错误码：INSTANCE_NOT_FOUND / CONFIG_INVALID / VERIFY_FAILED / FRPC_START_FAILED /
          INSTANCE_BUSY / INTERNAL_ERROR。
```

```text
func (m *Manager) Status(id string) (Status, error)
  参数：id 为实例 id。
  返回：Status{Running, Connected, Level, Message, LoadingSeconds}。
  错误码：INSTANCE_NOT_FOUND / INTERNAL_ERROR。
```

```text
func DecodeTOML(raw []byte) (FrpcConfig, error)
func EncodeTOML(cfg FrpcConfig, adminPort int) ([]byte, error)
  参数：raw 为原始 TOML；cfg 为结构化配置；adminPort 为分配给该实例的本地管理端口。
  返回：解析后的结构化配置；或包含固定注释与默认值的规范化 TOML 字节。
  错误码：CONFIG_INVALID（语法错误、字段非法或代理校验失败）。
```

## 数据结构

### 磁盘布局

```text
$FFOS_APP_CONFIG_DIR/instances/<id>/frpc.toml    # 实例配置（0600，运行时由 frpc 读取）
$FFOS_APP_CONFIG_DIR/instances/<id>/meta.json    # 实例元数据（0600）
$FFOS_APP_CONFIG_DIR/instances/<id>/frpc.toml.bak # 最近一次成功保存前的备份（0600）
$FFOS_APP_DATA_DIR/instances/<id>/frpc.log       # frpc stdout/stderr + 管理日志（上限约 2 MiB，超出裁剪旧内容）
$FFOS_APP_DATA_DIR/instances/<id>/frpc.pid       # 当前 frpc 子进程 pid（启动后写入，退出清理）
```

本地开发（未注入 `FFOS_APP_*` 环境变量）默认使用 `./.ffos-dev/config` 与 `./.ffos-dev/data`。

### 实例元数据（`meta.json`，持久化）

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `id` | string | 实例 id，创建后不可变（`default` 为内置默认实例） |
| `name` | string | 显示名称；默认与 id 相同，仅允许修改显示名 |
| `enabled` | bool | 是否启用；默认 `true`；禁用时停止进程且启动时跳过 |
| `webPort` | int | 该实例 `webServer.port` 本地管理端口（`127.0.0.1`，默认从 7400 起分配并持久化） |
| `createdAt` / `updatedAt` | string | RFC3339 时间戳 |

### 结构化配置（`GET/PUT .../config` 的 JSON 字段）

| 字段 | 类型 | 默认值 | TOML 映射 | 说明 |
| --- | --- | --- | --- | --- |
| `id` | string | — | — | 只读实例 id |
| `enabled` | bool | `true` | — | 来自 `meta.json` |
| `serverAddr` | string | `127.0.0.1` | `serverAddr` | frps 地址 |
| `serverPort` | int | `7000` | `serverPort` | frps 端口，1–65535 |
| `authToken` | string | `""` | `auth.token` | 留空不写 |
| `protocol` | string | `tcp` | `transport.protocol` | `tcp/quic/kcp/websocket/wss` |
| `wireProtocolEnabled` | bool | `false` | `transport.wireProtocol` | 关闭时不写该字段（frpc 默认 `v1`） |
| `wireProtocol` | string | `v1` | 同上 | `v1/v2` |
| `natHoleStunServer` | string | `""` | `natHoleStunServer` | 留空使用 frpc 默认 STUN |
| `tcpMux` | bool | `true` | `transport.tcpMux` | 默认开启 |
| `heartbeatInterval` | int | `30` | `transport.heartbeatInterval` | 秒，0 或负值表示 frpc 默认/禁用 |
| `heartbeatTimeout` | int | `90` | `transport.heartbeatTimeout` | 秒 |
| `tcpMuxKeepaliveInterval` | int | `30` | `transport.tcpMuxKeepaliveInterval` | 秒 |
| `logLevel` | string | `info` | `log.level` | `trace/debug/info/warn/error` |
| `logMaxDays` | int | `3` | `log.maxDays` | 天，≥0 |
| `proxies` | array | `[]` | `[[proxies]]` | 代理配置列表，见下表 |

固定写入字段：`webServer.addr = "127.0.0.1"`、`webServer.port = <meta.webPort>`、
`loginFailExit = false`，并写入与参考应用一致的注释提示（热重载/防闪退）与 `transport` 默认项。

### 配置归属、高级字段与端口规则

- **应用管理字段**：`webServer.addr`（必须 `127.0.0.1`）、`webServer.port`（必须等于 `meta.webPort`）、
  `loginFailExit`（必须 `false`）、`log.to`（禁止设置/必须为空，日志统一由 Go 服务采集 stdout/stderr）。
  结构化保存自动写入这些字段；原文保存时解析后校验，违反则返回 `CONFIG_INVALID` 并说明原因。
- **高级字段保护**：实际 `frpc.toml` 可能含界面未覆盖的高级字段（如 `user`、`serverName`、`includes`、
  代理 `healthCheck`/`metadatas` 等）。结构化保存会先解析现有原文，若发现模型以外的字段则拒绝保存并
  返回 `CONFIG_HAS_ADVANCED_FIELDS`，提示改用「配置文件」原文编辑，避免静默丢失配置；原文保存允许
  保留这些字段。
- **管理端口分配与冲突**：`meta.webPort` 为权威值（默认 7400，范围 `adminPortBase`～`adminPortBase+99`）。
  启动实例前探测 `127.0.0.1:<webPort>` 是否可用（已被本实例进程占用视为可用）：
  1. 可用：直接使用并确认 `frpc.toml` 的 `webServer.port` 与之匹配；
  2. 不可用：从 `adminPortBase` 起顺序寻找空闲端口，更新 `meta.webPort` 并改写 `frpc.toml` 中
     `webServer.port` 一行（保留其余内容），记录管理日志；
  3. 无空闲端口：仅该实例启动失败并记录错误，服务与其他实例继续运行。
  若磁盘上的 `frpc.toml` 与 `meta` 不一致（手工改动文件），启动时以 `meta` 为准规范化上述管理字段。

### 代理配置（`proxies[]`）

| 字段 | 类型 | 适用类型 | TOML 字段 | 约束 |
| --- | --- | --- | --- | --- |
| `name` | string | 全部 | `name` | 非空、实例内唯一、不允许中文 |
| `type` | string | 全部 | `type` | `tcp/udp/http/https/stcp/xtcp` |
| `localIP` | string | 全部 | `localIP` | 默认 `127.0.0.1` |
| `localPort` | int | 全部 | `localPort` | 1–65535 |
| `remotePort` | int | tcp/udp | `remotePort` | 1–65535 |
| `customDomains` | string[] | http/https | `customDomains` | 与 `subDomain` 至少填一项 |
| `subDomain` | string | http/https | `subdomain` | 写法见 frp 配置 |
| `locations` | string[] | http/https | `locations` | 可选路径列表 |
| `httpUser` / `httpPassword` | string | http | `httpUser`/`httpPassword` | 可选 Basic Auth |
| `secretKey` | string | stcp/xtcp | `secretKey` | 可选安全密钥 |
| `useEncryption` / `useCompression` | bool | 全部 | `[proxies.transport]` 对应字段 | 默认 `false` |
| `bandwidthLimit` | string | 全部 | `[proxies.transport].bandwidthLimit` | 空或 `^[0-9]+(KB|MB)$`，单位必须大写 |

前端校验与后端校验保持一致；后端在 `PUT .../config` 时再次校验。

### 状态对象（`status` 响应）

`level` 取值：`success`（已连接/运行中）、`warning`（运行中但未连接或加载中）、`offline`（未运行/已禁用）、
`error`（校验/启动失败）。状态计算顺序：

1. 实例 `enabled=false` → `offline`，消息「已禁用」；
2. 实例尚未创建 `frpc.toml` → `offline`，消息「未配置」；
3. 刚触发启动且等待窗口内 → `warning`，消息「进程加载中，预计还需 N 秒」；
4. 子进程不存在/已退出 → `offline`，消息「未运行」/「连接失败」；
5. 解析日志尾部状态（最近一次关键日志）：
   - `login to server success` / `hot reload preserved connected state` → `connected=true`，`success`，消息「已连接」；
   - `token in login doesn't match token` → 消息「秘钥不匹配」；
   - `connection refused` → 「服务器拒绝连接」；`i/o timeout` 或 `timeout` → 「连接超时」；
   - `no such host` → 「域名解析失败」；`network is unreachable` → 「网络不可达」；
   - `connect to server error` / 其他错误 → 「连接失败」；
   - 正在 `try to connect to server` → 「连接中」；否则「运行中」。

### 前端结构（`ui/`）

- `index.html`：顶部配置管理区 + 五个页签（服务器、添加代理、代理列表、配置文件、日志）+ 弹窗/确认框/Toast；
- `styles.css`：玻璃拟态明暗主题（跟随 `ffos:context.theme`，本地可切换并记在 `localStorage`）；
- `app.js`：状态管理、API 调用、表单/校验、代理增删改、TOML 原文编辑、日志轮询、Ping（对自定义域名做
  浏览器 HEAD 测延迟，无域名显示不可测）、Host Bridge；
- `locales/zh-CN.json`、`locales/en-US.json`：界面文案；按 `ffos:context.locale` 选择，默认 `zh-CN`。

页面必须可独立加载：不依赖宿主注入上下文才渲染；所有资源/接口使用相对路径（`./styles.css`、`api/...`）。

## 流程

### 1. 服务启动与退出

1. `main` 读取 `FFOS_APP_SOCKET`/`FFOS_APP_PORT`、`FFOS_APP_DATA_DIR`、`FFOS_APP_CONFIG_DIR`、
   `FFOS_APP_UI_DIR`、`FFOS_APP_FRPC_BIN`、`FFOS_APP_ADMIN_PORT_BASE`（后四项有默认值）；
2. 初始化 `Manager`：创建目录、加载实例、确保 `default` 存在（首次生成默认 `frpc.toml` + `meta.json`）；
3. 清理陈旧 frpc 进程（按 `frpc.pid` 与命令行匹配，避免旧进程占端口），随后对启用的实例执行 start-all；
4. 监听 Unix socket 或 `127.0.0.1:$FFOS_APP_PORT` 启动 HTTP 服务（静态页面 + API）；
5. 收到 SIGINT/SIGTERM：停止 HTTP 服务 → 停止所有 frpc 子进程 → 删除 pid 文件 → 退出。

### 2. 保存配置（结构化或原文）

1. 取实例锁（失败返回 `INSTANCE_BUSY`）；
2. 生成/读取新配置文本：结构化输入先读取现有原文检查高级字段（存在则返回 `CONFIG_HAS_ADVANCED_FIELDS`），
   校验后 `EncodeTOML`（保留固定 `webServer`/`loginFailExit`）；原文输入解析校验管理字段后直接使用用户文本；
3. 写入同目录临时文件，执行 `frpc verify -c <tmp>`；
   - 失败：删除临时文件，旧配置与进程不变，返回 `VERIFY_FAILED` 并带 frpc 输出摘要；
4. 备份旧文件到 `frpc.toml.bak`，原子 rename 临时文件为 `frpc.toml`；
5. 若实例禁用：只保存配置，返回 `saved`；
6. 若 `applyMode=reload` 且进程运行中：执行 `frpc reload -c <config>`（超时 10 秒）；
   - 成功：返回 `reload`；失败：记录日志并回退到重启流程；
7. 重启流程：停止旧进程 → 启动新进程（等待最多约 1 秒确认未立即退出）；
   - 成功：写 pid 文件，返回 `restart`；
   - 失败：恢复 `frpc.toml.bak` 并尝试以旧配置重启；返回 `FRPC_START_FAILED`（带是否回滚成功消息）。

### 3. 启用/禁用与删除实例

- 启用（`enabled=true`）：保存 meta → 如未运行则 start（verify 失败返回错误并保持禁用状态）；
- 禁用（`enabled=false`）：保存 meta → stop 进程 → 返回「配置已保存，实例已禁用」；
- 删除：`default` 拒绝；先停止进程，再删除配置目录实例与运行态目录实例；删除前如进程仍在运行返回 `INSTANCE_BUSY`。

### 4. 日志与状态

- 子进程 stdout/stderr 与管理日志追加写入 `frpc.log`；写入超过上限（2 MiB）时保留后半段；
- `GET logs` 返回最后 500 行；`DELETE logs` 截断文件；
- 前端每 3 秒请求 `status`，切换实例或保存后立即刷新；日志页签打开时刷新最近日志与日志配置；
- 保存日志配置：仅替换/插入 `log.level` 与 `log.maxDays` 行，保留原文其余内容，然后走保存/重载流程。

### 5. 前端交互流程

- 打开页面 → 请求 `api/instances` → 选中 `default` 或首个实例 → 加载 `config`/`raw`/`status`；
- 顶部：切换实例、新建（弹窗输入 id）、重命名（显示名）、启用/禁用、删除（确认框）、连接状态点；
- 服务器页签：表单编辑 → 保存并重启（`applyMode=restart`）；
- 添加代理：选类型 → 弹窗按类型渲染字段 → 前端校验 → 加入 `proxies` 并 `PUT config`（`applyMode=reload`）；
- 代理列表：表格展示 + 编辑/删除（同样 `reload`）+ Ping（浏览器 HEAD，自定义域名优先，无则「不可测」）；
- 配置文件页签：只读预览 + 完整编辑弹窗（保存 `PUT raw`，`applyMode=restart`，风险提示）；
- 日志页签：最近 500 行、清空、日志级别/保留天数保存。

## 依赖

- **Go 标准库** + `github.com/BurntSushi/toml v1.6.0`（纯 Go，解析/编码 `frpc.toml`）。
  说明：模板默认「仅标准库」，经用户确认引入该库并同步更新项目约定；ffos 的 `ssh-terminal`
  独立应用也有第三方 Go 依赖先例。
- **frpc 二进制**：官方 `fatedier/frp` `v0.71.1`（linux amd64/arm64，Apache-2.0），由
  `scripts/fetch-frpc.sh` 从 GitHub Release 下载并校验 SHA256，解压 `frpc`、`frps`（仅用于本地集成测试）与
  `LICENSE` 存于 `third_party/frp/v0.71.1/linux-<arch>/`，构建时复制 `frpc` 为 `bin/frpc` 随包分发；
  缺失时服务仍可启动并提供页面，但启动/校验实例返回 `FRPC_BINARY_MISSING`。
- **ffos 运行时**：注入环境变量、Unix socket/TCP 上游、统一网关子路径、Host Bridge；
  不引用 ffos 内部 Go 包。
- **前端**：无第三方 JS 依赖（不引用 CDN），仅使用浏览器原生 API。
- **测试/构建**：Go 1.22+、`ffos-app` CLI（可选，用于 validate/dev）、Node（可选，跑前端脚本测试）。

## 测试要点

- 正常路径：默认实例创建；六类代理的字段映射与 TOML 生成；结构化/原文保存 → verify → reload/restart；
  状态由连接成功/失败日志正确映射；日志截断到 500 行；Ping 对有无自定义域名的表现。
- 边界值：端口 0/65536、空代理名/非法字符/重名、HTTP(S) 无域名、带宽单位 `kb`/`1GB`、
  `wireProtocolEnabled` 开关、空 token/STUN、`logMaxDays=0`。
- 错误处理：`frpc verify` 失败不覆盖旧配置；重启失败回滚旧配置并提示；缺失 `bin/frpc`；
  删除 default；重复创建实例；实例操作并发/忙状态。
- 并发与时序：服务退出清理子进程；启动时清理陈旧 pid；管理端口冲突避让；多实例独立端口与日志；
  启动等待窗口的加载状态。
- 契约与安全：只监听注入 socket/127.0.0.1；子路径相对路径资源可加载；配置/日志写入正确目录；
  配置文件 0600；日志不含 token/密码；不引用 ffos 内部包。
- 打包：`make build/pack` 与 amd64/arm64 产物架构正确；`ffos-app validate .` 通过；
  `ffos-app dev` 下页面与 API 可用。

## 实现与评审补充（2026-12-22）

- 原文 TOML 同时支持点号键与 `[webServer]`/`[log]` 表写法：`PatchManagedFields`/`PatchLogConfig` 检测到表头时在表内替换或追加，避免生成重复键；固定注释与管理字段保持不变。
- 保存配置先在实例配置目录写 0600 临时 TOML 执行 `frpc verify`，失败不改动正式 `frpc.toml` 与 `frpc.toml.bak`；通过后备份并原子写入。
- `log.to = ""` 视为合法受管默认值（不判为高级字段）；显式非空 `log.to` 仍视为高级字段，提示改用原文编辑。
- 状态接口读取最近 500 行日志；`login to server failed` 等通用失败归为「连接失败」，运行中启动/校验失败以 `error` 级别返回最近失败原因，非运行态保留日志最近失败原因。
- 并发控制：`Manager.adminMu` 串行化实例创建、管理端口分配与启动；`lockInstance` 获取实例锁后再读取 `meta.json`；`Close` 直接遍历运行时表停止全部子进程。
- 前端：状态轮询 3 秒；Ping 对规范化后的自定义域名使用 `fetch(HEAD, no-cors)` + `AbortController` 3 秒超时，失败显示连接失败/超时；编辑同时含 `customDomains` 与 `subDomain` 的 HTTP(S) 代理时保留两字段；配置加载失败清空表单并禁止保存；Host Bridge 校验父窗口来源与存在时的 `appId`。
- 前端代理新增/编辑/删除先提交代理列表副本，后端成功后再由刷新流程更新 `state.proxies`，防止校验或等待窗口失败时产生本地幽灵变更。

## 修改日志

| 日期 | 版本 | 说明 |
| --- | --- | --- |
| 2026-12-22 | 0.1.0 | 新建 frpc 模块详细设计（TASK-001，full） |
| 2026-12-22 | 0.1.0 | 按独立代码评审补充容错/并发/前端交互实现说明 |
| 2026-12-25 | 0.1.0 | 打包脚本收紧为运行时白名单：只打包 manifest/icon/ui/bin/server/扩展 `bin/frpc`/可选 app-key，源码/文档/脚本不入包 |
