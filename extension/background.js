// Service worker: defaults + optional online refresh of official zh-TW trade dictionaries.
const DEFAULTS = { enabled: true, mode: 'zh', s2tInput: true };

chrome.runtime.onInstalled.addListener(() => {
  ensureBridgeAlarm();
  connectBridge();
  chrome.storage.local.get(Object.keys(DEFAULTS), (cur) => {
    const next = {};
    for (const k of Object.keys(DEFAULTS)) if (cur[k] === undefined) next[k] = DEFAULTS[k];
    if (Object.keys(next).length) chrome.storage.local.set(next);
  });
});

async function getJson(url) {
  const res = await fetch(url, { headers: { Accept: 'application/json' }, credentials: 'omit' });
  if (!res.ok) throw new Error(url + ' HTTP ' + res.status);
  return res.json();
}

function indexStats(json) {
  const byId = {};
  const groups = {};
  for (const g of json.result || []) {
    groups[g.id] = g;
    for (const e of g.entries || []) {
      (byId[e.id] || (byId[e.id] = [])).push(e.text);
    }
  }
  return { byId, groups };
}

async function refreshDictionary() {
  const [enStats, twStats, enStatic, twStatic, enFilters, twFilters, enItems, twItems] = await Promise.all([
    getJson('https://www.pathofexile.com/api/trade2/data/stats'),
    getJson('https://pathofexile.tw/api/trade2/data/stats'),
    getJson('https://www.pathofexile.com/api/trade2/data/static'),
    getJson('https://pathofexile.tw/api/trade2/data/static'),
    getJson('https://www.pathofexile.com/api/trade2/data/filters'),
    getJson('https://pathofexile.tw/api/trade2/data/filters'),
    getJson('https://www.pathofexile.com/api/trade2/data/items'),
    getJson('https://pathofexile.tw/api/trade2/data/items'),
  ]);

  const enS = indexStats(enStats);
  const twS = indexStats(twStats);
  const byId = {};
  const variants = {};
  const enById = {};
  const templates = {};
  const textMap = {};
  for (const g of enStats.result || []) {
    for (const e of g.entries || []) {
      const twList = twS.byId[e.id];
      const enList = enS.byId[e.id] || [];
      if (!twList) continue;
      const idx = Math.max(0, enList.indexOf(e.text));
      const z = twList.length === enList.length ? twList[idx] : twList[Math.min(idx, twList.length - 1)];
      if (!z) continue;
      if (enList.length > 1 || twList.length > 1) {
        (variants[e.id] || (variants[e.id] = {}))[e.text] = z;
      } else {
        byId[e.id] = z;
        enById[e.id] = e.text;
      }
      templates[e.text] = z;
      (textMap[e.text] || (textMap[e.text] = new Set())).add(z);
    }
  }
  // recover EN ids missing on TW when the English text is translated elsewhere
  for (const g of enStats.result || []) {
    for (const e of g.entries || []) {
      if (twS.byId[e.id]) continue;
      const set = textMap[e.text];
      if (set && set.size) {
        const z = set.values().next().value;
        (variants[e.id] || (variants[e.id] = {}))[e.text] = z;
        templates[e.text] = templates[e.text] || z;
      }
    }
  }
  const labels = {};
  for (const g of enStats.result || []) {
    const tg = twS.groups[g.id];
    if (tg && tg.label) labels[g.id] = tg.label;
  }

  const staticIds = {};
  const staticLabels = {};
  const sep = {};
  const twStaticGroups = twStatic.result || [];
  (enStatic.result || []).forEach((g, gi) => {
    const tg = twStaticGroups[gi];
    if (!tg) return;
    if (g.label && tg.label) staticLabels[g.label] = tg.label;
    const tb = {};
    (tg.entries || []).forEach((e, i) => { tb[(e.id || '') + '#' + i] = e; });
    (g.entries || []).forEach((e, i) => {
      const t = tb[(e.id || '') + '#' + i];
      if (!t || !t.text) return;
      if (e.id === 'sep') { if (e.text) sep[e.text] = t.text; return; }
      if (e.id && t.text) staticIds[e.id] = t.text;
    });
  });

  const filters = { titles: {}, texts: {}, tips: {}, opts: {} };
  const filterUi = {};
  const twFG = {};
  for (const g of twFilters.result || []) twFG[g.id] = g;
  for (const g of enFilters.result || []) {
    const tg = twFG[g.id];
    if (!tg) continue;
    if (g.title && tg.title) {
      filters.titles[g.id] = tg.title;
      filterUi[g.title] = tg.title;
    }
    const tf = {};
    for (const f of tg.filters || []) tf[f.id] = f;
    for (const f of g.filters || []) {
      const t = tf[f.id];
      if (!t) continue;
      const key = g.id + '|' + f.id;
      if (f.text && t.text) { filters.texts[key] = t.text; filterUi[f.text] = t.text; }
      if (f.tip && t.tip) filters.tips[key] = t.tip;
      const to = {};
      for (const o of ((t.option && t.option.options) || [])) to[String(o.id)] = o;
      for (const o of ((f.option && f.option.options) || [])) {
        const z = to[String(o.id)];
        if (z && o.text && z.text) {
          filters.opts[key + '|' + String(o.id)] = z.text;
          filterUi[o.text] = z.text;
        }
      }
    }
  }

  // Items: align by category id and exact position only when category lengths match;
  // otherwise match uniques by flags and bases by relative order is unsafe, so only
  // update entries whose English text can be paired through identical category order
  // when counts match. Conservative.
  const items = { base: {}, names: {}, full: {}, labels: {}, revBase: {}, revNames: {}, revFull: {} };
  const twIG = {};
  for (const g of twItems.result || []) twIG[g.id] = g;
  for (const g of enItems.result || []) {
    const tg = twIG[g.id];
    if (!tg) continue;
    if (g.label && tg.label) items.labels[g.label] = tg.label;
    const enE = g.entries || [];
    const twE = tg.entries || [];
    if (enE.length !== twE.length) continue;
    for (let i = 0; i < enE.length; i++) {
      const e = enE[i], t = twE[i];
      const eu = !!(e.flags && e.flags.unique);
      const tu = !!(t.flags && t.flags.unique);
      if (eu !== tu) continue;
      if (eu) {
        if (e.name && t.name) { items.names[e.name] = t.name; items.revNames[t.name] = e.name; }
        if (e.type && t.type) { items.base[e.type] = t.type; items.revBase[t.type] = e.type; }
        if (e.text && t.text) { items.full[e.text] = t.text; items.revFull[t.text] = e.text; }
      } else if (e.type && t.type) {
        items.base[e.type] = t.type;
        items.revBase[t.type] = e.type;
      }
    }
  }

  const override = {
    updatedAt: new Date().toISOString(),
    stats: { byId, variants, labels, enById },
    templates,
    static: { ids: staticIds, labels: staticLabels, sep },
    filters,
    filterUi,
    items,
  };
  await chrome.storage.local.set({ dictOverride: override, dictOverrideAt: override.updatedAt });
  return {
    ok: true,
    updatedAt: override.updatedAt,
    stats: Object.keys(byId).length + Object.keys(variants).length,
    static: Object.keys(staticIds).length,
    items: Object.keys(items.base).length + Object.keys(items.names).length,
  };
}

