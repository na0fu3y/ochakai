// Who may read and write under which directory (design doc 0109), on
// the surface the person who decides it already uses.
//
// Three ways of reading one document, and one table to edit it. The
// policy is read as a set, because that is how the question arrives —
// "who can see personnel/" — and the set is answered three ways: what
// the rules add up to at each directory (有効権限), the rules themselves
// (規則), and what one principal may do (確かめる). All three are
// computed from the document in policy.js; the server holds no
// explanation of its own (decision 0170). It is sent as a set too: the
// save replaces the whole policy the way `ochakai access -f` does,
// which is what §5 decided and what keeps the wire at one verb instead
// of three, and it says first what the replacement changes for whom.
//
// The rows are the whole editor. Spelling `human:` and a pair of
// booleans into JSON by hand is not what deciding a boundary is, and a
// JSON syntax error is the worst thing to meet while doing it — the
// JSON form stays on the CLI (`ochakai access --json` / `-f`), which is
// where git and automation take it from.
//
// A caller the policy bounds reads the page too, and reads the rows
// that name them: the page then says where they stand instead of what
// everybody else may do.

import { api, toast } from '../api.js';
import { askConfirm } from '../dialog.js';
import { $, LOADING, view } from '../dom.js';
import { esc } from '../escape.js';
import { fmtDate, idPath } from '../format.js';
import {
  ACTOR_KINDS, ANY_PRINCIPAL, LEVEL_LABELS, diffEffective, dirsOf, effectiveAt,
  joinPrincipal, levelOf, principalsOf, redundant, splitPrincipal, validateRules,
} from '../policy.js';
import { knownDirs } from '../tree.js';

// The tab is absent until the deployment answers for it. The policy
// read answers everybody now — a bounded caller reads the rows that
// name them — so what the answer decides is which page this is: the
// editor, for a caller the answer hands rules to replace or no bound at
// all, or the caller's own standing. Same shape as the read-only
// banner — what the page offers comes from the server's own answer and
// never from anything configured in the browser, which is what keeps
// one page servable two ways (design doc 0130 §1).
export async function markAccessTab() {
  try {
    const got = await api('/api/v1/access');
    $('#nav-access').hidden = false;
    // `mine` is present exactly when a policy bounds this caller. Its
    // absence half-decides the bundle's archive: the root export is an
    // administrator's (design doc 0134). The other half is the
    // statistics' scope, which leaves out a prefix administrator.
    if (got.mine === undefined) document.body.classList.add('reads-policy');
    else document.body.classList.add('bounded');
    // A prefix administrator is bounded and still edits: their own
    // subtree's rules came back with the answer.
    if ((got.rules || []).length) document.body.classList.add('reads-policy');
  } catch (e) { /* the server did not answer for this caller: the tab stays away */ }
}

// viewAccess opens the page; focus narrows the effective view and the
// check to one directory, which is where the browse page's link lands.
export async function viewAccess(focus = '') {
  view.innerHTML = `<div class="section-title">アクセス</div>${LOADING}`;
  let got;
  try {
    got = await api('/api/v1/access');
  } catch (e) {
    view.innerHTML = `<div class="section-title">アクセス</div>` + (e.code === 'forbidden'
      ? `<div class="empty">アクセスポリシーを読めるのは、<code>OCHAKAI_ADMINS</code> が名指す管理者だけです。</div>`
      : `<div class="error-banner" role="alert">アクセスポリシーを読み込めませんでした: ${esc(e.message)}</div>`);
    return;
  }
  renderAccess(got.rules || [], got.version, got.mine, focus);
}

const KIND_LABELS = { human: '人 (human:)', process: 'プロセス (process:)' };

// What a grant lets its principal do, as one choice instead of two
// booleans an operator has to know the implications between. The order
// is the containment: 書込 includes 読取, 付与 includes 書込.
const PERMS = [
  ['read', '読取のみ'],
  ['write', '読取・書込'],
  ['admin', '読取・書込・付与'],
];

function whoHTML(principal) {
  return principal === ANY_PRINCIPAL
    ? `<code class="mono">*</code> <span class="muted">認証された全員</span>`
    : `<code class="mono">${esc(principal)}</code>`;
}

function whereHTML(prefix) {
  return prefix
    ? `<code class="mono">${esc(prefix)}/</code>`
    : `<span class="muted">ナレッジベース全体</span>`;
}

// ---- あなたの範囲: the rows that name this caller ----

