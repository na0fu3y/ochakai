// What a query's result carries back into the conversation.

import { test } from 'node:test';
import assert from 'node:assert/strict';

import { SCAN_CAP, asFailure, asMessage, beforeIn, billingProject, errorIn, fold, queryIn, rememberProject, reread } from '../static/js/sql.js';

const bytes = msgs => msgs.reduce((n, m) => n + new TextEncoder().encode(m.text).length, 0);

function result(n) {
  const rows = Array.from({ length: 50 }, (_, i) => [`${'値'.repeat(n)}${i}`]);
  return asMessage('SELECT x FROM `p.d.t`', { fields: ['x'], rows, total: 50, bytes: 1024 });
}

test('a conversation that fits is sent as it is', () => {
  const msgs = [{ role: 'user', text: '売上は？' }, { role: 'agent', text: 'SQL を提案します' }, { role: 'user', text: result(1), result: true }];
  assert.deepEqual(fold(msgs), msgs);
});

test('the oldest results fold first, and the newest stays whole', () => {
  const msgs = [{ role: 'user', text: '売上は？' }];
  for (let i = 0; i < 6; i++) {
    msgs.push({ role: 'agent', text: `提案 ${i}` }, { role: 'user', text: result(200), result: true });
  }
  assert.ok(bytes(msgs) > 64 << 10, 'the fixture has to overflow to test anything');
  const out = fold(msgs);
  assert.ok(bytes(out) <= 64 << 10);
  assert.match(out[2].text, /省きました/);
  assert.match(out[2].text, /SELECT x FROM/, 'a folded result keeps the SQL that produced it');
  assert.equal(out.at(-1).text, msgs.at(-1).text);
  // Only as many fold as it takes.
  assert.equal(out.filter(m => /省きました/.test(m.text)).length < 5, true);
  // What the page shows is untouched.
  assert.doesNotMatch(msgs[2].text, /省きました/);
});

test('a person\'s own words are never folded', () => {
  const long = 'あ'.repeat(30000);
  const msgs = [{ role: 'user', text: long }, { role: 'agent', text: 'はい' }, { role: 'user', text: long }];
  assert.deepEqual(fold(msgs), msgs);
});

test('a query that failed goes back with its SQL and what BigQuery said', () => {
  const text = asFailure('SELECT y FROM `p.d.t`', new Error('Unrecognized name: y'));
  assert.match(text, /SELECT y FROM `p\.d\.t`/);
  assert.match(text, /Unrecognized name: y/);
});

test('a failure is never folded: it is short, and the agent corrects from it', () => {
  const msgs = [{ role: 'user', text: '売上は？' }, { role: 'agent', text: '提案' }, { role: 'user', text: asFailure('SELECT 1', new Error('x')) }];
  assert.deepEqual(fold(msgs, 1), msgs);
});

test('the query is read back out of what the page wrote, and out of nothing else', () => {
  assert.deepEqual(queryIn(result(1)), { query: 'SELECT x FROM `p.d.t`', failed: false, whole: true });
  assert.deepEqual(queryIn(asFailure('SELECT y\nFROM t', new Error('x'))), { query: 'SELECT y\nFROM t', failed: true, whole: true });
  assert.deepEqual(queryIn(asFailure('SELECT yyy', new Error('x')).slice(0, 27)), { query: 'SELECT y', failed: true, whole: false });
  assert.equal(queryIn('実行できませんでした。なぜですか？'), null);
});

test('what BigQuery said is read back out of a failure', () => {
  assert.equal(errorIn(asFailure('SELECT 1', new Error('a\nb'))), 'a\nb');
  assert.equal(errorIn(result(1)), '');
});

const job = { project: 'p', location: 'US', id: 'job_1', at: '2026-12-31T05:20:33Z' };

test('a result says when it ran', () => {
  const text = asMessage('SELECT 1', { fields: ['x'], rows: [['1']], total: 1, bytes: 1024, job });
  assert.ok(text.startsWith('実行 SQL(2026-12-31 05:20 UTC に実行、1.0 KB 読み取り)\n\n```sql\n'));
  assert.equal(queryIn(text).query, 'SELECT 1');
});

