// What is waiting for a person: agents' drafts, what was reported wrong,
// what is past its expiry, and what changed after it was verified — in
// one list, with the text of the one being ruled on beside it and the
// rulings under that.
//
// A ruling is made here with one press and no question asked, and the
// next concept opens at once. What the draft itself asks (questions.js)
// has to be answered first.

import { recordDelete, recordVerify } from '../actions.js';
import { api } from '../api.js';
import { staleWord, tierMark } from '../cards.js';
import { DELETE_REASON } from '../dialog.js';
import { $, LOADING, view } from '../dom.js';
import { esc } from '../escape.js';
import {
  actorStr, conceptLogHash, conceptURL, daysSince, displayTitle, entryHash, failed, fmtAge, fmtDate, idPath,
} from '../format.js';
import { pressed } from '../keys.js';
import { descHTML, md } from '../markdown.js';
import { questionsIn, withoutQuestions } from '../questions.js';
import { bodyOf, idFromHash, resolvers } from '../reading.js';
import { failedNoteHTML, failedSince } from '../reports.js';
import { mayRemove, mayVerify } from '../rights.js';
import { knownDirs } from '../tree.js';
import { typeLabel } from '../vocab.js';
import { debounce } from './explore.js';

// A draft no search has shown, older than this, is said to be so on its
// row: nobody is finding it, and it is a candidate to drop.
export const STALE_DAYS = 14;

// The four queues, in the order the inbox asks for them. count is the
// name the stats call has for the depth of each.
const QUEUES = {
  drafts: { hash: '#/review/drafts', label: '下書き', count: 'drafts', sort: 'usage', only: '&status=draft' },
  'reported-wrong': { hash: '#/search/reported-wrong', label: '失敗の報告', count: 'failed', sort: 'failed', order: '失敗の報告が多い順' },
  stale: { hash: '#/search/stale', label: '期限切れ', count: 'stale_after', sort: 'stale_after', order: '確認期限の早い順' },
  // Confirmed once, then edited or moved: no verification stands for the
  // current content (design doc 0138). Those with no verification at all
  // come after them in the same order, and are not this queue's.
  edited: { hash: '#/search/edited', label: '検証後に変更', count: 'edited', sort: 'verified_at', only: '&trust=unverified', order: '最後に検証した日の古い順' },
};
const PAGE = 100;

// queue is '' for the inbox, which is all four. items is what the server
// has said is waiting, as {h, why: Set of queue names}; cursors is where
// each queue goes on. open is the concept on the right, kept across a
// visit to another page, and asked is one another page sends the person
// here to answer for. editing is the one the person went from here to edit,
// and the address of the queue to come back to. prefix narrows the queues and the numbers, here and
// on 利用状況; days is what that page's numbers are asked about.
export const review = {
  queue: '', items: [], cursors: {}, answers: new Map(), open: '', asked: '', editing: null, days: 30, prefix: '',
};

// What is on the right: {item, document, questions, note}, or null while
// it is still being read.
let current = null;

// The concepts whose ruling the server has not answered yet: no longer
// waiting for a person, whatever a queue read meanwhile says.
const sending = new Set();

const visible = () => ordered(review.items.filter(it => !sending.has(it.h.id)));
const more = () => Object.keys(review.cursors).length > 0;

// Only two of the queues say how often a concept is read, so only those
// can be put in that order; the rest follow, the longest waiting first.
const counted = it => it.why.has('drafts') || it.why.has('reported-wrong');
const fetches = it => it.h.usage?.recent?.fetches || 0;
const since = it => Date.parse(it.why.has('stale') ? it.h.stale_after : it.h.verified_at) || 0;
function ordered(items) {
  if (review.queue) return items;
  return [
    ...items.filter(counted).sort((a, b) => fetches(b) - fetches(a)),
    ...items.filter(it => !counted(it)).sort((a, b) => since(a) - since(b)),
  ];
}

