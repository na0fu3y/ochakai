// The writes that are not an edit: move, and the rulings. They live
// together because two views issue them — the detail page and the review
// queue — and a ruling implemented twice is one that gets fixed once.

import { READ_ONLY, api, toast } from './api.js';
import { askConfirm } from './dialog.js';
import { withStatus } from './documents.js';
import { $ } from './dom.js';
import { conceptURL, displayTitle, failed, idPath } from './format.js';
import { hold } from './held.js';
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

// Drag & drop moves in the tree: drop an entry on a directory (or the
// tree background = the root) to move it there, keeping its last
// segment.
{
  const tree = $('#tree');
  let dragId = null;
  let dragPrefix = null;
  const clearDrop = () => {
    tree.classList.remove('drop-hover');
    tree.querySelectorAll('.node-row.drop-hover').forEach(s => s.classList.remove('drop-hover'));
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
    // A directory is dragged by its own row. data-prefix carries
    // a trailing slash; the wire wants a path, so it is trimmed at the
    // point the request is built rather than stored two ways.
    const dir = e.target.closest('.node-row');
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
    const row = e.target.closest('.node-row');
    if (row) row.classList.add('drop-hover');
    else tree.classList.add('drop-hover');
  });
  tree.addEventListener('dragleave', e => { if (e.target === tree) clearDrop(); });
  tree.addEventListener('drop', async e => {
    if (!dragId && !dragPrefix) return;
    e.preventDefault();
    const row = e.target.closest('.node-row');
    const prefix = row ? row.parentElement.dataset.prefix : '';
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
//
// document is the text to stand it on where that is not the text on
// file: a draft whose questions have been answered, without the section
// that asked them. It is written first, against the same version, and the
// ruling stands on what that write made. Refused halfway, the error says
// so (err.written): the questions are gone and nobody has verified.
export async function verifyEntry(id, version, { document: document_, keepalive } = {}) {
  let at = version;
  if (document_ !== undefined) {
    at = (await api(conceptURL(id), {
      method: 'PUT', doc: await writable(id, document_), ifMatch: version || undefined,
    })).etag;
  }
  let ruled;
  try {
    ruled = await api('/api/v1/review/' + idPath(id), {
      method: 'POST', body: { ruling: 'verified' }, ifMatch: at || undefined, keepalive,
    });
  } catch (e) {
    e.written = document_ !== undefined;
    throw e;
  }
  refreshQueues();
  return ruled;
}

// writable is a revision's document without the keys the server owns. A
// revision records who had confirmed the concept that day, and those
// lines are not the writer's to edit; which they are is the server's
// answer, so it comes from asking what a write of this document would
// store. A document today's rules refuse comes back as it is, and the
// write says why.
export async function writable(id, document_) {
  try {
    const plan = await api(conceptURL(id) + '?dry_run=true', { method: 'PUT', doc: document_ });
    return plan.document || document_;
  } catch {
    return document_;
  }
}

// The two rulings as a page makes them: held for ten seconds, then sent,
// with the outcome said wherever the person has got to by then. h is the
// concept as a listing or a read has it. on is {sent, undone, failed},
// for a page that has something to redraw.
export function holdVerify(h, version, document_, on = {}) {
  const name = `「${displayTitle(h)}」`;
  hold({
    id: h.id,
    text: `${name}の検証を 10 秒後に記録します`,
    alone: document_ === undefined,
    send: opts => verifyEntry(h.id, version, { document: document_, ...opts }),
    sent: v => {
      toast(`${name}を検証しました。`);
      refreshTree();
      on.sent?.(v);
    },
    undone: on.undone,
    failed: e => {
      if (e.written) {
        toast(`${name}の本文から「決めてほしいこと」を外しましたが、検証は記録できませんでした。もう一度検証してください。(詳細: ${e.message})`, 10000);
      } else if (e.code === 'precondition_failed') {
        toast(`${name}は内容が更新されたため、検証を記録できませんでした。最新の内容を確認してから、もう一度検証してください。`, 10000);
      } else toast(failed(`${name}の検証を記録できませんでした`, e), 10000);
      on.failed?.(e);
    },
  });
}

export function holdReject(h, note, on = {}) {
  const name = `「${displayTitle(h)}」`;
  hold({
    id: h.id,
    text: `${name}の却下を 10 秒後に記録します`,
    alone: true,
    send: opts => rejectEntry(h.id, note, opts),
    sent: () => {
      toast(`${name}を却下しました。`);
      refreshTree();
      on.sent?.();
    },
    undone: on.undone,
    failed: e => {
      toast(failed(`${name}を却下できませんでした`, e), 10000);
      on.failed?.(e);
    },
  });
}

// Rejecting removes the concept and puts the reason on the revision that
// recorded the removal: a rejection is a deletion (design doc 0135), so
// what a curator turned down is gone from every listing rather than
// hidden in one, and the reason travels as an OKF SPEC §9 log entry.
// It blocks nothing — the id is writable again, MCP included (0135 §3) —
// so the history is where the next writer meets the ruling.
export async function rejectEntry(id, note, { keepalive } = {}) {
  await api(conceptURL(id) + '?note=' + encodeURIComponent(note), { method: 'DELETE', keepalive });
  refreshQueues();
  return true;
}
