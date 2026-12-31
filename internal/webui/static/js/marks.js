// What state a concept is in, wherever one is named: a mark, and where
// there is room its word.

import { esc } from './escape.js';
import { statusClass } from './vocab.js';

// The marks a row in the tree can end with: one ring in one box, so that
// they stand in a column, and what is in the ring tells them apart without
// the colour. Dashed is the stamp nobody has given yet (stamp.js), half
// full is a draft still being written, and the bar is a way not to take. A
// status OKF does not define is the ring alone: not stable (SPEC §5.4).
const RING = '<circle cx="8" cy="8" r="6" fill="none" stroke="currentColor" stroke-width="1.6"/>';
const MARKS = {
  unverified: '<circle cx="8" cy="8" r="6" fill="none" stroke="currentColor" stroke-width="1.6" stroke-dasharray="2.7 2.01"/>',
  draft: RING + '<path d="M8 2a6 6 0 0 0 0 12z" fill="currentColor"/>',
  deprecated: RING + '<path d="M5 8h6" fill="none" stroke="currentColor" stroke-width="1.6"/>',
  other: RING,
};
const markSVG = kind => `<svg viewBox="0 0 16 16" aria-hidden="true">${MARKS[kind]}</svg>`;

// The lifecycle beside a title, only when it is not the norm: its mark and
// its word in the state's colour rather than a pill, because the tier at
// the row's end is what the row is judged by, and two pills side by side
// read as equals.
export function statusWord(status) {
  if (status === 'stable') return '';
  const kind = statusClass(status);
  return `<span class="status-word ${kind}" title="${esc(status)}">${markSVG(kind)}${esc(status)}</span>`;
}

// The tree has no room for the word, so a row there ends with the mark
// alone, and with one: the lifecycle where it is not the norm, or else that
// nobody has confirmed the concept. A confirmed one has none, nor has one
// the server sent no trust for.
export function treeMark(h) {
  const kind = h.status !== 'stable' ? statusClass(h.status) : h.trust === 'unverified' ? 'unverified' : '';
  if (!kind) return '';
  const [name, title] = kind === 'unverified' ? ['未検証', 'まだ誰も検証していません'] : [h.status, h.status];
  return `<span class="mark ${kind}" role="img" aria-label="${esc(name)}" title="${esc(title)}">${markSVG(kind)}</span>`;
}

// setAside takes the deprecated concepts out of a list: they are kept to be
// read back, not to be picked, so among the others they are in the way. A
// search still answers with them, since whoever typed the name wants that one.
export function setAside(concepts) {
  const old = c => c.status === 'deprecated';
  return { current: (concepts || []).filter(c => !old(c)), retired: (concepts || []).filter(old) };
}

// retiredHTML is where they go: under one line at the end of the list they
// came out of, with how many there are, closed until somebody opens it.
// The tree brings the marker its other rows open with.
export function retiredHTML(retired, rows, marker = '') {
  return retired.length
    ? `<details class="retired"><summary>${marker}非推奨 <span class="count">${retired.length} 件</span></summary>${rows}</details>` : '';
}
