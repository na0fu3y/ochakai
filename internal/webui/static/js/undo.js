// Undo for a sheet. The browser's own cannot take back what this page does
// to the elements itself, so every state is kept here: what the sheet held,
// and where the caret was. Nothing is kept, and nothing on the page is
// touched, while an input method converts.

// What is typed without a pause this long is taken back in one.
const PAUSE = 800;

// settle tidies what an edit left, and typed makes what was typed as markdown
// into what it says; both say whether they drew anything again.
export function undoing(root, { settle, typed, changed }) {
  let states = [], at = -1, before = null, kind = '', when = 0, composing = false, held = false;

  const path = (node, offset) => {
    const out = [offset];
    for (; node !== root; node = node.parentNode) out.unshift([...node.parentNode.childNodes].indexOf(node));
    return out;
  };
  const place = () => {
    const s = getSelection();
    if (!s.rangeCount || !root.contains(s.anchorNode) || !root.contains(s.focusNode)) return null;
    return [path(s.anchorNode, s.anchorOffset), path(s.focusNode, s.focusOffset)];
  };
  function go(to) {
    if (!to) return;
    const find = p => {
      let n = root;
      for (const i of p.slice(0, -1)) { if (!n.childNodes[i]) break; n = n.childNodes[i]; }
      return [n, Math.min(p.at(-1), n.nodeType === 3 ? n.length : n.childNodes.length)];
    };
    const s = getSelection();
    s.setBaseAndExtent(...find(to[0]), ...find(to[1]));
    (s.focusNode.nodeType === 1 ? s.focusNode : s.focusNode.parentElement).scrollIntoView({ block: 'nearest' });
  }
  function record(next) {
    const html = root.innerHTML;
    if (html === states[at]?.html) { states[at].after = place(); return; }
    const now = Date.now();
    if (next && next === kind && now - when < PAUSE && at > 0 && at === states.length - 1) Object.assign(states[at], { html, after: place() });
    else { states = [...states.slice(0, at + 1), { html, before: before ?? states[at]?.after, after: place() }]; at++; }
    kind = next; when = now; before = null;
  }
  function keep(next = '') {
    settle();
    record(next);
  }
  // What was typed is a step of its own, so that undoing what was made of it
  // gives back the marks.
  function write(next, data) {
    record(next);
    record(typed(data) ? '' : next);
  }
  function step(by) {
    if (composing || !states[at + by]) return;
    const from = states[at];
    at += by;
    root.innerHTML = states[at].html;
    go(by < 0 ? from.before : states[at].after);
    kind = '';
    changed();
  }

  root.addEventListener('compositionstart', () => { composing = true; before = place(); });
  // Safari fires this before the text it ends with is in the page.
  root.addEventListener('compositionend', ev => { composing = false; setTimeout(() => { if (!composing) { write('converted', ev.data); changed(); } }); });
  root.addEventListener('beforeinput', ev => {
    // The edit menu's undo arrives here and nowhere else.
    if (/^history/.test(ev.inputType)) { ev.preventDefault(); step(ev.inputType === 'historyUndo' ? -1 : 1); return; }
    if (!composing && !held) before = place();
  });
  root.addEventListener('input', ev => {
    if (held) return;
    if (!composing && !ev.isComposing) {
      if (ev.inputType === 'insertText') write('typed', ev.data);
      else keep(/^deleteContent/.test(ev.inputType) ? 'deleted' : '');
    }
    changed();
  });
  root.addEventListener('keydown', ev => {
    if (composing || ev.keyCode === 229 || ev.altKey || !(ev.metaKey || ev.ctrlKey)) return;
    const key = ev.key.toLowerCase();
    if (key !== 'z' && !(key === 'y' && ev.ctrlKey)) return;
    ev.preventDefault();
    step(key === 'y' || ev.shiftKey ? 1 : -1);
  });
  return {
    reset() { states = []; at = -1; kind = ''; before = null; keep(); },
    // once makes one step of everything `act` does.
    once(act) {
      const was = place();
      held = true;
      try { act(); } finally { held = false; }
      before = was; kind = '';
      keep();
      changed();
    },
  };
}
