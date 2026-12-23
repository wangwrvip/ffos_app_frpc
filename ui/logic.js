// 前端纯逻辑函数（不依赖 DOM），供浏览器 app.js 与 Node 测试共用。

const PROXY_TYPES = ['tcp', 'udp', 'http', 'https', 'stcp', 'xtcp'];
const INSTANCE_ID_RE = /^[A-Za-z0-9_-]{1,64}$/;
const PROXY_NAME_RE = /^[A-Za-z0-9._-]+$/;
const BANDWIDTH_RE = /^[0-9]+(KB|MB)$/;

function trim(value) {
  return (value == null ? '' : String(value)).trim();
}

// 校验实例 id：仅英文/数字/下划线/短横线，长度 1-64，且不能使用内置 default。
export function isValidInstanceId(id) {
  const value = trim(id);
  if (!value || value === 'default') return false;
  return INSTANCE_ID_RE.test(value);
}

// 校验带宽限制：空表示不限制，否则数字 + 大写 KB/MB。
export function validateBandwidth(value) {
  const v = trim(value);
  if (!v) return { ok: true };
  if (/^[0-9]+GB$/.test(v)) return { ok: false, errorKey: 'ui.bandwidthGBError' };
  if (!BANDWIDTH_RE.test(v)) return { ok: false, errorKey: 'ui.bandwidthUnitError' };
  return { ok: true };
}

// 校验单个代理；返回 {ok:true} 或 {ok:false,errorKey}。
export function validateProxy(proxy, proxies, editingIndex) {
  const name = trim(proxy.name);
  if (!name) return { ok: false, errorKey: 'ui.enterProxyName' };
  const list = Array.isArray(proxies) ? proxies : [];
  if (list.some((p, idx) => idx !== editingIndex && trim(p.name) === name)) {
    return { ok: false, errorKey: 'ui.proxyNameExists' };
  }
  if (!PROXY_NAME_RE.test(name)) {
    return { ok: false, errorKey: 'ui.proxyNameInvalid' };
  }
  const type = trim(proxy.type);
  if (!PROXY_TYPES.includes(type)) {
    return { ok: false, errorKey: 'ui.invalidProxyType' };
  }
  const localPortRaw = proxy.localPort;
  const localPort = Number(localPortRaw);
  if (localPortRaw === '' || localPortRaw == null || localPort === 0) {
    return { ok: false, errorKey: 'ui.enterLocalPort' };
  }
  if (!Number.isInteger(localPort) || localPort < 1 || localPort > 65535) {
    return { ok: false, errorKey: 'ui.invalidPort' };
  }
  if (type === 'tcp' || type === 'udp') {
    const remoteRaw = proxy.remotePort;
    const remotePort = Number(remoteRaw);
    if (remoteRaw === '' || remoteRaw == null || remotePort === 0) {
      return { ok: false, errorKey: 'ui.enterRemotePort' };
    }
    if (!Number.isInteger(remotePort) || remotePort < 1 || remotePort > 65535) {
      return { ok: false, errorKey: 'ui.invalidPort' };
    }
  }
  if (type === 'http' || type === 'https') {
    const domains = Array.isArray(proxy.customDomains) ? proxy.customDomains : [];
    const hasCustom = domains.some((d) => trim(d) !== '');
    if (!trim(proxy.subDomain) && !hasCustom) {
      return { ok: false, errorKey: 'ui.enterDomainForHTTP' };
    }
  }
  const bw = validateBandwidth(proxy.bandwidthLimit);
  if (!bw.ok) return bw;
  return { ok: true };
}

// 按逗号（含中文逗号）拆分列表并去除空白项。
export function splitList(text) {
  return trim(text)
    .split(/[,，]/)
    .map((item) => item.trim())
    .filter((item) => item !== '');
}

// 根据宿主 locale 选择支持的语言；未知语言回退简体中文。
export function chooseLocale(hostLocale, supported = ['zh-CN', 'en-US']) {
  const raw = trim(hostLocale).replace(/_/g, '-');
  if (!raw) return 'zh-CN';
  const lower = raw.toLowerCase();
  for (const locale of supported) {
    if (locale.toLowerCase() === lower) return locale;
  }
  const lang = lower.split('-')[0];
  for (const locale of supported) {
    if (locale.toLowerCase().split('-')[0] === lang) return locale;
  }
  return 'zh-CN';
}

