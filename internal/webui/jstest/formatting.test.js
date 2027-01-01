// What the editor's buttons do to the text, and where they leave the caret.

import { test } from 'node:test';
import assert from 'node:assert/strict';

import { bold, bullets, code, heading, linkTarget, linkTo, newline, numbers, table, webTarget } from '../static/js/formatting.js';

// A text with its selection written in it: ‹ and › around what is chosen,
// or ‸ where the caret is. Both the input and the result are read this way.
function read(marked) {
  if (marked.includes('‸')) {
    const at = marked.indexOf('‸');
    return [marked.replace('‸', ''), at, at];
  }
  const start = marked.indexOf('‹');
  const end = marked.indexOf('›') - 1;
  return [marked.replace(/[‹›]/g, ''), start, end];
}
function did(act, marked, ...rest) {
  const [text, start, end] = read(marked);
  const e = act(text, start, end, ...rest);
  if (!e) return e;
  const out = text.slice(0, e.start) + e.text + text.slice(e.end);
  return e.from === e.to
    ? out.slice(0, e.from) + '‸' + out.slice(e.from)
    : out.slice(0, e.from) + '‹' + out.slice(e.from, e.to) + '›' + out.slice(e.to);
}

test('bold goes around what is chosen, and comes off again', () => {
  assert.equal(did(bold, '売上は‹税抜›です'), '売上は**‹税抜›**です');
  assert.equal(did(bold, '売上は**‹税抜›**です'), '売上は‹税抜›です');
  assert.equal(did(bold, '売上は‹**税抜**›です'), '売上は‹税抜›です');
});

test('bold with nothing chosen writes a word to type over', () => {
  assert.equal(did(bold, '売上は‸'), '売上は**‹太字›**');
});

test('bold pressed again at the end of a bold word goes on in plain', () => {
  assert.equal(did(bold, '売上は**税抜‸**です'), '売上は**税抜**‸です');
});

test('bold pressed inside a bold word takes it off', () => {
  assert.equal(did(bold, '売上は**税‸抜**です'), '売上は税‸抜です');
});

test('bold leaves out the spaces at the ends of what is chosen', () => {
  assert.equal(did(bold, 'the‹ net ›price'), 'the **‹net›** price');
});

test('bold over part of a bold word joins the two', () => {
  assert.equal(did(bold, '**税‹抜**の売上›'), '**税‹抜の売上›**');
  assert.equal(did(bold, '**税抜‹の›売上**'), '**税抜**‹の›**売上**');
});

test('bold over lines is one for each, after its marker', () => {
  assert.equal(did(bold, '‹- 返品\n\n- 税›'), '- **‹返品**\n\n- **税›**');
  assert.equal(did(bold, '- **‹返品**\n\n- **税›**'), '- ‹返品\n\n- 税›');
});

test('bold keeps code, a link and a table cell in one piece', () => {
  assert.equal(did(bold, 'この `sale‹_price` を足す›'), 'この **‹`sale_price` を足す›**');
  assert.equal(did(bold, '[売‹上](/metrics/revenue.md)です›'), '**‹[売上](/metrics/revenue.md)です›**');
  assert.equal(did(bold, '‹| 項目 | 説明 |\n|---|---|›'), '| **‹項目** | **説明›** |\n|---|---|');
});

test('a heading is a line, at the level the text already uses', () => {
  assert.equal(did(heading, '分‸解'), '# 分‸解');
  assert.equal(did(heading, '# 分‸解'), '分‸解');
  assert.equal(did(heading, '## 分解\n\n呼び‸名'), '## 分解\n\n## 呼び‸名');
  assert.equal(did(heading, '```\n### コメント\n```\n呼び‸名'), '```\n### コメント\n```\n# 呼び‸名');
  assert.equal(did(heading, '- 分‸解'), '# 分‸解');
  assert.equal(did(heading, '‸'), '# ‸');
});

test('a list takes every line chosen, and gives them back', () => {
  assert.equal(did(bullets, '‹返品\n\n税›'), '‹- 返品\n\n- 税›');
  assert.equal(did(bullets, '‹- 返品\n- 税›'), '‹返品\n税›');
  assert.equal(did(bullets, '‸'), '- ‸');
  assert.equal(did(numbers, '‹返品\n税›'), '‹1. 返品\n2. 税›');
  assert.equal(did(numbers, '‹- 返品\n  - 税\n- 送料›'), '‹1. 返品\n  1. 税\n2. 送料›');
  assert.equal(did(bullets, '‹1. 返品\n2. 税›'), '‹- 返品\n- 税›');
  assert.equal(did(numbers, '1. 返品\n税‸'), '1. 返品\n2. 税‸');
});

test('a selection that ends at the start of a line does not take it', () => {
  assert.equal(did(bullets, '‹返品\n›税'), '‹- 返品›\n\n税');
});

test('a paragraph under a new list stays a paragraph', () => {
  assert.equal(did(bullets, '返‸品\n以上です。'), '- 返‸品\n\n以上です。');
});

