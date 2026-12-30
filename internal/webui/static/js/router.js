// Which view the hash means. It imports every view, so nothing else
// should import it — the one exception is the editor, which re-routes
// after a save, and does it from inside a handler long after both
// modules have finished evaluating.

import { askConfirm } from './dialog.js';
import { $, view } from './dom.js';
import { parseKPath } from './format.js';
import { markTreeSelection } from './tree.js';
import { viewAccess } from './views/access.js';
import { viewAsk } from './views/ask.js';
import { viewDetail } from './views/detail.js';
import { viewDir, viewHome } from './views/dir.js';
import { viewEditor } from './views/editor.js';
import { explore, viewExplore } from './views/explore.js';
import { viewConceptLog } from './views/history.js';
import { viewReview } from './views/review.js';
import { viewSeed } from './views/seed.js';

// Set by a page while it holds unsaved changes (the editor, the access
// rules): route() asks before
// discarding them on hash navigation, beforeunload warns on real navigation.
// It is set through setUnsaved because another module cannot assign an
// imported binding. Until this setter nothing ever set it, so leaving the
// editor by a link in the page discarded the edit without a word.
let unsaved = null; // () => boolean
export function setUnsaved(fn) { unsaved = fn; }
window.addEventListener('beforeunload', e => { if (unsaved && unsaved()) e.preventDefault(); });

// The review queues the search view draws.
const FEEDS = ['reported-wrong', 'verification-age', 'stale', 'edited'];