function mineHTML(mine) {
  if (!mine.length) {
    return `<div class="empty">あなたを名指す付与はありません。このナレッジベースにあなたから見えるものはありません。</div>`;
  }
  const rows = mine.map(r => `<tr>
    <td>${whereHTML(r.prefix)}</td>
    <td>${whoHTML(r.principal)}</td>
    <td>${esc(LEVEL_LABELS[levelOf(r)])}</td>
  </tr>`).join('');
  return `<div class="scroll-x"><table class="rules">
      <thead><tr><th>ディレクトリ</th><th>あなたとして当たる名前</th><th>できること</th></tr></thead>
      <tbody>${rows}</tbody></table></div>
    <p class="access-note">あなたを名指す行と、認証された全員(<code>*</code>)の行だけを出しています。表に無いディレクトリは、あなたには存在しないものとして扱われます(一覧にも検索にも出ません)。「書込」は「読取」を、「付与」は「書込」を含みます。</p>`;
}

// ---- 有効権限: the grid ----

function cellHTML(rules, principal, dir, redundantRows) {
  const e = effectiveAt(rules, principal, dir);
  if (e.level === null) return `<td class="eff none" data-dir="${esc(dir)}" data-principal="${esc(principal)}"><span class="muted">·</span></td>`;
  const via = e.via.map(i => `行 ${i + 1}`).join('・');
  const where = e.via.map(i => rules[i].prefix || 'ナレッジベース全体');
  const title = e.direct
    ? `${via}: ここに置かれた付与です`
    : `${via}(${where.join('・')})から継承しています`;
  const dup = e.direct && e.via.some(i => redundantRows.some(o => o.rule === i));
  const dupNote = dup ? ' <span class="eff-dup" title="浅い行が同じかそれ以上の権限を既に与えているので、この行は何も足していません">!</span>' : '';
  return `<td class="eff ${e.direct ? 'direct' : 'inherited'}" data-dir="${esc(dir)}" data-principal="${esc(principal)}" title="${esc(title)}">${esc(LEVEL_LABELS[e.level])}${e.direct ? '' : '<span class="eff-up" aria-hidden="true">↑</span>'}${dupNote}</td>`;
}

function gridHTML(rules, focus) {
  const dirs = dirsOf(rules, knownDirs()).filter(d => !focus || d === '' || d === focus
    || d.startsWith(focus + '/') || focus.startsWith(d + '/'));
  const principals = principalsOf(rules);
  const dup = redundant(rules);
  const head = principals.map(p => `<th class="eff-head">${p === ANY_PRINCIPAL
    ? `<code class="mono">*</code><span class="muted"> 全員</span>` : `<code class="mono">${esc(p)}</code>`}</th>`).join('');
  const body = dirs.map(d => {
    const depth = Math.min(d ? d.split('/').length : 0, 6);
    const name = d ? d.split('/').at(-1) + '/' : 'ナレッジベース全体';
    return `<tr><th class="eff-dir depth-${depth}"><code class="mono">${esc(name)}</code></th>${
      principals.map(p => cellHTML(rules, p, d, dup)).join('')}</tr>`;
  }).join('');
  return `<div class="scroll-x"><table class="rules eff-grid">
      <thead><tr><th>ディレクトリ</th>${head}</tr></thead><tbody>${body}</tbody></table></div>
    <p class="access-note">各セルは、その人がそのディレクトリでできることの合計です。濃い字はその場所に置かれた行、薄い字に <span class="eff-up">↑</span> は上のディレクトリの行から継承したものです。カーソルを乗せると、どの行から来たかが出ます。<span class="eff-dup">!</span> は、浅い行が既に同じ以上を与えていて何も足していない行です。セルを押すと、その行を編集します。</p>`;
}

// ---- 確かめる: one principal across the tree ----

