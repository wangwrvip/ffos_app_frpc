# server/ + ui/ + scripts/ 模块代码检查

检查日期：2026-12-22
检查依据：`docs/开发文档/代码检查/index.md`、`docs/开发文档/规范/代码规范.md`
检查文件：`server/*.go`（不含 `*_test.go`，测试代码另外核对）、`ui/index.html`、`ui/styles.css`、`ui/app.js`、`ui/logic.js`、`ui/locales/*.json`、`scripts/*.sh`、`Makefile`、`manifest.json`

## 状态日志

| 日期 | 状态 | 说明 |
| --- | --- | --- |
| 2026-12-22 | 已完成 | 首轮 G1–G8 通读 + 静态/自动化检查 + 独立评审；发现并修复中 14 项、低 10 项（其中 1 项按宿主契约接受限制），无未决问题 |

## 检查范围

- Go 服务端：`server/errors.go`、`config.go`、`store.go`、`logs.go`、`status.go`、`process.go`、`manager.go`、`api.go`、`main.go`。
- 前端：`ui/index.html`、`ui/styles.css`、`ui/app.js`、`ui/logic.js`、`ui/locales/zh-CN.json`、`ui/locales/en-US.json`、`ui/app_test.mjs`、`ui/package.json`。
- 构建/打包：`scripts/fetch-frpc.sh`、`scripts/pack-app.sh`、`scripts/pack-arch.sh`、`Makefile`、`manifest.json`。
- 行为边界：配置解析/编码/校验与高级字段保护、表写法 TOML 补丁、实例生命周期与文件权限、进程启动/停止/热重载/重启/回滚与 pid、管理端口分配、日志截断/状态分类/脱敏、HTTP API 与静态托管、监听地址约束、前端相对路径/Host Bridge/主题/语言/代理表单校验/Ping。
- 不覆盖：ffos 网关与 `ffos-app` CLI 本体、官方 frpc/frps 二进制源码、真实 ffos 桌面壳浏览器渲染兼容性（仅静态契约与 HTTP 冒烟）。

## 检查方法

1. 按 `代码检查/index.md` G1–G8 逐文件通读代码，核对设计文档 `详细设计/frpc/README.md` 与需求 `REQ-001` 的约束。
2. 静态工具：`go vet ./...`（无输出）、`gofmt -l server`（无输出）、`bash -n scripts/*.sh`（通过）、`node --check ui/app.js ui/logic.js`（通过）、`grep` 核对 `net.Listen`/`exec.Command`/`os.OpenFile` 调用点与仅回环/socket 监听。
3. 自动化：`make test`（35 个 Go 顶层测试，含真实 frpc/frps 集成；Node 8/8）、`CGO_ENABLED=1 go test -race` 关键并发测试（进程/回滚/多实例/API/日志/并发创建/损坏 meta 关闭/启动失败状态）通过。
4. 构建与打包：`make build/pack`、`make build-linux-{amd64,arm64}`、`make pack-linux-{amd64,arm64}`、`file`、`tar -tzf`、`ffos-app validate .`、qemu-user arm64 冒烟、`ffos-app dev` 网关/API 流程冒烟。
5. 独立评审子代理（只读，G1–G8 + 安全性/契约视角）核对代码与设计；提出的发现均经复核，按 TDD 先写失败测试再修复并回归。

## 当前结论

- 独立评审后共记录 24 项：中 14 项、低 10 项；已修复 23 项，1 项（Host Bridge origin 校验）按宿主契约说明保留可接受限制（已加来源窗口与 `appId` 校验）。
- 无未决代码问题；待用户确认的仅为浏览器人工交互验收（TC-FRPC-014）与收尾操作，不属于代码缺陷。

## 高

无。

## 中

### TASK001-01 启用失败时未回退禁用状态（中）【已修复（2026-12-22）】

- 位置：`server/manager.go`，`Manager.UpdateInstance`。
- 现象：禁用实例 PATCH `enabled=true` 时先持久化 `meta.Enabled=true`，随后 `startProcessLocked` 失败仍保持启用，与设计“verify 失败保持禁用状态”不符。
- 影响：启用失败后状态不一致，重启服务会反复尝试启动该实例。
- 建议：失败时把 `meta.Enabled` 写回 false 再返回错误。
- 用户决策：按设计自动修正（2026-12-22）。
- 修复与验证：`UpdateInstance` 失败路径回退禁用并保留原始错误码；新增 `TestEnableFailureRevertsDisabled` 先 RED 后 GREEN。

