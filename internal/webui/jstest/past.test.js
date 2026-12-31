import assert from 'node:assert/strict';
import { test } from 'node:test';
import { conversations, dayOf } from '../static/js/past.js';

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

test('the heading is the day in the reader\'s calendar', () => {
  const now = new Date(2026, 11, 30, 0, 10);
  assert.equal(dayOf(new Date(2026, 11, 30, 0, 5), now), '今日');
  assert.equal(dayOf(new Date(2026, 11, 29, 23, 59), now), '昨日');
  assert.equal(dayOf(new Date(2026, 11, 26, 12), now), '12 月 26 日');
  assert.equal(dayOf(new Date(2025, 11, 26, 12), now), '2025 年 12 月 26 日');
});
