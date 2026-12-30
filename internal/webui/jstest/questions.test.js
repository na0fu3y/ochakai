// The questions a draft asks, taken out of its body and out of the
// document a verification stands on.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { questionsIn, withoutQuestions } from '../static/js/questions.js';

const BODY = `明細とセッションを結ぶ。

## 決めてほしいこと

- **差が 10 分以内なら、同じ買い物とみなしてよいですか。**
  10 分は、エージェントが置いた幅です。

  2 分に狭めると 6 件に 1 件が落ちます。
- 取り消しは除いてよいですか。

## 注意

- 期間で切ると取りこぼす。`;

test('each item is a question, and the rest of it is why it is asked', () => {
  const { questions, note, rest } = questionsIn(BODY);
  assert.deepEqual(questions, [
    { ask: '差が 10 分以内なら、同じ買い物とみなしてよいですか。', why: '10 分は、エージェントが置いた幅です。\n\n2 分に狭めると 6 件に 1 件が落ちます。' },
    { ask: '取り消しは除いてよいですか。', why: '' },
  ]);
  assert.equal(note, '');
  assert.equal(rest, '明細とセッションを結ぶ。\n\n## 注意\n\n- 期間で切ると取りこぼす。');
});

test('a body without the section comes back as it was', () => {
  for (const body of ['', '本文\n\n## 注意\n\n- a\n', '決めてほしいこと\n\n- a', '## 決めてほしいことの一覧\n\n- a']) {
    assert.deepEqual(questionsIn(body), { questions: [], note: '', rest: body });
    assert.equal(withoutQuestions(body), body);
  }
});

test('the section in prose is a section like any other', () => {
  const body = '## 決めてほしいこと\n\nまだありません。';
  assert.equal(questionsIn(body).rest, body);
});

test('what the section says outside its list is not dropped in silence', () => {
  const { questions, note } = questionsIn('## 決めてほしいこと\n\n売上の数え方です。\n\n- **a**\n  b\n\n締め切りは月末です。\n');
  assert.deepEqual(questions, [{ ask: 'a', why: 'b' }]);
  assert.equal(note, '売上の数え方です。\n\n\n締め切りは月末です。'.replace('\n\n\n', '\n\n'));
});

test('a heading inside a fence neither starts nor ends the section', () => {
  for (const f of ['```', '~~~~']) {
    const fenced = `${f}\n## 決めてほしいこと\n\n- a\n${f}`;
    assert.equal(questionsIn(fenced).questions.length, 0);
    const { questions, rest } = questionsIn(`## 決めてほしいこと\n\n- a\n\n  ${f}\n  # comment\n  ${f}\n- b\n\n# 次`);
    assert.deepEqual(questions.map(q => q.ask), ['a', 'b']);
    assert.equal(rest, '# 次');
  }
});

test('a deeper heading stays in the section, and a list inside an item in the item', () => {
  const { questions, rest } = questionsIn('# 決めてほしいこと #\n\n1. a\n   - x\n   - y\n\n### b\n');
  assert.deepEqual(questions, [{ ask: 'a', why: '- x\n- y' }]);
  assert.equal(rest, '');
});

test('the document keeps its frontmatter, and CRLF is read', () => {
  const front = '---\ntype: Insight\ndescription: "## 決めてほしいこと"\n---\n';
  assert.equal(withoutQuestions(`${front}\n${BODY}\n`),
    `${front}\n明細とセッションを結ぶ。\n\n## 注意\n\n- 期間で切ると取りこぼす。\n`);
  assert.equal(withoutQuestions(`${front}\n## 決めてほしいこと\n\n- a\n`), `${front}\n`);
  const { questions } = questionsIn(BODY.replaceAll('\n', '\r\n'));
  assert.equal(questions.length, 2);
  assert.equal(questions[1].ask, '取り消しは除いてよいですか。');
});
