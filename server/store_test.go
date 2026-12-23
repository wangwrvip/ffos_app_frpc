package main

import (
	"os"
	"testing"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	st, err := NewStore(t.TempDir(), t.TempDir())
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return st
}

func TestDefaultInstance(t *testing.T) {
	st := newTestStore(t)
	if err := st.EnsureDefault(17400); err != nil {
		t.Fatalf("EnsureDefault: %v", err)
	}
	list, err := st.ListInstances()
	if err != nil {
		t.Fatalf("ListInstances: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("instances = %+v", list)
	}
	meta := list[0]
	if meta.ID != "default" || meta.Name != "default" || !meta.Enabled || meta.WebPort != 17400 {
		t.Fatalf("unexpected default meta: %+v", meta)
	}
	raw, exists, err := st.ReadConfig("default")
	if err != nil || !exists {
		t.Fatalf("default config exists=%v err=%v", exists, err)
	}
	cfg, err := DecodeTOML(raw)
	if err != nil {
		t.Fatalf("decode default config: %v", err)
	}
	if cfg.ServerAddr != "127.0.0.1" || cfg.ServerPort != 7000 {
		t.Fatalf("unexpected default config: %+v", cfg)
	}
	if _, err := os.Stat(st.ConfigPath("default")); err != nil {
		t.Fatalf("config file missing: %v", err)
	}
}

func TestInstanceLifecycle(t *testing.T) {
	st := newTestStore(t)
	if err := st.EnsureDefault(17400); err != nil {
		t.Fatal(err)
	}

	office, err := st.CreateInstance("office", "", 17400)
	if err != nil {
		t.Fatalf("CreateInstance office: %v", err)
	}
	if office.Name != "office" || !office.Enabled || office.WebPort == 17400 {
		t.Fatalf("unexpected office meta: %+v", office)
	}
	if _, exists, err := st.ReadConfig("office"); err != nil || exists {
		t.Fatalf("new instance should not have config yet: exists=%v err=%v", exists, err)
	}

	if _, err := st.CreateInstance("office", "", 17400); ErrorCode(err) != CodeInstanceExists {
		t.Fatalf("duplicate create err = %v (code %q)", err, ErrorCode(err))
	}
	for _, id := range []string{"", "中文", "a/b", "a b", "a.b"} {
		if _, err := st.CreateInstance(id, "", 17400); ErrorCode(err) != CodeInstanceIDInvalid {
			t.Errorf("CreateInstance(%q) code = %q, want %q", id, ErrorCode(err), CodeInstanceIDInvalid)
		}
	}
	if _, err := st.CreateInstance("default", "", 17400); ErrorCode(err) != CodeInstanceExists {
		t.Errorf("create default code = %q, want %q", ErrorCode(err), CodeInstanceExists)
	}

	office.Name = "办公室"
	if err := st.UpdateMeta(office); err != nil {
		t.Fatalf("UpdateMeta: %v", err)
	}
	got, err := st.GetMeta("office")
	if err != nil {
		t.Fatalf("GetMeta: %v", err)
	}
	if got.ID != "office" || got.Name != "办公室" {
		t.Fatalf("unexpected updated meta: %+v", got)
	}

	if err := st.DeleteInstance("default"); ErrorCode(err) != CodeDefaultNotDeletable {
		t.Fatalf("delete default code = %q", ErrorCode(err))
	}
	if err := st.DeleteInstance("office"); err != nil {
		t.Fatalf("DeleteInstance office: %v", err)
	}
	if _, err := st.GetMeta("office"); ErrorCode(err) != CodeInstanceNotFound {
		t.Fatalf("GetMeta after delete code = %q", ErrorCode(err))
	}
	if _, err := os.Stat(st.DataDir("office")); !os.IsNotExist(err) {
		t.Fatalf("data dir should be removed, stat err=%v", err)
	}

	list, err := st.ListInstances()
	if err != nil || len(list) != 1 || list[0].ID != "default" {
		t.Fatalf("list after delete = %+v err=%v", list, err)
	}
}

func TestStoreFilePermissions(t *testing.T) {
	st := newTestStore(t)
	if err := st.EnsureDefault(17400); err != nil {
		t.Fatal(err)
	}
	checkMode := func(path string, want os.FileMode) {
		t.Helper()
		info, err := os.Stat(path)
		if err != nil {
			t.Fatalf("stat %s: %v", path, err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s mode = %o, want %o", path, got, want)
		}
	}
	checkMode(st.DirPath("default"), 0o700)
	checkMode(st.ConfigPath("default"), 0o600)
	checkMode(st.MetaPath("default"), 0o600)

	if err := st.WriteConfig("default", []byte("serverAddr = \"1.2.3.4\"\n")); err != nil {
		t.Fatalf("WriteConfig: %v", err)
	}
	checkMode(st.ConfigPath("default"), 0o600)
}

func TestConfigBackupRestore(t *testing.T) {
	st := newTestStore(t)
	if err := st.EnsureDefault(17400); err != nil {
		t.Fatal(err)
	}
	if err := st.WriteConfig("default", []byte("A")); err != nil {
		t.Fatal(err)
	}
	if err := st.BackupConfig("default"); err != nil {
		t.Fatalf("BackupConfig: %v", err)
	}
	if err := st.WriteConfig("default", []byte("B")); err != nil {
		t.Fatal(err)
	}
	if err := st.RestoreConfigBackup("default"); err != nil {
		t.Fatalf("RestoreConfigBackup: %v", err)
	}
	raw, exists, err := st.ReadConfig("default")
	if err != nil || !exists || string(raw) != "A" {
		t.Fatalf("restored config = %q exists=%v err=%v", raw, exists, err)
	}
}
