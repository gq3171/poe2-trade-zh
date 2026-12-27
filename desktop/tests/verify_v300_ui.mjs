import { spawn } from 'node:child_process';
import fs from 'node:fs';

const url = process.argv[2];
const outArb = process.argv[3];
const outCalc = process.argv[4];

if (!url || !outArb || !outCalc) {
  console.error('Usage: node verify_v300_ui.mjs <url> <outArb> <outCalc>');
  process.exit(1);
}

const userDataDir = fs.mkdtempSync('/tmp/chrome-v300-');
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
  await send('Emulation.setDeviceMetricsOverride', { width: 760, height: 860, deviceScaleFactor: 1.5, mobile: false });
  await send('Page.navigate', { url });
  await sleep(1200);

  // Switch to 通貨套利 mode
  await send('Runtime.evaluate', { expression: "document.getElementById('mode-tab-arbitrage').click()" });
  await sleep(1200);

  // Verify zero horizontal overflow on desktop width
  const overflowDesktop = await send('Runtime.evaluate', {
    expression: '({ sw: document.documentElement.scrollWidth, cw: document.documentElement.clientWidth, text: document.getElementById("arbitrage-body").innerText.slice(0, 120) })',
    returnByValue: true,
  });
  console.log('Desktop routes check:', JSON.stringify(overflowDesktop.result.value));

  const shot1 = await send('Page.captureScreenshot', { format: 'png' });
  fs.writeFileSync(outArb, Buffer.from(shot1.data, 'base64'));
  console.log('Saved:', outArb);

  // Switch to compact width (580px) and open 🧮 艾瓦計算器 subtab
  await send('Emulation.setDeviceMetricsOverride', { width: 580, height: 840, deviceScaleFactor: 1.5, mobile: false });
  await send('Runtime.evaluate', { expression: "document.getElementById('arb-subtab-calc').click()" });
  await sleep(900);

  const overflowCompact = await send('Runtime.evaluate', {
    expression: '({ sw: document.documentElement.scrollWidth, cw: document.documentElement.clientWidth })',
    returnByValue: true,
  });
  console.log('Compact calc check:', JSON.stringify(overflowCompact.result.value));

  const shot2 = await send('Page.captureScreenshot', { format: 'png' });
  fs.writeFileSync(outCalc, Buffer.from(shot2.data, 'base64'));
  console.log('Saved:', outCalc);
} finally {
  ws.close();
  chrome.kill('SIGKILL');
  fs.rmSync(userDataDir, { recursive: true, force: true });
}
