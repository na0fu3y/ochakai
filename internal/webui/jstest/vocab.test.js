import assert from 'node:assert/strict';
import test from 'node:test';

import { foldType, groupByType, icon, statusClass } from '../static/js/vocab.js';

const c = (id, type) => ({ id, type });
const shape = groups => groups.map(g => [g.type, g.concepts.map(x => x.id)]);

test('recommended types come in teaching order, free types after by name', () => {
  const got = groupByType([
    c('sales/team', 'Team'), c('sales/terms/arr', 'Glossary Term'),
    c('sales/revenue', 'Metric'), c('sales/about', 'Area'), c('sales/mrr', 'Metric'),
  ]);
  assert.deepEqual(shape(got), [
    ['Metric', ['sales/revenue', 'sales/mrr']],
    ['Glossary Term', ['sales/terms/arr']],
    ['Area', ['sales/about']],
    ['Team', ['sales/team']],
  ]);
});

test('types match case-insensitively; recommended ones take their recommended spelling', () => {
  const got = groupByType([c('a', 'metric'), c('b', 'Metric'), c('x', 'team'), c('y', 'TEAM')]);
  assert.deepEqual(shape(got), [['Metric', ['a', 'b']], ['team', ['x', 'y']]]);
});

test('one type is one group, and nothing is no groups', () => {
  assert.equal(groupByType([c('a', 'Skill'), c('b', 'skill')]).length, 1);
  assert.deepEqual(groupByType([]), []);
});

test('a type keeps its lines and spaces, and is grouped and iconed as the server folds it', () => {
  // A type is the producer's string as written (decision 0167); the
  // server matches it with case and surrounding space folded, and so
  // does the page — a block scalar's final break is not a second type.
  const got = groupByType([c('a', 'Metric\n'), c('b', ' metric '), c('x', 'Data\nContract\n'), c('y', 'data\ncontract')]);
  assert.deepEqual(shape(got), [['Metric', ['a', 'b']], ['Data\nContract', ['x', 'y']]]);
  assert.equal(icon(' Attested Computation\n'), icon('Attested Computation'));
  assert.equal(foldType(' Data\nContract\n'), 'data\ncontract');
});

test('a status OKF does not define is drawn as other, never as its own class', () => {
  // The raw value is what the page shows (SPEC §5.4); the class is ours.
  assert.equal(statusClass('draft'), 'draft');
  assert.equal(statusClass('stable'), 'stable');
  assert.equal(statusClass('deprecated'), 'deprecated');
  assert.equal(statusClass('Stable'), 'other');
  assert.equal(statusClass('write-only'), 'other');
  assert.equal(statusClass('proposed retired'), 'other');
});