chrome.runtime.onMessage.addListener((msg, _sender, sendResponse) => {
  if (!msg) return;
  if (msg.type === 'refreshDict') {
    refreshDictionary().then(sendResponse).catch((e) => sendResponse({ ok: false, error: String(e && e.message || e) }));
    return true;
  }
  if (msg.type === 'getBridgeStatus' || msg.type === 'pingBridge' || msg.type === 'poe2_wake_bridge') {
    if (!bridgeConnected) {
      bridgeBackoffIdx = 0;
      connectBridge();
    }
    sendResponse({ ok: true, connected: bridgeConnected });
    return false;
  }
});

// ================================================================ Desktop Overlay Bridge (ws://127.0.0.1:47821/bridge)
const DESKTOP_BRIDGE_URL = 'ws://127.0.0.1:47821/bridge';
const BACKOFF_STEPS_MS = [3000, 10000, 30000];
let bridgeWS = null;
let bridgeConnected = false;
let bridgeReconnectTimer = null;
let bridgeBackoffIdx = 0;

function scheduleBridgeReconnect() {
  if (bridgeReconnectTimer) return;
  const delay = BACKOFF_STEPS_MS[Math.min(bridgeBackoffIdx, BACKOFF_STEPS_MS.length - 1)];
  bridgeBackoffIdx = Math.min(bridgeBackoffIdx + 1, BACKOFF_STEPS_MS.length - 1);
  bridgeReconnectTimer = setTimeout(() => {
    bridgeReconnectTimer = null;
    connectDesktopBridge();
  }, delay);
}

