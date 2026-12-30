// The ten seconds a ruling can be taken back in. What matters is what
// never happens: a ruling sent that was undone, or one lost because
// another came after it.

import { test, beforeEach } from 'node:test';
import assert from 'node:assert/strict';

const els = {};
const on = {};
const listen = (type, fn) => { (on[type] ||= []).push(fn); };
globalThis.document = {
  querySelector: s => s.startsWith('dialog') ? null : (els[s] ||= {
    textContent: '', hidden: true, classList: { toggle() {} }, addEventListener() {},
  }),
  addEventListener: listen,
};
globalThis.window = { addEventListener: listen };

const { HOLD_MS, flush, hold, initHeld, isHeld, settled, undo } = await import('../static/js/held.js');
initHeld();

let log;
const ruling = (id, more = {}) => ({
  id, text: `${id} を記録します`, alone: true,
  send: async opts => { log.push(['send', id, opts.keepalive]); },
  sent: () => log.push(['sent', id]), undone: () => log.push(['undone', id]), failed: e => log.push(['failed', id, e.message]),
  ...more,
});
beforeEach(async () => { log = []; undo(); await flush(); log = []; });
const key = (k, more = {}) => {
  const e = { key: k, target: {}, preventDefault() {}, ...more };
  on.keydown.forEach(fn => fn(e));
};

test('a ruling is sent after ten seconds and not before', async t => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  hold(ruling('a'));
  assert.equal(els['#held-undo'].hidden, false);
  t.mock.timers.tick(HOLD_MS - 1);
  assert.deepEqual(log, []);
  t.mock.timers.tick(1);
  assert.equal(isHeld('a'), true); // on its way, not yet answered
  await settled('a');
  assert.deepEqual(log, [['send', 'a', false], ['sent', 'a']]);
  assert.equal(isHeld('a'), false);
  assert.equal(els['#held-undo'].hidden, true);
});

test('one taken back is never sent', t => {
  t.mock.timers.enable({ apis: ['setTimeout'] });
  hold(ruling('a'));
  key('z');
  t.mock.timers.tick(HOLD_MS * 2);
  assert.deepEqual(log, [['undone', 'a']]);
  assert.equal(isHeld('a'), false);
});

test('Z is a letter while somebody is typing', () => {
  hold(ruling('a'));
  key('z', { target: { closest: () => ({}) } });
  key('z', { metaKey: true });
  assert.equal(isHeld('a'), true);
});

test('the next ruling sends the one before it', async () => {
  hold(ruling('a'));
  hold(ruling('b'));
  await settled('a');
  assert.deepEqual(log, [['send', 'a', false], ['sent', 'a']]);
  assert.equal(isHeld('b'), true);
});

test('a ruling the server refuses says so to whoever made it', async () => {
  hold(ruling('a', { send: async () => { throw new Error('no'); } }));
  await flush();
  assert.deepEqual(log, [['failed', 'a', 'no']]);
  assert.equal(isHeld('a'), false);
});

test('leaving sends a ruling that is one request, and asks about one that is two', async () => {
  const leave = () => { let asked = false; on.beforeunload.forEach(fn => fn({ preventDefault() { asked = true; } })); return asked; };
  hold(ruling('a'));
  assert.equal(leave(), false);
  on.pagehide.forEach(fn => fn());
  await settled('a');
  assert.deepEqual(log[0], ['send', 'a', true]);

  log = [];
  hold(ruling('b', { alone: false }));
  assert.equal(leave(), true);
  on.pagehide.forEach(fn => fn());
  assert.deepEqual(log, []);
});
