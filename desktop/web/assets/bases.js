(() => {
  'use strict';

  const P = window.PoE2Parser;

  const basesState = {
    loading: false,
    deciding: false,
    error: null,
    radar: null,
    item: null,
    decision: null,
    quote: null,
  };

  function h(tag, attrs, ...children) {
    const el = document.createElement(tag);
    if (attrs) {
      for (const [k, v] of Object.entries(attrs)) {
        if (v === null || v === undefined || v === false) continue;
        if (k === 'className') el.className = v;
        else if (k === 'textContent') el.textContent = v;
        else if (k === 'checked') el.checked = !!v;
        else if (k === 'value') el.value = v;
        else if (k.startsWith('on') && typeof v === 'function') {
          el.addEventListener(k.slice(2).toLowerCase(), v);
        } else {
          el.setAttribute(k, String(v));
        }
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
      case 'pickup_list': return 'action-list';
      case 'pickup_craft': return 'action-craft_base';
      case 'vendor': return 'action-vendor';
      case 'wait': return 'action-wait';
      case 'not_base': return 'action-no_quote';
      default: return 'action-no_quote';
    }
  }

  function copyDecision(d) {
    if (!d) return;
    const lines = [d.actionTw, d.titleTw, d.summaryTw].filter(Boolean);
    if (d.listPrice) lines.push('執行價：' + d.listPrice);
    if (Array.isArray(d.steps)) d.steps.forEach((s) => lines.push('· ' + s));
    const text = lines.join('\n');
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(text).catch(() => {});
    }
  }

  function currentDecision() {
    if (basesState.decision) return basesState.decision;
    return (basesState.radar && basesState.radar.recommendation) || null;
  }

  function renderDecisionCard(d) {
    if (!d) return null;
    const steps = Array.isArray(d.steps) ? d.steps.filter(Boolean) : [];
    const reasons = Array.isArray(d.reasons) ? d.reasons.filter(Boolean) : [];
    const kicker = [d.sourceTw || '底材規則決策'];
    if (d.confidence) kicker.push('信心 ' + d.confidence);
    if (d.usedCache) kicker.push('沿用快取掛單');
    if (d.rateLimited) kicker.push('市集限流');
    if (d.trade2Calls != null) kicker.push('本次 Trade2 ' + d.trade2Calls + ' 次');
    const children = [
      h('div', { className: 'arb-decision-kicker' }, kicker.join(' · ')),
      h('div', { className: 'arb-decision-action' }, d.actionTw || '不要報價'),
      h('div', { className: 'arb-decision-title' }, d.titleTw || ''),
      h('div', { className: 'arb-decision-summary' }, d.summaryTw || ''),
    ];
    if (d.craftNote) children.push(h('div', { className: 'arb-decision-note' }, d.craftNote));
    if (d.evidenceNoteTw) children.push(h('div', { className: 'arb-decision-note' }, d.evidenceNoteTw));
    if (steps.length) {
      children.push(h('div', { className: 'arb-decision-label' }, '執行步驟'));
      children.push(h('ol', { className: 'arb-decision-steps' }, steps.map((s) => h('li', {}, s))));
    }
    if (reasons.length) {
      children.push(h('div', { className: 'arb-decision-label' }, '理由'));
      children.push(h('ul', { className: 'arb-decision-reasons' }, reasons.map((s) => h('li', {}, s))));
    }
    const actions = [
      h('button', { className: 'btn primary', type: 'button', onclick: () => copyDecision(d) }, d.listPrice ? ('複製：' + d.listPrice) : '複製決策'),
    ];
    if (d.action === 'not_base') {
      actions.push(h('button', {
        className: 'btn', type: 'button',
        onclick: () => sendCopiedItemToAppraisal(),
      }, '切到裝備估價'));
    }
    children.push(h('div', { className: 'arb-decision-actions' }, actions));
    return h('div', { className: 'arb-decision ' + actionClass(d.action), id: 'bases-decision' }, children);
  }

  function renderPickupList(radar) {
    const items = (radar && Array.isArray(radar.pickup)) ? radar.pickup : [];
    if (!items.length) return null;
    const rows = items.map((p) => {
      const bits = [p.actionTw, p.nameTw];
      if (p.listPrice) bits.push(p.listPrice);
      return h('div', { className: 'bases-pickup-row action-' + (p.action || '') },
        h('div', { className: 'bases-pickup-name' }, bits.filter(Boolean).join(' · ')),
        h('div', { className: 'bases-pickup-reason' }, p.reasonTw || ''),
      );
    });
    return h('details', { className: 'price-evidence', id: 'bases-pickup-evidence' },
      h('summary', { className: 'price-evidence-summary' }, '撿取規則與你複製過的底材價格（不是地上偵測）'),
      h('div', { className: 'price-evidence-body' }, rows),
    );
  }

  function hasHan(s) {
    return /[\u3400-\u9fff]/.test(String(s || ''));
  }

  function itemChipLabel(it) {
    const tw = String((it && (it.twBaseType || it.baseType)) || '').trim();
    const name = hasHan(tw) ? tw : '這件底材';
    const bits = [name];
    if (it && it.ilvl != null) bits.push('物品等級 ' + it.ilvl);
    const rtw = (P && P.RARITY_TW && it && P.RARITY_TW[it.rarity]) || '';
    if (rtw) bits.push(rtw);
    return bits.join(' · ');
  }

  function sendCopiedItemToAppraisal() {
    const raw = (basesState.item && basesState.item.rawText) || '';
    if (typeof window.__POE2_SWITCH_MODE__ === 'function') {
      window.__POE2_SWITCH_MODE__('price');
    }
    if (raw && typeof window.__poe2DesktopLoadItem === 'function') {
      window.__poe2DesktopLoadItem(raw);
    }
  }

  function itemPayload(parsed) {
    return {
      rawText: parsed.rawText || '',
      name: parsed.twName || parsed.name || '',
      enName: parsed.enName || '',
      baseType: parsed.twBaseType || parsed.baseType || '',
      enBaseType: parsed.enBaseType || '',
      rarity: parsed.rarity || '',
      itemClass: parsed.itemClass || '',
      tradeCategory: (P && P.tradeCategoryFor) ? P.tradeCategoryFor(parsed.itemClass) : '',
      ilvl: parsed.ilvl,
      reqLevel: parsed.reqLevel,
      quality: parsed.quality,
      corrupted: !!parsed.corrupted,
      sockets: parsed.sockets || 0,
      socketedCount: parsed.socketedCount || 0,
      mirrored: !!parsed.mirrored,
      sanctified: !!parsed.sanctified,
      unidentified: !!parsed.unidentified,
      grantedSkill: parsed.grantedSkill || '',
      prefixCount: parsed.prefixCount || 0,
      suffixCount: parsed.suffixCount || 0,
      openPrefixes: parsed.openPrefixes,
      openSuffixes: parsed.openSuffixes,
      hasAffixInfo: !!parsed.hasAffixInfo,
      gemLevel: parsed.gemLevel,
      waystoneTier: parsed.waystoneTier,
      tabletUses: parsed.tabletUses,
    };
  }

  function renderBases() {
    const body = document.getElementById('bases-body');
    if (!body) return;
    const nodes = [];
    nodes.push(h('div', { className: 'arb-header' },
      h('div', { className: 'arb-title-wrap' },
        h('div', { className: 'arb-title' }, '🧱 底材決策'),
        h('div', { className: 'arb-subtitle' }, '撿取規則 · 複製過的底材才有價格 · 看不到地上掉落 · 不讀遊戲記憶體'),
      ),
      h('div', { className: 'arb-header-right' },
        h('button', {
          className: 'arb-btn', type: 'button',
          disabled: basesState.loading,
          onclick: () => loadRadar(),
        }, basesState.loading ? '整理中…' : '重新整理撿取規則'),
      ),
    ));
    nodes.push(h('div', { className: 'arb-disclaimer' },
      '這是撿取規則，不是這張圖的掉落偵測。複製一件普通或魔法底材再按熱鍵；普通與魔法分開估價，因為魔法底材帶詞綴。稀有成品改走裝備估價。',
    ));

    if (basesState.error) {
      nodes.push(h('div', { className: 'err-box' }, basesState.error));
    }
    if (basesState.loading && !basesState.radar) {
      nodes.push(h('div', { className: 'arb-empty', id: 'bases-decision-loading' }, '⏳ 正在整理刷圖撿取決策…'));
    }
    if (basesState.deciding) {
      nodes.push(h('div', { className: 'arb-empty' }, '⏳ 正在查這件底材的市集掛單…'));
    }

    const d = currentDecision();
    const card = renderDecisionCard(d);
    if (card) nodes.push(card);

    if (basesState.item) {
      nodes.push(h('div', { className: 'bases-item-chip' }, itemChipLabel(basesState.item)));
    }

    const radar = basesState.radar;
    if (radar && radar.disclaimer) {
      nodes.push(h('div', { className: 'arb-disclaimer' }, radar.disclaimer));
    }
    const pickup = renderPickupList(radar);
    if (pickup) nodes.push(pickup);

    nodes.push(h('div', { className: 'field-note' },
      '熱鍵複製會估你游標上的那一件。看不到地上掉落，不讀遊戲記憶體，也不會改遊戲檔案。',
    ));

    body.replaceChildren(...nodes);
  }

  async function loadRadar() {
    basesState.loading = true;
    basesState.error = null;
    renderBases();
    try {
      const qs = new URLSearchParams({ league: currentLeague() });
      const resp = await fetch('/api/bases/radar?' + qs.toString(), { cache: 'no-store' });
      const data = await resp.json();
      if (!resp.ok || !data.ok) throw new Error(data.error || ('HTTP ' + resp.status));
      basesState.radar = data;
      if (!basesState.item) basesState.decision = data.recommendation || null;
    } catch (err) {
      basesState.error = err.message || '無法載入底材決策';
    } finally {
      basesState.loading = false;
      renderBases();
    }
  }

  async function decideItem(parsed) {
    basesState.item = parsed;
    basesState.deciding = true;
    basesState.error = null;
    basesState.decision = null;
    renderBases();
    try {
      const resp = await fetch('/api/bases/decide', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          league: currentLeague(),
          item: itemPayload(parsed),
        }),
      });
      const data = await resp.json();
      if (!resp.ok || !data.ok) throw new Error((data.error && data.error.message) || data.error || ('HTTP ' + resp.status));
      basesState.decision = data.decision || null;
      basesState.quote = data.quote || null;
    } catch (err) {
      basesState.error = err.message || '底材決策失敗';
    } finally {
      basesState.deciding = false;
      renderBases();
    }
  }

  function loadItemText(text) {
    if (!P || typeof P.parsePoe2ItemText !== 'function') {
      basesState.error = '物品解析器尚未載入。';
      renderBases();
      return;
    }
    const parsed = P.parsePoe2ItemText(text);
    if (!parsed.ok) {
      basesState.error = '剪貼簿內容不是有效的《流亡黯道 2》裝備文字。把滑鼠移到底材上再按熱鍵。';
      basesState.item = null;
      renderBases();
      return;
    }
    decideItem(parsed);
  }

  function showBasesPanel() {
    renderBases();
    if (!basesState.radar && !basesState.loading) loadRadar();
  }

  window.__POE2_RENDER_BASES__ = showBasesPanel;
  window.__POE2_BASES_LOAD_ITEM__ = loadItemText;
})();
