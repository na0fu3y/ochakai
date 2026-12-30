// The conversations the agent's page lists beside the one going on, put
// back together from the turns the server keeps (design doc 0144). A
// turn says who asked, the first question of its conversation and the
// message it answered, but not which conversation it belongs to: that is
// read from the order the turns came in.

import { parseActorText } from './format.js';

// The producer this deployment's own agent signs its turns with. A turn
// some other agent kept was not a conversation on this page.
const OWN = 'ochakai/';

// conversations folds turns, newest first as the API lists them, into
// conversations, the one spoken in last first: {asked, by, at, turns},
// with the turns in the order they were asked. A turn that answered the
// first question starts one, and every later turn of the same person
// under the same question goes to the last one started. A conversation
// whose first turns are on a page not loaded yet starts where it can, and
// is whole once that page is in.
export function conversations(turns) {
  const out = [], going = new Map();
  for (const t of [...turns].reverse()) {
    if (!(t.producer || '').startsWith(OWN)) continue;
    const key = JSON.stringify([t.by, t.asked]);
    let c = going.get(key);
    if (!c || t.latest === t.asked) {
      c = { asked: t.asked, by: t.by, turns: [] };
      going.set(key, c);
      out.push(c);
    }
    c.turns.push(t);
    c.at = t.at;
  }
  return out.sort((a, b) => Date.parse(b.at) - Date.parse(a.at));
}

// dayOf is the heading a conversation stands under. Turns are kept for
// 180 days, so a month and a day name one day without the year.
export function dayOf(at, now = new Date()) {
  const d = new Date(at);
  const days = Math.round((midnight(now) - midnight(d)) / 86400000);
  if (days <= 0) return '今日';
  if (days === 1) return '昨日';
  return `${d.getMonth() + 1} 月 ${d.getDate()} 日`;
}

function midnight(d) {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate());
}

// askerName is a turn's `by` as a person reads it.
export function askerName(by) {
  const a = parseActorText(by);
  return a ? (a.kind === 'human' ? a.name : `${a.kind}:${a.name}`) : '';
}
