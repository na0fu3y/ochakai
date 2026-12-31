// Where two screenshots of one page differ, and a picture that shows it.
//
// Compared pixel by pixel, one more line at the top of a page is a change
// to everything under it. So a shot is first cut into the things drawn on
// it — a line of text, an icon, a border — and those are looked for in the
// other shot by what they look like, wherever they stand: what is found
// somewhere else has only moved, and what is not found has changed.
//
// The PNG reading and writing covers what Chrome's capture produces, eight
// bits a channel and no interlacing, so that nothing has to be installed.

import { createHash } from 'node:crypto';
import { deflateSync, inflateSync } from 'node:zlib';

const SIGNATURE = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);

// decode answers { width, height, data } with one 0xRRGGBB per pixel.
export function decode(png) {
  if (!png.subarray(0, 8).equals(SIGNATURE)) throw new Error('not a PNG');
  let width, height, channels;
  const parts = [];
  for (let at = 8; at < png.length;) {
    const size = png.readUInt32BE(at);
    const type = png.toString('latin1', at + 4, at + 8);
    const body = png.subarray(at + 8, at + 8 + size);
    if (type === 'IHDR') {
      [width, height] = [body.readUInt32BE(0), body.readUInt32BE(4)];
      channels = { 2: 3, 6: 4 }[body[9]];
      if (body[8] !== 8 || !channels || body[12]) throw new Error('a PNG of a kind Chrome does not capture');
    } else if (type === 'IDAT') parts.push(body);
    at += size + 12;
  }
  const raw = inflateSync(Buffer.concat(parts));
  const stride = width * channels;
  const data = new Uint32Array(width * height);
  let above = new Uint8Array(stride), row = new Uint8Array(stride);
  for (let y = 0; y < height; y++) {
    const from = y * (stride + 1);
    const filter = raw[from];
    for (let i = 0; i < stride; i++) {
      const left = i < channels ? 0 : row[i - channels];
      const up = above[i];
      let guess = 0;
      if (filter === 1) guess = left;
      else if (filter === 2) guess = up;
      else if (filter === 3) guess = (left + up) >> 1;
      else if (filter === 4) {
        const corner = i < channels ? 0 : above[i - channels];
        const [a, b, c] = [Math.abs(up - corner), Math.abs(left - corner), Math.abs(left + up - 2 * corner)];
        guess = a <= b && a <= c ? left : b <= c ? up : corner;
      }
      row[i] = raw[from + 1 + i] + guess;
    }
    for (let x = 0, i = 0; x < width; x++, i += channels) {
      data[y * width + x] = (row[i] << 16) | (row[i + 1] << 8) | row[i + 2];
    }
    [above, row] = [row, above];
  }
  return { width, height, data };
}

const CRC = Uint32Array.from({ length: 256 }, (_, n) => {
  for (let k = 0; k < 8; k++) n = n & 1 ? 0xedb88320 ^ (n >>> 1) : n >>> 1;
  return n;
});

function chunk(type, body) {
  const said = Buffer.concat([Buffer.from(type, 'latin1'), body]);
  let crc = 0xffffffff;
  for (const b of said) crc = CRC[(crc ^ b) & 0xff] ^ (crc >>> 8);
  const out = Buffer.alloc(said.length + 8);
  out.writeUInt32BE(body.length, 0);
  said.copy(out, 4);
  out.writeUInt32BE((crc ^ 0xffffffff) >>> 0, said.length + 4);
  return out;
}

export function encode({ width, height, data }) {
  const head = Buffer.alloc(13);
  head.writeUInt32BE(width, 0);
  head.writeUInt32BE(height, 4);
  head.set([8, 2, 0, 0, 0], 8);
  const stride = width * 3;
  const raw = Buffer.alloc((stride + 1) * height);
  // Every row but the first as its difference from the one above, which on
  // a page of flat grounds is mostly zeros.
  for (let y = 0; y < height; y++) {
    let at = y * (stride + 1);
    raw[at++] = y ? 2 : 0;
    for (let x = 0; x < width; x++) {
      const here = data[y * width + x];
      const up = y ? data[(y - 1) * width + x] : 0;
      for (const shift of [16, 8, 0]) raw[at++] = ((here >> shift) & 0xff) - ((up >> shift) & 0xff);
    }
  }
  return Buffer.concat([SIGNATURE, chunk('IHDR', head), chunk('IDAT', deflateSync(raw)), chunk('IEND', Buffer.alloc(0))]);
}

// How far apart two marks may be and still be one thing: enough to join the
// letters of a line, too little to join two lines or a word and its frame.
const ACROSS = 14, DOWN = 5;

