package main

import (
	"bytes"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// freeTCPPort 获取一个当前空闲的本地 TCP 端口，用于集成测试。
func freeTCPPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("free port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

// waitPort 等待本地端口可连接。
func waitPort(t *testing.T, port int, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 200*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("port %d not listening within %s", port, timeout)
}

// TestRealFrpcIntegration 使用真实 frpc/frps v0.71.1 二进制验证完整链路。
// 未设置 FRPC_TEST_BIN/FRPS_TEST_BIN 时跳过。
func TestRealFrpcIntegration(t *testing.T) {
	frpcBin := os.Getenv("FRPC_TEST_BIN")
	frpsBin := os.Getenv("FRPS_TEST_BIN")
	if frpcBin == "" || frpsBin == "" {
		t.Skip("FRPC_TEST_BIN/FRPS_TEST_BIN 未设置，跳过真实 frpc 集成测试")
	}
	if !executableAvailable(frpcBin) || !executableAvailable(frpsBin) {
		t.Skipf("frpc/frps 不可执行：%s / %s", frpcBin, frpsBin)
	}

	frpsPort := freeTCPPort(t)
	remotePort := freeTCPPort(t)
	adminBase := freeTCPPort(t)
	if adminBase > 65000 {
		adminBase = 18400
	}
	tempDir := t.TempDir()
	frpsCfg := filepath.Join(tempDir, "frps.toml")
	content := fmt.Sprintf("bindAddr = \"127.0.0.1\"\nbindPort = %d\nauth.token = \"test-token\"\n", frpsPort)
	if err := os.WriteFile(frpsCfg, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	frpsCmd := exec.Command(frpsBin, "-c", frpsCfg)
	var frpsOut bytes.Buffer
	frpsCmd.Stdout = &frpsOut
	frpsCmd.Stderr = &frpsOut
	if err := frpsCmd.Start(); err != nil {
		t.Fatalf("start frps: %v", err)
	}
	t.Cleanup(func() {
		if frpsCmd.Process != nil {
			_ = frpsCmd.Process.Kill()
			_, _ = frpsCmd.Process.Wait()
		}
	})
	waitPort(t, frpsPort, 5*time.Second)

	configDir := t.TempDir()
	dataDir := t.TempDir()
	m, err := NewManager(configDir, dataDir, frpcBin, t.TempDir(), adminBase)
	if err != nil {
		t.Fatalf("NewManager: %v (frps log: %s)", err, frpsOut.String())
	}
	t.Cleanup(func() { _ = m.Close() })

	cfg := DefaultConfig()
	cfg.ServerAddr = "127.0.0.1"
	cfg.ServerPort = frpsPort
	cfg.AuthToken = "test-token"
	cfg.Proxies = []ProxyConfig{{
		Name: "ssh", Type: "tcp", LocalIP: "127.0.0.1", LocalPort: 22, RemotePort: remotePort,
	}}
	res, err := m.SaveStructuredConfig("default", cfg, "restart")
	if err != nil {
		logs, _ := m.Logs("default")
		t.Fatalf("SaveStructuredConfig: %v\nfrpc logs:\n%s\nfrps logs:\n%s", err, logs, frpsOut.String())
	}
	if res.AppliedBy != "restart" {
		t.Fatalf("apply result = %+v", res)
	}
	waitFor(t, "real frpc connected", func() bool {
		st, err := m.Status("default")
		return err == nil && st.Running && st.Connected
	})

	configPath := m.store.ConfigPath("default")
	out, err := runFrpcCommand(frpcBin, 10*time.Second, "status", "-c", configPath)
	if err != nil || !strings.Contains(out, "ssh") || !strings.Contains(out, "running") {
		logs, _ := m.Logs("default")
		t.Fatalf("frpc status err=%v out=%q\nfrpc logs:\n%s\nfrps logs:\n%s", err, out, logs, frpsOut.String())
	}

	// 真实热重载：增加一个 HTTP 代理。
	cfg.Proxies = append(cfg.Proxies, ProxyConfig{
		Name: "web", Type: "http", LocalIP: "127.0.0.1", LocalPort: 8080,
		CustomDomains: []string{"test.example.com"},
	})
	res, err = m.SaveStructuredConfig("default", cfg, "reload")
	if err != nil {
		logs, _ := m.Logs("default")
		t.Fatalf("reload save: %v\nlogs:\n%s", err, logs)
	}
	if res.AppliedBy != "reload" {
		t.Fatalf("reload appliedBy = %q", res.AppliedBy)
	}
	waitFor(t, "connected after reload", func() bool {
		st, err := m.Status("default")
		return err == nil && st.Running && st.Connected
	})

	// 真实 verify 失败：保持旧配置与连接。
	before, _, err := m.store.ReadConfig("default")
	if err != nil {
		t.Fatal(err)
	}
	badRaw := strings.Replace(string(before), `type = "tcp"`, `type = "bogus"`, 1)
	if badRaw == string(before) {
		t.Fatalf("failed to craft invalid proxy type:\n%s", before)
	}
	if _, err := m.SaveRawConfig("default", badRaw, "restart"); ErrorCode(err) != CodeVerifyFailed {
		t.Fatalf("bad type save code=%q err=%v", ErrorCode(err), err)
	}
	after, _, _ := m.store.ReadConfig("default")
	if string(after) != string(before) {
		t.Fatalf("config not restored after verify failure")
	}
	st, err := m.Status("default")
	if err != nil || !st.Running || !st.Connected {
		t.Fatalf("connection lost after failed verify: %+v err=%v", st, err)
	}
}
