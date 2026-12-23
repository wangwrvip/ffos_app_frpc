// ffos frpc 前端应用脚本：负责配置界面交互、API 调用、Host Bridge 与主题/语言切换。
import {
  isValidInstanceId,
  validateProxy,
  splitList,
  chooseLocale,
  translate,
  formatProxyPorts,
  proxyDomain,
  buildConfigPayload,
  normalizePingHost,
} from './logic.js';

// APP_ID 与 manifest.json 的 id 保持一致，用于 Host Bridge 消息顶层字段。
const APP_ID = 'com.ffos.frpc';
const THEME_STORAGE_KEY = 'ffos-frpc-theme';
const SUPPORTED_LOCALES = ['zh-CN', 'en-US'];

// 全局页面状态：实例、当前配置、状态、日志、语言、主题与弹窗上下文。
const state = {
  locale: 'zh-CN',
  messages: {},
  localeCache: new Map(),
  theme: 'light',
  userThemeChosen: false,
  instances: [],
  currentId: 'default',
  config: null,
  raw: '',
  status: null,
  logs: '',
  proxies: [],
  pings: {},
  activeTab: 'server',
  editingProxyIndex: -1,
  modalOriginalProxy: null,
  modalType: 'tcp',
  busy: false,
  configLoaded: false,
  statusInFlight: false,
  statusTimer: null,
  logTimer: null,
  confirmCallback: null,
};

// $ 按 id 获取元素，简化 DOM 访问。
function $(id) {
  return document.getElementById(id);
}

// escapeHtml 转义插入 innerHTML 的静态文案字符，避免破坏标签结构。
function escapeHtml(value) {
  return String(value == null ? '' : value)
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

// t 按当前语言包翻译 key，缺失时回退为 key 本身。
function t(key, args = []) {
  return translate(state.messages, key, args);
}

// postBridge 向宿主 iframe 父窗口发送 v1 Host Bridge 消息（顶层字段 type/v/appId）。
function postBridge(type, fields = {}) {
  if (!window.parent || window.parent === window) return;
  window.parent.postMessage({ type, v: 1, appId: APP_ID, ...fields }, '*');
}

// sendContextRequest 请求宿主下发 locale/theme/user 等上下文。
function sendContextRequest() {
  postBridge('ffos:context', {});
}

// sendTitle 同步当前页面标题到 ffos 窗口标题。
function sendTitle() {
  const name = currentName();
  postBridge('ffos:window.setTitle', { title: name ? `frpc - ${name}` : 'frpc' });
}

// loadLocale 加载并缓存语言包；失败时保留已有文案。
async function loadLocale(rawLocale) {
  const target = chooseLocale(rawLocale, SUPPORTED_LOCALES);
  if (state.localeCache.has(target)) {
    state.messages = state.localeCache.get(target);
    state.locale = target;
    document.documentElement.lang = target;
    return;
  }
  try {
    const resp = await fetch(`locales/${target}.json`, { credentials: 'same-origin' });
    if (!resp.ok) throw new Error(`locale ${target}: ${resp.status}`);
    const messages = await resp.json();
    state.localeCache.set(target, messages);
    state.messages = messages;
    state.locale = target;
    document.documentElement.lang = target;
  } catch (err) {
    console.error('load locale failed', err);
  }
}

// applyI18n 把当前语言包应用到静态元素与标题，并刷新动态区域。
function applyI18n() {
  document.querySelectorAll('[data-i18n]').forEach((node) => {
    const key = node.getAttribute('data-i18n');
    if (key) node.textContent = t(key);
  });
  document.querySelectorAll('[data-i18n-placeholder]').forEach((node) => {
    const key = node.getAttribute('data-i18n-placeholder');
    if (key) node.setAttribute('placeholder', t(key));
  });
  document.querySelectorAll('[data-i18n-title]').forEach((node) => {
    const key = node.getAttribute('data-i18n-title');
    if (key) node.setAttribute('title', t(key));
  });
  const langBtn = $('langToggleBtn');
  if (langBtn) langBtn.textContent = state.locale === 'zh-CN' ? 'English' : '中文';
  const tokenInput = $('authToken');
  const tokenBtn = $('toggleTokenBtn');
  if (tokenInput && tokenBtn) tokenBtn.textContent = tokenInput.type === 'password' ? t('ui.showToken') : t('ui.hideToken');
  refreshDynamicViews();
}

// applyTheme 应用明暗主题；persist=true 时写入 localStorage 记住用户选择。
function applyTheme(theme, persist) {
  const next = theme === 'dark' ? 'dark' : 'light';
  state.theme = next;
  document.documentElement.dataset.theme = next;
  const btn = $('themeToggleBtn');
  if (btn) {
    btn.textContent = next === 'dark' ? '☀' : '☾';
    btn.title = t('ui.themeToggle');
  }
  if (persist) {
    try {
      localStorage.setItem(THEME_STORAGE_KEY, next);
    } catch (_) {
      // localStorage 不可用时忽略，仅当前会话生效。
    }
  }
}

// refreshDynamicViews 重新渲染随语言/状态变化的动态内容。
function refreshDynamicViews() {
  renderHeader();
  renderProxyList();
  renderProxyTable();
  renderManageBody();
  renderSwitchList();
  if (state.status) $('instanceState').textContent = statusText(state.status);
}

// api 统一请求封装：相对路径、JSON 编解码与错误提取。
async function api(path, options = {}) {
  const opts = { credentials: 'same-origin', ...options };
  if (opts.body && typeof opts.body !== 'string') opts.body = JSON.stringify(opts.body);
  if (opts.body) opts.headers = { 'Content-Type': 'application/json', ...(opts.headers || {}) };
  let resp;
  try {
    resp = await fetch(path, opts);
  } catch (err) {
    throw new Error(err && err.message ? err.message : t('ui.unknownError'));
  }
  const contentType = resp.headers.get('content-type') || '';
  if (!resp.ok) {
    let message = `${resp.status} ${resp.statusText}`.trim();
    let code = '';
    try {
      if (contentType.includes('json')) {
        const data = await resp.json();
        message = data.error || data.message || message;
        code = data.code || '';
      } else {
        const text = await resp.text();
        if (text) message = text;
      }
    } catch (_) {
      // 响应体读取失败时保留 HTTP 状态文案。
    }
    const err = new Error(message);
    err.code = code;
    err.status = resp.status;
    throw err;
  }
  if (contentType.includes('application/json')) return resp.json();
  return resp.text();
}

// showToast 显示底部提示，type 可为 info/success/error。
let toastTimer = null;
function showToast(message, type = 'info') {
  const node = $('toast');
  if (!node) return;
  node.textContent = message;
  node.className = 'toast' + (type === 'error' ? ' toast-error' : type === 'success' ? ' toast-success' : '');
  node.hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => {
    node.hidden = true;
  }, 3200);
}

// showConfirm 打开通用确认框并记录确认回调。
function showConfirm({ title, message, confirmText, onConfirm }) {
  $('confirmTitle').textContent = title || t('ui.confirmTitle');
  $('confirmMessage').textContent = message || '';
  $('confirmOkBtn').textContent = confirmText || t('ui.confirm');
  state.confirmCallback = onConfirm || null;
  $('confirmOverlay').hidden = false;
}

