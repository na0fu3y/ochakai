// The review queue: what agents drafted, what was reported wrong, what
// is past its expiry — and the loop's own numbers under them. The queue
// comes first because it is what a curator opens the page to empty; the
// numbers used to fill the first screen with seven tiles, and on a phone
// the first draft started a screen and a half down.

import { askVerify, rejectEntry, verifyEntry } from '../actions.js';
import { api, toast } from '../api.js';
import { cardThumbs, rowMeta, tierCell } from '../cards.js';
import { askRejectNote } from '../dialog.js';
import { $, LOADING, view } from '../dom.js';
import { esc } from '../escape.js';
import { actorStr, conceptURL, daysSince, displayTitle, entryHash, failed, fmtAge } from '../format.js';
import { descHTML, md } from '../markdown.js';
import { queueStrip, refreshQueues } from '../queues.js';
import { beside, idFromHash, readingHTML } from '../reading.js';
import { rejectedMark, wholeStamp } from '../stamp.js';
import { knownDirs, refreshTree } from '../tree.js';
import { typeLabel } from '../vocab.js';
import { debounce, explore } from './explore.js';

// A draft with zero search hits, older than this, is flagged stale — the
// inventory case (nobody's finding it; a candidate to drop). Sort=usage
// already sinks these to the bottom; the badge names them there.
export const STALE_DAYS = 14;
// The windows the flow numbers can be asked about — `days` on the stats
// call, whose default is the 30 this page opens with. 180 is the
// server's ceiling and not a round number chosen here: the raw events
// behind the outcome and miss counts are pruned after it, so a longer
// window would answer with less than it was asked for (design doc 0069
// §3), and asking for one is a 400.
export const STATS_WINDOWS = [7, 30, 90, 180];
// loaded and cursor walk the draft queue a page at a time (design doc
// 0050 §2.1): the queue is a ledger, so it has an end rather than a cap.
// days is what the loop's numbers are asked about; prefix scopes both
// the numbers and the draft queue below them, so one control answers
// "how is my subtree doing, and what of it is waiting on me". open is the
// draft in the reading pane, kept across a visit to its page.
export const review = { loaded: [], cursor: '', days: 30, prefix: '', open: '' };

export function viewReview() {
  view.innerHTML = `
    <h1 class="section-title">レビュー</h1>
    <div class="read-only-note">読み取り専用のため、検証と却下はできません。</div>
    <div class="queue-bar">
      <nav id="queue-strip" class="queue-tabs" aria-label="レビュー待ちの種類">${queueStrip()}</nav>
      <label class="check queue-scope">対象のパス
        <input type="text" id="loop-prefix" list="loop-dirs" placeholder="全体" aria-label="対象のパス"
               title="このパスにあるナレッジだけを表示し、集計します(例: teams/growth)"
               value="${esc(review.prefix)}"></label>
      <datalist id="loop-dirs"></datalist>
    </div>
    <div class="agent-only" id="triage">
      <div class="toolbar">
        <button id="triage-run" class="btn">エージェントに棚卸しを依頼</button>
      </div>
      <div id="triage-out"></div>
    </div>
    <div class="review-cols">
      <div id="review-results">${LOADING}</div>
      <article id="review-read" class="reading" tabindex="-1" aria-label="選択した draft" hidden></article>
      <aside id="review-rule" class="ruling" aria-label="検証と却下" hidden></aside>
    </div>
    <section class="loop-numbers">
      <div class="toolbar">
        <h2 class="section-title flush">利用状況</h2>
        <label class="check nowrap"><span class="sr-only">集計期間</span>
          <select id="loop-days" aria-label="集計期間">${STATS_WINDOWS.map(d =>
            `<option value="${d}"${d === review.days ? ' selected' : ''}>直近 ${d} 日</option>`).join('')}</select></label>
      </div>
      <div id="loop-stats"></div>
    </section>`;
  // The directories the tree has loaded, offered as completions — the
  // same list the move dialog completes against, and the reason the
  // scope is typed as a path rather than picked from a fixed menu:
  // which prefixes mean a team is the base's own business.
  $('#loop-dirs').innerHTML = knownDirs().map(p => `<option value="${esc(p)}">`).join('');
  $('#loop-days').addEventListener('change', e => { review.days = Number(e.target.value); loadLoopStats(); });
  $('#loop-prefix').addEventListener('input', e => {
    review.prefix = e.target.value.replace(/^\/+|\/+$/g, '').trim();
    debounce(() => { loadLoopStats(); runReview(); }, 250);
  });
  $('#triage-run').addEventListener('click', runTriage);
  $('#review-results').addEventListener('click', pick);
  $('#review-rule').addEventListener('click', pick);
  refreshQueues();
  runReview();
  loadLoopStats();
}

