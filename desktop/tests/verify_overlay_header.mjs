import { spawn } from 'node:child_process';
import fs from 'node:fs';

const url = process.argv[2];
const outShot = process.argv[3];
if (!url || !outShot) {
  console.error('Usage: node verify_overlay_header.mjs <url> <screenshot.png>');
  process.exit(1);
}

const userDataDir = fs.mkdtempSync('/tmp/chrome-overlay-header-');
const chrome = spawn('/usr/bin/google-chrome', [
  '--headless=new',
  '--no-sandbox',
  '--disable-gpu',
  '--disable-dev-shm-usage',
  '--hide-scrollbars',
  '--remote-debugging-port=0',
  '--user-data-dir=' + userDataDir,
  'about:blank',
], { stdio: ['ignore', 'pipe', 'pipe'] });

const wsUrl = await new Promise((resolve, reject) => {
  let buf = '';
  const timer = setTimeout(() => reject(new Error('Timed out waiting for Chrome DevTools WS: ' + buf)), 15000);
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
    if (data.error) reject(new Error(JSON.stringify(data.error)));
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
function assert(cond, msg) {
  if (!cond) throw new Error(msg);
}

try {
  await send('Page.enable');
  await send('Runtime.enable');
  await send('Emulation.setDeviceMetricsOverride', {
    width: 640,
    height: 860,
    deviceScaleFactor: 1,
    mobile: false,
  });
  await send('Page.navigate', { url: url.replace(/\/$/, '') + '/' });
  for (let i = 0; i < 40; i++) {
    await new Promise((r) => setTimeout(r, 100));
    const ready = await evalJs('!!document.querySelector(".brand-title")');
    if (ready) break;
  }

  const report = await evalJs(`(() => {
    const el = document.querySelector('.brand-title');
    const bar = document.querySelector('.topbar');
    const actions = document.getElementById('header-actions');
    const tabs = [...document.querySelectorAll('.mode-tab')];
    const rects = el ? [...el.getClientRects()] : [];
    const titleBox = el ? el.getBoundingClientRect() : null;
    const actionsBox = actions ? actions.getBoundingClientRect() : null;
    return {
      text: el ? el.textContent.trim() : '',
      height: el ? el.offsetHeight : 0,
      width: el ? el.offsetWidth : 0,
      rects: rects.length,
      wrap: !el || rects.length !== 1 || el.scrollHeight > el.clientHeight + 1,
      barHeight: bar ? bar.offsetHeight : 0,
      titleTop: titleBox ? titleBox.top : -1,
      actionsTop: actionsBox ? actionsBox.top : -1,
      tabs: tabs.map((t) => t.textContent.trim()),
      settings: !!document.getElementById('btn-settings'),
      webpob: !!document.getElementById('btn-webpob'),
      verify: !!document.getElementById('btn-verify'),
      close: !!document.getElementById('btn-close'),
      clip: bar ? { x: 0, y: 0, width: 640, height: Math.ceil(bar.getBoundingClientRect().bottom) + 8 } : null,
    };
  })()`);
  console.log('header:', JSON.stringify(report));
  assert(report.text === '流亡估價師', 'brand text = ' + report.text);
  assert(!report.wrap && report.rects === 1, 'brand title wrapped at 640px: ' + JSON.stringify(report));
  assert(report.height <= 22, 'brand title height ' + report.height + ' looks like multiple lines');
  assert(Math.abs(report.titleTop - report.actionsTop) <= 8, 'title row is stacked: titleTop=' + report.titleTop + ' actionsTop=' + report.actionsTop);
  assert(report.tabs.length === 7, 'want 7 mode tabs, got ' + JSON.stringify(report.tabs));
  assert(report.settings && report.webpob && report.verify && report.close, 'header buttons missing: ' + JSON.stringify(report));

  const shot = await send('Page.captureScreenshot', {
    format: 'png',
    clip: { x: 0, y: 0, width: 640, height: Math.max(48, report.clip.height), scale: 1 },
  });
  fs.writeFileSync(outShot, Buffer.from(shot.data, 'base64'));
  console.log('PASS overlay header at 640');
} finally {
  ws.close();
  chrome.kill('SIGKILL');
  fs.rmSync(userDataDir, { recursive: true, force: true });
}
