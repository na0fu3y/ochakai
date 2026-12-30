import assert from 'node:assert/strict';
import { test } from 'node:test';
import { askerName, conversations, dayOf } from '../static/js/past.js';

let n = 0;
const turn = (asked, latest = asked, more = {}) => ({
  id: 't' + ++n, at: new Date(2026, 11, 1, 0, n).toISOString(), by: 'human:sato', producer: 'ochakai/0.36.0', asked, latest, read: [], ...more,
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

test('two people asking the same question are two conversations', () => {
  const kept = [turn('粗利は？'), turn('粗利は？', '粗利は？', { by: 'human:tanaka' }), turn('粗利は？', '月ごとに')];
  assert.deepEqual(shape(conversations(kept.reverse())), [['粗利は？', '月ごとに'], ['粗利は？']]);
});

test('the one spoken in last comes first, whenever it began', () => {
  const kept = [turn('粗利は？'), turn('完了率は？'), turn('粗利は？', '月ごとに')];
  assert.deepEqual(conversations(kept.reverse()).map(c => c.asked), ['粗利は？', '完了率は？']);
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
});

test('a person is their name, and a process says it is one', () => {
  assert.equal(askerName('human:sato@example.co.jp'), 'sato@example.co.jp');
  assert.equal(askerName('process:bot'), 'process:bot');
});
