package main

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func sampleFullConfig() FrpcConfig {
	cfg := DefaultConfig()
	cfg.ServerAddr = "frp.example.com"
	cfg.ServerPort = 7000
	cfg.AuthToken = "a\"b\\c\n中文"
	cfg.Protocol = "quic"
	cfg.WireProtocolEnabled = true
	cfg.WireProtocol = "v2"
	cfg.NatHoleStunServer = "stun.example.com:3478"
	cfg.TCPMux = true
	cfg.HeartbeatInterval = 15
	cfg.HeartbeatTimeout = 45
	cfg.TCPMuxKeepaliveInterval = 20
	cfg.LogLevel = "debug"
	cfg.LogMaxDays = 7
	cfg.Proxies = []ProxyConfig{
		{
			Name: "ssh", Type: "tcp", LocalIP: "127.0.0.1", LocalPort: 22, RemotePort: 7002,
			UseEncryption: true, UseCompression: true, BandwidthLimit: "1MB",
		},
		{
			Name: "dns", Type: "udp", LocalIP: "127.0.0.1", LocalPort: 53, RemotePort: 7003,
		},
		{
			Name: "web", Type: "http", LocalIP: "127.0.0.1", LocalPort: 8080,
			CustomDomains: []string{"a.example.com", "b.example.com"},
			Locations:     []string{"/"},
			HTTPUser:      "u", HTTPPassword: "p\"w",
		},
		{
			Name: "tls", Type: "https", LocalIP: "127.0.0.1", LocalPort: 8443, SubDomain: "tls",
		},
		{
			Name: "secret", Type: "stcp", LocalIP: "127.0.0.1", LocalPort: 2222, SecretKey: "s3cret",
		},
		{
			Name: "p2p", Type: "xtcp", LocalIP: "127.0.0.1", LocalPort: 3389, SecretKey: "k",
		},
	}
	return cfg
}

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.ServerAddr != "127.0.0.1" || cfg.ServerPort != 7000 || cfg.Protocol != "tcp" {
		t.Fatalf("unexpected server defaults: %+v", cfg)
	}
	if cfg.WireProtocol != "v1" || cfg.WireProtocolEnabled {
		t.Fatalf("unexpected wire protocol defaults: %+v", cfg)
	}
	if !cfg.TCPMux || cfg.HeartbeatInterval != 30 || cfg.HeartbeatTimeout != 90 || cfg.TCPMuxKeepaliveInterval != 30 {
		t.Fatalf("unexpected transport defaults: %+v", cfg)
	}
	if cfg.LogLevel != "info" || cfg.LogMaxDays != 3 {
		t.Fatalf("unexpected log defaults: %+v", cfg)
	}
	if len(cfg.Proxies) != 0 {
		t.Fatalf("expected no proxies, got %d", len(cfg.Proxies))
	}
}

func TestConfigRoundTrip(t *testing.T) {
	cfg := sampleFullConfig()
	raw, err := EncodeTOML(cfg, 7410)
	if err != nil {
		t.Fatalf("EncodeTOML: %v", err)
	}
	text := string(raw)
	for _, want := range []string{
		"# 热重载配置，不能删除",
		`webServer.addr = "127.0.0.1"`,
		"webServer.port = 7410",
		"loginFailExit = false",
		"[[proxies]]",
		`customDomains = ["a.example.com", "b.example.com"]`,
		"[proxies.transport]",
		`transport.wireProtocol = "v2"`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("encoded TOML missing %q:\n%s", want, text)
		}
	}
	decoded, err := DecodeTOML(raw)
	if err != nil {
		t.Fatalf("DecodeTOML: %v", err)
	}
	if !reflect.DeepEqual(decoded, cfg) {
		t.Fatalf("round-trip mismatch:\nwant %+v\ngot  %+v\nraw:\n%s", cfg, decoded, text)
	}

	// wireProtocolEnabled=false 时不写 transport.wireProtocol。
	cfg2 := DefaultConfig()
	raw2, err := EncodeTOML(cfg2, 7400)
	if err != nil {
		t.Fatalf("EncodeTOML: %v", err)
	}
	if strings.Contains(string(raw2), "transport.wireProtocol") {
		t.Fatalf("wireProtocol should be omitted when disabled:\n%s", raw2)
	}
	decoded2, err := DecodeTOML(raw2)
	if err != nil {
		t.Fatalf("DecodeTOML: %v", err)
	}
	if !reflect.DeepEqual(decoded2, cfg2) {
		t.Fatalf("default round-trip mismatch:\nwant %+v\ngot  %+v", cfg2, decoded2)
	}
}

