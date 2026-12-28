// Who may read and write under which directory (design doc 0109), on
// the surface the person who decides it already uses.
//
// Three ways of reading one document, and one table to edit it. The
// policy is read as a set, because that is how the question arrives —
// "who can see personnel/" — and the set is answered three ways: what
// the rules add up to at each directory (有効な権限), the rules
// themselves (ルール), and what one principal may do (権限の確認). All three are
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
import { failed, fmtDate, idPath } from '../format.js';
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
  view.innerHTML = `<h1 class="section-title">アクセス</h1>${LOADING}`;
  let got;
  try {
    got = await api('/api/v1/access');
  } catch (e) {
    view.innerHTML = `<h1 class="section-title">アクセス</h1>` + (e.code === 'forbidden'
      ? `<div class="empty">アクセスのルールを閲覧できるのは、<code>OCHAKAI_ADMINS</code> に登録された管理者だけです。</div>`
      : `<div class="error-banner" role="alert">${esc(failed('ルールを読み込めませんでした', e))}</div>`);
    return;
  }
  renderAccess(got.rules || [], got.version, got.mine, focus);
}

const KIND_LABELS = { human: 'ユーザー', process: 'プロセス' };

// What a grant lets its principal do, as one choice instead of two
// booleans an operator has to know the implications between. The order
// is the containment: 編集 includes 閲覧, 管理 includes 編集.
const PERMS = [
  ['read', '閲覧'],
  ['write', '編集'],
  ['admin', '管理'],
];

// A person is their address and a process its name with the word beside
// it, as every other page writes them (actorStr); the stored spelling is
// the tooltip.
function whoHTML(principal) {
  if (principal === ANY_PRINCIPAL) return '全員';
  const { kind, name } = splitPrincipal(principal);
  return `<span title="${esc(principal)}">${esc(name)}${
    kind === 'human' ? '' : ` <span class="muted">${esc(KIND_LABELS[kind] || kind)}</span>`}</span>`;
}

function whereHTML(prefix) {
  return prefix
    ? `<code class="mono">${esc(prefix)}/</code>`
    : 'ナレッジベース全体';
}

// ---- 自分の権限: the rows that name this caller ----

function mineHTML(mine) {
  if (!mine.length) {
    return `<div class="empty">権限が付与されていないため、閲覧できるナレッジはありません。管理者に権限の付与を依頼してください。</div>`;
  }
  const rows = mine.map(r => `<tr>
    <td>${whereHTML(r.prefix)}</td>
    <td>${whoHTML(r.principal)}</td>
    <td>${esc(LEVEL_LABELS[levelOf(r)])}</td>
  </tr>`).join('');
  return `<div class="scroll-x"><table class="rules">
      <thead><tr><th>ディレクトリ</th><th>対象</th><th>権限</th></tr></thead>
      <tbody>${rows}</tbody></table></div>
    <p class="access-note">自分と全員に付与された権限です。ここにないディレクトリは、一覧にも検索結果にも表示されません。</p>`;
}

// ---- 有効な権限: the grid ----

function cellHTML(rules, principal, dir, redundantRows) {
  const e = effectiveAt(rules, principal, dir);
  if (e.level === null) return `<td class="eff none" data-dir="${esc(dir)}" data-principal="${esc(principal)}"><span class="muted">·</span></td>`;
  const via = e.via.map(i => `ルール ${i + 1}`).join('、');
  const where = e.via.map(i => rules[i].prefix || 'ナレッジベース全体');
  const title = e.direct
    ? `${via} で設定されています`
    : `${via}(${where.join('、')})から継承しています`;
  const dup = e.direct && e.via.some(i => redundantRows.some(o => o.rule === i));
  const dupNote = dup ? ' <span class="eff-dup" title="上位のディレクトリで同じ権限が付与済みのため、このルールは不要です">重複</span>' : '';
  return `<td class="eff ${e.direct ? 'direct' : 'inherited'}" data-dir="${esc(dir)}" data-principal="${esc(principal)}" title="${esc(title)}">${esc(LEVEL_LABELS[e.level])}${e.direct ? '' : '<span class="eff-up" aria-hidden="true">↑</span>'}${dupNote}</td>`;
}