function isAllowedTrade2Path(method, rawPath) {
  if (typeof rawPath !== 'string' || !rawPath || rawPath.length > 4096) return false;
  if (!rawPath.startsWith('/api/trade2/')) return false;
  if (/[\x00-\x1f\x7f]/.test(rawPath)) return false;
  const low = rawPath.toLowerCase();
  if (low.includes('..') || low.includes('%2e') || low.includes('%2f') || low.includes('%5c') ||
      low.includes('\\') || low.includes('//') || low.includes('@') || low.includes('#')) {
    return false;
  }
  let parsed;
  try {
    parsed = new URL(rawPath, 'https://www.pathofexile.com');
  } catch (_) {
    return false;
  }
  if (parsed.origin !== 'https://www.pathofexile.com') return false;
  let decodedPath;
  try {
    decodedPath = decodeURIComponent(parsed.pathname);
  } catch (_) {
    return false;
  }
  if (decodedPath.includes('..') || decodedPath.includes('\\') || decodedPath.includes('//')) return false;
  if (method === 'POST') {
    return /^\/api\/trade2\/search\/[^/].*$/.test(decodedPath);
  }
  if (method === 'GET') {
    return /^\/api\/trade2\/(search|fetch|data)\/[^/].*$/.test(decodedPath);
  }
  return false;
}

// v1.3.1: run trade2 requests inside an already-open international trade tab so the
// page's Cloudflare clearance and login cookies are used (service-worker fetch may
// not send partitioned cf_clearance cookies; see Chromium issue 458071621).
const PAGE_FETCH = 'poe2_trade_page_fetch';
const PAGE_FETCH_TIMEOUT_MS = 15000;
const TRADE_TAB_URLS = ['https://www.pathofexile.com/trade2/*', 'https://pathofexile.com/trade2/*'];
const TRADE_SEARCH_URL = 'https://www.pathofexile.com/trade2/search/poe2/Conquerors%20of%20Wraeclast';

function looksLikeCloudflare(status, contentType, body, cfMitigated) {
  if (String(cfMitigated || '').trim().toLowerCase() === 'challenge') return true;
  if (status !== 403 && status !== 503) return false;
  const ct = String(contentType || '').toLowerCase();
  const lower = String(body || '').toLowerCase();
  const json = ct.includes('json') || lower.trim().startsWith('{') || lower.trim().startsWith('[');
  if (lower.includes('just a moment') || lower.includes('cf-browser-verification') ||
      lower.includes('attention required') || lower.includes('checking your browser')) {
    return true;
  }
  if (json) return false;
  return status === 403 && ct.includes('text/html');
}

function queryTradeTabs() {
  return new Promise((resolve) => {
    if (!chrome.tabs || !chrome.tabs.query) { resolve([]); return; }
    try {
      chrome.tabs.query({ url: TRADE_TAB_URLS }, (tabs) => {
        void chrome.runtime.lastError;
        const list = (Array.isArray(tabs) ? tabs : []).filter((t) => t && t.id != null && !t.discarded);
        // Prefer the active tab, then the most recently accessed one.
        list.sort((a, b) => ((b.active ? 1 : 0) - (a.active ? 1 : 0)) || ((b.lastAccessed || 0) - (a.lastAccessed || 0)));
        resolve(list);
      });
    } catch (_) { resolve([]); }
  });
}

