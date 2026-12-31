// Asking the deployment's own agent (design doc 0142), for the person who
// has no agent of their own.
//
// The page holds the conversation it shows and sends all of it on every
// turn, so what the agent reads is what the person sees. It is kept in
// sessionStorage, results and all, so that opening a concept the answer
// cited and coming back does not lose them; closing the tab does.
//
// The agent reads and answers, and may write drafts. It rules on nothing,
// replaces nothing and runs no SQL — where it proposes a query, the
// person runs it; where it writes a draft, a person rules on it. The page
// does not preface the conversation with that: the proposal says who
// runs it where it is run, and an answer says what it read.
//
// A person may agree, once per conversation, that the page runs what the
// agent proposes without asking each time (ROADMAP, stage 1). The query
// still runs as them, read-only and under the byte cap; what changes is
// only who clicks. A query that fails goes back to the agent as the
// person's next message, so it can correct itself instead of stopping.
//
// It is laid out as a person already knows a chat to be: their words in a
// bubble on the right, the answer as plain text on the page, one box at
// the foot that Enter sends from. What the page says itself — what was
// read, the proposal's controls, the verdict — comes after the answer in
// frames and smaller type, never as more of its text.
//
// In the sidebar stand the conversations before this one, from the turns the
// server keeps (decision 0176): what was asked, read, run and answered,
// and never a result's rows. Choosing one takes it up again where it
// ended. The person who asked deletes one here.

import { AGENT_CLIENT, AGENT_PROJECT, PROXY_PROJECT, PROXY_RUNS, api, toast } from '../api.js';
import { citedRow, confirmedBy, tierMark } from '../cards.js';
import { ASK, digestAt, outbound } from '../digest.js';
import { askConfirm } from '../dialog.js';
import { $, LOADING, view } from '../dom.js';
import { esc } from '../escape.js';
import { conceptURL, displayTitle, entryHash, failed, fmtDateTime, trustOf } from '../format.js';
import { diffHTML } from '../diff.js';
import { md } from '../markdown.js';
import { setAside, statusWord } from '../marks.js';
import { mentionAt, placeMention } from '../mention.js';
import { begins, conversations, dayOf, DIAGNOSE, resumed } from '../past.js';
import { commandsOf, matching, typedCommand } from '../skills.js';
import { closeDrawer } from '../sidebar.js';
import { smallStamp } from '../stamp.js';
import { beside, idFromHash, readingHTML } from '../reading.js';
import { chartHTML, NUMERIC_TYPES } from '../chart.js';
import { asFailure, asMessage, billingProject, fmtBytes, fold, hasToken, queryIn, rememberProject, reread, run, SCAN_CAP, signIn } from '../sql.js';

const KEY = 'ochakai.ask';
// Whether the person agreed to automatic runs in that conversation.
const AUTO_KEY = 'ochakai.ask.auto';
// How many queries the page runs by itself before a person has said
// anything again. A proposal past this waits for a click: an agent that
// needs more rounds than this is more likely looping than converging.
const MAX_AUTO_RUNS = 6;
// How many concepts an @ offers at once: more typing narrows it faster
// than scrolling does.
const MAX_OFFERED = 8;
// How many questions an empty conversation offers to start from.
const EXAMPLES = 3;

const icon = body => `<svg class="ask-ico" viewBox="0 0 16 16" aria-hidden="true">${body}</svg>`;
const UP = icon('<path d="M8 13V3.5M4 7.5l4-4 4 4"/>');
const SQUARE = icon('<rect class="solid" x="4" y="4" width="8" height="8" rx="1.5"/>');
const PLUS = icon('<path d="M8 3v10M3 8h10"/>');
const THUMB = '<path d="M5.5 7v6.5h6.1a1.4 1.4 0 0 0 1.4-1.1l.8-3.7A1.4 1.4 0 0 0 12.4 7H9.3l.5-2.7a1.5 1.5 0 0 0-2.8-.9L5.5 7zM5.5 7H2.5v6.5h3"/>';

// A conversation the page holds: {turns, auto, work, box, placed}. auto is whether
// the person agreed to automatic runs in it, and box what is typed and not
// sent, and placed what another page wrote there. work is what it waits for: {kind, start, ctl, search, read,
// drafts}, or null. The last three are what the agent has done so far: the
// queries it searched for and the ids it read and wrote. kind is 'read'
// while the agent answers, 'digest' while it summarises, 'run' while the
// page runs its query. Held here and not in the view, so that leaving a
// conversation, or the page, and coming back finds it still waiting, and
// still stoppable.
const fresh = () => ({ turns: [], auto: false, work: null, box: '' });
let now = load(); // the one shown
const held = new Set([now]); // and every other one opened since the page loaded
// The concepts the answers cite, by id: a listing's row, or null where
// there is none. Asked again each time the page is opened, because a
// person may have confirmed one in between.
const known = new Map();
// How many ids one listing asks about. A prefix also matches what is
// under it, so this stays well below the listing's own limit.
const PER_LIST = 20;
let open = ''; // the cited concept in the panel beside the conversation
// What a slash and an @ list: null until one is typed on this visit, then
// the promise of the listing. rows is what the list shows now.
let skills = null;
let concepts = null;
let rows = [];
let active = 0;
// The turns the server has kept, newest first, as far as they are loaded;
// null until the first page is in. older is the cursor of the next page,
// lost why the last one did not come.
let kept = null;
let older = '';
let lost = '';
let past = null; // one kept before a turn named its conversation, being read in place of now
let picked = 0; // counts the conversations shown, so that one slow to load gives way to a later choice
let ticking = 0; // the interval counting a pending answer's seconds

function load() {
  const it = fresh();
  try {
    const v = JSON.parse(sessionStorage.getItem(KEY) || '[]');
    if (Array.isArray(v)) it.turns = v;
    it.auto = sessionStorage.getItem(AUTO_KEY) === '1';
  } catch { /* a new conversation */ }
  return it;
}

// save keeps the conversation shown for a reload. The others are read from
// the server again.
function save() {
  try {
    sessionStorage.setItem(KEY, JSON.stringify(now.turns));
    sessionStorage.setItem(AUTO_KEY, now.auto ? '1' : '');
  } catch { /* the conversation still works; it just will not survive a reload */ }
}

function setAuto(on) {
  now.auto = on;
  save();
}

// nameOf is the server's name for a conversation, or undefined before its
// first answer.
const nameOf = it => it.turns.findLast(t => t.conversation)?.conversation;

