// Bug 5/6 regression tests for desktop/web/assets/arbitrage.js, run in jsdom.
//  - Bug 5: typing in the route-search box (or a timer refresh) rebuilds the whole
//    panel; focus + caret/selection must survive, and IME composition must not be
//    interrupted mid-way.
//  - Bug 6: clicking the arbitrage reminder bubble must actually switch to the
//    arbitrage panel (visible body + active mode tab) with subtab 'runs'.
// Run: node desktop/tests/test_arbitrage_ui.mjs
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { createRequire } from 'node:module';
import { fileURLToPath } from 'node:url';

const require = createRequire(import.meta.url);
let JSDOM;
try {
  ({ JSDOM } = require('jsdom'));
} catch {
  // No jsdom inside the repo; fall back to the offline copy shipped on this machine.
  ({ JSDOM } = require('/workspace/pr15-review/harness/node_modules/jsdom'));
}
assert.ok(JSDOM, 'jsdom should be available (repo install or offline fallback)');

const here = path.dirname(fileURLToPath(import.meta.url));
const ARB_JS = path.resolve(here, '..', 'web', 'assets', 'arbitrage.js');
const arbSrc = fs.readFileSync(ARB_JS, 'utf8');

const HTML = `<!doctype html><html><head><meta charset="utf-8"></head><body>
<nav>
  <button id="mode-tab-price" class="active" aria-selected="true">價格</button>
  <button id="mode-tab-bases">基石</button>
  <button id="mode-tab-tablet">碑牌</button>
  <button id="mode-tab-waystone">換界石</button>
  <button id="mode-tab-buy">收購</button>
  <button id="mode-tab-whisper">密語</button>
  <button id="mode-tab-arbitrage">套利</button>
</nav>
<div id="main-body"></div>
<div id="bases-body" style="display:none"></div>
<div id="tablet-body" style="display:none"></div>
<div id="waystone-body" style="display:none"></div>
<div id="buy-body" style="display:none"></div>
<div id="whisper-body" style="display:none"></div>
<div id="arbitrage-body" style="display:none"></div>
</body></html>`;

const ROUTE = {
  id: 'route-1',
  routeKey: 'exalted->chaos',
  routeLabelTw: '崇高→混沌',
  itemNameTw: '浮誇精髓',
  itemNameEn: 'Diluted Liquid Ire',
  categoryTw: '精髓',
  needsManualCheck: false,
  stabilityGrade: '穩定',
  liquidityGrade: '高',
  buyCurrency: 'exalted',
  sellCurrency: 'chaos',
  buyLeg: { vwap: 160, alvaRatio: { display: '3.2' } },
  sellLeg: { vwap: 15.4, alvaRatio: { display: '51.3' } },
  advice: { action: 'execute', actionTw: '可執行' },
  grossRoi1hPct: 5.2,
  grossRoi6hPct: 6.1,
  grossRoi24hPct: 7.0,
  suggestedQty: 10,
  sampleBuyExalted: 1600,
};

const SNAPSHOT = {
  ok: true,
  league: 'Conquerors of Wraeclast',
  leagueTw: '瓦爾克拉斯征服者',
  source: 'test-source',
  hoursLoaded: 24,
  rates: { divineToExalted: 160.5, chaosToExalted: 15.2 },
  routes: [ROUTE],
  runs: [],
  runReminders: [],
  recommendation: null,
};

function makeFetch() {
  return async (url) => {
    const u = String(url);
    let data = { ok: true };
    if (u.includes('/api/arbitrage/snapshot')) data = SNAPSHOT;
    else if (u.includes('/api/arbitrage/runs')) data = { ok: true, runs: [], reminders: [] };
    else if (u.includes('/api/arbitrage/ledger')) data = { ok: true, summary: { totalTrades: 0 }, entries: [] };
    return { ok: true, status: 200, json: async () => data, text: async () => JSON.stringify(data) };
  };
}

async function boot() {
  const dom = new JSDOM(HTML, { runScripts: 'outside-only', url: 'http://localhost/' });
  const { window } = dom;
  window.fetch = makeFetch();
  window.eval(arbSrc);
  // arbitrage.js defers initArbitrageUI until DOMContentLoaded when readyState is 'loading'.
  for (let i = 0; i < 200 && !window.__POE2_SWITCH_MODE__; i++) {
    await new Promise((r) => setTimeout(r, 5));
  }
  assert.ok(window.__POE2_SWITCH_MODE__, 'arbitrage.js should initialise');
  return { dom, window };
}

const settle = (window) => new Promise((r) => setTimeout(r, 30));

