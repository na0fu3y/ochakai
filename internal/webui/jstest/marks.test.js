// The marks at a tree row's end, and the same ones beside a status's word.

import assert from 'node:assert/strict';
import test from 'node:test';

import { retiredHTML, setAside, statusWord, treeMark } from '../static/js/marks.js';

const concept = (status, trust) => ({ id: 'a/b', status, trust });
const kind = html => html.match(/class="mark ([\w-]+)/)?.[1] || '';

test('a tree row is marked by what a reader has to know before opening it', () => {
  assert.equal(kind(treeMark(concept('stable', 'unverified'))), 'unverified');
  assert.equal(kind(treeMark(concept('draft', 'unverified'))), 'draft');
  assert.equal(kind(treeMark(concept('deprecated', 'unverified'))), 'deprecated');
  assert.equal(kind(treeMark(concept('archived', 'human-reviewed'))), 'other');
});

test('a row somebody has confirmed has nothing left to say', () => {
  assert.equal(treeMark(concept('stable', 'human-reviewed')), '');
  assert.equal(treeMark(concept('stable', 'machine-confirmed')), '');
  // A verification does not finish a draft.
  assert.equal(kind(treeMark(concept('draft', 'human-reviewed'))), 'draft');
});

test('every mark is one shape in one box, and says its name', () => {
  const marks = [['stable', '未検証'], ['draft', 'draft'], ['deprecated', 'deprecated'], ['a"b', 'a&quot;b']]
    .map(([status, name]) => {
      const html = treeMark(concept(status, 'unverified'));
      assert.ok(html.includes(`role="img" aria-label="${name}"`), html);
      return html.match(/<svg viewBox="0 0 16 16" aria-hidden="true">(.*)<\/svg>/)[1];
    });
  assert.equal(new Set(marks).size, marks.length);
});

test('a status in words carries the mark the tree has for it', () => {
  assert.equal(statusWord('stable'), '');
  const shape = html => html.match(/<svg .*<\/svg>/)[0];
  assert.equal(shape(statusWord('draft')), shape(treeMark(concept('draft', 'unverified'))));
  assert.match(statusWord('draft'), /<\/svg>draft<\/span>/);
});

test('a list sets the deprecated ones aside, and says how many', () => {
  const [stable, old, draft] = [concept('stable', 'unverified'), concept('deprecated', 'human-reviewed'), concept('draft', 'unverified')];
  const { current, retired } = setAside([stable, old, draft]);
  assert.deepEqual(current, [stable, draft]);
  assert.deepEqual(retired, [old]);
  assert.deepEqual(setAside(undefined), { current: [], retired: [] });
  assert.equal(retiredHTML([], '<ul></ul>'), '');
  // Closed until somebody asks, with the count in the line that opens it.
  assert.match(retiredHTML(retired, '<i>row</i>'), /^<details class="retired"><summary>非推奨.*1 件.*<\/summary><i>row<\/i><\/details>$/);
});