export function viewAsk() {
  $('#side-view').innerHTML = `
    <nav id="ask-past" aria-label="これまでの会話">
      <button type="button" class="btn quiet" data-new>${PLUS}新しい会話</button>
      <div id="ask-past-list"></div>
    </nav>`;
  view.innerHTML = `
    <h1 class="sr-only">エージェント</h1>
    <div class="ask-page">
      <div class="ask-bar">
        <button type="button" class="btn quiet" data-new>${PLUS}新しい会話</button>
      </div>
      <div class="ask-cols">
        <div class="ask-chat">
          <div id="ask-turns" tabindex="-1"></div>
          <div id="ask-examples"></div>
          <div class="ask-form">
            <div id="ask-menu" hidden></div>
            <div class="ask-box">
              <textarea id="ask-text" rows="1" placeholder="質問を入力" aria-label="エージェントへの質問" aria-controls="ask-menu" aria-autocomplete="list"></textarea>
              <div class="ask-tools">
                <button type="button" id="ask-at" class="btn quiet" aria-label="ナレッジを添付" title="ナレッジを質問に添付します"><span class="mono" aria-hidden="true">@</span> ナレッジ</button>
                <button type="button" id="ask-slash" class="btn quiet" aria-label="手順を呼び出す" title="検証済みの手順(Skill)を呼び出します"><span class="mono" aria-hidden="true">/</span> 手順</button>
                <span class="grow"></span>
                <button type="button" id="ask-stop" class="btn round" aria-label="停止" title="停止(Esc)" hidden>${SQUARE}</button>
                <button type="button" id="ask-send" class="btn primary round" aria-label="送信" title="送信(Enter)">${UP}</button>
              </div>
            </div>
            <div class="ask-foot">
              <span class="ask-keys">Enter で送信、Shift + Enter で改行</span>
              <span id="ask-auto-state"></span>
            </div>
          </div>
        </div>
        <aside id="ask-panel" class="reading" tabindex="-1" aria-label="参照したナレッジ"></aside>
      </div>
    </div>`;
  // Not a form submit: asking writes nothing, so it stays available on a
  // read-only deployment, and the page's submit buttons are the ones the
  // read-only rule hides.
  const box = $('#ask-text');
  $('#ask-send').addEventListener('click', send);
  box.addEventListener('input', () => { typed(); offer(); });
  box.addEventListener('blur', closeMenu);
  box.addEventListener('keydown', e => {
    if (menuKey(e)) return;
    if (sends(e)) { e.preventDefault(); send(); }
    if (e.key === 'Escape' && now.work && !e.isComposing) { e.preventDefault(); stop(); }
  });
  $('#ask-stop').addEventListener('click', stop);
  $('#ask-at').addEventListener('click', () => start('@'));
  $('#ask-slash').addEventListener('click', () => start('/'));
  document.querySelectorAll('[data-new]').forEach(b => b.addEventListener('click', () => {
    turnTo(unsaid()); $('#ask-text').focus();
  }));
  $('#ask-past-list').addEventListener('click', pickPast);
  // A request another view wrote for the person (a concept attached, the
  // import's "fill the descriptions with the agent"), placed in the box
  // rather than sent: the person reads it, changes it, and sends it. It
  // starts a conversation of its own, over nothing the person typed.
  try {
    const pre = sessionStorage.getItem('ochakai.ask.prefill');
    if (pre) {
      sessionStorage.removeItem('ochakai.ask.prefill');
      now = [...held].find(it => !it.turns.length && !it.work && (!it.box.trim() || it.box === it.placed)) || fresh();
      now.box = now.placed = pre;
      held.add(now);
      past = null;
      save();
    }
  } catch { /* nothing to place */ }
  box.value = now.box;
  box.setSelectionRange(box.value.length, box.value.length);
  $('#ask-turns').addEventListener('click', pick);
  known.clear();
  open = '';
  skills = null;
  concepts = null;
  rows = [];
  draw();
  loadKept();
  offerExamples();
  toNewest();
  // The box is what the page is for, so it takes the focus the router is
  // about to give the view. A finger would get a keyboard over the answer.
  if (matchMedia('(pointer: fine)').matches) queueMicrotask(() => $('#ask-text')?.focus({ preventScroll: true }));
}

// sends is whether a key sends the message: Enter, as in the chats people
// already use, and still with ⌘ or Ctrl. An Enter that ends a conversion
// is the input method's — Safari says so only by the code 229 — and on a
// touch keyboard, which has no Shift + Enter, a plain one starts a line.
function sends(e) {
  if (e.key !== 'Enter' || e.isComposing || e.keyCode === 229) return false;
  return e.metaKey || e.ctrlKey || (!e.shiftKey && !matchMedia('(pointer: coarse)').matches);
}

// typed follows what is in the box: its height, to where app.css stops it,
// and whether there is anything to send.
function typed() {
  const box = $('#ask-text');
  now.box = box.value;
  box.style.height = 'auto';
  box.style.height = `${box.scrollHeight}px`;
  $('#ask-send').disabled = !box.value.trim();
}

// start opens the list an @ or a slash opens, for somebody who did not
// know to type one. A slash calls a procedure only at the head of the
// message; what is in the box already comes after it.
function start(sign) {
  const box = $('#ask-text');
  if (sign === '/') {
    if (!/^[/／]/.test(box.value)) box.value = box.value.trim() ? `/ ${box.value}` : '/';
    box.setSelectionRange(1, 1);
  } else {
    const at = box.selectionStart, before = box.value.slice(0, at);
    const placed = before + (/\S$/.test(before) ? ' @' : '@');
    box.value = placed + box.value.slice(box.selectionEnd);
    box.setSelectionRange(placed.length, placed.length);
  }
  box.focus();
  typed();
  offer();
}

// offerExamples puts questions this base can answer under an empty
// conversation: about the metrics and terms used most. One is placed in
// the box, not sent, so it can be made the person's own first.
async function offerExamples() {
  const out = $('#ask-examples');
  let hits;
  try {
    hits = (await api(`/api/v1/search?sort=usage&type=Metric&type=${encodeURIComponent('Glossary Term')}&limit=${EXAMPLES}`)).hits || [];
  } catch { return; } // the page is whole without them
  out.innerHTML = setAside(hits).current.map(h => `<button type="button">${
    esc(h.type === 'Metric' ? `${displayTitle(h)}の定義と集計条件は？` : `${displayTitle(h)}とは？`)}</button>`).join('');
  out.querySelectorAll('button').forEach(b => b.addEventListener('click', () => {
    $('#ask-text').value = b.textContent;
    typed();
    $('#ask-text').focus();
  }));
}

// toNewest brings the newest exchange to the top of the page, the
// question first, so an answer is read from its start.
function toNewest() {
  const newest = $('.ask-now');
  if (newest?.previousElementSibling) newest.scrollIntoView({ block: 'start' });
}

// loadKept reads the turns the server keeps: the newest page, or the one
// after what is loaded.
async function loadKept(cursor = '') {
  try {
    const page = await api(`/api/v1/agent/turns?limit=100${cursor ? `&cursor=${encodeURIComponent(cursor)}` : ''}`);
    const first = !kept, had = new Set((kept || []).map(t => t.id)), got = new Set(page.turns.map(t => t.id));
    if (cursor) kept = [...kept, ...page.turns.filter(t => !had.has(t.id))];
    else kept = [...page.turns, ...(kept || []).filter(t => !got.has(t.id))];
    if (cursor || first) older = page.cursor || '';
    lost = '';
  } catch (e) {
    lost = failed('これまでの会話を読み込めませんでした', e);
  }
  if (past) {
    // An older page may have brought the beginning of the one being read.
    past = conversations(kept || []).find(c => c.turns.at(-1).id === past.turns.at(-1).id) || past;
    draw();
  } else {
    drawList();
  }
}

// listed is every conversation there is to choose, the one spoken in last
// first: those the server keeps, and those held here that it does not have
// yet, or not on the pages loaded.
function listed() {
  const saved = conversations(kept || []).map(c => ({ ...c, name: c.turns[0].conversation }));
  const names = new Set(saved.map(c => c.name).filter(Boolean));
  const here = [...held].filter(it => it.turns.length && !names.has(nameOf(it)));
  return [
    ...here.map(it => ({ it, asked: it.turns[0].text, at: it.turns.findLast(t => t.at)?.at || new Date().toISOString() })),
    ...saved.map(c => ({ ...c, it: c.name && [...held].find(it => nameOf(it) === c.name) })),
  ].sort((a, b) => Date.parse(b.at) - Date.parse(a.at));
}

const isShown = c => (past ? !c.it && c.turns.at(-1).id === past.turns.at(-1).id : c.it === now);

