# ffos_frpc 测试设计

更新日期：2026-12-22

## 分层与目录

测试分三层，各自有固定目录：

- 单元测试：`server/`（Go 单元测试、`httptest` API 测试）与 `ui/app_test.mjs`（前端纯函数测试）。
- 集成测试：`server/` 内使用 fake frpc 的进程/API 集成测试，以及可选的真实 `frpc/frps` 冒烟。
- 上板测试：通过 `ffos-app dev` 在本地/目标环境执行页面与接口冒烟，记录到 `测试记录/`。

## 编写顺序

先写单元测试锁定函数行为，再补集成测试覆盖模块协作，最后按风险排定上板测试；每层先写失败用例，再写实现。

## 模块索引

用例文档按模块一份，放在 `用例/<模块>.md`；表格里的「用例文档」列填这个路径。

| 模块 | 用例文档 | 状态 |
| --- | --- | --- |
| frpc | [用例/frpc.md](用例/frpc.md) | 已完成（TC-FRPC-014 浏览器人工交互待验收） |

新增模块时按下面的写法补一行：

```text
| <模块名> | <用例文档路径> | <状态> |
```

## 通过准则

- Go：`make test`（`CGO_ENABLED=0 go test ./...`）全部通过；`go vet ./...` 无问题；
  有真实 `frpc/frps` 时运行集成冒烟。
- 前端：`node --test ui/app_test.mjs` 全部通过（无 Node 时跳过）。
- 打包：`make pack` 与 `ffos-app validate .` 通过，产物架构与内容检查通过。
- 文档：`python3 tools/doc_kit/doc_lint.py` 0 error / 0 warning。

## 执行入口

统一入口为 `make test`（Go 测试 + 可选 Node 测试）；真实 frpc 集成测试由
`FRPC_TEST_BIN`/`FRPS_TEST_BIN` 环境变量启用；执行结果记录到 `测试记录/测试日志.md`。
