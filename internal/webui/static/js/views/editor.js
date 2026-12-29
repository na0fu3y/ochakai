// Writing a concept: the frontmatter in fields, the document itself in a
// textarea, and one document under both.

import { api, toast } from '../api.js';
import { templateDocument, TYPE_REQUIRED } from '../documents.js';
import { $, view } from '../dom.js';
import { esc } from '../escape.js';
import { actorStr, conceptURL, crumbTrail, displayTitle, failed, fmtDate, idPath } from '../format.js';
import {
  FIELDS, fieldsMarkup, listItemMarkup, otherKeys, rowMarkup, valueOf,
} from '../frontmatter.js';
import { refreshQueues } from '../queues.js';
import { route, setUnsaved } from '../router.js';
import { refreshTree } from '../tree.js';
import { fetchRevisions } from './history.js';

// prefix (create only) seeds the ID field — the per-directory ＋
// in the tree routes here as #/new/<prefix>/.
//
// The two panes are one document (design doc 0130). The fields are drawn
// from the server's read of the text below them, and every field edit
// goes back through the same face and lands in that text — so what is
// saved is what the textarea holds, exactly as before, and the form is a
// way of writing it rather than a second thing to keep in sync.
//
// Design doc 0130 §3.1 records why the fields were taken away, and
// §3.2 the condition for having them back: not a YAML parser in the page, whose failure mode is
// dropping a producer's key without saying so, but a face on the server.
// This is that face used. What it does not touch stays untouched — key
// order, comments, quoting, and every key the form has no editor for,
// which the form names rather than hides.
//
// rev opens the editor on what a past revision said instead of on what
// the concept says now. It is an edit like any other — read before it is
// saved, refused if the concept moved meanwhile, recorded as a new
// revision — so nothing here writes until 保存 is pressed.
export async function viewEditor(id, prefix = '', rev = 0) {
  const editing = id !== null;
  let doc = templateDocument('Insight', '');
  let entryID = prefix;
  let name = id;
  // The version this edit is against: the ETag of the read that filled
  // the textarea, echoed back when it is saved.
  //
  // Without it this form was a blind overwrite. Two curators on the same
  // concept, or one who left a tab open over lunch, and the later save
  // silently won — losing prose a person wrote, on the surface this
  // product says only a person can operate. The REST API has had the
  // precondition since design doc 0030 and the CLI sends it; this page
  // was the one client that did not.
  let version = '';
  // A deleted concept has nothing live to be against: putting one of its
  // revisions back is a create, guarded by the address still being free.
  let deleted = false;
  let past = null;
  if (editing) {
    try {
      entryID = id;
      try {
        const v = await api(conceptURL(id));
        doc = v.document || '';
        entryID = v.id;
        name = displayTitle({ id: v.id, ...v.summary });
        version = v.etag || '';
      } catch (e) {
        if (!rev || e.code !== 'not_found') throw e;
        deleted = true;
      }
      if (rev) {
        past = (await fetchRevisions(id)).find(r => r.rev === rev);
        if (!past) throw new Error(`履歴に #${rev} がありません`);
        doc = await writable(entryID, past.document || '');
      }
    } catch (e) {
      view.innerHTML = `<div class="error-banner" role="alert">${esc(failed(`${id} を読み込めませんでした`, e))}</div>`;
      return;
    }
  }

  // The id is one field, the way the address is one string (design doc
  // 0016) and the way the Move panel already takes it. Its last segment
  // is the entry's name unless a title overrides it (design doc 0022).
  const idField = editing ? '' : `
        <div class="field">
          <label class="top" for="e-id">パス <span class="req">必須</span></label>
          <input type="text" id="e-id" class="mono" value="${esc(entryID)}"
                 placeholder="sales/monthly-revenue"
                 required>
        </div>`;

  view.innerHTML = `
    ${editing ? `<nav class="crumbs" aria-label="場所">${crumbTrail(entryID.split('/').slice(0, -1))}<a href="#/k/${idPath(entryID)}">${esc(name)}</a></nav>` : ''}
    <h1 class="section-title">${editing ? `${esc(name)}の編集` : 'ナレッジの作成'}</h1>
    ${past ? `<div class="status-note" id="restoring">履歴 #${past.rev}(${esc(actorStr(past.changed_by))}、${esc(fmtDate(past.changed_at))})の内容を表示しています。保存すると${deleted ? 'ナレッジが復元され' : '現在の内容と置き換わり'}、未検証になります。</div>` : ''}
    <form class="form wide" id="editor">
      ${idField}
      <div class="editor-panes">
        <div class="pane">
          <div class="pane-head">項目</div>
          <div id="fm-error"></div>
          <div id="fm-fields"></div>
          <div id="fm-other"></div>
        </div>
        <div class="pane">
          <div class="pane-head">ドキュメント</div>
          <textarea id="e-doc" rows="30" class="mono" spellcheck="false" aria-label="ドキュメント" required>${esc(doc)}</textarea>
          <div class="hint">他のナレッジには <code>[売上](/metrics/revenue.md)</code> の形式でリンクできます。</div>
        </div>
      </div>
      <div id="editor-error"></div>
      <div class="toolbar editor-actions">
        <a class="btn" href="${editing ? '#/k/' + idPath(entryID) : '#/search'}">キャンセル</a>
        <button class="btn primary write-only" type="submit">${editing ? '保存' : '作成'}</button>
      </div>
    </form>`;

  const docEl = $('#e-doc');
  const fields = $('#fm-fields');
  let dirty = false;
  // What the textarea held when the form was last drawn from it. A hand
  // edit is anything that moves it away from this, and it is what the
  // form has to be redrawn from — a field showing a value the text no
  // longer carries is the lie this pairing could tell.
  let drawn = null;
  // The document as the type dropdown seeded it, and untouched. While it
  // is still that, changing the type reseeds the whole template; once
  // somebody has written in it, changing the type edits the one key
  // (documents.js has carried this rule since the dropdown was alone).
  let seeded = editing ? null : docEl.value;

  // frontmatter posts the document to the structured face and hands back
  // what it answered, or null when it refused — which happens while
  // somebody is halfway through typing a frontmatter block, so it is
  // reported in the panel rather than as a failure.
  async function frontmatter(body) {
    try {
      const out = await api('/api/v1/frontmatter', { method: 'POST', body });
      $('#fm-error').innerHTML = '';
      return out;
    } catch (e) {
      $('#fm-error').innerHTML = `<div class="error-banner" role="alert">frontmatter の書式に誤りがあるため、項目を表示できません。ドキュメント欄で修正してください。(詳細: ${esc(e.message)})</div>`;
      fields.innerHTML = '';
      $('#fm-other').innerHTML = '';
      drawn = null;
      return null;
    }
  }

  function draw(out) {
    docEl.value = out.document;
    drawn = out.document;
    fields.innerHTML = fieldsMarkup(out.values);
    drawOther(out.keys);
  }

  // drawKeeping is draw for the redraws a type change sets off, which
  // land a round trip after the change: whatever was typed into another
  // field in the meantime is put back, with the cursor, rather than
  // wiped. Its own change is already queued behind this redraw, so the
  // document catches up on its own; only the form would have lost it.
  function drawKeeping(out) {
    const typed = new Map();
    for (const el of fields.querySelectorAll('input[id], textarea[id]')) {
      if (el.type !== 'checkbox' && el.value) typed.set(el.id, el.value);
    }
    const focused = document.activeElement;
    const at = focused && fields.contains(focused) && focused.id
      ? { id: focused.id, start: focused.selectionStart, end: focused.selectionEnd }
      : null;
    draw(out);
    for (const [id, value] of typed) {
      const el = document.getElementById(id);
      if (el && fields.contains(el) && !el.value) el.value = value;
    }
    const el = at && document.getElementById(at.id);
    if (el && fields.contains(el)) {
      el.focus();
      try { el.setSelectionRange(at.start, at.end); } catch { /* not a text control */ }
    }
  }

  // The keys the form has no editor for. Named rather than hidden: what
  // makes "the form is the document" true is that a producer's own key
  // survives it (SPEC §4.1), and a writer has no way to know that unless
  // the page says so.
  function drawOther(keys) {
    const rest = otherKeys(keys);
    $('#fm-other').innerHTML = rest.length
      ? `<div class="hint">その他のキー: ${rest.map(k => `<code>${esc(k)}</code>`).join('、')}。ドキュメント欄で編集できます。</div>`
      : '';
  }

  // One round trip at a time, in the order they were asked for. Every
  // write sends the document as it stands, so two of them in flight
  // would both send the text from before the first — and the second
  // answer, arriving last, would put back a document without the first
  // edit in it. Tabbing quickly between two fields is enough.
  let queue = Promise.resolve();
  const inOrder = fn => (queue = queue.then(fn, fn));

  // push writes one key back into the document. undefined removes it:
  // ochakai does not write a key its writer left out (design doc 0046
  // §3.9), so a cleared field takes the key with it rather than storing
  // an empty one.
  async function push(sets, unsets) {
    if (!(sets && Object.keys(sets).length) && !(unsets && unsets.length)) return;
    return inOrder(async () => {
      const body = { document: docEl.value };
      if (sets && Object.keys(sets).length) body.set = sets;
      if (unsets && unsets.length) body.unset = unsets;
      await pushed(body);
    });
  }

  async function pushed(body) {
    const out = await frontmatter(body);
    if (!out) return;
    // The textarea is refreshed and the fields are not: the person is
    // still in them, and redrawing under a cursor moving from one field
    // to the next would take the focus with it. The keys can still have
    // changed — a cleared key is gone — so the note below them is.
    docEl.value = out.document;
    drawn = out.document;
    dirty = true;
    drawOther(out.keys);
  }


  // pushField collects one field out of the DOM and sends it.
  async function pushField(field) {
    const value = valueOf(field, rawOf(field));
    if (value === undefined) return push(null, [field.key]);
    return push({ [field.key]: value });
  }

  // rawOf reads one field back out of the form: every control carries
  // the key it belongs to, and a repeated one carries its column too, so
  // this walks markers rather than guessing at structure.
  function rawOf(field) {
    const all = sel => Array.from(fields.querySelectorAll(sel));
    const key = `[data-fm-key="${field.key}"]`;
    if (field.kind === 'list') return all(`${key}:not([data-fm-path])`).map(valueIn);
    if (field.kind === 'object') {
      const out = {};
      for (const col of field.columns) {
        const sel = `${key}[data-fm-path="${col.name}"]`;
        out[col.name] = col.kind === 'list' ? all(sel).map(valueIn) : valueIn(fields.querySelector(sel));
      }
      return out;
    }
    if (field.kind === 'rows') {
      return all(`[data-fm-rows="${field.key}"] > .row-card`).map(card => {
        const out = {};
        for (const col of field.columns) out[col.name] = valueIn(card.querySelector(`[data-fm-path="${col.name}"]`));
        return out;
      });
    }
    return valueIn(fields.querySelector(key));
  }

  const valueIn = el => (el ? (el.type === 'checkbox' ? el.checked : el.value) : '');
  const fieldOf = key => FIELDS.find(f => f.key === key);

  // A change, not an input: a field is sent when its writer has finished
  // with it, so one round trip per value rather than one per keystroke.
  fields.addEventListener('change', async ev => {
    const el = ev.target.closest('[data-fm-key]');
    if (!el) return;
    const field = fieldOf(el.getAttribute('data-fm-key'));
    if (!field) return;
    // The type is the one field that can reseed the whole document: an
    // untouched template is the template's to replace, and a document
    // somebody has written in is theirs (documents.js).
    if (field.key === 'type' && seeded !== null && docEl.value === seeded) {
      await inOrder(async () => {
        seeded = templateDocument(el.value, '');
        const out = await frontmatter({ document: seeded });
        if (out) drawKeeping(out);
        dirty = true;
      });
      return;
    }
    const sets = {};
    const value = valueOf(field, rawOf(field));
    if (value !== undefined) sets[field.key] = value;
    // A type change carries the key its type is refused without: an
    // Attested Computation with no runtime is rejected by the server,
    // and reporting success for a document that cannot be stored is
    // worse than doing nothing (documents.js says the same).
    if (field.key === 'type') {
      for (const line of (TYPE_REQUIRED[el.value] || '').split('\n')) {
        const i = line.indexOf(':');
        if (i < 0) continue;
        const other = fieldOf(line.slice(0, i));
        if (other && valueOf(other, rawOf(other)) === undefined) sets[line.slice(0, i)] = line.slice(i + 2);
      }
    }
    await push(sets, value === undefined ? [field.key] : null);
    // A type change decides which fields are drawn (frontmatter.js
    // filters on it), so it is the one non-seeding edit that redraws the
    // form — the keys it added reach their fields in the same stroke.
    // Safe here where push's no-redraw rule is not: the change fired
    // because its writer left the type field.
    if (field.key === 'type') {
      await inOrder(async () => {
        const out = await frontmatter({ document: docEl.value });
        if (out) drawKeeping(out);
      });
    }
  });

  // Adding and removing a repeated row edits the markup rather than
  // redrawing the form, for the reason push does not redraw it: the
  // other fields hold what somebody typed and has not sent yet.
  fields.addEventListener('click', async ev => {
    const add = ev.target.closest('.fm-add');
    const del = ev.target.closest('.fm-del');
    if (!add && !del) return;
    ev.preventDefault();
    if (del) {
      const row = del.closest('.row-card, .fm-item');
      const holder = row.parentElement;
      row.remove();
      renumber(holder);
      await pushField(fieldOf(holder.closest('[data-fm-field]').getAttribute('data-fm-field')));
      return;
    }
    const field = fieldOf(add.getAttribute('data-fm-add'));
    const path = add.getAttribute('data-fm-add-path') || '';
    const holder = path
      ? fields.querySelector(`[data-fm-list="${field.key}"][data-fm-list-path="${path}"]`)
      : fields.querySelector(`[data-fm-rows="${field.key}"], [data-fm-list="${field.key}"]:not([data-fm-list-path])`);
    const i = holder.children.length;
    holder.insertAdjacentHTML('beforeend',
      field.kind === 'rows' ? rowMarkup(field, i, {}) : listItemMarkup(field.key, path, i, '', field));
    const fresh = holder.lastElementChild.querySelector('input, textarea, select');
    if (fresh) fresh.focus();
    // Nothing is sent yet: an empty row is not a value, and it becomes
    // one when somebody types in it.
  });

  function renumber(holder) {
    Array.from(holder.children).forEach((el, i) => {
      el.setAttribute('data-fm-i', i);
      const n = el.querySelector('.row-head .n');
      if (n) n.textContent = String(i + 1);
    });
  }

  // The textarea is the other half of the pair. A hand edit is read back
  // when it settles rather than on every keystroke — a frontmatter block
  // halfway through being typed is not one to redraw a form from.
  docEl.addEventListener('change', () => inOrder(async () => {
    if (docEl.value === drawn) return;
    const out = await frontmatter({ document: docEl.value });
    if (out) draw(out);
  }));

  const first = await frontmatter({ document: docEl.value });
  if (first) draw(first);

  $('#editor').addEventListener('input', () => { dirty = true; });
  // The router asks before a link in the page leaves this, and warns
  // before the tab does; it forgets the question on the next route.
  setUnsaved(() => dirty);

  $('#editor').addEventListener('submit', async ev => {
    ev.preventDefault();
    const errBox = $('#editor-error');
    errBox.innerHTML = '';
    const entryId = editing ? entryID : $('#e-id').value.trim().replace(/^\/+|\/+$/g, '');
    if (!entryId) {
      errBox.innerHTML = '<div class="error-banner" role="alert">パスを入力してください。</div>';
      return;
    }
    const document_ = docEl.value;
    // Say what is wrong here rather than waiting for the 400. The server
    // stays the only judge of a document; this just saves a round trip on
    // the mistake a text editor makes most (design doc 0130 §3).
    if (!/^---\r?\n[\s\S]*?\r?\n---/.test(document_.trim())) {
      errBox.innerHTML = '<div class="error-banner" role="alert">YAML frontmatter がないため、保存できません。ドキュメントの先頭に、<code>---</code> で囲んだ frontmatter を記述してください。</div>';
      return;
    }
    try {
      const saved = await api(conceptURL(entryId), {
        method: 'PUT', doc: document_, onlyIfAbsent: !editing || deleted, ifMatch: version,
      });
      dirty = false;
      // The server says which of the three the write was (design doc
      // 0097), so the toast can stop guessing: "保存しました。" after a
      // write that stored nothing is the one message a curator cannot
      // check.
      const said = saved && saved.plan === 'unchanged' ? '変更はありません。' : editing ? '保存しました。' : '作成しました。';
      // And what it read differently than this box wrote it (design doc
      // 0113). The curator is the one person who can go fix the line,
      // and until the notes were in the body this screen was the surface
      // that never saw them — the header was there, and nothing read it.
      const notes = (saved && saved.notes) || [];
      toast(notes.length ? said + ' 確認が必要な項目: ' + notes.join(' / ') : said, notes.length ? 9000 : undefined);
      refreshTree();
      refreshQueues(); // an edit is what clears the past-expiry queue (design doc 0037 §2.2)
      location.hash = '#/k/' + idPath((saved && saved.id) || entryId);
      if (editing) route(); // hash may be unchanged; re-render
    } catch (e) {
      // The id is taken. This asked the sentence for as long as there
      // was nothing else to ask — and the sentence it matched is one the
      // server rewrote twice since, once to name what holds the id and
      // what to do about it. The condition arrives as a code now, on a
      // 412 rather than a 409 because the page writes with If-None-Match
      // and that is a precondition failing (design doc 0083).
      if (!editing && e.code === 'already_exists') {
        errBox.innerHTML = `<div class="error-banner" role="alert">同じパスのナレッジがすでにあるため、作成できませんでした。別のパスを入力するか、<a href="#/k/${idPath(entryId)}">既存の ${esc(entryId)}</a> を編集してください。</div>`;
        return;
      }
      // The precondition failed: somebody else saved while this form was
      // open. Say that rather than showing the server's sentence about
      // ETags, and do not offer to retry — the answer is to read what
      // they wrote, because the text in this box is now the older of two
      // edits and only the person holding it knows which parts survive.
      if (editing && (e.code === 'precondition_failed' || (deleted && e.code === 'already_exists'))) {
        errBox.innerHTML = `<div class="error-banner" role="alert">他のユーザーがこのナレッジを更新したため、保存できませんでした。入力した内容は残っています。<a href="#/k/${idPath(entryId)}" target="_blank" rel="noopener">最新の版を別のタブで開き</a>、変更を反映してください。</div>`;
        return;
      }
      errBox.innerHTML = `<div class="error-banner" role="alert">${esc(failed(editing ? '保存できませんでした' : '作成できませんでした', e))}</div>`;
    }
  });
}

// writable is a revision's document without the keys the server owns. A
// revision records who had confirmed the concept that day, and those
// lines are not the writer's to edit; which they are is the server's
// answer, so it comes from asking what a write of this document would
// store. A document today's rules refuse is opened as it is, and the
// save says why.
async function writable(id, document_) {
  try {
    const plan = await api(conceptURL(id) + '?dry_run=true', { method: 'PUT', doc: document_ });
    return plan.document || document_;
  } catch {
    return document_;
  }
}