function gridHTML(rules, focus) {
  const dirs = dirsOf(rules, knownDirs()).filter(d => !focus || d === '' || d === focus
    || d.startsWith(focus + '/') || focus.startsWith(d + '/'));
  const principals = principalsOf(rules);
  const dup = redundant(rules);
  const head = principals.map(p => `<th>${whoHTML(p)}</th>`).join('');
  const body = dirs.map(d => {
    const depth = Math.min(d ? d.split('/').length : 0, 6);
    const name = d ? `<code class="mono">${esc(d.split('/').at(-1))}/</code>` : 'ナレッジベース全体';
    return `<tr><th class="eff-dir depth-${depth}">${name}</th>${
      principals.map(p => cellHTML(rules, p, d, dup)).join('')}</tr>`;
  }).join('');
  return `<div class="scroll-x"><table class="rules eff-grid">
      <thead><tr><th>ディレクトリ</th>${head}</tr></thead><tbody>${body}</tbody></table></div>
    <p class="access-note">↑ は上位のディレクトリから継承した権限です。権限を選択すると、設定元のルールを編集できます。</p>`;
}

// ---- 権限の確認: one principal across the tree ----

// An address typed on its own is a person's. Read as written it would
// match nothing but the rule for everybody, and the page would answer
// "no access" about somebody who has it.
function typedPrincipal(text) {
  const t = text.trim();
  return !t || t === ANY_PRINCIPAL || ACTOR_KINDS.some(k => t.startsWith(k + ':')) ? t : joinPrincipal('human', t);
}

function checkHTML(rules, typed, focus) {
  const p = typedPrincipal(typed || '');
  const candidates = principalsOf(rules).filter(x => x !== ANY_PRINCIPAL);
  const options = candidates.map(c => `<option value="${esc(c.replace(/^human:/, ''))}">`).join('');
  let result = '';
  if (p) {
    const dirs = dirsOf(rules, knownDirs()).filter(d => !focus || d === '' || d === focus
      || d.startsWith(focus + '/') || focus.startsWith(d + '/'));
    const rows = dirs.map(d => {
      const e = effectiveAt(rules, p, d);
      const name = whereHTML(d);
      if (e.level === null) {
        return `<tr><td>${name}</td><td class="muted">なし</td>
          <td class="muted">該当するルールがないため、表示されません</td></tr>`;
      }
      const why = e.via.map(i => `ルール ${i + 1}(${rules[i].prefix || 'ナレッジベース全体'}、${
        rules[i].principal === ANY_PRINCIPAL ? '全員' : p.startsWith('human:') ? 'このユーザー' : 'このプロセス'}、${LEVEL_LABELS[levelOf(rules[i])]})`).join('、');
      return `<tr><td>${name}</td><td>${esc(LEVEL_LABELS[e.level])}</td><td>${esc(why)}</td></tr>`;
    }).join('');
    result = `<div class="scroll-x"><table class="rules">
        <thead><tr><th>ディレクトリ</th><th>権限</th><th>設定元</th></tr></thead><tbody>${rows}</tbody></table></div>`;
  }
  return `<div class="check-form">
      <label for="access-check-who">確認するユーザー</label>
      <input type="text" id="access-check-who" class="mono" list="access-principals" value="${esc((typed || '').trim())}"
        placeholder="sato@example.co.jp" autocomplete="off">
      <datalist id="access-principals">${options}</datalist>
    </div>
    <p class="access-note">保存していない変更は反映されません。</p>
    ${result}`;
}

// ---- ルール: the editor ----

const grantedBy = r => [r.granted_by ? whoHTML(r.granted_by) : '', fmtDate(r.granted_at)].filter(Boolean).join('<br>');

