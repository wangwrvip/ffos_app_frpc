package main

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func readPidFile(t *testing.T, path string) int {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read pid file %s: %v", path, err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		t.Fatalf("invalid pid file %s: %q", path, data)
	}
	return pid
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for i := 0; i < 50; i++ {
		if cond() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for %s", what)
}

func TestProcessLifecycle(t *testing.T) {
	env := setupTestManager(t)
	env.m.StartAll()

	pidPath := env.m.store.PIDPath("default")
	pid1 := readPidFile(t, pidPath)

	waitFor(t, "connected status", func() bool {
		st, err := env.m.Status("default")
		return err == nil && st.Running && st.Connected && st.Level == "success"
	})

	res, err := env.m.Reload("default")
	if err != nil {
		t.Fatalf("Reload: %v", err)
	}
	if res.AppliedBy != "reload" {
		t.Fatalf("Reload appliedBy = %q", res.AppliedBy)
	}
	if pid2 := readPidFile(t, pidPath); pid2 != pid1 {
		t.Fatalf("reload changed pid: %d -> %d", pid1, pid2)
	}
	calls, err := os.ReadFile(env.calls)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(calls), "reload -c") {
		t.Fatalf("calls log missing reload:\n%s", calls)
	}

	res, err = env.m.Restart("default")
	if err != nil {
		t.Fatalf("Restart: %v", err)
	}
	if res.AppliedBy != "restart" {
		t.Fatalf("Restart appliedBy = %q", res.AppliedBy)
	}
	pid3 := readPidFile(t, pidPath)
	if pid3 == pid1 {
		t.Fatalf("restart did not change pid (%d)", pid3)
	}

	if err := env.m.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := os.Stat(pidPath); !os.IsNotExist(err) {
		t.Fatalf("pid file should be removed after Close, stat err=%v", err)
	}
	st, err := env.m.Status("default")
	if err != nil {
		t.Fatal(err)
	}
	if st.Running {
		t.Fatalf("instance still running after Close: %+v", st)
	}
}

func TestApplyRollback(t *testing.T) {
	env := setupTestManager(t)
	env.m.StartAll()

	cfg := DefaultConfig()
	cfg.Proxies = []ProxyConfig{{Name: "ssh", Type: "tcp", LocalIP: "127.0.0.1", LocalPort: 22, RemotePort: 7002}}
	res, err := env.m.SaveStructuredConfig("default", cfg, "restart")
	if err != nil {
		t.Fatalf("SaveStructuredConfig: %v", err)
	}
	if res.AppliedBy != "restart" {
		t.Fatalf("appliedBy = %q", res.AppliedBy)
	}
	raw, _, err := env.m.store.ReadConfig("default")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `name = "ssh"`) {
		t.Fatalf("saved config missing proxy:\n%s", raw)
	}

	// reload 模式走热重载。
	cfg.Proxies = append(cfg.Proxies, ProxyConfig{Name: "dns", Type: "udp", LocalIP: "127.0.0.1", LocalPort: 53, RemotePort: 7003})
	res, err = env.m.SaveStructuredConfig("default", cfg, "reload")
	if err != nil {
		t.Fatalf("SaveStructuredConfig reload: %v", err)
	}
	if res.AppliedBy != "reload" {
		t.Fatalf("reload appliedBy = %q", res.AppliedBy)
	}

	// verify 失败：旧配置与进程保持不变。
	beforeRaw, _, _ := env.m.store.ReadConfig("default")
	beforePid := readPidFile(t, env.m.store.PIDPath("default"))
	failVerify := string(beforeRaw) + "\n#TEST_FAIL_VERIFY\n"
	if _, err := env.m.SaveRawConfig("default", failVerify, "restart"); ErrorCode(err) != CodeVerifyFailed {
		t.Fatalf("verify failure code = %q, err=%v", ErrorCode(err), err)
	}
	afterRaw, _, _ := env.m.store.ReadConfig("default")
	if string(afterRaw) != string(beforeRaw) {
		t.Fatalf("config changed after verify failure")
	}
	if pid := readPidFile(t, env.m.store.PIDPath("default")); pid != beforePid {
		t.Fatalf("process restarted after verify failure: %d -> %d", beforePid, pid)
	}

	// 启动失败：回滚旧配置并恢复旧进程。
	beforeRaw, _, _ = env.m.store.ReadConfig("default")
	failStart := string(beforeRaw) + "\n#TEST_FAIL_START\n"
	_, err = env.m.SaveRawConfig("default", failStart, "restart")
	if ErrorCode(err) != CodeFrpcStartFailed {
		t.Fatalf("start failure code = %q, err=%v", ErrorCode(err), err)
	}
	if !strings.Contains(err.Error(), "回滚") {
		t.Fatalf("start failure message should mention rollback: %v", err)
	}
	afterRaw, _, _ = env.m.store.ReadConfig("default")
	if string(afterRaw) != string(beforeRaw) {
		t.Fatalf("config not rolled back after start failure")
	}
	waitFor(t, "rolled back process running", func() bool {
		st, err := env.m.Status("default")
		return err == nil && st.Running
	})

	// 禁用实例保存：只保存不启动。
	if _, err := env.m.CreateInstance("office", ""); err != nil {
		t.Fatal(err)
	}
	disabled := false
	if _, err := env.m.UpdateInstance("office", nil, &disabled); err != nil {
		t.Fatalf("disable office: %v", err)
	}
	res, err = env.m.SaveStructuredConfig("office", DefaultConfig(), "restart")
	if err != nil {
		t.Fatalf("save disabled: %v", err)
	}
	if res.AppliedBy != "disabled" {
		t.Fatalf("disabled applyBy = %q", res.AppliedBy)
	}
	if _, err := os.Stat(env.m.store.PIDPath("office")); !os.IsNotExist(err) {
		t.Fatalf("disabled instance should not start, pid stat err=%v", err)
	}
}

