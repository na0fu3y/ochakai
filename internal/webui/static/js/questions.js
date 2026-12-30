// The questions a draft puts to whoever rules on it: a section of its
// body under one fixed heading, a list item for each. The review page
// takes them out of the text and asks them, and a verification leaves
// them out of the document it stands on, because by then they have been
// answered.
//
// Pure: a string in, and what it says or the string without it out. The
// heading is matched whole, so a section that merely mentions the words
// is a section like any other.

const HEADING = '決めてほしいこと';

// at finds the section: the line of its heading, and the line where the
// next heading of the same level or above it ends it. A fenced block is
// text, whatever its lines look like.
function at(lines) {
  let fence = '', start = -1, level = 0;
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i].replace(/\r$/, '');
    const mark = line.match(/^ {0,3}(`{3,}|~{3,})(.*)$/);
    if (fence) {
      if (mark && mark[1][0] === fence[0] && mark[1].length >= fence.length && !mark[2].trim()) fence = '';
      continue;
    }
    if (mark) { fence = mark[1]; continue; }
    const head = line.match(/^ {0,3}(#{1,6})[ \t]+(.*?)(?:[ \t]+#+)?[ \t]*$/);
    if (!head) continue;
    if (start >= 0 && head[1].length <= level) return [start, i];
    if (start < 0 && head[2] === HEADING) { start = i; level = head[1].length; }
  }
  return start < 0 ? null : [start, lines.length];
}

const outdent = lines => {
  const by = Math.min(...lines.filter(l => l.trim()).map(l => l.match(/^[ \t]*/)[0].length));
  return lines.map(l => l.slice(by)).join('\n').trim();
};

// A question is an item's bold opening, or its first line, and why it is
// asked is the rest of the item. What the section says outside its list
// is said too: it goes with the section when the section goes.
function read(lines) {
  const items = [], note = [];
  let item = null;
  for (const raw of lines) {
    const line = raw.replace(/\r$/, '');
    const bullet = line.match(/^ {0,3}(?:[-*+]|\d{1,9}[.)])[ \t]+(\S.*)$/);
    // An item inside an item is indented past the first one's text.
    if (bullet && !(item && /^[ \t]{2,}/.test(line))) items.push(item = { first: bullet[1], more: [] });
    else if (item && (!line.trim() || /^[ \t]/.test(line))) item.more.push(line);
    else { note.push(line); if (line.trim()) item = null; }
  }
  return {
    questions: items.map(({ first, more }) => {
      const bold = first.match(/^\*\*(.+?)\*\*[ \t]*(.*)$/);
      const why = more.some(l => l.trim()) ? outdent(more) : '';
      return { ask: bold ? bold[1] : first.trim(), why: [bold ? bold[2] : '', why].filter(Boolean).join('\n') };
    }),
    note: note.join('\n').trim(),
  };
}

function cut(text) {
  const lines = text.split('\n');
  const span = at(lines);
  if (!span) return null;
  const { questions, note } = read(lines.slice(span[0] + 1, span[1]));
  // No list is no questions: a section somebody wrote in prose stays text.
  if (!questions.length) return null;
  const before = lines.slice(0, span[0]).join('\n').trimEnd(), after = lines.slice(span[1]).join('\n').trim();
  return { questions, note, rest: [before, after].filter(Boolean).join('\n\n') };
}

export function questionsIn(body) {
  return cut(String(body)) || { questions: [], note: '', rest: String(body) };
}

// withoutQuestions is the document with the section gone and every other
// byte of its frontmatter as it was.
export function withoutQuestions(document_) {
  const [, front, body] = String(document_).match(/^(---\r?\n[\s\S]*?\r?\n---\r?\n)?([\s\S]*)$/);
  const got = cut(body);
  if (!got) return document_;
  return (front || '') + (front && /^\r?\n/.test(body) ? '\n' : '') + got.rest.replace(/^(\r?\n)+/, '') + (got.rest ? '\n' : '');
}