// drawList redraws the conversations, a heading to a day. It is left alone
// where nothing changed, so that an answer arriving does not take the
// focus out of it. What can be done with one is behind the ⋯ at its row's
// end, whether or not it is the one shown.
function drawList() {
  const el = $('#ask-past-list');
  if (!el) return;
  const days = new Map();
  listed().forEach((c, i) => {
    const on = isShown(c), day = dayOf(c.at);
    days.set(day, `${days.get(day) || ''}<li><button type="button" data-past="${i}"${on ? ' aria-current="true"' : ''}><span class="t">${esc(c.asked)}</span></button>${
      lastKept(c) ? `<details class="menu"><summary class="btn quiet round" aria-label="${esc(`「${c.asked}」の操作`)}" title="その他">⋯</summary><div class="menu-body"><button type="button" class="danger" data-delete="${i}">会話を削除</button></div></details>` : ''}</li>`);
  });
  const html = [...days].map(([day, rows]) => `<h2>${day}</h2><ul>${rows}</ul>`).join('')
    + (lost ? `<p class="hint" role="alert">${esc(lost)}</p>`
      : kept && !days.size ? '<p class="hint">これまでの会話はありません。</p>' : '')
    + (older ? '<button type="button" class="btn quiet" data-older>さらに表示</button>' : '');
  if (el.drawn === html) return;
  el.drawn = html;
  el.innerHTML = html;
}

async function pickPast(e) {
  const b = e.target.closest('button');
  if (!b) return;
  if (b.dataset.older !== undefined) { b.disabled = true; loadKept(older); return; }
  const c = listed()[Number(b.dataset.delete ?? b.dataset.past)];
  if (!c) return;
  if (b.dataset.delete !== undefined) {
    const menu = b.closest('details');
    menu.querySelector('summary').focus(); // where the question gives the focus back
    menu.open = false;
    deletePast(c, b);
    return;
  }
  if (c.turns && !c.name) {
    turnTo(now, c);
    window.scrollTo(0, 0);
    $('#ask-turns').focus({ preventScroll: true });
    return;
  }
  const mine = ++picked;
  b.disabled = true; // the older pages may take a moment
  const it = await take(c);
  b.disabled = false;
  if (!it || mine !== picked || !$('#ask-turns')) return;
  turnTo(it);
  window.scrollTo(0, 0);
  toNewest();
  $('#ask-turns').focus({ preventScroll: true });
  autoRun(it).catch(err => { toast(failed('実行できませんでした', err), 8000); drawIf(it); });
}

// take is a listed conversation as the page holds one. One not held, or
// spoken in since from another tab, is put together from its turns; all of
// them, because what the agent is sent starts at the first question.
async function take(c) {
  const has = () => c.it?.turns.some(t => t.turn === c.turns.at(-1).id);
  if (!c.turns || c.it?.work || has()) return c.it;
  while (older && !begins(c)) {
    await loadKept(older);
    if (lost) return null; // the list says why
    c = listed().find(k => k.name === c.name) || c;
  }
  if (has()) return c.it;
  const it = c.it || fresh();
  it.turns = resumed(c, it.turns);
  held.add(it);
  return it;
}

// turnTo shows a conversation, or in its place an old one there is only
// reading of. What the one left waits for goes on arriving in it.
function turnTo(it, reading = null) {
  picked++;
  if (now !== it && !now.turns.length && !now.box) held.delete(now);
  now = it;
  held.add(it);
  past = reading;
  save();
  $('#ask-text').value = now.box;
  closeMenu();
  closeDrawer();
  show('');
  draw();
}

// unsaid is a conversation nothing has been said in, before all one whose
// first question came back unanswered.
function unsaid() {
  const none = [...held].filter(it => !it.turns.length);
  return none.find(it => it.box) || none[0] || fresh();
}

// pastHTML is a conversation kept before a turn named its own, as far as it
// was kept. The message a turn answered is a query's result where the page
// ran one, which is drawn as that query and not as the person's words. It
// has no answers, so there is nothing for the agent to go on from, and it
// goes at 180 days.
function pastHTML(c) {
  const said = text => `<div class="ask-turn ask-user">${esc(text).replace(/\n/g, '<br>')}</div>`;
  const out = c.turns.map((t, i) => {
    const ran = queryIn(t.latest), next = c.turns[i + 1] && queryIn(c.turns[i + 1].latest);
    const verdict = t.verdict ? `<p class="hint">${judged(t.verdict)}${t.note ? `: ${esc(t.note)}` : ''}</p>` : '';
    return (!i && (ran || !begins(c)) ? said(t.asked) : '') + (ran ? '' : said(t.latest))
      + `<div class="ask-turn ask-meta">${!i && ran ? sqlHTML(ran, '', true) : ''}${t.proposed_sql ? sqlHTML(next, t.proposed_sql, true) : ''}${
        readLine(t.read)}${draftLine(t.drafts)}${verdict}</div>`;
  });
  return `${out.join('')}
    <p class="hint">答えの文と結果の表は保存していないため、続きからは再開できません。この会話は 180 日で消えます。</p>
    <div class="ask-past-acts"><button type="button" id="ask-again" class="btn">もう一度たずねる</button></div>`;
}

// lastKept is the newest of a listed conversation's turns the server has,
// or undefined.
const lastKept = c => (c.turns ? c.turns.at(-1).id : c.it.turns.findLast(t => t.turn)?.turn);

// deletePast deletes a listed conversation, shown or not. The server takes one turn as
// naming its whole conversation; turns that name none are deleted one by
// one.
async function deletePast(c, btn) {
  const name = c.name || (c.it && nameOf(c.it));
  if (!await askConfirm('会話を削除しますか？', 'この会話を削除します。元に戻せません。作成した draft と、回答への評価は残ります。', '削除する', { danger: true })) return;
  btn.disabled = true;
  try {
    for (const id of name ? [lastKept(c)] : c.turns.map(t => t.id)) {
      try {
        await api('/api/v1/agent/turns/' + encodeURIComponent(id), { method: 'DELETE' });
      } catch (e) {
        if (e.code !== 'not_found') throw e; // gone already, from another tab
      }
      kept = (kept || []).filter(k => (name ? k.conversation !== name : k.id !== id));
    }
    toast('会話を削除しました。');
  } catch (e) {
    btn.disabled = false;
    toast(failed('会話を削除できませんでした', e), 6000);
    return;
  }
  const reading = !!past && past.turns.at(-1).id === c.turns?.at(-1).id;
  if (c.it) { held.delete(c.it); c.it.work?.ctl.abort(); }
  if (!$('#ask-turns')) { // the person has moved to another view
    if (reading) past = null;
    if (c.it === now) { now = unsaid(); held.add(now); save(); }
    return;
  }
  if (reading) turnTo(now); else if (c.it === now) turnTo(unsaid()); else drawList();
}

// offer opens the list beside the box while a slash command or an @ is
// being named, the way a terminal agent does. Both filter a listing here
// rather than searching at each key: a search records a use of what it
// found and a miss where it found nothing, and half a word is neither.
// The server records the one use when the message is sent.
async function offer() {
  const now = naming();
  if (!now) { closeMenu(); return; }
  const what = now.at ? 'ナレッジ' : '手順';
  try {
    if (now.at) {
      concepts ||= api('/api/v1/search?sort=usage&limit=1000');
      await concepts;
    } else {
      skills ||= api('/api/v1/search?type=Skill&limit=1000').then(r => commandsOf(r.hits || []));
      await skills;
    }
  } catch (e) {
    if (now.at) concepts = null; else skills = null; // asked again at the next key
    toast(failed(`${what}の一覧を取得できませんでした`, e), 6000);
    return;
  }
  // The listing may land after the person typed on, or left.
  if (!$('#ask-text') || document.activeElement !== $('#ask-text') || JSON.stringify(naming()) !== JSON.stringify(now)) return;
  if (now.at) offerConcepts(now, await concepts); else offerSkills(now, await skills);
}