// drawSide writes the sidebar of 確認 and of 利用状況: the kinds of work
// waiting, that page, and the path both are narrowed to. at is the row
// the page on screen is.
//
// The directories the tree has loaded are offered as completions, and
// the scope is typed as a path rather than picked from a fixed menu:
// which prefixes mean a team is the base's own business.
export function drawSide(at, redraw) {
  const row = (key, hash, label) => `<li><a href="${hash}"${key === at ? ' aria-current="page"' : ''}>${label}${
    QUEUES[key] ? `<span class="n" data-count="${key}"></span>` : ''}</a></li>`;
  $('#side-view').innerHTML = `
    <nav class="review-side" aria-label="確認待ちの種類"><ul>
      ${row('', '#/review', 'すべて')}
      ${Object.entries(QUEUES).map(([key, q]) => row(key, q.hash, q.label)).join('')}
      ${row('stats', '#/review/stats', '利用状況')}
    </ul></nav>
    <label class="queue-scope">対象のパス
      <input type="text" id="loop-prefix" list="loop-dirs" placeholder="全体"
             title="このパスにあるナレッジだけを表示し、集計します(例: teams/growth)"
             value="${esc(review.prefix)}"></label>
    <datalist id="loop-dirs">${knownDirs().map(p => `<option value="${esc(p)}">`).join('')}</datalist>
    ${at === 'stats' ? '' : '<div id="review-numbers"></div>'}`;
  $('#loop-prefix').addEventListener('input', e => {
    review.prefix = e.target.value.replace(/^\/+|\/+$/g, '').trim();
    debounce(() => { redraw(); loadCounts(); }, 250);
  });
  loadCounts();
}

export function viewReview(queue = '') {
  review.queue = queue;
  review.items = [];
  review.cursors = {};
  current = null;
  view.innerHTML = `
    <div class="review">
      <h1 class="sr-only">確認</h1>
      <section class="review-list" id="review-list" aria-label="確認待ちの一覧">${LOADING}</section>
      <div class="review-doc">
        <div class="review-pos" id="review-pos" hidden></div>
        <article id="review-read" class="review-read" tabindex="-1" aria-label="選択したナレッジ">${LOADING}</article>
        <div class="review-bar" id="review-bar" hidden></div>
      </div>
    </div>`;
  drawSide(queue, load);
  $('.review').addEventListener('click', onClick);
  load();
}

const here = () => $('#review-read');

// How deep each queue is, and the three numbers that say whether the
// work is worth doing. The rest of them are on 利用状況.
async function loadCounts() {
  const my = loadCounts._seq = (loadCounts._seq || 0) + 1;
  let s;
  try {
    s = await api('/api/v1/stats' + (review.prefix ? '?prefix=' + encodeURIComponent(review.prefix) : ''));
  } catch { return; } // the queue itself says what is waiting
  if (my !== loadCounts._seq || !$('.review-side')) return;
  for (const [key, q] of Object.entries(QUEUES)) $(`.review-side [data-count="${key}"]`).textContent = s.queues?.[q.count] ?? '';
  const out = $('#review-numbers');
  if (!out) return; // 利用状況 has them in the page
  const missed = s.misses?.recording && !s.misses?.withheld ? s.misses.count ?? 0 : '–';
  out.innerHTML = `<h2>直近 ${s.window_days} 日</h2><dl>
    <dt>検証</dt><dd>${s.review?.verifications ?? 0}</dd>
    <dt>利用されたナレッジ</dt><dd>${s.outcomes?.concepts_used ?? 0}</dd>
    <dt>一致しなかった検索${Array.isArray(s.scope) ? '(全体)' : ''}</dt><dd>${missed}</dd></dl>`;
}

// add puts a page of one queue among the items. A concept can be waiting
// for more than one reason, and is one row whatever the number.
function add(key, hits) {
  for (const h of hits) {
    const had = review.items.find(it => it.h.id === h.id);
    if (!had) { review.items.push({ h, why: new Set([key]) }); continue; }
    had.why.add(key);
    // Only some of the queues send the counts.
    had.h = { ...had.h, ...h, usage: h.usage || had.h.usage };
  }
}

