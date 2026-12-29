// The writes that are not an edit: move, and the rulings. They live
// together because two views issue them — the detail page and the review
// queue — and a ruling implemented twice is one that gets fixed once.

import { READ_ONLY, api, toast } from './api.js';
import { askConfirm } from './dialog.js';
import { withStatus } from './documents.js';
import { $ } from './dom.js';
import { conceptURL, failed, idPath } from './format.js';
import { refreshQueues } from './queues.js';
import { refreshTree } from './tree.js';

// moveEntry renames an entry (POST /api/v1/move) — the server carries
// revisions, usage, and files along and rewrites inbound
// references, so nothing breaks. Shared by tree drag & drop and the
// detail view's Move action.
export async function moveEntry(from, to) {
  if (!to || to === from) return false;
  try {
    const moved = await api('/api/v1/move', { method: 'POST', body: { from, to } });
    toast(`${moved.id} へ移動しました。`);
    refreshTree();
    // If the moved entry is on screen, follow it to its new address.
    const m = location.hash.match(/^#\/(?:k|edit)\/(.+)$/);
    if (m && m[1].split('/').map(decodeURIComponent).join('/') === from) {
      location.hash = '#/k/' + idPath(moved.id);
    }
    return true;
  } catch (e) {
    toast(failed('移動できませんでした', e), 6000);
    return false;
  }
}

// movePrefixEntry moves a whole directory (POST /api/v1/move with
// from_prefix/to_prefix). Everything addressed under it goes in one
// transaction — including the deleted concepts that still hold their ids
// and the loose files this page never lists — so it moves whole or not
// at all (design doc 0132). The count comes back because it is the part
// nobody on this side could have worked out.
export async function movePrefixEntry(from, to) {
  if (!to || to === from) return false;
  try {
    const { moved } = await api('/api/v1/move', { method: 'POST', body: { from_prefix: from, to_prefix: to } });
    toast(`${to}/ へ移動しました(${moved} 件)。`);
    refreshTree();
    // A concept under the moved directory may be on screen; its address
    // changed, so send the reader to the directory that now holds it
    // rather than leaving them on a 404.
    const m = location.hash.match(/^#\/(?:k|edit)\/(.+)$/);
    if (m && (m[1].split('/').map(decodeURIComponent).join('/') + '/').startsWith(from + '/')) {
      location.hash = '#/dir/' + to.split('/').map(encodeURIComponent).join('/');
    }
    return true;
  } catch (e) {
    toast(failed('移動できませんでした', e), 6000);
    return false;
  }
}

// Tree interactions beyond navigation: the per-directory ＋ (which must
// not toggle its node — preventDefault stops both the summary toggle and
// native link navigation, so route via the hash), and drag & drop moves:
// drop an entry on a directory (or the tree background = the root) to
// move it there, keeping its last segment.
{
  const tree = $('#tree');
  // Links inside a directory row (the per-directory ＋ and the name's
  // index-page link) must not toggle the node — preventDefault stops
  // both the summary toggle and native link navigation, so route via
  // the hash. The directory view then reveals (and expands) its node.
  tree.addEventListener('click', e => {
    const a = e.target.closest('.node-new, a.dir-name');
    if (!a) return;
    e.preventDefault();
    location.hash = a.getAttribute('href');
  });
  let dragId = null;
  let dragPrefix = null;
  const clearDrop = () => {
    tree.classList.remove('drop-hover');
    tree.querySelectorAll('summary.drop-hover').forEach(s => s.classList.remove('drop-hover'));
  };
  tree.addEventListener('dragstart', e => {
    // No drag ever starts on a read-only deployment, so dragId stays null
    // and dragover/drop do nothing either: the move could only 403, and a
    // gesture that always fails is the same lie as a button that always
    // fails (design doc 0040 §2.3). Checked here rather than only on the
    // rendered draggable attribute so a row rendered before the first
    // response settled READ_ONLY cannot slip through.
    if (READ_ONLY) { e.preventDefault(); return; }
    const entry = e.target.closest('.tree-entry');
    if (entry) {
      dragId = entry.dataset.id;
      e.dataTransfer.effectAllowed = 'move';
      e.dataTransfer.setData('text/plain', dragId);
      return;
    }
    // A directory is dragged by its own summary row. data-prefix carries
    // a trailing slash; the wire wants a path, so it is trimmed at the
    // point the request is built rather than stored two ways.
    const dir = e.target.closest('details.node > summary');
    if (!dir) return;
    dragPrefix = dir.parentElement.dataset.prefix.replace(/\/$/, '');
    if (!dragPrefix) return; // the root is not a directory that moves
    e.dataTransfer.effectAllowed = 'move';
    e.dataTransfer.setData('text/plain', dragPrefix + '/');
  });
  tree.addEventListener('dragend', () => { dragId = dragPrefix = null; clearDrop(); });
  tree.addEventListener('dragover', e => {
    if (!dragId && !dragPrefix) return;
    e.preventDefault();
    e.dataTransfer.dropEffect = 'move';
    clearDrop();
    const sum = e.target.closest('details.node > summary');
    if (sum) sum.classList.add('drop-hover');
    else tree.classList.add('drop-hover');
  });
  tree.addEventListener('dragleave', e => { if (e.target === tree) clearDrop(); });
  tree.addEventListener('drop', async e => {
    if (!dragId && !dragPrefix) return;
    e.preventDefault();
    const sum = e.target.closest('details.node > summary');
    const prefix = sum ? sum.parentElement.dataset.prefix : '';
    const from = dragId || dragPrefix;
    const wasDir = !dragId;
    clearDrop();
    dragId = dragPrefix = null;
    const to = prefix + from.split('/').pop();
    if (to === from) return; // dropped on its own directory
    if (wasDir) {
      // Into itself at any depth: there would be no answer to where the
      // concepts end up (design doc 0135 §6). The server refuses it too;
      // refusing here keeps the gesture from looking like it worked.
      if ((to + '/').startsWith(from + '/')) return;
      if (await askConfirm('ディレクトリを移動しますか？', `${from}/ → ${to}/\nディレクトリ内のナレッジとファイルをすべて移動します。却下済みと削除済みのナレッジも含まれます。`, '移動する')) {
        movePrefixEntry(from, to);
      }
      return;
    }
    if (await askConfirm('移動しますか？', `${from} → ${to}\nこのナレッジへのリンクは自動で更新され、履歴も引き継がれます。`, '移動する')) {
      moveEntry(from, to);
    }
  });
}

// Apply a status transition (full-replacement PUT), prompting for a
// status_note when the transition needs a recorded reason. Returns true on
// success, false if the user cancelled the note prompt. Throws on API
// failure so callers can toast it. Shared by the detail view and the
// review queue; the entry may be a full Knowledge or a SearchHit (which
// embeds one), since both carry the writable fields.
export async function applyStatus(id, status) {
  // Read the document, change the one line, write it back. The read is
  // what makes this safe: the page never holds the whole entry, only the
  // projection, so anything assembled from what it holds would be missing
  // the rest of the document.
  const v = await api(conceptURL(id));
  await api(conceptURL(id), {
    method: 'PUT', doc: withStatus(v.document || '', status),
  });
  return true;
}

// The two rulings a curator makes. Verifying has its own endpoint and is
// an append, so the first confirmation and the tenth re-check are the
// same call; on a draft the server publishes it as stable first
// (decision 0157), and a stable or deprecated entry is not edited.
//
// version is the ETag of the read the person is looking at, sent as
// If-Match so the ruling stands on what they read: an edit that landed
// since is a 412 (err.code 'precondition_failed') and nothing is
// recorded, rather than a verification of text nobody here saw.
//
// It answers with the concept as it now stands, the ruling included.
export async function verifyEntry(id, version) {
  const ruled = await api('/api/v1/review/' + idPath(id), {
    method: 'POST', body: { ruling: 'verified' }, ifMatch: version || undefined,
  });
  refreshQueues();
  return ruled;
}

// askVerify is the question before the ruling. A ruling is the one act
// that raises trust (P1), so no click makes it: the dialog says what
// would be recorded, this version under the person's name, and its own
// button does.
export function askVerify(id, { draft = false, again = false } = {}) {
  return askConfirm(again ? '再検証しますか？' : '検証しますか？',
    `表示中の ${id} の内容を検証済みとして記録します。検証者として、自分の名前が記録されます。`
      + (draft ? 'ステータスは draft から stable に変わります。' : ''),
    again ? '再検証する' : '検証する');
}

// Rejecting removes the concept and puts the reason on the revision that
// recorded the removal: a rejection is a deletion (design doc 0135), so
// what a curator turned down is gone from every listing rather than
// hidden in one, and the reason travels as an OKF SPEC §9 log entry.
// It blocks nothing — the id is writable again, MCP included (0135 §3) —
// so the history is where the next writer meets the ruling.
export async function rejectEntry(id, note) {
  await api(conceptURL(id) + '?note=' + encodeURIComponent(note), { method: 'DELETE' });
  refreshQueues();
  return true;
}
