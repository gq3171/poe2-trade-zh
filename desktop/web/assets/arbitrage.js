(() => {
  'use strict';

  const CURRENCY_TW = { exalted: '崇高石', chaos: '混沌石', divine: '神聖石' };
  const CURRENCY_SHORT = { exalted: '崇高', chaos: '混沌', divine: '神聖' };
  const ARB_WATCH_MIN_MINUTES = 5;
  const ARB_WATCH_DEFAULT_MINUTES = 10;
  const ARB_UI_POLL_MS = 60 * 1000;

  const arbState = {
    mode: 'price', // 'price' | 'arbitrage' | 'bases' | 'tablet' | 'waystone' | 'buy' | 'whisper'
    subtab: 'routes', // 'routes' | 'calc' | 'radar' | 'ledger' | 'runs'
    loading: false,
    error: null,
    snapshot: null,
    routeFilter: 'all',
    routeSearch: '',
    includeManual: false,
    radarCategory: 'all',
    radarSort: 'change', // 'change' | 'volume'
    radarExplain: {}, // key -> { loading, error, result }
    reco: { token: 0, loading: false, error: null, data: null },
    runs: { loaded: false, loading: false, error: null, confirming: false, items: [], reminders: [] },
    watchMinutes: 10,
    refreshTimer: 0,
    pollTimer: 0,
    scanOpen: false,
    capital: { exalted: '', chaos: '', divine: '', loaded: false, tried: false, saving: false, timer: 0 },
    kline: {
      open: false,
      loading: false,
      error: null,
      itemId: '',
      itemNameTw: '',
      quote: 'exalted',
      tf: '1h',
      showMA: true,
      paletteKey: (typeof window.PoE2KlineGetPalette === 'function' ? window.PoE2KlineGetPalette() : 'green-up'),
      data: null,
      hoverCandle: null,
      hoverPrev: null,
      sourceRoute: null,
    },
    calc: {
      itemNameTw: '浮誇精髓',
      buyCurrency: 'exalted',
      sellCurrency: 'chaos',
      buyRate: 162.9,
      sellRate: 15.6,
      budget: 1200,
      quantity: 0,
      includeReturn: false,
      busy: false,
      error: null,
      result: null,
    },
    ledger: {
      loaded: false,
      loading: false,
      error: null,
      summary: {
        totalTrades: 0,
        todayTrades: 0,
        todayProfitExalted: 0,
        todayProfitDivine: 0,
        totalProfitExalted: 0,
        totalProfitDivine: 0,
        totalGoldSpent: 0,
        avgProfitPer1kGold: 0,
      },
      entries: [],
      form: {
        itemNameTw: '',
        buyCurrency: 'exalted',
        buyAmount: '',
        sellCurrency: 'chaos',
        sellAmount: '',
        quantity: '1',
        goldSpent: '',
        profitExalted: '',
        note: '',
      },
    },
  };

  // True while the route-search input is mid IME composition; re-renders wait
  // for compositionend so the input method is not interrupted (see renderScanList).
  // arbSearchComposingEl remembers that input: if it leaves the DOM without a
  // compositionend (mode switch, panel replacement), the guard is stale and
  // must not block re-renders forever.
  let arbSearchComposing = false;
  let arbSearchComposingEl = null;

  function resetArbSearchComposition() {
    arbSearchComposing = false;
    arbSearchComposingEl = null;
  }

  function looksLikeInternalItemId(s) {
    const t = String(s || '').trim();
    if (!t) return false;
    if (t.includes('Metadata/')) return true;
    if (/[\s\u3000]/.test(t)) return false;
    if (/[^\x00-\x7F]/.test(t)) return false;
    if (/^[a-z0-9]+(?:-[a-z0-9]+)+$/.test(t)) return true;
    return /[a-z][A-Z]/.test(t) && /^[A-Za-z0-9]+$/.test(t);
  }

  function displayItemNameTw(item) {
    const tw = item && item.itemNameTw;
    if (tw && !looksLikeInternalItemId(tw) && /[\u4e00-\u9fff]/.test(String(tw))) return tw;
    return '未知物品';
  }

  function h(tag, attrs, ...children) {
    const el = document.createElement(tag);
    if (attrs) {
      for (const [k, v] of Object.entries(attrs)) {
        if (v === null || v === undefined || v === false) continue;
        if (k === 'className') el.className = v;
        else if (k === 'textContent') el.textContent = v;
        else if (k === 'checked') el.checked = !!v;
        else if (k === 'value') el.value = v;
        else if (k === 'selected') el.selected = !!v;
        else if (k.startsWith('on') && typeof v === 'function') {
          el.addEventListener(k.slice(2).toLowerCase(), v);
        } else {
          el.setAttribute(k, String(v));
        }
      }
    }
    for (const c of children.flat()) {
      if (c === null || c === undefined || c === false) continue;
      if (typeof c === 'string' || typeof c === 'number') {
        el.appendChild(document.createTextNode(String(c)));
      } else {
        el.appendChild(c);
      }
    }
    return el;
  }

  function currentLeague() {
    if (typeof window.__POE2_GET_LEAGUE__ === 'function') {
      return window.__POE2_GET_LEAGUE__() || 'Conquerors of Wraeclast';
    }
    return 'Conquerors of Wraeclast';
  }

  function fmtNum(n, digits = 1) {
    const v = Number(n || 0);
    if (!Number.isFinite(v)) return '0';
    return v.toLocaleString('zh-Hant', { maximumFractionDigits: digits, minimumFractionDigits: 0 });
  }

  function fmtSignedPct(n) {
    const v = Number(n || 0);
    return (v >= 0 ? '+' : '') + v.toFixed(1) + '%';
  }

  function fmtTimeShort(iso) {
    if (!iso) return '';
    try {
      const d = new Date(iso);
      if (Number.isNaN(d.getTime())) return iso;
      return d.toLocaleTimeString('zh-Hant', { hour: '2-digit', minute: '2-digit', hour12: false });
    } catch (_) {
      return iso;
    }
  }

  const MODE_TAB = {
    price: { tab: 'mode-tab-price', body: 'main-body' },
    bases: { tab: 'mode-tab-bases', body: 'bases-body' },
    tablet: { tab: 'mode-tab-tablet', body: 'tablet-body' },
    waystone: { tab: 'mode-tab-waystone', body: 'waystone-body' },
    buy: { tab: 'mode-tab-buy', body: 'buy-body' },
    whisper: { tab: 'mode-tab-whisper', body: 'whisper-body' },
    arbitrage: { tab: 'mode-tab-arbitrage', body: 'arbitrage-body' },
  };

  function switchMode(mode) {
    if (!MODE_TAB[mode]) mode = 'price';
    arbState.mode = mode;
    if (mode !== 'arbitrage') resetArbSearchComposition(); // leaving the panel ends any composition
    const arbBody = document.getElementById('arbitrage-body');
    Object.keys(MODE_TAB).forEach((key) => {
      const spec = MODE_TAB[key];
      const body = document.getElementById(spec.body);
      const tab = document.getElementById(spec.tab);
      const on = arbState.mode === key;
      if (body) body.style.display = on ? '' : 'none';
      if (tab) {
        tab.classList.toggle('active', on);
        tab.setAttribute('aria-selected', String(on));
      }
    });

    if (arbState.mode !== 'arbitrage' && arbState.kline) {
      arbState.kline.open = false;
      activeKlineChart = null;
      if (arbBody) arbBody.replaceChildren();
    }

    if (arbState.mode === 'arbitrage') {
      renderArbitrage();
      if (!arbState.snapshot && !arbState.loading) {
        loadSnapshot(false);
      }
      if (!arbState.ledger.loaded && !arbState.ledger.loading) {
        loadLedger();
      }
      if (!arbState.runs.loaded && !arbState.runs.loading) {
        loadRuns();
      }
      ensureAutoRefresh();
    }
    if (arbState.mode === 'bases' && typeof window.__POE2_RENDER_BASES__ === 'function') {
      window.__POE2_RENDER_BASES__();
    }
    if (arbState.mode === 'tablet' && typeof window.__POE2_RENDER_TABLET__ === 'function') {
      window.__POE2_RENDER_TABLET__();
    }
    if (arbState.mode === 'waystone' && typeof window.__POE2_RENDER_WAYSTONE__ === 'function') {
      window.__POE2_RENDER_WAYSTONE__();
    }
    if (arbState.mode === 'buy' && typeof window.__POE2_RENDER_BUY__ === 'function') {
      window.__POE2_RENDER_BUY__();
    }
    if (arbState.mode === 'whisper' && typeof window.__POE2_RENDER_WHISPER__ === 'function') {
      window.__POE2_RENDER_WHISPER__();
    }
  }

  function applySnapshotPayload(data) {
    arbState.snapshot = data;
    arbState.reco.data = data.recommendation || null;
    arbState.reco.error = null;
    if (Array.isArray(data.runs)) {
      arbState.runs.items = data.runs;
      arbState.runs.loaded = true;
    }
    applyRunReminders(Array.isArray(data.runReminders) ? data.runReminders : []);
    if (data.watchIntervalMinutes) {
      applyArbWatchMinutes(data.watchIntervalMinutes, false);
    }
    const decided = routeForDecision(arbState.reco.data, data.routes);
    if (!arbState.calc.result && decided) {
      fillCalcFromRoute(decided, false);
    }
  }

  async function loadSnapshot(forceRefresh, opts) {
    const quiet = !!(opts && opts.quiet) && !!arbState.snapshot;
    if (!quiet) {
      arbState.loading = true;
      arbState.error = null;
      renderArbitrage();
    }
    try {
      const qs = new URLSearchParams({ league: currentLeague() });
      if (forceRefresh) qs.set('refresh', '1');
      const resp = await fetch('/api/arbitrage/snapshot?' + qs.toString(), { cache: 'no-store' });
      const data = await resp.json();
      if (!resp.ok || !data.ok) {
        throw new Error(data.error || ('HTTP ' + resp.status));
      }
      applySnapshotPayload(data);
      refreshRecommendation();
    } catch (err) {
      arbState.error = err.message || '載入通貨套利行情失敗';
    } finally {
      arbState.loading = false;
      renderArbitrage();
    }
  }

  function clampWatchMinutes(n) {
    const v = parseInt(n, 10);
    if (!Number.isFinite(v) || v <= 0) return ARB_WATCH_DEFAULT_MINUTES;
    if (v < ARB_WATCH_MIN_MINUTES) return ARB_WATCH_MIN_MINUTES;
    return v;
  }

  function arbWatchMs() {
    return clampWatchMinutes(arbState.watchMinutes) * 60 * 1000;
  }

  function applyArbWatchMinutes(mins, restart) {
    const n = clampWatchMinutes(mins);
    const changed = n !== clampWatchMinutes(arbState.watchMinutes);
    arbState.watchMinutes = n;
    if (!arbState.refreshTimer) return;
    if (!changed && !restart) return;
    clearInterval(arbState.refreshTimer);
    arbState.refreshTimer = 0;
    ensureAutoRefresh();
  }

  function ensureAutoRefresh() {
    if (!arbState.refreshTimer) {
      arbState.refreshTimer = setInterval(() => {
        if (arbState.loading) return;
        loadSnapshot(true, { quiet: true });
      }, arbWatchMs());
    }
    if (!arbState.pollTimer) {
      arbState.pollTimer = setInterval(() => {
        if (arbState.loading) return;
        loadSnapshot(false, { quiet: true });
        if (hasOpenRun()) loadRuns(true);
      }, ARB_UI_POLL_MS);
    }
  }

  window.__POE2_SET_ARB_WATCH_MINUTES__ = function (mins) {
    applyArbWatchMinutes(mins, true);
  };

  function routeForDecision(reco, routes) {
    const list = Array.isArray(routes) ? routes : ((arbState.snapshot && arbState.snapshot.routes) || []);
    if (reco && reco.routeId) {
      const hit = list.find((r) => r.id === reco.routeId);
      if (hit) return hit;
    }
    return list.length ? list[0] : null;
  }

  function currentDecision() {
    return (arbState.reco && arbState.reco.data) || (arbState.snapshot && arbState.snapshot.recommendation) || null;
  }

  function openRuns() {
    return (arbState.runs.items || []).filter((r) => r && r.status === 'open');
  }

  function hasOpenRun() {
    return openRuns().length > 0;
  }

  function runForDecision(reco) {
    const list = openRuns();
    if (!reco) return list[0] || null;
    return list.find((r) => (reco.routeId && r.routeId === reco.routeId) ||
      (r.itemNameTw && reco.itemNameTw && r.itemNameTw === reco.itemNameTw && r.buyCurrency === reco.buyCurrency && r.sellCurrency === reco.sellCurrency)) || null;
  }

  function originalContinueKey(run) {
    if (!run) return '';
    return 'continue|' + (run.buyRatio || '') + '|' + (run.sellRatio || '') + '|' + Number(run.suggestedQty || 0);
  }

  // First unchanged 繼續 after confirm stays silent. 繼續 with new ratios,
  // quantity, or steps is still a recorded-plan reminder and must be shown.
  function reminderIsMaterial(rem, run) {
    if (!rem || !rem.action) return false;
    if (rem.action !== 'continue') return true;
    const key = rem.key || ('continue|' + (rem.buyRatio || '') + '|' + (rem.sellRatio || '') + '|' + Number(rem.suggestedQty || 0));
    if (run && key === originalContinueKey(run)) return false;
    return true;
  }

  function collectMaterialReminders(list) {
    const runs = arbState.runs.items || [];
    const byId = {};
    runs.forEach((run) => { if (run && run.id) byId[run.id] = run; });
    const out = [];
    const seen = {};
    function push(rem) {
      if (!rem || !rem.action) return;
      const run = byId[rem.runId];
      if (!reminderIsMaterial(rem, run)) return;
      const k = rem.key || rem.runId || '';
      if (!k || seen[k]) return;
      seen[k] = true;
      out.push(rem);
    }
    if (Array.isArray(list)) list.forEach(push);
    runs.forEach((run) => {
      if (run && run.status === 'open' && run.lastReminder) push(run.lastReminder);
    });
    return out;
  }

  function applyRunReminders(list) {
    const next = collectMaterialReminders(list);
    const prevKey = (arbState.runs.reminders || []).map((r) => r.key || r.runId).join('|');
    const nextKey = next.map((r) => r.key || r.runId).join('|');
    arbState.runs.reminders = next;
    if (next.length && nextKey !== prevKey) {
      const rem = next[0];
      const toastBits = [rem.balloonTitle || rem.titleTw || '套利紀錄提醒', rem.changedTw, rem.summaryTw || rem.balloonBody].filter(Boolean);
      showArbToast(toastBits.join('\n'), rem);
    }
  }

  function showArbToast(text, rem) {
    let el = document.getElementById('overlay-toast');
    if (!el) {
      el = document.createElement('div');
      el.id = 'overlay-toast';
      document.body.appendChild(el);
    }
    el.className = 'overlay-toast arb-corner-bubble';
    el.textContent = text;
    el.style.display = 'block';
    el.onclick = () => {
      el.style.display = 'none';
      if (rem) applyRunReminders([rem].concat(arbState.runs.reminders || []));
      arbState.subtab = 'runs';
      switchMode('arbitrage');
    };
    clearTimeout(el._arbToastTimer);
    const urgent = rem && (rem.action === 'sell' || rem.action === 'stop' || rem.action === 'wait');
    if (!urgent) {
      el._arbToastTimer = setTimeout(() => { el.style.display = 'none'; }, 12000);
    }
  }

  async function loadRuns(quiet) {
    if (arbState.runs.loading) return;
    arbState.runs.loading = true;
    if (!quiet) arbState.runs.error = null;
    try {
      const qs = new URLSearchParams({ league: currentLeague() });
      const resp = await fetch('/api/arbitrage/runs?' + qs.toString(), { cache: 'no-store' });
      const data = await resp.json();
      if (!resp.ok || !data.ok) throw new Error((data.error && data.error.message) || data.error || ('HTTP ' + resp.status));
      arbState.runs.items = Array.isArray(data.runs) ? data.runs : [];
      arbState.runs.loaded = true;
      if (Array.isArray(data.reminders)) applyRunReminders(data.reminders);
    } catch (err) {
      arbState.runs.error = err.message || '讀取執行紀錄失敗';
    } finally {
      arbState.runs.loading = false;
      if (!quiet) renderArbitrage();
    }
  }

  async function confirmDecision(reco) {
    if (!reco || arbState.runs.confirming) return;
    arbState.runs.confirming = true;
    arbState.runs.error = null;
    renderArbitrage();
    try {
      const resp = await fetch('/api/arbitrage/runs?league=' + encodeURIComponent(currentLeague()), {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          league: currentLeague(),
          recommendation: reco,
          routes: (arbState.snapshot && arbState.snapshot.routes) ? arbState.snapshot.routes.slice(0, 8) : [],
        }),
      });
      const data = await resp.json();
      if (!resp.ok || !data.ok) throw new Error((data.error && data.error.message) || data.error || ('HTTP ' + resp.status));
      if (Array.isArray(data.runs)) arbState.runs.items = data.runs;
      else if (data.run) {
        const rest = (arbState.runs.items || []).filter((r) => r.id !== data.run.id);
        arbState.runs.items = [data.run].concat(rest);
      }
      arbState.runs.loaded = true;
      arbState.subtab = 'runs';
      showArbToast('已記錄這筆執行流程。行情變了會盯著這筆提醒你。');
    } catch (err) {
      arbState.runs.error = err.message || '記錄執行流程失敗';
    } finally {
      arbState.runs.confirming = false;
      renderArbitrage();
    }
  }

  async function setRunStatus(id, status) {
    try {
      const qs = new URLSearchParams({ id, status, league: currentLeague() });
      const resp = await fetch('/api/arbitrage/runs?' + qs.toString(), {
        method: 'PATCH',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({}),
      });
      const data = await resp.json();
      if (!resp.ok || !data.ok) throw new Error((data.error && data.error.message) || data.error || ('HTTP ' + resp.status));
      if (Array.isArray(data.runs)) arbState.runs.items = data.runs;
      arbState.runs.reminders = (arbState.runs.reminders || []).filter((r) => r.runId !== id);
    } catch (err) {
      arbState.runs.error = err.message || '更新執行紀錄失敗';
    }
    renderArbitrage();
  }

  async function refreshRecommendation() {
    const snap = arbState.snapshot;
    if (!snap) return;
    const token = ++arbState.reco.token;
    arbState.reco.loading = true;
    renderArbitrage();
    try {
      const payload = {
        league: currentLeague(),
        recommendation: snap.recommendation || null,
        routes: Array.isArray(snap.routes) ? snap.routes.slice(0, 8) : [],
      };
      const resp = await fetch('/api/arbitrage/recommend', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      });
      const data = await resp.json();
      if (token !== arbState.reco.token) return;
      if (!resp.ok || !data.ok) {
        throw new Error((data.error && data.error.message) || data.error || ('HTTP ' + resp.status));
      }
      if (data.recommendation) arbState.reco.data = data.recommendation;
      arbState.reco.error = data.aiError || null;
    } catch (err) {
      if (token !== arbState.reco.token) return;
      if (!arbState.reco.data && snap.recommendation) arbState.reco.data = snap.recommendation;
      arbState.reco.error = err.message || null;
    } finally {
      if (token === arbState.reco.token) {
        arbState.reco.loading = false;
        renderArbitrage();
      }
    }
  }

  async function runCalc() {
    const c = arbState.calc;
    c.busy = true;
    c.error = null;
    renderArbitrage();
    try {
      const rates = (arbState.snapshot && arbState.snapshot.rates) || {};
      const payload = {
        itemNameTw: c.itemNameTw,
        buyCurrency: c.buyCurrency,
        sellCurrency: c.sellCurrency,
        buyRate: Number(c.buyRate),
        sellRate: Number(c.sellRate),
        budget: Number(c.budget) || 0,
        quantity: Number(c.quantity) || 0,
        includeReturn: !!c.includeReturn,
        divineToExalted: rates.divineToExalted || 370,
        chaosToExalted: rates.chaosToExalted || 16,
      };
      const resp = await fetch('/api/arbitrage/calc', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      });
      const data = await resp.json();
      if (!resp.ok || !data.ok) {
        throw new Error(data.error || ('HTTP ' + resp.status));
      }
      c.result = data;
    } catch (err) {
      c.error = err.message || '計算失敗';
    } finally {
      c.busy = false;
      renderArbitrage();
    }
  }

  function fillCalcFromRoute(route, switchToCalc) {
    arbState.calc.itemNameTw = displayItemNameTw(route);
    arbState.calc.buyCurrency = route.buyCurrency || 'exalted';
    arbState.calc.sellCurrency = route.sellCurrency || 'chaos';
    arbState.calc.buyRate = route.buyLeg ? route.buyLeg.vwap : 0;
    arbState.calc.sellRate = route.sellLeg ? route.sellLeg.vwap : 0;
    arbState.calc.quantity = route.suggestedQty || 1;
    arbState.calc.budget = Math.round(route.sampleBuyExalted || 1200);
    if (switchToCalc) {
      arbState.subtab = 'calc';
    }
    runCalc();
  }

  function fillLedgerFromRoute(route) {
    const f = arbState.ledger.form;
    f.itemNameTw = displayItemNameTw(route);
    f.buyCurrency = route.buyCurrency || 'exalted';
    f.buyAmount = String(Math.round(route.sampleBuyExalted || 0));
    f.sellCurrency = route.sellCurrency || 'chaos';
    f.sellAmount = String(Math.round(route.sampleSellProceeds || 0));
    f.quantity = String(route.suggestedQty || 1);
    f.goldSpent = String(route.goldCostSellLeg || 0);
    f.profitExalted = String(Math.round(route.netProfitExalted || 0));
    f.note = route.routeLabelTw || '';
    arbState.subtab = 'ledger';
    renderArbitrage();
  }

  async function loadLedger() {
    arbState.ledger.loading = true;
    arbState.ledger.error = null;
    try {
      const qs = new URLSearchParams({ league: currentLeague() });
      const resp = await fetch('/api/arbitrage/ledger?' + qs.toString(), { cache: 'no-store' });
      const data = await resp.json();
      if (!resp.ok || !data.ok) throw new Error(data.error || ('HTTP ' + resp.status));
      arbState.ledger.summary = data.summary || arbState.ledger.summary;
      arbState.ledger.entries = Array.isArray(data.entries) ? data.entries : [];
      arbState.ledger.loaded = true;
    } catch (err) {
      arbState.ledger.error = err.message || '讀取倒貨帳本失敗';
    } finally {
      arbState.ledger.loading = false;
      renderArbitrage();
    }
  }

  async function submitLedgerForm() {
    const f = arbState.ledger.form;
    if (!String(f.itemNameTw || '').trim()) {
      arbState.ledger.error = '請輸入物品名稱';
      renderArbitrage();
      return;
    }
    arbState.ledger.error = null;
    const rates = (arbState.snapshot && arbState.snapshot.rates) || {};
    const d2e = rates.divineToExalted || 370;
    const profitEx = Number(f.profitExalted) || 0;
    const payload = {
      league: currentLeague(),
      itemNameTw: String(f.itemNameTw).trim(),
      buyCurrency: f.buyCurrency,
      buyAmount: Number(f.buyAmount) || 0,
      sellCurrency: f.sellCurrency,
      sellAmount: Number(f.sellAmount) || 0,
      quantity: Math.max(1, parseInt(f.quantity, 10) || 1),
      goldSpent: Math.max(0, parseInt(f.goldSpent, 10) || 0),
      profitExalted: profitEx,
      profitDivine: d2e > 0 ? Math.round((profitEx / d2e) * 1000) / 1000 : 0,
      note: String(f.note || '').trim(),
    };
    try {
      const resp = await fetch('/api/arbitrage/ledger?league=' + encodeURIComponent(currentLeague()), {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      });
      const data = await resp.json();
      if (!resp.ok || !data.ok) throw new Error(data.error || ('HTTP ' + resp.status));
      arbState.ledger.summary = data.summary || arbState.ledger.summary;
      arbState.ledger.entries = Array.isArray(data.entries) ? data.entries : [];
      f.itemNameTw = '';
      f.buyAmount = '';
      f.sellAmount = '';
      f.goldSpent = '';
      f.profitExalted = '';
      f.note = '';
    } catch (err) {
      arbState.ledger.error = err.message || '新增紀錄失敗';
    }
    renderArbitrage();
  }

  async function deleteLedgerEntry(id) {
    try {
      const qs = new URLSearchParams({ id, league: currentLeague() });
      const resp = await fetch('/api/arbitrage/ledger?' + qs.toString(), {
        method: 'DELETE',
        headers: { 'Content-Type': 'application/json' },
      });
      const data = await resp.json();
      if (!resp.ok || !data.ok) throw new Error(data.error || ('HTTP ' + resp.status));
      arbState.ledger.summary = data.summary || arbState.ledger.summary;
      arbState.ledger.entries = Array.isArray(data.entries) ? data.entries : [];
    } catch (err) {
      arbState.ledger.error = err.message || '刪除紀錄失敗';
    }
    renderArbitrage();
  }

  async function clearLedger() {
    if (!window.confirm('確定要清空本賽季所有倒貨帳本紀錄嗎？')) return;
    try {
      const qs = new URLSearchParams({ clear: '1', league: currentLeague() });
      const resp = await fetch('/api/arbitrage/ledger?' + qs.toString(), {
        method: 'DELETE',
        headers: { 'Content-Type': 'application/json' },
      });
      const data = await resp.json();
      if (!resp.ok || !data.ok) throw new Error(data.error || ('HTTP ' + resp.status));
      arbState.ledger.summary = data.summary || arbState.ledger.summary;
      arbState.ledger.entries = [];
    } catch (err) {
      arbState.ledger.error = err.message || '清空帳本失敗';
    }
    renderArbitrage();
  }

  let activeKlineChart = null;
  let klineResizeObs = null;

  function destroyKlineChart() {
    if (activeKlineChart) {
      try {
        if (typeof activeKlineChart.destroy === 'function') activeKlineChart.destroy();
      } catch (_) {}
      activeKlineChart = null;
    }
    window.__POE2_KLINE_CHART__ = null;
    if (klineResizeObs) {
      klineResizeObs.disconnect();
      klineResizeObs = null;
    }
  }

  async function openKline({ itemId, itemNameTw, quote, tf, sourceRoute }) {
    const k = arbState.kline;
    k.open = true;
    k.loading = true;
    k.error = null;
    if (itemId) k.itemId = itemId;
    if (itemNameTw) k.itemNameTw = itemNameTw;
    if (quote) k.quote = quote;
    if (tf) k.tf = tf;
    if (sourceRoute !== undefined) k.sourceRoute = sourceRoute;
    k.hoverCandle = null;
    k.hoverPrev = null;
    renderArbitrage();

    try {
      const qs = new URLSearchParams({
        league: currentLeague(),
        item: k.itemId,
        quote: k.quote,
        tf: k.tf,
      });
      const resp = await fetch('/api/arbitrage/kline?' + qs.toString(), { cache: 'no-store' });
      const data = await resp.json();
      if (!resp.ok || !data.ok) throw new Error(data.error || ('HTTP ' + resp.status));
      k.data = data;
      k.quote = data.quote || k.quote;
      k.tf = data.timeframe || k.tf;
      if (data.item_name_zh) k.itemNameTw = data.item_name_zh;
    } catch (err) {
      k.error = err.message || '載入 K 線失敗';
    } finally {
      k.loading = false;
      renderArbitrage();
    }
  }

  function closeKline() {
    arbState.kline.open = false;
    destroyKlineChart();
    renderArbitrage();
  }

  function updateKlineHud(hudEl, candle, prevCandle) {
    if (!hudEl) return;
    const k = arbState.kline;
    const candles = (k.data && Array.isArray(k.data.candles)) ? k.data.candles : [];
    const bar = candle || (candles.length ? candles[candles.length - 1] : null);
    if (!bar) {
      hudEl.textContent = '尚無 K 線數據';
      return;
    }
    const base = (prevCandle && prevCandle.close > 0) ? prevCandle.close : bar.open;
    const chg = base > 0 ? ((bar.close - base) / base) * 100 : 0;
    const isUp = bar.close >= bar.open;
    const upDownClass = k.paletteKey === 'red-up' ? (isUp ? 'down' : 'up') : (isUp ? 'up' : 'down');

    hudEl.innerHTML = '';
    const mk = (lbl, val, cls) => h('span', { className: 'kline-hud-item' }, lbl + ' ', h('b', cls ? { className: cls } : null, val));
    hudEl.appendChild(mk('時間', bar.time_label || '-'));
    hudEl.appendChild(mk('開', fmtNum(bar.open, 3)));
    hudEl.appendChild(mk('高', fmtNum(bar.high, 3)));
    hudEl.appendChild(mk('低', fmtNum(bar.low, 3)));
    hudEl.appendChild(mk('收', fmtNum(bar.close, 3), upDownClass));
    hudEl.appendChild(mk('漲跌', fmtSignedPct(chg), upDownClass));
    hudEl.appendChild(mk('量', fmtNum(bar.volume, 0)));
    if (bar.stock > 0) {
      hudEl.appendChild(mk('庫存', fmtNum(bar.stock, 0)));
    }
  }

  function renderKlineTerminal() {
    const k = arbState.kline;
    if (!k.open) return null;
    const d = k.data;
    const avail = (d && Array.isArray(d.available_quotes)) ? d.available_quotes : ['exalted', 'chaos', 'divine'];
    const chgPct = d ? Number(d.change_pct || 0) : 0;
    const isUp = chgPct >= 0;
    const dirCls = k.paletteKey === 'red-up' ? (isUp ? 'down' : 'up') : (isUp ? 'up' : 'down');
    const qShort = CURRENCY_SHORT[k.quote] || k.quote;

    const hudEl = h('div', { className: 'kline-hud', id: 'kline-hud' });
    updateKlineHud(hudEl, k.hoverCandle, k.hoverPrev);

    const canvasEl = h('canvas', { className: 'kline-canvas', id: 'kline-canvas' });
    const canvasWrap = h('div', { className: 'kline-canvas-wrap' }, canvasEl);

    const quotes = [
      { id: 'exalted', label: '對崇高' },
      { id: 'chaos', label: '對混沌' },
      { id: 'divine', label: '對神聖' },
    ];

    const panel = h('div', { className: 'kline-terminal', id: 'kline-terminal' },
      h('div', { className: 'kline-topbar' },
        h('div', { className: 'kline-head-left' },
          h('span', { className: 'kline-pair-title' }, '📊 ' + displayItemNameTw({ itemNameTw: k.itemNameTw }) + ' / ' + (CURRENCY_TW[k.quote] || k.quote)),
          d ? h('span', { className: 'kline-last-price ' + dirCls }, fmtNum(d.last_price, 3)) : null,
          d ? h('span', { className: 'arb-badge ' + (isUp ? 'good' : 'risk') }, fmtSignedPct(chgPct)) : null,
          d ? h('div', { className: 'kline-kpi-strip' },
            h('span', null, '24H高 ', h('b', null, fmtNum(d.high_24h, 3))),
            h('span', null, '24H低 ', h('b', null, fmtNum(d.low_24h, 3))),
            h('span', null, '量 ', h('b', null, fmtNum(d.volume_24h, 0))),
          ) : null,
        ),
        h('div', { className: 'kline-ctrl-group' },
          k.sourceRoute ? h('button', {
            className: 'kline-chip',
            type: 'button',
            onClick: () => fillCalcFromRoute(k.sourceRoute, true),
          }, '🧮 帶入計算器') : null,
          h('button', {
            className: 'kline-chip',
            type: 'button',
            title: '關閉 K 線終端',
            onClick: () => closeKline(),
          }, '✕ 關閉'),
        ),
      ),
      h('div', { className: 'kline-toolbar' },
        h('div', { className: 'kline-ctrl-group' },
          quotes.map((q) => h('button', {
            className: 'kline-chip' + (k.quote === q.id ? ' active' : ''),
            type: 'button',
            disabled: d && avail.length > 0 && !avail.includes(q.id),
            onClick: () => openKline({ quote: q.id }),
          }, q.label)),
          h('button', {
            className: 'kline-chip' + (k.tf === '1h' ? ' active' : ''),
            type: 'button',
            onClick: () => openKline({ tf: '1h' }),
          }, '24H 小時線'),
          h('button', {
            className: 'kline-chip' + (k.tf === '1d' ? ' active' : ''),
            type: 'button',
            onClick: () => openKline({ tf: '1d' }),
          }, '7D 日線'),
        ),
        h('div', { className: 'kline-ctrl-group' },
          h('button', {
            className: 'kline-chip' + (k.showMA ? ' active' : ''),
            type: 'button',
            onClick: () => {
              k.showMA = !k.showMA;
              if (activeKlineChart) activeKlineChart.setOptions({ showMA: k.showMA });
              renderArbitrage();
            },
          }, 'MA 均線'),
          h('button', {
            className: 'kline-chip',
            type: 'button',
            title: '切換綠漲紅跌 / 紅漲綠跌',
            onClick: () => {
              k.paletteKey = k.paletteKey === 'green-up' ? 'red-up' : 'green-up';
              if (activeKlineChart) activeKlineChart.setOptions({ paletteKey: k.paletteKey });
              renderArbitrage();
            },
          }, k.paletteKey === 'green-up' ? '🟢 綠漲紅跌' : '🔴 紅漲綠跌'),
        ),
      ),
      hudEl,
      k.loading
        ? h('div', { className: 'arb-empty', style: 'border:none;border-radius:0;' }, '⏳ 正在載入 ' + displayItemNameTw({ itemNameTw: k.itemNameTw }) + '（對' + qShort + '）K 線資料…')
        : (k.error
          ? h('div', { className: 'arb-empty', style: 'border:none;border-radius:0;' }, '❌ ' + k.error)
          : canvasWrap),
      h('div', { className: 'kline-footer' },
        h('span', null, 'ℹ️ ' + ((d && d.disclaimer) || '小時級成交區間（非逐筆盤口）')),
        h('span', null, '滑鼠懸停檢視十字準星 · 滾輪縮放 · 拖曳平移'),
      ),
    );

    if (!k.loading && !k.error && d && typeof window.PoE2KlineChart === 'function') {
      requestAnimationFrame(() => {
        destroyKlineChart();
        const cv = document.getElementById('kline-canvas');
        const hd = document.getElementById('kline-hud');
        if (!cv) return;
        const chart = new window.PoE2KlineChart(cv, {
          showMA: k.showMA,
          paletteKey: k.paletteKey,
          onHover: (bar, prev) => {
            k.hoverCandle = bar;
            k.hoverPrev = prev;
            updateKlineHud(hd, bar, prev);
          },
        });
        chart.setData(d.candles || [], d.timeframe || k.tf);
        activeKlineChart = chart;
        window.__POE2_KLINE_CHART__ = chart;
        if (klineResizeObs) klineResizeObs.disconnect();
        if (typeof ResizeObserver === 'function' && cv.parentElement) {
          klineResizeObs = new ResizeObserver(() => chart.draw());
          klineResizeObs.observe(cv.parentElement);
        }
      });
    }

    return panel;
  }

  async function explainRadarItem(item) {
    const key = item.itemBaseId || item.itemApiId || item.itemNameTw;
    arbState.radarExplain[key] = { loading: true, error: null, result: null };
    renderArbitrage();
    try {
      const resp = await fetch('/api/arbitrage/radar/explain', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          itemNameEn: item.itemNameEn || '',
          itemNameTw: item.itemNameTw || '',
          league: currentLeague(),
          reason: '24H 雷達異動 ' + fmtSignedPct(item.change24hPct),
        }),
      });
      const data = await resp.json();
      if (!resp.ok || !data.ok) throw new Error(data.error || ('HTTP ' + resp.status));
      arbState.radarExplain[key] = { loading: false, error: null, result: data.result };
    } catch (err) {
      arbState.radarExplain[key] = { loading: false, error: err.message || '查詢失敗', result: null };
    }
    renderArbitrage();
  }

  function capitalFieldValue(key) {
    const v = arbState.capital[key];
    return v == null ? '' : String(v);
  }

  function parseCapitalInput(raw) {
    const t = String(raw == null ? '' : raw).trim();
    if (!t) return null;
    const n = Number(t);
    if (!Number.isFinite(n) || n < 0) return null;
    return n;
  }

  async function loadCapitalFromConfig() {
    if (arbState.capital.tried) return;
    arbState.capital.tried = true;
    try {
      const resp = await fetch('/api/config', { cache: 'no-store' });
      const data = await resp.json();
      if (!data || !data.ok) return;
      const set = (key, v) => {
        arbState.capital[key] = (v == null || v === '') ? '' : String(v);
      };
      set('exalted', data.arbCapitalExalted);
      set('chaos', data.arbCapitalChaos);
      set('divine', data.arbCapitalDivine);
      arbState.capital.loaded = true;
    } catch (_) { /* ignore */ }
  }

  async function saveCapitalFromInputs(reload) {
    if (arbState.capital.saving) return;
    arbState.capital.saving = true;
    try {
      const resp = await fetch('/api/config', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          arbCapitalExalted: parseCapitalInput(arbState.capital.exalted),
          arbCapitalChaos: parseCapitalInput(arbState.capital.chaos),
          arbCapitalDivine: parseCapitalInput(arbState.capital.divine),
        }),
      });
      const data = await resp.json().catch(() => null);
      if (!resp.ok || !data || !data.ok) return;
      // Holdings are optional and do not change the minimum-trade recommendation.
    } catch (_) { /* ignore */ }
    finally {
      arbState.capital.saving = false;
    }
  }

  function scheduleSaveCapital() {
    if (arbState.capital.timer) clearTimeout(arbState.capital.timer);
    arbState.capital.timer = setTimeout(() => { saveCapitalFromInputs(false); }, 500);
  }

  function capitalInput(key, label) {
    return h('label', { className: 'arb-capital-field' },
      h('span', null, label),
      h('input', {
        type: 'number',
        min: '0',
        step: '1',
        inputmode: 'numeric',
        placeholder: '未知',
        value: capitalFieldValue(key),
        'aria-label': '可用' + label,
        onInput: (e) => {
          arbState.capital[key] = e.target.value;
          scheduleSaveCapital();
        },
        onBlur: () => saveCapitalFromInputs(true),
      }),
    );
  }

  function renderHeader() {
    const snap = arbState.snapshot;
    const rates = snap && snap.rates;
    const rateText = rates && rates.divineToExalted > 0
      ? '1 神聖 = ' + fmtNum(rates.divineToExalted, 1) + ' 崇高 · 1 混沌 = ' + fmtNum(rates.chaosToExalted, 1) + ' 崇高'
      : '即時匯率讀取中…';
    const metaText = snap
      ? (snap.leagueTw || snap.league) + ' · ' + (snap.hoursLoaded ? snap.hoursLoaded + 'h 歷史' : snap.source) + (snap.updatedAt ? ' · ' + fmtTimeShort(snap.updatedAt) : '')
      : '純外部資料源 · 零讀記憶體 · 零額外市集請求';

    if (!arbState.capital.tried) loadCapitalFromConfig().then(() => {
      if (arbState.mode === 'arbitrage') renderArbitrage();
    });

    return h('div', { className: 'arb-header' },
      h('div', { className: 'arb-title-wrap' },
        h('div', { className: 'arb-title' }, '⚖️ 通貨套利'),
        h('div', { className: 'arb-subtitle' }, '你只負責在艾瓦按建議下單 · 行情每 ' + clampWatchMinutes(arbState.watchMinutes) + ' 分鐘自動更新 · ' + metaText),
      ),
      h('div', { className: 'arb-header-right' },
        h('div', { className: 'arb-capital', id: 'arb-capital' },
          h('span', { className: 'arb-capital-label' }, '可用資金（選填）'),
          capitalInput('exalted', '崇高石'),
          capitalInput('chaos', '混沌石'),
          capitalInput('divine', '神聖石'),
        ),
        h('span', { className: 'arb-rate-pill' }, rateText),
        h('button', {
          className: 'arb-btn',
          type: 'button',
          disabled: arbState.loading,
          onClick: () => loadSnapshot(true),
        }, arbState.loading ? '刷新中…' : '🔄 刷新'),
      ),
    );
  }

  function renderSubtabs() {
    const openCount = openRuns().length;
    const tabs = [
      { id: 'routes', label: '🎯 執行建議' },
      { id: 'runs', label: openCount ? ('📋 執行紀錄 (' + openCount + ')') : '📋 執行紀錄' },
      { id: 'calc', label: '🧮 艾瓦計算器' },
      { id: 'radar', label: '📈 24H 雷達' },
      { id: 'ledger', label: '📒 倒貨帳本' },
    ];
    return h('div', { className: 'arb-subtabs', role: 'tablist' },
      tabs.map((t) => h('button', {
        className: 'arb-subtab' + (arbState.subtab === t.id ? ' active' : ''),
        id: 'arb-subtab-' + t.id,
        type: 'button',
        role: 'tab',
        'aria-selected': String(arbState.subtab === t.id),
        onClick: () => {
          arbState.subtab = t.id;
          if (t.id === 'calc' && !arbState.calc.result) runCalc();
          if (t.id === 'ledger' && !arbState.ledger.loaded) loadLedger();
          if (t.id === 'runs' && !arbState.runs.loaded) loadRuns();
          renderArbitrage();
        },
      }, t.label)),
    );
  }

  function copyDecisionSteps(reco) {
    const lines = [];
    if (reco && reco.titleTw) lines.push(reco.titleTw);
    const steps = (reco && Array.isArray(reco.steps)) ? reco.steps : [];
    steps.forEach((s, i) => lines.push((i + 1) + '. ' + s));
    const text = lines.join('\n');
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(text).catch(() => {});
    }
  }

  function fillFromDecision(reco, dest) {
    const route = routeForDecision(reco);
    if (!route) return;
    const copy = Object.assign({}, route);
    if (reco && reco.suggestedQty) copy.suggestedQty = reco.suggestedQty;
    if (dest === 'ledger') fillLedgerFromRoute(copy);
    else fillCalcFromRoute(copy, true);
  }

  function renderDecisionCard(reco) {
    const action = (reco && reco.action) || 'skip';
    const actionClass = 'arb-decision action-' + action;
    const sourceTw = (reco && reco.sourceTw) || '行情規則決策';
    const conf = (reco && reco.confidence) || '中';
    const kickerBits = [sourceTw, '信心 ' + conf];
    if (arbState.reco.loading) kickerBits.push('AI 覆核中…');
    const reasons = (reco && Array.isArray(reco.reasons)) ? reco.reasons : [];
    const steps = (reco && Array.isArray(reco.steps)) ? reco.steps : [];
    const route = routeForDecision(reco);
    const doTrade = action === 'execute' || action === 'probe';

    const stepList = h('ol', { className: 'arb-decision-steps' });
    for (const s of steps) stepList.appendChild(h('li', null, s));

    const reasonList = h('ul', { className: 'arb-decision-reasons' });
    for (const r of reasons) reasonList.appendChild(h('li', null, r));

    const saved = runForDecision(reco);
    const actions = [];
    if (doTrade) {
      if (saved) {
        actions.push(h('button', {
          className: 'arb-btn primary',
          type: 'button',
          onClick: () => { arbState.subtab = 'runs'; renderArbitrage(); },
        }, '📋 回看已記錄流程'));
      } else {
        actions.push(h('button', {
          className: 'arb-btn primary',
          type: 'button',
          disabled: arbState.runs.confirming,
          onClick: () => confirmDecision(reco),
        }, arbState.runs.confirming ? '記錄中…' : '✅ 確認按此執行'));
      }
      actions.push(h('button', {
        className: 'arb-btn',
        type: 'button',
        onClick: () => copyDecisionSteps(reco),
      }, '📋 複製執行步驟'));
      actions.push(h('button', {
        className: 'arb-btn',
        type: 'button',
        onClick: () => fillFromDecision(reco, 'calc'),
      }, '🧮 帶入計算器'));
      actions.push(h('button', {
        className: 'arb-btn',
        type: 'button',
        onClick: () => fillFromDecision(reco, 'ledger'),
      }, '📒 記一筆'));
      if (route) {
        actions.push(h('button', {
          className: 'arb-btn',
          type: 'button',
          onClick: () => openKline({
            itemId: route.itemBaseId || route.itemApiId,
            itemNameTw: displayItemNameTw(route),
            quote: route.buyCurrency || reco.buyCurrency || 'exalted',
            tf: '1h',
            sourceRoute: route,
          }),
        }, '📊 K線'));
      }
    } else {
      actions.push(h('button', {
        className: 'arb-btn primary',
        type: 'button',
        disabled: arbState.loading,
        onClick: () => loadSnapshot(true),
      }, arbState.loading ? '刷新中…' : '🔄 刷新後再看建議'));
    }

    const snap = arbState.snapshot;
    const hourNote = (reco && reco.dataNoteTw) || (snap && snap.dataNoteTw) || '';
    const hourStale = !!(reco && reco.hourStale) || !!(snap && snap.hourStale);
    if ((snap && snap.hourLabelTw) || (reco && reco.snapshotHourTw)) {
      kickerBits.push((reco && reco.snapshotHourTw) || (snap && snap.hourLabelTw));
    }
    const children = [
      h('div', { className: 'arb-decision-kicker' }, kickerBits.join(' · ')),
      h('div', { className: 'arb-decision-action' }, reco.actionTw || '不要掛單'),
      h('div', { className: 'arb-decision-title' }, reco.titleTw || '現在不要做通貨套利'),
      h('div', { className: 'arb-decision-summary' }, reco.summaryTw || ''),
    ];
    if (hourNote) {
      children.push(h('div', { className: 'arb-decision-note' + (hourStale ? ' stale' : ''), id: 'arb-data-note' }, hourNote));
    }
    if (reco && reco.scaleNoteTw) {
      children.push(h('div', { className: 'arb-decision-note', id: 'arb-scale-note' }, reco.scaleNoteTw));
    }
    if (steps.length) {
      children.push(h('div', { className: 'arb-decision-label' }, '執行步驟'));
      children.push(stepList);
    }
    if (reasons.length) {
      children.push(h('div', { className: 'arb-decision-label' }, '理由'));
      children.push(reasonList);
    }
    if (reco.fallbackNote) {
      children.push(h('div', { className: 'arb-decision-note' }, reco.fallbackNote));
    }
    if (saved) {
      children.push(h('div', { className: 'arb-decision-note', id: 'arb-run-saved' },
        '已記錄此流程。行情變了會盯著這筆提醒你，不必自己刷新或對照。'));
    }
    children.push(h('div', { className: 'arb-decision-actions' }, actions));
    return h('div', { className: actionClass, id: 'arb-decision' }, children);
  }

  function renderRunReminderBanner() {
    const rem = (arbState.runs.reminders || [])[0];
    if (!rem) return null;
    const steps = Array.isArray(rem.steps) ? rem.steps : [];
    const reasons = Array.isArray(rem.reasons) ? rem.reasons : [];
    const children = [
      h('div', { className: 'arb-run-reminder-kicker' }, '針對已記錄的套利 · 下一步 ' + (rem.actionTw || '')),
      h('div', { className: 'arb-run-reminder-title' }, rem.titleTw || '套利紀錄有更新'),
      h('div', { className: 'arb-run-reminder-summary' }, rem.changedTw || rem.summaryTw || ''),
    ];
    if (steps.length) {
      const ol = h('ol', { className: 'arb-decision-steps' });
      for (const s of steps) ol.appendChild(h('li', null, s));
      children.push(ol);
    } else if (reasons.length) {
      children.push(h('div', { className: 'arb-decision-note' }, reasons[0]));
    }
    children.push(h('div', { className: 'arb-decision-actions' },
      h('button', {
        className: 'arb-btn primary',
        type: 'button',
        onClick: () => { arbState.subtab = 'runs'; renderArbitrage(); },
      }, '📋 打開這筆紀錄'),
    ));
    return h('div', { className: 'arb-run-reminder action-' + (rem.action || 'wait'), id: 'arb-run-reminder' }, children);
  }

  function renderScanList(routes) {
    const routeFilters = [
      { id: 'all', label: '全部路線' },
      { id: 'exalted->chaos', label: '崇高→混沌' },
      { id: 'exalted->divine', label: '崇高→神聖' },
      { id: 'chaos->divine', label: '混沌→神聖' },
    ];
    const q = arbState.routeSearch.trim().toLowerCase();
    const filtered = routes.filter((r) => {
      if (!arbState.includeManual && r.needsManualCheck) return false;
      if (arbState.routeFilter !== 'all' && r.routeKey !== arbState.routeFilter) return false;
      if (q) {
        const hay = ((r.itemNameTw || '') + ' ' + (r.itemNameEn || '') + ' ' + (r.categoryTw || '')).toLowerCase();
        if (!hay.includes(q)) return false;
      }
      return true;
    });

    const details = h('details', {
      className: 'arb-scan-details',
      open: arbState.scanOpen ? true : null,
      onToggle: (e) => { arbState.scanOpen = !!e.target.open; },
    });
    details.appendChild(h('summary', { className: 'arb-scan-summary' },
      '系統已比較 ' + routes.length + ' 條路線（無需自行挑選）'));

    const body = h('div', { className: 'arb-scan-body' });
    body.appendChild(h('div', { className: 'arb-filter-bar' },
      h('div', { className: 'arb-pills' },
        routeFilters.map((f) => h('button', {
          className: 'arb-pill' + (arbState.routeFilter === f.id ? ' active' : ''),
          type: 'button',
          onClick: () => { arbState.routeFilter = f.id; renderArbitrage(); },
        }, f.label)),
      ),
      h('div', { className: 'arb-search-row' },
        h('input', {
          className: 'arb-input-sm',
          type: 'text',
          id: 'arb-route-search',
          placeholder: '搜尋物品或分類…',
          value: arbState.routeSearch,
          onInput: (e) => {
            arbState.routeSearch = e.target.value;
            if (e.isComposing || arbSearchComposing) return; // IME composition: re-render on compositionend instead
            renderArbitrage();
          },
          onCompositionStart: (e) => {
            arbSearchComposing = true;
            arbSearchComposingEl = e.target;
          },
          onCompositionEnd: (e) => {
            // A late compositionend from a removed input must not clear a
            // composition that started on a different (current) input.
            if (arbSearchComposingEl && e.target !== arbSearchComposingEl) return;
            resetArbSearchComposition();
            arbState.routeSearch = e.target.value;
            renderArbitrage();
          },
          onBlur: () => { resetArbSearchComposition(); },
        }),
      ),
    ));

    if (filtered.length === 0) {
      body.appendChild(h('div', { className: 'arb-empty' }, '沒有其他掃描結果。請等行情刷新後看新的執行建議。'));
      details.appendChild(body);
      return details;
    }

    const list = h('div', { className: 'arb-list' });
    const decidedId = (currentDecision() && currentDecision().routeId) || '';
    for (const r of filtered.slice(0, 30)) {
      const stabClass = r.stabilityGrade === '穩定' ? 'good' : (r.needsManualCheck ? 'risk' : 'mid');
      const liqClass = r.liquidityGrade === '高' ? 'good' : (r.liquidityGrade === '中' ? 'mid' : 'risk');
      const buyCurShort = CURRENCY_SHORT[r.buyCurrency] || r.buyCurrencyTw;
      const sellCurShort = CURRENCY_SHORT[r.sellCurrency] || r.sellCurrencyTw;
      const buyRatioDisp = (r.buyLeg && r.buyLeg.alvaRatio && r.buyLeg.alvaRatio.display) || '-';
      const sellRatioDisp = (r.sellLeg && r.sellLeg.alvaRatio && r.sellLeg.alvaRatio.display) || '-';
      const adviceTw = (r.advice && r.advice.actionTw) || '';
      const isPicked = r.id && r.id === decidedId;

      list.appendChild(h('div', { className: 'arb-card' + (r.needsManualCheck ? ' warn-card' : '') + (isPicked ? ' arb-card-picked' : '') },
        h('div', { className: 'arb-card-top' },
          h('div', { className: 'arb-item-head' },
            h('span', { className: 'arb-item-name' }, displayItemNameTw(r)),
            h('span', { className: 'arb-badge' }, r.categoryTW || r.categoryTw || '其他'),
            h('span', { className: 'arb-badge route' }, r.routeLabelTw || (buyCurShort + ' → ' + sellCurShort)),
            adviceTw ? h('span', { className: 'arb-badge ' + (r.advice.action === 'execute' ? 'good' : (r.advice.action === 'skip' ? 'risk' : 'mid')) }, adviceTw) : null,
            h('span', { className: 'arb-badge ' + stabClass }, r.stabilityGrade || '穩定'),
            h('span', { className: 'arb-badge ' + liqClass }, '流動性 ' + (r.liquidityGrade || '中')),
          ),
        ),
        h('div', { className: 'arb-metrics-grid' },
          h('div', { className: 'arb-metric' },
            h('div', { className: 'arb-metric-lbl' }, '1h / 6h / 24h 毛利'),
            h('div', { className: 'arb-metric-val pos' }, fmtSignedPct(r.grossRoi1hPct)),
            h('div', { className: 'arb-metric-sub' }, '6h ' + fmtSignedPct(r.grossRoi6hPct) + ' · 24h ' + fmtSignedPct(r.grossRoi24hPct)),
          ),
          h('div', { className: 'arb-metric' },
            h('div', { className: 'arb-metric-lbl' }, '艾瓦整數比（物:幣）'),
            h('div', { className: 'arb-metric-val gold' }, '買 ' + buyRatioDisp + ' ' + buyCurShort),
            h('div', { className: 'arb-metric-sub' }, '賣 ' + sellRatioDisp + ' ' + sellCurShort),
          ),
        ),
      ));
    }
    body.appendChild(list);
    details.appendChild(body);
    return details;
  }

  function renderRoutesTab() {
    const snap = arbState.snapshot;
    const routes = (snap && Array.isArray(snap.routes)) ? snap.routes : [];
    const disclaimer = (snap && snap.disclaimer) || '提示：以下價差基於交易所「歷史成交均價（VWAP）」，非即時掛單簿買賣價。實際掛單時請以遊戲內艾瓦 Market Ratio 為準。';

    const dataNote = (snap && snap.dataNoteTw) ? snap.dataNoteTw : '';
    const nodes = [
      h('div', { className: 'arb-disclaimer' }, '⚠️ ' + disclaimer),
    ];
    if (dataNote) {
      nodes.push(h('div', { className: 'arb-disclaimer' + (snap.hourStale ? ' stale' : ''), id: 'arb-hour-note' }, 'ℹ️ ' + dataNote));
    }

    if (snap && Array.isArray(snap.warnings) && snap.warnings.length > 0) {
      nodes.push(h('div', { className: 'arb-disclaimer' }, 'ℹ️ ' + snap.warnings.join('；')));
    }

    if (arbState.loading && !currentDecision() && routes.length === 0) {
      nodes.push(h('div', { className: 'arb-empty', id: 'arb-decision-loading' }, '⏳ 正在分析行情並產生執行建議…'));
      return nodes;
    }

    if (arbState.error && routes.length === 0 && !currentDecision()) {
      nodes.push(h('div', { className: 'arb-empty' }, '❌ ' + arbState.error));
      return nodes;
    }

    const reco = currentDecision();
    const reminder = renderRunReminderBanner();
    if (reminder) nodes.push(reminder);
    if (reco && reco.action) {
      nodes.push(renderDecisionCard(reco));
    } else if (!arbState.loading) {
      nodes.push(renderDecisionCard({
        action: 'skip',
        actionTw: '不要掛單',
        titleTw: '現在不要做通貨套利',
        summaryTw: '目前沒有可執行的路線。請等行情刷新，不必自己挑。',
        reasons: ['系統沒有找到同時通過流動性與穩定度門檻的套利。'],
        steps: ['現在不要在艾瓦掛套利單。', '等行情刷新後直接看新的執行建議。'],
        sourceTw: '行情規則決策',
        confidence: '中',
      }));
    }

    if (routes.length > 0) {
      nodes.push(renderScanList(routes));
    }
    return nodes;
  }

  function renderCalcTab() {
    const c = arbState.calc;
    const res = c.result;

    const formBox = h('div', { className: 'arb-panel-box' },
      h('div', { className: 'arb-form-grid' },
        h('div', { className: 'arb-field' },
          h('label', null, '物品名稱'),
          h('input', {
            type: 'text',
            value: c.itemNameTw,
            placeholder: '例：浮誇精髓',
            onInput: (e) => { c.itemNameTw = e.target.value; },
          }),
        ),
        h('div', { className: 'arb-field' },
          h('label', null, '買入通貨'),
          h('select', {
            value: c.buyCurrency,
            onChange: (e) => { c.buyCurrency = e.target.value; },
          },
            h('option', { value: 'exalted', selected: c.buyCurrency === 'exalted' }, '崇高石'),
            h('option', { value: 'chaos', selected: c.buyCurrency === 'chaos' }, '混沌石'),
            h('option', { value: 'divine', selected: c.buyCurrency === 'divine' }, '神聖石'),
          ),
        ),
        h('div', { className: 'arb-field' },
          h('label', null, '賣出通貨（建議出口）'),
          h('select', {
            value: c.sellCurrency,
            onChange: (e) => { c.sellCurrency = e.target.value; },
          },
            h('option', { value: 'chaos', selected: c.sellCurrency === 'chaos' }, '混沌石'),
            h('option', { value: 'divine', selected: c.sellCurrency === 'divine' }, '神聖石'),
            h('option', { value: 'exalted', selected: c.sellCurrency === 'exalted' }, '崇高石'),
          ),
        ),
        h('div', { className: 'arb-field' },
          h('label', null, '買入單價（每件物品）'),
          h('input', {
            type: 'number',
            step: 'any',
            value: c.buyRate,
            onInput: (e) => { c.buyRate = e.target.value; },
          }),
        ),
        h('div', { className: 'arb-field' },
          h('label', null, '賣出單價（每件物品）'),
          h('input', {
            type: 'number',
            step: 'any',
            value: c.sellRate,
            onInput: (e) => { c.sellRate = e.target.value; },
          }),
        ),
        h('div', { className: 'arb-field' },
          h('label', null, '指定數量（0 = 依預算 1200E）'),
          h('input', {
            type: 'number',
            min: '0',
            step: '1',
            value: c.quantity,
            onInput: (e) => { c.quantity = e.target.value; },
          }),
        ),
      ),
      h('div', { className: 'arb-card-foot' },
        h('label', { className: 'arb-check-label' },
          h('input', {
            type: 'checkbox',
            checked: c.includeReturn,
            onChange: (e) => { c.includeReturn = e.target.checked; runCalc(); },
          }),
          '計入換回起始通貨之金幣成本（收崇高 120 金幣/顆，預設停在混沌／神聖）',
        ),
        h('button', {
          className: 'arb-btn primary',
          type: 'button',
          disabled: c.busy,
          onClick: () => runCalc(),
        }, c.busy ? '計算中…' : '⚡ 計算艾瓦整數比'),
      ),
    );

    const nodes = [formBox];
    if (c.error) {
      nodes.push(h('div', { className: 'arb-disclaimer' }, '❌ ' + c.error));
    }

    if (res) {
      const profitClass = res.netProfitExalted >= 0 ? 'pos' : 'neg';
      nodes.push(h('div', { className: 'arb-kpi-row' },
        h('div', { className: 'arb-metric' },
          h('div', { className: 'arb-metric-lbl' }, '買入數量與總成本'),
          h('div', { className: 'arb-metric-val' }, res.quantity + ' 件 · ' + fmtNum(res.buyTotal, 1) + ' ' + CURRENCY_SHORT[res.buyCurrency]),
          h('div', { className: 'arb-metric-sub' }, '賣出可得 ' + fmtNum(res.sellProceeds, 1) + ' ' + CURRENCY_SHORT[res.sellCurrency]),
        ),
        h('div', { className: 'arb-metric' },
          h('div', { className: 'arb-metric-lbl' }, '預估淨利'),
          h('div', { className: 'arb-metric-val ' + profitClass }, (res.netProfitExalted >= 0 ? '+' : '') + fmtNum(res.netProfitExalted, 1) + ' 崇高'),
          h('div', { className: 'arb-metric-sub' }, '約 ' + fmtNum(res.netProfitDivine, 2) + ' 神聖'),
        ),
        h('div', { className: 'arb-metric' },
          h('div', { className: 'arb-metric-lbl' }, '報酬率 (ROI)'),
          h('div', { className: 'arb-metric-val ' + profitClass }, fmtSignedPct(res.roiPct)),
          h('div', { className: 'arb-metric-sub' }, '換回等值 ' + fmtNum(res.returnProceeds, 1) + ' ' + CURRENCY_SHORT[res.buyCurrency]),
        ),
        h('div', { className: 'arb-metric' },
          h('div', { className: 'arb-metric-lbl' }, '每千金幣收益'),
          h('div', { className: 'arb-metric-val gold' }, '+' + fmtNum(res.profitPer1kGoldStop, 1) + ' E/千金'),
          h('div', { className: 'arb-metric-sub' }, '若換回崇高：+' + fmtNum(res.profitPer1kGoldLoop, 1) + ' E/千金'),
        ),
      ));

      const renderRatioCol = (title, ratios, unitLabel) => h('div', { className: 'arb-ratio-box' },
        h('div', { className: 'arb-ratio-title' }, title),
        (ratios && ratios.length > 0)
          ? ratios.map((rt) => h('div', { className: 'arb-ratio-chip' },
              h('span', { className: 'arb-ratio-main' }, rt.display + ' ' + unitLabel),
              h('span', { className: 'arb-ratio-err' }, '誤差 ' + Number(rt.errorPct || 0).toFixed(2) + '%'),
            ))
          : h('div', { className: 'arb-foot-note' }, '無資料'),
      );

      nodes.push(h('div', { className: 'arb-ratio-cols' },
        renderRatioCol('📥 買入掛單整數比（物 : ' + CURRENCY_SHORT[res.buyCurrency] + '）', res.buyRatios, CURRENCY_SHORT[res.buyCurrency]),
        renderRatioCol('📤 賣出掛單整數比（物 : ' + CURRENCY_SHORT[res.sellCurrency] + '）', res.sellRatios, CURRENCY_SHORT[res.sellCurrency]),
        renderRatioCol('🔁 換回參考比（' + CURRENCY_SHORT[res.sellCurrency] + ' : ' + CURRENCY_SHORT[res.buyCurrency] + '）', res.returnRatios, CURRENCY_SHORT[res.buyCurrency]),
      ));

      nodes.push(h('div', { className: 'arb-panel-box' },
        h('div', { className: 'arb-card-foot' },
          h('span', { className: 'arb-foot-note' },
            '🪙 賣出腿金幣：' + fmtNum(res.goldCostSellLeg, 0) + ' 金（收' + res.sellCurrencyTw + '） · 換回腿金幣：' + fmtNum(res.goldCostReturnLeg, 0) + ' 金（收' + res.buyCurrencyTw + '） · ' + (res.buyGoldNote || ''),
          ),
          h('button', {
            className: 'arb-btn primary',
            type: 'button',
            onClick: () => {
              const f = arbState.ledger.form;
              f.itemNameTw = res.itemNameTw || '自訂倒貨';
              f.buyCurrency = res.buyCurrency;
              f.buyAmount = String(Math.round(res.buyTotal));
              f.sellCurrency = res.sellCurrency;
              f.sellAmount = String(Math.round(res.sellProceeds));
              f.quantity = String(res.quantity);
              f.goldSpent = String(res.goldCostTotal);
              f.profitExalted = String(Math.round(res.netProfitExalted));
              f.note = '艾瓦計算器帶入';
              arbState.subtab = 'ledger';
              renderArbitrage();
            },
          }, '📒 帶入倒貨帳本'),
        ),
      ));
    }
    return nodes;
  }

  function renderRadarTab() {
    const snap = arbState.snapshot;
    const radar = (snap && Array.isArray(snap.radar)) ? snap.radar : [];

    const catSet = new Set();
    for (const it of radar) {
      if (it.categoryTw) catSet.add(it.categoryTw);
    }
    const cats = ['all', ...Array.from(catSet)];

    const filtered = radar
      .filter((it) => arbState.radarCategory === 'all' || it.categoryTw === arbState.radarCategory)
      .slice()
      .sort((a, b) => arbState.radarSort === 'volume'
        ? (b.volume24hDivine - a.volume24hDivine)
        : (b.change24hPct - a.change24hPct));

    const nodes = [
      h('div', { className: 'arb-filter-bar' },
        h('div', { className: 'arb-pills' },
          cats.map((cat) => h('button', {
            className: 'arb-pill' + (arbState.radarCategory === cat ? ' active' : ''),
            type: 'button',
            onClick: () => { arbState.radarCategory = cat; renderArbitrage(); },
          }, cat === 'all' ? '全部分類' : cat)),
        ),
        h('div', { className: 'arb-pills' },
          h('button', {
            className: 'arb-pill' + (arbState.radarSort === 'change' ? ' active' : ''),
            type: 'button',
            onClick: () => { arbState.radarSort = 'change'; renderArbitrage(); },
          }, '依 24H 漲幅'),
          h('button', {
            className: 'arb-pill' + (arbState.radarSort === 'volume' ? ' active' : ''),
            type: 'button',
            onClick: () => { arbState.radarSort = 'volume'; renderArbitrage(); },
          }, '依 24H 成交量'),
        ),
      ),
    ];

    if (filtered.length === 0) {
      nodes.push(h('div', { className: 'arb-empty' }, arbState.loading ? '⏳ 正在分析 24 小時異動通貨與預兆…' : '目前尚無明顯 24H 異動物品（需至少 2 個不同時段快照）。'));
      return nodes;
    }

    const list = h('div', { className: 'arb-list' });
    for (const it of filtered.slice(0, 30)) {
      const key = it.itemBaseId || it.itemApiId || it.itemNameTw;
      const exp = arbState.radarExplain[key];
      const chgClass = it.change24hPct >= 0 ? 'good' : 'risk';
      const refShort = CURRENCY_SHORT[it.refCurrency] || it.refCurrencyTw;

      const cardChildren = [
        h('div', { className: 'arb-radar-row' },
          h('div', { className: 'arb-item-head' },
            h('span', { className: 'arb-item-name' }, displayItemNameTw(it)),
            h('span', { className: 'arb-badge' }, it.categoryTw || '其他'),
            h('span', { className: 'arb-badge ' + chgClass }, '24H ' + fmtSignedPct(it.change24hPct)),
            it.change7dPct !== undefined && it.change7dPct !== null
              ? h('span', { className: 'arb-badge' }, '7日 ' + fmtSignedPct(it.change7dPct))
              : null,
          ),
          h('div', { className: 'arb-card-actions' },
            h('button', {
              className: 'arb-btn',
              type: 'button',
              onClick: () => openKline({
                itemId: it.itemBaseId || it.itemApiId,
                itemNameTw: displayItemNameTw(it),
                quote: it.refCurrency || 'divine',
                tf: '1h',
                sourceRoute: null,
              }),
            }, '📊 K線'),
            h('button', {
              className: 'arb-btn',
              type: 'button',
              disabled: !!(exp && exp.loading),
              onClick: () => explainRadarItem(it),
            }, (exp && exp.loading) ? '溯源中…' : '🔎 查暴漲原因'),
          ),
        ),
        h('div', { className: 'arb-radar-stats' },
          h('span', { className: 'arb-foot-note' }, '主配對：' + fmtNum(it.pricePrev, 2) + ' → ' + fmtNum(it.priceNow, 2) + ' ' + refShort),
          h('span', { className: 'arb-foot-note' }, '24H 成交額：約 ' + fmtNum(it.volume24hDivine, 0) + ' 神聖'),
          it.volumeSurgePct ? h('span', { className: 'arb-foot-note' }, '量能變化：' + fmtSignedPct(it.volumeSurgePct)) : null,
        ),
      ];

      if (exp && !exp.loading) {
        if (exp.error) {
          cardChildren.push(h('div', { className: 'arb-explain-box' }, '⚠️ 異動溯源失敗：' + exp.error));
        } else if (exp.result) {
          const r = exp.result;
          const evNodes = Array.isArray(r.evidence) && r.evidence.length > 0
            ? r.evidence.slice(0, 4).map((ev) => h('a', {
                className: 'arb-explain-link',
                href: ev.url,
                target: '_blank',
                rel: 'noopener noreferrer',
              }, '• [' + (ev.source || '社群') + '] ' + (ev.title || ev.url)))
            : [h('span', { className: 'arb-foot-note' }, '目前社群尚無明確 BD 影片或熱帖直接歸因，可能為高階做裝剛需或市場掃貨。')];

          cardChildren.push(h('div', { className: 'arb-explain-box' },
            h('div', { style: 'font-weight:700;color:var(--blue);' }, '🔥 異動溯源結果' + (r.price && r.price.change7dPct ? '（7日 ' + fmtSignedPct(r.price.change7dPct) + '）' : '')),
            r.hint ? h('div', null, r.hint) : null,
            ...evNodes,
          ));
        }
      }

      list.appendChild(h('div', { className: 'arb-card' }, ...cardChildren));
    }
    nodes.push(list);
    return nodes;
  }

  function renderLedgerTab() {
    const l = arbState.ledger;
    const s = l.summary;
    const f = l.form;

    const kpis = h('div', { className: 'arb-kpi-row' },
      h('div', { className: 'arb-metric' },
        h('div', { className: 'arb-metric-lbl' }, '今日淨賺（' + s.todayTrades + ' 筆）'),
        h('div', { className: 'arb-metric-val pos' }, '+' + fmtNum(s.todayProfitExalted, 0) + ' 崇高'),
        h('div', { className: 'arb-metric-sub' }, '約 ' + fmtNum(s.todayProfitDivine, 2) + ' 神聖'),
      ),
      h('div', { className: 'arb-metric' },
        h('div', { className: 'arb-metric-lbl' }, '本賽季累計淨賺'),
        h('div', { className: 'arb-metric-val pos' }, '+' + fmtNum(s.totalProfitExalted, 0) + ' 崇高'),
        h('div', { className: 'arb-metric-sub' }, '共 ' + s.totalTrades + ' 筆 · ' + fmtNum(s.totalProfitDivine, 2) + ' 神聖'),
      ),
      h('div', { className: 'arb-metric' },
        h('div', { className: 'arb-metric-lbl' }, '累計消耗金幣'),
        h('div', { className: 'arb-metric-val gold' }, fmtNum(s.totalGoldSpent, 0)),
        h('div', { className: 'arb-metric-sub' }, '艾瓦交易所手續費'),
      ),
      h('div', { className: 'arb-metric' },
        h('div', { className: 'arb-metric-lbl' }, '平均每千金幣收益'),
        h('div', { className: 'arb-metric-val gold' }, '+' + fmtNum(s.avgProfitPer1kGold, 1) + ' E/千金'),
        h('div', { className: 'arb-metric-sub' }, '純本地儲存'),
      ),
    );

    const formBox = h('div', { className: 'arb-panel-box' },
      h('div', { className: 'arb-form-grid' },
        h('div', { className: 'arb-field' },
          h('label', null, '物品名稱'),
          h('input', {
            type: 'text',
            placeholder: '例：浮誇精髓',
            value: f.itemNameTw,
            onInput: (e) => { f.itemNameTw = e.target.value; },
          }),
        ),
        h('div', { className: 'arb-field' },
          h('label', null, '買入花費（' + CURRENCY_SHORT[f.buyCurrency] + '）'),
          h('input', {
            type: 'number',
            step: 'any',
            placeholder: '1140',
            value: f.buyAmount,
            onInput: (e) => { f.buyAmount = e.target.value; },
          }),
        ),
        h('div', { className: 'arb-field' },
          h('label', null, '賣出收回（' + CURRENCY_SHORT[f.sellCurrency] + '）'),
          h('input', {
            type: 'number',
            step: 'any',
            placeholder: '109',
            value: f.sellAmount,
            onInput: (e) => { f.sellAmount = e.target.value; },
          }),
        ),
        h('div', { className: 'arb-field' },
          h('label', null, '數量'),
          h('input', {
            type: 'number',
            min: '1',
            step: '1',
            value: f.quantity,
            onInput: (e) => { f.quantity = e.target.value; },
          }),
        ),
        h('div', { className: 'arb-field' },
          h('label', null, '消耗金幣'),
          h('input', {
            type: 'number',
            min: '0',
            step: '1',
            placeholder: '17440',
            value: f.goldSpent,
            onInput: (e) => { f.goldSpent = e.target.value; },
          }),
        ),
        h('div', { className: 'arb-field' },
          h('label', null, '淨利（崇高石）'),
          h('input', {
            type: 'number',
            step: 'any',
            placeholder: '596',
            value: f.profitExalted,
            onInput: (e) => { f.profitExalted = e.target.value; },
          }),
        ),
      ),
      h('div', { className: 'arb-card-foot' },
        h('input', {
          className: 'arb-input-sm',
          style: 'flex:1;min-width:140px;',
          type: 'text',
          placeholder: '備註（選填）',
          value: f.note,
          onInput: (e) => { f.note = e.target.value; },
        }),
        h('div', { className: 'arb-card-actions' },
          h('button', {
            className: 'arb-btn primary',
            type: 'button',
            onClick: () => submitLedgerForm(),
          }, '＋ 記一筆'),
          l.entries.length > 0 ? h('button', {
            className: 'arb-btn danger',
            type: 'button',
            onClick: () => clearLedger(),
          }, '🗑️ 清空本賽季') : null,
        ),
      ),
    );

    const nodes = [kpis, formBox];
    if (l.error) {
      nodes.push(h('div', { className: 'arb-disclaimer' }, '❌ ' + l.error));
    }

    if (l.entries.length === 0) {
      nodes.push(h('div', { className: 'arb-empty' }, '尚無倒貨紀錄。可從「🎯 執行建議」或「🧮 艾瓦計算器」一鍵帶入，或於上方快速新增。'));
      return nodes;
    }

    const tbody = h('tbody', null,
      l.entries.map((e) => h('tr', null,
        h('td', null, fmtTimeShort(e.timestamp)),
        h('td', { style: 'font-weight:700;' }, e.itemNameTw),
        h('td', null, (CURRENCY_SHORT[e.buyCurrency] || e.buyCurrency) + ' → ' + (CURRENCY_SHORT[e.sellCurrency] || e.sellCurrency)),
        h('td', null, e.quantity + ' 件'),
        h('td', null, fmtNum(e.goldSpent, 0)),
        h('td', { style: 'font-weight:700;color:' + (e.profitExalted >= 0 ? 'var(--green)' : 'var(--red)') + ';' },
          (e.profitExalted >= 0 ? '+' : '') + fmtNum(e.profitExalted, 0) + ' E'),
        h('td', null, h('button', {
          className: 'arb-btn danger',
          type: 'button',
          onClick: () => deleteLedgerEntry(e.id),
        }, '刪除')),
      )),
    );

    nodes.push(h('div', { className: 'arb-panel-box' },
      h('div', { className: 'arb-table-wrap' },
        h('table', { className: 'arb-table' },
          h('thead', null,
            h('tr', null,
              h('th', null, '時間'),
              h('th', null, '物品'),
              h('th', null, '路線'),
              h('th', null, '數量'),
              h('th', null, '金幣'),
              h('th', null, '淨利'),
              h('th', null, ''),
            ),
          ),
          tbody,
        ),
      ),
    ));
    return nodes;
  }

  function runStatusTw(status) {
    if (status === 'done') return '已完成';
    if (status === 'abandoned') return '已放棄';
    return '執行中';
  }

  function renderRunsTab() {
    const reminder = renderRunReminderBanner();
    const nodes = [];
    if (reminder) nodes.push(reminder);
    if (arbState.runs.error) {
      nodes.push(h('div', { className: 'arb-disclaimer' }, '❌ ' + arbState.runs.error));
    }
    const items = arbState.runs.items || [];
    if (!items.length) {
      nodes.push(h('div', { className: 'arb-empty', id: 'arb-runs-empty' },
        '還沒有執行紀錄。在「🎯 執行建議」按「✅ 確認按此執行」，這筆流程會留在這裡，刷新或重開程式都還在。'));
      return nodes;
    }
    const open = items.filter((r) => r.status === 'open');
    const closed = items.filter((r) => r.status !== 'open');
    const renderRun = (run) => {
      const rem = reminderIsMaterial(run.lastReminder, run)
        ? run.lastReminder
        : (arbState.runs.reminders || []).find((x) => x.runId === run.id && reminderIsMaterial(x, run));
      const steps = Array.isArray(run.steps) ? run.steps : [];
      const stepList = h('ol', { className: 'arb-decision-steps' });
      for (const s of steps) stepList.appendChild(h('li', null, s));
      const nowSteps = (rem && Array.isArray(rem.steps)) ? rem.steps : [];
      const nowList = h('ol', { className: 'arb-decision-steps' });
      for (const s of nowSteps) nowList.appendChild(h('li', null, s));
      const actions = [];
      if (run.status === 'open') {
        actions.push(h('button', {
          className: 'arb-btn primary',
          type: 'button',
          onClick: () => setRunStatus(run.id, 'done'),
        }, '標成已完成'));
        actions.push(h('button', {
          className: 'arb-btn',
          type: 'button',
          onClick: () => setRunStatus(run.id, 'abandoned'),
        }, '停止這筆'));
      }
      const kids = [
        h('div', { className: 'arb-decision-kicker' },
          runStatusTw(run.status) + ' · ' + fmtTimeShort(run.createdAt) + (run.leagueTw ? (' · ' + run.leagueTw) : '')),
        h('div', { className: 'arb-decision-title' }, run.titleTw || ('紀錄「' + (run.itemNameTw || '未知物品') + '」')),
        h('div', { className: 'arb-decision-summary' }, run.summaryTw || ''),
      ];
      if (rem && rem.titleTw) {
        kids.push(h('div', { className: 'arb-run-inline-watch' },
          '這筆紀錄目前：' + (rem.actionTw || '') + ' — ' + (rem.changedTw || rem.summaryTw || rem.titleTw)));
      }
      if (nowSteps.length) {
        kids.push(h('div', { className: 'arb-decision-label' }, '現在請按這個'));
        kids.push(nowList);
      }
      if (steps.length) {
        kids.push(h('div', { className: 'arb-decision-label' }, '當時確認的執行步驟'));
        kids.push(stepList);
      }
      if (actions.length) kids.push(h('div', { className: 'arb-decision-actions' }, actions));
      return h('div', { className: 'arb-decision arb-run-card status-' + (run.status || 'open'), 'data-run-id': run.id }, kids);
    };
    if (open.length) {
      nodes.push(h('div', { className: 'arb-decision-label' }, '進行中（刷新或重開後仍可回看）'));
      for (const run of open) nodes.push(renderRun(run));
    }
    if (closed.length) {
      nodes.push(h('div', { className: 'arb-decision-label' }, '已結束'));
      for (const run of closed.slice(0, 20)) nodes.push(renderRun(run));
    }
    return nodes;
  }

  // Save focus + caret of an input/textarea inside the arbitrage panel so a
  // full re-render (typing, timer refresh) does not drop focus.
  function captureArbFocus(container) {
    const el = document.activeElement;
    if (!el || el === container || !container.contains(el)) return null;
    const tag = el.tagName;
    if (tag !== 'INPUT' && tag !== 'TEXTAREA') return null;
    const snap = {
      tag,
      id: el.id || '',
      type: String(el.type || '').toLowerCase(),
      className: el.className || '',
      placeholder: el.placeholder || '',
      start: null,
      end: null,
      direction: 'none',
    };
    try {
      snap.start = el.selectionStart;
      snap.end = el.selectionEnd;
      snap.direction = el.selectionDirection || 'none';
    } catch (_) { /* some input types (e.g. number) have no selection */ }
    return snap;
  }

  function restoreArbFocus(container, snap) {
    if (!snap) return;
    let el = null;
    if (snap.id) {
      const byId = document.getElementById(snap.id);
      if (byId && container.contains(byId)) el = byId;
    }
    if (!el) {
      const matches = [];
      for (const cand of container.querySelectorAll('input, textarea')) {
        if (cand.tagName === snap.tag &&
          String(cand.type || '').toLowerCase() === snap.type &&
          (cand.className || '') === snap.className &&
          (cand.placeholder || '') === snap.placeholder) matches.push(cand);
      }
      if (matches.length === 1) el = matches[0];
    }
    if (!el) return;
    try { el.focus(); } catch (_) { /* ignore */ }
    if (snap.start != null && typeof el.setSelectionRange === 'function') {
      try { el.setSelectionRange(snap.start, snap.end == null ? snap.start : snap.end, snap.direction || 'none'); } catch (_) { /* ignore */ }
    }
  }

  function renderArbitrage() {
    const container = document.getElementById('arbitrage-body');
    if (!container || arbState.mode !== 'arbitrage') return;
    if (arbSearchComposing && (!arbSearchComposingEl || !arbSearchComposingEl.isConnected)) {
      resetArbSearchComposition(); // composing input was removed mid-composition
    }
    if (arbSearchComposing) return; // don't rebuild the panel mid IME composition
    destroyKlineChart();
    const focusSnap = captureArbFocus(container);
    container.innerHTML = '';
    container.appendChild(renderHeader());
    container.appendChild(renderSubtabs());
    const klineNode = renderKlineTerminal();
    if (klineNode) container.appendChild(klineNode);

    let contentNodes = [];
    if (arbState.subtab === 'routes') contentNodes = renderRoutesTab();
    else if (arbState.subtab === 'runs') contentNodes = renderRunsTab();
    else if (arbState.subtab === 'calc') contentNodes = renderCalcTab();
    else if (arbState.subtab === 'radar') contentNodes = renderRadarTab();
    else if (arbState.subtab === 'ledger') contentNodes = renderLedgerTab();

    for (const n of contentNodes) {
      if (n) container.appendChild(n);
    }
    restoreArbFocus(container, focusSnap);
  }

  function initArbitrageUI() {
    Object.keys(MODE_TAB).forEach((mode) => {
      const tab = document.getElementById(MODE_TAB[mode].tab);
      tab?.addEventListener('click', (e) => {
        e.stopPropagation();
        switchMode(mode);
      });
    });
    window.addEventListener('poe2:switch-mode', (e) => {
      if (e && e.detail && e.detail.mode) {
        switchMode(e.detail.mode);
      }
    });
    window.__POE2_SWITCH_MODE__ = switchMode;
    window.__POE2_CURRENT_MODE__ = function () { return arbState.mode; };
    window.__POE2_OPEN_KLINE__ = openKline;
    window.__POE2_ARB_SUBTAB__ = (tab) => {
      arbState.subtab = tab;
      if (tab === 'calc' && !arbState.calc.result) runCalc();
      if (tab === 'ledger' && !arbState.ledger.loaded) loadLedger();
      if (tab === 'runs' && !arbState.runs.loaded) loadRuns();
      renderArbitrage();
    };
    window.__poe2ArbRunReminder = (rem) => {
      if (!rem || typeof rem !== 'object') return;
      applyRunReminders([rem].concat(arbState.runs.reminders || []));
      if (arbState.mode === 'arbitrage') renderArbitrage();
    };
    if (typeof window.__POE2_ARB_WATCH_MINUTES__ === 'number') {
      applyArbWatchMinutes(window.__POE2_ARB_WATCH_MINUTES__, false);
    }
  }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', initArbitrageUI);
  } else {
    initArbitrageUI();
  }
})();