// closeConfirm 关闭确认框并清理回调。
function closeConfirm() {
  $('confirmOverlay').hidden = true;
  state.confirmCallback = null;
}

// setBusy 进入/退出提交中状态，防止重复点击与重复提交。
function setBusy(busy) {
  state.busy = busy;
  ['saveBasicBtn', 'modalConfirmBtn', 'saveRawBtn', 'saveLogConfigBtn', 'createInstanceBtn', 'renameInstanceBtn'].forEach((id) => {
    const btn = $(id);
    if (btn) btn.disabled = busy;
  });
  renderHeader();
}

// currentInstance 返回当前选中的实例摘要。
function currentInstance() {
  return state.instances.find((item) => item.id === state.currentId) || null;
}

// currentName 返回当前实例显示名，缺失时回退为 id。
function currentName() {
  const inst = currentInstance();
  return inst ? inst.name : state.currentId;
}

// statusText 将后端状态文案映射到当前语言（未知文案原样展示）。
function statusText(status) {
  if (!status) return t('ui.loading');
  const message = status.message || '';
  const map = {
    '已连接': 'go.status.connected',
    '运行中': 'go.status.running',
    '未运行': 'go.status.notRunning',
    '已禁用': 'go.status.disabled',
    '未配置': 'go.status.notConfigured',
    '秘钥不匹配': 'go.status.tokenMismatch',
    '服务器拒绝连接': 'go.status.refused',
    '连接超时': 'go.status.timeout',
    '域名解析失败': 'go.status.dnsFailed',
    '网络不可达': 'go.status.unreachable',
    '连接失败': 'go.status.connectFailed',
    '连接中': 'go.status.connecting',
  };
  if (map[message]) return t(map[message]);
  const loadingMatch = message.match(/^进程加载中，预计还需 (\d+) 秒$/);
  if (loadingMatch) return t('go.status.loading', [Number(loadingMatch[1])]);
  return message || t('ui.loading');
}

// renderHeader 更新顶部当前实例名、连接状态与保存按钮可用性。
function renderHeader() {
  const nameEl = $('instanceCurrentName');
  if (nameEl) nameEl.textContent = currentName();
  const stateEl = $('instanceState');
  if (stateEl) {
    const status = state.status;
    stateEl.textContent = statusText(status);
    stateEl.className = 'status-chip status-' + (status && status.level ? status.level : 'offline');
  }
  const saveBtn = $('saveBasicBtn');
  if (saveBtn) {
    const loading = Boolean(state.status && state.status.loadingSeconds > 0);
    saveBtn.disabled = state.busy || loading || !state.configLoaded;
  }
}

// refreshInstances 拉取实例列表并修正当前实例选择。
async function refreshInstances() {
  const data = await api('api/instances');
  state.instances = Array.isArray(data.instances) ? data.instances : [];
  if (!state.instances.some((item) => item.id === state.currentId)) {
    const fallback = state.instances.find((item) => item.id === 'default') || state.instances[0];
    state.currentId = fallback ? fallback.id : 'default';
  }
  renderHeader();
  renderSwitchList();
  renderManageBody();
}

// normalizeProxy 规范化代理对象，补齐数组与默认值。
function normalizeProxy(proxy) {
  const p = proxy || {};
  return {
    name: p.name || '',
    type: p.type || 'tcp',
    localIP: p.localIP || '127.0.0.1',
    localPort: p.localPort != null ? p.localPort : '',
    remotePort: p.remotePort != null ? p.remotePort : '',
    customDomains: Array.isArray(p.customDomains) ? p.customDomains.slice() : [],
    subDomain: p.subDomain || '',
    locations: Array.isArray(p.locations) ? p.locations.slice() : [],
    httpUser: p.httpUser || '',
    httpPassword: p.httpPassword || '',
    secretKey: p.secretKey || '',
    useEncryption: Boolean(p.useEncryption),
    useCompression: Boolean(p.useCompression),
    bandwidthLimit: p.bandwidthLimit || '',
  };
}

// fillForm 把结构化配置回填到服务器表单。
function fillForm(cfg) {
  $('serverAddr').value = cfg.serverAddr || '';
  $('serverPort').value = cfg.serverPort ? String(cfg.serverPort) : '';
  $('protocol').value = cfg.protocol || 'tcp';
  $('authToken').value = cfg.authToken || '';
  $('natHoleStunServer').value = cfg.natHoleStunServer || '';
  $('wireProtocolEnabled').checked = Boolean(cfg.wireProtocolEnabled);
  $('wireProtocol').value = cfg.wireProtocol || 'v1';
  $('tcpMux').checked = cfg.tcpMux !== false;
  $('heartbeatInterval').value = cfg.heartbeatInterval ? String(cfg.heartbeatInterval) : '';
  $('heartbeatTimeout').value = cfg.heartbeatTimeout ? String(cfg.heartbeatTimeout) : '';
  $('tcpMuxKeepaliveInterval').value = cfg.tcpMuxKeepaliveInterval ? String(cfg.tcpMuxKeepaliveInterval) : '';
  updateWireProtocolVisibility();
}

// resetStructuredForm 清空服务器与日志表单，避免加载失败时残留上一个实例的值。
function resetStructuredForm() {
  fillForm({
    serverAddr: '',
    serverPort: 0,
    protocol: 'tcp',
    authToken: '',
    natHoleStunServer: '',
    wireProtocolEnabled: false,
    wireProtocol: 'v1',
    tcpMux: true,
    heartbeatInterval: 0,
    heartbeatTimeout: 0,
    tcpMuxKeepaliveInterval: 0,
  });
  fillLogConfig({ logLevel: 'info', logMaxDays: '' });
}

// fillLogConfig 把日志配置回填到日志页签表单。
function fillLogConfig(cfg) {
  const levelEl = $('logLevel');
  if (levelEl) levelEl.value = cfg.logLevel || 'info';
  const daysEl = $('logMaxDays');
  if (daysEl) daysEl.value = cfg.logMaxDays != null ? String(cfg.logMaxDays) : '';
}

// readForm 读取服务器/日志表单当前输入值。
function readForm() {
  return {
    serverAddr: $('serverAddr').value,
    serverPort: $('serverPort').value,
    authToken: $('authToken').value,
    protocol: $('protocol').value,
    wireProtocolEnabled: $('wireProtocolEnabled').checked,
    wireProtocol: $('wireProtocol').value,
    natHoleStunServer: $('natHoleStunServer').value,
    tcpMux: $('tcpMux').checked,
    heartbeatInterval: $('heartbeatInterval').value,
    heartbeatTimeout: $('heartbeatTimeout').value,
    tcpMuxKeepaliveInterval: $('tcpMuxKeepaliveInterval').value,
    logLevel: $('logLevel').value,
    logMaxDays: $('logMaxDays').value,
  };
}

// validateServerForm 做保存前的服务器地址与端口校验，返回错误 key 或空串。
function validateServerForm(form) {
  if (!String(form.serverAddr || '').trim()) return 'ui.enterServerAddr';
  const port = Number(form.serverPort);
  if (!Number.isInteger(port) || port < 1 || port > 65535) return 'ui.invalidServerPort';
  return '';
}

