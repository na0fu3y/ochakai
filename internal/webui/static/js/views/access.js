// Who may read, write and verify in a directory (design doc 0109), on the page of
// that directory; the whole base is the one with no name.
//
// A page lists what holds there: the grants placed on it, the ones it
// inherits from above, and, on their own, the ones beneath it. A grant is
// given or changed in a window beside that list, one at a time, which
// says what saving it changes for whom before it is saved.
//
// Everything shown is computed from the one document in policy.js; the
// server holds no explanation of its own (decision 0170). It is sent
// whole too: a save replaces the policy the way `ochakai access -f` does,
// which is what §5 decided and what keeps the wire at one verb instead of
// three. The JSON form stays on the CLI (`ochakai access --json` / `-f`),
// which is where git and automation take it from.
//
// A caller the policy bounds reads the page too, and reads the rows that
// name them: the page then says where they stand instead of what
// everybody else may do.

import { api, toast } from '../api.js';
import { askConfirm } from '../dialog.js';
import { $ } from '../dom.js';
import { esc } from '../escape.js';
import { accessHash, failed, fmtDate } from '../format.js';
import {
  ACTOR_KINDS, ANY_PRINCIPAL, LEVELS, LEVEL_LABELS, aroundDir, changeLines, joinPrincipal, levelOf,
  mayAdminister, principalsOf, splitPrincipal, standingLine, started, validPrincipal, withGrant,
} from '../policy.js';
import { setMine } from '../rights.js';
import { knownDirs } from '../tree.js';

// The アクセス tab is absent until the deployment answers for it. The
// policy read answers everybody — a bounded caller reads the rows that
// name them — so what the answer decides is which page this is: the
// editor, for a caller the answer hands rules to replace or no bound at
// all, or the caller's own standing. Same shape as the read-only
// banner — what the page offers comes from the server's own answer and
// never from anything configured in the browser, which is what keeps
// one page servable two ways (design doc 0130 §1).
export async function markAccessTab() {
  try {
    const got = await api('/api/v1/access');
    setMine(got.mine);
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
    setMine(got.mine); // a save here can have changed it
    return { rules: got.rules || [], version: got.version, mine: got.mine };
  } catch (e) {
    if (box.isConnected) {
      box.innerHTML = e.code === 'forbidden'
        ? `<div class="empty">アクセスの権限を閲覧できるのは、<code>OCHAKAI_ADMINS</code> に登録された管理者だけです。</div>`
        : `<div class="error-banner" role="alert">${esc(failed('権限を読み込めませんでした', e))}</div>`;
    }
    return null;
  }
}

const KIND_LABELS = { human: 'ユーザー', process: 'プロセス' };
const PENCIL = '<svg viewBox="0 0 16 16" aria-hidden="true"><path d="M3 13l.6-2.8 7-7a1 1 0 0 1 1.4 0l.8.8a1 1 0 0 1 0 1.4l-7 7L3 13z" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linejoin="round"/></svg>';

const nameOf = principal => principal === ANY_PRINCIPAL ? '全員' : splitPrincipal(principal).name;

// A person is their address and a process its name with the word beside
// it, as every other page writes them (actorStr); the stored spelling is
// the tooltip.
function whoHTML(principal) {
  if (principal === ANY_PRINCIPAL) return '全員';
  const { kind, name } = splitPrincipal(principal);
  return `<span title="${esc(principal)}">${esc(name)}${
    kind === 'human' ? '' : ` <span class="muted">${esc(KIND_LABELS[kind] || kind)}</span>`}</span>`;
}

// typedPrincipal reads a name as it is typed: the one the rules name it
// by, and a person's address otherwise.
function typedPrincipal(text, rules) {
  const t = text.trim();
  if (!t || t === ANY_PRINCIPAL || ACTOR_KINDS.some(k => t.startsWith(k + ':'))) return t;
  if (t === '全員') return ANY_PRINCIPAL;
  return principalsOf(rules).find(p => nameOf(p) === t) || joinPrincipal('human', t);
}

