// A body cut into the blocks the page edits, and an edit made in the source
// of one. What needs elements is writing.mjs's.

import { test } from 'node:test';
import assert from 'node:assert/strict';

import { blocksOf, carried } from '../static/js/sheet.js';

const cut = text => blocksOf(text).blocks.map(b => b.src);
const whole = text => { const { head, blocks } = blocksOf(text); return head + blocks.map(b => b.src + b.gap).join(''); };

test('a text is cut where the page starts a new element', () => {
  assert.deepEqual(cut('# 題\n本文の\n続き\n- 一\n  続き\n- 二\n\n> 引用\n> 続き\n>\n> 別\n'),
    ['# 題', '本文の\n続き', '- 一\n  続き\n- 二', '> 引用\n> 続き', '> 別']);
  assert.deepEqual(cut('前\n```sql\n# 題ではない\n\n- 項目でもない\n```\n後'), ['前', '```sql\n# 題ではない\n\n- 項目でもない\n```', '後']);
  assert.deepEqual(cut('| a | b |\n|---|---|\n| 1 | 2 |\n後\n\n[^a]: 注'), ['| a | b |\n|---|---|\n| 1 | 2 |', '後', '[^a]: 注']);
});

test('the pieces put together are the text', () => {
  for (const text of ['', '\n', '\n\n# 題\n\n\n本文\n\n', '```\n閉じていない\n', '> a\n>\n> b', '- a\n\n\n- b']) assert.equal(whole(text), text);
});

test('an edit is made where the writer wrapped and lined up', () => {
  assert.equal(carried('売上は、\n完了した明細の\n合計。', '売上は、完了した明細の合計。', '売上は、完了した注文の合計。'), '売上は、\n完了した注文の\n合計。');
  assert.equal(carried('-   一つめ\n-   二つめ', '- 一つめ\n- 二つめ', '- 一つめ\n- **二つめ**'), '-   一つめ\n-   **二つめ**');
  assert.equal(carried('| a   | 1 |', '| a | 1 |', '| ab | 1 |'), '| ab   | 1 |');
  assert.equal(carried('同じ', '同じ', '同じ'), '同じ');
});

test('a source that says it otherwise is not followed', () => {
  assert.equal(carried('* 一つめ', '- 一つめ', '- 一つ'), null);
});