// updateWireProtocolVisibility 仅在启用线路协议时允许选择协议版本。
function updateWireProtocolVisibility() {
  const enabled = $('wireProtocolEnabled');
  const select = $('wireProtocol');
  if (enabled && select) select.disabled = !enabled.checked;
}

// loadConfig 读取当前实例结构化配置并刷新表单与代理列表。
async function loadConfig() {
  const id = state.currentId;
  const cfg = await api(`api/instances/${encodeURIComponent(id)}/config`);
  if (id !== state.currentId) return;
  state.config = cfg;
  state.configLoaded = true;
  state.proxies = Array.isArray(cfg.proxies) ? cfg.proxies.map(normalizeProxy) : [];
  state.pings = {};
  fillForm(cfg);
  fillLogConfig(cfg);
  renderProxyList();
  renderProxyTable();
  renderHeader();
}

// loadRaw 读取当前实例 frpc.toml 原文并刷新配置预览。
async function loadRaw() {
  const id = state.currentId;
  const raw = await api(`api/instances/${encodeURIComponent(id)}/raw`);
  if (id !== state.currentId) return;
  state.raw = raw || '';
  const preview = $('configPreview');
  if (preview) preview.textContent = state.raw || t('ui.notCreated');
}

// loadStatus 读取当前实例运行/连接状态，供顶部状态徽标与轮询显示。
async function loadStatus() {
  if (state.statusInFlight) return;
  state.statusInFlight = true;
  const id = state.currentId;
  try {
    const data = await api(`api/instances/${encodeURIComponent(id)}/status`);
    if (id !== state.currentId) return;
    if (data && data.success) {
      state.status = data;
      renderHeader();
      renderManageBody();
    }
  } finally {
    state.statusInFlight = false;
  }
}

// loadLogs 读取当前实例最近 500 行日志并刷新日志预览（自动滚到底部）。
async function loadLogs() {
  const id = state.currentId;
  const text = await api(`api/instances/${encodeURIComponent(id)}/logs`);
  if (id !== state.currentId) return;
  state.logs = text || '';
  const preview = $('logPreview');
  if (preview) {
    preview.textContent = state.logs || t('ui.noLogs');
    preview.scrollTop = preview.scrollHeight;
  }
}

// loadAllData 切换实例或初始化时重新加载配置、原文、状态与日志。
async function loadAllData() {
  state.pings = {};
  state.status = null;
  state.raw = '';
  state.logs = '';
  state.proxies = [];
  state.config = null;
  state.configLoaded = false;
  resetStructuredForm();
  renderProxyList();
  renderProxyTable();
  if ($('configPreview')) $('configPreview').textContent = t('ui.loading');
  if ($('logPreview')) $('logPreview').textContent = t('ui.loading');
  renderHeader();
  try {
    await loadConfig();
  } catch (err) {
    showToast(err.message, 'error');
  }
  await Promise.allSettled([loadRaw(), loadStatus(), loadLogs()]);
  renderHeader();
  sendTitle();
}

// reloadAfterChange 配置变更或状态切换后刷新所有实例数据。
async function reloadAfterChange() {
  try {
    await refreshInstances();
  } catch (_) {
    // 列表刷新失败不阻塞后续配置刷新。
  }
  try {
    await loadConfig();
  } catch (err) {
    state.configLoaded = false;
    renderHeader();
    showToast(t('ui.configListLoadFailed') + ': ' + err.message, 'error');
  }
  await Promise.allSettled([loadRaw(), loadStatus(), loadLogs()]);
}

// canOperate 检查是否允许发起保存操作（避免重复提交与加载窗口内提交）。
function canOperate() {
  if (state.busy) return false;
  if (!state.configLoaded) {
    showToast(t('ui.configNotLoaded'), 'error');
    return false;
  }
  if (state.status && state.status.loadingSeconds > 0) {
    showToast(t('ui.waitForLoading', [state.status.loadingSeconds]), 'error');
    return false;
  }
  return true;
}

// saveConfig 保存结构化配置（restart/reload），失败时由后端回滚并刷新界面。
// proxiesOverride 用于提交尚未确认的代理列表副本，避免请求失败或校验失败前改动本地状态。
async function saveConfig(applyMode, successMessage, proxiesOverride) {
  if (!canOperate()) return false;
  const form = readForm();
  const errorKey = validateServerForm(form);
  if (errorKey) {
    $('serverError').textContent = t(errorKey);
    showToast(t(errorKey), 'error');
    return false;
  }
  $('serverError').textContent = '';
  setBusy(true);
  showToast(t(applyMode === 'reload' ? 'ui.savingConfig' : 'ui.savingRestart'));
  try {
    const proxies = Array.isArray(proxiesOverride) ? proxiesOverride : state.proxies;
    const payload = buildConfigPayload(state.currentId, form, proxies, applyMode);
    const res = await api(`api/instances/${encodeURIComponent(state.currentId)}/config`, {
      method: 'PUT',
      body: payload,
    });
    if (res && res.appliedBy === 'disabled') {
      showToast(t('ui.configSavedDisabled'), 'success');
    } else if (successMessage) {
      showToast(successMessage, 'success');
    } else {
      showToast(t('ui.configSavedRestarting'), 'success');
    }
    await reloadAfterChange();
    return true;
  } catch (err) {
    showToast(t('ui.saveFailed') + err.message, 'error');
    await reloadAfterChange();
    return false;
  } finally {
    setBusy(false);
  }
}

// switchTab 切换五个页签并刷新该页签数据。
function switchTab(tab) {
  state.activeTab = tab;
  document.querySelectorAll('.tab').forEach((btn) => {
    const active = btn.dataset.tab === tab;
    btn.classList.toggle('active', active);
    btn.setAttribute('aria-selected', active ? 'true' : 'false');
  });
  const panels = {
    server: 'content-server',
    proxies: 'content-proxies',
    list: 'content-list',
    config: 'content-config',
    log: 'content-log',
  };
  Object.entries(panels).forEach(([name, id]) => {
    const panel = $(id);
    if (!panel) return;
    const active = name === tab;
    panel.classList.toggle('active', active);
    panel.hidden = !active;
  });
  if (tab === 'proxies') renderProxyList();
  if (tab === 'list') renderProxyTable();
  if (tab === 'config') loadRaw().catch((err) => showToast(err.message, 'error'));
  if (tab === 'log') loadLogs().catch((err) => showToast(err.message, 'error'));
}

// proxyTypeTitle 返回代理类型对应的中文/英文展示名。
function proxyTypeTitle(type) {
  const key = 'ui.proxyType' + type.charAt(0).toUpperCase() + type.slice(1);
  const translated = t(key);
  return translated === key ? type.toUpperCase() : translated;
}

