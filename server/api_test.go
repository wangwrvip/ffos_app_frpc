package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestAPI(t *testing.T, uiDir string) (*testManagerEnv, *httptest.Server) {
	t.Helper()
	env := setupTestManager(t)
	env.m.StartAll()
	if uiDir == "" {
		uiDir = t.TempDir()
	}
	srv := httptest.NewServer(NewHandler(env.m, uiDir))
	t.Cleanup(srv.Close)
	return env, srv
}

func doRequest(t *testing.T, client *http.Client, method, url string, body any) (int, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp.StatusCode, data
}

func decodeJSON(t *testing.T, data []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("decode json %q: %v", data, err)
	}
	return m
}

func TestAPIEndpoints(t *testing.T) {
	env, srv := newTestAPI(t, "")
	client := srv.Client()
	base := srv.URL

	if code, data := doRequest(t, client, "GET", base+"/api/healthz", nil); code != 200 {
		t.Fatalf("healthz status %d body %s", code, data)
	}
	code, data := doRequest(t, client, "GET", base+"/api/instances", nil)
	if code != 200 {
		t.Fatalf("list status %d body %s", code, data)
	}
	listBody := decodeJSON(t, data)
	instances, _ := listBody["instances"].([]any)
	if len(instances) != 1 {
		t.Fatalf("instances = %#v", listBody)
	}
	first, _ := instances[0].(map[string]any)
	if first["id"] != "default" || first["isDefault"] != true {
		t.Fatalf("default instance = %#v", first)
	}

	// 创建实例与重复/非法错误。
	code, data = doRequest(t, client, "POST", base+"/api/instances", map[string]any{"id": "office", "name": "Office"})
	if code != 200 || decodeJSON(t, data)["success"] != true {
		t.Fatalf("create status %d body %s", code, data)
	}
	code, data = doRequest(t, client, "POST", base+"/api/instances", map[string]any{"id": "office"})
	if code != 409 || decodeJSON(t, data)["code"] != CodeInstanceExists {
		t.Fatalf("duplicate create status %d body %s", code, data)
	}
	code, data = doRequest(t, client, "POST", base+"/api/instances", map[string]any{"id": "bad/id"})
	if code != 400 || decodeJSON(t, data)["code"] != CodeInstanceIDInvalid {
		t.Fatalf("invalid create status %d body %s", code, data)
	}

	// 保存配置并读取结构化配置 / 原文。
	cfg := DefaultConfig()
	cfg.Proxies = []ProxyConfig{{Name: "ssh", Type: "tcp", LocalIP: "127.0.0.1", LocalPort: 22, RemotePort: 7002}}
	code, data = doRequest(t, client, "PUT", base+"/api/instances/office/config", map[string]any{
		"applyMode": "restart", "serverAddr": cfg.ServerAddr, "serverPort": cfg.ServerPort,
		"protocol": cfg.Protocol, "tcpMux": true, "heartbeatInterval": 30, "heartbeatTimeout": 90,
		"tcpMuxKeepaliveInterval": 30, "logLevel": "info", "logMaxDays": 3, "proxies": cfg.Proxies,
	})
	if code != 200 || decodeJSON(t, data)["success"] != true {
		t.Fatalf("save config status %d body %s", code, data)
	}
	code, data = doRequest(t, client, "GET", base+"/api/instances/office/config", nil)
	if code != 200 {
		t.Fatalf("get config status %d body %s", code, data)
	}
	gotCfg := decodeJSON(t, data)
	if gotCfg["serverAddr"] != "127.0.0.1" || gotCfg["id"] != "office" || gotCfg["enabled"] != true {
		t.Fatalf("get config body = %#v", gotCfg)
	}
	code, rawData := doRequest(t, client, "GET", base+"/api/instances/office/raw", nil)
	if code != 200 || !strings.Contains(string(rawData), `name = "ssh"`) {
		t.Fatalf("get raw status %d body %s", code, rawData)
	}

	// 原文保存与日志配置。
	newRaw := string(rawData) + "\n# edited\n"
	code, data = doRequest(t, client, "PUT", base+"/api/instances/office/raw", map[string]any{"config": newRaw, "applyMode": "restart"})
	if code != 200 || decodeJSON(t, data)["success"] != true {
		t.Fatalf("save raw status %d body %s", code, data)
	}
	code, data = doRequest(t, client, "PUT", base+"/api/instances/office/log-config", map[string]any{"logLevel": "debug", "logMaxDays": 7})
	if code != 200 || decodeJSON(t, data)["success"] != true {
		t.Fatalf("log-config status %d body %s", code, data)
	}
	_, rawData = doRequest(t, client, "GET", base+"/api/instances/office/raw", nil)
	if !strings.Contains(string(rawData), `log.level = "debug"`) || !strings.Contains(string(rawData), "log.maxDays = 7") {
		t.Fatalf("log config not applied:\n%s", rawData)
	}

	// 状态、重启、重载。
	waitFor(t, "office API running", func() bool {
		code, data := doRequest(t, client, "GET", base+"/api/instances/office/status", nil)
		if code != 200 {
			return false
		}
		body := decodeJSON(t, data)
		return body["success"] == true && body["running"] == true
	})
	if code, data = doRequest(t, client, "POST", base+"/api/instances/office/restart", nil); code != 200 {
		t.Fatalf("restart status %d body %s", code, data)
	}
	if code, data = doRequest(t, client, "POST", base+"/api/instances/office/reload", nil); code != 200 {
		t.Fatalf("reload status %d body %s", code, data)
	}

	// 日志接口。
	for i := 0; i < 520; i++ {
		env.m.appendManagerLog("office", "line test")
	}
	code, logData := doRequest(t, client, "GET", base+"/api/instances/office/logs", nil)
	if code != 200 {
		t.Fatalf("logs status %d", code)
	}
	lines := strings.Split(strings.TrimSpace(string(logData)), "\n")
	if len(lines) > 500 || len(lines) == 0 {
		t.Fatalf("logs lines = %d", len(lines))
	}
	if code, data = doRequest(t, client, "DELETE", base+"/api/instances/office/logs", nil); code != 200 {
		t.Fatalf("clear logs status %d body %s", code, data)
	}
	_, logData = doRequest(t, client, "GET", base+"/api/instances/office/logs", nil)
	if len(logData) != 0 {
		t.Fatalf("logs after clear = %q", logData)
	}

	// 重命名、禁用/启用、删除。
	code, data = doRequest(t, client, "PATCH", base+"/api/instances/office", map[string]any{"name": "办公室"})
	if code != 200 || decodeJSON(t, data)["success"] != true {
		t.Fatalf("rename status %d body %s", code, data)
	}
	code, data = doRequest(t, client, "PATCH", base+"/api/instances/office", map[string]any{"enabled": false})
	if code != 200 || !strings.Contains(decodeJSON(t, data)["message"].(string), "已禁用") {
		t.Fatalf("disable status %d body %s", code, data)
	}
	code, data = doRequest(t, client, "PATCH", base+"/api/instances/office", map[string]any{"enabled": true})
	if code != 200 {
		t.Fatalf("enable status %d body %s", code, data)
	}
	code, data = doRequest(t, client, "DELETE", base+"/api/instances/office", nil)
	if code != 200 {
		t.Fatalf("delete status %d body %s", code, data)
	}
	code, data = doRequest(t, client, "GET", base+"/api/instances/office/config", nil)
	if code != 404 || decodeJSON(t, data)["code"] != CodeInstanceNotFound {
		t.Fatalf("get deleted status %d body %s", code, data)
	}
	code, data = doRequest(t, client, "DELETE", base+"/api/instances/default", nil)
	if code != 409 || decodeJSON(t, data)["code"] != CodeDefaultNotDeletable {
		t.Fatalf("delete default status %d body %s", code, data)
	}

	// 未知接口与非法 JSON。
	code, data = doRequest(t, client, "GET", base+"/api/unknown", nil)
	if code != 404 || decodeJSON(t, data)["success"] != false {
		t.Fatalf("unknown api status %d body %s", code, data)
	}
	req, _ := http.NewRequest("POST", base+"/api/instances", strings.NewReader("{bad json"))
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	data, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 400 || decodeJSON(t, data)["code"] != CodeInvalidRequest {
		t.Fatalf("bad json status %d body %s", resp.StatusCode, data)
	}
}