function checkHTML(rules, principal, focus) {
  const p = (principal || '').trim();
  const candidates = principalsOf(rules).filter(x => x !== ANY_PRINCIPAL);
  const options = candidates.map(c => `<option value="${esc(c)}">`).join('');
  let result = '';
  if (p) {
    const dirs = dirsOf(rules, knownDirs()).filter(d => !focus || d === '' || d === focus
      || d.startsWith(focus + '/') || focus.startsWith(d + '/'));
    const rows = dirs.map(d => {
      const e = effectiveAt(rules, p, d);
      const name = d || 'ナレッジベース全体';
      if (e.level === null) {
        return `<tr><td><code class="mono">${esc(name)}</code></td><td><span class="muted">—</span></td>
          <td class="muted">当たる行がありません。この人には、このディレクトリは存在しません</td></tr>`;
      }
      const why = e.via.map(i => `行 ${i + 1}(${rules[i].prefix || 'ナレッジベース全体'} に ${
        rules[i].principal === ANY_PRINCIPAL ? '全員' : 'この人'} の ${LEVEL_LABELS[levelOf(rules[i])]})`).join('、');
      return `<tr><td><code class="mono">${esc(name)}</code></td><td>${esc(LEVEL_LABELS[e.level])}</td><td>${esc(why)}</td></tr>`;
    }).join('');
    result = `<div class="scroll-x"><table class="rules">
        <thead><tr><th>ディレクトリ</th><th>できること</th><th>理由</th></tr></thead><tbody>${rows}</tbody></table></div>`;
  }
  return `<div class="check-form">
      <label for="access-check-who">この人は何が見えるか</label>
      <input type="text" id="access-check-who" class="mono" list="access-principals" value="${esc(p)}"
        placeholder="human:sato@example.co.jp" autocomplete="off">
      <datalist id="access-principals">${options}</datalist>
    </div>
    <p class="access-note">この表(いま保存されている規則)だけから計算しています。サーバには問い合わせません。</p>
    ${result}`;
}

// ---- 規則: the editor ----

function ruleRow(r, i) {
  const by = [r.granted_by ? esc(r.granted_by) : '', fmtDate(r.granted_at)].filter(Boolean).join(' · ');
  return `<tr>
    <td class="muted">${i + 1}</td>
    <td>${whereHTML(r.prefix)}</td>
    <td>${whoHTML(r.principal)}</td>
    <td class="flag">✓</td>
    <td class="flag">${r.may_write ? '✓' : '<span class="muted">—</span>'}</td>
    <td class="flag">${r.may_admin ? '✓' : '<span class="muted">—</span>'}</td>
    <td class="granted-by">${by}</td>
  </tr>`;
}

function permOf(r) { return levelOf(r); }

// One grant as a row of controls. Every cell is the thing the wire
// carries, spelled the way the person deciding it says it out loud: a
// directory, somebody, and what they may do there.
function editRow(r) {
  const prefix = r.prefix || '';
  const { kind, name } = splitPrincipal(r.principal);
  const perm = permOf(r);
  const kinds = ACTOR_KINDS
    .map(k => `<option value="${esc(k)}"${k === kind ? ' selected' : ''}>${esc(KIND_LABELS[k] || k + ':')}</option>`)
    .join('');
  const perms = PERMS
    .map(([v, label]) => `<option value="${v}"${v === perm ? ' selected' : ''}`
      + `${v === 'admin' && !prefix.trim() ? ' disabled' : ''}>${label}</option>`)
    .join('');
  return `<tr>
    <td><input type="text" class="mono" data-f="prefix" list="access-dirs" value="${esc(prefix)}"
          placeholder="ナレッジベース全体" aria-label="ディレクトリ"></td>
    <td class="who">
      <select data-f="kind" aria-label="対象の種類">${kinds}<option value="${ANY_PRINCIPAL}"${kind === ANY_PRINCIPAL ? ' selected' : ''}>認証された全員 (*)</option></select>
      <input type="text" class="mono" data-f="name" value="${esc(name)}" placeholder="tanaka@example.co.jp"
             aria-label="対象の名前"${kind === ANY_PRINCIPAL ? ' hidden' : ''}>
    </td>
    <td><select data-f="perm" aria-label="権限">${perms}</select></td>
    <td><button type="button" class="btn small danger" data-del title="この行を消します" aria-label="行の削除">×</button></td>
  </tr>`;
}