// renderProxyList 渲染「添加代理」页签中的已配置代理卡片。
function renderProxyList() {
  const list = $('proxyList');
  const empty = $('proxyEmpty');
  if (!list) return;
  list.textContent = '';
  if (empty) empty.hidden = state.proxies.length > 0;
  state.proxies.forEach((proxy, index) => {
    const card = document.createElement('div');
    card.className = 'proxy-card';
    const info = document.createElement('div');
    info.className = 'proxy-card-info';
    const title = document.createElement('div');
    title.className = 'proxy-card-title';
    const badge = document.createElement('span');
    badge.className = 'type-badge';
    badge.textContent = proxy.type;
    const name = document.createElement('span');
    name.textContent = proxy.name;
    title.append(badge, name);
    const meta = document.createElement('div');
    meta.className = 'proxy-card-meta';
    const parts = [formatProxyPorts(proxy)];
    const domain = proxyDomain(proxy);
    if (domain) parts.push(domain);
    if (proxy.bandwidthLimit) parts.push(proxy.bandwidthLimit);
    meta.textContent = parts.join(' · ');
    info.append(title, meta);
    const actions = document.createElement('div');
    actions.className = 'table-actions';
    const editBtn = document.createElement('button');
    editBtn.type = 'button';
    editBtn.className = 'btn btn-ghost btn-small';
    editBtn.textContent = t('ui.edit');
    editBtn.addEventListener('click', () => openProxyModal(proxy.type, index));
    const delBtn = document.createElement('button');
    delBtn.type = 'button';
    delBtn.className = 'btn btn-danger-ghost btn-small';
    delBtn.textContent = t('ui.delete');
    delBtn.addEventListener('click', () => requestDeleteProxy(index));
    actions.append(editBtn, delBtn);
    card.append(info, actions);
    list.appendChild(card);
  });
}

// renderProxyTable 渲染「代理列表」页签表格与 Ping 延迟。
function renderProxyTable() {
  const tbody = $('proxyTableBody');
  const empty = $('proxyTableEmpty');
  if (!tbody) return;
  tbody.textContent = '';
  if (empty) empty.hidden = state.proxies.length > 0;
  state.proxies.forEach((proxy, index) => {
    const tr = document.createElement('tr');
    const typeTd = document.createElement('td');
    const badge = document.createElement('span');
    badge.className = 'type-badge';
    badge.textContent = proxy.type.toUpperCase();
    badge.title = proxyTypeTitle(proxy.type);
    typeTd.appendChild(badge);
    const nameTd = document.createElement('td');
    nameTd.textContent = proxy.name;
    const localTd = document.createElement('td');
    localTd.textContent = formatProxyPorts(proxy);
    const remoteTd = document.createElement('td');
    remoteTd.textContent = proxy.remotePort ? String(proxy.remotePort) : '-';
    const domainTd = document.createElement('td');
    domainTd.textContent = proxyDomain(proxy) || '-';
    const latencyTd = document.createElement('td');
    latencyTd.textContent = state.pings[proxy.name] || '--';
    const actionTd = document.createElement('td');
    const actions = document.createElement('div');
    actions.className = 'table-actions';
    const pingBtn = document.createElement('button');
    pingBtn.type = 'button';
    pingBtn.className = 'btn btn-ghost btn-small';
    pingBtn.textContent = t('ui.ping');
    pingBtn.addEventListener('click', () => {
      pingProxy(proxy);
    });
    const editBtn = document.createElement('button');
    editBtn.type = 'button';
    editBtn.className = 'btn btn-ghost btn-small';
    editBtn.textContent = t('ui.edit');
    editBtn.addEventListener('click', () => openProxyModal(proxy.type, index));
    const delBtn = document.createElement('button');
    delBtn.type = 'button';
    delBtn.className = 'btn btn-danger-ghost btn-small';
    delBtn.textContent = t('ui.delete');
    delBtn.addEventListener('click', () => requestDeleteProxy(index));
    actions.append(pingBtn, editBtn, delBtn);
    actionTd.appendChild(actions);
    tr.append(typeTd, nameTd, localTd, remoteTd, domainTd, latencyTd, actionTd);
    tbody.appendChild(tr);
  });
}

// pingProxy 对自定义域名发起浏览器 HEAD 请求（no-cors）测量延迟；无有效自定义域名显示「不可测」。
// 网络错误显示连接失败，超时显示超时，避免把不可达误报为低延迟。
function pingProxy(proxy) {
  const domains = Array.isArray(proxy.customDomains) ? proxy.customDomains : [];
  const domain = domains.length ? normalizePingHost(domains[0]) : '';
  if (!domain) {
    state.pings[proxy.name] = t('ui.unpingable');
    renderProxyTable();
    return Promise.resolve();
  }
  state.pings[proxy.name] = t('ui.checking');
  renderProxyTable();
  const start = performance.now();
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), 3000);
  return fetch(`https://${domain}/`, {
    method: 'HEAD',
    mode: 'no-cors',
    cache: 'no-store',
    signal: controller.signal,
  })
    .then(() => {
      state.pings[proxy.name] = `${Math.max(1, Math.round(performance.now() - start))} ms`;
    })
    .catch((err) => {
      state.pings[proxy.name] = err && err.name === 'AbortError' ? t('ui.timeout') : t('ui.connectFailed');
    })
    .finally(() => {
      clearTimeout(timer);
      renderProxyTable();
    });
}

// pingAll 依次 Ping 全部代理，避免并发打开过多连接。
async function pingAll() {
  for (const proxy of state.proxies.slice()) {
    await pingProxy(proxy);
  }
}

// requestDeleteProxy 弹出确认框，确认后热重载删除代理。
function requestDeleteProxy(index) {
  const proxy = state.proxies[index];
  if (!proxy) return;
  showConfirm({
    title: t('ui.deleteProxyConfirmTitle'),
    message: t('ui.confirmDeleteProxy', [proxy.name]),
    confirmText: t('ui.delete'),
    onConfirm: async () => {
      if (state.busy) return;
      const nextProxies = state.proxies.filter((_, i) => i !== index);
      await saveConfig('reload', t('ui.proxyDeleted'), nextProxies);
    },
  });
}

// proxyFieldTemplate 生成弹窗表单字段 HTML（仅插入受信任的翻译文案）。
function proxyFieldTemplate(id, labelKey, placeholderKey, type = 'text') {
  const placeholder = placeholderKey ? ` placeholder="${escapeHtml(t(placeholderKey))}"` : '';
  return `<label class="field"><span>${escapeHtml(t(labelKey))}</span><input id="${id}" type="${type}" autocomplete="off"${placeholder}></label>`;
}

