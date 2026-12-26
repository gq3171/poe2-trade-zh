import assert from 'node:assert/strict';
import fs from 'node:fs';

const app = fs.readFileSync('/workspace/poe2_price_checker_desktop/web/assets/app.js', 'utf8');
assert.match(app, /FETCH_BATCH_SIZE\s*=\s*10/);
assert.equal(app.includes('ids.slice(0, 10)') && app.includes("'/api/trade2/fetch/' + batch.join"), true);
assert.equal(/const batch = ids\.slice\(0, 20\)/.test(app), false, 'doSearch still fetches 20 ids at once');

const agent = fs.readFileSync('/workspace/poe2_price_checker_desktop/internal/ai/agent.go', 'utf8');
assert.equal(/len\(ids\) > 12/.test(agent), false, 'agent still fetches more than 10 ids');
const caps = [...agent.matchAll(/len\(ids\) > (\d+)/g)].map((m) => Number(m[1]));
assert.ok(caps.length >= 1 && caps.every((n) => n <= 10), 'agent fetch caps: ' + caps.join(','));

const ext = fs.readFileSync('/workspace/poe2_trade_cn_ext/poe2-trade-zh-ext/price_check.js', 'utf8');
assert.match(ext, /ids\.slice\(0, 10\)/);
console.log('PASS fetch_batch_limit_10');
