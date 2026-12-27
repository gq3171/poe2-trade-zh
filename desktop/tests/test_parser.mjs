import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';

const ASSETS = '/workspace/poe2_price_checker_desktop/web/assets';
const FIXTURES = '/workspace/poe2_trade_cn_ext/fixtures';

const ctx = {
  console,
  globalThis: null,
};
ctx.globalThis = ctx;
ctx.window = ctx;
vm.createContext(ctx);

for (const file of ['dict_bundle.js', 's2t_map.js', 'parser.js']) {
  const code = fs.readFileSync(path.join(ASSETS, file), 'utf8');
  vm.runInContext(code, ctx, { filename: file });
}

const P = ctx.PoE2Parser;
assert.ok(P, 'PoE2Parser should be exposed');

const cases = [
  {
    file: 'tw_vertex.txt',
    expect: (item, q) => {
      assert.equal(item.ok, true);
      assert.equal(item.rarity, 'Unique');
      assert.equal(item.enName, 'The Vertex');
      assert.equal(item.enBaseType, 'Tribal Mask');
      assert.equal(q.query.name, 'The Vertex');
      assert.equal(q.query.type, 'Tribal Mask');
      assert.equal(q.query.stats[0].filters.length, 0, 'Uniques should default to 0 checked mods');
    },
  },
  {
    file: 'tw_mjolner.txt',
    expect: (item, q) => {
      assert.equal(item.ok, true);
      assert.equal(item.rarity, 'Unique');
      assert.equal(item.enName, 'Mjölner');
      assert.ok(item.enBaseType, 'Mjölner base type resolved');
      assert.equal(q.query.name, 'Mjölner');
    },
  },
  {
    file: 'tw_rare_helmet.txt',
    expect: (item, q) => {
      assert.equal(item.ok, true);
      assert.equal(item.rarity, 'Rare');
      assert.ok(item.enBaseType, 'Rare helmet base type resolved');
      assert.ok(item.mods.some((m) => m.matched), 'At least one mod matched');
      assert.ok(q.query.stats[0].filters.length > 0 && q.query.stats[0].filters.length <= 5, 'Rare auto-checks 1..5 mods');
    },
  },
  {
    file: 'en_rare_weapon.txt',
    expect: (item, q) => {
      assert.equal(item.ok, true);
      assert.equal(item.rarity, 'Rare');
      assert.ok(item.enBaseType, 'EN rare weapon base resolved');
      assert.ok(item.mods.some((m) => m.matched && /[\u3400-\u9fff]/.test(m.twText)), 'EN mods translated to Traditional Chinese');
      assert.ok(q.query.stats[0].filters.length > 0, 'EN rare auto-checks mods');
    },
  },
  {
    file: 'en_corrupted_jewel.txt',
    expect: (item, q) => {
      assert.equal(item.ok, true);
      assert.equal(item.corrupted, true);
      assert.ok(item.enBaseType, 'Corrupted jewel base resolved');
      assert.ok(item.mods.some((m) => m.matched), 'Jewel mods matched');
      const qCorr = P.buildQuery(item, { corruptedOnly: true });
      assert.equal(qCorr.query.filters.misc_filters.filters.corrupted.option, 'true');
    },
  },
  {
    file: 'tw_glory_ward_armour.txt',
    expect: (item, q) => {
      assert.equal(item.ok, true);
      assert.equal(item.rarity, 'Rare');
      const texts = item.mods.map((m) => String(m.twText || m.text || m.raw || ''));
      assert.ok(!texts.some((t) => t.includes('保護')), '保護 property must not be parsed as a mod: ' + texts.join(' | '));
      assert.ok(!texts.some((t) => t.includes('未對應')), 'no unmatched property row: ' + texts.join(' | '));
      assert.ok(item.mods.some((m) => m.matched), 'real mods still matched');
    },
  },
];

for (const c of cases) {
  const txt = fs.readFileSync(path.join(FIXTURES, c.file), 'utf8');
  const item = P.parsePoe2ItemText(txt);
  const q = P.buildQuery(item, { status: 'securable' });
  c.expect(item, q);
  const matched = item.mods.filter((m) => m.matched).length;
  console.log(`PASS ${c.file}: rarity=${item.rarity} enName=${item.enName || '-'} enBase=${item.enBaseType} mods=${matched}/${item.mods.length} checked=${q.query.stats[0].filters.length}`);
}

// Extra: Simplified Chinese normalization test
const scText = `物品种类: 头盔
稀有度: 传奇
谜容
部落之面
--------
物品等级: 82
--------
已污染
`;
const scItem = P.parsePoe2ItemText(scText);
assert.equal(scItem.ok, true);
assert.equal(scItem.rarity, 'Unique');
assert.equal(scItem.enName, 'The Vertex');
assert.equal(scItem.corrupted, true);
console.log(`PASS simplified_chinese: enName=${scItem.enName} twName=${scItem.twName} enBase=${scItem.enBaseType}`);

