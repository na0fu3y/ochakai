// The concepts a person can attach to a question with an @ on the agent's
// page. The server resolves them (internal/agent/mention.go); this says
// when one is being named and how its id is written, by the same rules.

const AT = /(?:^|[^A-Za-z0-9._%+\-/@＠])[@＠]([^\s@＠"、。，！？!?]*)$/;

// mentionAt is the @ being typed at the caret — where it starts and what
// follows it — or null. An email address and a URL hold one that is not.
export function mentionAt(text, caret) {
  const m = AT.exec(text.slice(0, caret));
  return m && { start: caret - m[1].length - 1, word: m[1] };
}

// mentionText is what is typed for a concept. The server ends an id at a
// space or at a sentence's punctuation, so an id holding either is quoted.
export const mentionText = id => /[\s@＠?？!！。,、:：;；'“”「」『』()（）[\]【】<>`]|\.$/.test(id) ? `@"${id}"` : '@' + id;

// placeMention puts a concept's id where the @ was being typed, and says
// where the caret goes: after one space, which is what keeps the words
// that follow out of the id.
export function placeMention(text, caret, start, id) {
  const rest = text.slice(caret).replace(/^[ 　]/, '');
  const head = text.slice(0, start) + mentionText(id) + ' ';
  return { text: head + rest, caret: head.length };
}