// grantsTable draws a row to a grant. The place it was given is a link to
// the page it is changed on, and left out for the ones given here, with
// its heading where that is all of them. editable keeps the pencils'
// column in both tables, so the two line up.
function grantsTable(rows, place, { dir = null, editable = false, edit = () => false } = {}) {
  const placed = rows.some(r => (r.prefix || '') !== dir);
  return `<table class="grants">
      <thead><tr><th class="who">ユーザー</th><th class="level">権限</th><th class="from">${placed ? place : ''}</th>${
        editable ? '<th class="edit write-only"></th>' : ''}</tr></thead>
      <tbody>${rows.map(r => {
        const at = r.prefix || '', own = at === dir;
        return `<tr${own ? ' class="own"' : ''}><td class="who">${whoHTML(r.principal)}</td>
          <td class="level">${esc(LEVEL_LABELS[levelOf(r)])}</td>
          <td class="from" data-h="${place}">${own ? '' : `<a href="${accessHash(at)}">${esc(at || 'ナレッジ全体')}</a>`}</td>${
            editable ? `<td class="edit write-only">${edit(r) ? `<button type="button" class="pencil write-only" data-edit="${esc(r.principal)}" aria-label="${esc(nameOf(r.principal))} の権限を直す">${PENCIL}</button>` : ''}</td>` : ''}</tr>`;
      }).join('')}</tbody></table>`;
}

const HELP = `<details class="access-help">
      <summary>権限の仕組み</summary>
      <ul>
        <li>権限は「閲覧」「編集」「承認」「管理」の順に広くなり、広い権限には狭い権限がすべて含まれます。</li>
        <li>「編集」があると、ナレッジを作成、編集できます。検証はできません。一度も検証されていないナレッジは、却下、削除、移動もできます。</li>
        <li>「承認」があると、ナレッジを検証できます。一度でも検証されたナレッジを却下、削除、移動できるのは、「承認」以上の権限があるユーザーだけです。</li>
        <li>「管理」があると、そのディレクトリ以下のアクセスを付与できます。</li>
        <li>上位のディレクトリの権限は、下位のディレクトリに継承されます。下位で権限を弱めることはできません。</li>
        <li>権限のないディレクトリは、一覧にも検索結果にも表示されません。アクセスを拒否する設定はありません。</li>
        <li>権限はディレクトリ単位で適用されます。<code>sales</code> の権限は <code>sales/orders</code> に適用され、<code>sales-legacy</code> には適用されません。</li>
        <li>ナレッジ全体の管理者は、環境変数 <code>OCHAKAI_ADMINS</code> で設定します。この管理者は、ここに名前がなくてもすべての操作ができます。全体の集計、エクスポート、ディレクトリの移動は、この管理者だけが実行できます。</li>
        <li>閲覧できるナレッジの本文に他のナレッジのパスが書かれている場合、閲覧権限がなくてもそのパスは表示されます。</li>
      </ul>
    </details>`;

const FROZEN = '<div class="read-only-note">読み取り専用のため、権限は変更できません。</div>';

