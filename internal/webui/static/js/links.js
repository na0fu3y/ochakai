// Which of a body's links point at something that is there. A wiki
// draws the ones that do not in red, and the reason is not decoration:
// a concept that names a neighbour which was deleted or moved is a
// concept that is quietly wrong, and only the reader following the link
// ever finds out.
//
// The probe is injected rather than imported, so the walk can be tested
// without a network — and so the caller decides what a read costs.

// checkTargets asks about each id at most once, a few at a time, and
// answers with what it learned: which ids are there, and which are not.
//
// **An id can come back in neither.** Only a read that says the concept
// is missing makes it dead, and only a read that succeeds makes it
// found; a network failure, a 500, a read the policy refuses are none of
// those, and the caller must be able to tell "not there" from "did not
// find out". Returning the dead set alone cannot say that — every
// answer that was not a 404 would read as "present", and a caller
// remembering that would stop asking about a concept it never saw.
export async function checkTargets(ids, probe, limit = 4) {
  const queue = [...new Set(ids)].filter(Boolean);
  const found = new Set();
  const dead = new Set();
  let at = 0;
  const worker = async () => {
    while (at < queue.length) {
      const id = queue[at++];
      try {
        await probe(id);
        found.add(id);
      } catch (e) {
        if (e && e.code === 'not_found') dead.add(id);
      }
    }
  };
  // At least one worker, however the caller spelled the cap: a pool of
  // none finishes instantly having asked nothing, which is the one
  // outcome that looks like a clean answer while carrying no answer.
  const workers = Math.min(Math.max(1, limit | 0), queue.length);
  await Promise.all(Array.from({ length: workers }, worker));
  return { found, dead };
}

// targetPath reads a link target or a frontmatter path value as the path
// it names, the way the server does (domain.DecodeTarget): a #fragment or
// ?query cut off first, then CommonMark's backslash escapes removed, then
// percent-decoding, because a target is a URI reference (OKF SPEC §6) —
// `data/my%20file.csv` names `data/my file.csv`. A value whose percent
// signs do not decode is read as written: a bundle that put a bare "%" in
// a path meant a "%".
export function targetPath(ref) {
  let s = String(ref ?? '').trim();
  const cut = s.search(/[#?]/);
  if (cut !== -1) s = s.slice(0, cut);
  s = s.replace(/\\([!-/:-@[-`{-~])/g, '$1');
  if (!s.includes('%')) return s;
  try {
    return decodeURIComponent(s);
  } catch {
    return s;
  }
}

const encoded = (s, out) => s.replace(out, c => encodeURIComponent(c).replace(/[()]/g, p => '%' + p.charCodeAt(0).toString(16)));

// linkTarget is a concept as the server writes a link to it
// (domain.EncodeTarget): letters of any script as they are.
export const linkTarget = id => '/' + encoded(id, /[^\w\-.~!$&'*+,;=:@/\u0080-\u{10ffff}]|\s/gu) + '.md';

// A page elsewhere, typed or pasted where a concept is looked for.
export const webTarget = typed => (/^https?:\/\/[^\s/]+\S*$/.test(typed) ? encoded(typed, /[()]/g) : '');
