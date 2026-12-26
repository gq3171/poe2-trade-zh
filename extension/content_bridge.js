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
      window.postMessage({ __poe2zh: 'cfg', override: override || null }, '*');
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
})();
