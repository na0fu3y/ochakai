// The history of a directory as sentences by day: the page's drawing of
// OKF's log.md (SPEC §9), from the rows the server gives for it.
//
// Nothing here touches the network or the document, which is what lets a
// test hold it (jstest/log.test.js).

import { esc } from './escape.js';
import { actorStr, fmtDate, fmtDateTime, fmtTime, idPath } from './format.js';
import { smallStamp } from './stamp.js';

// A deletion is a reject on the wire where it was given a reason. Both are
// the one act here.
const isDeletion = change => change === 'delete' || change === 'reject';
const isRuling = change => change === 'verify' || isDeletion(change);

// What the rows can be narrowed to. A word this page does not know is a
// change and not a ruling.
export const LOG_KINDS = [
  { key: 'all', label: 'すべて', has: () => true },
  { key: 'rulings', label: '検証と削除', has: r => isRuling(r.change) },
  { key: 'changes', label: '作成と変更', has: r => !isRuling(r.change) },
];

// What happened, after the name of what it happened to. The set is open
// on the wire: a word that is not here is shown as it came. The last two
// are on old rows only, from when a file was recorded on its concept.
const TO_CONCEPT = {
  create: 'を作成', update: 'を更新', verify: 'を検証', reject: 'を削除', delete: 'を削除', move: 'を移動',
  add_file: 'にファイルを追加', remove_file: 'からファイルを削除',
};
const TO_FILE = { create: 'を追加', update: 'を更新', delete: 'を削除', move: 'を移動' };

const isFile = path => !path.endsWith('.md');
const isJob = r => r.change === 'verify' && (r.changed_by || {}).kind !== 'human';

// A job's verification is worded as what it is, wherever a person's would
// be 検証 (0160).
function happened(r, file) {
  if (isJob(r)) return 'を自動で確認';
  const words = file ? TO_FILE : TO_CONCEPT;
  return Object.hasOwn(words, r.change) ? words[r.change] : '';
}

export const whoStr = r => actorStr(r.changed_by) || '不明なユーザー';

// The mark beside a ruling: the stamp of the tier it gave, or a cross in
// the text's ink. The words beside it say the same.
export function changeMark(r) {
  if (r.change === 'verify') return smallStamp(isJob(r) ? 'machine-confirmed' : 'human-reviewed');
  if (isDeletion(r.change)) {
    return '<svg class="stamp" viewBox="0 0 28 28" aria-hidden="true"><path d="M8 8l12 12M20 8L8 20" fill="none" stroke="currentColor" stroke-width="2"/></svg>';
  }
  return '';
}

// One person's run of the same thing is one row: verifying ten concepts
// in a sitting is one act to somebody reading back. Ten minutes between
// one and the next is still the same sitting.
const SITTING = 10 * 60 * 1000;

function dayKey(at) {
  const d = new Date(at);
  return isNaN(d) ? '' : [d.getFullYear(), d.getMonth() + 1, d.getDate()].map(n => String(n).padStart(2, '0')).join('-');
}

// byDay puts rows, newest first, under the reader's own days.
export function byDay(rows) {
  const days = [];
  for (const row of rows) {
    const key = dayKey(row.changed_at);
    if (days.at(-1)?.key !== key) days.push({ key, at: row.changed_at, rows: [] });
    days.at(-1).rows.push(row);
  }
  return days;
}

// gather joins a day's rows into the acts they were: {row, items}, where
// row is the newest and an item is one object with how many times it was
// changed. A row with a reason stands alone, because the reason is about
// that one. Rows of the same instant are one write, and the order among
// them is the path's rather than time's, so those join past each other.
export function gather(rows) {
  const acts = [];
  const same = (a, r) => a.row.change === r.change && !a.row.note && !r.note
    && isFile(a.row.path) === isFile(r.path) && whoStr(a.row) === whoStr(r);
  for (const row of rows) {
    const at = Date.parse(row.changed_at);
    const act = acts.find((a, i) => same(a, row) && (a.oldest === at || (i === acts.length - 1 && a.oldest - at <= SITTING)));
    if (!act) {
      acts.push({ row, oldest: at, items: [{ path: row.path, title: row.title, times: 1 }] });
      continue;
    }
    act.oldest = at;
    const again = act.items.find(it => it.path === row.path);
    if (again) again.times++;
    else act.items.push({ path: row.path, title: row.title, times: 1 });
  }
  return acts;
}

