package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

// ApplyResult 表示一次配置保存/应用的结果。
type ApplyResult struct {
	AppliedBy string `json:"appliedBy"` // reload / restart / disabled / saved
	Message   string `json:"message"`   // 面向用户的结果说明
}

// InstanceInfo 是 GET /api/instances 列表项。
type InstanceInfo struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Enabled   bool   `json:"enabled"`
	IsDefault bool   `json:"isDefault"`
	HasConfig bool   `json:"hasConfig"`
}

// instanceRuntime 保存单个实例的进程与状态；opMu 序列化实例级操作。
type instanceRuntime struct {
	opMu      sync.Mutex // 实例操作锁（TryLock 失败返回 INSTANCE_BUSY）
	stateMu   sync.Mutex // 保护下列进程态字段
	cmd       *exec.Cmd  // 当前 frpc 子进程
	done      chan struct{}
	running   bool
	starting  bool
	lastErr   string     // 最近一次启动/校验失败原因（成功后清空），供状态接口展示
	logWriter *LogWriter // 当前实例日志写入器（受 opMu 保护）
}

// Manager 管理全部 frpc 实例、配置与进程生命周期。
type Manager struct {
	store         *Store
	frpcBin       string
	uiDir         string
	adminPortBase int
	mu            sync.Mutex // 保护 runtimes 映射
	adminMu       sync.Mutex // 串行化管理端口分配、实例创建与进程启动，避免并发抢同一端口
	runtimes      map[string]*instanceRuntime
}

// NewManager 初始化存储、default 实例与运行时表，并清理陈旧 frpc 进程。
func NewManager(configDir, dataDir, frpcBin, uiDir string, adminPortBase int) (*Manager, error) {
	if strings.TrimSpace(frpcBin) == "" {
		frpcBin = "bin/frpc"
	}
	if strings.TrimSpace(uiDir) == "" {
		uiDir = "ui"
	}
	if adminPortBase < 1 || adminPortBase > 65535 {
		adminPortBase = 7400
	}
	store, err := NewStore(configDir, dataDir)
	if err != nil {
		return nil, err
	}
	if err := store.EnsureDefault(adminPortBase); err != nil {
		return nil, err
	}
	m := &Manager{
		store:         store,
		frpcBin:       frpcBin,
		uiDir:         uiDir,
		adminPortBase: adminPortBase,
		runtimes:      make(map[string]*instanceRuntime),
	}
	list, err := store.ListInstances()
	if err != nil {
		return nil, err
	}
	for _, meta := range list {
		m.getOrCreateRuntime(meta.ID)
		m.cleanupStaleProcess(meta.ID)
	}
	return m, nil
}

// getOrCreateRuntime 查询或创建实例运行时（受 m.mu 保护）。
func (m *Manager) getOrCreateRuntime(id string) *instanceRuntime {
	m.mu.Lock()
	defer m.mu.Unlock()
	if rt, ok := m.runtimes[id]; ok {
		return rt
	}
	rt := &instanceRuntime{}
	m.runtimes[id] = rt
	return rt
}

// getRuntime 查询实例运行时；不存在返回 nil。
func (m *Manager) getRuntime(id string) *instanceRuntime {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.runtimes[id]
}

// lockInstance 获取实例操作锁（TryLock 失败返回 INSTANCE_BUSY），并在锁内读取最新元数据。
func (m *Manager) lockInstance(id string) (*instanceRuntime, InstanceMeta, error) {
	rt := m.getOrCreateRuntime(id)
	if !rt.opMu.TryLock() {
		return nil, InstanceMeta{}, NewAppError(CodeInstanceBusy, "实例操作进行中，请稍后再试")
	}
	meta, err := m.store.GetMeta(id)
	if err != nil {
		rt.opMu.Unlock()
		return nil, InstanceMeta{}, err
	}
	return rt, meta, nil
}