function rulesHTML(rules) {
  if (!rules.length) return '';
  return `
    <div class="scroll-x">
      <table class="rules">
        <thead><tr><th>#</th><th>ディレクトリ</th><th>対象</th><th class="flag">読取</th><th class="flag">書込</th><th class="flag">付与</th>
          <th>設定者</th></tr></thead>
        <tbody>${rules.map(ruleRow).join('')}</tbody>
      </table>
    </div>
    <p class="access-note">付与だけの表です。拒否の行はありません。<strong>「書込」は「読取」を、「付与」は「書込」を含みます。</strong>「付与」を持つ人は、そのディレクトリ以下の<em>規則</em>も編集できます。他のディレクトリの規則は見えず、保存しても消えません。ナレッジベース全体への「付与」は置けません。全体の管理者は、運用者が <code>OCHAKAI_ADMINS</code> で決めます。ディレクトリは名前の単位で照合するため、
    <code>sales</code> は <code>sales/orders</code> に当たり、<code>sales-legacy/orders</code> には当たりません。権限は深い行と浅い行の足し算で、深い行が浅い行を打ち消すことはありません。表に無いところは、その人には存在しないものとして扱われます。</p>
    <p class="access-note">ナレッジベース全体にまたがる操作
    (集計・書き出し・ディレクトリの移動・このポリシー自身)は管理者だけが行えます。なお、読めるナレッジの本文に隠したパスが書かれていれば、そのパスは本文の中で読めます。この表で隠せるのは、一覧・検索・取得・書き出し・履歴に<em>出てくること</em>までです。</p>`;
}

// ---- The page ----