test('Enter goes on with a list, and an empty item ends it', () => {
  assert.equal(did(newline, '- 返品‸'), '- 返品\n- ‸');
  assert.equal(did(newline, '  9. 返品‸税'), '  9. 返品\n  10. ‸税');
  assert.equal(did(newline, '- 返品\n- ‸'), '- 返品\n\n‸');
  assert.equal(did(newline, '返品\n\n- ‸'), '返品\n\n‸');
  assert.equal(did(newline, '‸- 返品'), null);
  assert.equal(did(newline, '返品‸'), null);
  assert.equal(did(newline, '```\n- 返品‸\n```'), null);
});

test('Enter at the end of a table row writes the next, and an empty one ends it', () => {
  const head = '| 項目 | 説明 |\n|---|---|\n';
  assert.equal(did(newline, head + '| 税 | 抜 |‸'), head + '| 税 | 抜 |\n| ‸ |  |');
  assert.equal(did(newline, head + '|  |  |‸'), head + '\n‸');
  assert.equal(did(newline, '| 項目 | 説明 |‸\n|---|---|'), null);
  assert.equal(did(newline, '| 項目 |‸'), null);
});

test('a table stands by itself, after the paragraph the caret is in', () => {
  const rows = '| ‹項目› | 説明 |\n|---|---|\n|  |  |';
  assert.equal(did(table, '‸'), rows);
  assert.equal(did(table, '売‸上\nの内訳\n\n以上'), `売上\nの内訳\n\n${rows}\n\n以上`);
  assert.equal(did(table, '売上\n\n‸'), `売上\n\n${rows}`);
});

test('a link has the words chosen, or the name of where it goes', () => {
  assert.equal(did(linkTo, '式は‸', '売上', '/metrics/revenue.md'), '式は[売上](/metrics/revenue.md)‸');
  assert.equal(did(linkTo, '‹総売上›は', '売上', '/metrics/revenue.md'), '[総売上](/metrics/revenue.md)‸は');
  assert.equal(did(linkTo, '‸', '売上[税抜]', '/a.md'), '[売上(税抜)](/a.md)‸');
});

test('a link chosen again changes where it goes and keeps its words', () => {
  assert.equal(did(linkTo, '[総売‸上](/a.md)は', '売上', '/b.md'), '[総売上](/b.md)‸は');
  assert.equal(did(linkTo, '![図‸](a.png)', '売上', '/b.md'), '![図](a.png)[売上](/b.md)‸');
});

test('a concept is a target the server reads back as its id', () => {
  assert.equal(linkTarget('metrics/revenue'), '/metrics/revenue.md');
  assert.equal(linkTarget('指標/売上 (税抜)'), '/指標/売上%20%28税抜%29.md');
  assert.equal(linkTarget('a/100%'), '/a/100%25.md');
});

test('an empty first line is a line like any other', () => {
  assert.equal(did(heading, '‸\n売上'), '# ‸\n売上');
  assert.equal(did(bullets, '‸\n'), '- ‸\n');
});

test('an address is one only when it is whole and on the web', () => {
  assert.equal(webTarget('https://example.com/a_(b)?q=売上'), 'https://example.com/a_%28b%29?q=売上');
  for (const typed of ['売上', 'https://', 'https://example.com/a b', 'javascript:alert(1)', 'example.com']) assert.equal(webTarget(typed), '');
});

test('words in a line are made code, and made plain again', () => {
  assert.equal(did(code, '列は ‹order_id› です'), '列は `‹order_id›` です');
  assert.equal(did(code, '列は `‹order_id›` です'), '列は ‹order_id› です');
  assert.equal(did(code, '列は `order_‸id` です'), '列は order_‸id です');
  assert.equal(did(code, '列は‹ order_id ›です'), '列は `‹order_id›` です');
  assert.equal(did(code, '- ‹order_id›'), '- `‹order_id›`');
  assert.equal(did(code, '列は‸'), '列は`‹コード›`');
});

test('code keeps the bold, the links and the cells it is put in', () => {
  assert.equal(did(code, '**‹order_id›**'), '**`‹order_id›`**');
  assert.equal(did(code, 'a ‹b **c›d**'), 'a `‹b c›`**d**');
  assert.equal(did(code, '[‹売上›](/a.md)'), '[`‹売上›`](/a.md)');
  assert.equal(did(code, '‹見る [売上](/a.md)›'), '`‹見る` [`売上›`](/a.md)');
  assert.equal(did(code, '| ‹a | b› |'), '| `‹a` | `b›` |');
  assert.equal(did(code, '‹a `b` c›'), '`‹a b c›`');
});

test('lines, or an empty one, are made a block of code, and made plain again', () => {
  assert.equal(did(code, '前\n‹SELECT 1\nFROM t›\n後'), '前\n```\n‹SELECT 1\nFROM t›\n```\n後');
  assert.equal(did(code, '前\n\n‸\n後'), '前\n\n```\n‸\n```\n後');
  assert.equal(did(code, '前\n```sql\n‹SELECT 1\nFROM t›\n```\n後'), '前\n‹SELECT 1\nFROM t›\n後');
  assert.equal(did(code, '前\n```sql\nSELECT‸ 1\n```\n後'), '前\nSELECT‸ 1\n後');
  assert.equal(did(code, '前\n‹```\nSELECT 1\n```›\n後'), '前\n‹SELECT 1›\n後');
});

test('what code has no words for is left alone', () => {
  assert.equal(code('|---|---|', 0, 9), null);
  assert.equal(code('a   b', 1, 3), null);
});
