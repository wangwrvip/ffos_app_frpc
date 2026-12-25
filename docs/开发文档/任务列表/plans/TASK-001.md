# TASK-001 计划：ffos frpc 客户端应用（完整版）

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 在 ffos_frpc 独立应用工程中实现完整的 frpc 客户端应用（Go 服务 + 原生静态前端 + 官方 frpc v0.71.1 随包分发），支持多实例、服务器/六类代理配置、原始 TOML 编辑、日志与状态、verify/回滚与热重载。

**Architecture:** `server/` 为 Go HTTP 服务，按职责拆分配置模型（TOML 编解码与校验）、实例仓库、进程管理、日志/状态、HTTP API；`ui/` 为无构建链的原生 HTML/CSS/JS ES Module 单页；构建时从 `third_party/frp/v0.71.1/linux-<arch>/` 复制 `frpc` 到 `bin/frpc` 随 `.opkg` 分发。

**Tech Stack:** Go 1.22+（标准库 + `github.com/BurntSushi/toml v1.6.0`，`CGO_ENABLED=0`）、原生 HTML/CSS/JS、Node 18+（可选测试）、官方 frp v0.71.1（Apache-2.0）、bash。

**Spec:** `docs/开发文档/详细设计/frpc/README.md`（需求：`docs/开发文档/需求分析/REQ-001-ffos-frpc-app.md`；用例：`docs/开发文档/详细设计/测试设计/用例/frpc.md`）

- 关联需求：`需求分析/REQ-001-ffos-frpc-app.md`
- 关联设计：`详细设计/frpc/README.md`
- 关联用例：`详细设计/测试设计/用例/frpc.md`
- 档位：full
- 状态：已完成

## 用户已确认决策

- 实现方案：**方案 A** —— Go 原生后端 + 原生 HTML/CSS/JS 静态前端（无 node 构建链）。
- 任务档位：**full**（TASK-001）。
- 应用标识：**`com.ffos.frpc` / `frpc`**，Go module `example.com/ffos-frpc`，初始版本 `0.1.0`。
- TOML 依赖：引入 **`github.com/BurntSushi/toml v1.6.0`**（纯 Go），同步更新项目约定。
- 界面语言：**简体中文 + 英文**（跟随 `ffos:context.locale`，默认中文）。
- 目标架构：**linux amd64 + linux arm64**（frpc v0.71.1 随包分发）。
- 设计评审已确认：高级字段保护、管理字段校验、管理端口冲突重分配（见设计文档）。

## 范围

包含：REQ-001 全部范围（`server/`、`ui/`、`bin/frpc` 下载与打包、`Makefile`/脚本、manifest/icon/README、Go/Node 测试、真实 frpc 冒烟、文档与测试记录）。

不包含：ffos 核心修改、frps 服务端实现、公网监听/root 运行、app-key 预置、10 种语言、多用户隔离。

## 里程碑

1. **M1 工程骨架与配置核心**：manifest/go.mod/Makefile/脚本；配置模型、TOML 编解码、校验、实例仓库。
2. **M2 进程管理与 HTTP API**：日志/状态、frpc 进程生命周期、回滚/热重载、API、启动/退出、真实 frpc 冒烟。
3. **M3 前端配置界面**：纯逻辑与语言包、完整页面与交互、Node 测试与 `ffos-app dev` 冒烟。
4. **M4 构建打包与验收**：amd64/arm64 构建打包、产物校验、文档/测试记录/代码审核、收尾。

## Global Constraints

- Go 1.22+；`CGO_ENABLED=0`；第三方 Go 依赖仅 `github.com/BurntSushi/toml v1.6.0`。
- 不引用 ffos 内部 Go 包；应用 id `com.ffos.frpc`、显示名 `frpc`、版本 `0.1.0`、module `example.com/ffos-frpc`。
- 服务只监听 `FFOS_APP_SOCKET` 或 `127.0.0.1:$FFOS_APP_PORT`（未设置默认 `127.0.0.1:18090`）。
- 配置写 `FFOS_APP_CONFIG_DIR`，运行数据/日志写 `FFOS_APP_DATA_DIR`，不写程序目录；配置文件权限 `0600`。
- 前端资源与 API 必须使用相对路径；不引用外部 CDN；支持 `/apps/com.ffos.frpc/` 子路径与 Host Bridge `v: 1`。
- 页面支持 zh-CN / en-US；`frpc` 版本固定 `0.71.1`，支持 linux amd64/arm64。
- 日志不输出 `auth.token`、代理密码；不预置 `app-key.json`/平台私钥。
- 本工程不是 git 仓库且项目规则禁止自动提交：计划中的“提交”步骤改为运行验证并记录进度。
- 文档修改同步索引；每阶段更新 `docs/开发文档/记忆/进度记忆.md`（新的在前）；文档自检 0 error / 0 warning。

## Review Focus

1. 含高级 TOML 字段（如 `user`、`includes`、`metadatas`）的配置经结构化表单保存：应拒绝并提示改用原文编辑，绝不能静默丢字段（TC-FRPC-003）。
2. 同一实例并发保存/删除/启停：应串行或返回 `INSTANCE_BUSY`，不能出现孤儿 frpc 进程或半写配置（TC-FRPC-006/013）。
3. 管理端口被占用或磁盘 `frpc.toml` 被手工改动：启动应自动改用空闲端口并同步 `meta.json` 与 `frpc.toml`，规范化管理字段（TC-FRPC-005）。
4. 特殊字符（引号、反斜杠、换行、中文）写进 serverAddr/token/代理字段：TOML 转义与解码往返不能损坏配置（TC-FRPC-002）。
5. `frpc verify` 或启动失败/热重载失败：必须回滚旧配置并恢复旧进程，保持已有隧道可用（TC-FRPC-003/005）。
6. 页面挂载在 `/apps/com.ffos.frpc/` 子路径且不依赖宿主上下文：所有资源与 API 相对路径可加载，无外链/CDN（TC-FRPC-008/014）。

---

## Task 1: 工程骨架、依赖与构建脚本

**Files:**
- Modify: `manifest.json`、`go.mod`、`Makefile`、`scripts/pack-app.sh`、`.gitignore`
- Create: `scripts/fetch-frpc.sh`、`scripts/pack-arch.sh`、`go.sum`
- Test: 命令验证（`bash -n`、`go mod tidy`、`make fetch-frpc`、`make build`）

