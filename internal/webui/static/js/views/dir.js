// The home page and a directory's own page — the web rendering of the
// index.md the OKF export writes at every level (design doc 0046 §3.7).

import { api, downloadBundle } from '../api.js';
import { dirCard, fileCard, hitCard, wordRow } from '../cards.js';
import { $, LOADING, view } from '../dom.js';
import { esc } from '../escape.js';
import { failed, idPath, trustOf } from '../format.js';
import { kindsOf, reviewedLine, startingKind } from '../home.js';
import { retiredHTML, setAside } from '../marks.js';
import { ofPlace, placeBar, placeName } from '../place.js';
import { loadDirAccess } from './access.js';
import { browse, revealInTree } from '../tree.js';
import { groupByType, typeLabel } from '../vocab.js';
import { loadDirLog } from './history.js';

const TRUNCATED = 'この階層の先頭 1000 件を表示しています。残りを表示するには、サブディレクトリに分けてください。';

// loadDirIndex fetches one browse level and renders it into container
// (which the caller seeded with a placeholder). Concept rows are the
// search result's — browse concepts carry no attrs/files, so they render
// as title, status, and description. The concepts are grouped under a
// heading per type, which is what lets a row leave its type out, and the
// deprecated ones come last, folded.
async function loadDirIndex(container, prefix, emptyText) {
  try {
    const res = await api(prefix ? `/api/v1/bundle/${idPath(prefix)}/index.md` : '/api/v1/bundle/index.md');
    if (!container.isConnected) return; // navigated away while loading
    const dirs = (res.dirs || []).map(d => dirCard(prefix, d)).join('');
    const { current, retired } = setAside(res.concepts);
    const byType = list => groupByType(list).map(g =>
      `<h2 class="type-group"><span class="type-name" title="型: ${esc(g.type)}">${esc(typeLabel(g.type))}</span> <span class="count">${g.concepts.length} 件</span></h2>`
      + g.concepts.map(h => hitCard(h, { inDir: true })).join('')).join('');
    const concepts = byType(current) + retiredHTML(retired, byType(retired));
    const files = (res.files || []).map(fileCard).join('');
    const note = res.truncated ? `<div class="truncation-note">${TRUNCATED}</div>` : '';
    container.innerHTML = ((dirs && `<div class="dirs">${dirs}</div>`) + concepts + files + note) || `<div class="empty">${emptyText}</div>`;
  } catch (e) {
    if (!container.isConnected) return;
    container.innerHTML = `<div class="error-banner" role="alert">${esc(failed('一覧を読み込めませんでした', e))}</div>`;
  }
}

// What can be done in a place: write something there, and under ⋯ what is
// done less often. more is what only one of the pages has.
function placeActs(dir, more = '') {
  const at = dir ? idPath(dir) + '/' : '';
  return `<a class="btn write-only" href="#/new${at && '/' + at}" title="${dir ? esc(dir) + '/ に' : 'いちばん上の階層に'}作成します">＋ ナレッジを作成</a>
      <details class="menu"><summary class="btn" aria-label="その他" title="その他">⋯</summary><div class="menu-body">
      <a href="#/search${dir && '/in/' + idPath(dir)}">${dir ? 'このディレクトリを検索' : '条件を付けて検索'}</a>${more}
      </div></details>`;
}

// A directory's page: what is in it, what happened in it, or who may do
// what there. Each is an address of its own, so the tabs are links and the
// back button works.
export function viewDir(rawPrefix, tab = 'index') {
  const clean = rawPrefix.replace(/\/+$/, '');
  const prefix = clean ? clean + '/' : '';
  revealInTree(prefix); // expand the tree to (and including) this directory
  const name = placeName(clean);
  view.innerHTML = tab === 'index' ? `
    ${placeBar(clean, tab, { acts: placeActs(clean) })}
    <h1 class="section-title">${esc(name)}</h1>
    <div id="dir-index">${LOADING}</div>` : `
    ${placeBar(clean, tab)}
    <div class="title-row"><h1 class="section-title">${esc(ofPlace(name, tab === 'log' ? '履歴' : 'アクセス'))}</h1><span id="title-acts"></span></div>
    <div id="dir-index">${LOADING}</div>`;
  if (tab === 'access') loadDirAccess($('#dir-index'), clean);
  else if (tab === 'log') loadDirLog($('#dir-index'), clean);
  else loadDirIndex($('#dir-index'), prefix, 'このディレクトリにナレッジはありません。');
}

// The most a listing gives at once, and how many of a kind are drawn
// before the reader asks for the rest.
const LIMIT = 1000;
const SHOWN = 60;

// The kind picked last, kept so that coming back from a concept opens the
// same list.
let picked;

