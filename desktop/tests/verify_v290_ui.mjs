import { spawn } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';

const url = process.argv[2];
const outDesktop = process.argv[3];
const outCompact = process.argv[4];

if (!url || !outDesktop || !outCompact) {
  console.error('Usage: node verify_v290_ui.mjs <url> <outDesktop> <outCompact>');
  process.exit(1);
}

const userDataDir = fs.mkdtempSync('/tmp/chrome-v290-');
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

// Get page target WS
const baseHttp = wsUrl.replace(/^ws:\/\/([^/]+)\/.*/, 'http://$1');
const targets = await (await fetch(baseHttp + '/json/list')).json();
const pageTarget = targets.find((t) => t.type === 'page');
if (!pageTarget) throw new Error('No page target found');

const ws = new WebSocket(pageTarget.webSocketDebuggerUrl);
await new Promise((res, rej) => { ws.onopen = res; ws.onerror = rej; });

let msgId = 0;
const pending = new Map();
ws.onmessage = (ev) => {
  const data = JSON.parse(ev.data);
  if (data.id && pending.has(data.id)) {
    const { resolve, reject } = pending.get(data.id);
    pending.delete(data.id);
    if (data.error) reject(new Error(JSON.stringify(data.error)));
    else resolve(data.result);
  }
};

function cdp(method, params = {}) {
  const id = ++msgId;
  ws.send(JSON.stringify({ id, method, params }));
  return new Promise((resolve, reject) => pending.set(id, { resolve, reject }));
}

async function evalJs(expression) {
  const r = await cdp('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true });
  if (r.exceptionDetails) throw new Error('JS exception: ' + JSON.stringify(r.exceptionDetails));
  return r.result ? r.result.value : undefined;
}

const sampleItem = [
  '物品種類: 雙手錘',
  '稀有度: 稀有',
  '雷霆 碎骨者',
  '玄鐵重錘',
  '--------',
  '物理傷害: 280-440 (augmented)',
  '元素傷害: 40-60 (augmented)',
  '暴擊率: 5.50%',
  '每秒攻擊次數: 1.25',
  '--------',
  '需求:',
  '等級: 78',
  '力量: 160',
  '--------',
  '插槽: S S',
  '--------',
  '物品等級: 82',
  '--------',
  '增加 115% 物理傷害',
  '附加 22 至 40 物理傷害',
  '攻擊速度增加 16%',
  '+32% 火焰抗性',
].join('\n');

try {
  await cdp('Page.enable');
  await cdp('Runtime.enable');
  await cdp('Emulation.setDeviceMetricsOverride', { width: 720, height: 1080, deviceScaleFactor: 2, mobile: false });
  await cdp('Page.navigate', { url });
  await new Promise((r) => setTimeout(r, 1200));

  await evalJs('window.__poe2DesktopLoadItem(' + JSON.stringify(sampleItem) + ')');
  // Wait for market results & v2.9.0 UI blocks to render
  for (let i = 0; i < 40; i++) {
    const ready = await evalJs('Boolean(document.querySelector(".bait-filtered-badge") && document.querySelector("#potential-strip") && document.querySelector("#craft-suggestions"))');
    if (ready) break;
    await new Promise((r) => setTimeout(r, 200));
  }

  async function inspectAndSnap(width, height, outPath) {
    await cdp('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 2, mobile: false });
    await new Promise((r) => setTimeout(r, 350));
    const metrics = await evalJs(`(() => {
      const baitBadge = document.querySelector('.bait-filtered-badge')?.textContent?.trim() || '';
      const potHead = document.querySelector('.potential-headline')?.textContent?.trim() || '';
      const potChips = Array.from(document.querySelectorAll('.potential-chip')).map(e => e.textContent.trim());
      const craftTitle = document.querySelector('.craft-summary')?.textContent?.trim() || '';
      const craftTips = Array.from(document.querySelectorAll('.craft-tip')).map(e => e.textContent.trim());
      const baitRows = document.querySelectorAll('.listing-row.is-bait').length;
      const baitTags = document.querySelectorAll('.tag-bait').length;
      const btns = Array.from(document.querySelectorAll('.action-bar button')).map(b => {
        const r = b.getBoundingClientRect();
        return { text: b.textContent.trim(), top: Math.round(r.top), bottom: Math.round(r.bottom), left: Math.round(r.left), right: Math.round(r.right), height: Math.round(r.height) };
      });
      const singleRowActionBar = btns.length === 2 && Math.abs(btns[0].top - btns[1].top) <= 2 && btns[0].right <= btns[1].left + 2;
      const overflowX = document.documentElement.scrollWidth - window.innerWidth;
      return { width: window.innerWidth, overflowX, singleRowActionBar, btns, baitBadge, potHead, potChips, craftTitle, craftTipCount: craftTips.length, baitRows, baitTags };
    })()`);
    const shot = await cdp('Page.captureScreenshot', { format: 'png' });
    fs.writeFileSync(outPath, Buffer.from(shot.data, 'base64'));
    return metrics;
  }

  const desktopMetrics = await inspectAndSnap(720, 1060, outDesktop);
  const compactMetrics = await inspectAndSnap(460, 1060, outCompact);
  console.log(JSON.stringify({ desktop: desktopMetrics, compact: compactMetrics }, null, 2));

  for (const [label, m] of [['desktop', desktopMetrics], ['compact', compactMetrics]]) {
    if (!m.baitBadge.includes('已剔除 3 筆疑似釣魚低價單')) throw new Error(label + ': missing anti-bait badge: ' + m.baitBadge);
    if (!m.potHead.includes('滿 20% 品')) throw new Error(label + ': missing 20% potential headline: ' + m.potHead);
    if (m.baitRows !== 3 || m.baitTags !== 3) throw new Error(label + ': expected 3 bait rows/tags, got ' + m.baitRows + '/' + m.baitTags);
    if (!m.singleRowActionBar) throw new Error(label + ': action-bar wrapped or misaligned: ' + JSON.stringify(m.btns));
    if (m.overflowX > 2) throw new Error(label + ': horizontal overflow detected: ' + m.overflowX);
  }
  console.log('VISUAL_VERIFY_OK');
} finally {
  ws.close();
  chrome.kill('SIGKILL');
  fs.rmSync(userDataDir, { recursive: true, force: true });
}