### TASK001-02 保存配置先覆盖正式文件与备份再校验（中）【已修复（2026-12-22）】

- 位置：`server/manager.go`，`Manager.saveAndApplyLocked`；`server/process.go` 新增 `verifyRawConfig`。
- 现象：原流程先覆盖 `frpc.toml.bak` 与 `frpc.toml` 再 `frpc verify`，校验失败会污染备份，且校验期间可能读到未校验配置，不符合设计“临时文件 verify 成功后再备份/替换”。
- 影响：校验失败后失去上一版有效备份；并发读取可能短暂看到非法配置。
- 建议：先在实例配置目录写 0600 临时 TOML 并 verify，成功后删除临时文件，再备份与原子写入。
- 用户决策：按设计自动修正（2026-12-22）。
- 修复与验证：新增 `verifyRawConfig`，调整 `saveAndApplyLocked`；新增 `TestVerifyFailureKeepsBackup` 先 RED 后 GREEN。

### TASK001-06 TOML `[webServer]`/`[log]` 表写法补丁产生重复键（中）【已修复（2026-12-22）】

- 位置：`server/config.go`，`PatchManagedFields`、`PatchLogConfig`，原 `replaceOrInsertLine`。
- 现象：原文使用 `[webServer]`/`[log]` 表写法时，补丁仍在首个表头前插入 `webServer.addr/port`、`log.level/maxDays` 点号键；BurntSushi 解析报告键已定义，导致启动/保存日志配置失败。
- 影响：合法 TOML 表写法无法保存/启动，破坏原文编辑“保留格式”的契约。
- 建议：先判断表头存在，在表内替换/追加同名键值；否则沿用顶层点号键写法。
- 用户决策：按设计自动修正（2026-12-22）。
- 修复与验证：新增 `hasTableHeader`、`patchTableKey`；`TestPatchManagedFieldsTableSyntax` 先 RED 后 GREEN；真实集成测试回归通过。

### TASK001-07 状态分类遗漏通用登录失败、非运行失败原因与 error 级别（中）【已修复（2026-12-22）】

- 位置：`server/status.go`，`ClassifyLogStatus`、`StatusFrom`；`server/manager.go`，`Status`、`startProcessLocked`。
- 现象：先成功后出现 `login to server failed` 仍保留“已连接”；非运行态只显示“未运行”；`error` 级别从不产生；状态只读最近 100 行且加载秒数固定为 1。
- 影响：状态徽标可能误报已连接，用户丢失失败原因，AC-7 状态契约不完整。
- 建议：增加通用登录失败分支重置连接态；非运行态保留最近失败原因；运行时记录最近启动/校验错误并在 `Status` 返回 `error`；扩大日志尾部窗口。
- 用户决策：自动修正部分（2026-12-22）：已支持 error 级别、通用失败与 500 行窗口；加载窗口只有 0.8 秒，状态返回 1 秒近似值保持可接受。
- 修复与验证：`TestClassifyLogStatusGeneralLoginFailure`、`TestStatusFromFailedWhenNotRunning`、`TestStatusReportsStartError` 先 RED 后 GREEN；`TestClassifyLogStatus`/`TestStatusFrom` 回归通过。

### TASK001-08 前端代理弹窗/删除在 `canOperate()` 失败前已修改本地状态（中）【已修复（2026-12-22）】

- 位置：`ui/app.js`，`confirmProxyModal`、`requestDeleteProxy`、`saveConfig`。
- 现象：新增/编辑/删除代理先修改 `state.proxies` 再调用 `saveConfig`；若因 `busy`/加载窗口被拒，本地数组已被 push/splice，产生幽灵代理或重复名称。
- 影响：未提交的代理变更进入后续请求，可能覆盖配置或阻塞添加。
- 建议：不预先修改共享状态，构造 `nextProxies` 副本传给 `saveConfig`，后端成功后由 `reloadAfterChange` 统一刷新。
- 用户决策：自动修正（2026-12-22）。
- 修复与验证：`saveConfig` 支持 `proxiesOverride`；`confirmProxyModal` 与 `requestDeleteProxy` 改为提交副本；`node --check` 与 `ui/app_test.mjs` 8/8 通过。

