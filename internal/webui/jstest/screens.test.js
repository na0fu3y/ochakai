// The comparison behind the before-and-after a pull request gets.

import test from 'node:test';
import assert from 'node:assert/strict';
import { brokenSteps, changedShots, comment, parseShot } from './screens.mjs';

test('a shot is known by its name and width, not its number', () => {
  assert.deepEqual(parseShot('07-concept-missing-desktop.png'), { shot: 'concept-missing', width: 'desktop' });
  assert.equal(parseShot('07-concept-desktop.txt'), null);
  assert.equal(parseShot('summary.md'), null);
});

test('only what differs is kept, and a missing side is a difference', () => {
  const b = s => Buffer.from(s);
  const before = new Map([['home-desktop', b('a')], ['review-desktop', b('b')], ['gone-desktop', b('c')]]);
  const after = new Map([['home-desktop', b('a')], ['review-desktop', b('B')], ['new-desktop', b('d')]]);
  assert.deepEqual(changedShots(before, after), [
    { key: 'review-desktop', before: true, after: true },
    { key: 'new-desktop', before: false, after: true },
    { key: 'gone-desktop', before: true, after: false },
  ]);
});

test('a step the new build does not answer to is reported once', () => {
  const said = [
    'note: step 9: nothing named "リンク" to click',
    'note: step 3: 2 controls answer to "検索": 検索 / 検索',
    '- narrow: step 9: nothing named "リンク" to click',
    '- desktop: step 12 {"shot":"x"} threw: gone',
  ].join('\n');
  assert.deepEqual(brokenSteps(said),
    ['step 9: nothing named "リンク" to click', 'step 12 {"shot":"x"} threw: gone']);
});

test('the comment shows both sides, and says so when there is nothing to show', () => {
  const some = comment([{ key: 'home-desktop', before: true, after: true, marked: true },
    { key: 'home-narrow', before: false, after: true }], 30, []);
  assert.match(some, /2 of 30 shots differ/);
  assert.match(some, /<a href="\{\{IMAGES\}\}\/home-desktop-before\.png"><img src="\{\{IMAGES\}\}\/home-desktop-before-marked\.png"/);
  assert.match(some, /<img src="\{\{IMAGES\}\}\/home-narrow-after\.png"/);
  assert.match(some, /<details><summary>Narrow layout \(1\)/);
  assert.match(some, /not captured/);
  assert.match(comment([], 30, []), /None of the 30 shots differs/);
});

test('a shot with nothing new in it is named, not shown', () => {
  const said = comment([{ key: 'home-desktop', before: true, after: true, marked: true },
    { key: 'review-desktop', before: true, after: true, repeat: true }], 30, []);
  assert.doesNotMatch(said, /#### review/);
  assert.match(said, /\[review\]\(\{\{IMAGES\}\}\/review-desktop-after\.png\)/);
});

test('a picture too wide to share a row gets one of its own', () => {
  const said = wide => comment([{ key: 'home-desktop', before: true, after: true, marked: true, wide }], 30, []);
  assert.match(said(false), /\| Before \| After \|/);
  assert.match(said(true), /\| Before \|\n[^]*\| After \|\n/);
});
