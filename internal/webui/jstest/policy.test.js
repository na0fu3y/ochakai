// The access policy's normalization: the rows the form builds and the
// rules that go to the wire (design doc 0109 §5). Every bug here is a
// bug in a boundary somebody is drawing.
//
// Outside static/, so it is not embedded and not served.

import { test } from 'node:test';
import assert from 'node:assert/strict';

import {
  joinPrincipal, splitPrincipal, validPrincipal, validateRules,
} from '../static/js/policy.js';

test('a prefix is trimmed the way the server trims it', () => {
  const [rule] = validateRules([{ prefix: ' /sales/orders/ ', principal: '*', may_write: false }]);
  assert.equal(rule.prefix, 'sales/orders');
});

// "sales/" and "sales" are one grant once the server has them, so the
// duplicate has to be caught against the row as it will be kept.
test('two rows for one grant are refused, however they are spelled', () => {
  assert.throws(() => validateRules(
    [{ prefix: 'sales', principal: '*' }, { prefix: 'sales/', principal: '*' }]),
  /重複/);
});

test('a nested prefix is not a duplicate of the one above it', () => {
  const rules = validateRules(
    [{ prefix: 'sales', principal: '*' }, { prefix: 'sales/sample', principal: '*' }]);
  assert.equal(rules.length, 2);
});

test('may_write defaults to false and refuses anything but a boolean', () => {
  const [rule] = validateRules([{ prefix: 'sales', principal: '*' }]);
  assert.equal(rule.may_write, false);
  assert.throws(() => validateRules([{ prefix: 's', principal: '*', may_write: 'yes' }]),
    /may_write/);
});

// Which row is wrong is the whole reason this check exists in the page
// at all: the server validates it again, but the form is the thing with
// rows in it.
test('a bad row is named by its position', () => {
  assert.throws(() => validateRules(
    [{ prefix: 'a', principal: '*' }, { prefix: 'b', principal: 'tanaka@example.co.jp' }]),
  /^Error: ルール 2 の対象/);
});

test('the shapes that are not a rule say so', () => {
  assert.throws(() => validateRules([null]), /ルール 1 /);
  assert.throws(() => validateRules([{ prefix: 2, principal: '*' }]), /prefix/);
});

test('a principal is the wildcard or an actor the ledger can spell', () => {
  for (const ok of ['*', 'human:na0@example.co.jp', 'process:app@x.iam.gserviceaccount.com']) {
    assert.equal(validPrincipal(ok), true, ok);
  }
  for (const no of ['', 'na0@example.co.jp', 'human:', ':name', 'agent:x', 'human:a b', '**']) {
    assert.equal(validPrincipal(no), false, no);
  }
});

test('may_admin implies may_write, and the root refuses it', () => {
  // The page sends what the server would infer anyway, so a rule read
  // back matches the one that was typed (design doc 0124).
  const [rule] = validateRules(
    [{ prefix: 'teams/growth', principal: 'human:lead@example.co.jp', may_admin: true }]);
  assert.equal(rule.may_admin, true);
  assert.equal(rule.may_write, true, 'may_admin implies may_write');

  // Who may edit the whole policy is the one answer the policy cannot
  // carry, and the refusal names where it lives instead.
  assert.throws(
    () => validateRules([{ prefix: '', principal: 'human:x@example.co.jp', may_admin: true }]),
    /OCHAKAI_ADMINS/);
  assert.throws(
    () => validateRules([{ prefix: 'a', principal: '*', may_admin: 'yes' }]),
    /may_admin/);
});

// A rule that delegates nothing must not grow the key: a policy read
// back matches the one that was typed (design doc 0124).
test('may_admin is carried only where it is set', () => {
  const [plain] = validateRules([{ prefix: 'sales', principal: '*', may_write: false }]);
  assert.equal('may_admin' in plain, false);
});

// The row editor holds a principal as two controls and the wire carries
// it as one string, so the split is only safe if it puts back what it
// took apart — a grant that changed spelling on the way through the form
// would be a boundary nobody drew.
test('a principal survives being split into the two controls and back', () => {
  for (const p of ['*', 'human:na0@example.co.jp', 'process:app@x.iam.gserviceaccount.com']) {
    const { kind, name } = splitPrincipal(p);
    assert.equal(joinPrincipal(kind, name), p, p);
  }
});

// Nothing the server stored can look like this. It arrives as a name
// under the first kind rather than being dropped, so the row shows what
// is there — and the save still refuses it.
test('a principal the ledger cannot spell keeps its text and is still refused', () => {
  const { kind, name } = splitPrincipal('tanaka@example.co.jp');
  assert.equal(name, 'tanaka@example.co.jp');
  assert.equal(kind, 'human');
  assert.throws(() => validateRules([{ prefix: 'a', principal: 'tanaka@example.co.jp' }]), /対象/);
});

