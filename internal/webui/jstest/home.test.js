// What the home page lists, and under which name.

import { test } from 'node:test';
import assert from 'node:assert/strict';

import { kindsOf, reviewedLine, startingKind } from '../static/js/home.js';

const c = (id, type) => ({ id, type });
const base = [
  c('t/orders', 'BigQuery Table'), c('m/revenue', 'Metric'), c('g/order', 'glossary term '),
  c('a/refund', 'Action'), c('m/margin', 'Metric'), c('d/shop', 'BigQuery Dataset'), c('a/hold', 'action'),
];
const said = kinds => kinds.map(k => `${k.label} ${k.concepts.length}`);

test('a kind is what somebody looks a thing up by, in teaching order', () => {
  assert.deepEqual(said(kindsOf(base)), ['指標と用語 3', 'テーブル 2', 'Action 2', 'すべて 7']);
});

test('the order within a kind is the listing\'s, across its types', () => {
  const [words, tables] = kindsOf(base);
  assert.deepEqual(words.concepts.map(h => h.id), ['m/revenue', 'g/order', 'm/margin']);
  assert.deepEqual(tables.concepts.map(h => h.id), ['t/orders', 'd/shop']);
});

test('a base with no metric still starts with its terms', () => {
  assert.equal(kindsOf([c('p/a', 'Policy'), c('g/a', 'Glossary Term')])[0].label, '指標と用語');
});

test('a listing cut at its limit does not hide a kind it did not reach', () => {
  const labels = kindsOf(base, { whole: false }).map(k => k.label);
  assert.deepEqual(labels, ['指標と用語', '計算', 'スキル', '知見', 'ポリシー', 'テーブル', '参考資料', 'Action', 'すべて']);
});

test('the page opens on what was picked, on the words, or on everything', () => {
  const kinds = kindsOf(base);
  assert.equal(startingKind(kinds, undefined).label, '指標と用語');
  assert.equal(startingKind(kinds, 'Action').label, 'Action');
  assert.equal(startingKind(kinds, '').label, 'すべて');
  assert.equal(startingKind(kinds, 'Policy').label, '指標と用語');
  assert.equal(startingKind(kindsOf([c('t/orders', 'BigQuery Table')]), undefined).label, 'すべて');
});

test('the count says who verified', () => {
  assert.equal(reviewedLine(37, 31), '37 件のうち 31 件を人が検証しています');
  assert.equal(reviewedLine(4, 4), '4 件すべてを人が検証しています');
  assert.match(reviewedLine(4, 0), /まだありません/);
});
