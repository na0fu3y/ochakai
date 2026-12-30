// A ruling waits ten seconds before it is sent, and can be taken back
// until it is. The page used to ask before every one; a question answered
// the same way each time stops being read, and it stood between a curator
// and the next draft. Nothing is recorded while it waits, so taking it
// back leaves no trace, and nothing on the page says 検証済み before the
// server has.
//
// One at a time: the next ruling sends the one before it.

import { $ } from './dom.js';
import { pressed } from './keys.js';

export const HOLD_MS = 10000;

let held = null;
const sending = new Map(); // id → { done, alone }

// isHeld is true until the server has answered, so a page leaves the
// concept out of what is still waiting for a person.
export const isHeld = id => held?.id === id || sending.has(id);

// hold takes {id, text, send, alone, sent, undone, failed}. send does the
// writing and is given {keepalive}; alone says it is one request, which a
// browser finishes for a page that is going away. Of two, the second
// would never be asked for.
export function hold(ruling) {
  flush();
  held = { ...ruling, timer: setTimeout(flush, HOLD_MS) };
  show(ruling.text);
}

export function flush(opts = {}) {
  if (!held) return Promise.resolve();
  const r = held;
  clearTimeout(r.timer);
  held = null;
  show('');
  const done = r.send({ keepalive: opts.keepalive === true }).then(
    v => { sending.delete(r.id); r.sent?.(v); },
    e => { sending.delete(r.id); r.failed?.(e); });
  sending.set(r.id, { done, alone: r.alone });
  return done;
}

// settled answers once nothing is on its way for the concept: what an
// editor waits for before it reads the document it will write back.
export async function settled(id) {
  if (held?.id === id) flush();
  await sending.get(id)?.done;
}

export function undo() {
  if (!held) return;
  const r = held;
  clearTimeout(r.timer);
  held = null;
  show('');
  r.undone?.();
}

function show(text) {
  $('#held').classList.toggle('show', !!text);
  $('#held-text').textContent = text;
  $('#held-undo').hidden = !text;
}

const lost = () => (held && !held.alone) || [...sending.values()].some(s => !s.alone);

export function initHeld() {
  $('#held-undo').addEventListener('click', undo);
  document.addEventListener('keydown', e => {
    if (held && !e.repeat && pressed(e) === 'z') { e.preventDefault(); undo(); }
  });
  window.addEventListener('beforeunload', e => { if (lost()) e.preventDefault(); });
  window.addEventListener('pagehide', () => { if (held?.alone) flush({ keepalive: true }); });
}
