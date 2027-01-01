// A directory's history as sentences (log.js), and the bar above it
// (place.js).

import assert from 'node:assert/strict';
import { test } from 'node:test';
import { LOG_KINDS, byDay, gather, goneFiles, logHTML, revisionSaid } from '../static/js/log.js';
import { conceptBar, conceptLogBar, ofPlace, placeBar } from '../static/js/place.js';

const suzuki = { kind: 'human', name: 'suzuki@example.jp' };
const bot = { kind: 'process', name: 'canary' };
// Local clock times, so that a day is the reader's in any time zone.
const at = (day, h, m, s = 0) => new Date(2026, 7, day, h, m, s).toISOString();
const row = (path, change, changed_at, more) => ({ path, change, changed_at, changed_by: suzuki, ...more });
const text = html => html.replace(/<[^>]+>/g, '').replace(/\s+/g, ' ');

test('rows fall under days, newest first', () => {
  const days = byDay([row('a.md', 'update', at(3, 0, 5)), row('a.md', 'update', at(2, 23, 55)), row('b.md', 'create', at(2, 9, 0))]);
  assert.deepEqual(days.map(d => [d.key, d.rows.length]), [['2026-08-03', 1], ['2026-08-02', 2]]);
});

test('one sitting is one line, and says who, what and which', () => {
  const rows = [
    row('m/b.md', 'verify', at(2, 12, 8), { title: '粗利' }),
    row('m/a.md', 'verify', at(2, 12, 0), { title: '売上' }),
  ];
  assert.equal(gather(rows).length, 1);
  const html = logHTML(rows, { dir: 'm' });
  assert.match(text(html), /suzuki@example\.jp が粗利、売上を検証/);
  assert.match(html, /href="#\/k\/m\/a" title="m\/a"/);
  assert.match(html, /class="stamp human-reviewed"/);
});

test('what is not the same act stays apart', () => {
  const lone = (a, b) => assert.equal(gather([a, b]).length, 2);
  lone(row('a.md', 'verify', at(2, 12, 11)), row('b.md', 'verify', at(2, 12, 0))); // too long between
  lone(row('a.md', 'verify', at(2, 12, 1)), row('b.md', 'update', at(2, 12, 0)));
  lone(row('a.md', 'verify', at(2, 12, 1)), row('b.md', 'verify', at(2, 12, 0), { changed_by: bot }));
  lone(row('a.md', 'update', at(2, 12, 1)), row('a.csv', 'update', at(2, 12, 0)));
  lone(row('a.md', 'reject', at(2, 12, 1), { note: '重複' }), row('b.md', 'reject', at(2, 12, 0), { note: '別の理由' }));
});

test('an act does not reach over another unless they are the same instant', () => {
  const over = gather([row('a.md', 'create', at(2, 12, 2)), row('b.md', 'verify', at(2, 12, 1)), row('c.md', 'create', at(2, 12, 0))]);
  assert.equal(over.length, 3);
  // An import writes concepts and files in one transaction, and the log
  // orders those by path.
  const t = at(2, 12, 0);
  const one = gather([row('a.md', 'create', t), row('b.csv', 'create', t), row('c.md', 'create', t), row('d.csv', 'create', t)]);
  assert.deepEqual(one.map(a => a.items.map(i => i.path)), [['a.md', 'c.md'], ['b.csv', 'd.csv']]);
});

test('a concept changed several times in a sitting is named once', () => {
  const html = logHTML([row('a.md', 'update', at(2, 12, 2), { title: '売上' }), row('a.md', 'update', at(2, 12, 0), { title: '売上' })]);
  assert.match(text(html), /が売上\(2 回\)を更新/);
});

test('names past the eighth fold', () => {
  const html = logHTML(Array.from({ length: 10 }, (_, i) => row(`c${i}.md`, 'create', at(2, 12, 0))));
  assert.match(text(html), /c7 ほか 2 件を作成/);
  assert.match(html, /<details><summary[^>]*>ほか 2 件を表示<\/summary><p><a[^>]*>c8</);
});

