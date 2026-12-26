import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';

const HERE = path.dirname(new URL(import.meta.url).pathname);
const ASSETS = path.join(HERE, '..', 'web', 'assets');
const FIXTURES = path.join(HERE, 'fixtures');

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
assert.equal(sumRes.groups[0].trimmedMean, 22.75, 'trimmedMean drops 5 and 99');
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
