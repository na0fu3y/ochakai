// The UX loop's eyes (.claude/skills/ux-loop): walk the served page the
// way a reader does, and at each stop leave behind what an evaluator
// needs — a screenshot, the page as the accessibility tree names it, and
// the defects a machine can find without judgement.
//
//   node internal/webui/jstest/walk.mjs http://127.0.0.1:8098 [steps.json] [outdir] [scale]
//
// Without a steps file it tours the top-level routes. A steps file is a
// task written in a reader's terms, not the page's:
//
//   { "steps": [
//       { "go": "#/review" },
//       { "shot": "queue" },
//       { "click": "検証" },              // by the name a reader sees
//       { "type": "売上", "into": "ことば、指標、テーブルを引く" }, // into the field so labelled
//       { "key": "Enter" },
//       { "shot": "after-verify" } ] }
//
// A step with "on": "desktop" or "on": "narrow" is taken at that width
// only, for a control the other width does not have.
//
// Controls are found by accessible name — aria-label, label, text,
// title, placeholder — never by selector, so a step that cannot be
// written is a finding: the control has no name a reader could act on.
// Each run starts from a fresh page and replays every step, so a walk
// is extended by appending a step and running it again. Steps that
// write, write again: point it at a throwaway database.
//
// Every stop is taken at two widths, desktop and the narrow stacked
// layout, under a light scheme and a ja-JP locale (kb skill
// webui-screenshots says why each has to be forced). Scale is device
// pixels per CSS pixel, 1 unless a person is going to read the shots.
//
// Not a test: it exits 0 whatever it finds. The one thing in CI that
// runs it is the `screens` workflow, which walks screens.json over a
// pull request's two sides and shows a reviewer what differs — so two
// walks over the same page have to produce the same bytes.

import { mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { consoleErrors, findBrowser, launch, reachable, sleep } from './cdp.mjs';

const BASE = (process.argv[2] || 'http://127.0.0.1:8098').replace(/\/+$/, '');
const STEPS = process.argv[3];
const OUT = process.argv[4] || 'ux-walk';
const SCALE = Number(process.argv[5] || 1);

const TOUR = [
  { go: '#/' }, { shot: 'home' },
  { go: '#/search' }, { type: 'revenue', into: 'ことば、指標、テーブルを引く' }, { shot: 'search' },
  { go: '#/k/metrics/revenue' }, { shot: 'concept' },
  { go: '#/review' }, { shot: 'review' },
  { go: '#/new' }, { shot: 'new' },
  { go: '#/dir/metrics' }, { shot: 'directory' },
];

const VIEWPORTS = [
  { name: 'desktop', width: 1280, height: 900, mobile: false },
  { name: 'narrow', width: 390, height: 844, mobile: true },
];

// WCAG 2.2's minimum target (2.5.8): 24 CSS pixels a side, unless the
// target is inline in a sentence.
const MIN_TARGET = 24;
// A screenshot taller than this is mostly scroll an evaluator will not
// read; the outline beside it still has the whole page.
const MAX_SHOT_HEIGHT = 2400;

const browser = findBrowser();
if (!browser) { console.error('walk: no chromium found (set $CHROME)'); process.exit(1); }
if (!await reachable(BASE + '/')) {
  console.error(`walk: nothing serving the UI at ${BASE} (start \`ochakai ui\`)`);
  process.exit(1);
}
const steps = STEPS ? JSON.parse(readFileSync(STEPS, 'utf8')).steps : TOUR;
// A fresh directory each run: stops left by a longer earlier run of the
// same task would otherwise sit beside this one's and be read as its.
rmSync(OUT, { recursive: true, force: true });
mkdirSync(OUT, { recursive: true });

const json = v => JSON.stringify(v);

// The control a reader would mean by name, found the way they would find
// it: what it says, what it is labelled, what it hints. An exact match
// beats a partial one, and more than one exact match is reported, since
// two buttons a reader cannot tell apart are a finding of their own.
const FIND = `(name, nth, fields) => {
  const sel = fields
    ? 'input:not([type=hidden]), textarea, select, [contenteditable=true]'
    : 'a[href], button, summary, input[type=button], input[type=submit], input[type=checkbox], input[type=radio], select, [role=button], [role=tab], [role=link], [role=menuitem], [role=option], [onclick], [tabindex]:not([tabindex="-1"])';
  const visible = el => { const r = el.getBoundingClientRect();
    return r.width > 0 && r.height > 0 && getComputedStyle(el).visibility !== 'hidden'; };
  const nameOf = el => [
    el.getAttribute('aria-label'),
    el.labels && [...el.labels].map(l => l.innerText).join(' '),
    el.innerText, el.getAttribute('title'), el.getAttribute('placeholder'), el.value,
  ].map(s => (s || '').trim().replace(/\\s+/g, ' ')).find(Boolean) || '';
  const els = [...document.querySelectorAll(sel)].filter(visible);
  const exact = els.filter(el => nameOf(el) === name);
  const loose = els.filter(el => nameOf(el).includes(name));
  const pool = exact.length ? exact : loose;
  return { pool, note: pool.length > 1 && nth === undefined
    ? pool.length + ' controls answer to "' + name + '": ' + pool.slice(0, 5).map(nameOf).join(' / ')
    : '' };
}`;

// The settle after an action: the views render from fetches, so wait
// until the view has stopped changing for a beat, or give up at five
// seconds and say nothing — a page that never settles is in the shot.
async function settle(evalJS) {
  let last = '', stable = 0;
  for (let t = 0; t < 5000 && stable < 3; t += 150) {
    await sleep(150);
    const now = await evalJS(`document.body ? document.body.innerHTML.length + ':' + location.hash : ''`);
    stable = now === last ? stable + 1 : 0;
    last = now;
  }
}

// What a stop looked like to the machine: the outline a screen reader
// would walk, and the defects that need no judgement.
async function inspect(page) {
  const { send, evalJS } = page;
  const { result } = await send('Accessibility.getFullAXTree');
  // Chrome names an image's role `image`, not ARIA's `img`; keeping only
  // the second dropped every chart from the outline, and the first
  // round's evaluators reported a labelled chart as having no name.
  const KEEP = new Set(['heading', 'button', 'link', 'textbox', 'searchbox', 'combobox',
    'checkbox', 'radio', 'tab', 'switch', 'menuitem', 'dialog', 'alert', 'status',
    'navigation', 'main', 'banner', 'complementary', 'region', 'img', 'image', 'table', 'listbox']);
  const INTERACTIVE = new Set(['button', 'link', 'textbox', 'searchbox', 'combobox',
    'checkbox', 'radio', 'tab', 'switch', 'menuitem', 'listbox']);
  const outline = [];
  const unnamed = [];
  for (const n of result?.nodes || []) {
    if (n.ignored) continue;
    const role = n.role?.value;
    if (!KEEP.has(role)) continue;
    const name = (n.name?.value || '').trim().replace(/\s+/g, ' ');
    const props = Object.fromEntries((n.properties || []).map(p => [p.name, p.value?.value]));
    const flags = [props.disabled && 'disabled', props.level && 'h' + props.level,
      props.expanded !== undefined && (props.expanded ? 'expanded' : 'collapsed')].filter(Boolean);
    outline.push(`${role}${flags.length ? '[' + flags.join(',') + ']' : ''} ${json(name.slice(0, 80))}`);
    if (INTERACTIVE.has(role) && !name) unnamed.push(role);
  }
  const geometry = await evalJS(`(() => {
    const out = { overflow: document.documentElement.scrollWidth - innerWidth, small: [], tiny: [] };
    for (const el of document.querySelectorAll('a[href], button, input, select, textarea, summary, [role=button], [role=tab]')) {
      const r = el.getBoundingClientRect();
      if (!r.width || !r.height || getComputedStyle(el).visibility === 'hidden') continue;
      // A link inside running text is exempt, as WCAG exempts it.
      if (el.tagName === 'A' && getComputedStyle(el).display === 'inline'
          && el.parentElement && /^(P|LI|TD|SPAN|DD)$/.test(el.parentElement.tagName)) continue;
      if (r.width < ${MIN_TARGET} || r.height < ${MIN_TARGET}) {
        out.small.push((el.getAttribute('aria-label') || el.innerText || el.title || el.tagName).trim().slice(0, 30)
          + ' ' + Math.round(r.width) + 'x' + Math.round(r.height));
      }
    }
    for (const el of document.querySelectorAll('#view *, .sidebar *, #menu[open] *, header *')) {
      if (!el.childNodes.length || ![...el.childNodes].some(c => c.nodeType === 3 && c.textContent.trim())) continue;
      const px = parseFloat(getComputedStyle(el).fontSize);
      if (px < 12) out.tiny.push(el.textContent.trim().slice(0, 30) + ' ' + px + 'px');
    }
    out.toast = (document.querySelector('#toast') || {}).textContent || '';
    out.dialog = [...document.querySelectorAll('dialog[open]')].map(d => d.innerText.trim().slice(0, 200));
    return out;
  })()`);
  return { outline, unnamed, ...geometry };
}

async function walk(viewport) {
  const page = await launch(browser, { ...viewport });
  const { send, evalJS, events } = page;
  await send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-color-scheme', value: 'light' }] });
  await send('Emulation.setLocaleOverride', { locale: 'ja-JP' });
  await send('Accessibility.enable');
  // A native confirm or prompt would hang the page under CDP. It is
  // accepted, and said, because a flow that leans on one is a finding
  // (embedded browsers refuse them).
  const notes = [];
  let seen = 0;
  const answerDialogs = async () => {
    for (; seen < events.length; seen++) {
      const e = events[seen];
      if (e.method !== 'Page.javascriptDialogOpening') continue;
      notes.push(`native ${e.params.type}() opened: ${json(e.params.message)}`);
      await send('Page.handleJavaScriptDialog', { accept: true, promptText: 'walk' });
    }
  };
  // A blinking caret or a transition caught halfway is a difference
  // between two shots of one page. A constructed sheet, because the
  // page's content security policy refuses an inline one.
  await send('Page.addScriptToEvaluateOnNewDocument', { source: `
    const still = new CSSStyleSheet();
    still.replaceSync('*, *::before, *::after { caret-color: transparent !important; animation: none !important; transition: none !important; }');
    document.adoptedStyleSheets = [...document.adoptedStyleSheets, still];` });
  await evalJS(`location.href = ${json(BASE + '/#/')}`);
  await settle(evalJS);

  const stops = [];
  let errorsBefore = 0;
  for (const [i, s] of steps.entries()) {
    if (s.on && s.on !== viewport.name) continue;
    try {
      if (s.go !== undefined) {
        await evalJS(`location.href = ${json(BASE + '/' + s.go)}`);
      } else if (s.click !== undefined || s.type !== undefined) {
        const fields = s.type !== undefined;
        const name = fields ? s.into : s.click;
        const r = await evalJS(`(() => { const { pool, note } = (${FIND})(${json(name)}, ${json(s.nth)}, ${fields});
          const el = pool[${s.nth || 0}];
          if (!el) return { missing: true, note };
          el.scrollIntoView({ block: 'center' });
          if (!${fields}) { el.click(); return { note }; }
          if (el.tagName === 'SELECT') {
            const o = [...el.options].find(o => o.text.trim() === ${json(s.type)} || o.value === ${json(s.type)});
            if (!o) return { missing: true, note: 'no option ' + ${json(s.type)} };
            el.value = o.value;
          } else if (el.isContentEditable) { el.textContent = ${json(s.type)}; }
          else { el.focus(); el.value = ${json(s.type)}; }
          el.dispatchEvent(new Event('input', { bubbles: true }));
          el.dispatchEvent(new Event('change', { bubbles: true }));
          return { note };
        })()`);
        if (r.note) notes.push(`step ${i + 1}: ${r.note}`);
        if (r.missing) notes.push(`step ${i + 1}: nothing named ${json(name)} to ${fields ? 'type into' : 'click'}`);
      } else if (s.key !== undefined) {
        for (const type of ['keyDown', 'keyUp']) {
          await send('Input.dispatchKeyEvent', { type, key: s.key, code: s.key,
            windowsVirtualKeyCode: { Enter: 13, Escape: 27, Tab: 9 }[s.key] || 0,
            ...(s.key === 'Enter' && type === 'keyDown' ? { text: '\r' } : {}) });
        }
      }
      await settle(evalJS);
      await answerDialogs();
      if (s.shot === undefined) continue;

      const file = `${String(stops.length + 1).padStart(2, '0')}-${s.shot}-${viewport.name}`;
      const { result: m } = await send('Page.getLayoutMetrics');
      const h = Math.min(Math.ceil(m.cssContentSize.height), MAX_SHOT_HEIGHT);
      const { result: png } = await send('Page.captureScreenshot', { format: 'png',
        captureBeyondViewport: true, clip: { x: 0, y: 0, width: viewport.width, height: h, scale: SCALE } });
      writeFileSync(join(OUT, file + '.png'), Buffer.from(png.data, 'base64'));
      const seenErrors = consoleErrors(events);
      // Said as text and where, without the timestamp, so the same error
      // at two stops is one line in the summary.
      const fresh = seenErrors.slice(errorsBefore).map(({ params: p }) => p.entry
        ? `${p.entry.text} ${p.entry.url || ''}`.trim()
        : JSON.stringify(p.exceptionDetails?.exception?.description ?? p.args ?? p).slice(0, 300));
      errorsBefore = seenErrors.length;
      const found = await inspect(page);
      const url = await evalJS('location.hash');
      const lines = [
        `# ${s.shot} (${viewport.name} ${viewport.width}px) ${url}`, '',
        ...(found.toast.trim() ? [`toast: ${found.toast.trim()}`] : []),
        ...found.dialog.map(d => `open dialog: ${json(d)}`),
        ...notes.splice(0).map(n => `note: ${n}`),
        ...fresh.map(e => `console error: ${e}`),
        ...(found.overflow > 0 ? [`horizontal overflow: ${found.overflow}px`] : []),
        ...(found.unnamed.length ? [`controls with no accessible name: ${found.unnamed.join(', ')}`] : []),
        ...(found.small.length ? [`targets under ${MIN_TARGET}px: ${found.small.slice(0, 15).join('; ')}${found.small.length > 15 ? ` (+${found.small.length - 15})` : ''}`] : []),
        ...(found.tiny.length ? [`text under 12px: ${found.tiny.slice(0, 10).join('; ')}`] : []),
        '', '## outline', ...found.outline,
      ];
      writeFileSync(join(OUT, file + '.txt'), lines.join('\n') + '\n');
      stops.push({ file, overflow: found.overflow, unnamed: found.unnamed,
        small: found.small, tiny: found.tiny, errors: fresh });
    } catch (e) {
      notes.push(`step ${i + 1} ${json(s)} threw: ${String(e.message || e).slice(0, 300)}`);
    }
  }
  page.kill();
  return { stops, leftover: notes };
}

// The table says where to look; the list under it says each mechanical
// defect once, with every stop it was seen at. The header's controls are
// on every page, and a list that repeated them per stop is the
// one-finding-per-element noise an evaluator then has to fold by hand.
const stopCount = VIEWPORTS.flatMap(v => steps.filter(s => s.shot !== undefined && (!s.on || s.on === v.name))).length;
const summary = ['| stop | overflow px | unnamed | small targets | tiny text | console errors |', '|---|---|---|---|---|---|'];
const seen = new Map();
const note = (kind, item, file) => {
  const k = kind + ': ' + item;
  if (!seen.has(k)) seen.set(k, []);
  seen.get(k).push(file);
};
const leftovers = [];
for (const [k, viewport] of VIEWPORTS.entries()) {
  // A port per viewport: the first browser may not have let go of its
  // port by the time the second one asks for it.
  const { stops, leftover } = await walk({ ...viewport, port: String(9300 + k) });
  for (const s of stops) {
    summary.push(`| ${s.file} | ${Math.max(s.overflow, 0)} | ${s.unnamed.length} | ${s.small.length} | ${s.tiny.length} | ${s.errors.length} |`);
    if (s.overflow > 0) note('horizontal overflow', s.overflow + 'px', s.file);
    for (const r of s.unnamed) note('no accessible name', r, s.file);
    for (const t of s.small) note(`target under ${MIN_TARGET}px`, t, s.file);
    for (const t of s.tiny) note('text under 12px', t, s.file);
    for (const e of s.errors) note('console error', e.slice(0, 160), s.file);
  }
  for (const n of leftover) leftovers.push(`${viewport.name}: ${n}`);
}
summary.push('', '## mechanical findings, once each', '');
for (const [k, files] of seen) summary.push(`- ${k} — ${files.length === stopCount ? 'every stop' : files.join(', ')}`);
if (leftovers.length) summary.push('', '## after the last stop', '', ...leftovers.map(n => '- ' + n));
writeFileSync(join(OUT, 'summary.md'), summary.join('\n') + '\n');
console.log(summary.join('\n'));
console.log(`\nwalk: ${OUT}/ holds a .png and a .txt per stop`);
process.exit(0);
