// An Attested Computation's panel (computation.js).

import assert from 'node:assert/strict';
import { test } from 'node:test';
import { SHOWN_LINES, codeHTML, computationHTML, computationText, placeComputation } from '../static/js/computation.js';
import { md } from '../static/js/markdown.js';
import { headingAnchors, permalinks } from '../static/js/outline.js';

test('the text is the first block under the heading, and only that one', () => {
  assert.equal(computationText('前書き\n\n# Computation\n\n```sql\n# not a heading\nSELECT 1\n```\n\n後書き'), '# not a heading\nSELECT 1');
  assert.equal(computationText('```\n# Computation\n```\n\n```sql\nSELECT 1\n```'), null, 'a heading inside a block is not one');
  assert.equal(computationText('# Computation\n\n先に説明\n\n```sql\nSELECT 1\n```'), null, 'drawn as any other body');
  assert.equal(computationText('# Computation'), null);
  assert.equal(computationText('# Computation\n\n````\n```\nSELECT 1\n```\n````'), '```\nSELECT 1\n```');
});

test('a long text is folded past the first lines, and kept in the block whole', () => {
  const lines = Array.from({ length: SHOWN_LINES + 10 }, (_, i) => `line ${i}`);
  const { html, folded } = codeHTML(lines.join('\n'));
  assert.equal(folded, 10);
  assert.equal(html.replace(/<[^>]*>/g, ''), lines.join('\n'));
  assert.equal(codeHTML(lines.slice(0, SHOWN_LINES + 2).join('\n')).folded, 0);
});

test('only a declared parameter is marked, and nothing gets out of the text', () => {
  const { html } = codeHTML('WHERE d < @from AND x = @other', ['from']);
  assert.equal(html, 'WHERE d &lt; <mark>@from</mark> AND x = @other');
});

test('the panel lists the values and how it is run', () => {
  const html = computationHTML('SELECT @from', {
    parameters: [{ name: 'from', type: 'DATE', required: true }, { name: '<b>' }],
    executor: { resource: '/skills/run.md', receipt: ['job_id'] },
    attester: { resource: 'https://example.com/check' },
  }, r => `[${r}]`);
  assert.match(html, /渡す値[\s\S]*from[\s\S]*DATE[\s\S]*必須[\s\S]*&lt;b&gt;[\s\S]*任意/);
  assert.match(html, /\[\/skills\/run\.md\][\s\S]*job_id[\s\S]*\[https:\/\/example\.com\/check\]/);
  assert.doesNotMatch(computationHTML('SELECT 1'), /渡す値|<dl/);
});

test('the panel takes the place of the heading and its block, and of nothing else', () => {
  const drawn = permalinks(headingAnchors(md('# Notes\n\nbefore\n\n# Computation\n\n```sql\nSELECT 1\n```\n\nafter\n\n```\nkept\n```')).html, 'a/b');
  const html = placeComputation(drawn, '<x-panel>');
  assert.match(html, /before<\/p>\s*<x-panel>\s*<p>after/);
  assert.match(html, /kept/);
  assert.doesNotMatch(html, /SELECT 1/);
});
