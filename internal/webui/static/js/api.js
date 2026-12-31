// One call shape for the whole page: the origin it talks to, the errors
// it turns responses into, the read-only banner, and the toast.

import { lastEvent } from './events.js';
import { $ } from './dom.js';

// The page always talks to its own origin — both serving paths
// (`ochakai ui`, `ochakai serve-ui`) proxy /api/v1 with the right
// credentials (design doc 0006), so a configurable base URL could only
// break that. Opened as a plain file (development), it targets a local
// `ochakai serve`.
export const BASE = location.protocol.startsWith('http') ? location.origin : 'http://localhost:8080';

// READ_ONLY comes from the server's own answer rather than from anything
// configured here, so the page cannot disagree with the deployment it is
// pointed at (design doc 0040 §2.3).
export let READ_ONLY = null;

export function setReadOnly(on) {
  if (READ_ONLY === on) return;
  READ_ONLY = on;
  document.body.classList.toggle('read-only', on);
}

// Which posture the deployment is in is learned from /api/v1/stats
// rather than from a header (design doc 0087 §4): the wire is frozen at
// /api/v1 and a new header is not a response-only addition, while a
// field on a response schema is. It is asked for once, at startup,
// because the answer is a property of the deployment, not of a request.
export async function markPosture() {
  try {
    const s = await api('/api/v1/stats');
    document.body.classList.toggle('sandbox', s.sandbox === true);
    // The same mechanism for the mode beside it (design doc 0087): a
    // deployment that does not say what it is takes what you write. The
    // banners are separate because the sentence is — one says what you
    // write will be erased, the other says nobody here is who they say.
    document.body.classList.toggle('insecure-dev', s.insecure_dev === true);
    markCapabilities(s);
    markVersion(s.version);
  } catch (e) { /* a banner is not worth failing the page over */ }
}

// Which builds are answering, in the topbar beside the name (design doc
// 0087 §4's shape, applied to the question somebody asks once rather
// than to a posture). Two of them, because there are two: `ochakai
// serve` does not serve this page, so the build that handed the browser
// these files is always a different process from the one answering
// /api/v1, and the deploy tooling has a variable whose only purpose is
// to put them on different versions for one apply (`webui_image_tag`).
//
// One number while they agree — that number is both, and labelling it
// twice would spend the topbar on a distinction nobody has. Both, named,
// the moment they differ: that is the state the operating guide's first
// upgrade trap is about, and its damage (a web UI older than the API
// passes the delegation header through instead of stripping it, design
// doc 0064) is silent everywhere else.
//
// Neither side is guessed at. A server too old to carry the field and a
// page served by something that is not one of the two commands each go
// unnamed rather than assumed, and if that leaves nothing to say the
// element stays hidden, as it was before either half existed.
function markVersion(server) {
  const page = servedBy();
  if (!page && !server) return;
  const el = $('#ver');
  if (page && server && page !== server) {
    el.textContent = `UI ${page} / API ${server}`;
    el.title = 'UI とサーバーのバージョンが異なります。UI を更新してください';
    el.classList.add('differs');
  } else {
    // One of them, or the one that spoke. The label stays on when only
    // one side answered: an unlabelled number reads as the deployment's,
    // and half of one is not that.
    el.textContent = page && server ? server : `${page ? 'UI' : 'API'} ${page || server}`;
  }
  el.hidden = false;
}

// The build that served this page, written into the meta by `ochakai ui`
// / `ochakai serve-ui` as they served it. The token survives when the
// page is opened as a plain file, which is not a version — it is the one
// way this page is read by something that did not serve it.
const UI_VERSION_TOKEN = '__OCHAKAI_UI_VERSION__';

function servedBy() {
  const v = document.querySelector('meta[name="ochakai-ui-version"]')?.content || '';
  return v === UI_VERSION_TOKEN ? '' : v;
}

