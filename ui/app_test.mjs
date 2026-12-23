import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import {
  isValidInstanceId,
  validateBandwidth,
  validateProxy,
  splitList,
  chooseLocale,
  translate,
  formatProxyPorts,
  proxyDomain,
  buildConfigPayload,
  normalizePingHost,
} from './logic.js';

function readLocale(name) {
  return JSON.parse(fs.readFileSync(new URL(`./locales/${name}`, import.meta.url), 'utf8'));
}

function flattenKeys(obj, prefix = '') {
  const out = [];
  for (const [key, value] of Object.entries(obj)) {
    const full = prefix ? `${prefix}.${key}` : key;
    if (value && typeof value === 'object' && !Array.isArray(value)) {
      out.push(...flattenKeys(value, full));
    } else {
      out.push(full);
    }
  }
  return out;
}

function getByPath(obj, path) {
  return path.split('.').reduce((cur, part) => (cur && part in cur ? cur[part] : undefined), obj);
}

test('带宽校验：合法 KB/MB 通过，非法单位/小数/GB 失败', () => {
  assert.equal(validateBandwidth('').ok, true);
  assert.equal(validateBandwidth('1MB').ok, true);
  assert.equal(validateBandwidth('500KB').ok, true);
  for (const bad of ['1GB', '1kb', 'MB', '1.5MB']) {
    const res = validateBandwidth(bad);
    assert.equal(res.ok, false, `${bad} should fail`);
    assert.ok(res.errorKey && res.errorKey.startsWith('ui.'), `${bad} missing errorKey`);
  }
  assert.equal(validateBandwidth('1GB').errorKey, 'ui.bandwidthGBError');
});

test('代理校验：名称、端口、类型、域名与带宽', () => {
  const validTcp = { name: 'ssh', type: 'tcp', localIP: '127.0.0.1', localPort: 22, remotePort: 7002 };
  assert.deepEqual(validateProxy(validTcp, [], -1), { ok: true });
  assert.equal(validateProxy({ ...validTcp, name: '' }, [], -1).errorKey, 'ui.enterProxyName');
  assert.equal(validateProxy(validTcp, [validTcp], -1).errorKey, 'ui.proxyNameExists');
  assert.equal(validateProxy(validTcp, [validTcp], 0).ok, true);
  assert.equal(validateProxy({ ...validTcp, name: '中文名' }, [], -1).errorKey, 'ui.proxyNameInvalid');
  assert.equal(validateProxy({ ...validTcp, localPort: 0 }, [], -1).errorKey, 'ui.enterLocalPort');
  assert.equal(validateProxy({ ...validTcp, localPort: 65536 }, [], -1).errorKey, 'ui.invalidPort');
  assert.equal(validateProxy({ ...validTcp, type: 'udp', remotePort: 0 }, [], -1).errorKey, 'ui.enterRemotePort');
  assert.equal(validateProxy({ name: 'web', type: 'http', localIP: '127.0.0.1', localPort: 8080 }, [], -1).errorKey, 'ui.enterDomainForHTTP');
  assert.equal(validateProxy({ name: 'web', type: 'http', localIP: '127.0.0.1', localPort: 8080, customDomains: ['a.example.com'] }, [], -1).ok, true);
  assert.equal(validateProxy({ name: 'tls', type: 'https', localIP: '127.0.0.1', localPort: 8443, subDomain: 'tls' }, [], -1).ok, true);
  assert.equal(validateProxy({ name: 's', type: 'stcp', localIP: '127.0.0.1', localPort: 2222, secretKey: 'k' }, [], -1).ok, true);
  assert.equal(validateProxy({ name: 'x', type: 'xtcp', localIP: '127.0.0.1', localPort: 3389, secretKey: 'k' }, [], -1).ok, true);
  assert.equal(validateProxy({ ...validTcp, type: 'bogus' }, [], -1).errorKey, 'ui.invalidProxyType');
  assert.equal(validateProxy({ ...validTcp, bandwidthLimit: '1kb' }, [], -1).errorKey, 'ui.bandwidthUnitError');
});

