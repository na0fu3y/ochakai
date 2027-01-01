// A concept's body as it reads, written back to the markdown it came from.
// Only the block that was edited is written again, and in it only what
// changed, so that an edit's diff is the edit. What a button or a key does
// is writing.js's.

import { webTarget } from './links.js';
import { md } from './markdown.js';

const FENCE = /^```/;
const ITEM = /^([ \t]*)([-*]|\d+\.)\s+(.*)/;
const HEADING = /^(#{1,6})\s+(.*)/;
const NOTE = /^\[\^([^\]\s]+)\]:\s*/;
const DIVIDER = /^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)+\|?\s*$/;
const ATOM = 'data-md';
// A caret after code or a link at the end of a line has to have somewhere to
// be that is not in it. What is written and what is copied leave this out.
export const AFTER = '\u200b';

// blocksOf cuts a text where the renderer starts a new element. Each block
// is its own lines, and `gap` is what stands between it and the next, so
// the pieces put end to end are the text.
export function blocksOf(text) {
  const lines = text.split('\n');
  const table = i => lines[i].includes('|') && i + 1 < lines.length && DIVIDER.test(lines[i + 1]);
  const quote = i => /^>/.test(lines[i]);
  const none = i => !lines[i].trim() || /^>\s*$/.test(lines[i]);
  const starts = i => none(i) || FENCE.test(lines[i]) || HEADING.test(lines[i]) || NOTE.test(lines[i]) || quote(i) || table(i);
  const blocks = [];
  let head = '', i = 0, from = 0;
  const upTo = n => lines.slice(0, n).join('\n').length + (n && n < lines.length ? 1 : 0);
  while (i < lines.length) {
    if (none(i)) { i++; continue; }
    const first = i;
    if (FENCE.test(lines[i])) {
      for (i++; i < lines.length && !FENCE.test(lines[i]); i++);
      i = Math.min(i + 1, lines.length);
    } else if (table(i)) {
      for (i += 2; i < lines.length && lines[i].includes('|') && lines[i].trim(); i++);
    } else if (HEADING.test(lines[i]) || NOTE.test(lines[i])) i++;
    else if (quote(i)) for (i++; i < lines.length && quote(i) && !none(i); i++);
    else if (ITEM.test(lines[i])) for (i++; i < lines.length && !starts(i); i++);
    else for (i++; i < lines.length && !starts(i) && !ITEM.test(lines[i]); i++);
    const at = upTo(first), src = lines.slice(first, i).join('\n');
    if (blocks.length) blocks.at(-1).gap = text.slice(from, at);
    else head = text.slice(0, at);
    blocks.push({ src, gap: '' });
    from = at + src.length;
  }
  if (blocks.length) blocks.at(-1).gap = text.slice(from);
  else head = text;
  return { head, blocks };
}

// drawn is a block as elements. What the renderer resolves or drops is kept
// on them: where a link goes as it is written, a fence's language.
export function drawn(src, notes = new Map(), resolveFile = () => null) {
  const box = document.createElement('template');
  const note = NOTE.exec(src);
  box.innerHTML = note ? `<p>${md(src.slice(note[0].length), r => r, r => r).replace(/^<p>|<\/p>$/g, '')}</p>` : md(src, r => r, r => r);
  const root = box.content;
  const label = id => notes.get(id) ?? id;
  const atom = (tag, source, text) => {
    const el = document.createElement(tag);
    el.setAttribute(ATOM, source);
    el.contentEditable = 'false';
    el.textContent = text;
    return el;
  };
  for (const a of root.querySelectorAll('a')) {
    a.setAttribute('data-to', a.getAttribute('href'));
    a.title = a.getAttribute('href');
    for (const name of ['href', 'target', 'rel']) a.removeAttribute(name);
  }
  for (const img of root.querySelectorAll('img')) {
    const ref = img.getAttribute('src');
    img.setAttribute(ATOM, `![${img.alt}](${ref})`);
    img.contentEditable = 'false';
    const url = resolveFile(ref);
    if (url) img.src = url; else img.removeAttribute('src');
  }
  const walk = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  const texts = [];
  while (walk.nextNode()) if (!walk.currentNode.parentElement?.closest('code')) texts.push(walk.currentNode);
  for (const t of texts) {
    const parts = t.data.split(/(\[\^[^\]\s]+\])/);
    if (parts.length < 2) continue;
    t.replaceWith(...parts.filter(Boolean).map(p => {
      const id = /^\[\^([^\]\s]+)\]$/.exec(p)?.[1];
      return id && notes.has(id) ? atom('sup', p, label(id)) : p;
    }));
  }
  if (note) root.firstChild.prepend(atom('sup', `[^${note[1]}]:`, label(note[1])), ' ');
  const pre = root.querySelector('pre');
  if (pre) {
    const info = src.split('\n')[0].slice(3);
    if (info) pre.setAttribute('data-info', info);
    const code = pre.firstChild;
    // An empty last line is only seen with a line after it.
    code.textContent = code.textContent.replace(/\n$/, '').replace(/\n$/, '\n\n');
  }
  const list = root.firstElementChild?.matches('ol, ul') ? root.firstElementChild : null;
  const mark = list && ITEM.exec(src.split('\n')[0])[2];
  if (mark && mark !== '-' && mark !== '1.') list.setAttribute('data-mark', mark);
  for (const cell of root.querySelectorAll('p, li, td, th, code')) if (!cell.childNodes.length) cell.append(document.createElement('br'));
  for (const el of root.querySelectorAll('code, a')) if (el.parentElement?.tagName !== 'PRE' && !el.nextSibling) el.after(AFTER);
  return root;
}

const BLOCK = /^(P|DIV|H[1-6]|UL|OL|BLOCKQUOTE|PRE|TABLE)$/;

// A mark goes around words, not the spaces at their ends, and not twice.
function marked(mark, s) {
  const m = /^(\s*)([^]*?)(\s*)$/.exec(s);
  return m[2] ? m[1] + mark + m[2] + mark + m[3] : s;
}

function inline(node, on = '') {
  let out = '';
  for (const n of node.childNodes) {
    if (n.nodeType === 3) { out += n.data.replace(/\u200b/g, '').replace(/\u00a0/g, ' ').replace(/[\n\t]+/g, ' '); continue; }
    if (n.nodeType !== 1) continue;
    if (n.hasAttribute(ATOM)) { out += n.getAttribute(ATOM); continue; }
    const tag = n.tagName;
    if (tag === 'BR') out += n.nextSibling ? '\n' : '';
    else if (tag === 'CODE') { const c = n.textContent.replace(/\u00a0/g, ' ').replace(/`/g, ''); out += c && '`' + c + '`'; }
    else if (/^(B|STRONG)$/.test(tag) && !on.includes('b')) out += marked('**', inline(n, on + 'b'));
    else if (/^(I|EM)$/.test(tag) && !on.includes('i')) out += marked('*', inline(n, on + 'i'));
    else if (tag === 'A' && n.dataset.to && !on.includes('a')) { const t = inline(n, on + 'a'); out += t.trim() && `[${t}](${n.dataset.to})`; }
    else if (BLOCK.test(tag)) out += (out && '\n') + inline(n, on);
    else out += inline(n, on);
  }
  return out.replace(/(\S)\*\*\*\*(?=\S)/g, '$1');
}