// What this deployment cannot do, and who gets told how to change it
// (design doc 0131).
//
// The capability is everybody's, because everybody is who a button that
// can only fail would have lied to — so the affordance goes away for
// every caller, the way the write affordances go away on a read-only
// deployment. The variable that turns it on is an operator's sentence,
// and it arrives only for a caller the server considers an
// administrator: **the page never decides who is who**, it renders what
// the answer carried (design doc 0130 §1). It is kept here and drawn on
// the files tab — the one place somebody meets the refusal — rather
// than as a page-wide banner.
export let FILES_VARIABLE = '';
// The Google OAuth client the page signs a person in with to read
// BigQuery as them — a query the agent proposed (design doc 0142 §4), or
// a schema to seed from (design doc 0148). Empty where the team web UI
// cannot: the agent still proposes, and the page shows the SQL for the
// person to run elsewhere.
export let AGENT_CLIENT = '';
// Whether the proxy in front runs such a query itself, as the person at
// the keyboard — `ochakai ui` does, and says so in the page's markup;
// the team web UI does not, and the page signs the person in instead.
export const PROXY_RUNS = document.querySelector('meta[name="ochakai-runs-queries"]')?.content === 'proxy';
// The project gcloud is set to there, which the page offers to bill the
// query to until the person names another. Empty where the proxy runs none.
export const PROXY_PROJECT = (PROXY_RUNS && document.querySelector('meta[name="ochakai-billing-project"]')?.content) || '';
// The project such a query is billed to, where the operator named one
// (OCHAKAI_BIGQUERY_PROJECT). Empty: the person names their own.
export let AGENT_PROJECT = '';
function markCapabilities(s) {
  // Absent is not "off". A server that predates the field answers
  // nothing here, and the page goes on offering what it always offered
  // — guessing would hide a working upload on every older deployment.
  // The agent is the other way round: off unless the answer says on
  // (design doc 0142 §5), so absent — an older server — offers nothing.
  document.body.classList.toggle('has-agent', s.agent?.enabled === true);
  AGENT_CLIENT = s.agent?.oauth_client_id || '';
  AGENT_PROJECT = s.agent?.bigquery_project || '';
  // The page reads BigQuery as the person where either way to do it is
  // here — the operator's OAuth client, or `ochakai ui`'s proxy — agent
  // or no agent: seeding from a schema asks no model (design doc 0148).
  document.body.classList.toggle('reads-bigquery', !!AGENT_CLIENT || PROXY_RUNS);
  // A caller who reads part of the bundle is told so by a scope on the
  // statistics; the root archive is beyond them (design doc 0134).
  document.body.classList.toggle('reads-whole-bundle', !s.scope);
  const files = s.files;
  if (!files || files.enabled !== false) return;
  document.body.classList.add('no-files');
  FILES_VARIABLE = files.variable || '';
}

// The archive is a representation of the bundle root, asked for with an
// Accept header (design doc 0046 §3.5) — and a plain <a href> cannot
// send one, so the download goes through fetch and a blob URL.
//
// That means the archive lands in the page's memory before it lands on
// disk, which a streaming <a download> would not have done. It is the
// price of the bundle having one address instead of an endpoint named
// after downloading, and it is bounded by what a curated knowledge base
// holds. A real backup belongs in CI, where `ochakai export` streams it
// (docs/guides/operating.md).
export async function downloadBundle(e) {
  e.preventDefault();
  const res = await fetch(BASE + '/api/v1/bundle/', { headers: { Accept: 'application/gzip' } });
  if (!res.ok) {
    toast(`エクスポートできませんでした。しばらくしてから、もう一度お試しください。(詳細: ${res.status})`, 6000);
    return;
  }
  const url = URL.createObjectURL(await res.blob());
  const a = document.createElement('a');
  a.href = url;
  a.download = 'ochakai-okf.tar.gz';
  a.click();
  URL.revokeObjectURL(url);
}

