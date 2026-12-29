// The values a reader sees, and the paths a click follows.

import { test } from 'node:test';
import assert from 'node:assert/strict';

import { PREVIEW_CHARS, PREVIEW_LINES, actorStr, causeOf, conceptURL, crumbTrail, daysSince, dirHash, displayTitle, editedSinceVerified, entryHash, failed, fmtAge, fmtDateTime, fmtSize, headingHash, isVerified, lastVerification, parseActorText, parseKPath, plainSnippet, previewHead, provenanceRows, receivedRows, trustOf } from '../static/js/format.js';
import { esc } from '../static/js/escape.js';

test('an id keeps its slashes and encodes everything else', () => {
  // The id is a path (design doc 0016), so its separators are real; a
  // segment with a space or a hash is not.
  assert.equal(entryHash({ id: 'metrics/revenue' }), '#/k/metrics/revenue');
  assert.equal(entryHash({ id: 'a b/c#d' }), '#/k/a%20b/c%23d');
  assert.equal(conceptURL('metrics/revenue'), '/api/v1/bundle/metrics/revenue.md');
});

test('a heading link carries the concept and the section together', () => {
  assert.equal(headingHash('metrics/revenue', '定義'), '#/k/metrics/revenue?h=%E5%AE%9A%E7%BE%A9');
  // And comes back apart the same way.
  assert.deepEqual(parseKPath('metrics/revenue?h=%E5%AE%9A%E7%BE%A9'),
    { id: 'metrics/revenue', heading: '定義' });
});

test('a route with no heading is the concept alone', () => {
  assert.deepEqual(parseKPath('metrics/revenue'), { id: 'metrics/revenue', heading: '' });
  assert.deepEqual(parseKPath(''), { id: '', heading: '' });
});

test('the id is decoded segment by segment, after the heading is cut off', () => {
  // An encoded slash inside a segment is part of the segment, not a
  // separator — the same rule idPath writes with.
  assert.deepEqual(parseKPath('a%20b/c%23d?h=x'), { id: 'a b/c#d', heading: 'x' });
  // A "?h=" a writer put in a segment travels encoded, so the first one
  // in the raw path really is the route's own.
  const raw = 'a/' + encodeURIComponent('q?h=1');
  assert.deepEqual(parseKPath(raw), { id: 'a/q?h=1', heading: '' });
});

test('a malformed address is a bad address, not an exception', () => {
  // A truncated or hand-typed escape used to throw URIError out of the
  // router, which left the previous concept on screen under the new
  // address. The raw text finds nothing, which is what happened.
  assert.deepEqual(parseKPath('metrics/revenue?h=%zz'), { id: 'metrics/revenue', heading: '%zz' });
  assert.deepEqual(parseKPath('metrics/%E3%81'), { id: 'metrics/%E3%81', heading: '' });
});

test('a directory hash tolerates a trailing slash', () => {
  assert.equal(dirHash('insights/q1'), '#/dir/insights/q1');
  assert.equal(dirHash('insights/q1/'), '#/dir/insights/q1');
  assert.equal(dirHash(''), '#/dir/');
});

test('a concept without a title is named by its last segment', () => {
  assert.equal(displayTitle({ id: 'metrics/revenue', title: 'Revenue' }), 'Revenue');
  assert.equal(displayTitle({ id: 'metrics/revenue' }), 'revenue');
  assert.equal(displayTitle({ id: 'metrics/revenue', title: '' }), 'revenue');
});

test('a breadcrumb links every directory and escapes every name', () => {
  assert.equal(crumbTrail([]), '<a href="#/">ナレッジ全体</a>');
  assert.match(crumbTrail(['a', 'b']), /<a href="#\/dir\/a">a<\/a><a href="#\/dir\/a\/b">b<\/a>/);
  // The leaf is the current page's own name, as text.
  assert.match(crumbTrail(['a'], '<x>'), /<span aria-current="page">&lt;x&gt;<\/span>$/);
});

