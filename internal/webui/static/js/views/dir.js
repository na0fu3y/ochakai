// The home page and a directory's own page — the web rendering of the
// index.md the OKF export writes at every level (design doc 0046 §3.7).

import { api, downloadBundle } from '../api.js';
import { dirCard, fileCard, hitCard } from '../cards.js';
import { $, LOADING, view } from '../dom.js';
import { esc } from '../escape.js';
import { crumbTrail, idPath } from '../format.js';
import { accessHash } from './access.js';
import { fillQueueCounts } from '../queues.js';
import { browse, revealInTree } from '../tree.js';
import { groupByType, typeLabel } from '../vocab.js';
import { explore } from './explore.js';

// loadDirIndex fetches one browse level and renders it into container
// (which the caller seeded with a placeholder). Concept cards reuse the
// search result card — browse concepts carry no attrs/files, so
// they render as title, status, and description. A level holding more
// than one type groups its concepts under a heading per type; a level
// of one type stays a plain list.
export async function loadDirIndex(container, prefix, emptyText) {
  try {
    const res = await api(prefix ? `/api/v1/bundle/${idPath(prefix)}/index.md` : '/api/v1/bundle/index.md');
    if (!container.isConnected) return; // navigated away while loading
    const dirs = (res.dirs || []).map(d => dirCard(prefix, d)).join('');
    const groups = groupByType(res.concepts || []);
    const concepts = groups.length > 1
      ? groups.map(g => `<h3 class="type-group"><span class="type-name" title="型: ${esc(g.type)}">${esc(typeLabel(g.type))}</span> <span class="count">${g.concepts.length} 件</span></h3>`
        + g.concepts.map(hitCard).join('')).join('')
      : (res.concepts || []).map(hitCard).join('');
    const files = (res.files || []).map(fileCard).join('');
    const note = res.truncated
      ? `<div class="truncation-note">この階層の先頭 1000 件を表示しています。件数が多いときは、サブディレクトリに分けてください。</div>` : '';
    container.innerHTML = ((dirs && `<div class="dirs">${dirs}</div>`) + concepts + files + note) || `<div class="empty">${emptyText}</div>`;
  } catch (e) {
    if (!container.isConnected) return;
    container.innerHTML = `<div class="error-banner" role="alert">一覧を読み込めませんでした: ${esc(e.message)}</div>`;
  }
}

export function viewDir(rawPrefix) {
  const clean = rawPrefix.replace(/\/+$/, '');
  const prefix = clean ? clean + '/' : '';
  revealInTree(prefix); // expand the tree to (and including) this directory
  const newHref = '#/new/' + (clean ? idPath(clean) + '/' : '');
  const segs = clean ? clean.split('/') : [];
  view.innerHTML = `
    <nav class="crumbs">${crumbTrail(segs.slice(0, -1))}</nav>
    <div class="toolbar">
      <h1 class="section-title flush">${esc(segs.at(-1) || '/')}</h1>
      <span class="grow"></span>
      ${clean ? `<a class="btn small" href="#/search/in/${idPath(clean)}"
        title="${esc(prefix)} の下だけを検索します">ここを検索</a><a class="btn small policy-only" href="${accessHash(clean)}"
        title="${esc(prefix)} の下で誰が何をできるかを表示します">ここのアクセス</a>` : ''}
      <a class="btn small write-only" href="${newHref}" title="${prefix ? esc(prefix) + ' に' : 'ルートに'}ナレッジを作成します">＋ ここにナレッジを作成</a>
    </div>
    <div id="dir-index">${LOADING}</div>`;
  loadDirIndex($('#dir-index'), prefix, 'このパスの下にはナレッジがありません。');
}

export function viewHome() {
  view.innerHTML = `
    <section class="home-field">
      <svg class="home-bowl" aria-hidden="true" viewBox="52 18 96 124"><path d="M56,90 A44,44 0 0 0 144,90 Z"/><path d="M87,128 L113,128 L110,139 L90,139 Z"/><circle cx="107" cy="73" r="4"/><circle cx="96" cy="56" r="6.4"/><circle cx="104" cy="33" r="10.4"/><path class="bowl-line" d="M60,98 H140"/></svg>
      <h1 class="home-title">ナレッジを探す</h1>
      <p class="home-lead">ナレッジは <code>metrics/revenue</code> のようなパスで整理されています。左のツリーから開くか、検索してください。</p>
      <div class="searchbox home-search">
        <input type="text" id="home-q" placeholder="メトリクス・クエリ・知見・用語・テーブルを検索…" autocomplete="off" aria-label="検索語">
        <a class="btn primary" id="home-go" href="#/search" aria-label="入力した語で検索">検索</a>
      </div>
      <!-- What each link does is its tooltip: a gloss after every link made
           the row a paragraph, and the five read as one sentence. -->
      <ul class="home-links">
        <li><a href="#/review" title="エージェントが書いた draft を検証・却下します">レビューキュー<span class="qn" data-queue="drafts"></span></a></li>
        <li><a href="#/search/reported-wrong" title="使った人が誤りを報告したナレッジを並べます">失敗の報告<span class="qn" data-queue="failed"></span></a></li>
        <!-- Gated twice on purpose: the link is the write affordance, and the
             item around it would otherwise leave a gap in the row. -->
        <li class="write-only"><a class="write-only" href="#/new">＋ ナレッジを作成</a></li>
        <li class="write-only bigquery-only"><a class="write-only" href="#/seed" title="データセットのスキーマから、テーブルの draft を作ります">BigQuery から取り込む</a></li>
        <li class="archive-only"><a href="#" id="home-export" title="ナレッジベースを OKF バンドル(tar.gz)として書き出します">OKF の書き出し</a></li>
      </ul>
    </section>
    <div id="home-index">${LOADING}</div>`;
  fillQueueCounts();
  $('#home-q').addEventListener('keydown', e => {
    if (e.key === 'Enter') { explore.q = e.target.value; location.hash = '#/search'; }
  });
  $('#home-go').addEventListener('click', () => { explore.q = $('#home-q').value; });
  $('#home-export').addEventListener('click', downloadBundle);
  if (matchMedia('(pointer: fine)').matches) $('#home-q').focus({ preventScroll: true });
  // The same level the sidebar starts at: a caller whose knowledge sits
  // under one directory should not have to walk the corridor twice, once
  // in each panel (design doc 0075 §2 keeps the address whole either
  // way). Awaited, because both panels render from one boot and this one
  // is faster — without it the home page lists the corridor the sidebar
  // has just walked past.
  const box = $('#home-index');
  browse.ready.then(() => {
    if (!box.isConnected) return; // navigated away while the tree loaded
    // An empty base on a deployment that can read BigQuery starts faster
    // from the import than from a blank editor: the first thing a new
    // operator looked for on a real run (2026-09-25).
    const start = document.body.classList.contains('reads-bigquery') && !document.body.classList.contains('read-only')
      ? '<a href="#/seed">BigQuery から取り込む</a>か、最初のナレッジを作成してください。'
      : '最初のナレッジを作成してください。';
    loadDirIndex(box, browse.root, 'まだナレッジがありません。' + start);
  });
}