export function route() {
  // Every route this page has begins "#/". A hash that does not is an
  // anchor within the document being shown — a footnote marker jumping
  // to the foot of a body, and back — so it is the browser's to handle
  // and not a navigation at all. Without this the reader who clicked a
  // footnote landed on the home page, which is worse than the marker
  // not being a link.
  const hash = location.hash;
  if (hash && !hash.startsWith('#/')) {
    // Except at boot: an anchor is all the URL holds then — the route it
    // jumped within is gone — and returning without rendering left the
    // whole page blank. The home page is the honest answer to an address
    // that names a place inside a document it does not name.
    if (!route._rendered) {
      route._rendered = true;
      viewHome();
    }
    return;
  }
  if (unsaved && unsaved()) {
    // The hash has already moved, and the answer comes back later: put
    // the URL back now (replaceState does not re-fire hashchange), and go
    // where the reader was going only if they say to discard. The answer
    // used to be confirm(), which an embedded browser answers "no"
    // without showing anything — leaving the editor then did nothing, and
    // there was no way out short of saving.
    const target = hash || '#/';
    history.replaceState(null, '', route._current || '#/');
    askConfirm('変更を破棄しますか？', '保存していない変更は失われます。', '破棄して移動')
      .then(discard => {
        if (!discard) return;
        unsaved = null;
        location.hash = target; // hashchange routes it, with nothing left to ask
      });
    return;
  }
  unsaved = null;
  route._current = hash || '#/';
  const [head, ...rest] = hash.replace(/^#\/?/, '').split('/');
  document.querySelectorAll('#topnav a').forEach(a => {
    a.classList.remove('active');
    a.removeAttribute('aria-current');
  });
  // aria-current beside the class: the colour says "you are here" to a
  // reader who can see it, and nothing said it to one who cannot.
  const mark = (r, current = 'page') => {
    const a = document.querySelector(`#topnav a[data-route="${r}"]`);
    if (a) { a.classList.add('active'); a.setAttribute('aria-current', current); }
  };
  // Everything that is not one of the others is under ナレッジ: a concept,
  // a directory, the editor, a search. "true" rather than "page" there,
  // since the link leads to the home page and not to this one.
  const elsewhere = ['review', 'ask'].includes(head) || (head === 'access' && rest[0] !== 'in')
    || (head === 'search' && FEEDS.includes(rest[0]));
  if (!elsewhere) mark('home', head ? 'true' : 'page');
  if (head === 'k' && rest.length >= 1) {
    // A concept, and optionally one heading inside it: the route is
    // split before anything is decoded, because the separator is the
    // route's and an encoded one inside a segment is the writer's.
    const { id, heading } = parseKPath(rest.join('/'));
    viewDetail(id, heading);
  } else if (head === 'dir') {
    // A directory's index page — the web rendering of the index.md the
    // OKF export generates at every level. #/dir/ (the root) shows the
    // same listing the home page carries.
    viewDir(rest.map(decodeURIComponent).join('/'));
  } else if (head === 'edit' && rest.length >= 1) {
    viewEditor(rest.map(decodeURIComponent).join('/'));
  } else if (head === 'restore' && rest.length >= 2) {
    // The editor, opened on a past revision's document. The number comes
    // first because the id is the part that can hold slashes.
    viewEditor(rest.slice(1).map(decodeURIComponent).join('/'), '', Number(rest[0]));
  } else if (head === 'new') {
    // New entry lives in the sidebar's “＋” (global and per-directory)
    // and the search view, not a top-level tab — creating knowledge is
    // part of exploring it. #/new/<prefix>/ prefills the ID with the
    // directory the ＋ was clicked on.
    viewEditor(null, rest.map(decodeURIComponent).join('/'));
  } else if (head === 'browse') {
    // Legacy route from when the tree was a tab; it is the sidebar now.
    location.replace('#/');
    return;
  } else if (head === 'review') {
    mark('review');
    viewReview();
  } else if (head === 'ask') {
    mark('ask');
    viewAsk();
  } else if (head === 'seed') {
    // Seeding from BigQuery (design doc 0148). No tab: it is the first
    // thirty minutes of a base, reached from the home page.
    viewSeed();
  } else if (head === 'log') {
    // #/log is the whole base's history, #/log/in/<directory> that
    // directory's, and #/log/of/<id> the same one narrowed to a concept.
    const at = rest.slice(1).map(decodeURIComponent).join('/').replace(/^\/+|\/+$/g, '');
    if (rest[0] === 'of' && at) viewConceptLog(at);
    else viewDir(rest[0] === 'in' ? at : '', 'log');
  } else if (head === 'access') {
    // Reachable by typing it even where the tab is hidden, which is what
    // a route is: the view says who may read the policy, and the server
    // says it again on every call.
    // #/access/in/<directory> is that directory's own page, open on its
    // アクセス tab: the rules on a directory are kept where it is read.
    const dir = rest[0] === 'in' ? rest.slice(1).map(decodeURIComponent).join('/').replace(/^\/+|\/+$/g, '') : '';
    if (dir) {
      viewDir(dir, 'access');
    } else {
      mark('access');
      viewAccess(rest[0]);
    }
  } else if (head === 'search') {
    // A feed is a review queue drawn by the search view: the レビュー
    // badge counts it and the review page's strip links to it, so the
    // tab that stays lit is レビュー, not ナレッジ.
    if (FEEDS.includes(rest[0])) mark('review');
    // #/search/reported-wrong and #/search/verification-age open a feed
    // directly. Both are entrances to the review loop, and the filter bar
    // was the only way in — a queue nobody can find stops being read as
    // surely as one nobody can empty (design doc 0025 §6).
    if (FEEDS.includes(rest[0])) {
      explore.failedFeed = rest[0] === 'reported-wrong';
      explore.ageFeed = rest[0] === 'verification-age';
      explore.expiredFeed = rest[0] === 'stale';
      explore.editedFeed = rest[0] === 'edited';
      explore.source = '';
    } else if (rest[0] === 'in') {
      // Search scoped to a directory — where the tree's "Search here"
      // lands. A route rather than a click handler so it is a real link:
      // openable in a new tab, and shareable as "search our team's space"
      // (design doc 0041 §2.8). The scope is a filter, so it leaves the
      // query and the other filters alone.
      explore.prefix = rest.slice(1).map(decodeURIComponent).join('/').replace(/^\/+|\/+$/g, '');
    } else if (rest[0] === 'cites') {
      // The reverse lookup: which entries cite one resource. The resource
      // is a URI, so it travels as one encoded segment.
      explore.source = decodeURIComponent(rest.slice(1).join('/'));
      explore.q = '';
      explore.failedFeed = explore.ageFeed = explore.expiredFeed = explore.editedFeed = false;
    } else if (rest[0] === 'tag') {
      // Everything one tag is on: where a tag on a concept's page leads.
      explore.tag = rest.slice(1).map(decodeURIComponent).join('/');
      explore.q = explore.source = '';
      explore.failedFeed = explore.ageFeed = explore.expiredFeed = explore.editedFeed = false;
    } else if (rest.length === 0) {
      // Plain #/search is the search: the home page's menu and every feed's
      // 検索に戻る land here, and leave whichever feed was open.
      explore.source = '';
      explore.failedFeed = explore.ageFeed = explore.expiredFeed = explore.editedFeed = false;
    }
    viewExplore();
  } else {
    viewHome();
  }
  markTreeSelection();
  // On a narrow screen the sidebar is a disclosure that sits above the
  // view in the document. Left open across a navigation, it kept the new
  // content a screenful below the tap that asked for it — so a tap on a
  // tree entry looked like it did nothing. Navigating is the moment the
  // tree has served its purpose; close it, like a drawer.
  if (matchMedia('(max-width: 52.49em)').matches) $('#side-details').open = false;
  // A navigation replaced the main region in place. Focus follows it, so
  // the next Tab continues inside the new view and a screen reader reads
  // it out — but not on the first render, where the browser has just
  // loaded the document and moving focus would fight it.
  if (route._rendered) view.focus({ preventScroll: true });
  route._rendered = true;
}
window.addEventListener('hashchange', route);

// Result cards navigate on a click anywhere in them, not just the title.
// A click on a control (link, button, form field) keeps its own behavior,
// a click that selected text (copying the SQL or the ochakai:// URI) is
// not a navigation, and the title stays a real link for keyboard tabbing
// and open-in-new-tab.
view.addEventListener('click', e => {
  const card = e.target.closest('.card[data-href]');
  if (!card || e.target.closest('a, button, input, textarea, select, label, summary')) return;
  if (getSelection().toString()) return;
  location.hash = card.dataset.href;
});