func TestAdvancedFieldsGuard(t *testing.T) {
	env := setupTestManager(t)
	env.m.StartAll()
	raw, _, err := env.m.store.ReadConfig("default")
	if err != nil {
		t.Fatal(err)
	}
	advancedRaw := "user = \"bob\"\n" + string(raw)
	if _, err := env.m.SaveRawConfig("default", advancedRaw, "restart"); err != nil {
		t.Fatalf("SaveRawConfig advanced: %v", err)
	}
	_, err = env.m.SaveStructuredConfig("default", DefaultConfig(), "restart")
	if ErrorCode(err) != CodeConfigHasAdvancedFields {
		t.Fatalf("code = %q, want %q (err=%v)", ErrorCode(err), CodeConfigHasAdvancedFields, err)
	}
	saved, _, _ := env.m.store.ReadConfig("default")
	if !strings.Contains(string(saved), `user = "bob"`) {
		t.Fatalf("advanced field lost:\n%s", saved)
	}
}

func TestAdminPortAllocation(t *testing.T) {
	env := setupTestManager(t)
	ln, err := net.Listen("tcp", "127.0.0.1:17400")
	if err != nil {
		t.Fatalf("occupy port: %v", err)
	}
	defer ln.Close()

	env.m.StartAll()
	meta, err := env.m.store.GetMeta("default")
	if err != nil {
		t.Fatal(err)
	}
	if meta.WebPort == 17400 || meta.WebPort < 17400 || meta.WebPort >= 17500 {
		t.Fatalf("expected reassigned admin port in range, got %d", meta.WebPort)
	}
	raw, _, _ := env.m.store.ReadConfig("default")
	if !strings.Contains(string(raw), "webServer.port = "+strconv.Itoa(meta.WebPort)) {
		t.Fatalf("config not patched with new port %d:\n%s", meta.WebPort, raw)
	}
	waitFor(t, "running after port reassign", func() bool {
		st, err := env.m.Status("default")
		return err == nil && st.Running
	})

	// 占满端口范围：只让该实例启动失败。
	configDir, dataDir := t.TempDir(), t.TempDir()
	bin, calls := writeFakeFrpc(t)
	t.Setenv("FAKE_FRPC_CALLS", calls)
	m2, err := NewManager(configDir, dataDir, bin, t.TempDir(), 17600)
	if err != nil {
		t.Fatal(err)
	}
	defer m2.Close()
	var listeners []net.Listener
	for port := 17600; port < 17700; port++ {
		l, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
		if err != nil {
			t.Fatalf("occupy port %d: %v", port, err)
		}
		listeners = append(listeners, l)
	}
	defer func() {
		for _, l := range listeners {
			_ = l.Close()
		}
	}()
	m2.StartAll()
	if _, err := os.Stat(m2.store.PIDPath("default")); !os.IsNotExist(err) {
		t.Fatalf("instance should not start without free port, stat err=%v", err)
	}
	st, err := m2.Status("default")
	if err != nil {
		t.Fatal(err)
	}
	if st.Running {
		t.Fatalf("instance should not be running: %+v", st)
	}
}

