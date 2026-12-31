// A conversation longer than the server takes in one call. The model sees
// only what a call carries, so the page is what shortens it: the
// older part goes as a summary the agent wrote, and the recent part as it
// was. The page keeps the whole conversation and goes on showing it.
//
// The summary is kept on the agent's turn it reaches (turn.digest), so
// there is one list to save and one to end.

import { fold, MAX_CONVERSATION_BYTES } from './sql.js';

// The server refuses a conversation longer than this (internal/agent).
export const MAX_TURNS = 40;
// Text past this is shortened. Below the server's own limit
// (MAX_CONVERSATION_BYTES), because the answer that comes back joins what
// has to be sent to summarise it.
const ROOM = 48 << 10;
// How many of the newest messages go as they were, and how few may where
// that many are too long themselves.
const KEPT = [6, 1];
// What a summary is taken to need when deciding where it ends.
const DIGEST_BYTES = 6 << 10;

const HEAD = 'ここまでの会話の要約です。定義や条件を根拠にするときは、要約からではなく、その id のナレッジを読み直してから答えます。\n\n';
const COMMAND_DONE = 'この依頼についてここまでに分かったことは、上の要約にあります。';

// ASK is the message that asks for the summary. A definition the summary
// restates has lost its source, so the ids and their trust are what it is
// asked to keep.
export const ASK = `ここまでの会話を要約してください。この要約は、続きの質問に答えるとき、会話の代わりに読まれます。新しく調べたり、SQL を提案したりせず、会話にあることだけを 1500 字以内で書いてください。

- 質問した人が知りたいことと、指定した条件(期間、対象、除外するもの)
- 答えたことと、その根拠にしたナレッジの id と trust。本文の書き写しは不要
- SQL の結果のうち、答えに使った数字と、その条件と実行日時。SQL のコードブロックは入れない
- 書いた draft と修正案の id
- まだ答えていないことと、確かめられなかったこと`;

const size = msgs => new TextEncoder().encode(msgs.map(m => m.text).join('')).length;
const digested = turns => turns.findLastIndex(t => t.digest);

// A proposal travels back as part of the agent's own message, so the
// model reads what it asked for beside what came back.
const message = t => ({
  role: t.role,
  text: t.sql ? `${t.text}\n\n\`\`\`sql\n${t.sql.query}\n\`\`\`` : t.text,
  result: !!t.sqlResult && !t.rowless,
});

// outbound is the conversation as it is sent. The opening question stays
// first, because the server keeps it as what was asked. A slash command
// stays too: the server hands the agent the procedure the newest one
// calls, and a summary of the request would call nothing.
export function outbound(turns) {
  const at = digested(turns);
  if (at < 0) return turns.map(message);
  const command = turns.slice(1, at).findLast(t => t.role === 'user' && /^\s*[/／]\S/.test(t.text));
  return [
    message(turns[0]),
    { role: 'agent', text: HEAD + turns[at].digest },
    ...(command ? [message(command), { role: 'agent', text: COMMAND_DONE }] : []),
    ...turns.slice(at + 1).map(message),
  ];
}

const fits = turns => {
  const msgs = outbound(turns);
  return msgs.length <= MAX_TURNS && size(fold(msgs, ROOM)) <= ROOM;
};

// asks is whether the summary of turns can be asked for in one call.
const asks = turns => {
  const msgs = [...outbound(turns), { role: 'user', text: ASK }];
  return msgs.length <= MAX_TURNS && size(fold(msgs)) <= MAX_CONVERSATION_BYTES;
};

const summarised = (turns, at) => turns.map((t, i) => (i === at ? { ...t, digest: 'x'.repeat(DIGEST_BYTES) } : t));

// digestAt is the turn the next summary should reach before turns can be
// sent, or -1: the conversation fits, or no summary would make it fit and
// the server's own refusal is the better answer. A conversation taken up
// again can be longer than one call summarises; it is then summarised a
// stretch at a time, each summary starting from the one before it.
export function digestAt(turns) {
  if (fits(turns)) return -1;
  const from = digested(turns);
  const last = turns.slice(0, -1).findLastIndex(t => t.role === 'agent');
  if (last <= from || !fits(summarised(turns, last))) return -1;
  let at = -1;
  for (const kept of KEPT) {
    at = turns.slice(0, -kept).findLastIndex((t, i) => i > from && t.role === 'agent' && asks(turns.slice(0, i + 1)));
    if (at >= 0 && fits(summarised(turns, at))) return at;
  }
  return at;
}
