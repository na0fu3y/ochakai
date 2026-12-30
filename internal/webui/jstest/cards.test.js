// The row under an agent's answer: who confirmed what it was written from.

import { test } from 'node:test';
import assert from 'node:assert/strict';

globalThis.location = { protocol: 'http:', origin: 'http://ui.test' };
const stubEl = () => ({
  innerHTML: '', addEventListener() {}, querySelectorAll: () => [],
  classList: { add() {}, remove() {}, toggle() {}, contains: () => false },
});
globalThis.document = {
  querySelector: stubEl, querySelectorAll: () => [], addEventListener() {}, body: stubEl(),
};
const { citedRow, confirmedBy, wordRow } = await import('../static/js/cards.js');
const { fmtDate } = await import('../static/js/format.js');

const row = {
  id: 'metrics/revenue', title: '売上', status: 'stable', trust: 'human-reviewed',
  // A job confirmed it again after the person did.
  verified_at: '2026-08-02T12:00:00Z',
  confirmation: { by: { kind: 'human', name: 'sato@example.com' }, at: '2026-07-28T12:00:00Z' },
};

test('the name and the day are the same confirmation\'s', () => {
  const html = citedRow(row);
  assert.ok(html.includes(`sato@example.com が ${fmtDate(row.confirmation.at)}に検証`), html);
  assert.ok(!html.includes(fmtDate(row.verified_at)));
});

test('an unverified row names nobody', () => {
  assert.equal(confirmedBy({ id: 'a', trust: 'unverified' }), '');
});

test('a name is text, whatever is in it', () => {
  assert.doesNotMatch(citedRow({ ...row, confirmation: { by: { kind: 'human', name: '<b>x' }, at: row.verified_at } }), /<b>/);
});

test('a word on the home page says its tier without the stamp, and all of its description', () => {
  assert.match(wordRow(row), /class="sr-only">human-reviewed</);
  assert.match(wordRow({ id: 'metrics/x' }), /class="sr-only">unverified</);
  const long = 'ひとつの文。'.repeat(80);
  assert.ok(wordRow({ id: 'metrics/x', description: long }).includes(long));
});