const line = el => inline(el).replace(/\s*\n\s*/g, ' ').trim();
const plain = el => {
  let out = '';
  for (const n of el.childNodes) {
    if (n.nodeType === 3) out += n.data;
    else if (n.tagName === 'BR') out += n.nextSibling || !out ? '\n' : '';
    else out += (/^(DIV|P)$/.test(n.tagName) && out && !out.endsWith('\n') ? '\n' : '') + plain(n);
  }
  return out;
};

function list(el, indent = '') {
  const out = [];
  const first = el.dataset.mark || (el.tagName === 'OL' ? '1.' : '-');
  let n = parseInt(first, 10);
  let pad = '  ';
  for (const li of el.children) {
    // A browser also leaves a nested list beside the item it is under.
    if (/^(UL|OL)$/.test(li.tagName)) { out.push(...list(li, indent + pad)); continue; }
    const mark = el.tagName === 'OL' ? `${Number.isNaN(n) ? 1 : n++}.` : /^[-*]$/.test(first) ? first : '-';
    pad = ' '.repeat(mark.length + 1);
    const own = li.cloneNode(true);
    for (const nested of own.querySelectorAll('ul, ol')) nested.remove();
    out.push(`${indent}${mark} ${line(own)}`.trimEnd() + (line(own) ? '' : ' '));
    for (const nested of li.children) if (/^(UL|OL)$/.test(nested.tagName)) out.push(...list(nested, indent + pad));
  }
  return out;
}

