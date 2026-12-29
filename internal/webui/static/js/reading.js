// Reading one concept: its body out of its document, the links in that
// body, and the panel that shows both beside a list. The concept's own
// page reads through the first two; the review page and the agent's page
// open the panel, so that following a row does not leave the list.

import { BASE } from './api.js';
import { esc } from './escape.js';
import { displayTitle, entryHash, idPath, parseKPath } from './format.js';
import { targetPath } from './links.js';
import { descHTML, md } from './markdown.js';

// bodyOf cuts the body from the document at the closing delimiter.
// Cutting on a delimiter is not parsing: nothing here reads a frontmatter
// value (design doc 0044 §2.3).
export function bodyOf(document_) {
  const m = String(document_ || '').match(/^---\r?\n[\s\S]*?\r?\n---\r?\n([\s\S]*)$/);
  return (m ? m[1] : String(document_ || '')).trim();
}

// The links a body draws are routes, so the ids come back out of them
// the same way the router reads them.
export const idFromHash = href => parseKPath(String(href).replace(/^#\/k\//, '')).id;

function normalize(p) {
  const out = [];
  for (const seg of p.split('/')) {
    if (!seg || seg === '.') continue;
    if (seg === '..') out.pop(); else out.push(seg);
  }
  return out.join('/');
}

// resolvers reads the references of one concept's body (design doc 0008).
// Body links are OKF bundle references: relative to the document's
// directory (the id's parent), or bundle-root when they start with "/".
export function resolvers(id, files = []) {
  const docDir = id.includes('/') ? id.slice(0, id.lastIndexOf('/')) : '';
  // A file is addressed by the path it lives at (design doc 0046 §3.3).
  // Writing one from the page puts it at the entry's canonical
  // <id>/<name>; reading one follows the path the entry reported, which is
  // where an imported file actually is.
  const canonicalPath = name => id + '/' + name;
  const attPath = path => '/api/v1/bundle/' + idPath(path);
  const attURL = path => BASE + attPath(path);
  // The address a file is drawn and fetched at, once, so the markup, the
  // preview and the frontmatter all key on the same string.
  const attAddr = a => a.path || canonicalPath(a.name);
  const absolute = path => normalize(path.startsWith('/') ? path : (docDir ? docDir + '/' : '') + path);
  // findFile is the matcher both readers of a reference share. `loose`
  // is the forgiving half — names are unique within the entry, so a
  // filename match resolves references written against a layout we do
  // not know — and it is for markdown links, which say they are
  // references. A frontmatter value says nothing of the kind, so it is
  // matched strictly: `title: recompute.py` is a title, and treating it
  // as a reference would be this page inventing one.
  //
  // Either way the reference is a URI reference (OKF SPEC §6), so it is
  // matched as the path it names — `my%20file.csv` is `my file.csv`, and
  // a #fragment is not part of the file's name (targetPath).
  const findFile = (ref, loose) => {
    const path = targetPath(ref);
    if (!path) return null;
    const p = absolute(path);
    const hit = files.find(a => p === a.path || p === canonicalPath(a.name));
    if (hit || !loose) return hit || null;
    return files.find(a => a.name === path.split('/').pop()) || null;
  };
  const resolveFile = ref => {
    const hit = findFile(ref, true);
    return hit ? attURL(attAddr(hit)) : null;
  };
  // Links to other entries, resolved the way the server derives them from
  // this same body (design doc 0024): SPEC §6's two forms, bundle-absolute
  // "/x/y.md" and relative "./y.md" against the document's directory. A
  // reference to anything else — a file, an external URL, an
  // anchor, a URI scheme — is not an entry link and stays literal text.
  // A .md path holding one of this concept's files is that file (OKF
  // SPEC §6.1, decision 0165): the server attributes it to this concept
  // because the body names it, so the link opens the file.
  const resolveEntry = ref => {
    if (/^[a-zA-Z][a-zA-Z0-9+.-]*:/.test(String(ref).trim())) return null; // a scheme: outside the bundle
    const target = targetPath(ref);
    if (!target || !target.endsWith('.md')) return null; // a file, not an entry
    if (findFile(ref, false)) return null; // a markdown file, not an entry
    const to = absolute(target.slice(0, -'.md'.length));
    return to ? '#/k/' + idPath(to) : null;
  };
  return { canonicalPath, attPath, attURL, attAddr, findFile, resolveFile, resolveEntry };
}

// readingHTML is a concept as the panel shows it: where it is, what it is
// called, `under` (the caller's own line about it), `mark` (what goes in
// the corner), the description and the whole body. Its tabs, its history
// and its other actions stay on its page, which the last line opens.
export function readingHTML(h, document_, { under = '', mark = '' } = {}) {
  const { resolveFile, resolveEntry } = resolvers(h.id, h.files);
  const body = bodyOf(document_);
  return `<header class="reading-head"><div>
      <p class="reading-path mono">${esc(h.id)}</p>
      <h2 class="reading-title">${esc(displayTitle(h))}</h2>
      ${under}
    </div>${mark}</header>
    ${h.description ? descHTML(h.description, 'lead') : ''}
    ${body ? `<div class="md">${md(body, resolveFile, resolveEntry)}</div>` : ''}
    ${!h.description && !body ? '<div class="empty">説明も本文もありません。</div>' : ''}
    <p class="reading-open"><a href="${entryHash(h)}">ナレッジを開く</a></p>`;
}

// beside says whether the panel has room next to the list, which app.css
// decides from the pane's width: where it has none, the panel is not
// displayed and a row leads to the concept's page as it always did. A
// click that asks for a new tab is the browser's either way.
export function beside(e, panel) {
  return !!panel && getComputedStyle(panel).display !== 'none'
    && !(e && (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || e.button));
}
