// One concept, whole: the document, its provenance, its files, its
// sources, and the actions a reader can take on it.

import { applyStatus, moveEntry, recordVerify, rejectEntry } from '../actions.js';
import { BASE, FILES_VARIABLE, api, fetchText, toast } from '../api.js';
import { hitCard, linkCard } from '../cards.js';
import { COPY_ICON, copyText } from '../clipboard.js';
import { computationHTML, computationText, placeComputation } from '../computation.js';
import { $, LOADING, view } from '../dom.js';
import { esc } from '../escape.js';
import { PREVIEW_MAX_BYTES, actorStr, conceptLogHash, conceptURL, crumbTrail, displayTitle, failed, fmtDate, fmtSize, idPath, isVerified, lastVerification, parseKPath, previewHead, provenanceRows, receivedRows, trustOf } from '../format.js';
import { frontmatterRefs } from '../frontmatter.js';
import { checkTargets } from '../links.js';
import { descHTML, md } from '../markdown.js';
import { statusWord } from '../marks.js';
import { mentionText } from '../mention.js';
import { headingAnchors, permalinks, tocHTML } from '../outline.js';
import { INSTEAD, askConfirm, askDelete, askDeprecate, askRejectNote } from '../dialog.js';
import { conceptBar } from '../place.js';
import { questionsIn } from '../questions.js';
import { bodyOf, idFromHash, resolvers } from '../reading.js';
import { failedSince } from '../reports.js';
import { mayRemove, mayVerify } from '../rights.js';
import { smallStamp } from '../stamp.js';
import { goneStanding, standingOf, successorOf } from '../standing.js';
import { knownDirs, refreshTree, revealInTree } from '../tree.js';
import { STATUS_NOTE } from '../documents.js';
import { STATUSES, foldType, groupByType, statusClass, typeLabel } from '../vocab.js';
import { explore, viewExplore } from './explore.js';
import { fetchRevisions, historyHTML } from './history.js';
import { review } from './review.js';

// A resource is whatever the writer put there: an external URL, a
// bundle-relative path, a scope descriptor. Only http(s) becomes a real
// link — the same line md() draws for body links — and everything is
// escaped either way, because these strings are user input on their way
// into an attribute.
export function resourceHTML(ref) {
  const s = String(ref ?? '');
  if (!s) return '';
  return /^https?:/.test(s)
    ? `<a class="mono" href="${esc(s)}" target="_blank" rel="noopener">${esc(s)}</a>`
    : `<span class="mono">${esc(s)}</span>`;
}

export const windowText = w => w && (w.from || w.to) ? `${w.from || '…'} → ${w.to || '…'}` : '';

// What the page holds besides the text, in the order その他 lists it. One
// at a time takes the text's place, under its own heading and with the
// way back, so the page opens as something to read rather than as a row
// of tabs to choose among. The history is not one of them: it is the
// directory's, narrowed to this concept, and その他 links to it.
const PANES = {
  overview: '本文',
  files: 'ファイル',
  sources: '出典とリンク先',
  usage: '利用状況と報告',
  record: '記録',
  document: 'OKF の文書',
};

// The one link to the editor on this page, so that one guard finds every
// place it is put.
function editLink(id, cls) {
  return `<a class="${cls}" href="#/edit/${idPath(id)}">編集</a>`;
}

// What a standing line offers. A ruling and an edit go in a container a
// read-only deployment hides; what only shows something does not.
const RULINGS = { verify: '検証', reject: '却下…' };
const LOOKS = {
  history: id => `<a class="btn" href="${conceptLogHash(id)}">変更箇所を見る</a>`,
  reports: () => '<button type="button" class="btn" data-pane="usage">報告を見る</button>',
  successor: (id, successor) => `<a class="btn" href="#/k/${idPath(successor)}">後継のナレッジを見る</a>`,
};
function writeActs(id, standing) {
  return standing.acts.map((act, i) => {
    if (standing.held?.includes(act)) return '';
    const cls = `btn${standing.ask && i === 0 ? ' primary' : ''}`;
    if (act === 'edit') return editLink(id, cls);
    return RULINGS[act] ? `<button type="button" class="${cls}" data-do="${act}">${RULINGS[act]}</button>` : '';
  }).join('');
}

// The line under the title: the tier's own mark, whether the concept is
// safe to use in a sentence, and what to do about it (standing.js).
function standingHTML(entry, standing, tier, pressed) {
  const { id } = entry;
  const mark = tier ? smallStamp(tier) : '';
  return `${mark ? `<span class="standing-mark" title="${esc(tier)}">${pressed ? mark.replace('class="stamp ', 'class="stamp pressed ') : mark}<span class="sr-only">${esc(tier)}</span></span>` : ''}
    <p><b>${esc(standing.lead)}</b> ${esc(standing.rest)}</p>
    <span class="standing-acts write-only">${writeActs(id, standing)}</span>
    ${standing.acts.filter(a => LOOKS[a]).map(a => LOOKS[a](id, successorOf(entry))).join('')}`;
}

// A cited source, as the note beside the paragraph that cites it.
function noteHTML(source) {
  const name = esc(scalarText(source.title || source.id));
  const by = [
    source.author ? scalarText(source.author).replace(/^human:/, '') : '',
    source.last_modified ? `${fmtDate(scalarText(source.last_modified))} 更新` : '',
  ].filter(Boolean).join('、');
  return `<b>出典</b>${/^https?:/.test(source.resource)
    ? `<a href="${esc(source.resource)}" target="_blank" rel="noopener">${name}</a>` : name}${by ? `<br>${esc(by)}` : ''}`;
}

