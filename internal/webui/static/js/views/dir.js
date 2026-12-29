// The home page and a directory's own page — the web rendering of the
// index.md the OKF export writes at every level (design doc 0046 §3.7).

import { api, downloadBundle } from '../api.js';
import { dirCard, fileCard, hitCard, wordRow } from '../cards.js';
import { $, LOADING, view } from '../dom.js';
import { esc } from '../escape.js';
import { crumbTrail, dirHash, displayTitle, entryHash, failed, idPath, plainSnippet } from '../format.js';
import { accessHash, loadDirAccess } from './access.js';
import { fillQueueCounts } from '../queues.js';
import { browse, revealInTree } from '../tree.js';
import { groupByType, typeLabel } from '../vocab.js';
import { explore } from './explore.js';

const TRUNCATED = 'この階層の先頭 1000 件を表示しています。残りを表示するには、サブディレクトリに分けてください。';

// loadDirIndex fetches one browse level and renders it into container
// (which the caller seeded with a placeholder). Concept rows are the
// search result's — browse concepts carry no attrs/files, so they render
// as title, status, and description. The concepts are grouped under a
// heading per type, which is what lets a row leave its type out.
export async function loadDirIndex(container, prefix, emptyText) {
  try {
    const res = await api(prefix ? `/api/v1/bundle/${idPath(prefix)}/index.md` : '/api/v1/bundle/index.md');
    if (!container.isConnected) return; // navigated away while loading
    const dirs = (res.dirs || []).map(d => dirCard(prefix, d)).join('');
    const concepts = groupByType(res.concepts || []).map(g =>
      `<h2 class="type-group"><span class="type-name" title="型: ${esc(g.type)}">${esc(typeLabel(g.type))}</span> <span class="count">${g.concepts.length} 件</span></h2>`
      + g.concepts.map(h => hitCard(h, { inDir: true })).join('')).join('');
    const files = (res.files || []).map(fileCard).join('');
    const note = res.truncated ? `<div class="truncation-note">${TRUNCATED}</div>` : '';
    container.innerHTML = ((dirs && `<div class="dirs">${dirs}</div>`) + concepts + files + note) || `<div class="empty">${emptyText}</div>`;
  } catch (e) {
    if (!container.isConnected) return;
    container.innerHTML = `<div class="error-banner" role="alert">${esc(failed('一覧を読み込めませんでした', e))}</div>`;
  }
}

// A directory's page: what is in it, and who may do what there. Each is an
// address of its own, so the tabs are links and the back button works.
export function viewDir(rawPrefix, tab = 'index') {
  const clean = rawPrefix.replace(/\/+$/, '');
  const prefix = clean ? clean + '/' : '';
  revealInTree(prefix); // expand the tree to (and including) this directory
  const newHref = '#/new/' + (clean ? idPath(clean) + '/' : '');
  const segs = clean ? clean.split('/') : [];
  const link = (name, href, label) =>
    `<a class="qtab${tab === name ? ' active' : ''}" href="${href}"${tab === name ? ' aria-current="page"' : ''}>${label}</a>`;
  view.innerHTML = `
    <nav class="crumbs" aria-label="場所">${crumbTrail(segs.slice(0, -1), segs.at(-1))}</nav>
    <div class="toolbar">
      <h1 class="section-title flush">${esc(segs.at(-1) || '/')}</h1>
      <span class="grow"></span>
      ${clean ? `<a class="btn" href="#/search/in/${idPath(clean)}"
        title="${esc(prefix)} の下だけを検索します">このディレクトリを検索</a>` : ''}
      <a class="btn write-only" href="${newHref}" title="${prefix ? esc(prefix) + ' に' : 'ルートに'}ナレッジを作成します">＋ ナレッジを作成</a>
    </div>
    ${clean ? `<nav class="queue-tabs page-tabs policy-only" aria-label="ディレクトリの表示">${
      link('index', dirHash(clean), 'ナレッジ')}${link('access', accessHash(clean), 'アクセス')}</nav>` : ''}
    <div id="dir-index">${LOADING}</div>`;
  if (tab === 'access') loadDirAccess($('#dir-index'), clean);
  else loadDirIndex($('#dir-index'), prefix, 'このディレクトリにナレッジはありません。');
}

// How many titles stand for a directory on the home page before "ほか N 件",
// and how many words its dictionary opens with.
const TITLES_PER_DIR = 8;
const WORDS = 12;
// What the dictionary is of: what the company calls its numbers and its
// terms, wherever in the bundle they are kept.
const WORD_TYPES = ['Metric', 'Glossary Term'];

