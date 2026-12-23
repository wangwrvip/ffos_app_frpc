package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLogWriterTrimAndTail(t *testing.T) {
	path := filepath.Join(t.TempDir(), "frpc.log")
	w, err := NewLogWriter(path, 200)
	if err != nil {
		t.Fatalf("NewLogWriter: %v", err)
	}
	defer w.Close()
	for i := 0; i < 100; i++ {
		if _, err := fmt.Fprintf(w, "line-%03d\n", i); err != nil {
			t.Fatalf("write %d: %v", i, err)
		}
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() > 200 {
		t.Fatalf("log size = %d, want <= 200", info.Size())
	}
	tail, err := w.TailLines(5)
	if err != nil {
		t.Fatalf("TailLines: %v", err)
	}
	if !strings.Contains(tail, "line-099") {
		t.Fatalf("tail missing latest line: %q", tail)
	}
	if got := len(strings.Split(strings.TrimSpace(tail), "\n")); got > 5 {
		t.Fatalf("tail returned %d lines, want <= 5: %q", got, tail)
	}
	if err := w.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	tail, err = w.TailLines(5)
	if err != nil {
		t.Fatal(err)
	}
	if tail != "" {
		t.Fatalf("tail after clear = %q, want empty", tail)
	}
}

func TestClassifyLogStatus(t *testing.T) {
	cases := []struct {
		name      string
		log       string
		connected bool
		message   string
	}{
		{"success with ansi", "\x1b[0m\x1b[1;34m2026-12-22 [I] login to server success, get run id [abc]\x1b[0m\n", true, "已连接"},
		{"refused", "login to server success\ndial tcp 1.2.3.4:7000: connect: connection refused\n", false, "服务器拒绝连接"},
		{"timeout", "dial tcp 1.2.3.4:7000: i/o timeout\n", false, "连接超时"},
		{"dns", "dial tcp: lookup bad.host: no such host\n", false, "域名解析失败"},
		{"unreachable", "dial tcp 1.2.3.4:7000: connect: network is unreachable\n", false, "网络不可达"},
		{"token mismatch", "login to server failed: token in login doesn't match token\n", false, "秘钥不匹配"},
		{"connecting", "try to connect to server...\n", false, "连接中"},
		{"empty", "", false, ""},
	}
	for _, tc := range cases {
		connected, message := ClassifyLogStatus(tc.log)
		if connected != tc.connected || message != tc.message {
			t.Errorf("%s: got (%v, %q), want (%v, %q)", tc.name, connected, message, tc.connected, tc.message)
		}
	}
}

func TestStatusFrom(t *testing.T) {
	meta := InstanceMeta{ID: "default", Enabled: false}
	st := StatusFrom(meta, true, false, 0, "")
	if st.Level != "offline" || st.Message != "已禁用" || st.Running {
		t.Fatalf("disabled status = %+v", st)
	}

	meta.Enabled = true
	st = StatusFrom(meta, false, false, 0, "")
	if st.Level != "offline" || st.Message != "未配置" {
		t.Fatalf("unconfigured status = %+v", st)
	}

	st = StatusFrom(meta, true, false, 0, "")
	if st.Level != "offline" || st.Message != "未运行" {
		t.Fatalf("stopped status = %+v", st)
	}

	st = StatusFrom(meta, true, true, 0, "try to connect to server...\n")
	if st.Level != "warning" || !st.Running || st.Connected {
		t.Fatalf("connecting status = %+v", st)
	}

	st = StatusFrom(meta, true, true, 0, "login to server success\n")
	if st.Level != "success" || !st.Running || !st.Connected || st.Message != "已连接" {
		t.Fatalf("connected status = %+v", st)
	}

	st = StatusFrom(meta, true, true, 3, "")
	if st.Level != "warning" || !strings.Contains(st.Message, "进程加载中") || st.LoadingSeconds != 3 {
		t.Fatalf("loading status = %+v", st)
	}
}

func TestClassifyLogStatusGeneralLoginFailure(t *testing.T) {
	connected, message := ClassifyLogStatus("login to server success\nlogin to server failed: EOF\n")
	if connected || message != "连接失败" {
		t.Fatalf("got (%v, %q), want (false, 连接失败)", connected, message)
	}
}

func TestStatusFromFailedWhenNotRunning(t *testing.T) {
	meta := InstanceMeta{ID: "default", Enabled: true}
	st := StatusFrom(meta, true, false, 0, "login to server failed: EOF\n")
	if st.Level != "offline" || st.Message != "连接失败" {
		t.Fatalf("status = %+v, want offline/连接失败", st)
	}
}
