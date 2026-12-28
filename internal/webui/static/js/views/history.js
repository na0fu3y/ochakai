// A concept's revisions as rows, and the way back to one of them. Shared
// by the two pages that have a history to show: the concept's own, and
// the page of one that was deleted.

import { api } from '../api.js';
import { diffHTML, diffLines, diffStats } from '../diff.js';
import { esc } from '../escape.js';
import { actorStr, fmtDate, idPath } from '../format.js';

// ?history is the object's own ledger, at the object's own address
// (design doc 0046 §3.5); the log.md beside it is the directory's. It
// answers for a deleted concept too.
export async function fetchRevisions(id) {
  const { revisions } = await api('/api/v1/bundle/' + idPath(id) + '.md?history&limit=200');
  return revisions || [];
}

// live says the newest revision is what the concept holds now, so there
// is nothing to go back to on that row. A verify records the document it
// verified, so the rows holding the same text are not singled out: the
// editor opens on it and the save answers that nothing changed.
// The ledger's words as this page says them. The set is open on the wire,
// so a word this page does not know is shown as it came.
const CHANGES = {
  create: '作成', update: '更新', verify: '検証', reject: '却下', delete: '削除', move: '移動',
  add_file: 'ファイルの追加', remove_file: 'ファイルの削除',
};

export function historyHTML(id, revs, { live }) {
  // Newest first, so a revision's neighbor below is what it changed
  // from — the oldest diffs against nothing, and is the document.
  const rows = revs.map((r, i) => {
    const stats = diffStats(diffLines((revs[i + 1] || {}).document || '', r.document || ''));
    const diff = diffHTML((revs[i + 1] || {}).document || '', r.document || '');
    const back = r.document && !(live && i === 0)
      ? `<a class="btn write-only" href="#/restore/${r.rev}/${idPath(id)}" title="この版の内容を編集画面で開きます。保存するまで変更されません">この版に戻す…</a>`
      : '';
    return `
        <tr>
          <td class="k mono">#${r.rev}</td>
          <td>
            <div class="rev-line"><strong title="${esc(r.change)}">${esc(CHANGES[r.change] || r.change)}</strong> ${esc(actorStr(r.changed_by))}、${esc(fmtDate(r.changed_at))}
              <span class="diffstat"><span class="add">+${stats.added}</span> <span class="del">−${stats.removed}</span></span> ${back}</div>
            ${r.note ? `<div class="status-note">理由: ${esc(r.note)}</div>` : ''}
            ${diff
              ? `<details${i === 0 ? ' open' : ''}><summary class="muted-summary small">差分</summary>${diff}</details>`
              : `<div class="provenance">ドキュメントに変更はありません。</div>`}
            <details><summary class="muted-summary small">ドキュメント</summary>
              <pre>${esc(r.document || '')}</pre></details>
          </td>
        </tr>`;
  }).join('');
  return `<table class="kv revs">${rows}</table>`;
}
