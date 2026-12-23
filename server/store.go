package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// InstanceMeta 是实例元数据，持久化在 $FFOS_APP_CONFIG_DIR/instances/<id>/meta.json。
type InstanceMeta struct {
	ID        string `json:"id"`        // 实例 id，创建后不可变；default 为内置默认实例
	Name      string `json:"name"`      // 显示名称，可重命名，不影响 id 与目录
	Enabled   bool   `json:"enabled"`   // 是否启用；禁用时停止进程且启动时跳过
	WebPort   int    `json:"webPort"`   // 本地管理端口（webServer.port，绑定 127.0.0.1）
	CreatedAt string `json:"createdAt"` // RFC3339 创建时间
	UpdatedAt string `json:"updatedAt"` // RFC3339 最近修改时间
}

// 默认实例 id 与实例 id 允许的字符集。
const defaultInstanceID = "default"
const defaultAdminPortRange = 100

var instanceIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// validateInstanceID 校验实例 id，拒绝空值、路径分隔符、中文与超长值。
func validateInstanceID(id string) error {
	if !instanceIDPattern.MatchString(id) {
		return NewAppError(CodeInstanceIDInvalid, "实例 id 仅支持英文、数字、下划线和短横线（1-64 字符）")
	}
	return nil
}

// Store 管理实例配置目录与运行数据目录的持久化（文件权限 0600/目录 0700）。
type Store struct {
	configDir string // 配置根目录（FFOS_APP_CONFIG_DIR）
	dataDir   string // 运行数据根目录（FFOS_APP_DATA_DIR）
}

// NewStore 初始化配置与数据目录结构。
func NewStore(configDir, dataDir string) (*Store, error) {
	if configDir == "" || dataDir == "" {
		return nil, NewAppError(CodeInternalError, "配置目录和数据目录不能为空")
	}
	s := &Store{configDir: configDir, dataDir: dataDir}
	for _, dir := range []string{
		filepath.Join(configDir, "instances"),
		filepath.Join(dataDir, "instances"),
	} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, NewAppError(CodeInternalError, "创建目录失败: %v", err)
		}
	}
	return s, nil
}

// DirPath 返回实例配置目录（instances/<id>）。
func (s *Store) DirPath(id string) string {
	return filepath.Join(s.configDir, "instances", id)
}

// MetaPath 返回实例元数据文件路径。
func (s *Store) MetaPath(id string) string {
	return filepath.Join(s.DirPath(id), "meta.json")
}

// ConfigPath 返回实例的 frpc.toml 路径。
func (s *Store) ConfigPath(id string) string {
	return filepath.Join(s.DirPath(id), "frpc.toml")
}

// BackupPath 返回实例配置备份文件路径。
func (s *Store) BackupPath(id string) string {
	return filepath.Join(s.DirPath(id), "frpc.toml.bak")
}

// DataDir 返回实例运行数据目录（日志、pid）。
func (s *Store) DataDir(id string) string {
	return filepath.Join(s.dataDir, "instances", id)
}

// LogPath 返回实例日志文件路径。
func (s *Store) LogPath(id string) string {
	return filepath.Join(s.DataDir(id), "frpc.log")
}

// PIDPath 返回实例 pid 文件路径。
func (s *Store) PIDPath(id string) string {
	return filepath.Join(s.DataDir(id), "frpc.pid")
}

// atomicWriteFile 通过同目录临时文件 + rename 原子写入，文件权限按 perm 设置。
func atomicWriteFile(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

// writeMetaAtomic 原子写入实例元数据。
func (s *Store) writeMetaAtomic(meta InstanceMeta) error {
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return NewAppError(CodeInternalError, "序列化实例元数据失败: %v", err)
	}
	if err := atomicWriteFile(s.MetaPath(meta.ID), append(data, '\n'), 0o600); err != nil {
		return NewAppError(CodeInternalError, "写入实例元数据失败: %v", err)
	}
	return nil
}

