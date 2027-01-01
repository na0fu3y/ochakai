// Writing on a sheet: what the editor's buttons, Enter and a paste do to it.
// Words and marks are the browser's own commands, which is what an input
// method expects; blocks are put in place here, because a browser lets a
// block it inserts fall into the list beside it.

import { esc } from './escape.js';
import { AFTER, empty, pasted, sheet } from './sheet.js';
import { undoing } from './undo.js';

const HEADS = 'h1, h2, h3, h4, h5, h6';
const ROW = '<tr><td><br></td><td><br></td></tr>';
const TABLE = `<div class="scroll-x"><table><thead><tr><th>項目</th><th>説明</th></tr></thead><tbody>${ROW}</tbody></table></div>`;
const CODE = 'コード';

const run = (command, value) => document.execCommand(command, false, value);
const made = html => { const t = document.createElement('template'); t.innerHTML = html; return [...t.content.childNodes]; };
const blank = el => !el.textContent.replaceAll(AFTER, '').trim() && !el.querySelector('[data-md], table');
const isIM = ev => ev.isComposing || ev.keyCode === 229;

function caret(node, end = false) {
  const r = document.createRange();
  r.selectNodeContents(node);
  r.collapse(!end);
  choose(r);
}
function choose(range) {
  const s = getSelection();
  s.removeAllRanges();
  s.addRange(range);
}

