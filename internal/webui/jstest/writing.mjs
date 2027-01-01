// Writing on a sheet, in a browser: typing, an input method, undo, paste and
// the buttons, and what each leaves in the markdown. Node has no elements to
// edit, so this drives the page's own modules over the DevTools Protocol,
// like the smoke beside it, and needs only a page to load them from.
//
//   node internal/webui/jstest/writing.mjs http://127.0.0.1:8098 [runs] [seed]
//
// The named cases come first. After them, every document in kb/ and
// examples/ is drawn and read back, and then random edits are made: whatever
// is done, the page shows what would be saved, and undo ends at the text the
// writing started from, to the byte.

import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';

import { consoleErrors, findBrowser, launch, reachable, sleep } from './cdp.mjs';

const BASE = (process.argv[2] || 'http://127.0.0.1:8098').replace(/\/$/, '');
const RUNS = Number(process.argv[3] || 200);
let seed = Number(process.argv[4] || 1);

const browser = findBrowser();
const missing = !browser ? 'no browser' : !await reachable(BASE + '/') ? `nothing answers at ${BASE}` : '';
if (missing) {
  console.log(`writing: skipped — ${missing}`);
  process.exit(process.env.OCHAKAI_TEST_SMOKE_REQUIRED ? 1 : 0);
}

const { send, evalJS, events, kill } = await launch(browser);
const json = JSON.stringify;
let failures = 0;
const fail = (name, why) => { failures++; console.log(`FAIL ${name}\n     ${why}`); };

// --- hands on the page ---

const open = text => evalJS(`w.open(${json(text)})`);
const read = () => evalJS('w.page.value');
const act = (name, ...args) => evalJS(`w.page.act('${name}', ${json(args)})`);
const put = (words, from = 0, to = from) => evalJS(`w.put(${json(words)}, ${from}, ${to})`);
const end = () => evalJS('w.end()');
const paste = (html, text = '') => evalJS(`w.paste(${json(html)}, ${json(text)})`);
async function key(name, code, modifiers = 0) {
  const k = { key: name, code: name.length === 1 ? 'Key' + name.toUpperCase() : name, windowsVirtualKeyCode: code, modifiers };
  await send('Input.dispatchKeyEvent', { type: 'rawKeyDown', ...k });
  if (name === 'Enter') await send('Input.dispatchKeyEvent', { type: 'char', text: '\r', ...k });
  await send('Input.dispatchKeyEvent', { type: 'keyUp', ...k });
}
const enter = () => key('Enter', 13), back = () => key('Backspace', 8);
const undo = () => key('z', 90, 2), redo = () => key('z', 90, 10);
async function type(text) { for (const c of text) await send('Input.dispatchKeyEvent', { type: 'char', text: c }); }
async function convert(steps, chosen) {
  for (const s of steps) await send('Input.imeSetComposition', { text: s, selectionStart: s.length, selectionEnd: s.length });
  if (chosen) await send('Input.insertText', { text: chosen });
  await sleep(20); // it is kept once the conversion has ended
}
async function is(name, want) {
  const got = await read();
  if (want instanceof RegExp ? want.test(got) : got === want) console.log('ok   ' + name);
  else fail(name, `want ${want instanceof RegExp ? want : json(want)}\n     got  ${json(got)}\n     page ${await evalJS('w.root.innerHTML')}`);
}

