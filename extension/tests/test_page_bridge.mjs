// Regression tests for the v1.3.1 page-context trade bridge.
// Run: node --test extension/tests/   (from the repo root)
import fs from 'fs';
import vm from 'vm';
import path from 'path';
import test from 'node:test';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'url';

const here = path.dirname(fileURLToPath(import.meta.url));
const extDir = path.join(here, '..');
const bgSrc = fs.readFileSync(path.join(extDir, 'background.js'), 'utf8');
const cbSrc = fs.readFileSync(path.join(extDir, 'content_bridge.js'), 'utf8');

const CF_HTML = '<html><head><title>Just a moment...</title></head><body>cloudflare</body></html>';

function mkResponse(status, body, headers = {}) {
  const h = new Map(Object.entries(headers).map(([k, v]) => [k.toLowerCase(), v]));
  return {
    status,
    headers: { get: (k) => h.get(String(k).toLowerCase()) ?? null },
    text: async () => body,
    json: async () => JSON.parse(body),
    ok: status >= 200 && status < 300,
  };
}

// ---------------- content bridge (isolated world of a trade tab) ----------------
function loadContentBridge({ hostname = 'www.pathofexile.com', fetchImpl } = {}) {
  const listeners = [];
  const calls = [];
  const ctx = {
    console, URL, setTimeout, clearTimeout, setInterval: () => 0,
    location: { protocol: 'https:', hostname, origin: 'https://' + hostname, href: 'https://' + hostname + '/trade2/' },
    localStorage: { getItem: () => null, setItem() {} },
    addEventListener() {},
    postMessage() {},
    fetch: async (url, init) => { calls.push({ url, init }); return fetchImpl ? fetchImpl(url, init) : mkResponse(200, '{"ok":1}', { 'content-type': 'application/json' }); },
    chrome: {
      runtime: {
        id: 'extid',
        lastError: undefined,
        sendMessage(_m, cb) { if (cb) cb(); },
        onMessage: { addListener: (fn) => listeners.push(fn) },
      },
      storage: { local: { get: (_k, cb) => cb({}) }, onChanged: { addListener() {} } },
    },
  };
  ctx.window = ctx;
  ctx.globalThis = ctx;
  vm.createContext(ctx);
  vm.runInContext(cbSrc, ctx, { filename: 'content_bridge.js' });
  const dispatch = (msg, sender = { id: 'extid' }) => new Promise((resolve) => {
    let async_ = false;
    for (const fn of listeners) {
      const r = fn(msg, sender, (resp) => resolve(resp));
      if (r === true) async_ = true;
    }
    if (!async_) setTimeout(() => resolve(undefined), 0);
  });
  return { listeners, calls, dispatch };
}

test('content bridge performs same-origin fetch with credentials include', async () => {
  const cb = loadContentBridge();
  const resp = await cb.dispatch({ type: 'poe2_trade_page_fetch', method: 'POST', path: '/api/trade2/search/poe2/League', body: '{"q":1}' });
  assert.equal(resp.ok, true);
  assert.equal(resp.status, 200);
  assert.equal(resp.body, '{"ok":1}');
  assert.equal(cb.calls.length, 1);
  assert.equal(cb.calls[0].url, '/api/trade2/search/poe2/League');
  assert.equal(cb.calls[0].init.credentials, 'include');
  assert.equal(cb.calls[0].init.method, 'POST');
  assert.equal(cb.calls[0].init.body, '{"q":1}');
});

test('content bridge keeps the trade2 path allowlist', async () => {
  const cb = loadContentBridge();
  for (const [method, p] of [
    ['POST', '/api/trade2/whisper'],
    ['GET', '/api/trade2/whisper/x'],
    ['POST', '/api/trade2/search/../whisper'],
    ['GET', 'https://evil.example/api/trade2/data/x'],
    ['GET', '/api/trade/search/x'],
    ['POST', '/api/trade2/fetch/abc'],
    ['GET', '/api/trade2/data/%2e%2e/x'],
  ]) {
    const resp = await cb.dispatch({ type: 'poe2_trade_page_fetch', method, path: p });
    assert.equal(resp && resp.ok, false, method + ' ' + p + ' should be rejected');
  }
  assert.equal(cb.calls.length, 0, 'no fetch for rejected paths');
  const ok = await cb.dispatch({ type: 'poe2_trade_page_fetch', method: 'GET', path: '/api/trade2/fetch/abc?query=1' });
  assert.equal(ok.ok, true);
});

