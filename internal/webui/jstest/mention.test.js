// When an @ names a concept, and what is written for one.

import { test } from 'node:test';
import assert from 'node:assert/strict';

import { mentionAt, mentionText, placeMention } from '../static/js/mention.js';

const at = text => mentionAt(text, text.length);

test('an @ is a mention wherever a sentence holds one', () => {
  assert.deepEqual(at('@'), { start: 0, word: '' });
  assert.deepEqual(at('売上は@met'), { start: 3, word: 'met' });
  assert.deepEqual(at('/triage ＠指標/売'), { start: 8, word: '指標/売' });
  assert.deepEqual(at('@a と @b'), { start: 5, word: 'b' });
  assert.deepEqual(mentionAt('@met の定義', 4), { start: 0, word: 'met' });
});

test('an address, a URL and a finished mention are not one being typed', () => {
  for (const text of ['', '売上は?', 'sato@example', 'https://example.com/@sato', '@@project', '@metrics/revenue ', '@metrics/revenue、', '@a\n']) {
    assert.equal(at(text), null, JSON.stringify(text));
  }
});

test('an id the server would cut short is quoted', () => {
  assert.equal(mentionText('metrics/v1.2'), '@metrics/v1.2');
  assert.equal(mentionText('指標/売上'), '@指標/売上');
  assert.equal(mentionText('docs/how we count'), '@"docs/how we count"');
  assert.equal(mentionText('指標/売上(税抜)'), '@"指標/売上(税抜)"');
});

test('picking one replaces the word and nothing else', () => {
  assert.deepEqual(placeMention('比べて @met の定義', 8, 4, 'metrics/revenue'),
    { text: '比べて @metrics/revenue の定義', caret: 21 });
  assert.deepEqual(placeMention('@', 1, 0, 'a'), { text: '@a ', caret: 3 });
});
