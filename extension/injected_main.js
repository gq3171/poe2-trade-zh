// PoE2 國際服市集繁中漢化 — MAIN world, document_start.
// Rewrites trade2 API responses (data/stats, data/items, data/static, data/filters, fetch)
// into official zh-TW, reverse-maps Chinese item name/type in search requests back to English,
// converts Simplified input to Traditional, and translates static UI chrome.
(() => {
  'use strict';
  if (window.__poe2zhMainInstalled) return;
  window.__poe2zhMainInstalled = true;

  const CFG_KEY = '__poe2_zh_cfg__';
  const DEFAULT_CFG = { enabled: true, mode: 'zh', s2tInput: true };

  // ---------------------------------------------------------------- config
  function readCfg() {
    let c = {};
    try { c = JSON.parse(localStorage.getItem(CFG_KEY) || '{}') || {}; } catch (e) { c = {}; }
    const out = Object.assign({}, DEFAULT_CFG, c);
    if (!out.enabled) out.mode = 'off';
    if (!['zh', 'bilingual', 'off'].includes(out.mode)) out.mode = 'zh';
    return out;
  }
  let cfg = readCfg();
  const active = () => cfg.mode !== 'off';
  const bilingual = () => cfg.mode === 'bilingual';

  // ---------------------------------------------------------------- dictionary
  let D = null;
  let IDX = null;

  function stripMarkup(s) {
    return String(s).replace(/\[([^\]|]*)\|([^\]]*)\]/g, '$2').replace(/\[([^\]]*)\]/g, '$1');
  }
  const NUM_RE = /[+-]?\d+(?:\.\d+)?/g;
  function normKey(s) {
    return stripMarkup(s).replace(/\r/g, '').replace(NUM_RE, '#').replace(/\s+/g, ' ').trim().toLowerCase();
  }
  function escRe(s) { return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'); }

  function prepare(dict) {
    D = dict;
    const tplById = Object.create(null);
    const add = (id, en, tw) => {
      if (!en || !tw) return;
      (tplById[id] || (tplById[id] = [])).push([en, tw]);
    };
    for (const [id, tw] of Object.entries(D.stats.byId || {})) {
      // English text for byId is recovered from templates map (en -> tw) below if needed
      tplById[id] = tplById[id] || [];
      tplById[id].push([null, tw]);
    }
    for (const [id, m] of Object.entries(D.stats.variants || {})) {
      tplById[id] = [];
      for (const [en, tw] of Object.entries(m)) add(id, en, tw);
    }
    // fill English text for non-variant ids from templates (tw -> en reverse not unique), so store enById if present
    if (D.stats.enById) {
      for (const [id, en] of Object.entries(D.stats.enById)) {
        if (tplById[id]) for (const p of tplById[id]) if (p[0] == null) p[0] = en;
      }
    }
    const tplByKey = new Map();
    const putKey = (k, pair) => {
      if (!k) return;
      if (!tplByKey.has(k)) tplByKey.set(k, []);
      tplByKey.get(k).push(pair);
    };
    for (const [en, tw] of Object.entries(D.templates || {})) {
      const pair = [en, tw];
      putKey(normKey(en), pair);
      const stripped = en.replace(/\s*\([^)]*\)\s*$/, '');
      if (stripped !== en) putKey(normKey(stripped), pair);
      const noBond = en.replace(/^Bonded:\s*/i, '');
      if (noBond !== en) {
        putKey(normKey(noBond), [noBond, tw.replace(/^命定[:：]\s*/, '')]);
        const nb2 = noBond.replace(/\s*\([^)]*\)\s*$/, '');
        if (nb2 !== noBond) putKey(normKey(nb2), [noBond, tw.replace(/^命定[:：]\s*/, '')]);
      }
    }
    const ui = Object.assign(Object.create(null), D.ui || {}, D.filterUi || {}, D.leagues || {});
    // group labels from stats/static/items
    for (const src of [D.static.labels || {}, D.items.labels || {}]) {
      for (const [en, tw] of Object.entries(src)) if (!(en in ui)) ui[en] = tw;
    }
    IDX = { tplById, tplByKey, ui };
  }

  function bi(tw, en) {
    if (!bilingual() || !en || !tw || tw === en) return tw;
    if (/[\u3400-\u9fff]/.test(en) === false && tw.includes('(' + en + ')')) return tw;
    return tw + ' (' + en + ')';
  }

  // ---------------------------------------------------------------- stats / static / filters / items
  function statTw(id, enText) {
    const v = D.stats.variants && D.stats.variants[id];
    if (v && Object.prototype.hasOwnProperty.call(v, enText)) return v[enText];
    const t = D.stats.byId && D.stats.byId[id];
    if (t) return t;
    if (v) { const vals = Object.values(v); if (vals.length) return vals[0]; }
    return null;
  }

  function tStats(j) {
    for (const g of j.result || []) {
      const lab = D.stats.labels && D.stats.labels[g.id];
      if (lab && g.label) g.label = bi(lab, g.label);
      for (const e of g.entries || []) {
        const z = statTw(e.id, e.text);
        if (z) e.text = bi(z, e.text);
        const opts = e.option && e.option.options;
        if (Array.isArray(opts)) {
          for (const o of opts) {
            const zo = D.stats.statOptions && D.stats.statOptions[e.id] && D.stats.statOptions[e.id][String(o.id)];
            if (zo && o.text) o.text = bi(zo, o.text);
          }
        }
      }
    }
  }

  function tStatic(j) {
    for (const g of j.result || []) {
      const lab = g.label && D.static.labels[g.label];
      if (lab) g.label = bi(lab, g.label);
      for (const e of g.entries || []) {
        if (!e.text) continue;
        if (e.id === 'sep') {
          const z = D.static.sep[e.text];
          if (z) e.text = bi(z, e.text);
          continue;
        }
        const z = D.static.ids[e.id];
        if (z) e.text = bi(z, e.text);
      }
    }
  }

  function tFilters(j) {
    const F = D.filters || {};
    for (const g of j.result || []) {
      if (g.title && F.titles && F.titles[g.id]) g.title = bi(F.titles[g.id], g.title);
      for (const f of g.filters || []) {
        const key = g.id + '|' + f.id;
        if (f.text && F.texts && F.texts[key]) f.text = bi(F.texts[key], f.text);
        if (f.tip && F.tips && F.tips[key]) f.tip = bi(F.tips[key], f.tip);
        const opts = f.option && f.option.options;
        if (Array.isArray(opts)) {
          for (const o of opts) {
            const z = F.opts && F.opts[key + '|' + String(o.id)];
            if (z && o.text) o.text = bi(z, o.text);
          }
        }
      }
    }
  }

  // Only the display field `text` is rewritten. `name` and `type` stay English because the site
  // submits them verbatim in POST /api/trade2/search. (Reverse mapping below is a safety net.)
  function tItems(j) {
    const I = D.items;
    for (const g of j.result || []) {
      if (g.label && I.labels[g.label]) g.label = bi(I.labels[g.label], g.label);
      for (const e of g.entries || []) {
        const en = e.text || e.type;
        if (!en) continue;
        let z = null;
        if (e.name) {
          z = I.full[e.text] || null;
          if (!z) {
            const zn = I.names[e.name], zt = I.base[e.type];
            if (zn || zt) {
              const prefix = e.name + ' ' + e.type;
              const suffix = e.text && e.text.startsWith(prefix) ? e.text.slice(prefix.length) : '';
              z = (zn || e.name) + ' ' + (zt || e.type) + suffix.replace('(Legacy)', '(舊版)');
            }
          }
        } else {
          z = I.base[e.type] || null;
          if (z && e.text && e.text !== e.type && e.text.startsWith(e.type)) z = z + e.text.slice(e.type.length);
        }
        if (z && z !== en) e.text = bi(z, en);
      }
    }
  }

  // ---------------------------------------------------------------- item cards (fetch)
  const SWAPS = [
    [/\breduced\b/g, 'increased', '增加', '減少'],
    [/\bincreased\b/g, 'reduced', '減少', '增加'],
    [/\bless\b/g, 'more', '更多', '更少'],
    [/\bmore\b/g, 'less', '更少', '更多'],
  ];

  function templateFor(id, clean) {
    const list = id && IDX.tplById[id];
    const key = normKey(clean);
    if (list && list.length) {
      if (list.length === 1 && list[0][0] == null) return list[0];
      for (const p of list) if (p[0] != null && normKey(p[0]) === key) return p;
      for (const p of list) {
        if (p[0] == null) continue;
        // Area/Map wording differences
        const a = normKey(p[0]).replace(/\b(area|map)\b/g, '@');
        const b = key.replace(/\b(area|map)\b/g, '@');
        if (a === b) return p;
      }
      if (list.length === 1) return list[0];
    }
    const byKey = IDX.tplByKey.get(key);
    if (byKey && byKey.length) return byKey[0];
    return null;
  }

  function fillTemplate(tw, nums) {
    let i = 0;
    let ok = true;
    const out = tw.replace(/#/g, () => {
      if (i >= nums.length) { ok = false; return '#'; }
      return nums[i++];
    });
    return ok ? out : null;
  }

  const SLOT_HEADERS = {
    'Bonded': '命定', 'Martial Weapon': '武術武器', 'Wand or Staff': '法杖或長杖',
    'Armour': '護甲', 'Helmets': '頭盔', 'Helmet': '頭盔', 'All Equipment': '所有裝備',
    'Gloves': '手套', 'Boots': '鞋子', 'Weapon': '武器', 'Weapons': '武器',
    'Shield': '盾牌', 'Quiver': '箭袋', 'Jewellery': '飾品', 'Ring': '戒指', 'Amulet': '項鍊',
  };

  function stripLocalTag(tw, clean) {
    if (!tw) return tw;
    if (/\(Local\)/i.test(clean)) return tw;
    return tw.replace(/\s*[（(]部分[）)]/g, '').replace(/\s*[（(]區域[）)]/g, '');
  }

  function translatePrefixed(clean, hash) {
    const m = /^(.{1,40}?)[:：]\s*(.*)$/.exec(clean.trim());
    if (!m) return null;
    const head = m[1].trim();
    const rest = m[2].trim();
    const zh = SLOT_HEADERS[head] || (D.props && D.props[head]) || null;
    if (!zh && !rest) return null;
    if (!rest) return zh ? zh + '：' : null;
    const body = translateLine(rest, hash);
    if (!body && !zh) return null;
    return (zh || head) + '：' + (body || rest);
  }

  function translateLine(desc, hash) {
    if (typeof desc !== 'string' || !desc) return null;
    const id = hash ? String(hash).replace(/^stat\./, '') : null;
    const lines = desc.split('\n');
    const cleanAll = stripMarkup(desc).replace(/\r/g, '');
    // try whole text first (multi-line templates)
    let tpl = templateFor(id, cleanAll);
    if (tpl && (cleanAll.includes('\n') || lines.length === 1)) {
      const r = applyTpl(tpl, cleanAll);
      if (r) return r;
    }
    if (lines.length > 1) {
      let changed = false;
      const out = lines.map((ln) => {
        const c = stripMarkup(ln).replace(/\r/g, '');
        if (!c.trim()) return c;
        const t = templateFor(id, c) || templateFor(null, c);
        const r = t && applyTpl(t, c);
        if (r) { changed = true; return r; }
        const s = simpleFallback(c);
        if (s) { changed = true; return s; }
        return c;
      });
      return changed ? out.join('\n') : null;
    }
    if (tpl) {
      const r = applyTpl(tpl, cleanAll);
      if (r) return r;
    }
    const t2 = templateFor(null, cleanAll);
    if (t2) {
      const r = applyTpl(t2, cleanAll);
      if (r) return r;
    }
    const fb = simpleFallback(cleanAll);
    if (fb) return fb;
    if (!cleanAll.includes('\n')) {
      const pre = translatePrefixed(cleanAll, hash);
      if (pre) return pre;
    }
    return null;
  }

  function applyTpl(tpl, clean) {
    const [en, tw] = tpl;
    const nums = clean.match(NUM_RE) || [];
    let z = fillTemplate(tw, nums);
    if (z == null) return null;
    if (en) {
      // handle reduced/less inversions: English line says reduced but template says increased
      for (const [reNeg, posWord, zhPos, zhNeg] of SWAPS) {
        reNeg.lastIndex = 0;
        const lineNeg = reNeg.test(clean);
        const tplNeg = new RegExp(reNeg.source).test(en);
        if (lineNeg && !tplNeg && z.includes(zhPos)) z = z.replace(zhPos, zhNeg);
      }
    }
    return stripLocalTag(z, clean);
  }

  function simpleFallback(clean) {
    let m = /^Creates a Skill Gem or Level an existing gem to level (\d+)$/i.exec(clean.trim());
    if (m) return '製造一個技能寶石或將現有的寶石升級至等級 ' + m[1];
    m = /^Creates a Persistent Skill Gem or Level an existing gem to Level (\d+)$/i.exec(clean.trim());
    if (m) return '製造一個精魂寶石或將現有的寶石升級至等級 ' + m[1];
    m = /^Creates a Support Gem or Level an existing gem to level (\d+)$/i.exec(clean.trim());
    if (m) return '製造一個輔助寶石或將現有的寶石升級至等級 ' + m[1];
    return null;
  }

  function propName(name) {
    if (typeof name !== 'string' || !name) return name;
    const clean = stripMarkup(name);
    const z = (D.props && D.props[clean]) || IDX.ui[clean] || D.items.base[clean];
    if (z) return bi(z, clean);
    if (clean.includes(',')) {
      const parts = clean.split(/,\s*/);
      const zs = parts.map((p) => (D.props && D.props[p]) || p);
      if (zs.some((p, i) => p !== parts[i])) return zs.join(', ');
    }
    return clean;
  }

  function translateProps(list) {
    if (!Array.isArray(list)) return;
    for (const p of list) {
      if (!p || typeof p !== 'object') continue;
      if (typeof p.name === 'string') p.name = propName(p.name);
      if (Array.isArray(p.values)) {
        for (const v of p.values) {
          if (Array.isArray(v) && typeof v[0] === 'string') {
            const c = stripMarkup(v[0]);
            const z = (D.props && D.props[c]) || null;
            v[0] = z ? bi(z, c) : c.replace(/\bMana\b/, '魔力').replace(/\bWard\b/, '符文保護').replace(/\(Max\)/, '(最大)').replace(/uses\)/, '次使用)').replace(/use\)/, '次使用)');
          }
        }
      }
    }
  }

  function translateName(it) {
    const I = D.items;
    const origName = it.name, origType = it.typeLine, origBase = it.baseType;
    let zBase = origBase && I.base[origBase];
    if (!zBase && origBase) {
      // magic items: baseType is plain; rare: same
      zBase = null;
    }
    if (origName) {
      const zn = I.names[origName];
      if (zn) it.name = bi(zn, origName);
    }
    if (zBase) it.baseType = bi(zBase, origBase);
    if (typeof origType === 'string' && origType) {
      let z = null;
      if (origName && origType === origName) {
        z = I.names[origName] || null;
      } else if (origType === origBase) {
        z = zBase;
      } else if (I.base[origType]) {
        z = I.base[origType];
      } else if (origBase && zBase && origType.includes(origBase)) {
        // magic items: "<prefix> <base> <suffix>" — translate the base portion only
        z = origType.replace(origBase, zBase);
      } else if (origName && origBase && origType === origName + ' ' + origBase) {
        z = (I.names[origName] || origName) + ' ' + (zBase || origBase);
      }
      if (!z) {
        const m = /^(.*) \(Level (\d+)\)$/.exec(origType);
        if (m && I.base[origType]) z = I.base[origType];
      }
      if (z) it.typeLine = bi(z, origType);
    }
  }

  function translateItem(it, depth) {
    if (!it || typeof it !== 'object' || depth > 4) return;
    translateName(it);
    for (const k of Object.keys(it)) {
      if (/Mods$/.test(k) && Array.isArray(it[k])) {
        it[k] = it[k].map((m) => {
          if (typeof m === 'string') {
            const z = translateLine(m, null);
            return z ? bi(z, stripMarkup(m)) : stripMarkup(m);
          }
          if (m && typeof m === 'object' && typeof m.description === 'string') {
            const z = translateLine(m.description, m.hash);
            const clean = stripMarkup(m.description);
            return Object.assign({}, m, { description: z ? bi(z, clean) : clean });
          }
          return m;
        });
      }
    }
    translateProps(it.properties);
    translateProps(it.additionalProperties);
    translateProps(it.requirements);
    translateProps(it.nextLevelRequirements);
    translateProps(it.weaponRequirements);
    translateProps(it.grantedSkills);
    if (Array.isArray(it.grantedSkills)) {
      for (const g of it.grantedSkills) {
        if (!g || !Array.isArray(g.values)) continue;
        for (const v of g.values) {
          if (!Array.isArray(v) || typeof v[0] !== 'string') continue;
          let txt = stripMarkup(v[0]);
          const m = /^Level\s+(\d+)\s+(.+)$/.exec(txt);
          if (m) {
            const zn = D.items.base[m[2]] || D.items.names[m[2]];
            txt = '等級 ' + m[1] + ' ' + (zn || m[2]);
          } else {
            const zn = D.items.base[txt] || D.items.names[txt];
            if (zn) txt = zn;
          }
          v[0] = txt;
        }
      }
    }
    if (typeof it.descrText === 'string' && D.descr && D.descr[it.descrText]) it.descrText = bi(D.descr[it.descrText], it.descrText);
    if (Array.isArray(it.gemTabs)) {
      for (const tab of it.gemTabs) {
        if (tab && typeof tab.name === 'string' && D.items.base[tab.name]) tab.name = bi(D.items.base[tab.name], tab.name);
        for (const pg of (tab && tab.pages) || []) {
          translateProps(pg.properties);
          if (Array.isArray(pg.stats)) {
            pg.stats = pg.stats.map((s) => {
              if (typeof s !== 'string') return s;
              const z = translateLine(s, null);
              const c = stripMarkup(s);
              return z ? bi(z, c) : c;
            });
          }
        }
      }
    }
    if (Array.isArray(it.socketedItems)) for (const s of it.socketedItems) translateItem(s, depth + 1);
  }

  function tFetch(j) {
    for (const r of j.result || []) {
      if (r && r.item) translateItem(r.item, 0);
    }
  }

  // ---------------------------------------------------------------- request reverse mapping
  function stripBi(s) {
    // remove appended " (English)" from bilingual display if it leaked into a value
    const m = /^(.*) \(([^()]*(?:\([^()]*\)[^()]*)*)\)$/.exec(s);
    if (m && /[\u3400-\u9fff]/.test(m[1]) && !/[\u3400-\u9fff]/.test(m[2])) return m[1];
    return s;
  }
  function revValue(v) {
    if (typeof v !== 'string' || !/[\u3400-\u9fff]/.test(v)) return v;
    const I = D.items;
    const s = stripBi(v.trim());
    return I.revFull[s] || I.revNames[s] || I.revBase[s] || v;
  }
  function reverseSearchBody(body) {
    if (!D || typeof body !== 'string' || !/[\u3400-\u9fff]/.test(body)) return body;
    try {
      const j = JSON.parse(body);
      const q = j && j.query;
      if (!q || typeof q !== 'object') return body;
      let changed = false;
      for (const k of ['name', 'type']) {
        const v = q[k];
        if (typeof v === 'string') {
          const r = revValue(v);
          if (r !== v) { q[k] = r; changed = true; }
        } else if (v && typeof v === 'object' && typeof v.option === 'string') {
          const r = revValue(v.option);
          if (r !== v.option) { v.option = r; changed = true; }
        }
      }
      return changed ? JSON.stringify(j) : body;
    } catch (e) { return body; }
  }

  // ---------------------------------------------------------------- routing
  function kindOf(url) {
    if (!url) return null;
    let path = url;
    try { path = new URL(url, location.href).pathname; } catch (e) { /* ignore */ }
    let m = /\/api\/trade2\/data\/(stats|items|static|filters)\/?$/.exec(path);
    if (m) return m[1];
    if (/\/api\/trade2\/fetch\//.test(path)) return 'fetch';
    return null;
  }
  const HANDLERS = { stats: tStats, items: tItems, static: tStatic, filters: tFilters, fetch: tFetch };

  function transformJson(kind, j) {
    if (!D || !active() || !j || typeof j !== 'object') return j;
    try { HANDLERS[kind](j); } catch (e) { console.warn('[PoE2 繁中漢化] 轉換失敗', kind, e); }
    return j;
  }
  function transformText(kind, text) {
    if (!D || !active()) return text;
    try {
      const j = JSON.parse(text);
      transformJson(kind, j);
      return JSON.stringify(j);
    } catch (e) { return text; }
  }

  // fetch hook
  const origFetch = window.fetch;
  if (typeof origFetch === 'function') {
    window.fetch = async function (input, init) {
      let url = '';
      try { url = typeof input === 'string' ? input : (input && input.url) || String(input); } catch (e) { url = ''; }
      let newArgs = arguments;
      try {
        const path = new URL(url, location.href).pathname;
        if (D && /\/api\/trade2\/(search|exchange)\//.test(path)) {
          if (init && typeof init.body === 'string') {
            const nb = reverseSearchBody(init.body);
            if (nb !== init.body) newArgs = [input, Object.assign({}, init, { body: nb })];
          } else if (!init && typeof Request !== 'undefined' && input instanceof Request && input.method === 'POST') {
            const txt = await input.clone().text();
            const nb = reverseSearchBody(txt);
            if (nb !== txt) newArgs = [new Request(input, { body: nb })];
          }
        }
      } catch (e) { /* ignore */ }
      const res = await origFetch.apply(this, newArgs);
      const kind = kindOf(url);
      if (!kind || !D || !active() || !res || !res.ok) return res;
      try {
        const text = await res.clone().text();
        const out = transformText(kind, text);
        if (out === text) return res;
        const headers = new Headers(res.headers);
        headers.delete('content-encoding');
        headers.delete('content-length');
        const nr = new Response(out, { status: res.status, statusText: res.statusText, headers });
        try { Object.defineProperty(nr, 'url', { value: res.url }); } catch (e) { /* ignore */ }
        return nr;
      } catch (e) {
        return res;
      }
    };
  }

  // XHR hook
  const XP = XMLHttpRequest.prototype;
  const origOpen = XP.open;
  const origSend = XP.send;
  const dText = Object.getOwnPropertyDescriptor(XP, 'responseText');
  const dResp = Object.getOwnPropertyDescriptor(XP, 'response');
  const cache = new WeakMap();

  function xhrOut(xhr, raw, asObject) {
    const kind = xhr.__poe2zhKind;
    if (!kind || !D || !active() || xhr.readyState !== 4 || raw == null) return raw;
    let c = cache.get(xhr);
    if (!c || c.raw !== raw || c.mode !== cfg.mode) {
      let text, obj;
      if (typeof raw === 'string') { text = raw; }
      else { obj = raw; }
      if (text !== undefined) {
        const out = transformText(kind, text);
        c = { raw, mode: cfg.mode, text: out, obj: undefined };
      } else {
        try {
          const clone = JSON.parse(JSON.stringify(obj));
          transformJson(kind, clone);
          c = { raw, mode: cfg.mode, obj: clone, text: undefined };
        } catch (e) { c = { raw, mode: cfg.mode, obj, text: undefined }; }
      }
      cache.set(xhr, c);
    }
    return asObject ? (c.obj !== undefined ? c.obj : (() => { try { return JSON.parse(c.text); } catch (e) { return raw; } })()) : (c.text !== undefined ? c.text : raw);
  }

  XP.open = function (method, url) {
    try {
      this.__poe2zhKind = kindOf(String(url));
      this.__poe2zhSearch = /\/api\/trade2\/(search|exchange)\//.test(String(url));
    } catch (e) { /* ignore */ }
    return origOpen.apply(this, arguments);
  };
  XP.send = function (body) {
    try {
      if (this.__poe2zhSearch && typeof body === 'string') body = reverseSearchBody(body);
    } catch (e) { /* ignore */ }
    return origSend.call(this, body);
  };
  if (dText && dText.get) {
    Object.defineProperty(XP, 'responseText', {
      configurable: true, enumerable: dText.enumerable,
      get: function () {
        const raw = dText.get.call(this);
        try { return this.__poe2zhKind ? xhrOut(this, raw, false) : raw; } catch (e) { return raw; }
      },
    });
  }
  if (dResp && dResp.get) {
    Object.defineProperty(XP, 'response', {
      configurable: true, enumerable: dResp.enumerable,
      get: function () {
        const raw = dResp.get.call(this);
        try {
          if (!this.__poe2zhKind) return raw;
          const rt = this.responseType;
          if (rt === '' || rt === 'text') return xhrOut(this, raw, false);
          if (rt === 'json') return xhrOut(this, raw, true);
          return raw;
        } catch (e) { return raw; }
      },
    });
  }

  // ---------------------------------------------------------------- Simplified -> Traditional input
  const S2T = window.__POE2ZH_S2T__ || null;
  let phraseKeys = null, maxPhrase = 1;
  function s2t(s) {
    if (!S2T || !s || !/[\u3400-\u9fff]/.test(s)) return s;
    if (!phraseKeys) {
      phraseKeys = Object.assign({}, S2T.phrases || {}, S2T.overrides || {});
      for (const k of Object.keys(phraseKeys)) maxPhrase = Math.max(maxPhrase, k.length);
    }
    let out = '';
    let i = 0;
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

  const composing = new WeakSet();
  let converting = false;
  function isTargetInput(el) {
    if (!el || el.tagName !== 'INPUT') return false;
    const t = (el.getAttribute('type') || 'text').toLowerCase();
    return t === 'text' || t === 'search';
  }
  function convertInput(el) {
    if (!cfg.s2tInput || !active() || converting) return;
    const v = el.value;
    const nv = s2t(v);
    if (nv === v) return;
    const ss = el.selectionStart, se = el.selectionEnd;
    converting = true;
    try {
      const proto = HTMLInputElement.prototype;
      const desc = Object.getOwnPropertyDescriptor(proto, 'value');
      desc.set.call(el, nv);
      if (ss != null) {
        // keep cursor: convert the prefix to compute new offsets
        const nss = s2t(v.slice(0, ss)).length;
        const nse = s2t(v.slice(0, se)).length;
        try { el.setSelectionRange(nss, nse); } catch (e) { /* ignore */ }
      }
      el.dispatchEvent(new Event('input', { bubbles: true }));
    } finally {
      converting = false;
    }
  }
  document.addEventListener('compositionstart', (e) => { if (isTargetInput(e.target)) composing.add(e.target); }, true);
  document.addEventListener('compositionend', (e) => {
    if (!isTargetInput(e.target)) return;
    composing.delete(e.target);
    const el = e.target;
    setTimeout(() => convertInput(el), 0);
  }, true);
  document.addEventListener('input', (e) => {
    if (converting || !isTargetInput(e.target)) return;
    if (e.isComposing || composing.has(e.target)) return;
    convertInput(e.target);
  }, true);

  // ---------------------------------------------------------------- static UI chrome
  const SKIP_TAGS = new Set(['SCRIPT', 'STYLE', 'NOSCRIPT', 'TEXTAREA', 'INPUT']);
  function uiLookup(raw) {
    const t = raw.trim();
    if (!t || t.length > 90) return null;
    const ui = IDX.ui;
    let z = ui[t];
    if (!z) {
      const m = /^([+＋]\s*)(.+)$/.exec(t);
      if (m && ui[m[2]]) z = m[1] + ui[m[2]];
    }
    if (!z) {
      let m = /^(\d[\d,]*) results?$/.exec(t);
      if (m) z = m[1] + ' 個結果';
      m = /^Searching in (.+?)\.\.\.$/.exec(t);
      if (m) z = '正在搜尋 ' + ((D.leagues && D.leagues[m[1]]) || m[1]) + '...';
    }
    if (!z || z === t) return null;
    return bi(z, t);
  }
  function translateTextNode(n) {
    const p = n.parentNode;
    if (!p || SKIP_TAGS.has(p.nodeName)) return;
    const raw = n.nodeValue;
    if (!raw || !/[A-Za-z]/.test(raw)) return;
    const z = uiLookup(raw);
    if (z) {
      const lead = raw.match(/^\s*/)[0], trail = raw.match(/\s*$/)[0];
      n.nodeValue = lead + z + trail;
    }
  }
  function translateAttrs(el) {
    if (!el || el.nodeType !== 1) return;
    for (const a of ['placeholder', 'title', 'aria-label']) {
      const v = el.getAttribute && el.getAttribute(a);
      if (v && /[A-Za-z]/.test(v)) {
        const z = uiLookup(v);
        if (z) el.setAttribute(a, z);
      }
    }
    if (el.tagName === 'INPUT') {
      const t = (el.getAttribute('type') || '').toLowerCase();
      if ((t === 'button' || t === 'submit') && el.value) {
        const z = uiLookup(el.value);
        if (z) el.value = z;
      }
    }
  }
  function walk(root) {
    if (!root) return;
    if (root.nodeType === 3) { translateTextNode(root); return; }
    if (root.nodeType !== 1 && root.nodeType !== 9 && root.nodeType !== 11) return;
    if (root.nodeType === 1) {
      translateAttrs(root);
      if (SKIP_TAGS.has(root.nodeName)) return;
    }
    const tw = document.createTreeWalker(root, NodeFilter.SHOW_TEXT | NodeFilter.SHOW_ELEMENT, {
      acceptNode(n) {
        if (n.nodeType === 1 && (n.nodeName === 'SCRIPT' || n.nodeName === 'STYLE' || n.nodeName === 'NOSCRIPT')) return NodeFilter.FILTER_REJECT;
        return NodeFilter.FILTER_ACCEPT;
      },
    });
    let n;
    while ((n = tw.nextNode())) {
      if (n.nodeType === 3) translateTextNode(n);
      else translateAttrs(n);
    }
  }
  let scheduled = false;
  const pending = new Set();
  function schedule(node) {
    pending.add(node);
    if (scheduled) return;
    scheduled = true;
    setTimeout(() => {
      scheduled = false;
      if (!D || !active()) { pending.clear(); return; }
      const list = Array.from(pending);
      pending.clear();
      for (const n of list) { try { walk(n); } catch (e) { /* ignore */ } }
    }, 30);
  }
  function startObserver() {
    if (!document.documentElement) { setTimeout(startObserver, 10); return; }
    const mo = new MutationObserver((muts) => {
      if (!D || !active()) return;
      for (const m of muts) {
        if (m.type === 'childList') {
          for (const n of m.addedNodes) schedule(n);
        } else if (m.type === 'characterData') {
          schedule(m.target);
        } else if (m.type === 'attributes') {
          schedule(m.target);
        }
      }
    });
    mo.observe(document.documentElement, { childList: true, subtree: true, characterData: true, attributes: true, attributeFilter: ['placeholder', 'title', 'aria-label'] });
    schedule(document.documentElement);
  }
  startObserver();

  // ---------------------------------------------------------------- settings sync from bridge
  function applyOverride(ov) {
    if (!ov || typeof ov !== 'object' || !D) return;
    try {
      // override: { stats:{byId,variants,labels}, templates, static:{ids,labels,sep}, filters:{...}, filterUi }
      if (ov.stats) {
        Object.assign(D.stats.byId, ov.stats.byId || {});
        for (const [k, v] of Object.entries(ov.stats.variants || {})) D.stats.variants[k] = v;
        Object.assign(D.stats.labels, ov.stats.labels || {});
      }
      if (ov.templates) Object.assign(D.templates, ov.templates);
      if (ov.static) {
        Object.assign(D.static.ids, ov.static.ids || {});
        Object.assign(D.static.labels, ov.static.labels || {});
        Object.assign(D.static.sep, ov.static.sep || {});
      }
      if (ov.filters) {
        for (const k of ['titles', 'texts', 'tips', 'opts']) Object.assign(D.filters[k], (ov.filters[k]) || {});
      }
      if (ov.filterUi) Object.assign(D.filterUi, ov.filterUi);
      if (ov.items) {
        for (const k of ['base', 'names', 'full', 'labels', 'revBase', 'revNames', 'revFull']) {
          if (ov.items[k]) Object.assign(D.items[k], ov.items[k]);
        }
      }
      prepare(D);
    } catch (e) { console.warn('[PoE2 繁中漢化] 套用更新詞庫失敗', e); }
  }

  window.addEventListener('message', (e) => {
    if (e.source !== window || !e.data || e.data.__poe2zh !== 'cfg') return;
    cfg = readCfg();
    if (e.data.override) applyOverride(e.data.override);
    if (document.documentElement) schedule(document.documentElement);
  });

  if (window.__POE2ZH_DICT__) prepare(window.__POE2ZH_DICT__);

  // expose for tests
  window.__poe2zh = {
    translateLine, s2t, reverseSearchBody, transformJson, kindOf,
    translateItem, propName, uiLookup: (s) => (IDX ? uiLookup(s) : null),
    cfg: () => Object.assign({}, cfg),
    setCfg: (c) => { cfg = Object.assign({}, DEFAULT_CFG, c); if (!cfg.enabled) cfg.mode = 'off'; },
    dict: () => D,
    applyOverride,
  };
})();