// What the form builds is normalized once, so what is sent is what a
// second pass would send again.
test('normalization is idempotent', () => {
  const rows = [{ prefix: ' /sales/ ', principal: joinPrincipal('human', ' tanaka@example.co.jp '), may_write: true }];
  assert.deepEqual(validateRules(rows), validateRules(validateRules(rows)));
  assert.deepEqual(validateRules(rows), [
    { prefix: 'sales', principal: 'human:tanaka@example.co.jp', may_write: true, may_verify: true }]);
});

// A policy kept in a file from before verifying was a grant of its own
// has no may_verify, and goes on meaning what it meant: whoever writes
// verifies. What is sent always says which.
test('may_verify unsaid is what may_write says, and what is sent says it', () => {
  const one = r => validateRules([{ prefix: 'sales', principal: '*', ...r }])[0];
  assert.equal(one({ may_write: true }).may_verify, true);
  assert.equal(one({}).may_verify, false);
  assert.equal(one({ may_write: true, may_verify: false }).may_verify, false);
  assert.equal(one({ may_verify: true }).may_write, true, 'may_verify implies may_write');
  assert.equal(one({ may_admin: true, may_verify: false }).may_verify, true, 'may_admin implies may_verify');
  assert.throws(() => one({ may_verify: 'yes' }), /may_verify/);
});

test('a rule is one of the four powers', () => {
  assert.deepEqual([{}, { may_write: true, may_verify: false }, { may_write: true, may_verify: true },
    { may_write: true, may_verify: true, may_admin: true }, { may_write: true }].map(levelOf),
  ['read', 'write', 'verify', 'admin', 'verify']);
});

// The form can point at the row it is about, so the position rides on
// the error beside the sentence.
test('a refusal carries the row it is about', () => {
  const bad = [{ prefix: 'a', principal: '*' }, { prefix: 'b', principal: 'nobody' }];
  assert.throws(() => validateRules(bad), e => e.row === 2 && /ルール 2 /.test(e.message));
});

// ---- What the rules add up to (decision 0170) ----

import {
  covers, diffEffective, dirsOf, effectiveAt, levelOf, principalsOf,
} from '../static/js/policy.js';

const policy = [
  { prefix: '', principal: '*' },
  { prefix: 'teams/growth', principal: 'human:tanaka@example.co.jp', may_write: true, may_verify: false },
  { prefix: 'personnel', principal: 'human:hr@example.co.jp', may_write: true, may_admin: true },
];

test('a prefix covers itself and what is under it, on segment boundaries', () => {
  assert.ok(covers('sales', 'sales'));
  assert.ok(covers('sales', 'sales/orders'));
  assert.ok(covers('', 'anything'));
  assert.ok(!covers('sales', 'sales-legacy/orders'));
  assert.ok(covers('sales/', 'sales/orders'));
});

test('the effective power at a directory is the widest rule that reaches it', () => {
  const tanaka = 'human:tanaka@example.co.jp';
  assert.equal(effectiveAt(policy, tanaka, 'teams/growth/revenue').level, 'write');
  assert.equal(effectiveAt(policy, tanaka, 'teams').level, 'read');
  assert.equal(effectiveAt(policy, 'human:nobody', 'teams').level, 'read');
  assert.equal(effectiveAt([policy[1]], 'human:nobody', 'teams/growth').level, null);
});

test('direct says a rule sits on this cell, inherited does not', () => {
  const tanaka = 'human:tanaka@example.co.jp';
  assert.equal(effectiveAt(policy, tanaka, 'teams/growth').direct, true);
  assert.equal(effectiveAt(policy, tanaka, 'teams/growth/revenue').direct, false);
  assert.deepEqual(effectiveAt(policy, tanaka, 'teams/growth').via, [1]);
});

test('the rows are every named prefix, its ancestors, and the tree, root first', () => {
  assert.deepEqual(dirsOf(policy, ['glossary/']), ['', 'glossary', 'personnel', 'teams', 'teams/growth']);
});

test('the columns put everybody first', () => {
  assert.deepEqual(principalsOf(policy), ['*', 'human:hr@example.co.jp', 'human:tanaka@example.co.jp']);
});

test('a save is described by what changes for whom, where it starts', () => {
  const after = [policy[0], policy[2], { prefix: 'teams/sales', principal: 'human:sato@example.co.jp', may_write: true, may_verify: false }];
  const d = diffEffective(policy, after);
  assert.deepEqual(d, [
    { principal: 'human:sato@example.co.jp', dir: 'teams/sales', from: 'read', to: 'write' },
    { principal: 'human:tanaka@example.co.jp', dir: 'teams/growth', from: 'write', to: 'read' },
  ]);
});

