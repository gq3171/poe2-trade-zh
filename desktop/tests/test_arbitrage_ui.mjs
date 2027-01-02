// Regression tests for desktop/web/assets/arbitrage.js, run against the real
// script inside a lightweight in-file DOM/event stub (pure Node.js, no external
// npm packages — see test_parser.mjs / test_tail_notes.mjs for the vm pattern).
//  - Bug 5: typing in the route-search box (or a timer refresh) rebuilds the whole
//    panel; focus + caret/selection must survive, and IME composition must not be
//    interrupted mid-way.
//  - Bug 6: clicking the arbitrage reminder bubble must actually switch to the
//    arbitrage panel (visible body + active mode tab) with subtab 'runs'.
//  - Mid-composition unmount: if the composing search input leaves the DOM without
//    a compositionend (mode switch or direct removal), the composition guard must
//    reset so the panel keeps re-rendering; a stale compositionend from the old
//    input must not disturb a new composition.
// Run: node desktop/tests/test_arbitrage_ui.mjs
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const ARB_JS = path.resolve(here, '..', 'web', 'assets', 'arbitrage.js');
const arbSrc = fs.readFileSync(ARB_JS, 'utf8');

// ---------------- minimal DOM / event stub ----------------
class StubEvent {
  constructor(type, opts = {}) {
    this.type = type;
    this.bubbles = !!opts.bubbles;
    this.isComposing = !!opts.isComposing;
    this.data = opts.data;
    this.target = null;
    this._stopped = false;
  }
  stopPropagation() { this._stopped = true; }
}
class StubInputEvent extends StubEvent {}
class StubCompositionEvent extends StubEvent {}

class StubTextNode {
  constructor(data) {
    this.nodeType = 3;
    this.data = String(data);
    this.parentNode = null;
  }
  get textContent() { return this.data; }
  set textContent(v) { this.data = String(v); }
}

function makeClassList(el) {
  const tokens = () => String(el._className || '').split(/\s+/).filter(Boolean);
  const save = (ts) => { el._className = ts.join(' '); };
  return {
    contains(c) { return tokens().includes(c); },
    add(...cs) { const ts = tokens(); for (const c of cs) if (!ts.includes(c)) ts.push(c); save(ts); },
    remove(...cs) { save(tokens().filter((t) => !cs.includes(t))); },
    toggle(c, force) {
      const ts = tokens();
      const has = ts.includes(c);
      const on = force === undefined ? !has : !!force;
      if (on && !has) { ts.push(c); save(ts); }
      else if (!on && has) { save(ts.filter((t) => t !== c)); }
      return on;
    },
  };
}

