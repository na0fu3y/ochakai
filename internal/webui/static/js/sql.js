// Running a query the agent proposed, as the person reading it (design
// doc 0142 §4). The server runs nothing and never sees the token: the
// page signs the person in with Google, keeps the token in memory, and
// calls BigQuery itself. What the person may read is their own
// permission; what one query may cost is the cap below.

// read-only: a proposal is a SELECT, and a person granting this page
// more than reading would be granting it more than it uses.
const SCOPE = 'https://www.googleapis.com/auth/bigquery.readonly';

// What one query may bill. A proposal the person did not expect to be
// expensive fails with BigQuery's own message instead of running.
export const MAX_BYTES_BILLED = 10 * 1024 ** 3;
export const SCAN_CAP = fmtBytes(MAX_BYTES_BILLED).replace('.0 ', ' ');

// What travels back into the conversation. The agent needs the shape of
// the answer, not a dump: more than this is cut, and the message says so.
const MAX_ROWS = 50;
const MAX_CHARS = 8000;

// Where the person's billing project is remembered, per browser, when
// the operator named none (OCHAKAI_BIGQUERY_PROJECT). One key for both
// readers: the project a person may start a job in does not change with
// what the job is for.
const PROJECT_KEY = 'ochakai.bq-project';

// billingProject is the project a query is billed to: the operator's, or
// the one the person last named, or fallback — what gcloud is set to
// (PROXY_PROJECT) — or '' where they still have to name one.
export function billingProject(named, fallback) {
  if (named) return named;
  try { return localStorage.getItem(PROJECT_KEY) || fallback; } catch { return fallback; }
}

// rememberProject keeps the project a person ran a query in. The one that
// is offered anyway is not kept, so that a change to it is followed.
export function rememberProject(project, fallback) {
  try {
    if (project === fallback) localStorage.removeItem(PROJECT_KEY);
    else localStorage.setItem(PROJECT_KEY, project);
  } catch { /* for this run only */ }
}

let token = null; // { value, expires }

// signIn opens Google's consent screen in a popup and resolves with a
// token when oauth.html, on this origin, hands one back. No script from
// Google is loaded, so the page's script-src stays 'self' (design doc
// 0094 §1).
export function signIn(clientId) {
  if (token && token.expires > Date.now() + 60_000) return Promise.resolve(token.value);
  const state = crypto.randomUUID();
  const url = 'https://accounts.google.com/o/oauth2/v2/auth?' + new URLSearchParams({
    client_id: clientId,
    redirect_uri: location.origin + '/oauth.html',
    response_type: 'token',
    scope: SCOPE,
    include_granted_scopes: 'true',
    state,
  });
  const popup = window.open(url, 'ochakai-oauth', 'width=480,height=640');
  if (!popup) return Promise.reject(new Error('ポップアップがブロックされたため、Google にログインできません。このサイトのポップアップを許可して、もう一度実行してください。'));
  return new Promise((resolve, reject) => {
    const done = (fn, v) => { clearInterval(watch); window.removeEventListener('message', onMessage); fn(v); };
    const onMessage = e => {
      if (e.origin !== location.origin || e.data?.kind !== 'ochakai-oauth' || e.data.state !== state) return;
      if (e.data.error || !e.data.token) return done(reject, new Error(`Google にログインできませんでした。もう一度お試しください。(詳細: ${e.data.error || 'トークンなし'})`));
      token = { value: e.data.token, expires: Date.now() + e.data.expiresIn * 1000 };
      done(resolve, token.value);
    };
    window.addEventListener('message', onMessage);
    // A popup that closes without a token is either the person closing it
    // or Google refusing this origin (redirect_uri_mismatch) — the page
    // cannot tell which, so the message names what an operator would fix.
    const watch = setInterval(() => {
      if (popup.closed && !token) done(reject, new Error(`ログイン画面が閉じられたため、Google にログインできませんでした。redirect_uri_mismatch と表示された場合は、${location.origin} を OAuth クライアントに登録するよう管理者に依頼してください。`));
    }, 500);
  });
}

// hasToken says whether a query can run without asking Google again. A
// sign-in opens a popup, and a browser lets a popup open only from a
// click: a query the page runs by itself runs only while this holds.
export function hasToken() {
  return !!token && token.expires > Date.now() + 60_000;
}

// run executes one query in the named billing project and waits for it
// (up to about a minute) — jobs.query answers at once for a small query
// and hands back a job to poll for a slow one. With no token it goes to
// the same paths on this origin, where `ochakai ui` runs it as the person
// and adds the credential itself. An aborted signal ends the wait, not the
// job: cancelling one takes more than the read-only scope. job is where
// the result can be read from again, in the shape a turn keeps it.
export async function run(tok, project, query, signal) {
  const at = new Date().toISOString();
  const { r } = await start(tok, project, query, MAX_ROWS, signal);
  const ref = r.jobReference;
  return { ...shown(r), job: ref?.jobId ? { project: ref.projectId || project, location: ref.location || '', id: ref.jobId, at } : null };
}