// naming is what is being typed at the caret: {word}, with where it
// starts when it is an @, or null.
function naming() {
  const box = $('#ask-text');
  if (!box) return null;
  const word = typedCommand(box.value.slice(0, box.selectionStart));
  if (word !== null) return { word };
  const at = mentionAt(box.value, box.selectionStart);
  return at && { at: true, ...at };
}

// The unconfirmed ones are named under the list instead of left out: the
// person looking for one learns why it is not there, and where to go.
function offerSkills({ word }, all) {
  const waiting = matching(all.waiting, word);
  rows = matching(all.ready, word).map(h => ({
    text: `/${h.command} `,
    html: `<span class="palette-title"><code>/${esc(h.command)}</code> ${esc(displayTitle(h))}</span>
      <span class="palette-id">${esc(h.description || '')}</span>${tierMark(h)}`,
  }));
  const none = all.ready.length + all.waiting.length ? '一致する手順はありません。' : '呼び出せる手順はありません。type が Skill のナレッジを作成し、検証すると、ここから呼び出せます。';
  const links = waiting.slice(0, 3).map(h => `<a href="${esc(entryHash(h))}">${esc(displayTitle(h))}</a>`).join('、');
  drawMenu('手順', (rows.length || waiting.length ? '' : `<div class="empty">${none}</div>`)
    + (waiting.length ? `<div class="hint">人が検証していないため、呼び出せない手順: ${links}${waiting.length > 3 ? ` ほか ${waiting.length - 3} 件` : ''}</div>` : ''));
}

// Any concept may be attached, confirmed or not: its tier is on the row
// here and in the answer that cites it.
function offerConcepts({ word, start }, page) {
  const hits = (page.hits || []).map(h => ({ ...h, command: h.id.split('/').pop() }));
  rows = matching(hits, word).slice(0, MAX_OFFERED).map(h => ({
    id: h.id, start,
    html: `<span class="palette-title">${esc(displayTitle(h))}</span>
      <span class="palette-id mono">${esc(h.id)}</span>${statusWord(h.status)}${tierMark(h)}`,
  }));
  // Nothing matches once the sentence goes on after a whole id, so the
  // list closes rather than saying that there is no such concept.
  if (!rows.length && !page.cursor) { closeMenu(); return; }
  drawMenu('ナレッジ', rows.length ? '' : '<div class="hint">利用の多い 1000 件には、一致するナレッジがありません。id をすべて入力すると添付できます。</div>');
}

function drawMenu(label, foot) {
  const options = rows.map((r, i) => `<div class="palette-row" id="ask-option-${i}" role="option" data-i="${i}">${r.html}</div>`).join('');
  const menu = $('#ask-menu');
  menu.innerHTML = (options ? `<div role="listbox" aria-label="${label}">${options}</div>` : '') + foot;
  // The box is at the top of an empty conversation and at the window's
  // foot in a long one; the list takes the side with more room.
  const form = document.querySelector('.ask-form').getBoundingClientRect();
  menu.classList.toggle('below', form.top < window.innerHeight - form.bottom);
  menu.hidden = false;
  // Pressing in the list must not take the focus from the box, which
  // would close the list before the click lands.
  menu.onmousedown = e => e.preventDefault();
  menu.querySelectorAll('[role="option"]').forEach(el => {
    el.addEventListener('click', () => choose(Number(el.dataset.i)));
    el.addEventListener('mousemove', () => mark(Number(el.dataset.i)));
  });
  mark(0);
}

function mark(i) {
  active = i;
  document.querySelectorAll('#ask-menu [role="option"]').forEach((el, k) => {
    el.classList.toggle('active', k === i);
    el.setAttribute('aria-selected', String(k === i));
    if (k === i) el.scrollIntoView({ block: 'nearest' });
  });
  $('#ask-text').setAttribute('aria-activedescendant', rows.length ? `ask-option-${i}` : '');
}

function closeMenu() {
  rows = [];
  const menu = $('#ask-menu');
  if (!menu) return;
  menu.hidden = true;
  $('#ask-text').removeAttribute('aria-activedescendant');
}

// choose writes the row's name in the box and leaves it there: what goes
// around it is the person's to add, and sending is a separate key.
function choose(i) {
  const box = $('#ask-text'), row = rows[i];
  if (row.id) {
    const placed = placeMention(box.value, box.selectionStart, row.start, row.id);
    box.value = placed.text;
    box.setSelectionRange(placed.caret, placed.caret);
  } else {
    const rest = box.value.slice(box.selectionStart).replace(/^\S*\s?/, '');
    box.value = row.text + rest;
    box.setSelectionRange(row.text.length, row.text.length);
  }
  typed();
  closeMenu();
  box.focus();
}

// menuKey takes the keys that move through an open list, and says
// whether it took this one. An Enter that ends a conversion is the input
// method's.
function menuKey(e) {
  if ($('#ask-menu').hidden || e.isComposing) return false;
  if (e.key === 'Escape') {
    closeMenu();
  } else if (!rows.length || e.metaKey || e.ctrlKey) {
    return false;
  } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
    mark((active + (e.key === 'ArrowDown' ? 1 : rows.length - 1)) % rows.length);
  } else if ((e.key === 'Enter' || e.key === 'Tab') && !e.shiftKey) {
    choose(active);
  } else if (e.key === 'ArrowLeft' || e.key === 'ArrowRight' || e.key === 'Home' || e.key === 'End') {
    closeMenu(); // the caret leaves the word the list is for
    return false;
  } else {
    return false;
  }
  e.preventDefault();
  return true;
}

// begin and end bracket what a conversation waits for.
function begin(it, kind, ctl = new AbortController()) {
  it.work = { kind, start: Date.now(), ctl, search: [], read: [], drafts: [] };
  drawIf(it);
  return ctl;
}

function end(it, ctl) {
  if (it.work?.ctl === ctl) it.work = null;
}

// drawIf redraws the page for a change in one conversation: all of it
// where that is the one shown, and only the list where it is not.
function drawIf(it) {
  if (it === now && !past) draw(); else drawList();
}

// note takes one step of the answer being waited for. Only the pending
// line is redrawn, so nothing being typed or read is disturbed.
function note(it, ctl, name, data) {
  const { work } = it;
  if (work?.ctl !== ctl) return;
  if (name === 'search') work.search.push(data.query);
  else if (name === 'read') work.read.push(data.id);
  else if (name === 'draft') work.drafts.push(data.id);
  const el = $('#ask-steps');
  if (!el || it !== now || past) return;
  el.innerHTML = stepsHTML(work);
  learn();
}

// stepsHTML is what the agent has done so far, the reads drawn as the
// answer will draw them: with the tier of each.
function stepsHTML({ search, read, drafts }) {
  return (search.length ? `<div class="hint">検索: ${[...new Set(search)].map(q => `「${esc(q)}」`).join('')}</div>` : '')
    + readLine(read) + draftLine(drafts);
}

// stop ends the wait. The server sees the connection close and stops
// asking the model; what the agent had already written stays written.
function stop() {
  now.work?.ctl.abort();
}

const PENDING = {
  read: 'エージェントが回答を作成しています…',
  digest: '会話が長くなったため、これまでの内容を要約しています…',
  run: '提案された SQL を実行しています…',
};

