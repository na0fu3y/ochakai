// Seeding from BigQuery (design doc 0148): the page reads one dataset's
// schema as the person — the same sign-in, the same read-only scope and
// the same billing cap as a query the agent proposed (0142 §4) — turns
// it into draft table concepts exactly as `ochakai seed` does, and writes
// each one with the ordinary PUT. The server runs nothing and learns
// nothing new: what reaches it is a draft, as if the person had typed it.

import { AGENT_CLIENT, AGENT_PROJECT, PROXY_RUNS, api, toast } from '../api.js';
import { $, view } from '../dom.js';
import { esc } from '../escape.js';
import { causeOf, failed as failedText, idPath } from '../format.js';
import { parseSource, project, schemaQuery } from '../seed.js';
import { MAX_BYTES_BILLED, PROJECT_KEY, fmtBytes, runAll, signIn } from '../sql.js';

// Rows one listing may hold. A dataset of 92 tables is about 2,000 rows;
// past this the person narrows to a table rather than seeding a
// warehouse's worth of drafts nobody will get round to reviewing.
const MAX_ROWS = 50_000;

let pending = null; // { source, concepts } read and not yet written

function billing() {
  if (AGENT_PROJECT) return AGENT_PROJECT;
  try { return localStorage.getItem(PROJECT_KEY) || ''; } catch { return ''; }
}

export function viewSeed() {
  pending = null;
  const runs = AGENT_CLIENT || PROXY_RUNS;
  view.innerHTML = `
    <h1 class="section-title">BigQuery からの取り込み</h1>
    <p class="seed-lead">データセットのスキーマを読み取り、テーブルごとに draft のナレッジを作成します。テーブルの用途と列の注意点は、レビューで追記してください。</p>
    ${runs ? FORM() : `<p class="seed-off">この環境では、BigQuery への接続が設定されていません。環境変数 <code>OCHAKAI_OAUTH_CLIENT_ID</code> を設定するか、ローカルで <code>ochakai ui</code> または <code>ochakai seed</code> を実行してください。</p>`}
    <div id="seed-result"></div>`;
  $('#seed-form')?.addEventListener('submit', e => { e.preventDefault(); read(); });
}

const FORM = () => `
    <form id="seed-form" class="seed-form">
      <label>データセットまたはテーブル <input type="text" id="seed-source" required placeholder="bigquery-public-data.thelook_ecommerce" autocomplete="off" spellcheck="false"></label>
      <div class="hint">末尾に <code>*</code> を付けると、名前が前方一致するテーブルを指定できます(例: <code>events_*</code>)。日付別のテーブルは 1 件にまとめます。自分の Google アカウントの権限で読み取ります。</div>
      ${AGENT_PROJECT ? '' : `<label>課金先のプロジェクト <input type="text" id="seed-billing" required placeholder="my-project" value="${esc(billing())}" spellcheck="false"></label>
      <div class="hint">クエリを実行するプロジェクトです。一般公開データセットを読み取る場合も必要です。</div>`}
      <label>保存先のディレクトリ <input type="text" id="seed-prefix" value="tables" spellcheck="false"></label>
      <div class="hint"><code>tables/データセット名/テーブル名</code> のように保存されます。</div>
      <div><button class="btn" type="submit" id="seed-read">スキーマを読み込む</button></div>
    </form>`;

