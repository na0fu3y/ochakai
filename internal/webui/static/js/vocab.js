// The vocabularies the server stores, as the page spells them: OKF's
// types (design doc 0023) and its lifecycle values (SPEC §5.4).

// Keys are the OKF type vocabulary, which is what the server stores
// (design doc 0023). Lookup is case-insensitive to match the server's
// filter matching — the stored spelling is whatever the writer used.
// In teaching order. These used to be the keys of an emoji table, and
// the page drew a picture per type; the pictures went (they were the
// look the owner called LLM-generated), and the list is all that is left.
export const KNOWN_TYPES = ['Metric', 'Attested Computation', 'Skill', 'Insight', 'Policy', 'Glossary Term', 'BigQuery Dataset', 'BigQuery Table', 'Reference'];
// The name a reader sees for a recommended type. The stored type stays
// the producer's string — it is what the frontmatter, the API and the
// type filter carry — and the page shows it in the reader's words, with
// the stored spelling in the tooltip. A free type has no translation and
// is shown as written.
const TYPE_LABELS = {
  'metric': '指標',
  'attested computation': '計算',
  'skill': 'スキル',
  'insight': '知見',
  'policy': 'ポリシー',
  'glossary term': '用語',
  'bigquery dataset': 'BigQuery データセット',
  'bigquery table': 'BigQuery テーブル',
  'reference': '参考資料',
};
export function typeLabel(t) {
  return TYPE_LABELS[String(t ?? '').trim().toLowerCase()] || String(t ?? '');
}
// foldType is the server's comparison key for a type (domain.FoldType):
// case and surrounding space do not tell two types apart, though the
// stored type keeps both as written (decision 0167).
export const foldType = t => String(t ?? '').trim().toLowerCase();

// groupByType splits a directory's concepts into one group per type, for
// the directory page: a team's prefix then reads as its hub — metrics
// together, terms together. Recommended types come in their teaching
// order (definition → computation → interpretation → catalog →
// reference) under their recommended spelling, then free types by name;
// types match case-insensitively, as the server's filter does, and a
// free type is labelled the way its first concept spells it. Order
// within a group is the order given. The generated index.md stays flat:
// this is how the page reads it, not what the bundle says.
export function groupByType(concepts) {
  const known = new Map(KNOWN_TYPES.map((t, i) => [t.toLowerCase(), i]));
  const groups = new Map();
  for (const c of concepts) {
    const label = String(c.type ?? '').trim();
    const key = foldType(label);
    if (!groups.has(key)) {
      const rank = known.get(key);
      groups.set(key, { type: rank === undefined ? label : KNOWN_TYPES[rank], rank: rank ?? KNOWN_TYPES.length, concepts: [] });
    }
    groups.get(key).concepts.push(c);
  }
  return [...groups.values()]
    .sort((a, b) => a.rank - b.rank || a.type.localeCompare(b.type))
    .map(({ type, concepts }) => ({ type, concepts }));
}
// OKF's lifecycle vocabulary (SPEC §5.4). Whether anyone confirmed an
// entry, and whether anyone turned it down, are ledgers rather than
// statuses and have their own actions (design doc 0043 §§3.2-3.3).
export const STATUSES = ['draft', 'stable', 'deprecated'];

// The CSS class a status is drawn with. A status is any string
// its producer wrote (decision 0163), and the page shows that raw value,
// but only the three OKF defines get their own colors: anything else is
// "other" — not stable, per SPEC §5.4 — rather than a class name a
// producer chose (`write-only` would hide the badge).
export function statusClass(status) {
  return STATUSES.includes(status) ? status : 'other';
}
