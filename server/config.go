package main

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"
)

// FrpcConfig 是结构化配置模型（与 GET/PUT /api/instances/{id}/config 的 JSON 字段一致）。
type FrpcConfig struct {
	ID                      string        `json:"id"`
	Enabled                 bool          `json:"enabled"`
	ServerAddr              string        `json:"serverAddr"`
	ServerPort              int           `json:"serverPort"`
	AuthToken               string        `json:"authToken"`
	Protocol                string        `json:"protocol"`
	WireProtocolEnabled     bool          `json:"wireProtocolEnabled"`
	WireProtocol            string        `json:"wireProtocol"`
	NatHoleStunServer       string        `json:"natHoleStunServer"`
	TCPMux                  bool          `json:"tcpMux"`
	HeartbeatInterval       int           `json:"heartbeatInterval"`
	HeartbeatTimeout        int           `json:"heartbeatTimeout"`
	TCPMuxKeepaliveInterval int           `json:"tcpMuxKeepaliveInterval"`
	LogLevel                string        `json:"logLevel"`
	LogMaxDays              int           `json:"logMaxDays"`
	Proxies                 []ProxyConfig `json:"proxies"`
}

// ProxyConfig 是单个代理的配置模型；字段与 frpc.toml 的 [[proxies]] 对应。
type ProxyConfig struct {
	Name           string   `json:"name"`
	Type           string   `json:"type"`
	LocalIP        string   `json:"localIP"`
	LocalPort      int      `json:"localPort"`
	RemotePort     int      `json:"remotePort,omitempty"`
	CustomDomains  []string `json:"customDomains,omitempty"`
	SubDomain      string   `json:"subDomain,omitempty"`
	Locations      []string `json:"locations,omitempty"`
	HTTPUser       string   `json:"httpUser,omitempty"`
	HTTPPassword   string   `json:"httpPassword,omitempty"`
	SecretKey      string   `json:"secretKey,omitempty"`
	UseEncryption  bool     `json:"useEncryption"`
	UseCompression bool     `json:"useCompression"`
	BandwidthLimit string   `json:"bandwidthLimit,omitempty"`
}

// 配置默认值常量（与飞牛参考应用一致）。
const (
	defaultServerAddr       = "127.0.0.1"
	defaultServerPort       = 7000
	defaultProtocol         = "tcp"
	defaultWireProtocol     = "v1"
	defaultHeartbeat        = 30
	defaultHeartbeatTimeout = 90
	defaultMuxKeepalive     = 30
	defaultLogLevel         = "info"
	defaultLogMaxDays       = 3
	defaultLocalIP          = "127.0.0.1"
)

var (
	// proxyNamePattern 约束代理名称：仅英文、数字、点、下划线与短横线（不支持中文）。
	proxyNamePattern = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	// bandwidthPattern 约束带宽限制：数字 + 大写 KB/MB。
	bandwidthPattern = regexp.MustCompile(`^[0-9]+(KB|MB)$`)
)

// DefaultConfig 返回新建/未配置实例的默认结构化配置。
func DefaultConfig() FrpcConfig {
	return FrpcConfig{
		ServerAddr:              defaultServerAddr,
		ServerPort:              defaultServerPort,
		Protocol:                defaultProtocol,
		WireProtocolEnabled:     false,
		WireProtocol:            defaultWireProtocol,
		TCPMux:                  true,
		HeartbeatInterval:       defaultHeartbeat,
		HeartbeatTimeout:        defaultHeartbeatTimeout,
		TCPMuxKeepaliveInterval: defaultMuxKeepalive,
		LogLevel:                defaultLogLevel,
		LogMaxDays:              defaultLogMaxDays,
		Proxies:                 []ProxyConfig{},
	}
}

// tomlRawConfig 是解析 frpc.toml 的内部结构（字段均用 toml tag 对应配置文件）。
type tomlRawConfig struct {
	ServerAddr        string         `toml:"serverAddr"`
	ServerPort        int            `toml:"serverPort"`
	Auth              tomlRawAuth    `toml:"auth"`
	NatHoleStunServer string         `toml:"natHoleStunServer"`
	LoginFailExit     bool           `toml:"loginFailExit"`
	WebServer         tomlRawWebSrv  `toml:"webServer"`
	Transport         tomlRawTransp  `toml:"transport"`
	Log               tomlRawLog     `toml:"log"`
	Proxies           []tomlRawProxy `toml:"proxies"`
}

