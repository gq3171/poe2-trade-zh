// Bug 4 regression: trailing tier notes like 「(最高階級)」/「(Max Tier)」 used to make
// stripRollRanges keep the note, so resolveMod(cleaned) missed and the mod ended up
// statId=null / checked=false. Both parsers (desktop parser.js and extension
// price_check.js) must match annotated lines to the same statId as unannotated ones.
// Run: node desktop/tests/test_tail_notes.mjs
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import vm from 'node:vm';
import { fileURLToPath } from 'node:url';

const here = path.dirname(fileURLToPath(import.meta.url));
const REPO = path.resolve(here, '..', '..');

function mkCtx() {
  const ctx = { console };
  ctx.globalThis = ctx;
  ctx.window = ctx;
  vm.createContext(ctx);
  return ctx;
}

function loadInto(ctx, relFiles) {
  for (const rel of relFiles) {
    vm.runInContext(fs.readFileSync(path.join(REPO, rel), 'utf8'), ctx, { filename: rel });
  }
}

const DICT_FILES = ['desktop/web/assets/dict_bundle.js', 'desktop/web/assets/s2t_map.js'];

const parserCtx = mkCtx();
loadInto(parserCtx, [...DICT_FILES, 'desktop/web/assets/parser.js']);
const P = parserCtx.PoE2Parser;
assert.ok(P, 'PoE2Parser should be exposed');

const pcCtx = mkCtx();
loadInto(pcCtx, [...DICT_FILES, 'extension/price_check.js']);
const PC = pcCtx.__poe2zhPrice;
assert.ok(PC, '__poe2zhPrice should be exposed');

const TW_BASE = [
  '物品種類: 手套',
  '稀有度: 稀有',
  '魔域 靈指',
  '教徒護手',
  '--------',
  '物品等級: 78',
  '--------',
  '{ 後綴詞綴「冰冷的」(階級：1) — 元素, 冰冷, 抗性 }',
].join('\n');

const EN_BASE = [
  'Item Class: Gloves',
  'Rarity: Rare',
  'Doom Grip',
  'Cultist Gauntlets',
  '--------',
  'Item Level: 78',
  '--------',
].join('\n');

const COLD_LINE = '+40(36-40)% 冰冷抗性';
const COLD_EN_LINE = '+40 (36-40)% to Cold Resistance';

// Known tail notes the matchers must recognize (繁/简/英).
const TAIL_NOTES = ['(最高階級)', '（最高階級）', '(最高阶级)', '(Max Tier)', '(Maximum Tier)'];

function coldMod(item) {
  const mods = (item.mods || []).filter((m) => /冰冷抗性|cold resistance/i.test(String(m.twText || '') + ' ' + String(m.rawText || '')));
  assert.equal(mods.length, 1, 'exactly one cold-resistance mod expected');
  return mods[0];
}

function checkParser(name, api, base, plainLine) {
  const parse = (text) => api.parsePoe2ItemText(text);
  const plain = parse(base + '\n' + plainLine);
  const plainMod = coldMod(plain);
  assert.ok(plainMod.statId, name + ': unannotated line should match a statId');
  assert.equal(plainMod.matched, true);
  assert.equal(plainMod.checked, true, name + ': unannotated line should be auto-checked');

  for (const note of TAIL_NOTES) {
    const item = parse(base + '\n' + plainLine + ' ' + note);
    const m = coldMod(item);
    assert.ok(m, name + ' ' + note + ': mod should exist');
    assert.equal(m.statId, plainMod.statId, name + ' ' + note + ': statId should match the unannotated line');
    assert.equal(m.matched, true, name + ' ' + note + ': should be matched');
    assert.equal(m.checked, plainMod.checked, name + ' ' + note + ': auto-check should behave like the unannotated line');
    assert.ok(!(String(m.twText || '') + String(m.text || '')).includes(note.replace(/[()（）]/g, '')),
      name + ' ' + note + ': tail note should be stripped from cleaned/twText');
    // The trade query built from the annotated item must equal the unannotated one.
    assert.deepStrictEqual(api.buildQuery(item).query, api.buildQuery(plain).query,
      name + ' ' + note + ': buildQuery should equal the unannotated query');
  }
  console.log('PASS ' + name + ' (' + TAIL_NOTES.length + ' tail notes)');
}

checkParser('parser_tail_notes_tw', P, TW_BASE, COLD_LINE);
checkParser('parser_tail_notes_en', P, EN_BASE, COLD_EN_LINE);
checkParser('price_check_tail_notes_tw', PC, TW_BASE, COLD_LINE);
checkParser('price_check_tail_notes_en', PC, EN_BASE, COLD_EN_LINE);

// Existing semantics must survive: roll ranges and (implicit)/(enchant) tags keep working.
{
  const item = P.parsePoe2ItemText([
    TW_BASE,
    COLD_LINE,
    '{ 固定詞綴 }',
    '增加 18(15-20)% 移動速度 (implicit)',
  ].join('\n'));
  const cold = coldMod(item);
  assert.equal(cold.rollRange, '36-40', 'roll range extraction untouched');
  const ms = item.mods.find((m) => (m.twText || '').includes('移動速度'));
  assert.ok(ms, 'implicit mod should exist');
  assert.equal(ms.affixType, 'implicit', '(implicit) tag handling untouched');
  assert.equal(ms.rollRange, '15-20');
  assert.ok(ms.statId, '(implicit) mod still matches');
  console.log('PASS parser_tail_notes_keeps_existing_semantics');
}

// Combined tails: 「— 無法變動的值」 handling must still work together with the new notes.
{
  const item = P.parsePoe2ItemText(TW_BASE + '\n' + COLD_LINE + ' (最高階級) — 無法變動的值');
  const m = coldMod(item);
  assert.ok(m.statId, 'max-tier note + unscalable suffix should still match');
  assert.equal(m.checked, true);
  console.log('PASS parser_tail_notes_combined_unscalable');
}

console.log('ALL PASS test_tail_notes');
