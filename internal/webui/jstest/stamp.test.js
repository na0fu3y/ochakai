// The stamp: which mark a tier gets, and whose name and day it carries.

import { test } from 'node:test';
import assert from 'node:assert/strict';

import { rejectedMark, smallStamp, stampDate, stampName, wholeStamp } from '../static/js/stamp.js';

const person = (name, at) => ({ by: { kind: 'human', name }, at });
const job = (name, at) => ({ by: { kind: 'process', name }, at });

test('each tier has its own shape, and an unknown one has none', () => {
  assert.match(smallStamp('human-reviewed'), /済/);
  assert.doesNotMatch(smallStamp('machine-confirmed'), /済/);
  assert.match(smallStamp('unverified'), /stroke-dasharray/);
  assert.equal(smallStamp('some-later-tier'), '');
  assert.equal(smallStamp('constructor'), '');
});

test('a person\'s stamp never carries a job\'s name', () => {
  const observed = { verified: [person('sato@example.com', '2026-07-28T12:00:00Z'), job('canary', '2026-08-02T12:00:00Z')] };
  const svg = wholeStamp('human-reviewed', observed);
  assert.match(svg, />sato</);
  assert.match(svg, />2026\.07\.2[789]</);
  assert.doesNotMatch(svg, /canary/);
});

test('a job\'s stamp says so, and is not the person\'s', () => {
  const svg = wholeStamp('machine-confirmed', { verified: [job('canary', '2026-08-02T12:00:00Z')] });
  assert.match(svg, /自動確認/);
  assert.match(svg, />canary</);
  assert.doesNotMatch(svg, /human-reviewed|<circle/);
});

test('a tier with no verification behind it is not stamped', () => {
  assert.equal(wholeStamp('human-reviewed', { verified: [job('canary', '2026-08-02T12:00:00Z')] }), '');
  assert.equal(wholeStamp('human-reviewed', undefined), '');
  assert.equal(wholeStamp('some-later-tier', undefined), '');
  assert.match(wholeStamp('unverified', undefined), /未検証/);
});

test('a name is fitted, then cut', () => {
  assert.deepEqual(stampName('sato@example.com', 76), { text: 'sato', size: 17 });
  const longer = stampName('hanako.yamada@example.com', 76);
  assert.equal(longer.text.endsWith('…') || longer.size < 17, true);
  const cut = stampName('a-service-account-with-a-long-name', 76);
  assert.equal(cut.size, 11);
  assert.match(cut.text, /^a-serv.*…$/);
  assert.deepEqual(stampName('佐藤 花子', 76).text, '佐藤 花子');
  assert.equal(stampName(undefined, 76).text, '');
});

test('a name is text, whatever is in it', () => {
  assert.doesNotMatch(wholeStamp('human-reviewed', { verified: [person('<b>x', '2026-07-28T12:00:00Z')] }), /<b>/);
});

test('a day that is not one is left out', () => {
  assert.equal(stampDate('not a day'), '');
  assert.equal(stampDate(new Date(2026, 0, 5)), '2026.01.05');
});

test('a rejection is not drawn as a stamp', () => {
  assert.match(rejectedMark(), /却下/);
  assert.doesNotMatch(rejectedMark(), /<circle|human-reviewed/);
});
