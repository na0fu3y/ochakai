// Search: the filter bar, the query, and the walk through the results.

import { api } from '../api.js';
import { hitCard } from '../cards.js';
import { $, LOADING, view } from '../dom.js';
import { esc } from '../escape.js';
import { entryHash, failed as failedText, idPath } from '../format.js';
import { highlightIn, terms } from '../highlight.js';
import { queueStrip, refreshQueues } from '../queues.js';
import { failedNoteHTML, failedSince } from '../reports.js';
import { smallStamp } from '../stamp.js';
import { KNOWN_TYPES, STATUSES, typeLabel } from '../vocab.js';

// Filter state survives navigation within the session.
// loaded and cursor are the listing walk: the hits already on screen and
// where the next page resumes, both reset by any change that restarts the
// listing (design doc 0050 §2.1).
export const explore = { q: '', types: new Set(), statuses: new Set(), tag: '', prefix: '', ageFeed: false, expiredFeed: false, editedFeed: false, source: '', failedFeed: false, loaded: [], cursor: '', verified: false, filtersOpen: false };

// What the closed filter disclosure says: the filters in force, so a
// short list never looks like a short knowledge base.
function filterSummary() {
  const on = [
    ...[...explore.types].map(typeLabel), ...explore.statuses,
    explore.tag ? `タグ ${explore.tag}` : '',
  ].filter(Boolean);
  return '絞り込み' + (on.length ? `: ${on.join('、')}` : '');
}