async function page(key) {
  const q = QUEUES[key];
  let url = `/api/v1/search?sort=${q.sort}${q.only || ''}&limit=${PAGE}`;
  if (review.prefix) url += '&prefix=' + encodeURIComponent(review.prefix);
  if (review.cursors[key]) url += '&cursor=' + encodeURIComponent(review.cursors[key]);
  const got = await api(url);
  let hits = got.hits || [], cursor = got.cursor || '';
  if (key === 'edited' && hits.some(h => !h.verified_at)) {
    hits = hits.filter(h => h.verified_at);
    cursor = '';
  }
  return { key, hits, cursor };
}

// load reads the queues from the top, or with append the next page of
// every one that has more. It answers whether the list moved.
async function load(append = false) {
  const my = load._seq = (load._seq || 0) + 1;
  const gone = () => my !== load._seq || !here();
  const keys = append ? Object.keys(review.cursors) : (review.queue ? [review.queue] : Object.keys(QUEUES));
  if (!append) { review.items = []; review.cursors = {}; }
  const got = await Promise.allSettled(keys.map(page));
  if (gone()) return false;
  const pages = got.filter(r => r.status === 'fulfilled').map(r => r.value);
  const refused = got.find(r => r.status === 'rejected');
  for (const { key, hits, cursor } of pages) {
    add(key, hits);
    if (cursor) review.cursors[key] = cursor; else delete review.cursors[key];
  }
  if (!append && review.asked) {
    const id = review.asked;
    review.asked = '';
    if (await fetchAsked(id)) review.open = id;
    if (gone()) return false;
  }
  drawList(refused ? failed('確認待ちの一覧を読み込めませんでした', refused.reason) : '');
  if (append) return pages.length > 0;
  const list = visible();
  openItem(list.find(it => it.h.id === review.open) || list[0]);
  return true;
}

// The concept another page sent the person here for, first in the list
// whether or not the first page of the queue had it.
async function fetchAsked(id) {
  let item = review.items.find(it => it.h.id === id);
  if (!item) {
    try {
      const { hits } = await api('/api/v1/search?limit=100&prefix=' + encodeURIComponent(id));
      const h = (hits || []).find(x => x.id === id);
      if (h) item = { h, why: new Set(h.status === 'draft' ? ['drafts'] : []) };
    } catch { /* the queue is still there to work down */ }
  }
  if (!item) return false;
  review.items = [item, ...review.items.filter(it => it !== item)];
  return true;
}

function drawList(error = '') {
  const out = $('#review-list');
  if (!out) return;
  const list = visible();
  const banner = error ? `<div class="error-banner" role="alert">${esc(error)}</div>` : '';
  if (!list.length) {
    out.innerHTML = banner; // the text beside it says that nothing waits
    return;
  }
  const days = list.map(it => it.h.usage?.recent?.days).find(Boolean);
  const byUse = `参照回数の多い順${days ? `(直近 ${days} 日)` : ''}`;
  const rows = items => `<ol>${items.map(rowHTML).join('')}</ol>`;
  const first = review.queue ? list : list.filter(counted), rest = review.queue ? [] : list.filter(it => !counted(it));
  out.innerHTML = banner
    + (first.length ? `<p class="review-order">${QUEUES[review.queue]?.order || byUse}</p>${rows(first)}` : '')
    + (rest.length ? `<p class="review-order">期限切れと検証後の変更(古い順)</p>${rows(rest)}` : '')
    + (more() ? '<p class="review-more"><button type="button" class="btn" data-more>さらに読み込む</button></p>' : '');
  markOpen();
}

