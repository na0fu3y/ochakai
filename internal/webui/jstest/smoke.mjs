// A browser smoke over the served page: every route renders, and nothing
// throws on the way. This is the test the module split was made for — a
// module that fails to load leaves a blank panel and a console error,
// and until there was a browser in the loop neither was visible to CI.
//
// Driven over the Chrome DevTools Protocol with Node's own WebSocket, so
// the whole harness is this file and cdp.mjs: no package.json, no
// lockfile, no node_modules in a Go repository. What it needs is a browser and a
// running `ochakai ui`, and it says which one is missing.
//
//   node internal/webui/jstest/smoke.mjs http://127.0.0.1:8098
//
// The concepts it looks for are examples/demo's, which is what CI
// imports before running this.

import { consoleErrors, findBrowser, launch, reachable, sleep } from './cdp.mjs';

const BASE = (process.argv[2] || 'http://127.0.0.1:8098').replace(/\/+$/, '');
// A missing browser or a server that never came up is a skip on a laptop
// and a failure in CI, where a silent skip is a green run that tested
// nothing. CI sets this; nothing else does.
//
// The name sits under OCHAKAI_TEST_, the half of the namespace this
// repository's harness keeps (design doc 0112 §4): a start refuses every
// other OCHAKAI_ variable it does not read, and one of the smoke's own
// would have stopped the server this file exists to drive the moment
// somebody exported it a step earlier.
const REQUIRED = !!process.env.OCHAKAI_TEST_SMOKE_REQUIRED;

function unavailable(why) {
  console.error('smoke: ' + why + (REQUIRED ? '' : '; skipping'));
  process.exit(REQUIRED ? 1 : 0);
}

const browser = findBrowser();
if (!browser) unavailable('no chromium found (set $CHROME)');
if (!await reachable(BASE + '/')) {
  unavailable(`nothing serving the UI at ${BASE} (start \`ochakai ui\`)`);
}

const { evalJS, events, kill } = await launch(browser);

// Every view renders from a fetch, so there is nothing synchronous to
// wait for — and a fixed sleep is the wrong answer to that. It has to be
// long enough for the slowest machine that will ever run this, which
// makes it both slow everywhere else and still a race: the first version
// of this file slept 1.2s per navigation, passed on a warm laptop, and
// failed in CI on the sidebar, whose entries arrive one round trip after
// the view's. So each check waits for its own condition instead, and
// only gives up at a deadline.
const DEADLINE_MS = 20_000;

async function waitFor(expression) {
  const until = Date.now() + DEADLINE_MS;
  for (;;) {
    const v = await evalJS(expression);
    if (v) return v;
    if (Date.now() > until) return v;
    await sleep(100);
  }
}

// The view is emptied before navigating, so waiting for content cannot
// be satisfied by the previous route's: a hash change re-renders into
// the same element, and without this every wait after the first would
// return immediately on stale markup.
async function go(hash) {
  await evalJS(`(() => { const v = document.querySelector('#view'); if (v) v.innerHTML = ''; })()`);
  await evalJS(`location.href = ${JSON.stringify(BASE + '/' + hash)}`);
}

const json = v => JSON.stringify(v);
// In parentheses, so that what a check appends reads the text: without
// them `.includes` belonged to the '' and any text at all passed.
const textOf = sel => `((document.querySelector(${json(sel)}) || {}).textContent || '')`;
const countOf = sel => `document.querySelectorAll(${json(sel)}).length`;

const failed = [];

// detail is asked for only on failure — it costs two round trips, and a
// passing run should not pay for a sentence nobody prints.
async function check(name, ok, detail) {
  console.log((ok ? 'ok   ' : 'FAIL ') + name + (ok || !detail ? '' : '\n     ' + await detail()));
  if (!ok) failed.push(name);
}

// What was on screen instead. The run that produced the failure is gone
// by the time anybody reads the log, so it has to say.
async function shown() {
  const body = await evalJS(`(document.querySelector('#view') || {}).textContent || ''`);
  const tree = await evalJS(`(document.querySelector('#tree') || {}).textContent || ''`);
  return `gave up after ${DEADLINE_MS} ms — #view held ${body.length} characters, #tree held ${tree.length}`;
}

