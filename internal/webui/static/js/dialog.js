// The questions the page asks before it acts: a yes/no before an act
// that is hard to take back, and the reason a reject records. They were
// window.confirm() and window.prompt(). An embedded browser refuses
// prompt() outright ("prompt() is not supported") and answers confirm()
// with false without showing anything — so a delete, a move or leaving
// the editor did nothing and said nothing, and a Chrome reader who ticked
// "prevent this page from creating additional dialogs" got the same.
// One <dialog> in the page (index.html) asks all of them.

import { $ } from './dom.js';

// The ask still waiting for an answer, if any. A new ask settles it
// first, so no earlier ask's listeners are still attached when this one
// is answered: one answer is one act.
let pending = null;

// INSTEAD is the answer of somebody who took the other way the dialog
// offered.
export const INSTEAD = Symbol('instead');

// ask shows the dialog and resolves to the note (trimmed) when note is
// set, true when it is not, INSTEAD, or null when the person backed out
// (キャンセル, Esc, or a click on the backdrop). A note that is optional
// may come back empty.
function ask({ title, message, ok, note = false, optional = false, placeholder = '', danger = false, instead = '' }) {
  pending?.(null);
  const d = $('#ask-dialog');
  const form = $('#ask-form');
  const text = $('#ask-note');
  const cancel = $('#ask-cancel');
  const other = $('#ask-instead');
  $('#ask-title').textContent = title;
  $('#ask-message').textContent = message;
  $('#ask-ok').textContent = ok;
  $('#ask-ok').classList.toggle('danger', danger);
  other.hidden = !instead;
  other.textContent = instead;
  text.hidden = !note;
  text.value = '';
  text.placeholder = placeholder;
  d.showModal();
  (note ? text : $('#ask-ok')).focus();
  return new Promise(resolve => {
    const done = value => {
      pending = null;
      d.removeEventListener('cancel', onEsc);
      form.removeEventListener('submit', onSubmit);
      cancel.removeEventListener('click', onCancel);
      other.removeEventListener('click', onInstead);
      text.removeEventListener('keydown', onKey);
      d.removeEventListener('click', onBackdrop);
      if (d.open) d.close();
      resolve(value);
    };
    const onSubmit = e => {
      e.preventDefault();
      if (!note) { done(true); return; }
      const v = text.value.trim();
      if (!v && !optional) { text.focus(); return; }
      done(v);
    };
    const onCancel = () => done(null);
    const onInstead = () => done(INSTEAD);
    // Esc: cancel fires as the key is handled, where close is queued and
    // can arrive after the next ask has begun.
    const onEsc = e => { e.preventDefault(); done(null); };
    // ⌘/Ctrl+Enter sends from inside the textarea, where Enter is a newline.
    const onKey = e => {
      if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) form.requestSubmit();
    };
    // A click on the backdrop is a click on the <dialog> itself (palette.js).
    const onBackdrop = e => { if (e.target === d) done(null); };
    pending = done;
    d.addEventListener('cancel', onEsc);
    form.addEventListener('submit', onSubmit);
    cancel.addEventListener('click', onCancel);
    other.addEventListener('click', onInstead);
    text.addEventListener('keydown', onKey);
    d.addEventListener('click', onBackdrop);
  });
}

// askConfirm resolves to true when the person chose ok, false otherwise.
export async function askConfirm(title, message, ok, { danger = false } = {}) {
  return (await ask({ title, message, ok, danger })) === true;
}

// The three ways a concept stops being used, each saying what becomes of
// it. A rejection is a deletion with its reason (design doc 0135), so its
// words say that it deletes; deprecating is the one that keeps the page.
const DEPRECATE = '削除せずに非推奨にする';

// askRejectNote resolves to the reason, INSTEAD, or null.
export function askRejectNote(id, { published = false } = {}) {
  return ask({
    title: '却下して削除しますか？',
    message: `${id} は削除され、一覧にも検索結果にも表示されなくなります。理由は履歴に残ります。`,
    ok: '却下して削除',
    danger: true,
    note: true,
    placeholder: '誤っている点と、正しい情報の参照先',
    instead: published ? DEPRECATE : '',
  });
}

// askDelete is the same without a reason to give, which may be given.
export function askDelete(id, { published = false } = {}) {
  return ask({
    title: '削除しますか？',
    message: `${id} は一覧にも検索結果にも表示されなくなります。履歴は残ります。理由を書くと、却下として記録します。`,
    ok: '削除する',
    danger: true,
    note: true,
    optional: true,
    placeholder: '理由(任意)',
    instead: published ? DEPRECATE : '',
  });
}

export function askDeprecate(id) {
  return ask({
    title: '非推奨にしますか？',
    message: `${id} の画面と検索結果に deprecated と表示し、一覧では「非推奨」に畳みます。内容は消えません。`,
    ok: '非推奨にする',
    note: true,
    optional: true,
    placeholder: '理由と、代わりに使うナレッジ(任意)',
  });
}
