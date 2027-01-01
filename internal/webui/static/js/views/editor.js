// Writing a concept: the title and the text as a page, what the document
// says about itself beside them, and one document under all of it.

import { verifyEntry, writable } from '../actions.js';
import { api, toast } from '../api.js';
import { splitDocument, templateDocument, TYPE_REQUIRED, withBody } from '../documents.js';
import { $, view } from '../dom.js';
import { esc } from '../escape.js';
import { actorStr, conceptURL, crumbTrail, displayTitle, failed, fmtDate, idPath } from '../format.js';
import { bold, bullets, code, heading, linkTo, newline, numbers, table } from '../formatting.js';
import {
  chipMarkup, FIELDS, fieldsMarkup, listItemMarkup, otherKeys, rowMarkup, valueOf,
} from '../frontmatter.js';
import { descHTML, md } from '../markdown.js';
import { openPalette } from '../palette.js';
import { questionsIn, withoutQuestions } from '../questions.js';
import { refreshQueues } from '../queues.js';
import { resolvers } from '../reading.js';
import { mayVerify } from '../rights.js';
import { route, setUnsaved } from '../router.js';
import { smallStamp } from '../stamp.js';
import { refreshTree } from '../tree.js';
import { fetchRevisions } from './history.js';
import { answersKey, review } from './review.js';

const LINK_HINT = '<div class="hint">ほかのナレッジには <code>[売上](/metrics/revenue.md)</code> の形でリンクします。</div>';

// The body's own buttons, for a writer who does not know the notation.
// What each does to the text is formatting.js's. A heading has no mark
// everybody reads, so it is the one that is a word.
const FORMATS = [
  { name: '見出し', act: heading, title: '行を見出しにします' },
  { name: '太字', act: bold, title: '選んだ文字を太字にします', icon: '<path d="M4.5 3h4a2.4 2.4 0 0 1 0 4.8h-4zM4.5 7.8h4.7a2.6 2.6 0 0 1 0 5.2H4.5z" stroke-width="2"/>' },
  { name: 'コード', act: code, title: '選んだ文字や行を、列名や SQL のようなコードとして書きます', icon: '<path d="M5 4.5 1.5 8 5 11.5M11 4.5 14.5 8 11 11.5M9.2 3 6.8 13"/>' },
  { name: '箇条書き', act: bullets, title: '行を箇条書きにします', icon: '<path d="M6 4h8M6 8h8M6 12h8M2.5 4h.01M2.5 8h.01M2.5 12h.01"/>' },
  { name: '番号付き', act: numbers, title: '行に番号を付けます', icon: '<path d="M7 4h7M7 8h7M7 12h7M2 3.2l1.2-.7v4M1.8 10.2c.3-1.2 2.3-1 2 .3-.2.8-1.3 1.3-2 2.5h2.2"/>' },
  { name: 'リンク', title: 'ほかのナレッジやページへのリンクを挿入します', icon: '<path d="M7 9a2.8 2.8 0 0 0 4 0l2.4-2.4a2.8 2.8 0 0 0-4-4L8.2 3.8M9 7a2.8 2.8 0 0 0-4 0L2.6 9.4a2.8 2.8 0 0 0 4 4l1.2-1.2"/>' },
  { name: '表', act: table, title: '表を挿入します', icon: '<path d="M2 3h12v10H2zM2 6.4h12M2 9.7h12M7 3v10"/>' },
];
const formatButton = (f, i) => (f.icon
  ? `<button type="button" class="icon-btn" data-format="${i}" aria-label="${f.name}" title="${f.name}: ${f.title}"><svg viewBox="0 0 16 16" aria-hidden="true">${f.icon}</svg></button>`
  : `<button type="button" class="btn quiet" data-format="${i}" title="${f.title}">${f.name}</button>`);

