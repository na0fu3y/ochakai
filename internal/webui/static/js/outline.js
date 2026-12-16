// The outline of a rendered body: ids on the headings the renderer drew,
// and the table of contents built from them. Documentation services show
// long pages this way — the shape first, the prose under it — and a
// knowledge base whose bodies are runbooks and metric definitions reads
// the same way.
//
// It reads the renderer's own output rather than the markdown, because
// the renderer already decided what is a heading and what is a `#` in a
// code fence; deciding twice is how the two drift. The shape it matches
// is exactly what md() emits — `<hN>` with no attributes — so nothing a
// writer typed can match it: a `<h2>` in their prose arrives escaped.

import { esc } from './escape.js';
import { headingHash } from './format.js';

// The entities esc() writes, undone for the anchor only: a heading
// "A & B" should anchor as A-B, not A-amp-B. The visible text keeps the
// escaped form, because it is already HTML.
const unescape = s => s
  .replace(/&lt;/g, '<').replace(/&gt;/g, '>')
  .replace(/&quot;/g, '"').replace(/&#39;/g, "'")
  .replace(/&amp;/g, '&');

// An anchor a reader can see in the URL: the heading's own words, with
// whitespace as hyphens and markup punctuation dropped. Japanese stays
// itself — an id may hold any character but spaces, and 「検証の順番」
// is a better anchor than a transliteration nobody typed.
export function headingAnchor(text) {
  return unescape(text)
    .trim()
    .replace(/\s+/g, '-')
    .replace(/[<>&"'#%?]/g, '')
    .toLowerCase();
}

// headingAnchors gives every heading in a rendered body an id and
// returns the outline beside the marked-up html. Ids are deduplicated
// the way filenames are (-2, -3, …), so two sections with one name stay
// two anchors; an empty heading gets no id and stays out of the outline.
export function headingAnchors(html) {
  const taken = new Map();
  const headings = [];
  const out = String(html ?? '').replace(/<h([1-6])>([\s\S]*?)<\/h\1>/g, (m, level, inner) => {
    const text = inner.replace(/<[^>]*>/g, '').trim();
    const base = headingAnchor(text);
    if (!base) return m;
    const n = (taken.get(base) || 0) + 1;
    taken.set(base, n);
    const id = n === 1 ? base : `${base}-${n}`;
    headings.push({ level: Number(level), text, id });
    return `<h${level} id="${esc(id)}">${inner}</h${level}>`;
  });
  return { html: out, headings };
}

// permalinks gives each heading a link to itself — the ¶ every
// documentation service puts in the margin, so that "the part about
// re-verification" can be sent as an address rather than described.
//
// It runs on the html headingAnchors returned, matching the same shape
// that function wrote, and leaves a heading without an id alone: an
// empty heading anchors nowhere, and a heading in a code fence arrived
// escaped and was never an <hN> to begin with.
export function permalinks(html, id) {
  return String(html ?? '').replace(/<h([1-6]) id="([^"]*)">([\s\S]*?)<\/h\1>/g,
    (m, level, anchor, inner) =>
      `<h${level} id="${anchor}">${inner}` +
      `<a class="hlink" href="${esc(headingHash(id, anchor))}" title="この見出しへのリンクをコピーします" aria-label="この見出しへのリンク">¶</a>` +
      `</h${level}>`);
}

// How many headings make an outline worth its height: below this a
// reader sees the whole shape by scrolling once, and the box would only
// push the prose down.
export const TOC_MIN = 3;

// tocHTML draws the outline as a disclosure above the body — h1 to h3,
// because past that a document is showing structure to the section it is
// in, not to the page. Nothing to draw returns nothing: the box is for
// documents long enough to need a map.
export function tocHTML(headings) {
  const items = (headings || []).filter(h => h.level <= 3);
  if (items.length < TOC_MIN) return '';
  const top = Math.min(...items.map(h => h.level));
  return '<details class="toc" open><summary>目次</summary><ol>'
    + items.map(h => `<li class="lv${h.level - top}"><a href="#${esc(h.id)}">${h.text}</a></li>`).join('')
    + '</ol></details>';
}

// Which section the reader is in, marked in the outline as they scroll:
// the last heading whose top has passed under the top bar. Where the
// outline sits beside the body (a wide screen) it is how a reader keeps
// their place in a long document; where it sits above, it has scrolled
// away and marking it costs nothing. Returns the observer, so the caller
// can stop it when the body is redrawn.
export function spyOutline(root) {
  const links = [...root.querySelectorAll('.toc a[href^="#"]')];
  if (!links.length || typeof IntersectionObserver === 'undefined') return null;
  const byId = new Map(links.map(a => [decodeURIComponent(a.getAttribute('href').slice(1)), a]));
  const heads = [...byId.keys()].map(id => document.getElementById(id)).filter(Boolean);
  const mark = () => {
    // 5rem: under the sticky top bar, where a heading has just been read past.
    const line = parseFloat(getComputedStyle(document.documentElement).fontSize) * 5;
    let current = null;
    for (const h of heads) if (h.getBoundingClientRect().top <= line) current = h;
    for (const a of links) a.removeAttribute('aria-current');
    if (current) byId.get(current.id)?.setAttribute('aria-current', 'location');
  };
  const obs = new IntersectionObserver(mark, { rootMargin: '0px 0px -60% 0px' });
  heads.forEach(h => obs.observe(h));
  mark();
  return obs;
}
