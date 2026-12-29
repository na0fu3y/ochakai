// How much work is waiting, on the tab that leads to it (design doc
// 0049). Refreshed at boot and after everything that empties a queue.

import { api } from './api.js';
import { $ } from './dom.js';

// How much work the four queues hold, as one call rather than four
// listings (design doc 0049). The web UI is where the reviewing happens,
// so the count belongs on the tab that leads to it: a queue going quiet
// and a queue being empty look identical until somebody opens it.
//
// Refreshed at boot, when the review queue is opened, and after every
// ruling or save — verifying, rejecting and editing are what move a
// count (each queue empties differently: design doc 0049 §1).
export let waiting = null;

export async function refreshQueues() {
  try {
    // The queue depths live on the stats face; the address they had of
    // their own is gone (design doc 0049 §3.1).
    waiting = (await api('/api/v1/stats')).queues;
  } catch {
    waiting = null; // a nudge that cannot load must not become an error banner
  }
  fillQueueCounts();
  const badge = $('#nav-waiting');
  const total = waiting
    ? waiting.drafts + waiting.failed + waiting.stale_after + (waiting.edited || 0)
    : 0;
  badge.textContent = total;
  badge.hidden = !total;
  badge.title = total ? `未処理 ${total} 件(draft ${waiting.drafts}・失敗の報告 ${waiting.failed}・期限切れ ${waiting.stale_after}・検証後に変更あり ${waiting.edited || 0})` : '';
}

// The count in a link into a queue, on the home page. The link itself is
// absent while there is nothing waiting, as the count on the tab is.
export function fillQueueCounts() {
  for (const el of document.querySelectorAll('[data-queue]')) {
    const n = waiting?.[el.dataset.queue] || 0;
    el.textContent = n;
    el.closest('a').hidden = !n;
  }
}

// The same four numbers as links into the feed each one counts. Zero is
// worth printing here (unlike on the tab): on the review page it is the
// answer to "is there anything else", and it is an answer nothing gave
// before.
//
// counts defaults to the whole instance's; the review page passes the
// queues from its own scoped stats call, so the strip narrows with the
// numbers and the draft list around it.
export function queueStrip(counts = waiting) {
  if (!counts) return '';
  return [
    ['#/review', counts.drafts, 'draft'],
    ['#/search/reported-wrong', counts.failed, '失敗の報告'],
    ['#/search/stale', counts.stale_after, '期限切れ'],
    // Confirmed once, then edited or moved: no verification stands for
    // the current content, so the tier reads unverified until somebody
    // re-confirms it (design doc 0138).
    ['#/search/edited', counts.edited || 0, '検証後に変更あり'],
  ].map(([href, n, label]) => {
    // A tab for each queue, the one on screen marked as current; the
    // count is a figure beside the word, muted when it is zero so the
    // queues with work in them are the ones the eye lands on.
    const here = location.hash === href || (href === '#/review' && location.hash.startsWith('#/review'));
    return `<a class="qtab${here ? ' active' : ''}${n ? '' : ' empty-q'}" href="${href}"${here ? ' aria-current="page"' : ''}>${label}<span class="qn">${n}</span></a>`;
  }).join('');
}
