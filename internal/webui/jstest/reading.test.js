// A concept as the panel beside a list shows it.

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
const { bodyOf, idFromHash, readingHTML, resolvers } = await import('../static/js/reading.js');

test('the body starts after the closing delimiter', () => {
  assert.equal(bodyOf('---\ntype: Metric\n---\n\n本文\n\n---\n続き\n'), '本文\n\n---\n続き');
  assert.equal(bodyOf('no frontmatter'), 'no frontmatter');
  assert.equal(bodyOf(undefined), '');
});

test('a link in the body is read against the concept\'s directory', () => {
  const { resolveEntry, resolveFile } = resolvers('metrics/revenue', [{ name: 'a.png', path: 'metrics/revenue/a.png' }]);
  assert.equal(resolveEntry('./orders.md'), '#/k/metrics/orders');
  assert.equal(resolveEntry('/policies/returns.md'), '#/k/policies/returns');
  assert.equal(resolveEntry('https://example.com/x.md'), null);
  assert.match(resolveFile('a.png'), /\/api\/v1\/bundle\/metrics\/revenue\/a\.png$/);
});

test('an id comes back out of the route a link draws', () => {
  assert.equal(idFromHash('#/k/' + ['用語', 'a b'].map(encodeURIComponent).join('/')), '用語/a b');
});

test('the panel shows the whole body and leads to the concept', () => {
  const html = readingHTML({ id: 'metrics/revenue', title: '<b>売上' }, '---\ntype: Metric\n---\n\n[注文](./orders.md)から計算する。', { under: '<p>under</p>' });
  assert.doesNotMatch(html, /<b>売上/);
  assert.match(html, /<p>under<\/p>/);
  assert.match(html, /href="#\/k\/metrics\/orders"/);
  assert.match(html, /href="#\/k\/metrics\/revenue"/);
});

test('a concept with nothing written says so', () => {
  assert.match(readingHTML({ id: 'a' }, '---\ntype: Metric\n---\n'), /説明も本文もありません/);
});