test('deleting a row another already covers changes nothing, and the diff says so', () => {
  const before = [{ prefix: '', principal: '*', may_write: true }, { prefix: 'teams', principal: 'human:a' }];
  assert.deepEqual(diffEffective(before, [before[0]]), []);
});

// ---- One directory's rules (its own page) ----

import { aroundDir, changeLines, may, mayAdminister, replaceAt, standingLine, started, withGrant } from '../static/js/policy.js';

test('a directory sees its own rules, what reaches it, and what is beneath', () => {
  const rules = [
    { prefix: 'sales/orders', principal: '*' },
    { prefix: 'sales', principal: 'human:a@example.co.jp', may_write: true },
    { prefix: '', principal: '*' },
    { prefix: 'sales-legacy', principal: '*' },
  ];
  const { here, above, below } = aroundDir(rules, 'sales');
  assert.deepEqual(here.map(r => r.prefix), ['sales']);
  assert.deepEqual(above.map(r => r.prefix), ['']);
  assert.deepEqual(below.map(r => r.prefix), ['sales/orders']);
});

// A prefix administrator is handed their subtree's rules only, and the
// ones above it that reach them arrive in `mine`.
test('a bounded caller sees the rules above them that name them, once', () => {
  const own = { prefix: 'sales', principal: 'human:a@example.co.jp', may_write: true, may_admin: true };
  const { here, above } = aroundDir([own], 'sales', [{ prefix: '', principal: '*' }, { ...own }]);
  assert.equal(here.length, 1);
  assert.deepEqual(above.map(r => r.principal), ['*']);
});

test('saving one directory leaves every other rule as it was, in its place', () => {
  const rules = [
    { prefix: 'a', principal: '*', may_write: false },
    { prefix: 'b', principal: '*', may_write: false },
    { prefix: 'c', principal: '*', may_write: false },
  ];
  const next = replaceAt(rules, 'b/', [{ prefix: 'b', principal: 'human:x@example.co.jp', may_write: true }]);
  assert.deepEqual(next.map(r => `${r.prefix} ${r.principal}`), ['a *', 'b human:x@example.co.jp', 'c *']);
  assert.deepEqual(replaceAt(rules, 'b', []).map(r => r.prefix), ['a', 'c']);
  assert.deepEqual(replaceAt(rules, 'b/d', [{ prefix: 'b/d', principal: '*' }]).map(r => r.prefix), ['a', 'b', 'c', 'b/d']);
});

test('a directory is administered by the unbounded and by whoever was handed it', () => {
  const mine = [{ prefix: 'sales', principal: 'human:a@example.co.jp', may_write: true, may_admin: true }];
  assert.equal(mayAdminister(undefined, 'hr'), true);
  assert.equal(mayAdminister(mine, 'sales/orders'), true);
  assert.equal(mayAdminister(mine, 'sales-legacy'), false);
  assert.equal(mayAdminister([{ prefix: 'sales', principal: '*', may_write: true }], 'sales'), false);
});

test('what a bounded caller may do is what the rules that name them add up to', () => {
  const mine = [{ prefix: '', principal: '*', may_write: false },
    { prefix: 'sales', principal: '*', may_write: true, may_verify: false },
    { prefix: 'sales/orders', principal: 'human:a@example.co.jp', may_write: true, may_verify: true }];
  assert.equal(may(undefined, 'verify', 'hr'), true);
  assert.equal(may(mine, 'write', 'hr/leave'), false);
  assert.equal(may(mine, 'write', 'sales/revenue'), true);
  assert.equal(may(mine, 'verify', 'sales/revenue'), false);
  assert.equal(may(mine, 'verify', 'sales/orders/count'), true);
});

test('one grant is given, replaced in its place, and taken away', () => {
  const rules = [
    { prefix: 'a', principal: '*', may_write: false },
    { prefix: 'b', principal: 'human:x@example.co.jp', may_write: false },
    { prefix: 'b', principal: '*', may_write: false },
  ];
  const spell = rs => rs.map(r => `${r.prefix} ${r.principal} ${levelOf(r)}`);
  assert.deepEqual(spell(withGrant(rules, 'b', 'human:x@example.co.jp', 'admin')),
    ['a * read', 'b human:x@example.co.jp admin', 'b * read']);
  assert.deepEqual(spell(withGrant(rules, 'a', 'human:y@example.co.jp', 'write')),
    ['a * read', 'a human:y@example.co.jp write', 'b human:x@example.co.jp read', 'b * read']);
  assert.deepEqual(spell(withGrant(rules, 'b', '*', 'verify')),
    ['a * read', 'b human:x@example.co.jp read', 'b * verify']);
  assert.deepEqual(spell(withGrant(rules, 'b', '*', null)), ['a * read', 'b human:x@example.co.jp read']);
});

// ---- What a save changes, and where somebody stands, in a sentence ----