### TASK001-09 HTTP(S) 代理同时含 `customDomains` 与 `subDomain` 时编辑丢失子域名（中）【已修复（2026-12-22）】

- 位置：`ui/app.js`，`openProxyModal`、`readProxyModalForm`、`closeProxyModal`。
- 现象：编辑同时含两种域名的代理时单选固定为自定义域名，保存时 `subDomain` 被清空。
- 影响：静默丢失已有配置。
- 建议：保存原始代理字段；当原配置同时含两者时，编辑保留未显示在单选另一侧的字段。
- 用户决策：自动修正（2026-12-22）。
- 修复与验证：增加 `state.modalOriginalProxy` 与 `originalHasBoth` 保留逻辑；`node --check`/前端测试通过；后端 `EncodeTOML` 继续支持同时写入两字段。

### TASK001-10 Ping 将不可达误报为低延迟且未校验域名（中）【已修复（2026-12-22）】

- 位置：`ui/app.js`，`pingProxy`；`ui/logic.js` 新增 `normalizePingHost`。
- 现象：`img.onerror` 与 `onload` 同样记录耗时，DNS 失败/拒绝连接会显示 1ms 左右延迟；实现为 Image GET 而非设计 HEAD，域名未规范化。
- 影响：Ping 结果不可信，无法区分可达与失败。
- 建议：使用 `fetch(url,{method:'HEAD',mode:'no-cors',signal})` + 3 秒 `AbortController` 超时，网络错误显示连接失败、超时显示超时；域名去除协议/路径并校验字符。
- 用户决策：自动修正（2026-12-22）。
- 修复与验证：`normalizePingHost` 测试先 RED 后 GREEN（`ui/app_test.mjs` 8/8）；Ping 注释同步更新。

### TASK001-11 并发创建实例/启动分配同一本地管理端口（中）【已修复（2026-12-22）】

- 位置：`server/manager.go`，`Manager.CreateInstance`、`startProcessLocked`；新增 `adminMu`。
- 现象：`CreateInstance` 与 `chooseAdminPort` 仅按元数据排除并探测后立即关闭 socket，并发创建/启动可选出同一端口；同 id 并发创建也可能互相覆盖。
- 影响：多实例管理端口冲突，frpc 管理接口不可用或启动失败。
- 建议：Manager 增加全局 `adminMu`，串行化端口分配、实例创建与启动。
- 用户决策：自动修正（2026-12-22）。
- 修复与验证：`TestConcurrentCreateInstancesUniquePorts` 先 RED（出现重复 17401）后 GREEN；race 检测通过。

### TASK001-12 `lockInstance` 在拿锁前读 meta 可能写回过期元数据（中）【已修复（2026-12-22）】

- 位置：`server/manager.go`，`Manager.lockInstance`。
- 现象：原实现先 `GetMeta` 再 `TryLock`；等待锁期间另一操作可能已更新 `meta.WebPort` 或删除实例，随后的整对象写回会用旧值覆盖。
- 影响：`meta.json` 与 `frpc.toml` 管理端口不一致。
- 建议：先 `TryLock`，成功后在锁内 `GetMeta`，失败时释放锁。
- 用户决策：自动修正（2026-12-22）。
- 修复与验证：调整 `lockInstance` 顺序；`TestAdminPortAllocation`、`TestMultiInstanceAndRestart`、race 测试通过。

### TASK001-13 `Close`/`StartAll` 吞掉实例列表错误，异常时可能泄漏 frpc 进程（中）【已修复（2026-12-22）】

- 位置：`server/manager.go`，`Close`、`StartAll`。
- 现象：`Close` 通过 `ListInstances` 获取实例，任一 `meta.json` 损坏导致列表失败时直接跳过，运行中的 frpc 与 LogWriter 不会停止；`StartAll` 也忽略列表读取错误。
- 影响：服务退出后残留 frpc 进程占用端口/连接。
- 建议：`Close` 直接遍历 `runtimes` 快照停止进程；`StartAll` 记录列表读取错误。
- 用户决策：自动修正（2026-12-22）。
- 修复与验证：`Close` 改为遍历运行时表；`TestCloseStopsProcessDespiteBadMeta` 先 RED 后 GREEN；`StartAll` 使用 `log.Printf` 记录错误。