// The home page, set like a dictionary: the metrics and terms with what
// they mean, then every directory at the level the tree starts at with
// the titles in it. A directory's name says little to somebody new to the
// base ("references"), and its titles say what a search could find. The
// most used come first, and a word is not listed twice.
//
// The level's index.md is the page; the two listings are extras — a base
// that refuses them, or a directory whose titles are past the first
// hundred, falls back to the description.
async function loadHomeIndex(container, root, emptyText) {
  const at = root ? `/api/v1/bundle/${idPath(root.replace(/\/$/, ''))}/index.md` : '/api/v1/bundle/index.md';
  const under = root ? `&prefix=${encodeURIComponent(root)}` : '';
  const list = q => api(`/api/v1/search?sort=usage${q}${under}`).catch(() => ({ hits: [] }));
  try {
    const [index, listing, dictionary] = await Promise.all([
      api(at), list('&limit=100'),
      list(WORD_TYPES.map(t => '&type=' + encodeURIComponent(t)).join('') + `&limit=${WORDS + 1}`),
    ]);
    if (!container.isConnected) return; // navigated away while loading
    const words = (dictionary.hits || []).slice(0, WORDS);
    const dirOf = h => {
      const [dir, ...rest] = h.id.slice(root.length).split('/');
      return rest.length ? dir : '';
    };
    const shown = new Set(words.map(h => h.id));
    const titles = {}, above = {};
    for (const h of words) above[dirOf(h)] = (above[dirOf(h)] || 0) + 1;
    for (const h of listing.hits || []) if (!shown.has(h.id)) (titles[dirOf(h)] ||= []).push(h);
    const dirs = (index.dirs || []).map(d => {
      const href = dirHash(root + d.name);
      const top = (titles[d.name] || []).slice(0, TITLES_PER_DIR);
      const more = d.count - top.length - (above[d.name] || 0);
      // Every concept in it is a word above: the section says nothing new.
      if (!top.length && more <= 0) return '';
      const described = plainSnippet(d.description || '');
      return `<section class="idx-dir">
        <h3><a href="${href}">${esc(d.name)}</a><span class="count">${d.count} 件</span></h3>
        ${top.length ? `<ul class="words">${top.map(h => wordRow(h)).join('')}</ul>` : described ? `<p>${esc(described)}</p>` : ''}
        ${top.length && more > 0 ? `<a class="more" href="${href}">ほか ${more} 件</a>` : ''}
      </section>`;
    }).join('');
    const rest = (index.concepts || []).filter(h => !shown.has(h.id)).map(h => hitCard(h)).join('')
      + (index.files || []).map(fileCard).join('');
    const note = index.truncated ? `<div class="truncation-note">${TRUNCATED}</div>` : '';
    const dict = words.length ? `<section>
        <h2 class="dict-h">指標と用語</h2>
        <ul class="words dict-cols">${words.map(h => wordRow(h, { desc: true })).join('')}</ul>
        ${dictionary.hits.length > WORDS ? '<p><a href="#/search" id="words-more">指標と用語をすべて表示</a></p>' : ''}
      </section>` : '';
    const others = dirs + rest + note;
    container.innerHTML = dict + (others && `<section>
        ${dict ? '<h2 class="dict-h">ほかのナレッジ</h2>' : ''}
        ${dirs ? `<div class="dict-cols">${dirs}</div>` : ''}${rest}${note}
      </section>`) || `<div class="empty">${emptyText}</div>`;
    $('#words-more')?.addEventListener('click', () => {
      explore.q = '';
      explore.types = new Set(WORD_TYPES);
    });
  } catch (e) {
    if (!container.isConnected) return;
    container.innerHTML = `<div class="error-banner" role="alert">${esc(failed('一覧を読み込めませんでした', e))}</div>`;
  }
}

export function viewHome() {
  view.innerHTML = `
    <h1 class="sr-only">ホーム</h1>
    <label class="search-label" for="home-q">ことば、指標、テーブルを引く</label>
    <div class="searchbox home-search">
      <input type="text" id="home-q" placeholder="例: 売上、返品率、order_items" autocomplete="off">
      <a class="btn primary" id="home-go" href="#/search" aria-label="入力した語で検索">検索</a>
    </div>
    <p class="home-waiting">
      <a href="#/review" hidden>レビュー待ちの draft が <span data-queue="drafts"></span> 件</a><a href="#/search/reported-wrong" hidden>失敗の報告が <span data-queue="failed"></span> 件</a><a href="#/search/stale" hidden>期限切れが <span data-queue="stale_after"></span> 件</a><a href="#/search/edited" hidden>検証後の変更が <span data-queue="edited"></span> 件</a>
    </p>
    <div id="home-index">${LOADING}</div>
    <ul class="home-links">
      <!-- Gated twice on purpose: the link is the write affordance, and the
           item around it would otherwise leave a gap in the row. -->
      <li class="write-only"><a class="write-only" href="#/new">ナレッジを作成</a></li>
      <li class="write-only bigquery-only"><a class="write-only" href="#/seed">BigQuery から取り込む</a></li>
      <li class="archive-only"><a href="#" id="home-export" title="ナレッジベース全体を OKF 形式(tar.gz)でダウンロードします">OKF 形式でエクスポート</a></li>
    </ul>`;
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
    loadHomeIndex(box, browse.root, 'ナレッジはまだありません。' + start);
  });
}