// The path is said with the count and in place of it: where the sidebar is
// a drawer, the field that narrows the list is not on screen.
const within = () => (review.prefix ? `${esc(review.prefix)} の ` : '');
const nothing = () => (review.prefix ? `${esc(review.prefix)} に確認待ちはありません。` : '確認待ちはありません。');

function rowHTML(it) {
  const { h } = it, u = h.usage || {};
  return `<li><a href="${entryHash(h)}" data-id="${esc(h.id)}">
    <span class="t">${esc(displayTitle(h))}</span>
    ${counted(it) ? `<span class="n" title="累計: 参照 ${u.fetches || 0} 回、検索結果への表示 ${u.search_hits || 0} 回">${fetches(it)} 回</span>` : ''}
    <span class="w">${whyLine(it)}</span></a></li>`;
}

function whyLine({ h, why }) {
  const u = h.usage || {}, out = [];
  if (why.has('reported-wrong')) out.push(`失敗の報告 ${u.failed || 0} 件`);
  if (why.has('stale')) out.push(staleWord(h));
  if (why.has('edited')) out.push('検証後に変更');
  if (h.status === 'draft') out.push(madeBy(h));
  if (why.has('drafts') && isUnseenDraft(h)) {
    out.push(`<span title="作成から ${STALE_DAYS} 日以上、検索結果に一度も表示されていません">検索表示なし</span>`);
  }
  return out.filter(Boolean).join('、');
}

function isUnseenDraft(h) {
  const age = daysSince(h.created_at);
  return !h.usage?.search_hits && age !== null && age >= STALE_DAYS;
}

function madeBy(h) {
  const who = actorStr(h.created_by);
  const age = daysSince(h.created_at);
  return (who ? `${esc(who)} が` : '') + (age === null ? '作成' : `${age > 1 ? ' ' : ''}${esc(fmtAge(age))}${age > 1 ? 'に' : ''}作成`);
}

function markOpen() {
  document.querySelectorAll('#review-list a[data-id]').forEach(a => {
    if (a.dataset.id !== review.open) { a.removeAttribute('aria-current'); return; }
    a.setAttribute('aria-current', 'true');
    a.scrollIntoView({ block: 'nearest' });
  });
  const list = visible(), at = list.findIndex(it => it.h.id === review.open);
  const pos = $('#review-pos');
  pos.hidden = at < 0;
  pos.innerHTML = at < 0 ? '' : `<span>${within()}${list.length} 件${more() ? '以上' : ''}中 ${at + 1} 件目</span>${steps(at, list.length)}`;
}

const steps = (at, n) => `<button type="button" class="btn quiet" data-step="-1" aria-label="前のナレッジ"${at > 0 ? '' : ' disabled'}>前<kbd aria-hidden="true">K</kbd></button>
  <button type="button" class="btn quiet" data-step="1" aria-label="次のナレッジ"${at < n - 1 || more() ? '' : ' disabled'}>次<kbd aria-hidden="true">J</kbd></button>`;