function matchesToken(node, token) {
  if (!node || node.nodeType !== 1) return false;
  const m = /^([a-zA-Z][\w-]*)?((?:[.#][\w-]+)*)$/.exec(token);
  if (!m) return false;
  if (m[1] && node.tagName !== m[1].toUpperCase()) return false;
  for (const part of (m[2].match(/[.#][\w-]+/g) || [])) {
    if (part[0] === '.') { if (!node.classList.contains(part.slice(1))) return false; }
    else if (node.id !== part.slice(1)) return false;
  }
  return true;
}

function matchesCompound(node, compound) {
  const tokens = compound.trim().split(/\s+/);
  if (!matchesToken(node, tokens[tokens.length - 1])) return false;
  let anc = node.parentNode;
  for (let i = tokens.length - 2; i >= 0; i--) {
    let found = false;
    while (anc) {
      if (matchesToken(anc, tokens[i])) { found = true; break; }
      anc = anc.parentNode;
    }
    if (!found) return false;
    anc = anc.parentNode;
  }
  return true;
}

function qsaCollect(root, selector) {
  const parts = String(selector).split(',').map((s) => s.trim()).filter(Boolean);
  const out = [];
  const walk = (el) => {
    for (const c of el.children) {
      if (parts.some((p) => matchesCompound(c, p))) out.push(c);
      walk(c);
    }
  };
  walk(root);
  return out;
}

class StubElement {
  constructor(doc, tag) {
    this.ownerDocument = doc;
    this.nodeType = 1;
    this.tagName = String(tag).toUpperCase();
    this.childNodes = [];
    this.children = [];
    this.parentNode = null;
    this.attributes = Object.create(null);
    this.listeners = Object.create(null);
    this.style = Object.create(null);
    this._className = '';
    this.value = '';
    this.checked = false;
    this.selected = false;
    this.placeholder = '';
    this.selectionStart = null;
    this.selectionEnd = null;
    this.selectionDirection = 'none';
  }
  get classList() { return this._classList || (this._classList = makeClassList(this)); }
  get className() { return this._className; }
  set className(v) { this._className = String(v == null ? '' : v); }
  get id() { return this.attributes.id || ''; }
  set id(v) {
    this.attributes.id = String(v);
    this.ownerDocument._registerId(this, String(v));
  }
  get parentElement() { return this.parentNode; }
  setAttribute(k, v) {
    this.attributes[k] = String(v);
    if (k === 'id') this.ownerDocument._registerId(this, String(v));
    else if (k === 'class') this.className = v;
  }
  getAttribute(k) {
    return Object.prototype.hasOwnProperty.call(this.attributes, k) ? this.attributes[k] : null;
  }
  get textContent() {
    let s = '';
    for (const c of this.childNodes) s += (c.nodeType === 3 ? c.data : c.textContent);
    return s;
  }
  set textContent(v) {
    for (const c of [...this.childNodes]) this.removeChild(c);
    if (v !== '' && v != null) this.appendChild(new StubTextNode(v));
  }
  set innerHTML(v) {
    if (v === '') for (const c of [...this.childNodes]) this.removeChild(c);
  }
  appendChild(child) {
    child.parentNode = this;
    this.childNodes.push(child);
    if (child.nodeType !== 3) this.children.push(child);
    return child;
  }
  removeChild(child) {
    const i = this.childNodes.indexOf(child);
    if (i >= 0) this.childNodes.splice(i, 1);
    const j = this.children.indexOf(child);
    if (j >= 0) this.children.splice(j, 1);
    child.parentNode = null;
    if (child.attributes && child.attributes.id) {
      const m = this.ownerDocument._ids;
      if (m.get(child.attributes.id) === child) m.delete(child.attributes.id);
    }
    return child;
  }
  replaceChildren(...nodes) {
    for (const c of [...this.childNodes]) this.removeChild(c);
    for (const n of nodes) this.appendChild(n);
  }
  get isConnected() {
    let n = this;
    while (n) { if (n.nodeType === 9) return true; n = n.parentNode; }
    return false;
  }
  contains(el) {
    let n = el;
    while (n) { if (n === this) return true; n = n.parentNode; }
    return false;
  }
  addEventListener(type, fn) { (this.listeners[type] || (this.listeners[type] = [])).push(fn); }
  dispatchEvent(ev) {
    ev.target = this;
    let node = this;
    while (node) {
      const onFn = node['on' + ev.type];
      if (typeof onFn === 'function') onFn.call(node, ev);
      const fns = node.listeners && node.listeners[ev.type];
      if (fns) for (const fn of fns.slice()) fn.call(node, ev);
      if (!ev.bubbles || ev._stopped) break;
      node = node.parentNode;
    }
    return true;
  }
  click() { return this.dispatchEvent(new StubEvent('click', { bubbles: true })); }
  focus() { this.ownerDocument.activeElement = this; }
  blur() {
    this.ownerDocument.activeElement = this.ownerDocument.body;
    return this.dispatchEvent(new StubEvent('blur', { bubbles: false }));
  }
  setSelectionRange(s, e, d) {
    this.selectionStart = s;
    this.selectionEnd = e == null ? s : e;
    this.selectionDirection = d || 'none';
  }
  querySelectorAll(selector) { return qsaCollect(this, selector); }
  querySelector(selector) { return this.querySelectorAll(selector)[0] || null; }
}

function makeDocument() {
  const docNode = { nodeType: 9, parentNode: null };
  const byId = new Map();
  const document = {
    nodeType: 9,
    readyState: 'complete', // arbitrage.js initialises immediately
    activeElement: null,
    _ids: byId,
    _registerId(el, id) { byId.set(id, el); },
    getElementById(id) { return byId.get(id) || null; },
    createElement(tag) { return new StubElement(this, tag); },
    createTextNode(t) { return new StubTextNode(t); },
    addEventListener() {},
    querySelector(sel) { return qsaCollect(this.body, sel)[0] || null; },
    querySelectorAll(sel) { return qsaCollect(this.body, sel); },
  };
  document.body = new StubElement(document, 'body');
  document.body.parentNode = docNode;
  return document;
}

function createWindow() {
  const document = makeDocument();
  // Page fixture, mirroring the original jsdom HTML.
  const body = document.body;
  const nav = document.createElement('nav');
  const tabs = [
    ['mode-tab-price', '價格'], ['mode-tab-bases', '基石'], ['mode-tab-tablet', '碑牌'],
    ['mode-tab-waystone', '換界石'], ['mode-tab-buy', '收購'], ['mode-tab-whisper', '密語'],
    ['mode-tab-arbitrage', '套利'],
  ];
  for (const [id, label] of tabs) {
    const b = document.createElement('button');
    b.id = id;
    b.textContent = label;
    nav.appendChild(b);
  }
  body.appendChild(nav);
  const priceTab = document.getElementById('mode-tab-price');
  priceTab.classList.add('active');
  priceTab.setAttribute('aria-selected', 'true');
  for (const id of ['main-body', 'bases-body', 'tablet-body', 'waystone-body', 'buy-body', 'whisper-body', 'arbitrage-body']) {
    const d = document.createElement('div');
    d.id = id;
    body.appendChild(d);
    if (id !== 'main-body') d.style.display = 'none';
  }

  // Timers live inside the sandbox so the Node process can exit cleanly.
  const timers = new Map();
  let timerSeq = 0;
  const ctx = {
    console,
    document,
    navigator: { clipboard: null },
    URLSearchParams,
    requestAnimationFrame: (fn) => { fn(0); return ++timerSeq; },
    setTimeout: (fn) => { const id = ++timerSeq; timers.set(id, fn); return id; },
    clearTimeout: (id) => { timers.delete(id); },
    setInterval: (fn) => { const id = ++timerSeq; timers.set(id, fn); return id; },
    clearInterval: (id) => { timers.delete(id); },
    addEventListener: () => {},
    removeEventListener: () => {},
    Event: StubEvent,
    InputEvent: StubInputEvent,
    CompositionEvent: StubCompositionEvent,
  };
  ctx.window = ctx;
  ctx.globalThis = ctx;
  vm.createContext(ctx);
  return { window: ctx, document, close: () => { timers.clear(); } };
}

// ---------------- fixtures ----------------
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
  const { window, document, close } = createWindow();
  window.fetch = makeFetch();
  vm.runInContext(arbSrc, window, { filename: 'arbitrage.js' });
  assert.ok(window.__POE2_SWITCH_MODE__, 'arbitrage.js should initialise');
  return { window, document, close };
}

const settle = () => new Promise((r) => setTimeout(r, 30));

// ---------------- Bug 6: reminder bubble click switches to the arbitrage panel ----------------
{
  const { window, document, close } = await boot();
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
    await settle();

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
    close();
  }
  console.log('PASS arb_toast_click_switches_mode');
}

// ---------------- Bug 5: search box keeps focus/caret across re-renders ----------------
{
  const { window, document, close } = await boot();
  try {
    window.__POE2_SWITCH_MODE__('arbitrage');
    await settle();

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
    close();
  }
  console.log('PASS arb_search_keeps_focus');
}

// ---------------- Mid-composition unmount: guard must not stick ----------------
{
  const { window, document, close } = await boot();
  try {
    window.__POE2_SWITCH_MODE__('arbitrage');
    await settle();

    const getInput = () => document.getElementById('arb-route-search');
    const cards = () => document.querySelector('#arbitrage-body .arb-card');

    // 1) composition interrupted by a mode switch (no compositionend is fired).
    let input = getInput();
    input.focus();
    input.dispatchEvent(new window.CompositionEvent('compositionstart', { bubbles: true, data: '' }));
    window.__POE2_SWITCH_MODE__('price');
    window.__POE2_SWITCH_MODE__('arbitrage');
    await settle();

    assert.ok(getInput(), 'search input re-rendered after mode switch');
    assert.ok(getInput().isConnected, 'search input is in the document');
    assert.ok(document.getElementById('arb-subtab-routes'), 'panel header/subtabs render normally');
    assert.ok(cards(), 'route list renders normally after mid-composition mode switch');

    // The fresh input still accepts typing, and a new composition works end-to-end.
    input = getInput();
    input.focus();
    input.value = '精髓';
    input.dispatchEvent(new window.InputEvent('input', { bubbles: true }));
    assert.equal(document.activeElement, getInput(), 'focus kept while typing after mode switch');
    const cur = getInput();
    assert.notEqual(cur, input, 'typing re-rendered the panel');
    cur.focus();
    cur.dispatchEvent(new window.CompositionEvent('compositionstart', { bubbles: true, data: '' }));
    cur.value = '精髓X';
    cur.dispatchEvent(new window.InputEvent('input', { bubbles: true, isComposing: true, data: 'X' }));
    assert.equal(document.activeElement, cur, 'same input node during composition');
    assert.ok(cur.isConnected, 'input not rebuilt mid-composition');
    cur.dispatchEvent(new window.CompositionEvent('compositionend', { bubbles: true, data: 'X' }));
    assert.notEqual(getInput(), cur, 're-render happens on compositionend');
    assert.equal(getInput().value, '精髓X', 'composed value kept');
    assert.equal(document.activeElement, getInput(), 'focus restored after composition');

    // 2) composing input removed from the DOM directly, without compositionend.
    let a = getInput();
    a.focus();
    a.dispatchEvent(new window.CompositionEvent('compositionstart', { bubbles: true, data: '' }));
    a.value = '浮誇'; // still matches the route filter so the list stays rendered
    a.dispatchEvent(new window.InputEvent('input', { bubbles: true, isComposing: true, data: '誇' }));
    assert.ok(a.parentNode, 'composing input has a parent before removal');
    a.parentNode.removeChild(a); // detached mid-composition, no compositionend
    assert.equal(a.isConnected, false, 'composing input is detached');

    window.__POE2_ARB_SUBTAB__('routes'); // any re-render must not be blocked
    const b = getInput();
    assert.ok(b && b !== a, 'fresh input rendered after removing the composing one');
    assert.ok(b.isConnected, 'fresh input is in the document');
    assert.ok(cards(), 'panel still renders normally after direct removal');

    // A stale compositionend from the removed input must not disturb a new composition.
    b.focus();
    b.dispatchEvent(new window.CompositionEvent('compositionstart', { bubbles: true, data: '' }));
    a.dispatchEvent(new window.CompositionEvent('compositionend', { bubbles: true, data: '冰' }));
    assert.equal(document.activeElement, b, 'stale compositionend ignored');
    assert.ok(b.isConnected && getInput() === b, 'current input untouched by the stale event');

    // The new input finishes its own composition normally.
    b.value = '浮誇冰2';
    b.dispatchEvent(new window.InputEvent('input', { bubbles: true, isComposing: true, data: '2' }));
    b.dispatchEvent(new window.CompositionEvent('compositionend', { bubbles: true, data: '2' }));
    const c = getInput();
    assert.ok(c && c !== b, 'compositionend on the current input re-renders the panel');
    assert.equal(c.value, '浮誇冰2', 'composed value kept');
    assert.equal(document.activeElement, c, 'focus restored after composition');

    // 3) blur also clears a stuck guard (compositionend never arrives).
    let d = getInput();
    d.focus();
    d.dispatchEvent(new window.CompositionEvent('compositionstart', { bubbles: true, data: '' }));
    d.blur();
    window.__POE2_ARB_SUBTAB__('routes');
    assert.ok(getInput() && getInput() !== d, 'panel re-renders after blur cleared the guard');
    assert.ok(document.getElementById('arb-subtab-routes'), 'panel renders normally after blur reset');
  } finally {
    close();
  }
  console.log('PASS arb_search_composition_unmounted');
}

console.log('ALL PASS test_arbitrage_ui');