import { spawn } from 'node:child_process';
import fs from 'node:fs';

const url = process.argv[2];
if (!url) {
  console.error('Usage: node verify_v311_hotkey.mjs <url>');
  process.exit(1);
}

const userDataDir = fs.mkdtempSync('/tmp/chrome-v311-');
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

const sampleItem = [
  '物品種類: 雙手錘',
  '稀有度: 稀有',
  '雷霆 碎骨者',
  '玄鐵重錘',
  '--------',
  '物理傷害: 280-440 (augmented)',
  '--------',
  '物品等級: 82',
  '--------',
  '增加 115% 物理傷害',
  '附加 22 至 40 物理傷害',
].join('\n');

function assert(cond, msg) {
  if (!cond) throw new Error(msg);
}

const snapshotExpr = `({
  priceActive: document.getElementById('mode-tab-price').classList.contains('active'),
  arbActive: document.getElementById('mode-tab-arbitrage').classList.contains('active'),
  priceDisplay: getComputedStyle(document.getElementById('main-body')).display,
  arbDisplay: getComputedStyle(document.getElementById('arbitrage-body')).display,
  klineOpen: !!document.getElementById('kline-terminal'),
  mainText: (document.getElementById('main-body').innerText || '').slice(0, 240),
})`;

try {
  await send('Page.enable');
  await send('Runtime.enable');
  await send('Emulation.setDeviceMetricsOverride', { width: 760, height: 860, deviceScaleFactor: 1, mobile: false });
  await send('Page.navigate', { url });
  await sleep(1200);

  await evalJs("document.getElementById('mode-tab-arbitrage').click()");
  await sleep(400);
  await evalJs("window.__POE2_OPEN_KLINE__ && window.__POE2_OPEN_KLINE__({ itemId: 'essence-of-hysteria', itemNameTw: '浮誇精髓', quote: 'exalted', tf: '1h' })");
  await sleep(700);
  const before = await evalJs(snapshotExpr);
  console.log('before hotkey:', JSON.stringify(before));
  assert(before.arbActive && before.arbDisplay !== 'none', 'expected arbitrage mode before hotkey');

  await evalJs('window.__poe2DesktopSwitchToAppraisal && window.__poe2DesktopSwitchToAppraisal()');
  await sleep(200);
  const afterStart = await evalJs(snapshotExpr);
  console.log('after hotkey start:', JSON.stringify(afterStart));
  assert(afterStart.priceActive && !afterStart.arbActive, 'hotkey start did not activate appraisal');
  assert(afterStart.priceDisplay !== 'none' && afterStart.arbDisplay === 'none', 'hotkey start did not show appraisal body');
  assert(!afterStart.klineOpen, 'hotkey start did not close K-line drawer');

  await evalJs("document.getElementById('mode-tab-arbitrage').click()");
  await sleep(300);
  await evalJs("window.__POE2_OPEN_KLINE__ && window.__POE2_OPEN_KLINE__({ itemId: 'essence-of-hysteria', itemNameTw: '浮誇精髓', quote: 'exalted', tf: '1h' })");
  await sleep(500);
  await evalJs('window.__poe2DesktopLoadItem(' + JSON.stringify(sampleItem) + ')');
  await sleep(400);
  const afterItem = await evalJs(snapshotExpr);
  console.log('after item arrival:', JSON.stringify(afterItem));
  assert(afterItem.priceActive && !afterItem.arbActive, 'item arrival did not activate appraisal');
  assert(afterItem.priceDisplay !== 'none' && afterItem.arbDisplay === 'none', 'item arrival left arbitrage visible');
  assert(!afterItem.klineOpen, 'item arrival did not close K-line drawer');
  assert(afterItem.mainText.includes('雷霆 碎骨者') || afterItem.mainText.includes('玄鐵重錘'), 'appraisal body did not show the loaded item: ' + afterItem.mainText);

  await evalJs("document.getElementById('mode-tab-arbitrage').click()");
  await sleep(300);
  await evalJs("window.__poe2DesktopLoadItem('not an item')");
  await sleep(200);
  const afterBad = await evalJs(snapshotExpr);
  console.log('after invalid item:', JSON.stringify(afterBad));
  assert(afterBad.priceActive && afterBad.arbDisplay === 'none', 'invalid item did not switch back to appraisal');
  assert(afterBad.mainText.includes('不是有效'), 'invalid item error was not shown: ' + afterBad.mainText);

  await evalJs("document.getElementById('mode-tab-arbitrage').click()");
  await sleep(300);
  await evalJs("window.__poe2DesktopShowWelcome('無法從遊戲複製裝備。')");
  await sleep(200);
  const afterWelcome = await evalJs(snapshotExpr);
  console.log('after welcome notice:', JSON.stringify(afterWelcome));
  assert(afterWelcome.priceActive && afterWelcome.arbDisplay === 'none', 'welcome notice did not switch back to appraisal');
  assert(afterWelcome.mainText.includes('無法從遊戲複製裝備'), 'welcome notice was not shown: ' + afterWelcome.mainText);

  console.log('PASS hotkey returns to appraisal');
} finally {
  ws.close();
  chrome.kill('SIGKILL');
  fs.rmSync(userDataDir, { recursive: true, force: true });
}
