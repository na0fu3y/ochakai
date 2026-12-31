// A headless Chromium driven over the DevTools Protocol with Node's own
// WebSocket — the part of a browser harness that has nothing to do with
// what it checks. smoke.mjs (CI's walk over every route) and walk.mjs
// (the UX loop's captures, and a pull request's before and after) both start here, so there is one place that
// knows how to find a browser and why a launch failed.
//
// No package.json, no lockfile, no node_modules in a Go repository: what
// a caller needs is a browser, and findBrowser says when there is none.

import { spawn } from 'node:child_process';
import { accessSync, mkdtempSync, readdirSync, constants } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

export const sleep = ms => new Promise(r => setTimeout(r, ms));

// $CHROME first, so a machine with an unusual one says so once instead
// of being guessed at. The rest are the spellings the common images use,
// and the one place macOS puts it; PLAYWRIGHT_BROWSERS_PATH covers a
// devcontainer that has one installed for other reasons.
export function findBrowser() {
  const pw = process.env.PLAYWRIGHT_BROWSERS_PATH;
  const candidates = [
    process.env.CHROME,
    'chromium', 'chromium-browser', 'google-chrome', 'google-chrome-stable',
    '/usr/bin/chromium', '/usr/bin/google-chrome',
    '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
  ].filter(Boolean);
  for (const c of candidates) {
    if (!c.includes('/')) {
      for (const dir of (process.env.PATH || '').split(':')) {
        try { accessSync(join(dir, c), constants.X_OK); return join(dir, c); } catch { /* next */ }
      }
      continue;
    }
    try { accessSync(c, constants.X_OK); return c; } catch { /* next */ }
  }
  // A scan is the last resort: Playwright names its directory after the
  // build it downloaded, which no caller should have to know.
  if (pw) {
    let entries = [];
    try { entries = readdirSync(pw); } catch { /* no such directory */ }
    for (const d of entries) {
      const p = join(pw, d, 'chrome-linux', 'chrome');
      try { accessSync(p, constants.X_OK); return p; } catch { /* next */ }
    }
  }
  return null;
}

export async function reachable(url) {
  try { return (await fetch(url, { redirect: 'manual' })).status < 500; } catch { return false; }
}

// 60 seconds, from 20. The evidence for the raise is what CI leaves
// behind when this fails: the chrome process is still alive at job
// cleanup, so it had not crashed — it had not finished starting. A cold
// first launch on a loaded runner is slower than the old budget, and the
// job that pays for it is the one that just built the Go binaries.
// Nothing waits the full minute on a healthy run: the loop ends the
// moment the port is printed.
const launchBudgetMs = 60_000;

// What chromium said, indented under the error, or nothing when it said
// nothing — an empty "chromium said:" reads like the output was lost.
function saidBy(text) {
  text = text.trim();
  return text ? '\nchromium said:\n  ' + text.replace(/\n/g, '\n  ') : '';
}

// launch starts the browser, opens one page and returns what a walk
// needs: send (a raw protocol call on that page), evalJS (an expression
// evaluated in it, by value), the events the page has emitted, and kill.
// The viewport is stated rather than inherited: headless opens 800x600,
// which is exactly the width at which the page switches to its stacked
// narrow layout — so the layout every reader on a laptop sees would be
// the one a walk never loaded.
// The debugging port is the browser's to choose, and read from what it
// prints: on a fixed one, a browser an earlier run left behind answers
// instead of this one.
export async function launch(browser, { width = 1280, height = 900, mobile = false } = {}) {
  const profile = mkdtempSync(join(tmpdir(), 'ochakai-cdp-'));
  // stderr is kept, not discarded. It is where chromium says why it will
  // not start — a missing shared library, a sandbox it cannot use, a
  // profile directory it cannot write — and it is also where it announces
  // "DevTools listening on ws://…". Throwing it away is what made a
  // failed launch unactionable: the harness could say only that a port
  // never opened, and every such failure cost a re-run to learn nothing.
  // Bounded, because a browser that is unhappy repeats itself.
  const chrome = spawn(browser, [
    '--headless=new', '--remote-debugging-port=0', '--no-sandbox',
    '--disable-gpu', '--user-data-dir=' + profile,
    // A CI runner has no mouse, and a page there is told that nothing
    // hovers; these are a mouse's values, so that the page is the one a
    // laptop shows. A phone's are left as the emulation sets them.
    ...(mobile ? [] : ['--blink-settings=primaryHoverType=2,availableHoverTypes=2,primaryPointerType=4,availablePointerTypes=4']),
    'about:blank',
  ], { stdio: ['ignore', 'ignore', 'pipe'] });

  let said = '';
  chrome.stderr.setEncoding('utf8');
  chrome.stderr.on('data', d => { said = (said + d).slice(-4000); });

  // Whether the process is still trying. A launch that fails and a launch
  // that is slow look identical from the port alone, and they are not the
  // same failure: one is this machine, the other is this minute.
  let exit = null;
  chrome.on('exit', (code, signal) => { exit = { code, signal }; });

  async function debuggerURL() {
    const step = 250;
    for (let waited = 0; waited < launchBudgetMs; waited += step) {
      const url = said.match(/DevTools listening on (ws:\S+)\s/)?.[1];
      if (url) return url;
      if (exit) {
        throw new Error(`chromium exited before opening its debugging port ` +
          `(${exit.signal ? 'signal ' + exit.signal : 'exit code ' + exit.code})` + saidBy(said));
      }
      await sleep(step);
    }
    throw new Error(`chromium never opened its debugging port within ${launchBudgetMs / 1000}s ` +
      `(it is still running, so it was starting rather than broken)` + saidBy(said));
  }

  const ws = new WebSocket(await debuggerURL());
  await new Promise((res, rej) => { ws.onopen = res; ws.onerror = rej; });
  let seq = 0;
  const pending = new Map();
  const events = [];
  ws.onmessage = e => {
    const m = JSON.parse(e.data);
    if (m.id && pending.has(m.id)) { pending.get(m.id)(m); pending.delete(m.id); }
    else if (m.method) events.push(m);
  };
  const raw = (method, params = {}, sessionId) =>
    new Promise(res => {
      const id = ++seq;
      pending.set(id, res);
      ws.send(JSON.stringify({ id, method, params, sessionId }));
    });

  const { result: { targetId } } = await raw('Target.createTarget', { url: 'about:blank' });
  const { result: { sessionId } } = await raw('Target.attachToTarget', { targetId, flatten: true });
  const send = (method, params = {}) => raw(method, params, sessionId);
  for (const domain of ['Runtime', 'Log', 'Page']) await send(domain + '.enable');

  await send('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 1, mobile });

  async function evalJS(expression) {
    const r = await send('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true });
    const bad = r.result?.exceptionDetails;
    if (bad) throw new Error(expression + ' → ' + (bad.exception?.description ?? JSON.stringify(bad)));
    return r.result.result.value;
  }

  return { send, evalJS, events, kill: () => chrome.kill() };
}

// The console errors among a page's events. favicon.ico is the one
// exception: the page has never carried one, and its 404 predates the
// module split the smoke was written for.
export function consoleErrors(events) {
  return events.filter(e =>
    e.method === 'Runtime.exceptionThrown' ||
    (e.method === 'Runtime.consoleAPICalled' && e.params.type === 'error') ||
    (e.method === 'Log.entryAdded' && e.params.entry.level === 'error' &&
     !String(e.params.entry.url || '').endsWith('/favicon.ico')));
}