// Extra: Invalid text guard
assert.equal(P.looksLikeItem('hello world'), false);
// Extra: EXACT_VALUE_SKILL_TEST — skill levels & discrete breakpoints never discounted
const skillStaffText = `物品種類: 長杖
稀有度: 稀有
風暴 呼喚
閃電長杖
--------
品質: +20% (augmented)
--------
物品等級: 82
--------
+5 全部法術技能等級
+3 全部投射物技能等級
+5 所有法術技能的等級
+3 投射物技能的等級
+135 閃避值
+80 最大生命
`;
const skillItem = P.parsePoe2ItemText(skillStaffText);
assert.equal(skillItem.ok, true);
const mSpell = skillItem.mods.find((m) => (m.twText || m.text).includes('法術技能'));
const mProj = skillItem.mods.find((m) => (m.twText || m.text).includes('投射物技能'));
const mEva = skillItem.mods.find((m) => (m.twText || m.text).includes('閃避值'));
assert.ok(mSpell, 'should parse +5 所有法術技能的等級');
assert.ok(mProj, 'should parse +3 投射物技能的等級');
assert.ok(mEva, 'should parse +135 閃避值');
assert.equal(P.isExactValueMod(mSpell), true, '+5 skill level must be exact');
assert.equal(mSpell.min, 5, '+5 所有法術技能的等級 must keep min=5, not 4');
assert.equal(P.computeModMin(mSpell, 0.8), 5, '+5 skill level stays 5 even at 80% tolerance');
assert.equal(P.isExactValueMod(mProj), true, '+3 projectile skill level must be exact');
assert.equal(mProj.min, 3, '+3 投射物技能的等級 must keep min=3, not 2');
assert.equal(P.computeModMin(mProj, 0.8), 3, '+3 skill level stays 3 even at 80% tolerance');
assert.equal(P.isExactValueMod(mEva), false, '+135 evasion is scalable');
assert.equal(mEva.min, 114, '+135 閃避值 at 85% should be 114');
assert.equal(P.computeModMin(mEva, 0.8), 108, '+135 閃避值 at 80% should be 108');
assert.equal(P.computeModMin(mEva, 0.9), 121, '+135 閃避值 at 90% should be 121');
assert.equal(P.computeModMin(mEva, 1.0), 135, '+135 閃避值 at 精確 should be 135');
assert.equal(mSpell.checked, true, 'skill level mod auto-checked by default');

// Extra: Base defense properties extracted on tw_glory_ward_armour.txt
const wardTxt = fs.readFileSync(path.join(FIXTURES, 'tw_glory_ward_armour.txt'), 'utf8');
const wardItem = P.parsePoe2ItemText(wardTxt);
assert.ok(wardItem.properties.some((p) => p.label === '保護' && p.value === '454'), '保護 454 should appear in item.properties');

// Extra: summarize trimmedMean & price fixer detection
const mockListings = [
  { listing: { price: { amount: 5, currency: 'exalted' }, indexed: new Date(Date.now() - 5 * 3600000).toISOString() } },
  { listing: { price: { amount: 20, currency: 'exalted' }, indexed: new Date(Date.now() - 600000).toISOString() } },
  { listing: { price: { amount: 22, currency: 'exalted' }, indexed: new Date(Date.now() - 300000).toISOString() } },
  { listing: { price: { amount: 24, currency: 'exalted' }, indexed: new Date(Date.now() - 120000).toISOString() } },
  { listing: { price: { amount: 25, currency: 'exalted' }, indexed: new Date(Date.now() - 60000).toISOString() } },
  { listing: { price: { amount: 99, currency: 'exalted' }, indexed: new Date(Date.now() - 60000).toISOString() } },
];
const sumRes = P.summarize(mockListings, 6);
assert.equal(sumRes.priceFixerSuspected, true, 'should flag 5ex old listing vs 23ex median');
assert.equal(sumRes.filteredBaitCount, 1, 'should filter 5ex bait listing vs 23ex median');
assert.equal(sumRes.groups[0].lowest, 20, 'clean lowest excludes 5ex bait');
assert.equal(sumRes.groups[0].trimmedMean, 23.67, 'clean trimmedMean drops 20 and 99 after filtering 5');
assert.ok(sumRes.groups[0].buckets.length > 0, 'buckets generated');
console.log('PASS exact_value_and_summarize');
// RUNE_NOT_AUTOCHECKED
const helmRune = P.parsePoe2ItemText(fs.readFileSync(path.join(FIXTURES, 'tw_rare_helmet.txt'), 'utf8'));
const runeMod = helmRune.mods.find((m) => m.group === 'rune' || m.tagGroup === 'rune');
const resistMods = helmRune.mods.filter((m) => /抗性/.test(m.twText || m.text) && m.group !== 'rune' && m.tagGroup !== 'rune');
assert.ok(runeMod, 'helmet fixture should contain a rune mod');
assert.equal(runeMod.checked, false, '[符文] mods must not be auto-checked');
assert.ok(resistMods.length >= 2 && resistMods.every((m) => m.checked), 'resistance mods should stay auto-checked');
assert.equal(P.tradeCategoryFor('胸甲'), 'armour.chest');
assert.equal(P.tradeCategoryFor('雙手錘'), 'weapon.twomace');
assert.equal(P.tradeCategoryFor('法杖'), 'weapon.wand');
assert.equal(P.tradeCategoryFor('未知種類'), '');
console.log('PASS rune_not_autochecked');

