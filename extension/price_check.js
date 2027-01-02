// PoE2 剪貼簿裝備查價 — MAIN world, document_start. v1.1.0
// Parses Traditional Chinese / English PoE2 item text copied with Ctrl+C,
// reverse-maps mods to trade stat ids using the bundled official zh-TW dictionary,
// and queries the international trade API with the page's own fetch (cookies + Cloudflare clearance).
(() => {
  'use strict';
  if (window.__poe2zhPriceInstalled) return;
  window.__poe2zhPriceInstalled = true;

  const DEFAULT_LEAGUE = 'Conquerors of Wraeclast';
  const HASH_KEY = 'poe2zh_pc=';

  // ================================================================ dictionary helpers
  const dict = () => window.__POE2ZH_DICT__ || null;

  function s2t(s) {
    const S = window.__POE2ZH_S2T__;
    if (!S || !s || !/[\u3400-\u9fff]/.test(s)) return s;
    const phrases = Object.assign({}, S.phrases || {}, S.overrides || {});
    let maxL = 2;
    for (const k of Object.keys(phrases)) if (k.length > maxL) maxL = k.length;
    let out = '', i = 0;
    while (i < s.length) {
      let hit = null;
      for (let L = Math.min(maxL, s.length - i); L >= 2; L--) {
        const sub = s.substr(i, L);
        if (Object.prototype.hasOwnProperty.call(phrases, sub)) { hit = [phrases[sub], L]; break; }
      }
      if (hit) { out += hit[0]; i += hit[1]; continue; }
      const ch = s[i];
      out += (S.chars && Object.prototype.hasOwnProperty.call(S.chars, ch)) ? S.chars[ch] : ch;
      i++;
    }
    return out;
  }

  const stripMarkup = (s) => String(s).replace(/\[([^\]|]*)\|([^\]]*)\]/g, '$2').replace(/\[([^\]]*)\]/g, '$1');
  const NUM_SRC = '[+-]?\\d+(?:\\.\\d+)?';
  const hasCJK = (s) => /[\u3400-\u9fff]/.test(s);

  function baseNorm(s) {
    let t = stripMarkup(s).replace(/\r/g, '');
    t = t.replace(/\uFF0B/g, '+').replace(/[\uFF0D\u2212]/g, '-').replace(/\uFF05/g, '%').replace(/\uFF03/g, '#');
    t = t.replace(/\s*[（(]\s*(?:Local|部分|區域)\s*[)）]/gi, '');
    t = t.replace(/\s+/g, ' ').trim().toLowerCase();
    return t;
  }
  function matchKey(s) {
    let t = baseNorm(s);
    t = t.replace(new RegExp(NUM_SRC, 'g'), '#');
    t = t.replace(/\+#/g, '#');
    t = t.replace(/\s+/g, '');
    t = t.replace(/[，,]/g, '、');
    return t;
  }

  const GROUP_PRIORITY = ['explicit', 'implicit', 'fractured', 'desecrated', 'crafted', 'enchant', 'rune', 'sanctum', 'skill', 'pseudo'];

  let RIDX = null;
  let RIDX_DICT = null;
  function buildReverseIndex() {
    const D = dict();
    if (!D) return null;
    if (RIDX && RIDX_DICT === D) return RIDX;
    const byKey = new Map();
    const add = (text, id, lang) => {
      if (!text || !id) return;
      const group = id.split('.')[0];
      const k = matchKey(text);
      if (!k) return;
      if (!byKey.has(k)) byKey.set(k, []);
      const arr = byKey.get(k);
      if (!arr.some((c) => c.id === id)) arr.push({ id, group, lang });
    };
    const st = D.stats || {};
    for (const [id, tw] of Object.entries(st.byId || {})) add(tw, id, 'tw');
    for (const [id, en] of Object.entries(st.enById || {})) add(en, id, 'en');
    for (const [id, m] of Object.entries(st.variants || {})) {
      for (const [en, tw] of Object.entries(m || {})) { add(en, id, 'en'); add(tw, id, 'tw'); }
    }
    const twToIds = new Map();
    for (const [k, arr] of byKey.entries()) for (const c of arr) {
      if (c.lang === 'tw') { if (!twToIds.has(k)) twToIds.set(k, []); twToIds.get(k).push(c); }
    }
    for (const [en, tw] of Object.entries(D.templates || {})) {
      const ids = twToIds.get(matchKey(tw));
      if (ids) for (const c of ids) add(en, c.id, 'en');
    }
    const I = D.items || {};
    const revNames = Object.assign(Object.create(null), I.revNames || {});
    const revBase = Object.assign(Object.create(null), I.revBase || {});
    const enNames = Object.create(null), enBase = Object.create(null);
    for (const [en, tw] of Object.entries(I.names || {})) { enNames[en.toLowerCase()] = en; if (!revNames[tw]) revNames[tw] = en; }
    for (const [en, tw] of Object.entries(I.base || {})) { enBase[en.toLowerCase()] = en; if (!revBase[tw]) revBase[tw] = en; }
    RIDX = { byKey, revNames, revBase, enNames, enBase, names: I.names || {}, base: I.base || {}, revFull: I.revFull || {}, full: I.full || {} };
    RIDX_DICT = D;
    return RIDX;
  }

  function pickCandidate(cands, groupHint) {
    if (!cands || !cands.length) return null;
    if (groupHint) {
      const hit = cands.find((c) => c.group === groupHint);
      if (hit) return hit;
    }
    return cands.slice().sort((a, b) => {
      const pa = GROUP_PRIORITY.indexOf(a.group), pb = GROUP_PRIORITY.indexOf(b.group);
      return (pa < 0 ? 99 : pa) - (pb < 0 ? 99 : pb);
    })[0];
  }

  const SWAPS = [
    ['reduced', 'increased'], ['減少', '增加'],
    ['less', 'more'], ['更少', '更多'],
  ];

  function resolveMod(text, groupHint) {
    const R = buildReverseIndex();
    if (!R || !text) return null;
    const tries = [];
    const push = (t, inverted) => { if (t && !tries.some((x) => x.t === t)) tries.push({ t, inverted: !!inverted }); };
    push(text, false);
    const trad = s2t(text);
    if (trad !== text) push(trad, false);
    for (const src of [text, trad]) {
      for (const [neg, pos] of SWAPS) {
        if (src.toLowerCase().includes(neg)) push(src.replace(new RegExp(neg, 'gi'), pos), true);
      }
    }
    for (const { t, inverted } of tries) {
      const cands = R.byKey.get(matchKey(t));
      if (cands && cands.length) {
        const c = pickCandidate(cands, groupHint);
        const groupMismatch = !!(groupHint && c.group !== groupHint);
        let values = extractNumbers(text);
        if (inverted) values = values.map((v) => -Math.abs(v));
        return { statId: c.id, group: c.group, values, inverted, groupMismatch, candidates: cands.map((x) => x.id) };
      }
    }
    return null;
  }

  function extractNumbers(text) {
    const t = stripMarkup(text).replace(/\uFF0B/g, '+').replace(/[\uFF0D\u2212]/g, '-');
    const m = t.match(new RegExp(NUM_SRC, 'g')) || [];
    return m.map((x) => parseFloat(x)).filter((n) => Number.isFinite(n));
  }

  function lookupName(name) {
    const R = buildReverseIndex();
    if (!R || !name) return null;
    const n = name.trim();
    if (R.enNames[n.toLowerCase()]) return R.enNames[n.toLowerCase()];
    if (R.revNames[n]) return R.revNames[n];
    const t = s2t(n);
    if (R.revNames[t]) return R.revNames[t];
    return null;
  }
  function lookupBase(base) {
    const R = buildReverseIndex();
    if (!R || !base) return null;
    const n = base.trim();
    if (R.enBase[n.toLowerCase()]) return R.enBase[n.toLowerCase()];
    if (R.revBase[n]) return R.revBase[n];
    const t = s2t(n);
    if (R.revBase[t]) return R.revBase[t];
    const stripped = n.replace(/^(Superior|精良的|精良)\s*/i, '');
    if (stripped !== n) return lookupBase(stripped);
    return null;
  }
  function findBaseInside(line) {
    const R = buildReverseIndex();
    if (!R || !line) return null;
    const variants = [line, s2t(line)];
    let best = null;
    for (const v of variants) {
      for (const [en, tw] of Object.entries(R.base)) {
        for (const cand of [en, tw]) {
          if (cand && cand.length >= 2 && v.includes(cand)) {
            if (!best || cand.length > best.len) best = { en, len: cand.length };
          }
        }
      }
    }
    return best ? best.en : null;
  }

  // ================================================================ clipboard parser
  const SEP_RE = /^\s*-{4,}\s*$/;
  const RARITY = {
    normal: 'Normal', magic: 'Magic', rare: 'Rare', unique: 'Unique', gem: 'Gem', currency: 'Currency',
    '普通': 'Normal', '魔法': 'Magic', '稀有': 'Rare', '傳奇': 'Unique', '宝石': 'Gem', '寶石': 'Gem', '通货': 'Currency', '通貨': 'Currency',
  };
  const TAGS = {
    implicit: 'implicit', '固定': 'implicit', '固定詞綴': 'implicit', '固有': 'implicit',
    enchant: 'enchant', '附魔': 'enchant',
    rune: 'rune', augment: 'rune', '符文': 'rune', '增幅': 'rune',
    fractured: 'fractured', '破裂': 'fractured', '已破裂': 'fractured',
    desecrated: 'desecrated', '褻瀆': 'desecrated', '已褻瀆': 'desecrated',
    crafted: 'crafted', '工藝': 'crafted', '已工藝': 'crafted',
    sanctum: 'sanctum',
  };
  const HEADER_GROUPS = [
    [/implicit modifier|固定詞綴/i, 'implicit'],
    [/enchant|附魔/i, 'enchant'],
    [/rune|augment|符文|增幅/i, 'rune'],
    [/fractured|破裂/i, 'fractured'],
    [/desecrated|褻瀆/i, 'desecrated'],
    [/crafted|工藝/i, 'crafted'],
    [/unique modifier|傳奇詞綴/i, 'explicit'],
    [/prefix|suffix|前綴|後綴/i, 'explicit'],
  ];
  const META_PREFIX = /^(物品種類|item class|稀有度|rarity|物品等級|item level|品質|quality|需求|requirements|等級|level|插槽|sockets|堆疊數量|stack size|備註|note|地圖階級|map tier|換界石階級|waystone tier|區域等級|area level|護符欄位|charm slots|精魂|spirit|物理傷害|physical damage|元素傷害|elemental damage|閃電傷害|lightning damage|冰冷傷害|cold damage|火焰傷害|fire damage|混沌傷害|chaos damage|暴擊率|critical hit chance|每秒攻擊次數|attacks per second|護甲值|armou?r|閃避值|evasion rating|能量護盾|energy shield|符文保護|runic ward|格擋機率|block chance|重新載入時間|reload time|範圍|radius|力量|敏捷|智慧|str|dex|int|strength|dexterity|intelligence|魔符階級|talisman tier)\s*[:：]/i;
  const FLAG_LINES = /^(已汙染|已污染|corrupted|已複製|mirrored|破裂之物|fractured item|聖化的|sanctified|不可調整的|unmodifiable|未鑑定|unidentified|雙重已汙染|twice corrupted)$/i;

  function splitTag(line) {
    let group = null;
    let t = line;
    const re = /\s*[（(]\s*([^()（）]+?)\s*[)）]\s*$/;
    for (let i = 0; i < 3; i++) {
      const m = re.exec(t);
      if (!m) break;
      const tag = m[1].trim().toLowerCase();
      if (TAGS[tag]) { group = group || TAGS[tag]; t = t.slice(0, m.index); continue; }
      break;
    }
    const lead = /^\s*[（(]\s*([^()（）]+?)\s*[)）]\s*/.exec(t);
    if (lead && TAGS[lead[1].trim().toLowerCase()]) { group = group || TAGS[lead[1].trim().toLowerCase()]; t = t.slice(lead[0].length); }
    return { text: t.trim(), group };
  }

  function stripRollRanges(line) {
    return line
      .replace(/\(\s*[+-]?\d+(?:\.\d+)?\s*[-–—~]\s*[+-]?\d+(?:\.\d+)?\s*%?\s*\)/g, '')
      .replace(/\s*[（(]\s*(?:最高階級|最高阶级|max(?:imum)?\s*tier)\s*[)）]/gi, '')
      .replace(/\s*[—–-]\s*(?:Unscalable Value|無法變動的值)\s*$/i, '')
      .replace(/\s+/g, ' ')
      .trim();
  }

  function looksLikeItem(text) {
    if (!text || typeof text !== 'string') return false;
    return /(^|\n)\s*(稀有度|Rarity)\s*[:：]/i.test(text) && /--------/.test(text);
  }

  function parsePoe2ItemText(input) {
    const text = String(input || '').replace(/^\uFEFF/, '').replace(/\r\n?/g, '\n');
    const lines = text.split('\n').map((l) => l.replace(/\u00a0/g, ' ').trimEnd());
    const sections = [[]];
    for (const l of lines) {
      if (SEP_RE.test(l)) sections.push([]);
      else sections[sections.length - 1].push(l);
    }
    const res = {
      ok: false, lang: hasCJK(text) ? 'tw' : 'en', itemClass: '', rarity: '', name: '', baseType: '',
      enName: '', enBaseType: '', twName: '', twBaseType: '', ilvl: null, quality: null,
      corrupted: false, unidentified: false, mirrored: false, mods: [], warnings: [],
    };
    if (!looksLikeItem(text)) { res.warnings.push('不是 PoE2 裝備文字'); return res; }

    const head = sections[0].map((l) => l.trim()).filter(Boolean);
    let nameLines = [];
    let seenRarity = false;
    for (const l of head) {
      let m = /^(?:物品種類|Item Class)\s*[:：]\s*(.*)$/i.exec(l);
      if (m) { res.itemClass = m[1].trim(); continue; }
      m = /^(?:稀有度|Rarity)\s*[:：]\s*(.*)$/i.exec(l);
      if (m) { const r = m[1].trim(); res.rarity = RARITY[r.toLowerCase()] || RARITY[s2t(r)] || r; seenRarity = true; continue; }
      if (seenRarity) nameLines.push(l);
    }
    nameLines = nameLines.filter((l) => !FLAG_LINES.test(l));
    if (res.rarity === 'Unique' || res.rarity === 'Rare') {
      if (nameLines.length >= 2) { res.name = nameLines[0]; res.baseType = nameLines[nameLines.length - 1]; }
      else if (nameLines.length === 1) { res.name = nameLines[0]; res.baseType = nameLines[0]; }
    } else {
      res.baseType = (nameLines[0] || '').replace(/^(Superior|精良的|精良)\s*/i, '');
      res.name = '';
    }

    for (const sec of sections) for (const raw of sec) {
      const l = raw.trim();
      let m = /^(?:物品等級|Item Level)\s*[:：]\s*(\d+)/i.exec(l);
      if (m) res.ilvl = parseInt(m[1], 10);
      m = /^(?:品質|Quality)\s*(?:\([^)]*\))?\s*[:：]\s*\+?(\d+)/i.exec(l);
      if (m) res.quality = parseInt(m[1], 10);
      if (/^(已汙染|已污染|Corrupted)$/i.test(l)) res.corrupted = true;
      if (/^(未鑑定|Unidentified)$/i.test(l)) res.unidentified = true;
      if (/^(已複製|Mirrored)$/i.test(l)) res.mirrored = true;
    }

    const R = buildReverseIndex();
    if (res.rarity === 'Unique') {
      res.enName = lookupName(res.name) || (!hasCJK(res.name) ? res.name : '');
      res.enBaseType = lookupBase(res.baseType) || (!hasCJK(res.baseType) ? res.baseType : '');
      if (!res.enBaseType && R) {
        const joinedTw = res.name + ' ' + res.baseType;
        for (const [enFull, twFull] of Object.entries(R.full)) {
          if (twFull === joinedTw || enFull === joinedTw) {
            const en = R.revFull[twFull] || enFull;
            if (res.enName && en.startsWith(res.enName + ' ')) res.enBaseType = en.slice(res.enName.length + 1);
            break;
          }
        }
      }
    } else {
      res.enName = '';
      res.enBaseType = lookupBase(res.baseType) || findBaseInside(res.baseType) || (!hasCJK(res.baseType) ? res.baseType : '');
    }
    res.twName = res.rarity === 'Unique' ? ((R && R.names[res.enName]) || res.name) : '';
    res.twBaseType = (R && res.enBaseType && R.base[res.enBaseType]) || res.baseType;

    for (let si = 1; si < sections.length; si++) {
      const sec = sections[si].map((l) => l.trim()).filter(Boolean);
      if (!sec.length) continue;
      if (/^(備註|Note)\s*[:：]/i.test(sec[0])) continue;
      let headerGroup = null;
      for (let li = 0; li < sec.length; li++) {
        const l = sec[li];
        if (/^\{.*\}$/.test(l)) {
          headerGroup = null;
          for (const [re, g] of HEADER_GROUPS) if (re.test(l)) { headerGroup = g; break; }
          continue;
        }
        if (FLAG_LINES.test(l)) continue;
        if (/^(賦予技能|Grants Skill)\s*[:：]/i.test(l)) {
          const r = resolveMod(l, 'skill');
          res.mods.push(makeMod(l, l, r, 'skill'));
          continue;
        }
        if (META_PREFIX.test(l)) continue;
        if (/^"[\s\S]*"$/.test(l) || /^「[\s\S]*」$/.test(l)) continue;
        const tagged = splitTag(l);
        const cleaned = stripRollRanges(tagged.text);
        if (!cleaned) continue;
        const group = tagged.group || headerGroup;
        let r = resolveMod(cleaned, group);
        let rawText = l;
        if (!r && li + 1 < sec.length) {
          const nxt = sec[li + 1];
          if (!META_PREFIX.test(nxt) && !/^\{/.test(nxt) && !FLAG_LINES.test(nxt)) {
            const joined = cleaned + '\n' + stripRollRanges(splitTag(nxt).text);
            const r2 = resolveMod(joined, group);
            if (r2) { r = r2; rawText = l + '\n' + nxt; li++; }
          }
        }
        if (!r && /^(可以|右鍵|點擊|放入|使用|Place into|Right click|Can be used|Used when|Click)/i.test(cleaned)) continue;
        // skip flavour lines (unmatched, no digits, and looks like prose ending) — keep unmatched mods visible instead
        res.mods.push(makeMod(rawText, cleaned, r, group));
      }
    }

    const isUnique = res.rarity === 'Unique';
    let checkedCount = 0;
    for (const m of res.mods) {
      m.checked = false;
      // don't auto-check a tagged mod (e.g. enchant) that only exists as another stat group on the trade site
      if (!isUnique && m.statId && m.group !== 'skill' && !m.groupMismatch && checkedCount < 5) { m.checked = true; checkedCount++; }
    }
    res.ok = !!(res.rarity || res.baseType);
    return res;
  }

  function makeMod(rawText, cleaned, r, groupHint) {
    const values = r ? r.values : extractNumbers(cleaned);
    let value = null;
    if (values.length >= 2 && /(adds|附加|added|至|\bto\b)/i.test(cleaned) && /(damage|傷害|thorns|荊棘)/i.test(cleaned)) {
      value = Math.round(((values[0] + values[1]) / 2) * 100) / 100;
    } else if (values.length) {
      value = values[0];
    }
    let suggestedMin = null, suggestedMax = null;
    if (value != null) {
      if (value > 0) suggestedMin = Math.floor(value * 0.85);
      else if (value < 0) suggestedMax = Math.ceil(value * 0.85);
    }
    return {
      rawText, text: cleaned, twText: displayTw(cleaned, r), statId: r ? r.statId : null,
      group: r ? r.group : (groupHint || null), tagGroup: groupHint || null, groupMismatch: !!(r && r.groupMismatch), values, value,
      suggestedMin, suggestedMax, min: suggestedMin, max: suggestedMax, checked: false, matched: !!r,
    };
  }

  function displayTw(cleaned, r) {
    if (hasCJK(cleaned)) return s2t(cleaned);
    if (!r) return cleaned;
    const D = dict();
    if (!D) return cleaned;
    const st = D.stats || {};
    let tw = st.byId && st.byId[r.statId];
    if (!tw && st.variants && st.variants[r.statId]) tw = Object.values(st.variants[r.statId])[0];
    if (!tw) return cleaned;
    const nums = extractNumbers(cleaned).map((n) => String(Math.abs(n)));
    let i = 0;
    let out = String(tw).replace(/\+#/g, '#').replace(/#/g, () => (i < nums.length ? nums[i++] : '#'));
    if (/\breduced\b/i.test(cleaned)) out = out.replace('增加', '減少');
    if (/\bless\b/i.test(cleaned)) out = out.replace('更多', '更少');
    if (/^\s*\+/.test(cleaned) && !/^\+/.test(out)) out = '+' + out;
    return out.replace(/\s*[（(]部分[)）]/g, '');
  }

  // ================================================================ query building
  function detectLeague() {
    try {
      const m = /\/trade2\/(?:search|exchange)\/poe2\/([^\/?#]+)/.exec(location.pathname);
      if (m && m[1]) return decodeURIComponent(m[1]);
    } catch (e) { /* ignore */ }
    return DEFAULT_LEAGUE;
  }

  function numOrNull(v) {
    if (v === '' || v == null) return null;
    const n = Number(v);
    return Number.isFinite(n) ? n : null;
  }

  function buildQuery(item, opts) {
    opts = opts || {};
    const q = { status: { option: opts.status || 'securable' }, stats: [{ type: 'and', filters: [] }] };
    if (item.rarity === 'Unique' && item.enName) {
      q.name = item.enName;
      if (item.enBaseType) q.type = item.enBaseType;
    } else if (item.enBaseType) {
      q.type = item.enBaseType;
      if (item.rarity === 'Rare' || item.rarity === 'Magic') {
        q.filters = { type_filters: { filters: { rarity: { option: item.rarity.toLowerCase() } } } };
      }
    }
    const seen = new Set();
    for (const m of item.mods || []) {
      if (!m.checked || !m.statId || seen.has(m.statId)) continue;
      seen.add(m.statId);
      const f = { id: m.statId, disabled: false };
      const mn = numOrNull(m.min), mx = numOrNull(m.max);
      if (mn != null || mx != null) {
        f.value = {};
        if (mn != null) f.value.min = mn;
        if (mx != null) f.value.max = mx;
      }
      q.stats[0].filters.push(f);
    }
    if (opts.corruptedOnly && item.corrupted) {
      q.filters = q.filters || {};
      q.filters.misc_filters = { filters: { corrupted: { option: 'true' } } };
    }
    return { query: q, sort: { price: 'asc' } };
  }

  // ================================================================ trade API
  async function readJson(resp) {
    const t = await resp.text();
    try { return JSON.parse(t); } catch (e) { return { __raw: t.slice(0, 200) }; }
  }

  async function searchTrade(league, payload) {
    const url = '/api/trade2/search/poe2/' + encodeURIComponent(league);
    const resp = await window.fetch(url, {
      method: 'POST', credentials: 'include',
      headers: { 'Content-Type': 'application/json', 'Accept': 'application/json', 'X-Requested-With': 'XMLHttpRequest' },
      body: JSON.stringify(payload),
    });
    const j = await readJson(resp);
    if (!resp.ok || !j || j.error) {
      const msg = (j && j.error && (j.error.message || j.error.code)) || ('HTTP ' + resp.status);
      throw new Error(resp.status === 429 ? '查詢太頻繁，請稍後再試（429）' : String(msg));
    }
    return j;
  }

  async function fetchListings(ids, queryId) {
    if (!ids.length) return [];
    const url = '/api/trade2/fetch/' + ids.slice(0, 10).join(',') + '?query=' + encodeURIComponent(queryId) + '&realm=poe2';
    const resp = await window.fetch(url, { credentials: 'include', headers: { 'Accept': 'application/json', 'X-Requested-With': 'XMLHttpRequest' } });
    const j = await readJson(resp);
    if (!resp.ok || !j || j.error) throw new Error((j && j.error && j.error.message) || ('HTTP ' + resp.status));
    return (j.result || []).filter(Boolean);
  }

  function currencyName(id) {
    const D = dict();
    return (D && D.static && D.static.ids && D.static.ids[id]) || id;
  }

  function summarize(listings, total) {
    const groups = new Map();
    for (const r of listings) {
      const p = r.listing && r.listing.price;
      if (!p || p.amount == null) continue;
      const cur = p.currency || '?';
      if (!groups.has(cur)) groups.set(cur, []);
      groups.get(cur).push(Number(p.amount));
    }
    const out = [];
    for (const [cur, arr] of groups.entries()) {
      arr.sort((a, b) => a - b);
      const mid = Math.floor(arr.length / 2);
      const median = arr.length % 2 ? arr[mid] : Math.round(((arr[mid - 1] + arr[mid]) / 2) * 100) / 100;
      out.push({ currency: cur, name: currencyName(cur), count: arr.length, lowest: arr[0], median });
    }
    return { total, groups: out };
  }

  async function runPriceCheck(item, opts) {
    const league = (opts && opts.league) || detectLeague();
    const payload = buildQuery(item, opts);
    const s = await searchTrade(league, payload);
    const ids = (s.result || []).slice(0, 10);
    const listings = await fetchListings(ids, s.id);
    return { league, queryId: s.id, total: s.total || 0, payload, listings, summary: summarize(listings, s.total || 0) };
  }

  // ================================================================ UI (shadow DOM so the page translator leaves it alone)
  const RARITY_COLOR = { Unique: '#af6025', Rare: '#ffff77', Magic: '#8888ff', Normal: '#c8c8c8', Gem: '#1ba29b', Currency: '#aa9e82' };
  const RARITY_TW = { Unique: '傳奇', Rare: '稀有', Magic: '魔法', Normal: '普通', Gem: '寶石', Currency: '通貨' };
  const GROUP_TW = { implicit: '固定', enchant: '附魔', rune: '符文', fractured: '破裂', desecrated: '褻瀆', crafted: '工藝', skill: '技能', sanctum: '聖域' };

  let host = null, root = null;
  const state = { item: null, result: null, busy: false };

  const CSS = `
  :host { all: initial; }
  * { box-sizing: border-box; font-family: "Microsoft JhengHei", "PingFang TC", "Noto Sans TC", sans-serif; }
  .fab { position: fixed; right: 18px; bottom: 18px; z-index: 2147483000; background: linear-gradient(#3a2c14, #1d160b); color: #f0d9a0;
    border: 1px solid #a37b32; border-radius: 18px; padding: 8px 14px; font-size: 13px; cursor: pointer; box-shadow: 0 2px 10px rgba(0,0,0,.5); }
  .fab:hover { border-color: #e0b85a; color: #fff1c9; }
  .drawer { position: fixed; top: 0; right: 0; width: 470px; max-width: 96vw; height: 100vh; z-index: 2147483001; background: #12100c; color: #d8cdb4;
    border-left: 1px solid #6b5224; box-shadow: -6px 0 24px rgba(0,0,0,.6); display: none; flex-direction: column; font-size: 13px; }
  .drawer.open { display: flex; }
  .hd { padding: 10px 12px; border-bottom: 1px solid #3d3119; display: flex; gap: 8px; align-items: flex-start; background: #1a1610; }
  .hd .title { flex: 1; min-width: 0; }
  .nm { font-size: 16px; font-weight: bold; line-height: 1.3; word-break: break-all; }
  .bs { color: #a89b80; font-size: 13px; }
  .badge { display: inline-block; border: 1px solid #5a4a2a; border-radius: 4px; padding: 0 6px; margin: 4px 4px 0 0; font-size: 12px; color: #cbb98f; }
  .badge.corr { color: #ff5050; border-color: #7a2020; }
  .x { background: none; border: 1px solid #5a4a2a; color: #cbb98f; border-radius: 4px; cursor: pointer; font-size: 14px; padding: 2px 8px; }
  .body { overflow: auto; flex: 1; padding: 8px 12px 16px; }
  details.paste { margin: 4px 0 8px; }
  details.paste summary { cursor: pointer; color: #c8a85a; }
  textarea { width: 100%; height: 110px; background: #0b0a08; color: #ddd; border: 1px solid #4a3c20; border-radius: 4px; font-size: 12px; margin-top: 6px; }
  button.btn, a.btn { background: #2a2113; color: #f0d9a0; border: 1px solid #8a6a2e; border-radius: 4px; padding: 4px 10px; cursor: pointer; font-size: 13px; text-decoration: none; }
  button.btn:hover, a.btn:hover { border-color: #e0b85a; }
  button.btn:disabled { opacity: .5; cursor: default; }
  table.mods { width: 100%; border-collapse: collapse; margin-top: 4px; }
  table.mods td { padding: 3px 2px; border-bottom: 1px solid #262014; vertical-align: middle; }
  table.mods td.ck { width: 22px; }
  table.mods th { text-align: left; color: #8d826a; font-weight: normal; font-size: 12px; }
  .modtext { line-height: 1.35; }
  .modtext .g { color: #8f8fff; font-size: 11px; margin-right: 4px; }
  .modtext .un { color: #c07050; font-size: 11px; margin-left: 4px; }
  input.num { width: 56px; background: #0b0a08; color: #eee; border: 1px solid #4a3c20; border-radius: 3px; padding: 2px 3px; font-size: 12px; }
  .opts { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; margin: 10px 0 6px; padding: 6px 0; border-top: 1px solid #3d3119; }
  select { background: #0b0a08; color: #eee; border: 1px solid #4a3c20; border-radius: 3px; padding: 2px 4px; font-size: 12px; max-width: 200px; }
  .sum { background: #1a1610; border: 1px solid #3d3119; border-radius: 4px; padding: 8px; margin: 6px 0; line-height: 1.6; }
  .sum b { color: #f0d9a0; }
  .lst { display: flex; flex-direction: column; gap: 6px; }
  .row { border: 1px solid #2e2616; border-radius: 4px; padding: 6px 8px; background: #16130e; }
  .row .top { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; }
  .price { background: #3a2c14; color: #ffe3a0; border-radius: 3px; padding: 1px 7px; font-weight: bold; }
  .muted { color: #8d826a; font-size: 12px; }
  .modsline { color: #8f8fd8; font-size: 12px; margin-top: 3px; line-height: 1.4; white-space: pre-line; }
  .err { color: #ff8080; margin: 6px 0; }
  a.open { display: inline-block; margin-top: 8px; }
  .online { color: #6fcf6f; } .offline { color: #8d826a; }
  `;

  function h(tag, attrs, ...children) {
    const el = document.createElement(tag);
    for (const [k, v] of Object.entries(attrs || {})) {
      if (v == null) continue;
      if (k === 'class') el.className = v;
      else if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
      else if (k === 'text') el.textContent = v;
      else el.setAttribute(k, v);
    }
    for (const c of children.flat()) if (c != null && c !== false) el.append(c.nodeType ? c : document.createTextNode(String(c)));
    return el;
  }

  const $ = (sel) => (root ? root.querySelector(sel) : null);

  function ensureUI() {
    if (host || !document.documentElement) return;
    host = document.createElement('div');
    host.id = 'poe2zh-price-host';
    root = host.attachShadow({ mode: 'open' });
    const style = document.createElement('style');
    style.textContent = CSS;
    root.append(style);
    const fab = h('button', { class: 'fab', type: 'button', title: '貼上 Ctrl+C 複製的裝備文字查價', onclick: () => openDrawer(null) }, '📋 裝備查價 (Ctrl+V)');
    root.append(fab, h('div', { class: 'drawer', id: 'drawer' }));
    document.documentElement.append(host);
  }

  function openDrawer(text) {
    ensureUI();
    const d = $('#drawer');
    if (!d) return;
    d.classList.add('open');
    if (text) loadText(text, true);
    else if (!state.item) renderEmpty();
  }
  function closeDrawer() { const d = $('#drawer'); if (d) d.classList.remove('open'); }

  function pasteBox(open) {
    const ta = h('textarea', { placeholder: '在遊戲中把滑鼠指向裝備按 Ctrl+C，然後貼到這裡' });
    const det = h('details', { class: 'paste' }, h('summary', {}, '手動貼上 Ctrl+C 裝備文字'), ta,
      h('div', { style: 'margin-top:6px' }, h('button', { class: 'btn', type: 'button', onclick: () => loadText(ta.value, true) }, '解析並查價')));
    if (open) det.open = true;
    return det;
  }

  function renderEmpty(err) {
    const d = $('#drawer');
    if (!d) return;
    d.replaceChildren(
      h('div', { class: 'hd' }, h('div', { class: 'title' }, h('div', { class: 'nm' }, '裝備查價')),
        h('button', { class: 'x', type: 'button', onclick: closeDrawer }, '✕')),
      h('div', { class: 'body' },
        err ? h('div', { class: 'err' }, err) : null,
        h('div', { class: 'muted' }, '在遊戲裡把滑鼠指向裝備按 Ctrl+C，回到這個頁面按 Ctrl+V；或使用 Windows 熱鍵助手在遊戲內按 Ctrl+D。'),
        pasteBox(true)),
    );
  }

  function loadText(text, autoRun) {
    ensureUI();
    const d = $('#drawer');
    if (d) d.classList.add('open');
    if (!looksLikeItem(text)) {
      state.item = null;
      renderEmpty('這段文字看起來不是 PoE2 裝備（需要包含「稀有度:」或「Rarity:」以及「--------」）。');
      return null;
    }
    const item = parsePoe2ItemText(text);
    state.item = item;
    state.result = null;
    renderItem();
    if (autoRun) doSearch();
    return item;
  }

  function fmt(n) {
    if (n == null) return '';
    return Number.isInteger(n) ? String(n) : String(Math.round(n * 100) / 100);
  }

  function renderItem() {
    const item = state.item;
    const d = $('#drawer');
    if (!d || !item) return;
    const color = RARITY_COLOR[item.rarity] || '#c8c8c8';
    // rare names are random and have no official translation, so show them as copied
    const titleName = item.name ? (item.rarity === 'Unique' ? (item.twName || item.name) : item.name) : (item.twBaseType || item.baseType);
    const sub = item.name ? (item.twBaseType || item.baseType) : '';
    const hd = h('div', { class: 'hd' },
      h('div', { class: 'title' },
        h('div', { class: 'nm', style: 'color:' + color }, titleName || '未知物品'),
        sub && sub !== titleName ? h('div', { class: 'bs' }, sub) : null,
        h('div', {},
          h('span', { class: 'badge', style: 'color:' + color }, RARITY_TW[item.rarity] || item.rarity || '?'),
          item.ilvl != null ? h('span', { class: 'badge' }, '物品等級 ' + item.ilvl) : null,
          item.quality ? h('span', { class: 'badge' }, '品質 +' + item.quality + '%') : null,
          item.corrupted ? h('span', { class: 'badge corr' }, '已汙染') : null,
          item.unidentified ? h('span', { class: 'badge' }, '未鑑定') : null)),
      h('button', { class: 'x', type: 'button', title: '關閉', onclick: closeDrawer }, '✕'));

    const table = h('table', { class: 'mods' },
      h('tr', {}, h('th', {}, ''), h('th', {}, '詞綴'), h('th', {}, '最小'), h('th', {}, '最大')));
    for (const m of item.mods) {
      const ck = h('input', { type: 'checkbox' });
      ck.checked = !!m.checked;
      ck.disabled = !m.statId;
      ck.addEventListener('change', () => { m.checked = ck.checked; });
      const mn = h('input', { class: 'num', type: 'number', step: 'any', placeholder: '最小', title: '最小' });
      const mx = h('input', { class: 'num', type: 'number', step: 'any', placeholder: '最大', title: '最大' });
      if (m.min != null) mn.value = m.min;
      if (m.max != null) mx.value = m.max;
      mn.addEventListener('input', () => { m.min = mn.value; });
      mx.addEventListener('input', () => { m.max = mx.value; });
      const g = GROUP_TW[m.group] || '';
      table.append(h('tr', {},
        h('td', { class: 'ck' }, ck),
        h('td', {}, h('div', { class: 'modtext' }, g ? h('span', { class: 'g' }, '(' + g + ')') : null, m.twText || m.text,
          !m.statId ? h('span', { class: 'un', title: m.text }, '未對應') : null)),
        h('td', {}, mn), h('td', {}, mx)));
    }

    const leagueSel = h('select', { id: 'league' });
    const cur = detectLeague();
    const leagues = [cur, DEFAULT_LEAGUE, 'HC Conquerors of Wraeclast', 'Standard', 'Hardcore'].filter((v, i, a) => v && a.indexOf(v) === i);
    for (const l of leagues) leagueSel.append(h('option', { value: l }, l));
    leagueSel.value = cur;
    const statusSel = h('select', { id: 'status' },
      h('option', { value: 'securable' }, '僅直購（即刻購買）'),
      h('option', { value: 'online' }, '在線（面對面）'),
      h('option', { value: 'available' }, '即刻購買以及面對面'),
      h('option', { value: 'any' }, '任何'));
    const corrCk = h('input', { type: 'checkbox', id: 'corr' });

    const body = h('div', { class: 'body' },
      pasteBox(false),
      item.rarity === 'Unique' ? h('div', { class: 'muted' }, '傳奇預設只按名稱和基底查市場底價；勾選關鍵詞綴可縮小範圍。') : null,
      (!item.enBaseType && !item.enName) ? h('div', { class: 'err' }, '無法把這個基底對應到英文名稱，查價可能不準確。') : null,
      item.mods.length ? table : h('div', { class: 'muted' }, '沒有解析到詞綴。'),
      h('div', { class: 'opts' }, h('span', {}, '聯盟'), leagueSel, statusSel,
        item.corrupted ? h('label', {}, corrCk, ' 僅已汙染') : null,
        h('button', { class: 'btn', type: 'button', id: 'rerun', onclick: () => doSearch() }, '重新查價')),
      h('div', { id: 'results' }));
    d.replaceChildren(hd, body);
  }

  function relTime(iso) {
    const t = Date.parse(iso);
    if (!Number.isFinite(t)) return '';
    const s = Math.max(0, (Date.now() - t) / 1000);
    if (s < 3600) return Math.round(s / 60) + ' 分鐘前';
    if (s < 86400) return Math.round(s / 3600) + ' 小時前';
    return Math.round(s / 86400) + ' 天前';
  }

  function modText(m) { return typeof m === 'string' ? m : ((m && m.description) || ''); }

  async function doSearch() {
    const item = state.item;
    if (!item || state.busy) return;
    const out = $('#results');
    if (!out) return;
    const league = ($('#league') && $('#league').value) || detectLeague();
    const status = ($('#status') && $('#status').value) || 'securable';
    const corruptedOnly = !!($('#corr') && $('#corr').checked);
    state.busy = true;
    const btn = $('#rerun'); if (btn) btn.disabled = true;
    out.replaceChildren(h('div', { class: 'muted' }, '查詢中…'));
    try {
      const r = await runPriceCheck(item, { league, status, corruptedOnly });
      state.result = r;
      renderResults(r);
    } catch (e) {
      out.replaceChildren(h('div', { class: 'err' }, '查價失敗：' + ((e && e.message) || e)));
    } finally {
      state.busy = false;
      const b = $('#rerun'); if (b) b.disabled = false;
    }
  }

  function renderResults(r) {
    const out = $('#results');
    if (!out) return;
    const sum = h('div', { class: 'sum' }, h('div', {}, '行情摘要：共 ', h('b', {}, String(r.total)), ' 筆符合'));
    if (!r.summary.groups.length) sum.append(h('div', { class: 'muted' }, r.total ? '前 10 筆沒有標價。' : '沒有符合的在售物品，可以取消部分詞綴或放寬最小值。'));
    for (const g of r.summary.groups) {
      sum.append(h('div', {}, g.name + '：最低 ', h('b', {}, fmt(g.lowest)), '，中位數 ', h('b', {}, fmt(g.median)), h('span', { class: 'muted' }, '（前 ' + g.count + ' 筆）')));
    }
    const lst = h('div', { class: 'lst' });
    for (const row of r.listings) {
      const L = row.listing || {}, it = row.item || {};
      const p = L.price;
      const price = p ? (fmt(p.amount) + ' ' + currencyName(p.currency)) : '無標價';
      const acct = L.account || {};
      const online = !!(acct.online && (acct.online.status !== 'offline'));
      const instant = L.fee != null || L.price && L.method === 'psapi' || L.method === 'psapi';
      const mods = [];
      for (const k of ['enchantMods', 'implicitMods', 'runeMods', 'fracturedMods', 'explicitMods', 'desecratedMods', 'craftedMods']) {
        for (const m of it[k] || []) mods.push(stripMarkup(modText(m)));
      }
      lst.append(h('div', { class: 'row' },
        h('div', { class: 'top' },
          h('span', { class: 'price' }, price),
          h('span', { class: 'badge' }, instant ? '即刻購買' : '面對面'),
          h('span', { class: online ? 'online' : 'offline' }, online ? '● 在線' : '○ 離線'),
          h('span', { class: 'muted' }, acct.name || ''),
          h('span', { class: 'muted' }, relTime(L.indexed))),
        mods.length ? h('div', { class: 'modsline' }, mods.join('\n')) : null));
    }
    const link = h('a', { class: 'open btn', target: '_blank', rel: 'noopener',
      href: 'https://www.pathofexile.com/trade2/search/poe2/' + encodeURIComponent(r.league) + '/' + encodeURIComponent(r.queryId) }, '在完整市集開啟此篩選');
    out.replaceChildren(sum, lst, link);
  }

  // ================================================================ triggers
  function decodeB64Url(s) {
    let b = String(s).replace(/-/g, '+').replace(/_/g, '/');
    while (b.length % 4) b += '=';
    const bin = atob(b);
    const bytes = new Uint8Array(bin.length);
    for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
    return new TextDecoder('utf-8').decode(bytes);
  }

  let lastHash = '';
  function consumeHash() {
    const hash = location.hash || '';
    const i = hash.indexOf(HASH_KEY);
    if (i < 0) return false;
    if (hash === lastHash) return false;
    lastHash = hash;
    const enc = hash.slice(i + HASH_KEY.length).split('&')[0];
    try { history.replaceState(null, '', location.pathname + location.search); } catch (e) { /* ignore */ }
    lastHash = '';
    let text = '';
    try { text = decodeB64Url(decodeURIComponent(enc)); } catch (e) { text = ''; }
    const start = () => { ensureUI(); if (text) loadText(text, true); else openDrawer(null); };
    if (document.documentElement) start();
    else document.addEventListener('DOMContentLoaded', start, { once: true });
    return true;
  }

  function isEditable(el) {
    if (!el || el.nodeType !== 1) return false;
    const tag = (el.tagName || '').toLowerCase();
    if (tag === 'input' || tag === 'textarea' || tag === 'select') return true;
    if (el.isContentEditable) return true;
    return false;
  }

  function installTriggers() {
    window.addEventListener('hashchange', consumeHash);
    document.addEventListener('paste', (e) => {
      const path = typeof e.composedPath === 'function' ? e.composedPath() : [e.target];
      if (path.some((n) => isEditable(n))) return;
      if (isEditable(document.activeElement)) return;
      const text = e.clipboardData && e.clipboardData.getData('text/plain');
      if (!looksLikeItem(text)) return;
      e.preventDefault();
      openDrawer(text);
    }, true);
    const boot = () => { ensureUI(); consumeHash(); };
    if (document.documentElement) boot();
    else document.addEventListener('readystatechange', () => { if (document.documentElement) boot(); }, { once: true });
    setTimeout(consumeHash, 800);
  }

  if (typeof document !== 'undefined' && document.addEventListener) installTriggers();

  window.__poe2zhPrice = {
    parsePoe2ItemText, buildQuery, resolveMod, runPriceCheck, summarize, detectLeague, looksLikeItem,
    buildReverseIndex, lookupName, lookupBase, decodeB64Url, loadText, consumeHash,
  };
})();