**Interfaces:**
- Produces：`manifest.json` id `com.ffos.frpc`、name `frpc`、version `0.1.0`、service `["bin/server"]`（unix）。
- Produces：`Makefile` 目标 `fetch-frpc/build/test/pack/clean/build-linux-amd64/build-linux-arm64/pack-linux-amd64/pack-linux-arm64`。
- Produces：`scripts/fetch-frpc.sh <version> <arch>` 下载并校验 frpc/frps 至 `third_party/frp/v<version>/linux-<arch>/`。

- [ ] **Step 1: 更新 `manifest.json`**

  将内容改为 `com.ffos.frpc`、名称 `frpc`、版本 `0.1.0`、描述说明 ffos frpc 客户端、`icon.svg`、
  `entry: {type:"iframe", path:"/"}`, `service.command: ["bin/server"]`, `service.upstream.kind: "unix"`。

- [ ] **Step 2: 更新 `go.mod` 并生成 `go.sum`**

  module 改为 `example.com/ffos-frpc`，保留 `go 1.22`，添加 `require github.com/BurntSushi/toml v1.6.0`。
  运行：`GOPROXY=https://mirrors.aliyun.com/goproxy/,https://goproxy.cn,direct go mod tidy`（本机模块缓存已有 v1.6.0）。
  预期：退出码 0，生成 `go.sum`。

- [ ] **Step 3: 编写 `scripts/fetch-frpc.sh`**

  行为：参数 `<version> <arch>`（arch 为 `amd64|arm64`）；下载
  `https://github.com/fatedier/frp/releases/download/v<version>/frp_<version>_linux_<arch>.tar.gz`
  与 `frp_sha256_checksums.txt`；校验归档 SHA256 后解压出 `frpc`、`frps`、`LICENSE` 到
  `third_party/frp/v<version>/linux-<arch>/`；已存在且校验通过时跳过；校验失败退出 1。

- [ ] **Step 4: 更新 `Makefile` 与 `scripts/pack-app.sh`，新增 `scripts/pack-arch.sh`**

  - `fetch-frpc` 调用脚本下载 `amd64` 与 `arm64` 两个架构；
  - `build`：要求 `third_party/frp/v0.71.1/linux-$(GOARCH)/frpc` 存在（缺失先 `fetch-frpc`），
    编译 `bin/server`（`CGO_ENABLED=0 go build -trimpath -o bin/server ./server`），复制 `bin/frpc`；
  - `test`：`CGO_ENABLED=0 go test ./...`，若 `node` 存在再跑 `node --test ui/app_test.mjs`（文件不存在时跳过）；
  - `build-linux-amd64`/`build-linux-arm64`：输出到隔离目录 `build/linux-<arch>/server` 与 `frpc`，不覆盖 `bin/`；
  - `pack`：`make build` 后运行 `./scripts/pack-app.sh . dist/$(APP_ID).opkg`；
  - `pack-linux-<arch>`：调用 `scripts/pack-arch.sh <arch> dist/$(APP_ID)-linux-<arch>.opkg`（暂存 `manifest.json`、`icon.svg`、`ui/`、`README.md`、可选 `app-key.json`、`bin/server`、`bin/frpc` 后调用 `pack-app.sh`）；
  - `pack-app.sh`：额外拒绝缺失/不可执行的 `bin/frpc`；tar 排除 `.git`、`.claude`、`node_modules`、`dist`、`.ffos-dev`、`.tmp`、`build`、`third_party`、`tools`、`docs`、`*.opkg`；
  - `.gitignore` 增加 `third_party/`、`build/`。

- [ ] **Step 5: 验证并记录**

  运行：`bash -n scripts/pack-app.sh scripts/pack-arch.sh scripts/fetch-frpc.sh`、
  `make fetch-frpc`（确认两架构目录含 `frpc/frps/LICENSE` 与校验和）、
  `make build`（`file bin/frpc` 为当前架构 ELF）、`./scripts/pack-app.sh . /tmp/test.opkg` 成功。
  预期：全部退出码 0；`tar -tzf` 含 `manifest.json`、`bin/server`、`bin/frpc`、`ui/`，不含 `third_party`/`.tmp`。
  在 `docs/开发文档/记忆/进度记忆.md` 的「正在执行」关注文件补充这些路径并记录结果。

---

## Task 2: 配置模型、TOML 编解码与校验

**Files:**
- Create: `server/errors.go`、`server/config.go`、`server/config_test.go`

**Interfaces:**
- Produces：`type AppError struct{ Code, Message string }`（`Error() string`）、错误码常量（见设计文档接口一节）、
  `func NewAppError(code, format string, args ...any) *AppError`、`func ErrorCode(err error) string`。
- Produces：`type FrpcConfig`、`type ProxyConfig`（JSON 字段与设计「结构化配置」表一致：
  `serverAddr/serverPort/authToken/protocol/wireProtocolEnabled/wireProtocol/natHoleStunServer/tcpMux/
  heartbeatInterval/heartbeatTimeout/tcpMuxKeepaliveInterval/logLevel/logMaxDays/proxies`；代理字段
  `name/type/localIP/localPort/remotePort/customDomains/subDomain/locations/httpUser/httpPassword/
  secretKey/useEncryption/useCompression/bandwidthLimit`）。
- Produces：`DefaultConfig() FrpcConfig`、`DecodeTOML(raw []byte) (FrpcConfig, error)`、
  `ValidateConfig(cfg FrpcConfig) error`、`EncodeTOML(cfg FrpcConfig, adminPort int) ([]byte, error)`、
  `ValidateRawManaged(raw []byte, adminPort int) error`、`HasAdvancedFields(raw []byte) (bool, error)`、
  `PatchManagedFields(raw []byte, adminPort int) []byte`、`PatchLogConfig(raw []byte, level string, maxDays int) ([]byte, error)`。

