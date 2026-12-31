// What the head of a concept's page says about using it (standing.js).

import assert from 'node:assert/strict';
import { test } from 'node:test';
import { goneStanding, standingOf, successorOf } from '../static/js/standing.js';

const now = Date.parse('2026-08-10T00:00:00Z');
const human = (name, at) => ({ by: { kind: 'human', name }, at });
const job = (name, at) => ({ by: { kind: 'process', name }, at });
const verified = [human('suzuki@example.jp', '2026-08-02T12:00:00Z')];
const failed = [{ outcome: 'failed', by: { kind: 'human', name: 'sato@example.jp' }, at: '2026-08-05T12:00:00Z', note: '先週と合わない' }];
const said = (entry, observed, more) => standingOf(entry, observed, { now, ...more });

test('a tier is said with who gave it, and only a confirmation confirms', () => {
  const person = said({ trust: 'human-reviewed' }, { verified });
  assert.match(person.lead, /suzuki@example\.jp が .*に検証。$/);
  assert.equal(person.confirms, true);
  assert.deepEqual(person.acts, []);

  // The job confirmed again after the person did: the person's name stays
  // on the person's tier.
  const both = said({ trust: 'human-reviewed' }, { verified: [...verified, job('canary', '2026-08-09T12:00:00Z')] });
  assert.match(both.lead, /suzuki.*計 2 回/);

  const machine = said({ trust: 'machine-confirmed' }, { verified: [job('canary', '2026-08-02T12:00:00Z')] });
  assert.match(machine.lead, /canary.*自動で確認/);
  assert.match(machine.rest, /人はまだ検証していません/);

  const nobody = said({ trust: 'unverified' }, {});
  assert.equal(nobody.lead, 'まだ誰も検証していません。');
  assert.equal(nobody.confirms, false);
  assert.deepEqual([nobody.acts[0], nobody.ask], ['verify', true]);
});

test('what a reader has to act on first is the sentence, and the rest follows it', () => {
  const late = said({ trust: 'human-reviewed', stale_after: '2026-08-01' }, { verified });
  assert.match(late.lead, /2026-08-01 を過ぎています/);
  assert.match(late.rest, /suzuki@example\.jp/);
  assert.equal(late.confirms, false);

  const wrong = said({ trust: 'human-reviewed', stale_after: '2026-08-01' }, { verified }, { failed });
  assert.match(wrong.lead, /合わなかったという報告/);
  assert.match(wrong.rest, /先週と合わない/);
  assert.match(wrong.rest, /2026-08-01 を過ぎています/);
  assert.deepEqual(wrong.acts, ['edit', 'reports']);

  const old = said({ trust: 'human-reviewed', status: 'deprecated', status_note: '新しい売上に置き換えました。' }, { verified });
  assert.equal(old.lead, '非推奨です。');
  assert.match(old.rest, /^このナレッジは使わないでください。新しい売上に置き換えました。/);
  assert.deepEqual(old.acts, []);
  // The successor the document names is what a reader needs next.
  const replaced = said({ status: 'deprecated', links: [{ target: 'metrics/net', text: '純売上' }, { target: 'metrics/new', text: 'superseded_by' }] }, {});
  assert.deepEqual(replaced.acts, ['successor']);
  assert.equal(successorOf({ status: 'stable', links: [{ target: 'metrics/new', text: 'superseded_by' }] }), '');
});

test('a deadline that has not passed says nothing, and one nobody can read says so', () => {
  assert.equal(said({ trust: 'human-reviewed', stale_after: '2026-09-01' }, { verified }).confirms, true);
  assert.match(said({ trust: 'human-reviewed', stale_after: 'malformed' }, { verified }).lead, /日時として読み取れません/);
});

test('an edit after the verification is named, with the way to see it', () => {
  const s = said({ trust: 'unverified' }, { verified, generated: { by: { kind: 'process', name: 'etl' }, at: '2026-08-04T12:00:00Z' } });
  assert.equal(s.lead, '検証のあとに内容が変わりました。');
  assert.match(s.rest, /suzuki.*etl/);
  assert.deepEqual(s.acts, ['verify', 'history']);
});

test('what a writer said about the status is kept on a concept that is in use', () => {
  assert.match(said({ trust: 'human-reviewed', status: 'stable', status_note: '来期に見直す。' }, { verified }).rest, /来期に見直す。$/);
});

test('a concept that is gone says who removed it and why', () => {
  const by = { kind: 'human', name: 'suzuki@example.jp' };
  const at = '2026-08-02T12:00:00Z';
  const rejected = goneStanding({ change: 'reject', changed_by: by, changed_at: at, note: '定義が違う' });
  assert.match(rejected.lead, /却下しました/);
  assert.equal(rejected.rest, '理由: 定義が違う');
  assert.match(goneStanding({ change: 'delete', changed_by: by, changed_at: at }).lead, /削除しました/);
});