function table(el) {
  const rows = [...el.rows].map(r => [...r.cells]);
  const cell = c => line(c).replace(/[\\|]/g, '\\$&');
  const row = cells => `|${cells.map(c => ` ${cell(c)} `).join('|')}|`;
  const rule = c => ({ 'al-left': ':---', 'al-right': '---:', 'al-center': ':---:' })[c.className] || '---';
  return [row(rows[0]), `|${rows[0].map(rule).join('|')}|`, ...rows.slice(1).map(row)].join('\n');
}

// written is the markdown of one element, in the one way this writes it.
export function written(el) {
  const tag = el.tagName;
  if (/^H[1-6]$/.test(tag)) { const t = line(el); return t && '#'.repeat(Number(tag[1])) + ' ' + t; }
  if (tag === 'UL' || tag === 'OL') return list(el).join('\n');
  if (tag === 'BLOCKQUOTE') return many(el).split('\n').map(l => `> ${l}`.trimEnd()).join('\n');
  if (tag === 'PRE') return '```' + (el.dataset.info || '') + '\n' + plain(el).replace(/\n$/, '') + '\n```';
  if (tag === 'TABLE') return table(el);
  if ([...el.children].some(c => BLOCK.test(c.tagName))) return many(el);
  return line(el);
}

// many is written for what holds blocks, and words loose among them.
function many(el) {
  const out = [];
  let loose = null;
  for (const n of el.childNodes) {
    if (n.nodeType === 1 && BLOCK.test(n.tagName)) { loose = null; out.push(written(n)); continue; }
    if (n.nodeType === 1 && [...n.querySelectorAll('*')].some(c => BLOCK.test(c.tagName))) { loose = null; out.push(many(n)); continue; }
    if (!loose) { loose = document.createElement('p'); out.push(loose); }
    loose.append(n.cloneNode(true));
  }
  return out.map(x => (typeof x === 'string' ? x : line(x))).filter(Boolean).join('\n\n');
}

const writtenAll = root => [...root.childNodes].filter(n => n.nodeType === 1).map(written).join('\n\n');

// carried makes the change from `was` to `now` in the source itself, so
// that what its writer wrapped, indented or lined up stays. Null where the
// source is written in a way that cannot be followed.
export function carried(src, was, now) {
  const at = [];
  let i = 0;
  for (let j = 0; j < was.length;) {
    if (src[i] === was[j] || (i < src.length && /\s/.test(src[i]) && /\s/.test(was[j]))) at[j++] = i++;
    else if (i < src.length && /\s/.test(src[i])) i++;
    else if (/\s/.test(was[j])) at[j++] = i;
    else return null;
  }
  if (src.slice(i).trim()) return null;
  at.push(i);
  let a = 0, b = 0;
  while (a < was.length && a < now.length && was[a] === now[a]) a++;
  while (b < was.length - a && b < now.length - a && was.at(-1 - b) === now.at(-1 - b)) b++;
  // Words put in go right after the character before them; words replaced
  // leave the space before them as it was.
  const from = a && a === was.length - b ? at[a - 1] + 1 : at[a];
  const to = Math.max(from, a === was.length - b ? from : at[was.length - b - 1] + 1);
  return (src.slice(0, from) + now.slice(a, now.length - b) + src.slice(to)).replace(/^\n+|\n+$/g, '');
}

const same = (a, b) => md(a, r => r, r => r) === md(b, r => r, r => r);
const look = el => { const c = el.cloneNode(true); c.normalize?.(); return c.outerHTML; };

// shape is what an element looks like, however the browser came to it: each
// character, and the marks and blocks it is in.
const MARK = { B: 'STRONG', I: 'EM' };
function shape(el) {
  const out = [];
  (function go(n, on) {
    for (const c of n.childNodes) {
      if (c.nodeType === 3) { for (const ch of c.data.replace(/[\s\u200b]/g, '')) out.push(ch + on); continue; }
      if (c.nodeType !== 1) continue;
      if (c.hasAttribute(ATOM)) { out.push(c.getAttribute(ATOM) + on); continue; }
      const t = MARK[c.tagName] || c.tagName;
      const mark = /^(STRONG|EM|CODE|A)$/.test(t);
      if (mark && !c.textContent.replace(/[\s\u200b]/g, '') && !c.querySelector('[data-md]')) { out.push(t); continue; }
      go(c, mark ? [...new Set([...on.split(' '), t])].sort().join(' ') : BLOCK.test(t) && t !== 'DIV' ? `${on}/${t}` : on);
    }
  })({ childNodes: [el] }, '');
  // A paragraph alone in an item or a cell is the item.
  return out.join('\n').replace(/\/(UL|OL)\/P/g, '/$1');
}