// version is what the editor sends back as If-Match: the page saves the
// policy it read, and refuses rather than dropping the rules somebody
// else added in between (design doc 0120). mine is the rows naming this
// caller, undefined when nothing bounds them.
export function renderAccess(rules, version = '', mine, focus = '') {
  const bounded = mine !== undefined;
  // A bounded caller with nothing to edit reads where they stand, and
  // the page ends there: the editor would be a control that can only
  // ever 403.
  const mineBlock = bounded ? `<h2 class="access-h">あなたの範囲</h2>${mineHTML(mine)}` : '';
  if (bounded && !rules.length) {
    view.innerHTML = `<div class="section-title">アクセス</div>${mineBlock}`;
    return;
  }
  // The editor opens on the rules when there are none to add up —
  // the first grant is written there — and on what they add up to
  // otherwise, which is the question an operator comes with.
  let mode = rules.length ? 'effective' : 'rules';
  let checkWho = '';
  const focusNote = focus
    ? `<div class="walked-from"><a href="#/access" title="ナレッジベース全体の表を開きます">全体</a>: <code class="mono">${esc(focus)}/</code> に絞って表示しています</div>`
    : '';

  view.innerHTML = `
    <div class="section-title">アクセス</div>
    ${mineBlock}
    ${bounded ? '<h2 class="access-h">あなたが編集できる規則</h2>' : ''}
    ${focusNote}
    <div class="tabs" id="access-modes" role="tablist"${rules.length ? '' : ' hidden'}>
      <button type="button" data-mode="effective" role="tab">有効権限</button>
      <button type="button" data-mode="rules" role="tab">規則</button>
      <button type="button" data-mode="check" role="tab">確かめる</button>
    </div>
    <div id="access-effective"></div>
    <div id="access-check"></div>
    <div id="access-rules">
      ${rulesHTML(rules)}
      <div class="read-only-note">この ochakai は read-only のため、ポリシーは表示だけです。</div>
      <div class="write-only" id="access-edit">
        <div class="scroll-x">
          <table class="rules edit" id="access-rows">
            <thead><tr><th>ディレクトリ</th><th>対象</th><th>権限</th><th></th></tr></thead>
            <tbody>${rules.map(editRow).join('')}</tbody>
          </table>
        </div>
        <datalist id="access-dirs">${knownDirs().map(p => `<option value="${esc(p)}">`).join('')}</datalist>
        <div id="access-empty" class="empty"${rules.length ? ' hidden' : ''}>付与が 1 件も無いあいだは、誰でもすべてを読み書きできます。1 件でも付与すると、全員に同時にアクセス制限がかかります。</div>
        <div class="toolbar"><button class="btn small" id="access-add" type="button">＋ 行を追加</button></div>
        <div id="access-error"></div>
        <div class="toolbar end">
          <button class="btn primary" id="access-save" type="button">保存</button>
        </div>
      </div>
    </div>`;

  const show = m => {
    mode = m;
    document.querySelectorAll('#access-modes button').forEach(b => {
      b.classList.toggle('active', b.dataset.mode === m);
      b.setAttribute('aria-selected', b.dataset.mode === m ? 'true' : 'false');
    });
    $('#access-effective').hidden = m !== 'effective';
    $('#access-check').hidden = m !== 'check';
    $('#access-rules').hidden = m !== 'rules';
    if (m === 'effective') $('#access-effective').innerHTML = gridHTML(rules, focus);
    if (m === 'check') {
      $('#access-check').innerHTML = checkHTML(rules, checkWho, focus);
      const who = $('#access-check-who');
      who.addEventListener('change', () => { checkWho = who.value; show('check'); });
      who.focus();
    }
  };
  document.querySelectorAll('#access-modes button').forEach(b => b.addEventListener('click', () => show(b.dataset.mode)));
  // A cell is the row it came from: pressing it opens the editor on
  // that row, or on a new one for the cell, prefilled.
  $('#access-effective').addEventListener('click', e => {
    const td = e.target.closest('td.eff');
    if (!td || !$('#access-rows')) return;
    const { dir, principal } = td.dataset;
    const rowsBody = $('#access-rows tbody');
    if (!rowsBody) return;
    show('rules');
    let tr = [...rowsBody.children].find(t => t.querySelector('[data-f="prefix"]').value.replace(/^\/+|\/+$/g, '') === dir
      && joinPrincipal(t.querySelector('[data-f="kind"]').value, t.querySelector('[data-f="name"]').value) === principal);
    if (!tr) {
      rowsBody.insertAdjacentHTML('beforeend', editRow({ prefix: dir, principal, may_write: false }));
      tr = rowsBody.lastElementChild;
      afterRowsChanged();
    }
    tr.scrollIntoView({ block: 'nearest' });
    tr.querySelector('[data-f="perm"]').focus();
  });
  show(mode);

  const rowsBody = $('#access-rows tbody');
  if (!rowsBody) return; // read-only: the editor is not on the page

  // The row's own controls, delegated so that a row added after this
  // render behaves like one that came from the server.
  rowsBody.addEventListener('click', e => {
    const del = e.target.closest('[data-del]');
    if (!del) return;
    del.closest('tr').remove();
    afterRowsChanged();
  });
  rowsBody.addEventListener('change', e => {
    const kind = e.target.closest('[data-f="kind"]');
    if (!kind) return;
    // "everybody" has no name to type, so the box goes away rather than
    // sitting there being ignored.
    kind.closest('tr').querySelector('[data-f="name"]').hidden = kind.value === ANY_PRINCIPAL;
  });
  rowsBody.addEventListener('input', e => {
    const prefix = e.target.closest('[data-f="prefix"]');
    if (!prefix) return;
    // Who may edit the whole policy is the one answer the policy cannot
    // carry (design doc 0124), so the option greys out as soon as the
    // row becomes the bundle-wide one. A selection already made is left
    // alone — silently downgrading what somebody chose is worse than the
    // sentence the save gives them.
    const admin = prefix.closest('tr').querySelector('[data-f="perm"] option[value="admin"]');
    admin.disabled = !prefix.value.trim();
    admin.title = admin.disabled ? 'ナレッジベース全体の「付与」は OCHAKAI_ADMINS で決めます' : '';
  });

  // The first row on an empty policy is the one that says what holds
  // now — everybody authenticated reads and writes the whole bundle — so
  // saving it alone changes nothing, and the boundary starts from where
  // the deployment stands instead of from a blank row that would shut
  // everybody else out at once.
  $('#access-add').addEventListener('click', () => {
    const first = !rowsBody.children.length && !rules.length;
    rowsBody.insertAdjacentHTML('beforeend', editRow(first
      ? { prefix: '', principal: ANY_PRINCIPAL, may_write: true }
      : { prefix: '', principal: '', may_write: false }));
    afterRowsChanged();
    rowsBody.lastElementChild.querySelector('[data-f="prefix"]').focus();
  });
  $('#access-save').addEventListener('click', () => saveAccess(rules, version, mine, focus));
}

// afterRowsChanged keeps the "nothing here yet" line honest.
function afterRowsChanged() {
  $('#access-empty').hidden = !!$('#access-rows tbody').children.length;
}

// currentRules reads the rows as they stand, without judging them: the
// document view renders half-typed rows too, and the save is where a bad
// one is refused.
function currentRules() {
  return [...$('#access-rows tbody').children].map(tr => {
    const val = f => tr.querySelector(`[data-f="${f}"]`).value;
    const perm = val('perm');
    return {
      prefix: val('prefix'),
      principal: joinPrincipal(val('kind'), val('name')),
      may_write: perm !== 'read',
      ...(perm === 'admin' ? { may_admin: true } : {}),
    };
  });
}