test('a query run again carries both dates, and folds like any other', () => {
  const job = { project: 'p', location: 'US', id: 'j', at: '2026-12-31T05:20:00Z' };
  const text = asMessage('SELECT 1', { fields: ['x'], rows: [['1']], total: 1, bytes: 1024, job }, '2026-12-01T05:20:30Z');
  assert.match(text, /^実行 SQL\(2026-12-31 05:20 UTC に実行、前回は 2026-12-01 05:20 UTC に実行、1\.0 KB 読み取り\)/);
  assert.match(text, /両方の数字を実行日時と並べて/);
  assert.deepEqual(queryIn(text), { query: 'SELECT 1', failed: false, whole: true });
  assert.equal(beforeIn(text), '2026-12-01T05:20:00Z');
  assert.equal(beforeIn(result(1)), '');
  const msgs = [{ role: 'user', text, result: true }, { role: 'user', text: result(1), result: true }];
  const folded = fold(msgs, 1)[0].text;
  assert.doesNotMatch(folded, /結果\(全|並べて/);
  assert.match(folded, /前回は 2026-12-01/);
  const failed = asFailure('SELECT 1', new Error('x'), job.at);
  assert.deepEqual(queryIn(failed), { query: 'SELECT 1', failed: true, whole: true });
  assert.equal(beforeIn(failed), '2026-12-31T05:20:00Z');
  assert.equal(errorIn(failed), 'x');
});

test('a result is read from its job, and one that is gone says so', async t => {
  const asked = [];
  let answer = { ok: true, status: 200, body: { jobComplete: true, schema: { fields: [{ name: 'x', type: 'INTEGER' }] }, rows: [{ f: [{ v: '1' }] }], totalRows: '1', totalBytesProcessed: '1024' } };
  t.mock.method(globalThis, 'fetch', async (url, init) => {
    asked.push([url, init.method]);
    return { ok: answer.ok, status: answer.status, json: async () => answer.body };
  });
  assert.deepEqual(await reread(null, job), { fields: ['x'], types: ['INTEGER'], rows: [['1']], total: 1, bytes: 1024, job });
  assert.equal(asked.length, 1);
  assert.match(asked[0][0], /^\/bigquery\/v2\/projects\/p\/queries\/job_1\?location=US&/);
  assert.equal(asked[0][1], 'GET', 'nothing runs');
  for (const [status, gone] of [[404, true], [403, true], [500, false]]) {
    answer = { ok: false, status, body: { error: { message: 'Not found' } } };
    await assert.rejects(reread(null, job), e => e.gone === gone && e.message === 'Not found');
  }
});

test('the server can tell where the rows begin, to leave them out of the turn it keeps', () => {
  // internal/service, withoutResult
  const text = asMessage('SELECT 1', { fields: ['x'], rows: [['1']], total: 1, bytes: 1024 });
  assert.ok(text.startsWith('実行 SQL('));
  assert.equal(text.split('\n```\n\n結果(').length, 2);
});

// store stands in for the browser's localStorage.
function store() {
  const m = new Map();
  globalThis.localStorage = { getItem: k => m.get(k) ?? null, setItem: (k, v) => m.set(k, v), removeItem: k => m.delete(k) };
}

test('a query is billed to the operator\'s project, then the person\'s, then gcloud\'s', () => {
  store();
  assert.equal(billingProject('', ''), '');
  assert.equal(billingProject('', 'from-gcloud'), 'from-gcloud');
  rememberProject('typed', 'from-gcloud');
  assert.equal(billingProject('', 'from-gcloud'), 'typed');
  assert.equal(billingProject('operator', 'from-gcloud'), 'operator');
});

test('a project gcloud already names is not remembered, so a change there is followed', () => {
  store();
  rememberProject('typed', 'from-gcloud');
  rememberProject('from-gcloud', 'from-gcloud');
  assert.equal(billingProject('', 'gcloud-changed'), 'gcloud-changed');
});

test('a browser that stores nothing still has a project to offer', () => {
  globalThis.localStorage = { getItem() { throw new Error('blocked'); }, setItem() { throw new Error('blocked'); }, removeItem() { throw new Error('blocked'); } };
  rememberProject('typed', '');
  assert.equal(billingProject('', 'from-gcloud'), 'from-gcloud');
});

test('the cap is said without a decimal nobody needs', () => {
  assert.equal(SCAN_CAP, '10 GB');
});