- [ ] **Step 1: 写失败测试 `server/config_test.go`**

  覆盖断言：
  - `TestDefaultConfig`：默认 `ServerAddr=127.0.0.1`、`ServerPort=7000`、`Protocol=tcp`、`WireProtocol=v1`、
    `TCPMux=true`、`HeartbeatInterval=30`、`HeartbeatTimeout=90`、`TCPMuxKeepaliveInterval=30`、
    `LogLevel=info`、`LogMaxDays=3`、`Proxies` 为空。
  - `TestConfigRoundTrip`：六类代理（tcp/udp/http/https/stcp/xtcp）与特殊字符
    `AuthToken = "a\"b\\c\n中文"`、`HTTPPassword = "p\"w"` 经 `EncodeTOML`→`DecodeTOML` 往返相等；
    输出包含注释 `# 热重载配置，不能删除`、`loginFailExit = false`、`webServer.addr = "127.0.0.1"`、
    `webServer.port = 7410`、`[[proxies]]`、`customDomains = [...]`、`[proxies.transport]`；
    `wireProtocolEnabled=false` 时不含 `transport.wireProtocol`，为 true 时含 `transport.wireProtocol = "v2"`。
  - `TestProxyValidation` 表驱动：空名、重名、中文名、`LocalPort=0/65536`、tcp 缺 `RemotePort`、
    http 无域名与子域名、带宽 `1kb`/`1GB`/`1MB`/`500KB`、非法 type、stcp/xtcp 正常、http/https 正常。
  - `TestAdvancedFields`：含 `user`/`metadatas`/代理 `healthCheck` 的原文返回 true；仅含模型字段返回 false。
  - `TestValidateRawManaged`：`webServer.addr` 非 `127.0.0.1`、`webServer.port` 不等于参数、
    `loginFailExit` 缺失或为 true、`log.to` 非空 → 均返回错误；合法原文通过。
  - `TestPatchHelpers`：`PatchLogConfig` 能替换已有 `log.level`/`log.maxDays` 与插入缺失项，
    保留注释与 `[[proxies]]`；`PatchManagedFields` 可改写 `webServer.port` 并补齐缺失管理字段。

- [ ] **Step 2: 运行测试确认失败**

  Run: `CGO_ENABLED=0 go test ./server -run 'Test(DefaultConfig|ConfigRoundTrip|ProxyValidation|AdvancedFields|ValidateRawManaged|PatchHelpers)' -v`
  Expected: FAIL（未定义类型/函数）。

- [ ] **Step 3: 实现 `server/errors.go` 与 `server/config.go`**

  用 `github.com/BurntSushi/toml` 解码到带 `toml` tag 的内部结构；`EncodeTOML` 用手写字符串模板生成规范
  TOML（固定注释、`strconv.Quote` 转义字符串、数组按 `["a", "b"]` 格式、代理按 `[[proxies]]` 段输出）；
  `HasAdvancedFields` 将原文解码为 `map[string]any`，与允许字段白名单递归比较（顶层、`auth`、`webServer`、
  `transport`、`log`、每个 `proxies` 项及其 `transport`）；`PatchLogConfig`/`PatchManagedFields` 按行替换或
  在首个表/代理前插入，保留其余文本与注释；错误统一用 `NewAppError`。

- [ ] **Step 4: 运行测试确认通过**

  Run: `CGO_ENABLED=0 go test ./server -run 'Test(DefaultConfig|ConfigRoundTrip|ProxyValidation|AdvancedFields|ValidateRawManaged|PatchHelpers)' -v`
  Expected: PASS。

- [ ] **Step 5: 验证并更新进度**

  Run: `gofmt -l server`（无输出）、`go vet ./server`。更新 `进度记忆.md` 当前任务关注文件与阶段结果。

---

## Task 3: 实例仓库与元数据持久化

**Files:**
- Create: `server/store.go`、`server/store_test.go`

**Interfaces:**
- Produces：`type InstanceMeta struct{ ID, Name string; Enabled bool; WebPort int; CreatedAt, UpdatedAt string }`（JSON tag：`id/name/enabled/webPort/createdAt/updatedAt`）。
- Produces：`type Store struct{...}`、`NewStore(configDir, dataDir string) (*Store, error)`、
  `EnsureDefault(adminPortBase int) error`、`ListInstances() ([]InstanceMeta, error)`、`GetMeta(id string) (InstanceMeta, error)`、
  `CreateInstance(id, name string, adminPortBase int) (InstanceMeta, error)`、`UpdateMeta(meta InstanceMeta) error`、
  `DeleteInstance(id string) error`、`ReadConfig(id string) ([]byte, bool, error)`、`WriteConfig(id string, raw []byte) error`、
  `BackupConfig(id string) error`、`RestoreConfigBackup(id string) error`、
  `ConfigPath(id string) string`、`LogPath(id string) string`、`PIDPath(id string) string`、`DataDir(id string) string`。

- [ ] **Step 1: 写失败测试 `server/store_test.go`**

  断言：
  - `TestDefaultInstance`：空目录 `EnsureDefault(17400)` 后列表含 `default`，`enabled=true`、`name=default`、
    `webPort=17400`，`frpc.toml` 与 `meta.json` 存在。
  - `TestInstanceLifecycle`：创建 `office`（name 默认 `office`）成功；重复 id 返回 `INSTANCE_EXISTS`；
    非法 id（`中文`、`a/b`、空串）返回 `INSTANCE_ID_INVALID`；`UpdateMeta` 改显示名不改 id；
    删除 `default` 返回 `DEFAULT_NOT_DELETABLE`；删除 `office` 后目录不存在；`GetMeta` 不存在返回 `INSTANCE_NOT_FOUND`。
  - `TestStoreFilePermissions`：`meta.json` 与 `frpc.toml` 模式为 `0600`，实例目录 `0700`。
  - `TestConfigBackupRestore`：写原文 A → `BackupConfig` → 写 B → `RestoreConfigBackup` 后读回 A。

- [ ] **Step 2: 运行测试确认失败**

  Run: `CGO_ENABLED=0 go test ./server -run 'Test(DefaultInstance|InstanceLifecycle|StoreFilePermissions|ConfigBackupRestore)' -v`
  Expected: FAIL。

- [ ] **Step 3: 实现 `server/store.go`**

  目录布局按设计文档：`<configDir>/instances/<id>/{meta.json,frpc.toml,frpc.toml.bak}` 与
  `<dataDir>/instances/<id>/{frpc.log,frpc.pid}`；原子写（临时文件 + `rename`，创建时 `0600`）；
  `DeleteInstance` 清理配置与数据两个目录；`ListInstances` 排序 `default` 在前、其余按 id 升序。

- [ ] **Step 4: 运行测试确认通过**

  Run: `CGO_ENABLED=0 go test ./server -run 'Test(DefaultInstance|InstanceLifecycle|StoreFilePermissions|ConfigBackupRestore)' -v`
  Expected: PASS；`gofmt -l server` 无输出。

