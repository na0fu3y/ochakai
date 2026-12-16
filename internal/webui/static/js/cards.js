// The cards every listing is made of — a concept hit, a directory, a
// file. One implementation each, because search, browse, a directory
// index and the detail page all draw the same three things.

import { BASE } from './api.js';
import { esc } from './escape.js';
import { dirHash, displayTitle, entryHash, fmtSize, idPath, isVerified, plainSnippet, trustOf } from './format.js';
import { descHTML } from './markdown.js';
import { statusClass } from './vocab.js';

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
// Three marks, unequal on purpose: a person's confirmation is a filled
// check, a delegated job's is an outline one in another hue (it is read
// as machine-confirmed and never as human-reviewed, 0160), and
// unverified is plain muted words — the default, so it is the quietest.
// The words are the tier's own, which a reader also meets in the API and
// the CLI; the shape and colour only repeat them.
const TIER_TITLES = {
  'human-reviewed': '人が内容を確かめて検証したナレッジです',
  'machine-confirmed': '人が任せた確認ジョブによる検証で、人の確認ではありません',
  unverified: 'まだ誰も検証していないナレッジです',
};
const CHECK_FILLED = '<svg class="tier-ico" viewBox="0 0 16 16" aria-hidden="true"><circle cx="8" cy="8" r="7.5" fill="currentColor"/><path d="M4.6 8.3l2.2 2.2 4.6-4.8" fill="none" stroke="var(--surface)" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/></svg>';
const CHECK_OUTLINE = '<svg class="tier-ico" viewBox="0 0 16 16" aria-hidden="true"><circle cx="8" cy="8" r="6.8" fill="none" stroke="currentColor" stroke-width="1.4"/><path d="M4.9 8.3l2 2 4.2-4.4" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/></svg>';
export function tierMark(h) {
  const t = trustOf(h);
  const known = t === 'human-reviewed' || t === 'machine-confirmed';
  const ico = t === 'human-reviewed' ? CHECK_FILLED : t === 'machine-confirmed' ? CHECK_OUTLINE : '';
  // verified-mark names every confirmed tier, whatever its kind: it is
  // what a check reads to ask "does this page claim a confirmation".
  const cls = isVerified(h) ? `tier ${known ? t : 'other'} verified-mark` : 'tier unverified';
  return `<span class="${cls}" title="${esc(TIER_TITLES[t] || '検証の記録があるナレッジです')}">${ico}${esc(t)}</span>`;
}

// The card leads with what the entry says (title, status, description,
// SQL); the id, author, and dates live on the detail view — on a result
// list they were noise (the title link's URL still carries the id).
//
// A row, not a card: one line a reader scans down — the title, the state
// that needs their attention, and the path and type quieter at the right.
// Tags and the type's emoji stay on the detail page. On every row they
// were the same three green pills and a picture, repeated down the list
// until the one thing that differed, the status, was the hardest to find.
export function hitCard(h) {
  const sql = h.attrs && h.attrs.sql ? `<pre>${esc(h.attrs.sql)}</pre>` : '';
  return `<article class="card" data-href="${entryHash(h)}">
    <div class="head">
      <a class="title" href="${entryHash(h)}" title="ochakai://${esc(h.id)}">${esc(displayTitle(h))}</a>
      ${h.status === 'stable' ? '' : `<span class="badge ${statusClass(h.status)}" title="${esc(h.status)}">${esc(h.status)}</span>`}
      ${tierMark(h)}
      <span class="row-id mono">${esc(h.id)}</span>
      <span class="row-type">${esc(h.type || '')}</span>
    </div>
    ${h.description ? descHTML(h.description) : ''}
    ${h.snippet ? `<div class="desc snippet">${esc(plainSnippet(h.snippet))}</div>` : ''}
    ${sql}
    ${cardThumbs(h)}
  </article>`;
}

// A directory rendered as a page: the web counterpart of the index.md
// the OKF export writes at every level (progressive disclosure) —
// subdirectories with their entry counts, then the entries at this
// level with title and description. The home page shows the root level
// below its intro, so "/" and "#/dir/<prefix>" read the same way.

export function dirCard(prefix, d) {
  const href = dirHash(prefix + d.name);
  return `<article class="card" data-href="${href}">
    <div class="head">
      <a class="title mono" href="${href}">${esc(d.name)}/</a>
      <span class="count">ナレッジ ${d.count} 件</span>
    </div>
    ${d.description ? descHTML(d.description) : ''}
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
      <span class="meta">${esc(f.media_type || '')} · ${fmtSize(f.size)}</span>
    </div>
  </article>`;
}