// The agent's take on the loop, on the page where the person who rules
// already is (design doc 0142 §3). It follows the triage procedure the
// base itself holds — as a Skill a person has reviewed — and hands back
// one page; nothing it says has touched the base. The scope control
// above narrows it the way it narrows the numbers.
async function runTriage() {
  const btn = $('#triage-run'), out = $('#triage-out');
  btn.disabled = true;
  out.innerHTML = '<div class="empty">エージェントが棚卸しをしています。1〜2 分かかる場合があります。</div>';
  const scope = review.prefix ? `範囲は ${review.prefix} の下だけにして。` : '';
  try {
    const ans = await api('/api/v1/agent', {
      method: 'POST',
      body: { messages: [{ role: 'user', text: `棚卸しをして、裁定が必要なものを一覧にして。${scope}` }] },
    });
    const read = (ans.read || []).map(id =>
      `<a href="${esc(entryHash({ id }))}"><code>${esc(id)}</code></a>`).join(' ');
    out.innerHTML = `<div class="card triage-answer">${md(ans.text)}</div>`
      + (read ? `<div class="hint">参照したナレッジ: ${read}</div>` : '');
  } catch (e) {
    out.innerHTML = '';
    toast(failed('棚卸しの結果を取得できませんでした', e), 6000);
  } finally {
    btn.disabled = false;
  }
}

// The loop as the instance sees it (design doc 0069 §5), on the page
// where the person who runs it already is. A handful of numbers and the
// questions that came back empty — not a dashboard: what a curator can
// act on this morning, which is what the queues below are for.
//
// They come in two kinds and are read differently: a *state* is how the
// base stands right now, a *flow* is what happened inside the window
// (design doc 0069 §5 says which is which, field by field). The state is
// one sentence, and only the flow is the table the window control moves.
//
// sparkline draws the review trend: eight weeks of verifications, oldest
// first (design doc 0095). Inline SVG rather than a chart library — this
// is a curation surface and not a BI tool (design doc 0067 §1), and one
// shape with no axes is the whole of what it has to say: is reviewing
// picking up, holding, or stopping.
//
// Absent when the server sent no trend, which is a base nobody has ruled
// on yet — eight zeroes would read as "review stopped".
function sparkline(weeks) {
  if (!weeks || !weeks.length) return '';
  const peak = Math.max(...weeks.map(w => w.verifications), 1);
  const w = 13, gap = 3, h = 26;
  const bars = weeks.map((week, i) => {
    // A week with nothing still gets a mark, or a gap in the row reads
    // as missing data rather than as a week nobody reviewed anything.
    const tall = Math.max(2, Math.round((week.verifications / peak) * h));
    return `<rect class="spark-bar${week.verifications ? '' : ' zero'}"
      x="${i * (w + gap)}" y="${h - tall}" width="${w}" height="${tall}"
      ><title>${esc(week.from)} からの 1 週間: ${week.verifications} 件</title></rect>`;
  }).join('');
  const total = weeks.reduce((n, week) => n + week.verifications, 0);
  return `<figure class="spark">
    <svg viewBox="0 0 ${weeks.length * (w + gap) - gap} ${h}" width="${weeks.length * (w + gap) - gap}"
         height="${h}" role="img" aria-label="直近 ${weeks.length} 週の検証数、古い順: ${
      weeks.map(week => week.verifications).join('、')}">${bars}</svg>
    <figcaption>週ごとの検証数(直近 ${weeks.length} 週、計 ${total} 件)</figcaption>
  </figure>`;
}

