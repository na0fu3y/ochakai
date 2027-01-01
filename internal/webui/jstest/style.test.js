// The stylesheet stays on its own scale (docs/spec/webui.md, 見た目).
//
// Every length, size, weight and colour in app.css is one of the
// variables its :root declares. What this reads is the text of the file:
// a literal value outside :root, a breakpoint that is not one of the
// three, a variable nobody declared or nobody uses, and a pair of
// colours that falls short of the contrast the page promises, in either
// theme and with more contrast asked for.

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync } from 'node:fs';

const at = p => new URL(`../static/${p}`, import.meta.url);
const css = readFileSync(at('app.css'), 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
const js = readdirSync(at('js'), { recursive: true })
  .filter(f => f.endsWith('.js')).map(f => readFileSync(at(`js/${f}`), 'utf8')).join('\n');

// The rules with the declarations of :root and the conditions of @media
// and @container taken out: what is left is where a literal is a stray.
const roots = /:root\s*\{[^}]*\}/g;
const rules = css.replace(roots, '').replace(/@(?:media|container)[^{]*\{/g, '{');

test('a length is a variable', () => {
  const stray = [...rules.matchAll(/(?<![\w.#-])-?[\d.]+(?:px|r?em|ch|pt)\b/g)]
    .filter(m => !/(?:width|height): 1em$/.test(rules.slice(0, m.index) + m[0])) // an icon as tall as its words
    .map(m => rules.slice(rules.lastIndexOf('\n', m.index) + 1, rules.indexOf('\n', m.index)).trim());
  assert.deepEqual(stray, []);
});

test('type is on the scale', () => {
  for (const [, prop, value] of rules.matchAll(/(?<![\w-])(font-size|line-height|font-weight):\s*([^;}]+)/g)) {
    assert.match(value.trim(), /^(var\(--[\w-]+\)|inherit|400|600|0)$/, `${prop}: ${value}`);
  }
});

test('a corner is on the scale', () => {
  for (const [, value] of rules.matchAll(/border(?:-[a-z]+)*-radius:\s*([^;}]+)/g)) {
    for (const v of value.trim().split(/\s+/)) assert.match(v, /^(var\(--r\d+\)|50%|0|inherit)$/, value);
  }
});

test('only what floats has a shadow', () => {
  for (const [, value] of rules.matchAll(/box-shadow:\s*([^;}]+)/g)) assert.match(value.trim(), /^(var\(--float\)|none)$/);
});

test('a colour is a variable', () => {
  assert.deepEqual(rules.match(/#[\da-f]{3,8}\b(?=[^{}]*[;}])|\b(?:rgb|hsl)a?\(/gi) || [], []);
});

test('there are three breakpoints, and scripts use the same ones', () => {
  const allowed = ['37.5em', '52.5em', '64em', '37.49em', '52.49em', '63.99em'];
  const queries = [...css.matchAll(/@media[^{]*/g), ...js.matchAll(/matchMedia\([^)]*\)/g)].map(m => m[0]).join('\n');
  const used = [...queries.matchAll(/width:\s*([\w.]+)/g)].map(m => m[1]);
  assert.ok(used.length > 0);
  assert.deepEqual(used.filter(w => !allowed.includes(w)), []);
});

test('every variable is declared and used', () => {
  const declared = new Set([...css.matchAll(/(--[\w-]+)\s*:/g)].map(m => m[1]));
  declared.add('--side-w'); // sidebar.js writes the dragged width
  const used = new Set([...(css + js).matchAll(/var\((--[\w-]+)/g)].map(m => m[1]));
  assert.deepEqual([...used].filter(v => !declared.has(v)), []);
  assert.deepEqual([...declared].filter(v => !used.has(v)), []);
});

// The four palettes, each the declarations that apply under it in order.
function palette(dark, more) {
  const vars = {};
  const media = /@media([^{]*)\{\s*:root\s*\{([^}]*)\}\s*\}/g;
  const read = body => { for (const [, k, v] of body.matchAll(/(--[\w-]+):\s*([^;]+)/g)) vars[k] = v; };
  read(css.replace(media, '').match(roots).join(''));
  for (const [, cond, body] of css.matchAll(media)) {
    if (/width|pointer/.test(cond)) continue;
    if (/dark/.test(cond) && !dark) continue;
    if (/contrast/.test(cond) && !more) continue;
    read(body);
  }
  return name => {
    let v = vars[name];
    while (/^var\(/.test(v)) v = vars[v.slice(4, -1)];
    return v;
  };
}

function luminance(hex) {
  const [r, g, b] = [1, 3, 5].map(i => parseInt(hex.slice(i, i + 2), 16) / 255)
    .map(c => (c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4));
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function contrast(a, b) {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
}

for (const [name, dark, more] of [['light', false, false], ['dark', true, false], ['light, more contrast', false, true], ['dark, more contrast', true, true]]) {
  test(`text reads at 7:1 and marks at 4.5:1: ${name}`, () => {
    const c = palette(dark, more);
    const pairs = ['--ink', '--sub', '--link', '--miss', '--ok', '--draft', '--old']
      .flatMap(t => ['--bg', '--panel', '--raised', '--pick'].map(s => [t, s, 7]));
    // Only --ink is written on the bar, a highlight and a diff; the bowl
    // and the focus ring stand on the bar too, and a control's edge is
    // seen at 3:1.
    pairs.push(...['--head', '--mark', '--add', '--del'].map(s => ['--ink', s, 7]),
      ['--miss', '--del', 7], ['--on-fill', '--fill', 7],
      ['--ink', '--chosen', 7],
      // What is chosen is told from what the pointer is on.
      ...['--bg', '--panel', '--pick'].map(s => ['--chosen', s, 1.15]),
      ...['--bg', '--head'].map(s => ['--brand', s, 4.5]), ['--link', '--head', 3],
      ...['--bg', '--panel', '--raised', '--pick'].map(s => ['--seal', s, 4.5]),
      ...['--bg', '--panel', '--raised'].map(s => ['--edge', s, 3]));
    for (const [fg, bg, least] of pairs) {
      const got = contrast(c(fg), c(bg));
      assert.ok(got >= least, `${fg} on ${bg} is ${got.toFixed(2)}:1, under ${least}:1`);
    }
  });
}