func TestStaticServing(t *testing.T) {
	uiDir := t.TempDir()
	files := map[string]string{
		"index.html":         `<!doctype html><link rel="stylesheet" href="./styles.css"><script type="module" src="./app.js"></script>`,
		"styles.css":         "body{color:#111}",
		"app.js":             "export const x = 1;",
		"locales/zh-CN.json": `{"ui":{"appTitle":"frpc"}}`,
	}
	for name, content := range files {
		path := filepath.Join(uiDir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_, srv := newTestAPI(t, uiDir)
	client := srv.Client()
	for _, path := range []string{"/", "/styles.css", "/app.js", "/locales/zh-CN.json"} {
		code, data := doRequest(t, client, "GET", srv.URL+path, nil)
		if code != 200 || len(data) == 0 {
			t.Errorf("GET %s status=%d body=%q", path, code, data)
		}
	}
	code, data := doRequest(t, client, "GET", srv.URL+"/api/unknown", nil)
	if code != 404 || decodeJSON(t, data)["success"] != false {
		t.Fatalf("unknown api should be JSON 404: status=%d body=%s", code, data)
	}
	_, indexData := doRequest(t, client, "GET", srv.URL+"/", nil)
	if strings.Contains(string(indexData), "http://") || strings.Contains(string(indexData), "https://") {
		t.Fatalf("index references external resources: %s", indexData)
	}
}

func TestLogsAndLogConfig(t *testing.T) {
	env, srv := newTestAPI(t, "")
	client := srv.Client()
	for i := 0; i < 600; i++ {
		env.m.appendManagerLog("default", "test-line")
	}
	code, data := doRequest(t, client, "GET", srv.URL+"/api/instances/default/logs", nil)
	if code != 200 {
		t.Fatalf("logs status %d", code)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) > 500 || len(lines) == 0 {
		t.Fatalf("logs line count = %d", len(lines))
	}
	if code, data = doRequest(t, client, "DELETE", srv.URL+"/api/instances/default/logs", nil); code != 200 {
		t.Fatalf("clear status %d body %s", code, data)
	}
	_, data = doRequest(t, client, "GET", srv.URL+"/api/instances/default/logs", nil)
	if len(data) != 0 {
		t.Fatalf("logs after clear = %q", data)
	}
	code, data = doRequest(t, client, "PUT", srv.URL+"/api/instances/default/log-config", map[string]any{"logLevel": "warn", "logMaxDays": 7})
	if code != 200 {
		t.Fatalf("log-config status %d body %s", code, data)
	}
	_, raw := doRequest(t, client, "GET", srv.URL+"/api/instances/default/raw", nil)
	text := string(raw)
	if !strings.Contains(text, `log.level = "warn"`) || !strings.Contains(text, "log.maxDays = 7") {
		t.Fatalf("log config not reflected:\n%s", text)
	}
	if !strings.Contains(text, `serverAddr = "127.0.0.1"`) {
		t.Fatalf("log config save lost serverAddr:\n%s", text)
	}
}
