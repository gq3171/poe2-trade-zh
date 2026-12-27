// PoE2 市集繁中漢化 v1.3.0 — MAIN world helpers.
// 100% client-side: search presets, player slang / abbreviation suggestions, zero-request result badges.
// Never issues requests to pathofexile.com; only reads DOM the official page already rendered.
(() => {
  'use strict';
  if (globalThis.__poe2zhV130Installed) return;
  globalThis.__poe2zhV130Installed = true;

  const VERSION = '1.3.0';
  const CFG_KEY = '__poe2_zh_cfg__';
  const STORE_REQ = '__poe2zhStore';
  const PRESET_FORMAT = 'poe2-trade-zh-presets';
  const DEFAULT_LEAGUE = 'Conquerors of Wraeclast';
  const MAX_PRESETS = 200;

  // ================================================================ small utils
  function dict() { return globalThis.__POE2ZH_DICT__ || null; }
  function readCfg() {
    let c = {};
    try { c = JSON.parse(localStorage.getItem(CFG_KEY) || '{}') || {}; } catch (e) { c = {}; }
    if (c.enabled === false) c.mode = 'off';
    return c;
  }
  function h(tag, attrs, ...children) {
    const el = document.createElement(tag);
    for (const [k, v] of Object.entries(attrs || {})) {
      if (v == null || v === false) continue;
      if (k === 'class') el.className = v;
      else if (k === 'text') el.textContent = v;
      else if (k.startsWith('on') && typeof v === 'function') el.addEventListener(k.slice(2), v);
      else el.setAttribute(k, v === true ? '' : String(v));
    }
    for (const c of children.flat()) {
      if (c == null || c === false) continue;
      el.append(c && c.nodeType ? c : document.createTextNode(String(c)));
    }
    return el;
  }
  function clear(el) { while (el && el.firstChild) el.removeChild(el.firstChild); }
  function debounce(fn, ms) {
    let t = null;
    return function () { if (t) clearTimeout(t); t = setTimeout(() => { t = null; fn(); }, ms); };
  }

  // Simplified -> Traditional, reusing the extension's own OpenCC-derived map.
  let phraseKeys = null, maxPhrase = 1;
  function s2t(s) {
    const S2T = globalThis.__POE2ZH_S2T__ || null;
    s = String(s == null ? '' : s);
    if (!S2T || !/[\u3400-\u9fff]/.test(s)) return s;
    if (!phraseKeys) {
      phraseKeys = Object.assign({}, S2T.phrases || {}, S2T.overrides || {});
      for (const k of Object.keys(phraseKeys)) maxPhrase = Math.max(maxPhrase, k.length);
    }
    let out = '', i = 0;
    while (i < s.length) {
      let hit = null;
      const maxL = Math.min(maxPhrase, s.length - i);
      for (let L = maxL; L >= 2; L--) {
        const sub = s.substr(i, L);
        if (Object.prototype.hasOwnProperty.call(phraseKeys, sub)) { hit = [phraseKeys[sub], L]; break; }
      }
      if (hit) { out += hit[0]; i += hit[1]; continue; }
      const ch = s[i];
      out += (S2T.chars && Object.prototype.hasOwnProperty.call(S2T.chars, ch)) ? S2T.chars[ch] : ch;
      i++;
    }
    return out;
  }
  function normAlias(s) {
    return s2t(String(s || '')).replace(/\s+/g, '').toLowerCase();
  }

  // ================================================================ slang / abbreviation dictionary
  // Each target is verified against the bundled official dictionary at runtime (verifyTarget);
  // a target that cannot be found is silently dropped, so no wrong mapping can ever be suggested.
  // target: { kind: 'stat', en } | { kind: 'item', en }
  const S = (en) => ({ kind: 'stat', en });
  const SLANG = [
    { a: ['火抗', '火焰抗', '火抗性', 'fr', 'fire res'], t: [S('#% to Fire Resistance')] },
    { a: ['冰抗', '冰冷抗', '冰抗性', 'cold res'], t: [S('#% to Cold Resistance')] },
    { a: ['电抗', '電抗', '雷抗', '闪电抗', '閃電抗', '雷抗性', 'light res'], t: [S('#% to Lightning Resistance')] },
    { a: ['混抗', '混沌抗', '混抗性', 'chaos res'], t: [S('#% to Chaos Resistance')] },
    { a: ['三抗', '全抗', '元素抗', '元素抗性', 'all res', 'ele res'], t: [S('#% to all Elemental Resistances'), S('#% to Fire Resistance'), S('#% to Cold Resistance'), S('#% to Lightning Resistance')] },
    { a: ['最大火抗', '火抗上限'], t: [S('#% to Maximum Fire Resistance')] },
    { a: ['最大冰抗', '冰抗上限'], t: [S('#% to Maximum Cold Resistance')] },
    { a: ['最大电抗', '最大電抗', '最大雷抗', '雷抗上限'], t: [S('#% to Maximum Lightning Resistance')] },
    { a: ['暴伤', '暴傷', '爆伤', '爆傷', '暴击伤害', '暴擊傷害', 'crit multi'], t: [S('#% increased Critical Damage Bonus'), S('#% to Critical Damage Bonus')] },
    { a: ['暴率', '暴击率', '暴擊率', 'crit chance'], t: [S('#% increased Critical Hit Chance')] },
    { a: ['移速', '跑速', '移动速度', '移動速度'], t: [S('#% increased Movement Speed')] },
    { a: ['精魂', 'spirit'], t: [S('# to Spirit')] },
    { a: ['攻速', '攻击速度', '攻擊速度'], t: [S('#% increased Attack Speed')] },
    { a: ['施速', '施法速度', '施放速度', 'cast speed'], t: [S('#% increased Cast Speed')] },
    { a: ['血量', '生命', '最大生命', 'life'], t: [S('# to maximum Life')] },
    { a: ['百分比生命', '生命%'], t: [S('#% increased maximum Life')] },
    { a: ['魔力', '最大魔力', '蓝量', '藍量', 'mana'], t: [S('# to maximum Mana')] },
    { a: ['护盾', '護盾', 'es', '能量护盾', '能量護盾'], t: [S('# to maximum Energy Shield'), S('#% increased Energy Shield')] },
    { a: ['护甲', '護甲'], t: [S('#% increased Armour')] },
    { a: ['闪避', '閃避', '闪避值', '閃避值'], t: [S('#% increased Evasion Rating')] },
    { a: ['点伤', '點傷', '附加伤害', '附加傷害', 'added damage'], t: [S('Adds # to # Physical Damage'), S('Adds # to # Fire Damage'), S('Adds # to # Cold Damage'), S('Adds # to # Lightning Damage')] },
    { a: ['物理点伤', '物理點傷', '物点', '物點'], t: [S('Adds # to # Physical Damage')] },
    { a: ['火点', '火點', '火焰点伤', '火焰點傷'], t: [S('Adds # to # Fire Damage')] },
    { a: ['冰点', '冰點', '冰冷点伤', '冰冷點傷'], t: [S('Adds # to # Cold Damage')] },
    { a: ['电点', '電點', '雷点', '雷點', '闪电点伤', '閃電點傷'], t: [S('Adds # to # Lightning Damage')] },
    { a: ['物理伤', '物理傷', '大伤', '大傷', '物理伤害', '物理傷害'], t: [S('#% increased Physical Damage')] },
    { a: ['法伤', '法傷', '法术伤害', '法術傷害'], t: [S('#% increased Spell Damage')] },
    { a: ['稀有度', 'iir', '物品稀有度'], t: [S('#% increased Rarity of Items found')] },
    { a: ['技能等级', '技能等級', '+技能', '全技能'], t: [S('# to Level of all Skills')] },
    { a: ['法术等级', '法術等級', '法术技能等级', '法術技能等級'], t: [S('# to Level of all Spell Skills')] },
    { a: ['召唤等级', '召喚等級', '召唤物等级', '召喚物技能等級'], t: [S('# to Level of all Minion Skills')] },
    { a: ['近战等级', '近戰等級', '近战技能等级', '近戰技能等級'], t: [S('# to Level of all Melee Skills')] },
    { a: ['投射物等级', '投射物等級', '投射物技能等級'], t: [S('# to Level of all Projectile Skills')] },
    { a: ['力量', 'str'], t: [S('# to Strength')] },
    { a: ['敏捷', 'dex'], t: [S('# to Dexterity')] },
    { a: ['智慧', '智力'], t: [S('# to Intelligence')] },
    { a: ['全属性', '全屬性', '全能力值', 'all attr'], t: [S('# to all Attributes')] },
    { a: ['命中', '命中值'], t: [S('# to Accuracy Rating'), S('#% increased Accuracy Rating')] },
    { a: ['格挡', '格擋', '格挡率', '格擋率'], t: [S('#% to Block chance')] },
    { a: ['范围效果', '範圍效果', 'aoe'], t: [S('#% increased Area of Effect')] },
    { a: ['冷却回复', '冷卻恢復', '冷却恢复', 'cdr'], t: [S('#% increased Cooldown Recovery Rate')] },
    { a: ['技能持续时间', '技能持續時間', '技能效果持续时间', '技能效果持續時間'], t: [S('#% increased Skill Effect Duration')] },
    { a: ['生命回复', '生命回復', '回血'], t: [S('# Life Regeneration per second'), S('#% increased Life Regeneration rate')] },
    { a: ['魔力回复', '魔力回復', '回魔'], t: [S('#% increased Mana Regeneration Rate')] },
    { a: ['照亮范围', '照亮範圍'], t: [S('#% increased Light Radius')] },
  ];
  // NOTE: 「音叉」 is intentionally not mapped: community posts say it means 「符文獵手的呼喚」,
  // which does not exist in this extension's dictionary, so any mapping would be unverified.

  let targetIndex = null;
  function buildTargetIndex() {
    const D = dict();
    const idx = { stat: new Map(), item: new Map() };
    if (!D) return idx;
    const addStat = (en, tw) => { if (en && tw && !idx.stat.has(en)) idx.stat.set(en, tw); };
    for (const [en, tw] of Object.entries(D.templates || {})) addStat(en, tw);
    for (const [id, en] of Object.entries((D.stats && D.stats.enById) || {})) addStat(en, D.stats.byId[id]);
    for (const m of Object.values((D.stats && D.stats.variants) || {})) {
      for (const [en, tw] of Object.entries(m || {})) addStat(en, tw);
    }
    for (const [en, tw] of Object.entries((D.items && D.items.names) || {})) idx.item.set(en, tw);
    return idx;
  }
  function verifyTarget(t) {
    if (!targetIndex) targetIndex = buildTargetIndex();
    const m = targetIndex[t.kind];
    if (!m || !m.has(t.en)) return null;
    return { kind: t.kind, en: t.en, tw: m.get(t.en) };
  }
  // Text typed into the official filter so its dropdown lists exactly this entry.
  function fillTextFor(v, english) {
    if (v.kind === 'stat') {
      const src = english ? v.en : v.tw;
      return src.replace(/[#%+]/g, '').replace(/\s+/g, ' ').replace(/\s*\((?:部分|Local)\)\s*$/, '').trim();
    }
    return english ? v.en : v.tw;
  }

  let aliasIndex = null;
  function buildAliasIndex() {
    aliasIndex = new Map();
    for (const row of SLANG) {
      const targets = row.t.map(verifyTarget).filter(Boolean);
      if (!targets.length) continue;
      for (const a of row.a) {
        const k = normAlias(a);
        if (!k) continue;
        if (!aliasIndex.has(k)) aliasIndex.set(k, { alias: a, targets: [] });
        const e = aliasIndex.get(k);
        for (const t of targets) if (!e.targets.some((x) => x.kind === t.kind && x.en === t.en)) e.targets.push(t);
      }
    }
  }
  // Returns [{ alias, exact, targets:[{kind,en,tw,fill}] }]
  function lookupSlang(input) {
    if (!aliasIndex) buildAliasIndex();
    const q = normAlias(input);
    if (!q || q.length > 24) return [];
    const out = [];
    const exact = aliasIndex.get(q);
    if (exact) out.push({ alias: exact.alias, exact: true, targets: exact.targets.slice() });
    const latin = /^[a-z%+]+$/.test(q);
    if ((latin && q.length >= 2) || (!latin && q.length >= 1)) {
      for (const [k, e] of aliasIndex.entries()) {
        if (k === q || !k.startsWith(q)) continue;
        out.push({ alias: e.alias, exact: false, targets: e.targets.slice() });
        if (out.length >= 6) break;
      }
    }
    for (const r of out) r.targets = r.targets.map((t) => Object.assign({ fill: fillTextFor(t, false) }, t));
    return out;
  }

  // ================================================================ price parsing + 1E bait detection
  const CURRENCY_WORDS = [
    [/^(exalted orb|exalted|崇高石)$/i, 'exalted'],
    [/^(divine orb|divine|神聖石|神圣石)$/i, 'divine'],
    [/^(chaos orb|chaos|混沌石)$/i, 'chaos'],
    [/^(regal orb|regal|富豪石)$/i, 'regal'],
    [/^(orb of alchemy|alchemy|alch|點金石|点金石)$/i, 'alch'],
    [/^(vaal orb|vaal|瓦爾寶珠|瓦尔宝珠)$/i, 'vaal'],
    [/^(orb of annulment|annul|annulment|無效石|无效石)$/i, 'annul'],
    [/^(mirror of kalandra|mirror|卡蘭德的魔鏡|卡兰德的魔镜)$/i, 'mirror'],
    [/^(orb of augmentation|augmentation|aug|增幅石)$/i, 'aug'],
    [/^(orb of transmutation|transmutation|transmute|蛻變石|蜕变石)$/i, 'transmute'],
  ];
  function currencyId(name) {
    const n = String(name || '').trim();
    if (!n) return null;
    for (const [re, id] of CURRENCY_WORDS) if (re.test(n)) return id;
    return 'other:' + n.toLowerCase();
  }
  // Parse visible price text such as "1 × Exalted Orb", "≈ 2 Divine Orb", "1.5 崇高石".
  function parsePriceText(text, currencyHint) {
    const t = String(text || '').replace(/\u00a0/g, ' ').replace(/,/g, '').trim();
    if (!t) return null;
    const m = /(\d+(?:\.\d+)?)/.exec(t);
    if (!m) return null;
    const amount = Number(m[1]);
    if (!Number.isFinite(amount) || amount <= 0) return null;
    let cur = currencyHint ? currencyId(currencyHint) : null;
    if (!cur) {
      const rest = (t.slice(0, m.index) + ' ' + t.slice(m.index + m[1].length)).replace(/[×≈~=:]|(?:^|\s)[xX](?=\s|$)/g, ' ').trim();
      cur = currencyId(rest);
    }
    if (!cur) return null;
    return { amount, currency: cur };
  }

  function median(arr) {
    if (!arr.length) return null;
    const a = arr.slice().sort((x, y) => x - y);
    const mid = Math.floor(a.length / 2);
    return a.length % 2 ? a[mid] : (a[mid - 1] + a[mid]) / 2;
  }

  // listings: [{ amount, currency } | null] in page order.
  // Returns { flagged:Set<index>, reference, divineRate, basis }.
  // Exalted/Divine are compared together only when a Divine→Exalted rate can be estimated from the
  // page itself (both currencies present); otherwise the dominant single currency is compared.
  function detectBait(listings, opts) {
    opts = opts || {};
    const minRows = opts.minRows || 6;
    const threshold = opts.threshold || 0.25;
    const res = { flagged: new Set(), reference: null, divineRate: null, basis: null };
    const priced = [];
    (listings || []).forEach((p, i) => { if (p && Number.isFinite(p.amount) && p.amount > 0 && p.currency) priced.push({ i, amount: p.amount, currency: p.currency }); });
    if (priced.length < minRows) return res;

    let values = null;
    const convertible = priced.filter((p) => p.currency === 'exalted' || p.currency === 'divine');
    if (convertible.length >= minRows) {
      const ex = convertible.filter((p) => p.currency === 'exalted').map((p) => p.amount).sort((a, b) => a - b);
      const dv = convertible.filter((p) => p.currency === 'divine').map((p) => p.amount).sort((a, b) => a - b);
      let rate = null;
      if (ex.length >= 2 && dv.length >= 1) {
        const upper = ex.slice(Math.floor(ex.length / 2));
        const r = median(upper) / median(dv); // exalted per divine
        if (Number.isFinite(r) && r >= 1) rate = r;
      }
      if (rate) {
        res.divineRate = rate;
        res.basis = 'mixed';
        values = convertible.map((p) => ({ i: p.i, v: p.currency === 'divine' ? p.amount * rate : p.amount }));
      } else {
        const dom = ex.length >= dv.length ? 'exalted' : 'divine';
        const grp = convertible.filter((p) => p.currency === dom);
        if (grp.length >= minRows) { res.basis = dom; values = grp.map((p) => ({ i: p.i, v: p.amount })); }
      }
    }
    if (!values) {
      const groups = new Map();
      for (const p of priced) { if (!groups.has(p.currency)) groups.set(p.currency, []); groups.get(p.currency).push(p); }
      let best = null;
      for (const g of groups.values()) if (!best || g.length > best.length) best = g;
      if (!best || best.length < minRows) return res;
      res.basis = best[0].currency;
      values = best.map((p) => ({ i: p.i, v: p.amount }));
    }
    const sorted = values.slice().sort((a, b) => a.v - b.v || a.i - b.i);
    const ref = sorted.slice(3, 15).map((x) => x.v);
    if (ref.length < 3) return res;
    const med = median(ref);
    res.reference = med;
    if (!(med > 0)) return res;
    // Leading low outliers only, at most the three cheapest.
    for (const x of sorted.slice(0, 3)) {
      if (x.v <= threshold * med) res.flagged.add(x.i);
      else break;
    }
    return res;
  }

  // ================================================================ item potential / total resistance
  function stripMarkup(s) {
    return String(s).replace(/\[([^\]|]*)\|([^\]]*)\]/g, '$2').replace(/\[([^\]]*)\]/g, '$1');
  }
  function avgRange(s) {
    const m = /(\d+(?:\.\d+)?)\s*[-–]\s*(\d+(?:\.\d+)?)/.exec(s);
    if (m) return (Number(m[1]) + Number(m[2])) / 2;
    const n = /(\d+(?:\.\d+)?)/.exec(s);
    return n ? Number(n[1]) : null;
  }
  function firstNum(s) { const m = /[+-]?(\d+(?:\.\d+)?)/.exec(s); return m ? Number(m[1]) : null; }

  // lines: visible text lines from one item card (properties + mods), English or Chinese.
  function parseItemLines(lines) {
    const it = { quality: 0, phys: null, ele: 0, chaos: 0, aps: null, armour: null, evasion: null, es: null,
      res: { fire: 0, cold: 0, lightning: 0 }, hasRes: false, isWeapon: false };
    for (const raw of lines || []) {
      const line = stripMarkup(raw).replace(/\u00a0/g, ' ').trim();
      if (!line) continue;
      let m;
      if ((m = /^(?:Quality|品質|品质)\s*[:：]\s*\+?(\d+(?:\.\d+)?)\s*%/i.exec(line))) { it.quality = Number(m[1]); continue; }
      if ((m = /^(?:Physical Damage|物理傷害|物理伤害)\s*[:：]\s*(.+)$/i.exec(line))) { it.phys = avgRange(m[1]); it.isWeapon = true; continue; }
      if ((m = /^(?:Elemental Damage|元素傷害|元素伤害)\s*[:：]\s*(.+)$/i.exec(line))) {
        for (const part of m[1].split(/[,，]/)) { const a = avgRange(part); if (a != null) it.ele += a; }
        it.isWeapon = true; continue;
      }
      if ((m = /^(?:Fire Damage|Cold Damage|Lightning Damage|火焰傷害|冰冷傷害|閃電傷害|火焰伤害|闪电伤害)\s*[:：]\s*(.+)$/i.exec(line))) { const a = avgRange(m[1]); if (a != null) it.ele += a; it.isWeapon = true; continue; }
      if ((m = /^(?:Chaos Damage|混沌傷害|混沌伤害)\s*[:：]\s*(.+)$/i.exec(line))) { const a = avgRange(m[1]); if (a != null) it.chaos += a; it.isWeapon = true; continue; }
      if ((m = /^(?:Attacks per Second|每秒攻擊次數|每秒攻击次数)\s*[:：]\s*(\d+(?:\.\d+)?)/i.exec(line))) { it.aps = Number(m[1]); continue; }
      if ((m = /^(?:Armour|護甲|护甲)\s*[:：]\s*(\d+)/i.exec(line))) { it.armour = Number(m[1]); continue; }
      if ((m = /^(?:Evasion Rating|閃避值|闪避值)\s*[:：]\s*(\d+)/i.exec(line))) { it.evasion = Number(m[1]); continue; }
      if ((m = /^(?:Energy Shield|能量護盾)\s*[:：]\s*(\d+)/i.exec(line))) { it.es = Number(m[1]); continue; }
      parseResLine(line, it);
    }
    return it;
  }
  function parseResLine(line, it) {
    if (/maximum|最大|上限|穿透|penetrat|minion|召喚物|召唤物|monsters?|怪物|enemies|敵人|敌人|ignore|無視|无视|against|受到/i.test(line)) return;
    if (!/resist|抗性/i.test(line)) return;
    const v0 = firstNum(line);
    if (v0 == null) return;
    const neg = /reduced|減少|减少/i.test(line) || /^\s*-/.test(line);
    const v = neg ? -v0 : v0;
    const en = line.toLowerCase();
    let hit = false;
    if (/all elemental resistances|all resistances|全部元素抗性|全元素抗性|所有元素抗性|全部抗性|所有抗性/.test(en)) {
      it.res.fire += v; it.res.cold += v; it.res.lightning += v; hit = true;
    } else {
      if (/fire|火焰/.test(en)) { it.res.fire += v; hit = true; }
      if (/cold|冰冷/.test(en)) { it.res.cold += v; hit = true; }
      if (/lightning|閃電|闪电/.test(en)) { it.res.lightning += v; hit = true; }
    }
    if (hit) it.hasRes = true;
  }

  function computePotential(it) {
    const out = [];
    if (it.isWeapon && it.aps && (it.phys != null || it.ele || it.chaos)) {
      const q = Math.max(0, it.quality || 0);
      const phys = it.phys || 0;
      const basePhys = phys / (1 + q / 100);
      const curDps = (phys + it.ele + it.chaos) * it.aps;
      const fullDps = (basePhys * (1 + Math.max(q, 20) / 100) + it.ele + it.chaos) * it.aps;
      out.push({ type: 'dps', current: Math.round(curDps), full20: Math.round(fullDps), quality: q, improvable: q < 20 && phys > 0 });
    }
    if (it.hasRes) {
      const total = it.res.fire + it.res.cold + it.res.lightning;
      out.push({ type: 'res', total: Math.round(total * 10) / 10, fire: it.res.fire, cold: it.res.cold, lightning: it.res.lightning });
    }
    const def = [];
    if (it.armour) def.push(['護甲', it.armour]);
    if (it.evasion) def.push(['閃避', it.evasion]);
    if (it.es) def.push(['能量護盾', it.es]);
    if (def.length) out.push({ type: 'def', parts: def, quality: it.quality || 0 });
    return out;
  }

  // ================================================================ presets
  const BUILTIN_PRESETS = [
    { id: 'b_life_res_armour', name: '高血三抗防具', desc: '稀有防具 · 最大生命 ≥70 · 火/冰/雷抗各 ≥25', query: { query: { status: { option: 'securable' }, stats: [{ type: 'and', filters: [
      { id: 'explicit.stat_3299347043', value: { min: 70 }, disabled: false },
      { id: 'explicit.stat_3372524247', value: { min: 25 }, disabled: false },
      { id: 'explicit.stat_4220027924', value: { min: 25 }, disabled: false },
      { id: 'explicit.stat_1671376347', value: { min: 25 }, disabled: false }] }], filters: { type_filters: { filters: { category: { option: 'armour' }, rarity: { option: 'rare' } } } } }, sort: { price: 'asc' } } },
    { id: 'b_spirit', name: '高精魂項鍊／護甲', desc: '精魂 ≥40', query: { query: { status: { option: 'securable' }, stats: [{ type: 'and', filters: [
      { id: 'explicit.stat_3981240776', value: { min: 40 }, disabled: false }] }] }, sort: { price: 'asc' } } },
    { id: 'b_skill_caster', name: '+技能等級法杖／長杖', desc: '施法武器 · 全部技能等級 ≥3', query: { query: { status: { option: 'securable' }, stats: [{ type: 'and', filters: [
      { id: 'explicit.stat_4283407333', value: { min: 3 }, disabled: false }] }], filters: { type_filters: { filters: { category: { option: 'weapon.caster' } } } } }, sort: { price: 'asc' } } },
    { id: 'b_ms_boots', name: '高跑速鞋', desc: '鞋子 · 移動速度 ≥25%', query: { query: { status: { option: 'securable' }, stats: [{ type: 'and', filters: [
      { id: 'explicit.stat_2250533757', value: { min: 25 }, disabled: false }] }], filters: { type_filters: { filters: { category: { option: 'armour.boots' } } } } }, sort: { price: 'asc' } } },
    { id: 'b_divine', name: '熱門通貨：神聖石', desc: '名稱 = Divine Orb', query: { query: { status: { option: 'securable' }, name: 'Divine Orb' }, sort: { price: 'asc' } } },
  ];

  function currentLeague() {
    try {
      const m = /\/trade2\/(?:search|exchange)\/poe2\/([^\/?#]+)/.exec(location.pathname);
      if (m && m[1]) return decodeURIComponent(m[1]);
    } catch (e) { /* ignore */ }
    return DEFAULT_LEAGUE;
  }
  function isTrade2Url(u) {
    try {
      const x = new URL(u, (typeof location !== 'undefined' ? location.origin : 'https://www.pathofexile.com'));
      return x.protocol === 'https:' && /(^|\.)pathofexile\.com$/.test(x.hostname) && x.pathname.startsWith('/trade2/');
    } catch (e) { return false; }
  }
  function presetUrl(p, league) {
    if (p && p.query) {
      const lg = league || currentLeague();
      return (typeof location !== 'undefined' ? location.origin : 'https://www.pathofexile.com') + '/trade2/search/poe2/' + encodeURIComponent(lg) + '?q=' + encodeURIComponent(JSON.stringify(p.query));
    }
    return p && p.url;
  }
  function sanitizePreset(p) {
    if (!p || typeof p !== 'object') return null;
    const name = String(p.name || '').trim().slice(0, 60);
    if (!name) return null;
    const out = { id: typeof p.id === 'string' && /^[\w-]{1,40}$/.test(p.id) ? p.id : ('p' + Date.now().toString(36) + Math.random().toString(36).slice(2, 7)), name };
    if (p.query && typeof p.query === 'object' && p.query.query && typeof p.query.query === 'object') {
      try { const s = JSON.stringify(p.query); if (s.length <= 20000) out.query = JSON.parse(s); } catch (e) { /* ignore */ }
    }
    if (typeof p.url === 'string' && isTrade2Url(p.url)) out.url = p.url.slice(0, 8000);
    if (!out.query && !out.url) return null;
    if (typeof p.league === 'string') out.league = p.league.slice(0, 80);
    out.savedAt = typeof p.savedAt === 'string' ? p.savedAt.slice(0, 40) : new Date().toISOString();
    return out;
  }
  function parseImport(text) {
    const j = JSON.parse(String(text || ''));
    const list = Array.isArray(j) ? j : (j && Array.isArray(j.presets) ? j.presets : null);
    if (!list) throw new Error('格式不正確：需要 presets 陣列');
    return list.slice(0, MAX_PRESETS).map(sanitizePreset).filter(Boolean);
  }

  // storage through the ISOLATED bridge (chrome.storage.local)
  const pendingStore = new Map();
  let storeSeq = 0;
  function storeCall(op, payload) {
    return new Promise((resolve) => {
      const id = 's' + (++storeSeq);
      pendingStore.set(id, resolve);
      try { window.postMessage(Object.assign({ [STORE_REQ]: 'req', id, op }, payload || {}), (typeof location !== 'undefined' ? location.origin : 'https://www.pathofexile.com')); } catch (e) { pendingStore.delete(id); resolve(null); }
      setTimeout(() => { if (pendingStore.has(id)) { pendingStore.delete(id); resolve(null); } }, 3000);
    });
  }
  if (typeof window !== 'undefined') window.addEventListener('message', (e) => {
    if (e.source !== window || !e.data || e.data[STORE_REQ] !== 'res') return;
    const r = pendingStore.get(e.data.id);
    if (r) { pendingStore.delete(e.data.id); r(e.data.data || null); }
  });

  // Remember the page's own latest search body (read-only; no new requests).
  let lastQuery = null;
  function rememberQuery(body) {
    try {
      if (typeof body !== 'string' || body.length > 50000) return;
      const j = JSON.parse(body);
      if (j && j.query && typeof j.query === 'object') lastQuery = j;
    } catch (e) { /* ignore */ }
  }
  function queryFromUrl() {
    try {
      const q = new URL(location.href).searchParams.get('q');
      if (q) { const j = JSON.parse(q); if (j && j.query) return j; }
    } catch (e) { /* ignore */ }
    return null;
  }
  if (typeof window !== 'undefined' && typeof window.fetch === 'function') {
    const prevFetch = window.fetch;
    window.fetch = function (input, init) {
      try {
        const url = typeof input === 'string' ? input : (input && input.url) || '';
        if (/\/api\/trade2\/search\//.test(url)) {
          if (init && typeof init.body === 'string') rememberQuery(init.body);
          else if (!init && typeof Request !== 'undefined' && input instanceof Request && input.method === 'POST') {
            input.clone().text().then(rememberQuery).catch(() => {});
          }
        }
      } catch (e) { /* ignore */ }
      return prevFetch.apply(this, arguments);
    };
  }
  if (typeof window !== 'undefined' && typeof XMLHttpRequest !== 'undefined') {
    const XO = XMLHttpRequest.prototype.open, XS = XMLHttpRequest.prototype.send;
    XMLHttpRequest.prototype.open = function (method, url) {
      try { this.__poe2zhV130Search = /\/api\/trade2\/search\//.test(String(url)); } catch (e) { /* ignore */ }
      return XO.apply(this, arguments);
    };
    XMLHttpRequest.prototype.send = function (body) {
      try { if (this.__poe2zhV130Search) rememberQuery(body); } catch (e) { /* ignore */ }
      return XS.apply(this, arguments);
    };
  }

  // ================================================================ UI (shadow DOM)
  const CSS = `
  :host { all: initial; }
  * { box-sizing: border-box; font-family: "Noto Sans TC","PingFang TC","Microsoft JhengHei","Microsoft YaHei",sans-serif; }
  .tab { position: fixed; right: 0; top: 38%; z-index: 2147483000; writing-mode: vertical-rl; padding: 10px 5px; border: 1px solid #6b5326; border-right: 0; border-radius: 8px 0 0 8px; background: #1d1812; color: #f0d9a0; font-size: 12px; cursor: pointer; letter-spacing: 2px; box-shadow: -2px 2px 8px rgba(0,0,0,.4); }
  .tab:hover { background: #2a2218; }
  .panel { position: fixed; right: 10px; top: 18%; z-index: 2147483000; width: 330px; max-height: 74vh; overflow: auto; background: #16130f; color: #efe6d6; border: 1px solid #4a3c20; border-radius: 10px; box-shadow: 0 6px 24px rgba(0,0,0,.55); font-size: 12px; display: none; }
  .panel.open { display: block; }
  .hd { display: flex; align-items: center; justify-content: space-between; padding: 8px 10px; border-bottom: 1px solid #2c261e; color: #f0d9a0; font-weight: 650; }
  .hd button { background: transparent; border: 0; color: #b7aa96; cursor: pointer; font-size: 14px; }
  .sec { padding: 8px 10px; border-bottom: 1px solid #2c261e; }
  .sec h4 { margin: 0 0 6px; font-size: 12px; color: #d8c7a6; font-weight: 600; }
  .row { display: flex; gap: 6px; align-items: center; flex-wrap: wrap; }
  input[type=text], textarea { width: 100%; background: #0b0a08; color: #eee; border: 1px solid #4a3c20; border-radius: 5px; padding: 5px 6px; font-size: 12px; }
  textarea { min-height: 70px; resize: vertical; }
  button.b { border: 0; border-radius: 6px; padding: 5px 8px; cursor: pointer; background: #8c6a32; color: #fff8ea; font-size: 12px; }
  button.b.s { background: #2d2822; color: #efe6d6; border: 1px solid #4a4034; }
  button.b:hover { filter: brightness(1.12); }
  ul { list-style: none; margin: 6px 0 0; padding: 0; }
  li { display: flex; align-items: center; gap: 6px; padding: 4px 0; border-top: 1px dashed #2c261e; }
  li .nm { flex: 1; cursor: pointer; color: #ffe3a0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  li .nm:hover { text-decoration: underline; }
  li .ds { color: #8d826a; font-size: 11px; display: block; }
  li button { padding: 2px 6px; font-size: 11px; }
  .chip { display: inline-block; padding: 2px 7px; border-radius: 10px; background: #5a4a12; color: #fff1a8; margin-bottom: 6px; }
  label.tg { display: flex; gap: 6px; align-items: center; cursor: pointer; margin: 3px 0; }
  input[type=checkbox] { accent-color: #c9a15b; }
  .msg { color: #9c907e; margin-top: 6px; min-height: 14px; }
  .muted { color: #8d826a; cursor: default; }
  `;
  const SUGG_CSS = `
  :host { all: initial; }
  .box { position: fixed; z-index: 2147483001; min-width: 260px; max-width: 480px; background: #16130f; color: #efe6d6; border: 1px solid #6b5326; border-radius: 6px; box-shadow: 0 4px 16px rgba(0,0,0,.5); font: 12px/1.4 "Noto Sans TC","PingFang TC","Microsoft JhengHei","Microsoft YaHei",sans-serif; display: none; }
  .box.open { display: block; }
  .tip { padding: 4px 8px; color: #9c907e; border-bottom: 1px solid #2c261e; }
  .it { padding: 5px 8px; cursor: pointer; display: flex; gap: 8px; align-items: baseline; }
  .it:hover, .it.sel { background: #2a2218; }
  .tw { color: #ffe3a0; }
  .en { color: #8d826a; font-size: 11px; }
  .al { color: #c9a15b; font-size: 11px; margin-left: auto; white-space: nowrap; }
  `;

  const state = { presets: [], baitEnabled: true, badgesEnabled: true, collapsed: true, baitCount: 0 };

  let host = null, root = null;
  const ui = {};
  function buildUI() {
    if (host || !document.documentElement) return;
    host = h('div', { id: 'poe2zh-v130-host' });
    root = host.attachShadow({ mode: 'open' });
    const st = document.createElement('style'); st.textContent = CSS; root.append(st);
    ui.tab = h('button', { class: 'tab', type: 'button', title: '搜尋預設 / 結果標記', onclick: () => togglePanel() }, '預設 · 標記');
    ui.panel = h('div', { class: 'panel' });
    ui.baitChip = h('span', { class: 'chip', text: '' });
    ui.baitChip.style.display = 'none';
    ui.nameInput = h('input', { type: 'text', placeholder: '預設名稱，例如：開荒高血三抗鞋', maxlength: '60' });
    ui.msg = h('div', { class: 'msg' });
    ui.userList = h('ul');
    ui.builtinList = h('ul');
    ui.io = h('textarea', { placeholder: '匯出的 JSON 會顯示在這裡；也可貼上朋友分享的 JSON 後按「匯入」' });
    ui.file = h('input', { type: 'file', accept: 'application/json,.json' });
    ui.file.style.display = 'none';
    ui.baitToggle = h('input', { type: 'checkbox' });
    ui.badgeToggle = h('input', { type: 'checkbox' });

    ui.panel.append(
      h('div', { class: 'hd' }, h('span', { text: '市集助手 v' + VERSION }), h('button', { type: 'button', title: '收合', onclick: () => togglePanel(false) }, '✕')),
      h('div', { class: 'sec' }, h('h4', { text: '結果頁標記（零額外請求）' }),
        h('div', { class: 'row' }, ui.baitChip),
        h('label', { class: 'tg' }, ui.baitToggle, '標記疑似釣魚低價'),
        h('label', { class: 'tg' }, ui.badgeToggle, '顯示總元素抗 / 滿品質潛力標籤')),
      h('div', { class: 'sec' }, h('h4', { text: '搜尋預設' }),
        ui.nameInput,
        h('div', { class: 'row', style: 'margin-top:6px' }, h('button', { class: 'b', type: 'button', onclick: saveCurrent }, '保存目前搜尋')),
        ui.userList),
      h('div', { class: 'sec' }, h('h4', { text: '內建範本（開荒 / 刷圖參考）' }), ui.builtinList),
      h('div', { class: 'sec' }, h('h4', { text: '匯入 / 匯出（分享給朋友）' }),
        ui.io,
        h('div', { class: 'row', style: 'margin-top:6px' },
          h('button', { class: 'b s', type: 'button', onclick: exportPresets }, '匯出到下方'),
          h('button', { class: 'b s', type: 'button', onclick: copyExport }, '複製'),
          h('button', { class: 'b s', type: 'button', onclick: downloadExport }, '下載 JSON'),
          h('button', { class: 'b s', type: 'button', onclick: () => ui.file.click() }, '上傳 JSON'),
          h('button', { class: 'b', type: 'button', onclick: importFromText }, '匯入'),
          ui.file),
        ui.msg),
    );
    root.append(ui.tab, ui.panel);
    document.documentElement.append(host);

    ui.baitToggle.addEventListener('change', () => { state.baitEnabled = ui.baitToggle.checked; persistSettings(); scheduleScan(); });
    ui.badgeToggle.addEventListener('change', () => { state.badgesEnabled = ui.badgeToggle.checked; persistSettings(); scheduleScan(); });
    ui.file.addEventListener('change', () => {
      const f = ui.file.files && ui.file.files[0];
      if (!f) return;
      if (f.size > 2 * 1024 * 1024) { say('檔案太大。'); return; }
      const rd = new FileReader();
      rd.onload = () => { ui.io.value = String(rd.result || ''); importFromText(); };
      rd.readAsText(f);
      ui.file.value = '';
    });
    for (const b of BUILTIN_PRESETS) {
      ui.builtinList.append(h('li', {},
        h('span', { class: 'nm', title: '套用此內建範本', onclick: () => restore(b) }, b.name, h('span', { class: 'ds', text: '內建範本 · ' + b.desc }))));
    }
    renderPresets();
    syncToggles();
  }
  function togglePanel(open) {
    if (!ui.panel) return;
    const want = open == null ? !ui.panel.classList.contains('open') : !!open;
    ui.panel.classList.toggle('open', want);
    ui.tab.style.display = want ? 'none' : '';
    state.collapsed = !want;
    persistSettings();
  }
  function say(t) { if (ui.msg) ui.msg.textContent = t || ''; }
  function syncToggles() {
    if (!ui.baitToggle) return;
    ui.baitToggle.checked = state.baitEnabled;
    ui.badgeToggle.checked = state.badgesEnabled;
    const show = state.baitEnabled && state.baitCount > 0;
    ui.baitChip.style.display = show ? '' : 'none';
    ui.baitChip.textContent = '已標記 ' + state.baitCount + ' 筆疑似釣魚單';
    ui.tab.textContent = show ? ('預設 · ⚠' + state.baitCount) : '預設 · 標記';
  }
  function renderPresets() {
    if (!ui.userList) return;
    clear(ui.userList);
    if (!state.presets.length) {
      ui.userList.append(h('li', { class: 'muted', text: '尚未保存預設。設定好篩選並搜尋後，輸入名稱按「保存目前搜尋」。' }));
      return;
    }
    for (const p of state.presets) {
      ui.userList.append(h('li', {},
        h('span', { class: 'nm', title: '一鍵還原', onclick: () => restore(p) }, p.name),
        h('button', { class: 'b s', type: 'button', onclick: () => restore(p) }, '還原'),
        h('button', { class: 'b s', type: 'button', title: '刪除', onclick: () => deletePreset(p.id) }, '刪除')));
    }
  }
  function persistPresets() { return storeCall('set', { data: { v130Presets: state.presets } }); }
  function persistSettings() { storeCall('set', { data: { v130Settings: { baitEnabled: state.baitEnabled, badgesEnabled: state.badgesEnabled, collapsed: state.collapsed } } }); }

  async function saveCurrent() {
    const name = (ui.nameInput.value || '').trim();
    if (!name) { say('請先輸入預設名稱。'); return; }
    const q = queryFromUrl() || lastQuery;
    const url = location.href.split('#')[0];
    const p = sanitizePreset({ name, query: q || undefined, url, league: currentLeague() });
    if (!p) { say('目前頁面不是可保存的市集搜尋。'); return; }
    state.presets = state.presets.filter((x) => x.name !== name);
    state.presets.unshift(p);
    if (state.presets.length > MAX_PRESETS) state.presets.length = MAX_PRESETS;
    await persistPresets();
    ui.nameInput.value = '';
    renderPresets();
    say(q ? '已保存「' + name + '」（含完整篩選條件）。' : '已保存「' + name + '」（目前網址；建議先按搜尋再保存）。');
  }
  function restore(p) {
    const u = presetUrl(p);
    if (!u || !isTrade2Url(u)) { say('此預設的連結無效。'); return; }
    location.assign(u);
  }
  async function deletePreset(id) {
    state.presets = state.presets.filter((x) => x.id !== id);
    await persistPresets();
    renderPresets();
    say('已刪除。');
  }
  function exportJson() {
    return JSON.stringify({ format: PRESET_FORMAT, version: 1, exportedAt: new Date().toISOString(), presets: state.presets }, null, 2);
  }
  function exportPresets() { ui.io.value = exportJson(); say('已匯出 ' + state.presets.length + ' 個預設。'); }
  async function copyExport() {
    ui.io.value = exportJson();
    try { await navigator.clipboard.writeText(ui.io.value); say('已複製到剪貼簿。'); }
    catch (e) { try { ui.io.select(); } catch (_) { /* ignore */ } say('請手動複製下方文字。'); }
  }
  function downloadExport() {
    const blob = new Blob([exportJson()], { type: 'application/json' });
    const a = h('a', { href: URL.createObjectURL(blob), download: 'poe2-trade-zh-presets.json' });
    root.append(a); a.click(); a.remove();
    setTimeout(() => URL.revokeObjectURL(a.href), 2000);
    say('已下載 JSON。');
  }
  async function importFromText() {
    let list;
    try { list = parseImport(ui.io.value || ''); } catch (e) { say('匯入失敗：' + ((e && e.message) || e)); return; }
    if (!list.length) { say('沒有可匯入的有效預設。'); return; }
    const names = new Set(list.map((p) => p.name));
    state.presets = list.concat(state.presets.filter((p) => !names.has(p.name))).slice(0, MAX_PRESETS);
    await persistPresets();
    renderPresets();
    say('已匯入 ' + list.length + ' 個預設。');
  }

  // ---------------------------------------------------------------- slang suggestion box
  let suggHost = null, suggRoot = null, suggBox = null, suggItems = [], suggSel = -1, suggInput = null;
  function buildSugg() {
    if (suggHost || !document.documentElement) return;
    suggHost = h('div', { id: 'poe2zh-v130-sugg' });
    suggRoot = suggHost.attachShadow({ mode: 'open' });
    const st = document.createElement('style'); st.textContent = SUGG_CSS; suggRoot.append(st);
    suggBox = h('div', { class: 'box' });
    suggRoot.append(suggBox);
    document.documentElement.append(suggHost);
  }
  function hideSugg() { if (suggBox) suggBox.classList.remove('open'); suggItems = []; suggSel = -1; suggInput = null; }
  function isStatFilterInput(el) {
    if (!el || el.tagName !== 'INPUT') return false;
    const t = (el.getAttribute('type') || 'text').toLowerCase();
    if (t !== 'text' && t !== 'search') return false;
    const ph = (el.getAttribute('placeholder') || '').trim();
    if (/Add Stat Filter|新增詞綴篩選|Stat Group|詞綴群組/i.test(ph)) return true;
    // Fallback: stat rows live in the stat filter group and are multiselect inputs.
    if (el.closest && el.closest('.multiselect') && el.closest('[class*="stat"]')) return true;
    return false;
  }
  function isItemSearchInput(el) {
    if (!el || el.tagName !== 'INPUT') return false;
    const ph = (el.getAttribute('placeholder') || '').trim();
    return /Search Items|搜尋物品/i.test(ph);
  }
  function showSugg(el) {
    buildSugg();
    if (!suggBox) return;
    const v = el.value || '';
    const statMode = isStatFilterInput(el);
    const itemMode = !statMode && isItemSearchInput(el);
    if (!statMode && !itemMode) { hideSugg(); return; }
    if (!v.trim() || v.length > 24) { hideSugg(); return; }
    const res = lookupSlang(v)
      .map((r) => Object.assign({}, r, { targets: r.targets.filter((t) => (statMode ? t.kind === 'stat' : t.kind !== 'stat')) }))
      .filter((r) => r.targets.length);
    if (!res.length) { hideSugg(); return; }
    clear(suggBox);
    suggBox.append(h('div', { class: 'tip', text: '俗稱 / 簡寫 → 官方詞條（點選，或按 Tab 填入第一項）' }));
    suggItems = [];
    const english = readCfg().mode === 'off';
    outer:
    for (const r of res) {
      for (const t of r.targets) {
        if (suggItems.some((x) => x.t.kind === t.kind && x.t.en === t.en)) continue;
        const item = h('div', { class: 'it' },
          h('span', { class: 'tw', text: english ? t.en : t.tw }),
          h('span', { class: 'en', text: english ? t.tw : t.en }),
          h('span', { class: 'al', text: r.alias }));
        item.addEventListener('mousedown', (e) => { e.preventDefault(); applySugg(el, t); });
        suggBox.append(item);
        suggItems.push({ t, node: item });
        if (suggItems.length >= 10) break outer;
      }
    }
    if (!suggItems.length) { hideSugg(); return; }
    const rc = el.getBoundingClientRect();
    suggBox.style.left = Math.max(4, rc.left) + 'px';
    suggBox.style.top = (rc.bottom + 2) + 'px';
    suggBox.style.minWidth = Math.max(260, rc.width) + 'px';
    suggBox.classList.add('open');
    suggInput = el;
    suggSel = -1;
  }
  function setNativeValue(el, v) {
    const desc = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value');
    desc.set.call(el, v);
    el.dispatchEvent(new Event('input', { bubbles: true }));
  }
  function applySugg(el, t) {
    setNativeValue(el, fillTextFor(t, readCfg().mode === 'off'));
    hideSugg();
    try { el.focus(); } catch (e) { /* ignore */ }
  }
  function installSlang() {
    document.addEventListener('input', (e) => {
      if (e.isComposing) return;
      const el = e.target;
      if (el && el.tagName === 'INPUT') setTimeout(() => showSugg(el), 0);
    }, false);
    document.addEventListener('focusin', (e) => { if (e.target && e.target.tagName === 'INPUT' && e.target.value) showSugg(e.target); });
    document.addEventListener('focusout', () => { setTimeout(() => { if (!suggInput || document.activeElement !== suggInput) hideSugg(); }, 150); });
    document.addEventListener('keydown', (e) => {
      if (!suggBox || !suggBox.classList.contains('open') || !suggItems.length) return;
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
        e.preventDefault();
        suggSel = (suggSel + (e.key === 'ArrowDown' ? 1 : -1) + suggItems.length) % suggItems.length;
        suggItems.forEach((x, i) => x.node.classList.toggle('sel', i === suggSel));
      } else if ((e.key === 'Tab' || (e.key === 'Enter' && suggSel >= 0)) && suggInput) {
        const pick = suggItems[suggSel >= 0 ? suggSel : 0];
        e.preventDefault(); e.stopPropagation();
        applySugg(suggInput, pick.t);
      } else if (e.key === 'Escape') {
        hideSugg();
      }
    }, true);
    window.addEventListener('scroll', hideSugg, true);
  }

  // ---------------------------------------------------------------- results scan (read-only)
  const ROW_SEL = '.resultset .row';
  function ownNode(n) {
    return n && n.nodeType === 1 && n.classList && (n.classList.contains('poe2zh-v130-pill') || n.classList.contains('poe2zh-v130-badge'));
  }
  function textWithoutOwn(el) {
    let text = '';
    for (const n of el.childNodes) { if (!ownNode(n)) text += n.textContent || ''; }
    return text;
  }
  function rowPrice(row) {
    const right = row.querySelector(':scope > .right') || row.querySelector('.right');
    if (!right) return null;
    const box = right.querySelector('.price');
    if (!box) return null;
    const img = box.querySelector('img[alt], img[title], [data-tooltip]');
    const hint = img ? (img.getAttribute('alt') || img.getAttribute('title') || img.getAttribute('data-tooltip')) : null;
    const text = textWithoutOwn(box);
    let p = parsePriceText(text, hint);
    if (!p) {
      const ct = box.querySelector('.currency-text, .currency-name') || right.querySelector('.currency-text, .currency-name');
      if (ct) p = parsePriceText(text + ' ' + ct.textContent, null);
    }
    return p;
  }
  function itemLines(row) {
    const pop = row.querySelector('.item-popup') || row.querySelector('.middle');
    if (!pop) return null;
    const lines = [];
    for (const p of pop.querySelectorAll('.item-property')) lines.push(textWithoutOwn(p));
    for (const m of pop.querySelectorAll('.item-mod')) {
      const parts = m.querySelectorAll(':scope > .lc');
      if (parts.length) { for (const x of parts) if (!x.classList.contains('l')) lines.push(x.textContent || ''); }
      else lines.push(m.textContent || '');
    }
    return lines;
  }
  function setPill(container, cls, text, title) {
    let pill = container.querySelector(':scope > .' + cls);
    if (!text) { if (pill) pill.remove(); return; }
    if (!pill) { pill = h('span', { class: cls }); container.append(pill); }
    if (pill.textContent !== text) pill.textContent = text;
    if (title && pill.getAttribute('title') !== title) pill.setAttribute('title', title);
  }
  function scanResults() {
    if (!document.body) return;
    const rows = Array.from(document.querySelectorAll(ROW_SEL)).filter((r) => !r.closest('.resultset.exchange') && !r.classList.contains('row-total') && r.querySelector('.item-popup, .middle'));
    const prices = rows.map(rowPrice);
    const det = state.baitEnabled ? detectBait(prices) : { flagged: new Set() };
    let count = 0;
    rows.forEach((row, i) => {
      const bait = det.flagged.has(i);
      row.classList.toggle('poe2zh-v130-bait', bait);
      const right = row.querySelector(':scope > .right') || row.querySelector('.right');
      const priceBox = right && right.querySelector('.price');
      if (priceBox) setPill(priceBox, 'poe2zh-v130-pill', bait ? '疑似釣魚低價' : '', '明顯低於本頁其他已載入刊登的價格，可能是釣魚單，請自行確認');
      if (bait) count++;
    });
    state.baitCount = count;
    for (const row of rows) {
      const pop = row.querySelector('.item-popup .item-popup__content') || row.querySelector('.item-popup') || row.querySelector('.middle');
      if (!pop) continue;
      if (!state.badgesEnabled) { setPill(pop, 'poe2zh-v130-badge', ''); continue; }
      const lines = itemLines(row);
      if (!lines || !lines.length) continue;
      const pots = computePotential(parseItemLines(lines));
      const parts = [], titles = [];
      for (const p of pots) {
        if (p.type === 'res' && p.total !== 0) {
          parts.push('總元素抗 ' + p.total + '%');
          titles.push('火焰 ' + p.fire + '% / 冰冷 ' + p.cold + '% / 閃電 ' + p.lightning + '%（全元素抗性已分別計入）');
        }
        if (p.type === 'dps') {
          if (p.improvable) { parts.push('滿20品理論 DPS ~' + p.full20); titles.push('目前品質 ' + p.quality + '%，目前 DPS 約 ' + p.current + '；只計算品質提升到 20%，不含符文 / 靈魂核心'); }
          else { parts.push('DPS ~' + p.current); titles.push('依卡片顯示的傷害與每秒攻擊次數計算'); }
        }
      }
      setPill(pop, 'poe2zh-v130-badge', parts.join(' · '), titles.join('；'));
    }
    syncToggles();
  }
  const scheduleScan = debounce(() => { try { scanResults(); } catch (e) { /* ignore */ } }, 250);

  function isOurs(n) {
    const el = n && (n.nodeType === 1 ? n : n.parentNode);
    return !!(el && el.closest && el.closest('#poe2zh-v130-host, #poe2zh-v130-sugg, #poe2zh-price-host'));
  }
  function startObserver() {
    if (!document.documentElement) { setTimeout(startObserver, 20); return; }
    const mo = new MutationObserver((muts) => {
      for (const m of muts) {
        if (isOurs(m.target)) continue;
        if (ownNode(m.target)) continue;
        if (m.type === 'childList') {
          const added = Array.from(m.addedNodes), removed = Array.from(m.removedNodes);
          if ((added.length || removed.length) && added.every(ownNode) && removed.every(ownNode)) continue;
        }
        const t = m.target.nodeType === 1 ? m.target : m.target.parentNode;
        if (t && t.closest && t.closest('.resultset, .results')) { scheduleScan(); return; }
        if (m.type === 'childList' && Array.from(m.addedNodes).some((n) => n.nodeType === 1 && ((n.matches && n.matches('.resultset, .results, .row')) || (n.querySelector && n.querySelector('.resultset'))))) { scheduleScan(); return; }
      }
    });
    mo.observe(document.documentElement, { childList: true, subtree: true, characterData: true });
    scheduleScan();
  }

  async function loadState() {
    const data = await storeCall('get', { keys: ['v130Presets', 'v130Settings'] });
    if (data) {
      if (Array.isArray(data.v130Presets)) state.presets = data.v130Presets.map(sanitizePreset).filter(Boolean);
      const s = data.v130Settings || {};
      if (typeof s.baitEnabled === 'boolean') state.baitEnabled = s.baitEnabled;
      if (typeof s.badgesEnabled === 'boolean') state.badgesEnabled = s.badgesEnabled;
      if (typeof s.collapsed === 'boolean') state.collapsed = s.collapsed;
    }
    renderPresets();
    syncToggles();
    if (!state.collapsed) togglePanel(true);
    scheduleScan();
  }

  function boot() {
    if (!/\/trade2\//.test(location.pathname)) return;
    buildUI();
    installSlang();
    startObserver();
    loadState();
  }
  if (typeof document !== 'undefined' && typeof window !== 'undefined') {
    if (document.documentElement) boot();
    else document.addEventListener('readystatechange', () => { if (document.documentElement) boot(); }, { once: true });
  }

  globalThis.__poe2zhV130 = {
    VERSION, SLANG, BUILTIN_PRESETS, lookupSlang, verifyTarget, s2t, normAlias, fillTextFor,
    parsePriceText, detectBait, parseItemLines, computePotential, sanitizePreset, parseImport, presetUrl, isTrade2Url,
    scanResults, state,
  };
})();