// loadDirAccess fills a directory's アクセス page, '' being the whole
// base: box takes the lists, and the button to give access goes beside
// the title.
export async function loadDirAccess(box, dir) {
  const policy = await readPolicy(box);
  if (!policy || !box.isConnected) return;
  const { rules, mine } = policy;
  const bounded = mine !== undefined;
  const can = mayAdminister(mine, dir);
  const open = !rules.length && !bounded;
  // The first rule closes every directory without one, so it is not
  // offered from the page of one of them.
  if (open && dir) {
    box.innerHTML = `<div class="empty">制限はありません。接続できる全員が、すべてのナレッジを閲覧、編集、検証できます。
      <br>制限を始めるには、<a href="${accessHash('')}">ナレッジ全体のアクセス</a>で最初の権限を付与してください。</div>`;
    return;
  }
  const { here, above, below } = aroundDir(rules, dir, mine);
  // Who may administer a directory is appointed by the base's own
  // administrators, so a directory's cannot change that row.
  const editable = r => can && (r.prefix || '') === dir && !(bounded && levelOf(r) === 'admin');

  box.innerHTML = `
    ${FROZEN}
    ${open ? '<p class="access-answer">制限はありません。接続できる全員が、すべてのナレッジを閲覧、編集、検証できます。</p>' : ''}
    ${can && !open ? `<div class="access-tools">
      <div class="access-who"><label for="access-who">ユーザーで確かめる</label>
        <input type="text" id="access-who" list="access-principals" placeholder="sato@example.co.jp" autocomplete="off">
        <datalist id="access-principals">${principalsOf(rules).filter(p => p !== ANY_PRINCIPAL).map(p => `<option value="${esc(nameOf(p))}">`).join('')}</datalist></div>
      ${above.length ? '<label class="check"><input type="checkbox" id="access-inherited" checked>継承した権限も表示</label>' : ''}
    </div>` : ''}
    <p class="access-answer" id="access-answer" role="status" hidden></p>
    <div id="access-list"></div>
    ${HELP}
    ${can ? '<dialog id="access-edit" class="write-only" aria-labelledby="access-title"></dialog>' : ''}`;

  const draw = () => {
    const who = typedPrincipal($('#access-who')?.value || '', rules);
    const inherited = $('#access-inherited')?.checked ?? true;
    const about = r => !who || r.principal === who || r.principal === ANY_PRINCIPAL;
    // The nearest first: the ones given here, then up the path.
    const list = [...here, ...(inherited ? [...above].reverse() : [])].filter(about);
    const beneath = below.filter(about);
    const answer = $('#access-answer');
    answer.hidden = !who;
    answer.textContent = who ? standingLine([...here, ...above], who, dir, bounded) : '';
    $('#access-list').innerHTML = `
      ${list.length ? grantsTable(list, '継承元', { dir, editable: can, edit: editable }) : who || open ? '' : `<div class="empty">${emptyText()}</div>`}
      ${beneath.length ? `<h2 class="access-h">下の階層で付与した権限</h2>${grantsTable(beneath, '付与した場所', { editable: can })}` : ''}
      ${!bounded ? '' : `<p class="access-note">${can ? '上位で付与した権限のうち、表示されるのは自分と全員のものだけです。'
        : 'ほかのユーザーの権限を表示できるのは、そのディレクトリの管理者だけです。'}</p>`}`;
  };
  const emptyText = () => {
    if (!can) {
      return !mine.length ? '権限が付与されていないため、閲覧できるナレッジはありません。管理者に権限の付与を依頼してください。'
        : dir ? 'このディレクトリを閲覧する権限がありません。管理者に権限の付与を依頼してください。' : 'ナレッジ全体への権限はありません。';
    }
    if (!dir) return 'ナレッジ全体に付与した権限はありません。';
    return above.length ? 'このディレクトリで付与した権限はありません。' : '権限が付与されていないため、管理者のほかには表示されません。';
  };
  draw();

  $('#access-who')?.addEventListener('change', draw);
  // Emptying the box is asking for everybody again.
  $('#access-who')?.addEventListener('input', e => { if (!e.target.value) draw(); });
  $('#access-inherited')?.addEventListener('change', draw);
  if (!can) return;
  const again = async () => {
    await loadDirAccess(box, dir);
    $('#access-grant')?.focus(); // the row or the button that opened the window was drawn again
  };
  $('#access-list').addEventListener('click', e => {
    const b = e.target.closest('[data-edit]');
    if (b) openGrant(policy, dir, here.find(r => r.principal === b.dataset.edit), again);
  });
  $('#title-acts').innerHTML = '<button type="button" class="btn primary write-only" id="access-grant">アクセスを付与</button>';
  $('#access-grant').addEventListener('click', () => openGrant(policy, dir, null, again));
}

// ---- Giving, changing and taking away one grant ----

const CROSSINGS = {
  closes: 'アクセスの制限が始まり、編集と検証には権限の付与が必要になります。「全員」にナレッジ全体の閲覧も付与されるため、表示されなくなるナレッジはありません。',
  opens: '最後の権限のため、アクセスの制限がなくなります。接続できる全員が、すべてのナレッジを閲覧、編集、検証できるようになります。',
};

