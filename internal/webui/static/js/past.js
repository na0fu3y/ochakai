// The conversations the agent's page lists beside the one going on, put
// back together from the turns the server keeps (decision 0176). One kept
// before a turn named its conversation says only the first question and
// the message it answered: which conversation it belongs to is read from
// the order the turns came in.

// The producer this deployment's own agent signs its turns with. A turn
// some other agent kept was not a conversation on this page.
const OWN = 'ochakai/';

// conversations folds turns, newest first as the API lists them, into
// conversations, the one spoken in last first: {asked, at, turns},
// with the turns in the order they were asked. Of the turns that name no
// conversation, one that answered the first question starts one, and every
// later turn under the same question goes to the last one started. A conversation
// whose first turns are on a page not loaded yet starts where it can, and
// is whole once that page is in.
export function conversations(turns) {
  const out = [], going = new Map();
  for (const t of [...turns].reverse()) {
    if (!(t.producer || '').startsWith(OWN)) continue;
    const key = JSON.stringify([t.conversation || '', t.conversation ? '' : t.asked]);
    let c = going.get(key);
    if (!c || (!t.conversation && t.latest === t.asked)) {
      c = { asked: t.asked, turns: [] };
      going.set(key, c);
      out.push(c);
    }
    c.turns.push(t);
    c.at = t.at;
  }
  return out.sort((a, b) => Date.parse(b.at) - Date.parse(a.at));
}

// dayOf is the heading a conversation stands under, with the year where it
// is not this one.
export function dayOf(at, now = new Date()) {
  const d = new Date(at);
  const days = Math.round((midnight(now) - midnight(d)) / 86400000);
  if (days <= 0) return '今日';
  if (days === 1) return '昨日';
  const day = `${d.getMonth() + 1} 月 ${d.getDate()} 日`;
  return d.getFullYear() === now.getFullYear() ? day : `${d.getFullYear()} 年 ${day}`;
}

function midnight(d) {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate());
}
