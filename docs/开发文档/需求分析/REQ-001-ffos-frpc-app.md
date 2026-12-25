# REQ-001：ffos frpc 客户端应用

| 属性 | 值 |
| --- | --- |
| 需求编号 | REQ-001 |
| 状态 | 已完成 |
| 涉及模块 | 详细设计/frpc/README.md |
| 关联任务 | TASK-001 |

## 背景

ffos 应用生态需要内网穿透客户端能力。飞牛 fnOS 自带的第三方 `frpc` 应用提供了桌面 Web 配置界面：
支持配置 frps 服务器与 TCP/UDP/HTTP/HTTPS/STCP/XTCP 六类代理、查看代理列表与连接状态、编辑原始
TOML 配置、查看/清空日志、多实例配置管理，并在保存配置时执行 `frpc verify` 校验与失败回滚。

当前 `ffos_frpc` 工程仍是 ffos 独立应用模板（`com.example.app` 示例代码）。用户要求实现一个
完整的 ffos frpc 应用，配置界面参考飞牛上的 frpc 应用，让用户在 ffos 桌面中通过浏览器完成
frpc 客户端的安装后配置、运行管理与排障。

## 目标

- 交付可安装的 `.opkg` 应用 `com.ffos.frpc`（显示名 `frpc`，版本 `0.1.0`）：
  Go 服务端 + 原生静态前端 + 官方 `frpc` v0.71.1 二进制（linux amd64/arm64 随包分发）。
- 功能对齐飞牛参考应用：
  - 多配置实例管理：`default` 自动创建且不可删除，支持新建、重命名显示名、启用/禁用、删除、切换；
  - 服务器配置：服务器地址/端口、协议（TCP/QUIC/KCP/WebSocket/WSS）、认证令牌、STUN 服务器、
    线路协议 v1/v2、tcpMux、心跳间隔/超时、TCP Mux 保活间隔等；
  - 代理管理：TCP/UDP/HTTP/HTTPS/STCP/XTCP 六类代理的添加、编辑、删除、列表展示与 Ping；
  - 配置文件：原始 TOML 预览与完整编辑（尽量保留注释），保存经 `frpc verify` 校验；
  - 日志与状态：查看最新 500 行日志、清空日志、保存日志级别与保留天数；每 3 秒刷新连接状态；
  - 应用配置：保存后支持热重载（`frpc reload`）或重启，失败自动回滚到上一版配置。
- 符合 ffos 应用契约（`schemaVersion: 1`）：服务只监听注入的 Unix socket 或 `127.0.0.1:$FFOS_APP_PORT`，
  页面与接口位于 `/apps/com.ffos.frpc/` 子路径，配置写 `FFOS_APP_CONFIG_DIR`，数据与日志写
  `FFOS_APP_DATA_DIR`，页面使用相对路径并接入 Host Bridge。
- 界面提供简体中文与英文（跟随 `ffos:context.locale`，默认中文），适配桌面明暗主题。
- 构建支持 linux amd64 与 linux arm64，`make test/build/pack` 可用，`ffos-app validate .` 通过。

## 范围

- 包含：
  - `server/`：Go HTTP 服务、配置模型与 TOML 编解码（`github.com/BurntSushi/toml`）、实例仓库、
    frpc 子进程管理（校验/启动/停止/热重载/重启/失败回滚/管理端口分配/日志采集与截断）、
    HTTP API、静态资源托管与优雅退出；
  - `ui/`：原生 HTML/CSS/JS 单页配置界面（无 node 构建链）、中英文语言包、Host Bridge 集成、
    明暗主题与响应式布局；
  - 构建与打包：`MANIFEST` 标识更新为 `com.ffos.frpc`/`frpc`，`Makefile` 支持本机与
    linux amd64/arm64 构建/打包，`scripts/fetch-frpc.sh` 下载并校验官方 frpc v0.71.1，
    `scripts/pack-app.sh` 只打包运行时白名单（`manifest.json`、`icon.svg`、`ui/`、`bin/server`、扩展 `bin/frpc`、可选 `app-key.json`）并拒绝占位/缺失二进制；
  - 测试：Go 单元/集成测试（配置、实例、进程管理、API、日志、安全）、前端脚本测试（Node）、
    真实 frpc/frps 本地冒烟（可选，依赖二进制）、打包与 `ffos-app dev` 验证；
  - 文档：需求卡、模块详细设计、测试设计与用例、实施计划、代码审核、测试记录与 README。
