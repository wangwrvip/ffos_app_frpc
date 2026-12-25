# 更新说明

## 0.1.0（2026-12-22）

首个可安装版本（`com.ffos.frpc`，显示名 `frpc`）：

- 新增 Go 后端：实例配置/TOML 编解码与校验、实例仓库、frpc 进程管理（verify/启动/停止/热重载/重启/失败回滚/管理端口分配）、日志采集与截断、连接状态分类、HTTP API 与静态资源托管。
- 新增原生前端界面：顶部实例切换/新建/重命名/启停/删除与连接状态；服务器、添加代理、代理列表、配置文件、日志五个页签；TCP/UDP/HTTP/HTTPS/STCP/XTCP 六类代理弹窗；Ping 延迟；完整 TOML 编辑；中英文切换与明暗主题；Host Bridge（`ffos:context`、`ffos:window.setTitle`）。
- 新增构建与打包：`make fetch-frpc` 下载并 SHA256 校验官方 frp v0.71.1（linux amd64/arm64）；隔离目录交叉构建 `build/linux-<arch>/` 与对应 `.opkg`；打包只含运行时白名单（`manifest.json`/`icon.svg`/`ui/`/`bin/server`/`bin/frpc`/可选 `app-key.json`）并校验必需二进制；源码、文档、脚本与开发/临时目录不入包。
- 随包分发官方 `frpc` v0.71.1（Apache-2.0），配置与日志写入 ffos 注入的数据/配置目录，配置文件权限 0600。
- 新增测试：Go 单元/API/集成测试（含真实 frpc/frps 冒烟）、Node 前端逻辑与页面静态契约测试、跨架构产物与 `ffos-app dev` 冒烟验证。
- 在应用根引入平台方签发的 `app-key.json`（`appId=com.ffos.frpc`、`appName=frpc`）。
