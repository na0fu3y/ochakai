// Who may read and write under which directory (design doc 0109), on
// the surface the person who decides it already uses.
//
// The question arrives in two shapes, and each has its page. "Who can
// see personnel/" is about a directory, and is answered and changed on
// that directory's own page (loadDirAccess): the rules set there, what
// reaches it from above, and what is set beneath. "What does all of it
// add up to" is about the base, and is アクセス: every directory against
// every principal, one principal on their own, and the whole list of
// rules, which is where the ones on no directory are edited.
//
// Everything shown is computed from the one document in policy.js; the
// server holds no explanation of its own (decision 0170). It is sent
// whole too: a save from either page replaces the policy the way
// `ochakai access -f` does, which is what §5 decided and what keeps the
// wire at one verb instead of three, and it says first what the
// replacement changes for whom.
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
  ACTOR_KINDS, ANY_PRINCIPAL, LEVEL_LABELS, aroundDir, diffEffective, dirsOf, effectiveAt, joinPrincipal,
  levelOf, mayAdminister, principalsOf, redundant, replaceAt, splitPrincipal, validateRules,
} from '../policy.js';
import { setUnsaved } from '../router.js';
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

// readPolicy fetches the policy into { rules, version, mine }, or says in
// box why it could not and returns null.
async function readPolicy(box) {
  try {
    const got = await api('/api/v1/access');
    return { rules: got.rules || [], version: got.version, mine: got.mine };
  } catch (e) {
    if (box.isConnected) {
      box.innerHTML = e.code === 'forbidden'
        ? `<div class="empty">アクセスのルールを閲覧できるのは、<code>OCHAKAI_ADMINS</code> に登録された管理者だけです。</div>`
        : `<div class="error-banner" role="alert">${esc(failed('ルールを読み込めませんでした', e))}</div>`;
    }
    return null;
  }
}

// viewAccess opens the page of the whole base: what the rules add up to,
// or with mode 'rules' the list of them.
export async function viewAccess(mode = '') {
  view.innerHTML = `<h1 class="section-title">アクセス</h1><div id="access">${LOADING}</div>`;
  const box = $('#access');
  const policy = await readPolicy(box);
  if (policy && box.isConnected) renderAccess(box, policy, mode);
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

// The same, leading to where the rules set there are edited: the
// directory's own page, or the list for the ones on no directory.
function whereLink(prefix, name = whereHTML(prefix)) {
  return `<a href="${prefix ? accessHash(prefix) : RULES_HASH}">${name}</a>`;
}
const RULES_HASH = '#/access/rules';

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
  if (e.level === null) return '<td><span class="muted">·</span></td>';
  const via = e.via.map(i => `ルール ${i + 1}`).join('、');
  const where = e.via.map(i => rules[i].prefix || 'ナレッジベース全体');
  const title = e.direct
    ? `${via} で設定されています`
    : `${via}(${where.join('、')})から継承しています`;
  const dup = e.direct && e.via.some(i => redundantRows.some(o => o.rule === i));
  const dupNote = dup ? ' <span class="eff-dup" title="上位のディレクトリで同じ権限が付与済みのため、このルールは不要です">重複</span>' : '';
  return `<td class="${e.direct ? 'direct' : 'inherited'}" title="${esc(title)}">${esc(LEVEL_LABELS[e.level])}${e.direct ? '' : '<span class="eff-up" aria-hidden="true">↑</span>'}${dupNote}</td>`;
}

function gridHTML(rules) {
  const dirs = dirsOf(rules, knownDirs());
  const principals = principalsOf(rules);
  const dup = redundant(rules);
  const head = principals.map(p => `<th>${whoHTML(p)}</th>`).join('');
  const body = dirs.map(d => {
    const depth = Math.min(d ? d.split('/').length : 0, 6);
    const name = d ? `<code class="mono">${esc(d.split('/').at(-1))}/</code>` : 'ナレッジベース全体';
    return `<tr><th class="depth-${depth}">${whereLink(d, name)}</th>${
      principals.map(p => cellHTML(rules, p, d, dup)).join('')}</tr>`;
  }).join('');
  return `<div class="scroll-x"><table class="rules eff-grid">
      <thead><tr><th>ディレクトリ</th>${head}</tr></thead><tbody>${body}</tbody></table></div>
    <p class="access-note">↑ は上位のディレクトリから継承した権限です。ディレクトリを開くと、そのディレクトリのルールを変更できます。</p>`;
}

// ---- One principal across the tree ----

// An address typed on its own is a person's. Read as written it would
// match nothing but the rule for everybody, and the page would answer
// "no access" about somebody who has it.
function typedPrincipal(text) {
  const t = text.trim();
  return !t || t === ANY_PRINCIPAL || ACTOR_KINDS.some(k => t.startsWith(k + ':')) ? t : joinPrincipal('human', t);
}