func TestProxyValidation(t *testing.T) {
	base := func(p ProxyConfig) FrpcConfig {
		cfg := DefaultConfig()
		cfg.Proxies = []ProxyConfig{p}
		return cfg
	}
	valid := []ProxyConfig{
		{Name: "ssh", Type: "tcp", LocalIP: "127.0.0.1", LocalPort: 22, RemotePort: 7002, BandwidthLimit: "1MB"},
		{Name: "dns", Type: "udp", LocalIP: "127.0.0.1", LocalPort: 53, RemotePort: 5000, BandwidthLimit: "500KB"},
		{Name: "web", Type: "http", LocalIP: "127.0.0.1", LocalPort: 8080, CustomDomains: []string{"a.example.com"}},
		{Name: "tls", Type: "https", LocalIP: "127.0.0.1", LocalPort: 8443, SubDomain: "tls"},
		{Name: "stcp1", Type: "stcp", LocalIP: "127.0.0.1", LocalPort: 2222, SecretKey: "x"},
		{Name: "xtcp1", Type: "xtcp", LocalIP: "127.0.0.1", LocalPort: 3389, SecretKey: "y"},
	}
	for _, p := range valid {
		if err := ValidateConfig(base(p)); err != nil {
			t.Errorf("valid proxy %s/%s rejected: %v", p.Type, p.Name, err)
		}
	}

	invalid := []struct {
		name string
		cfg  FrpcConfig
	}{
		{"empty name", base(ProxyConfig{Name: "", Type: "tcp", LocalIP: "127.0.0.1", LocalPort: 22, RemotePort: 7002})},
		{"chinese name", base(ProxyConfig{Name: "中文名", Type: "tcp", LocalIP: "127.0.0.1", LocalPort: 22, RemotePort: 7002})},
		{"local port 0", base(ProxyConfig{Name: "p", Type: "tcp", LocalIP: "127.0.0.1", LocalPort: 0, RemotePort: 7002})},
		{"local port 65536", base(ProxyConfig{Name: "p", Type: "tcp", LocalIP: "127.0.0.1", LocalPort: 65536, RemotePort: 7002})},
		{"tcp missing remote", base(ProxyConfig{Name: "p", Type: "tcp", LocalIP: "127.0.0.1", LocalPort: 22})},
		{"udp bad remote", base(ProxyConfig{Name: "p", Type: "udp", LocalIP: "127.0.0.1", LocalPort: 53, RemotePort: 70000})},
		{"http no domain", base(ProxyConfig{Name: "p", Type: "http", LocalIP: "127.0.0.1", LocalPort: 8080})},
		{"https no domain", base(ProxyConfig{Name: "p", Type: "https", LocalIP: "127.0.0.1", LocalPort: 8443})},
		{"bad type", base(ProxyConfig{Name: "p", Type: "socks5", LocalIP: "127.0.0.1", LocalPort: 1080})},
		{"lowercase bandwidth", base(ProxyConfig{Name: "p", Type: "tcp", LocalIP: "127.0.0.1", LocalPort: 22, RemotePort: 7002, BandwidthLimit: "1kb"})},
		{"GB bandwidth", base(ProxyConfig{Name: "p", Type: "tcp", LocalIP: "127.0.0.1", LocalPort: 22, RemotePort: 7002, BandwidthLimit: "1GB"})},
		{"decimal bandwidth", base(ProxyConfig{Name: "p", Type: "tcp", LocalIP: "127.0.0.1", LocalPort: 22, RemotePort: 7002, BandwidthLimit: "1.5MB"})},
		{"duplicate names", func() FrpcConfig {
			cfg := DefaultConfig()
			cfg.Proxies = []ProxyConfig{
				{Name: "dup", Type: "tcp", LocalIP: "127.0.0.1", LocalPort: 22, RemotePort: 7002},
				{Name: "dup", Type: "tcp", LocalIP: "127.0.0.1", LocalPort: 23, RemotePort: 7003},
			}
			return cfg
		}()},
		{"server port 0", func() FrpcConfig {
			cfg := DefaultConfig()
			cfg.ServerPort = 0
			return cfg
		}()},
		{"bad protocol", func() FrpcConfig {
			cfg := DefaultConfig()
			cfg.Protocol = "http"
			return cfg
		}()},
		{"bad log level", func() FrpcConfig {
			cfg := DefaultConfig()
			cfg.LogLevel = "verbose"
			return cfg
		}()},
	}
	for _, tc := range invalid {
		err := ValidateConfig(tc.cfg)
		if err == nil {
			t.Errorf("%s: expected error, got nil", tc.name)
			continue
		}
		if got := ErrorCode(err); got != CodeConfigInvalid {
			t.Errorf("%s: error code = %q, want %q (%v)", tc.name, got, CodeConfigInvalid, err)
		}
	}
}

