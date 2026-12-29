// Which Skills a slash offers, and what it types for each.

import { test } from 'node:test';
import assert from 'node:assert/strict';

import { commandsOf, matching, typedCommand } from '../static/js/skills.js';

const skill = (id, over = {}) => ({ id, status: 'stable', trust: 'human-reviewed', ...over });

test('only a Skill a person confirmed is offered', () => {
  const { ready, waiting } = commandsOf([
    skill('skills/triage'),
    skill('skills/by-a-job', { trust: 'machine-confirmed' }),
    skill('skills/new', { trust: 'unverified' }),
    skill('skills/old', { status: 'deprecated' }),
  ]);
  assert.deepEqual(ready.map(h => h.command), ['triage']);
  assert.deepEqual(waiting.map(h => h.command), ['by-a-job', 'new']);
});

test('two Skills with one last segment are typed by their whole ids', () => {
  // The server counts an unconfirmed one too, so the short name would be
  // refused as ambiguous although only one of them is offered.
  const { ready } = commandsOf([skill('a/close'), skill('b/close', { trust: 'unverified' }), skill('b/open')]);
  assert.deepEqual(ready.map(h => h.command), ['a/close', 'open']);
});

test('the list is open only while a command is being named', () => {
  assert.equal(typedCommand('/'), '');
  assert.equal(typedCommand('／tri'), 'tri');
  assert.equal(typedCommand('/skills/tri'), 'skills/tri');
  for (const text of ['', '売上は?', '/triage ', '/triage teams', 'a /triage', '/a\nb']) {
    assert.equal(typedCommand(text), null, JSON.stringify(text));
  }
});

test('a word finds a Skill by its command, title or description', () => {
  const { ready } = commandsOf([
    skill('skills/pre-close', { title: '締めの前に' }),
    skill('skills/close', { title: '月次の締め', description: '売上を確定する' }),
  ]);
  const found = w => matching(ready, w).map(h => h.command);
  assert.deepEqual(found(''), ['pre-close', 'close']);
  assert.deepEqual(found('CLO'), ['close', 'pre-close']);
  assert.deepEqual(found('売上'), ['close']);
  assert.deepEqual(found('zzz'), []);
});
