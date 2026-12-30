// Pure functions from stored values to what a reader sees: dates, ages,
// sizes, actors, and the hashes and paths an id turns into. Nothing here
// touches the network, and only crumbTrail touches the DOM's escaping —
// which is what makes this the half of the page a test can hold.

import { esc } from './escape.js';

export function fmtDate(s) {
  if (!s) return '';
  const d = new Date(s);
  return isNaN(d) ? s : d.toLocaleDateString(undefined, { year: 'numeric', month: 'short', day: 'numeric' });
}
// The same instant with its clock time. Provenance is drawn by the day,
// which is the right grain for a line a reader skims — but two events
// inside one day then print as one date, and the pair the trust chip
// hangs on (confirmed, then changed) is exactly a pair that can land
// minutes apart. Where the order is the point, the order is shown.
export function fmtDateTime(s) {
  if (!s) return '';
  const d = new Date(s);
  return isNaN(d) ? s : d.toLocaleString(undefined,
    { year: 'numeric', month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' });
}
// The clock time alone, for a row under a heading that has the day.
export function fmtTime(s) {
  const d = new Date(s || NaN);
  return isNaN(d) ? '' : d.toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit' });
}
// The delegating caller is part of the name, never dropped: an entry
// written by a person through an embedded application must not read like
// one they wrote themselves (design doc 0027). This is the curation
// surface, so it is where the distinction has to be visible.
// The producer is shown for the same reason and with the same care: it is
// what the caller said it was running, so a reviewer deciding whether to
// trust a draft can see that a model wrote it — and which build (design
// doc 0052).
export function actorStr(a) {
  if (!a || !a.name) return '';
  const notes = [a.via ? a.via + ' 経由' : '', a.producer ? a.producer + ' 使用' : ''].filter(Boolean);
  // A person is their name; anything else is spelled the way the ledger
  // records it, `process:<name>`, which says it is not a person without a
  // picture to say it — the 👤 and 🤖 that did were the last emoji in a
  // line every concept page draws.
  return (a.kind === 'human' ? '' : 'process:') + a.name +
    (notes.length ? '(' + notes.join('・') + ')' : '');
}
// Who made what the page shows and who last changed it, as rows for the
// record beside the document: {label, who, at}. The verification is not
// among them, because the line under the title already says it.
//
// The 更新 date is generated.at — when the content last meaningfully
// changed (OKF SPEC §5.2) — rather than updated_at, which moves for a
// write that only reformatted the document; drawing generated.by beside
// updated_at named a date generated never claimed (design doc 0064 fixed
// the same mismatch in the JSON).
export function provenanceRows(entry, observed) {
  const o = observed || {};
  const gen = o.generated || {};
  const changedAt = gen.at || entry.updated_at;
  return [
    { label: '作成', who: actorStr(o.created_by), at: entry.created_at },
    changedAt && changedAt !== entry.created_at
      ? { label: '更新', who: actorStr(gen.by), at: changedAt }
      : null,
  ].filter(Boolean);
}
// An actor as a *document* spells one, which is not the shape a read
// hands back. OKF writes `<kind>:<name>` (SPEC §7), but a hand-written
// bundle usually carries a bare producer string instead — `analysis_agent/
// claude-fable-5` — and a colon inside one of those must not be mistaken
// for a kind. Only the kinds ochakai names are read as kinds; everything
// else is the name entire, and anything that is not a person is
// something running, so the icon follows actorStr's rule rather than a
// second one.
export function parseActorText(s) {
  if (typeof s !== 'string' || !s.trim()) return null;
  const i = s.indexOf(':');
  const kind = i > 0 ? s.slice(0, i) : '';
  if (kind === 'human' || kind === 'process') return { kind, name: s.slice(i + 1) || s };
  return { kind: 'process', name: s };
}
// What an imported document claimed about itself, which the store keeps
// beside the concept as `x-ochakai-received` (design doc 0046 §2.2).
//
// This is a claim and never a ruling: an import rules on nothing, so the
// trust tier above is unmoved by anything here (design doc 0009 §3.2).
// Drawing it is the whole point — the bundle says an agent wrote this
// and a person confirmed it, and until now the only place a reader could
// see that was the raw YAML one tab over.
export function receivedRows(received) {
  const r = received || {};
  const gen = r.generated || {};
  const vs = (Array.isArray(r.verified) ? r.verified : []).filter(v => v && (v.at || v.by));
  const last = vs[vs.length - 1];
  return [
    gen.at || gen.by ? { label: '生成', who: actorStr(parseActorText(gen.by)), at: gen.at } : null,
    last ? { label: '検証', who: actorStr(parseActorText(last.by)), at: last.at, count: vs.length } : null,
  ].filter(Boolean);
}
// The ledgers a read carries beside the document (design doc 0043
// §§3.2-3.3). Verification is plural and stored oldest-first, so the
// newest is the last one — of one kind of actor, where kind names it.
export function lastVerification(observed, kind = '') {
  const vs = ((observed || {}).verified || []).filter(v => !kind || (v.by || {}).kind === kind);
  return vs.length ? vs[vs.length - 1] : null;
}
// A summary answers "who confirmed this" with OKF's tier (SPEC §5.3);
// the ledger itself travels in observed (design docs 0043 §3.5, 0046
// §3.10).
export function trustOf(e) { return e.trust || 'unverified'; }
export function isVerified(e) { return trustOf(e) !== 'unverified'; }
// When the content moved after the newest confirmation, this is the
// instant it moved; otherwise the empty string.
//
// The ledger keeps every confirmation, and a confirmation never claims
// the content stayed put afterwards — what an edit takes away is the
// tier, which stands only on a verification of the current content
// (design doc 0138). So nothing here is a state the server stores: it is
// the two ledgers read side by side, which is the reading the spec
// leaves to the consumer. generated.at is the last *meaningful*
// change, so a write that only reformatted the document does not raise
// it and does not raise this (unlike updated_at, which moves for any
// write at all).
export function editedSinceVerified(observed) {
  const v = lastVerification(observed);
  const at = ((observed || {}).generated || {}).at;
  if (!v || !at) return '';
  const changed = Date.parse(at), confirmed = Date.parse(v.at);
  return !isNaN(changed) && !isNaN(confirmed) && changed > confirmed ? at : '';
}

// What a failed call means to the person who made it, and what to do
// next. The server's own sentence is English and written for whoever is
// calling the API, so it comes last, as the detail to pass on to an
// operator — never as the message. Decided on the code, like everything
// else that reads a refusal (api.js), with the status behind it for the
// answers a proxy in front of the server gives without one.
const CAUSES = {
  unreachable: 'サーバーに接続できません。ネットワーク接続を確認して、もう一度お試しください。',
  forbidden: '権限がありません。必要な場合は、管理者に権限の付与を依頼してください。',
  read_only: '読み取り専用のため、変更できません。',
  invalid: '入力内容に誤りがあります。',
  not_found: '移動または削除された可能性があります。',
  already_exists: '同じパスがすでに使われています。',
  precondition_failed: '他のユーザーが先に更新しました。ページを再読み込みして、もう一度操作してください。',
  too_large: 'サイズの上限を超えています。',
};
export function causeOf(e) {
  const cause = CAUSES[e.code]
    || (e.status === 401 ? 'ログインの有効期限が切れた可能性があります。ページを再読み込みしてください。'
      : e.status === 403 ? CAUSES.forbidden
        : e.status >= 500 ? 'サーバーでエラーが発生しました。しばらくしてから、もう一度お試しください。'
          : '');
  // An error with neither is one the page raised itself, or BigQuery's:
  // its message is the reason.
  if (!cause && !e.status) return e.message;
  return cause + (e.message ? `(詳細: ${e.message})` : '');
}
export const failed = (what, e) => `${what}。${causeOf(e)}`;

// Whole days since an ISO timestamp (null for unparseable input).
export function daysSince(s) {
  if (!s) return null;
  const d = new Date(s);
  return isNaN(d) ? null : Math.floor((Date.now() - d.getTime()) / 86400000);
}
export function fmtAge(days) {
  if (days === null) return '';
  if (days <= 0) return '今日';
  if (days === 1) return '昨日';
  return days + ' 日前';
}
export function fmtSize(n) {
  if (!n && n !== 0) return '';
  if (n < 1024) return n + ' B';
  if (n < 1024 * 1024) return (n / 1024).toFixed(0) + ' KB';
  return (n / (1024 * 1024)).toFixed(1) + ' MB';
}
// URL path for an entry; the id is a path and its slashes stay real
// separators (design doc 0016).
export function idPath(id) {
  return String(id).split('/').map(encodeURIComponent).join('/');
}
export const entryHash = e => '#/k/' + idPath(e.id);
// A link to one section of one concept. A bare "#anchor" cannot do this
// job: the page routes on the hash, so an address holding only an anchor
// has lost the concept it was an anchor within — reloading it lands on
// the home page. The heading rides in the route instead, as a query
// suffix an anchor can never contain (headingAnchor drops `#%?`), which
// is what makes the split below unambiguous.
export const headingHash = (id, anchor) => '#/k/' + idPath(id) + '?h=' + encodeURIComponent(anchor);
// The inverse, run on the still-encoded path so that a `?h=` a writer
// put inside a segment survives as text: the route's own separator is
// the first one, and the id is decoded segment by segment after the cut.
export function parseKPath(raw) {
  const s = String(raw ?? '');
  const at = s.indexOf('?h=');
  const idPart = at === -1 ? s : s.slice(0, at);
  const heading = at === -1 ? '' : dec(s.slice(at + 3));
  return { id: idPart.split('/').map(dec).join('/'), heading };
}
// A half-typed or truncated address — "%zz", or a "%E3%81" a chat client
// cut in two — is a bad address, not an exception. Throwing out of the
// router leaves the page showing the concept the reader was on while the
// bar names another one; the raw text finds nothing, which says what
// happened.
function dec(s) {
  try {
    return decodeURIComponent(s);
  } catch {
    return s;
  }
}
// API path for a concept: it lives in the bundle at its id plus `.md`,
// which is the only address it has (design doc 0046 §3.5).
export const conceptURL = id => '/api/v1/bundle/' + idPath(id) + '.md';
// Display name: the title when set, else the id's last segment — with
// title optional, the filename usually is the name (design doc 0022).
export const displayTitle = e => e.title || String(e.id).split('/').pop();

// URL for a directory's index page; accepts "a/b" or "a/b/".
export const dirHash = p => '#/dir/' + idPath(String(p).replace(/\/+$/, ''));

// The other two pages a directory has: what happened in it, and who may
// do what there. With no directory, the whole base's.
const underDir = (page, p) => {
  const clean = String(p || '').replace(/^\/+|\/+$/g, '');
  return clean ? `#/${page}/in/${idPath(clean)}` : `#/${page}`;
};
export const logHash = p => underDir('log', p);
export const accessHash = p => underDir('access', p);
// One concept's history: its directory's, narrowed to it.
export const conceptLogHash = id => '#/log/of/' + idPath(id);

// crumbTrail renders where a page is: the whole base, each directory on
// the way as a link to its page, and the page itself as text. The
// separators are app.css's, so a crumb's text is its name alone.
export function crumbTrail(dirs, leaf) {
  let prefix = '', out = '<a href="#/">ナレッジ全体</a>';
  for (const d of dirs) {
    prefix += d + '/';
    out += `<a href="${dirHash(prefix)}">${esc(d)}</a>`;
  }
  return leaf === undefined ? out : `${out}<span aria-current="page">${esc(leaf)}</span>`;
}

// The head of a text file, for the card that lists it. A files tab is
// asked one question — is this worth opening — and a tile reading "TXT"
// answers none of it; the first lines do.
//
// Two bounds, whichever comes first. The lines are what a reader scans;
// the characters are for the file that has no lines, a minified JSON or
// a single-line CSV, which would otherwise put its whole self in one
// text node. A cut says so with an ellipsis rather than ending mid-air.
export const PREVIEW_LINES = 10;
export const PREVIEW_CHARS = 1200;

// How large a text file the page will fetch to show ten lines of. The
// bound exists because the contract has no range request (design doc
// 0107 froze the OKF core), so the head costs the whole file — which is
// the difference from a thumbnail, where every byte is part of the
// picture. Past it the card lists the file without a preview, which is
// what every card did before there were previews.
export const PREVIEW_MAX_BYTES = 256 * 1024;

export function previewHead(text) {
  const s = String(text ?? '').replace(/\r\n?/gu, '\n').replace(/\n+$/u, '');
  if (!s) return '';
  const lines = s.split('\n');
  let head = lines.slice(0, PREVIEW_LINES).join('\n');
  let cut = lines.length > PREVIEW_LINES;
  if (head.length > PREVIEW_CHARS) {
    head = head.slice(0, PREVIEW_CHARS);
    cut = true;
  }
  return cut ? head + '\n…' : head;
}

// A search snippet is a window cut from the document's markdown, so it
// arrives mid-syntax: link brackets, ** around a phrase, a fence and its
// language, a table's pipes, a heading's #. Drawn as text, those read as
// the page showing its own source. The marks come off and the words stay;
// the result is still escaped where it is drawn.
export function plainSnippet(s) {
  return String(s || '')
    .replace(/!?\[([^\]]*)\]\([^)]*\)/g, '$1')
    .replace(/```[\w-]*/g, ' ')
    .replace(/`([^`]*)`/g, '$1')
    .replace(/`/g, '')
    .replace(/(\*\*|__)(.*?)\1/g, '$2')
    .replace(/(^|\s)#{1,6}\s+/g, '$1')
    .replace(/\s*\|\s*/g, ' ')
    .replace(/\s{2,}/g, ' ')
    .trim();
}
