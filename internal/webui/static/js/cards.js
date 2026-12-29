// The cards every listing is made of — a concept hit, a directory, a
// file. One implementation each, because search, browse, a directory
// index and the detail page all draw the same three things.

import { BASE } from './api.js';
import { esc } from './escape.js';
import { actorStr, daysSince, dirHash, displayTitle, entryHash, fmtDate, fmtSize, idPath, isVerified, plainSnippet, trustOf } from './format.js';
import { descHTML } from './markdown.js';
import { smallStamp } from './stamp.js';
import { statusClass, typeLabel } from './vocab.js';

// Image files as small previews on a result card. The metadata
// rides along on REST hits; the bytes are separate GETs the browser
// caches (ETag revalidation — repeat renders cost a 304, not a
// re-download).
export function cardThumbs(h) {
  const imgs = (h.files || []).filter(a => (a.media_type || '').startsWith('image/')).slice(0, 4);
  if (!imgs.length) return '';
  const src = a => BASE + '/api/v1/bundle/' + idPath(a.path);
  return `<div class="thumbs">${imgs.map(a =>
    `<img src="${src(a)}" alt="${esc(a.name)}" title="${esc(a.name)}" loading="lazy">`).join('')}</div>`;
}

// The trust tier, on every row and on the detail page alike (P1: what is
// served says its tier). It used to be drawn only once somebody had
// confirmed a concept, on the reasoning that a row of "unverified" is
// noise — and a stable concept nobody confirmed then read exactly like
// one somebody had, beside a bundle's own line saying "検証". Absence
// is not a statement a reader can see.
//
// The words are the tier's own, which a reader also meets in the API and
// the CLI; the stamp beside them (stamp.js) only repeats them.
const TIER_TITLES = {
  'human-reviewed': '人が内容を確認し、検証したナレッジです',
  'machine-confirmed': '確認ジョブが検証したナレッジです。人はまだ確認していません',
  unverified: 'まだ誰も検証していないナレッジです',
};
// If the response has no trust field (an older server's directory
// listing), show nothing rather than defaulting to "unverified".
export function tierMark(h) {
  return tierWord(h, smallStamp(trustOf(h)));
}

// The tier in its word alone, for beside a stamp that is already there.
export function tierWord(h, mark = '') {
  if (!h.trust) return '';
  const t = trustOf(h);
  const known = t === 'human-reviewed' || t === 'machine-confirmed';
  // verified-mark names every confirmed tier, whatever its kind: it is
  // what a check reads to ask "does this page claim a confirmation".
  const cls = isVerified(h) ? `tier ${known ? t : 'other'} verified-mark` : 'tier unverified';
  return `<span class="${cls}" title="${esc(TIER_TITLES[t] || '検証の記録があるナレッジです')}">${mark}${esc(t)}</span>`;
}

// A row: what it is called, what it says, and its tier, in that order for
// a phone and in three columns where there is room (app.css, .card.hit).
// Author, dates and tags stay on the concept's own page. On every row they
// were the same words repeated down the list, until the one thing that
// differed was the hardest to find.
//
// inDir is a row on the directory's own page, under a heading that names
// the type: its path and type are the page's, so the row does not repeat
// them.
export function hitCard(h, { inDir = false } = {}) {
  const sql = h.attrs && h.attrs.sql ? `<pre>${esc(h.attrs.sql)}</pre>` : '';
  return `<article class="card hit" data-href="${entryHash(h)}">
    <div class="hit-name">
      <div class="head">
        <a class="title" href="${entryHash(h)}" title="ochakai://${esc(h.id)}">${esc(displayTitle(h))}</a>
        ${statusWord(h.status)}
        ${staleWord(h)}
      </div>
      ${inDir ? '' : rowMeta(h)}
    </div>
    ${tierCell(h)}
    <div class="hit-text">
      ${h.description ? descHTML(h.description) : ''}
      ${h.snippet ? `<div class="desc snippet">${esc(plainSnippet(h.snippet))}</div>` : ''}
      ${sql}
      ${cardThumbs(h)}
    </div>
  </article>`;
}

// A row for a list read to follow an edge rather than to pick a hit:
// title, state, tier, where, and the description cut to one line. No
// snippet and no SQL — the full row's SQL block, repeated down a list of
// what points at a concept, buried the titles it was listing.
export function linkCard(h) {
  return `<article class="card compact" data-href="${entryHash(h)}">
    <div class="head">
      <a class="title" href="${entryHash(h)}" title="ochakai://${esc(h.id)}">${esc(displayTitle(h))}</a>
      ${statusWord(h.status)}
      ${tierCell(h)}
    </div>
    ${rowMeta(h)}
    ${h.description ? `<div class="desc line">${esc(plainSnippet(h.description))}</div>` : ''}
  </article>`;
}