export async function loadLoopStats() {
  const out = $('#loop-stats');
  if (!out) return;
  // The window and the scope are both parameters the stats call already
  // takes, so asking a narrower question adds nothing to the wire. days
  // is sent only when it is not the server's own default, which keeps
  // the plain "how is it going" call the same one it always was.
  const p = new URLSearchParams();
  if (review.days !== 30) p.set('days', review.days);
  if (review.prefix) p.append('prefix', review.prefix);
  const query = p.toString();
  // Rapid changes to either control leave earlier answers in flight; the
  // last one asked for is the one drawn, whichever returns first.
  const my = loadLoopStats._seq = (loadLoopStats._seq || 0) + 1;
  let s;
  try { s = await api('/api/v1/stats' + (query ? '?' + query : '')); } catch (e) {
    if (my !== loadLoopStats._seq || out !== $('#loop-stats')) return;
    out.innerHTML = `<div class="error-banner" role="alert">${esc(failed('集計を読み込めませんでした', e))}</div>`;
    return;
  }
  if (my !== loadLoopStats._seq || out !== $('#loop-stats')) return;
  const trust = s.concepts?.trust || {};
  const confirmed = (trust['human-reviewed'] || 0) + (trust['machine-confirmed'] || 0);
  const gaps = (s.misses?.recording && !s.misses?.withheld) ? (s.misses.queries || []) : [];
  // Shown only when it happened. The counts above are the always-there
  // numbers; this is a fault in the measurement behind them, and a
  // permanent "0 lost" line would be one more thing to read past.
  const dropped = (s.dropped?.events ?? 0) + (s.dropped?.misses ?? 0);
  // Same rule, same reason: a fault in what search can see, drawn only
  // where it exists. A permanent "0 truncated" is one more line to read
  // past, and this one is worth stopping at — nothing else on any
  // surface says a concept is half in the index (design doc 0089).
  const truncated = s.embedding?.enabled ? (s.embedding.truncated ?? 0) : 0;
  // Every number keyed by a concept honors the scope — the tallies, the
  // queues, the verifications, the outcomes, the shape. `misses` does
  // not and cannot: a search no concept's words matched matched nothing
  // anywhere, so there is no id to scope it by (design doc 0141 §5.1). Wherever one
  // is drawn beside a scoped number, it says which it is.
  //
  // Which subtrees were counted is the server's answer, not this page's
  // request: a caller whose grants cover part of the bundle gets their
  // own numbers whether or not they picked a prefix here (design doc
  // 0123). `scope` absent means the whole bundle.
  const scoped = Array.isArray(s.scope);
  const withheld = !!s.misses?.withheld;
  out.innerHTML = `
    <p>ナレッジ ${s.concepts?.total ?? 0} 件(うち検証済み ${confirmed} 件)</p>
    <table class="kv counts">
      <caption>直近 ${s.window_days} 日の動き</caption>
      ${[
        ['新規ナレッジ', s.concepts?.created ?? 0],
        ['検証', s.review?.verifications ?? 0],
        ['成功の報告', s.outcomes?.worked ?? 0],
        ['失敗の報告', s.outcomes?.failed ?? 0],
        ['利用されたナレッジ', s.outcomes?.concepts_used ?? 0],
        ['結果の報告があったナレッジ', s.outcomes?.concepts_reported ?? 0],
        [`キーワードが一致しなかった検索${withheld ? '(非公開)' : (scoped ? '(全体)' : '')}`, (withheld || !s.misses?.recording) ? '–' : (s.misses.count ?? 0)],
      ].map(([k, n]) => `<tr><td class="k">${k}</td><td class="n">${n}</td></tr>`).join('')}
    </table>` + sparkline(s.review?.weekly) + (dropped ? `
    <p class="review-note">
      直近 ${s.window_days} 日の利用のうち、少なくとも ${dropped} 件を記録できませんでした。上の数値には含まれていません。</p>` : '') + (truncated ? `
    <p class="review-note">
      本文が長い ${truncated} 件(${s.embedding.vectors} 件中)は、後半が意味検索の対象になっていません。ナレッジを分割してください。</p>` : '') + (gaps.length ? `
    <details class="review-gaps">
      <summary class="muted-summary">キーワードが一致しなかった検索</summary>
      <p class="gaps-lead">直近 ${s.window_days} 日の検索語です(検索回数の多い順)。</p>
      ${gaps.map(g => `<div class="gap-row">
        <span class="badge">${g.count} 回</span>
        <a href="#/search" class="mono" data-gap="${esc(g.query)}">${esc(g.query)}</a></div>`).join('')}
    </details>` : '');
  // The strip is drawn from this same answer, so its depths narrow with
  // the band and the draft list around it (QueueCounts takes the same
  // filter the feeds take, design doc 0049). A scoped count has to lead
  // to a scoped feed, so the links carry the prefix into the search view.
  const strip = $('#queue-strip');
  if (strip) {
    strip.innerHTML = queueStrip(s.queues);
    if (review.prefix) {
      strip.querySelectorAll('a[href^="#/search/"]').forEach(a =>
        a.addEventListener('click', () => { explore.prefix = review.prefix; }));
    }
  }
  // A gap is a question; clicking it asks it again, which is how a
  // curator sees what is there before writing what is not.
  out.querySelectorAll('[data-gap]').forEach(a => a.addEventListener('click', () => {
    explore.q = a.dataset.gap;
    explore.failedFeed = explore.ageFeed = explore.expiredFeed = false;
  }));
}