test('an actor never loses who it was acting through', () => {
  // A person writing through an embedded application must not read like
  // one who wrote it themselves (design doc 0027).
  assert.equal(actorStr({ kind: 'human', name: 'a@b' }), 'a@b');
  assert.equal(actorStr({ kind: 'process', name: 'sa@p' }), 'process:sa@p');
  assert.equal(actorStr({ kind: 'process', name: 'sa@p', via: 'a@b', producer: 'claude/1' }),
    'process:sa@p(a@b 経由・claude/1 使用)');
  assert.equal(actorStr({ kind: 'process', name: 'sa@p', via: 'a@b' }), 'process:sa@p(a@b 経由)');
  assert.equal(actorStr({ kind: 'process', name: 'sa@p', producer: 'claude/1' }), 'process:sa@p(claude/1 使用)');
  assert.equal(actorStr(null), '');
  assert.equal(actorStr({ kind: 'human' }), '');
});

test('the record names who made it and who changed it, chain and all', () => {
  // The delegation chain is two identities wide and is never dropped
  // (design doc 0065 §3).
  const na0 = { kind: 'human', name: 'na0@x.jp', via: 'process:ui@p.iam.gserviceaccount.com' };
  const agent = { kind: 'process', name: 'sa@p', producer: 'claude/1' };
  assert.deepEqual(provenanceRows(
    { created_at: '2026-08-25T00:00:00Z', updated_at: '2026-08-31T00:00:00Z' },
    { created_by: agent, generated: { by: na0, at: '2026-08-31T00:00:00Z' } }), [
    { label: '作成', who: 'process:sa@p(claude/1 使用)', at: '2026-08-25T00:00:00Z' },
    { label: '更新', who: 'na0@x.jp(process:ui@p.iam.gserviceaccount.com 経由)', at: '2026-08-31T00:00:00Z' },
  ]);
});

test('the record says only what the ledgers say', () => {
  // Nothing was written after the creation, so there is no 更新 — and an
  // updated_at that only moved for a reformat is not one either, because
  // the date comes from generated.at (OKF SPEC §5.2).
  const created = { created_at: '2026-08-25T00:00:00Z', updated_at: '2026-08-31T00:00:00Z' };
  assert.deepEqual(provenanceRows(created, { created_by: { kind: 'human', name: 'a@b' }, generated: { at: '2026-08-25T00:00:00Z' } })
    .map(r => [r.label, r.who]), [['作成', 'a@b']]);
  // Events nobody recorded an actor for keep their dates, with no name.
  assert.deepEqual(provenanceRows(created, {}).map(r => [r.label, r.who]), [['作成', ''], ['更新', '']]);
});

test('trust defaults to unverified, and the newest verification wins', () => {
  assert.equal(trustOf({}), 'unverified');
  assert.equal(isVerified({}), false);
  assert.equal(isVerified({ trust: 'human-reviewed' }), true);
  assert.equal(lastVerification(null), null);
  assert.equal(lastVerification({ verified: [] }), null);
  // Stored oldest-first, so the last one is the newest (design doc 0043).
  assert.deepEqual(lastVerification({ verified: [{ at: '1' }, { at: '2' }] }), { at: '2' });
});

test('an edit after the newest verification is read from the two ledgers', () => {
  const verified = [{ at: '2026-08-01T00:00:00Z' }];
  // The content moved afterwards: the answer is when it moved, so the
  // page can say both dates.
  assert.equal(
    editedSinceVerified({ verified, generated: { at: '2026-08-20T00:00:00Z' } }),
    '2026-08-20T00:00:00Z');
  // Confirmed after the last change — the ordinary state of a verified
  // concept, and nothing to say.
  assert.equal(editedSinceVerified({ verified, generated: { at: '2026-07-01T00:00:00Z' } }), '');
  // A verification is stamped no earlier than the content it confirms,
  // so the instants can be equal and that is not an edit.
  assert.equal(editedSinceVerified({ verified, generated: { at: '2026-08-01T00:00:00Z' } }), '');
  // Nothing confirmed it, so there is no confirmation to be later than.
  assert.equal(editedSinceVerified({ generated: { at: '2026-08-20T00:00:00Z' } }), '');
  assert.equal(editedSinceVerified({ verified }), '');
  assert.equal(editedSinceVerified(null), '');
  assert.equal(editedSinceVerified({ verified, generated: { at: 'not a date' } }), '');
});