export async function api(path, opts = {}) {
  // Every call here wants the structured form. It matters at the paths
  // that serve a file by default — index.md and log.md are documents,
  // and this page asks for the listing behind them (design doc 0046
  // §§3.7-3.8).
  //
  // no-store because a concept's ETag covers its document and not its tier
  // or its files: a copy the browser kept would come back after a verify.
  // The server says so too, but not for the copies kept before it did.
  const init = { method: opts.method || 'GET', headers: { Accept: 'application/json' }, cache: 'no-store' };
  if (opts.raw !== undefined) {
    init.body = opts.raw; // raw bytes (file upload), no JSON envelope
  } else if (opts.doc !== undefined) {
    init.headers['Content-Type'] = 'text/markdown';
    init.body = opts.doc; // an OKF document — the one way to write knowledge
  } else if (opts.body !== undefined) {
    init.headers['Content-Type'] = 'application/json';
    init.body = JSON.stringify(opts.body);
  }
  if (opts.onlyIfAbsent) {
    init.headers['If-None-Match'] = '*';
  }
  // The version the caller read, echoed back so the write refuses rather
  // than overwrites when the concept moved under it (design doc 0030).
  if (opts.ifMatch) {
    init.headers['If-Match'] = opts.ifMatch;
  }
  // The answer as it is written, where the server can send one; JSON is
  // what a server from before that answers.
  if (opts.onEvent) init.headers.Accept = 'text/event-stream, application/json';
  if (opts.signal) init.signal = opts.signal;
  let res;
  try {
    res = await fetch(BASE + path, init);
  } catch (e) {
    if (opts.signal?.aborted) throw e; // the caller stopped it
    e.code = 'unreachable'; // no answer at all, so no code came with it
    throw e;
  }
  // A read-only deployment says so on every response (design doc 0040).
  // The page learns it from whatever request it made first and hides the
  // write affordances; a button that can only ever 403 is a lie.
  setReadOnly(res.headers.get('Ochakai-Read-Only') === 'true');
  if (!res.ok) {
    // Two halves, and the page must not confuse them: `error` is a
    // sentence for a person and may be reworded in any release
    // (docs/compatibility.md), `code` is the part to branch on. Anything
    // here that decides what to *do* reads err.code; err.message is only
    // ever shown, as the detail behind the page's own words (failed).
    let msg = res.status + ' ' + res.statusText, code = '';
    try {
      const text = await res.text();
      try {
        const body = JSON.parse(text);
        msg = body.error || text;
        code = body.code || '';
      } catch { msg = text || msg; }
    } catch { /* keep status text */ }
    const err = new Error(msg);
    err.code = code;
    err.status = res.status;
    throw err;
  }
  if (res.status === 204) return null;
  if (opts.onEvent && (res.headers.get('Content-Type') || '').startsWith('text/event-stream')) {
    return lastEvent(res.body, opts.onEvent);
  }
  const data = await res.json();
  // The version this read saw, for a later conditional write. It is the
  // ETag the server sent rather than the content hash rebuilt out of the
  // body: the header is the validator, and a page that reassembled it
  // would be a second opinion about quoting that nothing checks.
  //
  // Non-enumerable, so it does not appear in JSON.stringify, in for..in,
  // or in anything this page sends back.
  const etag = res.headers.get('ETag');
  if (etag && data && typeof data === 'object') {
    Object.defineProperty(data, 'etag', { value: etag });
  }
  return data;
}

// A file's bytes, as text. Not api(): that one speaks the JSON envelope
// every /api/v1 answer comes in, and a file is neither JSON nor an
// envelope — it is the object itself, served as what it sniffed as
// (design doc 0140). The caller draws the head of a text attachment
// with it, so a failure is not the page's problem: the card stands
// without a preview, exactly as it did before there were previews.
export async function fetchText(path) {
  const res = await fetch(BASE + path, { headers: { Accept: 'text/plain' } });
  if (!res.ok) throw new Error(res.status + ' ' + res.statusText);
  return res.text();
}

// ms is how long it stays. The default is sized for "保存しました。" —
// a sentence that is read in a glance and confirms what the reader
// already expected. A toast that reports a reinterpretation is neither
// (design doc 0113 §4): it names a line of the document and what the
// server made of it, so the caller asks for longer.
export function toast(msg, ms = 2200) {
  const t = $('#toast');
  t.textContent = msg;
  t.classList.add('show');
  clearTimeout(toast._t);
  toast._t = setTimeout(() => t.classList.remove('show'), ms);
}