test('content bridge rejects requests from other extensions or tabs', async () => {
  const cb = loadContentBridge();
  const a = await cb.dispatch({ type: 'poe2_trade_page_fetch', method: 'GET', path: '/api/trade2/data/stats' }, { id: 'other' });
  assert.equal(a.ok, false);
  const b = await cb.dispatch({ type: 'poe2_trade_page_fetch', method: 'GET', path: '/api/trade2/data/stats' }, { id: 'extid', tab: { id: 3 } });
  assert.equal(b.ok, false);
  assert.equal(cb.calls.length, 0);
});

test('content bridge does not register fetch handler outside the trade origin', () => {
  const cb = loadContentBridge({ hostname: 'example.com' });
  assert.equal(cb.listeners.length, 0);
});

// ---------------- background worker ----------------
function loadBackground({ tabs = [], tabResponder, bgFetch }) {
  const sockets = [];
  const bgCalls = [];
  const tabCalls = [];
  class FakeWS {
    constructor(url) { this.url = url; this.readyState = 0; this.sent = []; sockets.push(this); setTimeout(() => { this.readyState = 1; this.onopen && this.onopen(); }, 0); }
    send(s) { this.sent.push(JSON.parse(s)); }
    close() { this.readyState = 3; this.onclose && this.onclose(); }
  }
  FakeWS.OPEN = 1; FakeWS.CONNECTING = 0;
  const ctx = {
    console, URL, setTimeout, clearTimeout, WebSocket: FakeWS,
    fetch: async (url, init) => {
      if (String(url).includes('/api/trade2/data/') && init && init.credentials === 'omit') return mkResponse(200, '{"result":[]}');
      bgCalls.push({ url, init });
      return bgFetch ? bgFetch(url, init) : mkResponse(200, '{"bg":true}', { 'content-type': 'application/json' });
    },
    chrome: {
      runtime: {
        id: 'extid', lastError: undefined,
        onInstalled: { addListener() {} }, onStartup: { addListener() {} }, onMessage: { addListener() {} },
      },
      storage: { local: { get: (_k, cb) => cb({}), set() {} }, onChanged: { addListener() {} } },
      alarms: { get: (_n, cb) => cb(null), create() {}, onAlarm: { addListener() {} } },
      tabs: {
        query: (q, cb) => { tabCalls.push({ query: q }); cb(tabs); },
        sendMessage: (tabId, msg, opts, cb) => {
          tabCalls.push({ tabId, msg, opts });
          const r = tabResponder ? tabResponder(tabId, msg) : undefined;
          if (r === 'no-receiver') { ctx.chrome.runtime.lastError = { message: 'Could not establish connection.' }; cb(undefined); ctx.chrome.runtime.lastError = undefined; return; }
          cb(r);
        },
        create: (opts, cb) => {
          tabCalls.push({ create: opts });
          const tab = { id: 99, url: opts && opts.url, active: false };
          tabs.push(tab);
          if (cb) cb(tab);
        },
        onUpdated: {
          addListener(fn) { setTimeout(() => fn(99, { status: 'complete' }), 0); },
          removeListener() {},
        },
      },
    },
  };
  ctx.globalThis = ctx;
  vm.createContext(ctx);
  vm.runInContext(bgSrc, ctx, { filename: 'background.js' });
  const request = async (req) => {
    await new Promise((r) => setTimeout(r, 5));
    const ws = sockets[0];
    await ws.onmessage({ data: JSON.stringify(req) });
    for (let i = 0; i < 50 && !ws.sent.some((m) => m.id === req.id); i++) await new Promise((r) => setTimeout(r, 5));
    return ws.sent.find((m) => m.id === req.id);
  };
  return { sockets, bgCalls, tabCalls, request };
}

const tradeTab = (id, extra = {}) => ({ id, url: 'https://www.pathofexile.com/trade2/search/poe2/League', ...extra });

test('bridge uses the open trade tab result and skips background fetch', async () => {
  const bg = loadBackground({
    tabs: [tradeTab(7)],
    tabResponder: () => ({ ok: true, via: 'page', status: 200, contentType: 'application/json', body: '{"page":true}', rateLimit: 'rl' }),
    bgFetch: () => mkResponse(403, CF_HTML, { 'content-type': 'text/html' }),
  });
  const res = await bg.request({ type: 'trade_fetch', id: 'a1', method: 'POST', path: '/api/trade2/search/poe2/League', body: '{}' });
  assert.equal(res.status, 200);
  assert.equal(res.body, '{"page":true}');
  assert.equal(res.rateLimit, 'rl');
  assert.equal(bg.bgCalls.length, 0);
  const sent = bg.tabCalls.find((c) => c.tabId === 7);
  assert.equal(sent.msg.type, 'poe2_trade_page_fetch');
  assert.equal(sent.msg.path, '/api/trade2/search/poe2/League');
  assert.deepEqual(JSON.parse(JSON.stringify(bg.tabCalls[0].query.url)), ['https://www.pathofexile.com/trade2/*', 'https://pathofexile.com/trade2/*']);
});

