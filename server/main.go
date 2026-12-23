package main

import (
	"context"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

// serverConfig 是服务启动配置，来自 ffos 注入的环境变量与本地默认值。
type serverConfig struct {
	Socket        string // FFOS_APP_SOCKET：Unix socket 监听路径（优先）
	Port          string // FFOS_APP_PORT：TCP 监听端口（仅未设置 SOCKET 时使用，绑定 127.0.0.1）
	DataDir       string // FFOS_APP_DATA_DIR：运行数据目录（日志/pid）
	ConfigDir     string // FFOS_APP_CONFIG_DIR：配置目录（实例元数据/frpc.toml）
	UIDir         string // FFOS_APP_UI_DIR：前端静态目录，默认 ui
	FrpcBin       string // FFOS_APP_FRPC_BIN：frpc 可执行文件路径，默认 bin/frpc
	AdminPortBase int    // FFOS_APP_ADMIN_PORT_BASE：本地管理端口起始值，默认 7400
}

// getenvDefault 读取环境变量，未设置或为空时返回默认值。
func getenvDefault(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// loadServerConfig 从环境变量加载配置并填充本地开发默认值。
func loadServerConfig() serverConfig {
	cfg := serverConfig{
		Socket:    os.Getenv("FFOS_APP_SOCKET"),
		Port:      os.Getenv("FFOS_APP_PORT"),
		DataDir:   os.Getenv("FFOS_APP_DATA_DIR"),
		ConfigDir: os.Getenv("FFOS_APP_CONFIG_DIR"),
		UIDir:     getenvDefault("FFOS_APP_UI_DIR", "ui"),
		FrpcBin:   getenvDefault("FFOS_APP_FRPC_BIN", "bin/frpc"),
	}
	if cfg.DataDir == "" {
		cfg.DataDir = ".ffos-dev/data"
	}
	if cfg.ConfigDir == "" {
		cfg.ConfigDir = ".ffos-dev/config"
	}
	if cfg.Port == "" {
		cfg.Port = "18090"
	}
	cfg.AdminPortBase = 7400
	if raw := os.Getenv("FFOS_APP_ADMIN_PORT_BASE"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 1 && n <= 65535 {
			cfg.AdminPortBase = n
		}
	}
	return cfg
}

// listenUpstream 按 ffos 契约监听 Unix socket 或 127.0.0.1:port。
func listenUpstream(cfg serverConfig) (net.Listener, error) {
	if cfg.Socket != "" {
		if err := os.MkdirAll(filepath.Dir(cfg.Socket), 0o755); err != nil {
			return nil, err
		}
		_ = os.Remove(cfg.Socket)
		return net.Listen("unix", cfg.Socket)
	}
	return net.Listen("tcp", net.JoinHostPort("127.0.0.1", cfg.Port))
}

// main 初始化实例管理器、启动已启用实例并运行 HTTP 服务，收到信号后优雅退出。
func main() {
	cfg := loadServerConfig()
	manager, err := NewManager(cfg.ConfigDir, cfg.DataDir, cfg.FrpcBin, cfg.UIDir, cfg.AdminPortBase)
	if err != nil {
		log.Fatalf("init frpc manager failed: %v", err)
	}
	manager.StartAll()

	ln, err := listenUpstream(cfg)
	if err != nil {
		_ = manager.Close()
		log.Fatalf("listen failed: %v", err)
	}
	srv := &http.Server{
		Handler:           NewHandler(manager, cfg.UIDir),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("serve failed: %v", err)
			stop()
		}
	}()
	log.Printf("ffos frpc listening on %s", ln.Addr())

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	_ = manager.Close()
	if cfg.Socket != "" {
		_ = os.Remove(cfg.Socket)
	}
}
