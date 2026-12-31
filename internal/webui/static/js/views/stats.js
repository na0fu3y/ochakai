// The loop's own numbers, and the agent asked to take stock of the base.
// They have a page of their own: the one that rules on what is waiting is
// opened to empty it, and three of these numbers are what it needs beside
// it.

import { api, toast } from '../api.js';
import { $, view } from '../dom.js';
import { esc } from '../escape.js';
import { entryHash, failed } from '../format.js';
import { md } from '../markdown.js';
import { explore } from './explore.js';
import { drawSide, review } from './review.js';

// The windows the flow numbers can be asked about — `days` on the stats
// call, whose default is the 30 this page opens with. 180 is the
// server's ceiling and not a round number chosen here: the raw events
// behind the outcome and miss counts are pruned after it, so a longer
// window would answer with less than it was asked for (design doc 0069
// §3), and asking for one is a 400.
export const STATS_WINDOWS = [7, 30, 90, 180];

export function viewStats() {
  view.innerHTML = `
    <div class="toolbar">
      <h1 class="section-title flush">利用状況</h1>
      <label class="check nowrap"><span class="sr-only">集計期間</span>
        <select id="loop-days" aria-label="集計期間">${STATS_WINDOWS.map(d =>
          `<option value="${d}"${d === review.days ? ' selected' : ''}>直近 ${d} 日</option>`).join('')}</select></label>
      <span id="loop-scope" class="hint"></span>
    </div>
    <div id="loop-stats"></div>
    <div class="agent-only" id="triage">
      <div class="toolbar">
        <button id="triage-run" class="btn">エージェントに棚卸しを依頼</button>
      </div>
      <div id="triage-out"></div>
    </div>`;
  $('#loop-days').addEventListener('change', e => { review.days = Number(e.target.value); loadLoopStats(); });
  drawSide('stats', loadLoopStats);
  $('#triage-run').addEventListener('click', runTriage);
  loadLoopStats();
}

// The agent's take on the loop, on the page where the person who rules
// already is (design doc 0142 §3). It follows the triage procedure the
// base itself holds — as a Skill a person has reviewed — and hands back
// one page; nothing it says has touched the base. The path in
// the sidebar narrows it the way it narrows the numbers.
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
  $('#loop-scope').textContent = review.prefix ? `対象: ${review.prefix}` : '';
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
  // A gap is a question; clicking it asks it again, which is how a
  // curator sees what is there before writing what is not.
  out.querySelectorAll('[data-gap]').forEach(a => a.addEventListener('click', () => {
    explore.q = a.dataset.gap;
    explore.ageFeed = false;
  }));
}
