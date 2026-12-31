// The sidebar: the id hierarchy as folders, which is the page's primary
// navigation (design docs 0014, 0016).

import { READ_ONLY, api } from './api.js';
import { retiredHTML, setAside, treeMark } from './marks.js';
import { descendSingleRoad } from './descend.js';
import { $, LOADING } from './dom.js';
import { esc } from './escape.js';
import { dirHash, displayTitle, failed, idPath } from './format.js';

// The folder view of the ID hierarchy (design docs 0014, 0016) is the
// primary navigation: a persistent sidebar where the id's segments are
// directories, loaded one level per request; the root is the top-level
// segments. Expanded nodes survive navigation within the session and
// are restored (re-fetched) on a tree refresh.
export const browse = {
  open: new Set(), // keys: prefix
  // files are the ones at the level the tree starts at, which is not
  // always the bundle's root — see descendSingleRoad. The tree has no
  // rows for them, and the home page lists them.
  files: [],
  // ready resolves when files holds that answer: the home view renders
  // from the same boot as the tree and gets there first.
  ready: Promise.resolve(),
};

// knownDirs are the directory prefixes the tree has loaded, plus the
// root — the completions offered where a destination path is typed.
export function knownDirs() {
  const dirs = new Set(['']);
  document.querySelectorAll('#tree .node').forEach(d => dirs.add(d.dataset.prefix));
  return [...dirs].sort();
}

// refreshTree (re)loads the root level; wireNodes then reloads every
// node restored as open. Called at boot, from the ↻ button, and after
// writes that change what the tree shows (create, delete, status).
export function refreshTree() {
  const done = loadTree();
  // Every refresh republishes the answer, because a write can turn a
  // corridor into a room (or back).
  browse.ready = done.catch(() => {});
  return done;
}

