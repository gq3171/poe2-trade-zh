import assert from 'node:assert/strict';
import fs from 'node:fs';

const app = fs.readFileSync(new URL('../web/assets/app.js', import.meta.url), 'utf8');
assert.match(app, /FETCH_BATCH_SIZE\s*=\s*10/);
assert.equal(app.includes('ids.slice(0, 20)') && app.includes("'/api/trade2/fetch/' + batch.join"), true);
assert.equal(/const batch = ids\.slice\(0, 20\)/.test(app), false, 'doSearch still fetches 20 ids at once');

const agent = fs.readFileSync(new URL('../internal/ai/agent.go', import.meta.url), 'utf8');
assert.equal(/len\(ids\) > 12/.test(agent), false, 'agent still fetches more than 10 ids');
const caps = [...agent.matchAll(/len\(ids\) > (\d+)/g)].map((m) => Number(m[1]));
assert.ok(caps.length >= 2 && caps.every((n) => n <= 10), 'agent fetch caps: ' + caps.join(','));

const ext = fs.readFileSync(new URL('../../extension/price_check.js', import.meta.url), 'utf8');
assert.match(ext, /ids\.slice\(0, 10\)/);
console.log('PASS fetch_batch_limit_10');