test('a deletion is one word and one mark, with a reason or without', () => {
  const said = change => logHTML([row('a.md', change, at(2, 12, 0))]);
  assert.match(text(said('delete')), /が a を削除/);
  assert.equal(said('reject'), said('delete'));
  const ruled = LOG_KINDS.find(k => k.key === 'rulings');
  assert.deepEqual(['verify', 'reject', 'delete', 'update'].map(change => ruled.has({ change })), [true, true, true, false]);
});

test('a job confirms, a deletion has its reason and no stamp', () => {
  assert.match(text(logHTML([row('a.md', 'verify', at(2, 12, 0), { changed_by: bot })])), /canary が a を自動で確認/);
  const html = logHTML([row('a.md', 'reject', at(2, 12, 0), { note: '<b>二重</b>' })]);
  assert.match(html, /&lt;b&gt;二重/);
  assert.doesNotMatch(html, /human-reviewed/);
});

test('a file is named from the directory, and links while it is there', () => {
  const rows = [
    row('m/a/old.csv', 'delete', at(2, 12, 0)), row('m/a/new.csv', 'create', at(1, 12, 0)), row('m/a/old.csv', 'create', at(1, 9, 0)),
  ];
  const gone = goneFiles(rows);
  assert.deepEqual([...gone], ['m/a/old.csv']);
  const html = logHTML(rows, { dir: 'm', files: '/api/v1/bundle/', gone });
  assert.match(html, /href="\/api\/v1\/bundle\/m\/a\/new\.csv"[^>]*>a\/new\.csv</);
  assert.doesNotMatch(html, /href="[^"]*old\.csv/);
  assert.match(text(html), /がファイル a\/old\.csv を削除/);
});

test('a word the page does not know is shown as it came', () => {
  const r = row('a.md', 'constructor', at(2, 12, 0), { changed_by: undefined });
  assert.match(text(logHTML([r])), /不明なユーザー: a\(constructor\)/);
  assert.match(text(revisionSaid(r)), /不明なユーザー: constructor/);
  assert.equal(LOG_KINDS.find(k => k.key === 'changes').has(r), true);
});

test('a revision is said without the name the page already has', () => {
  assert.equal(text(revisionSaid(row('a.md', 'verify', at(2, 12, 0)))), 'suzuki@example.jp が検証');
  assert.equal(text(revisionSaid(row('a.md', 'add_file', at(2, 12, 0)))), 'suzuki@example.jp がファイルを追加');
});

test('the bar says which directory and which page of it', () => {
  const bar = placeBar('sales/metrics', 'log');
  assert.match(bar, /<span aria-current="page">metrics<\/span>/);
  assert.match(bar, /<a href="#\/log\/in\/sales\/metrics" aria-current="page">履歴/);
  assert.match(bar, /<a class="policy-only" href="#\/access\/in\/sales\/metrics">/);
  assert.match(placeBar('', 'index'), /<span aria-current="page">ナレッジ全体<\/span>[\s\S]*<a href="#\/" aria-current="page">内容/);
  // What can be done here comes between the path and the tabs.
  assert.match(placeBar('sales', 'index', { acts: '<b>x</b>' }), /<\/nav>\s*<div class="place-acts"><b>x<\/b><\/div>\s*<nav class="place-tabs"/);
  assert.doesNotMatch(bar, /place-acts/);
  // A concept's is the same bar without them: they belong to directories.
  const concept = conceptBar('sales/metrics/revenue', '売上', '<b>x</b>');
  assert.match(concept, /<a href="#\/dir\/sales\/metrics">metrics<\/a>[\s\S]*<span aria-current="page">売上<\/span>[\s\S]*<div class="place-acts"><b>x<\/b><\/div>/);
  assert.doesNotMatch(concept, /place-tabs/);
  // Its history is a page under it, and the path leads back.
  const log = conceptLogBar('sales/metrics/revenue', '売上');
  assert.match(log, /<a href="#\/dir\/sales\/metrics">metrics<\/a><a href="#\/k\/sales\/metrics\/revenue">売上<\/a><span aria-current="page">履歴<\/span>/);
  assert.doesNotMatch(log, /place-tabs/);
  assert.equal(ofPlace('metrics', '履歴'), 'metrics の履歴');
  assert.equal(ofPlace('売上', '履歴'), '売上の履歴');
});
