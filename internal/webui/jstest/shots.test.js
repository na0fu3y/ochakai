// What a screenshot comparison calls changed, and what it lets pass.

import test from 'node:test';
import assert from 'node:assert/strict';
import { compare, cutFor, decode, encode, marksOf, show } from './shots.mjs';

const WHITE = 0xffffff, INK = 0x222222, RED = 0xaa0000;

// A page with a few things on it, each a filled box: [x, y, w, h, colour].
function page(...things) {
  const [width, height] = [1200, 1600];
  const data = new Uint32Array(width * height).fill(WHITE);
  for (const [x0, y0, w, h, c = INK] of things) {
    for (let y = y0; y < y0 + h; y++) data.fill(c, y * width + x0, y * width + x0 + w);
  }
  return { width, height, data };
}
const spots = marks => marks.map(b => [b.x0, b.y0]);

test('a picture survives being written and read back', () => {
  const p = page([10, 10, 40, 12], [700, 900, 9, 9, RED]);
  assert.deepEqual(decode(encode(p)), p);
});

test('what an addition pushed down has moved, not changed', () => {
  const before = page([100, 100, 60, 20], [100, 300, 80, 20], [100, 400, 90, 20]);
  const after = page([100, 100, 60, 20], [100, 200, 33, 20], [100, 350, 80, 20], [100, 450, 90, 20]);
  const d = compare(before, after);
  assert.deepEqual(spots(d.added), [[100, 200]]);
  assert.deepEqual(d.removed, []);
  assert.deepEqual(d.moved.map(m => [m.was.y0, m.is.y0]), [[300, 350], [400, 450]]);
});

test('a new colour is a change on both sides', () => {
  const d = compare(page([100, 100, 60, 20]), page([100, 100, 60, 20, RED]));
  assert.deepEqual([spots(d.removed), spots(d.added)], [[[100, 100]], [[100, 100]]]);
});

test('what the bottom edge cuts through says nothing, unless nothing else differs', () => {
  const [before, after] = [page([100, 100, 60, 20], [100, 1580, 50, 20]), page([100, 100, 61, 20], [100, 1590, 50, 10])];
  assert.deepEqual(spots(compare(before, after).added), [[100, 100]]);
  assert.deepEqual(spots(compare(page([100, 1580, 50, 20]), page([100, 1590, 50, 10])).added), [[100, 1590]]);
});

test('a change is marked in the first shot that has it', () => {
  const seen = new Set();
  const header = [compare(page([900, 20, 60, 20]), page([900, 20, 70, 20])), compare(
    page([900, 20, 60, 20], [100, 700, 30, 30]), page([900, 20, 70, 20], [100, 700, 40, 30]))];
  assert.deepEqual(spots(marksOf(header[0], seen).after), [[900, 20]]);
  assert.equal(marksOf(header[0], seen), null);
  assert.deepEqual(spots(marksOf(header[1], seen).after), [[100, 700]]);
});

test('the same thing on another ground is not a second change', () => {
  const on = ground => [[90, 90, 200, 60, ground], [120, 110, 30, 20]];
  const seen = new Set();
  const grey = 0xdddddd;
  const add = ground => compare(page(on(ground)[0]), page(...on(ground)));
  assert.ok(marksOf(add(0xeeffee), seen));
  assert.equal(marksOf(add(grey), seen), null);
});

test('a shot in which things only moved is marked once for each distance', () => {
  const seen = new Set();
  const down = y => compare(page([100, y, 60, 20]), page([100, y + 8, 60, 20]));
  const first = marksOf(down(100), seen);
  assert.ok(first.moved);
  assert.deepEqual([spots(first.before), spots(first.after)], [[[100, 100]], [[100, 108]]]);
  assert.equal(marksOf(down(300), seen), null);
});

test('the cut keeps what is near a mark and folds the rest', () => {
  const p = page([500, 100, 60, 20], [500, 1400, 60, 20]);
  const cut = cutFor(p, compare(page(), p).added);
  assert.equal(cut.rows.length, 2);
  assert.ok(cut.x0 <= 500 && cut.x1 >= 560 && cut.x1 - cut.x0 + 1 < p.width);
  const shown = show(p, [], cut);
  assert.equal(shown.width, cut.x1 - cut.x0 + 1);
  assert.ok(shown.height < p.height / 2);
});

test('a frame around the page does not decide the cut', () => {
  const p = page([0, 60, 1200, 2], [100, 800, 60, 20]);
  const cut = cutFor(p, compare(page(), p).added);
  assert.equal(cut.rows.length, 1);
  assert.ok(cut.rows[0][0] > 60);
});