- [ ] **Step 5: 更新进度**

  更新 `进度记忆.md` 关注文件（`server/store.go`）与阶段结论。

---

## Task 4: 日志采集与连接状态解析

**Files:**
- Create: `server/logs.go`、`server/status.go`、`server/logs_test.go`

**Interfaces:**
- Produces：`type LogWriter`、`NewLogWriter(path string, maxBytes int64) (*LogWriter, error)`、`Write(p []byte) (int, error)`、`Close() error`、`TailLines(n int) (string, error)`、`Clear() error`。
- Produces：`TailLines(path string, n int) (string, error)`、`ClassifyLogStatus(logTail string) (connected bool, message string)`、`StatusFrom(meta InstanceMeta, hasConfig, running bool, loadingSeconds int, logTail string) Status`、`type Status struct{ Running, Connected bool; Level, Message string; LoadingSeconds int }`。

- [ ] **Step 1: 写失败测试 `server/logs_test.go`**

  断言：
  - `TestLogWriterTrimAndTail`：写入超过 `maxBytes` 的内容后文件大小不超过上限、尾部内容保留；`TailLines(500)` 只返回最后 500 行；`Clear()` 后为空。
  - `TestClassifyLogStatus`：含 ANSI 颜色码的 `login to server success` → `connected=true` 消息「已连接」；
    其后出现的 `dial tcp ... connection refused` → 不连接、消息「服务器拒绝连接」；`i/o timeout` → 「连接超时」；
    `no such host` → 「域名解析失败」；`network is unreachable` → 「网络不可达」；`token in login doesn't match token` → 「秘钥不匹配」；
    `try to connect to server` → 「连接中」；空日志 → 不连接。
  - `TestStatusFrom`：禁用 → level `offline` 消息「已禁用」；无配置 → 「未配置」；未运行 → 「未运行」；
    运行中未连接 → `warning`；连接成功 → `success`；`loadingSeconds>0` → 消息包含「进程加载中」。

- [ ] **Step 2: 运行测试确认失败**

  Run: `CGO_ENABLED=0 go test ./server -run 'Test(LogWriterTrimAndTail|ClassifyLogStatus|StatusFrom)' -v`
  Expected: FAIL。

- [ ] **Step 3: 实现 `server/logs.go` 与 `server/status.go`**

  `LogWriter` 在 `Write` 时加锁追加，超过 `maxBytes`（默认 2 MiB）后保留后半段（读尾部写临时文件后 `rename` 并重开）；
  `TailLines` 从文件尾部按块读取避免读入整个大文件；`ClassifyLogStatus` 先用正则去除 `\x1b\[[0-9;]*m`，
  按行扫描记录最后一次匹配状态（优先末尾状态）；消息使用设计文档的中文文案。

- [ ] **Step 4: 运行测试确认通过**

  Run: `CGO_ENABLED=0 go test ./server -run 'Test(LogWriterTrimAndTail|ClassifyLogStatus|StatusFrom)' -v`
  Expected: PASS；`gofmt -l server` 无输出。

- [ ] **Step 5: 更新进度**

  更新 `进度记忆.md` 关注文件与阶段结论。

---

## Task 5: frpc 进程管理与配置应用/回滚

**Files:**
- Create: `server/manager.go`、`server/process.go`、`server/manager_test.go`、`server/fake_frpc_test.go`
- Modify: 无（`server/store.go`/`config.go` 按接口调用）

**Interfaces:**
- Produces：`type ApplyResult struct{ AppliedBy, Message string }`、`type InstanceInfo struct{ ID, Name string; Enabled, IsDefault, HasConfig bool }`。
- Produces：`type Manager struct{...}`、`NewManager(configDir, dataDir, frpcBin, uiDir string, adminPortBase int) (*Manager, error)`、
  `StartAll()`、`Close() error`、`ListInstances() ([]InstanceInfo, error)`、`CreateInstance(id, name string) (InstanceMeta, error)`、
  `UpdateInstance(id string, name *string, enabled *bool) (ApplyResult, error)`、`DeleteInstance(id string) error`、
  `GetConfig(id string) (FrpcConfig, error)`、`SaveStructuredConfig(id string, cfg FrpcConfig, applyMode string) (ApplyResult, error)`、
  `GetRawConfig(id string) (string, error)`、`SaveRawConfig(id, raw, applyMode string) (ApplyResult, error)`、
  `SaveLogConfig(id, level string, maxDays int) (ApplyResult, error)`、`Status(id string) (Status, error)`、
  `Restart(id string) (ApplyResult, error)`、`Reload(id string) (ApplyResult, error)`、`Logs(id string) (string, error)`、`ClearLogs(id string) error`。

- [ ] **Step 1: 写 fake frpc 与失败测试**

  `server/fake_frpc_test.go`：在 `t.TempDir()` 写可执行 bash 脚本 `frpc`：
  - `verify -c <path>`：配置含 `#TEST_FAIL_VERIFY` 退出 1 并输出错误，否则退出 0；
  - `reload -c <path>`：含 `#TEST_FAIL_RELOAD` 退出 1，否则退出 0；
  - `-c <path>`：含 `#TEST_FAIL_START` 退出 1；否则输出 `login to server success`、写入启动标记并
    `trap 'exit 0' TERM; while :; do sleep 1; done`；日志可含 `#TEST_TEST` 控制输出；
  - 记录调用参数到同目录 `calls.log` 便于断言。

  `server/manager_test.go` 断言：
  - `TestProcessLifecycle`：启用实例 `StartAll` 后 pid 文件存在、状态 running/connected；`Close` 后进程停止、pid 清理；`Restart` 重新启动；`Reload` 调用 `reload -c` 且不改 pid；`#TEST_FAIL_RELOAD` 时回退重启。
  - `TestApplyRollback`：`SaveStructuredConfig` 正常保存并写到磁盘；verify 失败（`#TEST_FAIL_VERIFY` 无法通过结构化写入，用原文保存触发）返回 `VERIFY_FAILED` 且旧配置/进程不变；重启失败（`#TEST_FAIL_START`）返回 `FRPC_START_FAILED` 并恢复旧配置与旧进程；禁用实例保存返回 `AppliedBy="saved"`/`"disabled"` 且不启动。
  - `TestAdvancedFieldsGuard`：原文含 `user = "bob"` 时结构化保存返回 `CONFIG_HAS_ADVANCED_FIELDS`；原文保存成功保留该字段。
  - `TestAdminPortAllocation`：先用 `net.Listen("tcp","127.0.0.1:17400")` 占端口，启动实例后 `meta.WebPort` 变为 17401 且 `frpc.toml` 含 `webServer.port = 17401`；占满范围时仅该实例启动失败。
  - `TestMultiInstanceAndRestart`：两个实例并发保存/启动互不干扰；`NewManager` 启动时清理死 pid 文件；`TryLock` 忙时返回 `INSTANCE_BUSY`（可用注入慢 verify 脚本验证）。
  - `TestConfigFilePermissions`：保存后 `frpc.toml` 权限 `0600`；日志不含 `authToken`/`httpPassword`。