await send('Page.navigate', { url: BASE + '/' });
for (let i = 0; i < 80 && !await evalJS(`document.querySelector('#view')?.childElementCount > 0`); i++) await sleep(250);
await evalJS(`(async () => {
  const { writing } = await import('/js/writing.js');
  const root = document.createElement('div');
  root.className = 'md';
  document.querySelector('#view').replaceChildren(root);
  const names = [];
  const page = writing(root, { resolveFile: () => null, changed() {}, placed: now => names.splice(0, names.length, ...now) });
  const choose = (a, i, b, j) => getSelection().setBaseAndExtent(a, i, b, j);
  const texts = () => { const t = [], walk = document.createTreeWalker(root, 4); while (walk.nextNode()) if (walk.currentNode.data.trim() && !walk.currentNode.parentElement.closest('[data-md]')) t.push(walk.currentNode); return t; };
  const bare = s => s.replace(/[\\s\\u200b\\u00a0]/g, '');
  // look is each character with the marks and blocks it is in.
  const look = el => { const out = []; (function go(n, on) { for (const c of n.childNodes) { if (c.nodeType === 3) { for (const ch of bare(c.data)) out.push(ch + [...on].sort().join()); continue; } const t = { B: 'STRONG', I: 'EM' }[c.tagName] || c.tagName; go(c, /^(STRONG|EM|CODE|A|H\\d|PRE|T[DH]|BLOCKQUOTE|[OU]L)$/.test(t) && (/L$/.test(t) || !on.includes(t)) ? [...on, t] : on); } })(el, []); return out.join(' '); };
  const other = document.createElement('div');
  const again = writing(other, { resolveFile: () => null, changed() {}, placed() {} });
  window.w = {
    root, page, names,
    open(text) { page.value = text; root.focus(); },
    put(words, from, to) { const t = texts().find(t => t.data.includes(words)); if (!t) throw new Error('no ' + words); const i = t.data.indexOf(words); choose(t, i + from, t, i + to); },
    end() { const r = document.createRange(); r.selectNodeContents(root.lastElementChild); r.collapse(false); const s = getSelection(); s.removeAllRanges(); s.addRange(r); },
    paste(html, text) { const d = new DataTransfer(); d.setData('text/html', html); d.setData('text/plain', text); root.dispatchEvent(new ClipboardEvent('paste', { clipboardData: d, bubbles: true, cancelable: true })); },
    // pick chooses somewhere by number, sometimes across two blocks.
    pick(i, a, len) { const t = texts(); if (!t.length) return; const n = t[i % t.length], m = t[(i + 1) % t.length], x = a % (n.length + 1); if (len > 6 && n.compareDocumentPosition(m) & 4) choose(n, x, m, Math.min(len - 6, m.length)); else choose(n, x, n, Math.min(x + len, n.length)); },
    odd() { again.value = page.value; const seen = look(root), kept = look(other); return seen === kept ? '' : 'page ' + root.innerHTML + '\\n     kept ' + other.innerHTML; },
  };
})()`);

// --- the named cases ---

