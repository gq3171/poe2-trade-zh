// ISOLATED world: sync extension settings and any refreshed dictionary into the page.
(() => {
  'use strict';
  const CFG_KEY = '__poe2_zh_cfg__';
  const DEFAULTS = { enabled: true, mode: 'zh', s2tInput: true };

  function publish(cfg, override) {
    const out = {
      enabled: cfg.enabled !== false,
      mode: cfg.mode || 'zh',
      s2tInput: cfg.s2tInput !== false,
    };
    if (!out.enabled) out.mode = 'off';
    try { localStorage.setItem(CFG_KEY, JSON.stringify(out)); } catch (e) { /* ignore */ }
    try {
      window.postMessage({ __poe2zh: 'cfg', override: override || null }, window.location.origin);
    } catch (e) { /* ignore */ }
  }

  function load() {
    if (!chrome.storage || !chrome.storage.local) {
      publish(DEFAULTS, null);
      return;
    }
    chrome.storage.local.get(['enabled', 'mode', 's2tInput', 'dictOverride'], (data) => {
      publish(Object.assign({}, DEFAULTS, data || {}), data && data.dictOverride);
    });
  }

  load();
  if (chrome.storage && chrome.storage.onChanged) {
    chrome.storage.onChanged.addListener((changes, area) => {
      if (area === 'local') load();
    });
  }

  function wakeDesktopBridge() {
    try {
      chrome.runtime.sendMessage({ type: 'poe2_wake_bridge' }, () => { void chrome.runtime.lastError; });
    } catch (_) { /* extension context may be unavailable */ }
  }

  wakeDesktopBridge();
  setInterval(wakeDesktopBridge, 12000);

  // v1.3.1: desktop price checker asks the background worker to run trade2 requests
  // inside this already-open international trade tab. A fetch from the page context
  // carries the page's Cloudflare clearance (including partitioned cf_clearance) and
  // login cookies, which a service-worker fetch may not send.
  const PAGE_FETCH = 'poe2_trade_page_fetch';
  const MAX_BODY = 4 * 1024 * 1024;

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
    try { parsed = new URL(rawPath, 'https://www.pathofexile.com'); } catch (_) { return false; }
    if (parsed.origin !== 'https://www.pathofexile.com') return false;
    let decodedPath;
    try { decodedPath = decodeURIComponent(parsed.pathname); } catch (_) { return false; }
    if (decodedPath.includes('..') || decodedPath.includes('\\') || decodedPath.includes('//')) return false;
    if (method === 'POST') return /^\/api\/trade2\/search\/[^/].*$/.test(decodedPath);
    if (method === 'GET') return /^\/api\/trade2\/(search|fetch|data)\/[^/].*$/.test(decodedPath);
    return false;
  }

  function isTradeOrigin() {
    try {
      return location.protocol === 'https:' && (location.hostname === 'www.pathofexile.com' || location.hostname === 'pathofexile.com');
    } catch (_) { return false; }
  }

  if (chrome.runtime && chrome.runtime.onMessage && isTradeOrigin()) {
    chrome.runtime.onMessage.addListener((msg, sender, sendResponse) => {
      if (!msg || msg.type !== PAGE_FETCH) return false;
      // Only accept requests from this extension's own background worker.
      if (sender && ((sender.id && sender.id !== chrome.runtime.id) || sender.tab)) {
        sendResponse({ ok: false, error: 'forbidden sender' });
        return false;
      }
      const method = msg.method === 'POST' ? 'POST' : 'GET';
      const path = String(msg.path || '');
      if (!isAllowedTrade2Path(method, path)) {
        sendResponse({ ok: false, error: 'invalid trade2 path' });
        return false;
      }
      (async () => {
        const headers = { 'Accept': 'application/json', 'X-Requested-With': 'XMLHttpRequest' };
        const init = { method, credentials: 'include', headers };
        if (method === 'POST' && typeof msg.body === 'string' && msg.body) {
          headers['Content-Type'] = 'application/json';
          init.body = msg.body;
        }
        // Same-origin relative URL: the browser attaches this page's cookies.
        const resp = await fetch(path, init);
        const text = await resp.text();
        if (text.length > MAX_BODY) {
          sendResponse({ ok: false, error: 'response too large' });
          return;
        }
        const h = (name) => { try { return resp.headers.get(name) || ''; } catch (_) { return ''; } };
        sendResponse({
          ok: true,
          via: 'page',
          status: resp.status,
          contentType: h('content-type') || 'application/json',
          body: text,
          retryAfter: h('retry-after'),
          rateLimit: h('x-rate-limit-ip'),
          rateLimitState: h('x-rate-limit-ip-state'),
          cfMitigated: h('cf-mitigated'),
        });
      })().catch((e) => {
        try { sendResponse({ ok: false, error: String((e && e.message) || e) }); } catch (_) { /* ignore */ }
      });
      return true;
    });
  }
  // v1.3.0: storage proxy for MAIN-world helpers (search presets + badge settings).
  const STORE_REQ = '__poe2zhStore';
  const STORE_KEYS = new Set(['v130Presets', 'v130Settings']);
  window.addEventListener('message', (e) => {
    if (e.source !== window || !e.data || e.data[STORE_REQ] !== 'req') return;
    const { id, op } = e.data;
    const reply = (data) => { try { window.postMessage({ [STORE_REQ]: 'res', id, data: data || null }, location.origin); } catch (_) { /* ignore */ } };
    if (!chrome.storage || !chrome.storage.local) { reply(null); return; }
    if (op === 'get') {
      const keys = (Array.isArray(e.data.keys) ? e.data.keys : []).filter((k) => STORE_KEYS.has(k));
      chrome.storage.local.get(keys, (data) => { void chrome.runtime.lastError; reply(data || {}); });
    } else if (op === 'set' && e.data.data && typeof e.data.data === 'object') {
      const next = {};
      for (const [k, v] of Object.entries(e.data.data)) if (STORE_KEYS.has(k)) next[k] = v;
      try { if (JSON.stringify(next).length > 4 * 1024 * 1024) { reply({ ok: false }); return; } } catch (_) { reply({ ok: false }); return; }
      chrome.storage.local.set(next, () => { void chrome.runtime.lastError; reply({ ok: true }); });
    } else {
      reply(null);
    }
  });

})();