### TASK001-14 启动失败回滚忽略恢复配置错误，可能误报“已回滚”（中）【已修复（2026-12-22）】

- 位置：`server/manager.go`，`saveAndApplyLocked`。
- 现象：新配置启动失败后 `_ = m.restoreConfig(...)` 忽略错误，仍继续用旧配置重启并可能返回“已自动回滚”。
- 影响：回滚失败时仍误报成功，可能运行错误配置。
- 建议：检查 `restoreConfig` 与 `stopProcessLocked` 错误；回滚失败时返回明确错误且不以错误配置继续启动。
- 用户决策：自动修正（2026-12-22）。
- 修复与验证：检查错误并返回“新配置应用失败…回滚旧配置失败”；停止失败时同样先恢复旧配置并返回错误；回滚测试与集成测试通过。

## 低

### TASK001-03 前端状态轮询间隔与需求不一致（低）【已修复（2026-12-22）】

- 位置：`ui/app.js`，`startTimers`。
- 现象/影响：原 2500ms，与需求“每 3 秒刷新”不一致。
- 建议/决策：调整为 3000ms（自动修正）。
- 验证：`node --check` 与 `ui/app_test.mjs` 通过。

### TASK001-04 语言切换后认证令牌按钮文案不同步（低）【已修复（2026-12-22）】

- 位置：`ui/app.js`，`applyI18n`。
- 现象/影响：令牌已显示时切换语言会把按钮重置为“显示”，与输入框状态不一致。
- 建议/决策：翻译后按 `authToken.type` 同步按钮文案（自动修正）。
- 验证：前端测试通过。

### TASK001-05 Host Bridge 接收窗口与 `appId` 校验不足（低）【已处理（2026-12-22），保留宿主 origin 契约限制】

- 位置：`ui/app.js`，`init` 的 `message` 监听。
- 现象/影响：同页其他窗口可伪造 `ffos:context` 修改语言/主题（不涉及敏感用户数据）。
- 建议/决策：iframe 中仅接受 `event.source === window.parent`；若消息带 `appId` 必须等于 `com.ffos.frpc`；`origin` 校验需要宿主提供可信 origin 或契约字段，当前按 ffos Host Bridge 契约不作强制（自动修正 + 限制说明）。
- 验证：静态契约测试通过。

### TASK001-15 空 `log.to` 被误判为高级字段（低）【已修复（2026-12-22）】

- 位置：`server/config.go`，`allowedLogKeys`、`HasAdvancedFields`。
- 现象/影响：`log.to = ""` 能通过 `ValidateRawManaged`，但结构化保存返回 `CONFIG_HAS_ADVANCED_FIELDS`，前后不一致。
- 建议/决策：允许 `log.to` 为空，非空仍视为高级字段提示原文编辑（自动修正）。
- 验证：`TestHasAdvancedFieldsEmptyLogTo` 先 RED 后 GREEN。

### TASK001-16 本地主题选择刷新后被宿主 context 覆盖（低）【已修复（2026-12-22）】

- 位置：`ui/app.js`，`init`。
- 现象/影响：读取到 localStorage 主题后未标记用户选择，宿主浅色 context 会覆盖本地深色选择。
- 建议/决策：读取到合法本地主题时设置 `userThemeChosen=true`（自动修正）。
- 验证：`node --check` 与前端测试通过。

### TASK001-18 代理保存成功提示覆盖 `appliedBy` 结果（低）【已修复（2026-12-22）】

- 位置：`ui/app.js`，`saveConfig`；`ui/locales/*.json`。
- 现象/影响：禁用实例或热重载回退重启时仍提示“热重载已触发”，与实际应用方式不符。
- 建议/决策：`disabled` 结果优先展示禁用提示；代理提示改为中性的“已应用”；自动修正。
- 验证：语言包键集合一致性测试与前端测试通过。

