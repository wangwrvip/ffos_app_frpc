# frpc 测试用例

| 属性 | 值 |
| --- | --- |
| 模块 | frpc |
| 关联设计 | 详细设计/frpc/README.md |
| 更新日期 | 2026-12-22 |

## 用例清单

| 编号 | 关联需求 | 前置条件 | 步骤 | 预期 | 自动化 |
| --- | --- | --- | --- | --- | --- |
| TC-FRPC-001 | REQ-001 | 空配置/数据目录 | 1. 初始化 Manager 2. 列出实例 3. 新建 `office`、重名再建、非法名再建 4. 重命名显示名 5. 禁用/启用 | 首次启动自动创建 `default`；`office` 创建成功；重复 id 与非法 id 报错；重命名只改显示名；启停状态正确写入 `meta.json` | `server/store_test.go` `TestInstanceLifecycle` |
| TC-FRPC-002 | REQ-001 | 空目录 | 1. 读取默认配置 2. 写入各代理类型并 `EncodeTOML` 3. 再 `DecodeTOML` 比对 | 默认 server/transport/log 字段正确；六类代理字段映射与往返一致；固定 `webServer`/`loginFailExit` 写入 | `server/config_test.go` `TestConfigRoundTrip` |
| TC-FRPC-003 | REQ-001 | 存在旧 `frpc.toml` | 1. 提交非法结构化配置 2. 提交非法原文 3. 原文含高级字段（如 `user`/`metadatas`）时提交结构化保存 4. 原文修改 `webServer.port`/`loginFailExit`/`log.to` 5. 对比文件与进程 | 校验失败返回 `CONFIG_INVALID`/`VERIFY_FAILED`；结构化保存遇高级字段返回 `CONFIG_HAS_ADVANCED_FIELDS` 且不丢字段；管理字段被修改时拒绝并说明；旧配置与进程状态不变 | `server/config_test.go`、`server/manager_test.go` |
| TC-FRPC-004 | REQ-001 | 实例已存在 | 对代理名空/重复/中文、端口 0/65536、HTTP(S) 无域名、带宽单位 `1kb`/`1GB`/`1MB` 逐个提交 | 非法输入被拒绝并返回对应错误；合法输入通过 | `server/config_test.go` `TestProxyValidation`、`ui/app_test.mjs` |
| TC-FRPC-005 | REQ-001 | fake frpc 二进制 | 1. 启用实例启动 2. 停止 3. 重启 4. `reload` 成功 5. `reload` 失败回退重启 6. 启动失败回滚旧配置 7. 占用 `meta.webPort` 后启动 8. 占满端口范围 | 进程与 pid 文件正确维护；reload 成功走热重载；失败回退重启；启动失败恢复旧配置并重启旧配置；端口冲突自动改用空闲端口并同步 `meta.json` 与 `frpc.toml`；无空闲端口只让该实例启动失败 | `server/manager_test.go` `TestProcessLifecycle`、`TestApplyRollback`、`TestAdminPortAllocation` |
| TC-FRPC-006 | REQ-001 | fake frpc + httptest | 依次请求实例、配置、原文、日志、状态、重启/重载 API；构造不存在实例、删除 default、忙操作 | 响应结构与状态码符合接口定义；错误码正确；`default` 不可删除；忙时返回 `INSTANCE_BUSY` | `server/api_test.go` `TestAPIEndpoints` |
| TC-FRPC-007 | REQ-001 | 实例日志超过 500 行 | 1. `GET logs` 2. `DELETE logs` 3. `PUT log-config` 保存级别/天数 | 只返回最近 500 行；清空后为空；`log.level`/`log.maxDays` 被正确替换或插入且保留其余原文 | `server/logs_test.go` `TestLogsAndLogConfig` |
| TC-FRPC-008 | REQ-001 | 静态前端目录 | 1. 请求 `/` 与相对资源 2. 请求不存在 API 3. 校验页面不引用外网 | 首页与静态资源 200；资源均为相对路径；无 CDN/外链依赖；API 404 返回 JSON 错误信封 | `server/api_test.go` `TestStaticServing`、`scripts/pack-app.sh` 检查 |
| TC-FRPC-009 | REQ-001 | Node 可用 | 运行 `node --test ui/app_test.mjs` | 带宽/端口/代理校验、配置 payload 构造、图标/域名展示、i18n 文案键完整性测试通过 | `ui/app_test.mjs` |
| TC-FRPC-010 | REQ-001 | 下载 frpc/frps v0.71.1（可选环境变量指定二进制） | 启动本地 frps → 通过 API 创建/启动实例与 tcp/http 代理 → 触发 reload → 改坏配置再保存 | 登录成功、代理运行、`frpc status` 可见 running；reload 成功；坏配置被拦截并保持旧配置 | `server/integration_test.go` `TestRealFrpcIntegration`（无二进制时跳过） |
| TC-FRPC-011 | REQ-001 | 已构建产物 | 1. `make build`、`make pack` 2. `make build-linux-amd64`/`arm64` 与对应 pack 3. `ffos-app validate .` 4. `tar -tzf` 及 `file` 检查 | `.opkg` 含 `manifest.json`、`icon.svg`、`ui/`、`bin/server`、`bin/frpc`；server 与 frpc 架构匹配；validate 通过 | `scripts/pack-test.sh`（或 Makefile 验证命令）+ 手工命令 |
| TC-FRPC-012 | REQ-001 | 实例已保存 | 1. 检查 `frpc.toml`/`meta.json` 权限 2. 在配置含 token 与代理密码时执行启动/保存/读日志 | 配置文件权限 0600；日志不包含 `auth.token` 与代理密码；服务仅监听注入 socket/127.0.0.1 | `server/api_test.go`、`server/manager_test.go` + 静态检查 |
| TC-FRPC-013 | REQ-001 | 多实例 | 1. 创建两个启用实例并启动 2. 模拟服务重启 3. 写入陈旧 pid 再启动 | 两实例端口/日志独立；启动时恢复启用实例；陈旧 pid 被清理；退出时子进程全部停止 | `server/manager_test.go` `TestMultiInstanceAndRestart` |
| TC-FRPC-014 | REQ-001 | `ffos-app dev` 可用 | 浏览器打开 `/apps/com.ffos.frpc/`，逐页签操作：切换/新建/重命名/禁用/删除实例，添加六类代理，编辑/删除/Ping，完整编辑保存，清空日志，切换主题与语言 | 界面行为符合设计；错误提示可读；刷新后状态保持；中英文与明暗主题切换生效 | 手工验收（记录到测试日志） |

## 维护规则

- 每个模块一份，TC 编号在本文件内递增；跨模块用例放主模块并注明。
- 关联需求写 `REQ-xxx`；纯重构 / 杂务写 `—`。
- 「自动化」写具体测试文件与用例名，便于在用例执行记录里回填结果。