export function isStaleDraft(h) {
  const age = daysSince(h.created_at);
  return ((h.usage && h.usage.search_hits) || 0) === 0 && age !== null && age >= STALE_DAYS;
}

// append reads the next page of the queue and keeps the cards already on
// screen; every other call starts it over.
export async function runReview(append = false) {
  const out = $('#review-results');
  if (!out) return;
  const my = runReview._seq = (runReview._seq || 0) + 1;
  const limit = 100;
  let url = '/api/v1/search?sort=usage&status=draft&limit=' + limit;
  // The scope control above narrows this queue too, so the numbers and
  // the cards under them answer about the same subtree.
  if (review.prefix) url += '&prefix=' + encodeURIComponent(review.prefix);
  if (append && review.cursor) url += '&cursor=' + encodeURIComponent(review.cursor);
  else { review.loaded = []; review.cursor = ''; }
  try {
    const page = await api(url);
    if (my !== runReview._seq || out !== $('#review-results')) return; // stale response
    review.loaded = review.loaded.concat(page.hits || []);
    review.cursor = page.cursor || '';
    drawQueue();
    if (append) return;
    const first = review.loaded.find(h => h.id === review.open) || review.loaded[0];
    review.open = '';
    for (const sel of ['#review-read', '#review-rule']) $(sel).hidden = !first;
    if (!first) return;
    $('#review-read').innerHTML = '<div class="empty">draft を選ぶと、ここに内容を表示します。</div>';
    $('#review-rule').innerHTML = '';
    if (beside(null, $('#review-read'))) openDraft(first);
  } catch (e) {
    if (my !== runReview._seq || out !== $('#review-results')) return;
    out.innerHTML = `<div class="error-banner" role="alert">${esc(failed('レビュー待ちの一覧を読み込めませんでした', e))}</div>`;
  }
}

function drawQueue() {
  const out = $('#review-results'), list = review.loaded;
  if (!list.length) {
    out.innerHTML = `<div class="empty">レビュー待ちの draft はありません。</div>`;
    return;
  }
  const days = list.map(h => h.usage?.recent?.days).find(Boolean);
  out.innerHTML = `<p class="hint list-order">参照回数の多い順${days ? `(直近 ${days} 日)` : ''}</p>`
    + list.map(reviewCard).join('')
    + (review.cursor
      ? `<div class="truncation-note">draft ${list.length} 件を表示しています。<a href="#" id="review-more">さらに読み込む</a></div>`
      : '');
  $('#review-more')?.addEventListener('click', e => { e.preventDefault(); runReview(true); });
  markOpen();
}

function markOpen() {
  document.querySelectorAll('#review-results .card').forEach(row =>
    row.querySelector('.title').toggleAttribute('aria-current', row.dataset.id === review.open));
}