function sendToTradeTab(tabId, msg) {
  return new Promise((resolve) => {
    let done = false;
    const finish = (v) => { if (!done) { done = true; clearTimeout(timer); resolve(v); } };
    const timer = setTimeout(() => finish(null), PAGE_FETCH_TIMEOUT_MS);
    try {
      chrome.tabs.sendMessage(tabId, msg, { frameId: 0 }, (resp) => {
        void chrome.runtime.lastError; // no content script (tab opened before install/update) -> fall back
        finish(resp && typeof resp === 'object' ? resp : null);
      });
    } catch (_) { finish(null); }
  });
}

function waitTabComplete(tabId, timeoutMs) {
  return new Promise((resolve) => {
    let done = false;
    const finish = () => {
      if (done) return;
      done = true;
      clearTimeout(timer);
      try { chrome.tabs.onUpdated.removeListener(onUpdated); } catch (_) { /* ignore */ }
      resolve();
    };
    const timer = setTimeout(finish, timeoutMs || 8000);
    function onUpdated(id, info) {
      if (id === tabId && info && info.status === 'complete') finish();
    }
    try {
      if (chrome.tabs && chrome.tabs.onUpdated) chrome.tabs.onUpdated.addListener(onUpdated);
      else finish();
    } catch (_) { finish(); }
  });
}

function createTradeTab() {
  return new Promise((resolve) => {
    if (!chrome.tabs || !chrome.tabs.create) { resolve(null); return; }
    try {
      chrome.tabs.create({ url: TRADE_SEARCH_URL, active: false }, (tab) => {
        void chrome.runtime.lastError;
        resolve(tab && tab.id != null ? tab : null);
      });
    } catch (_) { resolve(null); }
  });
}

async function ensureTradeTab() {
  const existing = await queryTradeTabs();
  if (existing.length) return existing;
  const created = await createTradeTab();
  if (!created) return [];
  await waitTabComplete(created.id, 8000);
  return queryTradeTabs();
}

// Returns the first usable page result, or null when no trade tab could answer.
async function fetchViaTradePage(method, path, body) {
  if (!chrome.tabs || !chrome.tabs.sendMessage) return null;
  const tabs = await ensureTradeTab();
  let challenged = null;
  for (const tab of tabs) {
    const resp = await sendToTradeTab(tab.id, {
      type: PAGE_FETCH,
      method,
      path,
      body: typeof body === 'string' ? body : '',
    });
    if (!(resp && resp.ok === true && typeof resp.status === 'number' && resp.status > 0)) continue;
    // A tab still sitting on a Cloudflare challenge cannot help; try the next tab.
    if (looksLikeCloudflare(resp.status, resp.contentType, resp.body, resp.cfMitigated)) {
      challenged = challenged || resp;
      continue;
    }
    return resp;
  }
  return challenged;
}

async function fetchViaBackground(method, path, body) {
  const headers = {
    'Accept': 'application/json',
    'X-Requested-With': 'XMLHttpRequest',
  };
  const init = { method, credentials: 'include', headers };
  if (method === 'POST' && body) {
    headers['Content-Type'] = 'application/json';
    init.body = body;
  }
  const resp = await fetch('https://www.pathofexile.com' + path, init);
  const text = await resp.text();
  let cfMitigated = '';
  try { cfMitigated = resp.headers.get('cf-mitigated') || ''; } catch (_) { /* ignore */ }
  return {
    via: 'background',
    status: resp.status,
    contentType: resp.headers.get('content-type') || 'application/json',
    body: text,
    retryAfter: resp.headers.get('retry-after') || '',
    rateLimit: resp.headers.get('x-rate-limit-ip') || '',
    rateLimitState: resp.headers.get('x-rate-limit-ip-state') || '',
    cfMitigated,
  };
}

// Page first; fall back to the background fetch when no tab answers or the page
// itself got a Cloudflare challenge. A successful page result always wins.
async function performTradeFetch(method, path, body) {
  let page = null;
  try { page = await fetchViaTradePage(method, path, body); } catch (_) { page = null; }
  if (page && !looksLikeCloudflare(page.status, page.contentType, page.body, page.cfMitigated)) return page;
  let bg = null;
  let bgErr = null;
  try { bg = await fetchViaBackground(method, path, body); } catch (e) { bgErr = e; }
  if (bg && !looksLikeCloudflare(bg.status, bg.contentType, bg.body, bg.cfMitigated)) return bg;
  if (page) return page;
  if (bg) return bg;
  throw bgErr || new Error('trade fetch failed');
}