// renderProxyModal 根据代理类型渲染弹窗字段并回填待编辑值。
function renderProxyModal(proxy) {
  const type = state.modalType;
  const isHttp = type === 'http' || type === 'https';
  const isSecure = type === 'stcp' || type === 'xtcp';
  const isPort = type === 'tcp' || type === 'udp';
  let html = '<div class="form-grid">';
  html += proxyFieldTemplate('proxyName', 'ui.proxyNameLabel', 'ui.proxyNamePlaceholder');
  html += `<label class="field"><span>${escapeHtml(t('ui.localIP'))}</span><input id="proxyLocalIP" type="text" autocomplete="off" value="127.0.0.1"></label>`;
  html += proxyFieldTemplate('proxyLocalPort', 'ui.localPort', 'ui.localPortPlaceholder', 'number');
  if (isPort) html += proxyFieldTemplate('proxyRemotePort', 'ui.remotePort', 'ui.remotePortPlaceholder', 'number');
  html += '</div>';

  if (isHttp) {
    html += `<div class="proxy-form-section">`;
    html += `<p class="proxy-form-section-title">${escapeHtml(t('ui.customDomains'))} / ${escapeHtml(t('ui.subdomain'))}</p>`;
    html += `<div class="radio-row">`;
    html += `<label><input type="radio" name="proxyDomainMode" value="custom" checked> ${escapeHtml(t('ui.customDomainsLabel'))}</label>`;
    html += `<label><input type="radio" name="proxyDomainMode" value="subdomain"> ${escapeHtml(t('ui.subdomain'))}</label>`;
    html += `</div>`;
    html += `<div id="proxyCustomDomainsWrap"><label class="field"><span>${escapeHtml(t('ui.customDomainsLabel'))}</span><input id="proxyCustomDomains" type="text" autocomplete="off" placeholder="${escapeHtml(t('ui.customDomainsPlaceholder'))}"></label></div>`;
    html += `<div id="proxySubDomainWrap"><label class="field"><span>${escapeHtml(t('ui.subdomain'))}</span><input id="proxySubDomain" type="text" autocomplete="off" placeholder="${escapeHtml(t('ui.subdomainPlaceholder'))}"></label></div>`;
    html += `<label class="field"><span>${escapeHtml(t('ui.paths'))}</span><input id="proxyLocations" type="text" autocomplete="off" placeholder="${escapeHtml(t('ui.pathsPlaceholder'))}"></label>`;
    html += `</div>`;
    html += '<div class="form-grid">';
    html += proxyFieldTemplate('proxyHttpUser', 'ui.username', 'ui.httpAuthPlaceholder');
    html += `<label class="field"><span>${escapeHtml(t('ui.password'))}</span><input id="proxyHttpPassword" type="password" autocomplete="new-password" placeholder="${escapeHtml(t('ui.httpAuthPlaceholder'))}"></label>`;
    html += '</div>';
  }

  if (isSecure) {
    html += '<div class="form-grid">';
    html += `<label class="field span-2"><span>${escapeHtml(t('ui.secretKey'))}</span><input id="proxySecretKey" type="text" autocomplete="off" placeholder="${escapeHtml(t('ui.secretKeyPlaceholder'))}"></label>`;
    html += '</div>';
  }

  html += '<div class="form-grid">';
  html += `<label class="field"><span>${escapeHtml(t('ui.bandwidthLimit'))}</span><input id="proxyBandwidth" type="text" autocomplete="off" placeholder="${escapeHtml(t('ui.bandwidthLimitPlaceholder'))}"></label>`;
  html += `<div class="field"><span>${escapeHtml(t('ui.encryption'))} / ${escapeHtml(t('ui.compression'))}</span><div class="radio-row"><label><input id="proxyUseEncryption" type="checkbox"> ${escapeHtml(t('ui.encryption'))}</label><label><input id="proxyUseCompression" type="checkbox"> ${escapeHtml(t('ui.compression'))}</label></div></div>`;
  html += '</div>';

  const body = $('modalBody');
  body.innerHTML = html;
  $('proxyName').value = proxy.name || '';
  $('proxyLocalIP').value = proxy.localIP || '127.0.0.1';
  $('proxyLocalPort').value = proxy.localPort != null && proxy.localPort !== 0 ? String(proxy.localPort) : '';
  if ($('proxyRemotePort')) $('proxyRemotePort').value = proxy.remotePort ? String(proxy.remotePort) : '';
  if ($('proxyCustomDomains')) $('proxyCustomDomains').value = (proxy.customDomains || []).join(', ');
  if ($('proxySubDomain')) $('proxySubDomain').value = proxy.subDomain || '';
  if ($('proxyLocations')) $('proxyLocations').value = (proxy.locations || []).join(', ');
  if ($('proxyHttpUser')) $('proxyHttpUser').value = proxy.httpUser || '';
  if ($('proxyHttpPassword')) $('proxyHttpPassword').value = proxy.httpPassword || '';
  if ($('proxySecretKey')) $('proxySecretKey').value = proxy.secretKey || '';
  if ($('proxyUseEncryption')) $('proxyUseEncryption').checked = Boolean(proxy.useEncryption);
  if ($('proxyUseCompression')) $('proxyUseCompression').checked = Boolean(proxy.useCompression);
  if ($('proxyBandwidth')) $('proxyBandwidth').value = proxy.bandwidthLimit || '';

  if (isHttp) {
    const useSubDomain = Boolean(String(proxy.subDomain || '').trim()) && !(proxy.customDomains || []).length;
    document.querySelectorAll('input[name="proxyDomainMode"]').forEach((radio) => {
      radio.checked = radio.value === (useSubDomain ? 'subdomain' : 'custom');
      radio.addEventListener('change', toggleDomainMode);
    });
    toggleDomainMode();
  }
}

// toggleDomainMode 按单选结果显示自定义域名或子域名输入框。
function toggleDomainMode() {
  const selected = document.querySelector('input[name="proxyDomainMode"]:checked');
  const mode = selected ? selected.value : 'custom';
  const customWrap = $('proxyCustomDomainsWrap');
  const subWrap = $('proxySubDomainWrap');
  if (customWrap) customWrap.hidden = mode !== 'custom';
  if (subWrap) subWrap.hidden = mode !== 'subdomain';
}

// openProxyModal 打开新增/编辑代理弹窗；index=-1 表示新增。
function openProxyModal(type, index) {
  const editing = typeof index === 'number' && index >= 0;
  state.editingProxyIndex = editing ? index : -1;
  const base = editing ? state.proxies[index] : null;
  state.modalType = base && base.type ? base.type : type || 'tcp';
  state.modalOriginalProxy = base
    ? { customDomains: (base.customDomains || []).slice(), subDomain: base.subDomain || '' }
    : null;
  const proxy = base
    ? { ...base, customDomains: (base.customDomains || []).slice(), locations: (base.locations || []).slice() }
    : {
        name: '',
        type: state.modalType,
        localIP: '127.0.0.1',
        localPort: '',
        remotePort: '',
        customDomains: [],
        subDomain: '',
        locations: [],
        httpUser: '',
        httpPassword: '',
        secretKey: '',
        useEncryption: false,
        useCompression: false,
        bandwidthLimit: '',
      };
  $('proxyModalTitle').textContent = editing ? t('ui.editProxy', [proxy.name || proxy.type]) : t('ui.addProxy');
  $('proxyFormError').textContent = '';
  $('modalConfirmBtn').textContent = editing ? t('ui.saveChanges') : t('ui.addAndApply');
  renderProxyModal(proxy);
  $('modal').hidden = false;
  const nameInput = $('proxyName');
  if (nameInput) nameInput.focus();
}

// closeProxyModal 关闭代理弹窗并清理编辑上下文。
function closeProxyModal() {
  $('modal').hidden = true;
  state.editingProxyIndex = -1;
  state.modalOriginalProxy = null;
  $('proxyFormError').textContent = '';
}