async function loadTree() {
  const tree = $('#tree');
  try {
    const walked = await descendSingleRoad(
      await api('/api/v1/bundle/index.md'), '',
      p => api(`/api/v1/bundle/${idPath(p.replace(/\/$/, ''))}/index.md`));
    browse.files = walked.level.files || [];
    const body = levelHTML(walked.level, walked.prefix);
    tree.innerHTML = wholeHTML(walked.level) + walkedFromHTML(walked.prefix)
      + (body || '<div class="empty">ナレッジはありません。</div>');
    wireNodes(tree);
    // A deep link may have rendered before the tree existed (boot) or
    // before this refresh; re-reveal the current entry or directory in
    // the new tree (a trailing slash makes revealInTree expand the
    // directory itself, not just its ancestors).
    const m = location.hash.match(/^#\/(?:k|edit|log\/of)\/(.+)$/);
    const dm = location.hash.match(/^#\/(?:dir|access\/in|log\/in)\/(.+)$/);
    if (m) revealInTree(m[1].split('/').map(decodeURIComponent).join('/'));
    else if (dm) revealInTree(dm[1].split('/').map(decodeURIComponent).join('/').replace(/\/*$/, '/'));
    else markTreeSelection();
  } catch (e) {
    tree.innerHTML = `<div class="error-banner" role="alert">${esc(failed('ツリーを読み込めませんでした', e))}</div>`;
  }
}
$('#tree-refresh').addEventListener('click', refreshTree);

// wholeHTML is the first row: the whole base, with how much is in it. It
// is the root of what is drawn below it, and the way back there. A level
// cut at its limit gives no count, because a sum of part of it is wrong.
export function wholeHTML(level) {
  const n = (level.dirs || []).reduce((sum, d) => sum + d.count, 0) + (level.concepts || []).length;
  return `<a class="tree-whole" href="#/"><span class="entry-title">ナレッジ全体</span>${
    level.truncated ? '' : `<span class="count">${n}</span>`}</a>`;
}

// walkedFromHTML names the corridor the tree skipped. The tree starting
// somewhere other than the bundle's root is a thing a reader has to be
// able to see: without this line the page would be claiming an address it
// does not have.
function walkedFromHTML(prefix) {
  if (!prefix) return '';
  return `<div class="walked-from">${esc(prefix.replace(/\/$/, ''))} 以下を表示しています</div>`;
}

// A directory's row is a link to its page from the marker to the far
// edge: going there opens it, and pressed again there it closes and opens
// in place. The marker opens and closes it without going anywhere. They
// are two controls side by side rather than one inside the other, so each
// is a thing a keyboard and a screen reader can reach and name.
function nodeHTML(prefix, dir) {
  const open = browse.open.has(prefix);
  // The ＋ prefills the editor's ID with this directory — no retyping the
  // full path to create knowledge next to its neighbors.
  return `<div class="node" data-prefix="${esc(prefix)}">
    <div class="node-row">
      <button type="button" class="twist" aria-expanded="${open}" aria-label="${esc(dir.name)} を展開">${CHEVRON}</button>
      <a class="dir-name" href="${dirHash(prefix)}" draggable="${READ_ONLY ? 'false' : 'true'}"
        title="${esc(prefix)} を開きます">${esc(dir.name)}<span class="count">${dir.count}</span></a>
      <a class="node-new write-only" href="#/new/${idPath(prefix)}"
        title="${esc(prefix)} にナレッジを作成します">＋</a>
    </div>
    <div class="children" ${open ? '' : 'hidden'}>${LOADING}</div>
  </div>`;
}

const CHEVRON = '<svg viewBox="0 0 16 16" aria-hidden="true"><path d="M6 4l4 4-4 4"/></svg>';

const isOpen = d => browse.open.has(d.dataset.prefix);

function setOpen(d, on) {
  on ? browse.open.add(d.dataset.prefix) : browse.open.delete(d.dataset.prefix);
  d.querySelector(':scope > .node-row > .twist').setAttribute('aria-expanded', String(on));
  d.querySelector(':scope > .children').hidden = !on;
  if (on) loadNode(d);
}

// levelHTML renders one browse response: subdirectories, then the
// concepts at this level, the deprecated ones behind a line of their own —
// title-first with a short status hint; the id
// and full status ride in the tooltip. Concepts and directories are both draggable: dropping one
// on a directory moves it there, and a directory takes everything under
// it in one server-side transaction (references rewritten either way) — except on a read-only
// deployment, where the move would only 403 (design doc 0040 §2.3). A
// level is rendered from a browse response, so READ_ONLY is known by
// the time this runs; the drag handlers check it again at drag time.
export function levelHTML(res, prefix) {
  const dirs = (res.dirs || []).map(dir => nodeHTML(prefix + dir.name + '/', dir)).join('');
  const { current, retired } = setAside(res.concepts);
  const rows = list => list.map(e => `
    <a class="tree-entry${e.status === 'deprecated' ? ' deprecated' : ''}" data-id="${esc(e.id)}" href="#/k/${idPath(e.id)}" draggable="${READ_ONLY ? 'false' : 'true'}"
       title="${esc(e.id)}(${esc(e.status)})">
      <span class="entry-title">${esc(displayTitle(e))}</span>
      ${treeMark(e)}
    </a>`).join('');
  return dirs + rows(current) + retiredHTML(retired, rows(retired), `<span class="twist">${CHEVRON}</span>`);
}

// wireNodes attaches lazy loading to every not-yet-wired node under
// root, and immediately loads the ones restored as open.
export function wireNodes(root) {
  root.querySelectorAll('.node:not([data-wired])').forEach(d => {
    d.dataset.wired = '1';
    d.querySelector('.twist').addEventListener('click', () => setOpen(d, !isOpen(d)));
    d.querySelector('.dir-name').addEventListener('click', e => {
      if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return; // a tab or a window of its own
      if (location.hash.replace(/\/$/, '') !== e.currentTarget.hash.replace(/\/$/, '')) return;
      e.preventDefault();
      // The second press of a double click opened nothing by itself, and
      // must not close what the first one opened.
      if (e.detail < 2) setOpen(d, !isOpen(d));
    });
    if (isOpen(d)) loadNode(d);
  });
}

// loadNode fetches a node's children once; the in-flight promise is
// kept on the element so revealInTree can await a load it didn't start.
// A failed load clears both, so reopening (or revealing) retries.
export function loadNode(d) {
  if (d._load) return d._load;
  d._load = (async () => {
    const box = d.querySelector(':scope > .children');
    const prefix = d.dataset.prefix;
    try {
      const res = await api(`/api/v1/bundle/${idPath(prefix)}/index.md`);
      const body = levelHTML(res, prefix);
      const note = res.truncated
        ? `<div class="truncation-note">先頭の 1000 件を表示しています。</div>` : '';
      box.innerHTML = (body + note) || '<div class="empty">ナレッジはありません。</div>';
      wireNodes(box);
      markTreeSelection();
    } catch (e) {
      d._load = null; // reopen retries
      box.innerHTML = `<div class="error-banner" role="alert">${esc(failed('ディレクトリを読み込めませんでした', e))}</div>`;
    }
  })();
  return d._load;
}

// revealInTree expands the tree along an entry's ancestor directories
// (loading each level as needed) so the current entry is visible and
// highlighted — the tree always shows where in the hierarchy you are.
export async function revealInTree(id) {
  const segs = String(id).split('/');
  let prefix = '';
  for (let i = 0; i < segs.length - 1; i++) {
    prefix += segs[i] + '/';
    const p = prefix;
    const d = [...document.querySelectorAll('#tree .node')].find(n => n.dataset.prefix === p);
    if (!d) return; // parent level not present (yet) — nothing to reveal
    if (!isOpen(d)) setOpen(d, true);
    await loadNode(d);
  }
  markTreeSelection();
}

// markTreeSelection highlights the tree row for the route currently
// shown — an entry (detail, editor or history) or a directory's page —
// if that part of the tree is loaded.
export function markTreeSelection() {
  const m = location.hash.match(/^#\/(?:k|edit|log\/of)\/(.+)$/);
  const id = m ? m[1].split('/').map(decodeURIComponent).join('/') : null;
  let active = null;
  document.querySelectorAll('#tree .tree-entry').forEach(a => {
    const on = a.dataset.id === id;
    a.classList.toggle('active', on);
    if (on) active = a;
  });
  const retired = active?.closest('.retired');
  if (retired) retired.open = true;
  const dm = location.hash.match(/^#\/(?:dir|access\/in|log\/in)\/(.+)$/);
  const dirPrefix = dm ? dm[1].split('/').map(decodeURIComponent).join('/').replace(/\/*$/, '/') : null;
  document.querySelectorAll('#tree .node').forEach(d => {
    const on = d.dataset.prefix === dirPrefix;
    const row = d.querySelector(':scope > .node-row');
    row.classList.toggle('active', on);
    if (on) active = row;
  });
  const whole = document.querySelector('#tree .tree-whole');
  if (whole) {
    const on = ['', '#/', '#/dir/', '#/log', '#/access'].includes(location.hash);
    whole.classList.toggle('active', on);
    if (on) active = whole;
  }
  document.querySelectorAll('#tree [aria-current]').forEach(a => a.removeAttribute('aria-current'));
  (active?.matches('a') ? active : active?.querySelector('.dir-name'))?.setAttribute('aria-current', 'page');
  active?.scrollIntoView({ block: 'nearest' });
}

// An open ⋯ menu closes on any click outside it, and on Escape.
document.addEventListener('click', e => {
  document.querySelectorAll('details.menu[open]').forEach(m => { if (!m.contains(e.target)) m.open = false; });
});
document.addEventListener('keydown', e => {
  if (e.key === 'Escape') document.querySelectorAll('details.menu[open]').forEach(m => { m.open = false; });
});
