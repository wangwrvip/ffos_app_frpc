package main

import "testing"

func TestLoadServerConfigDefaults(t *testing.T) {
	t.Setenv("FFOS_APP_SOCKET", "")
	t.Setenv("FFOS_APP_PORT", "")
	t.Setenv("FFOS_APP_DATA_DIR", "")
	t.Setenv("FFOS_APP_CONFIG_DIR", "")
	t.Setenv("FFOS_APP_UI_DIR", "")
	t.Setenv("FFOS_APP_FRPC_BIN", "")
	t.Setenv("FFOS_APP_ADMIN_PORT_BASE", "")
	cfg := loadServerConfig()
	if cfg.Port != "18090" || cfg.DataDir != ".ffos-dev/data" || cfg.ConfigDir != ".ffos-dev/config" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	if cfg.UIDir != "ui" || cfg.FrpcBin != "bin/frpc" || cfg.AdminPortBase != 7400 {
		t.Fatalf("unexpected asset defaults: %+v", cfg)
	}
}

func TestLoadServerConfigEnv(t *testing.T) {
	t.Setenv("FFOS_APP_SOCKET", "/tmp/test.sock")
	t.Setenv("FFOS_APP_DATA_DIR", "/data")
	t.Setenv("FFOS_APP_CONFIG_DIR", "/conf")
	t.Setenv("FFOS_APP_UI_DIR", "/ui")
	t.Setenv("FFOS_APP_FRPC_BIN", "/bin/frpc")
	t.Setenv("FFOS_APP_ADMIN_PORT_BASE", "17400")
	cfg := loadServerConfig()
	if cfg.Socket != "/tmp/test.sock" || cfg.DataDir != "/data" || cfg.ConfigDir != "/conf" ||
		cfg.UIDir != "/ui" || cfg.FrpcBin != "/bin/frpc" || cfg.AdminPortBase != 17400 {
		t.Fatalf("unexpected env config: %+v", cfg)
	}
}