// A source row's plain labelled pairs (OKF SPEC §5.1). The other keys
// the spec gives a source are not here because each has a place of its
// own: `resource` is the address the row leads with, `title` and `id`
// name it, and `usage_count` carries the window it was counted over.
//
// SOURCE_KNOWN is every key that has one of those places, so that what
// is left is a producer's own (SPEC §4.1) and can be drawn under its own
// name rather than dropped — a reading of the document that showed less
// than the document says would be worth less than the document.
const SOURCE_FIELDS = [
  ['author', '作成者', v => v.replace(/^human:/, '')],
  ['last_modified', '最終更新', fmtDate],
];
const SOURCE_KNOWN = new Set(['resource', 'id', 'title', 'usage_count', 'usage_window',
  ...SOURCE_FIELDS.map(([k]) => k)]);

// A producer's own value, drawn as text. A scalar is what it says; a
// nested shape is JSON, which is at least the shape it has — the
// alternative is `[object Object]`, which is a value the reader cannot
// tell from a bug.
const scalarText = v => (v !== null && typeof v === 'object') ? JSON.stringify(v) : String(v);

// The concepts this session has already found: a body that links to a
// neighbour is usually one of several that do, and a concept that is
// there does not stop being there while a reader walks between them.
//
// Only the positive answer is kept. A missing one is asked again on
// every render, because it is the answer that can change under the
// reader — the page they are looking at offers to write the concept the
// link is missing, and coming back to find the link still red would
// have the page contradicting what it just did.
const found = new Set();

// How many of the concepts linking here a read carries (docs/spec, 0106).
const LINKED_ROWS = 20;

// A page asks about no more than this many neighbours. A probe is a
// whole concept read — the contract has no lighter way to ask whether
// something exists (design doc 0107 froze the core) — and a body citing
// dozens of others is a body whose reader is not waiting on the colour
// of the thirty-first link.
const MAX_PROBES = 30;

// The page behind a link to knowledge nobody has written. A wiki has
// always answered this address with a page rather than an error, and for
// the reason that matters here: the reader arrived holding a name, which
// is the most useful thing anyone has about the concept that is missing.
// So the name is offered back to them twice — as a search over what does
// exist, and, for whoever may write, as the id of a new document.
export async function viewMissing(id) {
  const segs = String(id).split('/');
  const name = segs.at(-1) || id;
  view.innerHTML = `
    <nav class="crumbs" aria-label="場所">${crumbTrail(segs.slice(0, -1), name)}</nav>
    <article class="sheet">
      <header class="sheet-head">
        <h1>${esc(name)}</h1>
        <section id="standing" class="standing gone">
          <p><b>このパスにナレッジはありません。</b> 移動または削除されたか、まだ作成されていません。<span class="bounded-only"> 閲覧権限がない場合も、この表示になります。自分の権限は<a href="#/access">アクセス</a>で確認できます。</span></p>
        </section>
      </header>
      <div class="toolbar">
        <button type="button" class="btn" id="missing-search">「${esc(name)}」を検索</button>
        <a class="btn write-only" href="#/new/${idPath(id)}">ナレッジを作成</a>
      </div>
      <div id="missing-history"></div>
      <div id="missing-near"></div>
    </article>`;
  $('#missing-search').addEventListener('click', () => {
    explore.q = name;
    explore.ageFeed = false;
    explore.source = '';
    if (location.hash === '#/search') viewExplore();
    else location.hash = '#/search';
  });
  // Unless somebody did write it: a deleted concept keeps its history,
  // and that history — with the reason, when it was a rejection — is the
  // answer this page owes instead of "nobody has". Most missing addresses
  // have none and answer 404, which changes nothing here.
  const past = $('#missing-history');
  fetchRevisions(id).then(revs => {
    if (!past.isConnected || !revs.length) return;
    $('#standing').innerHTML = standingHTML(id, goneStanding(revs[0]), '', false);
    past.innerHTML = '<h2 class="section-title">履歴</h2>' + historyHTML(id, revs, 3);
  }).catch(() => { /* never written, or not this reader's to know */ });
  // Whatever the base does have under that name, in place. A search that
  // fails says nothing here: the page's answer is already given above,
  // and an error banner under it would describe a second problem the
  // reader did not have.
  const near = $('#missing-near');
  try {
    const { hits = [] } = await api('/api/v1/search?q=' + encodeURIComponent(name) + '&limit=5');
    if (!near.isConnected || !hits.length) return;
    near.innerHTML = `<h2 class="section-title">「${esc(name)}」の検索結果</h2>` + hits.map(h => hitCard(h)).join('');
  } catch { /* the page stands without it */ }
}

// The record's rows: what happened, who did it, and when.
const recordRows = rows => rows.map(r => `<dt>${r.label}</dt>
  <dd>${r.who ? esc(r.who) + ' ' : ''}<span class="when">${esc(fmtDate(r.at))}${r.count > 1 ? `(計 ${r.count} 回)` : ''}</span></dd>`).join('');

// What points at a concept, a group per type, the insights first: the
// concept that says how to read a metric is the reason a reader opens
// this list (the MCP instructions send an agent to it for the same
// reason), and among seventeen rows in arrival order it was the one they
// had to hunt for. Each row is the compact one — title, tier, where — and
// the description a line, so the list stays a list.
function linkedGroups(hits) {
  const groups = groupByType(hits);
  const insight = groups.findIndex(g => foldType(g.type) === 'insight');
  if (insight > 0) groups.unshift(...groups.splice(insight, 1));
  return groups.map(g => `<h3 class="type-group"><span class="type-name" title="型: ${esc(g.type)}">${esc(typeLabel(g.type))}</span> <span class="count">${g.concepts.length} 件</span></h3>`
    + g.concepts.map(linkCard).join('')).join('');
}

