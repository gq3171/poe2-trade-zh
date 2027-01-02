// PoE2 1.0 Item Clipboard Parser, Official zh-TW Dictionary Reverse-Index & Trade2 Query Builder
// Works in both browser (window.PoE2Parser) and Node.js (globalThis.PoE2Parser).
(function (root) {
  'use strict';

  const DEFAULT_LEAGUE = 'Conquerors of Wraeclast';

  const RARITY_COLOR = {
    Unique: '#af6025',
    Rare: '#ffff77',
    Magic: '#8888ff',
    Normal: '#c8c8c8',
    Gem: '#1ba29b',
    Currency: '#aa9e82',
  };
  const RARITY_TW = {
    Unique: '傳奇',
    Rare: '稀有',
    Magic: '魔法',
    Normal: '普通',
    Gem: '寶石',
    Currency: '通貨',
  };
  const GROUP_TW = {
    implicit: '固定',
    enchant: '附魔',
    rune: '符文',
    fractured: '破裂',
    desecrated: '褻瀆',
    crafted: '工藝',
    skill: '技能',
    sanctum: '聖域',
  };

  const dict = () => root.__POE2ZH_DICT__ || null;

  function s2t(s) {
    const S = root.__POE2ZH_S2T__;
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

  function extractNumbers(text) {
    const t = stripMarkup(text).replace(/\uFF0B/g, '+').replace(/[\uFF0D\u2212]/g, '-');
    const m = t.match(new RegExp(NUM_SRC, 'g')) || [];
    return m.map((x) => parseFloat(x)).filter((n) => !Number.isNaN(n));
  }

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
  const META_PREFIX = /^(物品種類|item class|稀有度|rarity|物品等級|item level|品質|quality|需求|requirements|等級|level|插槽|sockets|堆疊數量|stack size|備註|note|地圖階級|map tier|換界石階級|waystone tier|區域等級|area level|護符欄位|charm slots|精魂|spirit|物理傷害|physical damage|元素傷害|elemental damage|閃電傷害|lightning damage|冰冷傷害|cold damage|火焰傷害|fire damage|混沌傷害|chaos damage|暴擊率|critical hit chance|每秒攻擊次數|attacks per second|護甲值|護甲|armou?r|閃避值|閃避|evasion rating|evasion|能量護盾|energy shield|符文保護|保護|ward|runic ward|格擋機率|block chance|重新載入時間|reload time|範圍|radius|力量|敏捷|智慧|str|dex|int|strength|dexterity|intelligence|魔符階級|talisman tier)\s*[:：]/i;
  const FLAG_LINES = /^(已汙染|已污染|corrupted|已複製|mirrored|破裂之物|fractured item|聖化的|sanctified|不可調整的|unmodifiable|未鑑定|unidentified|雙重已汙染|twice corrupted)$/i;

  function splitTag(line) {
    let group = null;
    let t = String(line == null ? '' : line);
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

  const ROLL_RANGE_RE = /\(\s*(-?\d+(?:\.\d+)?)\s*[-–—~]\s*(-?\d+(?:\.\d+)?)\s*\)/g;

  function extractRollRange(line) {
    const re = new RegExp(ROLL_RANGE_RE.source, 'g');
    const found = [];
    let m;
    while ((m = re.exec(String(line || '')))) {
      found.push(m[1] + '-' + m[2]);
    }
    return found.join(', ');
  }

  function parseAffixHeader(line) {
    const inner = String(line || '').replace(/^\{\s*/, '').replace(/\s*\}$/, '');
    let affixType = '';
    if (/前綴|prefix/i.test(inner)) affixType = 'prefix';
    else if (/後綴|suffix/i.test(inner)) affixType = 'suffix';
    else if (/固定|implicit/i.test(inner)) affixType = 'implicit';
    else if (/附魔|enchant/i.test(inner)) affixType = 'enchant';
    else if (/符文|增幅|rune|augment/i.test(inner)) affixType = 'rune';
    else if (/破裂|fractured/i.test(inner)) affixType = 'fractured';
    else if (/褻瀆|desecrated/i.test(inner)) affixType = 'desecrated';
    const tierM = /(?:階層|阶层|階級|阶级|等階|等阶|層級|层级|Tier)\s*[:：]?\s*(\d+)/i.exec(inner) || /\(\s*T(\d+)\s*\)/i.exec(inner);
    const tier = tierM ? parseInt(tierM[1], 10) : null;
    let modName = '';
    const nameM = /[「"]([^」"]+)[」"]/.exec(inner);
    if (nameM) modName = nameM[1].trim();
    let tags = [];
    const tagM = /[—–-]\s*([^}]+)$/.exec(inner);
    if (tagM) {
      tags = tagM[1].split(/[,，]/).map((x) => x.trim()).filter(Boolean);
    }
    return { affixType, tier, modName, tags, headerId: inner };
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

  function translateModLine(line) {
    if (line == null) return '';
    let domain = null;
    let s = '';
    if (typeof line === 'string') {
      s = line;
    } else if (typeof line === 'object') {
      domain = line.domain || null;
      s = line.description || line.text || '';
    } else {
      s = String(line);
    }
    s = stripMarkup(s).trim();
    if (!s) return '';
    if (hasCJK(s)) return s2t(s);
    const tagged = splitTag(s);
    const cleaned = stripRollRanges(tagged.text);
    const group = tagged.group || (domain && domain !== 'explicit' ? domain : null);
    const r = resolveMod(cleaned, group);
    const tw = displayTw(cleaned, r);
    const g = group && GROUP_TW[group] ? '（' + GROUP_TW[group] + '）' : '';
    return tw + g;
  }


  const SKILL_LEVEL_RE = /(技能的等級|技能等級|寶石等級|所有[^\n]*技能[^\n]*等級|Level of all [^\n]* Skills?|Level of [^\n]* Gems?|Level of [^\n]* Skills?)/i;
  const DISCRETE_MOD_RE = /(額外[^\n]*箭矢|額外[^\n]*投射物|additional Arrows?|additional Projectiles?|最大[^\n]*抗性|maximum [^\n]* Resistances?|額外[^\n]*圖騰|額外[^\n]*召喚|額外[^\n]*護符|額外[^\n]*詛咒|additional Totems?|additional Minions?|additional Charms?|additional Curses?|鑲孔|Has \d+ Sockets?)/i;
  const CORE_MOD_RE = /(技能的等級|技能等級|寶石等級|Level of [^\n]*(?:Skills?|Gems?)|最大生命|maximum Life|精魂|Spirit|抗性|Resistance|護甲|Armou?r|閃避|Evasion|能量護盾|Energy Shield|保護|Ward|移動速度|Movement Speed|暴擊|Critical|攻擊速度|Attack Speed|施法速度|Cast Speed|傷害|Damage|額外[^\n]*(?:箭矢|投射物)|additional (?:Arrow|Projectile))/i;
  const PROP_EXTRACT_RE = /^(保護|符文保護|護甲值|護甲|閃避值|閃避|能量護盾|格擋機率|精魂|物理傷害|元素傷害|Armou?r|Evasion Rating|Evasion|Energy Shield|Ward|Runic Ward|Block Chance|Spirit)\s*[:：]\s*([^\n]+)$/i;
  const PROP_LABEL_MAP = {
    '保護': '保護', '符文保護': '保護', 'ward': '保護', 'runic ward': '保護',
    '護甲值': '護甲', '護甲': '護甲', 'armour': '護甲', 'armor': '護甲',
    '閃避值': '閃避', '閃避': '閃避', 'evasion rating': '閃避', 'evasion': '閃避',
    '能量護盾': '能量護盾', 'energy shield': '能量護盾',
    '格擋機率': '格擋', 'block chance': '格擋',
    '精魂': '精魂', 'spirit': '精魂',
    '物理傷害': '物傷', '元素傷害': '元傷',
  };

  function isSkillLevelMod(mod) {
    if (!mod) return false;
    const txt = String(mod.twText || mod.text || mod.rawText || '');
    return SKILL_LEVEL_RE.test(txt);
  }

  function isExactValueMod(mod) {
    if (!mod) return false;
    const txt = String(mod.twText || mod.text || mod.rawText || '');
    if (SKILL_LEVEL_RE.test(txt)) return true;
    if (DISCRETE_MOD_RE.test(txt)) return true;
    const val = mod.value;
    if (typeof val === 'number' && Number.isInteger(val) && val > 0 && val <= 6) {
      const isRange = Array.isArray(mod.values) && mod.values.length >= 2 && /(adds|附加|added|至|\bto\b)/i.test(txt);
      if (!txt.includes('%') && !isRange) return true;
    }
    return false;
  }

  function isCoreMod(mod) {
    if (!mod) return false;
    if (isSkillLevelMod(mod)) return true;
    const txt = String(mod.twText || mod.text || mod.rawText || '');
    return CORE_MOD_RE.test(txt);
  }

  function computeModMin(mod, tolerance) {
    if (!mod || mod.value == null) return null;
    const val = Number(mod.value);
    if (!Number.isFinite(val)) return null;
    const tol = typeof tolerance === 'number' && tolerance > 0 ? tolerance : 0.85;
    if (isExactValueMod(mod) || tol >= 1) return val;
    if (val > 0) return Math.floor(val * tol);
    if (val < 0) return Math.ceil(val * tol);
    return val;
  }

  function makeMod(rawText, cleaned, r, groupHint) {
    const values = r ? r.values : extractNumbers(cleaned);
    let value = null;
    if (values.length >= 2 && /(adds|附加|added|至|\bto\b)/i.test(cleaned) && /(damage|傷害|thorns|荊棘)/i.test(cleaned)) {
      value = Math.round(((values[0] + values[1]) / 2) * 100) / 100;
    } else if (values.length) {
      value = values[0];
    }
    const twText = displayTw(cleaned, r);
    const modObj = {
      rawText, text: cleaned, twText, statId: r ? r.statId : null,
      group: r ? r.group : (groupHint || null), tagGroup: groupHint || null, groupMismatch: !!(r && r.groupMismatch),
      values, value, exact: false, skillLevel: false, core: false,
      suggestedMin: null, suggestedMax: null, min: null, max: null, checked: false, matched: !!r,
    };
    modObj.skillLevel = isSkillLevelMod(modObj);
    modObj.exact = isExactValueMod(modObj);
    modObj.core = isCoreMod(modObj);
    if (value != null) {
      if (value > 0) {
        modObj.suggestedMin = computeModMin(modObj, 0.85);
      } else if (value < 0) {
        modObj.suggestedMax = modObj.exact ? value : Math.ceil(value * 0.85);
      }
      modObj.min = modObj.suggestedMin;
      modObj.max = modObj.suggestedMax;
    }
    return modObj;
  }


  const TRADE_CATEGORY_BY_CLASS = {
    '爪': 'weapon.claw', 'claws': 'weapon.claw',
    '匕首': 'weapon.dagger', 'daggers': 'weapon.dagger',
    '單手劍': 'weapon.onesword', 'one hand swords': 'weapon.onesword',
    '單手斧': 'weapon.oneaxe', 'one hand axes': 'weapon.oneaxe',
    '單手錘': 'weapon.onemace', 'one hand maces': 'weapon.onemace',
    '長鋒': 'weapon.spear', 'spears': 'weapon.spear',
    '鏈錘': 'weapon.flail', 'flails': 'weapon.flail',
    '雙手劍': 'weapon.twosword', 'two hand swords': 'weapon.twosword',
    '雙手斧': 'weapon.twoaxe', 'two hand axes': 'weapon.twoaxe',
    '雙手錘': 'weapon.twomace', 'two hand maces': 'weapon.twomace',
    '細杖': 'weapon.warstaff', 'quarterstaves': 'weapon.warstaff', 'warstaves': 'weapon.warstaff',
    '魔符': 'weapon.talisman', 'talismans': 'weapon.talisman',
    '弓': 'weapon.bow', 'bows': 'weapon.bow',
    '十字弓': 'weapon.crossbow', 'crossbows': 'weapon.crossbow',
    '法杖': 'weapon.wand', 'wands': 'weapon.wand',
    '權杖': 'weapon.sceptre', 'sceptres': 'weapon.sceptre',
    '長杖': 'weapon.staff', 'staves': 'weapon.staff',
    '陷阱': 'weapon.trap',
    '頭盔': 'armour.helmet', '頭部': 'armour.helmet', 'helmets': 'armour.helmet',
    '胸甲': 'armour.chest', 'body armours': 'armour.chest',
    '手套': 'armour.gloves', 'gloves': 'armour.gloves',
    '鞋子': 'armour.boots', 'boots': 'armour.boots',
    '箭袋': 'armour.quiver', 'quivers': 'armour.quiver',
    '盾牌': 'armour.shield', 'shields': 'armour.shield',
    '紋章盾': 'armour.crestshield', 'crest shields': 'armour.crestshield',
    '塔盾': 'armour.towershield', 'tower shields': 'armour.towershield',
    '輕盾': 'armour.buckler', 'bucklers': 'armour.buckler',
    '圓盾': 'armour.targe', 'targes': 'armour.targe',
    '法器': 'armour.focus', 'foci': 'armour.focus',
    '項鍊': 'accessory.amulet', '護身符': 'accessory.amulet', 'amulets': 'accessory.amulet',
    '腰帶': 'accessory.belt', 'belts': 'accessory.belt',
    '戒指': 'accessory.ring', 'rings': 'accessory.ring',
    '技能寶石': 'gem.activegem', 'skill gems': 'gem.activegem', 'active skill gems': 'gem.activegem',
    '輔助寶石': 'gem.supportgem', 'support gems': 'gem.supportgem',
    '精魂寶石': 'gem.metagem', 'spirit gems': 'gem.metagem', 'meta gems': 'gem.metagem',
    '寶石': 'gem', 'gems': 'gem',
    '珠寶': 'jewel', 'jewels': 'jewel',
    '換界石': 'map.waystone', '换界石': 'map.waystone', 'waystones': 'map.waystone',
    '碑牌': 'map.tablet', '石板': 'map.tablet', '先驅者碑牌': 'map.tablet', 'tablets': 'map.tablet', 'precursor tablets': 'map.tablet',
    '護符': 'flask.charm', 'charms': 'flask.charm',
    '生命藥劑': 'flask.life', 'life flasks': 'flask.life',
    '魔力藥劑': 'flask.mana', 'mana flasks': 'flask.mana',
    '藥劑': 'flask', 'flasks': 'flask',
    '聖物': 'sanctum.relic', 'relics': 'sanctum.relic',
    '巨靈巴雅': 'map.barya', 'barya': 'map.barya', 'djinn barya': 'map.barya',
    '銘刻試煉': 'map.ultimatum', 'inscribed ultimatum': 'map.ultimatum',
    '探險日誌': 'map.logbook', 'expedition logbooks': 'map.logbook',
    '裂痕石': 'map.breachstone', 'breachstones': 'map.breachstone',
    '地圖碎片': 'map.fragment', 'map fragments': 'map.fragment',
  };

  function isTabletItem(it) {
    if (!it) return false;
    const cls = String(it.itemClass || '');
    const cat = String(tradeCategoryFor(cls) || it.tradeCategory || '').toLowerCase();
    if (it.tabletUses != null) return true;
    return cat === 'map.tablet' || /碑牌|石板|tablet/i.test(cls);
  }
  function isWaystoneItem(it) {
    if (!it) return false;
    const cls = String(it.itemClass || '');
    const cat = String(tradeCategoryFor(cls) || it.tradeCategory || '').toLowerCase();
    if (it.waystoneTier != null) return true;
    return cat === 'map.waystone' || /換界石|换界石|waystone/i.test(cls);
  }

  function tradeCategoryFor(itemClass) {
    const key = String(itemClass || '').trim().toLowerCase();
    if (!key) return '';
    if (TRADE_CATEGORY_BY_CLASS[key]) return TRADE_CATEGORY_BY_CLASS[key];
    const raw = String(itemClass || '').trim();
    return TRADE_CATEGORY_BY_CLASS[raw] || '';
  }

  function parseMetricNumber(text) {
    const m = String(text || '').match(/-?\d+(?:\.\d+)?/);
    return m ? Number(m[0]) : null;
  }


  function damageAverage(raw, labels) {
    const text = String(raw || '');
    for (const label of labels) {
      const re = new RegExp('(?:^|\\n)\\s*' + label + '\\s*[:：]\\s*([^\\n]+)', 'i');
      const m = re.exec(text);
      if (!m) continue;
      const nums = [...m[1].matchAll(/-?\d+(?:\.\d+)?/g)].map((x) => Number(x[0]));
      if (nums.length >= 2) {
        let a = nums[0], b = nums[1];
        if (a >= 0 && b < 0 && /\d\s*[-–—]\s*\d/.test(m[1])) b = Math.abs(b);
        return (a + b) / 2;
      }
      if (nums.length === 1) return nums[0];
    }
    return null;
  }

  function elementalAverage(raw) {
    const parts = [
      damageAverage(raw, ['火焰傷害', 'Fire Damage']),
      damageAverage(raw, ['冰冷傷害', 'Cold Damage']),
      damageAverage(raw, ['閃電傷害', 'Lightning Damage']),
    ].filter((n) => n != null);
    if (parts.length) return parts.reduce((a, b) => a + b, 0);
    return damageAverage(raw, ['元素傷害', 'Elemental Damage']);
  }

  function round1(n) {
    return Math.round(n * 10) / 10;
  }

  function computeItemStats(res) {
    const raw = res.rawText || '';
    const aps = damageAverage(raw, ['每秒攻擊次數', 'Attacks per Second']);
    const crit = damageAverage(raw, ['暴擊率', 'Critical Hit Chance', 'Critical Strike Chance']);
    const phys = damageAverage(raw, ['物理傷害', 'Physical Damage']);
    const elem = elementalAverage(raw);
    const chaos = damageAverage(raw, ['混沌傷害', 'Chaos Damage']);
    if (aps != null) res.aps = aps;
    if (crit != null) res.critChance = crit;
    if (aps != null && phys != null) res.pdps = round1(phys * aps);
    if (aps != null && elem != null) res.edps = round1(elem * aps);
    if (aps != null && chaos != null) res.chaosDps = round1(chaos * aps);
    if (res.pdps != null || res.edps != null || res.chaosDps != null) {
      const totalAvg = (phys || 0) + (elem || 0) + (chaos || 0);
      res.dps = round1(totalAvg * aps);
    }
    const prop = (labels) => {
      for (const p of res.properties || []) {
        if (labels.some((lb) => String(p.label || '').includes(lb))) {
          const n = parseMetricNumber(p.value);
          if (n != null) return n;
        }
      }
      return damageAverage(raw, labels);
    };
    const armour = prop(['護甲', 'Armour', 'Armor']);
    const evasion = prop(['閃避', 'Evasion']);
    const es = prop(['能量護盾', 'Energy Shield']);
    const block = prop(['格擋', 'Block']);
    const spirit = prop(['精魂', 'Spirit']);
    if (armour != null) res.armour = armour;
    if (evasion != null) res.evasion = evasion;
    if (es != null) res.energyShield = es;
    if (block != null) res.block = block;
    if (spirit != null) res.spirit = spirit;

    // Quality baseline (0% baseline when quality > 0, 20% projection when quality < 20, Patch 1.0 cap = 50%)
    const q = res.quality != null ? res.quality : 0;
    if (q > 0) {
      const baseDiv = 1 + q / 100;
      if (res.pdps != null && res.pdps > 0) res.pdpsAt0 = round1(res.pdps / baseDiv);
      if (res.armour != null && res.armour > 0) res.armourAt0 = Math.round(res.armour / baseDiv);
      if (res.evasion != null && res.evasion > 0) res.evasionAt0 = Math.round(res.evasion / baseDiv);
      if (res.energyShield != null && res.energyShield > 0) res.esAt0 = Math.round(res.energyShield / baseDiv);
    }
    if (q > 20) res.overQuality = true;
    if (q >= 0 && q < 20) {
      const qFactor = 1.2 / (1 + q / 100);
      if (res.pdps != null && res.pdps > 0) {
        res.pdpsAt20 = round1(res.pdps * qFactor);
        res.dpsAt20 = round1(res.pdpsAt20 + (res.edps || 0) + (res.chaosDps || 0));
      }
      if (res.armour != null && res.armour > 0) res.armourAt20 = Math.round(res.armour * qFactor);
      if (res.evasion != null && res.evasion > 0) res.evasionAt20 = Math.round(res.evasion * qFactor);
      if (res.energyShield != null && res.energyShield > 0) res.esAt20 = Math.round(res.energyShield * qFactor);
    }

    // Aggregate pseudo totals from non-rune mods
    let fire = 0, cold = 0, light = 0, chaosRes = 0, life = 0, str = 0, dex = 0, intel = 0;
    for (const m of res.mods || []) {
      if (m.group === 'rune' || m.tagGroup === 'rune' || m.group === 'skill') continue;
      const v = typeof m.value === 'number' ? m.value : null;
      if (v == null || !Number.isFinite(v)) continue;
      const t = (m.twText || m.text || '');
      if (/全部元素抗性|all Elemental Resistances/i.test(t)) { fire += v; cold += v; light += v; }
      else {
        if (/火焰抗性|Fire Resistance/i.test(t) && !/最大|maximum/i.test(t)) fire += v;
        if (/冰冷抗性|Cold Resistance/i.test(t) && !/最大|maximum/i.test(t)) cold += v;
        if (/閃電抗性|Lightning Resistance/i.test(t) && !/最大|maximum/i.test(t)) light += v;
      }
      if (/混沌抗性|Chaos Resistance/i.test(t) && !/最大|maximum/i.test(t)) chaosRes += v;
      if (/最大生命|maximum Life/i.test(t) && !/%/.test(t)) life += v;
      if (/全部能力值|all Attributes/i.test(t) && !/%/.test(t)) { str += v; dex += v; intel += v; }
      else {
        if (/(?:力量|Strength)(?!需求| Requirement)/i.test(t) && !/%/.test(t)) str += v;
        if (/(?:敏捷|Dexterity)(?!需求| Requirement)/i.test(t) && !/%/.test(t)) dex += v;
        if (/(?:智慧|Intelligence)(?!需求| Requirement)/i.test(t) && !/%/.test(t)) intel += v;
      }
    }
    const totalEleRes = Math.round(fire + cold + light);
    const totalRes = Math.round(totalEleRes + chaosRes);
    const totalAttributes = Math.round(str + dex + intel);
    res.pseudo = {
      totalEleRes,
      totalChaosRes: Math.round(chaosRes),
      totalRes,
      totalLife: Math.round(life),
      totalAttributes,
      openPrefixes: res.openPrefixes,
      openSuffixes: res.openSuffixes,
    };

    // Fracturing potential (explicit mods only, excluding desecrated/crafted/enchant/rune/implicit/fractured/skill)
    let fracturable = 0;
    const rollPcts = [];
    const isWaystone = res.waystoneTier != null || /換界石|Waystone/i.test(res.itemClass || '');
    const brickMods = [];
    const BRICK_RE = /玩家最大.*抗性|maximum Player Resistances|恢復率降低|less Recovery Rate of Life and Energy Shield|怪物穿透|Monsters Penetrate|怪物.*暴擊|Monsters have.*Critical|無法偷取|Cannot Leech|無法回復|Cannot Regenerate/i;

    for (const m of res.mods || []) {
      const grp = String(m.group || 'explicit').toLowerCase();
      const aff = String(m.affixType || '').toLowerCase();
      const tg = String(m.tagGroup || '').toLowerCase();
      const nonFrac = new Set(['desecrated', 'crafted', 'enchant', 'rune', 'implicit', 'fractured', 'skill']);
      if (!nonFrac.has(grp) && !nonFrac.has(tg) && aff !== 'desecrated' && aff !== 'fractured') {
        fracturable++;
      }
      if (m.rollRange && typeof m.value === 'number') {
        const rm = /^\s*(-?\d+(?:\.\d+)?)\s*[-–—~]\s*(-?\d+(?:\.\d+)?)\s*$/.exec(String(m.rollRange));
        if (rm) {
          let lo = parseFloat(rm[1]);
          let hi = parseFloat(rm[2]);
          if (lo > hi) { const tmp = lo; lo = hi; hi = tmp; }
          if (hi !== lo) {
            const rawPct = (m.value - lo) / (hi - lo);
            if (m.value > hi) m.overMaxRoll = true;
            const pct = Math.max(0, Math.min(100, Math.round(rawPct * 100)));
            m.rollPerfection = pct;
            if (grp !== 'rune' && grp !== 'skill') rollPcts.push(pct);
          }
        }
      }
      if (isWaystone) {
        const txt = m.twText || m.text || m.rawText || '';
        if (BRICK_RE.test(txt)) brickMods.push(txt);
      }
    }
    res.fracturableModCount = fracturable;
    res.canFracture = res.rarity === 'Rare' && !res.corrupted && !res.mirrored && !res.sanctified && !res.fractured && fracturable >= 4;
    if (res.rarity === 'Unique' && rollPcts.length > 0) {
      res.uniqueRollPct = Math.round(rollPcts.reduce((a, b) => a + b, 0) / rollPcts.length);
    }
    if (brickMods.length > 0) res.waystoneBrickMods = brickMods;
  }

  function modLine(m) {
    return String((m && (m.twText || m.text || m.rawText)) || '');
  }
  function isRuneMod(m) {
    return m && (m.group === 'rune' || m.tagGroup === 'rune');
  }
  function pctIncreased(text, kind) {
    const t = String(text || '');
    const patterns = {
      phys: [
        /增加\s*(\d+(?:\.\d+)?)\s*%\s*物理傷害/,
        /(\d+(?:\.\d+)?)\s*%\s*increased\s+Physical Damage/i,
      ],
      aps: [
        /增加\s*(\d+(?:\.\d+)?)\s*%\s*攻擊速度/,
        /(\d+(?:\.\d+)?)\s*%\s*increased\s+Attack Speed/i,
      ],
    };
    for (const re of patterns[kind] || []) {
      const m = re.exec(t);
      if (m) return Number(m[1]);
    }
    return 0;
  }
  function flatAdded(text) {
    const t = String(text || '');
    const m = /(?:附加|Adds)\s*(\d+(?:\.\d+)?)\s*(?:至|to)\s*(\d+(?:\.\d+)?)\s*(物理|火焰|冰冷|閃電|混沌|Physical|Fire|Cold|Lightning|Chaos)/i.exec(t);
    if (!m) return null;
    const avg = (Number(m[1]) + Number(m[2])) / 2;
    const kind = m[3].toLowerCase();
    if (/物理|physical/.test(kind)) return { kind: 'phys', avg };
    if (/混沌|chaos/.test(kind)) return { kind: 'chaos', avg };
    if (/火焰|冰冷|閃電|fire|cold|lightning/.test(kind)) return { kind: 'elem', avg };
    return null;
  }
  function defencePct(text) {
    const t = String(text || '');
    if (/抗性|Resistance/i.test(t)) return null;
    const zh = /增加\s*(\d+(?:\.\d+)?)\s*%\s*(.+)/.exec(t);
    const en = /(\d+(?:\.\d+)?)\s*%\s*increased\s+(.+)/i.exec(t);
    const m = zh || en;
    if (!m) return null;
    const pct = Number(m[1]);
    const tail = m[2];
    const armour = /護甲|Armou?r/i.test(tail);
    const evasion = /閃避|Evasion/i.test(tail);
    const es = /能量護盾|Energy Shield/i.test(tail);
    if (!armour && !evasion && !es) return null;
    return { pct, armour, evasion, es };
  }
  function flatDefence(text) {
    const t = String(text || '').trim();
    const m = /^\+?\s*(\d+(?:\.\d+)?)\s*(?:最大)?\s*(護甲值?|閃避值?|能量護盾)/.exec(t)
      || /^\+?\s*(\d+(?:\.\d+)?)\s*(?:to\s+)?(?:maximum\s+)?(Armou?r|Evasion(?: Rating)?|Energy Shield)/i.exec(t);
    if (!m) return null;
    const n = Number(m[1]);
    const k = m[2];
    if (/護甲|Armou?r/i.test(k)) return { kind: 'armour', n };
    if (/閃避|Evasion/i.test(k)) return { kind: 'evasion', n };
    if (/能量護盾|Energy Shield/i.test(k)) return { kind: 'es', n };
    return null;
  }

  function computeBareStats(res) {
    const mods = res.mods || [];
    if (!mods.some(isRuneMod)) return;
    let explicitIncPhys = 0, runeIncPhys = 0;
    let explicitIncAps = 0, runeIncAps = 0;
    let runeFlatPhys = 0, runeFlatElem = 0, runeFlatChaos = 0;
    const def = {
      armour: { explicitInc: 0, runeInc: 0, runeFlat: 0 },
      evasion: { explicitInc: 0, runeInc: 0, runeFlat: 0 },
      es: { explicitInc: 0, runeInc: 0, runeFlat: 0 },
    };
    for (const m of mods) {
      const text = modLine(m);
      const rune = isRuneMod(m);
      const grp = String(m.group || '');
      if (grp === 'skill') continue;
      const ip = pctIncreased(text, 'phys');
      if (ip) {
        if (rune) runeIncPhys += ip;
        else explicitIncPhys += ip;
      }
      const ia = pctIncreased(text, 'aps');
      if (ia) {
        if (rune) runeIncAps += ia;
        else explicitIncAps += ia;
      }
      if (rune) {
        const fl = flatAdded(text);
        if (fl) {
          if (fl.kind === 'phys') runeFlatPhys += fl.avg;
          else if (fl.kind === 'elem') runeFlatElem += fl.avg;
          else if (fl.kind === 'chaos') runeFlatChaos += fl.avg;
        }
        const fd = flatDefence(text);
        if (fd) def[fd.kind].runeFlat += fd.n;
      }
      const dp = defencePct(text);
      if (dp) {
        for (const k of ['armour', 'evasion', 'es']) {
          if (!dp[k]) continue;
          if (rune) def[k].runeInc += dp.pct;
          else def[k].explicitInc += dp.pct;
        }
      }
    }

    const q = res.quality != null ? res.quality : 0;
    const qMul = 1 + q / 100;
    const aps = res.aps;
    let apsRatio = 1;
    if (runeIncAps > 0 && aps != null) {
      apsRatio = (1 + explicitIncAps / 100) / (1 + (explicitIncAps + runeIncAps) / 100);
      res.apsBare = round1(aps * apsRatio);
    }

    if (res.pdps != null && (runeIncPhys > 0 || runeFlatPhys > 0 || (runeIncAps > 0 && res.pdps > 0))) {
      let bare = res.pdps;
      if (runeFlatPhys > 0 && aps != null) {
        const flatDps = runeFlatPhys * aps * (1 + (explicitIncPhys + runeIncPhys) / 100) * qMul;
        bare -= flatDps;
      }
      if (runeIncPhys > 0) {
        bare = bare * (1 + explicitIncPhys / 100) / (1 + (explicitIncPhys + runeIncPhys) / 100);
      }
      bare *= apsRatio;
      res.pdpsBare = round1(Math.max(0, bare));
    }
    if (res.edps != null && (runeFlatElem > 0 || (runeIncAps > 0 && res.edps > 0))) {
      let bare = res.edps;
      if (runeFlatElem > 0 && aps != null) bare -= runeFlatElem * aps;
      bare *= apsRatio;
      res.edpsBare = round1(Math.max(0, bare));
    }
    if (res.chaosDps != null && (runeFlatChaos > 0 || (runeIncAps > 0 && res.chaosDps > 0))) {
      let bare = res.chaosDps;
      if (runeFlatChaos > 0 && aps != null) bare -= runeFlatChaos * aps;
      bare *= apsRatio;
      res.chaosDpsBare = round1(Math.max(0, bare));
    }
    if (res.pdpsBare != null || res.edpsBare != null || res.chaosDpsBare != null) {
      const p = res.pdpsBare != null ? res.pdpsBare : (res.pdps || 0);
      const e = res.edpsBare != null ? res.edpsBare : (res.edps || 0);
      const c = res.chaosDpsBare != null ? res.chaosDpsBare : (res.chaosDps || 0);
      res.dpsBare = round1(p + e + c);
    }

    const stripDef = (displayed, bucket) => {
      if (displayed == null) return null;
      if (!(bucket.runeInc > 0 || bucket.runeFlat > 0)) return null;
      let bare = displayed;
      if (bucket.runeFlat > 0) {
        bare -= bucket.runeFlat * (1 + (bucket.explicitInc + bucket.runeInc) / 100) * qMul;
      }
      if (bucket.runeInc > 0) {
        bare = bare * (1 + bucket.explicitInc / 100) / (1 + (bucket.explicitInc + bucket.runeInc) / 100);
      }
      return Math.max(0, Math.round(bare));
    };
    const ab = stripDef(res.armour, def.armour);
    const eb = stripDef(res.evasion, def.evasion);
    const sb = stripDef(res.energyShield, def.es);
    if (ab != null) res.armourBare = ab;
    if (eb != null) res.evasionBare = eb;
    if (sb != null) res.esBare = sb;
  }

  function extractAnointNotable(res) {
    const tryLine = (line) => {
      const t = String(line || '').replace(/\s*[（(]\s*(?:enchant|附魔)\s*[)）]\s*$/i, '').trim();
      const m = /^(?:配置|Allocates)\s+(.+)$/i.exec(t);
      if (!m) return '';
      return m[1].replace(/\s*[（(]\s*(?:enchant|附魔)\s*[)）]\s*$/i, '').trim();
    };
    for (const m of res.mods || []) {
      const name = tryLine(m.text) || tryLine(m.twText) || tryLine(m.rawText);
      if (name) return name;
    }
    for (const line of String(res.rawText || '').split('\n')) {
      const name = tryLine(line.trim());
      if (name) return name;
    }
    return '';
  }


  function resolveGrantedSkill(line) {
    const raw = String(line || '').trim();
    let r = resolveMod(raw, 'skill');
    const body = raw.replace(/^(?:賦予技能|Grants Skill)\s*[:：]\s*/i, '').trim();
    let level = null;
    let skillName = body;
    const lvM = /^(?:等級|Level)\s*(\d+)\s+(.+)$/i.exec(body);
    if (lvM) {
      level = parseInt(lvM[1], 10);
      skillName = lvM[2].trim();
    }
    if (!r && skillName) {
      const synthetic = (hasCJK(skillName) ? '賦予技能: 等級 ' + (level || 1) + ' ' : 'Grants Skill: Level ' + (level || 1) + ' ') + skillName;
      r = resolveMod(synthetic, 'skill');
    }
    if (!r && skillName) {
      const D = dict();
      const byId = (D && D.stats && D.stats.byId) || {};
      const enById = (D && D.stats && D.stats.enById) || {};
      const target = s2t(skillName).toLowerCase();
      for (const id of Object.keys(byId)) {
        if (!id.startsWith('skill.')) continue;
        const tw = String(byId[id] || '').replace(/^賦予技能\s*[:：]\s*(?:等級\s*#\s*)?/i, '').trim().toLowerCase();
        const en = String(enById[id] || '').replace(/^Grants Skill\s*[:：]\s*(?:Level\s*#\s*)?/i, '').trim().toLowerCase();
        if (tw === target || en === target) {
          r = { statId: id, group: 'skill', values: level != null ? [level] : [], template: byId[id] };
          break;
        }
      }
    }
    return { r, skillName, level };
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
      corrupted: false, unidentified: false, mirrored: false, fractured: false, sanctified: false, twiceCorrupted: false, desecrated: false, mutated: false,
      qualityType: '', grantedSkill: '', grantedSkillLevel: null, grantedSkillStatId: '',
      gemLevel: null, gemSockets: 0, waystoneTier: null, mapPackSize: null, mapIIR: null, mapRareMonsters: null, mapRevives: null, mapBonus: null,
      tabletUses: null, charmSlots: null, runeMods: [], socketedCount: 0, pseudo: null,
      overQuality: false, fracturableModCount: 0, canFracture: false, uniqueRollPct: null, waystoneDeliriumPct: null, waystoneBrickMods: [], anointNotable: '',
      properties: [], mods: [], warnings: [], rawText: text,
      prefixCount: 0, suffixCount: 0, openPrefixes: null, openSuffixes: null, hasAffixInfo: false, sockets: 0, reqLevel: null,
    };
    if (!looksLikeItem(text)) { res.warnings.push('不是 PoE2 裝備文字'); return res; }

    const head = sections[0].map((l) => l.trim()).filter(Boolean);
    let nameLines = [];
    let seenRarity = false;
    for (const l of head) {
      let m = /^(?:物品種類|物品类别|Item Class)\s*[:：]\s*(.*)$/i.exec(l) || /^(?:物品種類|Item Class)\s*[:：]\s*(.*)$/i.exec(s2t(l));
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
      const reqInline = /^(?:需求|Requirements)\s*[:：]\s*(?:等級|Level)\s*(\d+)/i.exec(l);
      if (reqInline) res.reqLevel = parseInt(reqInline[1], 10);
      const sock = /^(?:插槽|Sockets)\s*[:：]\s*(.*)$/i.exec(l);
      if (sock) {
        const tokens = sock[1].split(/[\s\-]+/).map((x) => x.trim()).filter(Boolean);
        const letters = tokens.filter((x) => /^[SRGBWA]$/i.test(x));
        if (letters.length) res.sockets = letters.length;
        else if (/^\d+$/.test(sock[1].trim())) res.sockets = parseInt(sock[1].trim(), 10);
      }
      m = /^(?:品質|Quality)(?:\s*[（(]([^)）]+)[)）])?\s*[:：]\s*\+?(\d+)%?(?:\s*[（(]([^)）]+)[)）])?/i.exec(l);
      if (m) {
        res.quality = parseInt(m[2], 10);
        const qt = (m[1] || m[3] || '').trim();
        if (qt && !/^(augmented|已強化|已增幅)$/i.test(qt)) res.qualityType = qt;
      }
      if (/^(已汙染|已污染|已腐化|Corrupted)$/i.test(l)) res.corrupted = true;
      if (/^(未鑑定|Unidentified)$/i.test(l)) res.unidentified = true;
      if (/^(已複製|Mirrored)$/i.test(l)) res.mirrored = true;
      if (/^(破裂之物|已破裂|已分裂|Fractured Item|Fractured)$/i.test(l)) res.fractured = true;
      if (/^(聖化的|已聖化|Sanctified)$/i.test(l)) res.sanctified = true;
      if (/^(雙重已汙染|雙重已污染|Twice Corrupted)$/i.test(l)) { res.twiceCorrupted = true; res.corrupted = true; }
      if (/^(褻瀆|已褻瀆|Desecrated)$/i.test(l)) res.desecrated = true;
      if (/^(突變|已突變|Cultivated|Mutated)$/i.test(l)) res.mutated = true;
      m = /^(?:換界石階級|地圖階級|Waystone Tier|Map Tier)\s*[:：]\s*(\d+)/i.exec(l);
      if (m) res.waystoneTier = parseInt(m[1], 10);
      m = /^(?:怪物群大小|Monster Pack Size)\s*[:：]\s*\+?(\d+)/i.exec(l);
      if (m) res.mapPackSize = parseInt(m[1], 10);
      m = /^(?:物品稀有度|Item Rarity)\s*[:：]\s*\+?(\d+)/i.exec(l);
      if (m) res.mapIIR = parseInt(m[1], 10);
      m = /^(?:稀有怪物|Rare Monsters)\s*[:：]\s*\+?(\d+)/i.exec(l);
      if (m) res.mapRareMonsters = parseInt(m[1], 10);
      m = /^(?:復活次數|Revives Available)\s*[:：]\s*(\d+)/i.exec(l);
      if (m) res.mapRevives = parseInt(m[1], 10);
      m = /^(?:換界石掉落機率|Waystone Drop Chance)\s*[:：]\s*\+?(\d+)/i.exec(l);
      if (m) res.mapBonus = parseInt(m[1], 10);
      const delM = /(\d+)%\s*(?:譫妄|Delirious)/i.exec(l) || /譫妄.*?(\d+)%/i.exec(l);
      if (delM) res.waystoneDeliriumPct = parseInt(delM[1], 10);
      m = /^(?:剩餘(?:使用)?次數|剩余次数|剩余使用次数|Uses Remaining)\s*[:：]\s*(\d+)/i.exec(l) || /^(\d+)\s*次(?:剩餘|剩余)?使用(?:次數|次数)?$/i.exec(l);
      if (m) res.tabletUses = parseInt(m[1], 10);
      m = /^(?:護符欄位|Charm Slots?)\s*[:：]\s*(\d+)/i.exec(l);
      if (m) res.charmSlots = parseInt(m[1], 10);
      m = /^(?:輔助寶石插槽|寶石插槽|Support Gem Sockets|Gem Sockets)\s*[:：]\s*(\d+)/i.exec(l);
      if (m) res.gemSockets = parseInt(m[1], 10);
      const pm = PROP_EXTRACT_RE.exec(l);
      if (pm) {
        const key = pm[1].trim().toLowerCase();
        const label = PROP_LABEL_MAP[key] || PROP_LABEL_MAP[pm[1].trim()] || pm[1].trim();
        const val = pm[2].replace(/\s*\([^)]*\)/g, '').trim();
        if (val && !res.properties.some((p) => p.label === label)) {
          res.properties.push({ label, value: val });
        }
      }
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
      let headerInfo = null;
      for (let li = 0; li < sec.length; li++) {
        const l = sec[li];
        if (/^\{.*\}$/.test(l)) {
          headerGroup = null;
          for (const [re, g] of HEADER_GROUPS) if (re.test(l)) { headerGroup = g; break; }
          headerInfo = parseAffixHeader(l);
          if (headerInfo.affixType === 'prefix' || headerInfo.affixType === 'suffix' || headerInfo.tier != null) {
            res.hasAffixInfo = true;
          }
          if (headerInfo.affixType === 'prefix') res.prefixCount += 1;
          if (headerInfo.affixType === 'suffix') res.suffixCount += 1;
          continue;
        }
        if (FLAG_LINES.test(l)) continue;
        if (/^(賦予技能|Grants Skill)\s*[:：]/i.test(l)) {
          const gs = resolveGrantedSkill(l);
          res.grantedSkill = gs.skillName || l.replace(/^(賦予技能|Grants Skill)\s*[:：]\s*/i, '').trim();
          res.grantedSkillLevel = gs.level;
          if (gs.r) {
            res.grantedSkillStatId = gs.r.statId;
            const mod = makeMod(l, l, gs.r, 'skill');
            if (gs.level != null) { mod.value = gs.level; mod.exact = true; mod.min = gs.level; mod.suggestedMin = gs.level; }
            res.mods.push(mod);
          }
          continue;
        }
        if (META_PREFIX.test(l)) continue;
        if (/^"[\s\S]*"$/.test(l) || /^「[\s\S]*」$/.test(l)) continue;
        const tagged = splitTag(l);
        const rollRange = extractRollRange(tagged.text);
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
        const modObj = makeMod(rawText, cleaned, r, group);
        if (rollRange) modObj.rollRange = rollRange;
        if (headerInfo) {
          if (headerInfo.affixType) modObj.affixType = headerInfo.affixType;
          if (headerInfo.tier != null) modObj.tier = headerInfo.tier;
          if (headerInfo.modName) modObj.modName = headerInfo.modName;
          if (headerInfo.tags && headerInfo.tags.length) modObj.tags = headerInfo.tags;
        }
        res.mods.push(modObj);
      }
    }

    const isUnique = res.rarity === 'Unique';
    for (const m of res.mods) m.checked = false;
    if (!isUnique) {
      const eligible = res.mods.filter((m) => m.statId && m.group !== 'skill' && m.group !== 'rune' && m.tagGroup !== 'rune' && !m.groupMismatch);
      let checkedCount = 0;
      // 1. Always auto-check skill/gem level mods first (highest priority)
      for (const m of eligible) {
        if (m.skillLevel) {
          m.checked = true;
          checkedCount++;
        }
      }
      // 2. Then core mods up to 5 total
      for (const m of eligible) {
        if (checkedCount >= 5) break;
        if (!m.checked && m.core) {
          m.checked = true;
          checkedCount++;
        }
      }
      // 3. Fill remaining slots up to 5
      for (const m of eligible) {
        if (checkedCount >= 5) break;
        if (!m.checked) {
          m.checked = true;
          checkedCount++;
        }
      }
    }
    if (res.hasAffixInfo && res.rarity === 'Rare') {
      res.openPrefixes = Math.max(0, 3 - res.prefixCount);
      res.openSuffixes = Math.max(0, 3 - res.suffixCount);
    }

    for (const sec of sections) {
      let inReq = false;
      const isGemItem = res.rarity === 'Gem' || /寶石|Gem/i.test(res.itemClass);
      for (const raw of sec) {
        const l = raw.trim();
        if (/^(?:需求|Requirements)\s*[:：]\s*$/i.test(l)) { inReq = true; continue; }
        if (isGemItem && !inReq && res.gemLevel == null) {
          const gm = /^(?:等級|Level)\s*[:：]\s*(\d+)/i.exec(l);
          if (gm) res.gemLevel = parseInt(gm[1], 10);
        }
        if (inReq) {
          const lm = /^(?:等級|Level)\s*[:：]?\s*(\d+)/i.exec(l);
          if (lm && res.reqLevel == null) res.reqLevel = parseInt(lm[1], 10);
          if (/^(?:等級|Level)\b/i.test(l)) continue;
          if (/^(?:力量|敏捷|智慧|Strength|Dexterity|Intelligence|Str|Dex|Int)\b/i.test(l)) continue;
          inReq = false;
        }
      }
    }
    if ((res.rarity === 'Gem' || /寶石|Gem/i.test(res.itemClass)) && res.gemSockets === 0 && res.sockets > 0) {
      res.gemSockets = res.sockets;
    }
    for (const m of res.mods) {
      if (m.group === 'rune' || m.tagGroup === 'rune') {
        res.runeMods.push(m.twText || m.text);
      }
      if (m.group === 'fractured' || m.tagGroup === 'fractured' || m.affixType === 'fractured') res.fractured = true;
      if (m.group === 'desecrated' || m.tagGroup === 'desecrated' || m.affixType === 'desecrated') res.desecrated = true;
    }
    res.socketedCount = res.runeMods.length;
    if (res.sockets > 0 && res.socketedCount > res.sockets) res.socketedCount = res.sockets;
    computeItemStats(res);
    computeBareStats(res);
    res.anointNotable = extractAnointNotable(res);
    res.ok = !!(res.rarity || res.baseType);
    return res;
  }

  function numOrNull(v) {
    if (v === '' || v == null) return null;
    const n = Number(v);
    return Number.isFinite(n) ? n : null;
  }

  function isAsciiBaseType(value) {
    const s = String(value || '').trim();
    if (!s || s.length > 80) return false;
    if (/[\u3400-\u9FFF\uF900-\uFAFF]/.test(s)) return false;
    if (!/[A-Za-z\u00C0-\u024F]/.test(s)) return false;
    return true;
  }

  function isAsciiUniqueName(value) {
    return isAsciiBaseType(value);
  }

  function safeStatId(id) {
    const s = String(id || '').trim();
    if (!s) return '';
    if (!/^[a-z]+\.[A-Za-z0-9_]+$/.test(s)) return '';
    return s;
  }

  function buildQuery(item, opts) {
    opts = opts || {};
    const q = { status: { option: opts.status || 'securable' }, stats: [{ type: 'and', filters: [] }] };
    const base = isAsciiBaseType(item.enBaseType) ? String(item.enBaseType).trim() : '';
    const category = tradeCategoryFor(item.itemClass);
    if (item.rarity === 'Unique' && isAsciiUniqueName(item.enName)) {
      q.name = String(item.enName).trim();
      if (base) q.type = base;
    } else if (item.rarity === 'Magic') {
      // Magic names include prefixes/suffixes. Prefer category + stats.
      // Only pin the base when the un-affixed English base type is known.
      if (base) {
        q.type = base;
      } else if (category) {
        q.filters = { type_filters: { filters: { category: { option: category } } } };
      }
    } else if (base) {
      q.type = base;
    } else if (category) {
      q.filters = { type_filters: { filters: { category: { option: category } } } };
    }
    const seen = new Set();
    for (const m of item.mods || []) {
      const statId = safeStatId(m.statId);
      if (!m.checked || !statId || seen.has(statId)) continue;
      seen.add(statId);
      const f = { id: statId, disabled: false };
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
    if (opts.minSockets > 0) {
      q.filters = q.filters || {};
      q.filters.equipment_filters = q.filters.equipment_filters || { filters: {} };
      q.filters.equipment_filters.filters = q.filters.equipment_filters.filters || {};
      q.filters.equipment_filters.filters.rune_sockets = { min: opts.minSockets };
    }
    if (opts.minIlvl > 0) {
      q.filters = q.filters || {};
      q.filters.type_filters = q.filters.type_filters || { filters: {} };
      q.filters.type_filters.filters = q.filters.type_filters.filters || {};
      q.filters.type_filters.filters.ilvl = { min: Number(opts.minIlvl) };
    }
    if (opts.minQuality > 0) {
      q.filters = q.filters || {};
      q.filters.type_filters = q.filters.type_filters || { filters: {} };
      q.filters.type_filters.filters = q.filters.type_filters.filters || {};
      q.filters.type_filters.filters.quality = { min: Number(opts.minQuality) };
    }
    if (opts.gemLevel > 0 || opts.gemSockets > 0) {
      q.filters = q.filters || {};
      q.filters.misc_filters = q.filters.misc_filters || { filters: {} };
      q.filters.misc_filters.filters = q.filters.misc_filters.filters || {};
      if (opts.gemLevel > 0) q.filters.misc_filters.filters.gem_level = { min: Number(opts.gemLevel) };
      if (opts.gemSockets > 0) q.filters.misc_filters.filters.gem_sockets = { min: Number(opts.gemSockets) };
    }
    if (opts.waystoneTier > 0) {
      q.filters = q.filters || {};
      q.filters.map_filters = q.filters.map_filters || { filters: {} };
      q.filters.map_filters.filters = q.filters.map_filters.filters || {};
      q.filters.map_filters.filters.map_tier = { min: Number(opts.waystoneTier) };
    }
    if (Array.isArray(opts.pseudoFilters)) {
      for (const pf of opts.pseudoFilters) {
        const pid = safeStatId(pf && pf.id);
        if (!pid || seen.has(pid)) continue;
        seen.add(pid);
        const f = { id: pid, disabled: false };
        if (pf.min != null && Number.isFinite(Number(pf.min))) f.value = { min: Number(pf.min) };
        q.stats[0].filters.push(f);
      }
    }
    if (opts.collapse !== false || opts.indexed) {
      q.filters = q.filters || {};
      q.filters.trade_filters = q.filters.trade_filters || { filters: {} };
      q.filters.trade_filters.filters = q.filters.trade_filters.filters || {};
      if (opts.collapse !== false) q.filters.trade_filters.filters.collapse = { option: 'true' };
      if (opts.indexed) q.filters.trade_filters.filters.indexed = { option: String(opts.indexed) };
    }
    return { query: q, sort: { price: 'asc' } };
  }

  function stripRarityFilter(query) {
    const tf = query && query.filters && query.filters.type_filters && query.filters.type_filters.filters;
    if (tf && tf.rarity) delete tf.rarity;
    if (tf && Object.keys(tf).length === 0) {
      delete query.filters.type_filters;
      if (Object.keys(query.filters).length === 0) delete query.filters;
    }
  }

  function buildFallbackQuery(item, opts) {
    const copy = Object.assign({}, item, { enBaseType: '', enName: item.rarity === 'Unique' ? item.enName : '' });
    const built = buildQuery(copy, opts);
    const category = tradeCategoryFor(item.itemClass);
    delete built.query.type;
    if (item.rarity !== 'Unique') delete built.query.name;
    stripRarityFilter(built.query);
    if (category) {
      built.query.filters = built.query.filters || {};
      built.query.filters.type_filters = built.query.filters.type_filters || { filters: {} };
      built.query.filters.type_filters.filters.category = { option: category };
    }
    stripRarityFilter(built.query);
    return built;
  }

  function buildLooseQuery(item, opts) {
    const built = buildFallbackQuery(item, opts);
    const tf = built.query.filters && built.query.filters.type_filters && built.query.filters.type_filters.filters;
    if (tf && tf.category) delete tf.category;
    stripRarityFilter(built.query);
    if (built.query.stats && built.query.stats[0] && Array.isArray(built.query.stats[0].filters)) {
      built.query.stats[0].filters = built.query.stats[0].filters.filter((f) => f && safeStatId(f.id));
    }
    return built;
  }

  function currencyName(id) {
    const D = dict();
    return (D && D.static && D.static.ids && D.static.ids[id]) || id;
  }

  function buildBuckets(sortedArr) {
    if (!sortedArr.length) return [];
    const min = sortedArr[0];
    const max = sortedArr[sortedArr.length - 1];
    if (min === max || sortedArr.length <= 2) {
      return [{ label: String(min), count: sortedArr.length, pct: 100 }];
    }
    // Group by exact value if <= 5 distinct values
    const counts = new Map();
    for (const v of sortedArr) counts.set(v, (counts.get(v) || 0) + 1);
    if (counts.size <= 5) {
      const maxC = Math.max(...counts.values());
      return Array.from(counts.entries()).map(([v, c]) => ({
        label: String(v),
        count: c,
        pct: Math.max(12, Math.round((c / maxC) * 100)),
      }));
    }
    const numBuckets = 4;
    const step = (max - min) / numBuckets;
    const buckets = [];
    for (let i = 0; i < numBuckets; i++) {
      const lo = min + i * step;
      const hi = i === numBuckets - 1 ? max : min + (i + 1) * step;
      const cnt = sortedArr.filter((v) => v >= lo && (i === numBuckets - 1 ? v <= hi : v < hi)).length;
      const loStr = Math.round(lo * 10) / 10;
      const hiStr = Math.round(hi * 10) / 10;
      buckets.push({ label: loStr === hiStr ? String(loStr) : (loStr + '–' + hiStr), count: cnt, pct: 0 });
    }
    const maxC = Math.max(1, ...buckets.map((b) => b.count));
    for (const b of buckets) b.pct = b.count ? Math.max(12, Math.round((b.count / maxC) * 100)) : 0;
    return buckets.filter((b) => b.count > 0);
  }

  function percentile(sorted, p) {
    const n = sorted.length;
    if (!n) return 0;
    if (n === 1 || p <= 0) return Math.round(sorted[0] * 100) / 100;
    if (p >= 1) return Math.round(sorted[n - 1] * 100) / 100;
    const idx = p * (n - 1);
    const lo = Math.floor(idx);
    const hi = Math.ceil(idx);
    if (lo === hi) return Math.round(sorted[lo] * 100) / 100;
    const frac = idx - lo;
    return Math.round((sorted[lo] + (sorted[hi] - sorted[lo]) * frac) * 100) / 100;
  }

  function normalizeRates(rates) {
    if (!rates) return null;
    let divEx = Number(rates.divineToExalted || 0);
    let divCh = Number(rates.divineToChaos || 0);
    let chEx = Number(rates.chaosToExalted || 0);
    if (chEx <= 0 && divEx > 0 && divCh > 0) chEx = Math.round((divEx / divCh) * 100) / 100;
    if (divEx <= 0 && divCh > 0 && chEx > 0) divEx = Math.round((divCh * chEx) * 100) / 100;
    if (divEx <= 0 && chEx <= 0) return null;
    return { divineToExalted: divEx, divineToChaos: divCh, chaosToExalted: chEx };
  }

  function toExalted(amount, cur, rates) {
    if (!rates || !(amount > 0)) return null;
    const c = String(cur || '').toLowerCase().trim();
    if (c === 'exalted' || c === 'exalted orb') return amount;
    if ((c === 'divine' || c === 'divine orb') && rates.divineToExalted > 0) return amount * rates.divineToExalted;
    if ((c === 'chaos' || c === 'chaos orb') && rates.chaosToExalted > 0) return amount * rates.chaosToExalted;
    return null;
  }

  function computeGroupStats(cur, name, items, divisor) {
    items.sort((a, b) => a.amount - b.amount);
    const div = divisor > 0 ? divisor : 1;
    const arr = items.map((x) => Math.round((x.amount / div) * 100) / 100);
    const lowest = arr[0];
    const p10 = percentile(arr, 0.10);
    const p25 = percentile(arr, 0.25);
    const median = percentile(arr, 0.50);
    const p75 = percentile(arr, 0.75);
    let trimmedArr = arr;
    if (arr.length >= 5) {
      const cut = Math.max(1, Math.floor(arr.length * 0.1));
      trimmedArr = arr.slice(cut, arr.length - cut);
    }
    const sum = trimmedArr.reduce((acc, v) => acc + v, 0);
    const trimmedMean = Math.round((sum / Math.max(1, trimmedArr.length)) * 100) / 100;

    let staleCount7d = 0;
    let freshCount24h = 0;
    for (const it of items) {
      if (it.hasAge) {
        if (it.ageHours >= 168) staleCount7d++;
        if (it.ageHours < 24) freshCount24h++;
      }
    }

    const powers = items.map((x) => x.power).filter((v) => v > 0).sort((a, b) => a - b);
    const medianPower = powers.length >= 3 ? powers[Math.floor(powers.length / 2)] : 0;
    const sockList = items.map((x) => x.sockets).filter((v) => v > 0).sort((a, b) => a - b);
    const medianSockets = sockList.length >= 3 ? sockList[Math.floor(sockList.length / 2)] : 0;

    let fixer = false;
    let weakLow = false;
    if (arr.length >= 4 && median > 0) {
      const lowCount = Math.min(2, arr.length);
      const lowItems = items.slice(0, lowCount);
      const veryLow = lowItems.some((x) => (x.amount / div) < median * 0.55);
      const oldLow = lowItems.some((x) => (x.amount / div) < median * 0.55 && x.ageHours >= 2);
      const sharpGap = arr[0] < median * 0.55 && arr[Math.min(2, arr.length - 1)] >= median * 0.8;
      if (veryLow && (oldLow || sharpGap)) {
        const cheapest = items[0];
        const weakerPower = medianPower > 0 && cheapest.power > 0 && cheapest.power < medianPower * 0.85;
        const weakerSockets = medianSockets >= 2 && cheapest.sockets > 0 && cheapest.sockets < medianSockets;
        if (weakerPower || weakerSockets) weakLow = true;
        else fixer = true;
      }
    }

    return {
      currency: cur,
      name,
      count: arr.length,
      lowest,
      p10,
      p25,
      median,
      p75,
      trimmedMean,
      staleCount7d,
      freshCount24h,
      ...liquidityStats(arr.length, arr.length, freshCount24h, staleCount7d),
      buckets: buildBuckets(arr),
      priceFixerSuspected: fixer,
      weakLowOutlier: weakLow,
    };
  }

  function classifyLiquidity(count, sample, fresh24h, stale7d) {
    if (!(sample > 0)) sample = count;
    if (!(count > 0)) count = sample;
    const r2 = (v) => Math.round(v * 100) / 100;
    const freshRatio24h = sample > 0 ? r2(fresh24h / sample) : 0;
    const staleRatio7d = sample > 0 ? r2(stale7d / sample) : 0;
    let liquidityLevel = 'medium';
    if (count <= 1) liquidityLevel = 'illiquid';
    else if (staleRatio7d >= 0.6 && fresh24h === 0) liquidityLevel = 'illiquid';
    else if (count >= 10 && (fresh24h >= 3 || freshRatio24h >= 0.35) && staleRatio7d < 0.35) liquidityLevel = 'high';
    else if (count < 5 || staleRatio7d >= 0.45) liquidityLevel = 'low';
    return { liquidityLevel, freshRatio24h, staleRatio7d };
  }

  function liquidityStats(count, sample, fresh24h, stale7d) {
    return classifyLiquidity(count, sample, fresh24h, stale7d);
  }

  function detectBaitListings(entries) {
    const n = entries.length;
    const flagsByOrigIdx = new Map();
    if (n < 5) {
      return { filteredCount: 0, reason: '', flagsByOrigIdx, cleanEntries: entries };
    }
    const sorted = entries.slice().sort((a, b) => a.amount - b.amount);
    const vals = sorted.map((x) => x.amount);
    const powers = sorted.map((x) => x.power).filter((v) => v > 0).sort((a, b) => a - b);
    const medianPower = powers.length >= 3 ? powers[Math.floor(powers.length / 2)] : 0;
    const sockList = sorted.map((x) => x.sockets).filter((v) => v > 0).sort((a, b) => a - b);
    const medianSockets = sockList.length >= 3 ? sockList[Math.floor(sockList.length / 2)] : 0;
    const isWeaker = (e) => {
      if (medianPower > 0 && e.power > 0 && e.power < medianPower * 0.85) return true;
      if (medianSockets >= 2 && e.sockets > 0 && e.sockets < medianSockets) return true;
      return false;
    };

    const rawMedian = percentile(vals, 0.50);
    let skip = Math.floor(n * 0.3);
    if (n - skip < 3) skip = Math.max(0, n - 3);
    const bodyMedian = percentile(vals.slice(skip), 0.50);
    let refMedian = rawMedian;
    if (bodyMedian > refMedian && skip > 0 && sorted[skip - 1].amount > 0 && sorted[skip].amount >= sorted[skip - 1].amount * 2.5) {
      refMedian = bodyMedian;
    }
    if (!(refMedian > 0)) {
      return { filteredCount: 0, reason: '', flagsByOrigIdx, cleanEntries: entries };
    }

    const maxRemovable = n - 3;
    const flagged = new Array(n).fill(false);
    const reasons = new Array(n).fill('');
    let flaggedCount = 0;

    // Pass 1: Repeated identical ultra-low prices from same seller
    const spMap = new Map();
    for (let i = 0; i < n; i++) {
      const acc = String(sorted[i].account || '').trim().toLowerCase();
      if (!acc) continue;
      if (sorted[i].amount <= refMedian * 0.45) {
        const key = acc + '|' + Math.round(sorted[i].amount * 100);
        if (!spMap.has(key)) spMap.set(key, []);
        spMap.get(key).push(i);
      }
    }
    for (const idxs of spMap.values()) {
      if (idxs.length < 2) continue;
      const lowVal = sorted[idxs[0]].amount;
      if (refMedian < lowVal * 2.0) continue;
      for (const si of idxs) {
        if (flaggedCount >= maxRemovable) break;
        if (isWeaker(sorted[si])) continue;
        if (!flagged[si]) {
          flagged[si] = true;
          reasons[si] = '同賣家重複超低價';
          flaggedCount++;
        }
      }
    }

    // Pass 2: Extreme low front wall (1E bait or <= 25% median with >= 2.5x gap)
    let candEnd = 0;
    for (let i = 0; i < n && i < maxRemovable; i++) {
      const v = sorted[i].amount;
      const isOneEx = v <= 1.01 && String(sorted[i].rawCurrency || '').toLowerCase().includes('exalt');
      if (v <= refMedian * 0.25 || (isOneEx && refMedian >= 4.0)) {
        candEnd = i + 1;
      } else {
        break;
      }
    }
    if (candEnd > 0 && candEnd < n) {
      const maxCand = sorted[candEnd - 1].amount;
      const firstClean = sorted[candEnd].amount;
      if (maxCand > 0 && firstClean / maxCand >= 2.5) {
        for (let i = 0; i < candEnd; i++) {
          if (flagged[i]) continue;
          if (flaggedCount >= maxRemovable) break;
          if (isWeaker(sorted[i])) continue;
          flagged[i] = true;
          const isOneEx = sorted[i].amount <= 1.01 && String(sorted[i].rawCurrency || '').toLowerCase().includes('exalt');
          reasons[i] = isOneEx ? '1 崇高石疑似釣魚單' : '低於市價 25% 且斷層明顯';
          flaggedCount++;
        }
      }
    }

    if (flaggedCount === 0 || n - flaggedCount < 3) {
      return { filteredCount: 0, reason: '', flagsByOrigIdx, cleanEntries: entries };
    }

    const cleanEntries = [];
    let oneExCount = 0;
    let sameSellerCount = 0;
    for (let i = 0; i < n; i++) {
      if (flagged[i]) {
        flagsByOrigIdx.set(sorted[i].origIdx, { isBait: true, baitReason: reasons[i] });
        if (reasons[i].includes('1 崇高石')) oneExCount++;
        else if (reasons[i].includes('同賣家')) sameSellerCount++;
      } else {
        cleanEntries.push(sorted[i]);
      }
    }
    let reason = '已自動剔除 ' + flaggedCount + ' 筆極端低價疑似釣魚單';
    if (oneExCount === flaggedCount) reason = '已自動剔除 ' + flaggedCount + ' 筆 1 崇高石疑似釣魚單';
    else if (sameSellerCount === flaggedCount) reason = '已自動剔除 ' + flaggedCount + ' 筆同賣家重複超低價單';

    return { filteredCount: flaggedCount, reason, flagsByOrigIdx, cleanEntries };
  }

  function isNonEquipmentLocal(it) {
    if (!it) return true;
    const cls = String(it.itemClass || '').toLowerCase();
    const cat = String(tradeCategoryFor(it.itemClass || '') || '').toLowerCase();
    const rarity = String(it.rarity || '').toLowerCase();
    if (rarity === 'currency' || rarity === 'gem') return true;
    const kws = ['currency', '通貨', 'gem', '寶石', 'waystone', '換界石', 'tablet', '碑牌', '石板', 'relic', '聖物', 'flask', '藥劑', 'charm', '護符', 'omen', '預兆', 'rune', '符文', 'soul core', '靈魂核心', 'catalyst', '催化劑'];
    if (kws.some((k) => cls.includes(k) || cat.includes(k))) return true;
    if (it.waystoneTier != null || it.tabletUses != null || it.gemLevel != null) return true;
    return false;
  }

  function isLockedLocal(it) {
    if (!it) return { locked: false, msg: '' };
    if (it.twiceCorrupted) return { locked: true, msg: '裝備為雙重已汙染，品質與插槽已鎖定無法再加工' };
    if (it.corrupted) return { locked: true, msg: '裝備已汙染，品質與插槽已鎖定無法再加工' };
    if (it.mirrored) return { locked: true, msg: '裝備已複製（Mirrored），無法再打品質、開槽或加工' };
    if (it.sanctified) return { locked: true, msg: '裝備已聖化（Sanctified），詞綴與品質已鎖定無法再改造' };
    return { locked: false, msg: '' };
  }

  function parseExistingIncPhysLocal(it) {
    let total = 0;
    for (const m of (it.mods || [])) {
      if (m.group === 'rune' || m.tagGroup === 'rune') continue;
      const t = String(m.twText || m.text || '');
      const mTw = t.match(/增加\s*([0-9]+(?:\.[0-9]+)?)%\s*物理傷害/);
      const mEn = !mTw ? t.match(/([0-9]+(?:\.[0-9]+)?)%\s*increased\s+Physical\s+Damage/i) : null;
      const hit = mTw || mEn;
      if (hit) total += Number(hit[1]) || 0;
    }
    return total;
  }

  function computeItemPotential(it) {
    if (!it || isNonEquipmentLocal(it)) return { show: false };
    const { locked, msg: lockedMsg } = isLockedLocal(it);
    const q = it.quality != null && it.quality > 0 ? it.quality : 0;
    const emptySockets = Math.max(0, (it.sockets || 0) - (it.socketedCount || 0));
    const cat = String(tradeCategoryFor(it.itemClass || '') || '').toLowerCase();
    const isWeapon = (it.dps != null && it.dps > 0) || (it.pdps != null && it.pdps > 0) || cat.startsWith('weapon');
    const isArmour = (it.armour != null && it.armour > 0) || (it.evasion != null && it.evasion > 0) || (it.energyShield != null && it.energyShield > 0) || cat.startsWith('armour');
    const isJewellery = /項鍊|amulet|戒指|ring|腰帶|belt|珠寶|jewel/i.test((it.itemClass || '') + ' ' + cat);

    if (isWeapon && ((it.dps != null && it.dps > 0) || (it.pdps != null && it.pdps > 0))) {
      const curPdps = it.pdps || 0;
      const curEdps = it.edps || 0;
      const curChaos = it.chaosDps || 0;
      const curDps = it.dps != null && it.dps > 0 ? it.dps : round1(curPdps + curEdps + curChaos);
      const out = { show: true, category: 'weapon', headline: '', details: [], corruptedNote: '' };
      if (locked) {
        out.headline = '當前 DPS ' + round1(curDps) + '（物 ' + round1(curPdps) + ' / 元 ' + round1(curEdps) + '）';
        out.corruptedNote = lockedMsg;
        return out;
      }
      let pdps20 = curPdps;
      let dps20 = curDps;
      if (q < 20 && curPdps > 0) {
        pdps20 = it.pdpsAt20 != null ? it.pdpsAt20 : round1(curPdps * (1.2 / (1 + q / 100)));
        dps20 = it.dpsAt20 != null ? it.dpsAt20 : round1(pdps20 + curEdps + curChaos);
      }
      if (q < 20 && dps20 > curDps + 0.5) {
        const gainPct = Math.round((dps20 / curDps - 1) * 100);
        out.headline = '當前 DPS ' + round1(curDps) + ' → 滿 20% 品 ~' + round1(dps20) + ' (+' + gainPct + '%)';
      } else {
        out.headline = '當前 DPS ' + round1(curDps) + '（物 ' + round1(curPdps) + ' / 元 ' + round1(curEdps) + ' · 品質 +' + q + '%）';
      }
      if (curPdps > 0 && emptySockets > 0) {
        const existingInc = parseExistingIncPhysLocal(it);
        const mult = (100 + existingInc + emptySockets * 20) / (100 + existingInc);
        const pdpsWithRunes = round1(pdps20 * mult);
        const dpsWithRunes = round1(pdpsWithRunes + curEdps + curChaos);
        out.details.push('空 ' + emptySockets + ' 符文槽（補滿鐵符文理論 DPS ~' + dpsWithRunes + '）');
      }
      return out;
    }

    if (isArmour) {
      const out = { show: true, category: 'armour', headline: '', details: [], corruptedNote: '' };
      const qFactor = (!locked && q < 20) ? (1.2 / (1 + q / 100)) : 1;
      const defParts = [];
      const addDef = (label, cur, at20) => {
        if (!(cur > 0)) return;
        const cVal = Math.round(cur);
        if (!locked && q < 20) {
          const p20 = at20 > 0 ? Math.round(at20) : Math.round(cVal * qFactor);
          if (p20 > cVal) {
            defParts.push(label + ' ' + cVal + ' → 滿品 ~' + p20);
            return;
          }
        }
        defParts.push(label + ' ' + cVal);
      };
      addDef('護甲', it.armour, it.armourAt20);
      addDef('閃避', it.evasion, it.evasionAt20);
      addDef('護盾', it.energyShield, it.esAt20);
      if (defParts.length) out.headline = defParts.join(' ｜ ');

      const resParts = [];
      if (it.pseudo) {
        if (it.pseudo.totalEleRes > 0) resParts.push('總元素抗性 +' + it.pseudo.totalEleRes + '%');
        if (it.pseudo.totalChaosRes > 0) resParts.push('混沌抗性 +' + it.pseudo.totalChaosRes + '%');
        if (it.pseudo.totalLife > 0) resParts.push('最大生命 +' + it.pseudo.totalLife);
      }
      if (resParts.length) out.details.push(resParts.join(' · '));
      if (locked) out.corruptedNote = lockedMsg;
      else if (emptySockets > 0) out.details.push('空 ' + emptySockets + ' 符文槽（可補抗性／防禦符文）');

      if (!out.headline && out.details.length) {
        out.headline = out.details.shift();
      }
      out.show = !!(out.headline || out.details.length || out.corruptedNote);
      return out;
    }

    if (isJewellery && it.pseudo) {
      const parts = [];
      if (it.pseudo.totalEleRes > 0) parts.push('總元素抗性 +' + it.pseudo.totalEleRes + '%');
      if (it.pseudo.totalChaosRes > 0) parts.push('混沌抗性 +' + it.pseudo.totalChaosRes + '%');
      if (it.pseudo.totalLife > 0) parts.push('最大生命 +' + it.pseudo.totalLife);
      if (parts.length) {
        return { show: true, category: 'jewellery', headline: parts.join(' · '), details: [], corruptedNote: locked ? lockedMsg : '' };
      }
    }
    return { show: false };
  }

  function computeCraftingSuggestions(it) {
    if (!it || isNonEquipmentLocal(it)) return { show: false, tips: [] };
    const rarity = String(it.rarity || '').toLowerCase();
    if (rarity === 'normal' && !(it.ilvl >= 80)) return { show: false, tips: [] };
    const { locked, msg: lockedMsg } = isLockedLocal(it);
    if (locked) return { show: true, tips: [lockedMsg] };

    const tips = [];
    const q = it.quality != null && it.quality > 0 ? it.quality : 0;
    const cat = String(tradeCategoryFor(it.itemClass || '') || '').toLowerCase();
    const isWeapon = (it.dps != null && it.dps > 0) || (it.pdps != null && it.pdps > 0) || cat.startsWith('weapon');
    const isArmour = (it.armour != null && it.armour > 0) || (it.evasion != null && it.evasion > 0) || (it.energyShield != null && it.energyShield > 0) || cat.startsWith('armour');
    const isJewellery = /項鍊|amulet|戒指|ring|腰帶|belt|珠寶|jewel/i.test((it.itemClass || '') + ' ' + cat);
    const isAmulet = /項鍊|amulet/i.test((it.itemClass || '') + ' ' + cat);

    if (q < 20 && (isWeapon || isArmour)) {
      const gainPct = Math.round((1.2 / (1 + q / 100) - 1) * 100);
      if (isWeapon && it.pdps > 0) {
        tips.push('尚未打滿 20% 品質（目前 +' + q + '%），補滿磨刀石後物理 DPS 約可再升 +' + gainPct + '%');
      } else if (isArmour && (it.armour > 0 || it.evasion > 0 || it.energyShield > 0)) {
        tips.push('尚未打滿 20% 品質（目前 +' + q + '%），補滿護甲片後基礎防禦約可再升 +' + gainPct + '%');
      }
    }

    const emptySockets = Math.max(0, (it.sockets || 0) - (it.socketedCount || 0));
    if (emptySockets > 0) {
      tips.push(isWeapon
        ? ('尚有 ' + emptySockets + ' 個空符文插槽，可補鐵符文或元素傷害符文直接提升面板與賣相')
        : ('尚有 ' + emptySockets + ' 個空符文插槽，可補元素抗性或防禦符文提升賣相'));
    } else if ((it.sockets || 0) === 0 && (isWeapon || isArmour) && !isJewellery) {
      tips.push('尚未開啟符文插槽，可用工匠石開孔後補核心符文提升成交率');
    }

    if (rarity === 'rare') {
      if (it.hasAffixInfo) {
        const openP = it.openPrefixes || 0;
        const openS = it.openSuffixes || 0;
        if (openP > 0 || openS > 0) {
          const openParts = [];
          if (openP > 0) openParts.push(openP + ' 空前綴');
          if (openS > 0) openParts.push(openS + ' 空後綴');
          tips.push('目前 ' + (it.prefixCount || 0) + ' 前 ' + (it.suffixCount || 0) + ' 後（尚有 ' + openParts.join('、') + '）');
        }
      } else {
        const nonExp = new Set(['implicit', 'enchant', 'rune', 'skill']);
        const expCount = (it.mods || []).filter((m) => !nonExp.has(String(m.group || 'explicit').toLowerCase()) && !nonExp.has(String(m.affixType || '').toLowerCase())).length;
        if (expCount > 0 && expCount < 6) {
          tips.push('目前僅 ' + expCount + ' 條顯性詞綴（預估尚有 ' + (6 - expCount) + ' 個詞綴空位）');
        }
      }
      if (it.canFracture && tips.length < 4) {
        tips.push('具備破裂胚子潛力（' + (it.fracturableModCount || 0) + ' 條可破裂詞綴），若含 T1 核心詞綴可優先當胚子定價');
      }
    }

    if (isAmulet && !it.anointNotable && tips.length < 4) {
      tips.push('項鍊尚未塗油');
    }

    return { show: tips.length > 0, tips: tips.slice(0, 4) };
  }

  function summarize(listings, total, rawRates) {
    const rates = normalizeRates(rawRates);
    const groups = new Map();
    const convertible = [];
    const distinctCurs = new Set();
    const now = Date.now();
    for (let idx = 0; idx < listings.length; idx++) {
      const r = listings[idx];
      const lst = r.listing || {};
      const p = lst.price;
      if (!p || p.amount == null) continue;
      const cur = p.currency || '?';
      const amt = Number(p.amount);
      if (!(amt > 0)) continue;
      distinctCurs.add(cur.toLowerCase());
      if (!groups.has(cur)) groups.set(cur, []);
      let ageHours = 0;
      let hasAge = false;
      if (lst.indexed) {
        const ts = Date.parse(lst.indexed);
        if (!Number.isNaN(ts)) { ageHours = Math.max(0, (now - ts) / 3600000); hasAge = true; }
      }
      const it = r.item || {};
      const ext = it.extended || {};
      const acc = lst.account || {};
      const account = acc.lastCharacterName || acc.name || '';
      const power = Number(ext.dps || ext.es || ext.ev || ext.ar || 0);
      const sockets = Array.isArray(it.sockets) ? it.sockets.length : 0;
      const entry = { origIdx: idx, amount: amt, rawCurrency: cur, account, ageHours, hasAge, power, sockets, corrupted: !!it.corrupted };
      groups.get(cur).push(entry);
      const exVal = toExalted(amt, cur, rates);
      if (exVal != null) convertible.push(Object.assign({}, entry, { amount: exVal }));
    }

    const out = [];
    let priceFixerSuspected = false;
    let weakLowOutlier = false;
    let unified = null;
    let filteredBaitCount = 0;
    let filteredBaitReason = '';
    const baitFlags = listings.map(() => ({ isBait: false, baitReason: '' }));

    if (rates && convertible.length > 0 && distinctCurs.size > 1) {
      const baitRes = detectBaitListings(convertible);
      const usedConv = baitRes.filteredCount > 0 ? baitRes.cleanEntries : convertible;
      if (baitRes.filteredCount > 0) {
        filteredBaitCount = baitRes.filteredCount;
        filteredBaitReason = baitRes.reason;
        priceFixerSuspected = true;
        for (const [oi, fl] of baitRes.flagsByOrigIdx.entries()) {
          if (oi >= 0 && oi < baitFlags.length) baitFlags[oi] = fl;
        }
      }
      usedConv.sort((a, b) => a.amount - b.amount);
      const medEx = percentile(usedConv.map((x) => x.amount), 0.50);
      const useDiv = rates.divineToExalted > 0 && medEx >= rates.divineToExalted;
      unified = computeGroupStats(
        useDiv ? 'divine' : 'exalted',
        useDiv ? '神聖石' : '崇高石',
        usedConv,
        useDiv ? rates.divineToExalted : 1,
      );
      unified.normalized = true;
      if (unified.priceFixerSuspected) priceFixerSuspected = true;
      if (unified.weakLowOutlier) weakLowOutlier = true;
      out.push(unified);
    }

    const rawEntriesSorted = Array.from(groups.entries()).sort((a, b) => b[1].length - a[1].length);
    const rawGroups = [];
    for (let gi = 0; gi < rawEntriesSorted.length; gi++) {
      const [cur, items] = rawEntriesSorted[gi];
      let usedItems = items;
      if (!unified && gi === 0) {
        const baitRes = detectBaitListings(items);
        if (baitRes.filteredCount > 0) {
          usedItems = baitRes.cleanEntries;
          filteredBaitCount = baitRes.filteredCount;
          filteredBaitReason = baitRes.reason;
          priceFixerSuspected = true;
          for (const [oi, fl] of baitRes.flagsByOrigIdx.entries()) {
            if (oi >= 0 && oi < baitFlags.length) baitFlags[oi] = fl;
          }
        }
      }
      const g = computeGroupStats(cur, currencyName(cur), usedItems, 1);
      if (!unified) {
        if (g.priceFixerSuspected) priceFixerSuspected = true;
        if (g.weakLowOutlier) weakLowOutlier = true;
      }
      rawGroups.push(g);
    }
    rawGroups.sort((a, b) => b.count - a.count);
    for (const g of rawGroups) out.push(g);

    const primary = out[0] || null;
    return {
      total,
      groups: out,
      unified,
      priceFixerSuspected,
      weakLowOutlier,
      filteredBaitCount,
      filteredBaitReason,
      baitFlags,
      p10: primary ? primary.p10 : 0,
      p25: primary ? primary.p25 : 0,
      p75: primary ? primary.p75 : 0,
      staleCount7d: primary ? primary.staleCount7d : 0,
      freshCount24h: primary ? primary.freshCount24h : 0,
      freshRatio24h: primary ? primary.freshRatio24h : 0,
      staleRatio7d: primary ? primary.staleRatio7d : 0,
      liquidityLevel: primary ? primary.liquidityLevel : 'illiquid',
    };
  }

  root.PoE2Parser = {
    DEFAULT_LEAGUE,
    RARITY_COLOR,
    RARITY_TW,
    GROUP_TW,
    s2t,
    classifyLiquidity,
    detectBaitListings,
    computeItemPotential,
    computeCraftingSuggestions,
    looksLikeItem,
    parsePoe2ItemText,
    buildQuery,
    buildFallbackQuery,
    buildLooseQuery,
    currencyName,
    summarize,
    resolveMod,
    translateModLine,
    buildReverseIndex,
    tradeCategoryFor,
    isTabletItem,
    isWaystoneItem,
    parseMetricNumber,
    isSkillLevelMod,
    isExactValueMod,
    isCoreMod,
    computeModMin,
  };
})(typeof window !== 'undefined' ? window : globalThis);