// openItem draws one concept whole, and what a curator may do about it.
// The body comes from the newest revision and not from a read of the
// concept: a read counts as somebody using it, and the queue is ordered
// by that count, so reviewing a draft must not move it.
async function openItem(item, chosen = false) {
  const read = here();
  current = null;
  review.open = item ? item.h.id : '';
  markOpen();
  $('#review-bar').hidden = true;
  read.innerHTML = item ? LOADING : `<div class="empty">${nothing()}</div>`;
  if (chosen) {
    read.focus({ preventScroll: true });
    read.scrollIntoView({ block: 'start' });
  }
  if (!item) return;
  const { h } = item;
  const my = openItem._seq = (openItem._seq || 0) + 1;
  const gone = () => my !== openItem._seq || read !== here();
  const usage = item.why.has('reported-wrong') ? api('/api/v1/usage/' + idPath(h.id)).catch(() => null) : null;
  let revision;
  try {
    revision = (await api(conceptURL(h.id) + '?history&limit=1')).revisions[0];
  } catch (e) {
    if (!gone()) read.innerHTML = `<div class="error-banner" role="alert">${esc(failed('内容を読み込めませんでした', e))}</div>`;
    return;
  }
  const u = await usage;
  if (gone()) return;
  const { questions, note, rest } = questionsIn(bodyOf(revision.document));
  current = { item, document: revision.document, questions, note };
  const { resolveFile, resolveEntry } = resolvers(h.id, h.files);
  read.innerHTML = `
    <div class="read-only-note">読み取り専用のため、検証と削除はできません。</div>
    ${canVerify(h) ? '' : `<p class="hint write-only">${canDelete(h) ? '検証' : '検証と削除'}には「承認」の権限が必要です。</p>`}
    <p class="reading-path"><span title="型: ${esc(h.type)}">${esc(typeLabel(h.type))}</span> <a class="mono" href="${entryHash(h)}">${esc(h.id)}</a></p>
    <h2>${esc(displayTitle(h))}</h2>
    <p class="meta">${[tierMark(h), h.status === 'draft' ? madeBy(h) : confirmed(h)].filter(Boolean).join(' ')}</p>
    ${reasonsHTML(item, u)}
    ${h.description ? descHTML(h.description, 'lead') : ''}
    ${rest ? `<div class="md">${md(rest, resolveFile, resolveEntry)}</div>` : ''}
    ${!h.description && !rest ? '<div class="empty">説明も本文もありません。</div>' : ''}
    <div id="review-questions"></div>
    <div id="review-first"></div>`;
  drawQuestions();
  drawBar();
  const first = await draftsLinkedFrom(h, read);
  if (gone() || !first.length) return;
  $('#review-first').innerHTML = `<h3>先に決めること</h3>
    <p>この内容からリンクしている、未検証の下書きです。</p>
    <ul>${first.map(d => `<li><a href="${entryHash(d)}" data-id="${esc(d.id)}">${esc(displayTitle(d))}</a></li>`).join('')}</ul>`;
}

// What this caller's grants let them rule on. The server sends when a
// concept was last verified whether or not an edit has voided it since.
const canVerify = h => mayVerify(h.id);
const canDelete = h => mayRemove(h.id, !!h.verified_at);

function confirmed(h) {
  const c = h.confirmation;
  return c?.at ? `${esc(actorStr(c.by))} が ${esc(fmtDate(c.at))}に検証` : '';
}

