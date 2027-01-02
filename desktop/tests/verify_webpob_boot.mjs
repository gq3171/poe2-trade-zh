import { spawn } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';
import { fileURLToPath } from 'node:url';

const url = process.argv[2];
const outShot = process.argv[3] || '';
if (!url) {
  console.error('Usage: node verify_webpob_boot.mjs <url> [screenshot.png]');
  process.exit(1);
}

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const matches = fs.readdirSync(path.join(root, 'web', 'webpob', 'app', 'assets'))
  .filter((n) => /^index-.*\.js$/.test(n))
  .map((n) => path.join(root, 'web', 'webpob', 'app', 'assets', n));
if (matches.length !== 1) {
  throw new Error('expected one index-*.js bundle, got ' + JSON.stringify(matches));
}
const bundlePath = matches[0];
const src = fs.readFileSync(bundlePath, 'utf8');
if (src.includes('CU=[{id:"tree"') && src.includes('async function CU(')) {
  throw new Error('bundle still declares async function CU alongside nav-tab CU');
}
if (src.includes('kU=ai(') && src.includes('async function kU(')) {
  throw new Error('bundle still declares async function kU alongside NotesTab kU');
}
if (!src.includes('/api/webpob/calc') || !src.includes('calcReady')) {
  throw new Error('bundle dropped the calculation report');
}
try {
  new vm.SourceTextModule(src, { identifier: bundlePath });
} catch (err) {
  throw new Error('shipped bundle failed to parse: ' + err.message);
}
console.log('PARSE_OK', path.basename(bundlePath));

const userDataDir = fs.mkdtempSync('/tmp/chrome-webpob-boot-');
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
const exceptions = [];
ws.onmessage = (ev) => {
  const data = JSON.parse(ev.data);
  if (data.method === 'Runtime.exceptionThrown') {
    const desc = data.params?.exceptionDetails?.exception?.description
      || data.params?.exceptionDetails?.text
      || JSON.stringify(data.params);
    exceptions.push(String(desc));
  }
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
    width: 1280,
    height: 800,
    deviceScaleFactor: 1,
    mobile: false,
  });
  const pageUrl = url.replace(/\/$/, '') + '/webpob/?lang=zh-TW';
  await send('Page.navigate', { url: pageUrl });

  let report = null;
  for (let i = 0; i < 80; i++) {
    await new Promise((r) => setTimeout(r, 250));
    report = await evalJs(`(() => {
      const boot = document.getElementById('wp-boot-sub');
      const root = document.getElementById('root');
      const host = window.__exileValuerWebPoB;
      return {
        title: document.title,
        bootSub: boot ? boot.textContent : null,
        bootPresent: !!boot,
        rootKids: root ? root.children.length : 0,
        hostInstalled: !!(host && host.ready === true),
        hasChrome: !!document.getElementById('exile-valuer-webpob-chrome'),
      };
    })()`);
    const syntax = exceptions.find((e) => /already been declared|SyntaxError/i.test(e));
    if (syntax) throw new Error('module parse/runtime error: ' + syntax);
    if (report && !report.bootPresent && report.hostInstalled) break;
  }

  console.log('boot:', JSON.stringify(report));
  console.log('exceptions:', JSON.stringify(exceptions.slice(0, 8)));
  assert(report, 'no boot report');
  assert(report.title === '流亡估價師 — 本機配裝視窗', 'title = ' + report.title);
  assert(!report.bootPresent, 'boot splash #wp-boot-sub was not replaced: ' + JSON.stringify(report));
  assert(report.hostInstalled, 'host bridge not installed: ' + JSON.stringify(report));
  const syntax = exceptions.find((e) => /already been declared|SyntaxError/i.test(e));
  assert(!syntax, 'console still has parse error: ' + syntax);

  if (outShot) {
    const shot = await send('Page.captureScreenshot', { format: 'png' });
    fs.writeFileSync(outShot, Buffer.from(shot.data, 'base64'));
    console.log('screenshot', outShot);
  }
  console.log('PASS webpob boot splash replaced');
} finally {
  try { ws.close(); } catch {}
  chrome.kill('SIGKILL');
  await new Promise((r) => setTimeout(r, 300));
  try {
    fs.rmSync(userDataDir, { recursive: true, force: true, maxRetries: 8, retryDelay: 50 });
  } catch {
    /* chrome may still be flushing the profile */
  }
}