### TASK001-19 `loadAllData` 失败时保留上一个实例的表单值（低）【已修复（2026-12-22）】

- 位置：`ui/app.js`，`loadAllData`、`loadConfig`、`canOperate`、`renderHeader`。
- 现象/影响：切换实例后 `GET config` 失败时旧实例服务器地址/token 仍留在表单，存在误保存覆盖风险。
- 建议/决策：加载前清空表单并标记 `configLoaded=false`，成功后才允许保存，失败时提示（自动修正）。
- 验证：`node --check`/前端测试通过；`configNotLoaded` 文案已加入中英文语言包。

### TASK001-20 启用失败返回码被统一改写为 `FRPC_START_FAILED`（低）【已修复（2026-12-22）】

- 位置：`server/manager.go`，`UpdateInstance`。
- 现象/影响：二进制缺失/配置非法等原因被统一返回 `FRPC_START_FAILED`，无法区分。
- 建议/决策：保留底层 `ErrorCode(err)`，文案改为“实例启用失败，已保持禁用”（自动修正）。
- 验证：`TestEnableFailureRevertsDisabled` 回归通过。

### TASK001-21 `Restart`/`Reload` 成功消息误称“配置保存成功”（低）【已修复（2026-12-22）】

- 位置：`server/manager.go`，`Restart`、`Reload`。
- 现象/影响：直接重启/重载未保存配置却返回“配置保存成功”。
- 建议/决策：分别改为“服务已重启”“热重载已完成”（自动修正）。
- 验证：`TestProcessLifecycle` 回归通过。

### TASK001-22 日志写入器裁剪错误传播与并发追加不一致（低）【已修复（2026-12-22）】

- 位置：`server/logs.go`，`LogWriter.Write`；`server/manager.go`，`appendManagerLog`。
- 现象/影响：`trimLocked` 失败时向 `os/exec` 管道复制协程返回错误可能阻断子进程输出；管理日志另开 fd 绕过锁与裁剪逻辑。
- 建议/决策：裁剪失败记录日志并恢复追加句柄、不向管道返回错误；`appendManagerLog` 优先复用实例 `LogWriter`（持 `opMu`）；`TailLines` 保留 `newlines <= n` 的故意多读一块，用于跨块残缺行后仍能取满 n 行（自动修正 + 说明）。
- 验证：`TestLogWriterTrimAndTail`、`TestLogsAndLogConfig`、`TestAPIEndpoints` 回归通过。

### TASK001-23 `DeleteInstance` 删除目录顺序导致半删除（低）【已修复（2026-12-22）】

- 位置：`server/store.go`，`DeleteInstance`。
- 现象/影响：原顺序先删包含 `meta.json` 的配置目录，若数据目录删除失败，实例从列表消失但日志残留。
- 建议/决策：先删数据目录再删配置目录，失败时实例仍可重试（自动修正）。
- 验证：`TestInstanceLifecycle`、`TestAPIEndpoints` 回归通过。

### TASK001-24 简洁性、死代码与注释（低）【已修复（2026-12-22），保留两项可接受项】

- 位置：`server/manager.go`、`server/process.go`、`server/config.go`、`ui/app.js`。
- 现象：`UpdateInstance` 尾部冗余相同分支；未使用的 `configBackupPath`；Ping 注释与 HEAD 设计不一致；`decodeRaw` 两次解析与补丁正则重复编译。
- 影响：可读性与维护性略降，无功能影响。
- 建议/决策：删除冗余分支与未用函数、同步注释（已修正）；`decodeRaw` 双解析用于同时得到类型化结构与未知字段 map、补丁正则数量很少，保留并可接受（不修复，理由：收益低且改动面大）。
- 验证：`gofmt`/`go vet` 无输出；全部测试通过。

## 修复轮复检

