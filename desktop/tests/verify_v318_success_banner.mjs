import fs from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const goSrc = fs.readFileSync(path.join(here, '..', 'cmd', 'poe2-price-checker', 'app_windows.go'), 'utf8');

function extractInitScript(src) {
  const marker = 'const verifyBridgeInitScript = `';
  const i = src.indexOf(marker);
  if (i < 0) throw new Error('missing verifyBridgeInitScript');
  const start = i + marker.length;
  const end = src.indexOf('\n`\n', start);
  if (end < 0) throw new Error('could not bound verifyBridgeInitScript');
  return src.slice(start, end);
}

const script = extractInitScript(goSrc);
if (!script.includes('__poe2pcProbe')) throw new Error('init script missing probe');
if (script.includes('若已完成 Cloudflare 驗證')) {
  throw new Error('init script still claims success before the session is proven');
}

class El {
  constructor(tag, registry) {
    this.tagName = String(tag).toUpperCase();
    this.style = { cssText: '' };
    this.children = [];
    this.attrs = {};
    this._text = '';
    this._id = '';
    this._registry = registry;
  }
  get id() {
    return this._id;
  }
  set id(v) {
    this._id = String(v);
    if (this._id && this._registry) this._registry.set(this._id, this);
  }
  setAttribute(k, v) {
    this.attrs[k] = String(v);
    if (k === 'id') this.id = String(v);
  }
  getAttribute(k) {
    if (k === 'id') return this._id || null;
    return Object.prototype.hasOwnProperty.call(this.attrs, k) ? this.attrs[k] : null;
  }
  appendChild(ch) {
    this.children.push(ch);
    if (ch && ch.id && this._registry) this._registry.set(ch.id, ch);
    return ch;
  }
  removeChild(ch) {
    this.children = this.children.filter((x) => x !== ch);
    return ch;
  }
  get firstChild() {
    return this.children[0] || null;
  }
  get textContent() {
    if (this.children.length) return this.children.map((c) => c.textContent).join('');
    return this._text;
  }
  set textContent(v) {
    this._text = String(v);
    this.children = [];
  }
}

function runInit({ title, bodyText, hostname = 'www.pathofexile.com', pathname = '/trade2/search/poe2/Conquerors%20of%20Wraeclast', fetchImpl, readyState = 'complete' }) {
  const messages = [];
  const byId = new Map();
  const documentElement = new El('html', byId);
  const body = new El('body', byId);
  body.textContent = bodyText || '';
  const document = {
    title: title || '',
    readyState,
    body,
    documentElement,
    getElementById(id) {
      return byId.get(id) || null;
    },
    createElement(tag) {
      return new El(tag, byId);
    },
    addEventListener() {},
  };
  const windowObj = {
    chrome: {
      webview: {
        postMessage(raw) {
          messages.push(JSON.parse(raw));
        },
      },
    },
  };
  windowObj.window = windowObj;
  windowObj.document = document;
  const ctx = vm.createContext({
    window: windowObj,
    document,
    location: {
      hostname,
      pathname,
      href: 'https://' + hostname + pathname,
    },
    fetch: fetchImpl,
    MutationObserver: undefined,
    setTimeout,
    setInterval,
    clearInterval,
    Promise,
    JSON,
    encodeURIComponent,
    decodeURIComponent,
  });
  vm.runInContext(script, ctx);
  return {
    window: windowObj,
    document,
    messages,
    banner() {
      return document.getElementById('poe2pc-verify-banner');
    },
  };
}

function assert(cond, msg) {
  if (!cond) throw new Error(msg);
}

function leaguesOK() {
  return {
    ok: true,
    status: 200,
    headers: { get: () => 'application/json' },
    text: async () => JSON.stringify({ result: [{ id: 'Standard', realm: 'poe2' }] }),
  };
}

function searchOK() {
  return {
    ok: true,
    status: 200,
    headers: { get: (n) => (String(n).toLowerCase() === 'content-type' ? 'application/json' : '') },
    text: async () => JSON.stringify({ id: 'q', total: 3, result: ['a', 'b', 'c'] }),
  };
}

function cfHTML() {
  return '<!DOCTYPE html><html><head><title>Just a moment...</title></head><body>cloudflare checking your browser</body></html>';
}

function cfResp() {
  return {
    ok: false,
    status: 403,
    headers: { get: (n) => (String(n).toLowerCase() === 'content-type' ? 'text/html' : '') },
    text: async () => cfHTML(),
  };
}

{
  const env = runInit({
    title: 'Just a moment...',
    bodyText: 'Checking your browser before accessing pathofexile.com',
    fetchImpl: async () => {
      throw new Error('leagues fetch must not run on a Cloudflare interstitial');
    },
  });
  const bar = env.banner();
  assert(bar, 'challenge page should inject a banner');
  assert(bar.getAttribute('data-state') === 'challenged', 'challenge page banner state=' + bar.getAttribute('data-state'));
  assert(!bar.textContent.includes('驗證成功'), 'must not claim success on a Cloudflare challenge page, got ' + JSON.stringify(bar.textContent));
  assert(bar.textContent.includes('尚未通過驗證'), 'challenge banner should tell the user to finish verification');
  await env.window.__poe2pcProbe();
  assert(env.messages.length === 1, 'probe should post one sessionProbe');
  assert(env.messages[0].ok === false && env.messages[0].challenged === true, 'probe must report challenged, got ' + JSON.stringify(env.messages[0]));
  assert(env.banner().getAttribute('data-state') === 'challenged', 'probe on interstitial must keep challenged banner');
  assert(!env.banner().textContent.includes('驗證成功'), 'probe on interstitial must not switch to success');
  console.log('PASS challenge-page-no-false-success');
}