export const empty = () => { const p = document.createElement('p'); p.append(document.createElement('br')); return p; };

const loose = n => (n.nodeType === 3 && n.data.trim()) || (n.nodeType === 1 && !BLOCK.test(n.tagName) && !(n.hasAttribute(ATOM) && n.tagName === 'PRE') && n.tagName !== 'BR');

// gathered puts words a browser left outside any block into a paragraph.
function gathered(root) {
  let p = null;
  for (const n of [...root.childNodes]) {
    if (n.nodeType === 1 && BLOCK.test(n.tagName)) { p = null; continue; }
    if (!loose(n) && !p) { if (n.nodeName === 'BR' || n.nodeType === 3) n.remove(); continue; }
    if (!p) { p = document.createElement('p'); n.before(p); }
    p.append(n);
    if (n.nodeName === 'BR') p = null;
  }
}

// seat and sit keep the caret on its character while elements are changed.
// It is counted from the end: marks typed before it go when they are drawn.
const ink = s => s.replace(/[\s\u200b]/g, '').length;
const inkAfter = (root, node, at) => {
  const r = document.createRange();
  // Safari keeps a place in what has been replaced, past its end.
  r.setStart(node, Math.min(at, node.nodeType === 3 ? node.length : node.childNodes.length));
  r.setEnd(root, root.childNodes.length);
  return ink(r.toString());
};
function seat(root) {
  const s = getSelection();
  if (!s.rangeCount || !root.contains(s.anchorNode) || !root.contains(s.focusNode)) return null;
  return [inkAfter(root, s.anchorNode, s.anchorOffset), inkAfter(root, s.focusNode, s.focusOffset)];
}
function sit(root, at) {
  const find = count => {
    const w = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
    let n = 0, last = [root, 0];
    while (w.nextNode()) for (let i = 0; i < w.currentNode.length; i++) {
      if (/[\s\u200b]/.test(w.currentNode.data[i])) continue;
      if (!count) return [w.currentNode, i];
      n++; last = [w.currentNode, i + 1];
      if (n === count) return last;
    }
    return last;
  };
  const all = ink(root.textContent);
  getSelection().setBaseAndExtent(...find(Math.max(all - at[0], 0)), ...find(Math.max(all - at[1], 0)));
}

// still does something to the elements and leaves the caret where it was:
// in the same text, or on the same character if that text was replaced.
function still(root, act) {
  const s = getSelection(), on = seat(root);
  const was = on && [s.anchorNode, s.anchorOffset, s.focusNode, s.focusOffset];
  act();
  if (!on) return;
  if (was[0] !== root && was[2] !== root && root.contains(was[0]) && root.contains(was[2])) s.setBaseAndExtent(...was);
  else sit(root, on);
}

// What a browser leaves of the styles of two blocks it joined, and what
// came in by being dropped here.
const STYLED = 'span, font, [style]';
const FOREIGN = ':not(p, div, h1, h2, h3, h4, h5, h6, ul, ol, li, blockquote, pre, table, thead, tbody, tr, th, td, b, strong, i, em, code, a, br, [data-md])';
function plainly(root) {
  for (const el of root.querySelectorAll(STYLED)) {
    if (/^(SPAN|FONT)$/.test(el.tagName)) el.replaceWith(...el.childNodes); else el.removeAttribute('style');
  }
}

