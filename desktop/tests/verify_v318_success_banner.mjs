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
  get innerHTML() {
    return this.textContent;
  }
}

function runInit({ title, bodyText, hostname = 'www.pathofexile.com', fetchImpl, readyState = 'complete' }) {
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
    querySelector() {
      return null;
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
    location: { hostname },
    fetch: fetchImpl,
    MutationObserver: undefined,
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
    text: async () => JSON.stringify({ result: [{ id: 'Standard', realm: 'poe2' }] }),
  };
}

function cfHTML() {
  return '<!DOCTYPE html><html><head><title>Just a moment...</title></head><body>cloudflare checking your browser</body></html>';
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
    title: 'Path of Exile Trade',
    bodyText: 'Trade search',
    fetchImpl: async () => ({
      ok: false,
      status: 403,
      text: async () => cfHTML(),
    }),
  });
  assert(env.banner().getAttribute('data-state') === 'pending', 'real-looking page starts pending, not success');
  assert(!env.banner().textContent.includes('驗證成功'), 'opening/loading a trade page must not claim success');
  await env.window.__poe2pcProbe();
  assert(env.messages[0].ok === false && env.messages[0].challenged === true, '403 leagues HTML is a challenge');
  assert(env.banner().getAttribute('data-state') === 'challenged', 'failed leagues probe must not show success');
  assert(!env.banner().textContent.includes('驗證成功'), 'Cloudflare 403 from leagues must not claim success');
  console.log('PASS trade-shell-still-challenged');
}

{
  const env = runInit({
    title: 'Path of Exile Trade',
    bodyText: 'Official Path of Exile Trade site',
    fetchImpl: async (url) => {
      assert(String(url).includes('/api/trade2/data/leagues'), 'probe must hit leagues, got ' + url);
      return leaguesOK();
    },
  });
  assert(env.banner().getAttribute('data-state') !== 'success', 'must wait for leagues probe before success');
  await env.window.__poe2pcProbe();
  assert(env.messages[0].ok === true && env.messages[0].challenged === false, 'usable session probe, got ' + JSON.stringify(env.messages[0]));
  const bar = env.banner();
  assert(bar.getAttribute('data-state') === 'success', 'proven session should show success banner');
  assert(bar.textContent.includes('驗證成功'), 'success banner title missing: ' + bar.textContent);
  assert(bar.textContent.includes('關閉此視窗'), 'success banner must say to close the window');
  assert(bar.textContent.includes('繼續查價'), 'success banner must say to continue the price check');
  console.log('PASS leagues-ok-shows-success');
}

{
  const env = runInit({
    title: 'Path of Exile Trade',
    bodyText: 'Trade',
    fetchImpl: async () => ({
      ok: false,
      status: 429,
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
    title: 'www.pathofexile.com',
    bodyText: '正在进行安全验证\n本网站使用安全服务防护恶意自动程序。在验证您不是自动程序期间，将显示此页面。\n请验证您是真人',
    fetchImpl: async () => {
      throw new Error('leagues fetch must not run on a Simplified Chinese Cloudflare interstitial');
    },
  });
  const bar = env.banner();
  assert(bar && bar.getAttribute('data-state') === 'challenged', 'SC challenge banner state=' + (bar && bar.getAttribute('data-state')));
  assert(!bar.textContent.includes('驗證成功'), 'Simplified Chinese challenge must not claim 驗證成功: ' + bar.textContent);
  await env.window.__poe2pcProbe();
  assert(env.messages[env.messages.length - 1].ok === false, 'SC probe must report not-ok');
  assert(env.banner().getAttribute('data-state') === 'challenged', 'SC probe must keep challenged');
  assert(!env.banner().textContent.includes('驗證成功'), 'SC probe must not switch to success');
  console.log('PASS simplified-chinese-challenge-no-false-success');
}

{
  const env = runInit({
    title: '請稍候…',
    bodyText: '正在進行安全驗證\n請驗證您是真人',
    fetchImpl: async () => {
      throw new Error('leagues fetch must not run on a Traditional Chinese Cloudflare interstitial');
    },
  });
  assert(env.banner().getAttribute('data-state') === 'challenged', 'TC challenge must be challenged');
  assert(!env.banner().textContent.includes('驗證成功'), 'Traditional Chinese challenge must not claim 驗證成功');
  await env.window.__poe2pcProbe();
  assert(env.banner().getAttribute('data-state') === 'challenged', 'TC probe must keep challenged');
  console.log('PASS traditional-chinese-challenge-no-false-success');
}

{
  const env = runInit({
    title: 'www.pathofexile.com',
    bodyText: '正在进行安全验证 请验证您是真人',
    fetchImpl: async () => leaguesOK(),
  });
  await env.window.__poe2pcProbe();
  assert(env.banner().getAttribute('data-state') === 'challenged', 'leagues 200 must not override a visible Chinese challenge page');
  assert(!env.banner().textContent.includes('驗證成功'), 'must not claim 驗證成功 while 请验证您是真人 is on screen');
  console.log('PASS leagues-200-still-chinese-challenge');
}

{
  const env = runInit({
    title: 'Path of Exile Trade',
    bodyText: 'Official Path of Exile Trade site',
    fetchImpl: async () => leaguesOK(),
  });
  await env.window.__poe2pcProbe();
  assert(env.banner().getAttribute('data-state') === 'success', 'setup: proven session');
  env.document.title = 'www.pathofexile.com';
  env.document.body.textContent = '正在进行安全验证 请验证您是真人';
  env.window.__poe2pcInjectBanner();
  assert(env.banner().getAttribute('data-state') === 'challenged', 'injectBanner must drop leftover success on a Chinese challenge page');
  assert(!env.banner().textContent.includes('驗證成功'), 'sticky success must not survive a Chinese Cloudflare page');
  console.log('PASS leftover-success-overridden-by-chinese-challenge');
}

{
  const env = runInit({
    title: '正在进行安全验证',
    bodyText: '请验证您是真人',
    fetchImpl: async () => {
      throw new Error('must not fetch');
    },
  });
  let innerTextReads = 0;
  Object.defineProperty(env.document.body, 'innerText', {
    get() {
      innerTextReads += 1;
      return '请验证您是真人';
    },
  });
  assert(env.window.__poe2pcPageLooksChallenged() === true, 'Chinese page must look challenged');
  assert(innerTextReads === 0, 'pageLooksChallenged must not read innerText (forces layout; hangs the UI thread)');
  console.log('PASS no-innerText-layout-force');
}

console.log('PASS v318 verify success banner');