// writing makes `root` a place to write in. changed is called after every
// edit, and placed with the names of what the caret is in.
export function writing(root, { resolveFile, changed, placed }) {
  let page = sheet(root, '', resolveFile);
  let last = null; // where the caret was, for a button that took the focus
  const undo = undoing(root, { settle: () => page.settle(), typed, changed });
  root.contentEditable = 'true';
  run('defaultParagraphSeparator', 'p');
  run('styleWithCSS', false);

  const at = () => {
    const s = getSelection();
    if (!s.rangeCount || !root.contains(s.anchorNode)) return null;
    const el = s.anchorNode.nodeType === 1 ? s.anchorNode : s.anchorNode.parentElement;
    const within = sel => { const f = el.closest(sel); return f && f !== root && root.contains(f) ? f : null; };
    return { s, el, range: s.getRangeAt(0), within };
  };
  // top is the block a place is in: what stands directly under the root.
  const top = node => { while (node && node.parentNode !== root) node = node.parentNode; return node; };
  // A table's cell and a block of code hold words, and no blocks.
  const wordsOnly = c => c.within('pre, td, th') || c.range.cloneContents().querySelector('pre, table');

  // slip puts words and marks where the caret is, in place of what is chosen.
  function slip(...nodes) {
    if (!getSelection().isCollapsed) run('delete');
    const { range } = at(), all = document.createDocumentFragment();
    all.append(...nodes);
    const end = all.lastChild;
    range.insertNode(all);
    if (end.nodeType === 3) getSelection().collapse(end, end.length); else caret(end, true);
  }

  function listed(command) {
    const c = at();
    if (wordsOnly(c)) return;
    if (c.within(HEADS)) run('formatBlock', '<p>');
    run(command);
  }

  function headed(level) {
    // A heading is not inside an item, however deep the item is.
    for (let list = at().within('ul, ol'), n = 0; list && n < 8; list = at()?.within('ul, ol'), n++) {
      run(list.tagName === 'OL' ? 'insertOrderedList' : 'insertUnorderedList');
    }
    run('formatBlock', `<${level}>`);
  }

  // leave goes on under a block, in a paragraph of its own.
  function leave(el) {
    const p = empty();
    el.after(p);
    caret(p);
  }

  // inCode writes in a block of code. Its last line is only seen with a line
  // after it, so one that is empty has another under it.
  function inCode(pre, words) {
    const code = pre.querySelector('code') ?? pre;
    for (const br of code.querySelectorAll('br')) br.replaceWith('\n');
    const { range } = at();
    const part = (from, to) => { const r = document.createRange(); r.selectNodeContents(code); if (from) r.setStart(...from); if (to) r.setEnd(...to); return r.toString(); };
    const before = part(null, [range.startContainer, range.startOffset]);
    let after = part([range.endContainer, range.endOffset], null);
    if (words === '\n' && before.endsWith('\n') && !after.trim()) {
      code.textContent = before.slice(0, -1);
      leave(top(pre));
      return;
    }
    if (!after && (before + words).endsWith('\n')) after = '\n';
    code.textContent = before + words + after;
    getSelection().collapse(code.firstChild ?? code, (before + words).length);
  }

  // The markdown somebody types at the start of a block, and what it makes.
  const STARTS = [
    [/^([#＃]{1,6})[ 　]$/, (_, marks) => headed(`h${marks.length}`)],
    [/^[-*][ 　]$/, () => listed('insertUnorderedList')],
    [/^1\.[ 　]$/, () => listed('insertOrderedList')],
    [/^```$/, block => {
      const [pre] = made('<pre><code></code></pre>');
      pre.firstChild.textContent = block.textContent.replaceAll(AFTER, '');
      if (!pre.textContent) pre.firstChild.append(document.createElement('br'));
      block.replaceWith(pre);
      caret(pre.firstChild);
    }],
  ];

  // typed makes the markdown that `data` completed into what it says, and
  // says whether it did.
  function typed(data) {
    const c = at(), block = c?.within(`li, p, ${HEADS}`);
    if (!block || c.within('pre, code, td, th, blockquote') || !c.s.isCollapsed) return page.settle();
    const lead = document.createRange();
    lead.setStart(block, 0);
    lead.setEnd(c.s.anchorNode, c.s.anchorOffset);
    const said = lead.toString().replaceAll(AFTER, '').replace(/\u00a0/g, ' ');
    for (const [marks, make] of STARTS) {
      const m = marks.exec(said);
      // In a list these are words, but for a heading, which has no place in one.
      if (!m || (block.tagName === 'LI' && !m[1])) continue;
      lead.deleteContents();
      if (blank(block)) block.replaceChildren(document.createElement('br'));
      caret(block);
      make(block, m[1]);
      page.settle();
      return true;
    }
    // Two asterisks opened and one typed is a bold that is not closed yet.
    const open = /(?:^|[^*])(\*{2,3})[^*\n]+?(\*+)$/.exec(said);
    if (open && open[2].length < open[1].length) return false;
    if (!page.settle()) return false;
    if (/[*`)]$/.test(data ?? '')) beyond();
    return true;
  }

  // beyond takes the caret out of the marks it is at the end of.
  function beyond() {
    let on = at()?.within('code, a, strong, b, em, i');
    if (!on) return;
    for (let up = on; (up = up.parentElement.closest('a, strong, b, em, i')) && root.contains(up);) on = up;
    const { range } = at();
    range.setEndAfter(on.lastChild);
    if (range.toString().replaceAll(AFTER, '')) return;
    on.after(AFTER);
    getSelection().collapse(on.nextSibling, 1);
  }

  // chosen is the blocks a selection is in. One that ends where a block
  // starts has not chosen that block.
  function chosen(range) {
    const els = [...root.children].filter(el => range.intersectsNode(el));
    const into = document.createRange();
    for (; els.length > 1; els.pop()) {
      into.setStart(els.at(-1), 0);
      into.setEnd(range.endContainer, range.endOffset);
      if (into.toString().trim()) break;
    }
    return els;
  }

  // The lines of a block, as code has them.
  const linesIn = el => (/^[UO]L$/.test(el.tagName)
    ? [...el.querySelectorAll('li')].map(li => [...li.childNodes].filter(n => !/^[UO]L$/.test(n.tagName)).map(n => n.textContent).join(''))
    : [el.textContent]).map(line => line.replaceAll(AFTER, ''));

  const acts = {
    heading() {
      const c = at();
      if (wordsOnly(c)) return;
      // The level of a new heading is the one the text is using.
      headed(c.within(HEADS) ? 'p' : root.querySelector(HEADS)?.tagName.toLowerCase() || 'h1');
    },
    bold() { if (!at().within('pre, code')) run('bold'); },
    bullets: () => listed('insertUnorderedList'),
    numbers: () => listed('insertOrderedList'),
    code() {
      const c = at(), pre = c.within('pre'), on = c.within('code');
      if (pre) {
        const lines = made(pre.textContent.replace(/\n$/, '').split('\n').map(l => `<p>${esc(l) || '<br>'}</p>`).join(''));
        pre.replaceWith(...lines);
        caret(lines[0]);
        return;
      }
      if (on) {
        const words = document.createTextNode(on.textContent);
        on.replaceWith(words);
        caret(words, true);
        return;
      }
      const words = c.s.toString().replaceAll(AFTER, '');
      if (!words.includes('\n') && !blank(top(c.el) ?? c.el)) { slip(...made(`<code>${esc(words || CODE)}</code>${AFTER}`)); return; }
      if (wordsOnly(c)) return;
      const els = chosen(c.range);
      const [block] = made(`<pre><code>${esc(els.flatMap(linesIn).join('\n')) || '<br>'}</code></pre>`);
      els[0].before(block);
      for (const el of els) el.remove();
      caret(block.firstChild, true);
    },
    // On a link that is there, it changes where the link goes.
    link(name, to) {
      const c = at(), on = c.within('a');
      if (c.within('pre, code')) return;
      if (on) { on.setAttribute('data-to', to); on.title = to; return; }
      let words = c.s.toString().replaceAll(AFTER, '');
      if (words.includes('\n')) { c.range.collapse(); words = ''; }
      slip(...made(`<a data-to="${esc(to)}" title="${esc(to)}">${esc(words.trim() || name)}</a>${AFTER}`));
    },
    // A table is a block of its own, so it goes after the one the caret is in.
    table() {
      const el = top(at().el), [table] = made(TABLE);
      if (!el) root.append(table); else if (blank(el)) el.replaceWith(table); else el.after(table);
      caret(table.querySelector('th'));
    },
  };

  const NAMES = { heading: HEADS, bold: 'b, strong', code: 'code, pre', bullets: 'ul', numbers: 'ol', link: 'a', table: 'table' };
  document.addEventListener('selectionchange', function follow() {
    if (!root.isConnected) { document.removeEventListener('selectionchange', follow); return; }
    const c = at();
    if (!c) return;
    last = c.range.cloneRange();
    const list = c.within('ul, ol');
    placed(Object.keys(NAMES).filter(name => (/^(bullets|numbers)$/.test(name) ? list?.matches(NAMES[name]) : c.within(NAMES[name]))));
  });

  // The mark after code is nothing to whoever is deleting.
  root.addEventListener('keydown', ev => {
    const s = getSelection();
    if (isIM(ev) || ev.key !== 'Backspace' || !s.isCollapsed) return;
    let { anchorNode: n, anchorOffset: i } = s;
    if (n.nodeType === 1 && n.childNodes[i - 1]?.nodeType === 3) { n = n.childNodes[i - 1]; i = n.length; }
    if (n.nodeType !== 3 || n.data[i - 1] !== AFTER) return;
    if (i === 1 && n.previousSibling) caret(n.previousSibling, true); else s.collapse(n, i - 1);
  });

  root.addEventListener('keydown', ev => {
    if (isIM(ev) || ev.altKey) return;
    const held = ev.ctrlKey || ev.metaKey, c = at();
    if (held && !ev.shiftKey && ev.key.toLowerCase() === 'b') { ev.preventDefault(); undo.once(acts.bold); return; }
    if (held || ev.key !== 'Enter' || !c) return;
    const pre = c.within('pre'), quote = c.within('blockquote'), line = quote && c.within('p');
    if (pre) { ev.preventDefault(); undo.once(() => inCode(pre, '\n')); return; }
    if (line && blank(line) && line === quote.lastElementChild) {
      ev.preventDefault();
      undo.once(() => { line.remove(); leave(quote); if (!quote.children.length) quote.remove(); });
      return;
    }
    const cell = c.within('td, th');
    if (cell) {
      ev.preventDefault();
      const table = cell.closest('table'), row = cell.parentElement, next = table.rows[row.rowIndex + 1];
      if (next) { caret(next.cells[cell.cellIndex] ?? next.cells[0], true); return; }
      undo.once(() => {
        if (blank(row)) {
          leave(top(table));
          if (row.rowIndex > 1) row.remove();
          return;
        }
        const fresh = (table.tBodies[0] ?? table.createTBody()).insertRow();
        for (const _ of row.cells) fresh.insertCell().append(document.createElement('br'));
        caret(fresh.cells[0]);
      });
      return;
    }
    // Markdown's line break is one this page does not draw.
    if (ev.shiftKey) { ev.preventDefault(); run('insertParagraph'); }
  });

  // What markdown has no way to say is not done: underlines, colours, sizes.
  root.addEventListener('beforeinput', ev => {
    if (/^format(?!Bold|Italic|BlockText|Remove)/.test(ev.inputType)) ev.preventDefault();
  });

  for (const type of ['copy', 'cut']) root.addEventListener(type, ev => {
    const s = getSelection();
    if (!s.toString().includes(AFTER)) return;
    ev.preventDefault();
    const box = document.createElement('div');
    box.append(s.getRangeAt(0).cloneContents());
    ev.clipboardData.setData('text/plain', s.toString().replaceAll(AFTER, ''));
    ev.clipboardData.setData('text/html', box.innerHTML.replaceAll(AFTER, ''));
    if (type === 'cut') run('delete');
  });

  // put parts the block the caret is in, and puts blocks between.
  function put(els) {
    const { range } = at();
    range.deleteContents();
    const el = top(at()?.el) ?? root.lastElementChild;
    if (!el) root.append(...els);
    else if (blank(el)) el.replaceWith(...els);
    else {
      const rest = document.createRange(), s = getSelection();
      rest.setStart(s.anchorNode, s.anchorOffset);
      rest.setEndAfter(el);
      const after = rest.extractContents().firstElementChild;
      el.after(...els, ...(after && !blank(after) ? [after] : []));
      if (blank(el)) el.remove();
    }
    caret(els.at(-1), true);
  }

  root.addEventListener('paste', ev => {
    ev.preventDefault();
    const c = at();
    if (!c) return;
    const text = ev.clipboardData.getData('text/plain').replace(/\r\n?/g, '\n');
    if (c.within(`pre, code, td, th, ${HEADS}`)) {
      const pre = c.within('pre');
      if (pre) undo.once(() => inCode(pre, text)); else run('insertText', text.replace(/\s*\n\s*/g, ' '));
      return;
    }
    const els = pasted(ev.clipboardData.getData('text/html'), text);
    if (!els.length) return;
    undo.once(() => (els.length === 1 && els[0].tagName === 'P' ? slip(...els[0].childNodes) : put(els)));
  });
  // Under a last block that is not words there is nowhere to click into.
  root.addEventListener('click', ev => {
    const end = root.lastElementChild;
    if (ev.target === root && end.matches('pre, .scroll-x, blockquote, [data-md]') && ev.clientY > end.getBoundingClientRect().bottom) undo.once(() => leave(end));
  });
  root.addEventListener('drop', ev => { if (ev.dataTransfer.files.length) ev.preventDefault(); });

  return {
    get value() { return page.read(); },
    set value(text) { page = sheet(root, text.replace(/\r\n?/g, '\n'), resolveFile); last = null; undo.reset(); },
    // place is where the caret is, for something done once a dialog closes.
    place: () => at()?.range.cloneRange() ?? (last && root.contains(last.startContainer) ? last : null),
    act(name, args = [], where = this.place()) {
      root.focus({ preventScroll: true });
      if (where) choose(where); else caret(root.lastElementChild, true);
      undo.once(() => acts[name](...args));
    },
  };
}