test('实例 id、逗号列表与 locale 选择', () => {
  assert.equal(isValidInstanceId('office-a_1'), true);
  for (const bad of ['default', '中文', 'a/b', '', 'a b', 'a.b']) {
    assert.equal(isValidInstanceId(bad), false, `${bad} should be invalid`);
  }
  assert.deepEqual(splitList(' a.example.com, b.example.com ,'), ['a.example.com', 'b.example.com']);
  assert.deepEqual(splitList(' '), []);
  const supported = ['zh-CN', 'en-US'];
  assert.equal(chooseLocale('en-US', supported), 'en-US');
  assert.equal(chooseLocale('zh_CN', supported), 'zh-CN');
  assert.equal(chooseLocale('en-GB', supported), 'en-US');
  assert.equal(chooseLocale('fr-FR', supported), 'zh-CN');
  assert.equal(chooseLocale('', supported), 'zh-CN');
});

test('翻译与格式化展示', () => {
  const messages = { ui: { greet: '你好 %s，共 %d 个', plain: '纯文本' } };
  assert.equal(translate(messages, 'ui.greet', ['张三', 3]), '你好 张三，共 3 个');
  assert.equal(translate(messages, 'ui.plain'), '纯文本');
  assert.equal(translate(messages, 'ui.missing'), 'ui.missing');

  assert.equal(formatProxyPorts({ localIP: '127.0.0.1', localPort: 22, remotePort: 7002 }), '127.0.0.1:22 → 7002');
  assert.equal(formatProxyPorts({ localPort: 8080 }), '127.0.0.1:8080');
  assert.equal(proxyDomain({ customDomains: ['a.example.com', 'b.example.com'] }), 'a.example.com');
  assert.equal(proxyDomain({ subDomain: 'tls' }), 'tls');
  assert.equal(proxyDomain({ type: 'tcp' }), '');
});

test('结构化配置 payload 构造', () => {
  const form = {
    serverAddr: ' frp.example.com ',
    serverPort: '7000',
    authToken: 'tok',
    protocol: 'quic',
    wireProtocolEnabled: true,
    wireProtocol: 'v2',
    natHoleStunServer: '',
    tcpMux: false,
    heartbeatInterval: '15',
    heartbeatTimeout: '45',
    tcpMuxKeepaliveInterval: '20',
    logLevel: 'debug',
    logMaxDays: '7',
  };
  const proxies = [{
    name: 'ssh', type: 'tcp', localIP: '127.0.0.1', localPort: '22', remotePort: '7002',
    useEncryption: true, useCompression: false, bandwidthLimit: '1MB',
  }];
  const payload = buildConfigPayload('default', form, proxies, 'reload');
  assert.equal(payload.instanceId, 'default');
  assert.equal(payload.applyMode, 'reload');
  assert.equal(payload.serverAddr, 'frp.example.com');
  assert.equal(payload.serverPort, 7000);
  assert.equal(payload.wireProtocolEnabled, true);
  assert.equal(payload.tcpMux, false);
  assert.equal(payload.heartbeatInterval, 15);
  assert.equal(payload.logMaxDays, 7);
  assert.equal(payload.proxies.length, 1);
  assert.equal(payload.proxies[0].localPort, 22);
  assert.equal(payload.proxies[0].remotePort, 7002);
  assert.equal(payload.proxies[0].useEncryption, true);
  assert.deepEqual(payload.proxies[0].customDomains, []);
  assert.deepEqual(payload.proxies[0].locations, []);
  assert.equal(buildConfigPayload('x', form, proxies).applyMode, 'restart');
});