function ruleRow(r) {
  return `<tr>
    <td class="rule-n"></td>
    <td>${whereHTML(r.prefix)}</td>
    <td>${whoHTML(r.principal)}</td>
    <td>${esc(LEVEL_LABELS[levelOf(r)])}</td>
    <td class="granted-by">${grantedBy(r)}</td>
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
    <td class="rule-n"></td>
    <td><input type="text" class="mono" data-f="prefix" list="access-dirs" value="${esc(prefix)}"
          placeholder="ナレッジベース全体" aria-label="ディレクトリ"></td>
    <td class="who">
      <select data-f="kind" aria-label="対象の種類">${kinds}<option value="${ANY_PRINCIPAL}"${kind === ANY_PRINCIPAL ? ' selected' : ''}>全員</option></select>
      <input type="text" class="mono" data-f="name" value="${esc(name)}" placeholder="tanaka@example.co.jp"
             aria-label="対象の名前"${kind === ANY_PRINCIPAL ? ' hidden' : ''}>
    </td>
    <td><select data-f="perm" aria-label="権限">${perms}</select></td>
    <td class="granted-by">${grantedBy(r)}</td>
    <td><button type="button" class="btn" data-del aria-label="ルールの削除">削除</button></td>
  </tr>`;
}

// What a read-only deployment shows in the editor's place.
function rulesHTML(rules) {
  if (!rules.length) return '';
  return `<div class="scroll-x read-only-only">
      <table class="rules">
        <thead><tr><th>#</th><th>ディレクトリ</th><th>対象</th><th>権限</th><th>設定者</th></tr></thead>
        <tbody>${rules.map(ruleRow).join('')}</tbody>
      </table>
    </div>`;
}