// draw redraws the conversation, with what the page is waiting for.
function draw() {
  const el = $('#ask-turns');
  if (!el) return; // the person has moved to another view
  drawList();
  $('.ask-form').hidden = !!past;
  if (past) {
    // Drawn once: nothing that arrives changes it.
    const key = `${past.turns.at(-1).id} ${past.turns.length}`;
    if (el.dataset.past === key) return;
    el.dataset.past = key;
    el.innerHTML = pastHTML(past);
    $('.ask-chat').classList.remove('empty-chat');
    $('#ask-examples').hidden = true;
    $('#ask-again').addEventListener('click', () => { const { asked } = past; turnTo(unsaid()); giveBack(now, asked); $('#ask-text').focus(); });
    learn();
    return;
  }
  delete el.dataset.past;
  const { turns, auto, work } = now, pending = work?.kind;
  const last = turns.length - 1, digested = turns.findLastIndex(t => t.digest);
  const out = turns.map((t, i) => t.role === 'user'
    ? (t.res || t.rowless || t.sqlFailed ? resultHTML(t, i)
      : `<div class="ask-turn ask-user">${t.sqlResult ? md(t.text) : esc(t.text).replace(/\n/g, '<br>')}</div>`)
    : `<div class="ask-turn ask-agent"><div class="ask-said md">${md(t.text)}</div>`
      + `<div class="ask-meta">${t.sql ? proposalHTML(t.sql, i === last && !pending, turns[i + 1]) : ''}${readLine(t.read)}${draftLine(t.drafts)}${revisionsHTML(t, i)}${verdictHTML(t, i)}</div></div>${i === digested ? digestHTML(t) : ''}`);
  // A conversation that ends with a result and no answer is one whose
  // answer failed: offer to ask for it again rather than to type.
  const tail = turns.at(-1);
  if (!pending && tail && tail.role === 'user' && (tail.sqlResult || tail.sqlFailed)) {
    out.push('<div class="ask-retry"><button type="button" id="ask-retry" class="btn">再試行</button></div>');
  }
  if (pending) {
    out.push(`<div id="ask-pending"><span class="ask-dot" aria-hidden="true"></span><span id="ask-wait">${PENDING[pending]}</span></div><div id="ask-steps">${stepsHTML(work)}</div>`);
  }
  // The newest exchange, from the person's own last words or the query they
  // ran again on, is as tall as the window: what comes while they wait has
  // room to appear in.
  const from = Math.max(0, turns.findLastIndex(t => t.role === 'user' && (t.before || (!t.sqlResult && !t.sqlFailed))));
  el.innerHTML = out.length
    ? `${out.slice(0, from).join('')}<div class="ask-now">${out.slice(from).join('')}</div>`
    : '<p class="ask-hello">何を調べますか</p>';
  $('.ask-chat').classList.toggle('empty-chat', !out.length);
  $('#ask-examples').hidden = !!out.length;
  clearInterval(ticking);
  if (pending) tick(work);
  $('#ask-auto-state').innerHTML = auto
    ? 'SQL の自動実行: オン <button type="button" id="ask-auto-off" class="btn quiet">自動実行を停止</button>'
    : '';
  $('#ask-auto-off')?.addEventListener('click', () => { setAuto(false); draw(); });
  $('#ask-send').hidden = !!pending;
  $('#ask-stop').hidden = !pending;
  typed();
  $('#ask-run')?.addEventListener('click', runProposal);
  $('#ask-retry')?.addEventListener('click', () => answer(now));
  document.querySelectorAll('[data-reread]').forEach(b => b.addEventListener('click', showResult));
  document.querySelectorAll('[data-rerun]').forEach(b => b.addEventListener('click', runAgain));
  document.querySelectorAll('[data-verdict]').forEach(b => b.addEventListener('click', openVerdict));
  document.querySelectorAll('[data-diagnose]').forEach(b => b.addEventListener('click', diagnose));
  document.querySelectorAll('[data-rev-diff]').forEach(d => d.addEventListener('toggle', showRevisionDiff));
  document.querySelectorAll('[data-apply]').forEach(b => b.addEventListener('click', applyRevision));
  markOpen();
  learn();
}

// tick says how long a pending answer has taken. One round of the model
// can take half a minute, and a line that never changes for that long
// reads as a page that has stopped.
function tick({ kind, start }) {
  ticking = setInterval(() => {
    const el = $('#ask-wait');
    if (!el) { clearInterval(ticking); return; }
    const s = Math.round((Date.now() - start) / 1000);
    el.textContent = `${PENDING[kind]}(${s} 秒)`
      + (kind === 'read' && s >= 15 ? ' 1 分ほどかかる場合があります。' : '');
  }, 1000);
}

// digestHTML marks where the agent stops reading the conversation as it is
// shown, and shows what it reads instead.
function digestHTML(t) {
  return `<details class="ask-turn"><summary>ここまでの会話は、要約をエージェントに渡しています</summary><div class="ask-said md">${md(t.digest)}</div></details>`;
}

// The verdict of the person who asked (design doc 0142 §3), once per
// answer, and each mark's name says that the answer is what it judges.
// The newest answer shows the marks; an earlier one has them for the
// pointer and the keyboard, so that a long conversation is not a column of
// them. Either way it becomes their outcome report and verifies nothing. 違っていた names no concept — which one misled the answer is
// what the agent is then asked to find out, not something to make the
// person pick from a list of ids. Hidden on a read-only deployment, which
// refuses reports.
const VERDICTS = { good: '役に立った', bad: '違っていた' };
const THUMBS = { good: icon(THUMB), bad: icon(`<g transform="rotate(180 8 8)">${THUMB}</g>`) };
const judged = verdict => `この回答は「${VERDICTS[verdict]}」と記録済み`;

function verdictHTML(t, i) {
  if (!t.turn) return '';
  if (t.verdict) {
    const done = `<div class="ask-verdict"><span class="ask-judged">${THUMBS[t.verdict]}${judged(t.verdict)}</span></div>`;
    return t.verdict === 'good' || t.diagnosed ? done
      : `${done}<div class="write-only"><button type="button" class="btn" data-diagnose data-i="${i}"${now.work ? ' disabled' : ''}>修正案を作る</button> <span class="hint">エージェントが原因を調べ、修正案を draft として作成します。</span></div>`;
  }
  const earlier = i < now.turns.findLastIndex(u => u.turn);
  return `<div class="ask-verdict write-only${earlier ? ' earlier' : ''}" role="group" aria-label="この回答への評価">
      ${Object.entries(VERDICTS).map(([v, said]) => `<button type="button" class="btn quiet round" data-verdict="${v}" data-i="${i}" title="この回答は${said}" aria-label="この回答は${said}" aria-expanded="false">${THUMBS[v]}</button>`).join('')}
      <div class="ask-verdict-form" id="verdict-${i}" hidden>
        <textarea id="note-${i}" rows="2" aria-label="コメント"></textarea>
        <button type="button" class="btn" data-judge data-i="${i}">記録</button>
      </div>
    </div>`;
}

function openVerdict(e) {
  const i = Number(e.currentTarget.dataset.i), box = $('#verdict-' + i);
  const verdict = e.currentTarget.dataset.verdict;
  box.hidden = box.dataset.verdict === verdict ? !box.hidden : false;
  box.dataset.verdict = verdict;
  box.parentElement.querySelectorAll('[data-verdict].btn').forEach(b => b.setAttribute('aria-expanded', String(!box.hidden && b.dataset.verdict === verdict)));
  if (box.hidden) return;
  $('#note-' + i).placeholder = `この回答の${verdict === 'good' ? '良かった点(任意)' : '違っていた点'}`;
  box.querySelector('[data-judge]').onclick = judge;
  $('#note-' + i).focus();
}

async function judge(e) {
  const btn = e.currentTarget; // gone from the event once this awaits
  const i = Number(btn.dataset.i);
  const it = now, t = it.turns[i];
  const verdict = $('#verdict-' + i).dataset.verdict;
  const body = { verdict, note: $('#note-' + i).value.trim() };
  btn.disabled = true;
  try {
    await api('/api/v1/agent/turns/' + encodeURIComponent(t.turn), { method: 'POST', body });
    t.verdict = verdict;
    t.note = body.note;
    save();
    toast('記録しました。');
    drawIf(it);
    loadKept();
  } catch (err) {
    btn.disabled = false;
    toast(failed('記録できませんでした', err), 6000);
  }
}