// readProxyModalForm 读取代理弹窗当前输入并组装代理对象。
function readProxyModalForm() {
  const modeEl = document.querySelector('input[name="proxyDomainMode"]:checked');
  const mode = modeEl ? modeEl.value : 'custom';
  const original = state.modalOriginalProxy;
  // 原文同时配置 customDomains 与 subDomain 时，编辑保留未在当前单选中显示的另一字段，避免静默丢失。
  const originalHasBoth = Boolean(original && original.customDomains.length && String(original.subDomain || '').trim());
  const inputDomains = $('proxyCustomDomains') ? splitList($('proxyCustomDomains').value) : [];
  const inputSubDomain = $('proxySubDomain') ? $('proxySubDomain').value.trim() : '';
  const customDomains = mode === 'custom' ? inputDomains : (originalHasBoth ? original.customDomains.slice() : []);
  const subDomain = mode === 'custom' ? (originalHasBoth ? original.subDomain : '') : inputSubDomain;
  return {
    name: $('proxyName').value.trim(),
    type: state.modalType,
    localIP: $('proxyLocalIP').value.trim() || '127.0.0.1',
    localPort: $('proxyLocalPort').value.trim(),
    remotePort: $('proxyRemotePort') ? $('proxyRemotePort').value.trim() : '',
    customDomains,
    subDomain,
    locations: $('proxyLocations') ? splitList($('proxyLocations').value) : [],
    httpUser: $('proxyHttpUser') ? $('proxyHttpUser').value : '',
    httpPassword: $('proxyHttpPassword') ? $('proxyHttpPassword').value : '',
    secretKey: $('proxySecretKey') ? $('proxySecretKey').value : '',
    useEncryption: $('proxyUseEncryption') ? $('proxyUseEncryption').checked : false,
    useCompression: $('proxyUseCompression') ? $('proxyUseCompression').checked : false,
    bandwidthLimit: $('proxyBandwidth') ? $('proxyBandwidth').value.trim() : '',
  };
}

// confirmProxyModal 校验代理表单并保存后触发热重载。
async function confirmProxyModal() {
  if (!state.modalType || state.busy) return;
  const proxy = readProxyModalForm();
  const validation = validateProxy(proxy, state.proxies, state.editingProxyIndex);
  if (!validation.ok) {
    $('proxyFormError').textContent = t(validation.errorKey);
    return;
  }
  const editing = state.editingProxyIndex >= 0;
  const nextProxies = state.proxies.slice();
  if (editing) {
    nextProxies[state.editingProxyIndex] = proxy;
  } else {
    nextProxies.push(proxy);
  }
  const ok = await saveConfig('reload', t(editing ? 'ui.proxyEdited' : 'ui.proxyAdded'), nextProxies);
  if (ok) closeProxyModal();
}

// openRawModal 打开完整配置编辑弹窗并加载最新原文。
async function openRawModal() {
  try {
    const raw = await api(`api/instances/${encodeURIComponent(state.currentId)}/raw`);
    $('configEditor').value = raw || '';
    $('rawError').textContent = '';
    $('configModal').hidden = false;
    $('configEditor').focus();
  } catch (err) {
    showToast(err.message, 'error');
  }
}

// closeRawModal 关闭完整配置编辑弹窗。
function closeRawModal() {
  $('configModal').hidden = true;
  $('rawError').textContent = '';
}

// saveRawConfig 保存原文 TOML 并经后端校验后重启；失败时保留编辑内容供修正。
async function saveRawConfig() {
  if (!canOperate()) return;
  setBusy(true);
  $('rawError').textContent = '';
  try {
    const res = await api(`api/instances/${encodeURIComponent(state.currentId)}/raw`, {
      method: 'PUT',
      body: { config: $('configEditor').value, applyMode: 'restart' },
    });
    closeRawModal();
    if (res && res.appliedBy === 'disabled') {
      showToast(t('ui.configSavedDisabled'), 'success');
    } else {
      showToast(t('ui.configSavedRestarting'), 'success');
    }
    await reloadAfterChange();
  } catch (err) {
    $('rawError').textContent = err.message;
    showToast(t('ui.saveFailed') + err.message, 'error');
  } finally {
    setBusy(false);
  }
}

// saveLogConfig 保存日志级别与保留天数并应用。
async function saveLogConfig() {
  if (!canOperate()) return;
  const level = $('logLevel').value;
  const days = Number($('logMaxDays').value);
  if (!Number.isInteger(days) || days < 0) {
    showToast(t('ui.invalidLogMaxDays'), 'error');
    return;
  }
  setBusy(true);
  try {
    const res = await api(`api/instances/${encodeURIComponent(state.currentId)}/log-config`, {
      method: 'PUT',
      body: { logLevel: level, logMaxDays: days },
    });
    if (res && res.appliedBy === 'disabled') {
      showToast(t('ui.logConfigSavedDisabled'), 'success');
    } else {
      showToast(t('ui.logConfigSavedRestarting'), 'success');
    }
    await reloadAfterChange();
  } catch (err) {
    showToast(t('ui.saveLogConfigFailed') + ': ' + err.message, 'error');
  } finally {
    setBusy(false);
  }
}

// requestClearLogs 弹出确认框，确认后清空当前实例日志。
function requestClearLogs() {
  showConfirm({
    title: t('ui.confirmTitle'),
    message: t('ui.confirmClearLogs'),
    confirmText: t('ui.clear'),
    onConfirm: async () => {
      try {
        await api(`api/instances/${encodeURIComponent(state.currentId)}/logs`, { method: 'DELETE' });
        showToast(t('ui.logsCleared'), 'success');
        await loadLogs();
      } catch (err) {
        showToast(t('ui.clearLogsFailed') + ': ' + err.message, 'error');
      }
    },
  });
}

// openNewInstanceModal 重置并打开新建配置弹窗。
function openNewInstanceModal() {
  $('newInstanceId').value = '';
  $('newInstanceName').value = '';
  $('instanceModalError').textContent = '';
  $('instanceModalOverlay').hidden = false;
  $('newInstanceId').focus();
}

// closeNewInstanceModal 关闭新建配置弹窗。
function closeNewInstanceModal() {
  $('instanceModalOverlay').hidden = true;
}

// createInstance 校验 id 后创建实例并切换到新实例。
async function createInstance() {
  const id = $('newInstanceId').value.trim();
  const name = $('newInstanceName').value.trim() || id;
  const error = $('instanceModalError');
  if (!id) {
    error.textContent = t('ui.enterConfigName');
    return;
  }
  if (!isValidInstanceId(id)) {
    error.textContent = t('ui.invalidInstanceId');
    return;
  }
  if (state.instances.some((item) => item.id === id)) {
    error.textContent = t('ui.configExists');
    return;
  }
  if (state.busy) return;
  setBusy(true);
  error.textContent = '';
  try {
    await api('api/instances', { method: 'POST', body: { id, name } });
    closeNewInstanceModal();
    state.currentId = id;
    await refreshInstances();
    showToast(t('ui.configCreated', [id]), 'success');
    await loadAllData();
  } catch (err) {
    error.textContent = err.message;
  } finally {
    setBusy(false);
  }
}