// How many names a sentence holds before the rest fold.
const NAMES = 8;

// A concept is its title and leads to its page, which for a deleted one
// says so and holds its history. A file is its path from here and leads
// to its bytes, while there are any.
function nameHTML(item, { dir, files, gone }) {
  const times = item.times > 1 ? `(${item.times} 回)` : '';
  if (!isFile(item.path)) {
    const id = item.path.slice(0, -'.md'.length);
    return `<a href="#/k/${idPath(id)}" title="${esc(id)}">${esc(item.title || id.split('/').pop())}</a>${times}`;
  }
  const name = esc(dir && item.path.startsWith(dir + '/') ? item.path.slice(dir.length + 1) : item.path);
  return (gone.has(item.path) ? name : `<a href="${esc(files + idPath(item.path))}" target="_blank" rel="noopener">${name}</a>`) + times;
}

// A Latin name takes a space where it meets Japanese.
function spaced(html) {
  const plain = html.replace(/<[^>]+>/g, '');
  return (/^[!-~]/.test(plain) ? ' ' : '') + html + (/[!-(*-~]$/.test(plain) ? ' ' : '');
}

function actHTML({ row, items }, where) {
  const file = isFile(row.path);
  const names = items.map(it => nameHTML(it, where));
  const rest = names.splice(NAMES);
  const said = happened(row, file);
  const what = `${file ? 'ファイル ' : ''}${names.join('、')}${rest.length ? ` ほか ${rest.length} 件` : ''}`;
  return rowHTML(row, `<p>${said
    ? `<b>${esc(whoStr(row))}</b> が${spaced(what)}${said}`
    : `<b>${esc(whoStr(row))}</b>: ${what}(${esc(row.change)})`}</p>
      ${reasonHTML(row)}`, rest.length ? `<details><summary class="muted-summary small">ほか ${rest.length} 件を表示</summary><p>${rest.join('、')}</p></details>` : '');
}

export const reasonHTML = r => r.note ? `<p class="log-note"><span class="sr-only">理由: </span>${esc(r.note)}</p>` : '';

// rowHTML is one line of any history: the mark, what happened, the time,
// and what can be opened under them.
export function rowHTML(row, what, more = '') {
  return `<li><span class="log-mark">${changeMark(row)}</span><div class="log-what">${what}</div>
      <time datetime="${esc(row.changed_at)}" title="${esc(fmtDateTime(row.changed_at))}">${esc(fmtTime(row.changed_at))}</time>${more ? `<div class="log-more">${more}</div>` : ''}</li>`;
}

export function dayHTML(day, rows, level = 2) {
  return `<section class="log-day"><h${level}>${esc(fmtDate(day.at))}</h${level}><ul>${rows}</ul></section>`;
}

// logHTML is a directory's history. files is the address its files are
// under, and gone the ones whose newest row says they were deleted.
export function logHTML(rows, { dir = '', files = '', gone = new Set() } = {}) {
  return byDay(rows).map(day => dayHTML(day, gather(day.rows).map(act => actHTML(act, { dir, files, gone })).join(''))).join('');
}

// goneFiles reads the whole log, before it is narrowed: the newest row of
// a path says whether there is anything at it.
export function goneFiles(rows) {
  const seen = new Set(), gone = new Set();
  for (const r of rows) {
    if (!seen.has(r.path) && r.change === 'delete' && isFile(r.path)) gone.add(r.path);
    seen.add(r.path);
  }
  return gone;
}

// What a revision did, where the page has already named the concept.
export function revisionSaid(r) {
  const said = happened(r, false).replace(/^[をにから]+/, '');
  return said ? `<b>${esc(whoStr(r))}</b> が${said}` : `<b>${esc(whoStr(r))}</b>: ${esc(r.change)}`;
}