// diagnose asks the agent why an answer the person called wrong went
// wrong, in the same conversation, so it reads its own answer and what
// it read. What it may do about it is what it may always do: write new
// drafts for a person to rule on.
async function diagnose(e) {
  const i = Number(e.currentTarget.dataset.i);
  const it = now, t = it.turns[i];
  t.diagnosed = true;
  it.turns.push({
    role: 'user',
    text: `${DIAGNOSE}${t.note ? `: ${t.note}` : '。'}\n原因を調べて、修正案の draft を作成してください。`,
  });
  save();
  const answered = answer(it);
  toNewest();
  if (!await answered) { t.diagnosed = false; save(); drawIf(it); }
}

// A proposal is the agent asking the person to run something. Only the
// newest one can be run — an older one has already been answered or
// passed over — and the person can edit it first: the message that goes
// back says which SQL actually ran.
function proposalHTML(sql, open, next) {
  if (!open) {
    if (next?.before) next = null; // an earlier query run again, not this one
    return sqlHTML(next?.res || next?.rowless ? { query: (next.res || next.rowless).query } : next?.sqlFailed ? { query: next.query, failed: true } : null, sql.query);
  }
  const why = now.auto ? heldBecause(now) : '';
  const runs = AGENT_CLIENT || PROXY_RUNS;
  const how = runs
    ? `自分の Google アカウントの権限で実行します。${AGENT_PROJECT ? `課金先は ${AGENT_PROJECT}、` : ''}スキャン量の上限は ${SCAN_CAP} です。`
    : 'この環境では SQL を実行できません。別の環境で実行し、結果を次のメッセージに貼り付けてください。';
  return `
    <div class="ask-proposal">
      <label class="ask-proposed" for="ask-sql">提案された SQL</label>
      <textarea id="ask-sql" rows="${Math.min(14, sql.query.split('\n').length + 1)}">${esc(sql.query)}</textarea>
      ${runs ? `<div class="toolbar">
        ${AGENT_PROJECT ? '' : `<label class="check">課金先 <input type="text" id="ask-project" value="${esc(project())}" placeholder="my-project"></label>`}
        ${now.auto ? '' : '<label class="check"><input type="checkbox" id="ask-auto"> この会話では、次から自動で実行</label>'}
        <button type="button" id="ask-run" class="btn primary">実行</button>
      </div>` : ''}
      <div class="hint">${esc(how)}</div>
      ${why ? `<div class="hint">${esc(why)}</div>` : ''}
    </div>`;
}

// sqlHTML is a query that is no longer waiting: the one that ran, which
// the person may have edited, or the proposal where none did. ran is what
// queryIn reads; one cut short is taken from the proposal where that
// begins the same.
function sqlHTML(ran, proposed, open) {
  const whole = !ran || ran.whole === false && proposed.trim().startsWith(ran.query) ? proposed
    : ran.query + (ran.whole === false ? '\n…' : '');
  const what = !ran ? '提案された SQL' : ran.failed ? '実行できなかった SQL' : '実行した SQL';
  return `<details class="ask-sql"${open ? ' open' : ''}><summary>${what}</summary><pre><code>${esc(whole)}</code></pre></details>`;
}

// autoRuns counts the queries run since the person last wrote something
// of their own.
function autoRuns({ turns }) {
  let n = 0;
  for (let i = turns.length - 1; i >= 0; i--) {
    const t = turns[i];
    if (t.role !== 'user') continue;
    if (!t.sqlResult && !t.sqlFailed) break;
    n++;
  }
  return n;
}

const project = () => billingProject(AGENT_PROJECT, PROXY_PROJECT);

// heldBecause says why a proposal waits for a click although the person
// agreed to automatic runs, or '' when the page may run it by itself.
function heldBecause(it) {
  if (!AGENT_CLIENT && !PROXY_RUNS) return 'この環境では、SQL を実行できません。';
  if (!project()) return '課金先のプロジェクトを入力して実行してください。';
  if (autoRuns(it) >= MAX_AUTO_RUNS) return `SQL を ${MAX_AUTO_RUNS} 回続けて実行したため、自動実行を停止しました。続ける場合は「実行」を押してください。`;
  if (!PROXY_RUNS && !hasToken()) return 'Google へのログインの有効期限が切れました。「実行」を押すと、再度ログインします。';
  return '';
}

// autoRun runs the newest proposal where the person agreed to it and
// nothing holds it back. A conversation not shown waits until it is: what
// runs, the person can see and stop.
async function autoRun(it) {
  const t = it.turns.at(-1);
  if (it !== now || past || it.work || !it.auto || !t || t.role !== 'agent' || !t.sql || heldBecause(it)) return;
  await execute(it, t.sql.query, project());
}

// execute runs one query and hands what came back to the agent. A query
// BigQuery refused goes back too, as the person's next message: the
// agent reads the error and corrects the SQL. Only a sign-in that failed
// stops here — that is the page's problem, not the query's. before is when
// the query ran earlier, for one run again from further up the page.
async function execute(it, query, proj, before = '') {
  const from = it.turns.length;
  const tok = PROXY_RUNS ? null : await signIn(AGENT_CLIENT);
  if (!held.has(it) || it.turns.length !== from || it.work) return; // the conversation went on during the sign-in
  const ctl = begin(it, 'run');
  const shown = () => it === now && !past;
  if (before && shown()) $('#ask-pending')?.scrollIntoView({ block: 'center' });
  try {
    const res = await run(tok, proj, query, ctl.signal);
    it.turns.push({ role: 'user', text: asMessage(query, res, before), before, sqlResult: true, res: { query, ...res } });
  } catch (e) {
    end(it, ctl);
    if (ctl.signal.aborted) {
      if (!held.has(it)) return; // deleted
      drawIf(it);
      // The proposal is drawn as the agent wrote it; the person may have
      // edited what was run.
      if (!before && shown() && $('#ask-sql')) $('#ask-sql').value = query;
      toast('SQL の結果を待つのをやめました。BigQuery では実行が続き、課金される場合があります。', 8000);
      return;
    }
    it.turns.push({ role: 'user', text: asFailure(query, e, before), before, sqlFailed: true, error: e.message, query });
  }
  save();
  const answered = answer(it);
  if (before && shown()) toNewest();
  await answered;
}

// resultHTML draws what a query returned, or why it did not run. It is
// the page's line, not the person's words, so it is not drawn as theirs.
// One run again follows no proposal, so it says itself which query it was.
function resultHTML(t, i) {
  const again = t.before ? `<div class="hint">${esc(fmtDateTime(t.before))} に実行した SQL を、もう一度実行しました。</div>${
    sqlHTML({ query: (t.res || t.rowless || t).query, failed: t.sqlFailed }, '')}` : '';
  if (t.sqlFailed) {
    return `<div class="ask-turn ask-result">${again}<div class="hint">実行できませんでした</div><pre><code>${esc(t.error)}</code></pre></div>`;
  }
  if (!t.res) return rowlessHTML(t.rowless, i, again);
  const r = t.res;
  const shown = r.rows.length < r.total ? `、先頭 ${r.rows.length} 行` : '';
  // Numbers line up on their last digit, the way a person compares them.
  const num = (r.types || []).map(t => NUMERIC_TYPES.has(t));
  const td = (tag, c, i) => `<${tag}${num[i] ? ' class="num"' : ''}>${esc(c)}</${tag}>`;
  const head = r.fields.map((f, i) => td('th', f, i)).join('');
  const body = r.rows.map(row => `<tr>${row.map((c, i) => td('td', c, i)).join('')}</tr>`).join('');
  return `<div class="ask-turn ask-result">${again}
      <div class="hint">実行結果(全 ${r.total} 行${shown}、スキャン量 ${esc(fmtBytes(r.bytes))}${r.job ? `、${esc(fmtDateTime(r.job.at))} に実行` : ''})</div>
      ${chartHTML(r)}
      <div class="ask-table"><table><thead><tr>${head}</tr></thead><tbody>${body}</tbody></table></div>
    </div>`;
}