test('中英文语言包键集合一致且值非空', () => {
  const zh = readLocale('zh-CN.json');
  const en = readLocale('en-US.json');
  const zhKeys = flattenKeys(zh).sort();
  const enKeys = flattenKeys(en).sort();
  assert.deepEqual(enKeys, zhKeys, 'zh-CN/en-US key sets differ');
  for (const key of zhKeys) {
    const zv = getByPath(zh, key);
    const ev = getByPath(en, key);
    assert.equal(typeof zv, 'string', `zh ${key} not string`);
    assert.equal(typeof ev, 'string', `en ${key} not string`);
    assert.ok(zv.trim().length > 0, `zh ${key} empty`);
    assert.ok(ev.trim().length > 0, `en ${key} empty`);
  }
});

test('前端页面静态契约：核心元素、相对路径、Host Bridge 与 i18n 键', () => {
  const uiDir = new URL('./', import.meta.url);
  const html = fs.readFileSync(new URL('./index.html', uiDir), 'utf8');
  const js = fs.readFileSync(new URL('./app.js', uiDir), 'utf8');
  const css = fs.readFileSync(new URL('./styles.css', uiDir), 'utf8');
  assert.ok(css.trim().length > 0, 'styles.css 为空');

  assert.match(html, /<script\s+type="module"\s+src="\.\/app\.js"/);
  assert.match(html, /<link\s+rel="stylesheet"\s+href="\.\/styles\.css"/);

  const ids = [
    'instanceCurrentName', 'instanceState', 'instanceSwitcher',
    'content-server', 'serverAddr', 'serverPort', 'protocol', 'authToken',
    'natHoleStunServer', 'wireProtocolEnabled', 'wireProtocol', 'tcpMux',
    'heartbeatInterval', 'heartbeatTimeout', 'tcpMuxKeepaliveInterval', 'saveBasicBtn',
    'content-proxies', 'proxyList',
    'content-list', 'proxyTableBody',
    'content-config', 'configPreview',
    'content-log', 'logPreview', 'logLevel', 'logMaxDays',
    'modal', 'modalBody', 'modalConfirmBtn',
    'configModal', 'configEditor', 'saveRawBtn',
    'toast', 'confirmOverlay',
    'instanceModalOverlay', 'renameInstanceModalOverlay', 'switchInstanceModalOverlay',
    'instanceManageModalOverlay',
  ];
  for (const id of ids) {
    assert.ok(html.includes(`id="${id}"`), `index.html 缺少 id=${id}`);
  }

  for (const [label, text] of [['index.html', html], ['app.js', js]]) {
    assert.doesNotMatch(text, /\b(?:src|href)\s*=\s*["']\//, `${label} 出现根路径资源`);
    assert.doesNotMatch(text, /fetch\(\s*["'`]\//, `${label} 出现根路径 fetch`);
    assert.doesNotMatch(text, /(?:src|href)\s*=\s*["']https?:\/\//i, `${label} 引用了外部资源`);
    assert.doesNotMatch(text, /cdn\.|unpkg\.|jsdelivr|googleapis/i, `${label} 引用了外部 CDN`);
  }
  assert.ok(js.includes('ffos:context'), 'app.js 缺少 ffos:context');
  assert.ok(js.includes('ffos:window.setTitle'), 'app.js 缺少 ffos:window.setTitle');

  const zh = readLocale('zh-CN.json');
  const en = readLocale('en-US.json');
  const re = /data-i18n(?:-[a-z-]+)?="([^"]+)"/g;
  let match;
  while ((match = re.exec(html)) !== null) {
    const key = match[1];
    assert.equal(typeof getByPath(zh, key), 'string', `zh-CN 缺少 ${key}`);
    assert.equal(typeof getByPath(en, key), 'string', `en-US 缺少 ${key}`);
  }
});

test('Ping 域名规范化', () => {
  assert.equal(normalizePingHost('a.example.com'), 'a.example.com');
  assert.equal(normalizePingHost(' https://a.example.com/path?x=1 '), 'a.example.com');
  assert.equal(normalizePingHost('a.example.com:8443'), 'a.example.com:8443');
  for (const bad of ['', 'bad domain', 'javascript:alert(1)', 'ftp://a.example.com', 'http://']) {
    assert.equal(normalizePingHost(bad), '', `${bad} should be invalid`);
  }
});
