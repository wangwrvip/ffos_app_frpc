package main

import (
	"fmt"
	"regexp"
	"strings"
)

// Status 是实例运行/连接状态，供 GET /api/instances/{id}/status 返回。
type Status struct {
	Running        bool   `json:"running"`                  // frpc 子进程是否存活
	Connected      bool   `json:"connected"`                // 日志是否显示已登录 frps 成功
	Level          string `json:"level"`                    // success / warning / offline / error
	Message        string `json:"message"`                  // 面向用户的状态文案
	LoadingSeconds int    `json:"loadingSeconds,omitempty"` // 进程启动加载窗口剩余秒数
}

// ansiEscapeRe 匹配 frpc 日志中的 ANSI 颜色控制码。
var ansiEscapeRe = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

// ClassifyLogStatus 从日志尾部解析连接状态，返回最近一次关键日志对应的状态。
func ClassifyLogStatus(logTail string) (bool, string) {
	clean := ansiEscapeRe.ReplaceAllString(logTail, "")
	connected := false
	message := ""
	for _, line := range strings.Split(clean, "\n") {
		l := strings.ToLower(strings.TrimSpace(line))
		if l == "" {
			continue
		}
		switch {
		case strings.Contains(l, "login to server success") ||
			strings.Contains(l, "hot reload preserved connected state"):
			connected = true
			message = "已连接"
		case strings.Contains(l, "token in login doesn't match token"):
			connected = false
			message = "秘钥不匹配"
		case strings.Contains(l, "login to server failed") || strings.Contains(l, "login failed"):
			connected = false
			message = "连接失败"
		case strings.Contains(l, "connection refused"):
			connected = false
			message = "服务器拒绝连接"
		case strings.Contains(l, "i/o timeout") || strings.Contains(l, "timeout"):
			connected = false
			message = "连接超时"
		case strings.Contains(l, "no such host"):
			connected = false
			message = "域名解析失败"
		case strings.Contains(l, "network is unreachable"):
			connected = false
			message = "网络不可达"
		case strings.Contains(l, "connect to server error"):
			connected = false
			message = "连接失败"
		case strings.Contains(l, "try to connect to server"):
			connected = false
			message = "连接中"
		}
	}
	return connected, message
}

// StatusFrom 综合实例启用状态、是否配置、进程运行态、加载窗口与日志尾部计算状态。
func StatusFrom(meta InstanceMeta, hasConfig, running bool, loadingSeconds int, logTail string) Status {
	if !meta.Enabled {
		return Status{Level: "offline", Message: "已禁用"}
	}
	if !hasConfig {
		return Status{Level: "offline", Message: "未配置"}
	}
	if loadingSeconds > 0 {
		return Status{
			Running:        running,
			Connected:      false,
			Level:          "warning",
			Message:        fmt.Sprintf("进程加载中，预计还需 %d 秒", loadingSeconds),
			LoadingSeconds: loadingSeconds,
		}
	}
	if !running {
		// 进程已退出时保留日志中的最近失败原因，便于在顶部状态提示连接失败。
		_, failure := ClassifyLogStatus(logTail)
		if failure != "" && failure != "已连接" && failure != "连接中" {
			return Status{Level: "offline", Message: failure}
		}
		return Status{Level: "offline", Message: "未运行"}
	}
	connected, message := ClassifyLogStatus(logTail)
	if connected {
		return Status{Running: true, Connected: true, Level: "success", Message: message}
	}
	if message == "" {
		message = "运行中"
	}
	return Status{Running: true, Connected: false, Level: "warning", Message: message}
}