// openGrant opens the window for a new grant, or for old, one already
// given here, and calls done once something was stored.
function openGrant({ rules, version, mine }, dir, old, done) {
  const d = $('#access-edit');
  // The first grant is stored with everybody reading the whole base, so
  // it hides nothing from anybody. Reading alone would then give nothing.
  const first = !rules.length && mine === undefined;
  const start = old ? levelOf(old) : first ? 'write' : 'read';
  // Who may edit the whole policy is the one answer the policy cannot
  // carry, and who may edit a directory's is not its administrator's to
  // give (design doc 0124).
  const levels = LEVELS.filter(l => l !== 'admin' || (dir && mine === undefined));
  const by = old && [old.granted_by ? esc(nameOf(old.granted_by)) : '', fmtDate(old.granted_at)].filter(Boolean).join('、');
  d.innerHTML = `<form id="access-form">
      <h2 id="access-title">${old ? '権限を直す' : 'アクセスを付与'}</h2>
      <p class="hint">${dir ? `${esc(dir)} と、その下のすべてに効きます。` : 'ナレッジ全体に効きます。'}</p>
      ${old ? `<p><b>${whoHTML(old.principal)}</b>${by ? `<br><span class="hint">付与: ${by}</span>` : ''}</p>` : `
      <label for="access-kind">だれに</label>
      <select id="access-kind">${ACTOR_KINDS.map(k => `<option value="${k}">${KIND_LABELS[k]}</option>`).join('')}<option value="${ANY_PRINCIPAL}">全員</option></select>
      <input type="text" id="access-name" placeholder="tanaka@example.co.jp" autocomplete="off" aria-label="名前">`}
      <label for="access-level">権限</label>
      <select id="access-level">${levels.map(l => `<option value="${l}"${l === start ? ' selected' : ''}>${LEVEL_LABELS[l]}</option>`).join('')}</select>
      <div id="access-changes" aria-live="polite"></div>
      <div id="access-error"></div>
      <div class="dialog-actions"><button class="btn primary" id="access-save">保存</button>
        <button type="button" class="btn" id="access-cancel">キャンセル</button></div>
      ${old ? '<button type="button" class="btn danger" id="access-remove">この権限を外す</button>' : ''}
    </form>`;

  const given = level => withGrant(started(rules, mine), dir, who(), level);
  const who = () => old ? old.principal : joinPrincipal($('#access-kind').value, $('#access-name').value);
  const say = html => { $('#access-error').innerHTML = html && `<div class="error-banner" role="alert">${html}</div>`; };
  const draw = () => {
    const level = $('#access-level').value;
    // Nothing to say about a name that is not one yet, nor about a grant
    // that stands as it was.
    if (!validPrincipal(who()) || (old && level === start)) { $('#access-changes').innerHTML = ''; return; }
    const { crossing, lines } = changeLines(rules, given(level), knownDirs(), mine);
    $('#access-changes').innerHTML = `<section class="access-changes"><h3>保存すると変わること</h3>${
      !lines.length ? `<p>${crossing ? 'まだ何も変わりません。ここから権限を変えると、アクセスの制限が始まります。'
        : 'できることは変わりません。すでに同じか、より広い権限があります。'}</p>`
        : `${crossing ? `<p>${CROSSINGS[crossing]}</p>` : ''}<ul>${lines.map(l => `<li>${esc(l)}</li>`).join('')}</ul>`}</section>`;
  };
  const save = async (next, said) => {
    const buttons = [...d.querySelectorAll('button')];
    buttons.forEach(b => { b.disabled = true; });
    say('');
    try {
      await api('/api/v1/access', { method: 'PUT', body: { rules: next }, ifMatch: version ? `"${version}"` : undefined });
      toast(said);
      d.close();
      if (d.isConnected) done();
    } catch (e) {
      // The page holds rules that are no longer the ones stored, so it
      // reads them again once the message was read.
      if (e.code === 'precondition_failed' && d.isConnected) d.addEventListener('close', done, { once: true });
      if (!d.open) { toast(failed('権限を保存できませんでした', e)); return; }
      buttons.forEach(b => { b.disabled = false; });
      if (e.code === 'precondition_failed') $('#access-save').disabled = true;
      // The precondition failed: somebody replaced the policy while this
      // page held it, and saving would have quietly removed their rules.
      //
      // The first forbidden sentence is for a deployment with no grants:
      // reading the policy is open while there are no rules, so this page
      // is here for everybody, and only the save learns that placing the
      // first rule is an administrator's operation (design doc 0122).
      say(e.code === 'precondition_failed'
        ? 'ほかのユーザーが権限を変更したため、保存していません。閉じてから、もう一度やり直してください。'
        : e.code === 'forbidden' && first
          ? '最初の権限を付与できるのは <code>OCHAKAI_ADMINS</code> に登録された管理者だけのため、保存できませんでした。管理者に依頼してください。'
          : esc(failed('保存できませんでした', e)));
    }
  };

  $('#access-form').addEventListener('input', e => {
    // "everybody" has no name to type, so the box goes away rather than
    // sitting there being ignored.
    if (e.target.id === 'access-kind') $('#access-name').hidden = e.target.value === ANY_PRINCIPAL;
    say('');
    draw();
  });
  $('#access-form').addEventListener('submit', e => {
    e.preventDefault();
    const level = $('#access-level').value;
    if (!validPrincipal(who())) {
      say('名前を確認してください。メールアドレスなど、空白を含まない名前で指定します。');
      $('#access-name').focus();
      return;
    }
    if (old && level === start) { d.close(); return; }
    save(given(level), old ? '権限を変更しました。' : 'アクセスを付与しました。');
  });
  $('#access-cancel').addEventListener('click', () => d.close());
  $('#access-remove')?.addEventListener('click', async () => {
    const next = withGrant(rules, dir, old.principal, null);
    const { crossing, lines } = changeLines(rules, next, knownDirs(), mine);
    const message = [CROSSINGS[crossing], ...lines].filter(Boolean).join('\n') || 'できることは変わりません。上位から同じか、より広い権限を継承しています。';
    if (await askConfirm('この権限を外しますか？', message, '外す', { danger: true })) save(next, '権限を外しました。');
  });
  draw();
  d.showModal();
  if (!old) $('#access-name').focus();
}