// loadHome draws the base as a dictionary: the kinds to choose from, how
// much of it a person stands behind, and the entries, most used first.
//
// One listing holds nearly every base. Past the limit a kind's own list
// is asked for when it is picked, and nothing is counted, because a count
// of part of the base would be read as the whole.
async function loadHome(box, emptyText) {
  const byUse = (types = []) => api(`/api/v1/search?sort=usage&limit=${LIMIT}`
    + types.map(t => '&type=' + encodeURIComponent(t)).join(''));
  const stopped = (at, e) => {
    at.innerHTML = `<div class="error-banner" role="alert">${esc(failed('一覧を読み込めませんでした', e))}</div>`;
  };
  try {
    // The files at the top level come with the tree, which has none of
    // its rows for them.
    const [listing] = await Promise.all([byUse(), browse.ready]);
    const whole = !listing.cursor;
    const now = whole ? null : (await api('/api/v1/stats')).concepts;
    if (!box.isConnected) return; // navigated away while loading
    const { files } = browse;
    const all = listing.hits || [];
    if (!all.length && !files.length) {
      box.innerHTML = `<div class="empty">${emptyText}</div>`;
      return;
    }
    const kinds = kindsOf(all, { whole });
    const count = whole ? reviewedLine(all.length, all.filter(h => trustOf(h) === 'human-reviewed').length)
      : reviewedLine(now.total, now.trust?.['human-reviewed'] || 0);
    // One kind and everything are the same list.
    const chips = kinds.length < 3 ? '' : `<div class="kinds sideways" role="group" aria-label="種類の絞り込み">${kinds.map(k =>
      `<button type="button" data-kind="${esc(k.key)}">${esc(k.label)}${whole ? `<span class="count">${k.concepts.length}</span>` : ''}</button>`).join('')}</div>`;
    box.innerHTML = `${chips}${all.length ? `<p class="home-count">${count}</p>` : ''}<div id="home-list"></div>`;
    const list = $('#home-list');

    const draw = ({ hits = [], cursor }, key, expanded = false) => {
      const { current, retired } = setAside(hits);
      const rows = expanded ? current : current.slice(0, SHOWN);
      const words = concepts => `<ul class="words">${concepts.map(wordRow).join('')}</ul>`;
      list.innerHTML = (rows.length ? words(rows)
        : all.length && !retired.length ? '<div class="empty">この種類のナレッジはありません。</div>' : '')
        + (rows.length < current.length ? `<p><button type="button" class="btn" id="home-more">ほか ${current.length - rows.length} 件を表示</button></p>`
          : cursor ? `<div class="truncation-note">よく使われる順に ${LIMIT} 件を表示しています。ほかのナレッジは、検索するか、ツリーから開いてください。</div>` : '')
        + retiredHTML(retired, words(retired))
        + (key === '' ? files.map(fileCard).join('') : '');
      $('#home-more')?.addEventListener('click', () => {
        draw({ hits, cursor }, key, true);
        // The button is gone, so the keyboard goes on from what it opened.
        list.querySelectorAll('.words .title')[SHOWN]?.focus();
      });
    };
    let latest; // the pick whose list is wanted, when an earlier one answers late
    const pick = async kind => {
      box.querySelectorAll('[data-kind]').forEach(b => b.setAttribute('aria-pressed', String(b.dataset.kind === kind.key)));
      latest = kind;
      if (whole || !kind.types.length) return draw({ hits: kind.concepts, cursor: listing.cursor }, kind.key);
      list.innerHTML = LOADING;
      try {
        const got = await byUse(kind.types);
        if (latest === kind) draw(got, kind.key);
      } catch (e) {
        if (latest === kind) stopped(list, e);
      }
    };
    box.querySelectorAll('[data-kind]').forEach(b => b.addEventListener('click', () => {
      picked = b.dataset.kind;
      pick(kinds.find(k => k.key === picked));
    }));
    pick(startingKind(kinds, picked));
  } catch (e) {
    if (box.isConnected) stopped(box, e);
  }
}

export function viewHome() {
  view.innerHTML = `
    ${placeBar('', 'index', { acts: placeActs('', `
      <a class="write-only bigquery-only" href="#/seed">BigQuery から取り込む</a>
      <a class="archive-only" href="#" id="home-export" title="ナレッジ全体を OKF 形式(tar.gz)でダウンロードします">OKF 形式でエクスポート</a>`) })}
    <h1 class="sr-only">ナレッジ全体</h1>
    <div id="home-index">${LOADING}</div>`;
  $('#home-export').addEventListener('click', downloadBundle);
  // An empty base on a deployment that can read BigQuery starts faster
  // from the import than from a blank editor: the first thing a new
  // operator looked for on a real run (2026-09-25).
  const start = document.body.classList.contains('reads-bigquery') && !document.body.classList.contains('read-only')
    ? '<a href="#/seed">BigQuery から取り込む</a>か、最初のナレッジを作成してください。'
    : '最初のナレッジを作成してください。';
  loadHome($('#home-index'), 'ナレッジはまだありません。' + start);
}