async function read() {
  const out = $('#seed-result');
  let source;
  try { source = parseSource($('#seed-source').value); } catch (e) { toast(e.message, 6000); return; }
  const proj = AGENT_PROJECT || $('#seed-billing').value.trim();
  if (!proj) { toast('課金先のプロジェクトを入力してください。'); return; }
  if (!AGENT_PROJECT) {
    try { localStorage.setItem(PROJECT_KEY, proj); } catch { /* remembered for this visit only */ }
  }
  const prefix = $('#seed-prefix').value.trim().replace(/^\/+|\/+$/g, '');
  const btn = $('#seed-read');
  btn.disabled = true;
  btn.textContent = '読み込み中…';
  try {
    const tok = PROXY_RUNS ? null : await signIn(AGENT_CLIENT);
    const res = await runAll(tok, proj, schemaQuery(source), MAX_ROWS);
    const concepts = project(res.rows, { project: source.project, prefix });
    if (!out.isConnected) return;
    if (!concepts.length) {
      out.innerHTML = '<div class="empty">テーブルが見つかりませんでした。データセット名と閲覧権限を確認してください。</div>';
      return;
    }
    pending = { source, concepts };
    drawPreview(res.bytes);
  } catch (e) {
    if (out.isConnected) out.innerHTML = `<div class="error-banner" role="alert">${esc(failedText('スキーマを読み込めませんでした', e))}</div>`;
  } finally {
    btn.disabled = false;
    btn.textContent = 'スキーマを読み込む';
  }
}

function drawPreview(bytes) {
  const { concepts } = pending;
  const folded = concepts.filter(c => c.shards).length;
  const rows = concepts.map(c => `<tr><td class="mono">${esc(c.id)}</td><td class="num">${c.columns}</td><td>${c.shards ? `${c.shards} 日分を統合` : ''}</td></tr>`).join('');
  $('#seed-result').innerHTML = `
    <div class="hint">${concepts.length} 件${folded ? `(うち ${folded} 件は日付別テーブルを統合)` : ''}、スキャン量 ${esc(fmtBytes(bytes))}(上限 ${esc(fmtBytes(MAX_BYTES_BILLED))})</div>
    <div class="ask-table"><table><thead><tr><th>作成するナレッジ</th><th class="num">列数</th><th></th></tr></thead><tbody>${rows}</tbody></table></div>
    <p class="hint">既存のナレッジは上書きしません。</p>
    <div class="write-only"><button class="btn" id="seed-write">draft として作成(${concepts.length} 件)</button></div>
    <div id="seed-progress"></div>`;
  $('#seed-write').addEventListener('click', write);
}

// write puts each draft with If-None-Match: *, one at a time, as
// `ochakai import` does. An occupied address is left alone and counted:
// a table somebody already described must not be reset to its schema.
async function write() {
  const { source, concepts } = pending;
  const btn = $('#seed-write');
  const progress = $('#seed-progress');
  btn.disabled = true;
  let created = 0, kept = 0;
  const failed = [];
  for (const [i, c] of concepts.entries()) {
    if (!progress.isConnected) return;
    progress.textContent = `${i + 1} / ${concepts.length}…`;
    try {
      await api(`/api/v1/bundle/${idPath(c.id)}.md`, { method: 'PUT', doc: c.document, onlyIfAbsent: true });
      created++;
    } catch (e) {
      if (e.code === 'already_exists') kept++;
      else failed.push({ id: c.id, message: causeOf(e) });
    }
  }
  const dir = concepts[0].id.split('/').slice(0, -1).join('/');
  progress.innerHTML = `
    <p>${created} 件の draft を作成しました。${kept ? `既存の ${kept} 件は変更していません。` : ''}</p>
    ${failed.length ? `<div class="error-banner" role="alert">${failed.length} 件を作成できませんでした。<ul>${failed.map(f => `<li><span class="mono">${esc(f.id)}</span>: ${esc(f.message)}</li>`).join('')}</ul></div>` : ''}
    <p class="home-links"><a href="#/dir/${idPath(dir)}">${esc(dir)} を開く</a><a href="#/review">レビューを開く</a>${document.body.classList.contains('has-agent') ? `<a href="#/ask" data-ask="${esc(`${concepts[0].id} の説明文の下書きを手伝ってください`)}">エージェントと説明文を書く</a>` : ''}</p>`;
  // The agent's link opens the conversation with the first table's
  // request already written (design doc 0149): what the person came to
  // do next, a click away, with the words in the box to change.
  progress.querySelector('[data-ask]')?.addEventListener('click', e => {
    try { sessionStorage.setItem('ochakai.ask.prefill', e.currentTarget.dataset.ask); } catch { /* the box starts empty */ }
  });
  pending = { source, concepts: [] };
}
