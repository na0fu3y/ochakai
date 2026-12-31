// What a pull request does to the screens: two walks of screens.json
// (walk.mjs), one over the build before the change and one over the
// build after, compared shot by shot.
//
//   node internal/webui/jstest/screens.mjs <before> <after> <outdir>
//
// The outdir gets the two sides of every shot that differs, the same two
// cut to what changed and marked (shots.mjs), and a comment.md that lays
// them out, with IMAGES standing where the address of the images goes —
// the `screens` workflow knows it only once it has pushed them.
//
// Compared as bytes, not by a threshold: one Chrome on one machine draws
// one page one way, and the workflow gives both sides the same rows in
// the database. A shot that differs with nothing changed is a walk that
// is not still, and is fixed there.

import { copyFileSync, mkdirSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { compare, cutFor, decode, encode, marksOf, show } from './shots.mjs';

export const IMAGES = '{{IMAGES}}';

// "07-concept-missing-desktop.png" → its shot and its width. The number
// is dropped: a shot that failed on one side shifts every later one.
export function parseShot(file) {
  const m = /^\d+-([a-z0-9-]+)-(desktop|narrow)\.png$/.exec(file);
  return m && { shot: m[1], width: m[2] };
}

// before and after are maps from "shot-width" to PNG bytes; the answer
// keeps the walk's order and holds only what differs.
export function changedShots(before, after) {
  return [...new Set([...after.keys(), ...before.keys()])].filter(k => {
    const [b, a] = [before.get(k), after.get(k)];
    return !b || !a || !b.equals(a);
  }).map(key => ({ key, before: before.has(key), after: after.has(key) }));
}

// The steps that found nothing to act on in the build after the change.
// Before it they are expected — a new control is not there yet.
export function brokenSteps(text) {
  return [...new Set(text.split('\n')
    .map(l => l.replace(/^(note|- desktop|- narrow): /, ''))
    .filter(l => /^step \d+.*(: nothing named | threw: )/.test(l)))];
}

const picture = (s, side) => s[side]
  ? `<a href="${IMAGES}/${s.key}-${side}.png"><img src="${IMAGES}/${s.key}-${side}${s.marked ? '-marked' : ''}.png" alt="${s.key}, ${side}"></a>`
  : 'not captured';
const pair = s => s.wide
  ? `| Before |\n|---|\n| ${picture(s, 'before')} |\n\n| After |\n|---|\n| ${picture(s, 'after')} |`
  : `| Before | After |\n|---|---|\n| ${picture(s, 'before')} | ${picture(s, 'after')} |`;
const named = s => s.key.replace(/-(desktop|narrow)$/, '');

// The shots of one width: what each adds, and then the names of those that
// only repeat a change already shown.
function sections(shots) {
  const repeats = shots.filter(s => s.repeat);
  return [
    ...shots.filter(s => !s.repeat).map(s => `#### ${named(s)}\n\n${pair(s)}`),
    ...(repeats.length ? [`Nothing but changes already marked above: ${repeats
      .map(s => `[${named(s)}](${IMAGES}/${s.key}-after.png)`).join(', ')}.`] : []),
  ];
}

export function comment(changed, total, broken) {
  const wide = changed.filter(s => s.key.endsWith('-desktop'));
  const narrow = changed.filter(s => s.key.endsWith('-narrow'));
  return [
    '### Screens',
    changed.length
      ? `${changed.length} of ${total} shots differ from the base branch.`
      : `None of the ${total} shots differs from the base branch.`,
    ...(changed.some(s => s.marked) ? ['Pink is what changed, in the first shot that has it; blue is what only moved. '
      + 'A grey band is rows left out. A picture opens the whole shot.'] : []),
    ...sections(wide),
    ...(narrow.length
      ? [`<details><summary>Narrow layout (${narrow.length})</summary>`, ...sections(narrow), '</details>'] : []),
    ...(broken.length
      ? ['Steps in `internal/webui/jstest/screens.json` that this build no longer answers to:',
        '```\n' + broken.join('\n') + '\n```'] : []),
    'A state missing here is a step missing from `internal/webui/jstest/screens.json`.',
  ].join('\n\n') + '\n';
}

// The width, in the shot's own pixels, past which two pictures side by side
// are too small to read in a comment.
const SHARED_ROW = 1400;

function mark(s, before, after, seen, out) {
  const [was, is] = [decode(before), decode(after)];
  const marks = marksOf(compare(was, is), seen);
  if (!marks) { s.repeat = true; return; }
  const both = [...marks.before, ...marks.after];
  for (const [side, shot] of [['before', was], ['after', is]]) {
    // A side with nothing to mark shows the same place on its page.
    const cut = cutFor(shot, marks[side].length ? marks[side] : both, both);
    s.wide = cut.x1 - cut.x0 + 1 > SHARED_ROW;
    writeFileSync(join(out, `${s.key}-${side}-marked.png`), encode(show(shot, marks[side], cut, marks.moved)));
  }
  s.marked = true;
}

function main([beforeDir, afterDir, out]) {
  const load = dir => new Map(readdirSync(dir).sort().flatMap(f => {
    const s = parseShot(f);
    return s ? [[`${s.shot}-${s.width}`, { path: join(dir, f), bytes: readFileSync(join(dir, f)) }]] : [];
  }));
  const [before, after] = [load(beforeDir), load(afterDir)];
  // A walk that took nothing would otherwise read as nothing changed.
  if (!before.size || !after.size) {
    console.error(`screens: no shots in ${before.size ? afterDir : beforeDir}`);
    process.exit(1);
  }
  const bytes = m => new Map([...m].map(([k, v]) => [k, v.bytes]));
  const changed = changedShots(bytes(before), bytes(after));
  rmSync(out, { recursive: true, force: true });
  mkdirSync(out, { recursive: true });
  const seen = { desktop: new Set(), narrow: new Set() };
  for (const s of changed) {
    if (s.before && s.after) mark(s, before.get(s.key).bytes, after.get(s.key).bytes, seen[s.key.split('-').pop()], out);
    if (s.before) copyFileSync(before.get(s.key).path, join(out, `${s.key}-before.png`));
    if (s.after) copyFileSync(after.get(s.key).path, join(out, `${s.key}-after.png`));
  }
  const said = readdirSync(afterDir).filter(f => /\.(txt|md)$/.test(f))
    .map(f => readFileSync(join(afterDir, f), 'utf8')).join('\n');
  const total = new Set([...before.keys(), ...after.keys()]).size;
  writeFileSync(join(out, 'comment.md'), comment(changed, total, brokenSteps(said)));
  console.log(`screens: ${changed.length} of ${total} shots differ${changed.map(s => '\n  ' + s.key).join('')}`);
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) main(process.argv.slice(2));