function personHTML(rules, p) {
  const rows = dirsOf(rules, knownDirs()).map(d => {
    const e = effectiveAt(rules, p, d);
    if (e.level === null) {
      return `<tr><td>${whereLink(d)}</td><td class="muted">なし</td>
        <td class="muted">該当するルールがないため、表示されません</td></tr>`;
    }
    const why = e.via.map(i => `${rules[i].prefix || 'ナレッジベース全体'}(${
      rules[i].principal === ANY_PRINCIPAL ? '全員' : p.startsWith('human:') ? 'このユーザー' : 'このプロセス'})`).join('、');
    return `<tr><td>${whereLink(d)}</td><td>${esc(LEVEL_LABELS[e.level])}</td><td>${esc(why)}</td></tr>`;
  }).join('');
  return `<div class="scroll-x"><table class="rules">
      <thead><tr><th>ディレクトリ</th><th>権限</th><th>設定元</th></tr></thead><tbody>${rows}</tbody></table></div>`;
}

// What the rules add up to, for everybody they name or — with a name in
// the box — for one principal, whom the rules need not name at all.
function effectiveHTML(rules) {
  const options = principalsOf(rules).filter(p => p !== ANY_PRINCIPAL)
    .map(p => `<option value="${esc(p.replace(/^human:/, ''))}">`).join('');
  return `<div class="check-form">
      <label for="access-check-who">確認するユーザー</label>
      <input type="text" id="access-check-who" class="mono" list="access-principals"
        placeholder="例: sato@example.co.jp" autocomplete="off">
      <datalist id="access-principals">${options}</datalist>
    </div>
    <div id="access-effective">${gridHTML(rules)}</div>`;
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

// One grant as a row of controls. Every cell is the thing the wire
// carries, spelled the way the person deciding it says it out loud: a
// directory, somebody, and what they may do there. On a directory's own
// page (here) the directory is the page, so the row does not ask for it.
function editRow(r, here = '') {
  const prefix = here || r.prefix || '';
  const { kind, name } = splitPrincipal(r.principal);
  const perm = levelOf(r);
  const kinds = ACTOR_KINDS
    .map(k => `<option value="${esc(k)}"${k === kind ? ' selected' : ''}>${esc(KIND_LABELS[k] || k + ':')}</option>`)
    .join('');
  const perms = PERMS
    .map(([v, label]) => `<option value="${v}"${v === perm ? ' selected' : ''}`
      + `${v === 'admin' && !prefix.trim() ? ' disabled' : ''}>${label}</option>`)
    .join('');
  return `<tr>
    ${here ? '' : `<td class="rule-n"></td>
    <td><input type="text" class="mono" data-f="prefix" list="access-dirs" value="${esc(prefix)}"
          placeholder="ナレッジベース全体" aria-label="ディレクトリ"></td>`}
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

// ---- The rows, on either page ----

// The table of controls and what goes under it. here is the directory
// whose page this is, '' for the list of every rule.
function editorHTML(rules, here = '') {
  return `<div class="write-only" id="access-edit">
      <div class="scroll-x" id="access-table">
        <table class="rules edit${here ? ' placed' : ''}" id="access-rows">
          <thead><tr>${here ? '' : '<th>#</th><th>ディレクトリ</th>'}<th>対象</th><th>権限</th><th>設定者</th><th></th></tr></thead>
          <tbody>${rules.map(r => editRow(r, here)).join('')}</tbody>
        </table>
      </div>
      ${here ? '' : `<datalist id="access-dirs">${knownDirs().map(p => `<option value="${esc(p)}">`).join('')}</datalist>`}
      <div id="access-error"></div>
      <div class="toolbar access-actions">
        <button class="btn" id="access-add" type="button">ルールを追加</button>
        <button class="btn primary" id="access-save" type="button" hidden>保存</button>
      </div>
    </div>`;
}

// wireEditor makes the rows work: blank() is the rule an added row
// starts from, changed(n) hears how many rows there are, and save(rows)
// takes them as they stand.
function wireEditor({ here = '', blank, changed = () => {}, save }) {
  const rowsBody = $('#access-rows tbody');
  let dirty = false;
  setUnsaved(() => dirty);
  // The save is there once there is something to save, and the table once
  // it has a row.
  const redraw = touched => {
    dirty ||= touched;
    $('#access-table').hidden = !rowsBody.children.length;
    $('#access-save').hidden = !dirty;
    changed(rowsBody.children.length);
  };
  redraw(false);

  // The row's own controls, delegated so that a row added after this
  // render behaves like one that came from the server.
  rowsBody.addEventListener('click', e => {
    const del = e.target.closest('[data-del]');
    if (!del) return;
    del.closest('tr').remove();
    redraw(true);
  });
  rowsBody.addEventListener('change', e => {
    redraw(true);
    const kind = e.target.closest('[data-f="kind"]');
    if (!kind) return;
    // "everybody" has no name to type, so the box goes away rather than
    // sitting there being ignored.
    kind.closest('tr').querySelector('[data-f="name"]').hidden = kind.value === ANY_PRINCIPAL;
  });
  rowsBody.addEventListener('input', e => {
    redraw(true);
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
  $('#access-add').addEventListener('click', () => {
    rowsBody.insertAdjacentHTML('beforeend', editRow(blank(rowsBody.children.length), here));
    redraw(true);
    rowsBody.lastElementChild.querySelector(here ? '[data-f="name"]' : '[data-f="prefix"]').focus();
  });
  $('#access-save').addEventListener('click', () => {
    $('#access-error').innerHTML = '';
    [...rowsBody.children].forEach(tr => tr.classList.remove('invalid'));
    let rows;
    try {
      rows = validateRules(currentRules(here));
    } catch (e) {
      // Which row is wrong is the whole reason this check is in the page:
      // the server validates it again and stays the judge, but only what
      // is in front of the operator can point at the row.
      const tr = e.row ? rowsBody.children[e.row - 1] : null;
      if (tr) {
        tr.classList.add('invalid');
        tr.scrollIntoView({ block: 'nearest' });
      }
      $('#access-error').innerHTML = `<div class="error-banner" role="alert">${esc(e.message)}</div>`;
      return;
    }
    save(rows);
  });
}

// currentRules reads the rows as they stand, without judging them: the
// save is where a bad one is refused.
function currentRules(here) {
  return [...$('#access-rows tbody').children].map(tr => {
    const val = f => tr.querySelector(`[data-f="${f}"]`).value;
    const perm = val('perm');
    return {
      prefix: here || val('prefix'),
      principal: joinPrincipal(val('kind'), val('name')),
      may_write: perm !== 'read',
      ...(perm === 'admin' ? { may_admin: true } : {}),
    };
  });
}

// ---- アクセス: the whole base ----

// policy.version is what the editor sends back as If-Match: the page
// saves the policy it read, and refuses rather than dropping the rules
// somebody else added in between (design doc 0120). policy.mine is the
// rows naming this caller, undefined when nothing bounds them.
function renderAccess(box, policy, mode) {
  const { rules, mine } = policy;
  const bounded = mine !== undefined;
  // A bounded caller with nothing to edit reads where they stand, and
  // the page ends there: the editor would be a control that can only
  // ever 403.
  const mineBlock = bounded ? `<h2 class="access-h">自分の権限</h2>${mineHTML(mine)}` : '';
  if (bounded && !rules.length) {
    box.innerHTML = mineBlock;
    return;
  }
  // With no rules there is nothing to add up, and the first one is
  // written on the list — so that is the page, without the tabs.
  const listing = mode === 'rules' || !rules.length;
  const tab = (href, label, on) => `<a class="qtab${on ? ' active' : ''}" href="${href}"${on ? ' aria-current="page"' : ''}>${label}</a>`;
  box.innerHTML = `
    ${mineBlock}
    ${bounded ? '<h2 class="access-h">管理しているルール</h2>' : ''}
    ${rules.length ? `<nav class="queue-tabs page-tabs" aria-label="アクセスの表示">${
      tab('#/access', '有効な権限', !listing)}${tab(RULES_HASH, 'ルール', listing)}</nav>` : ''}
    ${listing ? `${rulesHTML(rules)}
      <div class="read-only-note">読み取り専用のため、ルールは変更できません。</div>
      <p id="access-empty"${rules.length ? ' hidden' : ''}>ルールが 1 件もないため、接続できる全員がすべてのナレッジを閲覧、編集できます。ルールを保存すると、許可したユーザーと管理者以外は閲覧できなくなります。</p>
      ${editorHTML(rules)}` : effectiveHTML(rules)}
    ${RULES_HELP}`;

  if (!listing) {
    const who = $('#access-check-who');
    const draw = () => {
      const p = typedPrincipal(who.value);
      $('#access-effective').innerHTML = p ? personHTML(rules, p) : gridHTML(rules);
    };
    who.addEventListener('change', draw);
    // Emptying the box is asking for everybody again.
    who.addEventListener('input', () => { if (!who.value) draw(); });
    return;
  }
  wireEditor({
    // The first row on an empty policy is the one that says what holds
    // now — everybody authenticated reads and writes the whole bundle — so
    // saving it alone changes nothing, and the boundary starts from where
    // the deployment stands instead of from a blank row that would shut
    // everybody else out at once.
    blank: n => (!n && !rules.length
      ? { prefix: '', principal: ANY_PRINCIPAL, may_write: true }
      : { prefix: '', principal: '', may_write: false }),
    changed: n => { $('#access-empty').hidden = !!(n || rules.length); },
    save: rows => savePolicy(policy, rows, () => viewAccess(mode)),
  });
}

// ---- A directory's own page ----

function placedTable(rules) {
  return `<div class="scroll-x"><table class="rules">
      <thead><tr><th>ディレクトリ</th><th>対象</th><th>権限</th></tr></thead>
      <tbody>${rules.map(r => `<tr><td>${whereLink(r.prefix)}</td><td>${whoHTML(r.principal)}</td><td>${
        esc(LEVEL_LABELS[levelOf(r)])}</td></tr>`).join('')}</tbody></table></div>`;
}

// loadDirAccess fills a directory's アクセス tab: the rules set on it, to
// edit, between what reaches it from above and what is set beneath it.
export async function loadDirAccess(box, dir) {
  const policy = await readPolicy(box);
  if (!policy || !box.isConnected) return;
  const { rules, mine } = policy;
  if (!rules.length && mine === undefined) {
    // The first rule closes every directory without one, so it is not
    // offered from the page of one of them.
    box.innerHTML = `<div class="empty">アクセスは制限されていません。接続できる全員が、すべてのナレッジを閲覧、編集できます。
      <br>制限を始めるには、<a href="${RULES_HASH}">アクセス</a>で最初のルールを追加してください。</div>`;
    return;
  }
  const { here, above, below } = aroundDir(rules, dir, mine);
  if (!mayAdminister(mine, dir)) {
    const reach = [...above, ...here];
    box.innerHTML = `<h2 class="access-h">自分の権限</h2>${reach.length ? placedTable(reach)
      : '<div class="empty">このディレクトリを閲覧する権限がありません。管理者に権限の付与を依頼してください。</div>'}
      <p class="access-note">ほかのユーザーの権限を表示できるのは、このディレクトリの管理者だけです。</p>`;
    return;
  }
  box.innerHTML = `
    <h2 class="access-h">このディレクトリのルール</h2>
    <p class="access-note" id="access-none">このディレクトリに設定したルールはありません。</p>
    ${here.length ? `<div class="read-only-only">${placedTable(here)}</div>` : ''}
    <div class="read-only-note">読み取り専用のため、ルールは変更できません。</div>
    ${editorHTML(here, dir)}
    <h2 class="access-h">上位のディレクトリから継承した権限</h2>
    ${above.length ? placedTable(above) : '<p class="access-note">継承した権限はありません。</p>'}
    ${mine === undefined ? '' : '<p class="access-note">上位のルールのうち、表示されるのは自分と全員に付与されたものだけです。</p>'}
    ${below.length ? `<h2 class="access-h">下位のディレクトリのルール</h2>${placedTable(below)}` : ''}
    ${RULES_HELP}`;
  wireEditor({
    here: dir,
    blank: () => ({ principal: '', may_write: false }),
    changed: n => { $('#access-none').hidden = !!n; },
    save: rows => savePolicy(policy, replaceAt(rules, dir, rows), () => loadDirAccess(box, dir)),
  });
}

// ---- The save ----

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

// savePolicy puts the whole policy back with next in place of the rules
// that were read, after saying what that changes, and calls done once it
// is stored.
async function savePolicy({ rules, version }, next, done) {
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
    await api('/api/v1/access',
      { method: 'PUT', body: { rules: next }, ifMatch: version ? `"${version}"` : undefined });
    toast('ルールを保存しました。');
    setUnsaved(null);
    done();
  } catch (e) {
    // The precondition failed: somebody replaced the policy while this
    // page held it. Saying so is the whole point — the alternative was
    // this save quietly removing their rules.
    //
    // The first forbidden sentence is for a deployment with no grants:
    // reading the policy is open while there are no rules, so this page
    // is here for everybody, and only the save learns that placing the
    // first rule is an administrator's operation (design doc 0122).
    // Nothing was written, and saying so is the difference from what
    // this used to do.
    let message;
    if (e.code === 'precondition_failed') {
      message = '他のユーザーがルールを更新したため、保存できませんでした。入力した内容を控えてからページを再読み込みし、もう一度編集してください。';
    } else if (e.code === 'forbidden' && !rules.length) {
      message = '最初のルールを追加できるのは <code>OCHAKAI_ADMINS</code> に登録された管理者だけのため、保存できませんでした。管理者に依頼してください。';
    } else {
      message = esc(failed('保存できませんでした', e));
    }
    $('#access-error').innerHTML = `<div class="error-banner" role="alert">${message}</div>`;
  }
}

// accessHash is a directory's アクセス tab, or the page of the whole base.
export function accessHash(prefix) {
  const p = (prefix || '').replace(/^\/+|\/+$/g, '');
  return p ? `#/access/in/${idPath(p)}` : '#/access';
}
