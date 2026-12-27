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