- [ ] **Step 2: 运行测试确认失败**

  Run: `CGO_ENABLED=0 go test ./server -run 'Test(ProcessLifecycle|ApplyRollback|AdvancedFieldsGuard|AdminPortAllocation|MultiInstanceAndRestart|ConfigFilePermissions)' -v`
  Expected: FAIL。

- [ ] **Step 3: 实现 `server/process.go` 与 `server/manager.go`**

  - `process.go`：`runFrpcCommand`（带 context 超时，返回合并输出）、端口探测/分配（`127.0.0.1` 上试监听）、
    进程启动（`exec.Command(frpcBin, "-c", configPath)`，`stdout/stderr` 写入 `LogWriter`，绝不打印配置内容）、
    停止（SIGTERM 等待最多 5 秒后 SIGKILL）、陈旧 pid 识别（`/proc/<pid>/cmdline` 含 frpc 路径与配置路径则终止）；
  - `manager.go`：实例运行时表与每实例互斥锁（`TryLock` 失败返回 `INSTANCE_BUSY`）；启动流程先校验配置存在并分配/规范化管理端口
    （`PatchManagedFields` 后写盘并更新 meta），再 `verify` 后启动并等待约 1 秒确认存活；保存流程严格按设计文档「保存配置」步骤；
    `SaveStructuredConfig` 先检查原文是否含高级字段；`SaveLogConfig` 用 `PatchLogConfig` 后走原文保存/应用流程；
    状态用 `StatusFrom` 综合运行态与日志尾部；`Close` 停止全部进程。

- [ ] **Step 4: 运行测试确认通过**

  Run: `CGO_ENABLED=0 go test ./server -run 'Test(ProcessLifecycle|ApplyRollback|AdvancedFieldsGuard|AdminPortAllocation|MultiInstanceAndRestart|ConfigFilePermissions)' -v`
  Expected: PASS；`gofmt -l server` 无输出。

- [ ] **Step 5: 更新进度**

  更新 `进度记忆.md` 关注文件（`server/manager.go`、`server/process.go`）与阶段结论。

---

## Task 6: HTTP API、静态托管与服务入口

**Files:**
- Create: `server/api.go`、`server/api_test.go`
- Modify: `server/main.go`（替换模板示例，保留 `.go` 包名 `main`）

**Interfaces:**
- Produces：`func NewHandler(m *Manager, uiDir string) http.Handler`（路由与设计文档 API 表完全一致）。
- Produces：`main.go` 读取 `FFOS_APP_SOCKET`、`FFOS_APP_PORT`、`FFOS_APP_DATA_DIR`、`FFOS_APP_CONFIG_DIR`、
  `FFOS_APP_UI_DIR`（默认 `ui`）、`FFOS_APP_FRPC_BIN`（默认 `bin/frpc`）、`FFOS_APP_ADMIN_PORT_BASE`（默认 `7400`）；
  启动 `Manager.StartAll()` 后监听 socket 或 `127.0.0.1:$FFOS_APP_PORT`（默认 `18090`），SIGINT/SIGTERM 优雅关闭。

- [ ] **Step 1: 写失败测试 `server/api_test.go`**

  使用 fake frpc + `httptest.NewServer(NewHandler(m, uiDir))` 断言：
  - `TestAPIEndpoints`：`GET api/instances`、`POST api/instances`（创建/重复/非法 id）、`PATCH api/instances/{id}`（改名/禁用/启用）、
    `DELETE api/instances/{id}`（default 400/409 与普通实例成功）、`GET/PUT .../config`、`GET/PUT .../raw`（含 applyMode）、
    `PUT .../log-config`、`GET .../status`、`POST .../restart`、`POST .../reload`、`GET/DELETE .../logs`、`GET api/healthz`；
    错误返回 `{"success":false,"code":...,"error":...}` 与正确 HTTP 状态码。
  - `TestStaticServing`：`GET /` 返回 `index.html`（200，含 `app.js`/`styles.css` 相对引用）；
    `GET /styles.css`、`/app.js`、`/locales/zh-CN.json` 200；`GET /api/unknown` 返回 JSON 404 而非静态文件；`index.html` 不含 `http://`/`https://` 资源引用。
  - `TestLogsAndLogConfig`：写入 >500 行日志后 `GET logs` 只返回 500 行；`DELETE logs` 后为空；
    `PUT log-config` 修改 `log.level` 与 `log.maxDays` 后配置生效且 `frpc.toml` 其余内容保留。

- [ ] **Step 2: 运行测试确认失败**

  Run: `CGO_ENABLED=0 go test ./server -run 'Test(APIEndpoints|StaticServing|LogsAndLogConfig)' -v`
  Expected: FAIL。

- [ ] **Step 3: 实现 `server/api.go` 与重写 `server/main.go`**

  - `api.go`：按路径段与方法分发；JSON 解析限制请求体大小（如 1 MiB）；错误码映射 HTTP 状态
    （`INSTANCE_NOT_FOUND` 404、`INSTANCE_EXISTS`/`INSTANCE_BUSY`/`DEFAULT_NOT_DELETABLE` 409、
    `INVALID_REQUEST`/`INSTANCE_ID_INVALID`/`CONFIG_INVALID`/`CONFIG_HAS_ADVANCED_FIELDS`/`VERIFY_FAILED` 400、
    其他 500）；静态文件服务仅处理非 `/api/` 路径，`/` 返回 `ui/index.html`；
  - `main.go`：环境变量解析与默认值、`http.Server`（ReadHeaderTimeout 等）、信号 `context.WithCancel`、
    unix socket 文件先清理后监听、退出时 `Shutdown` + `m.Close()`；保留详细中文注释与原有注释风格。

- [ ] **Step 4: 运行测试确认通过**

  Run: `CGO_ENABLED=0 go test ./server -v`（排除集成测试自动跳过）、`gofmt -l server`、`go vet ./...`
  Expected: PASS。

