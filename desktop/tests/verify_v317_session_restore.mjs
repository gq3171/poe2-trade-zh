import { spawn } from 'node:child_process';
import fs from 'node:fs';

const url = process.argv[2];
if (!url) {
  console.error('Usage: node verify_v317_session_restore.mjs <url>');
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

const userDataDir = fs.mkdtempSync('/tmp/chrome-v317-');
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
let interceptStatusReady = false;
const restoredStatus = JSON.stringify({
  ok: true,
  mode: 'webview',
  extensionConnected: false,
  verifyReady: true,
  version: '3.1.7',
  hotkey: 'F2',
  opacity: 93,
  aiConfigured: false,
});
const leaguesOK = JSON.stringify({
  result: [{ id: 'Standard', realm: 'poe2' }, { id: 'Conquerors of Wraeclast', realm: 'poe2' }],
});

ws.onmessage = (ev) => {
  const data = JSON.parse(ev.data);
  if (data.method === 'Fetch.requestPaused') {
    const req = data.params.request || {};
    const id = data.params.requestId;
    const href = String(req.url || '');
    if (interceptStatusReady && href.includes('/api/status')) {
      send('Fetch.fulfillRequest', {
        requestId: id,
        responseCode: 200,
        responseHeaders: [{ name: 'Content-Type', value: 'application/json' }],
        body: Buffer.from(restoredStatus, 'utf8').toString('base64'),
      }).catch(() => {});
      return;
    }
    if (href.includes('/api/trade2/data/leagues')) {
      send('Fetch.fulfillRequest', {
        requestId: id,
        responseCode: 200,
        responseHeaders: [{ name: 'Content-Type', value: 'application/json' }],
        body: Buffer.from(leaguesOK, 'utf8').toString('base64'),
      }).catch(() => {});
      return;
    }
    if (href.includes('/api/trade2/search/')) {
      send('Fetch.fulfillRequest', {
        requestId: id,
        responseCode: 200,
        responseHeaders: [{ name: 'Content-Type', value: 'application/json' }],
        body: Buffer.from(JSON.stringify({ id: 'q', total: 0, result: [] }), 'utf8').toString('base64'),
      }).catch(() => {});
      return;
    }
    send('Fetch.continueRequest', { requestId: id }).catch(() => {});
    return;
  }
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
    headerHidden: !btn || getComputedStyle(btn).display === 'none',
    actionVisible: actions.some((el) => getComputedStyle(el).display !== 'none'),
    footer: (document.getElementById('footer-mode') || {}).textContent || '',
    cfBox: !!document.querySelector('.cf-box'),
    cfActionVisible: !!(document.querySelector('.cf-box .verify-action') && getComputedStyle(document.querySelector('.cf-box .verify-action')).display !== 'none'),
  };
})()`;

try {
  await send('Page.enable');
  await send('Runtime.enable');
  await send('Fetch.enable', { patterns: [{ urlPattern: '*', requestStage: 'Request' }] });
  await send('Emulation.setDeviceMetricsOverride', { width: 496, height: 670, deviceScaleFactor: 1, mobile: false });

  async function waitForOverlay() {
    for (let i = 0; i < 50; i++) {
      const ready = await evalJs('typeof window.__poe2DesktopVerifyResult === "function"');
      if (ready) return;
      await sleep(100);
    }
    throw new Error('overlay JS did not load');
  }

  interceptStatusReady = true;
  await send('Page.navigate', { url: url.replace(/\/$/, '') + '/' });
  await waitForOverlay();
  await sleep(400);
  const restored = await evalJs(snapshotExpr);
  console.log('restored-status:', JSON.stringify(restored));
  assert(restored.headerHidden, 'saved valid session (/api/status verifyReady) should hide header 驗證, got ' + JSON.stringify(restored));
  assert(!restored.actionVisible, 'saved valid session should hide welcome verify action');
  assert(restored.footer.includes('驗證已連線'), 'footer should report 驗證已連線 after restore, got ' + restored.footer);

  interceptStatusReady = false;
  await send('Page.navigate', { url: url.replace(/\/$/, '') + '/' });
  await waitForOverlay();
  await sleep(250);
  const unproven = await evalJs(snapshotExpr);
  console.log('fresh-process:', JSON.stringify(unproven));
  assert(!unproven.headerHidden, 'fresh process without a proven session must show header 驗證');
  assert(unproven.actionVisible, 'fresh welcome must show verify action');

  await evalJs('window.__poe2DesktopVerifyResult(false)');
  await sleep(150);
  const afterFalse = await evalJs(snapshotExpr);
  console.log('verifyReady-false:', JSON.stringify(afterFalse));
  assert(!afterFalse.headerHidden, 'failed probe must keep 驗證 visible');

  await evalJs('window.__poe2DesktopVerifyResult(true)');
  await sleep(400);
  const proven = await evalJs(snapshotExpr);
  console.log('proven:', JSON.stringify(proven));
  assert(proven.headerHidden, 'proven session should hide header 驗證');
  assert(proven.footer.includes('驗證已連線'), 'proven footer should say 驗證已連線, got ' + proven.footer);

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
  assert(challenged && challenged.cfBox, 'Cloudflare banner should appear after a real challenge');
  assert(!challenged.headerHidden, 'Cloudflare required should show header 驗證');
  assert(challenged.cfActionVisible, 'Cloudflare banner should show in-page verify action');

  await send('Page.navigate', { url: url.replace(/\/$/, '') + '/' });
  await waitForOverlay();
  await sleep(200);
  await evalJs('window.__poe2DesktopVerifyResult(true)');
  await evalJs('window.__poe2DesktopExtensionStatus(true)');
  await sleep(400);
  const extAndVerified = await evalJs(snapshotExpr);
  console.log('extension-plus-verified:', JSON.stringify(extAndVerified));
  assert(extAndVerified.headerHidden, 'valid saved verification should hide 驗證 even when the extension is linked again');
  assert(extAndVerified.footer.includes('擴充連動'), 'footer still reports 擴充連動 when the extension is linked, got ' + extAndVerified.footer);

  console.log('PASS v317 session restore visibility');
} finally {
  ws.close();
  chrome.kill('SIGKILL');
  fs.rmSync(userDataDir, { recursive: true, force: true });
}