func TestAdvancedFields(t *testing.T) {
	raw, err := EncodeTOML(sampleFullConfig(), 7400)
	if err != nil {
		t.Fatal(err)
	}
	advanced, err := HasAdvancedFields(raw)
	if err != nil {
		t.Fatalf("HasAdvancedFields: %v", err)
	}
	if advanced {
		t.Fatalf("canonical config should not be detected as advanced:\n%s", raw)
	}

	withUser := append([]byte("user = \"bob\"\n"), raw...)
	advanced, err = HasAdvancedFields(withUser)
	if err != nil || !advanced {
		t.Fatalf("user field should be advanced: advanced=%v err=%v", advanced, err)
	}

	withProxyAdvanced := append([]byte{}, raw...)
	withProxyAdvanced = append(withProxyAdvanced, []byte("\nmetadatas = { env = \"test\" }\n")...)
	advanced, err = HasAdvancedFields(withProxyAdvanced)
	if err != nil || !advanced {
		t.Fatalf("proxy metadatas should be advanced: advanced=%v err=%v", advanced, err)
	}
}

func TestValidateRawManaged(t *testing.T) {
	validRaw, err := EncodeTOML(DefaultConfig(), 17400)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateRawManaged(validRaw, 17400); err != nil {
		t.Fatalf("valid raw rejected: %v", err)
	}

	cases := []struct {
		name string
		raw  string
	}{
		{"bad addr", "webServer.addr = \"0.0.0.0\"\nwebServer.port = 17400\nloginFailExit = false\n"},
		{"bad port", "webServer.addr = \"127.0.0.1\"\nwebServer.port = 17401\nloginFailExit = false\n"},
		{"missing loginFailExit", "webServer.addr = \"127.0.0.1\"\nwebServer.port = 17400\n"},
		{"loginFailExit true", "webServer.addr = \"127.0.0.1\"\nwebServer.port = 17400\nloginFailExit = true\n"},
		{"log to set", "webServer.addr = \"127.0.0.1\"\nwebServer.port = 17400\nloginFailExit = false\nlog.to = \"/tmp/frpc.log\"\n"},
	}
	for _, tc := range cases {
		err := ValidateRawManaged([]byte(tc.raw), 17400)
		if err == nil {
			t.Errorf("%s: expected error", tc.name)
			continue
		}
		if got := ErrorCode(err); got != CodeConfigInvalid {
			t.Errorf("%s: code = %q, want %q", tc.name, got, CodeConfigInvalid)
		}
	}
}

