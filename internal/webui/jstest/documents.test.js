// The module that rewrites what somebody wrote. Held to examples,
// because every bug here is a bug in a document a person is editing.
//
// Outside static/, so it is not embedded and not served: `//go:embed
// static` takes the page, and the tests stay in the repository.

import { test } from 'node:test';
import assert from 'node:assert/strict';

import {
  splitDocument, templateDocument, withBody, withFrontmatterKey, withStatus,
} from '../static/js/documents.js';

const FM = `---
type: Metric
title: "Revenue"
status: draft
---

本文。
`;

test('a document is cut where its body starts, and put together again', () => {
  for (const [document_, body] of [
    [FM, '本文。\n'],
    ['---\ntype: Metric\n---\n\n\n本文\n\n---\n\n続き', '本文\n\n---\n\n続き'],
    ['---\r\ntype: Metric\r\n---\r\n\r\n本文\r\n', '本文\r\n'],
    ['---\n---\n本文', '本文'],
    ['---\ntype: Metric\n---', ''],
    ['frontmatter のない文書', 'frontmatter のない文書'],
    ['', ''],
  ]) {
    const [front, rest] = splitDocument(document_);
    assert.equal(rest, body);
    assert.equal(front + rest, document_);
    assert.equal(withBody(document_, rest), front && !front.endsWith('\n') ? document_ + '\n' : document_);
  }
});

test('another body goes under the same frontmatter', () => {
  assert.equal(withBody(FM, '書き直した。'), FM.replace('本文。\n', '書き直した。'));
  // The blank line between the two is the document's, not the body's.
  assert.equal(withBody(FM, '\n\n書き直した。'), FM.replace('本文。\n', '書き直した。'));
  assert.equal(withBody('---\ntype: Metric\n---', '本文'), '---\ntype: Metric\n---\n本文');
});

test('a key the document already names is replaced in place', () => {
  const out = withFrontmatterKey(FM, 'status', 'stable');
  assert.match(out, /^status: stable$/m);
  assert.doesNotMatch(out, /status: draft/);
  // Everything else survives, body included.
  assert.match(out, /^type: Metric$/m);
  assert.match(out, /本文。/);
});

test('a key the document does not name is appended inside the frontmatter', () => {
  const out = withFrontmatterKey(FM, 'runtime', 'bigquery');
  const [, front] = out.match(/^---\r?\n([\s\S]*?)---\r?\n/);
  assert.match(front, /^runtime: bigquery$/m);
});

test('a document with no frontmatter is returned unchanged', () => {
  // Nothing to edit and nothing to invent: appending a bare `key: value`
  // to a body would put a line in the document that is not frontmatter.
  const body = 'ただの本文\n';
  assert.equal(withFrontmatterKey(body, 'status', 'stable'), body);
});

test('CRLF frontmatter is still frontmatter', () => {
  const crlf = '---\r\ntype: Metric\r\n---\r\n\r\nbody\r\n';
  assert.match(withFrontmatterKey(crlf, 'status', 'draft'), /^status: draft$/m);
});

test('the body is never searched for the key', () => {
  // A body line that looks like frontmatter is prose, and replacing it
  // would edit what somebody wrote rather than what they declared.
  const doc = '---\ntype: Metric\nstatus: draft\n---\n\nstatus: この行は本文です。\n';
  const out = withStatus(doc, 'stable');
  assert.match(out, /^status: この行は本文です。$/m);
  assert.equal(out.match(/^status: stable$/m).length, 1);
});

test('a status spanning lines is replaced whole', () => {
  // A status may be a block scalar (decision 0166). Replacing only its
  // first line would leave the rest indented under the new value, which
  // YAML reads as more of it: `stable in review`, not `stable`.
  for (const old of ['status: |\n  in\n\n  review\n', 'status: "in\n  review"\n', 'status: in\n  review\n']) {
    const doc = '---\ntype: Metric\n' + old + 'title: x\n---\n\n本文。\n';
    const out = withStatus(doc, 'stable');
    assert.equal(out, '---\ntype: Metric\nstatus: stable\ntitle: x\n---\n\n本文。\n');
  }
});

test('a new document carries the type it was asked for', () => {
  const doc = templateDocument('Insight', 'なぜ売上が落ちたか');
  assert.match(doc, /^type: Insight$/m);
  assert.match(doc, /^status: draft$/m);
  // The title is JSON-quoted, so a colon in it cannot break the block.
  assert.match(templateDocument('Insight', 'Q1: 売上'), /^title: "Q1: 売上"$/m);
});

test('a new Attested Computation carries what the server refuses it without', () => {
  const doc = templateDocument('Attested Computation', '');
  assert.match(doc, /^runtime: bigquery$/m);
  // A seed only ever opens an empty document, so it is here too.
  assert.match(doc, /^parameters:$/m);
});

test('a seed shows the shape of the type it opens', () => {
  // Illustrative, and only ever in an empty document: a resource spelled
  // out so a fresh template shows what the type is for.
  assert.match(templateDocument('Reference', ''), /^resource: https:\/\//m);
  assert.match(templateDocument('BigQuery Table', ''), /^resource: bigquery:\/\//m);
  // A type with nothing required and nothing to seed opens bare.
  const insight = templateDocument('Insight', '');
  assert.doesNotMatch(insight, /^resource:/m);
  assert.doesNotMatch(insight, /^runtime:/m);
});

test('a reason goes in with the status it explains, and out with it', () => {
  const doc = '---\ntype: Metric\nstatus: stable\n---\n\n本文\n';
  const old = withStatus(doc, 'deprecated', '粗利に "置き換えた"。\n理由は記録を参照');
  assert.equal(old, '---\ntype: Metric\nstatus: deprecated\nx-ochakai-status-note: "粗利に \\"置き換えた\\"。\\n理由は記録を参照"\n---\n\n本文\n');
  assert.equal(withStatus(old, 'stable'), doc);
  // Deprecating again without a reason keeps the one that is there.
  assert.equal(withStatus(old, 'deprecated'), old);
  // A note on a status that is not leaving deprecated is the writer's.
  const noted = '---\ntype: Metric\nstatus: draft\nx-ochakai-status-note: 来期に見直す\n---\n';
  assert.match(withStatus(noted, 'stable'), /来期に見直す/);
});
