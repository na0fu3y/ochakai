// An OKF document as text, and the edits the page makes to it: a
// template for a new one, and one scalar frontmatter key set.
//
// Pure, and deliberately so. This is the module that rewrites what
// somebody wrote, so it is the module that most needs to be held to
// examples — and it can be, because it takes a string and returns one.

// Templates for a new entry, one per recommended type (design doc 0038),
// so a create starts from a shape rather than an empty textarea.
//
// The two halves are separated because they travel differently. REQUIRED
// is what SPEC marks REQUIRED for the type — an Attested Computation
// without a runtime is kept but is not attestable (SPEC §10.2) — so a
// type change carries it into a document somebody is already writing. SEED is
// illustrative: a sample parameter, a resource spelled out so a fresh
// template shows the shape. Pasting an example `year` parameter into a
// half-written document would be putting words in its writer's mouth,
// so seeds only ever open an empty one.
export const TYPE_REQUIRED = {
  'Attested Computation': 'runtime: bigquery\n',
};
export const TYPE_SEED = {
  'Attested Computation': 'parameters:\n    - name: year\n      type: integer\n      required: true\n',
  'BigQuery Dataset': 'resource: bigquery://project/dataset\n',
  'BigQuery Table': 'resource: bigquery://project/dataset/table\n',
  Reference: 'resource: https://example.com/the-original\n',
};

export function templateDocument(type, title) {
  const extra = (TYPE_REQUIRED[type] || '') + (TYPE_SEED[type] || '');
  return '---\ntype: ' + type + '\n'
    + (title ? 'title: ' + JSON.stringify(title) + '\n' : '')
    + 'description: ""\nstatus: draft\n' + extra
    + '---\n\n';
}

// splitDocument cuts a document where its body starts: [front, body],
// which put end to end are the document again. The blank lines between
// the two go with the front, so the body begins with its first line. A
// document with no frontmatter is all body.
export function splitDocument(document_) {
  const [, front = '', body] = String(document_)
    .match(/^(---\r?\n(?:[\s\S]*?\r?\n)?---(?:(?:\r?\n)+|$))?([\s\S]*)$/);
  return [front, body];
}

// withBody is the document with another body under the same front.
export function withBody(document_, body) {
  const [front] = splitDocument(document_);
  return front + (front && !front.endsWith('\n') ? '\n' : '') + String(body).replace(/^(\r?\n)+/, '');
}

// withFrontmatterKey returns doc with one scalar frontmatter key set: the
// line replaced when the document has one, and appended to the
// frontmatter when it does not. A writer who named no value leaves the
// key absent, and the server does not fill it in (design doc 0046 §3.9) —
// so an edit that only replaced would report success and change nothing.
//
// Still a line edit rather than a parser, which is why it is only ever
// asked for scalars — a repeating structure is what would need the
// parser 0130 §3.1 turned down, and that is the editor's business now: its
// fields go through POST /api/v1/frontmatter, where the format is read
// and written by the one process that owns it (design doc 0130). What is
// left here is the ruling the detail page makes in passing — a status
// changed from a menu, one line, no round trip to prepare it.
//
// The alternative, rebuilding a document from the fields the page holds,
// is what erased data before: the page holds the projection, and a
// document assembled from it would drop everything the projection does
// not carry — the citations, the contract, the body (design doc 0035 §4
// is the same bug with fewer fields).
// A value of null takes the key out.
export function withFrontmatterKey(doc, key, value) {
  const line = key + ': ' + value;
  // Only the frontmatter is searched: a body line that happens to start
  // with the key is prose. A document with no frontmatter is not one
  // this UI can write, so it is handed back untouched and the PUT fails
  // with the server's own message.
  const m = doc.match(/^(---\r?\n)([\s\S]*?)(---\r?\n[\s\S]*)$/);
  if (!m) return doc;
  const [, open, front, rest] = m;
  const lines = front.split('\n');
  const at = lines.findIndex(l => l.startsWith(key + ':'));
  if (at < 0) return value === null ? doc : open + front + line + '\n' + rest;
  // The value the key holds now may run on below its line — a block
  // scalar, or a quoted or plain one folded over lines, which a status
  // may be (decision 0166). Its lines are the indented ones that follow,
  // with any blank lines between them; they go with it, or what was the
  // rest of the old value would be read as part of the new one.
  let end = at + 1;
  for (let i = at + 1; i < lines.length; i++) {
    if (/^[ \t]/.test(lines[i])) end = i + 1;
    else if (lines[i].trim() !== '') break;
  }
  const eol = lines[at].endsWith('\r') ? '\r' : '';
  lines.splice(at, end - at, ...(value === null ? [] : [line + eol]));
  return open + lines.join('\n') + rest;
}

// The reason a status has, as the document spells it (okf.StatusNoteKey).
export const STATUS_NOTE = 'x-ochakai-status-note';

// withStatus changes the status and nothing else but its reason: one given
// here goes in, and the reason a concept was deprecated goes when it is not
// deprecated any more.
export function withStatus(doc, status, note = '') {
  const was = /^---\r?\n[\s\S]*?^status:\s*["']?deprecated\b[\s\S]*?^---/m.test(doc);
  const out = withFrontmatterKey(doc, 'status', status);
  if (note) return withFrontmatterKey(out, STATUS_NOTE, JSON.stringify(note));
  return was && status !== 'deprecated' ? withFrontmatterKey(out, STATUS_NOTE, null) : out;
}
