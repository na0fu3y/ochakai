// The number beside 確認 is the number of rows its list has. A concept
// waiting for two reasons is one row, so the depths of the four queues
// do not add up to it.

import assert from 'node:assert/strict';
import { test } from 'node:test';

globalThis.location = { protocol: 'http:', origin: 'http://ui.test' };
const els = new Map();
globalThis.document = {
  querySelector: sel => {
    if (!els.has(sel)) els.set(sel, { textContent: '', title: '', hidden: false });
    return els.get(sel);
  },
  querySelectorAll: () => [], addEventListener() {}, body: { classList: { toggle() {} } },
};

let queues;
globalThis.fetch = async () => new Response(JSON.stringify({ queues }), { status: 200 });

const { refreshQueues } = await import('../static/js/queues.js');

test('a concept in two queues is counted once', async () => {
  queues = { drafts: 5, failed: 1, stale_after: 1, edited: 0, concepts: 6 };
  await refreshQueues();
  assert.equal(els.get('#nav-waiting').textContent, 6);
  assert.equal(els.get('#open-waiting').textContent, 6);
  assert.match(els.get('#sections [data-route="review"]').title, /未処理 6 件/);
});

// `ochakai ui` can stand in front of an older server.
test('a server that does not count concepts still gets a number', async () => {
  queues = { drafts: 5, failed: 1, stale_after: 1, edited: 0 };
  await refreshQueues();
  assert.equal(els.get('#nav-waiting').textContent, 7);
});

test('nothing waiting hides the number', async () => {
  queues = { drafts: 0, failed: 0, stale_after: 0, edited: 0, concepts: 0 };
  await refreshQueues();
  assert.equal(els.get('#nav-waiting').hidden, true);
  assert.equal(els.get('#sections [data-route="review"]').title, '確認');
});