test('a date carries its clock time where the order of two events is the point', () => {
  // Two instants inside one day are one date, which is the case the
  // trust chip has to tell apart. The locale is the reader's, so what is
  // pinned is that the time is there and a bad value survives whole.
  const shown = fmtDateTime('2026-08-27T08:14:07Z');
  assert.match(shown, /\d{1,2}:\d{2}/);
  assert.notEqual(shown, fmtDateTime('2026-08-27T00:08:04Z'));
  assert.equal(fmtDateTime(''), '');
  assert.equal(fmtDateTime('not a date'), 'not a date');
});

test('an age reads as a person would say it', () => {
  assert.equal(fmtAge(null), '');
  assert.equal(fmtAge(0), '今日');
  assert.equal(fmtAge(1), '昨日');
  assert.equal(fmtAge(9), '9 日前');
  assert.equal(daysSince(null), null);
  assert.equal(daysSince('not a date'), null);
  assert.equal(daysSince(new Date(Date.now() - 3 * 86400000).toISOString()), 3);
});

test('a size reads in the unit it deserves', () => {
  assert.equal(fmtSize(undefined), '');
  assert.equal(fmtSize(0), '0 B');
  assert.equal(fmtSize(1023), '1023 B');
  assert.equal(fmtSize(2048), '2 KB');
  assert.equal(fmtSize(3 * 1024 * 1024), '3.0 MB');
});

test('escaping covers every character that could close a tag or an attribute', () => {
  assert.equal(esc(`<&>"'`), '&lt;&amp;&gt;&quot;&#39;');
  assert.equal(esc(null), '');
  assert.equal(esc(0), '0');
});

test('a document spells an actor as text, and only a named kind is a kind', () => {
  // OKF writes `<kind>:<name>` (SPEC §7).
  assert.deepEqual(parseActorText('human:tanaka@example.co.jp'),
    { kind: 'human', name: 'tanaka@example.co.jp' });
  assert.deepEqual(parseActorText('process:sa@p'), { kind: 'process', name: 'sa@p' });
  // A bare producer string is the whole name — its slash is not a kind,
  // and neither is a colon that happens to be inside one. Anything that
  // is not a person is something running.
  assert.deepEqual(parseActorText('analysis_agent/claude-fable-5'),
    { kind: 'process', name: 'analysis_agent/claude-fable-5' });
  assert.deepEqual(parseActorText('urn:x:y'), { kind: 'process', name: 'urn:x:y' });
  // Nothing at all stays nothing, so the line drops the event instead of
  // naming an actor that is not there.
  assert.equal(parseActorText(''), null);
  assert.equal(parseActorText('   '), null);
  assert.equal(parseActorText(undefined), null);
});

test('a received claim is read like the ledger, and is empty when there is none', () => {
  // The bundle said an agent wrote it and a person confirmed it. That is
  // a claim (design doc 0046 §2.2) — the trust tier is not this row's
  // business — but its actors are spelled the way the ledger's are.
  assert.deepEqual(receivedRows({
    generated: { by: 'analysis_agent/claude-fable-5', at: '2026-07-25T05:40:00Z' },
    verified: [{ by: 'human:tanaka@example.co.jp', at: '2026-07-29T02:15:00Z' }],
  }), [
    { label: '生成', who: 'process:analysis_agent/claude-fable-5', at: '2026-07-25T05:40:00Z' },
    { label: '検証', who: 'tanaka@example.co.jp', at: '2026-07-29T02:15:00Z', count: 1 },
  ]);

  // The newest confirmation is the one shown, and the rest are counted —
  // stored oldest-first, like the ledger's.
  assert.deepEqual(receivedRows({
    verified: [
      { by: 'human:a@x', at: '2026-07-01T00:00:00Z' },
      { by: 'human:b@x', at: '2026-07-29T00:00:00Z' },
    ],
  }), [{ label: '検証', who: 'b@x', at: '2026-07-29T00:00:00Z', count: 2 }]);

  // A concept written here carries no claim, and nothing is drawn.
  for (const none of [undefined, {}, { verified: [] }, { verified: [{}] }]) assert.deepEqual(receivedRows(none), []);
});