// The walk is wrapped because a page broken early makes every later step
// throw on an element that is not there — and the most useful check of
// all is the last one, which names the module that failed to load. A
// stack trace here would replace it with a symptom.
try {
  await go('#/');
  await check('the page boots', await waitFor(`document.title === 'ochakai'`), shown);
  const rendered = await waitFor(`${textOf('#view')}.length > 100`);
  await check('the home page renders', rendered, shown);
  // Nothing below can pass if the first view never drew, and each of
  // them would spend the full deadline discovering that. Stop, so the
  // error tally — which names the module — is what the log ends on.
  if (!rendered) throw new Error('the first view never rendered; the rest of the walk is skipped');
  // The entries come from one listing, narrowed on the page.
  await check('the home page lists its words',
    await waitFor(`${countOf('#home-list .words .title[href^="#/k/"]')} > 0`), shown);
  await evalJS(`document.querySelector('[data-kind=""]').click()`);
  await check('and everything, when asked', await waitFor(`${countOf('#home-list .words li')}
    === +document.querySelector('[data-kind=""] .count').textContent`), shown);
  // A directory is `.node` and a concept is `.tree-entry`; a
  // corpus may legitimately have none of the second, so asking for both
  // is what "the tree drew something" means. Asking only for
  // `.tree-entry` passed on a development database with concepts left at
  // the root and could never have passed on a fresh import of
  // examples/demo, where every concept lives in a directory.
  await check('the sidebar tree loads',
    await waitFor(`${countOf('#tree .node, #tree .tree-entry')} > 0`), shown);
  // And it is the tree, not the banner it draws when its own fetch fails
  // — which is caught, so it reaches no console and no other check.
  // Asked once rather than waited for: the wait above already settled,
  // and a banner is a state the tree stays in.
  await check('the tree is a tree, not an error banner',
    (await evalJS(countOf('#tree .error-banner'))) === 0,
    () => evalJS(`(document.querySelector('#tree') || {}).textContent || ''`));

  // A deployment with authentication off says so on the page, and one
  // that does not says nothing. Asserted against what the API answers
  // rather than against CI's own posture, so the check means the same
  // thing wherever this is pointed: the banner is up exactly when the
  // deployment admits it is insecure. Both directions matter — a banner
  // that is always on is a banner nobody reads.
  const insecure = (await (await fetch(BASE + '/api/v1/stats')).json()).insecure_dev === true;
  await check(`the dev banner is ${insecure ? 'up' : 'absent'}, as /stats says`,
    await waitFor(`(() => {
      const n = document.querySelector('.dev-note');
      return !!n && (getComputedStyle(n).display !== 'none') === ${insecure};
    })()`), shown);

  // And it costs the page nothing. The shell is a two-column grid, and a
  // banner shown as a sibling of <main> was a third grid item: it took
  // the content cell, the view was placed in the sidebar's column one
  // row down, and a sticky sidebar covered it — a dev or sandbox
  // deployment served an empty-looking page on every desktop screen.
  // Every check around this one passed throughout, because all of it was
  // still in the DOM. Geometry is the only thing that says otherwise, so
  // this asks where the view actually is.
  await check('the view is beside the sidebar, not under it',
    await waitFor(`(() => {
      const v = document.querySelector('#view').getBoundingClientRect();
      const side = document.querySelector('.sidebar').getBoundingClientRect();
      if (v.width < 400) return false;
      // The narrow layout stacks them, which is its own correct answer.
      if (getComputedStyle(document.querySelector('.shell')).display !== 'grid') {
        return v.top >= side.bottom - 1;
      }
      return v.left >= side.right - 1;
    })()`), () => evalJS(`JSON.stringify({
      view: document.querySelector('#view').getBoundingClientRect(),
      sidebar: document.querySelector('.sidebar').getBoundingClientRect(),
    })`));

  // Folded, the column keeps the places: the count of what waits and the
  // way to it are not put away with the tree.
  await check('the folded sidebar still leads to the places',
    await waitFor(`(() => {
      const press = () => document.querySelector('#side-toggle').click();
      const side = document.querySelector('.sidebar'), was = side.offsetWidth;
      press();
      const strip = side.offsetWidth < was / 2 && !document.querySelector('.side-body').offsetWidth
        && [...document.querySelectorAll('#sections a:not(.agent-only)')].every(a => a.offsetWidth >= 24 && a.offsetWidth <= side.offsetWidth);
      press();
      return strip && side.offsetWidth === was;
    })()`), shown);

  await go('#/search');
  // Guarded rather than assumed: on a page that did not finish loading
  // there is no box to type in, and the failure worth printing is the
  // one below, not a TypeError from the test's own typing.
  await waitFor(`!!document.querySelector('#q')`);
  await evalJS(`(() => { const q = document.querySelector('#q'); if (!q) return;
    q.value = 'revenue'; q.dispatchEvent(new Event('input', { bubbles: true })); })()`);
  await check('search returns hits', await waitFor(`${countOf('#results .card')} > 0`), shown);

  // examples/demo is a bundle, so every concept in it arrived as one:
  // the document claims who generated it and who confirmed it, and an
  // import rules on nothing (design doc 0009 §3.2) — so the claim is kept
  // beside the concept as `x-ochakai-received` (0046 §2.2) and the trust tier stays
  // unverified. Both halves are asserted, because a line that drew the
  // claim *as* the ledger would be the bug worth catching.
  //
  // insights/reading-revenue rather than metrics/revenue: the setup rules
  // on that one deliberately, so the review page has a trend to draw, and
  // its chip would make the second check pass for the wrong reason. This
  // one is also claimed by two different people — generated by sato,
  // confirmed by tanaka — so the grouping is exercised as well as the
  // claim.
  //
  // Asserted on the person the bundle names, who appears nowhere else on
  // the page: the ledger's own line names whoever ran the import.
  await go('#/k/insights/reading-revenue');
  const opened = t => waitFor(`!!document.querySelector('.place [data-pane=${json(t)}]')`);
  const pane = t => evalJS(`document.querySelector('.place [data-pane=${json(t)}]').click()`);
  const back = () => evalJS(`document.querySelector('.pane-top [data-pane="overview"]').click()`);
  // Asked before the record is opened: it is the page a reader lands on
  // that must not carry the mark.
  await check('a claim in a bundle does not move the trust tier',
    await waitFor(`${textOf('#view')}.includes('売上の読み方')
      && ${textOf('#standing')}.includes('まだ誰も検証していません')
      && !document.querySelector('.sheet-head .verified-mark')`), shown);
  await opened('record');
  await pane('record');
  await check('an imported concept shows what its bundle claimed',
    await waitFor(`${textOf('#received-line')}.includes('tanaka@example.co.jp')
      && ${textOf('#received-line')}.includes('取り込み元の記録')`), shown);

  await go('#/k/metrics/revenue');
  await check('a concept renders', await waitFor(`${textOf('#view h1')}.includes('売上')`), shown);
  // The name stays where it is whatever is open under it.
  const nameAt = `(() => { const left = q => Math.round(document.querySelector(q).getBoundingClientRect().left);
    return [left('.sheet-head h1') - left('.place .crumbs'), getComputedStyle(document.querySelector('.sheet-head h1')).fontSize].join(); })()`;
  await opened('files');
  const named = await evalJS(nameAt);
  await pane('files');
  await waitFor(`!!document.querySelector('.pane-top')`);
  const then = await evalJS(nameAt);
  await check('its name stands on the line of the path, in every view',
    named.startsWith('0,') && then === named, () => `${named} and then ${then}`);
  await back();
  await check('its body renders as markdown', await waitFor(`${countOf('#view .md *')} > 0`), shown);

  // examples/demo's metrics/revenue cites a source with a footnote, which
  // is the notation `sources[].id` exists for. Two things have to be
  // true: it is drawn as a footnote, and following the marker stays on
  // the concept — the router owns "#/" routes, and an in-page anchor is
  // not one.
  await check('a footnote is drawn as a footnote',
    await waitFor(`${countOf('#view .md:not(.desc) .fnref a')} > 0`), shown);
  await evalJS(`document.querySelector('#view .md:not(.desc) .fnref a').click()`);
  // Asserted on something only the detail view draws. "the text still
  // says Revenue" is not that: the home page lists the concept too, so
  // the first version of this check passed against a build with the
  // router guard removed.
  await check('following a footnote marker stays on the concept',
    await waitFor(`location.hash.startsWith('#fn-')
      && !!document.querySelector('#view .md:not(.desc) .footnotes')`), shown);

  // The other half of that citation. The footnote above carries the
  // writer's own line; what the line stands on — the address, and when
  // anybody last touched it — is `sources[].id`'s row, and its pane is
  // where it is legible rather than as YAML in the document's.
  //
  // Asserted on the address, because that is the part no other pane
  // shows: the title is also the footnote's text, so a check on it would
  // pass against a pane that drew nothing of its own. The row is read out
  // of the document by POST /api/v1/frontmatter (design doc 0130 §3.3),
  // so this is also the assertion that the page never parses YAML and
  // still shows the fields.
  await pane('sources');
  await check('a source is drawn as a row, not as YAML',
    await waitFor(`${textOf('#tab-body')}.includes('wiki.example.co.jp/finance/revenue-recognition')
      && ${textOf('#tab-body')}.includes('[^rev-policy]')`), shown);

  // The two directions of the graph are in two places: what this body
  // points at is beside its sources, and what points at it is under the
  // text, where somebody who has read it looks for how to use it.
  await check('the same pane draws what this concept points at',
    await waitFor(`!!document.querySelector('#tab-body > .card a[href$="/insights/reading-revenue"]')`), shown);
  await back();
  await check('and what points at it is under the text',
    await waitFor(`${textOf('#linked-sec')}.includes('リンク元')
      && ${countOf('#linked-sec .card')} > 0`), shown);
  // The files pane threw on opening and left the overview on screen under
  // its name, so it is asserted on something only it draws: how a file is
  // written in the body, which a deployment that keeps no files hides but
  // still has in the page.
  await pane('files');
  await check('the files pane opens',
    await waitFor(`${textOf('#tab-body')}.includes('](revenue/')`), shown);
  await back();

  // The status picker, driven end to end. It is here because this is the
  // check that would have caught what the picker shipped broken from
  // v0.21.0 to v0.27.4: applyStatus threw a ReferenceError on its first
  // line, its own handler caught it and turned it into a toast, and so
  // there was no console error and no blank panel — every check above
  // this line passed while the one control that writes changed nothing.
  //
  // It is the only write the smoke makes, and it is put back: flipped to
  // the other value and flipped again, asserting the badge each way,
  // because a picker that always redraws the same pill would pass a
  // one-way check. The concept keeps an explicit `status:` line it may
  // not have had (the value it names is the one it started with), which
  // is what a throwaway database is for.
  const status0 = await waitFor(`(document.querySelector('#act-status') || {}).value`);
  // A native <select> opens no popup under CDP, so the picker is driven
  // the way the page hears it: set the value, then say it changed.
  const flip = t => evalJS(`(() => { const s = document.querySelector('#act-status');
    if (!s) return false;
    s.value = ${json(t)};
    s.dispatchEvent(new Event('change', { bubbles: true }));
    return true; })()`);
  // Asserted on the pill's class rather than its text: the transparent
  // select over it puts every option's label in textContent, so the text
  // says draft, stable and deprecated whatever the concept is.
  const shows = t => `!!document.querySelector('.badge.status-pick.' + ${json(t)})`;
  // A failure here is reported by the page, not by the console, so the
  // toast is what the log should carry: it is where "conceptURL is not
  // defined" was, all along, for anybody who had thought to look.
  const toasted = async () =>
    (await evalJS(`(document.querySelector('#toast') || {}).textContent || ''`)) || await shown();
  if (await evalJS(`document.body.classList.contains('read-only')`)) {
    console.log('skip the status picker: this deployment is read-only');
  } else {
    const other = status0 === 'draft' ? 'stable' : 'draft';
    await flip(other);
    const changed = await waitFor(shows(other));
    await check('the status picker writes the change', changed, toasted);
    await flip(status0);
    // Only asked when the first flip landed: against a picker that
    // changes nothing, "it went back" is true of a badge that never
    // left, and a hollow ok under a FAIL reads as a partial success.
    if (changed) {
      await check('and the change can be put back', await waitFor(shows(status0)), toasted);
    }
  }

  // Going back to a past version. The rows are the ledger's, the document
  // the editor opens on is what the server says a write of it would store
  // — so the lines it owns (who generated it, who confirmed it) must not
  // be in the box; what the demo bundle claimed is the document's and
  // stays. Opened and not saved: the picker above is still the
  // only write this makes. Asked only where the history has a second
  // version, which on CI's database the picker has just made sure of.
  if (await evalJS(`document.body.classList.contains('read-only')`)) {
    console.log('skip going back to a version: this deployment is read-only');
  } else {
    await go('#/k/metrics/revenue');
    await waitFor(`!!document.querySelector('.place a[href="#/log/of/metrics/revenue"]')`);
    await evalJS(`document.querySelector('.place a[href="#/log/of/metrics/revenue"]').click()`);
    await check('a past version offers a way back to it',
      await waitFor(`${countOf('#view a[href^="#/restore/"]')} > 0`), shown);
    await evalJS(`(() => { const a = [...document.querySelectorAll('#view a[href^="#/restore/"]')].pop();
      if (a) a.click(); })()`);
    await check('and it opens in the editor, without the keys the server owns',
      await waitFor(`!!document.querySelector('#restoring') && (() => {
        const d = (document.querySelector('#e-doc') || {}).value || '';
        return d.includes('type: Metric') && !/^(generated|verified|x-ochakai-created-by):/m.test(d);
      })()`), async () => evalJS(`(document.querySelector('#e-doc') || {}).value || document.querySelector('#view').textContent`));
  }

  // The directory's history, and the narrowing: only the counts and the
  // rows move, so the address stays.
  await go('#/log/in/metrics');
  await check('a directory has its history by day',
    await waitFor(`${countOf('#log-rows .log-day li')} > 0 && ${textOf('#view h1')} === 'metrics の履歴'`), shown);
  await evalJS(`document.querySelector('[data-kind="changes"]').click()`);
  await check('and it narrows to what was written',
    await waitFor(`document.querySelector('[data-kind="changes"]').getAttribute('aria-pressed') === 'true'
      && ${countOf('#log-rows .log-day li')} > 0 && ${countOf('#log-rows .stamp')} === 0`), shown);

  // The panel takes the place of the block in the body, so a page that
  // drew both, or neither, would still render.
  await go('#/k/computations/revenue-drivers');
  await check('a computation shows its text once, and the values it takes',
    await waitFor(`${countOf('#view .code-panel pre')} === 1 && ${countOf('#view .md pre')} === 1
      && ${textOf('#view')}.includes('from_month') && ${textOf('#view')}.includes('渡す値')`), shown);

  // What nobody should use is out of the list's way but counted, and its
  // page says why: the reason is in the document, not in the summary the
  // page starts from.
  await go('#/dir/computations');
  await check('a directory folds what is deprecated under one line',
    await waitFor(`${textOf('#view details.retired:not([open]) summary')}.replace(/\\s+/g, ' ').includes('非推奨 1 件')`), shown);
  await go('#/k/computations/monthly-bookings');
  await check('a deprecated concept says why, and leads to what replaced it',
    await waitFor(`${textOf('#view')}.includes('非推奨です。') && ${textOf('#view')}.includes('配達完了ベースになった')
      && ${textOf('#view')}.includes('後継のナレッジを見る')`), shown);

  await go('#/review');
  await check('the review queue renders', await waitFor(`${textOf('#view')}.length > 100`), shown);
  // Only a route the top nav names has a current item — a directory page
  // is under neither tab, and marking one would be a lie.
  await check('the current tab says so to a reader who cannot see it',
    await waitFor(`!!document.querySelector('#sections a[data-route="review"][aria-current="page"]')`), shown);
  // The list and the text beside it are two reads, and the acts under the
  // text are drawn only once it is there to be ruled on.
  await check('what is waiting is listed, with the text and the acts of one of them',
    await waitFor(`${countOf('#review-list a[data-id]')} > 0 && ${countOf('#review-list a[aria-current]')} === 1
      && ${countOf('#review-read h2')} === 1 && ${countOf('#review-bar #rule-delete')} === 1`), shown);
  // While a reason is being written, sending it is the only ruling on
  // the page, and cancelling puts the reader back where they were.
  await evalJS(`document.querySelector('#rule-delete').click()`);
  const asking = await evalJS(`[document.querySelector('#review-acts').offsetHeight === 0, document.activeElement.id].join()`);
  await evalJS(`document.querySelector('#delete-cancel').click()`);
  const after = await evalJS(`[document.querySelector('#review-acts').offsetHeight > 0, document.activeElement.id].join()`);
  await check('asking for a reason puts the other verdicts away until it is cancelled',
    asking === 'true,delete-note' && after === 'true,rule-delete', () => `${asking} and then ${after}`);

  await go('#/review/stats');
  // Eight weeks of review as one shape (design doc 0095). Drawn as
  // inline SVG with a text label, so the trend is available to a reader
  // who cannot see the bars at all.
  await check('the review trend is drawn, and is readable without seeing it',
    await waitFor(`(() => {
      const s = document.querySelector('#view .spark');
      return !!s && s.querySelectorAll('rect').length === 8
        && (s.querySelector('svg').getAttribute('aria-label') || '').length > 10;
    })()`), shown);

  // The window and the scope are the stats call's own two parameters, so
  // these two checks are the round trip: the page asks, the server
  // answers about that period and that path, and the band redraws. A
  // control that changed nothing on screen would pass every check above
  // this one.
  await waitFor(`!!document.querySelector('#loop-days')`);
  await evalJS(`(() => { const d = document.querySelector('#loop-days'); if (!d) return;
    d.value = '7'; d.dispatchEvent(new Event('change', { bubbles: true })); })()`);
  // The band names the window the server answered about (window_days),
  // not the one the control asked for — a page that drew its own request
  // back would say 7 whatever came back.
  await check('the flow numbers can be asked about another period',
    await waitFor(`${textOf('#loop-stats')}.includes('直近 7 日の動き')`), shown);

  // examples/demo keeps its metrics under metrics/, and a scope the base
  // does not have would change nothing at all.
  await evalJS(`(() => { const p = document.querySelector('#loop-prefix'); if (!p) return;
    p.value = 'metrics'; p.dispatchEvent(new Event('input', { bubbles: true })); })()`);
  // Scoped, the misses beside the other numbers are still the whole
  // instance's and cannot be anything else (design doc 0069 §5.1) — the
  // one number that did not narrow says so on its tile.
  await check('a scoped reading marks the number it could not scope',
    await waitFor(`${textOf('#loop-stats')}.includes('一致しなかった検索(全体)')`), shown);

  // The access policy (design doc 0109 §5). The tab beside a place is
  // absent until the server answers for it, so this is also the check
  // that the probe ran at all: CI's deployment has no policy and names no
  // administrators, which leaves every caller unscoped and the tab
  // visible.
  await go('#/dir/metrics');
  await check('the access tab appears once the server answers for it',
    await waitFor(`(() => { const a = document.querySelector('.place-tabs .policy-only');
      return !!a && getComputedStyle(a).display !== 'none'; })()`), shown);
  await go('#/access');
  await check('a base with no rules says it is open',
    await waitFor(`${textOf('#view')}.includes('制限はありません') && !!document.querySelector('#access-grant')`), shown);
  // The first grant is saved with everybody reading beside it, so the
  // window asks for a name and says what everybody is left with.
  await evalJS(`document.querySelector('#access-grant').click()`);
  await check('the first grant starts on a name, to write',
    await waitFor(`document.querySelector('#access-edit').open
      && document.querySelector('#access-kind').value !== '*' && !document.querySelector('#access-name').hidden
      && document.querySelector('#access-level').value === 'write'`), shown);
  await evalJS(`(() => { const n = document.querySelector('#access-name');
    n.value = 'sato@example.co.jp'; n.dispatchEvent(new Event('input', { bubbles: true })); })()`);
  await check('what a save changes is said before it',
    await waitFor(`${textOf('#access-changes')}.includes('承認 → 閲覧')`), shown);
  await evalJS(`document.querySelector('#access-cancel').click()`);
  await check('the window closes without saving', await waitFor(`!document.querySelector('#access-edit').open`), shown);

  // A directory does not offer the first rule: it would close every
  // directory without one from the page of a single one.
  await go('#/access/in/metrics');
  await check('a directory leads to the whole base for the first rule',
    await waitFor(`!!document.querySelector('#dir-index a[href="#/access"]') && !document.querySelector('#access-grant')`), shown);

  // Enter on a question that has just opened must not be what destroys
  // something.
  const focused = danger => evalJS(`import('./js/dialog.js').then(m => {
    m.askConfirm('t', 'm', 'ok', { danger: ${danger} });
    const at = document.activeElement.id;
    document.querySelector('#ask-cancel').click();
    return at; })`);
  const opens = [await focused(true), await focused(false)].join();
  await check('a destructive question opens on キャンセル', opens === 'ask-cancel,ask-ok', () => opens);

  // The agent's page draws without an agent, up to sending: an example
  // is placed in the box, and there is something to send only then.
  await go('#/ask');
  await check('an empty conversation offers a question to start from',
    await waitFor(`(() => { const b = document.querySelector('#ask-examples button');
      if (!b || !document.querySelector('#ask-send').disabled) return false;
      b.click();
      return document.querySelector('#ask-text').value === b.textContent
        && !document.querySelector('#ask-send').disabled; })()`), shown);
  // Only the newest answer shows what judges it; an earlier one's is there
  // for the pointer and the keyboard.
  await evalJS(`sessionStorage.setItem('ochakai.ask', JSON.stringify(['smoke-1', 'smoke-2'].flatMap(turn =>
    [{ role: 'user', text: '質問' }, { role: 'agent', text: '答え', turn }]))); location.reload()`);
  const judges = `[...document.querySelectorAll('.ask-verdict')].map(v => getComputedStyle(v).opacity).join()`;
  await check('the newest answer offers a verdict, an earlier one on focus',
    await waitFor(`${judges} === '0,1'`)
      && await evalJS(`(document.querySelector('[aria-label="この回答は役に立った"]').focus(), ${judges}) === '1,1'`), shown);
  await evalJS(`sessionStorage.removeItem('ochakai.ask'); location.reload()`);

  // Verifying is a place for the stamp on the document, empty every time
  // the editor opens, and not there on a document nobody has saved.
  await go('#/edit/metrics/revenue');
  await check('the editor has a place for the stamp, empty',
    await waitFor(`document.querySelector('#e-stamp')?.hidden === false && !document.querySelector('#e-verify').checked`), shown);
  // Left on, the stamp has not been recorded, and leaving says so; taken
  // off again it has changed nothing, and leaving asks nothing.
  const leave = () => evalJS(`document.querySelector('#e-verify').click(); location.hash = '#/review'`);
  await leave();
  await check('a stamp that was not saved is asked about', await waitFor(`!!document.querySelector('dialog[open] #ask-cancel')`), shown);
  await evalJS(`document.querySelector('#ask-cancel').click()`);
  await leave();
  await check('and one taken off again is not', await waitFor(`location.hash === '#/review'`), shown);
  await go('#/new');
  await check('the editor renders', await waitFor(`!!document.querySelector('#view textarea')`), shown);
  await check('and no stamp for a new concept', await waitFor(`document.querySelector('#e-stamp')?.hidden === true`), shown);
  // The fields are drawn from the server's read of the document (design
  // doc 0130), so their arrival is the round trip landing.
  await check('the frontmatter is offered as fields',
    await waitFor(`!!document.querySelector('#fm-fields [data-fm-key="type"]')
      && !!document.querySelector('#fm-fields [data-fm-rows="sources"]')`), shown);
  // And a field edit reaches the document, the body with it.
  await evalJS(`(() => { const t = document.querySelector('#e-body');
    t.value = '本文の一行'; t.dispatchEvent(new Event('input', { bubbles: true })); })()`);
  await evalJS(`(() => { const t = document.querySelector('#fm-fields [data-fm-key="title"]');
    t.value = 'スモーク'; t.dispatchEvent(new Event('change', { bubbles: true })); })()`);
  await check('a field edit lands in the document',
    await waitFor(`document.querySelector('#e-doc').value.includes('title: スモーク')
      && document.querySelector('#e-doc').value.endsWith('本文の一行')`), shown);

  // The body's buttons write what the preview then draws, and a link is
  // chosen from a list rather than typed.
  const format = name => evalJS(`[...document.querySelectorAll('.editor-format button')].find(b => (b.ariaLabel || b.textContent) === '${name}').click()`);
  await evalJS(`document.querySelector('#e-body').setSelectionRange(0, 2)`);
  await format('太字');
  await check('a button makes the chosen words bold',
    await waitFor(`document.querySelector('#e-body').value === '**本文**の一行'
      && document.querySelector('#e-doc').value.endsWith('**本文**の一行')`), shown);
  await evalJS(`document.execCommand('undo')`);
  await check('undo takes a button back', await waitFor(`document.querySelector('#e-body').value === '本文の一行'`), shown);
  await evalJS(`document.querySelector('#e-body').setSelectionRange(0, 2)`);
  await format('コード');
  const coded = await waitFor(`document.querySelector('#e-body').value === '\\\`本文\\\`の一行'`);
  await format('コード');
  await check('a button marks words as code, and takes the mark off',
    coded && await waitFor(`document.querySelector('#e-body').value === '本文の一行'`), shown);
  await evalJS(`document.querySelector('#e-body').setSelectionRange(0, 2)`);
  await format('太字');
  await evalJS(`(() => { const t = document.querySelector('#e-body'); t.setSelectionRange(t.value.length, t.value.length); })()`);
  await format('リンク');
  await check('a link is offered the concepts to go to',
    await waitFor(`document.querySelector('#palette').open && !!document.querySelector('#palette-list .palette-row[data-hit]')`), shown);
  await evalJS(`document.querySelector('#palette-list .palette-row[data-hit]').click()`);
  await check('the concept chosen is linked and the page stays',
    await waitFor(`/の一行\\[[^\\]]+\\]\\(\\/.+\\.md\\)$/.test(document.querySelector('#e-body').value) && location.hash === '#/new'`), shown);
  await evalJS(`document.querySelector('.editor-bar [data-mode="preview"]').click()`);
  await check('the preview draws what was written',
    await waitFor(`document.querySelector('#e-preview strong')?.textContent === '本文' && !!document.querySelector('#e-preview .md a')
      && document.querySelector('#e-preview').textContent.includes('スモーク')`), shown);

  // The edit is unsaved, so leaving asks first and the URL stays on the
  // editor until it is answered. The answer here is to discard.
  await go('#/dir/metrics');
  await check('leaving an unsaved edit asks first',
    await waitFor(`document.querySelector('#ask-dialog').open && location.hash === '#/new'`), shown);
  await evalJS(`document.querySelector('#ask-form').requestSubmit()`);
  await check('a directory page renders', await waitFor(`${textOf('#view')}.includes('metrics')`), shown);
  const dirRow = `[...document.querySelectorAll('#tree .node')].find(n => n.dataset.prefix === 'metrics/')`;
  const isOpen = on => waitFor(`${dirRow}?.querySelector('.twist').getAttribute('aria-expanded') === '${on}'`);
  await check('and its row in the tree is open', await isOpen(true));
  await evalJS(`${dirRow}.querySelector('.dir-name').click()`);
  const closed = await isOpen(false);
  await evalJS(`${dirRow}.querySelector('.dir-name').click()`);
  await check('pressed again there, the row closes and opens',
    closed && await isOpen(true) && await evalJS(`location.hash === '#/dir/metrics'`));

  // A navigation replaces the main region in place, so focus has to
  // follow it — otherwise the next Tab continues wherever the last click
  // left it, in content that is no longer on screen.
  await check('focus follows the navigation',
    await waitFor(`document.activeElement && document.activeElement.id === 'view'`), shown);
  await check('what the page announces is announced to everyone',
    await waitFor(`(document.querySelector('#toast') || {}).getAttribute
      && document.querySelector('#toast').getAttribute('aria-live') === 'polite'`), shown);
} catch (e) {
  await check('the walk reached the end', false, () => String(e && e.message || e));
}

// The page renders somebody else's text, so it is served under a policy
// the browser enforces. Checked explicitly because its absence is
// silent: a page with no policy logs no violations, so the tally below
// would pass a build that had dropped the header entirely.
const csp = (await fetch(BASE + '/')).headers.get('content-security-policy') || '';
await check('the page is served under a content security policy',
  csp.includes("script-src 'self'") && csp.includes("default-src 'none'"),
  () => csp || '(no Content-Security-Policy header)');

// One settle, and only here: an error logged by a request still in
// flight when the last check passed belongs in this tally.
await sleep(500);

// A module that failed to load is silent in the view and loud here,
// which is the whole reason this file exists.
const noise = consoleErrors(events);
await check('nothing threw and nothing logged an error', noise.length === 0,
  () => noise.map(e => JSON.stringify(e.params).slice(0, 400)).join('\n     '));

kill();
if (failed.length) {
  console.error(`\nsmoke: ${failed.length} of the checks above failed`);
  process.exit(1);
}
console.log('\nsmoke: the page works');
process.exit(0);
