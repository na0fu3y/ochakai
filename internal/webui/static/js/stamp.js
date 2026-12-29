// The stamp: the mark a confirmation leaves, wherever a concept is named.
//
// Three tiers, three shapes, so that neither the colour nor the size has
// to tell them apart. A person's is the round vermilion stamp a Japanese
// office puts on what it has checked; a delegated job's is a square frame
// in the text's own ink, because it is read as machine-confirmed and
// never as human-reviewed (0160); and where nobody has confirmed, the
// ring the stamp would go in is dashed. A tier this build does not know
// has no mark, only its word.
//
// It is a picture of what the words beside it already say, so it is
// hidden from a screen reader every time.

import { esc } from './escape.js';
import { lastVerification } from './format.js';

const TILT = 'rotate(-7 14 14)';
const SMALL = {
  'human-reviewed': `<g transform="${TILT}"><circle cx="14" cy="14" r="12.7" fill="none" stroke="currentColor" stroke-width="1.7"/><text x="14" y="20" text-anchor="middle" font-size="16.5" font-weight="700">済</text></g>`,
  'machine-confirmed': '<path d="M2.5 2.5h23v23h-23zM8 14.6l4 4 8-8.6" fill="none" stroke="currentColor" stroke-width="1.8"/>',
  unverified: '<circle cx="14" cy="14" r="12" fill="none" stroke="currentColor" stroke-width="1.8" stroke-dasharray="3.6 3"/>',
};

// smallStamp is the mark on a row.
export function smallStamp(tier) {
  return Object.hasOwn(SMALL, tier)
    ? `<svg class="stamp ${tier}" viewBox="0 0 28 28" aria-hidden="true">${SMALL[tier]}</svg>` : '';
}

// wholeStamp is the mark on the concept itself, with the day and the name
// in it. The verification it shows is the newest of the kind the tier
// stands on: a job may have confirmed again since the person did, and its
// name must not end up in the person's stamp.
export function wholeStamp(tier, observed, { pressed = false } = {}) {
  const svg = (cls, body) => `<svg class="stamp whole ${cls}${pressed ? ' pressed' : ''}" viewBox="0 0 120 120" aria-hidden="true">${body}</svg>`;
  if (tier === 'unverified') {
    return svg(tier, '<circle cx="60" cy="60" r="55" fill="none" stroke="currentColor" stroke-width="2.5" stroke-dasharray="7 6"/>' + line('未検証', 66, 18));
  }
  const human = tier === 'human-reviewed';
  if (!human && tier !== 'machine-confirmed') return '';
  const v = lastVerification(observed, human ? 'human' : 'process');
  if (!v) return '';
  const { text, size } = stampName((v.by || {}).name, human ? 76 : 98);
  const body = line(human ? '検証' : '自動確認', 36, human ? 21 : 19) + line(stampDate(v.at), 66, 17) + line(text, human ? 93 : 100, size);
  return human
    ? svg(tier, `<g transform="rotate(-7 60 60)"><g fill="none" stroke="currentColor" stroke-width="3"><circle cx="60" cy="60" r="55"/><path d="M7.5 45h105M7.5 75h105"/></g>${body}</g>`)
    : svg(tier, `<path d="M5 5h110v110h-110zM5 45h110M5 75h110" fill="none" stroke="currentColor" stroke-width="3"/>${body}`);
}

// rejectedMark stands where the stamp would have gone, once a person has
// turned the concept down. Two lines in the text's ink: the vermilion is
// a confirmation's alone.
export function rejectedMark() {
  return `<svg class="stamp whole rejected pressed" viewBox="0 0 120 120" aria-hidden="true"><path d="M10 42h100M10 82h100" fill="none" stroke="currentColor" stroke-width="3"/>${line('却下', 71, 25)}</svg>`;
}

function line(text, y, size) {
  return `<text x="60" y="${y}" text-anchor="middle" font-size="${size}" font-weight="700">${esc(text)}</text>`;
}

export function stampDate(at) {
  const d = new Date(at);
  if (isNaN(d)) return '';
  const two = n => String(n).padStart(2, '0');
  return `${d.getFullYear()}.${two(d.getMonth() + 1)}.${two(d.getDate())}`;
}

// stampName fits a name into the stamp: an address gives its part before
// the @, a long name is set smaller, and one that would be too small to
// read is cut. The whole name is in the line under the title.
export function stampName(name, room) {
  const chars = [...String(name || '').replace(/@.*$/, '')];
  // A bold face runs about .62 of its size for a Latin letter, and all of
  // it for a Japanese one.
  const width = cs => cs.reduce((w, c) => w + (c.charCodeAt(0) < 0x2e80 ? 0.62 : 1), 0);
  const MAX = 17, MIN = 11;
  const size = Math.min(MAX, room / (width(chars) || 1));
  if (size >= MIN) return { text: chars.join(''), size: Math.floor(size * 10) / 10 };
  while (width(chars) + 1 > room / MIN) chars.pop();
  return { text: chars.join('') + '…', size: MIN };
}
