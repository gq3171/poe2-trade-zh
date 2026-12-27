import { spawn } from 'node:child_process';
import fs from 'node:fs';

const url = process.argv[2];
const outKline = process.argv[3];

if (!url || !outKline) {
  console.error('Usage: node verify_v310_ui.mjs <url> <outKline>');
  process.exit(1);
}

const userDataDir = fs.mkdtempSync('/tmp/chrome-v310-');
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

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

try {
  await send('Page.enable');
  await send('Runtime.enable');
  await send('Emulation.setDeviceMetricsOverride', { width: 780, height: 920, deviceScaleFactor: 1.5, mobile: false });
  await send('Page.navigate', { url });
  await sleep(1000);

  // Switch to 通貨套利 mode
  await send('Runtime.evaluate', { expression: "document.getElementById('mode-tab-arbitrage').click()" });
  await sleep(1000);

  // Click 📊 K線 button on the first route card
  await send('Runtime.evaluate', {
    expression: "Array.from(document.querySelectorAll('button')).find((b) => b.textContent.includes('K線')).click()",
  });
  await sleep(1000);

  // Trigger interactive crosshair hover on candle index 18 so crosshair + live HUD are visible
  await send('Runtime.evaluate', {
    expression: "window.__POE2_KLINE_CHART__ && window.__POE2_KLINE_CHART__.setHoverIndex(18)",
  });
  await sleep(400);

  const check = await send('Runtime.evaluate', {
    expression: '({ sw: document.documentElement.scrollWidth, cw: document.documentElement.clientWidth, hud: document.getElementById("kline-hud")?.innerText || "" })',
    returnByValue: true,
  });
  console.log('K-line desktop check:', JSON.stringify(check.result.value));

  const shot = await send('Page.captureScreenshot', { format: 'png' });
  fs.writeFileSync(outKline, Buffer.from(shot.data, 'base64'));
  console.log('Saved:', outKline);

  // Also check compact width 580px for zero horizontal overflow
  await send('Emulation.setDeviceMetricsOverride', { width: 580, height: 860, deviceScaleFactor: 1.5, mobile: false });
  await sleep(400);
  const compactCheck = await send('Runtime.evaluate', {
    expression: '({ sw: document.documentElement.scrollWidth, cw: document.documentElement.clientWidth })',
    returnByValue: true,
  });
  console.log('K-line compact check:', JSON.stringify(compactCheck.result.value));
} finally {
  ws.close();
  chrome.kill('SIGKILL');
  fs.rmSync(userDataDir, { recursive: true, force: true });
}