func TestPatchHelpers(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Proxies = []ProxyConfig{{Name: "ssh", Type: "tcp", LocalIP: "127.0.0.1", LocalPort: 22, RemotePort: 7002}}
	raw, err := EncodeTOML(cfg, 7400)
	if err != nil {
		t.Fatal(err)
	}
	rawWithComment := append([]byte("# my custom comment\n"), raw...)
	patched, err := PatchLogConfig(rawWithComment, "debug", 10)
	if err != nil {
		t.Fatalf("PatchLogConfig: %v", err)
	}
	if !strings.Contains(string(patched), "# my custom comment") || !strings.Contains(string(patched), "[[proxies]]") {
		t.Fatalf("PatchLogConfig lost content:\n%s", patched)
	}
	cfgOut, err := DecodeTOML(patched)
	if err != nil {
		t.Fatalf("decode patched: %v", err)
	}
	if cfgOut.LogLevel != "debug" || cfgOut.LogMaxDays != 10 {
		t.Fatalf("log config not patched: %+v", cfgOut)
	}

	// 缺失 log 配置项时插入。
	minimal := []byte("serverAddr = \"1.2.3.4\"\nserverPort = 7000\n")
	inserted, err := PatchLogConfig(minimal, "warn", 0)
	if err != nil {
		t.Fatalf("PatchLogConfig insert: %v", err)
	}
	cfgMin, err := DecodeTOML(inserted)
	if err != nil {
		t.Fatalf("decode inserted: %v", err)
	}
	if cfgMin.LogLevel != "warn" || cfgMin.LogMaxDays != 0 {
		t.Fatalf("log config not inserted: %+v\n%s", cfgMin, inserted)
	}

	// PatchManagedFields 改写端口并补齐缺失管理字段。
	managed := PatchManagedFields(minimal, 17401)
	text := string(managed)
	for _, want := range []string{
		`webServer.addr = "127.0.0.1"`,
		"webServer.port = 17401",
		"loginFailExit = false",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("PatchManagedFields missing %q:\n%s", want, text)
		}
	}
	if err := ValidateRawManaged(managed, 17401); err != nil {
		t.Fatalf("patched managed config invalid: %v", err)
	}
}

func TestErrorHelpers(t *testing.T) {
	err := NewAppError(CodeInstanceNotFound, "实例 %s 不存在", "office")
	if err.Error() != "实例 office 不存在" {
		t.Fatalf("unexpected error text: %q", err.Error())
	}
	if ErrorCode(err) != CodeInstanceNotFound {
		t.Fatalf("code = %q", ErrorCode(err))
	}
	if ErrorCode(errors.New("plain")) != CodeInternalError {
		t.Fatalf("plain error should map to internal")
	}
}

func TestPatchManagedFieldsTableSyntax(t *testing.T) {
	raw := []byte(`loginFailExit = false
[webServer]
addr = "127.0.0.1"
port = 17400
[log]
level = "info"
maxDays = 3
`)
	patched := PatchManagedFields(raw, 17450)
	if err := ValidateRawManaged(patched, 17450); err != nil {
		t.Fatalf("ValidateRawManaged after table-syntax patch: %v\n%s", err, patched)
	}
	tc, _, err := decodeRaw(patched)
	if err != nil {
		t.Fatalf("decode patched: %v\n%s", err, patched)
	}
	if tc.WebServer.Port != 17450 || tc.WebServer.Addr != "127.0.0.1" {
		t.Fatalf("webServer = %+v, want addr=127.0.0.1 port=17450\n%s", tc.WebServer, patched)
	}
	logPatched, err := PatchLogConfig(patched, "debug", 7)
	if err != nil {
		t.Fatalf("PatchLogConfig table syntax: %v", err)
	}
	tc2, _, err := decodeRaw(logPatched)
	if err != nil {
		t.Fatalf("decode log patch: %v\n%s", err, logPatched)
	}
	if tc2.Log.Level != "debug" || tc2.Log.MaxDays != 7 {
		t.Fatalf("log = %+v, want debug/7\n%s", tc2.Log, logPatched)
	}
	if err := ValidateRawManaged(logPatched, 17450); err != nil {
		t.Fatalf("ValidateRawManaged after log patch: %v", err)
	}
}

func TestHasAdvancedFieldsEmptyLogTo(t *testing.T) {
	empty := []byte("loginFailExit = false\nlog.to = \"\"\n")
	adv, err := HasAdvancedFields(empty)
	if err != nil {
		t.Fatalf("HasAdvancedFields empty log.to: %v", err)
	}
	if adv {
		t.Fatalf("empty log.to should not be treated as advanced field")
	}
	nonEmpty := []byte("loginFailExit = false\nlog.to = \"/tmp/frpc.log\"\n")
	adv, err = HasAdvancedFields(nonEmpty)
	if err != nil {
		t.Fatalf("HasAdvancedFields non-empty log.to: %v", err)
	}
	if !adv {
		t.Fatalf("non-empty log.to should be treated as advanced field")
	}
}
