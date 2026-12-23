package main

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// 进程启动后观察窗口：在短时间内退出视为启动失败。
const processStartWait = 800 * time.Millisecond

// isPortFree 探测 127.0.0.1:port 是否可监听。
func isPortFree(port int) bool {
	if port < 1 || port > 65535 {
		return false
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return false
	}
	_ = ln.Close()
	return true
}

// executableAvailable 判断路径存在且具有执行权限。
func executableAvailable(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	return info.Mode().Perm()&0o111 != 0
}

// runFrpcCommand 执行 frpc 子命令（verify/reload 等）并返回合并输出。
func runFrpcCommand(bin string, timeout time.Duration, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// trimOutput 截断命令输出，避免错误信息过长。
func trimOutput(out string) string {
	out = strings.TrimSpace(out)
	if len(out) > 500 {
		return out[:500] + "..."
	}
	if out == "" {
		return "无输出"
	}
	return out
}

// verifyConfig 调用 frpc verify 校验配置；旧版本不支持 verify 时按通过处理。
func (m *Manager) verifyConfig(configPath string) error {
	if !executableAvailable(m.frpcBin) {
		return NewAppError(CodeFrpcBinaryMissing, "frpc 可执行文件不存在：%s", m.frpcBin)
	}
	out, err := runFrpcCommand(m.frpcBin, 10*time.Second, "verify", "-c", configPath)
	if err == nil {
		return nil
	}
	lower := strings.ToLower(out)
	if strings.Contains(lower, "unknown command") || strings.Contains(out, "No help topic for 'verify'") {
		return nil
	}
	return NewAppError(CodeVerifyFailed, "配置校验失败: %s", trimOutput(out))
}

// verifyRawConfig 在实例配置目录写入临时 TOML 并执行 frpc verify，校验后立即删除临时文件。
// 在校验通过前不改动正式 frpc.toml 与备份，避免校验失败污染现有配置。
func (m *Manager) verifyRawConfig(id string, raw []byte) error {
	dir := m.store.DirPath(id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return NewAppError(CodeInternalError, "创建实例配置目录失败: %v", err)
	}
	tmp, err := os.CreateTemp(dir, ".verify-*.toml")
	if err != nil {
		return NewAppError(CodeInternalError, "创建临时校验文件失败: %v", err)
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return NewAppError(CodeInternalError, "写入临时校验文件失败: %v", err)
	}
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return NewAppError(CodeInternalError, "设置临时校验文件权限失败: %v", err)
	}
	if err := tmp.Close(); err != nil {
		return NewAppError(CodeInternalError, "关闭临时校验文件失败: %v", err)
	}
	return m.verifyConfig(name)
}

// reloadConfig 调用 frpc reload 触发热重载；失败由调用方回退到重启。
func (m *Manager) reloadConfig(configPath string) error {
	if !executableAvailable(m.frpcBin) {
		return NewAppError(CodeFrpcBinaryMissing, "frpc 可执行文件不存在：%s", m.frpcBin)
	}
	out, err := runFrpcCommand(m.frpcBin, 10*time.Second, "reload", "-c", configPath)
	if err != nil {
		return NewAppError(CodeFrpcStartFailed, "热重载失败: %s", trimOutput(out))
	}
	return nil
}

// chooseAdminPort 选择可用的本地管理端口：优先 meta.WebPort，被占用则从基准端口起重新分配。
func (m *Manager) chooseAdminPort(meta InstanceMeta) (int, error) {
	if meta.WebPort >= 1 && meta.WebPort <= 65535 && isPortFree(meta.WebPort) {
		return meta.WebPort, nil
	}
	list, err := m.store.ListInstances()
	if err != nil {
		return 0, err
	}
	used := make(map[int]bool, len(list))
	for _, other := range list {
		if other.ID != meta.ID {
			used[other.WebPort] = true
		}
	}
	for port := m.adminPortBase; port < m.adminPortBase+defaultAdminPortRange && port <= 65535; port++ {
		if used[port] {
			continue
		}
		if isPortFree(port) {
			return port, nil
		}
	}
	return 0, NewAppError(CodeInternalError, "没有可用的本地管理端口（%d-%d）", m.adminPortBase, m.adminPortBase+defaultAdminPortRange-1)
}

// readPIDFile 读取 pid 文件；不存在或格式非法返回 false。
func readPIDFile(path string) (int, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		return 0, false
	}
	return pid, true
}

// processAlive 判断 pid 进程是否存在。
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

// processCmdline 读取 /proc/<pid>/cmdline 并空格连接参数。
func processCmdline(pid int) string {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
	if err != nil {
		return ""
	}
	return strings.ReplaceAll(string(data), "\x00", " ")
}