// blocks cuts a shot into the things drawn on it. A pixel is part of one
// where it differs from the pixel before it or above it.
export function blocks({ width, height, data }) {
  const runs = [], rowStart = [];
  for (let y = 0; y < height; y++) {
    rowStart.push(runs.length);
    let run = null;
    for (let x = 0; x < width; x++) {
      const i = y * width + x;
      if (!((x && data[i] !== data[i - 1]) || (y && data[i] !== data[i - width]))) continue;
      if (run && x - run.to <= ACROSS) run.to = x;
      else runs.push(run = { y, from: x, to: x, of: null });
    }
  }
  rowStart.push(runs.length);

  const root = r => { while (r.of) r = r.of = r.of.of || r.of; return r; };
  for (let y = 1; y < height; y++) {
    for (let back = 1; back <= DOWN && back <= y; back++) {
      let j = rowStart[y - back];
      const end = rowStart[y - back + 1];
      for (let i = rowStart[y]; i < rowStart[y + 1]; i++) {
        while (j < end && runs[j].to < runs[i].from) j++;
        for (let k = j; k < end && runs[k].from <= runs[i].to; k++) {
          const [a, b] = [root(runs[i]), root(runs[k])];
          if (a !== b) a.of = b;
        }
      }
    }
  }

  const found = new Map();
  for (const r of runs) {
    const key = root(r);
    const b = found.get(key);
    if (!b) { found.set(key, { x0: r.from, x1: r.to, y0: r.y, y1: r.y, runs: [r] }); continue; }
    b.x0 = Math.min(b.x0, r.from);
    b.x1 = Math.max(b.x1, r.to);
    b.y1 = r.y;
    b.runs.push(r);
  }
  return [...found.values()].map(b => {
    const [hash, shape] = [createHash('sha1'), createHash('sha1')];
    for (const r of b.runs) {
      const place = `${r.y - b.y0},${r.from - b.x0},${r.to - b.x0};`;
      hash.update(place);
      shape.update(place);
      hash.update(data.subarray(r.y * width + r.from, r.y * width + r.to + 1));
    }
    return { ...b, look: hash.digest('base64'), shape: shape.digest('base64') };
  });
}

// compare answers what is only in the one shot, what is only in the other,
// and what stands in both at different places. Something the bottom edge
// cut through is left out, because a line further down the cut falls
// elsewhere — unless it is all there is.
export function compare(before, after) {
  const all = [blocks(before), blocks(after)];
  const whole = [before, after].map((shot, i) => all[i].filter(b => b.y1 < shot.height - 1));
  const d = match(...whole);
  return d.removed.length || d.added.length || d.moved.length ? d : match(...all);
}

function match(was, is) {
  const at = b => `${b.look} ${b.x0} ${b.y0}`;
  const stayed = new Set(was.map(at));
  const still = new Set(is.map(at).filter(k => stayed.has(k)));
  const left = new Map();
  for (const b of was) if (!still.has(at(b))) left.set(b.look, [...(left.get(b.look) || []), b]);
  const added = [], moved = [];
  for (const b of is) {
    if (still.has(at(b))) continue;
    const from = left.get(b.look)?.shift();
    if (from) moved.push({ was: from, is: b }); else added.push(b);
  }
  return { removed: [...left.values()].flat(), added, moved };
}

// A border or a divider is long and mostly empty inside. It is marked, but
// does not decide how much of the page a reader is shown.
const isLine = b => {
  const [w, h] = [b.x1 - b.x0 + 1, b.y1 - b.y0 + 1];
  const drawn = b.runs.reduce((n, r) => n + r.to - r.from + 1, 0);
  return Math.max(w, h) > 400 && (Math.min(w, h) <= 6 || drawn < w * h / 4);
};

const around = marks => marks.length && {
  x0: Math.min(...marks.map(b => b.x0)), x1: Math.max(...marks.map(b => b.x1)),
  y0: Math.min(...marks.map(b => b.y0)), y1: Math.max(...marks.map(b => b.y1)),
};

// marksOf answers what to mark on each side of a shot, leaving out what an
// earlier shot has already shown (seen, which it adds to): one new link in
// the header is one change, not one for every page. Known again by its shape
// alone, since the same icon stands on more than one ground. Null is a shot
// with nothing new in it. Moves are marked only where nothing else changed.
export function marksOf({ removed, added, moved }, seen) {
  const fresh = (list, key) => {
    const out = list.filter(b => !seen.has(key(b)));
    for (const b of out) seen.add(key(b));
    return out;
  };
  if (!removed.length && !added.length) {
    const news = fresh(moved, m => `moved ${m.is.x0 - m.was.x0} ${m.is.y0 - m.was.y0}`);
    return news.length ? { moved: true, before: news.map(m => m.was), after: news.map(m => m.is) } : null;
  }
  const before = fresh(removed, b => `removed ${b.shape}`);
  const after = fresh(added, b => `added ${b.shape}`);
  // A frame is as long as its page, so it is new in every shot.
  const only = [...removed, ...added].every(isLine);
  return [...before, ...after].some(b => only || !isLine(b)) ? { moved: false, before, after } : null;
}