- [ ] **Step 5: 本地服务冒烟**

  运行：`make build`，设置临时 `FFOS_APP_SOCKET`/`FFOS_APP_DATA_DIR`/`FFOS_APP_CONFIG_DIR` 启动 `bin/server`，
  用 `curl --unix-socket` 访问 `/api/healthz` 与 `/api/instances` 返回正确 JSON；停止后 socket 清理。
  更新 `进度记忆.md`。

---

## Task 7: 真实 frpc/frps 集成测试

**Files:**
- Create: `server/integration_test.go`
- Modify: `Makefile`（`test` 在 `third_party/frp/v0.71.1/linux-<hostarch>/{frpc,frps}` 存在时注入环境变量；
  可增加 `test-integration` 目标）

**Interfaces:**
- Consumes：`Manager` 全部方法；`FRPC_TEST_BIN`、`FRPS_TEST_BIN` 环境变量（未设置则 `t.Skip`）。
- Produces：`TestRealFrpcIntegration` 覆盖真实链路；`Makefile` 的 `test` 自动启用真实集成测试（二进制存在时）。

- [ ] **Step 1: 写测试 `server/integration_test.go`**

  步骤：在临时目录生成 frps 配置（`bindAddr="127.0.0.1"`、随机空闲 `bindPort`、`auth.token="test-token"`）并启动 `frps -c`；
  用 `NewManager(tempConfig, tempData, FRPC_TEST_BIN, tempUI, 18400)` 创建实例 `default`；通过
  `SaveStructuredConfig` 保存 `serverAddr=127.0.0.1`、`serverPort=frpsPort`、`authToken=test-token` 与一个
  tcp 代理（`remotePort` 用空闲端口）；轮询 `Status` 直到 `connected=true`（10 秒超时）；
  运行 `FRPC_TEST_BIN status -c <config>` 断言输出含代理名且含 `running`；再添加第二个代理调用 reload 并断言状态仍连接；
  提交含语法错误的原文保存返回 `VERIFY_FAILED` 且原配置与连接保持；最后 `Close()` 并终止 frps。

- [ ] **Step 2: 运行测试确认失败/跳过**

  Run: `FRPC_TEST_BIN=$PWD/third_party/frp/v0.71.1/linux-amd64/frpc FRPS_TEST_BIN=$PWD/third_party/frp/v0.71.1/linux-amd64/frps CGO_ENABLED=0 go test ./server -run TestRealFrpcIntegration -v`
  Expected: 当前因未实现或测试失败；实现后通过（若二进制缺失应 SKIP 而非失败）。

- [ ] **Step 3: 保证稳定性与清理**

  等待 frps 端口监听后再启动 manager；所有子进程 `defer` 终止/等待；使用临时目录与空闲端口避免冲突；
  超时使用 `context`，避免测试挂死；`test` 目标在二进制存在时导出环境变量。

- [ ] **Step 4: 运行验证**

  Run: `make fetch-frpc && make test`
  Expected: 所有 Go 测试（含 `TestRealFrpcIntegration`）与 Node 测试通过；`gofmt -l server` 无输出。
  更新 `进度记忆.md` 与测试要点。

---

## Task 8: 前端纯逻辑与中英文语言包

**Files:**
- Create: `ui/logic.js`、`ui/locales/zh-CN.json`、`ui/locales/en-US.json`、`ui/app_test.mjs`

**Interfaces:**
- Produces（ES module `ui/logic.js` 导出）：
  `isValidInstanceId(id)`、`validateBandwidth(value)`（返回 `{ok, errorKey}`）、
  `validateProxy(proxy, proxies, editingIndex)`、`splitList(text)`、`chooseLocale(hostLocale, supported)`、
  `translate(messages, key, args)`、`formatProxyPorts(proxy)`、`proxyDomain(proxy)`、`buildConfigPayload(instanceId, form, proxies, applyMode)`。
- Produces：`zh-CN.json` / `en-US.json` 包含 `ui.*` 与 `go.*` 全部界面键（与设计界面功能一一对应：
  顶部实例/状态、五个页签、表单标签/占位/校验提示、代理类型描述、日志与配置编辑提示、实例管理/弹窗/确认/Toast 文案）。

- [ ] **Step 1: 写失败测试 `ui/app_test.mjs`**

  使用 `node:test` + `node:assert/strict`，断言：
  - 带宽：`1MB`/`500KB` 通过，`1GB`/`1kb`/`MB`/`1.5MB` 失败；
  - 代理校验：空名、重名（排除编辑自身）、中文名、本地端口 0/65536、tcp/udp 缺远程端口、http/https 无域名/子域名、
    非法 type、stcp/xtcp 合法、http/https 合法；
  - `isValidInstanceId`：`office-a_1` 通过，`中文`/`a/b`/空串/`default`（创建时）按预期处理；
  - `chooseLocale('en-US', [...]) === 'en-US'`、未知 locale 回退 `zh-CN`；`translate` 支持 `%s`/`%d`；
  - `formatProxyPorts` 与 `proxyDomain` 对 tcp/http 的输出；
  - `buildConfigPayload` 输出包含 `instanceId/applyMode/serverAddr/.../proxies` 且代理字段类型正确；
  - 语言包：两份 JSON 递归键集合完全一致、所有值为非空字符串；`ui.*` 覆盖 `go.*` 不冲突。

- [ ] **Step 2: 运行测试确认失败**

  Run: `node --test ui/app_test.mjs`
  Expected: FAIL（模块/文件不存在）。

- [ ] **Step 3: 实现 `ui/logic.js` 与两份语言包**

  纯函数不依赖 DOM；`validateProxy` 返回 `{ok:true}` 或 `{ok:false,errorKey:"ui.xxx"}`，与后端校验规则一致；
  语言包采用嵌套对象（`ui`/`go`），文案中文为主并提供完整英文翻译；错误提示键与 `zh-CN.json` 对齐。

- [ ] **Step 4: 运行测试确认通过**

  Run: `node --test ui/app_test.mjs`
  Expected: PASS。

- [ ] **Step 5: 更新进度**

  更新 `进度记忆.md` 关注文件与阶段结论。

---

## Task 9: 前端页面与完整交互

**Files:**
- Create: `ui/index.html`、`ui/styles.css`、`ui/app.js`
- Modify: `ui/app_test.mjs`（追加静态页面/脚本断言）