// appendManagerLog 向实例日志文件追加一条管理日志。
// 若实例已有 LogWriter，则复用同一写入器以便共享锁与 2MiB 裁剪逻辑，避免并发丢行。
func (m *Manager) appendManagerLog(id, msg string) {
	line := fmt.Sprintf("%s - [manager] %s\n", time.Now().Format("2006-01-02 15:04:05"), msg)
	if rt := m.getRuntime(id); rt != nil {
		rt.opMu.Lock()
		defer rt.opMu.Unlock()
		if rt.logWriter != nil {
			_, _ = rt.logWriter.Write([]byte(line))
			return
		}
	}
	dir := m.store.DataDir(id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	f, err := os.OpenFile(m.store.LogPath(id), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(line)
}

// StartAll 启动全部启用且已配置的实例；单个实例失败不影响其他实例。
func (m *Manager) StartAll() {
	list, err := m.store.ListInstances()
	if err != nil {
		log.Printf("start all instances failed: list instances: %v", err)
		return
	}
	for _, meta := range list {
		if !meta.Enabled || !m.store.HasConfig(meta.ID) {
			continue
		}
		rt := m.getOrCreateRuntime(meta.ID)
		rt.opMu.Lock()
		err := m.startProcessLocked(meta.ID, rt, meta)
		rt.opMu.Unlock()
		if err != nil {
			m.appendManagerLog(meta.ID, "start failed: "+err.Error())
		}
	}
}

// Close 停止全部运行中的 frpc 子进程并关闭日志写入器。
// 直接遍历运行时表，不依赖实例元数据读取，避免元数据损坏时泄漏子进程。
func (m *Manager) Close() error {
	m.mu.Lock()
	ids := make([]string, 0, len(m.runtimes))
	for id := range m.runtimes {
		ids = append(ids, id)
	}
	m.mu.Unlock()
	for _, id := range ids {
		rt := m.getRuntime(id)
		if rt == nil {
			continue
		}
		rt.opMu.Lock()
		_ = m.stopProcessLocked(id, rt)
		if rt.logWriter != nil {
			_ = rt.logWriter.Close()
			rt.logWriter = nil
		}
		rt.opMu.Unlock()
	}
	return nil
}

// ListInstances 返回全部实例的概要信息。
func (m *Manager) ListInstances() ([]InstanceInfo, error) {
	list, err := m.store.ListInstances()
	if err != nil {
		return nil, err
	}
	out := make([]InstanceInfo, 0, len(list))
	for _, meta := range list {
		out = append(out, InstanceInfo{
			ID:        meta.ID,
			Name:      meta.Name,
			Enabled:   meta.Enabled,
			IsDefault: meta.ID == defaultInstanceID,
			HasConfig: m.store.HasConfig(meta.ID),
		})
	}
	return out, nil
}

// CreateInstance 创建新实例（仅元数据目录，不含 frpc.toml）。
// 通过 adminMu 与并发创建/启动串行化，确保分配的管理端口唯一。
func (m *Manager) CreateInstance(id, name string) (InstanceMeta, error) {
	m.adminMu.Lock()
	defer m.adminMu.Unlock()
	meta, err := m.store.CreateInstance(id, name, m.adminPortBase)
	if err != nil {
		return InstanceMeta{}, err
	}
	m.getOrCreateRuntime(id)
	return meta, nil
}

// UpdateInstance 更新实例显示名或启用状态；启用时尝试启动、禁用时停止。
func (m *Manager) UpdateInstance(id string, name *string, enabled *bool) (ApplyResult, error) {
	rt, meta, err := m.lockInstance(id)
	if err != nil {
		return ApplyResult{}, err
	}
	defer rt.opMu.Unlock()
	changed := false
	if name != nil {
		newName := strings.TrimSpace(*name)
		if newName == "" {
			return ApplyResult{}, NewAppError(CodeInstanceNameEmpty, "实例名称不能为空")
		}
		if newName != meta.Name {
			meta.Name = newName
			changed = true
		}
	}
	if enabled != nil {
		if !*enabled {
			meta.Enabled = false
			if err := m.store.UpdateMeta(meta); err != nil {
				return ApplyResult{}, err
			}
			if err := m.stopProcessLocked(id, rt); err != nil {
				return ApplyResult{}, err
			}
			return ApplyResult{AppliedBy: "disabled", Message: "实例已禁用，已停止运行"}, nil
		}
		if !meta.Enabled {
			meta.Enabled = true
			if err := m.store.UpdateMeta(meta); err != nil {
				return ApplyResult{}, err
			}
			if !m.store.HasConfig(id) {
				return ApplyResult{AppliedBy: "saved", Message: "实例已启用，首次保存配置后会自动启动"}, nil
			}
			if err := m.startProcessLocked(id, rt, meta); err != nil {
				// 启用后启动/校验失败需回退为禁用，并保留原始错误码便于前端区分原因。
				code := ErrorCode(err)
				if code == "" {
					code = CodeFrpcStartFailed
				}
				meta.Enabled = false
				if rbErr := m.store.UpdateMeta(meta); rbErr != nil {
					return ApplyResult{}, NewAppError(code, "实例启用失败，已保持禁用（回退禁用状态失败: %v）: %v", rbErr, err)
				}
				return ApplyResult{}, NewAppError(code, "实例启用失败，已保持禁用: %v", err)
			}
			return ApplyResult{AppliedBy: "restart", Message: "实例已启用，已启动"}, nil
		}
	}
	if changed {
		if err := m.store.UpdateMeta(meta); err != nil {
			return ApplyResult{}, err
		}
	}
	return ApplyResult{AppliedBy: "saved", Message: "配置已保存"}, nil
}

// DeleteInstance 停止进程并删除实例的配置与数据目录；default 不可删除。
func (m *Manager) DeleteInstance(id string) error {
	if id == defaultInstanceID {
		return NewAppError(CodeDefaultNotDeletable, "默认配置不能删除")
	}
	rt, _, err := m.lockInstance(id)
	if err != nil {
		return err
	}
	defer rt.opMu.Unlock()
	if err := m.stopProcessLocked(id, rt); err != nil {
		return err
	}
	if rt.logWriter != nil {
		_ = rt.logWriter.Close()
		rt.logWriter = nil
	}
	if err := m.store.DeleteInstance(id); err != nil {
		return err
	}
	m.mu.Lock()
	delete(m.runtimes, id)
	m.mu.Unlock()
	return nil
}

// GetConfig 读取实例结构化配置；尚未保存配置时返回默认配置。
func (m *Manager) GetConfig(id string) (FrpcConfig, error) {
	meta, err := m.store.GetMeta(id)
	if err != nil {
		return FrpcConfig{}, err
	}
	raw, exists, err := m.store.ReadConfig(id)
	if err != nil {
		return FrpcConfig{}, err
	}
	cfg := DefaultConfig()
	if exists {
		cfg, err = DecodeTOML(raw)
		if err != nil {
			return FrpcConfig{}, err
		}
	}
	cfg.ID = id
	cfg.Enabled = meta.Enabled
	return cfg, nil
}

// GetRawConfig 读取实例 frpc.toml 原文；文件不存在返回空串。
func (m *Manager) GetRawConfig(id string) (string, error) {
	if _, err := m.store.GetMeta(id); err != nil {
		return "", err
	}
	raw, exists, err := m.store.ReadConfig(id)
	if err != nil {
		return "", err
	}
	if !exists {
		return "", nil
	}
	return string(raw), nil
}

// restoreConfig 回滚到旧配置；若此前没有配置则删除新文件。
func (m *Manager) restoreConfig(id string, oldRaw []byte, oldExists bool) error {
	if oldExists {
		return m.store.WriteConfig(id, oldRaw)
	}
	if err := os.Remove(m.store.ConfigPath(id)); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// saveAndApplyLocked 执行保存/校验/应用/失败回滚流程（调用方需持有 rt.opMu）。
func (m *Manager) saveAndApplyLocked(id string, rt *instanceRuntime, meta InstanceMeta, newRaw []byte, applyMode string) (ApplyResult, error) {
	oldRaw, oldExists, err := m.store.ReadConfig(id)
	if err != nil {
		return ApplyResult{}, err
	}
	if err := m.verifyRawConfig(id, newRaw); err != nil {
		return ApplyResult{}, err
	}
	if err := m.store.BackupConfig(id); err != nil {
		return ApplyResult{}, err
	}
	if err := m.store.WriteConfig(id, newRaw); err != nil {
		return ApplyResult{}, err
	}
	if !meta.Enabled {
		_ = m.stopProcessLocked(id, rt)
		return ApplyResult{AppliedBy: "disabled", Message: "配置已保存，实例已禁用，未启动"}, nil
	}
	mode := applyMode
	if mode != "reload" {
		mode = "restart"
	}
	if mode == "reload" && processRunning(rt) {
		if err := m.reloadConfig(m.store.ConfigPath(id)); err == nil {
			return ApplyResult{AppliedBy: "reload", Message: "配置保存成功，热重载已完成"}, nil
		}
	}
	if err := m.stopProcessLocked(id, rt); err != nil {
		_ = m.restoreConfig(id, oldRaw, oldExists)
		return ApplyResult{}, err
	}
	if err := m.startProcessLocked(id, rt, meta); err != nil {
		if rbErr := m.restoreConfig(id, oldRaw, oldExists); rbErr != nil {
			return ApplyResult{}, NewAppError(CodeFrpcStartFailed, "新配置应用失败: %v；回滚旧配置失败: %v", err, rbErr)
		}
		rollbackOK := true
		if oldExists {
			if rbErr := m.startProcessLocked(id, rt, meta); rbErr != nil {
				rollbackOK = false
			}
		}
		if rollbackOK {
			return ApplyResult{}, NewAppError(CodeFrpcStartFailed, "新配置应用失败，已自动回滚到上一版配置")
		}
		return ApplyResult{}, NewAppError(CodeFrpcStartFailed, "新配置应用失败，且回滚旧配置后启动失败")
	}
	return ApplyResult{AppliedBy: "restart", Message: "配置保存成功，服务已重启"}, nil
}

// SaveStructuredConfig 校验并保存结构化配置（结构化保存会拒绝含高级字段的原文）。
func (m *Manager) SaveStructuredConfig(id string, cfg FrpcConfig, applyMode string) (ApplyResult, error) {
	rt, meta, err := m.lockInstance(id)
	if err != nil {
		return ApplyResult{}, err
	}
	defer rt.opMu.Unlock()
	raw, exists, err := m.store.ReadConfig(id)
	if err != nil {
		return ApplyResult{}, err
	}
	if exists {
		advanced, err := HasAdvancedFields(raw)
		if err != nil {
			return ApplyResult{}, err
		}
		if advanced {
			return ApplyResult{}, NewAppError(CodeConfigHasAdvancedFields, "当前配置包含高级字段，请使用「配置文件」原文编辑")
		}
	}
	adminPort := meta.WebPort
	if adminPort <= 0 {
		adminPort = m.adminPortBase
	}
	newRaw, err := EncodeTOML(cfg, adminPort)
	if err != nil {
		return ApplyResult{}, err
	}
	return m.saveAndApplyLocked(id, rt, meta, newRaw, applyMode)
}

// SaveRawConfig 校验管理字段/TOML 语法后保存原文配置。
func (m *Manager) SaveRawConfig(id, raw, applyMode string) (ApplyResult, error) {
	rt, meta, err := m.lockInstance(id)
	if err != nil {
		return ApplyResult{}, err
	}
	defer rt.opMu.Unlock()
	rawBytes := []byte(raw)
	if err := ValidateRawManaged(rawBytes, meta.WebPort); err != nil {
		return ApplyResult{}, err
	}
	return m.saveAndApplyLocked(id, rt, meta, rawBytes, applyMode)
}

// SaveLogConfig 仅更新日志级别与保留天数并重启应用（禁用实例只保存）。
func (m *Manager) SaveLogConfig(id, level string, maxDays int) (ApplyResult, error) {
	rt, meta, err := m.lockInstance(id)
	if err != nil {
		return ApplyResult{}, err
	}
	defer rt.opMu.Unlock()
	raw, exists, err := m.store.ReadConfig(id)
	if err != nil {
		return ApplyResult{}, err
	}
	if !exists {
		return ApplyResult{}, NewAppError(CodeConfigInvalid, "实例 %s 尚未保存配置", id)
	}
	newRaw, err := PatchLogConfig(raw, level, maxDays)
	if err != nil {
		return ApplyResult{}, err
	}
	if err := ValidateRawManaged(newRaw, meta.WebPort); err != nil {
		return ApplyResult{}, err
	}
	return m.saveAndApplyLocked(id, rt, meta, newRaw, "restart")
}

// Status 计算实例运行/连接状态。
func (m *Manager) Status(id string) (Status, error) {
	meta, err := m.store.GetMeta(id)
	if err != nil {
		return Status{}, err
	}
	hasConfig := m.store.HasConfig(id)
	rt := m.getRuntime(id)
	running := processRunning(rt)
	loadingSeconds := 0
	if processStarting(rt) {
		loadingSeconds = 1
	}
	logTail, _ := TailLines(m.store.LogPath(id), 500)
	st := StatusFrom(meta, hasConfig, running, loadingSeconds, logTail)
	if st.Level == "offline" && st.Message == "未运行" {
		if lastErr := processLastError(rt); lastErr != "" {
			st.Level = "error"
			st.Message = "启动失败: " + lastErr
		}
	}
	return st, nil
}

// Restart 停止并重新启动启用实例。
func (m *Manager) Restart(id string) (ApplyResult, error) {
	rt, meta, err := m.lockInstance(id)
	if err != nil {
		return ApplyResult{}, err
	}
	defer rt.opMu.Unlock()
	if !meta.Enabled {
		return ApplyResult{}, NewAppError(CodeConfigInvalid, "实例已禁用，请先启用后再重启")
	}
	if !m.store.HasConfig(id) {
		return ApplyResult{}, NewAppError(CodeConfigInvalid, "实例 %s 尚未保存配置", id)
	}
	if err := m.stopProcessLocked(id, rt); err != nil {
		return ApplyResult{}, err
	}
	if err := m.startProcessLocked(id, rt, meta); err != nil {
		return ApplyResult{}, err
	}
	return ApplyResult{AppliedBy: "restart", Message: "服务已重启"}, nil
}

// Reload 尝试热重载，失败或未运行时回退到重启；禁用实例确保停止。
func (m *Manager) Reload(id string) (ApplyResult, error) {
	rt, meta, err := m.lockInstance(id)
	if err != nil {
		return ApplyResult{}, err
	}
	defer rt.opMu.Unlock()
	if !meta.Enabled {
		_ = m.stopProcessLocked(id, rt)
		return ApplyResult{AppliedBy: "disabled", Message: "实例已禁用"}, nil
	}
	if !m.store.HasConfig(id) {
		return ApplyResult{}, NewAppError(CodeConfigInvalid, "实例 %s 尚未保存配置", id)
	}
	if processRunning(rt) {
		if err := m.reloadConfig(m.store.ConfigPath(id)); err == nil {
			return ApplyResult{AppliedBy: "reload", Message: "热重载已完成"}, nil
		}
	}
	if err := m.stopProcessLocked(id, rt); err != nil {
		return ApplyResult{}, err
	}
	if err := m.startProcessLocked(id, rt, meta); err != nil {
		return ApplyResult{}, err
	}
	return ApplyResult{AppliedBy: "restart", Message: "服务已重启"}, nil
}

// Logs 返回实例最近 500 行日志。
func (m *Manager) Logs(id string) (string, error) {
	if _, err := m.store.GetMeta(id); err != nil {
		return "", err
	}
	return TailLines(m.store.LogPath(id), 500)
}

// ClearLogs 清空实例日志文件。
func (m *Manager) ClearLogs(id string) error {
	if _, err := m.store.GetMeta(id); err != nil {
		return err
	}
	rt := m.getOrCreateRuntime(id)
	rt.opMu.Lock()
	defer rt.opMu.Unlock()
	if rt.logWriter != nil {
		return rt.logWriter.Clear()
	}
	path := m.store.LogPath(id)
	if err := os.Truncate(path, 0); err != nil && !os.IsNotExist(err) {
		return NewAppError(CodeInternalError, "清空日志失败: %v", err)
	}
	return nil
}