- 修复 `TASK001-01/02/06/07/11/12/13/14/15/20/21/22/23` 后执行 `gofmt -w server`、`go vet ./...`、`gofmt -l server`，新增 9 个 Go 测试先 RED 后 GREEN；`make test` 全部 PASS（35 个 Go 顶层测试，含真实 `TestRealFrpcIntegration`；Node 8/8）。
- `CGO_ENABLED=1 go test -race ./server -run 'Test(ProcessLifecycle|ApplyRollback|MultiInstanceAndRestart|APIEndpoints|LogWriterTrimAndTail|EnableFailureRevertsDisabled|VerifyFailureKeepsBackup|ConcurrentCreateInstancesUniquePorts|CloseStopsProcessDespiteBadMeta|StatusReportsStartError)'` PASS。
- 修复前端 `TASK001-03/04/05/08/09/10/16/18/19/24` 后 `node --check ui/app.js ui/logic.js` 通过，`node --test ui/app_test.mjs` 8/8 PASS（新增 Ping 域名规范化测试先 RED 后 GREEN）。
- 重新执行 `make build && make pack`、`make build-linux-{amd64,arm64} && make pack-linux-{amd64,arm64}`、`ffos-app validate .`、暂存目录 validate、`file` 架构核对、qemu-user arm64 冒烟、`ffos-app dev` 页面/API 流程冒烟全部通过。
- 独立评审 Important 9 项、Minor 10 项全部逐项处理：修复 18 项（含 BUG 与安全/并发/日志健壮性），1 项保留宿主契约限制，1 组（双解析/正则编译）有理由不修复；无未决项。

## 已核实可接受（不列为问题）

- **Host Bridge origin**：项目无宿主 origin 配置注入，`postMessage` 发送使用 `'*'` 与模板契约一致；已限制来源窗口并校验存在的 `appId`；消息只影响语言/主题，不处理凭据，按契约接受。
- **`decodeRaw` 双解析与 `replaceOrInsertLine` 正则重复编译**：前者同时获得类型化配置与未知字段 map，后者每次保存调用次数很少；代码清晰度优先，接受。
- **`TailLines` 读取条件 `newlines <= n`**：故意多读一块，避免块边界落在残行中间时少返回一行；`TestLogWriterTrimAndTail` 覆盖尾部行数与最新行，接受。
- **Ping 对 404/同域可达的判定**：`no-cors` HEAD 仅能判断网络可达，无法读取状态码；可达即记录延迟、网络错误/超时显示失败，符合浏览器限制与 AC-5 行为，接受。
- **静态资源包含 `ui/package.json`、`ui/app_test.mjs`**：前者用于 Node 识别 ES Module，后者为测试；不引用外部依赖、不执行服务端逻辑，接受。
- **`make pack` 包含源码/测试/文档说明**：按 Task 1 计划排除开发/临时目录（`.git/.claude/.doc-kit/.superpowers`、`node_modules`、`dist`、`.ffos-dev`、`.tmp`、`build`、`third_party`、`tools`、`docs`、`*.opkg`）；`pack-linux-*` 暂存包仅含运行必需文件，无密钥泄漏，接受。
- **`apiHandler` 静态文件未设缓存头**：本地网关单页资源小，无性能问题，接受。

## 回归测试

- Go：`make test` → `CGO_ENABLED=0 go test ./...` PASS（35 个顶层 Go 测试，含 `TestRealFrpcIntegration` 真实 frpc/frps）；`go vet ./...`、`gofmt -l server` 干净；`go test -race` 关键并发测试 PASS。
- 前端：`node --check ui/app.js ui/logic.js` 通过；`node --test ui/app_test.mjs` 8/8 PASS。
- 构建/打包/契约：`make build`、`make pack`（`dist/com.ffos.frpc.opkg`）、`make build-linux-{amd64,arm64}`、`make pack-linux-{amd64,arm64}`、`ffos-app validate .`、qemu-user arm64 冒烟、`ffos-app dev` 页面/API 流程冒烟通过；`file` 核对 amd64 x86-64 / arm64 aarch64 静态 ELF。
- 文档：`python3 tools/doc_kit/doc_lint.py` 0 error / 0 warning；`python3 tools/doc_kit/doc_symbols.py` 通过（规则表为空）。

## 决策项汇总

编号 = TASK001-序号；状态取值：待决策 / 待用户复审 / 已修复（日期）/ 已处理 / 不修复（原因）。

