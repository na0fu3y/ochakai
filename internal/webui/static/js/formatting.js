// What the editor's buttons do to a markdown text. Each takes the text and
// what is selected in it, and returns the one edit to make: put `text`
// where start–end was, then select from–to. What they write is what
// markdown.js draws.

const MARKER = /^([ \t]*)(?:([-*])|(\d+)\.)[ \t]+/;
const LEAD = /^[ \t]*(?:#{1,6}[ \t]+|(?:>[ \t]?)+|(?:[-*]|\d+\.)[ \t]+)?/;
const HEADING = /^(#{1,6})[ \t]+/;
const DIVIDER = /^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)+\|?\s*$/;
const LINK = /!?\[[^\]]*\]\([^)\s]+\)/g;

const blank = line => !line.trim();
const lineStart = (text, at) => (at ? text.lastIndexOf('\n', at - 1) + 1 : 0);
const lineEnd = (text, at) => { const i = text.indexOf('\n', at); return i < 0 ? text.length : i; };

// The lines a selection is in. One that ends where a line starts, the way
// a drag down a margin does, has not chosen that line.
function linesOf(text, start, end) {
  if (end > start && text[end - 1] === '\n') end--;
  const from = lineStart(text, start);
  return { from, to: lineEnd(text, end), lines: text.slice(from, lineEnd(text, end)).split('\n') };
}