// sheet is a text drawn into `root`, and read back from it.
export function sheet(root, text, resolveFile) {
  const { head, blocks } = blocksOf(text);
  const notes = new Map();
  for (const m of text.replace(/`[^`\n]+`/g, '').matchAll(/\[\^([^\]\s]+)\]/g)) if (!notes.has(m[1])) notes.set(m[1], String(notes.size + 1));
  const known = [];
  root.replaceChildren();
  for (const b of blocks) {
    const els = [...drawn(b.src, notes, resolveFile).children];
    // What this could not write back as it reads is shown as it is written,
    // and is not edited here.
    const whole = els.length === 1 && (NOTE.test(b.src) || same(written(els[0]), b.src));
    const el = whole ? els[0] : Object.assign(document.createElement('pre'), { textContent: b.src });
    if (!whole) { el.setAttribute(ATOM, b.src); el.contentEditable = 'false'; }
    el.setAttribute('data-b', known.length);
    root.append(el);
    known.push({ ...b, look: look(el), was: el.hasAttribute(ATOM) ? b.src : written(el), tag: el.tagName });
  }
  if (!blocks.length) root.append(empty());

  function sourceOf(el) {
    if (el.nodeType === 3) return { src: el.data.trim() };
    const head = el.tagName[0] === 'H';
    const k = known[el.dataset?.b];
    if (k && look(el) === k.look) return { src: k.src, k, head, whole: true };
    const now = el.hasAttribute(ATOM) ? el.getAttribute(ATOM) : BLOCK.test(el.tagName) ? written(el) : line(Object.assign(document.createElement('p'), { innerHTML: el.outerHTML }));
    if (!k) return { src: now };
    if (now === k.was) return { src: k.src, k, head, whole: true };
    const kept = k.tag === el.tagName ? carried(k.src, k.was, now) : null;
    return { src: kept !== null && same(kept, now) ? kept : now, k, head, whole: false };
  }
  return {
    // settle draws again each block that looks otherwise than what would be
    // kept of it, so that what is on the page is what is saved. It says
    // whether it did.
    settle() {
      if (root.querySelector(STYLED)) still(root, () => plainly(root));
      if ([...root.childNodes].some(n => !(n.nodeType === 1 && BLOCK.test(n.tagName)))) still(root, () => gathered(root));
      const again = new Map();
      for (const el of root.children) {
        const k = known[el.dataset.b];
        if (el.hasAttribute(ATOM) || (k && look(el) === k.look)) continue;
        const { blocks } = blocksOf(written(el));
        if (!blocks.length) { if (/^DIV$/.test(el.tagName) || (el.tagName === 'P' && el.children.length > 1)) again.set(el, null); continue; }
        const fresh = blocks.flatMap(b => [...drawn(b.src, notes, resolveFile).children]);
        if (shape(el) === fresh.map(shape).join('\n') && !el.querySelector(FOREIGN)) continue;
        if (k && fresh[0].tagName === k.tag) fresh[0].setAttribute('data-b', el.dataset.b);
        again.set(el, fresh);
      }
      if (again.size) still(root, () => { for (const [el, fresh] of again) el.replaceWith(...(fresh ?? [empty()])); });
      if (!root.firstChild) root.append(empty());
      return again.size > 0;
    },
    read() {
      const out = [...root.childNodes].map(sourceOf).filter(o => o.src.trim());
      if (!out.length) return blocks.length ? '' : head;
      let s = out[0].k === known[0] ? head : '';
      out.forEach((o, n) => {
        const next = out[n + 1];
        const follows = o.k && (next ? next.k === known[known.indexOf(o.k) + 1] : o.k === known.at(-1));
        const gap = follows ? o.k.gap : next ? '\n\n' : known.at(-1)?.gap ?? '\n';
        s += o.src + (next && !(o.whole && next.whole) && !/\n[ \t>]*\n/.test(gap) && !(follows && o.head) ? '\n\n' : gap);
      });
      return s;
    },
    known,
  };
}

// pasted is what was copied elsewhere as this can write it, and nothing else.
export function pasted(html, text) {
  let src = text;
  if (html) {
    const doc = new DOMParser().parseFromString(html.replace(/(<[^>]*\s)style=/gi, '$1data-style='), 'text/html');
    // Some say what is bold in a style, and put everything in a <b> that is not.
    for (const el of doc.querySelectorAll('[data-style]')) {
      const weight = /font-weight:\s*(\w+)/.exec(el.dataset.style)?.[1];
      if (/^(B|STRONG)$/.test(el.tagName) && /^(normal|[1-4]00)$/.test(weight)) el.replaceWith(...el.childNodes);
      else if (el.tagName === 'SPAN' && /^(bold|[6-9]00)$/.test(weight)) { const b = doc.createElement('b'); b.append(...el.childNodes); el.append(b); }
    }
    for (const el of doc.querySelectorAll('script, style, meta, title, img, template')) el.remove();
    for (const a of doc.querySelectorAll('a[href]')) a.setAttribute('data-to', webTarget(a.getAttribute('href').trim()));
    src = many(doc.body);
  }
  return blocksOf(src).blocks.flatMap(b => [...drawn(b.src).children]);
}