// answered is what a person told 確認 about this version of a draft: each
// question it asks, by its text, and the answer it was given.
function answered(id, etag, document_) {
  const answers = review.answers.get(answersKey(id, etag.replace(/^W\/|"/g, ''))) || [];
  return new Map(questionsIn(splitDocument(document_)[1]).questions.map((q, i) => [q.ask, answers[i]]));
}

// prefix (create only) seeds the ID field — the per-directory ＋
// in the tree routes here as #/new/<prefix>/.
//
// What is saved is the document in #e-doc, and everything else on the
// page writes to it (design doc 0130). The fields are drawn from the
// server's read of it, and every field edit goes back through the same
// face and lands in it; the body has a box of its own, which replaces
// what follows the frontmatter and nothing before it. 「文書をそのまま編集」
// shows #e-doc itself.
//
// Design doc 0130 §3.1 records why the fields were taken away, and
// §3.2 the condition for having them back: not a YAML parser in the page,
// whose failure mode is dropping a producer's key without saying so, but
// a face on the server. This is that face used. What it does not touch stays untouched — key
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
  let files = [];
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
        files = v.files || [];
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
                 placeholder="sales/monthly-revenue" aria-describedby="e-id-hint"
                 required>
          <div class="hint" id="e-id-hint">ナレッジの保存場所です。ディレクトリの名前を / で区切り、最後にこのナレッジの名前を書きます。</div>
        </div>`;

  // A person sent here by 確認 goes back to the queue they were working
  // down, and what they answered 違う to is on the page they fix it on.
  const backTo = review.editing?.id === entryID ? review.editing.hash : '';
  review.editing = null;
  const given = rev ? new Map() : answered(entryID, version, doc);
  const wrong = [...given].filter(([, answer]) => answer === 'no').map(([ask]) => ask);
  const { resolveFile, resolveEntry } = resolvers(entryID, files);
  const away = backTo || (editing ? '#/k/' + idPath(entryID) : '#/search');

  view.innerHTML = `
    <nav class="crumbs" aria-label="場所">${editing
      ? `${crumbTrail(entryID.split('/').slice(0, -1))}<a href="#/k/${idPath(entryID)}">${esc(name)}</a><span aria-current="page">編集</span>`
      : crumbTrail(prefix.split('/').slice(0, -1), '作成')}</nav>
    <form class="form wide editor" id="editor">
      <h1 class="sr-only">${editing ? `${esc(name)}の編集` : 'ナレッジの作成'}</h1>
      ${past ? `<div class="status-note" id="restoring">履歴 #${past.rev}(${esc(actorStr(past.changed_by))}、${esc(fmtDate(past.changed_at))})の内容を表示しています。保存すると${deleted ? 'ナレッジが復元され' : '現在の内容と置き換わり'}、未検証になります。</div>` : ''}
      ${wrong.length ? `<section class="editor-wrong" aria-labelledby="wrong-head">
        <h2 id="wrong-head">「違う」と答えた問い</h2>
        ${wrong.map(ask => `<div class="ask md">${md(ask, resolveFile, resolveEntry)}</div>`).join('')}
        <p id="wrong-goes" hidden>「検証済みにする」を付けて保存すると、問いは本文から消えます。</p>
      </section>` : ''}
      ${idField}
      <div class="editor-bar">
        <div class="place-tabs" role="group" aria-label="編集のしかた">
          <button type="button" data-mode="fields" aria-pressed="true">欄で編集</button>
          <button type="button" data-mode="source" aria-pressed="false">文書をそのまま編集</button>
          <button type="button" data-mode="preview" aria-pressed="false">プレビュー</button>
        </div>
        <label class="stamp-place write-only" id="e-stamp" title="保存した内容を、検証済みとして記録します。付けずに保存すると、未検証になります" hidden>
          <input type="checkbox" id="e-verify">${smallStamp('unverified')}${smallStamp('human-reviewed')}検証済みにする
        </label>
      </div>
      <div id="fm-error"></div>
      <div class="editor-fields" id="fm-fields">
        <div class="editor-head" id="fm-head"></div>
        <div class="editor-text">
          <div class="editor-format" role="group" aria-label="本文の書式">${FORMATS.map(formatButton).join('')}</div>
          <textarea id="e-body" rows="24" class="mono" spellcheck="false" aria-label="本文" placeholder="本文"></textarea>
        </div>
        <div class="editor-side"><div id="fm-side"></div><div id="fm-other"></div></div>
      </div>
      <div class="editor-source" id="e-source" hidden>
        <textarea id="e-doc" rows="30" class="mono" spellcheck="false" aria-label="文書">${esc(doc)}</textarea>
        ${LINK_HINT}
      </div>
      <div class="editor-preview" id="e-preview" hidden></div>
      <div id="editor-error"></div>
    </form>
    <div class="dock">
      <a class="btn quiet" href="${away}">キャンセル</a>
      <button class="btn primary write-only" type="submit" form="editor" id="e-save">${editing ? '保存' : '作成'}</button>
    </div>`;

  const docEl = $('#e-doc');
  const bodyEl = $('#e-body');
  const fields = $('#fm-fields');
  let dirty = false;
  let stamped = false; // put on here, and not saved
  // What #e-doc held when the fields last agreed with it. A hand
  // edit is anything that moves it away from this, and it is what the
  // fields have to be redrawn from — a field showing a value the text no
  // longer carries is the lie this pairing could tell.
  let drawn = null;
  // The document as the type dropdown seeded it, and untouched. While it
  // is still that, changing the type reseeds the whole template; once
  // somebody has written in it, changing the type edits the one key
  // (documents.js has carried this rule since the dropdown was alone).
  let seeded = editing ? null : docEl.value;

  // How many times the server has refused the document or a field. A save
  // that finds one landed while it waited stops, and the person reads why.
  let refusals = 0;

  // show is which of the three the page has open.
  function show(mode) {
    for (const b of document.querySelectorAll('.editor-bar button')) b.setAttribute('aria-pressed', String(b.dataset.mode === mode));
    fields.hidden = mode !== 'fields';
    $('#e-source').hidden = mode !== 'source';
    $('#e-preview').hidden = mode !== 'preview';
  }

  // frontmatter posts the document to the structured face and hands back
  // what it answered, or null when it refused. What it could not read has
  // no fields to show, so the page turns to the document, with the reason
  // over it.
  async function frontmatter(body) {
    try {
      const out = await api('/api/v1/frontmatter', { method: 'POST', body });
      $('#fm-error').innerHTML = '';
      return out;
    } catch (e) {
      refusals++;
      const why = e.status === 400
        ? `frontmatter の書式に誤りがあるため、欄を表示できません。文書を直してください。(詳細: ${e.message})`
        : failed('欄の内容を文書に反映できませんでした', e);
      $('#fm-error').innerHTML = `<div class="error-banner" role="alert">${esc(why)}</div>`;
      $('#fm-error').scrollIntoView({ block: 'center' });
      drawn = null;
      show('source');
      return null;
    }
  }

  // take puts the server's document in the page. The body is what is in
  // its own box, where somebody may have gone on typing meanwhile.
  function take(out) {
    docEl.value = out.document;
    docEl.value = withBody(docEl.value, bodyEl.value);
    drawn = docEl.value;
    drawOther(out.keys);
    drawActs();
  }

  function draw(out) {
    take(out);
    $('#fm-head').innerHTML = fieldsMarkup(out.values, true);
    $('#fm-side').innerHTML = fieldsMarkup(out.values, false);
  }

  // drawAll is draw for a document whose body did not come from this
  // page's box: the first one, and one edited as it stands.
  function drawAll(out) {
    bodyEl.value = splitDocument(out.document)[1];
    draw(out);
  }

  // What a draft asks has to have been answered before it is verified,
  // the same as on 確認; a question written or reworded here has not been,
  // and takes off a stamp put on before it.
  function drawActs() {
    const { questions } = questionsIn(splitDocument(docEl.value)[1]);
    const can = editing && !rev && mayVerify(entryID) && questions.every(q => given.get(q.ask));
    $('#e-stamp').hidden = !can;
    if (!can) $('#e-verify').checked = false;
    if (wrong.length) $('#wrong-goes').hidden = !(can && questions.length);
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
      ? `<div class="hint">その他のキー: ${rest.map(k => `<code>${esc(k)}</code>`).join('、')}。「文書をそのまま編集」で変更できます。</div>`
      : '';
  }

  // preview draws what is written the way the concept's page will.
  function preview() {
    const [title, description] = ['title', 'description'].map(key => valueIn(fields.querySelector(`[data-fm-key="${key}"]`)).trim());
    $('#e-preview').innerHTML = `
      ${title ? `<h2 class="preview-title">${esc(title)}</h2>` : ''}
      ${description ? descHTML(description, 'lead') : ''}
      ${bodyEl.value.trim() ? `<div class="md">${md(bodyEl.value, resolveFile, resolveEntry)}</div>` : '<div class="empty">本文はまだありません。</div>'}`;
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
    // The document is refreshed and the fields are not: the person is
    // still in them, and redrawing under a cursor moving from one field
    // to the next would take the focus with it. The keys can still have
    // changed — a cleared key is gone — so the note below them is.
    take(out);
    dirty = true;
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

  // addChip makes a word of what is in the box under a list, once. The
  // box is emptied first, so the change its blur sends finds nothing.
  function addChip(box) {
    const word = box.value.trim(), field = fieldOf(box.dataset.fmChip);
    box.value = '';
    if (!word || rawOf(field).includes(word)) return;
    fields.querySelector(`[data-fm-list="${field.key}"]`).insertAdjacentHTML('beforeend', chipMarkup(field.key, word));
    pushField(field);
  }

  fields.addEventListener('keydown', ev => {
    // The Enter that settles a conversion is the input method's.
    if (ev.key !== 'Enter' || ev.isComposing || ev.keyCode === 229) return;
    if (ev.target.dataset.fmChip) { ev.preventDefault(); addChip(ev.target); }
    // A title is one line however many it wraps to.
    if (ev.target.dataset.fmKey === 'title') ev.preventDefault();
  });

  // The body is written straight into the document, and the frontmatter
  // above it is left as it is.
  bodyEl.addEventListener('input', () => {
    const agreed = docEl.value === drawn;
    docEl.value = withBody(docEl.value, bodyEl.value);
    if (agreed) drawn = docEl.value;
    drawActs();
  });

  // rewrite makes one edit to the body, as if it had been typed: the
  // browser's own undo takes it back, and the input it fires is what the
  // rest of this page listens to.
  function rewrite(edit) {
    if (!edit) return;
    bodyEl.focus();
    bodyEl.setSelectionRange(edit.start, edit.end);
    const typed = edit.start === edit.end && !edit.text
      || document.execCommand(edit.text ? 'insertText' : 'delete', false, edit.text);
    if (!typed) {
      bodyEl.setRangeText(edit.text, edit.start, edit.end);
      bodyEl.dispatchEvent(new Event('input', { bubbles: true }));
    }
    bodyEl.setSelectionRange(edit.from, edit.to);
  }
  const format = (act, ...rest) => rewrite(act(bodyEl.value, bodyEl.selectionStart, bodyEl.selectionEnd, ...rest));

  $('.editor-format').addEventListener('click', ev => {
    const button = ev.target.closest('button');
    const f = FORMATS[button?.dataset.format];
    if (!f) return;
    if (f.act) { format(f.act); return; }
    // A dialog hands the focus back to where it was, and a textarea given
    // it back has its caret at the start. Safari leaves the focus in the
    // text when a button is clicked, so the button takes it here.
    button.focus();
    openPalette(({ name, target }) => format(linkTo, name, target));
  });

  bodyEl.addEventListener('keydown', ev => {
    if (ev.isComposing || ev.keyCode === 229 || ev.altKey || ev.shiftKey) return;
    const held = ev.ctrlKey || ev.metaKey;
    if (held && ev.key.toLowerCase() === 'b') { ev.preventDefault(); format(bold); return; }
    if (held || ev.key !== 'Enter') return;
    const edit = newline(bodyEl.value, bodyEl.selectionStart, bodyEl.selectionEnd);
    if (edit) { ev.preventDefault(); rewrite(edit); }
  });

  // A change, not an input: a field is sent when its writer has finished
  // with it, so one round trip per value rather than one per keystroke.
  fields.addEventListener('change', async ev => {
    if (ev.target.dataset.fmChip) { addChip(ev.target); return; }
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
      const row = del.closest('.row-card, .fm-item, .fm-chip');
      const holder = row.parentElement;
      row.remove();
      renumber(holder);
      if (row.matches('.fm-chip')) (holder.querySelector('.fm-del') || holder.nextElementSibling).focus();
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

  // An edit to the document as it stands is read back when it settles
  // rather than on every keystroke — a frontmatter block halfway through
  // being typed is not one to redraw a form from.
  docEl.addEventListener('change', () => inOrder(readBack));
  docEl.addEventListener('input', drawActs);

  // readBack brings the fields and the body up to what the document says.
  // More typed while the server was reading is read when it settles too.
  async function readBack() {
    const sent = docEl.value;
    if (sent === drawn) return;
    const out = await frontmatter({ document: sent });
    if (out && docEl.value === sent) drawAll(out);
  }

  // Either way the round trips under way land first, so nobody types over
  // a document that is about to be replaced.
  $('.editor-bar').addEventListener('click', ev => {
    const b = ev.target.closest('button');
    if (!b) return;
    inOrder(async () => {
      if (b.dataset.mode !== 'source') {
        await readBack();
        if (docEl.value !== drawn) return;
      }
      if (b.dataset.mode === 'preview') preview();
      show(b.dataset.mode);
    });
  });

  drawActs();
  await inOrder(readBack);
  const opened = docEl.value;

  $('#editor').addEventListener('input', ev => {
    if (ev.target.id === 'e-verify') stamped = ev.target.checked;
    else dirty = true;
  });
  // The router asks before a link in the page leaves this, and warns
  // before the tab does; it forgets the question on the next route.
  setUnsaved(() => dirty || stamped);

  $('#editor').addEventListener('submit', ev => { ev.preventDefault(); save(); });

  const errBox = $('#editor-error');
  function refuse(html) {
    errBox.innerHTML = `<div class="error-banner" role="alert">${html}</div>`;
    errBox.scrollIntoView({ block: 'center' });
  }

  let saving = false;
  async function save() {
    if (saving) return;
    saving = true;
    try { await saveOnce(); } finally { saving = false; }
  }

  // With the stamp on, what is written is the document without the questions
  // that have been answered, and the ruling stands on the version that
  // write made.
  async function saveOnce() {
    errBox.innerHTML = '';
    const entryId = editing ? entryID : $('#e-id').value.trim().replace(/^\/+|\/+$/g, '');
    if (!entryId) { refuse('パスを入力してください。'); return; }
    // A field is sent as it is left, and pressing this is what leaves it.
    const before = refusals;
    await inOrder(() => {});
    if (refusals !== before) return;
    const verify = $('#e-verify').checked;
    if (verify && wrong.length && docEl.value === opened) {
      refuse('「違う」と答えた問いがあります。本文を直すか、「検証済みにする」を外してください。');
      return;
    }
    const document_ = verify ? withoutQuestions(docEl.value) : docEl.value;
    // Say what is wrong here rather than waiting for the 400. The server
    // stays the only judge of a document; this just saves a round trip on
    // the mistake a text editor makes most (design doc 0130 §3).
    if (!/^---\r?\n[\s\S]*?\r?\n---/.test(document_.trim())) {
      refuse('YAML frontmatter がないため、保存できません。文書の先頭に、<code>---</code> で囲んだ frontmatter を記述してください。');
      return;
    }
    try {
      const saved = await api(conceptURL(entryId), {
        method: 'PUT', doc: document_, onlyIfAbsent: !editing || deleted, ifMatch: version,
      });
      dirty = stamped = false;
      if (verify) {
        try {
          await verifyEntry(entryId, saved.etag);
        } catch (e) {
          // Saved, and nobody has verified it: the page stays on what is
          // stored now, so that pressing again does the other half.
          version = saved.etag || '';
          docEl.value = document_;
          await inOrder(readBack);
          refuse(esc(failed('保存しましたが、検証は記録できませんでした', e)));
          refreshTree();
          refreshQueues();
          return;
        }
      }
      // The server says which of the three the write was (design doc
      // 0097), so the toast can stop guessing: "保存しました。" after a
      // write that stored nothing is the one message a curator cannot
      // check.
      const said = verify ? '保存して、検証しました。'
        : saved && saved.plan === 'unchanged' ? '変更はありません。' : editing ? '保存しました。' : '作成しました。';
      // And what it read differently than this box wrote it (design doc
      // 0113). The curator is the one person who can go fix the line,
      // and until the notes were in the body this screen was the surface
      // that never saw them — the header was there, and nothing read it.
      const notes = (saved && saved.notes) || [];
      toast(notes.length ? said + ' 確認が必要な項目: ' + notes.join(' / ') : said, notes.length ? 9000 : undefined);
      refreshTree();
      refreshQueues(); // an edit is what clears the past-expiry queue (design doc 0037 §2.2)
      const hash = location.hash;
      location.hash = verify && backTo ? backTo : '#/k/' + idPath((saved && saved.id) || entryId);
      if (location.hash === hash) route();
    } catch (e) {
      // The id is taken. This asked the sentence for as long as there
      // was nothing else to ask — and the sentence it matched is one the
      // server rewrote twice since, once to name what holds the id and
      // what to do about it. The condition arrives as a code now, on a
      // 412 rather than a 409 because the page writes with If-None-Match
      // and that is a precondition failing (design doc 0083).
      if (!editing && e.code === 'already_exists') {
        refuse(`同じパスのナレッジがすでにあるため、作成できませんでした。別のパスを入力するか、<a href="#/k/${idPath(entryId)}">既存の ${esc(entryId)}</a> を編集してください。`);
        return;
      }
      // The precondition failed: somebody else saved while this form was
      // open. Say that rather than showing the server's sentence about
      // ETags, and do not offer to retry — the answer is to read what
      // they wrote, because the text in this box is now the older of two
      // edits and only the person holding it knows which parts survive.
      if (editing && (e.code === 'precondition_failed' || (deleted && e.code === 'already_exists'))) {
        refuse(`他のユーザーがこのナレッジを更新したため、保存できませんでした。入力した内容は残っています。<a href="#/k/${idPath(entryId)}" target="_blank" rel="noopener">最新の版を別のタブで開き</a>、変更を反映してください。`);
        return;
      }
      refuse(esc(failed(editing ? '保存できませんでした' : '作成できませんでした', e)));
    }
  }
}