// renderSwitchList 渲染切换配置弹窗中的实例列表。
function renderSwitchList() {
  const box = $('switchInstanceList');
  if (!box) return;
  box.textContent = '';
  state.instances.forEach((inst) => {
    const btn = document.createElement('button');
    btn.type = 'button';
    btn.className = 'instance-item' + (inst.id === state.currentId ? ' active' : '');
    const info = document.createElement('div');
    const name = document.createElement('div');
    name.className = 'instance-item-name';
    name.textContent = inst.name;
    const meta = document.createElement('div');
    meta.className = 'instance-item-meta';
    meta.textContent = `${inst.id} · ${inst.isDefault ? t('ui.defaultConfig') : t('ui.customConfig')} · ${inst.enabled ? t('ui.enabled') : t('ui.disabled')}`;
    info.append(name, meta);
    const badge = document.createElement('span');
    badge.className = 'status-chip ' + (inst.enabled ? 'status-success' : 'status-offline');
    badge.textContent = inst.enabled ? t('ui.enabled') : t('ui.disabled');
    btn.append(info, badge);
    btn.addEventListener('click', () => {
      switchInstance(inst.id);
    });
    box.appendChild(btn);
  });
}

// openSwitchModal 打开切换配置弹窗并刷新列表。
function openSwitchModal() {
  renderSwitchList();
  $('switchInstanceModalOverlay').hidden = false;
}

// closeSwitchModal 关闭切换配置弹窗。
function closeSwitchModal() {
  $('switchInstanceModalOverlay').hidden = true;
}

// switchInstance 切换当前实例并重新加载其配置/状态/日志。
async function switchInstance(id) {
  closeSwitchModal();
  if (id === state.currentId) return;
  if (state.busy) {
    showToast(t('ui.processing'), 'error');
    return;
  }
  state.currentId = id;
  state.status = null;
  renderHeader();
  await loadAllData();
}

// openManageModal 打开配置管理弹窗并刷新内容。
function openManageModal() {
  renderManageBody();
  $('instanceManageModalOverlay').hidden = false;
}

// closeManageModal 关闭配置管理弹窗。
function closeManageModal() {
  $('instanceManageModalOverlay').hidden = true;
}

// renderManageBody 渲染当前实例的管理信息与操作按钮。
function renderManageBody() {
  const box = $('instanceManageBody');
  if (!box) return;
  box.textContent = '';
  const inst = currentInstance();
  if (!inst) {
    const loading = document.createElement('p');
    loading.className = 'tip';
    loading.textContent = t('ui.loading');
    box.appendChild(loading);
    return;
  }
  const grid = document.createElement('div');
  grid.className = 'manage-grid';
  const stats = [
    [t('ui.currentConfig'), inst.name],
    ['ID', inst.id],
    [t('ui.status'), inst.enabled ? t('ui.enabled') : t('ui.disabled')],
    [t('ui.tabConfig'), inst.hasConfig ? 'frpc.toml' : t('ui.notCreated')],
  ];
  stats.forEach(([label, value]) => {
    const item = document.createElement('div');
    item.className = 'manage-stat';
    const labelEl = document.createElement('div');
    labelEl.className = 'manage-stat-label';
    labelEl.textContent = label;
    const valueEl = document.createElement('div');
    valueEl.className = 'manage-stat-value';
    valueEl.textContent = value;
    item.append(labelEl, valueEl);
    grid.appendChild(item);
  });
  const actions = document.createElement('div');
  actions.className = 'manage-actions';
  const toggleBtn = document.createElement('button');
  toggleBtn.type = 'button';
  toggleBtn.className = 'btn btn-ghost';
  toggleBtn.textContent = inst.enabled ? t('ui.disableConfig') : t('ui.enableConfig');
  toggleBtn.addEventListener('click', () => requestToggleInstance(inst));
  const renameBtn = document.createElement('button');
  renameBtn.type = 'button';
  renameBtn.className = 'btn btn-ghost';
  renameBtn.textContent = t('ui.renameConfig');
  renameBtn.addEventListener('click', openRenameModal);
  const deleteBtn = document.createElement('button');
  deleteBtn.type = 'button';
  deleteBtn.className = 'btn btn-danger-ghost';
  deleteBtn.textContent = t('ui.deleteConfig');
  deleteBtn.disabled = Boolean(inst.isDefault);
  deleteBtn.addEventListener('click', () => requestDeleteInstance(inst));
  actions.append(toggleBtn, renameBtn, deleteBtn);
  box.append(grid, actions);
}

// requestToggleInstance 切换实例启用状态；禁用前弹确认框。
function requestToggleInstance(inst) {
  if (state.busy) return;
  if (inst.enabled) {
    showConfirm({
      title: t('ui.confirmTitle'),
      message: t('ui.confirmDisableConfig', [inst.name]),
      confirmText: t('ui.disable'),
      onConfirm: () => doToggleInstance(inst, false),
    });
  } else {
    doToggleInstance(inst, true);
  }
}

// doToggleInstance 调用 PATCH 更新启用状态并刷新界面。
async function doToggleInstance(inst, enabled) {
  if (state.busy) return;
  setBusy(true);
  try {
    await api(`api/instances/${encodeURIComponent(inst.id)}`, { method: 'PATCH', body: { enabled } });
    await refreshInstances();
    await loadStatus();
    renderManageBody();
    showToast(t('ui.configActionDone', [inst.name, enabled ? t('ui.enabled') : t('ui.disabled')]), 'success');
  } catch (err) {
    showToast(t('ui.configActionFailed', [enabled ? t('ui.enable') : t('ui.disable')]) + ': ' + err.message, 'error');
  } finally {
    setBusy(false);
  }
}

// openRenameModal 打开重命名弹窗并填入当前显示名。
function openRenameModal() {
  $('renameInstanceName').value = currentName();
  $('renameInstanceError').textContent = '';
  $('renameInstanceModalOverlay').hidden = false;
  $('renameInstanceName').focus();
}

// closeRenameModal 关闭重命名弹窗。
function closeRenameModal() {
  $('renameInstanceModalOverlay').hidden = true;
}

// renameCurrentInstance 调用 PATCH 修改显示名称并刷新标题。
async function renameCurrentInstance() {
  const name = $('renameInstanceName').value.trim();
  const error = $('renameInstanceError');
  if (!name) {
    error.textContent = t('ui.enterDisplayName');
    return;
  }
  if (state.busy) return;
  setBusy(true);
  error.textContent = '';
  try {
    await api(`api/instances/${encodeURIComponent(state.currentId)}`, { method: 'PATCH', body: { name } });
    closeRenameModal();
    await refreshInstances();
    renderHeader();
    sendTitle();
    showToast(t('ui.configRenamed', [name]), 'success');
  } catch (err) {
    error.textContent = err.message;
  } finally {
    setBusy(false);
  }
}

// requestDeleteInstance 弹出确认框，确认后删除当前非默认实例。
function requestDeleteInstance(inst) {
  if (state.busy) return;
  if (inst.isDefault) {
    showToast(t('ui.defaultNotDeletable'), 'error');
    return;
  }
  showConfirm({
    title: t('ui.deleteConfirmTitle'),
    message: t('ui.confirmDeleteConfig', [inst.name]),
    confirmText: t('ui.delete'),
    onConfirm: async () => {
      if (state.busy) return;
      setBusy(true);
      try {
        await api(`api/instances/${encodeURIComponent(inst.id)}`, { method: 'DELETE' });
        closeManageModal();
        await refreshInstances();
        await loadAllData();
        showToast(t('ui.configDeleted', [inst.name]), 'success');
      } catch (err) {
        showToast(t('ui.deleteConfigFailed') + ': ' + err.message, 'error');
      } finally {
        setBusy(false);
      }
    },
  });
}