// 按点号路径读取嵌套文案并做 %s/%d 参数替换；缺失时返回原 key。
export function translate(messages, key, args = []) {
  let cur = messages;
  for (const part of String(key).split('.')) {
    if (cur && typeof cur === 'object' && part in cur) {
      cur = cur[part];
    } else {
      return key;
    }
  }
  if (typeof cur !== 'string') return key;
  let index = 0;
  return cur.replace(/%[sd]/g, () => (index < args.length ? String(args[index++]) : ''));
}

// 代理端口展示：本地 IP:端口（-> 远程端口）。
export function formatProxyPorts(proxy) {
  const ip = trim(proxy.localIP) || '127.0.0.1';
  let out = `${ip}:${proxy.localPort}`;
  if (proxy.remotePort) out += ` → ${proxy.remotePort}`;
  return out;
}

// 代理域名展示：优先第一个自定义域名，其次子域名。
export function proxyDomain(proxy) {
  const domains = Array.isArray(proxy.customDomains) ? proxy.customDomains : [];
  for (const d of domains) {
    if (trim(d)) return trim(d);
  }
  return trim(proxy.subDomain);
}

function toInt(value, fallback = 0) {
  const n = Number(value);
  return Number.isFinite(n) ? Math.trunc(n) : fallback;
}

// 把表单与代理列表组装为 PUT config 的请求体。
export function buildConfigPayload(instanceId, form, proxies, applyMode = 'restart') {
  const f = form || {};
  return {
    instanceId,
    applyMode: applyMode === 'reload' ? 'reload' : 'restart',
    serverAddr: trim(f.serverAddr),
    serverPort: toInt(f.serverPort, 0),
    authToken: f.authToken || '',
    protocol: trim(f.protocol) || 'tcp',
    wireProtocolEnabled: Boolean(f.wireProtocolEnabled),
    wireProtocol: trim(f.wireProtocol) || 'v1',
    natHoleStunServer: trim(f.natHoleStunServer),
    tcpMux: f.tcpMux !== false,
    heartbeatInterval: toInt(f.heartbeatInterval, 0),
    heartbeatTimeout: toInt(f.heartbeatTimeout, 0),
    tcpMuxKeepaliveInterval: toInt(f.tcpMuxKeepaliveInterval, 0),
    logLevel: trim(f.logLevel) || 'info',
    logMaxDays: toInt(f.logMaxDays, 0),
    proxies: (Array.isArray(proxies) ? proxies : []).map((p) => ({
      name: trim(p.name),
      type: trim(p.type),
      localIP: trim(p.localIP) || '127.0.0.1',
      localPort: toInt(p.localPort, 0),
      remotePort: toInt(p.remotePort, 0),
      customDomains: Array.isArray(p.customDomains) ? p.customDomains.map(trim).filter(Boolean) : [],
      subDomain: trim(p.subDomain),
      locations: Array.isArray(p.locations) ? p.locations.map(trim).filter(Boolean) : [],
      httpUser: p.httpUser || '',
      httpPassword: p.httpPassword || '',
      secretKey: p.secretKey || '',
      useEncryption: Boolean(p.useEncryption),
      useCompression: Boolean(p.useCompression),
      bandwidthLimit: trim(p.bandwidthLimit),
    })),
  };
}

// normalizePingHost 规范化 Ping 用的自定义域名：去掉协议/路径/查询，仅保留合法主机与可选端口。
export function normalizePingHost(value) {
  let raw = trim(value);
  if (!raw) return '';
  raw = raw.replace(/^https?:\/\//i, '');
  const host = raw.split('/')[0].split('?')[0].split('#')[0];
  if (!/^[A-Za-z0-9.-]+(?::\d+)?$/.test(host)) return '';
  if (host.startsWith('.') || host.endsWith('.') || host.includes('..')) return '';
  return host;
}