- 不包含：
  - 修改 ffos 核心、统一网关、桌面壳或 `manifest.schema.json`；
  - 实现 frps 服务端或自研 frp 协议；
  - 公网地址监听、root 特权运行、绑定特权端口；
  - 预置 `app-key.json` 或平台私钥（由平台方签发后放入工程根）；
  - 飞牛参考应用的全部 10 种语言翻译（本期只做简体中文 + 英文）；
  - 多用户权限隔离、远程管理、配置云同步与操作审计。

## 机型与运行假设

- 运行平台：Linux（ffos 桌面应用运行环境），支持 amd64 与 arm64。
- 服务以专用非特权用户运行；frpc 作为其子进程，只负责出站连接 frps 与监听 `127.0.0.1` 本地管理端口。
- 应用配置文件与日志保存在 ffos 注入的配置/数据目录，不写入安装目录。
- frpc 版本固定为官方 `0.71.1`（与飞牛参考应用一致），二进制随应用包分发并附 Apache-2.0 LICENSE。

## 验收标准

| 编号 | 验收项 | 判定方式 |
| --- | --- | --- |
| AC-1 | 工程可独立构建与打包：`make test`、`make build`、`make pack`（及 amd64/arm64 目标）通过，`.opkg` 含 `manifest.json`、`icon.svg`、`ui/`、`bin/server`、`bin/frpc`，`ffos-app validate .` 通过 | 命令验证与 `tar -tzf` 检查 |
| AC-2 | 服务按 ffos 契约运行：只监听 `FFOS_APP_SOCKET` 或 `127.0.0.1:$FFOS_APP_PORT`；经 `/apps/com.ffos.frpc/` 加载页面与 `api/...` 接口；页面不依赖外网/CDN；Host Bridge 设置标题并读取上下文 | `ffos-app dev` 冒烟、Go API 测试、手工检查 |
| AC-3 | 多实例管理：`default` 自动创建且不可删除；可新建（仅英文/数字/`-`/`_`，唯一）、重命名显示名、启用/禁用、删除、切换；每个实例独立 `frpc.toml` 与 `meta.json`；启用实例随服务启动 | Go 单元测试 + 手工验证 |
| AC-4 | 服务器配置完整可读写：地址/端口/协议（TCP/QUIC/KCP/WebSocket/WSS）/token/STUN/线路协议 v1·v2/tcpMux/心跳参数生成正确 `frpc.toml`；保存执行 `frpc verify`，失败不覆盖旧配置并提示 | Go 单元测试 + 真实 frpc 验证 |
| AC-5 | 代理管理：TCP/UDP/HTTP/HTTPS/STCP/XTCP 可添加/编辑/删除；校名称唯一非空、端口范围、HTTP(S) 域名/子域名、带宽单位 KB/MB；代理列表展示完整；Ping 对自定义域名显示延迟，无域名显示不可测 | 前端/Go 测试 + 手工验证 |
| AC-6 | 原始配置编辑：配置文件页签展示原始 TOML，完整编辑保存后先校验再应用；校验失败回滚旧配置；校验成功按热重载/重启策略生效 | Go 单元测试 + 真实 frpc 验证 |
| AC-7 | 日志与状态：日志页签显示最新 500 行、支持清空、可保存 `log.level`/`log.maxDays`；状态每 3 秒刷新，显示运行中/已连接/未连接/已禁用/连接错误提示 | Go/前端测试 + 手工验证 |
| AC-8 | 进程生命周期：保存/重启/禁用/删除/服务退出时正确停止子进程；启动时恢复启用实例并清理陈旧 pid；本地管理端口自动分配且冲突避让，仅绑定 `127.0.0.1` | Go 集成测试（fake frpc）+ 真实 frpc 冒烟 |
| AC-9 | 安全与契约：配置文件权限 0600；日志不输出 `auth.token`/代理密码；不引用 ffos 内部 Go 包；不向程序目录写运行数据；不预置平台私钥 | 静态检查 + Go 测试 |
| AC-10 | 文档与质量：需求/设计/用例/测试记录/审核/计划齐全；`python3 tools/doc_kit/doc_lint.py` 0 error / 0 warning；`go vet ./...`、`gofmt -l`、`make test` 通过 | 命令与文档自检 |

## 变更记录

| 日期 | 变更内容 | 原因 |
| --- | --- | --- |
| 2026-12-22 | 新建需求卡：ffos frpc 客户端应用完整版（full 档位） | 用户要求实现完整 ffos frpc 应用，参考飞牛 frpc 配置界面，确认方案 A 与关键决策 |