// cutFor is the part of a shot worth showing for its marks: the columns
// they stand in, and the rows near them with the rest folded away, as a
// diff folds the lines between two hunks. Never so little that the place
// cannot be recognised.
export function cutFor({ width, height }, marks, across = marks) {
  const solid = list => { const s = list.filter(b => !isLine(b)); return s.length ? s : list; };
  const fit = (from, to, least, most) => {
    const short = Math.max(0, least - (to - from + 1)) / 2;
    let [a, b] = [Math.floor(from - ROOM - short), Math.ceil(to + ROOM + short)];
    if (a < 0) [a, b] = [0, b - a];
    if (b > most - 1) [a, b] = [a - (b - most + 1), most - 1];
    return [Math.max(0, a), b];
  };
  if (!marks.length) return { x0: 0, x1: width - 1, rows: [[0, height - 1]] };
  const box = around(solid(across));
  const [x0, x1] = fit(box.x0, box.x1, 900, width);
  const rows = [];
  for (const b of solid(marks).slice().sort((a, b) => a.y0 - b.y0)) {
    const [from, to] = fit(b.y0, b.y1, 200, height);
    const last = rows.at(-1);
    if (last && from - last[1] < 160) last[1] = Math.max(last[1], to); else rows.push([from, to]);
  }
  return { x0, x1, rows };
}
const ROOM = 64;

// A colour the page itself does not use, so that a mark is never taken for
// part of the screen.
const MARK = 0xd6249f, MOVED = 0x2563eb;
const mix = (under, over, part) => [16, 8, 0].reduce((out, s) =>
  out | (Math.round(((under >> s) & 0xff) * (1 - part) + ((over >> s) & 0xff) * part) << s), 0);

// Marks close together are one place on the page, and get one outline.
function places(marks) {
  const boxes = marks.map(({ x0, x1, y0, y1 }) => ({ x0, x1, y0, y1 }));
  for (let again = true; again;) {
    again = false;
    for (let i = 0; i < boxes.length; i++) {
      for (let j = boxes.length - 1; j > i; j--) {
        const [a, b] = [boxes[i], boxes[j]];
        if (a.x0 - 24 > b.x1 || b.x0 - 24 > a.x1 || a.y0 - 24 > b.y1 || b.y0 - 24 > a.y1) continue;
        boxes[i] = around([a, b]);
        boxes.splice(j, 1);
        again = true;
      }
    }
  }
  return boxes;
}

// show draws the marks on a shot and cuts it, a grey band where rows are
// folded away.
export function show(shot, marks, cut, moved = false) {
  const colour = moved ? MOVED : MARK;
  const { width, height } = shot;
  const data = shot.data.slice();
  for (const b of marks) {
    for (const r of b.runs) {
      for (let x = r.from; x <= r.to; x++) data[r.y * width + x] = mix(shot.data[r.y * width + x], colour, 0.22);
    }
  }
  for (const b of places(marks.filter(m => !isLine(m)))) {
    const [x0, x1, y0, y1] = [b.x0 - 10, b.x1 + 10, b.y0 - 10, b.y1 + 10];
    const dot = (x, y) => { if (x >= 0 && y >= 0 && x < width && y < height) data[y * width + x] = colour; };
    for (let t = 0; t < 4; t++) {
      for (let x = x0; x <= x1; x++) { dot(x, y0 + t); dot(x, y1 - t); }
      for (let y = y0; y <= y1; y++) { dot(x0 + t, y); dot(x1 - t, y); }
    }
  }
  const wide = cut.x1 - cut.x0 + 1;
  const out = { width: wide, height: cut.rows.reduce((n, [a, b]) => n + b - a + 1, FOLD * (cut.rows.length - 1)) };
  out.data = new Uint32Array(wide * out.height);
  let to = 0;
  for (const [a, b] of cut.rows) {
    if (to) {
      for (let y = 0; y < FOLD; y++, to++) {
        for (let x = 0; x < wide; x++) out.data[to * wide + x] = Math.abs(y - FOLD / 2) < 2 && x % 24 < 12 ? 0x6b7280 : 0xe5e7eb;
      }
    }
    for (let y = a; y <= b; y++, to++) {
      const from = y * width + cut.x0;
      out.data.set(data.subarray(from, from + wide), to * wide);
    }
  }
  return out;
}
const FOLD = 24;