type tomlRawAuth struct {
	Token string `toml:"token"`
}

type tomlRawWebSrv struct {
	Addr string `toml:"addr"`
	Port int    `toml:"port"`
}

type tomlRawTransp struct {
	Protocol                string `toml:"protocol"`
	WireProtocol            string `toml:"wireProtocol"`
	TCPMux                  bool   `toml:"tcpMux"`
	HeartbeatInterval       int    `toml:"heartbeatInterval"`
	HeartbeatTimeout        int    `toml:"heartbeatTimeout"`
	TCPMuxKeepaliveInterval int    `toml:"tcpMuxKeepaliveInterval"`
}

type tomlRawLog struct {
	Level   string `toml:"level"`
	MaxDays int    `toml:"maxDays"`
	To      string `toml:"to"`
}

type tomlRawProxy struct {
	Name          string         `toml:"name"`
	Type          string         `toml:"type"`
	LocalIP       string         `toml:"localIP"`
	LocalPort     int            `toml:"localPort"`
	RemotePort    int            `toml:"remotePort"`
	CustomDomains []string       `toml:"customDomains"`
	SubDomain     string         `toml:"subdomain"`
	Locations     []string       `toml:"locations"`
	HTTPUser      string         `toml:"httpUser"`
	HTTPPassword  string         `toml:"httpPassword"`
	SecretKey     string         `toml:"secretKey"`
	Transport     tomlRawProxyTr `toml:"transport"`
}

type tomlRawProxyTr struct {
	UseEncryption  bool   `toml:"useEncryption"`
	UseCompression bool   `toml:"useCompression"`
	BandwidthLimit string `toml:"bandwidthLimit"`
}

// decodeRaw 同时解析类型化结构与非类型化 map（用于区分缺省字段与显式零值及高级字段检查）。
func decodeRaw(raw []byte) (tomlRawConfig, map[string]any, error) {
	var tc tomlRawConfig
	if _, err := toml.Decode(string(raw), &tc); err != nil {
		return tc, nil, NewAppError(CodeConfigInvalid, "解析 TOML 配置失败: %v", err)
	}
	var doc map[string]any
	if _, err := toml.Decode(string(raw), &doc); err != nil {
		return tc, nil, NewAppError(CodeConfigInvalid, "解析 TOML 配置失败: %v", err)
	}
	return tc, doc, nil
}

// mapValue 从 map[string]any 中读取嵌套表，兼容 BurntSushi 返回的 map 类型。
func mapValue(m map[string]any, keys ...string) (map[string]any, bool) {
	var cur any = m
	for _, key := range keys {
		cm, ok := asStringMap(cur)
		if !ok {
			return nil, false
		}
		next, exists := cm[key]
		if !exists {
			return nil, false
		}
		cur = next
	}
	res, ok := asStringMap(cur)
	return res, ok
}

// asStringMap 把 any 归一成 map[string]any；不是表时返回 false。
func asStringMap(v any) (map[string]any, bool) {
	if m, ok := v.(map[string]any); ok {
		return m, true
	}
	return nil, false
}

// intFromAny 把 BurntSushi 解析出的整数值转成 int。
func intFromAny(v any) (int, bool) {
	switch n := v.(type) {
	case int64:
		return int(n), true
	case int:
		return n, true
	case int32:
		return int(n), true
	case int16:
		return int(n), true
	case int8:
		return int(n), true
	case uint64:
		return int(n), true
	case uint32:
		return int(n), true
	default:
		return 0, false
	}
}