// rowlessHTML stands where a result was, in a conversation taken up again.
// Reading it takes the person's own sign-in, which only a click may ask
// for, so it is offered and not done. Once it proved gone, running the
// query again is offered in its place.
function rowlessHTML({ job, why, gone }, i, again) {
  const at = job ? `${esc(fmtDateTime(job.at))} に実行した SQL の` : '';
  const can = job && (AGENT_CLIENT || PROXY_RUNS);
  const act = gone
    ? `<div class="hint">もう一度実行すると、現在のデータで集計し、結果を会話の最後に追加します。前の答えは変わりません。課金先は ${esc(project() || job.project)}、スキャン量の上限は ${SCAN_CAP} です。</div>
      <button type="button" class="btn" data-rerun data-i="${i}"${now.work ? ' disabled' : ''}>もう一度実行</button>`
    : `<button type="button" class="btn" data-reread data-i="${i}">結果を表示</button>`;
  return `<div class="ask-turn ask-result">${again}<div class="hint">${at}結果の表は保存していません。</div>
      ${why ? `<div class="hint" role="alert">${esc(why)}</div>` : ''}
      ${can ? act : ''}</div>`;
}

// showResult reads a result back from its BigQuery job. Once it is on the
// page it goes to the agent as any other result does.
async function showResult(e) {
  const btn = e.currentTarget, it = now, t = it.turns[Number(btn.dataset.i)];
  const { query, job } = t.rowless;
  btn.disabled = true;
  btn.textContent = '読み込み中…';
  try {
    const res = await reread(PROXY_RUNS ? null : await signIn(AGENT_CLIENT), job);
    t.res = { query, ...res };
    t.text = asMessage(query, res, t.before);
    delete t.rowless;
    save();
  } catch (err) {
    t.rowless.gone = !!err.gone;
    t.rowless.why = err.gone ? '結果を表示できません。BigQuery に残っていないか、読み取る権限がありません。' : failed('結果を読み込めませんでした', err);
  }
  drawIf(it);
}

// runAgain runs a query whose result is gone, as the person. The answer
// written from the old result stays as it was: the new one joins the end of
// the conversation with both dates, and the agent says what changed.
async function runAgain(e) {
  const btn = e.currentTarget, it = now;
  const { query, job } = it.turns[Number(btn.dataset.i)].rowless;
  btn.disabled = true;
  try {
    await execute(it, query, project() || job.project, job.at);
  } catch (err) {
    toast(failed('実行できませんでした', err), 8000);
    btn.disabled = false;
  }
}

async function runProposal() {
  const it = now;
  const query = $('#ask-sql').value.trim();
  const proj = AGENT_PROJECT || $('#ask-project').value.trim();
  if (!query || !proj) { toast('SQL と課金先のプロジェクトを入力してください。'); return; }
  if (!AGENT_PROJECT) rememberProject(proj, PROXY_PROJECT);
  if ($('#ask-auto')?.checked) setAuto(true);
  const btn = $('#ask-run');
  btn.disabled = true;
  btn.textContent = '実行中…';
  try {
    await execute(it, query, proj);
  } catch (e) {
    toast(failed('実行できませんでした', e), 8000);
    btn.disabled = false;
    btn.textContent = '実行';
  }
}

// What the answer was written from, each with its tier (P1). The answer
// carries ids alone; until the rest is here, and for an id that no longer
// resolves, the row is the id.
function readLine(ids) {
  if (!ids || !ids.length) return '';
  return `<div class="ask-read" data-ids="${esc(JSON.stringify(ids))}">${readHTML(ids)}</div>`;
}

function readHTML(ids) {
  const rows = ids.map(id => (known.get(id) ? citedRow(known.get(id))
    : `<li><a href="${esc(entryHash({ id }))}"><code>${esc(id)}</code></a></li>`));
  return `<div class="hint">参照したナレッジ</div><ul class="cited">${rows.join('')}</ul>`;
}

// learn fills in the rows drawn as ids. It lists rather than reads: a
// read of a concept counts as somebody using it, and drawing this page is
// not that. Only the rows are redrawn, so nothing being typed is lost.
async function learn() {
  const missing = [...new Set([...now.turns, ...(past?.turns || []), ...(now.work ? [now.work] : [])].flatMap(t => t.read || []))].filter(id => !known.has(id));
  if (!missing.length) return;
  // Asked once: an id that is gone, or a listing that failed, stays an id.
  for (const id of missing) known.set(id, null);
  const batches = [];
  for (let i = 0; i < missing.length; i += PER_LIST) batches.push(missing.slice(i, i + PER_LIST));
  await Promise.all(batches.map(async ids => {
    const q = new URLSearchParams([...ids.map(id => ['prefix', id]), ['limit', '100']]);
    try {
      for (const h of (await api(`/api/v1/search?${q}`)).hits || []) if (known.has(h.id)) known.set(h.id, h);
    } catch { /* the ids are links already */ }
  }));
  document.querySelectorAll('.ask-read').forEach(el => { el.innerHTML = readHTML(JSON.parse(el.dataset.ids)); });
  markOpen();
}

function markOpen() {
  document.querySelectorAll('.cited a').forEach(a =>
    a.toggleAttribute('aria-current', !!open && idFromHash(a.getAttribute('href')) === open));
}

// pick opens a cited concept beside the conversation, so checking what an
// answer stands on does not leave the answer. The same row closes it.
// Where there is no room (reading.js, beside) the row leads to the page.
function pick(e) {
  const row = e.target.closest('.cited li');
  if (!row || !beside(e, $('#ask-panel')) || getSelection().toString()) return;
  e.preventDefault();
  const id = idFromHash(row.querySelector('a').getAttribute('href'));
  show(id === open ? '' : id);
}

// show reads the concept the way its own page does, which counts as a
// use of it: somebody asked for this one.
async function show(id) {
  const panel = $('#ask-panel');
  open = id;
  markOpen();
  panel.parentElement.classList.toggle('open', !!id);
  panel.innerHTML = id ? LOADING : '';
  if (!id) return;
  let body;
  try {
    const v = await api(conceptURL(id));
    const h = { id: v.id, files: v.files || [], ...v.summary };
    body = readingHTML(h, v.document, { under: `<p class="meta reading-tier">${smallStamp(trustOf(h))}<span>${esc(trustOf(h) + confirmedBy(h))}</span></p>` });
  } catch (e) {
    body = `<div class="error-banner" role="alert">${esc(failed('ナレッジを読み込めませんでした', e))}</div>`;
  }
  if (open !== id || panel !== $('#ask-panel')) return;
  panel.innerHTML = `<div class="ask-sheet"><div class="toolbar"><span class="grow">参照したナレッジ</span><button type="button" class="btn quiet" id="ask-close">閉じる</button></div>${body}</div>`;
  panel.focus({ preventScroll: true });
  $('#ask-close').addEventListener('click', () => {
    const back = $('.cited a[aria-current]');
    show('');
    back?.focus();
  });
}

