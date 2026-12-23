package main

import (
	"os"
	"path/filepath"
	"testing"
)

// writeFakeFrpc 在临时目录生成 fake frpc 脚本，返回脚本路径与调用记录路径。
func writeFakeFrpc(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "frpc")
	calls := filepath.Join(dir, "calls.log")
	script := `#!/usr/bin/env bash
set -u
LOG="${FAKE_FRPC_CALLS:-/dev/null}"
printf '%s\n' "$*" >> "$LOG" 2>/dev/null || true
if [ "${1:-}" = "verify" ]; then
  cfg="${3:-}"
  if grep -q '#TEST_FAIL_VERIFY' "$cfg" 2>/dev/null; then
    echo "verify: bad config" >&2
    exit 1
  fi
  echo "verify ok"
  exit 0
fi
if [ "${1:-}" = "reload" ]; then
  cfg="${3:-}"
  if grep -q '#TEST_FAIL_RELOAD' "$cfg" 2>/dev/null; then
    echo "reload: failed" >&2
    exit 1
  fi
  echo "reload ok"
  exit 0
fi
if [ "${1:-}" = "-c" ]; then
  cfg="${2:-}"
  if grep -q '#TEST_FAIL_START' "$cfg" 2>/dev/null; then
    echo "start: failed" >&2
    exit 1
  fi
  echo "2026-12-22 [I] login to server success, get run id [fake]"
  trap 'exit 0' TERM INT
  while :; do sleep 1; done
fi
exit 1
`
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatalf("write fake frpc: %v", err)
	}
	return path, calls
}

// testManagerEnv 封装测试用的 Manager 与临时目录。
type testManagerEnv struct {
	m         *Manager
	configDir string
	dataDir   string
	bin       string
	calls     string
}

// setupTestManager 创建基于 fake frpc 的 Manager（尚未 StartAll）。
func setupTestManager(t *testing.T) *testManagerEnv {
	t.Helper()
	bin, calls := writeFakeFrpc(t)
	t.Setenv("FAKE_FRPC_CALLS", calls)
	configDir := t.TempDir()
	dataDir := t.TempDir()
	m, err := NewManager(configDir, dataDir, bin, t.TempDir(), 17400)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	t.Cleanup(func() { _ = m.Close() })
	return &testManagerEnv{m: m, configDir: configDir, dataDir: dataDir, bin: bin, calls: calls}
}
