// What the home page lists: every concept under the kind somebody looks
// it up by, and how many of them a person stands behind.

import { KNOWN_TYPES, foldType, typeLabel } from './vocab.js';

// Two types answer one question for somebody looking a word up, so they
// share a kind: what the company calls its numbers and its terms, and
// what is in BigQuery.
const SHARED = [
  { label: '指標と用語', types: ['Metric', 'Glossary Term'] },
  { label: 'テーブル', types: ['BigQuery Dataset', 'BigQuery Table'] },
];

// kindsOf splits a listing into the kinds the page offers, in the order
// the types are taught in, free types after them by name and everything
// last. The order within a kind is the listing's.
//
// whole says the listing holds every concept there is. When it does not,
// a recommended type that is missing from it may still have concepts, so
// every one of them is offered.
export function kindsOf(concepts, { whole = true } = {}) {
  const known = new Set(KNOWN_TYPES.map(foldType));
  const free = new Map();
  for (const c of concepts) {
    const key = foldType(c.type);
    if (key && !known.has(key) && !free.has(key)) free.set(key, String(c.type).trim());
  }
  const kinds = new Map();
  for (const type of [...KNOWN_TYPES, ...[...free.values()].sort((a, b) => a.localeCompare(b))]) {
    const { label, types } = SHARED.find(k => k.types.includes(type)) || { label: typeLabel(type), types: [type] };
    if (kinds.has(types[0])) continue;
    const keys = types.map(foldType);
    kinds.set(types[0], { key: types[0], label, types, concepts: concepts.filter(c => keys.includes(foldType(c.type))) });
  }
  return [...kinds.values()].filter(k => !whole || k.concepts.length)
    .concat({ key: '', label: 'すべて', types: [], concepts });
}

// startingKind is the one the page opens on: the one last picked, the
// words where there are any, and otherwise everything.
export function startingKind(kinds, picked) {
  return kinds.find(k => k.key === picked) || kinds.find(k => k.key === SHARED[0].types[0]) || kinds.at(-1);
}

// reviewedLine counts what a person confirmed. A job's confirmation is
// not in it: machine-confirmed is never read as a person's (0160).
export function reviewedLine(total, reviewed) {
  if (!reviewed) return `${total} 件のうち、人が検証したものはまだありません`;
  return total === reviewed ? `${total} 件すべてを人が検証しています` : `${total} 件のうち ${reviewed} 件を人が検証しています`;
}