// DecodeTOML 将 frpc.toml 原文解析为结构化配置；缺失字段回填默认值。
func DecodeTOML(raw []byte) (FrpcConfig, error) {
	tc, doc, err := decodeRaw(raw)
	if err != nil {
		return FrpcConfig{}, err
	}
	cfg := DefaultConfig()
	if strings.TrimSpace(tc.ServerAddr) != "" {
		cfg.ServerAddr = tc.ServerAddr
	}
	if tc.ServerPort != 0 {
		cfg.ServerPort = tc.ServerPort
	}
	cfg.AuthToken = tc.Auth.Token
	if strings.TrimSpace(tc.NatHoleStunServer) != "" {
		cfg.NatHoleStunServer = tc.NatHoleStunServer
	}
	if strings.TrimSpace(tc.Transport.Protocol) != "" {
		cfg.Protocol = tc.Transport.Protocol
	}
	if strings.TrimSpace(tc.Transport.WireProtocol) != "" {
		cfg.WireProtocolEnabled = true
		cfg.WireProtocol = tc.Transport.WireProtocol
	} else {
		cfg.WireProtocolEnabled = false
		cfg.WireProtocol = defaultWireProtocol
	}
	// tcpMux/心跳/日志天数用 map 判断是否存在，避免显式 false/0 被默认值覆盖。
	if tm, ok := mapValue(doc, "transport"); ok {
		if v, exists := tm["tcpMux"]; exists {
			if b, ok := v.(bool); ok {
				cfg.TCPMux = b
			}
		}
		if v, exists := tm["heartbeatInterval"]; exists {
			if n, ok := intFromAny(v); ok {
				cfg.HeartbeatInterval = n
			}
		}
		if v, exists := tm["heartbeatTimeout"]; exists {
			if n, ok := intFromAny(v); ok {
				cfg.HeartbeatTimeout = n
			}
		}
		if v, exists := tm["tcpMuxKeepaliveInterval"]; exists {
			if n, ok := intFromAny(v); ok {
				cfg.TCPMuxKeepaliveInterval = n
			}
		}
	}
	if strings.TrimSpace(tc.Log.Level) != "" {
		cfg.LogLevel = tc.Log.Level
	}
	if lm, ok := mapValue(doc, "log"); ok {
		if v, exists := lm["maxDays"]; exists {
			if n, ok := intFromAny(v); ok {
				cfg.LogMaxDays = n
			}
		}
	}
	cfg.Proxies = make([]ProxyConfig, 0, len(tc.Proxies))
	for _, p := range tc.Proxies {
		localIP := strings.TrimSpace(p.LocalIP)
		if localIP == "" {
			localIP = defaultLocalIP
		}
		var domains, locations []string
		if len(p.CustomDomains) > 0 {
			domains = append([]string(nil), p.CustomDomains...)
		}
		if len(p.Locations) > 0 {
			locations = append([]string(nil), p.Locations...)
		}
		cfg.Proxies = append(cfg.Proxies, ProxyConfig{
			Name:           p.Name,
			Type:           strings.ToLower(strings.TrimSpace(p.Type)),
			LocalIP:        localIP,
			LocalPort:      p.LocalPort,
			RemotePort:     p.RemotePort,
			CustomDomains:  domains,
			SubDomain:      p.SubDomain,
			Locations:      locations,
			HTTPUser:       p.HTTPUser,
			HTTPPassword:   p.HTTPPassword,
			SecretKey:      p.SecretKey,
			UseEncryption:  p.Transport.UseEncryption,
			UseCompression: p.Transport.UseCompression,
			BandwidthLimit: p.Transport.BandwidthLimit,
		})
	}
	return cfg, nil
}

// ValidateConfig 校验结构化配置；错误统一返回 CONFIG_INVALID。
func ValidateConfig(cfg FrpcConfig) error {
	if strings.TrimSpace(cfg.ServerAddr) == "" {
		return NewAppError(CodeConfigInvalid, "服务器地址不能为空")
	}
	if cfg.ServerPort < 1 || cfg.ServerPort > 65535 {
		return NewAppError(CodeConfigInvalid, "端口格式错误")
	}
	switch cfg.Protocol {
	case "tcp", "quic", "kcp", "websocket", "wss":
	default:
		return NewAppError(CodeConfigInvalid, "不支持的传输协议: %s", cfg.Protocol)
	}
	if cfg.WireProtocol != "" && cfg.WireProtocol != "v1" && cfg.WireProtocol != "v2" {
		return NewAppError(CodeConfigInvalid, "不支持的线路协议: %s", cfg.WireProtocol)
	}
	switch cfg.LogLevel {
	case "trace", "debug", "info", "warn", "error":
	default:
		return NewAppError(CodeConfigInvalid, "不支持的日志级别: %s", cfg.LogLevel)
	}
	if cfg.LogMaxDays < 0 {
		return NewAppError(CodeConfigInvalid, "日志保留天数不能为负数")
	}
	seen := make(map[string]bool, len(cfg.Proxies))
	for i, p := range cfg.Proxies {
		if err := validateProxy(i, p); err != nil {
			return err
		}
		if seen[p.Name] {
			return NewAppError(CodeConfigInvalid, "代理名称已存在: %s", p.Name)
		}
		seen[p.Name] = true
	}
	return nil
}