{
  const env = runInit({
    title: '请稍候…',
    bodyText: '',
    fetchImpl: async () => {
      throw new Error('must not fetch on the 10:51 History challenge title');
    },
  });
  assert(env.banner().getAttribute('data-state') === 'challenged', 'History title 请稍候… must be a challenge page');
  await env.window.__poe2pcProbe();
  assert(env.messages[0].challenged === true, '请稍候… probe must report challenged');
  assert(!env.banner().textContent.includes('驗證成功'), '请稍候… must not claim 驗證成功');
  console.log('PASS please-wait-zh-challenge-title');
}

{
  const env = runInit({
    title: 'Path of Exile Trade',
    bodyText: 'Trade search',
    fetchImpl: async () => cfResp(),
  });
  assert(env.banner().getAttribute('data-state') === 'pending', 'real-looking page starts pending, not success');
  assert(!env.banner().textContent.includes('驗證成功'), 'opening/loading a trade page must not claim success');
  await env.window.__poe2pcProbe();
  assert(env.messages[0].ok === false && env.messages[0].challenged === true, '403 search HTML is a challenge');
  assert(env.banner().getAttribute('data-state') !== 'success', 'failed search probe must not show success');
  assert(!env.banner().textContent.includes('驗證成功'), 'Cloudflare 403 from search must not claim success');
  console.log('PASS trade-shell-still-challenged');
}

{
  const env = runInit({
    title: 'Path of Exile Trade',
    bodyText: 'Official Path of Exile Trade site',
    fetchImpl: async (url, init) => {
      const href = String(url);
      if (href.includes('/api/trade2/data/leagues')) {
        throw new Error('leagues GET is not proof of a usable session: ' + href);
      }
      assert(href.includes('/api/trade2/search/poe2/'), 'probe must POST search, got ' + href);
      assert(init && String(init.method).toUpperCase() === 'POST', 'search probe must be POST, got ' + JSON.stringify(init));
      assert(init && init.credentials === 'include', 'search POST must include cookies');
      return searchOK();
    },
  });
  assert(env.banner().getAttribute('data-state') !== 'success', 'must wait for search POST before success');
  await env.window.__poe2pcProbe();
  assert(env.messages[0].ok === true && env.messages[0].challenged === false, 'usable session probe, got ' + JSON.stringify(env.messages[0]));
  const bar = env.banner();
  assert(bar.getAttribute('data-state') === 'success', 'proven search POST should show success banner');
  assert(bar.textContent.includes('驗證成功'), 'success banner title missing: ' + bar.textContent);
  assert(bar.textContent.includes('關閉此視窗'), 'success banner must say to close the window');
  assert(bar.textContent.includes('繼續查價'), 'success banner must say to continue the price check');
  console.log('PASS search-post-ok-shows-success');
}

{
  const calls = [];
  const env = runInit({
    title: 'Path of Exile Trade',
    bodyText: 'Trade',
    fetchImpl: async (url, init) => {
      calls.push({ url: String(url), method: init && init.method });
      if (String(url).includes('/api/trade2/data/leagues')) return leaguesOK();
      return cfResp();
    },
  });
  await env.window.__poe2pcProbe();
  assert(env.messages.length === 1, 'probe should post one sessionProbe');
  assert(env.messages[0].ok === false, 'leagues 200 + search 403 must not verify, got ' + JSON.stringify(env.messages[0]));
  assert(!env.banner().textContent.includes('驗證成功'), 'must not claim 驗證成功 when search POST is still challenged');
  assert(calls.some((c) => String(c.url).includes('/api/trade2/search/poe2/')), 'must POST search, calls=' + JSON.stringify(calls));
  console.log('PASS leagues-ok-search-challenged-no-success');
}

{
  const env = runInit({
    title: 'Path of Exile Trade',
    bodyText: 'Trade',
    fetchImpl: async () => ({
      ok: false,
      status: 429,
      headers: { get: () => 'application/json' },
      text: async () => '{"error":{"message":"rate limited"}}',
    }),
  });
  await env.window.__poe2pcProbe();
  assert(env.messages[0].ok === false, '429 is not a verified session');
  assert(env.banner().getAttribute('data-state') !== 'success', 'rate-limit must not claim verification succeeded');
  console.log('PASS rate-limit-not-success');
}

{
  const env = runInit({
    hostname: 'example.com',
    title: 'Just a moment...',
    bodyText: 'Checking your browser',
    fetchImpl: async () => leaguesOK(),
  });
  assert(!env.banner(), 'banner is only for pathofexile.com');
  console.log('PASS ignore-non-poe-host');
}

{
  const env = runInit({
    title: 'Path of Exile Trade',
    bodyText: 'Trade',
    fetchImpl: async () => ({
      ok: false,
      status: 403,
      headers: { get: () => 'application/json' },
      text: async () => '{"error":{"code":2,"message":"Forbidden"}}',
    }),
  });
  await env.window.__poe2pcProbe();
  assert(env.messages[0].ok === false, 'GGG JSON 403 is not a verified session');
  assert(!env.banner().textContent.includes('驗證成功'), 'JSON 403 must not claim 驗證成功');
  console.log('PASS json-403-not-success');
}

console.log('PASS v318 verify success banner');