| 问题编号 | 标题 | 严重度 | 状态 | 决策 / 说明 |
| --- | --- | --- | --- | --- |
| TASK001-01 | 启用失败时未回退禁用状态 | 中 | 已修复（2026-12-22） | 回退 `meta.Enabled=false`，保留错误码；`TestEnableFailureRevertsDisabled` |
| TASK001-02 | 保存配置先覆盖正式文件与备份再校验 | 中 | 已修复（2026-12-22） | `verifyRawConfig` 临时文件预校验；`TestVerifyFailureKeepsBackup` |
| TASK001-06 | TOML 表写法补丁产生重复键 | 中 | 已修复（2026-12-22） | `hasTableHeader`/`patchTableKey`；`TestPatchManagedFieldsTableSyntax` |
| TASK001-07 | 状态分类遗漏通用登录失败/error 级别 | 中 | 已修复（2026-12-22） | 通用失败、非运行失败原因、`lastErr`→`error`、尾部 500 行；3 个测试 |
| TASK001-08 | 前端代理变更在 canOperate 前改本地状态 | 中 | 已修复（2026-12-22） | 传 `nextProxies` 副本，不再预改 `state.proxies` |
| TASK001-09 | 同时含自定义域名与子域名编辑丢失子域名 | 中 | 已修复（2026-12-22） | 保留 `modalOriginalProxy` 中另一字段 |
| TASK001-10 | Ping 把不可达误报为延迟 | 中 | 已修复（2026-12-22） | HEAD + no-cors + AbortController；`normalizePingHost` 测试 |
| TASK001-11 | 并发创建/启动分配同一管理端口 | 中 | 已修复（2026-12-22） | 全局 `adminMu`；`TestConcurrentCreateInstancesUniquePorts` |
| TASK001-12 | lockInstance 读 meta 早于拿锁 | 中 | 已修复（2026-12-22） | 拿锁后再 `GetMeta`，失败释放锁 |
| TASK001-13 | Close/StartAll 吞列表错误可能泄漏进程 | 中 | 已修复（2026-12-22） | `Close` 遍历 runtimes；`TestCloseStopsProcessDespiteBadMeta` |
| TASK001-14 | 启动失败回滚忽略恢复配置错误 | 中 | 已修复（2026-12-22） | 检查 restore/stop 错误并明确返回 |
| TASK001-15 | 空 `log.to` 被误判高级字段 | 低 | 已修复（2026-12-22） | 允许空值，非空仍判高级；`TestHasAdvancedFieldsEmptyLogTo` |
| TASK001-03 | 状态轮询 2.5s 与需求 3s 不一致 | 低 | 已修复（2026-12-22） | 改为 3000ms |
| TASK001-04 | 语言切换后令牌按钮文案不同步 | 低 | 已修复（2026-12-22） | `applyI18n` 按输入框类型同步 |
| TASK001-05 | Host Bridge 来源与 appId 校验 | 低 | 已处理（2026-12-22） | 校验父窗口来源与存在时的 appId；origin 按宿主契约接受 |
| TASK001-16 | 本地主题刷新后被宿主覆盖 | 低 | 已修复（2026-12-22） | 读取本地主题时设置 `userThemeChosen` |
| TASK001-18 | 代理成功提示覆盖 appliedBy | 低 | 已修复（2026-12-22） | disabled 优先；提示改为“已应用” |
| TASK001-19 | 加载失败保留上一实例表单 | 低 | 已修复（2026-12-22） | 加载前清空并设 `configLoaded=false` 阻止保存 |
| TASK001-20 | 启用失败错误码被统一改写 | 低 | 已修复（2026-12-22） | 保留 `ErrorCode(err)` |
| TASK001-21 | Restart/Reload 成功消息误称保存成功 | 低 | 已修复（2026-12-22） | 改为“服务已重启”“热重载已完成” |
| TASK001-22 | 日志裁剪错误/并发追加/TailLines | 低 | 已修复（2026-12-22） | 裁剪失败记录并恢复句柄；复用 LogWriter；TailLines 保留多读一块 |
| TASK001-23 | DeleteInstance 目录删除顺序 | 低 | 已修复（2026-12-22） | 先删数据目录再删配置目录 |
| TASK001-24 | 死代码/冗余分支/注释/双解析 | 低 | 已修复（2026-12-22） | 删除死代码与冗余分支、同步注释；双解析与正则编译有理由保留 |