// revisionsHTML lists the changes the agent proposed to drafts nobody
// has ruled on (design doc 0149). It wrote none of them: each waits for
// the person who asked to read the diff and apply it, and applying writes
// what the server kept with the turn, recorded as the agent's on their
// behalf — the page sends no text. Hidden on a read-only deployment,
// which refuses the write.
function revisionsHTML(t, i) {
  if (!t.revisions || !t.revisions.length || !t.turn) return '';
  return t.revisions.map((r, k) => {
    const link = `<a href="${esc(entryHash({ id: r.id }))}"><code>${esc(r.id)}</code></a>`;
    const done = t.applied && t.applied[r.id];
    return `<div class="ask-revision">
        <div class="hint">修正案: ${link}${done ? '(適用済み。内容を確認して検証してください)' : ''}</div>
        <details data-rev-diff data-i="${i}" data-k="${k}"><summary>差分</summary><div class="rev-diff hint">読み込み中…</div></details>
        ${done ? '' : `<div class="write-only"><button type="button" class="btn" data-apply data-i="${i}" data-k="${k}">適用</button> <span class="hint">履歴には、自分の更新(エージェント使用)として記録されます。</span></div>`}
      </div>`;
  }).join('');
}

// showRevisionDiff draws the proposal against the draft as it is now.
// Now, not as it was proposed: if somebody has edited it since, the diff
// shows that too, and applying will be refused rather than undo it.
async function showRevisionDiff(e) {
  const d = e.currentTarget;
  if (!d.open || d.dataset.loaded) return;
  const r = now.turns[Number(d.dataset.i)].revisions[Number(d.dataset.k)];
  const out = d.querySelector('.rev-diff');
  try {
    const cur = await api(conceptURL(r.id));
    const diff = diffHTML(cur.document || '', r.document);
    out.classList.remove('hint');
    out.innerHTML = diff || '<span class="hint">現在の draft と同じ内容です。</span>';
    d.dataset.loaded = '1';
  } catch (err) {
    out.textContent = failed('差分を読み込めませんでした', err);
  }
}

// stands is whether the draft already reads as a revision would make it.
async function stands(r) {
  try {
    return !diffHTML((await api(conceptURL(r.id))).document || '', r.document);
  } catch {
    return false;
  }
}

async function applyRevision(e) {
  const btn = e.currentTarget;
  const it = now, t = it.turns[Number(btn.dataset.i)];
  const r = t.revisions[Number(btn.dataset.k)];
  btn.disabled = true;
  try {
    await api(`/api/v1/agent/turns/${encodeURIComponent(t.turn)}/revisions/${r.id.split('/').map(encodeURIComponent).join('/')}`, { method: 'POST' });
    t.applied = { ...(t.applied || {}), [r.id]: true };
    save();
    toast('適用しました。');
    drawIf(it);
  } catch (err) {
    btn.disabled = false;
    // A conversation taken up again does not say what was applied in it.
    if (err.code === 'precondition_failed' && await stands(r)) {
      t.applied = { ...(t.applied || {}), [r.id]: true };
      save();
      toast('この修正案は適用済みです。');
      drawIf(it);
      return;
    }
    toast(err.code === 'precondition_failed'
      ? '修正案の作成後に draft が更新されたため、適用できませんでした。差分を確認し、エージェントに修正を依頼し直してください。'
      : failed('適用できませんでした', err), 8000);
  }
}

// draftLine names what the agent wrote, where a person rules on it: each
// is a draft nobody has confirmed, and the review queue is where it waits.
function draftLine(ids) {
  if (!ids || !ids.length) return '';
  const links = ids.map(id => `<a href="${esc(entryHash({ id }))}"><code>${esc(id)}</code></a>`).join(' ');
  return `<div class="hint">作成した draft: ${links}</div>`;
}

async function send() {
  const box = $('#ask-text'), it = now;
  const text = box.value.trim();
  if (!text || it.work) return;
  it.turns.push({ role: 'user', text });
  box.value = '';
  closeMenu();
  const answered = answer(it);
  toNewest();
  if (!await answered) giveBack(it, text);
}

// giveBack returns a message that got no answer to its conversation's box,
// before anything typed there since.
function giveBack(it, text) {
  it.box = it.box.trim() ? `${text}\n${it.box}` : text;
  const box = $('#ask-text');
  if (it === now && box) { box.value = it.box; typed(); }
}

// shorten has the agent summarise the older part of a conversation that no
// longer fits in one call. A dry run: the summary is the page's own
// request, so it is not kept as a question and what it reads is not a use.
async function shorten(it, ctl) {
  let at = digestAt(it.turns);
  if (at < 0) return;
  begin(it, 'digest', ctl);
  for (; at >= 0; at = digestAt(it.turns)) {
    let ans;
    try {
      ans = await api('/api/v1/agent?dry_run=true', {
        method: 'POST', signal: ctl.signal,
        body: { messages: wire([...outbound(it.turns.slice(0, at + 1)), { role: 'user', text: ASK }]) },
      });
      // Its text would be what the query is for, not a summary.
      if (ans.sql) throw new Error('要約の代わりに SQL が返されました');
      if (!ans.text) throw new Error('要約が空でした');
      ctl.signal.throwIfAborted();
    } catch (e) {
      if (!ctl.signal.aborted) e.digest = true;
      throw e;
    }
    it.turns[at].digest = ans.text;
    save();
  }
  begin(it, 'read', ctl);
}

// wire is messages as the API takes them. Older results are folded where
// the whole would not fit; the page keeps showing them in full.
function wire(msgs) {
  return fold(msgs).map(({ role, text }) => ({ role, text }));
}

// answer asks the agent for the next turn of a conversation as it stands.
// On failure the last message comes off again: left there, the next send
// would carry it as history the agent never answered.
async function answer(it) {
  const ctl = begin(it, 'read'), name = nameOf(it);
  save();
  try {
    await shorten(it, ctl);
    const ans = await api('/api/v1/agent', { method: 'POST', signal: ctl.signal, onEvent: (step, data) => note(it, ctl, step, data), body: { messages: wire(outbound(it.turns)), conversation: name, job: it.turns.at(-1).res?.job || undefined } });
    end(it, ctl);
    if (!held.has(it)) return true; // deleted meanwhile
    it.turns.push({ role: 'agent', text: ans.text, read: ans.read || [], drafts: ans.drafts || [], revisions: ans.revisions || [], sql: ans.sql || null, turn: ans.turn || '', conversation: ans.conversation, at: new Date().toISOString() });
    save();
    drawIf(it);
    loadKept();
    // Not awaited: the answer is in, and a sign-in that fails while the
    // page runs the next query by itself is said where it happened.
    autoRun(it).catch(e => { toast(failed('実行できませんでした', e), 8000); drawIf(it); });
    return true;
  } catch (e) {
    const drafts = it.work?.ctl === ctl ? it.work.drafts : [];
    end(it, ctl);
    if (!held.has(it)) return true;
    // A query's result stays: it ran, as the person, and was paid for —
    // dropping it would put the proposal back to be run again. The person
    // asks for the answer again instead. Their own words come off, as
    // before, so the box can hand them back.
    const last = it.turns.at(-1);
    if (!(last && (last.sqlResult || last.sqlFailed))) it.turns.pop();
    save();
    const left = drafts.length ? `作成済みの draft(${drafts.join('、')})は、確認待ちに残っています。` : '';
    toast(ctl.signal.aborted ? '回答を停止しました。' + (left || '停止前に draft が作成されていた場合は、確認待ちに残っています。')
      : e.code === 'not_found' && name ? 'この会話は削除されているため、続けられません。「新しい会話」から始めてください。'
      : left + failed(e.digest ? '会話を要約できなかったため、回答を取得できませんでした' : '回答を取得できませんでした', e), 8000);
    drawIf(it);
    return false;
  }
}
