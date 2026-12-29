(() => {
  'use strict';

  const P = window.PoE2Parser;

  const tabletState = { loading: false, error: null, item: null, decision: null, batch: null };
  const waystoneState = { loading: false, error: null, item: null, decision: null };
  const buyState = { text: '', loading: false, watching: false, error: null, pick: null, watches: [], lastWatch: null };
  const whisperState = { loading: false, error: null, poll: null, timer: 0 };
  const JSON_HEADERS = { 'Content-Type': 'application/json' };

  async function readAPIJSON(resp) {
    const text = await resp.text();
    const trimmed = String(text || '').trim();
    if (!trimmed) {
      if (resp.ok) return {};
      throw new Error('伺服器沒有回傳內容（HTTP ' + resp.status + '）');
    }
    try {
      return JSON.parse(trimmed);
    } catch (_) {
      throw new Error('伺服器回傳不是 JSON（HTTP ' + resp.status + '）');
    }
  }

  function apiErrorMessage(data, resp, fallback) {
    if (data && data.error && typeof data.error === 'object' && data.error.message) return data.error.message;
    if (data && typeof data.error === 'string' && data.error) return data.error;
    if (resp && !resp.ok) return 'HTTP ' + resp.status;
    return fallback;
  }

  function h(tag, attrs, ...children) {
    const el = document.createElement(tag);
    if (attrs) {
      for (const [k, v] of Object.entries(attrs)) {
        if (v === null || v === undefined || v === false) continue;
        if (k === 'className') el.className = v;
        else if (k === 'textContent') el.textContent = v;
        else if (k === 'value') el.value = v;
        else if (k.startsWith('on') && typeof v === 'function') {
          el.addEventListener(k.slice(2).toLowerCase(), v);
        } else el.setAttribute(k, String(v));
      }
    }
    for (const c of children.flat()) {
      if (c === null || c === undefined || c === false) continue;
      if (typeof c === 'string' || typeof c === 'number') el.appendChild(document.createTextNode(String(c)));
      else el.appendChild(c);
    }
    return el;
  }

  function currentLeague() {
    if (typeof window.__POE2_GET_LEAGUE__ === 'function') {
      return window.__POE2_GET_LEAGUE__() || 'Conquerors of Wraeclast';
    }
    return 'Conquerors of Wraeclast';
  }

  function actionClass(action) {
    switch (String(action || '')) {
      case 'list': case 'sell': case 'buy': case 'accept': return 'action-list';
      case 'craft': case 'reroll': case 'counter': return 'action-craft_base';
      case 'keep': case 'run': return 'action-wait';
      case 'reject': return 'action-vendor';
      case 'wait': return 'action-wait';
      default: return 'action-no_quote';
    }
  }

  function copyText(text) {
    if (!text) return;
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(text).catch(() => {});
    }
  }

  function renderDecisionCard(d, extra) {
    if (!d) return null;
    const steps = Array.isArray(d.steps) ? d.steps.filter(Boolean) : [];
    const reasons = Array.isArray(d.reasons) ? d.reasons.filter(Boolean) : [];
    const kicker = [d.sourceTw || '規則決策'];
    if (d.confidence) kicker.push('信心 ' + d.confidence);
    if (d.usedCache) kicker.push('沿用快取掛單');
    if (d.rateLimited) kicker.push('市集限流');
    if (d.trade2Calls != null) kicker.push('本次 Trade2 ' + d.trade2Calls + ' 次');
    if (d.queryCount != null) kicker.push('查詢 ' + d.queryCount + ' 次');
    const children = [
      h('div', { className: 'arb-decision-kicker' }, kicker.join(' · ')),
      h('div', { className: 'arb-decision-action' }, d.actionTw || ''),
      h('div', { className: 'arb-decision-title' }, d.titleTw || ''),
      h('div', { className: 'arb-decision-summary' }, d.summaryTw || ''),
    ];
    if (d.craftNote) children.push(h('div', { className: 'arb-decision-note' }, d.craftNote));
    if (d.replyTw) {
      children.push(h('div', { className: 'arb-decision-label' }, '複製這句回覆（不會自動送出）'));
      children.push(h('div', { className: 'arb-decision-note', id: 'whisper-reply' }, d.replyTw));
    }
    if (steps.length) {
      children.push(h('div', { className: 'arb-decision-label' }, '執行步驟'));
      children.push(h('ol', { className: 'arb-decision-steps' }, steps.map((s) => h('li', {}, s))));
    }
    if (reasons.length) {
      children.push(h('div', { className: 'arb-decision-label' }, '理由'));
      children.push(h('ul', { className: 'arb-decision-reasons' }, reasons.map((s) => h('li', {}, s))));
    }
    const actions = [];
    if (d.replyTw) {
      actions.push(h('button', { className: 'btn primary', type: 'button', onclick: () => copyText(d.replyTw) }, '複製回覆'));
    } else if (d.listPrice || d.priceTw) {
      actions.push(h('button', { className: 'btn primary', type: 'button', onclick: () => copyText((d.actionTw || '') + '\n' + (d.titleTw || '') + '\n' + (d.listPrice || d.priceTw || '')) }, '複製：' + (d.listPrice || d.priceTw)));
    } else {
      actions.push(h('button', { className: 'btn primary', type: 'button', onclick: () => copyText([d.actionTw, d.titleTw, d.summaryTw].filter(Boolean).join('\n')) }, '複製決策'));
    }
    if (d.whisper) {
      actions.push(h('button', { className: 'btn', type: 'button', onclick: () => copyText(d.whisper) }, '複製賣家密語（手動貼上）'));
    }
    children.push(h('div', { className: 'arb-decision-actions' }, actions));
    if (extra) children.push(extra);
    return h('div', { className: 'arb-decision ' + actionClass(d.action) }, children);
  }

  function itemPayload(parsed) {
    const mods = (parsed.mods || []).map((m) => m.twText || m.text || m.rawText || '').filter(Boolean);
    return {
      rawText: parsed.rawText || '',
      name: parsed.twName || parsed.name || '',
      enName: parsed.enName || '',
      baseType: parsed.twBaseType || parsed.baseType || '',
      enBaseType: parsed.enBaseType || '',
      rarity: parsed.rarity || '',
      itemClass: parsed.itemClass || '',
      tradeCategory: (P && P.tradeCategoryFor) ? P.tradeCategoryFor(parsed.itemClass) : '',
      corrupted: !!parsed.corrupted,
      unidentified: !!parsed.unidentified,
      tabletUses: parsed.tabletUses,
      prefixCount: parsed.prefixCount || 0,
      suffixCount: parsed.suffixCount || 0,
      openPrefixes: parsed.openPrefixes,
      openSuffixes: parsed.openSuffixes,
      hasAffixInfo: !!parsed.hasAffixInfo,
      waystoneTier: parsed.waystoneTier,
      mapPackSize: parsed.mapPackSize,
      mapIIR: parsed.mapIIR,
      mapRareMonsters: parsed.mapRareMonsters,
      mapBonus: parsed.mapBonus,
      waystoneDeliriumPct: parsed.waystoneDeliriumPct,
      waystoneBrickMods: parsed.waystoneBrickMods || [],
      mods,
    };
  }

  function renderTablet() {
    const body = document.getElementById('tablet-body');
    if (!body) return;
    const nodes = [
      h('div', { className: 'arb-header' },
        h('div', { className: 'arb-title-wrap' },
          h('div', { className: 'arb-title' }, '🪨 碑牌決策'),
          h('div', { className: 'arb-subtitle' }, '複製碑牌 → 掛、加工或自己用。不在物品欄畫價，也不代你上架。'),
        ),
        h('button', { className: 'arb-btn', type: 'button', onclick: () => addTabletBatch() }, '加入批次'),
        h('button', { className: 'arb-btn', type: 'button', onclick: () => clearTabletBatch() }, '清空批次'),
      ),
    ];
    if (tabletState.error) nodes.push(h('div', { className: 'err-box' }, tabletState.error));
    if (tabletState.loading) nodes.push(h('div', { className: 'arb-empty' }, '⏳ 正在查這張碑牌…'));
    const card = renderDecisionCard(tabletState.decision);
    if (card) nodes.push(card);
    const batch = tabletState.batch;
    if (batch && Array.isArray(batch.entries) && batch.entries.length) {
      nodes.push(h('div', { className: 'arb-decision-label' }, '本機批次（合計只含有真實掛價的）'));
      if (batch.totalTw) nodes.push(h('div', { className: 'arb-decision-title' }, '合計 ' + batch.totalTw));
      batch.entries.forEach((e) => {
        nodes.push(h('div', { className: 'bases-pickup-row action-' + (e.action || '') },
          h('div', { className: 'bases-pickup-name' }, [e.actionTw, e.nameTw, e.uses ? ('剩餘 ' + e.uses + ' 次') : '', e.listPrice].filter(Boolean).join(' · ')),
          h('div', { className: 'bases-pickup-reason' }, e.titleTw || ''),
        ));
      });
      if (batch.disclaimer) nodes.push(h('div', { className: 'arb-disclaimer' }, batch.disclaimer));
    }
    body.replaceChildren(...nodes);
  }

  function renderWaystone() {
    const body = document.getElementById('waystone-body');
    if (!body) return;
    const nodes = [
      h('div', { className: 'arb-header' },
        h('div', { className: 'arb-title-wrap' },
          h('div', { className: 'arb-title' }, '🗺️ 換界石決策'),
          h('div', { className: 'arb-subtitle' }, '複製換界石 → 跑、重骰或賣掉。毒詞會寫進理由。'),
        ),
      ),
    ];
    if (waystoneState.error) nodes.push(h('div', { className: 'err-box' }, waystoneState.error));
    if (waystoneState.loading) nodes.push(h('div', { className: 'arb-empty' }, '⏳ 正在查這張換界石…'));
    const card = renderDecisionCard(waystoneState.decision);
    if (card) nodes.push(card);
    body.replaceChildren(...nodes);
  }

  function renderBuy() {
    const body = document.getElementById('buy-body');
    if (!body) return;
    const nodes = [
      h('div', { className: 'arb-header' },
        h('div', { className: 'arb-title-wrap' },
          h('div', { className: 'arb-title' }, '🛒 求購決策'),
          h('div', { className: 'arb-subtitle' }, '一句話指出該買哪一單，或盯價等到該買。不會代你購買。'),
        ),
      ),
      h('textarea', {
        className: 'input-ctrl decisions-input', id: 'buy-need-input',
        placeholder: '例：要一件有精魂和生命的胸甲，最高 20 崇高石',
      }),
      h('div', { className: 'arb-decision-actions' },
        h('button', { className: 'btn primary', type: 'button', disabled: buyState.loading, onclick: () => runBuyPick() }, buyState.loading ? '查詢中…' : '立刻買哪一單'),
        h('button', { className: 'btn', type: 'button', onclick: () => startBuyWatch() }, '開始盯價'),
      ),
    ];
    const ta = nodes[1];
    ta.value = buyState.text;
    ta.addEventListener('input', () => { buyState.text = ta.value; });
    if (buyState.error) nodes.push(h('div', { className: 'err-box' }, buyState.error));
    const watchDecision = (buyState.lastWatch && buyState.lastWatch.decision)
      || (buyState.watches || []).map((w) => w.lastDecision).find((d) => d && d.action === 'buy')
      || (buyState.watches || []).map((w) => w.lastDecision).find(Boolean);
    const card = renderDecisionCard(watchDecision || buyState.pick);
    if (card) nodes.push(card);
    if (buyState.watches && buyState.watches.length) {
      nodes.push(h('div', { className: 'arb-decision-label' }, '進行中的盯價（間隔與套利刷新相同）'));
      buyState.watches.forEach((w) => {
        const actionTw = w.lastActionTw || (w.lastAction === 'buy' ? '現在買' : '繼續等');
        const priceTw = w.lastPriceTw || (w.lastLowest ? (String(w.lastLowest) + (w.lastCurrency ? (' ' + w.lastCurrency) : '')) : '');
        nodes.push(h('div', { className: 'bases-pickup-row' },
          h('div', { className: 'bases-pickup-name' }, w.text || ''),
          h('div', { className: 'bases-pickup-reason' }, [actionTw, priceTw ? ('上次最低 ' + priceTw) : '', w.lastTitleTw].filter(Boolean).join(' · ')),
          h('button', { className: 'btn tiny-btn', type: 'button', onclick: () => tickWatch(w.id) }, '立刻查一輪'),
          h('button', { className: 'btn tiny-btn', type: 'button', onclick: () => removeWatch(w.id) }, '停止'),
        ));
      });
    }
    nodes.push(h('div', { className: 'field-note' }, '背景盯價會讓路給前景查價。最短 5 分鐘、預設 10 分鐘。'));
    body.replaceChildren(...nodes);
  }

  function renderWhisper() {
    const body = document.getElementById('whisper-body');
    if (!body) return;
    const p = whisperState.poll;
    const nodes = [
      h('div', { className: 'arb-header' },
        h('div', { className: 'arb-title-wrap' },
          h('div', { className: 'arb-title' }, '✉ 來信決策'),
          h('div', { className: 'arb-subtitle' }, '只讀 Client.txt。接受、還價或拒絕，給一句可複製回覆。不會代你送出密語。'),
        ),
        h('button', { className: 'arb-btn', type: 'button', onclick: () => pollWhisper() }, '立即讀取'),
      ),
    ];
    if (whisperState.error) nodes.push(h('div', { className: 'err-box' }, whisperState.error));
    if (p && p.errorTw) nodes.push(h('div', { className: 'err-box' }, p.errorTw));
    if (p && p.logPath) nodes.push(h('div', { className: 'field-note' }, '日誌：' + p.logPath));
    const card = renderDecisionCard(p && p.decision);
    if (card) nodes.push(card);
    if (p && p.incoming && p.incoming.from) {
      nodes.push(h('div', { className: 'bases-item-chip' }, '來自 ' + p.incoming.from + (p.incoming.offerTw ? (' · ' + p.incoming.offerTw) : '')));
    }
    if (p && p.disclaimer) nodes.push(h('div', { className: 'arb-disclaimer' }, p.disclaimer));
    body.replaceChildren(...nodes);
  }

  async function decideTablet(parsed) {
    tabletState.item = parsed;
    tabletState.loading = true;
    tabletState.error = null;
    renderTablet();
    try {
      const resp = await fetch('/api/tablet/decide', {
        method: 'POST', headers: JSON_HEADERS,
        body: JSON.stringify({ league: currentLeague(), item: itemPayload(parsed) }),
      });
      const data = await readAPIJSON(resp);
      if (!resp.ok || !data.ok) throw new Error(apiErrorMessage(data, resp, '碑牌決策失敗'));
      tabletState.decision = data.decision || null;
      tabletState.batch = data.batch || null;
    } catch (err) {
      tabletState.error = err.message || '碑牌決策失敗';
    } finally {
      tabletState.loading = false;
      renderTablet();
    }
  }

  async function addTabletBatch() {
    try {
      const resp = await fetch('/api/tablet/batch', { method: 'POST', headers: JSON_HEADERS });
      const data = await readAPIJSON(resp);
      if (!resp.ok || (data && data.ok === false)) throw new Error(apiErrorMessage(data, resp, '無法加入批次'));
      tabletState.batch = data;
      tabletState.error = null;
    } catch (err) {
      tabletState.error = err.message || '無法加入批次';
    }
    renderTablet();
  }

  async function clearTabletBatch() {
    try {
      const resp = await fetch('/api/tablet/batch', { method: 'DELETE', headers: JSON_HEADERS });
      const data = await readAPIJSON(resp);
      if (!resp.ok || (data && data.ok === false)) throw new Error(apiErrorMessage(data, resp, '無法清空批次'));
      tabletState.batch = data;
      tabletState.error = null;
    } catch (err) {
      tabletState.error = err.message || '無法清空批次';
    }
    renderTablet();
  }

  async function decideWaystone(parsed) {
    waystoneState.item = parsed;
    waystoneState.loading = true;
    waystoneState.error = null;
    renderWaystone();
    try {
      const resp = await fetch('/api/waystone/decide', {
        method: 'POST', headers: JSON_HEADERS,
        body: JSON.stringify({ league: currentLeague(), item: itemPayload(parsed) }),
      });
      const data = await readAPIJSON(resp);
      if (!resp.ok || !data.ok) throw new Error(apiErrorMessage(data, resp, '換界石決策失敗'));
      waystoneState.decision = data.decision || null;
    } catch (err) {
      waystoneState.error = err.message || '換界石決策失敗';
    } finally {
      waystoneState.loading = false;
      renderWaystone();
    }
  }

  function loadTabletText(text) {
    const parsed = P.parsePoe2ItemText(text);
    if (!parsed.ok) {
      tabletState.error = '剪貼簿不是有效的碑牌文字。';
      renderTablet();
      return;
    }
    decideTablet(parsed);
  }

  function loadWaystoneText(text) {
    const parsed = P.parsePoe2ItemText(text);
    if (!parsed.ok) {
      waystoneState.error = '剪貼簿不是有效的換界石文字。';
      renderWaystone();
      return;
    }
    decideWaystone(parsed);
  }

  async function runBuyPick() {
    const el = document.getElementById('buy-need-input');
    buyState.text = el ? el.value : buyState.text;
    buyState.loading = true;
    buyState.error = null;
    renderBuy();
    try {
      const resp = await fetch('/api/buypick', {
        method: 'POST', headers: JSON_HEADERS,
        body: JSON.stringify({ league: currentLeague(), text: buyState.text }),
      });
      const data = await readAPIJSON(resp);
      buyState.pick = data;
      buyState.lastWatch = null;
      if (!resp.ok || (!data.ok && data.error)) throw new Error(apiErrorMessage(data, resp, '求購失敗'));
    } catch (err) {
      buyState.error = err.message || '求購失敗';
    } finally {
      buyState.loading = false;
      renderBuy();
    }
  }

  async function startBuyWatch() {
    const el = document.getElementById('buy-need-input');
    buyState.text = el ? el.value : buyState.text;
    try {
      const resp = await fetch('/api/buywatch', {
        method: 'POST', headers: JSON_HEADERS,
        body: JSON.stringify({ league: currentLeague(), text: buyState.text }),
      });
      const data = await readAPIJSON(resp);
      if (!resp.ok) throw new Error(apiErrorMessage(data, resp, '無法開始盯價'));
      if (data.list) buyState.watches = data.list.watches || [];
      buyState.watching = true;
    } catch (err) {
      buyState.error = err.message || '無法開始盯價';
    }
    renderBuy();
  }

  async function tickWatch(id) {
    try {
      const resp = await fetch('/api/buywatch', {
        method: 'POST', headers: JSON_HEADERS,
        body: JSON.stringify({ tickId: id }),
      });
      buyState.lastWatch = await readAPIJSON(resp);
      if (!resp.ok) throw new Error(apiErrorMessage(buyState.lastWatch, resp, '盯價失敗'));
      await refreshWatches();
    } catch (err) {
      buyState.error = err.message || '盯價失敗';
      renderBuy();
    }
  }

  async function removeWatch(id) {
    try {
      const resp = await fetch('/api/buywatch?id=' + encodeURIComponent(id), { method: 'DELETE', headers: JSON_HEADERS });
      await readAPIJSON(resp);
      if (!resp.ok) throw new Error('無法停止盯價（HTTP ' + resp.status + '）');
    } catch (err) {
      buyState.error = err.message || '無法停止盯價';
    }
    await refreshWatches();
  }

  async function refreshWatches() {
    try {
      const resp = await fetch('/api/buywatch', { cache: 'no-store' });
      const data = await readAPIJSON(resp);
      buyState.watches = (data && data.watches) || [];
    } catch (_) { /* ignore */ }
    renderBuy();
  }

  async function pollWhisper() {
    try {
      const resp = await fetch('/api/whisper/poll', { cache: 'no-store' });
      whisperState.poll = await readAPIJSON(resp);
      whisperState.error = null;
    } catch (err) {
      whisperState.error = err.message || '讀取來信失敗';
    }
    renderWhisper();
  }

  function startWhisperTimer() {
    if (whisperState.timer) return;
    whisperState.timer = setInterval(pollWhisper, 4000);
    pollWhisper();
  }

  window.__POE2_RENDER_TABLET__ = renderTablet;
  window.__POE2_RENDER_WAYSTONE__ = renderWaystone;
  window.__POE2_RENDER_BUY__ = function () { renderBuy(); refreshWatches(); };
  window.__POE2_RENDER_WHISPER__ = function () { renderWhisper(); startWhisperTimer(); };
  window.__POE2_TABLET_LOAD_ITEM__ = loadTabletText;
  window.__POE2_WAYSTONE_LOAD_ITEM__ = loadWaystoneText;
  window.__POE2_IS_TABLET__ = function (parsed) {
    if (P && typeof P.isTabletItem === 'function') return P.isTabletItem(parsed);
    const cls = String((parsed && parsed.itemClass) || '');
    return parsed && (parsed.tabletUses != null || /碑牌|石板|tablet/i.test(cls));
  };
  window.__POE2_IS_WAYSTONE__ = function (parsed) {
    if (P && typeof P.isWaystoneItem === 'function') return P.isWaystoneItem(parsed);
    const cls = String((parsed && parsed.itemClass) || '');
    return parsed && (parsed.waystoneTier != null || /換界石|waystone/i.test(cls));
  };
})();