// validateProxy 校验单个代理配置。
func validateProxy(index int, p ProxyConfig) error {
	if strings.TrimSpace(p.Name) == "" {
		return NewAppError(CodeConfigInvalid, "第 %d 个代理名称不能为空", index+1)
	}
	if !proxyNamePattern.MatchString(p.Name) {
		return NewAppError(CodeConfigInvalid, "代理名称 %q 仅支持英文、数字、点、下划线和短横线", p.Name)
	}
	switch p.Type {
	case "tcp", "udp", "http", "https", "stcp", "xtcp":
	default:
		return NewAppError(CodeConfigInvalid, "代理 %s 的类型不支持: %s", p.Name, p.Type)
	}
	if strings.TrimSpace(p.LocalIP) == "" {
		return NewAppError(CodeConfigInvalid, "代理 %s 本地 IP 不能为空", p.Name)
	}
	if p.LocalPort < 1 || p.LocalPort > 65535 {
		return NewAppError(CodeConfigInvalid, "代理 %s 本地端口必须在 1-65535 之间", p.Name)
	}
	switch p.Type {
	case "tcp", "udp":
		if p.RemotePort < 1 || p.RemotePort > 65535 {
			return NewAppError(CodeConfigInvalid, "代理 %s 远程端口必须在 1-65535 之间", p.Name)
		}
	case "http", "https":
		hasDomain := strings.TrimSpace(p.SubDomain) != ""
		if !hasDomain {
			for _, d := range p.CustomDomains {
				if strings.TrimSpace(d) != "" {
					hasDomain = true
					break
				}
			}
		}
		if !hasDomain {
			return NewAppError(CodeConfigInvalid, "HTTP/HTTPS 代理 %s 必须填写域名（子域名或自定义域名）", p.Name)
		}
	}
	if p.BandwidthLimit != "" && !bandwidthPattern.MatchString(p.BandwidthLimit) {
		return NewAppError(CodeConfigInvalid, "代理 %s 的带宽限制单位必须为 KB/MB（如 1MB, 500KB）", p.Name)
	}
	return nil
}