export function viewExplore() {
  const typeChips = KNOWN_TYPES.map(t => `
    <label class="chip" title="型: ${t}"><input type="checkbox" data-type="${t}" aria-label="型 ${typeLabel(t)}" ${explore.types.has(t) ? 'checked' : ''}>
      ${typeLabel(t)}</label>`).join('');
  const extraTypes = [...explore.types].filter(t => !KNOWN_TYPES.includes(t)).map(t => `
    <label class="chip"><input type="checkbox" data-type="${esc(t)}" aria-label="型 ${esc(t)}" checked>
      <span class="type-name" title="${esc(t)}">${esc(t)}</span></label>`).join('');
  const statusChips = STATUSES.map(s => `
    <label class="chip"><input type="checkbox" data-status="${s}" aria-label="ステータス ${s}" ${explore.statuses.has(s) ? 'checked' : ''}>${s}</label>`).join('');
  // The verification ledger, asked independently of the lifecycle value
  // (design doc 0043 §3.2). It stands beside the field and not among the
  // filters below, because whether somebody confirmed an answer is the
  // question this page exists for. There is no rejected choice: a
  // rejection is a deletion (design doc 0135), so what a curator turned
  // down is not in any listing to filter for.
  const trustToggle = `
      <label class="check trust-toggle" title="検証済みのナレッジだけを表示します"><input type="checkbox" id="f-verified"
        ${explore.verified ? 'checked' : ''}>${smallStamp('human-reviewed')}検証済みのみ</label>`;
  // A feed is a queue to work down, not a place to start writing, so it
  // has no create button.
  const feedOpen = explore.ageFeed || explore.failedFeed || explore.source || explore.expiredFeed || explore.editedFeed;
  // Three of the feeds are review queues: they open under the review
  // page's own heading and tabs, so moving between the four queues is one
  // row of tabs rather than a banner that sent the curator back to search.
  const queueFeed = explore.failedFeed || explore.expiredFeed || explore.editedFeed;

  view.innerHTML = `
  <section>
    ${queueFeed ? '' : '<h1 class="sr-only">検索</h1>'}
    ${feedOpen ? '' : '<label class="search-label" for="q">ことば、指標、テーブルを引く</label>'}
    <div class="searchbox">
      ${explore.ageFeed
        ? `<div class="feed-banner">最後に検証した日が古い順に表示しています。<a href="#/search">検索に戻る</a></div>`
        : explore.source
        ? `<div class="feed-banner"><code>${esc(explore.source)}</code> を出典とするナレッジです。<a href="#/search">検索に戻る</a></div>`
        : queueFeed
        ? `<div class="feed-head"><h1 class="section-title">レビュー</h1>
             <nav id="queue-strip" class="queue-tabs" aria-label="レビュー待ちの種類">${queueStrip()}</nav>
             <p class="feed-lead">${explore.failedFeed
               ? '失敗の報告があったナレッジを、報告の多い順に表示しています。再検証すると一覧から消えます。'
               : explore.expiredFeed
               ? '確認期限を過ぎたナレッジを、期限の古い順に表示しています。<strong>再検証しても一覧から消えません。</strong>編集画面で確認期限を更新または削除してください。'
               : '検証後に編集または移動され、未検証に戻ったナレッジを表示しています。再検証すると一覧から消えます。'}</p></div>`
        : `<input type="text" id="q" placeholder="例: 売上、返品率、order_items"
                  value="${esc(explore.q)}" autocomplete="off">`}
      ${explore.editedFeed ? '' : trustToggle}
      ${feedOpen ? '' : '<a class="btn write-only" href="#/new">＋ ナレッジを作成</a>'}
    </div>
    <details id="filter-details" class="filterbar" ${explore.filtersOpen ? 'open' : ''}>
      <summary>${esc(filterSummary())}</summary>
      <div class="fb-row">
        <div class="fb-group" role="group" aria-labelledby="fb-l-type">
          <span class="fb-label" id="fb-l-type">型</span>
          <div class="fb-opts">
            ${typeChips}${extraTypes}
            <input type="text" id="f-type-extra" placeholder="その他の型" aria-label="その他の型">
          </div>
        </div>
        <div class="fb-group" role="group" aria-labelledby="fb-l-state">
          <span class="fb-label" id="fb-l-state">ステータス</span>
          <div class="fb-opts">${statusChips}</div>
        </div>
        <div class="fb-group" role="group" aria-labelledby="fb-l-where">
          <span class="fb-label" id="fb-l-where">タグ・パス</span>
          <div class="fb-opts">
            <input type="text" id="f-tag" placeholder="タグ" aria-label="タグ" value="${esc(explore.tag)}">
            <input type="text" id="f-prefix" placeholder="パス" aria-label="パスでの絞り込み"
                   title="このパスにあるナレッジだけを表示します(例: teams/growth)"
                   value="${esc(explore.prefix)}">
          </div>
        </div>
        <div class="fb-group" role="group" aria-labelledby="fb-l-feed" ${queueFeed ? 'hidden' : ''}>
          <span class="fb-label" id="fb-l-feed">並べ替え</span>
          <div class="fb-opts">
            <label class="chip" title="最後に検証した日が古い順に表示します"><input
              type="checkbox" id="f-age" aria-label="検証日が古い順" ${explore.ageFeed ? 'checked' : ''}>検証日が古い順</label>
          </div>
        </div>
        <div class="fb-group" role="group" aria-labelledby="fb-l-queue" ${queueFeed ? 'hidden' : ''}>
          <span class="fb-label" id="fb-l-queue">レビュー待ち</span>
          <div class="fb-opts">
            <label class="chip" title="失敗の報告があり、その後に再検証されていないナレッジを表示します"><input
              type="checkbox" id="f-failed" aria-label="失敗の報告" ${explore.failedFeed ? 'checked' : ''}>失敗の報告</label>
            <label class="chip" title="確認期限を過ぎたナレッジを表示します"><input
              type="checkbox" id="f-expired" aria-label="期限切れ" ${explore.expiredFeed ? 'checked' : ''}>期限切れ</label>
            <label class="chip" title="検証後に編集または移動されたナレッジを表示します"><input
              type="checkbox" id="f-edited" aria-label="検証後に変更あり" ${explore.editedFeed ? 'checked' : ''}>検証後に変更あり</label>
          </div>
        </div>
      </div>
    </details>
    <div id="results">${LOADING}</div>
  </section>`;

  const filters = $('#filter-details');
  filters.addEventListener('toggle', () => { explore.filtersOpen = filters.open; });
  const rerun = () => {
    filters.querySelector('summary').textContent = filterSummary();
    runSearch();
  };
  $('#q')?.addEventListener('input', () => { explore.q = $('#q').value; debounce(rerun, 250); });
  // Autofocus is a desktop nicety; on touch screens it pops the keyboard
  // over the page before the user asked for it.
  if (matchMedia('(pointer: fine)').matches) $('#q')?.focus({ preventScroll: true });
  document.querySelectorAll('.fb-row input[data-type]').forEach(cb =>
    cb.addEventListener('change', () => { cb.checked ? explore.types.add(cb.dataset.type) : explore.types.delete(cb.dataset.type); rerun(); }));
  document.querySelectorAll('.fb-row input[data-status]').forEach(cb =>
    cb.addEventListener('change', () => { cb.checked ? explore.statuses.add(cb.dataset.status) : explore.statuses.delete(cb.dataset.status); rerun(); }));
  $('#f-verified')?.addEventListener('change', e => { explore.verified = e.target.checked; rerun(); });
  $('#f-type-extra').addEventListener('keydown', e => {
    if (e.key === 'Enter' && e.target.value.trim()) { explore.types.add(e.target.value.trim()); viewExplore(); }
  });
  $('#f-tag').addEventListener('input', () => { explore.tag = $('#f-tag').value.trim(); debounce(rerun, 250); });
  $('#f-prefix').addEventListener('input', () => { explore.prefix = $('#f-prefix').value.replace(/^\/+|\/+$/g, '').trim(); debounce(rerun, 250); });
  // The three feeds are listing modes, not filters: each replaces the
  // query, so picking one clears the others.
  const feeds = [['#f-age', 'ageFeed'], ['#f-failed', 'failedFeed'], ['#f-expired', 'expiredFeed'], ['#f-edited', 'editedFeed']];
  for (const [sel, key] of feeds) {
    $(sel).addEventListener('change', () => {
      const on = $(sel).checked;
      for (const [, k] of feeds) explore[k] = false;
      explore[key] = on;
      viewExplore();
    });
  }

  if (queueFeed) refreshQueues().then(() => { const q = $('#queue-strip'); if (q) q.innerHTML = queueStrip(); });
  runSearch();
}