// v2.9.0 Anti-bait, Potential & Crafting tests
{
  const baitWall = [
    { listing: { price: { amount: 1, currency: 'exalted' }, account: { name: 'fixer1' } }, item: { extended: { dps: 420 } } },
    { listing: { price: { amount: 1, currency: 'exalted' }, account: { name: 'fixer2' } }, item: { extended: { dps: 425 } } },
    { listing: { price: { amount: 1, currency: 'exalted' }, account: { name: 'fixer3' } }, item: { extended: { dps: 418 } } },
    { listing: { price: { amount: 18, currency: 'exalted' }, account: { name: 'real1' } }, item: { extended: { dps: 415 } } },
    { listing: { price: { amount: 20, currency: 'exalted' }, account: { name: 'real2' } }, item: { extended: { dps: 420 } } },
    { listing: { price: { amount: 22, currency: 'exalted' }, account: { name: 'real3' } }, item: { extended: { dps: 430 } } },
    { listing: { price: { amount: 25, currency: 'exalted' }, account: { name: 'real4' } }, item: { extended: { dps: 435 } } },
  ];
  const sBait = P.summarize(baitWall, 7, { divineToExalted: 100 });
  assert.equal(sBait.filteredBaitCount, 3, '1E wall should filter 3 bait listings');
  assert.equal(sBait.groups[0].lowest, 18, 'clean lowest should be 18E');
  assert.equal(sBait.baitFlags[0].isBait, true, 'row 0 marked isBait');
  assert.equal(sBait.baitFlags[3].isBait, false, 'row 3 not marked isBait');

  const legitCheap = [1, 1, 1, 2, 2, 3].map((amt, i) => ({
    listing: { price: { amount: amt, currency: 'exalted' }, account: { name: 'u' + i } },
  }));
  const sLegit = P.summarize(legitCheap, 6, { divineToExalted: 100 });
  assert.equal(sLegit.filteredBaitCount, 0, 'all-legit 1E-3E items must not be flagged');

  const potWep = P.computeItemPotential({
    rarity: 'Rare', itemClass: '雙手錘', quality: 0, sockets: 2, socketedCount: 0,
    pdps: 400, edps: 50, dps: 450, mods: [{ text: '增加 100% 物理傷害', group: 'explicit' }],
  });
  assert.equal(potWep.show, true);
  assert.ok(potWep.headline.includes('滿 20% 品 ~530'), 'weapon 20% quality projection: ' + potWep.headline);
  assert.ok(potWep.details[0].includes('鐵符文'), 'weapon iron rune potential: ' + potWep.details[0]);

  const potCorr = P.computeItemPotential({
    rarity: 'Rare', itemClass: '雙手錘', quality: 0, sockets: 2, corrupted: true,
    pdps: 400, dps: 400, mods: [],
  });
  assert.ok(potCorr.corruptedNote.includes('已汙染'), 'corrupted weapon must note lock');
  assert.ok(!potCorr.headline.includes('滿 20% 品'), 'corrupted weapon must not project quality upgrade');

  const craftWep = P.computeCraftingSuggestions({
    rarity: 'Rare', itemClass: '雙手錘', quality: 0, sockets: 2, socketedCount: 1,
    pdps: 400, dps: 400, mods: [{ group: 'explicit' }, { group: 'explicit' }, { group: 'explicit' }, { group: 'explicit' }],
  });
  assert.equal(craftWep.show, true);
  assert.ok(craftWep.tips.length >= 3, 'expected >= 3 crafting tips');

  const potCurr = P.computeItemPotential({ rarity: 'Currency', itemClass: '通貨' });
  assert.equal(potCurr.show, false, 'currency must not show potential');
  console.log('PASS v290_bait_potential_crafting');
}
console.log('ALL PARSER TESTS PASSED');