// EnsureDefault 确保 default 实例存在并拥有默认 frpc.toml；缺失时自动创建。
func (s *Store) EnsureDefault(adminPortBase int) error {
	if adminPortBase < 1 || adminPortBase > 65535 {
		adminPortBase = 7400
	}
	meta, err := s.GetMeta(defaultInstanceID)
	if err != nil {
		if ErrorCode(err) != CodeInstanceNotFound {
			return err
		}
		now := time.Now().UTC().Format(time.RFC3339)
		meta = InstanceMeta{
			ID:        defaultInstanceID,
			Name:      defaultInstanceID,
			Enabled:   true,
			WebPort:   adminPortBase,
			CreatedAt: now,
			UpdatedAt: now,
		}
		if err := s.writeMetaAtomic(meta); err != nil {
			return err
		}
	} else if meta.WebPort <= 0 {
		meta.WebPort = adminPortBase
		meta.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		if err := s.writeMetaAtomic(meta); err != nil {
			return err
		}
	}
	if _, exists, err := s.ReadConfig(defaultInstanceID); err != nil {
		return err
	} else if !exists {
		raw, err := EncodeTOML(DefaultConfig(), meta.WebPort)
		if err != nil {
			return err
		}
		if err := s.WriteConfig(defaultInstanceID, raw); err != nil {
			return err
		}
	}
	return nil
}

// ListInstances 返回全部实例元数据，default 在前，其余按 id 升序。
func (s *Store) ListInstances() ([]InstanceMeta, error) {
	instancesDir := filepath.Join(s.configDir, "instances")
	entries, err := os.ReadDir(instancesDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []InstanceMeta{}, nil
		}
		return nil, NewAppError(CodeInternalError, "读取实例目录失败: %v", err)
	}
	out := make([]InstanceMeta, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		id := entry.Name()
		meta, err := s.GetMeta(id)
		if err != nil {
			if ErrorCode(err) == CodeInstanceNotFound {
				continue
			}
			return nil, err
		}
		out = append(out, meta)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ID == defaultInstanceID {
			return out[j].ID != defaultInstanceID
		}
		if out[j].ID == defaultInstanceID {
			return false
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// GetMeta 读取实例元数据；实例不存在返回 INSTANCE_NOT_FOUND。
func (s *Store) GetMeta(id string) (InstanceMeta, error) {
	if err := validateInstanceID(id); err != nil {
		return InstanceMeta{}, err
	}
	data, err := os.ReadFile(s.MetaPath(id))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return InstanceMeta{}, NewAppError(CodeInstanceNotFound, "实例 %s 不存在", id)
		}
		return InstanceMeta{}, NewAppError(CodeInternalError, "读取实例元数据失败: %v", err)
	}
	var meta InstanceMeta
	if err := json.Unmarshal(data, &meta); err != nil {
		return InstanceMeta{}, NewAppError(CodeInternalError, "解析实例元数据失败: %v", err)
	}
	if meta.ID == "" {
		meta.ID = id
	}
	if meta.Name == "" {
		meta.Name = meta.ID
	}
	return meta, nil
}

// nextUnusedWebPort 在 adminPortBase 起 100 个端口内寻找未被元数据占用的端口。
func (s *Store) nextUnusedWebPort(adminPortBase int) (int, error) {
	list, err := s.ListInstances()
	if err != nil {
		return 0, err
	}
	used := make(map[int]bool, len(list))
	for _, m := range list {
		used[m.WebPort] = true
	}
	for port := adminPortBase; port < adminPortBase+defaultAdminPortRange && port <= 65535; port++ {
		if !used[port] {
			return port, nil
		}
	}
	return 0, NewAppError(CodeInternalError, "没有可用的本地管理端口（%d-%d）", adminPortBase, adminPortBase+defaultAdminPortRange-1)
}