// The head of a text file, for the card that lists it (design doc 0140
// left the preview open; this is the rule it runs on). Two bounds,
// whichever comes first, and a cut says so.
test('previewHead keeps the first lines and marks a cut', () => {
  assert.equal(previewHead('a\nb\nc\n'), 'a\nb\nc');
  assert.equal(previewHead(''), '');
  assert.equal(previewHead(null), '');
  // A trailing newline is not a line: a file that ends the way every
  // text file ends must not read as truncated.
  assert.equal(previewHead('one\n'), 'one');
  assert.equal(previewHead('a\r\nb'), 'a\nb');

  const long = Array.from({ length: PREVIEW_LINES + 5 }, (_, i) => 'L' + i).join('\n');
  const head = previewHead(long);
  assert.equal(head.split('\n').length, PREVIEW_LINES + 1, 'the lines kept, plus the ellipsis');
  assert.ok(head.endsWith('\n…'));
  assert.ok(!head.includes('L' + PREVIEW_LINES));

  // The file with no lines — a minified JSON, a one-line CSV — is cut by
  // characters instead, so one text node cannot carry the whole file.
  const oneLine = 'x'.repeat(PREVIEW_CHARS * 3);
  const cut = previewHead(oneLine);
  assert.equal(cut.length, PREVIEW_CHARS + 2);
  assert.ok(cut.endsWith('\n…'));
});

test('a snippet loses the markdown it was cut from and keeps its words', () => {
  // Real snippets from examples/demo, as the search API returns them.
  assert.equal(plainSnippet('…売れない在庫に寝ている原価を減らすための行動である。 # Computation ```sql SELECT p.id…'),
    '…売れない在庫に寝ている原価を減らすための行動である。 Computation SELECT p.id…');
  assert.equal(plainSnippet('書き下した。 **未検証である。** 決まっていない'), '書き下した。 未検証である。 決まっていない');
  assert.equal(plainSnippet('返す。 | 答えられない問い | 何が無いか |…'), '返す。 答えられない問い 何が無いか …');
  assert.equal(plainSnippet('[月次売上](/computations/monthly-revenue.md) と `min_units`'), '月次売上 と min_units');
  // A snippet with nothing to strip comes back as it was.
  assert.equal(plainSnippet('直近24か月の売上を暦月ごとに出す'), '直近24か月の売上を暦月ごとに出す');
});

test('a failure is said in the reader\'s words, with the server\'s own kept as the detail', () => {
  const err = (message, more) => Object.assign(new Error(message), more);
  // The code decides, and the English sentence behind it comes last.
  assert.equal(failed('保存できませんでした', err('needs write on metrics/', { code: 'forbidden', status: 403 })),
    '保存できませんでした。権限がありません。必要な場合は、管理者に権限の付与を依頼してください。(詳細: needs write on metrics/)');
  // Google Cloud's own proxy refuses without a code of ochakai's.
  assert.match(causeOf(err('Forbidden', { status: 403 })), /^権限がありません。/);
  assert.match(causeOf(err('Unauthorized', { status: 401 })), /^ログインの有効期限/);
  assert.match(causeOf(err('Bad Gateway', { status: 502 })), /^サーバーでエラーが発生しました。/);
  assert.match(causeOf(err('Failed to fetch', { code: 'unreachable' })), /^サーバーに接続できません。/);
  // A code this page has no sentence for still shows what the server said.
  assert.equal(causeOf(err('no', { code: 'method_not_allowed', status: 405 })), '(詳細: no)');
  // What the page raised itself is already the reason.
  assert.equal(failed('実行できませんでした', err('ログイン画面が閉じられました。')), '実行できませんでした。ログイン画面が閉じられました。');
});
