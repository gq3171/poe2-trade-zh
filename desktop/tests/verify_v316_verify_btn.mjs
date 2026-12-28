import { spawn } from 'node:child_process';
import fs from 'node:fs';

const url = process.argv[2];
if (!url) {
  console.error('Usage: node verify_v316_verify_btn.mjs <url>');
  process.exit(1);
}

const sampleItem = [
  '物品種類: 戒指',
  '稀有度: 稀有',
  '災禍 之環',
  '金光戒指',
  '--------',
  '物品等級: 80',
  '--------',
  '+30 最大生命',
  '+25% 火焰抗性',
].join('\n');

const userDataDir = fs.mkdtempSync('/tmp/chrome-v316-');
const chrome = spawn('/usr/bin/google-chrome', [
  '--headless=new',
  '--no-sandbox',
  '--disable-gpu',
  '--disable-dev-shm-usage',
  '--remote-debugging-port=0',
  '--user-data-dir=' + userDataDir,
  'about:blank',
], { stdio: ['ignore', 'pipe', 'pipe'] });

const wsUrl = await new Promise((resolve, reject) => {
  let buf = '';
  const timer = setTimeout(() => reject(new Error('Timed out waiting for Chrome DevTools WS')), 15000);
  chrome.stderr.on('data', (chunk) => {
    buf += chunk.toString();
    const m = buf.match(/DevTools listening on (ws:\/\/[^\s]+)/);
    if (m) {
      clearTimeout(timer);
      resolve(m[1]);
    }
  });
  chrome.on('exit', (code) => {
    clearTimeout(timer);
    reject(new Error('Chrome exited early with code ' + code + ': ' + buf));
  });
});

const baseHttp = wsUrl.replace(/^ws:\/\/([^/]+)\/.*/, 'http://$1');
const targets = await (await fetch(baseHttp + '/json/list')).json();
const pageTarget = targets.find((t) => t.type === 'page');
const ws = new WebSocket(pageTarget.webSocketDebuggerUrl);
await new Promise((res, rej) => { ws.onopen = res; ws.onerror = rej; });

let msgId = 0;
const pending = new Map();
ws.onmessage = (ev) => {
  const data = JSON.parse(ev.data);
  if (data.id && pending.has(data.id)) {
    const { resolve, reject } = pending.get(data.id);
    pending.delete(data.id);
    if (data.error) reject(new Error(data.error.message));
    else resolve(data.result);
  }
};
function send(method, params = {}) {
  const id = ++msgId;
  return new Promise((resolve, reject) => {
    pending.set(id, { resolve, reject });
    ws.send(JSON.stringify({ id, method, params }));
  });
}
async function evalJs(expression) {
  const r = await send('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true });
  if (r.exceptionDetails) throw new Error('JS exception: ' + JSON.stringify(r.exceptionDetails));
  return r.result ? r.result.value : undefined;
}
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
function assert(cond, msg) {
  if (!cond) throw new Error(msg);
}

const snapshotExpr = `(() => {
  const btn = document.getElementById('btn-verify');
  const actions = [...document.querySelectorAll('.verify-action')];
  return {
    headerDisplay: btn ? getComputedStyle(btn).display : 'missing',
    headerHidden: !btn || getComputedStyle(btn).display === 'none',
    actionCount: actions.length,
    actionVisible: actions.some((el) => getComputedStyle(el).display !== 'none'),
    footer: (document.getElementById('footer-mode') || {}).textContent || '',
    cfBox: !!document.querySelector('.cf-box'),
    cfActionVisible: !!(document.querySelector('.cf-box .verify-action') && getComputedStyle(document.querySelector('.cf-box .verify-action')).display !== 'none'),
  };
})()`;

try {
  await send('Page.enable');
  await send('Runtime.enable');
  await send('Emulation.setDeviceMetricsOverride', { width: 496, height: 670, deviceScaleFactor: 1, mobile: false });
  async function waitForOverlay() {
    for (let i = 0; i < 50; i++) {
      const ready = await evalJs('typeof window.__poe2DesktopVerifyResult === "function"');
      if (ready) return;
      await sleep(100);
    }
    throw new Error('overlay JS did not load');
  }

  await send('Page.navigate', { url: url.replace(/\/$/, '') + '/' });
  await waitForOverlay();
  await sleep(200);

  const initial = await evalJs(snapshotExpr);
  console.log('initial:', JSON.stringify(initial));
  assert(!initial.headerHidden, 'unverified welcome should show header 驗證 button, got ' + JSON.stringify(initial));
  assert(initial.actionVisible, 'unverified welcome should show in-page verify action');

  await evalJs(`(() => {
    const orig = window.fetch.bind(window);
    window.fetch = async function(input, init) {
      const href = typeof input === 'string' ? input : (input && input.url) || '';
      if (href.includes('/api/trade2/search/')) {
        return new Response(JSON.stringify({ id: 'q', total: 0, result: [] }), { status: 200, headers: { 'Content-Type': 'application/json' } });
      }
      return orig(input, init);
    };
    return true;
  })()`);
  await evalJs('window.__poe2DesktopVerifyResult(true)');
  await sleep(400);
  const verified = await evalJs(snapshotExpr);
  console.log('verified:', JSON.stringify(verified));
  assert(verified.headerHidden, 'verified and not challenged should hide header 驗證 button, got ' + JSON.stringify(verified));
  assert(!verified.actionVisible, 'verified welcome should hide in-page verify action');
  assert(verified.footer.includes('驗證已連線'), 'footer should report 驗證已連線, got ' + verified.footer);

  await evalJs(`(() => {
    const orig = window.fetch.bind(window);
    window.fetch = async function(input, init) {
      const href = typeof input === 'string' ? input : (input && input.url) || '';
      if (href.includes('/api/trade2/search/')) {
        return new Response(JSON.stringify({
          error: { code: 6, message: '國際服市集要求通過 Cloudflare 安全驗證，請點擊「開啟市集驗證視窗」完成驗證。' },
          cloudflareRequired: true
        }), { status: 403, headers: { 'Content-Type': 'application/json' } });
      }
      return orig(input, init);
    };
    return true;
  })()`);
  await evalJs('window.__poe2DesktopLoadItem(' + JSON.stringify(sampleItem) + ')');
  let challenged = null;
  for (let i = 0; i < 20; i++) {
    await sleep(200);
    challenged = await evalJs(snapshotExpr);
    if (challenged.cfBox) break;
  }
  console.log('challenged:', JSON.stringify(challenged));
  assert(challenged && challenged.cfBox, 'Cloudflare banner should appear after challenged search');
  assert(!challenged.headerHidden, 'Cloudflare required should show header 驗證 button');
  assert(challenged.cfActionVisible, 'Cloudflare banner should show in-page verify action');

  await send('Page.navigate', { url: url.replace(/\/$/, '') + '/' });
  await waitForOverlay();
  await sleep(200);
  await evalJs('window.__poe2DesktopExtensionStatus(true)');
  await sleep(250);
  const extLinked = await evalJs(snapshotExpr);
  console.log('extension-linked:', JSON.stringify(extLinked));
  assert(!extLinked.headerHidden, 'linked extension without a challenge must still show header 驗證 button (v3.1.5 fallback)');

  console.log('PASS verify button visibility');
} finally {
  ws.close();
  chrome.kill('SIGKILL');
  fs.rmSync(userDataDir, { recursive: true, force: true });
}
