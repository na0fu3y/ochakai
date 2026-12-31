// How much work is waiting, on the row that leads to it and on the
// button that opens the drawer that row is in (design doc 0049). Refreshed at boot and after everything that empties a queue.

import { api } from './api.js';
import { $ } from './dom.js';

// How much work the four queues hold, as one call rather than four
// listings (design doc 0049). The web UI is where the reviewing happens,
// so the count belongs on the row that leads to it: a queue going quiet
// and a queue being empty look identical until somebody opens it.
//
// Refreshed at boot, when the review queue is opened, and after every
// ruling or save — verifying, rejecting and editing are what move a
// count (each queue empties differently: design doc 0049 §1).
export async function refreshQueues() {
  let waiting;
  try {
    // The queue depths live on the stats face; the address they had of
    // their own is gone (design doc 0049 §3.1).
    waiting = (await api('/api/v1/stats')).queues;
  } catch {
    waiting = null; // a nudge that cannot load must not become an error banner
  }
  // A concept in two queues is one row of the list, so the number is not
  // the sum of the four. A server from before `concepts` sends only those.
  const total = waiting
    ? waiting.concepts ?? waiting.drafts + waiting.failed + waiting.stale_after + (waiting.edited || 0)
    : 0;
  const said = total ? `未処理 ${total} 件(うち下書き ${waiting.drafts}・失敗の報告 ${waiting.failed}・期限切れ ${waiting.stale_after}・検証後に変更あり ${waiting.edited || 0})` : '';
  for (const badge of [$('#nav-waiting'), $('#open-waiting')]) {
    badge.textContent = total;
    badge.hidden = !total;
  }
  $('#sections [data-route="review"]').title = said || '確認';
  // The button's title is also what a screen reader says after its name.
  $('#side-open').title = said ? `メニュー: ${said}` : 'メニュー';
}