**Interfaces:**
- Consumes：Task 8 的 `logic.js` 导出与语言包；Task 6 API（`api/instances`、`api/instances/{id}/config|raw|log-config|status|restart|reload|logs`）。
- Produces：完整配置界面：顶部实例切换/新建/重命名/启停/删除与连接状态；页签「服务器」「添加代理」「代理列表」「配置文件」「日志」；
  弹窗/确认框/Toast；明暗主题（跟随 `ffos:context.theme`，localStorage 记忆）；中英文切换；
  Host Bridge（监听 `ffos:context`、发送 `ffos:context` 请求与 `ffos:window.setTitle`）。

- [ ] **Step 1: 在 `ui/app_test.mjs` 追加静态断言（先失败）**

  断言：`index.html` 存在且 `<script type="module" src="./app.js">`、`<link rel="stylesheet" href="./styles.css">`；
  所有核心元素 ID 存在（`instanceCurrentName`、`instanceState`、`instanceSwitcher`、`content-server`、`serverAddr`、
  `serverPort`、`protocol`、`authToken`、`natHoleStunServer`、`wireProtocolEnabled`、`wireProtocol`、`tcpMux`、
  `heartbeatInterval`、`heartbeatTimeout`、`tcpMuxKeepaliveInterval`、`saveBasicBtn`、`content-proxies`、
  `proxyList`、`content-list`、`proxyTableBody`、`content-config`、`configPreview`、`content-log`、`logPreview`、
  `logLevel`、`logMaxDays`、`modal`、`modalBody`、`modalConfirmBtn`、`configModal`、`configEditor`、`saveRawBtn`、
  `toast`、`confirmOverlay`、`instanceModalOverlay`、`renameInstanceModalOverlay`、`switchInstanceModalOverlay`、
  `instanceManageModalOverlay`）；`index.html` 与 `app.js` 不出现以 `/` 开头的 `src`/`href`/`fetch` 路径，
  不引用外部 CDN/脚本/样式；`app.js` 包含 `ffos:context` 与 `ffos:window.setTitle`；`index.html` 所有 `data-i18n*`
  键在 `zh-CN.json` 与 `en-US.json` 中存在；`node --check ui/app.js` 通过。

- [ ] **Step 2: 运行测试确认失败**

  Run: `node --test ui/app_test.mjs`
  Expected: FAIL（页面/脚本缺失）。

- [ ] **Step 3: 实现 `ui/index.html`、`ui/styles.css`、`ui/app.js`**

  - 按参考界面布局实现顶部配置区与五个页签；表单字段与设计文档「结构化配置」「代理配置」一致；
    `authToken` 支持显示/隐藏切换；
  - 代理添加弹窗按类型渲染：tcp/udp（本地 IP/端口、远程端口、加密/压缩、带宽）；http/https（自定义域名/子域名切换、
    路径、加密/压缩、带宽、HTTP Basic Auth）；stcp/xtcp（本地、Secret Key、加密/压缩、带宽）；
  - 编辑/删除代理调用 `saveConfig(..., 'reload')`；保存服务器配置用 `restart`；保存原文用 `restart` 并展示风险提示；
    日志页签定时/切页刷新最近 500 行、清空、保存日志配置；
  - 代理列表展示类型/名称/本地端口/远程端口/域名/延迟/操作；Ping 对 `customDomains[0]` 用 `HEAD` 或图片测延迟，
    无自定义域名显示「不可测」；全部 Ping 依次触发；
  - 骨架屏/加载状态/操作冷却（参考应用的保存/切换冷却可简化但需防重复提交）；Toast 使用 `translate`；
  - Host Bridge：页面加载后发送 `ffos:context` 请求并按返回的 `locale`/`theme` 更新界面，发送 `ffos:window.setTitle`；
    独立打开页面时也能正常渲染（默认 zh-CN、light 主题）；
  - 所有请求使用相对路径（`api/...`、`./locales/...`）。

- [ ] **Step 4: 运行测试确认通过**

  Run: `node --test ui/app_test.mjs`、`node --check ui/app.js`、`node --check ui/logic.js`
  Expected: PASS。

- [ ] **Step 5: 页面冒烟**

  使用 `ffos-app dev . --listen 127.0.0.1:18090 --user dev --role admin --no-browser`（从
  `/home/wangwenrong/work/wangwrtest/ffos/build/ffos-app` 或临时构建），`curl -sS http://127.0.0.1:18090/apps/com.ffos.frpc/`
  返回页面且 `curl` 访问 `api/healthz`、`api/instances` 正常；检查页面资源 200。人工打开页面验证主要交互（记录到测试日志）。
  更新 `进度记忆.md`。

---

## Task 10: 构建、打包与跨架构产物验证

**Files:**
- Modify: `Makefile`（如需要补齐 `pack-linux-*`/`test` 细节）、`scripts/pack-app.sh`、`scripts/pack-arch.sh`
- Create: `README.md`（更新为 ffos frpc 应用说明）、`CHANGELOG.md`、`docs/开发文档/规范/代码规范.md`（填写实际规范）

**Interfaces:**
- Produces：`dist/com.ffos.frpc.opkg`、`dist/com.ffos.frpc-linux-amd64.opkg`、`dist/com.ffos.frpc-linux-arm64.opkg`。
- Produces：README 使用说明（功能、构建/打包、环境变量、配置/数据目录、开发调试、常见错误）。

- [ ] **Step 1: 验证本机构建与打包**

  Run: `make clean && make test && make build && make pack && /home/wangwenrong/work/wangwrtest/ffos/build/ffos-app validate .`
  Expected：全部通过；`tar -tzf dist/com.ffos.frpc.opkg` 含 `manifest.json`、`icon.svg`、`ui/index.html`、
  `ui/app.js`、`ui/styles.css`、`ui/logic.js`、`ui/locales/*.json`、`bin/server`、`bin/frpc`；不含 `third_party`/`.tmp`/`build`/`tools`/`docs`。
  用临时环境启动并 curl 验证 `/api/healthz`。

- [ ] **Step 2: 验证跨架构构建与打包**

  Run: `make build-linux-amd64 && make build-linux-arm64 && make pack-linux-amd64 && make pack-linux-arm64`
  Expected：`file build/linux-amd64/server` 为 x86-64 静态 ELF、`frpc` 为 x86-64 ELF；`build/linux-arm64/server` 与
  `frpc` 为 ARM aarch64；对应 `.opkg` 内 `bin/server`/`bin/frpc` 架构一致；`ffos-app validate` 对打包暂存目录通过。

