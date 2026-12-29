// An answer that arrives as events, however the network cuts it up.

import { test } from 'node:test';
import assert from 'node:assert/strict';

import { lastEvent } from '../static/js/events.js';

const event = (name, data) => `event: ${name}\ndata: ${JSON.stringify(data)}\n\n`;
const body = (text, size) => new ReadableStream({
  start(c) {
    const bytes = new TextEncoder().encode(text);
    for (let i = 0; i < bytes.length; i += size) c.enqueue(bytes.slice(i, i + size));
    c.close();
  },
});

test('each step is handed over and the answer returned, at any chunk size', async () => {
  const text = event('search', { query: '売上\n\n前年' }) + event('read', { id: 'metrics/revenue' }) + event('answer', { text: '答え' });
  for (const size of [1, 7, 10000]) {
    const seen = [];
    const ans = await lastEvent(body(text, size), (name, data) => seen.push([name, data]));
    assert.deepEqual(ans, { text: '答え' });
    assert.deepEqual(seen, [['search', { query: '売上\n\n前年' }], ['read', { id: 'metrics/revenue' }]]);
  }
});

test('an error event throws with its code', async () => {
  await assert.rejects(lastEvent(body(event('error', { error: 'internal error', code: 'internal' }), 9), () => {}),
    { message: 'internal error', code: 'internal' });
});

test('a stream cut off before its answer is not an answer', async () => {
  await assert.rejects(lastEvent(body(event('read', { id: 'a' }) + 'event: answer\ndata: {', 9), () => {}), { code: 'unreachable' });
});