// quoteTOML 输出 TOML 基本字符串字面量，转义反斜杠、引号与控制字符。
func quoteTOML(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		default:
			if r < 0x20 || r == 0x7f {
				fmt.Fprintf(&b, `\u%04X`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

// quoteTOMLList 输出 TOML 字符串数组字面量。
func quoteTOMLList(items []string) string {
	var b strings.Builder
	b.WriteByte('[')
	for i, item := range items {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(quoteTOML(item))
	}
	b.WriteByte(']')
	return b.String()
}

// EncodeTOML 将结构化配置编码为规范化的 frpc.toml（含固定注释与管理字段）。
func EncodeTOML(cfg FrpcConfig, adminPort int) ([]byte, error) {
	if adminPort < 1 || adminPort > 65535 {
		return nil, NewAppError(CodeConfigInvalid, "管理端口无效: %d", adminPort)
	}
	if err := ValidateConfig(cfg); err != nil {
		return nil, err
	}
	var b strings.Builder
	// 固定注释与热重载管理字段：与参考应用一致。
	b.WriteString("# 热重载配置，不能删除\n")
	fmt.Fprintf(&b, "webServer.addr = \"127.0.0.1\"\n")
	fmt.Fprintf(&b, "webServer.port = %d\n", adminPort)
	b.WriteString("# 不能删除, 否则连接不上会闪退\n")
	b.WriteString("loginFailExit = false\n\n")
	fmt.Fprintf(&b, "log.level = %s\n", quoteTOML(cfg.LogLevel))
	fmt.Fprintf(&b, "log.maxDays = %d\n\n", cfg.LogMaxDays)
	fmt.Fprintf(&b, "transport.tcpMuxKeepaliveInterval = %d\n", cfg.TCPMuxKeepaliveInterval)
	fmt.Fprintf(&b, "transport.heartbeatTimeout = %d\n", cfg.HeartbeatTimeout)
	fmt.Fprintf(&b, "transport.heartbeatInterval = %d\n", cfg.HeartbeatInterval)
	fmt.Fprintf(&b, "transport.tcpMux = %t\n", cfg.TCPMux)
	fmt.Fprintf(&b, "transport.protocol = %s\n", quoteTOML(cfg.Protocol))
	if cfg.WireProtocolEnabled {
		fmt.Fprintf(&b, "transport.wireProtocol = %s\n", quoteTOML(cfg.WireProtocol))
	}
	if strings.TrimSpace(cfg.NatHoleStunServer) != "" {
		fmt.Fprintf(&b, "natHoleStunServer = %s\n", quoteTOML(cfg.NatHoleStunServer))
	}
	if cfg.AuthToken != "" {
		fmt.Fprintf(&b, "auth.token = %s\n", quoteTOML(cfg.AuthToken))
	}
	fmt.Fprintf(&b, "serverAddr = %s\n", quoteTOML(cfg.ServerAddr))
	fmt.Fprintf(&b, "serverPort = %d\n", cfg.ServerPort)
	for _, p := range cfg.Proxies {
		localIP := p.LocalIP
		if strings.TrimSpace(localIP) == "" {
			localIP = defaultLocalIP
		}
		b.WriteString("\n[[proxies]]\n")
		fmt.Fprintf(&b, "name = %s\n", quoteTOML(p.Name))
		fmt.Fprintf(&b, "type = %s\n", quoteTOML(p.Type))
		fmt.Fprintf(&b, "localIP = %s\n", quoteTOML(localIP))
		fmt.Fprintf(&b, "localPort = %d\n", p.LocalPort)
		switch p.Type {
		case "tcp", "udp":
			fmt.Fprintf(&b, "remotePort = %d\n", p.RemotePort)
		case "http", "https":
			if len(p.CustomDomains) > 0 {
				fmt.Fprintf(&b, "customDomains = %s\n", quoteTOMLList(p.CustomDomains))
			}
			if p.SubDomain != "" {
				fmt.Fprintf(&b, "subdomain = %s\n", quoteTOML(p.SubDomain))
			}
			if len(p.Locations) > 0 {
				fmt.Fprintf(&b, "locations = %s\n", quoteTOMLList(p.Locations))
			}
			if p.HTTPUser != "" {
				fmt.Fprintf(&b, "httpUser = %s\n", quoteTOML(p.HTTPUser))
			}
			if p.HTTPPassword != "" {
				fmt.Fprintf(&b, "httpPassword = %s\n", quoteTOML(p.HTTPPassword))
			}
		case "stcp", "xtcp":
			if p.SecretKey != "" {
				fmt.Fprintf(&b, "secretKey = %s\n", quoteTOML(p.SecretKey))
			}
		}
		if p.UseEncryption || p.UseCompression || p.BandwidthLimit != "" {
			b.WriteString("\n[proxies.transport]\n")
			if p.UseEncryption {
				b.WriteString("useEncryption = true\n")
			}
			if p.UseCompression {
				b.WriteString("useCompression = true\n")
			}
			if p.BandwidthLimit != "" {
				fmt.Fprintf(&b, "bandwidthLimit = %s\n", quoteTOML(p.BandwidthLimit))
			}
		}
	}
	return []byte(b.String()), nil
}

// allowedKeys 定义结构化模型认可的各层 TOML 键集合，用于高级字段检测。
var (
	allowedTopKeys = map[string]bool{
		"serverAddr": true, "serverPort": true, "auth": true, "natHoleStunServer": true,
		"loginFailExit": true, "webServer": true, "transport": true, "log": true, "proxies": true,
	}
	allowedAuthKeys        = map[string]bool{"token": true}
	allowedWebServerKeys   = map[string]bool{"addr": true, "port": true}
	allowedTransportKeys   = map[string]bool{"protocol": true, "wireProtocol": true, "tcpMux": true, "tcpMuxKeepaliveInterval": true, "heartbeatInterval": true, "heartbeatTimeout": true}
	allowedLogKeys         = map[string]bool{"level": true, "maxDays": true, "to": true}
	allowedProxyKeys       = map[string]bool{"name": true, "type": true, "localIP": true, "localPort": true, "remotePort": true, "customDomains": true, "subdomain": true, "locations": true, "httpUser": true, "httpPassword": true, "secretKey": true, "transport": true}
	allowedProxyTranspKeys = map[string]bool{"useEncryption": true, "useCompression": true, "bandwidthLimit": true}
)

// hasUnknownKeys 判断 map 中是否存在 allowed 之外的键。
func hasUnknownKeys(m map[string]any, allowed map[string]bool) bool {
	for key := range m {
		if !allowed[key] {
			return true
		}
	}
	return false
}

// HasAdvancedFields 判断 frpc.toml 是否包含结构化模型未覆盖的字段。
func HasAdvancedFields(raw []byte) (bool, error) {
	_, doc, err := decodeRaw(raw)
	if err != nil {
		return false, err
	}
	if hasUnknownKeys(doc, allowedTopKeys) {
		return true, nil
	}
	for key, allowed := range map[string]map[string]bool{
		"auth": allowedAuthKeys, "webServer": allowedWebServerKeys,
		"transport": allowedTransportKeys, "log": allowedLogKeys,
	} {
		if sub, ok := mapValue(doc, key); ok && hasUnknownKeys(sub, allowed) {
			return true, nil
		}
	}
	// log.to 为空是允许的受管默认值；显式写非空日志路径视为高级字段，提示改用原文编辑。
	if lm, ok := mapValue(doc, "log"); ok {
		if toVal, exists := lm["to"]; exists {
			toStr, isStr := toVal.(string)
			if !isStr || strings.TrimSpace(toStr) != "" {
				return true, nil
			}
		}
	}
	var proxies []map[string]any
	if rawProxies, exists := doc["proxies"]; exists {
		switch arr := rawProxies.(type) {
		case []map[string]any:
			proxies = arr
		case []any:
			for _, item := range arr {
				if m, ok := asStringMap(item); ok {
					proxies = append(proxies, m)
				} else {
					return true, nil
				}
			}
		default:
			return true, nil
		}
	}
	for _, pm := range proxies {
		if hasUnknownKeys(pm, allowedProxyKeys) {
			return true, nil
		}
		if tr, ok := asStringMap(pm["transport"]); ok && hasUnknownKeys(tr, allowedProxyTranspKeys) {
			return true, nil
		}
	}
	return false, nil
}

// ValidateRawManaged 校验原文中的管理字段：webServer.addr/port、loginFailExit 与 log.to。
func ValidateRawManaged(raw []byte, adminPort int) error {
	tc, doc, err := decodeRaw(raw)
	if err != nil {
		return err
	}
	if tc.WebServer.Addr != "127.0.0.1" {
		return NewAppError(CodeConfigInvalid, "webServer.addr 必须为 127.0.0.1（当前为 %q）", tc.WebServer.Addr)
	}
	if tc.WebServer.Port != adminPort {
		return NewAppError(CodeConfigInvalid, "webServer.port 必须为 %d（当前为 %d）", adminPort, tc.WebServer.Port)
	}
	if _, exists := doc["loginFailExit"]; !exists {
		return NewAppError(CodeConfigInvalid, "登录失败退出配置 loginFailExit 必须保留为 false")
	}
	if tc.LoginFailExit {
		return NewAppError(CodeConfigInvalid, "loginFailExit 必须为 false")
	}
	if lm, ok := mapValue(doc, "log"); ok {
		if toVal, exists := lm["to"]; exists {
			if s, ok := toVal.(string); !ok || strings.TrimSpace(s) != "" {
				return NewAppError(CodeConfigInvalid, "log.to 必须为空或省略（日志由应用统一采集）")
			}
		}
	}
	return nil
}

// tableHeaderPattern 匹配顶层表头行（如 [webServer]、[log]），用于保留原文表写法。
var tableHeaderPattern = regexp.MustCompile(`^\s*\[\s*([^\[\]]+?)\s*\]\s*(?:#.*)?$`)

// hasTableHeader 判断原文是否使用指定名称的表头写法。
func hasTableHeader(raw []byte, table string) bool {
	for _, line := range strings.Split(string(raw), "\n") {
		if m := tableHeaderPattern.FindStringSubmatch(line); m != nil && m[1] == table {
			return true
		}
	}
	return false
}

// patchTableKey 在指定表头区块内替换或追加键值行；避免与表内同名键产生重复定义。
func patchTableKey(raw []byte, table, key, newLine string) []byte {
	re := regexp.MustCompile(`^\s*` + regexp.QuoteMeta(key) + `\s*=`)
	lines := strings.Split(string(raw), "\n")
	start, end := -1, len(lines)
	for i, line := range lines {
		m := tableHeaderPattern.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		if start >= 0 {
			end = i
			break
		}
		if m[1] == table {
			start = i + 1
		}
	}
	if start < 0 {
		return replaceOrInsertLine(raw, table+"."+key, table+"."+key+" = "+strings.TrimPrefix(newLine, key+" = "))
	}
	replaced := false
	for i := start; i < end; i++ {
		if re.MatchString(lines[i]) {
			lines[i] = newLine
			replaced = true
		}
	}
	if !replaced {
		insertAt := end
		// 避免插到下一个表头之前的空行之后；保持区块紧凑。
		for insertAt > start && strings.TrimSpace(lines[insertAt-1]) == "" {
			insertAt--
		}
		lines = append(lines[:insertAt], append([]string{newLine}, lines[insertAt:]...)...)
	}
	return []byte(strings.Join(lines, "\n"))
}

// replaceOrInsertLine 按行替换匹配 key 的顶层赋值行；缺失时在首个表头前插入。
func replaceOrInsertLine(raw []byte, key, newLine string) []byte {
	re := regexp.MustCompile(`^\s*` + regexp.QuoteMeta(key) + `\s*=`)
	lines := strings.Split(string(raw), "\n")
	replaced := false
	for i, line := range lines {
		if re.MatchString(line) {
			lines[i] = newLine
			replaced = true
		}
	}
	if !replaced {
		insertAt := len(lines)
		for i, line := range lines {
			if strings.HasPrefix(strings.TrimSpace(line), "[") {
				insertAt = i
				break
			}
		}
		lines = append(lines[:insertAt], append([]string{newLine}, lines[insertAt:]...)...)
	}
	return []byte(strings.Join(lines, "\n"))
}

// PatchManagedFields 规范化原文中的管理字段（启动时端口重分配/手工改动修复）。
// 原文使用 [webServer] 表写法时在原表内更新，避免同时插入点号键造成重复定义。
func PatchManagedFields(raw []byte, adminPort int) []byte {
	out := raw
	if hasTableHeader(out, "webServer") {
		out = patchTableKey(out, "webServer", "addr", `addr = "127.0.0.1"`)
		out = patchTableKey(out, "webServer", "port", fmt.Sprintf("port = %d", adminPort))
	} else {
		out = replaceOrInsertLine(out, "webServer.addr", `webServer.addr = "127.0.0.1"`)
		out = replaceOrInsertLine(out, "webServer.port", fmt.Sprintf("webServer.port = %d", adminPort))
	}
	out = replaceOrInsertLine(out, "loginFailExit", "loginFailExit = false")
	return out
}

// PatchLogConfig 只更新/插入 log.level 与 log.maxDays，尽量保留原文其余内容。
// 原文使用 [log] 表写法时在原表内更新，避免与 [log] 表的同名键冲突。
func PatchLogConfig(raw []byte, level string, maxDays int) ([]byte, error) {
	switch level {
	case "trace", "debug", "info", "warn", "error":
	default:
		return nil, NewAppError(CodeConfigInvalid, "不支持的日志级别: %s", level)
	}
	if maxDays < 0 {
		return nil, NewAppError(CodeConfigInvalid, "日志保留天数不能为负数")
	}
	out := raw
	if hasTableHeader(out, "log") {
		out = patchTableKey(out, "log", "level", fmt.Sprintf("level = %s", quoteTOML(level)))
		out = patchTableKey(out, "log", "maxDays", fmt.Sprintf("maxDays = %d", maxDays))
	} else {
		out = replaceOrInsertLine(out, "log.level", fmt.Sprintf("log.level = %s", quoteTOML(level)))
		out = replaceOrInsertLine(out, "log.maxDays", fmt.Sprintf("log.maxDays = %d", maxDays))
	}
	return out, nil
}