// reread is the result of a query that already ran, read from its job
// with the reader's own permission: nothing runs and nothing is billed.
// BigQuery keeps a result for a time only, so it can be gone; that and a
// reader who may not see it come as an error marked gone.
export async function reread(tok, job) {
  let r;
  try {
    r = await caller(tok, job.project)(`/queries/${encodeURIComponent(job.id)}?` + new URLSearchParams({
      location: job.location || '', timeoutMs: '10000', maxResults: String(MAX_ROWS),
    }), { method: 'GET' });
  } catch (e) {
    e.gone = e.status === 403 || e.status === 404;
    throw e;
  }
  if (!r.jobComplete) throw new Error('クエリがまだ完了していません。');
  return { ...shown(r), job };
}

// shown is the part of BigQuery's answer the page draws and the agent
// reads.
function shown(r) {
  const schema = r.schema?.fields || [];
  const fields = schema.map(f => f.name);
  const types = schema.map(f => (f.mode === 'REPEATED' ? 'REPEATED' : f.type));
  const rows = (r.rows || []).map(row => row.f.map((c, i) => cell(c.v, types[i])));
  return { fields, types, rows, total: Number(r.totalRows || rows.length), bytes: Number(r.totalBytesProcessed || 0) };
}

// runAll is run for a result the page reads whole rather than shows —
// a dataset's schema listing (design doc 0148) — paging through every
// row up to limit, and refusing past it rather than returning a part: a
// listing cut short looks exactly like a smaller dataset (seed.go's
// seedTruncationNote is the same lesson). Rows come back as objects
// keyed by column name, with BigQuery's own values.
export async function runAll(tok, project, query, limit) {
  const { r: first, call } = await start(tok, project, query, 10000);
  const total = Number(first.totalRows || 0);
  if (total > limit) throw new Error(`結果が ${total} 行で上限の ${limit} 行を超えたため、読み込めません。テーブルを 1 つ指定するか、events_* のように前方一致で絞り込んでください。`);
  const fields = (first.schema?.fields || []).map(f => f.name);
  const out = [];
  const take = r => (r.rows || []).forEach(row => out.push(Object.fromEntries(row.f.map((c, i) => [fields[i], c.v]))));
  take(first);
  const job = first.jobReference;
  for (let page = first.pageToken; page;) {
    const r = await call(`/queries/${encodeURIComponent(job.jobId)}?` + new URLSearchParams({
      location: job.location || '', pageToken: page, maxResults: '10000',
    }), { method: 'GET' });
    take(r);
    page = r.pageToken;
  }
  return { rows: out, bytes: Number(first.totalBytesProcessed || 0) };
}

function caller(tok, project, signal) {
  const base = `${tok ? 'https://bigquery.googleapis.com' : ''}/bigquery/v2/projects/${encodeURIComponent(project)}`;
  return async (path, init) => {
    const headers = { 'Content-Type': 'application/json' };
    if (tok) headers.Authorization = 'Bearer ' + tok;
    const res = await fetch(base + path, { ...init, headers, signal });
    const body = await res.json().catch(() => ({}));
    signal?.throwIfAborted();
    if (!res.ok) throw Object.assign(new Error(body.error?.message || `BigQuery ${res.status}`), { status: res.status });
    return body;
  };
}

async function start(tok, project, query, maxResults, signal) {
  const call = caller(tok, project, signal);
  let r = await call('/queries', {
    method: 'POST',
    body: JSON.stringify({ query, useLegacySql: false, maximumBytesBilled: String(MAX_BYTES_BILLED), timeoutMs: 20000, maxResults }),
  });
  for (let i = 0; !r.jobComplete && i < 6; i++) {
    const job = r.jobReference;
    r = await call(`/queries/${encodeURIComponent(job.jobId)}?` + new URLSearchParams({
      location: job.location || '', timeoutMs: '10000', maxResults: String(maxResults),
    }), { method: 'GET' });
  }
  if (!r.jobComplete) throw new Error('クエリが 1 分以内に完了しなかったため、結果を取得できませんでした。条件を絞って、もう一度実行してください。');
  return { r, call };
}

function cell(v, type) {
  if (v === null || v === undefined) return 'NULL';
  // BigQuery hands a TIMESTAMP back as seconds since the epoch, which
  // neither a person nor the agent reads as a time.
  if (type === 'TIMESTAMP' && /^-?[\d.]+(E\d+)?$/i.test(v)) {
    return new Date(Number(v) * 1000).toISOString().replace('T', ' ').replace(/\.000Z$|Z$/, ' UTC');
  }
  if (typeof v === 'object') return JSON.stringify(v);
  return String(v).replace(/[\t\n]/g, ' ');
}