func TestMultiInstanceAndRestart(t *testing.T) {
	env := setupTestManager(t)
	env.m.StartAll()
	if _, err := env.m.CreateInstance("office", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := env.m.SaveStructuredConfig("office", DefaultConfig(), "restart"); err != nil {
		t.Fatalf("save office: %v", err)
	}
	waitFor(t, "office running", func() bool {
		st, err := env.m.Status("office")
		return err == nil && st.Running
	})
	defaultPid := readPidFile(t, env.m.store.PIDPath("default"))
	officePid := readPidFile(t, env.m.store.PIDPath("office"))
	if defaultPid == officePid {
		t.Fatalf("instances share pid %d", defaultPid)
	}

	// 忙状态返回 INSTANCE_BUSY。
	rt := env.m.getOrCreateRuntime("default")
	rt.opMu.Lock()
	_, err := env.m.SaveStructuredConfig("default", DefaultConfig(), "restart")
	rt.opMu.Unlock()
	if ErrorCode(err) != CodeInstanceBusy {
		t.Fatalf("busy code = %q, want %q", ErrorCode(err), CodeInstanceBusy)
	}

	if err := env.m.Close(); err != nil {
		t.Fatal(err)
	}
	// 重启 Manager：清理死 pid 文件并恢复启用实例。
	if err := os.WriteFile(env.m.store.PIDPath("default"), []byte("999999\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m2, err := NewManager(env.configDir, env.dataDir, env.bin, t.TempDir(), 17400)
	if err != nil {
		t.Fatalf("NewManager restart: %v", err)
	}
	defer m2.Close()
	if _, err := os.Stat(m2.store.PIDPath("default")); !os.IsNotExist(err) {
		t.Fatalf("stale pid file should be cleaned, stat err=%v", err)
	}
	m2.StartAll()
	readPidFile(t, m2.store.PIDPath("default"))
	readPidFile(t, m2.store.PIDPath("office"))
}

func TestConfigFilePermissions(t *testing.T) {
	env := setupTestManager(t)
	env.m.StartAll()
	cfg := DefaultConfig()
	cfg.AuthToken = "secret-token-123"
	cfg.Proxies = []ProxyConfig{{
		Name: "web", Type: "http", LocalIP: "127.0.0.1", LocalPort: 8080,
		CustomDomains: []string{"a.example.com"}, HTTPUser: "u", HTTPPassword: "proxy-pass-456",
	}}
	if _, err := env.m.SaveStructuredConfig("default", cfg, "restart"); err != nil {
		t.Fatalf("save: %v", err)
	}
	info, err := os.Stat(env.m.store.ConfigPath("default"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("config mode = %o, want 600", info.Mode().Perm())
	}
	logs, err := env.m.Logs("default")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(logs, "secret-token-123") || strings.Contains(logs, "proxy-pass-456") {
		t.Fatalf("logs leaked secret: %q", logs)
	}
}

func TestEnableFailureRevertsDisabled(t *testing.T) {
	env := setupTestManager(t)
	if _, err := env.m.CreateInstance("office2", ""); err != nil {
		t.Fatalf("CreateInstance: %v", err)
	}
	disabled := false
	if _, err := env.m.UpdateInstance("office2", nil, &disabled); err != nil {
		t.Fatalf("disable: %v", err)
	}
	cfg := DefaultConfig()
	raw, err := EncodeTOML(cfg, 17401)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := env.m.SaveRawConfig("office2", string(raw)+"\n#TEST_FAIL_START\n", "restart"); err != nil {
		t.Fatalf("save disabled config: %v", err)
	}
	enabled := true
	if _, err := env.m.UpdateInstance("office2", nil, &enabled); ErrorCode(err) != CodeFrpcStartFailed {
		t.Fatalf("enable failure code = %q, err=%v", ErrorCode(err), err)
	}
	meta, err := env.m.store.GetMeta("office2")
	if err != nil {
		t.Fatal(err)
	}
	if meta.Enabled {
		t.Fatalf("meta.Enabled = true after failed enable; want false")
	}
	st, err := env.m.Status("office2")
	if err != nil {
		t.Fatal(err)
	}
	if st.Running || st.Message != "已禁用" {
		t.Fatalf("status after failed enable = %+v; want disabled/not running", st)
	}
}

func TestVerifyFailureKeepsBackup(t *testing.T) {
	env := setupTestManager(t)
	cfg := DefaultConfig()
	cfg.ServerPort = 7001
	if _, err := env.m.SaveStructuredConfig("default", cfg, "restart"); err != nil {
		t.Fatalf("first save: %v", err)
	}
	bakBefore, err := os.ReadFile(env.m.store.BackupPath("default"))
	if err != nil {
		t.Fatalf("read backup: %v", err)
	}
	curRaw, exists, err := env.m.store.ReadConfig("default")
	if err != nil || !exists {
		t.Fatalf("read current config: exists=%v err=%v", exists, err)
	}
	if _, err := env.m.SaveRawConfig("default", string(curRaw)+"\n#TEST_FAIL_VERIFY\n", "restart"); ErrorCode(err) != CodeVerifyFailed {
		t.Fatalf("verify fail code = %q err=%v", ErrorCode(err), err)
	}
	bakAfter, err := os.ReadFile(env.m.store.BackupPath("default"))
	if err != nil {
		t.Fatalf("read backup after: %v", err)
	}
	if string(bakBefore) != string(bakAfter) {
		t.Fatalf("backup changed after verify failure")
	}
}

func TestConcurrentCreateInstancesUniquePorts(t *testing.T) {
	env := setupTestManager(t)
	const n = 8
	start := make(chan struct{})
	type result struct {
		meta InstanceMeta
		err  error
	}
	results := make(chan result, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		id := fmt.Sprintf("concurrent-%02d", i)
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			meta, err := env.m.CreateInstance(id, "")
			results <- result{meta: meta, err: err}
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	ports := make(map[int]string)
	for res := range results {
		if res.err != nil {
			t.Fatalf("CreateInstance error: %v", res.err)
		}
		if prev, dup := ports[res.meta.WebPort]; dup {
			t.Fatalf("duplicate admin port %d for %s and %s", res.meta.WebPort, prev, res.meta.ID)
		}
		ports[res.meta.WebPort] = res.meta.ID
	}
}

func TestCloseStopsProcessDespiteBadMeta(t *testing.T) {
	env := setupTestManager(t)
	env.m.StartAll()
	rt := env.m.getRuntime("default")
	if !processRunning(rt) {
		t.Fatalf("default process not running after StartAll")
	}
	if err := os.WriteFile(env.m.store.MetaPath("default"), []byte("{bad json"), 0o600); err != nil {
		t.Fatalf("corrupt meta: %v", err)
	}
	if err := env.m.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if processRunning(rt) {
		t.Fatalf("process still running after Close with corrupt meta")
	}
	if _, err := os.Stat(env.m.store.PIDPath("default")); !os.IsNotExist(err) {
		t.Fatalf("pid file remains after Close: %v", err)
	}
}

func TestStatusReportsStartError(t *testing.T) {
	env := setupTestManager(t)
	raw, err := EncodeTOML(DefaultConfig(), 17400)
	if err != nil {
		t.Fatal(err)
	}
	if err := env.m.store.WriteConfig("default", append(raw, []byte("\n#TEST_FAIL_START\n")...)); err != nil {
		t.Fatal(err)
	}
	env.m.StartAll()
	st, err := env.m.Status("default")
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if st.Running || st.Level != "error" || !strings.Contains(st.Message, "启动失败") {
		t.Fatalf("status after start failure = %+v, want error/启动失败", st)
	}
}
