import { spawn } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const url = process.argv[2];
if (!url) {
  console.error('Usage: node verify_webpob_calc.mjs <url>');
  process.exit(1);
}

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const assets = path.join(root, 'web', 'webpob', 'app', 'assets');
const scripts = fs.readdirSync(assets).filter((n) =>
  /^(calc\.worker-|BuildCompare-).*\.js$/.test(n),
);
if (scripts.length < 2) {
  throw new Error('expected calc.worker and BuildCompare, got ' + JSON.stringify(scripts));
}

const userDataDir = fs.mkdtempSync('/tmp/chrome-webpob-calc-');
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
const calcPosts = [];
ws.onmessage = (ev) => {
  const data = JSON.parse(ev.data);
  if (data.method === 'Runtime.exceptionThrown') {
    const desc = data.params?.exceptionDetails?.exception?.description
      || data.params?.exceptionDetails?.text
      || JSON.stringify(data.params);
    exceptions.push(String(desc));
  }
  if (data.method === 'Network.requestWillBeSent') {
    const req = data.params?.request;
    if (req && /\/api\/webpob\/calc(?:\?|$)/.test(String(req.url || '')) && String(req.method) === 'POST') {
      try {
        calcPosts.push(JSON.parse(req.postData || '{}'));
      } catch {
        calcPosts.push({ raw: req.postData });
      }
    }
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
function assert(cond, msg) {
  if (!cond) throw new Error(msg);
}

try {
  await send('Page.enable');
  await send('Runtime.enable');
  await send('Network.enable');
  await send('Page.addScriptToEvaluateOnNewDocument', {
    source: `(() => {
      window.__webpobCalcReports = [];
      const orig = window.fetch;
      window.fetch = async function(...args) {
        try {
          const u = String(args[0] ?? '');
          if (u.includes('/api/webpob/calc')) {
            const body = args[1] && typeof args[1].body === 'string' ? JSON.parse(args[1].body) : null;
            if (body) window.__webpobCalcReports.push(body);
          }
        } catch {}
        return orig.apply(this, args);
      };
    })();`,
  });
  await send('Emulation.setDeviceMetricsOverride', {
    width: 1280,
    height: 800,
    deviceScaleFactor: 1,
    mobile: false,
  });
  const pageUrl = url.replace(/\/$/, '') + '/webpob/?lang=zh-TW';
  await send('Page.navigate', { url: pageUrl });

  let live = null;
  for (let i = 0; i < 120; i++) {
    await new Promise((r) => setTimeout(r, 250));
    const syntax = exceptions.find((e) => /already been declared|SyntaxError/i.test(e));
    if (syntax) throw new Error('module parse/runtime error: ' + syntax);
    const hooked = await send('Runtime.evaluate', {
      expression: 'window.__webpobCalcReports || []',
      returnByValue: true,
    });
    const reports = hooked.result?.value;
    if (Array.isArray(reports)) {
      for (const c of reports) {
        if (!calcPosts.some((p) => JSON.stringify(p) === JSON.stringify(c))) {
          calcPosts.push(c);
        }
      }
    }
    live = calcPosts.find((c) => c && c.available === true && Number(c.life) > 0);
    if (live) break;
  }

  console.log('calcPosts:', JSON.stringify(calcPosts.slice(-3)));
  console.log('exceptions:', JSON.stringify(exceptions.slice(0, 8)));
  assert(live, 'live calculator must POST available=true with life>0, got ' + JSON.stringify(calcPosts.slice(-3)));
  assert(Number(live.life) > 0, 'life must be positive, got ' + JSON.stringify(live));
  console.log('PASS webpob live calc', JSON.stringify({
    available: live.available,
    life: live.life,
    dps: live.dps,
    fireRes: live.fireRes,
    chaosRes: live.chaosRes,
  }));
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
