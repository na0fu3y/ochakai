// The conversations the agent's page lists beside the one going on, put
// back together from the turns the server keeps (decision 0176). One kept
// before a turn named its conversation says only the first question and
// the message it answered: which conversation it belongs to is read from
// the order the turns came in.

import { beforeIn, errorIn, queryIn, withoutRows } from './sql.js';

// The producer this deployment's own agent signs its turns with. A turn
// some other agent kept was not a conversation on this page.
const OWN = 'ochakai/';

// What the page writes for a person who asks why an answer was wrong.
export const DIAGNOSE = 'この回答は誤っています';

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

// begins is whether the first of a conversation's turns is here. asked is
// cut where a question is long.
export const begins = c => c.turns[0].latest.startsWith(c.asked);

// resumed is a conversation as the page holds one it is having, so that it
// goes on from its last answer. A result's rows were not kept: the query
// says so to the agent, and names the job they can be read from. held is
// the same conversation as this page had it, whose exchanges are taken as
// they are: they still have their results.
export function resumed(c, held = []) {
  const out = begins(c) ? [] : [{ role: 'user', text: c.asked }];
  c.turns.forEach((t, i) => {
    const had = held.findIndex(h => h.turn === t.id);
    if (had > 0) { out.push(held[had - 1], held[had]); return; }
    const next = c.turns[i + 1]?.latest || '';
    out.push(message(t), {
      role: 'agent', text: t.answer || '', read: t.read || [], drafts: t.drafts || [], revisions: t.revisions || [],
      sql: t.proposed_sql ? { query: t.proposed_sql } : null, turn: t.id, conversation: t.conversation, at: t.at,
      verdict: t.verdict, note: t.note, diagnosed: next.startsWith(DIAGNOSE),
    });
  });
  return out;
}

function message({ latest, job }) {
  const ran = queryIn(latest);
  if (!ran) return { role: 'user', text: latest };
  const before = beforeIn(latest);
  if (ran.failed) return { role: 'user', text: latest, before, sqlFailed: true, error: errorIn(latest), query: ran.query };
  return { role: 'user', text: withoutRows(latest, job), before, sqlResult: true, rowless: { query: ran.query, job } };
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
