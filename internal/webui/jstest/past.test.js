import assert from 'node:assert/strict';
import { test } from 'node:test';
import { begins, conversations, dayOf, resumed } from '../static/js/past.js';
import { outbound } from '../static/js/digest.js';
import { asFailure, asMessage } from '../static/js/sql.js';

let n = 0;
const turn = (asked, latest = asked, more = {}) => ({
  id: 't' + ++n, at: new Date(2026, 11, 1, 0, n).toISOString(), producer: 'ochakai/0.36.0', asked, latest, read: [], ...more,
});
const shape = cs => cs.map(c => c.turns.map(t => t.latest));

test('follow-up turns go to the conversation their question started', () => {
  const kept = [turn('粗利は？'), turn('粗利は？', '2024 年だけにして'), turn('完了率は？')];
  assert.deepEqual(shape(conversations(kept.reverse())), [['完了率は？'], ['粗利は？', '2024 年だけにして']]);
});

test('the same question asked again starts another conversation', () => {
  const kept = [turn('粗利は？'), turn('粗利は？', 'カテゴリごとに'), turn('粗利は？'), turn('粗利は？', '月ごとに')];
  assert.deepEqual(shape(conversations(kept.reverse())), [['粗利は？', '月ごとに'], ['粗利は？', 'カテゴリごとに']]);
});

test('the one spoken in last comes first, whenever it began', () => {
  const kept = [turn('粗利は？'), turn('完了率は？'), turn('粗利は？', '月ごとに')];
  assert.deepEqual(conversations(kept.reverse()).map(c => c.asked), ['粗利は？', '完了率は？']);
});

test('turns that name their conversation are put together by the name', () => {
  const a = { conversation: 'A' }, b = { conversation: 'B' };
  const kept = [turn('粗利は？'), turn('粗利は？', '粗利は？', a), turn('粗利は？', '粗利は？', b), turn('粗利は？', '月ごとに', a), turn('粗利は？', 'カテゴリごとに')];
  assert.deepEqual(shape(conversations(kept.reverse())), [['粗利は？', 'カテゴリごとに'], ['粗利は？', '月ごとに'], ['粗利は？']]);
});

test('a conversation cut by the page starts where it can', () => {
  assert.deepEqual(shape(conversations([turn('粗利は？', '月ごとに')])), [['月ごとに']]);
});

test('what another agent kept is not a conversation of this page', () => {
  assert.deepEqual(conversations([turn('a', 'a', { producer: 'claude-code/2' }), turn('b', 'b', { producer: undefined })]), []);
});

const job = { project: 'p', location: 'US', id: 'job_1', at: '2026-12-01T05:20:00Z' };
const saved = () => {
  const c = { conversation: 'A' };
  return conversations([
    turn('粗利は？', '粗利は？', { ...c, answer: '確かめます。', proposed_sql: 'SELECT x', read: ['metrics/margin'] }),
    turn('粗利は？', asFailure('SELECT x', new Error('Unrecognized name: x')), { ...c, answer: '直しました。', proposed_sql: 'SELECT 1' }),
    turn('粗利は？', '実行 SQL(1.0 KB 読み取り)\n\n```sql\nSELECT 1\n```', { ...c, answer: '1 です。', job, verdict: 'bad', note: '違う' }),
    turn('粗利は？', 'この回答は誤っています: 違う\n原因を調べて', { ...c, answer: '調べました。' }),
  ].reverse())[0];
};

test('a conversation taken up again reads as it did, without the rows', () => {
  const turns = resumed(saved());
  assert.deepEqual(turns.map(t => t.role), ['user', 'agent', 'user', 'agent', 'user', 'agent', 'user', 'agent']);
  assert.deepEqual(turns[1].sql, { query: 'SELECT x' });
  assert.equal(turns[2].sqlFailed, true);
  assert.equal(turns[2].error, 'Unrecognized name: x');
  assert.deepEqual(turns[4].rowless, { query: 'SELECT 1', job });
  assert.equal(turns[4].before, '');
  assert.equal(turns[5].verdict, 'bad');
  assert.equal(turns[5].diagnosed, true);
  assert.equal(turns[3].diagnosed, false);
  const sent = outbound(turns);
  assert.equal(sent[1].text, '確かめます。\n\n```sql\nSELECT x\n```');
  assert.match(sent[4].text, /SELECT 1[\s\S]*結果: 会話を再開したため[\s\S]*2026-12-01 05:20 UTC に実行済み/);
  assert.equal(sent[4].result, false, 'there is nothing in it to fold');
});

test('a query run again still says when it ran before', () => {
  const before = '2026-11-01T01:02:00Z', c = { conversation: 'A', answer: 'はい' };
  const res = { fields: ['x'], rows: [['1']], total: 1, bytes: 1024, job };
  const kept = asMessage('SELECT 1', res, before).split('\n\n結果(')[0]; // as the server keeps it
  const turns = resumed(conversations([
    turn('粗利は？', '粗利は？', c), turn('粗利は？', kept, { ...c, job }),
    turn('粗利は？', asFailure('SELECT 1', new Error('no'), before), c),
  ].reverse())[0]);
  assert.equal(turns[2].before, before);
  assert.deepEqual(turns[2].rowless, { query: 'SELECT 1', job });
  assert.match(turns[2].text, /前回は 2026-11-01 01:02 UTC に実行[\s\S]*2026-12-01 05:20 UTC に実行済み/);
  assert.equal(turns[4].before, before);
  assert.equal(turns[4].query, 'SELECT 1');
});

test('what this page still holds of it is taken as it is, with its results', () => {
  const c = saved(), ids = c.turns.map(t => t.id);
  const res = { role: 'user', text: '結果あり', sqlResult: true, res: {} }, ans = { role: 'agent', text: '1 です。', turn: ids[2] };
  const turns = resumed(c, [{ role: 'user', text: '粗利は？' }, { role: 'agent', text: '確かめます。', turn: ids[0] }, res, ans]);
  assert.equal(turns.length, 8);
  assert.equal(turns[4], res);
  assert.equal(turns[5], ans);
});

test('a conversation whose first turn was not kept still opens with its question', () => {
  const c = conversations([turn('粗利は？', '月ごとに', { conversation: 'A', answer: 'はい' })])[0];
  assert.equal(begins(c), false);
  assert.deepEqual(resumed(c).map(t => t.text), ['粗利は？', '月ごとに', 'はい']);
  assert.equal(begins({ asked: '長い質', turns: [{ latest: '長い質問' }] }), true, 'asked is cut where the question is long');
});

test('the heading is the day in the reader\'s calendar', () => {
  const now = new Date(2026, 11, 30, 0, 10);
  assert.equal(dayOf(new Date(2026, 11, 30, 0, 5), now), '今日');
  assert.equal(dayOf(new Date(2026, 11, 29, 23, 59), now), '昨日');
  assert.equal(dayOf(new Date(2026, 11, 26, 12), now), '12 月 26 日');
  assert.equal(dayOf(new Date(2025, 11, 26, 12), now), '2025 年 12 月 26 日');
});