const A = '# 分解\n\n売上は三つの数の積に、\nちょうど分かれる。\n\n- 一つめ\n- 二つめ\n';
const T = '| 名前 | 値 |\n|---|---:|\n| a | 1 |\n\n後\n';
const P = '前\n\n```sql\nSELECT 1\nFROM t\n```\n\n後\n';
const cases = [
  ['typing changes its line and no other', A, async () => { await put('三つ'); await type('X'); }, A.replace('三つ', 'X三つ')],
  ['a conversion lands once', A, async () => { await put('三つ'); await convert(['k', 'か', 'かん', '完全に'], '完全に'); }, A.replace('三つ', '完全に三つ')],
  ['a conversion, Enter and a conversion in a list', A, async () => { await put('二つめ', 3); await convert(['に', '日本'], '日本'); await enter(); await convert(['ご', '語'], '語'); }, A.replace('二つめ', '二つめ日本\n- 語')],
  ['a conversion in an empty text', '', () => convert(['あ', '愛'], '愛'), /^愛\n?$/],
  ['a conversion over chosen words', A, async () => { await put('三つ', 0, 2); await convert(['よ', '四つ'], '四つ'); }, A.replace('三つ', '四つ')],
  ['a conversion given up', A, async () => { await put('三つ'); await convert(['よ', '']); }, A],
  ['Enter parts a paragraph', A, async () => { await put('ちょうど'); await enter(); }, A.replace('、\nちょうど', '、\n\nちょうど')],
  ['Backspace joins a paragraph to the heading over it', A, async () => { await put('売上は'); await back(); }, '# 分解売上は三つの数の積に、ちょうど分かれる。\n\n- 一つめ\n- 二つめ\n'],
  ['Enter after a heading is a paragraph', A, async () => { await put('分解', 2); await enter(); await type('あ'); }, A.replace('分解', '分解\n\nあ')],
  ['an empty item ends the list', A, async () => { await put('二つめ', 3); await enter(); await enter(); await type('あ'); }, A.replace('二つめ', '二つめ\n\nあ')],
  ['bold', A, async () => { await put('三つ', 0, 2); await act('bold'); }, A.replace('三つ', '**三つ**')],
  ['bold by key', A, async () => { await put('三つ', 0, 2); await key('b', 66, 2); }, A.replace('三つ', '**三つ**')],
  ['bold, and plain again', A, async () => { await put('三つ', 0, 2); await act('bold'); await act('bold'); }, A],
  ['code', A, async () => { await put('三つ', 0, 2); await act('code'); }, A.replace('三つ', '`三つ`')],
  ['words after code at the end of a line are not code', '値は `x`\n', async () => { await end(); await type('です'); }, '値は `x`です\n'],
  ['a conversion after code', '値は `x`\n', async () => { await end(); await convert(['で', 'です'], 'です'); }, '値は `x`です\n'],
  ['Backspace after code takes its last character', '値は `xy`\n', async () => { await end(); await back(); }, '値は `x`\n'],
  ['a block of code, and lines again', P, async () => { await put('SELECT'); await act('code'); }, '前\n\nSELECT 1\n\nFROM t\n\n後\n'],
  ['Enter in code is a line', P, async () => { await put('SELECT 1', 8); await enter(); await type(', 2'); }, P.replace('1\n', '1\n, 2\n')],
  ['a heading', A, async () => { await put('売上は', 1); await act('heading'); }, A.replace('売上は三つの数の積に、\nちょうど', '# 売上は三つの数の積に、ちょうど')],
  ['a heading out of a list', A, async () => { await put('二つめ', 1); await act('heading'); }, A.replace('- 二つめ', '\n# 二つめ')],
  ['a list', A, async () => { await put('売上は', 1); await act('bullets'); }, /^# 分解\n\n- 売上は三つの数の積に、ちょうど分かれる。\n/],
  ['an item out of its list', A, async () => { await put('一つめ', 1); await act('bullets'); }, /\n\n一つめ\n\n- 二つめ\n$/],
  ['a link around words', A, async () => { await put('三つ', 0, 2); await act('link', '売上', '/metrics/revenue.md'); }, A.replace('三つ', '[三つ](/metrics/revenue.md)')],
  ['a link where the caret is', A, async () => { await put('三つ'); await act('link', '売上', '/metrics/revenue.md'); }, A.replace('三つ', '[売上](/metrics/revenue.md)三つ')],
  ['a link that goes elsewhere', 'この[売上](/a.md)を\n', async () => { await put('売上', 1); await act('link', '粗利', '/b.md'); }, 'この[売上](/b.md)を\n'],
  ['a table after the paragraph', A, async () => { await put('売上は', 1); await act('table'); }, A.replace('分かれる。\n', '分かれる。\n\n| 項目 | 説明 |\n|---|---|\n|  |  |\n')],
  ['Enter in the last row adds one', T, async () => { await put('1', 1); await enter(); await type('b'); }, T.replace('| 1 |', '| 1 |\n| b |  |')],
  ['a pipe in a cell', T, async () => { await put('a', 1); await type('|c'); }, T.replace('| a |', '| a\\|c |')],
  ['a paste from a word processor', A, async () => { await put('三つ'); await paste('<p class=MsoNormal style="color:red"><b><span style="font-size:20pt">強い</span></b>文<o:p></o:p></p>'); }, A.replace('三つ', '**強い**文三つ')],
  ['a paste from an online document', A, async () => { await put('分かれる。', 5); await paste('<b style="font-weight:normal;" id="docs-internal-guid-1"><h1><span style="font-weight:400">定義</span></h1><p><span style="font-weight:400">これは</span><span style="font-weight:700">大事</span></p><ul><li><p>一</p></li><li><p>二</p></li></ul></b>'); }, /分かれる。\n\n# 定義\n\nこれは\*\*大事\*\*\n\n- 一\n- 二\n/],
  ['a paste from a spreadsheet', A, async () => { await put('分かれる。', 5); await paste('<google-sheets-html-origin><style>td{border:1px}</style><table><tbody><tr><td style="font-weight:bold">月</td><td>売上</td></tr><tr><td>1月</td><td>100</td></tr></tbody></table></google-sheets-html-origin>'); }, /分かれる。\n\n\| 月 \| 売上 \|\n\|---\|---\|\n\| 1月 \| 100 \|\n/],
  ['a paste that carries a script', A, async () => { await put('三つ'); await paste('<script>alert(1)</script><a href="javascript:alert(1)">悪</a><img src="https://example.com/x.png"><a href="https://example.com/a(b)">良</a>'); }, A.replace('三つ', '悪[良](https://example.com/a%28b%29)三つ')],
  ['pasted markdown is read', A, async () => { await put('分かれる。', 5); await paste('', '## 題\n\n- x\n- y'); }, /分かれる。\n\n## 題\n\n- x\n- y/],
  // Markdown as it is typed: made into what it says once it is whole, the way
  // an online document does.
  ['## and a space before a heading', A, async () => { await put('分解'); await type('## '); }, A.replace('# 分解', '## 分解')],
  ['# and a space before a paragraph', A, async () => { await put('売上は'); await type('# '); }, A.replace('売上は三つの数の積に、\nちょうど', '# 売上は三つの数の積に、ちょうど')],
  ['### and a space on an empty line, and then the words', '', async () => { await type('### 題'); }, /^### 題\n?$/],
  ['the same marks twice', A, async () => { await put('分解'); await type('# '); }, A],
  ['a heading typed with an input method', '', async () => { await convert(['＃＃'], '＃＃'); await convert(['　'], '　'); await type('題'); }, /^## 題\n?$/],
  ['# without a space', A, async () => { await put('売上は'); await type('#'); }, A.replace('売上は', '#売上は')],
  ['- and a space before a paragraph', A, async () => { await put('売上は'); await type('- '); }, /^# 分解\n\n- 売上は三つの数の積に、ちょうど分かれる。\n/],
  ['1. and a space on an empty line', '', async () => { await type('1. 甲'); await enter(); await type('乙'); }, /^1\. 甲\n2\. 乙\n?$/],
  ['- and a space in a list is words', A, async () => { await put('二つめ'); await type('- '); }, A.replace('- 二つめ', '- - 二つめ')],
  ['bold typed', A, async () => { await put('三つ'); await type('**x**y'); }, A.replace('三つ', '**x**y三つ')],
  ['italic typed', A, async () => { await put('三つ'); await type('*x*'); await type('、'); }, A.replace('三つ', '*x*、三つ')],
  ['bold and italic typed', A, async () => { await put('三つ'); await type('***x***、'); }, A.replace('三つ', '***x***、三つ')],
  ['code typed', A, async () => { await put('三つ'); await type('`x`y'); }, A.replace('三つ', '`x`y三つ')],
  ['a link typed', A, async () => { await put('三つ'); await type('[x](https://example.com/)y'); }, A.replace('三つ', '[x](https://example.com/)y三つ')],
  ['a multiplication is not italic', '', () => type('2 * 3 * 4'), /^2 \* 3 \* 4\n?$/],
  ['``` on an empty line', '', async () => { await type('```SELECT 1'); await enter(); await type('FROM t'); }, /^```\nSELECT 1\nFROM t\n```\n?$/],
  ['marks in code are words', P, async () => { await put('SELECT'); await type('# **x**'); }, P.replace('SELECT', '# **x**SELECT')],
  ['a heading undone is what was typed', A, async () => { await put('分解'); await type('## '); await undo(); const seen = await evalJS('w.root.firstChild.textContent'); if (seen !== '## 分解') throw new Error(seen); await undo(); }, A],
  // Every block can be left for a line under it.
  ['two Enters leave a block of code', '```\na\n```\n', async () => { await put('a', 1); await enter(); await enter(); await type('後'); }, /^```\na\n```\n\n後\n?$/],
  ['Enter in an empty last row leaves the table', '| a | b |\n|---|---|\n| 1 | 2 |\n', async () => { await put('2', 1); await enter(); await enter(); await type('後'); }, /^\| a \| b \|\n\|---\|---\|\n\| 1 \| 2 \|\n\n後\n?$/],
  ['two Enters leave a quotation', '> 引用\n', async () => { await put('引用', 2); await enter(); await enter(); await type('後'); }, /^> 引用\n\n後\n?$/],
  ['everything deleted', A, async () => { await evalJS('getSelection().selectAllChildren(w.root)'); await back(); await type('新'); }, /^(# )?新\n?$/],
];
for (const [name, text, does, want] of cases) {
  try {
    await open(text);
    await does();
    await is(name, want);
    const odd = await evalJS('w.odd()');
    if (odd) fail(`${name}: the page is not what is kept`, odd);
    for (let i = 0; i < 30; i++) await undo();
    if (await read() !== text) fail(`${name}: undone`, json(await read()));
  } catch (e) { fail(name, e.message); }
}
await open(A);
await put('三つ');
await type('X');
await undo();
await redo();
await is('undo, and done again', A.replace('三つ', 'X三つ'));
await open('- **太い**\n');
await put('太い', 1);
await sleep(50);
const names = await evalJS('[...w.names]');
if (names.join() === 'bold,bullets') console.log('ok   the buttons for what the caret is in'); else fail('the buttons for what the caret is in', names.join());

// --- documents as they are ---

const documents = dir => readdirSync(dir, { withFileTypes: true }).flatMap(e => (e.isDirectory() ? documents(join(dir, e.name)) : e.name.endsWith('.md') ? [join(dir, e.name)] : []));
let drawn = 0;
for (const file of ['kb', 'examples'].flatMap(documents)) {
  const body = readFileSync(file, 'utf8').replace(/\r\n/g, '\n').replace(/^---\n[^]*?\n---\n/, '');
  await open(body);
  if (await read() !== body) fail(file, 'drawn and read back, it is not the text it was'); else drawn++;
}
console.log(`ok   ${drawn} documents are the same when nothing is written`);

// --- random edits ---

const rnd = n => { seed = (seed * 1103515245 + 12345) % 2147483648; return Math.floor(seed / 65536) % n; };
const MIXED = '# 分解\n\n売上は**三つ**の数の積に、\nちょうど`分かれる`。\n\n- 一つめ\n- 二つめ\n  - 中\n\n| 名前 | 値 |\n|---|---:|\n| a | 1 |\n\n```sql\nSELECT 1\nFROM t\n```\n\n後の[売上](/metrics/revenue.md)を見る。\n\n1. 甲\n2. 乙\n';
const EDITS = {
  type: () => type('x'), convert: () => convert(['かん'], '漢'), enter, back,
  marks: () => type(['# ', '## ', '- ', '1. ', '**x**', '*x*', '`x`'][rnd(7)]), leave: async () => { await enter(); await enter(); },
  paste: () => paste('<h2>題</h2><p>段<b>落</b></p>'), link: () => act('link', '売上', '/m.md'),
  ...Object.fromEntries(['bold', 'code', 'heading', 'bullets', 'numbers', 'table'].map(name => [name, () => act(name)])),
};
let broken = 0;
for (let n = 0; n < RUNS && broken < 5; n++) {
  await open(MIXED);
  const did = [];
  let why = '';
  try {
    for (let k = 0; k < 5 && !why; k++) {
      const where = [rnd(40), rnd(30), rnd(3) ? 0 : rnd(12)], name = Object.keys(EDITS)[rnd(Object.keys(EDITS).length)];
      did.push(`${name}(${where})`);
      await evalJS(`w.pick(${where})`);
      await EDITS[name]();
      why = await evalJS('w.odd()');
    }
    if (!why) { for (let i = 0; i < 30; i++) await undo(); if (await read() !== MIXED) why = 'undone, it is ' + json(await read()); }
  } catch (e) { why = e.message; }
  if (why) { broken++; fail(did.join(' '), why); }
}
if (!broken) console.log(`ok   ${RUNS} runs of random edits`);

// Joining two blocks, Chrome tries to keep the look of the second in a style
// of its own, and the page's policy refuses it. That is wanted, and said aloud.
const said = e => e.params.entry?.text ?? e.params.exceptionDetails?.exception?.description ?? json(e.params);
for (const e of consoleErrors(events)) if (!said(e).startsWith('Applying inline style violates')) fail('the console', said(e));
kill();
console.log(failures ? `\nwriting: ${failures} failed` : '\nwriting: all passed');
process.exit(failures ? 1 : 0);