const EVERYBODY = { prefix: '', principal: '*', may_write: false };

test('a save says who can do what where, before and after', () => {
  const after = withGrant([EVERYBODY], 'metrics', 'human:sato@example.co.jp', 'write');
  assert.deepEqual(changeLines([EVERYBODY], after),
    { crossing: '', lines: ['sato@example.co.jp は metrics で 閲覧 → 編集'] });
  assert.deepEqual(changeLines([EVERYBODY], withGrant([EVERYBODY], 'metrics', 'human:sato@example.co.jp', 'read')).lines, []);
});

// With no rules everybody verifies everywhere, so the first one takes
// something away even where it reads as giving.
test('the first rule starts the restriction and the last one ends it', () => {
  const one = withGrant([], '', '*', 'read');
  assert.deepEqual(changeLines([], one), { crossing: 'closes', lines: ['全員はナレッジ全体で 承認 → 閲覧'] });
  assert.deepEqual(changeLines(one, []), { crossing: 'opens', lines: ['全員はナレッジ全体で 閲覧 → 承認'] });
  assert.deepEqual(changeLines([], withGrant([], '', '*', 'write')), { crossing: 'closes', lines: ['全員はナレッジ全体で 承認 → 編集'] });
  assert.deepEqual(changeLines([], withGrant([], '', '*', 'verify')), { crossing: 'closes', lines: [] });
});

// A first grant hides nothing: everybody goes on reading, unless it is
// everybody it was given to.
test('the first grant is given beside everybody reading', () => {
  const first = withGrant(started([]), '', 'human:sato@example.co.jp', 'write');
  assert.deepEqual(first.map(r => [r.prefix, r.principal, r.may_write]), [['', '*', false], ['', 'human:sato@example.co.jp', true]]);
  assert.deepEqual(changeLines([], first), { crossing: 'closes', lines: ['全員はナレッジ全体で 承認 → 閲覧', 'sato@example.co.jp はナレッジ全体で 承認 → 編集'] });
  assert.deepEqual(withGrant(started([]), '', '*', 'write').map(r => [r.principal, r.may_write]), [['*', true]]);
  assert.deepEqual(started([EVERYBODY]), [EVERYBODY]);
  assert.deepEqual(started([], []), []); // a bounded caller's empty answer is not an empty policy
});

test('somebody who changes only as everybody does has no line of their own', () => {
  const before = [EVERYBODY, { prefix: 'metrics', principal: 'human:sato@example.co.jp', may_write: true }];
  assert.deepEqual(changeLines(before, withGrant(before, '', '*', null)).lines
    .filter(l => l.includes('ナレッジ全体')), ['全員はナレッジ全体で 閲覧 → なし']);
});

// A prefix administrator is not handed the rules above their subtree,
// only the ones that name them: a base that looks empty to them is not an
// open one, and what everybody already has above is not news below.
test('a bounded administrator reads the change against the rows that reach them', () => {
  const mine = [EVERYBODY, { prefix: 'sales', principal: 'human:a@example.co.jp', may_write: true, may_admin: true }];
  const rules = [mine[1]];
  assert.deepEqual(changeLines(rules, withGrant(rules, 'sales', 'human:b@example.co.jp', 'read'), [], mine),
    { crossing: '', lines: [] });
  assert.deepEqual(changeLines(rules, withGrant(rules, 'sales', 'human:b@example.co.jp', 'write'), [], mine).lines,
    ['b@example.co.jp は sales で 閲覧 → 編集']);
});

test('where somebody stands names the nearest grant that says so', () => {
  const rules = [EVERYBODY, { prefix: 'metrics', principal: 'human:sato@example.co.jp', may_write: true, may_verify: false }];
  assert.equal(standingLine(rules, 'human:sato@example.co.jp', 'metrics/sales'),
    'sato@example.co.jp は metrics/sales を編集できます。metrics で付与された「編集」が効いています。');
  assert.equal(standingLine(rules, 'human:sato@example.co.jp', 'metrics'),
    'sato@example.co.jp は metrics を編集できます。ここで付与された「編集」が効いています。');
  assert.equal(standingLine(withGrant(rules, 'metrics', 'human:sato@example.co.jp', 'verify'), 'human:sato@example.co.jp', 'metrics'),
    'sato@example.co.jp は metrics を承認できます。ここで付与された「承認」が効いています。');
  assert.equal(standingLine(rules, 'human:x', 'metrics'),
    'x は metrics を閲覧できます。ナレッジ全体で「全員」に付与された「閲覧」が効いています。');
  assert.equal(standingLine([rules[1]], 'human:x', 'metrics'), 'x は metrics を閲覧できません。当てはまる権限がありません。');
  assert.equal(standingLine([rules[1]], 'human:x', 'metrics', true), 'x に当てはまる権限は、ここに表示できる範囲にはありません。');
});