export function debounce(fn, ms) {
  clearTimeout(debounce._t);
  debounce._t = setTimeout(fn, ms);
}

// Below this score a lexical hit is almost certainly noise: a real match
// contains the query whole and carries the server's 0.3 bonus for it,
// while an entry sharing one common fragment with a question scores a
// small fraction of the query's fragments (plus 0.05 if verified). Only
// meaningful in lexical mode — hybrid (RRF) scores live on a ~1/60 scale,
// detected below by the top score, where no useful floor exists.
export const WEAK_SCORE = 0.15;

// append reads the next page of a feed and keeps what is already on
// screen; every other call starts the listing over.
export async function runSearch(append = false) {
  const out = $('#results');
  if (!out) return;
  const p = new URLSearchParams();
  const isFeed = explore.ageFeed || explore.failedFeed || explore.expiredFeed || explore.editedFeed || !!explore.source;
  // The query as the server and the messages below see it: a box holding
  // only spaces is no query, and saying `「  」に一致するナレッジが
  // 見つかりません` describes something the user did not ask.
  const q = explore.q.trim();
  // source is a filter, not a mode: it rides along with whatever the
  // chain below picks (design doc 0037 §2.3).
  if (explore.source) p.set('source', explore.source);
  if (explore.ageFeed) p.set('sort', 'verified_at');
  else if (explore.failedFeed) p.set('sort', 'failed');
  else if (explore.expiredFeed) p.set('sort', 'stale_after');
  // The edited queue is a combination, not a sort (design doc 0138):
  // trust=unverified keeps only entries with no standing verification,
  // and the verification-age order puts the lapsed ones — confirmed
  // once, then edited — ahead of the never-verified tail.
  else if (explore.editedFeed) { p.set('sort', 'verified_at'); p.append('trust', 'unverified'); }
  else if (q) p.set('q', explore.q);
  // Nothing selects a mode: the landing view lists by demand rather than
  // by address. A request carrying no mode at all is the plain
  // enumeration, which this view could ask for and deliberately does not
  // — what somebody opens Explore for is the queue, and the tree beside
  // it is already the address order. A source filter alone is already a
  // listing, so it stays put.
  else if (!explore.source) p.set('sort', 'usage');
  for (const t of explore.types) p.append('type', t);
  for (const s of explore.statuses) p.append('status', s);
  // The filter asks SPEC §5.3's question — who confirmed this — rather
  // than a boolean the spec has no word for (design doc 0046 §3.10).
  // The edited feed already speaks in trust (unverified); adding the
  // confirmed tiers on top would OR the vocabulary back to everything.
  if (explore.verified && !explore.editedFeed) { p.append('trust', 'human-reviewed'); p.append('trust', 'machine-confirmed'); }
  if (explore.tag) p.append('tag', explore.tag);
  // A path scope is a filter like tag, so it rides along with whatever
  // mode the chain above picked (design doc 0041 §2.1). The UI takes one
  // scope where the API takes many: a person narrows to the directory
  // they are looking at, while "my scope and the shared one at once" is
  // the agent's question, asked in one call through REST or MCP.
  if (explore.prefix) p.append('prefix', explore.prefix);
  // Search caps at 50 server-side; a feed reads 100 at a time and walks
  // the rest with a cursor (design doc 0050 §2.1), so "load more" appends
  // a page instead of asking for a bigger one.
  const limit = isFeed ? 100 : 50;
  p.set('limit', String(limit));
  if (append && explore.cursor) p.set('cursor', explore.cursor);
  else { explore.loaded = []; explore.cursor = ''; }
  const my = runSearch._seq = (runSearch._seq || 0) + 1;
  // A scope narrows every result below it, so it is stated above them
  // rather than only in the filter bar, which is closed until somebody
  // opens it: an empty result would otherwise look like an empty
  // knowledge base.
  const scopeNote = explore.prefix
    ? `<div class="truncation-note"><code>/${esc(explore.prefix)}</code> の中を検索しています。<a href="#" id="scope-clear">全体を検索</a></div>`
    : '';
  const wireScope = () => $('#scope-clear')?.addEventListener('click', e => {
    e.preventDefault();
    explore.prefix = '';
    const box = $('#f-prefix');
    if (box) box.value = '';
    runSearch();
  });
  try {
    const page = await api('/api/v1/search?' + p);
    if (my !== runSearch._seq || out !== $('#results')) return; // stale response
    // The cursor is the server's word for "there is more"; its absence
    // ends the listing, and no count comes with either (0050 §2.3).
    const hits = explore.loaded = explore.loaded.concat(page.hits || []);
    explore.cursor = page.cursor || '';
    if (!hits.length) {
      out.innerHTML = scopeNote + `<div class="empty">${q ? `「${esc(q)}」に一致するナレッジはありません。` : '該当するナレッジはありません。'}</div>`;
      wireScope();
      return;
    }
    // With a query, split off low-relevance hits so junk doesn't render as
    // if it matched — semantic and lexical search always return *something*.
    let strong = hits, weak = [];
    if (q && !isFeed && hits[0].score > 0.05) {
      strong = hits.filter(h => h.score >= WEAK_SCORE);
      weak = hits.filter(h => h.score < WEAK_SCORE);
    }
    let html = strong.map(h => hitCard(h)).join('');
    if (!strong.length) {
      html = `<div class="empty">「${esc(q)}」に一致するナレッジはありません。</div>`;
    }
    // Nothing typed: this is the most-searched listing, not everything
    // there is. The feeds say what they are; this one said nothing.
    if (!isFeed && !q) {
      html = `<div class="truncation-note">よく使われるナレッジから順に表示しています。</div>` + html;
    }
    // The server says the ranking is worse than it normally gives
    // (design doc 0114). The page says it in its own words rather than
    // printing the server's: `degraded` is a value, and the sentence
    // belongs to whoever is reading it — here, a Japanese-speaking
    // curator wondering why a search they have run before came back thin.
    if (page.degraded) {
      html = `<div class="truncation-note">意味検索が一時的に利用できないため、キーワード検索の結果だけを表示しています。</div>` + html;
    }
    if (weak.length) {
      html += `<details class="weak-matches"><summary>関連度の低い結果 ${weak.length} 件</summary>${weak.map(h => hitCard(h)).join('')}</details>`;
    }
    if (explore.cursor) {
      html += `<div class="truncation-note">${hits.length} 件を表示しています。<a href="#" id="feed-more">さらに読み込む</a></div>`;
    } else if (!isFeed && hits.length >= limit) {
      // A search does not page: 50 is the whole contract, and the way on
      // is a narrower question rather than a next page (0050 §2.2).
      html += `<div class="truncation-note">上位 ${limit} 件を表示しています。見つからない場合は、検索語を追加するか、条件で絞り込んでください。</div>`;
    }
    out.innerHTML = scopeNote + html;
    // The words that were typed, marked in the text they matched. It
    // runs on the rendered cards rather than on the strings above,
    // because a mark inserted into markup is a mark that can break it —
    // here it can only ever replace a text node. A feed answers no
    // query, so there is nothing to mark in one.
    if (q && !isFeed) {
      const ts = terms(q);
      out.querySelectorAll('.card .title, .card .desc, .card .snippet').forEach(el => highlightIn(el, ts));
    }
    wireScope();
    $('#feed-more')?.addEventListener('click', e => { e.preventDefault(); runSearch(true); });
    // The re-verify feed says what was wrong on each card, not only that
    // something was: the note is what a reviewer opens the concept for.
    if (explore.failedFeed) {
      for (const h of hits) {
        const card = out.querySelector(`.card[data-href="${CSS.escape(entryHash(h))}"]`);
        if (!card || card.querySelector('.failed-note')) continue;
        api('/api/v1/usage/' + idPath(h.id)).then(u => {
          if (my !== runSearch._seq || !card.isConnected) return;
          const failed = failedSince(u.reports, h.verified_at);
          card.insertAdjacentHTML('beforeend', failed.length
            ? failedNoteHTML(failed, '')
            : `<div class="status-note failed-note">失敗の理由は記載されていません。</div>`);
        }).catch(() => {});
      }
    }
  } catch (e) {
    if (my !== runSearch._seq || out !== $('#results')) return;
    out.innerHTML = `<div class="error-banner" role="alert">${esc(failedText('検索できませんでした', e))}</div>`;
  }
}