function connectDesktopBridge() {
  if (bridgeWS && (bridgeWS.readyState === WebSocket.OPEN || bridgeWS.readyState === WebSocket.CONNECTING)) {
    return;
  }
  try {
    const ws = new WebSocket(DESKTOP_BRIDGE_URL);
    bridgeWS = ws;

    ws.onopen = () => {
      bridgeConnected = true;
      bridgeBackoffIdx = 0;
      const sendHello = (token) => {
        try {
          ws.send(JSON.stringify({
            type: 'hello',
            client: 'poe2-trade-zh-ext',
            version: '1.3.2',
            token: typeof token === 'string' ? token : '',
          }));
        } catch (_) { /* ignore */ }
      };
      if (chrome.storage && chrome.storage.local) {
        try {
          chrome.storage.local.get(['bridgeToken'], (data) => {
            void chrome.runtime.lastError;
            sendHello(data && data.bridgeToken);
          });
          return;
        } catch (_) { /* fallback below */ }
      }
      sendHello('');
    };

    ws.onmessage = async (evt) => {
      let req = null;
      try { req = JSON.parse(evt.data); } catch (_) { return; }
      if (!req || typeof req !== 'object') return;
      if (req.type === 'ping') {
        try { ws.send(JSON.stringify({ type: 'pong' })); } catch (_) { /* ignore */ }
        return;
      }
      if (req.type !== 'trade_fetch' || !req.id) return;

      const method = (req.method === 'POST') ? 'POST' : 'GET';
      const path = String(req.path || '');
      if (!isAllowedTrade2Path(method, path)) {
        try { ws.send(JSON.stringify({ id: req.id, type: 'trade_result', error: 'invalid trade2 path' })); } catch (_) { /* ignore */ }
        return;
      }

      try {
        const result = await performTradeFetch(method, path, req.body);
        ws.send(JSON.stringify({
          id: req.id,
          type: 'trade_result',
          status: result.status,
          contentType: result.contentType || 'application/json',
          body: result.body,
          retryAfter: result.retryAfter || '',
          rateLimit: result.rateLimit || '',
          rateLimitState: result.rateLimitState || '',
          cfMitigated: result.cfMitigated || '',
          via: result.via || '',
        }));
      } catch (e) {
        try {
          ws.send(JSON.stringify({
            id: req.id,
            type: 'trade_result',
            error: String((e && e.message) || e),
          }));
        } catch (_) { /* ignore */ }
      }
    };

    ws.onerror = () => {
      // Stay silent when PoE2PriceChecker.exe is not running
    };

    ws.onclose = () => {
      if (bridgeWS === ws) {
        bridgeWS = null;
        bridgeConnected = false;
      }
      scheduleBridgeReconnect();
    };
  } catch (_) {
    bridgeWS = null;
    bridgeConnected = false;
    scheduleBridgeReconnect();
  }
}

const BRIDGE_ALARM = 'poe2-bridge-reconnect';

function connectBridge() {
  connectDesktopBridge();
}

function ensureBridgeAlarm() {
  if (!chrome.alarms || !chrome.alarms.get) return;
  try {
    chrome.alarms.get(BRIDGE_ALARM, (existing) => {
      void chrome.runtime.lastError;
      if (existing) return;
      try {
        chrome.alarms.create(BRIDGE_ALARM, { periodInMinutes: 0.5 });
      } catch (_) { /* ignore */ }
    });
  } catch (_) { /* ignore */ }
}

if (chrome.alarms && chrome.alarms.onAlarm) {
  chrome.alarms.onAlarm.addListener((alarm) => {
    if (alarm && alarm.name === BRIDGE_ALARM) connectBridge();
  });
}

chrome.runtime.onStartup.addListener(() => {
  bridgeBackoffIdx = 0;
  ensureBridgeAlarm();
  connectBridge();
});

ensureBridgeAlarm();
connectBridge();