// pressed is the draw that follows a verification: the stamp lands rather
// than being there already.
export async function viewDetail(id, heading = '', { pressed = false } = {}) {
  revealInTree(id); // in parallel with the entry fetch; harmless on 404
  view.innerHTML = LOADING;
  let entry, observed, document_, version, linkedFrom;
  try {
    // A read is {id, document, summary, observed, files} (design
    // doc 0043 §3.5). The summary is flattened onto entry so the header
    // reads one object; the document is the entry itself.
    const v = await api(conceptURL(id));
    // A `.md` can hold a markdown file that is not a concept — no
    // `type`, OKF SPEC §3.2 — and its JSON read is the file's metadata,
    // with no document (decision 0162). Point at the bytes rather than
    // draw a concept page around nothing.
    if (!v.summary) {
      const href = BASE + conceptURL(id);
      view.innerHTML = `<div class="empty">${esc(id)}.md には型(type)がないため、ナレッジとして表示できません。` +
        ` <a href="${href}" target="_blank" rel="noopener">ファイルを開く</a></div>`;
      return;
    }
    entry = Object.assign({ id: v.id, files: v.files || [] }, v.summary);
    observed = v.observed || {};
    linkedFrom = v.linked_from || [];
    document_ = v.document || '';
    version = v.etag || ''; // the ETag of this read, for the ruling to stand on
  } catch (e) {
    // A concept that is not there is not an error the reader caused, and
    // an error banner is what a page says when something went wrong.
    // What went wrong here is that somebody followed a link to knowledge
    // nobody has written — which is a page of its own, with the two ways
    // on: find what does exist, or write it.
    if (e.code === 'not_found') { viewMissing(id); return; }
    view.innerHTML = `<div class="error-banner" role="alert">${esc(failed(`${id} を読み込めませんでした`, e))}</div>`;
    return;
  }
  const docBody = bodyOf(document_);

  // The document's own frontmatter, parsed once by the server and shared
  // by everything on this page that needs a key out of it: the units under
  // the title, the notes beside the text, the panes. One request for all.
  //
  // Posting the bytes rather than naming the concept is deliberate
  // (design doc 0130 §3.3): there is no id, no ETag and nothing stored,
  // the browser still parses no YAML, and a read-only deployment answers
  // it.
  let frontmatterOnce;
  const frontmatter = () => (frontmatterOnce ??= api('/api/v1/frontmatter',
    { method: 'POST', body: { document: document_ } }).catch(() => ({})));

  // An Attested Computation's text is drawn as the panel it is run from
  // (computation.js), where the body has one.
  const code = foldType(entry.type) === 'attested computation' ? computationText(docBody) : null;
  // Whether the text cites anything is known before the frontmatter is
  // read, so the column its notes go in is there from the first draw.
  const cites = code === null && /\[\^[^\]\s]+\]/.test(docBody);
  const tier = trustOf(entry);
  const tags = (entry.tags || []).map(t => `<a href="#/search/tag/${encodeURIComponent(t)}">#${esc(t)}</a>`).join(' ');
  const atts = entry.files || [];
  // What this caller's grants leave out of the page. A verification stays
  // in the ledger once an edit has voided it, and still counts here.
  const canVerify = mayVerify(entry.id);
  const canRemove = mayRemove(entry.id, !!lastVerification(observed));
  const held = [canVerify ? '' : 'verify', canRemove ? '' : 'reject'].filter(Boolean);

  const paneButton = name => `<button type="button" data-pane="${name}">${PANES[name]}${name === 'files' && atts.length ? `(${atts.length})` : ''}</button>`;
  const doing = `<button type="button" class="btn agent-only" data-do="ask">たずねる</button>
      <span class="write-only">${editLink(entry.id, 'btn')}</span>
      <details class="menu" id="more-menu">
        <summary class="btn" aria-label="その他" title="その他">⋯</summary>
        <div class="menu-body">
          <a href="${conceptLogHash(entry.id)}">履歴</a>
          ${Object.keys(PANES).filter(name => name !== 'overview').map(paneButton).join('')}
          <div class="menu-acts write-only">
            <hr>
            <span class="badge status-pick ${statusClass(entry.status)}" title="ステータスを変更します(現在は ${esc(entry.status)})">
              <span aria-hidden="true">${esc(entry.status)}</span>
              <select class="write-only" id="act-status" aria-label="ステータス">
                ${STATUSES.includes(entry.status) ? '' : `<option value="${esc(entry.status)}" selected disabled>${esc(entry.status)}</option>`}
                ${STATUSES.map(s => `<option value="${s}" ${s === entry.status ? 'selected' : ''}>${s}</option>`).join('')}
              </select>
            </span>
            ${canVerify ? `<button type="button" data-do="verify">${isVerified(entry) ? '再検証' : '検証'}</button>` : ''}
            ${canRemove ? `<button type="button" data-do="move" title="別のパスへ移動します。このナレッジへのリンクは自動で更新されます">移動…</button>
            <button type="button" class="danger" data-do="delete">削除…</button>` : ''}
          </div>
        </div>
      </details>`;
  view.innerHTML = `
    ${conceptBar(entry.id, displayTitle(entry), doing)}
    <article class="sheet">
      <header class="sheet-head">
        <p class="kind"><span class="type-name" title="型: ${esc(entry.type)}">${esc(typeLabel(entry.type))}</span><span id="kind-more"></span>
          ${statusWord(entry.status)}</p>
        <h1>${esc(displayTitle(entry))}</h1>
        <section id="standing" aria-label="検証"></section>
        <div id="move-panel" hidden>
          <div class="toolbar">
            <input type="text" id="move-to" class="mono" list="move-dirs" value="${esc(entry.id)}"
                   aria-label="新しいパス">
            <datalist id="move-dirs"></datalist>
            <button class="btn" id="move-go">移動</button>
            <button class="btn" id="move-cancel">キャンセル</button>
          </div>
          <p class="provenance">新しいパスを入力してください。このナレッジへのリンクは自動で更新されます。履歴、利用状況、ファイルも引き継がれます。</p>
        </div>
      </header>
      <div id="toc-slot"></div>
      <div id="tab-body"></div>
      <footer id="concept-foot">
        ${tags ? `<p class="tags">${tags}</p>` : ''}
        <div id="linked-sec"></div>
      </footer>
    </article>`;

  // The standing line is drawn from the read, and again when the reports
  // arrive if they say something has gone wrong since, and when the
  // frontmatter does if it says why the concept has its status.
  let failures = [];
  const drawStanding = landing => {
    const el = $('#standing');
    if (!el) return;
    const standing = { ...standingOf(entry, observed, { failed: failures }), held };
    el.className = `standing ${standing.tone}${standing.confirms ? ' verified-mark' : ''}`;
    el.innerHTML = standingHTML(entry, standing, tier, landing);
  };
  drawStanding(pressed);
  frontmatter().then(({ values = {} }) => {
    if (!values[STATUS_NOTE] || !body.isConnected) return;
    entry.status_note = scalarText(values[STATUS_NOTE]);
    drawStanding(false);
  });

  const { canonicalPath, attPath, attURL, attAddr, findFile, resolveFile, resolveEntry } = resolvers(entry.id, atts);
  const lastSeg = entry.id.split('/').pop(); // the directory its own files sit in, as the body writes it

  // The body's table of contents, which the overview fills and showTab
  // puts above it, folded: it is asked for on a long page, and a page
  // that opened with it open would open on a list.
  let outline = '';

  const tabs = {
    overview: () => {
      // The body with its outline: ids on the headings, and a table of
      // contents when there are enough of them to need a map. The
      // description stays out of both — its headings describe, they do
      // not structure the document.
      const body_ = docBody ? headingAnchors(md(docBody, resolveFile, resolveEntry)) : { html: '', headings: [] };
      // Each heading also gains a link to itself, so a section can be
      // sent as an address rather than described.
      let bodyHTML = body_.html ? permalinks(body_.html, entry.id) : '';
      if (code !== null) {
        bodyHTML = placeComputation(bodyHTML, `<div class="computation">${computationHTML(code)}</div>`);
        for (const h of body_.headings) if (h.id === 'computation') h.text = '計算';
      }
      outline = tocHTML(body_.headings);
      return `${entry.description ? descHTML(entry.description, 'lead') : ''}
      ${docBody ? `<div class="md prose">${bodyHTML}</div>` : ''}
      ${!entry.description && !docBody ? '<div class="empty">説明も本文もありません。</div>' : ''}`;
    },
    // The document, whole and unrendered. It replaced tabs that each
    // redrew a slice of the frontmatter in some other shape — which is
    // the duplication document-first exists to remove, and the reason
    // design doc 0044 puts the format itself in front of the reader.
    document: () => `<pre class="mono">${esc(document_)}</pre>`,
    // What the document derives from (OKF SPEC §5.1), read out of the
    // document by the server rather than by the page: the browser parses
    // no YAML (design doc 0130 §3.3), and this is the same face the
    // editor draws its fields from. The rows are shown as the writer
    // recorded them and nothing is scored — §5.1 leaves weighing them to
    // whoever is reading.
    //
    // They had been visible only as YAML in the document, while the
    // body cites them by `sources[].id` in a footnote whose text is the
    // writer's own line — so the address the citation stands on, and when
    // anybody last touched it, were on the page and unreadable.
    sources: () => LOADING,
    // A deployment with no bucket holds markdown concepts only (design
    // doc 0075 §1), so everything that would add a file can only be
    // refused, and the page stops offering it (design doc 0131). Which
    // deployment this is arrives from the server and lands on <body> as
    // a class, so the swap is CSS rather than a branch here: the tab
    // renders the same markup whenever it is opened, and nothing in it
    // has to have waited for /api/v1/stats to come back.
    files: () => {
      const cards = atts.map(a => {
        const isImage = (a.media_type || '').startsWith('image/');
        const thumb = isImage
          ? `<a class="thumb" href="${attURL(a.path)}" target="_blank" rel="noopener"><img src="${attURL(a.path)}" alt="${esc(a.name)}" loading="lazy"></a>`
          : `<a class="thumb thumb-file" href="${attURL(a.path)}" target="_blank" rel="noopener">${a.media_type === 'application/pdf' ? 'PDF' : 'TXT'}</a>`;
        const ref = isImage ? `![${esc(a.name)}](${esc(lastSeg)}/${esc(a.name)})` : `[${esc(a.name)}](${esc(lastSeg)}/${esc(a.name)})`;
        // The two slots below are filled after the tab is drawn, and are
        // empty markup until then: the files tab has never made a
        // request to render, and it still does not.
        const addr = esc(attAddr(a));
        return `
        <div class="card att-card">
          ${thumb}
          <div class="att-meta">
            <span class="mono">${esc(a.name)}</span>
            <span class="meta">${esc([a.media_type, fmtSize(a.size), actorStr(a.created_by), fmtDate(a.created_at)].filter(Boolean).join('、'))}</span>
            <span class="meta" data-pointed-by="${addr}" hidden></span>
            <span class="meta">本文での書き方: <code>${ref}</code></span>
            <pre class="att-preview" data-preview="${addr}" hidden></pre>
            <button class="btn danger write-only" data-remove-file="${esc(a.path)}" data-name="${esc(a.name)}">削除</button>
          </div>
        </div>`;
      }).join('');
      // The file input carries no accept list. There was one — the five
      // media types design doc 0013 allowed — and it outlived the rule it
      // came from: since design doc 0046 §3.2 the write side refuses no
      // media type, because a bundle whose files come back missing is not
      // the bundle that was handed over. What was left was a picker that
      // greyed out a script, a parquet file or an archive the server
      // would have taken, so the same file could be attached with
      // `ochakai put` and not from here. What a browser may do with bytes
      // is still decided on delivery, where "receive it, do not render
      // it" has always been settled (domain.InlineServable).
      return `
        ${cards || '<div class="empty files-only">ファイルはありません。</div>'}
        <div class="empty files-off">この環境ではファイルを保存できません。${FILES_VARIABLE
          ? `<br><code>${esc(FILES_VARIABLE)}</code> に Cloud Storage のバケットを設定すると、保存できるようになります。`
          : ''}</div>
        <div class="toolbar write-only files-only" id="att-bar">
          <input type="file" id="att-file" multiple hidden>
          <button class="btn" id="att-choose">ファイルを選択…</button>
          <span class="provenance" id="att-chosen"></span>
          <button class="btn" id="att-upload">ファイルを追加</button>
        </div>
        <p class="provenance write-only files-only">画像は <code>![説明](${esc(lastSeg)}/ファイル名)</code> で本文に表示できます。ほかのファイルは <code>[名前](${esc(lastSeg)}/ファイル名)</code> でリンクします。</p>`;
    },
    usage: () => LOADING,
    record: () => LOADING,
  };

  // What the cards gain after they are drawn: which frontmatter key
  // names each file, and the head of the text ones. Both are cached
  // rather than re-fetched, because a pane is rebuilt from its
  // template every time it is opened — the paint has to run again
  // on the second visit, and the requests must not.
  const pointedBy = new Map(); // bundle path -> ["computation", …]
  const previews = new Map();  // bundle path -> the head, as text
  let fileExtras;

  function paintFiles() {
    for (const el of body.querySelectorAll('[data-pointed-by]')) {
      const keys = pointedBy.get(el.dataset.pointedBy) || [];
      el.innerHTML = keys.length
        ? '参照している frontmatter のキー: ' + keys.map(k => `<code>${esc(k)}</code>`).join('、')
        : '';
      el.hidden = !keys.length;
    }
    for (const el of body.querySelectorAll('[data-preview]')) {
      const head = previews.get(el.dataset.preview);
      // textContent, never innerHTML: this is somebody's uploaded file.
      el.textContent = head || '';
      el.hidden = !head;
    }
  }

  // One load per page, shared by every visit to the pane.
  //
  // The frontmatter half asks the server what the document's keys hold
  // (the browser parses no YAML, design doc 0130 §3.3) and keeps the
  // values that name a file that is actually there. That is the whole
  // rule: no key is privileged, so `computation` is found the way a
  // producer's own key is, and an Attested Computation stops being a
  // page where the body and the tiles look unrelated.
  //
  // The preview half pays for a whole file to show ten lines of it,
  // because the contract has no range request (design doc 0107 froze
  // the core) — which is why it is bounded here and a thumbnail is not:
  // an image needs all of its bytes to be an image.
  function loadFileExtras() {
    return fileExtras ??= (async () => {
      const [fm] = await Promise.all([
        frontmatter().catch(() => ({})),
        Promise.all(atts
          .filter(a => (a.media_type || '').startsWith('text/') && a.size > 0 && a.size <= PREVIEW_MAX_BYTES)
          .map(async a => {
            try {
              previews.set(attAddr(a), previewHead(await fetchText(attPath(attAddr(a)))));
            } catch { /* the card stands without it */ }
          })),
      ]);
      for (const [key, ref] of frontmatterRefs(fm.values || {})) {
        const hit = findFile(ref, false);
        if (!hit) continue;
        const addr = attAddr(hit);
        const keys = pointedBy.get(addr) || [];
        if (!keys.includes(key)) keys.push(key);
        pointedBy.set(addr, keys);
      }
    })();
  }

  function wireFiles() {
    paintFiles();
    loadFileExtras().then(() => {
      if (current === 'files') paintFiles();
    });
    const fileInput = $('#att-file');
    $('#att-choose').addEventListener('click', () => fileInput.click());
    fileInput.addEventListener('change', () => {
      $('#att-chosen').textContent = [...fileInput.files].map(f => f.name).join(', ');
    });
    $('#att-upload').addEventListener('click', async () => {
      const files = [...fileInput.files];
      if (!files.length) { toast('ファイルを選択してください。'); return; }
      try {
        for (const f of files) {
          await api(attPath(canonicalPath(f.name)), { method: 'PUT', raw: f });
        }
        toast(files.length > 1 ? `${files.length} 件のファイルを追加しました。` : 'ファイルを追加しました。');
        viewDetail(entry.id);
      } catch (e) { toast(failed('ファイルを追加できませんでした', e), 6000); }
    });
    body.querySelectorAll('[data-remove-file]').forEach(b => b.addEventListener('click', async () => {
      const path = b.dataset.removeFile;
      if (!await askConfirm('ファイルを削除しますか？', `${b.dataset.name} を削除します。変更は履歴に残ります。`, '削除する', { danger: true })) return;
      try {
        await api(attPath(path), { method: 'DELETE' });
        toast('ファイルを削除しました。');
        viewDetail(entry.id);
      } catch (e) { toast(failed('ファイルを削除できませんでした', e), 6000); }
    }));
  }

  // What the reports said (design doc 0137). The numbers above say how
  // bad it is; this says what was wrong, in the words of the caller that
  // ran it — which is the half a reviewer opening the failed feed came
  // for.
  //
  // Only the reports carrying a note are here, so the heading says the
  // count of notes rather than of reports: the numbers above are the
  // report counts, and two numbers that look alike and mean different
  // things is worse than one.
  const reportsHTML = (reports) => {
    if (!reports || !reports.length) return '';
    const rows = reports.map(r => `
      <li class="report ${r.outcome === 'failed' ? 'failed' : 'worked'}">
        <div class="report-head">
          <span class="badge ${r.outcome === 'failed' ? 'rejected-mark' : 'verified-mark'}">${r.outcome === 'failed' ? '失敗' : '成功'}</span>
          <span>${esc(actorStr(r.by))}</span>
          <span>${esc(fmtDate(r.at))}</span>
        </div>
        <p class="report-note">${esc(r.note)}</p>
      </li>`).join('');
    return `
      <h3 class="report-title">報告された内容(${reports.length} 件)</h3>
      <ul class="reports">${rows}</ul>
      <p class="provenance">コメント付きの報告を新しい順に最大 10 件表示します。報告は 180 日後に削除されます。</p>`;
  };

  // Failures reported since the last verification go into the standing
  // line: the mark says who confirmed the concept, and the sentence says
  // whether somebody has since found it wrong. The usage it reads is the
  // one the 利用状況 pane draws, fetched once for both.
  let usageOnce;
  const usage = () => (usageOnce ??= api('/api/v1/usage/' + idPath(entry.id)));
  usage().then(u => {
    failures = failedSince(u.reports, lastVerification(observed)?.at);
    if (failures.length && body.isConnected) drawStanding(false);
  }).catch(() => { usageOnce = undefined; });

  const body = $('#tab-body');
  // Lazily loaded panes: fetch once on first open, then re-render from the
  // cached template. A failed fetch shows in place and retries next open.
  const lazy = {
    usage: async () => {
      const u = await usage();
      return () => `
        <table class="kv counts">
          <tr><td class="k">検索結果への表示</td><td class="n">${u.search_hits ?? 0}</td></tr>
          <tr><td class="k">参照</td><td class="n">${u.fetches ?? 0}</td></tr>
          <tr><td class="k">成功の報告</td><td class="n">${u.worked ?? 0}</td></tr>
          <tr><td class="k">失敗の報告</td><td class="n">${u.failed ?? 0}</td></tr>
          <tr><td class="k">最終利用日</td><td class="n">${u.last_used_at ? esc(fmtDate(u.last_used_at)) : 'なし'}</td></tr>
        </table>
        ${reportsHTML(u.reports)}`;
    },
    // The frontmatter as structure, from the one face that reads it
    // (design doc 0130 §3.3). The document is already in hand, so this
    // posts the bytes this page drew rather than naming the concept:
    // there is no id, no ETag and nothing stored, and a read-only
    // deployment answers it.
    sources: async () => {
      const { values = {} } = await frontmatter();
      const rows = Array.isArray(values.sources) ? values.sources.filter(r => r && typeof r === 'object') : [];
      // The window the counts were counted over is the entry's, and a
      // source may name its own for itself — so the one below the table
      // is the entry's and a row that overrides it says so in place.
      const window_ = windowText(values.usage_window);
      const cited = () => {
        if (!rows.length) return '<div class="empty">出典はありません。</div>';
        const trs = rows.map(r => {
          const meta = [];
          for (const [key, label, say] of SOURCE_FIELDS) {
            if (r[key] !== undefined && r[key] !== null && r[key] !== '') meta.push(`${label} ${say(scalarText(r[key]))}`);
          }
          if (r.usage_count !== undefined && r.usage_count !== null) {
            const own = windowText(r.usage_window);
            meta.push(`参照回数 ${scalarText(r.usage_count)}${own ? `(${own})` : ''}`);
          }
          for (const [key, v] of Object.entries(r)) {
            if (!SOURCE_KNOWN.has(key)) meta.push(`${key} ${scalarText(v)}`);
          }
          // The name is the writer's title, and the id behind it when
          // there is none: a source with neither is its address, which
          // the value cell is already showing.
          const name = r.title || r.id || '';
          return `<tr>
            <td class="k">${esc(name)}</td>
            <td>${r.resource ? resourceHTML(r.resource) : '<span class="provenance">URL の記載なし</span>'}
              ${meta.length ? `<div class="provenance">${esc(meta.join('、'))}</div>` : ''}
              ${r.id ? `<div class="provenance">本文での書き方: <code>[^${esc(r.id)}]</code></div>` : ''}
            </td></tr>`;
        }).join('');
        return `<table class="kv">${trs}</table>
          ${window_ ? `<p class="provenance">参照回数の集計期間: ${esc(window_)}</p>` : ''}`;
      };
      return () => cited() + linksHTML();
    },
    // Who made and confirmed it, by this instance's own ledger, and where
    // it is. A concept that was received rather than written here also
    // says who the bundle claimed made and confirmed it — under words
    // that say whose record that is, because the two disagree by design:
    // an import rules on nothing (design doc 0009 §3.2), so a document
    // asserting a human confirmed it arrives, correctly, as unverified.
    record: async () => {
      const received = receivedRows(((await frontmatter()).values || {})['x-ochakai-received']);
      return () => `
        <dl class="record" id="prov-line">
          ${recordRows(provenanceRows(entry, observed))}
          ${entry.resource ? `<dt>リソース</dt><dd>${resourceHTML(entry.resource)}</dd>` : ''}
          <dt>パス</dt><dd><span class="mono">${esc(entry.id)}</span>
            <button type="button" class="copy-btn inline" data-copy="ochakai://${esc(entry.id)}"
              data-copy-done="URI をコピーしました。"
              title="ochakai://${esc(entry.id)} をコピーします" aria-label="URI をコピー">${COPY_ICON}</button></dd>
        </dl>
        ${received.length ? `<section id="received-line">
          <h3>取り込み元の記録(未確認)</h3>
          <p class="provenance">取り込んだファイルに書かれていた記録です。ochakai での検証には含まれません。</p>
          <dl class="record">${recordRows(received)}</dl></section>` : ''}`;
    },
  };
  // What the body links to: in hand, because links come from the body's
  // markdown links (design doc 0024), so the body editor is where they
  // are changed. The words the body linked with are the link, as they are
  // in the body itself; the path beside them is what it resolves to.
  function linksHTML() {
    const links = entry.links || [];
    const rows = links.map(l => {
      const target = String(l.target || '').replace(/^ochakai:\/\//, '');
      // A target holding one of this concept's markdown files is that
      // file, not a missing concept (decision 0165).
      const file = target ? findFile('/' + target + '.md', false) : null;
      const href = file ? attURL(attAddr(file)) : target ? '#/k/' + idPath(target) : null;
      const text = l.text || target.split('/').pop() || target;
      return `<div class="card compact"><div class="head">${href ? `<a class="title" href="${href}">${esc(text)}</a>` : `<span class="title">${esc(text)}</span>`}</div>
        <div class="row-meta"><span class="row-id mono">${esc(target)}</span></div></div>`;
    }).join('');
    return `<h3 class="section-title">リンク先${links.length ? ` <span class="count">${links.length} 件</span>` : ''}</h3>
      ${rows || '<div class="empty">本文に他のナレッジへのリンクはありません。</div>'}`;
  }

  // What links at this concept — the one question its own document cannot
  // answer (design doc 0106) — goes under the text, where a reader who
  // has finished it is. The read that drew this page carries the first
  // rows; only a full page of them asks search for the whole set.
  const drawLinked = hits => {
    const sec = $('#linked-sec');
    if (sec && hits.length) {
      sec.innerHTML = `<h2 class="section-title">リンク元 <span class="count">${hits.length} 件</span></h2>` + linkedGroups(hits);
    }
  };
  drawLinked(linkedFrom);
  if (linkedFrom.length >= LINKED_ROWS) {
    api('/api/v1/search?links_to=' + encodeURIComponent(entry.id) + '&limit=100')
      .then(({ hits = [] }) => { if (body.isConnected) drawLinked(hits); })
      .catch(() => { /* the rows the read carried stay */ });
  }

  // Links to concepts that are not there, drawn as what they are. The
  // verdict is this render's, and the marking runs after every
  // render of a pane — one is redrawn from its template each time it opens,
  // which throws the classes away with the markup.
  const missing = new Set();
  function markDead() {
    for (const a of body.querySelectorAll('a[href^="#/k/"]')) {
      if (missing.has(idFromHash(a.getAttribute('href')))) {
        a.classList.add('dead');
        a.title = 'リンク先のナレッジがありません';
      }
    }
  }

  // What the frontmatter adds to a page that is already being read: the
  // units under the title, the computation's values, and each cited
  // source beside the paragraph that cites it.
  async function annotate() {
    const { values = {} } = await frontmatter();
    if (current !== 'overview' || !body.isConnected) return;
    const more = [];
    const say = (label, v) => { if (v !== undefined && v !== null && v !== '') more.push(`${label} ${scalarText(v)}`); };
    if (code !== null) say('実行環境', values.runtime);
    say('単位', values.unit);
    say('粒度', values.grain);
    if (Array.isArray(values.synonyms) && values.synonyms.length) say('別名', values.synonyms.map(scalarText).join('、'));
    $('#kind-more').textContent = more.length ? `。${more.join('。')}` : '';
    const panel = body.querySelector('.computation');
    if (panel) {
      panel.innerHTML = computationHTML(code, values, ref => {
        const at = String(ref);
        const href = resolveEntry(at);
        if (href) return `<a href="${href}">${esc(idFromHash(href))}</a>`;
        const file = findFile(at, false);
        return file ? `<a class="mono" href="${attURL(attAddr(file))}" target="_blank" rel="noopener">${esc(at)}</a>` : resourceHTML(at);
      });
    }
    for (const source of Array.isArray(values.sources) ? values.sources : []) {
      if (!cites || !source || !source.id) continue;
      const anchor = 'fn-' + scalarText(source.id).replace(/[^A-Za-z0-9_-]+/g, '-');
      const at = body.querySelector(`.prose p .fnref a[href="#${anchor}"]`)?.closest('p');
      if (!at) continue;
      const note = document.createElement('aside');
      note.className = 'note';
      note.innerHTML = noteHTML(source);
      if (at.parentElement.matches('.noted')) { at.before(note); continue; } // two sources, one paragraph
      const noted = document.createElement('div');
      noted.className = 'noted';
      at.replaceWith(noted);
      noted.append(note, at);
    }
    markDead();
  }

  const paneHead = name => (name === 'overview' ? '' : `<div class="pane-top">
      <h2 class="section-title" tabindex="-1">${PANES[name]}</h2>
      <button type="button" class="btn" data-pane="overview">本文に戻る</button></div>`);
  let current = '';
  async function showTab(name) {
    current = name;
    outline = '';
    const draw = html => { body.innerHTML = paneHead(name) + html; };
    draw(tabs[name]());
    $('#toc-slot').innerHTML = outline;
    const sheet = $('.sheet');
    sheet.classList.toggle('wide', name !== 'overview' || code !== null);
    sheet.classList.toggle('has-notes', name === 'overview' && cites);
    $('#concept-foot').hidden = name !== 'overview';
    if (name === 'overview') annotate();
    if (name === 'files') wireFiles();
    if (lazy[name]) {
      try {
        tabs[name] = await lazy[name]();
        delete lazy[name];
        if (current === name) draw(tabs[name]());
      } catch (e) {
        if (current === name) draw(`<div class="error-banner" role="alert">${esc(failed(`${PANES[name]}を読み込めませんでした`, e))}</div>`);
      }
    }
    markDead();
  }
  showTab('overview');

  // A heading named by the route: the overview renders synchronously
  // above, so the element is there to scroll to. getElementById rather
  // than a selector, because an anchor is the heading's own words and a
  // Japanese one would have to be escaped to sit in a selector.
  if (heading) document.getElementById(heading)?.scrollIntoView();

  // ¶ — the reader gets the address in the bar and on the clipboard,
  // and the view is not redrawn to give it to them. replaceState leaves
  // route._current holding the previous hash until the next navigation;
  // its only reader is the editor's unsaved-changes restore, which
  // cannot be open behind this view.
  //
  // The listener sits on the tab body rather than on the view, because
  // the view outlives every render and would collect one of these per
  // concept opened.
  body.addEventListener('click', e => {
    const a = e.target.closest && e.target.closest('a.hlink');
    if (!a) return;
    e.preventDefault();
    const href = a.getAttribute('href');
    history.replaceState(null, '', href);
    document.getElementById(parseKPath(href.replace(/^#\/k\//, '')).heading)?.scrollIntoView();
    copyText(location.href, '見出しへのリンクをコピーしました。');
  });

  // Ask about the neighbours this body names — the ones this session has
  // not already found.
  (async () => {
    const targets = new Set();
    for (const l of entry.links || []) {
      const t = String(l.target || '').replace(/^ochakai:\/\//, '');
      if (t && !findFile('/' + t + '.md', false)) targets.add(t); // a markdown file is not a neighbour
    }
    for (const a of body.querySelectorAll('a[href^="#/k/"]')) targets.add(idFromHash(a.getAttribute('href')));
    // A heading's own ¶ is a link to this concept, which is the one
    // concept on the page already known to be there.
    targets.delete(entry.id);
    const ask = [...targets].filter(t => t && !found.has(t)).slice(0, MAX_PROBES);
    if (!ask.length) return;
    // Whatever the probes did not find out about is left in neither set,
    // so a server that was briefly unreachable teaches this session
    // nothing rather than teaching it that every neighbour is fine.
    const seen = await checkTargets(ask, t => api(conceptURL(t)), 4);
    for (const t of seen.found) found.add(t);
    for (const t of seen.dead) missing.add(t);
    // The reader may have walked on while the probes were out; the view
    // holding this body is the one that asked.
    if (body.isConnected) markDead();
  })();

  // Status is a picker, not a row of transition buttons: any transition
  // the API allows is offered (provenance over authorization, design doc
  // 0002). It is the lifecycle value alone — confirming and rejecting are
  // rulings with their own buttons. Deprecating asks for the reason, which
  // is what the page then opens with; a cancelled question and a refused
  // write put the picker back.
  const statusPick = $('#act-status');
  const setStatus = async (status, note) => {
    try {
      await applyStatus(entry.id, status, note);
    } catch (e) {
      toast(failed('ステータスを変更できませんでした', e), 6000);
      statusPick.value = entry.status;
      return;
    }
    toast(status === 'deprecated' ? '非推奨にしました。' : `ステータスを ${status} に変更しました。`);
    refreshTree(); // the tree shows status badges
    viewDetail(entry.id);
  };
  const deprecate = async () => {
    const note = await askDeprecate(entry.id);
    if (note === null) statusPick.value = entry.status;
    else setStatus('deprecated', note);
  };
  statusPick.addEventListener('change', () => {
    if (statusPick.value !== 'deprecated') { setStatus(statusPick.value); return; }
    closeMenu();
    deprecate();
  });
  // The Move panel: a destination input seeded with the current path,
  // with every directory the tree has loaded (plus the root) offered as
  // a completion — pick one or edit the path directly.
  const closeMenu = () => { $('#more-menu').open = false; };
  // What people have been reading is offered to be deprecated instead: a
  // draft nobody published has nobody to tell.
  const remove = async question => {
    const note = await question(entry.id, { published: !['draft', 'deprecated'].includes(entry.status) });
    if (note === null) return;
    if (note === INSTEAD) { deprecate(); return; }
    try {
      if (note) await rejectEntry(entry.id, note);
      else await api(conceptURL(entry.id), { method: 'DELETE' });
    } catch (e) { toast(failed('削除できませんでした', e), 6000); return; }
    toast(note ? '却下し、削除しました。' : '削除しました。');
    refreshTree();
    location.hash = '#/';
  };
  let verifying = false;
  const acts = {
    verify: () => {
      closeMenu();
      if (verifying) return;
      // What the draft asks is answered before it is verified, and the
      // review page is where the questions are asked.
      if (questionsIn(docBody).questions.length) {
        review.asked = entry.id;
        location.hash = '#/review/drafts';
        return;
      }
      const shown = () => $('#more-menu') && location.hash.split('?')[0] === '#/k/' + idPath(entry.id);
      // The version this page shows, so the ruling stands on what the
      // person read and not on an edit that landed while it was open.
      verifying = true;
      recordVerify(entry, version, undefined, {
        sent: () => { if (shown()) viewDetail(entry.id, '', { pressed: true }); },
        failed: () => { verifying = false; if (shown()) viewDetail(entry.id); },
      });
    },
    reject: () => remove(askRejectNote),
    move: () => {
      $('#move-panel').hidden = false;
      $('#move-dirs').innerHTML = knownDirs().map(p => `<option value="${esc(p + lastSeg)}">`).join('');
      $('#move-to').focus();
    },
    delete: () => remove(askDelete),
    // The question starts with the concept attached, as an @ attaches one,
    // so the agent reads this one and not whatever a title finds.
    ask: () => {
      try { sessionStorage.setItem('ochakai.ask.prefill', mentionText(entry.id) + ' '); } catch { /* the box starts empty */ }
      location.hash = '#/ask';
    },
  };
  $('#move-cancel').addEventListener('click', () => { $('#move-panel').hidden = true; });
  $('#move-go').addEventListener('click', () => moveEntry(entry.id, $('#move-to').value.trim()));
  $('#move-to').addEventListener('keydown', e => {
    if (e.key === 'Enter') moveEntry(entry.id, $('#move-to').value.trim());
  });

  // The sheet and the bar name what they do in data-pane and data-do, so
  // a line drawn again (the standing line, a pane) needs no wiring again.
  const onClick = e => {
    const b = e.target.closest?.('[data-pane], [data-do], .code-more');
    if (!b) return;
    if (b.dataset.do) {
      closeMenu();
      acts[b.dataset.do]();
    } else if (b.dataset.pane) {
      closeMenu();
      showTab(b.dataset.pane);
      // A pane replaces the text under the reader, so it starts at its top
      // and the keyboard and a screen reader go there with it.
      const head = body.querySelector('.pane-top h2') || view;
      head.focus({ preventScroll: true });
      (head === view ? view : body).scrollIntoView({ block: 'start' });
    } else {
      const rest = b.parentElement.querySelector('.code-rest');
      rest.hidden = !rest.hidden;
      b.setAttribute('aria-expanded', String(!rest.hidden));
      b.textContent = rest.hidden ? b.dataset.more : '折りたたむ';
    }
  };
  $('.sheet').addEventListener('click', onClick);
  $('.place').addEventListener('click', onClick);
}