const RULES_HELP = `<details class="access-help">
      <summary>権限の仕組み</summary>
      <ul>
        <li>「編集」には閲覧が、「管理」には閲覧と編集が含まれます。「管理」を付与すると、そのディレクトリ以下のルールも変更できます。</li>
        <li>上位のディレクトリの権限は、下位のディレクトリに継承されます。下位のルールで権限を弱めることはできません。</li>
        <li>ルールのないディレクトリは、一覧にも検索結果にも表示されません。アクセスを拒否するルールは作成できません。</li>
        <li>ルールはディレクトリ単位で適用されます。<code>sales</code> のルールは <code>sales/orders</code> に適用され、<code>sales-legacy</code> には適用されません。</li>
        <li>ナレッジベース全体の「管理」は、環境変数 <code>OCHAKAI_ADMINS</code> で設定します。全体の集計、エクスポート、ディレクトリの移動は、この管理者だけが実行できます。</li>
        <li>閲覧できるナレッジの本文に他のナレッジのパスが書かれている場合、閲覧権限がなくてもそのパスは表示されます。</li>
      </ul>
    </details>`;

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
  const mineBlock = bounded ? `<h2 class="access-h">自分の権限</h2>${mineHTML(mine)}` : '';
  if (bounded && !rules.length) {
    view.innerHTML = `<h1 class="section-title">アクセス</h1>${mineBlock}`;
    return;
  }
  // The editor opens on the rules when there are none to add up —
  // the first grant is written there — and on what they add up to
  // otherwise, which is the question an operator comes with.
  let mode = rules.length ? 'effective' : 'rules';
  let checkWho = '';
  const focusNote = focus
    ? `<div class="walked-from"><code class="mono">${esc(focus)}/</code> の権限を表示しています。<a href="#/access">全体を表示</a></div>`
    : '';

  view.innerHTML = `
    <h1 class="section-title">アクセス</h1>
    ${mineBlock}
    ${bounded ? '<h2 class="access-h">管理しているルール</h2>' : ''}
    ${focusNote}
    <div class="tabs" id="access-modes" role="tablist"${rules.length ? '' : ' hidden'}>
      <button type="button" data-mode="effective" role="tab">有効な権限</button>
      <button type="button" data-mode="rules" role="tab">ルール</button>
      <button type="button" data-mode="check" role="tab">権限の確認</button>
    </div>
    <div id="access-effective"></div>
    <div id="access-check"></div>
    <div id="access-rules">
      ${rulesHTML(rules)}
      <div class="read-only-note">読み取り専用のため、ルールは変更できません。</div>
      <div class="write-only" id="access-edit">
        <div class="scroll-x" id="access-table">
          <table class="rules edit" id="access-rows">
            <thead><tr><th>#</th><th>ディレクトリ</th><th>対象</th><th>権限</th><th>設定者</th><th></th></tr></thead>
            <tbody>${rules.map(editRow).join('')}</tbody>
          </table>
        </div>
        <datalist id="access-dirs">${knownDirs().map(p => `<option value="${esc(p)}">`).join('')}</datalist>
        <p id="access-empty">ルールが 1 件もないため、接続できる全員がすべてのナレッジを閲覧、編集できます。ルールを保存すると、許可したユーザーと管理者以外は閲覧できなくなります。</p>
        <div id="access-error"></div>
        <div class="toolbar access-actions">
          <button class="btn" id="access-add" type="button">ルールを追加</button>
          <button class="btn primary" id="access-save" type="button">保存</button>
        </div>
      </div>
      ${RULES_HELP}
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
      afterRowsChanged(rules);
    }
    tr.scrollIntoView({ block: 'nearest' });
    tr.querySelector('[data-f="perm"]').focus();
  });
  show(mode);

  const rowsBody = $('#access-rows tbody');
  if (!rowsBody) return; // read-only: the editor is not on the page
  afterRowsChanged(rules);

  // The row's own controls, delegated so that a row added after this
  // render behaves like one that came from the server.
  rowsBody.addEventListener('click', e => {
    const del = e.target.closest('[data-del]');
    if (!del) return;
    del.closest('tr').remove();
    afterRowsChanged(rules);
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
    admin.title = admin.disabled ? 'ナレッジベース全体の「管理」は OCHAKAI_ADMINS で設定します' : '';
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
    afterRowsChanged(rules);
    rowsBody.lastElementChild.querySelector('[data-f="prefix"]').focus();
  });
  $('#access-save').addEventListener('click', () => saveAccess(rules, version, mine, focus));
}

// afterRowsChanged keeps the page to what there is: with no rule saved
// and none being written, a sentence and one button, not a table of
// headings with a save under it. A saved policy whose rows have all been
// removed keeps the save, which is how the removal is made.
function afterRowsChanged(rules) {
  const rows = $('#access-rows tbody').children.length;
  $('#access-empty').hidden = !!(rows || rules.length);
  $('#access-table').hidden = !rows;
  $('#access-save').hidden = !rows && !rules.length;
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
    const who = c.principal === ANY_PRINCIPAL ? '全員' : c.principal;
    const where = c.dir || 'ナレッジベース全体';
    if (c.to === null) return `− ${who}: ${where} を閲覧できなくなります`;
    if (c.from === null) return `+ ${who}: ${where} の「${LEVEL_LABELS[c.to]}」が付与されます`;
    const up = ['read', 'write', 'admin'].indexOf(c.to) > ['read', 'write', 'admin'].indexOf(c.from);
    return `${up ? '+' : '−'} ${who}: ${where} の権限が「${LEVEL_LABELS[c.from]}」から「${LEVEL_LABELS[c.to]}」に変わります`;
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
  if (!rules.length && next.length && !await askConfirm('アクセス制限を有効にしますか？',
    'ルールのないディレクトリは、管理者以外の全員に表示されなくなります。', '保存する')) return;
  if (rules.length && !next.length && !await askConfirm('すべてのルールを削除しますか？',
    'アクセス制限が解除され、接続できる全員がすべてのナレッジを閲覧、編集できるようになります。', 'すべて削除する')) return;
  // Every other save says what it changes before it does. The document
  // is replaced whole, and the way a dropped row used to be noticed was
  // the person it dropped saying they could not read any more.
  if (rules.length && next.length) {
    const lines = changeLines(rules, next, knownDirs());
    if (!lines.length) {
      if (!await askConfirm('ルールを保存しますか？', 'この変更で権限が変わるユーザーはいません。', '保存する')) return;
    } else if (!await askConfirm('ルールを保存しますか？', lines.join('\n'), '保存する')) return;
  }
  try {
    const saved = await api('/api/v1/access',
      { method: 'PUT', body: { rules: next }, ifMatch: version ? `"${version}"` : undefined });
    toast('ルールを保存しました。');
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
      message = '他のユーザーがルールを更新したため、保存できませんでした。入力した内容を控えてからページを再読み込みし、もう一度編集してください。';
    } else if (e.code === 'forbidden') {
      message = '最初のルールを追加できるのは <code>OCHAKAI_ADMINS</code> に登録された管理者だけのため、保存できませんでした。管理者に依頼してください。';
    } else {
      message = esc(failed('保存できませんでした', e));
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
