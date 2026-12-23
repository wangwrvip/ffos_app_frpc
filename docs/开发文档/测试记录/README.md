# 测试记录

本目录记录测试过程与结果，按「过程、用例、问题、结论」分开保存，便于回溯与复现。

## 记录文件表

| 文件 | 说明 |
| --- | --- |
| [测试日志](测试日志.md) | 按时间顺序记录每次测试的操作与观察（核心记录）。 |
| [用例执行记录](用例执行记录.md) | 按用例编号记录执行矩阵与结论。 |
| [缺陷与异常](缺陷与异常.md) | 记录发现的问题：现象、复现、日志、定位与状态。 |
| [测试报告](测试报告.md) | 阶段性或总体测试报告与结论。 |

## 总体进展

按阶段汇总整体进度与关键结论，新阶段完成后追加一行，写明范围、状态与备注。

| 阶段 | 日期 | 范围 | 状态 | 备注 |
| --- | --- | --- | --- | --- |
| TASK-001 实现与测试 | 2026-12-22 | Go 后端（配置/存储/日志/状态/进程/管理器/API/真实 frpc 集成）、前端逻辑/页面/语言包、跨架构构建打包、ffos-app dev 冒烟 | 通过（浏览器人工交互待验收） | 详见[测试报告](测试报告.md)；无图形浏览器环境，TC-FRPC-014 仅完成静态与 HTTP/API 冒烟 |

## 环境信息

- 主机/系统：Linux 6.8.0-90-generic（x86_64，本机开发机）。
- Go：`go1.25.1 linux/amd64`（`go.mod` 声明 `go 1.22`），测试与构建均 `CGO_ENABLED=0`。
- Node.js：`v18.19.1`（`node --test ui/app_test.mjs`）。
- ffos CLI：`/home/wangwenrong/work/wangwrtest/ffos/build/ffos-app`（`validate`、`dev`）。
- frp：官方 `v0.71.1`，位于 `third_party/frp/v0.71.1/linux-{amd64,arm64}/`，下载后按官方 `frp_sha256_checksums.txt` 校验；集成测试使用本地 frpc/frps。
- 跨架构验证：`file` 核对 ELF 架构；`qemu-aarch64-static`（`/usr/bin/qemu-aarch64-static`）运行 arm64 `frpc` 与 `server` 冒烟。
- 未提供：图形浏览器 / Chromium / Playwright（因此未做浏览器点击级自动化，页面通过 Node 静态契约测试 + `ffos-app dev` HTTP/API 冒烟覆盖）。

## 测试入口

- 统一入口：`make test`（Go 全部测试，存在 `third_party/frp/v0.71.1/linux-<GOARCH>/{frpc,frps}` 时自动注入 `FRPC_TEST_BIN`/`FRPS_TEST_BIN`；随后 `node --test ui/app_test.mjs`）。
- 分项命令：`CGO_ENABLED=0 go test ./...`、`node --test ui/app_test.mjs`、`go vet ./...`、`gofmt -l server`、`bash -n scripts/*.sh`。
- 构建/打包：`make build`、`make pack`、`make build-linux-amd64`、`make build-linux-arm64`、`make pack-linux-amd64`、`make pack-linux-arm64`。
- 契约/冒烟：`ffos-app validate .`、`ffos-app dev . --listen 127.0.0.1:18090 --user dev --role admin --no-browser` + curl。
- 日志与证据：本目录 `测试日志.md`、`用例执行记录.md`、`测试报告.md`；执行命令完整输出见当轮终端记录与 `docs/开发文档/测试记录/` 中的结论摘要（项目非 git 仓库，未附二进制包）。