// pick opens a draft beside the queue instead of leaving for its page: a
// row, or a link in the ruling column to a draft that is in the queue.
// Where the pane has no room (reading.js, beside) the row is the link it
// always was.
function pick(e) {
  if (!beside(e, $('#review-read')) || getSelection().toString()) return;
  const a = e.target.closest('a');
  const row = e.target.closest('.card[data-id]');
  if (a ? !a.matches('.title') : !row) return;
  const h = review.loaded.find(d => d.id === (row ? row.dataset.id : idFromHash(a.getAttribute('href'))));
  if (!h) return;
  e.preventDefault();
  e.stopPropagation(); // the row's own navigation (router.js)
  openDraft(h, true);
}

// openDraft draws one draft whole, and what a curator may do about it.
// The body comes from the newest revision and not from a read of the
// concept: a read counts as somebody using it, and the queue is ordered
// by that count, so reviewing a draft must not move it.
async function openDraft(h, chosen = false) {
  const read = $('#review-read'), rule = $('#review-rule');
  review.open = h.id;
  markOpen();
  read.innerHTML = LOADING;
  rule.innerHTML = '';
  if (chosen) {
    const cols = read.parentElement;
    if (cols.getBoundingClientRect().top < 0) cols.scrollIntoView();
    read.focus({ preventScroll: true });
  }
  const stale = () => review.open !== h.id || read !== $('#review-read');
  let doc;
  try {
    doc = (await api(conceptURL(h.id) + '?history&limit=1')).revisions[0].document;
  } catch (e) {
    if (!stale()) read.innerHTML = `<div class="error-banner" role="alert">${esc(failed('内容を読み込めませんでした', e))}</div>`;
    return;
  }
  if (stale()) return;
  read.innerHTML = readingHTML(h, doc, { under: `<p class="meta">${madeBy(h)}</p>`, mark: wholeStamp('unverified') });
  rule.innerHTML = rulingHTML(h);
  $('#rule-verify').addEventListener('click', () => verify(h));
  $('#rule-reject').addEventListener('click', () => reject(h));
  const first = await draftsLinkedFrom(h, read);
  if (!stale() && first.length && $('#rule-first')) {
    $('#rule-first').innerHTML = `<h2>先に検証するもの</h2>
      <p>この内容からリンクしている、未検証の draft です。</p>
      <ul>${first.map(d => `<li><a class="title" href="${entryHash(d)}">${esc(displayTitle(d))}</a></li>`).join('')}</ul>`;
  }
}

function rulingHTML(h) {
  const u = h.usage || {}, r = u.recent || {};
  return `<div id="rule-first"></div>
    <div class="ruling-acts write-only">
      <button type="button" class="btn primary" id="rule-verify" title="表示中の内容を、検証済みとして記録します">検証…</button>
      <button type="button" class="btn danger" id="rule-reject" title="誤りの理由を残して、このナレッジを却下します">却下…</button>
    </div>
    <dl>
      <dt>型</dt><dd title="${esc(h.type)}">${esc(typeLabel(h.type))}</dd>
      <dt>参照</dt><dd>${r.fetches || 0} 回${r.days ? `(直近 ${r.days} 日)` : ''}</dd>
      ${u.worked || u.failed ? `<dt>報告</dt><dd>${outcomes(u)}</dd>` : ''}
    </dl>`;
}

// draftsLinkedFrom answers with the drafts the body links to. Confirming
// a concept whose terms nobody has confirmed is the mistake the queue's
// order does not show.
async function draftsLinkedFrom(h, read) {
  const ids = new Set([...read.querySelectorAll('.md a[href^="#/k/"]')].map(a => idFromHash(a.getAttribute('href'))));
  ids.delete(h.id);
  if (!ids.size) return [];
  const q = new URLSearchParams([...[...ids].slice(0, 20).map(id => ['prefix', id]),
    ['status', 'draft'], ['trust', 'unverified'], ['limit', '100']]);
  try {
    return ((await api('/api/v1/search?' + q)).hits || []).filter(d => ids.has(d.id));
  } catch { return []; }
}