// ---------------- Bug 6: reminder bubble click switches to the arbitrage panel ----------------
{
  const { dom, window } = await boot();
  const document = window.document;
  try {
  assert.equal(window.__POE2_CURRENT_MODE__(), 'price', 'starts outside arbitrage mode');
  assert.equal(document.getElementById('arbitrage-body').style.display, 'none');

  window.__poe2ArbRunReminder({
    runId: 'run-1',
    key: 'k1',
    action: 'sell',
    titleTw: '套利提醒',
    changedTw: '賣出比例變了',
    summaryTw: '現在按建議賣出',
  });
  const toast = document.getElementById('overlay-toast');
  assert.ok(toast, 'reminder bubble should be created');
  assert.equal(toast.style.display, 'block');

  toast.click();
  await settle(window);

  assert.equal(toast.style.display, 'none', 'bubble hidden after click');
  assert.equal(window.__POE2_CURRENT_MODE__(), 'arbitrage', 'mode switched to arbitrage');

  const arbBody = document.getElementById('arbitrage-body');
  assert.notEqual(arbBody.style.display, 'none', 'arbitrage panel becomes visible');

  const arbTab = document.getElementById('mode-tab-arbitrage');
  assert.ok(arbTab.classList.contains('active'), 'arbitrage mode tab marked active');
  assert.equal(arbTab.getAttribute('aria-selected'), 'true');
  const priceTab = document.getElementById('mode-tab-price');
  assert.ok(!priceTab.classList.contains('active'), 'previous mode tab deactivated');
  assert.equal(priceTab.getAttribute('aria-selected'), 'false');

  const runsTab = document.getElementById('arb-subtab-runs');
  assert.ok(runsTab, 'runs subtab rendered');
  assert.ok(runsTab.classList.contains('active'), 'subtab is runs');
  assert.equal(runsTab.getAttribute('aria-selected'), 'true');
  const routesTab = document.getElementById('arb-subtab-routes');
  assert.ok(routesTab && !routesTab.classList.contains('active'), 'routes subtab not active');
  assert.ok(document.getElementById('arb-runs-empty'), 'runs tab content rendered');
  } finally {
    dom.window.close();
  }
  console.log('PASS arb_toast_click_switches_mode');
}

// ---------------- Bug 5: search box keeps focus/caret across re-renders ----------------
{
  const { dom, window } = await boot();
  const document = window.document;
  try {
  window.__POE2_SWITCH_MODE__('arbitrage');
  await settle(window);

  const getInput = () => document.getElementById('arb-route-search');
  let input = getInput();
  assert.ok(input, 'route search input rendered');

  // 1) typing one character: onInput re-renders the panel; focus + caret must survive.
  input.focus();
  input.value = '浮誇';
  input.setSelectionRange(1, 1);
  input.dispatchEvent(new window.InputEvent('input', { bubbles: true }));

  input = getInput();
  assert.ok(input.isConnected, 'search input still in the document');
  assert.equal(document.activeElement, input, 'search input keeps focus after re-render');
  assert.equal(input.value, '浮誇', 'typed value kept');
  assert.equal(input.selectionStart, 1, 'caret position kept');
  assert.equal(input.selectionEnd, 1);
  assert.ok(document.querySelector('#arbitrage-body .arb-card'), 'filtered result list rendered');

  // 2) IME composition: no rebuild (and therefore no interruption) while composing.
  const composingNode = getInput();
  composingNode.dispatchEvent(new window.CompositionEvent('compositionstart', { bubbles: true, data: '' }));
  composingNode.value = '浮誇冰';
  composingNode.dispatchEvent(new window.InputEvent('input', { bubbles: true, isComposing: true, data: '冰' }));
  assert.equal(document.activeElement, composingNode, 'same input node during composition');
  assert.ok(composingNode.isConnected, 'input not rebuilt mid-composition');
  assert.equal(composingNode.value, '浮誇冰');

  // compositionend triggers the deferred re-render; focus/caret restored on the new node.
  composingNode.dispatchEvent(new window.CompositionEvent('compositionend', { bubbles: true, data: '冰冷' }));
  input = getInput();
  assert.notEqual(input, composingNode, 're-render happens on compositionend');
  assert.equal(document.activeElement, input, 'focus restored after composition');
  assert.equal(input.value, '浮誇冰', 'composed value kept');

  // 3) panel rebuild from the refresh path (same save/restore mechanism as timers).
  input.focus();
  input.setSelectionRange(2, 2);
  window.__POE2_ARB_SUBTAB__('routes'); // forces a full renderArbitrage()
  input = getInput();
  assert.equal(document.activeElement, input, 'focus survives a full panel rebuild');
  assert.equal(input.value, '浮誇冰');
  assert.equal(input.selectionStart, 2, 'caret kept across rebuild');
  } finally {
    dom.window.close();
  }
  console.log('PASS arb_search_keeps_focus');
}

console.log('ALL PASS test_arbitrage_ui');