// cleanupStaleProcess 清理实例的陈旧 frpc 进程与 pid 文件（仅终止命令行匹配本应用 frpc 与配置路径的进程）。
func (m *Manager) cleanupStaleProcess(id string) {
	pidFile := m.store.PIDPath(id)
	pid, ok := readPIDFile(pidFile)
	if ok && processAlive(pid) {
		cmdline := processCmdline(pid)
		configPath := m.store.ConfigPath(id)
		if strings.Contains(cmdline, m.frpcBin) && strings.Contains(cmdline, configPath) {
			_ = syscall.Kill(pid, syscall.SIGTERM)
			for i := 0; i < 20 && processAlive(pid); i++ {
				time.Sleep(100 * time.Millisecond)
			}
			if processAlive(pid) {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		}
	}
	_ = os.Remove(pidFile)
}

// writePIDFile 写入 pid 文件（0600）。
func (m *Manager) writePIDFile(id string, pid int) error {
	dir := m.store.DataDir(id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return atomicWriteFile(m.store.PIDPath(id), []byte(fmt.Sprintf("%d\n", pid)), 0o600)
}

// processRunning 查询实例进程是否处于运行态。
func processRunning(rt *instanceRuntime) bool {
	if rt == nil {
		return false
	}
	rt.stateMu.Lock()
	defer rt.stateMu.Unlock()
	return rt.running && rt.cmd != nil
}

// processStarting 查询实例进程是否处于启动观察窗口。
func processStarting(rt *instanceRuntime) bool {
	if rt == nil {
		return false
	}
	rt.stateMu.Lock()
	defer rt.stateMu.Unlock()
	return rt.starting
}

// stopProcessLocked 停止实例的 frpc 子进程（调用方需持有 rt.opMu）。
func (m *Manager) stopProcessLocked(id string, rt *instanceRuntime) error {
	if rt == nil {
		return nil
	}
	rt.stateMu.Lock()
	cmd := rt.cmd
	done := rt.done
	running := rt.running
	rt.stateMu.Unlock()
	if cmd == nil || !running || cmd.Process == nil {
		_ = os.Remove(m.store.PIDPath(id))
		return nil
	}
	_ = cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		_ = cmd.Process.Kill()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
	rt.stateMu.Lock()
	if rt.cmd == cmd {
		rt.cmd = nil
		rt.running = false
		rt.starting = false
	}
	rt.stateMu.Unlock()
	_ = os.Remove(m.store.PIDPath(id))
	return nil
}

// processLastError 返回实例最近一次启动/校验失败原因（成功后清空）。
func processLastError(rt *instanceRuntime) string {
	if rt == nil {
		return ""
	}
	rt.stateMu.Lock()
	defer rt.stateMu.Unlock()
	return rt.lastErr
}

// startProcessLocked 校验并启动实例的 frpc 子进程（调用方需持有 rt.opMu）。
// 通过 adminMu 串行化端口分配与启动，确保多实例不会同时拿到同一本地管理端口；
// 启动成功后清空 lastErr，失败时记录原因供状态接口展示。
func (m *Manager) startProcessLocked(id string, rt *instanceRuntime, meta InstanceMeta) (retErr error) {
	if rt != nil {
		defer func() {
			rt.stateMu.Lock()
			if retErr != nil {
				rt.lastErr = retErr.Error()
			} else {
				rt.lastErr = ""
			}
			rt.stateMu.Unlock()
		}()
	}
	if err := validateInstanceID(id); err != nil {
		return err
	}
	if !executableAvailable(m.frpcBin) {
		return NewAppError(CodeFrpcBinaryMissing, "frpc 可执行文件不存在：%s", m.frpcBin)
	}
	if !m.store.HasConfig(id) {
		return NewAppError(CodeConfigInvalid, "实例 %s 尚未保存配置", id)
	}
	if processRunning(rt) {
		return nil
	}
	m.adminMu.Lock()
	defer m.adminMu.Unlock()
	port, err := m.chooseAdminPort(meta)
	if err != nil {
		return err
	}
	if port != meta.WebPort {
		meta.WebPort = port
		if err := m.store.UpdateMeta(meta); err != nil {
			return err
		}
	}
	configPath := m.store.ConfigPath(id)
	raw, exists, err := m.store.ReadConfig(id)
	if err != nil {
		return err
	}
	if !exists {
		return NewAppError(CodeConfigInvalid, "实例 %s 配置文件不存在", id)
	}
	patched := PatchManagedFields(raw, port)
	if string(patched) != string(raw) {
		if err := m.store.WriteConfig(id, patched); err != nil {
			return err
		}
		raw = patched
	}
	if err := ValidateRawManaged(raw, port); err != nil {
		return err
	}
	if err := m.verifyConfig(configPath); err != nil {
		return err
	}

	if rt.logWriter == nil {
		w, err := NewLogWriter(m.store.LogPath(id), 2*1024*1024)
		if err != nil {
			return err
		}
		rt.logWriter = w
	}
	cmd := exec.Command(m.frpcBin, "-c", configPath)
	cmd.Stdout = rt.logWriter
	cmd.Stderr = rt.logWriter
	if err := cmd.Start(); err != nil {
		return NewAppError(CodeFrpcStartFailed, "启动 frpc 失败: %v", err)
	}
	done := make(chan struct{})
	rt.stateMu.Lock()
	rt.cmd = cmd
	rt.running = true
	rt.starting = true
	rt.done = done
	rt.stateMu.Unlock()

	go func() {
		_ = cmd.Wait()
		close(done)
		rt.stateMu.Lock()
		if rt.cmd == cmd {
			rt.cmd = nil
			rt.running = false
			rt.starting = false
			rt.stateMu.Unlock()
			_ = os.Remove(m.store.PIDPath(id))
			return
		}
		rt.stateMu.Unlock()
	}()

	timer := time.NewTimer(processStartWait)
	defer timer.Stop()
	select {
	case <-done:
		rt.stateMu.Lock()
		if rt.cmd == cmd {
			rt.cmd = nil
			rt.running = false
			rt.starting = false
		}
		rt.stateMu.Unlock()
		return NewAppError(CodeFrpcStartFailed, "frpc 进程启动后立即退出")
	case <-timer.C:
		rt.stateMu.Lock()
		if rt.cmd == cmd {
			rt.starting = false
		}
		rt.stateMu.Unlock()
	}

	if err := m.writePIDFile(id, cmd.Process.Pid); err != nil {
		_ = m.stopProcessLocked(id, rt)
		return NewAppError(CodeInternalError, "写入 pid 文件失败: %v", err)
	}
	_, _ = fmt.Fprintf(rt.logWriter, "%s - [manager] started pid=%d\n", time.Now().Format("2006-01-02 15:04:05"), cmd.Process.Pid)
	return nil
}