async function verify(h) {
  if (!await askVerify(h.id, { draft: true })) return;
  try {
    const v = await verifyEntry(h.id, h.content_hash);
    toast('検証し、ステータスを stable に変更しました。');
    ruled(h, wholeStamp(v.summary.trust, v.observed, { pressed: true }));
  } catch (e) {
    if (e.code === 'precondition_failed') {
      toast('この画面を開いた後に内容が更新されたため、検証できませんでした。最新の内容を表示したので、確認してからもう一度検証してください。');
      runReview();
      return;
    }
    toast(failed('検証できませんでした', e), 6000);
  }
}

async function reject(h) {
  const note = await askRejectNote(h.id);
  if (note === null) return;
  try {
    await rejectEntry(h.id, note);
    toast('却下しました。');
    refreshTree();
    ruled(h, rejectedMark());
  } catch (e) { toast(failed('却下できませんでした', e), 6000); }
}

// ruled takes the draft off the queue and leaves its text up with the
// mark on it, so the person sees what they did before the next one.
function ruled(h, mark) {
  const at = review.loaded.findIndex(d => d.id === h.id);
  if (at >= 0) review.loaded.splice(at, 1);
  if (!$('#review-results')) return; // the person has moved to another view
  loadLoopStats();
  // The last row of a page is not the last of the queue.
  if (!review.loaded.length && review.cursor) { runReview(); return; }
  drawQueue();
  if (review.open !== h.id) return;
  $('#review-read .stamp.whole')?.remove();
  $('#review-read .reading-head').insertAdjacentHTML('beforeend', mark);
  const next = review.loaded[at] || review.loaded[0];
  $('#review-rule').innerHTML = next
    ? '<div class="ruling-acts"><button type="button" class="btn primary" id="rule-next">次の draft</button></div>'
    : '<p>draft のレビューはすべて終わりました。</p>';
  $('#rule-next')?.addEventListener('click', () => openDraft(next, true));
  $('#rule-next')?.focus();
}

const outcomes = u => `成功 ${u.worked || 0} 件、失敗 ${u.failed || 0} 件`;

function madeBy(h) {
  const who = actorStr(h.created_by);
  const age = daysSince(h.created_at);
  return (who ? `${esc(who)} が` : '') + (age === null ? '作成' : `${age > 1 ? ' ' : ''}${esc(fmtAge(age))}${age > 1 ? 'に' : ''}作成`);
}

export function reviewCard(h) {
  const u = h.usage || {};
  // The recent count leads, because it is what put this card where it
  // is: the feeds rank on the window and break ties on the lifetime
  // total (design doc 0090). Showing only the total made the order look
  // wrong — a concept read twenty times last year sitting under one read
  // three times last week. The window is the server's own (90 days),
  // not the period chosen for the numbers further down, so the line says
  // its days and calls the rest 累計 — read beside a 30-day selector, a
  // bare 「直近 90 日」 looked like a mistake.
  const r = u.recent || {};
  //
  // One figure on the row, the one the order stands on, in the column at
  // its end so the list can be read down it; the lifetime totals are its
  // tooltip. The window it counts is said once, above the list.
  const usage = `<span class="meta" title="累計: 参照 ${u.fetches || 0} 回、検索結果への表示 ${u.search_hits || 0} 回">参照 ${r.fetches || 0} 回</span>`;
  const meta = [madeBy(h), u.worked || u.failed ? outcomes(u) : ''].filter(Boolean).join('、');
  return `<article class="card hit" data-id="${esc(h.id)}" data-version="${esc(h.content_hash || '')}" data-href="${entryHash(h)}">
    <div class="hit-name">
      <div class="head">
        <a class="title" href="${entryHash(h)}" title="ochakai://${esc(h.id)}">${esc(displayTitle(h))}</a>
        ${isStaleDraft(h) ? `<span class="status-word other" title="作成から ${STALE_DAYS} 日以上、検索結果に一度も表示されていません">検索表示なし</span>` : ''}
      </div>
      ${rowMeta(h)}
    </div>
    <div class="row-side">${tierCell(h)}${usage}</div>
    <div class="hit-text">
      ${h.description ? descHTML(h.description) : ''}
      <div class="meta">${meta}</div>
      ${cardThumbs(h)}
    </div>
  </article>`;
}