// toggleLanguage 手动切换中英文并刷新界面文案。
async function toggleLanguage() {
  const next = state.locale === 'zh-CN' ? 'en-US' : 'zh-CN';
  await loadLocale(next);
  applyI18n();
  $('configPreview').textContent = state.raw || t('ui.notCreated');
  $('logPreview').textContent = state.logs || t('ui.noLogs');
  sendTitle();
}

// bindEvents 注册所有按钮、表单与弹窗事件。
function bindEvents() {
  document.querySelectorAll('.tab').forEach((btn) => {
    btn.addEventListener('click', () => switchTab(btn.dataset.tab));
  });
  $('instanceSwitcher').addEventListener('click', openSwitchModal);
  $('newInstanceBtn').addEventListener('click', openNewInstanceModal);
  $('manageInstanceBtn').addEventListener('click', openManageModal);
  $('themeToggleBtn').addEventListener('click', () => {
    state.userThemeChosen = true;
    applyTheme(state.theme === 'dark' ? 'light' : 'dark', true);
  });
  $('langToggleBtn').addEventListener('click', () => {
    toggleLanguage().catch((err) => console.error('toggle language failed', err));
  });
  $('toggleTokenBtn').addEventListener('click', () => {
    const input = $('authToken');
    const show = input.type === 'password';
    input.type = show ? 'text' : 'password';
    $('toggleTokenBtn').textContent = show ? t('ui.hideToken') : t('ui.showToken');
  });
  $('wireProtocolEnabled').addEventListener('change', updateWireProtocolVisibility);
  $('saveBasicBtn').addEventListener('click', () => {
    saveConfig('restart');
  });

  document.querySelectorAll('.proxy-type-card').forEach((btn) => {
    btn.addEventListener('click', () => openProxyModal(btn.dataset.proxyType, -1));
  });
  $('pingAllBtn').addEventListener('click', () => {
    pingAll();
  });
  $('refreshListBtn').addEventListener('click', () => {
    reloadAfterChange();
  });
  $('fullEditBtn').addEventListener('click', openRawModal);
  $('refreshLogsBtn').addEventListener('click', () => {
    loadLogs().catch((err) => showToast(t('ui.logLoadFailed') + ': ' + err.message, 'error'));
  });
  $('clearLogsBtn').addEventListener('click', requestClearLogs);
  $('saveLogConfigBtn').addEventListener('click', saveLogConfig);

  $('proxyModalCloseBtn').addEventListener('click', closeProxyModal);
  $('proxyModalCancelBtn').addEventListener('click', closeProxyModal);
  $('modalConfirmBtn').addEventListener('click', confirmProxyModal);
  $('rawModalCloseBtn').addEventListener('click', closeRawModal);
  $('rawCancelBtn').addEventListener('click', closeRawModal);
  $('saveRawBtn').addEventListener('click', saveRawConfig);

  $('confirmCancelBtn').addEventListener('click', closeConfirm);
  $('confirmOkBtn').addEventListener('click', () => {
    const callback = state.confirmCallback;
    closeConfirm();
    if (callback) callback();
  });

  $('newInstanceCloseBtn').addEventListener('click', closeNewInstanceModal);
  $('newInstanceCancelBtn').addEventListener('click', closeNewInstanceModal);
  $('createInstanceBtn').addEventListener('click', createInstance);

  $('renameInstanceCloseBtn').addEventListener('click', closeRenameModal);
  $('renameInstanceCancelBtn').addEventListener('click', closeRenameModal);
  $('renameInstanceBtn').addEventListener('click', renameCurrentInstance);

  $('switchInstanceCloseBtn').addEventListener('click', closeSwitchModal);
  $('manageInstanceCloseBtn').addEventListener('click', closeManageModal);

  const closableOverlays = [
    ['modal', closeProxyModal],
    ['configModal', closeRawModal],
    ['confirmOverlay', closeConfirm],
    ['instanceModalOverlay', closeNewInstanceModal],
    ['renameInstanceModalOverlay', closeRenameModal],
    ['switchInstanceModalOverlay', closeSwitchModal],
    ['instanceManageModalOverlay', closeManageModal],
  ];
  closableOverlays.forEach(([id, close]) => {
    const overlay = $(id);
    overlay.addEventListener('click', (event) => {
      if (event.target === overlay && !state.busy) close();
    });
  });

  document.addEventListener('keydown', (event) => {
    if (event.key !== 'Escape' || state.busy) return;
    if (!$('confirmOverlay').hidden) closeConfirm();
    else if (!$('modal').hidden) closeProxyModal();
    else if (!$('configModal').hidden) closeRawModal();
    else if (!$('renameInstanceModalOverlay').hidden) closeRenameModal();
    else if (!$('instanceModalOverlay').hidden) closeNewInstanceModal();
    else if (!$('switchInstanceModalOverlay').hidden) closeSwitchModal();
    else if (!$('instanceManageModalOverlay').hidden) closeManageModal();
  });
}

// handleHostContext 处理宿主下发的 ffos:context（locale/theme/user）。
function handleHostContext(data) {
  const ctx = data.context && typeof data.context === 'object' ? data.context : data;
  if (ctx.theme === 'dark' || ctx.theme === 'light') {
    if (!state.userThemeChosen) applyTheme(ctx.theme, false);
  }
  if (ctx.locale) {
    loadLocale(ctx.locale).then(() => {
      applyI18n();
      sendTitle();
    });
  }
}

// startTimers 启动状态轮询（3s）与日志页签自动刷新（2s）。
function startTimers() {
  clearInterval(state.statusTimer);
  clearInterval(state.logTimer);
  state.statusTimer = setInterval(() => {
    if (!document.hidden) loadStatus().catch(() => {});
  }, 3000);
  state.logTimer = setInterval(() => {
    if (!document.hidden && state.activeTab === 'log') loadLogs().catch(() => {});
  }, 2000);
}

// init 初始化主题、语言、事件、实例数据与宿主上下文握手。
async function init() {
  bindEvents();
  window.addEventListener('message', (event) => {
    if (window.parent && window.parent !== window && event.source !== window.parent) return;
    const data = event.data;
    if (!data || data.v !== 1 || data.type !== 'ffos:context') return;
    if (data.appId && data.appId !== APP_ID) return;
    handleHostContext(data);
  });
  let storedTheme = null;
  try {
    storedTheme = localStorage.getItem(THEME_STORAGE_KEY);
  } catch (_) {
    storedTheme = null;
  }
  if (storedTheme === 'dark' || storedTheme === 'light') {
    state.userThemeChosen = true;
    applyTheme(storedTheme, false);
  } else {
    applyTheme('light', false);
  }
  await loadLocale(chooseLocale(null));
  applyI18n();
  renderHeader();
  sendContextRequest();
  try {
    await refreshInstances();
  } catch (err) {
    showToast(t('ui.configListLoadFailed') + ': ' + err.message, 'error');
  }
  await loadAllData();
  startTimers();
  window.addEventListener('beforeunload', () => {
    clearInterval(state.statusTimer);
    clearInterval(state.logTimer);
  });
}

init().catch((err) => {
  console.error('frpc ui init failed', err);
  showToast(err && err.message ? err.message : t('ui.unknownError'), 'error');
});