// CreateInstance 新建实例（仅创建元数据目录，首次保存时生成 frpc.toml）。
func (s *Store) CreateInstance(id, name string, adminPortBase int) (InstanceMeta, error) {
	if err := validateInstanceID(id); err != nil {
		return InstanceMeta{}, err
	}
	if _, err := s.GetMeta(id); err == nil {
		return InstanceMeta{}, NewAppError(CodeInstanceExists, "实例 %s 已存在", id)
	} else if ErrorCode(err) != CodeInstanceNotFound {
		return InstanceMeta{}, err
	}
	if name = strings.TrimSpace(name); name == "" {
		name = id
	}
	port, err := s.nextUnusedWebPort(adminPortBase)
	if err != nil {
		return InstanceMeta{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	meta := InstanceMeta{
		ID:        id,
		Name:      name,
		Enabled:   true,
		WebPort:   port,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := os.MkdirAll(s.DirPath(id), 0o700); err != nil {
		return InstanceMeta{}, NewAppError(CodeInternalError, "创建实例目录失败: %v", err)
	}
	if err := s.writeMetaAtomic(meta); err != nil {
		return InstanceMeta{}, err
	}
	return meta, nil
}

// UpdateMeta 更新并保存实例元数据（保留创建时间，刷新更新时间）。
func (s *Store) UpdateMeta(meta InstanceMeta) error {
	if err := validateInstanceID(meta.ID); err != nil {
		return err
	}
	existing, err := s.GetMeta(meta.ID)
	if err != nil {
		return err
	}
	if meta.CreatedAt == "" {
		meta.CreatedAt = existing.CreatedAt
	}
	meta.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	return s.writeMetaAtomic(meta)
}

// DeleteInstance 删除实例的配置目录与运行数据目录；default 不可删除。
func (s *Store) DeleteInstance(id string) error {
	if err := validateInstanceID(id); err != nil {
		return err
	}
	if id == defaultInstanceID {
		return NewAppError(CodeDefaultNotDeletable, "默认配置不能删除")
	}
	if _, err := s.GetMeta(id); err != nil {
		return err
	}
	if err := os.RemoveAll(s.DataDir(id)); err != nil {
		return NewAppError(CodeInternalError, "删除实例数据失败: %v", err)
	}
	// 先删除运行数据再删除配置目录：配置目录含 meta.json，最后删除可避免实例半消失。
	if err := os.RemoveAll(s.DirPath(id)); err != nil {
		return NewAppError(CodeInternalError, "删除实例配置失败: %v", err)
	}
	return nil
}

// ReadConfig 读取实例 frpc.toml；文件不存在返回 (nil, false, nil)。
func (s *Store) ReadConfig(id string) ([]byte, bool, error) {
	if err := validateInstanceID(id); err != nil {
		return nil, false, err
	}
	data, err := os.ReadFile(s.ConfigPath(id))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, NewAppError(CodeInternalError, "读取配置文件失败: %v", err)
	}
	return data, true, nil
}

// WriteConfig 原子写入实例 frpc.toml（0600）。
func (s *Store) WriteConfig(id string, raw []byte) error {
	if err := validateInstanceID(id); err != nil {
		return err
	}
	if err := atomicWriteFile(s.ConfigPath(id), raw, 0o600); err != nil {
		return NewAppError(CodeInternalError, "写入配置文件失败: %v", err)
	}
	return nil
}

// BackupConfig 将当前 frpc.toml 备份为 frpc.toml.bak；没有配置文件时为空操作。
func (s *Store) BackupConfig(id string) error {
	raw, exists, err := s.ReadConfig(id)
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}
	if err := atomicWriteFile(s.BackupPath(id), raw, 0o600); err != nil {
		return NewAppError(CodeInternalError, "备份配置文件失败: %v", err)
	}
	return nil
}

// RestoreConfigBackup 从 frpc.toml.bak 恢复配置；没有备份时返回错误。
func (s *Store) RestoreConfigBackup(id string) error {
	if err := validateInstanceID(id); err != nil {
		return err
	}
	raw, err := os.ReadFile(s.BackupPath(id))
	if err != nil {
		return NewAppError(CodeInternalError, "没有可恢复的配置备份: %v", err)
	}
	if err := s.WriteConfig(id, raw); err != nil {
		return err
	}
	return nil
}

// HasConfig 返回实例是否已创建 frpc.toml。
func (s *Store) HasConfig(id string) bool {
	_, err := os.Stat(s.ConfigPath(id))
	return err == nil
}

// String 便于测试与日志描述 Store 根目录。
func (s *Store) String() string {
	return fmt.Sprintf("config=%s data=%s", s.configDir, s.dataDir)
}
