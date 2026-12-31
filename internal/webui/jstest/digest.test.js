// What the page sends of a conversation too long for one call.

import { test } from 'node:test';
import assert from 'node:assert/strict';

import { ASK, digestAt, MAX_TURNS, outbound } from '../static/js/digest.js';
import { fold, MAX_CONVERSATION_BYTES } from '../static/js/sql.js';

const bytes = msgs => new TextEncoder().encode(msgs.map(m => m.text).join('')).length;
// n messages, the person's and the agent's in turn, ending with the person's.
const talk = (n, text = i => `m${i}`) => Array.from({ length: n }, (_, i) => ({ role: i % 2 ? 'agent' : 'user', text: text(i) }));

test('a conversation that fits is sent as it is', () => {
  const turns = talk(39);
  assert.equal(digestAt(turns), -1);
  assert.deepEqual(outbound(turns).map(m => m.text), turns.map(t => t.text));
});

test('a proposal travels in the agent\'s own message', () => {
  const [, m] = outbound([{ role: 'user', text: 'q' }, { role: 'agent', text: 'a', sql: { query: 'SELECT 1' } }]);
  assert.equal(m.text, 'a\n\n```sql\nSELECT 1\n```');
});

test('past the count, the older part becomes a summary and the newest messages stay', () => {
  const turns = talk(41);
  const at = digestAt(turns);
  assert.equal(turns[at].role, 'agent');
  assert.ok(turns.length - 1 - at >= 6);
  turns[at].digest = 'まとめ';
  const sent = outbound(turns);
  assert.equal(sent[0].text, 'm0');
  assert.match(sent[1].text, /まとめ$/);
  assert.equal(sent[1].role, 'agent');
  assert.deepEqual(sent.slice(2).map(m => m.text), turns.slice(at + 1).map(t => t.text));
  assert.equal(digestAt(turns), -1);
});

test('a second summary starts from the first and never sends more than the server takes', () => {
  const turns = talk(1);
  let summaries = 0;
  for (let i = 1; i < 300; i += 2) {
    const at = digestAt(turns);
    if (at >= 0) {
      const ask = [...outbound(turns.slice(0, at + 1)), { role: 'user', text: ASK }];
      assert.ok(ask.length <= MAX_TURNS && bytes(ask) <= MAX_CONVERSATION_BYTES);
      turns[at].digest = `まとめ ${++summaries}`;
    }
    const sent = outbound(turns);
    assert.ok(sent.length <= MAX_TURNS, `${sent.length} messages`);
    if (summaries) assert.match(sent[1].text, new RegExp(`まとめ ${summaries}$`));
    turns.push({ role: 'agent', text: `m${i}` }, { role: 'user', text: `m${i + 1}` });
  }
  assert.ok(summaries > 1);
});

test('long text is shortened before the count is reached', () => {
  const turns = talk(21, i => (i % 2 ? 'あ'.repeat(1000) : 'q')).map((t, i) => (i % 2 ? { ...t, text: t.text.repeat(2) } : t));
  const at = digestAt(turns);
  assert.ok(at > 0);
  turns[at].digest = 'まとめ';
  assert.ok(bytes(fold(outbound(turns))) <= MAX_CONVERSATION_BYTES);
});

test('a query\'s old results are folded before anything is summarised', () => {
  const turns = talk(9, () => 'q');
  turns[2] = { role: 'user', text: `実行 SQL\n\n結果(全 1 行):\n\n${'x'.repeat(40 << 10)}`, sqlResult: true };
  turns[4] = { role: 'user', text: `実行 SQL\n\n結果(全 1 行):\n\n${'y'.repeat(20 << 10)}`, sqlResult: true };
  assert.equal(digestAt(turns), -1);
});

test('one message no summary can make room for is left to the server', () => {
  assert.equal(digestAt([{ role: 'user', text: 'x'.repeat(80 << 10) }]), -1);
  assert.equal(digestAt([...talk(6), { role: 'user', text: 'x'.repeat(80 << 10) }]), -1);
});

test('a command called in the summarised part goes on calling its Skill', () => {
  const turns = talk(41);
  turns[2].text = '/old 1';
  turns[4].text = '/monthly 9月';
  const at = digestAt(turns);
  turns[at].digest = 'まとめ';
  const sent = outbound(turns);
  assert.equal(sent[2].text, '/monthly 9月');
  assert.deepEqual(sent.slice(0, 4).map(m => m.role), ['user', 'agent', 'user', 'agent']);
  assert.ok(!sent.some(m => m.text === '/old 1'));
});

test('a conversation far too long for one summary is summarised a stretch at a time', () => {
  for (const turns of [talk(121), talk(61, i => (i % 2 ? 'あ'.repeat(2000) : 'q'))]) {
    let rounds = 0;
    for (let at; (at = digestAt(turns)) >= 0; rounds++) {
      assert.equal(turns[at].digest, undefined, 'each summary reaches further than the last');
      const ask = [...outbound(turns.slice(0, at + 1)), { role: 'user', text: ASK }];
      assert.ok(ask.length <= MAX_TURNS && bytes(ask) <= MAX_CONVERSATION_BYTES);
      turns[at].digest = 'まとめ';
    }
    assert.ok(rounds > 1);
    const sent = outbound(turns);
    assert.ok(sent.length <= MAX_TURNS && bytes(sent) <= MAX_CONVERSATION_BYTES);
  }
});