// What an answer was written from: the stamp first, because whether
// somebody stands behind it is what the reader is asking there, then the
// name, the tier in words, who gave it and when, and the description cut
// to one line. `confirmation` is the verification the tier stands on, so
// its name and its day belong together; verified_at is the newest of any
// kind, which can be a job's after a person's.
export function citedRow(h) {
  return `<li>${smallStamp(trustOf(h)) || '<span></span>'}<div>
      <a class="title" href="${entryHash(h)}" title="ochakai://${esc(h.id)}">${esc(displayTitle(h))}</a>
      ${statusWord(h.status)}
      ${staleWord(h)}
      <span class="meta" title="${esc(TIER_TITLES[trustOf(h)] || '')}">${esc(trustOf(h) + confirmedBy(h))}</span>
    </div>${h.description ? `<div class="desc line">${esc(plainSnippet(h.description))}</div>` : ''}</li>`;
}

// confirmedBy is the rest of the tier's line: 、sato が 2026-12-01に検証.
// Empty where nobody has, and on a server too old to say.
export function confirmedBy(h) {
  const c = h.confirmation;
  return c ? `、${actorStr(c.by)} が ${fmtDate(c.at)}に検証` : '';
}

// The lifecycle beside a title, only when it is not the norm. Words in
// the state's colour rather than a pill: the tier at the row's end is
// the row's one mark, and two pills side by side read as equals.
export function statusWord(status) {
  return status === 'stable' ? ''
    : `<span class="status-word ${statusClass(status)}" title="${esc(status)}">${esc(status)}</span>`;
}

// The same state where a row has no room for the word: the tree and the
// home page's titles.
export function statusDot(status) {
  return status === 'stable' ? ''
    : `<span class="status-dot ${statusClass(status)}" role="img" aria-label="${esc(status)}" title="${esc(status)}"></span>`;
}

// An entry of the home page's dictionary: the stamp and the name, and,
// for a word, what it says in two lines. The stamp's shape says the tier
// here, with the word in its tooltip and for a screen reader: written out
// beside every entry of a table of contents, it is what one reads.
export function wordRow(h, { desc = false } = {}) {
  const tier = trustOf(h);
  return `<li><span class="word-tier" title="${esc(tier)}">${smallStamp(tier)}</span><div>
    <a class="title" href="${entryHash(h)}">${esc(displayTitle(h))}</a><span class="sr-only">${esc(tier)}</span>${statusDot(h.status)}
    ${desc && h.description ? `<div class="desc">${esc(plainSnippet(h.description))}</div>` : ''}</div></li>`;
}

// A passed stale_after, on the row: due for a re-check, not wrong (OKF
// SPEC §5.5). The expired feed listed its rows with nothing to say why
// each was there or how long ago it fell due.
export function staleWord(h) {
  if (!h.stale_after) return '';
  if (h.stale_after === 'malformed') {
    return '<span class="status-word deprecated" title="確認期限が日時として読めません">期限が不正</span>';
  }
  const at = Date.parse(h.stale_after);
  if (Number.isNaN(at) || at > Date.now()) return '';
  const days = daysSince(h.stale_after);
  return `<span class="status-word deprecated" title="確認期限 ${esc(h.stale_after.slice(0, 10))} を過ぎています">${days > 0 ? `期限 ${days} 日超過` : '期限切れ'}</span>`;
}

// The tier in a column of its own at the row's end, so a list is read
// down one edge for it — the icons line up however long the title is.
export function tierCell(h) {
  return `<span class="row-tier">${tierMark(h)}</span>`;
}

// What kind of thing a row is and where it lives, as one quiet line under
// the title: read when two titles are alike, skipped otherwise. It sat at
// the title's right edge, where a long path pushed the type to a
// different place on every row and, on a phone, wrapped apart from it.
export function rowMeta(h) {
  const type = h.type ? `<span class="row-type" title="型: ${esc(h.type)}">${esc(typeLabel(h.type))}</span>` : '';
  return `<div class="row-meta">${type}<span class="row-id mono">${esc(h.id)}</span></div>`;
}

// A directory rendered as a page: the web counterpart of the index.md
// the OKF export writes at every level (progressive disclosure) —
// subdirectories with their entry counts, then the entries at this
// level with title and description. The home page shows the root level
// below its intro, so "/" and "#/dir/<prefix>" read the same way.

export function dirCard(prefix, d) {
  const href = dirHash(prefix + d.name);
  return `<article class="card hit" data-href="${href}">
    <div class="hit-name head">
      <a class="title" href="${href}">${esc(d.name)}</a>
      <span class="count">${d.count} 件</span>
    </div>
    <div class="hit-text">${d.description ? descHTML(d.description) : ''}</div>
  </article>`;
}

// fileCard is one file object sitting in this directory — the third
// thing an index.md lists (design doc 0046 §3.7). It links to the
// object's own address, because that is where the bytes are; a file
// belongs to no entry unless one shows it.
export function fileCard(f) {
  const href = BASE + '/api/v1/bundle/' + idPath(f.path);
  return `<article class="card">
    <div class="head">
      <a class="title mono" href="${href}" target="_blank" rel="noopener">${esc(f.name)}</a>
      <span class="meta">${esc(f.media_type || '')}、${fmtSize(f.size)}</span>
    </div>
  </article>`;
}