const fenced = (text, at) => (text.slice(0, lineStart(text, at)).match(/^```/gm) || []).length % 2 === 1;

// boldIn reads a line as its characters without the bold's own asterisks,
// each with whether it is bold, and where each position of the line went.
// Code is masked first, as the renderer does: an asterisk in it is text.
function boldIn(line) {
  const masked = line.replace(/`[^`]+`/g, c => ''.repeat(c.length));
  const gone = new Set();
  const spans = [];
  for (const m of masked.matchAll(/\*\*([^*]+)\*\*/g)) {
    const close = m.index + m[0].length - 2;
    for (const i of [m.index, m.index + 1, close, close + 1]) gone.add(i);
    spans.push([m.index + 2, close]);
  }
  let plain = '';
  const on = [], at = [];
  for (let i = 0; i < line.length; i++) {
    at.push(plain.length);
    if (gone.has(i)) continue;
    plain += line[i];
    on.push(spans.some(([a, b]) => i >= a && i < b));
  }
  at.push(plain.length);
  return { plain, on, at, spans };
}

// What bold goes around in a line: not its marker, nor the spaces at the
// ends, and never half of a code span or a link.
function chosenIn(plain, from, to) {
  for (const m of [...plain.matchAll(/`[^`]+`/g), ...plain.matchAll(LINK)]) {
    const a = m.index, b = a + m[0].length;
    if (from < b && to > a && !(from <= a && to >= b)) { from = Math.min(from, a); to = Math.max(to, b); }
  }
  from = Math.max(from, LEAD.exec(plain)[0].length);
  while (from < to && /\s/.test(plain[from])) from++;
  while (to > from && /\s/.test(plain[to - 1])) to--;
  return [from, to];
}

// writeBold is boldIn undone, with the place in the line of each character
// of the plain text. A table's cells are bold one by one.
function writeBold(plain, on) {
  const row = /^\s*\|/.test(plain);
  const is = [...on];
  for (let i = 0; row && i < plain.length; i++) if (plain[i] === '|') is[i] = false;
  // A run that starts or ends with a space is not bold in markdown.
  for (let i = 0; i < is.length; i++) if (is[i] && !is[i - 1] && /\s/.test(plain[i])) is[i] = false;
  for (let i = is.length - 1; i >= 0; i--) if (is[i] && !is[i + 1] && /\s/.test(plain[i])) is[i] = false;
  let out = '';
  const starts = [], ends = [];
  for (let i = 0; i <= plain.length; i++) {
    ends.push(out.length);
    if (!!is[i] !== !!is[i - 1]) out += '**';
    starts.push(out.length);
    if (i < plain.length) out += plain[i];
  }
  return { out, starts, ends };
}

const SAMPLE = '太字';

export function bold(text, start, end) {
  const { from, to, lines } = linesOf(text, start, end);
  if (start === end) {
    const col = start - from;
    const { plain, on, at, spans } = boldIn(lines[0]);
    const span = spans.find(([a, b]) => col >= a && col <= b);
    if (!span) return { start, end, text: `**${SAMPLE}**`, from: start + 2, to: start + 2 + SAMPLE.length };
    // At the end of a bold word the button means what it does in a word
    // processor: what is typed next is plain.
    if (col === span[1]) return { start, end, text: '', from: start + 2, to: start + 2 };
    for (let i = at[span[0]]; i < at[span[1]]; i++) on[i] = false;
    const { out, starts } = writeBold(plain, on);
    return { start: from, end: to, text: out, from: from + starts[at[col]], to: from + starts[at[col]] };
  }
  let pos = from;
  const read = lines.map(line => {
    const r = boldIn(line);
    const col = at => r.at[Math.min(Math.max(at - pos, 0), line.length)];
    const [a, b] = DIVIDER.test(line) ? [0, 0] : chosenIn(r.plain, col(start), col(end));
    pos += line.length + 1;
    return { ...r, a, b };
  });
  const counts = (r, i) => i >= r.a && i < r.b && /[^\s|]/.test(r.plain[i]);
  const any = read.some(r => r.on.some((_, i) => counts(r, i)));
  if (!any) return null;
  const off = read.every(r => r.on.every((on, i) => on || !counts(r, i)));
  let out = '', first = -1, last = -1;
  for (const [n, r] of read.entries()) {
    if (n) out += '\n';
    const w = writeBold(r.plain, r.on.map((on, i) => (i >= r.a && i < r.b ? !off : on)));
    const inside = r.on.map((_, i) => i).filter(i => counts(r, i));
    if (inside.length) {
      if (first < 0) first = out.length + w.starts[inside[0]];
      last = out.length + w.ends[inside.at(-1) + 1];
    }
    out += w.out;
  }
  return { start: from, end: to, text: out, from: from + first, to: from + last };
}

const CODE = 'コード';

// The words from a to b of a line that can be code: a link's words and not
// where it goes, and a table's cell by cell.
function wordsIn(plain, a, b) {
  const out = new Set();
  for (const m of plain.matchAll(LINK)) {
    const close = m[0].indexOf('](');
    for (let i = 0; i < m[0].length; i++) if (i <= m[0].indexOf('[') || i >= close) out.add(m.index + i);
  }
  const row = /^\s*\|/.test(plain);
  const not = i => i >= b || out.has(i) || (row && plain[i] === '|');
  const runs = [];
  for (let i = a; i < b; i++) {
    let end = i;
    while (!not(end)) end++;
    const words = plain.slice(i, end);
    if (words.trim()) runs.push([i + words.length - words.trimStart().length, i + words.trimEnd().length]);
    i = end;
  }
  return runs;
}

// unfenced takes the fence off the block of code a position is in, and
// keeps what is chosen of the lines inside it.
function unfenced(text, start, end) {
  let open = lineStart(text, start);
  while (open && !(text.startsWith('```', open) && !fenced(text, open))) open = lineStart(text, open - 1);
  const first = Math.min(lineEnd(text, open) + 1, text.length);
  const close = text.slice(first).search(/^```/m);
  const last = close < 0 ? text.length : first + close;
  const body = text.slice(first, last).replace(/\n$/, '');
  const at = i => open + Math.min(Math.max(i - first, 0), body.length);
  return { start: open, end: close < 0 ? last : lineEnd(text, last), text: body, from: at(start), to: at(end) };
}

// code goes around words in a line; over lines, or on an empty one, it is
// a block. On code that is there it takes it off.
export function code(text, start, end) {
  const { from, to, lines } = linesOf(text, start, end);
  if (fenced(text, start) || lines[0].startsWith('```')) return unfenced(text, start, end);
  if (lines.length > 1 || blank(lines[0])) {
    const body = lines.filter(line => !line.startsWith('```')).join('\n');
    return { start: from, end: to, text: '```\n' + body + '\n```', from: from + 4, to: from + 4 + body.length };
  }
  const { plain, on, at } = boldIn(lines[0]);
  const spans = [...plain.matchAll(/`[^`]+`/g)].map(m => [m.index, m.index + m[0].length]);
  let a = at[start - from], b = at[Math.min(end, to) - from], runs;
  if (start === end) {
    runs = spans.filter(([x, y]) => a > x && a < y);
    if (!runs.length) return { start, end, text: '`' + CODE + '`', from: start + 1, to: start + 1 + CODE.length };
  } else {
    if (DIVIDER.test(lines[0])) return null;
    for (const [x, y] of spans) if (a < y && b > x) { a = Math.min(a, x); b = Math.max(b, y); }
    runs = wordsIn(plain, Math.max(a, LEAD.exec(plain)[0].length), b);
    if (!runs.length) return null;
  }
  const off = runs.every(([x, y]) => /^`[^`]+`$/.test(plain.slice(x, y)));
  let out = '', first = -1, last = 0, caret = 0;
  const is = [];
  const put = (c, strong) => { out += c; is.push(strong); };
  for (let i = 0; i <= plain.length; i++) {
    const run = runs.find(([x, y]) => i >= x && i < y);
    const strong = run ? on.slice(...run).every(Boolean) : on[i];
    if (run?.[0] === i) { if (!off) put('`', strong); if (first < 0) first = out.length; }
    if (i === a) caret = out.length;
    if (i < plain.length && !(run && plain[i] === '`')) put(plain[i], strong);
    if (run?.[1] === i + 1) { last = out.length; if (!off) put('`', strong); }
  }
  const w = writeBold(out, is);
  const edit = { start: from, end: to, text: w.out };
  return start === end ? { ...edit, from: from + w.starts[caret], to: from + w.starts[caret] }
    : { ...edit, from: from + w.starts[first], to: from + w.ends[last] };
}

// relined writes each line again with `marked`, and keeps the caret on the
// character it was at; lines that were chosen stay chosen.
function relined(text, start, end, marked, after = '') {
  const { from, to, lines } = linesOf(text, start, end);
  const made = lines.map(marked);
  const out = made.join('\n');
  const edit = { start: from, end: to, text: out + after };
  if (start !== end) return { ...edit, from, to: from + out.length };
  const caret = from + Math.max(made[0].length - (to - start), 0);
  return { ...edit, from: caret, to: caret };
}

const unmarked = line => line.replace(HEADING, '').replace(MARKER, '$1');

// The level of a new heading is the one the text is using: the heading
// above it, or the first there is.
function levelAt(text, at) {
  let level = '', pos = 0, code = false;
  for (const line of text.split('\n')) {
    if (/^```/.test(line)) code = !code;
    const h = !code && HEADING.exec(line);
    if (h && (pos < at || !level)) level = h[1];
    pos += line.length + 1;
  }
  return level || '#';
}

export function heading(text, start, end) {
  const { from, lines } = linesOf(text, start, end);
  const alone = lines.length === 1;
  const off = lines.every(line => blank(line) || HEADING.test(line)) && !lines.every(blank);
  const level = levelAt(text, from);
  return relined(text, start, end, line => {
    if (off) return line.replace(HEADING, '');
    return blank(line) && !alone ? line : `${level} ${unmarked(line).trimStart()}`;
  });
}

// A line under a list item is more of the item, so a paragraph that
// followed the lines made into one is set apart from it.
function listed(text, start, end, is, mark) {
  const { to, lines } = linesOf(text, start, end);
  const alone = lines.length === 1;
  const off = lines.every(line => blank(line) || is(MARKER.exec(line))) && !lines.every(blank);
  const next = to < text.length ? text.slice(to + 1, lineEnd(text, to + 1)) : '';
  const apart = !off && !blank(next) && !/^[ \t]/.test(next) && !MARKER.test(next) ? '\n' : '';
  return relined(text, start, end, line => {
    if (off) return line.replace(MARKER, '$1');
    if (blank(line) && !alone) return line;
    const indent = /^[ \t]*/.exec(line)[0];
    return indent + mark(indent) + unmarked(line).trimStart();
  }, apart);
}

export const bullets = (text, start, end) => listed(text, start, end, m => m?.[2], () => '- ');

// Numbers go on from the item above.
export function numbers(text, start, end) {
  const { from } = linesOf(text, start, end);
  const above = from ? MARKER.exec(text.slice(lineStart(text, from - 1), from)) : null;
  const at = new Map(above?.[3] ? [[above[1], Number(above[3])]] : []);
  return listed(text, start, end, m => m?.[3], indent => {
    for (const deeper of at.keys()) if (deeper.length > indent.length) at.delete(deeper);
    at.set(indent, (at.get(indent) || 0) + 1);
    return `${at.get(indent)}. `;
  });
}

// newline is what Enter writes in a list and at the end of a table's row:
// the next item or row, or nothing where the last one was left empty.
// Anywhere else it is null, and Enter is the browser's.
export function newline(text, start, end) {
  const from = lineStart(text, start);
  const line = text.slice(from, lineEnd(text, start));
  if (fenced(text, start)) return null;
  const write = (added, caret = added.length) => ({ start, end, text: added, from: start + caret, to: start + caret });
  // What is written under the last item or row would be read as part of it,
  // so leaving one leaves an empty line too.
  const gap = from && !blank(text.slice(lineStart(text, from - 1), from)) ? '\n' : '';
  const clear = { start: from, end: from + line.length, text: gap, from: from + gap.length, to: from + gap.length };
  const m = MARKER.exec(line);
  if (m && start - from >= m[0].length) {
    if (line.length === m[0].length) return clear;
    return write(`\n${m[1]}${m[2] || Number(m[3]) + 1 + '.'} `);
  }
  if (!/^\s*\|.*\|\s*$/.test(line) || start !== end || start !== from + line.length) return null;
  const above = text.slice(0, from).split('\n').slice(0, -1);
  let inBody = DIVIDER.test(line);
  for (let i = above.length - 1; !inBody && i >= 0 && above[i].includes('|'); i--) inBody = DIVIDER.test(above[i]);
  if (!inBody) return null;
  if (/^[\s|]*$/.test(line)) return clear;
  const cells = line.trim().replace(/\\./g, '').split('|').length - 2;
  return write('\n|' + '  |'.repeat(cells), 3);
}

const HEAD = '項目';

// A table is a block of its own, so it goes after the one the caret is in.
export function table(text, start, end) {
  let at = lineEnd(text, end);
  const here = blank(text.slice(lineStart(text, end), at));
  while (!here && at < text.length && !blank(text.slice(at + 1, lineEnd(text, at + 1)))) at = lineEnd(text, at + 1);
  const from = here ? lineStart(text, end) : at;
  const gap = s => '\n'.repeat(Math.max(0, 2 - s.length));
  const before = text.slice(0, from), after = text.slice(at);
  const lead = before.trim() ? gap(/\n*$/.exec(before)[0]) : '';
  const tail = after.trim() ? gap(/^\n*/.exec(after)[0]) : '';
  const first = from + lead.length + 2;
  return {
    start: from, end: at, from: first, to: first + HEAD.length,
    text: `${lead}| ${HEAD} | 説明 |\n|---|---|\n|  |  |${tail}`,
  };
}

// linkTo puts a link where the caret is, or around the words chosen. On a
// link that is already there it changes where the link goes.
export function linkTo(text, start, end, name, target) {
  const from = lineStart(text, start);
  for (const m of text.slice(from, lineEnd(text, start)).matchAll(LINK)) {
    const a = from + m.index, b = a + m[0].length;
    if (start < a || end > b || (start === end && (start === a || start === b))) continue;
    if (m[0][0] === '!') return linked(b, b, name, target);
    return linked(a, b, m[0].slice(1, m[0].indexOf('](')), target);
  }
  const words = text.slice(start, end);
  if (words.trim() && !words.includes('\n')) {
    const a = start + words.length - words.trimStart().length;
    return linked(a, a + words.trim().length, words.trim().replace(LINK, l => l.slice(l.indexOf('[') + 1, l.indexOf(']('))), target);
  }
  return linked(end, end, name, target);
}

function linked(start, end, words, target) {
  // A square bracket would end the words early.
  const text = `[${words.replace(/\[/g, '(').replace(/\]/g, ')')}](${target})`;
  return { start, end, text, from: start + text.length, to: start + text.length };
}

const encoded = (s, out) => s.replace(out, c => encodeURIComponent(c).replace(/[()]/g, p => '%' + p.charCodeAt(0).toString(16)));

// linkTarget is a concept as the server writes a link to it
// (domain.EncodeTarget): letters of any script as they are.
export const linkTarget = id => '/' + encoded(id, /[^\w\-.~!$&'*+,;=:@/\u0080-\u{10ffff}]|\s/gu) + '.md';

// A page elsewhere, typed or pasted where a concept is looked for.
export const webTarget = typed => (/^https?:\/\/[^\s/]+\S*$/.test(typed) ? encoded(typed, /[()]/g) : '');
