// Whether a concept is safe to use, as one sentence and what to do about
// it. The page's head reads this and nothing else, so that a reader is
// told once: the tier, a deadline that passed and a failure somebody
// reported used to be three boxes that could each be read alone.
//
// It returns text and names, never markup: the caller escapes and draws.
// The mark beside the sentence is the caller's too, and it is always the
// tier the server gave — a failure reported against a concept a person
// confirmed changes the sentence, not the stamp (docs/surface.md, P1).

import { actorStr, editedSinceVerified, fmtDate, fmtDateTime, isVerified, lastVerification, trustOf } from './format.js';

// successorOf is the concept a deprecated one names as its replacement
// (OKF SPEC §5.4), as the server resolved the path, or ''.
export function successorOf(entry) {
  if (entry.status !== 'deprecated') return '';
  return (entry.links || []).find(l => l.text === 'superseded_by')?.target || '';
}

// Every condition that holds, the one a reader has to act on first:
//   lead   the sentence, when it comes first
//   rest   what is said after it then
//   short  the sentence, when another came first
//   acts   what answers it; the first is what the page is waiting for
//          when `ask` is set
function conditions(entry, observed, failed, now) {
  const out = [];
  if (entry.status === 'deprecated') {
    out.push({
      tone: 'old', lead: '非推奨です。',
      rest: `このナレッジは使わないでください。${entry.status_note || ''}`, acts: successorOf(entry) ? ['successor'] : [],
    });
  }
  if (failed.length) {
    const [r] = failed;
    const more = failed.length > 1 ? `(ほか ${failed.length - 1} 件)` : '';
    out.push({
      tone: 'failed', lead: '合わなかったという報告があります。',
      rest: `${actorStr(r.by)}、${fmtDate(r.at)}${more}。「${r.note}」`,
      short: `合わなかったという報告があります(${failed.length} 件)。`, acts: ['edit', 'reports'], ask: true,
    });
  }
  // A passed stale_after is a prompt to check again, never a claim that
  // the concept is wrong (OKF SPEC §5.5). Date.parse reads both spellings
  // the key takes (design doc 0133), a bare date as the UTC midnight that
  // opens it, which is what the server compares too. "malformed" is what
  // the server reads a value that is not an instant as.
  if (entry.stale_after === 'malformed') {
    out.push({
      tone: 'due', lead: '確認期限を日時として読み取れません。',
      rest: '期限切れとして扱っています。編集画面で確認期限を直してください。',
      short: '確認期限を日時として読み取れません。', acts: ['edit'], ask: true,
    });
  } else if (entry.stale_after && Date.parse(entry.stale_after) <= now) {
    const day = String(entry.stale_after).slice(0, 10);
    out.push({
      tone: 'due', lead: `確認期限の ${day} を過ぎています。`,
      rest: '内容がいまも正しいか確かめて、編集画面で確認期限を更新してください。',
      short: `確認期限の ${day} を過ぎています。`, acts: ['edit'], ask: true,
    });
  }
  out.push(confirmation(entry, observed));
  return out;
}

// Who stands behind the text on the page. Exactly one of these holds.
function confirmation(entry, observed) {
  const o = observed || {};
  const tier = trustOf(entry);
  const said = v => `${actorStr(v.by)} が ${fmtDate(v.at)} に`;
  if (isVerified(entry)) {
    // The newest of the kind the tier stands on: a job may have confirmed
    // again since the person did.
    const kind = { 'human-reviewed': 'human', 'machine-confirmed': 'process' }[tier] || '';
    const v = lastVerification(o, kind) || lastVerification(o);
    const n = (o.verified || []).length;
    const times = n > 1 ? `(計 ${n} 回)` : '';
    if (tier === 'machine-confirmed') {
      const lead = v ? `${said(v)}自動で確認${times}。` : '自動で確認されています。';
      return { tone: tier, confirms: true, lead, rest: '人はまだ検証していません。', short: lead, acts: ['verify'], ask: false };
    }
    const lead = v ? `${said(v)}検証${times}。` : '検証の記録があります。';
    return { tone: tier, confirms: true, lead, rest: 'そのあと内容は変わっていません。', short: lead, acts: [] };
  }
  const changed = editedSinceVerified(o);
  if (changed) {
    const by = actorStr((o.generated || {}).by);
    return {
      tone: 'edited', lead: '検証のあとに内容が変わりました。',
      rest: `${said(lastVerification(o))}検証、${by ? by + ' が ' : ''}${fmtDateTime(changed)} に更新。`,
      short: '検証のあとに内容が変わりました。', acts: ['verify', 'history'], ask: true,
    };
  }
  const by = actorStr(o.created_by);
  return {
    tone: 'unverified', lead: 'まだ誰も検証していません。',
    rest: by ? `${by} が ${fmtDate(entry.created_at)} に作成。` : '',
    short: 'まだ誰も検証していません。', acts: ['verify', 'reject'], ask: true,
  };
}

// standingOf is what the head of the page says. `failed` is the failures
// reported since the last verification (reports.js, failedSince), which
// arrive after the page does.
export function standingOf(entry, observed, { failed = [], now = Date.now() } = {}) {
  const [first, ...others] = conditions(entry, observed, failed, now);
  // What a writer said about the status belongs to the page whatever the
  // status is; on a deprecated concept it is already the sentence.
  const note = entry.status_note && entry.status !== 'deprecated' ? entry.status_note : '';
  return {
    tone: first.tone, lead: first.lead, confirms: !!first.confirms,
    rest: [first.rest, ...others.map(c => c.short), note].filter(Boolean).join(''),
    acts: first.acts, ask: !!first.ask,
  };
}

// goneStanding is the same for a concept that is not there, out of the
// newest revision its history holds.
export function goneStanding(rev) {
  const rejected = rev.change === 'reject';
  return {
    tone: 'gone', confirms: false, acts: [], ask: false,
    lead: `${actorStr(rev.changed_by)} が ${fmtDate(rev.changed_at)} に${rejected ? '却下' : '削除'}しました。`,
    rest: rev.note ? `理由: ${rev.note}` : '',
  };
}