function reasonsHTML({ h, why }, usage) {
  const out = [];
  if (why.has('reported-wrong')) {
    out.push(`<p>使った人が、合わなかったと報告しています。</p>${
      failedNoteHTML(failedSince(usage?.reports, h.verified_at), '') || '<p>失敗の理由は記載されていません。</p>'}`);
  }
  if (why.has('stale')) {
    out.push(`<p>確認期限を過ぎています。${staleWord(h)}</p><p>編集画面で確認期限を更新するか、削除してください。<strong>再検証しても一覧から消えません。</strong></p>`);
  }
  if (why.has('edited')) {
    out.push(`<p>検証のあとに内容が変わりました。<a href="${conceptLogHash(h.id)}">履歴で変更を確認する</a></p>`);
  }
  return out.length ? `<div class="review-why">${out.join('')}</div>` : '';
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

// The answers a person has given to the draft on the right, by question.
// They are kept for the version that asked: another version may ask
// something else in the same place.
export const answersKey = (id, hash) => `${id}@${hash}`;
function answers() {
  const { h } = current.item;
  const key = answersKey(h.id, h.content_hash);
  if (!review.answers.has(key)) review.answers.set(key, []);
  return review.answers.get(key);
}
const unanswered = () => current.questions.findIndex((_, i) => !answers()[i]);

function drawQuestions() {
  const out = $('#review-questions'), { item, questions, note } = current;
  if (!questions.length) { out.innerHTML = ''; return; }
  const { resolveFile, resolveEntry } = resolvers(item.h.id, item.h.files);
  const render = text => md(text, resolveFile, resolveEntry);
  const next = unanswered(), given = answers();
  const button = (i, answer, label, key) => `<button type="button" class="btn write-only" data-q="${i}" data-answer="${answer}" aria-pressed="${given[i] === answer}">${label}${i === next ? `<kbd aria-hidden="true">${key}</kbd>` : ''}</button>`;
  out.innerHTML = `<section class="review-ask" aria-label="決めてほしいこと"><h3>決めてほしいこと</h3>
    ${note ? `<div class="md">${render(note)}</div>` : ''}
    <ol>${questions.map((q, i) => `<li>
      <div class="ask md">${render(q.ask)}</div>
      ${q.why ? `<div class="why md">${render(q.why)}</div>` : ''}
      ${canVerify(item.h) ? `<div class="answers">${button(i, 'yes', 'このとおり', 'Y')}${button(i, 'no', '違う', 'N')}</div>` : ''}</li>`).join('')}</ol></section>`;
}

function answer(i, value) {
  if (!current?.questions[i] || !canVerify(current.item.h)) return;
  answers()[i] = value;
  const had = document.activeElement?.dataset.q !== undefined;
  drawQuestions();
  drawBar();
  if (had) $(`#review-questions [data-q="${i}"][data-answer="${value}"]`).focus({ preventScroll: true });
  if (unanswered() >= 0) toQuestion();
}

const toQuestion = () => document.querySelectorAll('#review-questions li')[unanswered()]?.scrollIntoView({ block: 'nearest' });

// What the person can do now. The filled button is the one the concept is
// waiting for: an edit where a verification would not answer why it is
// here, or would confirm what the person has just said is wrong, or is
// not theirs to give. The answers are asked for a verification.
function acts() {
  const { item, questions } = current;
  if (!canVerify(item.h)) return { left: 0, wrong: false, edit: true, held: true };
  const given = answers();
  const left = questions.filter((_, i) => !given[i]).length;
  const wrong = questions.some((_, i) => given[i] === 'no');
  return { left, wrong, edit: wrong || item.why.has('stale') || item.why.has('reported-wrong') };
}

function drawBar() {
  const bar = $('#review-bar');
  const { left, wrong, edit, held } = acts();
  const { h } = current.item;
  const list = visible(), at = list.indexOf(current.item);
  const key = k => `<kbd aria-hidden="true">${k}</kbd>`;
  bar.hidden = false;
  bar.innerHTML = `<div class="review-steps">${steps(at, list.length)}</div>
    <div class="review-acts write-only" id="review-acts">
      ${canDelete(h) ? `<button type="button" class="btn" id="rule-delete" aria-label="削除">削除${key('D')}</button>` : ''}
      <button type="button" class="btn${edit ? ' primary' : ''}" id="rule-edit" aria-label="${wrong ? '本文を編集' : '編集'}">${wrong ? '本文を編集' : '編集'}${key('E')}</button>
      ${wrong || held ? '' : left
        ? `<button type="button" class="btn" id="rule-ask">あと ${left} 問</button>`
        : `<button type="button" class="btn${edit ? '' : ' primary'}" id="rule-verify" aria-label="検証" title="表示中の内容を、検証済みとして記録します">検証${key('V')}</button>`}
    </div>
    <div class="review-delete write-only" id="review-delete" hidden>
      <label for="delete-note">削除する理由(任意)</label>
      <textarea id="delete-note" rows="2" placeholder="${DELETE_REASON}"></textarea>
      <p class="meta">一覧にも検索結果にも表示されなくなります。履歴は、理由と一緒に残ります。${h.status === 'draft' ? '' : `使われなくなっただけなら、<a href="${entryHash(h)}">このナレッジの画面</a>の「⋯」で非推奨にできます。`}</p>
      <div class="review-acts"><button type="button" class="btn" id="delete-cancel">キャンセル</button><button type="button" class="btn primary danger" id="delete-send">削除する</button></div>
    </div>`;
  $('#delete-note').addEventListener('keydown', e => {
    if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) { e.preventDefault(); remove(); }
    if (e.key === 'Escape' && !e.isComposing) { e.preventDefault(); askReason(false); }
  });
}