// changeLines says what a save changes, one line per principal and
// directory where it starts, in the words the people it changes it for
// would use. What a bounded caller cannot see — the rules above their
// subtree — is not in either document, so a line here is about the
// rules in front of them.
export function changeLines(before, after, known = []) {
  return diffEffective(before, after, known).map(c => {
    const who = c.principal === ANY_PRINCIPAL ? '認証された全員' : c.principal;
    const where = c.dir || 'ナレッジベース全体';
    if (c.to === null) return `− ${who} は ${where} が見えなくなります`;
    if (c.from === null) return `+ ${who} は ${where} を${LEVEL_LABELS[c.to]}できるようになります`;
    const up = ['read', 'write', 'admin'].indexOf(c.to) > ['read', 'write', 'admin'].indexOf(c.from);
    return `${up ? '+' : '−'} ${who} は ${where} で ${LEVEL_LABELS[c.from]} から ${LEVEL_LABELS[c.to]} になります`;
  });
}

async function saveAccess(rules, version, mine, focus) {
  const errBox = $('#access-error');
  errBox.innerHTML = '';
  [...$('#access-rows tbody').children].forEach(tr => tr.classList.remove('invalid'));
  let next;
  try {
    next = validateRules(currentRules());
  } catch (e) {
    // Which row is wrong is the whole reason this check is in the page:
    // the server validates it again and stays the judge, but only what
    // is in front of the operator can point at the row.
    const tr = e.row ? $('#access-rows tbody').children[e.row - 1] : null;
    if (tr) {
      tr.classList.add('invalid');
      tr.scrollIntoView({ block: 'nearest' });
    }
    errBox.innerHTML = `<div class="error-banner" role="alert">${esc(e.message)}</div>`;
    return;
  }
  // The two crossings that change what the deployment *is*, rather than
  // which side of an existing boundary somebody stands on. Both are one
  // click away, and neither is undoable by reading the page again.
  if (!rules.length && next.length && !await askConfirm('アクセス制限を始めますか？',
    'これが最初の一行です。保存すると、いま全部を読み書きできている全員に、同時にアクセス制限がかかります。', '保存する')) return;
  if (rules.length && !next.length && !await askConfirm('付与をすべて削除しますか？',
    'アクセス制限が無くなり、ここに届く人はまた全部を読み書きできます。', 'すべて削除する')) return;
  // Every other save says what it changes before it does. The document
  // is replaced whole, and the way a dropped row used to be noticed was
  // the person it dropped saying they could not read any more.
  if (rules.length && next.length) {
    const lines = changeLines(rules, next, knownDirs());
    if (!lines.length) {
      if (!await askConfirm('変更はありません', '行は変わりましたが、誰のできることも変わりません。このまま保存しますか？', '保存する')) return;
    } else if (!await askConfirm('この保存で変わること', lines.join('\n'), '保存する')) return;
  }
  try {
    const saved = await api('/api/v1/access',
      { method: 'PUT', body: { rules: next }, ifMatch: version ? `"${version}"` : undefined });
    toast('アクセスポリシーを保存しました。');
    renderAccess(saved.rules || [], saved.version, saved.mine, focus);
  } catch (e) {
    // The precondition failed: somebody replaced the policy while this
    // page held it. Saying so is the whole point — the alternative was
    // this save quietly removing their rules.
    //
    // The forbidden branch shows only on a deployment with no grants:
    // reading the policy is open while there are no rules, so this page
    // is here for everybody, and only the save learns that placing the
    // first rule is an administrator's operation (design doc 0122).
    // Nothing was written, and saying so is the difference from what
    // this used to do.
    let message;
    if (e.code === 'precondition_failed') {
      message = 'このページを開いたあとに、別の誰かがポリシーを保存しました。上書きせずに止めています。書いたものは残っているので、ページを読み込み直して編集をやり直してください。';
    } else if (e.code === 'forbidden') {
      message = 'アクセスポリシーを編集できるのは <code>OCHAKAI_ADMINS</code> が名指す管理者だけです。付与が一つも無いあいだは誰でもこのページを読めますが、最初の一行を置けるのは管理者だけです。保存はしていません。';
    } else {
      message = `保存できませんでした: ${esc(e.message)}`;
    }
    errBox.innerHTML = `<div class="error-banner" role="alert">${message}</div>`;
  }
}

// accessHash is the page narrowed to one directory, for the link the
// browse page carries.
export function accessHash(prefix) {
  const p = (prefix || '').replace(/^\/+|\/+$/g, '');
  return p ? `#/access/in/${idPath(p)}` : '#/access';
}