// asMessage is the result as the person's next message: what ran and
// the rows as tab-separated text the agent can read. The project is not
// said — it bills the query and changes nothing the agent reads from it.
// When it ran is, because a conversation can be taken up again on another
// day, with data that has moved since. before is when the same query ran
// earlier, for one run again because that result is gone: it stands in the
// heading, which the server keeps, and what to make of it after the rows.
export function asMessage(query, res, before) {
  let table = [res.fields.join('\t'), ...res.rows.map(r => r.join('\t'))].join('\n');
  let cut = res.rows.length < res.total;
  if (table.length > MAX_CHARS) { table = table.slice(0, MAX_CHARS); cut = true; }
  return `実行 SQL(${res.job ? `${ranAt(res.job)} に実行、` : ''}${before ? `前回は ${utc(before)} に実行、` : ''}${fmtBytes(res.bytes)} 読み取り)\n\n`
    + '```sql\n' + query + '\n```\n\n'
    + `結果(全 ${res.total} 行${cut ? '、先頭だけ' : ''}):\n\n` + '```\n' + table + '\n```'
    + (before ? `\n\nこの SQL は、前回の結果が残っていないため、もう一度実行したものです。前の答えの数字は、前回(${utc(before)})の時点のものです。今回の結果と比べ、違いがあれば、両方の数字を実行日時と並べて答えてください。前回の数字が会話に無ければ、比べられないと答えてください。` : '');
}

// utc is a time as the agent is told one: in UTC, as today's date is.
const utc = at => `${new Date(at).toISOString().slice(0, 16).replace('T', ' ')} UTC`;
const ranAt = job => utc(job.at);

// withoutRows is a query that ran in a conversation taken up again, as
// the message goes back to the agent: the turn kept the query and not its
// result, and the agent is told so rather than left to guess the numbers.
export function withoutRows(text, job) {
  return `${text}\n\n結果: 会話を再開したため、ここにはありません。この SQL は${job ? ` ${ranAt(job)} に` : ''}実行済みで、そのあとの答えは結果を読んで書かれています。`;
}

// asFailure is a query that did not run, as the person's next message:
// the SQL and what BigQuery said, so the agent can correct it. before is
// as asMessage takes it.
export function asFailure(query, err, before) {
  return `実行できませんでした${before ? `(前回は ${utc(before)} に実行)` : ''}\n\n` + '```sql\n' + query + '\n```\n\nエラー: ' + err.message;
}

// queryIn reads the query back out of a message asMessage or asFailure
// wrote, or null for one a person wrote. A turn kept before conversations
// were holds the head of the message only, so the query may be cut; whole
// says whether it ends.
export function queryIn(text) {
  const m = /^(?:実行 SQL\([^\n]*\)|(実行できませんでした)(?:\([^\n]*\))?)\n\n```sql\n([\s\S]*?)(\n```|$)/.exec(text);
  return m && { query: m[2], failed: !!m[1], whole: !!m[3] };
}

// beforeIn is when the query had run before, in a message about one run
// again, or ''.
export function beforeIn(text) {
  const m = /^(?:実行 SQL|実行できませんでした)\([^\n]*前回は (\d{4}-\d\d-\d\d) (\d\d:\d\d) UTC に実行/.exec(text);
  return m ? `${m[1]}T${m[2]}:00Z` : '';
}

// errorIn is what BigQuery said in a message asFailure wrote.
export function errorIn(text) {
  return /\n```\n\nエラー: ([\s\S]*)$/.exec(text)?.[1] || '';
}

// The server refuses a conversation carrying more text than this
// (internal/agent). A conversation that runs a few queries reaches it on
// the results it carries back rather than on anything a person wrote, so
// fold drops the oldest results first — keeping the SQL that produced
// each, and the newest result whole — until the conversation fits. What
// the agent concluded from a folded result is still in its own answer.
export const MAX_CONVERSATION_BYTES = 64 << 10;
const FOLDED = '結果: 会話の長さの上限のため省きました。この SQL は実行済みで、そのあとの答えは結果を読んで書かれています。';

// fold takes the conversation as it will be sent — {role, text, result}
// where result marks a message asMessage wrote — and returns it with as
// many of the older results folded as it takes to fit in max bytes.
export function fold(msgs, max = MAX_CONVERSATION_BYTES) {
  const enc = new TextEncoder();
  const out = msgs.map(m => ({ ...m }));
  let size = out.reduce((n, m) => n + enc.encode(m.text).length, 0);
  const results = out.flatMap((m, i) => (m.result ? [i] : [])).slice(0, -1);
  for (const i of results) {
    if (size <= max) break;
    const folded = out[i].text.replace(/\n\n結果\(全 [\s\S]*$/, '\n\n' + FOLDED);
    size += enc.encode(folded).length - enc.encode(out[i].text).length;
    out[i].text = folded;
  }
  return out;
}

export function fmtBytes(n) {
  const u = ['B', 'KB', 'MB', 'GB', 'TB'];
  let i = 0;
  while (n >= 1024 && i < u.length - 1) { n /= 1024; i++; }
  return `${n.toFixed(i ? 1 : 0)} ${u[i]}`;
}