function askReason(on) {
  if (!canDelete(current.item.h)) return;
  $('#review-delete').hidden = !on;
  $('#review-acts').hidden = on;
  $(on ? '#delete-note' : '#rule-delete').focus();
}

function verify() {
  const { left, wrong, held } = acts();
  if (wrong || held) return;
  if (left) { toQuestion(); return; }
  const { item, document: text, questions } = current;
  rule(item, on => recordVerify(item.h, item.h.content_hash, questions.length ? withoutQuestions(text) : undefined, on));
}

function remove() {
  const note = $('#delete-note').value.trim();
  const { item } = current;
  rule(item, on => recordDelete(item.h, note, on));
}

function edit() {
  const { id } = current.item.h;
  review.editing = { id, hash: location.hash };
  location.hash = '#/edit/' + idPath(id);
}

// rule sends the ruling and goes on to the next concept without waiting.
// The one ruled on stays among the items until the server has it, so a
// refusal puts it back in the list.
function rule(item, record) {
  const { id } = item.h;
  const at = visible().indexOf(item);
  sending.add(id);
  record({
    sent: () => {
      sending.delete(id);
      review.items = review.items.filter(it => it.h.id !== id);
      if (here()) loadCounts();
    },
    failed: () => {
      sending.delete(id);
      if (!here()) return;
      review.open ||= id;
      load();
    },
  });
  drawList();
  const list = visible();
  // The last row of a page is not the last of the queue.
  if (!list[at] && more()) { step(at, true); return; }
  openItem(list[at] || list[at - 1], true);
}

// step opens the row at a place in the list, reading on when the list on
// screen ends before it.
async function step(at, fallBack = false) {
  if (at >= visible().length && more() && !await load(true) && !fallBack) return;
  if (!here()) return;
  const list = visible();
  const item = list[at] || (fallBack && list[list.length - 1]);
  if (item || fallBack) openItem(item || undefined, true);
}
const move = by => step(visible().findIndex(it => it.h.id === review.open) + by);

function onClick(e) {
  const row = e.target.closest('a[data-id]');
  if (row) {
    if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button) return;
    // A row whose text has no room beside it, or a draft that is not in
    // this queue, is a link like any other.
    const item = visible().find(it => it.h.id === row.dataset.id);
    if (item) { e.preventDefault(); openItem(item, true); }
    return;
  }
  const b = e.target.closest('button');
  if (!b) return;
  if (b.dataset.more !== undefined) load(true);
  else if (b.dataset.step) move(Number(b.dataset.step));
  else if (!current) return;
  else if (b.dataset.answer) answer(Number(b.dataset.q), b.dataset.answer);
  else ({
    'rule-verify': verify, 'rule-edit': edit, 'rule-ask': toQuestion, 'delete-send': remove,
    'rule-delete': () => askReason($('#review-delete').hidden), 'delete-cancel': () => askReason(false),
  })[b.id]?.();
}

// The same acts from the keyboard. Holding J or K runs down the list;
// a ruling takes a press of its own.
document.addEventListener('keydown', e => {
  if (!here()) return;
  const key = pressed(e);
  if (key === 'j' || key === 'k') { e.preventDefault(); move(key === 'j' ? 1 : -1); return; }
  if (e.repeat || !current || document.body.classList.contains('read-only')) return;
  if (!$('#review-delete').hidden) return; // the bar asks for a reason, and offers nothing else
  const act = {
    y: () => answer(unanswered(), 'yes'), n: () => answer(unanswered(), 'no'),
    d: () => askReason(true), e: edit, v: verify,
  }[key];
  if (act) { e.preventDefault(); act(); }
});