{
  const text = `物品種類: 單手劍
稀有度: 魔法
午夜短劍
--------
物品等級: 78
--------
增加51%物理傷害
+117命中值
`;
  const item = P.parsePoe2ItemText(text);
  assert.equal(item.rarity, 'Magic');
  assert.equal(item.enBaseType, 'Midnight Dirk');
  const q = P.buildQuery(item, { status: 'securable' });
  const dumped = JSON.stringify(q);
  assert.equal(/[\u3400-\u9FFF]/.test(q.query.type || ''), false, dumped);
  if (q.query.type) assert.match(q.query.type, /^[A-Za-z0-9 '.-]+$/);
  assert.ok(q.query.stats[0].filters.length >= 1, dumped);
  for (const f of q.query.stats[0].filters) {
    assert.ok(f.id && /^[a-z]+\.[A-Za-z0-9_]+$/.test(f.id), dumped);
    if (f.value) {
      if (f.value.min != null) assert.equal(Number.isFinite(f.value.min), true);
      if (f.value.max != null) assert.equal(Number.isFinite(f.value.max), true);
    }
  }
  const unmapped = P.buildQuery({ ...item, enBaseType: '午夜短劍', baseType: '午夜短劍' }, {});
  assert.equal(unmapped.query.type, undefined, JSON.stringify(unmapped));
  assert.equal(unmapped.query.filters.type_filters.filters.category.option, 'weapon.onesword');
  console.log('PASS magic_midnight_dirk');
}

{
  const magic = P.parsePoe2ItemText(`物品種類: 單手劍
稀有度: 魔法
午夜短劍
--------
物品等級: 78
--------
增加51%物理傷害
+117命中值
`);
  const rare = P.parsePoe2ItemText(`物品種類: 手套
稀有度: 稀有
魔域 靈指
教徒護手
--------
物品等級: 80
--------
+40%冰冷抗性
獲得等同16%閃避值的偏斜值
`);
  for (const [name, item] of [['magic', magic], ['rare', rare]]) {
    const q = P.buildQuery(item, { status: 'securable' });
    const rarity = q.query.filters && q.query.filters.type_filters && q.query.filters.type_filters.filters && q.query.filters.type_filters.filters.rarity;
    assert.equal(rarity, undefined, name + ' query emitted rarity: ' + JSON.stringify(q));
    const fb = P.buildFallbackQuery(item, {});
    const fbRarity = fb.query.filters && fb.query.filters.type_filters && fb.query.filters.type_filters.filters && fb.query.filters.type_filters.filters.rarity;
    assert.equal(fbRarity, undefined, name + ' fallback emitted rarity: ' + JSON.stringify(fb));
    assert.equal(fb.query.type, undefined, name + ' fallback kept type');
  }
  console.log('PASS no_rarity_filter');
}

{
  const text = [
    '物品種類: 手套',
    '稀有度: 稀有',
    '魔域 靈指',
    '教徒護手',
    '--------',
    '護甲: 176',
    '閃避: 155',
    '--------',
    '物品等級: 78',
    '--------',
    '+78護甲值',
    '+65閃避值',
    '+46最大魔力',
    '+40%冰冷抗性',
    '獲得等同16%閃避值的偏斜值',
    '每個被擊殺的敵人，獲得61生命',
  ].join('\n');
  const item = P.parsePoe2ItemText(text);
  assert.equal(item.enBaseType, 'Cultist Gauntlets');
  for (const m of item.mods) {
    const label = m.twText || m.text;
    m.checked = label.includes('冰冷抗性') || label.includes('偏斜');
    if (label.includes('冰冷抗性')) m.min = 32;
    if (label.includes('偏斜')) m.min = 13;
  }
  const q = P.buildQuery(item, { status: 'securable' });
  assert.equal(q.query.status.option, 'securable');
  assert.equal(q.query.type, 'Cultist Gauntlets');
  const ids = q.query.stats[0].filters.map((f) => f.id).sort();
  assert.equal(ids.join(','), 'explicit.stat_3033371881,explicit.stat_4220027924');
  const cold = q.query.stats[0].filters.find((f) => f.id === 'explicit.stat_4220027924');
  const defl = q.query.stats[0].filters.find((f) => f.id === 'explicit.stat_3033371881');
  assert.equal(cold.value.min, 32);
  assert.equal(defl.value.min, 13);
  const rarity = q.query.filters && q.query.filters.type_filters && q.query.filters.type_filters.filters && q.query.filters.type_filters.filters.rarity;
  assert.equal(rarity, undefined);
  console.log('PASS cultist_gauntlets_payload');
}

{
  const text = [
    '物品種類: 手套',
    '稀有度: 稀有',
    '魔域 靈指',
    '教徒護手',
    '--------',
    '物品等級: 78',
    '--------',
    '{ 前綴詞綴「堅固的」(階級: 1) — 防禦, 護甲 }',
    '+78(70-85)護甲值',
    '{ 前綴詞綴「混合」(階級: 2) — 防禦 }',
    '+65(60-70)閃避值',
    '+20(15-25)最大能量護盾',
    '{ 後綴詞綴「冰冷的」(階級：1) — 元素, 冰冷, 抗性 }',
    '+40(36-40)% 冰冷抗性 (最高階級)',
    '{ 後綴詞綴「偏斜」(階級: 3) }',
    '獲得等同16(14-16)%閃避值的偏斜值',
    '{ 固定詞綴 }',
    '增加 18(15-20)% 移動速度 (implicit)',
  ].join('\n');
  const item = P.parsePoe2ItemText(text);
  assert.equal(item.ok, true);
  assert.equal(item.prefixCount, 2);
  assert.equal(item.suffixCount, 2);
  assert.equal(item.openPrefixes, 1);
  assert.equal(item.openSuffixes, 1);
  assert.equal(item.hasAffixInfo, true);
  assert.equal(item.mods.some((m) => String(m.rawText || '').startsWith('{')), false);
  const armour = item.mods.find((m) => (m.twText || '').includes('護甲值'));
  assert.equal(armour.affixType, 'prefix');
  assert.equal(armour.tier, 1);
  assert.equal(armour.rollRange, '70-85');
  assert.equal(armour.statId != null, true);
  const hybrid = item.mods.filter((m) => m.modName === '混合');
  assert.equal(hybrid.length, 2);
  const cold = item.mods.find((m) => (m.twText || '').includes('冰冷抗性'));
  assert.equal(cold.affixType, 'suffix');
  assert.equal(cold.tier, 1);
  assert.equal(cold.rollRange, '36-40');
  assert.equal((cold.twText || '').includes('36-40'), false);
  const ms = item.mods.find((m) => (m.twText || '').includes('移動速度'));
  assert.equal(ms.affixType, 'implicit');
  assert.equal(ms.rollRange, '15-20');
  console.log('PASS ctrl_alt_c_tw');
}

{
  const text = [
    'Item Class: Gloves',
    'Rarity: Rare',
    'Doom Grip',
    'Cultist Gauntlets',
    '--------',
    'Item Level: 80',
    '--------',
    '{ Prefix Modifier "Sturdy" (Tier: 1) — Defences, Armour }',
    '+78(70-85) to Armour',
    '{ Suffix Modifier "of the Ice" (Tier: 2) — Elemental, Cold, Resistance }',
    '+40(36-40)% to Cold Resistance',
    '{ Implicit Modifier }',
    'Adds 12(10-14) to 24(21-27) Fire Damage',
  ].join('\n');
  const item = P.parsePoe2ItemText(text);
  assert.equal(item.prefixCount, 1);
  assert.equal(item.suffixCount, 1);
  assert.equal(item.openPrefixes, 2);
  assert.equal(item.openSuffixes, 2);
  const pre = item.mods.find((m) => m.affixType === 'prefix');
  assert.equal(pre.tier, 1);
  assert.equal(pre.rollRange, '70-85');
  const suf = item.mods.find((m) => m.affixType === 'suffix');
  assert.equal(suf.tier, 2);
  const imp = item.mods.find((m) => m.affixType === 'implicit');
  assert.ok(imp.rollRange.includes('10-14'));
  console.log('PASS ctrl_alt_c_en');
}

{
  const text = [
    '物品種類: 手套',
    '稀有度: 稀有',
    '魔域 靈指',
    '教徒護手',
    '--------',
    '物品等級: 78',
    '--------',
    '+40% 冰冷抗性',
    '獲得等同16%閃避值的偏斜值',
  ].join('\n');
  const item = P.parsePoe2ItemText(text);
  assert.equal(item.hasAffixInfo, false);
  assert.equal(item.mods.length >= 2, true);
  assert.equal(item.mods.every((m) => m.tier == null), true);
  const cold = item.mods.find((m) => (m.twText || '').includes('冰冷抗性'));
  assert.equal(!!cold.statId, true);
  console.log('PASS plain_ctrl_c_compat');
}

{
  const text = [
    '物品種類: 戒指',
    '稀有度: 稀有',
    '測試',
    '藍寶石戒指',
    '--------',
    '{ 前綴詞綴「負向」(階級: 4) }',
    '(-10--5) 某詞綴',
    '{ 後綴詞綴「小數」(階級: 2) }',
    '增加 (1.2-1.5)% 攻擊速度',
  ].join('\n');
  const item = P.parsePoe2ItemText(text);
  const neg = item.mods.find((m) => m.tier === 4);
  assert.equal(neg.rollRange, '-10--5');
  const dec = item.mods.find((m) => m.tier === 2);
  assert.equal(dec.rollRange, '1.2-1.5');
  console.log('PASS negative_and_decimal_ranges');
}

{
  const text = [
    '物品種類: 紋章盾',
    '稀有度: 稀有',
    '野獸 軍衛',
    '預兆紋章盾',
    '--------',
    '格擋機率: 25%',
    '護甲值: 267 (augmented)',
    '能量護盾: 72 (augmented)',
    '--------',
    '需求: 等級 60',
    '--------',
    '物品等級: 78',
    '--------',
    '賦予技能: 舉盾',
    '--------',
    '{ 前綴 "守望的"(階層：1) }',
    '增加39(39-42)%護甲值和能量護盾',
    '暈眩門檻+133(95-136)',
    '{ 前綴 "神祭的"(階層：2) — 護甲,能量護盾 }',
    '+126(103-127)護甲值',
    '+32(30-36)最大能量護盾',
    '{ 後綴 "熔火之心之"(階層：2) — 元素,火焰,抗性 }',
    '+2%最大火焰抗性',
    '{ 後綴 "放逐之"(階層：5) — 混沌,抗性 }',
    '+11(8-11)%混沌抗性',
  ].join('\n');
  const item = P.parsePoe2ItemText(text);
  const explicitMods = item.mods.filter((m) => m.group !== 'skill');
  assert.equal(explicitMods.length, 6);
  assert.equal(item.grantedSkill, '舉盾');
  assert.equal(item.grantedSkillStatId, 'skill.shield_block');
  assert.equal(explicitMods.map((m) => m.tier).join(','), '1,1,2,2,2,5');
  assert.equal(explicitMods.map((m) => m.affixType).join(','), 'prefix,prefix,prefix,prefix,suffix,suffix');
  assert.equal(item.prefixCount, 2);
  assert.equal(item.suffixCount, 2);
  assert.equal(item.openPrefixes, 1);
  assert.equal(item.openSuffixes, 1);
  assert.equal(item.mods.every((m) => !!m.statId), true);
  const rolls = explicitMods.map((m) => m.rollRange || '');
  assert.equal(rolls[0], '39-42');
  assert.equal(rolls[1], '95-136');
  assert.equal(rolls[2], '103-127');
  assert.equal(rolls[3], '30-36');
  assert.equal(rolls[5], '8-11');
  for (const m of item.mods) {
    const shown = m.twText || m.text || '';
    assert.equal(/\(\s*-?\d/.test(shown), false, shown);
  }
  assert.equal(explicitMods[0].modName, '守望的');
  assert.equal(explicitMods[2].modName, '神祭的');
  assert.equal((explicitMods[2].tags || []).join(','), '護甲,能量護盾');
  console.log('PASS omen_crest_shield_tier_header');
}

{
  const text = [
    '物品種類: 魔符',
    '稀有度: 稀有',
    '腐化 加護',
    '尖錐魔符',
    '--------',
    '物理傷害: 97 到 161 (augmented)',
    '冰冷傷害: 22 到 28 (cold)',
    '暴擊率: 11.00%',
    '每秒攻擊次數: 1.25',
    '--------',
    '需求: 等級 67',
    '--------',
    '插槽: S S ',
    '--------',
    '物品等級: 78',
    '--------',
    '{ 前綴 "征服者的"(階層：3) — 傷害,物理,攻擊 }',
    '增加59(55-64)%物理傷害',
    '+145(124-149)命中值',
    '{ 前綴 "寒風的"(階層：7) — 傷害,元素,冰冷,攻擊 }',
    '附加22(15-22)至28(23-32)冰冷傷害',
    '{ 前綴 "亞馬遜的"(階層：1) — 攻擊 }',
    '+460(451-550)命中值',
    '{ 後綴 "值得之"(階層：5) }',
    '減少15%能力值需求',
    '{ 後綴 "成功之"(階層：8) — 生命 }',
    '每個被擊殺的敵人，獲得5(4-6)生命',
  ].join('\n');
  const item = P.parsePoe2ItemText(text);
  assert.equal(item.ok, true);
  assert.equal(item.enBaseType, 'Spiny Talisman');
  assert.equal(item.sockets, 2);
  assert.equal(item.mods.map((m) => m.tier).join(','), '3,3,7,1,5,8');
  assert.equal(item.prefixCount, 3);
  assert.equal(item.suffixCount, 2);
  assert.equal(item.openPrefixes, 0);
  assert.equal(item.openSuffixes, 1);
  const q = P.buildQuery(item, { status: 'securable', minSockets: 2 });
  assert.equal(q.query.filters.equipment_filters.filters.rune_sockets.min, 2);
  const q0 = P.buildQuery(item, { status: 'securable' });
  const sock0 = q0.query.filters && q0.query.filters.equipment_filters && q0.query.filters.equipment_filters.filters && q0.query.filters.equipment_filters.filters.rune_sockets;
  assert.equal(sock0, undefined);
  console.log('PASS spiny_talisman_sockets');
}

{
  const text = [
    '物品種類: 魔符',
    '稀有度: 稀有',
    '腐化 加護',
    '尖錐魔符',
    '--------',
    '物理傷害: 97 到 161 (augmented)',
    '冰冷傷害: 22 到 28 (cold)',
    '暴擊率: 11.00%',
    '每秒攻擊次數: 1.25',
    '--------',
    '插槽: S S',
    '--------',
    '物品等級: 78',
  ].join('\n');
  const item = P.parsePoe2ItemText(text);
  assert.equal(item.corrupted, false);
  assert.equal(item.sockets, 2);
  assert.equal(item.pdps, 161.3);
  assert.equal(item.edps, 31.3);
  assert.equal(item.dps, 192.5);
  assert.equal(item.aps, 1.25);
  assert.equal(item.critChance, 11);
  console.log('PASS spiny_talisman_exact_dps');
}
{
  const text = [
    'Item Class: Talismans',
    'Rarity: Rare',
    'Doom',
    'Spiny Talisman',
    '--------',
    'Physical Damage: 97-161',
    'Cold Damage: 22-28',
    'Critical Hit Chance: 11.00%',
    'Attacks per Second: 1.25',
    '--------',
    'Corrupted',
  ].join('\n');
  const item = P.parsePoe2ItemText(text);
  assert.equal(item.corrupted, true);
  assert.equal(item.dps, 192.5);
  console.log('PASS corrupted_flag_line');
}
{
  const text = [
    '物品種類: 魔符',
    '稀有度: 稀有',
    '腐化 加護',
    '尖錐魔符',
    '--------',
    '物品等級: 78',
    '--------',
    '已汙染',
  ].join('\n');
  const item = P.parsePoe2ItemText(text);
  assert.equal(item.corrupted, true);
  console.log('PASS tw_corrupted_flag_line');
}

{
  const tw = P.parsePoe2ItemText(['物品種類: 魔符','稀有度: 稀有','腐化 加護','尖錐魔符','--------','需求: 等級 67','--------','物品等級: 78'].join('\n'));
  assert.equal(tw.reqLevel, 67);
  assert.equal(tw.ilvl, 78);
  const block = P.parsePoe2ItemText(['物品種類: 胸甲','稀有度: 普通','華麗胸甲','--------','需求:','等級: 62','--------','物品等級: 80'].join('\n'));
  assert.equal(block.reqLevel, 62);
  const en = P.parsePoe2ItemText(['Item Class: Body Armours','Rarity: Normal','Expert Plate','--------','Requirements:','Level: 65','--------','Item Level: 82'].join('\n'));
  assert.equal(en.reqLevel, 65);
  assert.equal(en.ilvl, 82);
  console.log('PASS required_level');
}
{
  const item = P.parsePoe2ItemText(['物品種類: 手套','稀有度: 魔法','教徒護手','--------','物品等級: 82'].join('\n'));
  const q = P.buildQuery(item, { status: 'any', minIlvl: 82 });
  const tf = q.query.filters.type_filters.filters;
  assert.equal(tf.ilvl.min, 82);
  if (tf.category) assert.equal(typeof tf.category.option, 'string');
  const magic = P.parsePoe2ItemText(['物品種類: 手套','稀有度: 魔法','教徒護手','--------','物品等級: 82'].join('\n'));
  const q2 = P.buildFallbackQuery(magic, { status: 'any', minIlvl: 80 });
  assert.equal(q2.query.filters.type_filters.filters.ilvl.min, 80);
  assert.ok(q2.query.filters.type_filters.filters.category);
  console.log('PASS ilvl_filter_merge');
}


// --- v2.6.0 P0/P1/P2 valuation tests ---
{
  // Quality type + 20% normalization + rune separation + full item states + pseudo totals
  const raw = [
    '物品種類: 弓',
    '稀有度: 稀有',
    '測試長弓',
    '雙弦弓',
    '--------',
    '品質 (物理詞綴): +10% (augmented)',
    '物理傷害: 100-200 (augmented)',
    '每秒攻擊次數: 1.50',
    '--------',
    '插槽: S S',
    '--------',
    '物品等級: 82',
    '--------',
    '增加 20% 物理傷害 (rune)',
    '--------',
    '+90 最大生命',
    '+40% 火焰抗性',
    '+35% 冰冷抗性',
    '+20% 混沌抗性',
    '+30 力量',
    '--------',
    '破裂之物',
    '聖化的',
    '雙重已汙染',
    '褻瀆',
    '突變',
    '已複製',
  ].join('\n');
  const it = P.parsePoe2ItemText(raw);
  assert.equal(it.ok, true);
  assert.equal(it.quality, 10);
  assert.equal(it.qualityType, '物理詞綴');
  assert.equal(it.pdps, 225);
  assert.ok(it.pdpsAt20 > 245 && it.pdpsAt20 < 246, 'pdpsAt20=' + it.pdpsAt20);
  assert.equal(it.runeMods.length, 1);
  assert.equal(it.socketedCount, 1);
  assert.equal(it.fractured, true);
  assert.equal(it.sanctified, true);
  assert.equal(it.twiceCorrupted, true);
  assert.equal(it.corrupted, true);
  assert.equal(it.desecrated, true);
  assert.equal(it.mutated, true);
  assert.equal(it.mirrored, true);
  assert.equal(it.pseudo.totalEleRes, 75);
  assert.equal(it.pseudo.totalChaosRes, 20);
  assert.equal(it.pseudo.totalRes, 95);
  assert.equal(it.pseudo.totalLife, 90);
  assert.equal(it.pseudo.totalAttributes, 30);
  const q = P.buildQuery(it, {
    minQuality: 10,
    collapse: true,
    indexed: '3days',
    pseudoFilters: [{ id: 'pseudo.pseudo_total_elemental_resistance', min: 70 }],
  });
  assert.equal(q.query.filters.type_filters.filters.quality.min, 10);
  assert.equal(q.query.filters.trade_filters.filters.collapse.option, 'true');
  assert.equal(q.query.filters.trade_filters.filters.indexed.option, '3days');
  assert.ok(q.query.stats[0].filters.some((f) => f.id === 'pseudo.pseudo_total_elemental_resistance' && f.value.min === 70));
  console.log('PASS v26_quality_runes_states_pseudo');
}

{
  // Granted skill with level
  const raw = [
    '物品種類: 法杖',
    '稀有度: 稀有',
    '測試法杖',
    '枯萎法杖',
    '--------',
    '物品等級: 80',
    '--------',
    '賦予技能: 等級 18 火彈',
  ].join('\n');
  const it = P.parsePoe2ItemText(raw);
  assert.equal(it.grantedSkill, '火彈');
  assert.equal(it.grantedSkillLevel, 18);
  assert.equal(it.grantedSkillStatId, 'skill.firebolt');
  assert.ok(it.mods.some((m) => m.statId === 'skill.firebolt' && m.value === 18));
  console.log('PASS v26_granted_skill');
}

{
  // Skill gem (level + sockets + category)
  const raw = [
    '物品種類: 技能寶石',
    '稀有度: 寶石',
    '閃電箭矢',
    '--------',
    '等級: 20',
    '輔助寶石插槽: 5',
    '品質: +20%',
    '--------',
    '需求:',
    '等級: 90',
  ].join('\n');
  const it = P.parsePoe2ItemText(raw);
  assert.equal(P.tradeCategoryFor(it.itemClass), 'gem.activegem');
  assert.equal(it.gemLevel, 20);
  assert.equal(it.gemSockets, 5);
  assert.equal(it.reqLevel, 90);
  const q = P.buildQuery(it, { gemLevel: it.gemLevel, gemSockets: it.gemSockets });
  assert.equal(q.query.filters.misc_filters.filters.gem_level.min, 20);
  assert.equal(q.query.filters.misc_filters.filters.gem_sockets.min, 5);
  console.log('PASS v26_skill_gem');
}

{
  // Waystone + Tablet + Belt Charm Slots + Category mappings
  assert.equal(P.tradeCategoryFor('珠寶'), 'jewel');
  assert.equal(P.tradeCategoryFor('換界石'), 'map.waystone');
  assert.equal(P.tradeCategoryFor('先驅者碑牌'), 'map.tablet');
  assert.equal(P.tradeCategoryFor('護符'), 'flask.charm');
  assert.equal(P.tradeCategoryFor('聖物'), 'sanctum.relic');

  const wsRaw = [
    '物品種類: 換界石',
    '稀有度: 稀有',
    '恐怖界域',
    '換界石 (階級 15)',
    '--------',
    '換界石階級: 15',
    '怪物群大小: +28%',
    '物品稀有度: +85%',
    '稀有怪物: +40%',
    '復活次數: 2',
    '換界石掉落機率: +160%',
  ].join('\n');
  const ws = P.parsePoe2ItemText(wsRaw);
  assert.equal(ws.waystoneTier, 15);
  assert.equal(ws.mapPackSize, 28);
  assert.equal(ws.mapIIR, 85);
  assert.equal(ws.mapRareMonsters, 40);
  assert.equal(ws.mapRevives, 2);
  assert.equal(ws.mapBonus, 160);
  const wq = P.buildQuery(ws, { waystoneTier: ws.waystoneTier });
  assert.equal(wq.query.filters.map_filters.filters.map_tier.min, 15);

  const tabRaw = [
    '物品種類: 先驅者碑牌',
    '稀有度: 魔法',
    '裂痕先驅者碑牌',
    '--------',
    '剩餘次數: 10',
  ].join('\n');
  const tab = P.parsePoe2ItemText(tabRaw);
  assert.equal(tab.tabletUses, 10);

  const beltRaw = [
    '物品種類: 腰帶',
    '稀有度: 稀有',
    '測試腰帶',
    '重革腰帶',
    '--------',
    '護符欄位: 3',
  ].join('\n');
  const belt = P.parsePoe2ItemText(beltRaw);
  assert.equal(belt.charmSlots, 3);
  console.log('PASS v26_waystone_tablet_belt_categories');
}

{
  // Strength-aware summarize()
  const nowIso = new Date(Date.now() - 5 * 3600 * 1000).toISOString();
  const weakList = [
    { listing: { price: { amount: 5, currency: 'exalted' }, indexed: nowIso }, item: { extended: { dps: 180 } } },
    { listing: { price: { amount: 20, currency: 'exalted' }, indexed: nowIso }, item: { extended: { dps: 410 } } },
    { listing: { price: { amount: 22, currency: 'exalted' }, indexed: nowIso }, item: { extended: { dps: 420 } } },
    { listing: { price: { amount: 25, currency: 'exalted' }, indexed: nowIso }, item: { extended: { dps: 430 } } },
  ];
  const sWeak = P.summarize(weakList, 4);
  assert.equal(sWeak.priceFixerSuspected, false);
  assert.equal(sWeak.weakLowOutlier, true);

  const fixerList = [
    { listing: { price: { amount: 5, currency: 'exalted' }, indexed: nowIso }, item: { extended: { dps: 430 } } },
    { listing: { price: { amount: 20, currency: 'exalted' }, indexed: nowIso }, item: { extended: { dps: 410 } } },
    { listing: { price: { amount: 22, currency: 'exalted' }, indexed: nowIso }, item: { extended: { dps: 420 } } },
    { listing: { price: { amount: 25, currency: 'exalted' }, indexed: nowIso }, item: { extended: { dps: 430 } } },
  ];
  const sFixer = P.summarize(fixerList, 4);
  assert.equal(sFixer.priceFixerSuspected, true);
  assert.equal(sFixer.weakLowOutlier, false);
  console.log('PASS v26_strength_aware_fixer');
}


// --- v2.6.1 Derived Metrics & Cross-Currency Market Microstructure tests ---
{
  // Cross-currency normalization + P10/P25/P50/P75 + 7d stale / 24h fresh
  const freshIso = new Date(Date.now() - 3 * 3600 * 1000).toISOString();
  const staleIso = new Date(Date.now() - 9 * 24 * 3600 * 1000).toISOString();
  const midIso = new Date(Date.now() - 48 * 3600 * 1000).toISOString();
  const listings = [
    { listing: { price: { amount: 20, currency: 'chaos' }, indexed: freshIso } },
    { listing: { price: { amount: 100, currency: 'exalted' }, indexed: freshIso } },
    { listing: { price: { amount: 120, currency: 'exalted' }, indexed: midIso } },
    { listing: { price: { amount: 0.75, currency: 'divine' }, indexed: staleIso } },
    { listing: { price: { amount: 1, currency: 'divine' }, indexed: staleIso } },
  ];
  const s = P.summarize(listings, 5, { divineToExalted: 200, chaosToExalted: 4 });
  assert.ok(s.unified, 'expected unified cross-currency group');
  assert.equal(s.unified.count, 5);
  assert.equal(s.unified.currency, 'exalted');
  assert.equal(s.unified.lowest, 80);
  assert.equal(s.unified.p10, 88);
  assert.equal(s.unified.p25, 100);
  assert.equal(s.unified.median, 120);
  assert.equal(s.unified.p75, 150);
  assert.equal(s.staleCount7d, 2);
  assert.equal(s.freshCount24h, 2);
  console.log('PASS v261_cross_currency_and_percentiles');
}

{
  // Quality baseline with >20% over-quality + Fracturing potential (excluding desecrated)
  const raw4Exp = [
    '物品種類: 弓',
    '稀有度: 稀有',
    '超品質測試弓',
    '雙弦弓',
    '--------',
    '品質: +25% (augmented)',
    '物理傷害: 125-250 (augmented)',
    '每秒攻擊次數: 1.60',
    '--------',
    '物品等級: 82',
    '--------',
    '+90 最大生命',
    '+40% 火焰抗性',
    '+35% 冰冷抗性',
    '+30 力量',
  ].join('\n');
  const it = P.parsePoe2ItemText(raw4Exp);
  assert.equal(it.overQuality, true);
  assert.equal(it.pdps, 300);
  assert.equal(it.pdpsAt0, 240);
  assert.equal(it.fracturableModCount, 4);
  assert.equal(it.canFracture, true);

  // 3 explicit + 1 desecrated => only 3 fracturable => canFracture === false
  const rawDesec = [
    '物品種類: 弓',
    '稀有度: 稀有',
    '褻瀆弓',
    '雙弦弓',
    '--------',
    '物品等級: 82',
    '--------',
    '+90 最大生命',
    '+40% 火焰抗性',
    '+35% 冰冷抗性',
    '+30 力量 (desecrated)',
  ].join('\n');
  const itD = P.parsePoe2ItemText(rawDesec);
  assert.equal(itD.desecrated, true);
  assert.equal(itD.fracturableModCount, 3);
  assert.equal(itD.canFracture, false);
  console.log('PASS v261_over_quality_and_fracture_potential');
}

{
  // Unique roll perfection % (including Sanctified/Vaal over-max roll)
  const rawU = [
    '物品種類: 項鍊',
    '稀有度: 傳奇',
    '均衡之符',
    '星辰項鍊',
    '--------',
    '物品等級: 82',
    '--------',
    '+100(85-100) 全部能力值',
    '-6(-10--6) 受到的物理傷害',
  ].join('\n');
  const u = P.parsePoe2ItemText(rawU);
  assert.equal(u.uniqueRollPct, 100);
  const rawOver = [
    '物品種類: 項鍊',
    '稀有度: 傳奇',
    '均衡之符',
    '星辰項鍊',
    '--------',
    '物品等級: 82',
    '--------',
    '+115(85-100) 全部能力值',
    '--------',
    '聖化的',
  ].join('\n');
  const uOver = P.parsePoe2ItemText(rawOver);
  assert.equal(uOver.uniqueRollPct, 100);
  assert.equal(uOver.mods[0].overMaxRoll, true);
  console.log('PASS v261_unique_roll_perfection');
}

{
  // Waystone Delirium % & brick/penalty mods
  const rawWs = [
    '物品種類: 換界石',
    '稀有度: 稀有',
    '死亡界域',
    '換界石 (階級 15)',
    '--------',
    '換界石階級: 15',
    '玩家在區域內處於 40% 譫妄狀態 (enchant)',
    '--------',
    '-12% 玩家最大元素抗性',
    '怪物穿透 15% 元素抗性',
    '玩家的生命和能量護盾恢復率降低 40%',
  ].join('\n');
  const ws = P.parsePoe2ItemText(rawWs);
  assert.equal(ws.waystoneDeliriumPct, 40);
  assert.ok(ws.waystoneBrickMods.length >= 2, 'brick mods: ' + JSON.stringify(ws.waystoneBrickMods));
  console.log('PASS v261_waystone_delirium_and_bricks');
}


// --- v2.6.2 bare rune stripping & anoint ---
{
  const raw = [
    '物品種類: 弓',
    '稀有度: 稀有',
    '測試弓',
    '雙弦弓',
    '--------',
    '品質: +20% (augmented)',
    '物理傷害: 100-200 (augmented)',
    '每秒攻擊次數: 1.50',
    '--------',
    '物品等級: 82',
    '--------',
    '增加 20% 物理傷害 (rune)',
    '增加 20% 物理傷害 (rune)',
    '--------',
    '增加 80% 物理傷害',
  ].join('\n');
  const it = P.parsePoe2ItemText(raw);
  assert.equal(it.pdps, 225);
  assert.equal(it.pdpsBare, 184.1);
  console.log('PASS v262_bare_phys_runes');
}
{
  const raw = [
    '物品種類: 弓',
    '稀有度: 稀有',
    '測試弓',
    '雙弦弓',
    '--------',
    '物理傷害: 10-20',
    '閃電傷害: 1-20',
    '每秒攻擊次數: 1.50',
    '--------',
    '附加 1 至 20 閃電傷害 (rune)',
  ].join('\n');
  const it = P.parsePoe2ItemText(raw);
  assert.equal(it.edps, 15.8);
  assert.equal(it.edpsBare, 0.1);
  assert.equal(it.dpsBare, 22.6);
  console.log('PASS v262_bare_flat_elemental_rune');
}
{
  const raw = [
    '物品種類: 胸甲',
    '稀有度: 稀有',
    '測試甲',
    '輝煌背心',
    '--------',
    '品質: +20% (augmented)',
    '護甲: 240 (augmented)',
    '能量護盾: 120 (augmented)',
    '--------',
    '增加 20% 護甲、閃避與能量護盾 (rune)',
    '--------',
    '增加 50% 護甲',
  ].join('\n');
  const it = P.parsePoe2ItemText(raw);
  assert.equal(it.armour, 240);
  assert.equal(it.armourBare, 212);
  assert.equal(it.energyShield, 120);
  assert.equal(it.esBare, 100);
  console.log('PASS v262_bare_armour_rune');
}
{
  const tw = P.parsePoe2ItemText([
    '物品種類: 項鍊',
    '稀有度: 稀有',
    '測試項鍊',
    '星辰項鍊',
    '--------',
    '配置 絕緣步伐 (enchant)',
  ].join('\n'));
  assert.equal(tw.anointNotable, '絕緣步伐');
  const en = P.parsePoe2ItemText([
    'Item Class: Amulets',
    'Rarity: Rare',
    'Test',
    'Stellar Amulet',
    '--------',
    'Allocates Insulated Treads (enchant)',
  ].join('\n'));
  assert.equal(en.anointNotable, 'Insulated Treads');
  console.log('PASS v262_anoint_notable');
}