test('bridge opens a trade tab when none exist so page fetch can use partitioned cookies', async () => {
  const bg = loadBackground({
    tabs: [],
    tabResponder: (id) => id === 99
      ? ({ ok: true, via: 'page', status: 200, contentType: 'application/json', body: '{"opened":true}' })
      : undefined,
    bgFetch: () => mkResponse(403, CF_HTML, { 'content-type': 'text/html' }),
  });
  const res = await bg.request({ type: 'trade_fetch', id: 'a2', method: 'GET', path: '/api/trade2/data/stats' });
  assert.equal(res.status, 200);
  assert.equal(res.body, '{"opened":true}');
  assert.equal(bg.bgCalls.length, 0);
  assert.ok(bg.tabCalls.some((c) => c.create && String(c.create.url).includes('/trade2/search/')));
});

test('bridge falls back when the tab has no content script', async () => {
  const bg = loadBackground({ tabs: [tradeTab(1)], tabResponder: () => 'no-receiver' });
  const res = await bg.request({ type: 'trade_fetch', id: 'a3', method: 'GET', path: '/api/trade2/data/stats' });
  assert.equal(res.body, '{"bg":true}');
  assert.equal(bg.bgCalls.length, 1);
});

test('page Cloudflare challenge falls back to background when background succeeds', async () => {
  const bg = loadBackground({
    tabs: [tradeTab(1)],
    tabResponder: () => ({ ok: true, status: 403, contentType: 'text/html', body: CF_HTML }),
  });
  const res = await bg.request({ type: 'trade_fetch', id: 'a4', method: 'GET', path: '/api/trade2/data/stats' });
  assert.equal(res.status, 200);
  assert.equal(bg.bgCalls.length, 1);
});

test('page success is preferred; when both are challenged the page result is returned', async () => {
  const bg = loadBackground({
    tabs: [tradeTab(1)],
    tabResponder: () => ({ ok: true, status: 403, contentType: 'text/html', body: CF_HTML + '<!--page-->' }),
    bgFetch: () => mkResponse(403, CF_HTML + '<!--bg-->', { 'content-type': 'text/html' }),
  });
  const res = await bg.request({ type: 'trade_fetch', id: 'a5', method: 'GET', path: '/api/trade2/data/stats' });
  assert.equal(res.status, 403);
  assert.ok(res.body.includes('<!--page-->'));
});

test('a challenged tab does not stop the next trade tab from answering', async () => {
  const bg = loadBackground({
    tabs: [tradeTab(1, { active: true }), tradeTab(2)],
    tabResponder: (id) => id === 1
      ? ({ ok: true, status: 503, contentType: 'text/html', body: CF_HTML })
      : ({ ok: true, status: 200, contentType: 'application/json', body: '{"tab2":true}' }),
    bgFetch: () => mkResponse(403, CF_HTML, { 'content-type': 'text/html' }),
  });
  const res = await bg.request({ type: 'trade_fetch', id: 'a6', method: 'GET', path: '/api/trade2/data/stats' });
  assert.equal(res.body, '{"tab2":true}');
  assert.equal(bg.bgCalls.length, 0);
});

test('background still rejects paths outside the allowlist before any fetch', async () => {
  const bg = loadBackground({ tabs: [tradeTab(1)], tabResponder: () => ({ ok: true, status: 200, body: '{}' }) });
  const res = await bg.request({ type: 'trade_fetch', id: 'a7', method: 'POST', path: '/api/trade2/whisper' });
  assert.equal(res.error, 'invalid trade2 path');
  assert.equal(bg.bgCalls.length, 0);
  assert.equal(bg.tabCalls.filter((c) => c.tabId).length, 0);
});

test('manifest adds no new permissions', () => {
  const m = JSON.parse(fs.readFileSync(path.join(extDir, 'manifest.json'), 'utf8'));
  assert.deepEqual(m.permissions, ['storage', 'alarms']);
  assert.equal(m.version, '1.3.2');
});
