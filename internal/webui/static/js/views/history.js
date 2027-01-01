// What happened, on the pages that show it. OKF keeps a history in a
// directory's log.md, so the page of one is a directory's tab; a
// concept's own is that log narrowed to one line's subject, with what the
// log leaves out — each version's text, and the way back to it. The page
// of a concept that was deleted shows the same rows.

import { BASE, api } from '../api.js';
import { diffHTML, diffLines, diffStats } from '../diff.js';
import { $, LOADING, view } from '../dom.js';
import { esc } from '../escape.js';
import { failed, idPath, logHash } from '../format.js';
import { LOG_KINDS, byDay, dayHTML, goneFiles, logHTML, reasonHTML, revisionSaid, rowHTML } from '../log.js';
import { conceptLogBar, ofPlace, placeName } from '../place.js';
import { revealInTree } from '../tree.js';

// The most each address answers with, asked for whole.
const ROWS = 1000;
const REVISIONS = 200;

const more = n => `<p class="truncation-note">新しい順に ${n} 件まで表示しています。</p>`;

const logOf = async dir =>
  (await api(`/api/v1/bundle/${dir ? idPath(dir) + '/' : ''}log.md?limit=${ROWS}`)).changes || [];

// ?history is the object's own ledger, at the object's own address
// (design doc 0046 §3.5); the log.md beside it is the directory's. It
// answers for a deleted concept too.
export async function fetchRevisions(id) {
  const { revisions } = await api(`/api/v1/bundle/${idPath(id)}.md?history&limit=${REVISIONS}`);
  return revisions || [];
}

// loadDirLog draws a directory's history into container, '' being the
// whole base. The counts are of changes and not of the lines they are
// gathered into, so they stay true when a sentence holds several.
export async function loadDirLog(container, dir) {
  let rows;
  try {
    rows = await logOf(dir);
  } catch (e) {
    if (container.isConnected) container.innerHTML = `<div class="error-banner" role="alert">${esc(failed('履歴を読み込めませんでした', e))}</div>`;
    return;
  }
  if (!container.isConnected) return; // navigated away while loading
  if (!rows.length) {
    container.innerHTML = '<div class="empty">履歴はまだありません。</div>';
    return;
  }
  container.innerHTML = `<div class="kinds" role="group" aria-label="履歴の絞り込み">${LOG_KINDS.map(k =>
    `<button type="button" data-kind="${k.key}">${k.label} <span class="count">${rows.filter(k.has).length}</span></button>`).join('')}</div>
    <div id="log-rows"></div>${rows.length >= ROWS ? more(ROWS) : ''}`;
  const where = { dir, files: BASE + '/api/v1/bundle/', gone: goneFiles(rows) };
  const show = key => {
    for (const b of container.querySelectorAll('[data-kind]')) b.setAttribute('aria-pressed', String(b.dataset.kind === key));
    $('#log-rows').innerHTML = logHTML(rows.filter(LOG_KINDS.find(k => k.key === key).has), where)
      || '<div class="empty">該当する変更はありません。</div>';
  };
  container.addEventListener('click', e => {
    const b = e.target.closest('[data-kind]');
    if (b) show(b.dataset.kind);
  });
  show('all');
}

// viewConceptLog is one concept's history, a page under the concept's. The title comes from the log at the concept's own path, because
// reading the concept would count as a use of it.
export async function viewConceptLog(id) {
  revealInTree(id);
  const segs = id.split('/');
  const dir = segs.slice(0, -1).join('/');
  view.innerHTML = `
    ${conceptLogBar(id, segs.at(-1))}
    <h1 class="section-title" id="log-title">${esc(ofPlace(segs.at(-1), '履歴'))}</h1>
    <p class="log-scope"><a href="${logHash(dir)}">${esc(ofPlace(placeName(dir), '履歴'))}</a>のうち、<a href="#/k/${idPath(id)}">このナレッジ</a>の分です。</p>
    <div id="log-rows">${LOADING}</div>`;
  const box = $('#log-rows');
  logOf(id).then(rows => {
    const named = rows.find(r => r.path === id + '.md' && r.title);
    if (!named || !box.isConnected) return;
    $('#log-title').textContent = ofPlace(named.title, '履歴');
    view.querySelector('.crumbs a:last-of-type').textContent = named.title;
  }).catch(() => { /* the page is named by the path */ });
  try {
    const revs = await fetchRevisions(id);
    if (box.isConnected) box.innerHTML = historyHTML(id, revs);
  } catch (e) {
    if (!box.isConnected) return;
    box.innerHTML = e.code === 'not_found' ? '<div class="empty">このパスに履歴はありません。</div>'
      : `<div class="error-banner" role="alert">${esc(failed('履歴を読み込めませんでした', e))}</div>`;
  }
}

// historyHTML is a concept's revisions, newest first. Unless the newest
// one removed the concept, it is what the concept holds now, so there is
// nothing to go back to on that row. A verify records the document it
// verified, so the rows holding the same text are not singled out: the
// editor opens on it and the save answers that nothing changed.
export function historyHTML(id, revs, level = 2) {
  const live = revs.length > 0 && !['delete', 'reject'].includes(revs[0].change);
  // A revision's neighbor below is what it changed from — the oldest
  // diffs against nothing, and is the document.
  const drawn = new Map(revs.map((r, i) => {
    const before = (revs[i + 1] || {}).document || '', after = r.document || '';
    const stats = diffStats(diffLines(before, after));
    const diff = diffHTML(before, after);
    const back = r.document && !(live && i === 0)
      ? `<a class="btn write-only" href="#/restore/${r.rev}/${idPath(id)}" title="この版の内容を編集画面で開きます。保存するまで変更されません">この版に戻す…</a>`
      : '';
    return [r, rowHTML(r, `
        <div class="log-line"><p>${revisionSaid(r)} <span class="count">#${r.rev}</span>
          <span class="diffstat"><span class="add">+${stats.added}</span> <span class="del">−${stats.removed}</span></span></p>${back}</div>
        ${reasonHTML(r)}`, `
        ${diff
          ? `<details${i === 0 ? ' open' : ''}><summary class="muted-summary small">差分</summary>${diff}</details>`
          : '<p class="provenance">ドキュメントに変更はありません。</p>'}
        <details><summary class="muted-summary small">ドキュメント</summary>
          <pre>${esc(r.document || '')}</pre></details>`)];
  }));
  return byDay(revs).map(day => dayHTML(day, day.rows.map(r => drawn.get(r)).join(''), level)).join('')
    + (revs.length >= REVISIONS ? more(REVISIONS) : '');
}