- [ ] **Step 3: 用 `ffos-app dev` 做页面与 API 冒烟**

  运行 `ffos-app dev . --listen 127.0.0.1:18090 --user dev --role admin --no-browser`；
  `curl` 验证 `/apps/com.ffos.frpc/`、`/apps/com.ffos.frpc/styles.css`、`/apps/com.ffos.frpc/api/healthz`、
  `/apps/com.ffos.frpc/api/instances`；并验证 X-Ffos 头透传（读取身份头显示在页面或日志检查）与退出清理。记录结果。

- [ ] **Step 4: 更新文档**

  - `README.md`：项目说明、目录结构、构建/测试/打包命令、frpc 下载脚本、环境变量表、配置/数据目录、本地 dev、安全说明与常见错误；
  - `CHANGELOG.md`：新增 `0.1.0` 初始版本条目（日期 2026-12-22）；
  - `docs/开发文档/规范/代码规范.md`：填写 Go（gofmt、文档注释、错误包装）、JS（ES module、无外部依赖、命名）、shell（`set -euo pipefail`、引号）规范；
  - `CLAUDE.md` 架构速览/硬约束与 `AGENTS.md` 项目约定更新为实际已实现状态（含 `go.mod`、依赖、frpc 版本、构建目标）。

- [ ] **Step 5: 自检与记录**

  Run: `python3 tools/doc_kit/doc_lint.py`、`python3 tools/doc_kit/doc_symbols.py`、`go vet ./...`、`gofmt -l server`。
  Expected：全通过；更新 `进度记忆.md`。

---

## Task 11: 代码检查、测试记录与任务收尾

**Files:**
- Create: `docs/开发文档/代码检查/src/frpc.md`（按模板）、更新 `docs/开发文档/测试记录/测试日志.md`、`用例执行记录.md`、`测试报告.md`
- Modify: 任务导航 `任务列表/index.md`（审核路径、状态）、`需求分析/index.md`（REQ-001 状态）、`需求分析/REQ-001-ffos-frpc-app.md`（状态）、
  `docs/开发文档/记忆/进度记忆.md`、`经验记忆.md`（若产生可复用经验）、`任务列表/plans/TASK-001.md`（状态与实施结果）

**Interfaces:**
- Consumes：Task 1–10 全部产物与测试结果。

- [ ] **Step 1: 代码检查文档**

  使用 `doc-kit-check` 流程或按模板对 `server/*.go`、`ui/*.js`/`js/json/html/css`、`scripts/*.sh` 逐项检查，
  覆盖规则 `G1–G8`，记录问题与修复（若无问题写「无」与检查方法/证据），更新任务导航「审核」列指向
  `代码检查/src/frpc.md`。

- [ ] **Step 2: 补全测试记录**

  在 `测试日志.md` 记录 2026-12-22 各阶段命令与结果；在 `用例执行记录.md` 回填 TC-FRPC-001～014 的通过/手动结果；
  在 `测试报告.md` 写明 TASK-001 范围、环境、结果与遗留；粘贴/引用证据文件（如需要放 `测试记录/证据/`）。

- [ ] **Step 3: 状态同步与文档自检**

  更新需求/任务/计划状态为「已完成」（如用户确认收尾）；更新 `进度记忆.md` 正在执行清空并追加已执行条目；
  在 `经验记忆.md` 记录本次可复用经验（如需要）；运行 `python3 tools/doc_kit/doc_lint.py` 确认 0 error / 0 warning；
  待用户同意后运行 `python3 tools/doc_kit/doc_flow.py close --task 1`。

- [ ] **Step 4: 最终验证汇总**

  Run: `make test`、`make pack`、`ffos-app validate .`、`python3 tools/doc_kit/doc_lint.py`、`go vet ./...`、`gofmt -l server`。
  Expected：全部通过；在回复中向用户汇报实际命令与结果。

---

## 验收

按 `需求分析/REQ-001-ffos-frpc-app.md` 的 AC-1～AC-10 与用例 `TC-FRPC-001`～`TC-FRPC-014` 执行；
完成后更新需求/任务状态并运行 `python3 tools/doc_kit/doc_flow.py close --task 1` 收尾（需用户同意）。

## 实施顺序建议

1. Task 1 → Task 2 → Task 3 → Task 4 → Task 5 → Task 6 → Task 7（后端测试驱动）。
2. Task 8 → Task 9（前端测试驱动，联调）。
3. Task 10 → Task 11（构建打包、文档、检查与收尾）。

## 用户指令与进度

- 2026-12-22：用户提出实现 ffos frpc 应用，参考飞牛 frpc 配置界面；确认方案 A、full 档位与关键决策。
- 2026-12-22：设计文档评审通过，用户批准按此设计开工。

## 实施结果（2026-12-22）

- Task 1–11 的实现、测试与文档工作已完成：Go 后端（35 个顶层测试含真实 frpc/frps 集成、`-race` 关键并发测试通过）、原生前端（Node 8/8 通过）、跨架构 amd64/arm64 构建打包、`ffos-app validate .`、qemu-user arm64 冒烟与 `ffos-app dev` 页面/API 冒烟均通过。
- 独立代码评审发现项已处理后回归，详见 `代码检查/src/frpc.md`（中 14/低 10 项，修复 23 项、1 项保留宿主契约限制）。
- 文档已同步：`需求分析/REQ-001`、`详细设计/frpc/README.md`、`测试记录/*`、`代码检查/*`、`记忆/经验记忆.md`、`记忆/进度记忆.md`。
- 待用户确认（按用户“需要决策等明天再处理”保留）：浏览器人工交互验收（TC-FRPC-014），以及是否执行 `doc-kit flow close --task 1` 并将 TASK-001/REQ-001 状态改为「已完成」。

- 2026-12-23：用户实机使用发现代理名与 frps 已有代理重名导致端口未暴露，改名后正常；用户确认收尾，已完成 `doc_kit flow close --task 1` 并将 TASK-001/REQ-001 置为「已完成」。
- 2026-12-25：按用户要求把打包收紧为运行时白名单（`scripts/pack-app.sh` 改为 manifest/icon/ui/bin/server/扩展 `bin/frpc`/可选 `app-key.json`；`pack-arch.sh` 暂存目录不再复制 `README.md`），已同步文档与测试记录。
