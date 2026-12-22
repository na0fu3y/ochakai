// What a pull request does to the screens: two walks of screens.json
// (walk.mjs), one over the build before the change and one over the
// build after, compared shot by shot.
//
//   node internal/webui/jstest/screens.mjs <before> <after> <outdir>
//
// The outdir gets the two sides of every shot that differs and a
// comment.md that lays them out, with IMAGES standing where the address
// of the images goes — the `screens` workflow knows it only once it has
// pushed them.
//
// Compared as bytes, not by a threshold: one Chrome on one machine draws
// one page one way, and the workflow gives both sides the same rows in
// the database. A shot that differs with nothing changed is a walk that
// is not still, and is fixed there.

import { copyFileSync, mkdirSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';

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

const pair = s => `| Before | After |\n|---|---|\n| ${['before', 'after'].map(side => s[side]
  ? `<a href="${IMAGES}/${s.key}-${side}.png"><img src="${IMAGES}/${s.key}-${side}.png" alt="${s.key}, ${side}"></a>`
  : 'not captured').join(' | ')} |`;

export function comment(changed, total, broken) {
  const wide = changed.filter(s => s.key.endsWith('-desktop'));
  const narrow = changed.filter(s => s.key.endsWith('-narrow'));
  const section = s => `#### ${s.key.replace(/-(desktop|narrow)$/, '')}\n\n${pair(s)}`;
  return [
    '### Screens',
    changed.length
      ? `${changed.length} of ${total} shots differ from the base branch.`
      : `None of the ${total} shots differs from the base branch.`,
    ...wide.map(section),
    ...(narrow.length
      ? [`<details><summary>Narrow layout (${narrow.length})</summary>`, ...narrow.map(section), '</details>'] : []),
    ...(broken.length
      ? ['Steps in `internal/webui/jstest/screens.json` that this build no longer answers to:',
        '```\n' + broken.join('\n') + '\n```'] : []),
    'A state missing here is a step missing from `internal/webui/jstest/screens.json`.',
  ].join('\n\n') + '\n';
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
  for (const s of changed) {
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
