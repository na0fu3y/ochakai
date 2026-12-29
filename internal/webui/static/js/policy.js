// The access policy as rows (design doc 0109 §5): the grants an operator
// edits, and the validation they go through before being sent.
//
// A module of its own, importing nothing a browser has to provide, for
// the reason documents.js is one — the normalization is what a test can
// hold, and this is the half of the access view worth holding.

// The spellings a grant can name, mirroring domain.ValidPrincipal.
// TestPrincipalSpellingMatchesDomain holds the kinds against Go, because
// a page that accepted a kind the server does not would turn a typo into
// a 400 the operator has to read backwards from.
export const ACTOR_KINDS = ['human', 'process'];
export const ANY_PRINCIPAL = '*';

// validateRules normalizes the rows the form holds into the rules the
// wire takes, or throws a sentence naming the row that is wrong. The
// server validates all of this again and stays the only judge — this is
// here because it can say *which row*, and what is in front of the
// operator is a thing with rows.
//
// The error carries the position it is about (`row`, 1-based) as well as
// naming it in the sentence.
export function validateRules(list) {
  const seen = new Set();
  return (list || []).map((r, i) => {
    const n = i + 1;
    if (!r || typeof r !== 'object' || Array.isArray(r)) {
      throw rowError(n, `ルール ${n} がオブジェクトではありません。`);
    }
    const raw = r.prefix ?? '';
    if (typeof raw !== 'string') {
      throw rowError(n, `ルール ${n} の prefix が文字列ではありません。ナレッジベース全体は "" と指定してください。`);
    }
    if (typeof r.principal !== 'string' || !validPrincipal(r.principal.trim())) {
      throw rowError(n, `ルール ${n} の対象を確認してください。メールアドレスなど、空白を含まない名前で指定します。`);
    }
    if (r.may_write !== undefined && typeof r.may_write !== 'boolean') {
      throw rowError(n, `ルール ${n} の may_write が true / false ではありません。`);
    }
    if (r.may_admin !== undefined && typeof r.may_admin !== 'boolean') {
      throw rowError(n, `ルール ${n} の may_admin が true / false ではありません。`);
    }
    if (r.may_admin === true && trimPrefix(raw) === '') {
      throw rowError(n, `ルール ${n}: ナレッジベース全体の「管理」は、このページでは付与できません。環境変数 OCHAKAI_ADMINS で設定してください。`);
    }
    const rule = {
      prefix: trimPrefix(raw),
      principal: r.principal.trim(),
      // may_admin implies may_write, the way may_write implies reading.
      may_write: r.may_write === true || r.may_admin === true,
      ...(r.may_admin === true ? { may_admin: true } : {}),
    };
    const key = rule.prefix + '\u0000' + rule.principal;
    if (seen.has(key)) {
      throw rowError(n, `${rule.principal} への ${rule.prefix || '(ナレッジベース全体)'} のルールが重複しています。`
        + '1 件にまとめてください。');
    }
    seen.add(key);
    return rule;
  });
}

function rowError(n, message) {
  const e = new Error(message);
  e.row = n;
  return e;
}

// The same trim the server does before it stores the prefix, so the
// duplicate above is caught against the row as it will be kept rather
// than as it was typed: "sales/" and "sales" are one grant.
function trimPrefix(s) {
  return s.trim().replace(/^\/+|\/+$/g, '');
}

// validPrincipal is the wildcard or one of the two actor kinds with a
// name after it. A bare email is refused rather than guessed at, the way
// the server refuses it: "tanaka@example.com" and "human:tanaka@…" would
// be two spellings of one grant and only one of them would ever match.
export function validPrincipal(s) {
  if (s === ANY_PRINCIPAL) return true;
  const i = s.indexOf(':');
  return i > 0 && ACTOR_KINDS.includes(s.slice(0, i)) && s.slice(i + 1) !== '' && !/\s/.test(s);
}

// The two halves the row editor asks for separately. The wire spells a
// principal as one string and the ledger compares it as one (0065 §2),
// so the split lives here beside the spelling rule rather than in the
// view — the kind is a choice with three answers and the name is free
// text, and only one of the two can be typed wrong.
export function splitPrincipal(s) {
  const t = (s || '').trim();
  if (t === ANY_PRINCIPAL) return { kind: ANY_PRINCIPAL, name: '' };
  const i = t.indexOf(':');
  if (i > 0 && ACTOR_KINDS.includes(t.slice(0, i))) {
    return { kind: t.slice(0, i), name: t.slice(i + 1) };
  }
  // Not a spelling the server would have stored. It arrives as the name
  // under the first kind rather than being dropped, so an operator sees
  // what is there — and validateRules still refuses it if they leave it.
  return { kind: ACTOR_KINDS[0], name: t };
}

export function joinPrincipal(kind, name) {
  return kind === ANY_PRINCIPAL ? ANY_PRINCIPAL : `${kind}:${(name || '').trim()}`;
}

// ---- What the rules add up to (decision 0170) ----
//
// The functions below read a policy the way the server does and say
// what it means at a directory, for a principal, and across a save.
// They take the document and nothing else: the server holds no
// explanation of its own, so a page that can show "why" has to compute
// it from what it was handed, and a function that does can be held by
// a test the way validateRules is.

// The three powers in containment order: writing includes reading,
// administering includes writing. The index is the rank.
export const LEVELS = ['read', 'write', 'admin'];
export const LEVEL_LABELS = { read: '閲覧', write: '編集', admin: '管理' };

export function levelOf(rule) {
  return rule.may_admin === true ? 'admin' : (rule.may_write === true ? 'write' : 'read');
}

function rank(level) { return LEVELS.indexOf(level); }

// covers reports whether a rule at prefix reaches path, on segment
// boundaries the way the server matches (0109 §2): "sales" covers
// "sales/orders" and not "sales-legacy".
export function covers(prefix, path) {
  const p = trimPrefix(prefix);
  const q = trimPrefix(path);
  return p === '' || q === p || q.startsWith(p + '/');
}

// names reports whether a rule's principal names this one.
function names(rule, principal) {
  return rule.principal === ANY_PRINCIPAL || rule.principal === principal;
}

// principalsOf lists the principals the rules name, `*` first and the
// rest in the order a reader would scan them.
export function principalsOf(rules) {
  const set = new Set((rules || []).map(r => r.principal));
  const rest = [...set].filter(p => p !== ANY_PRINCIPAL).sort();
  return set.has(ANY_PRINCIPAL) ? [ANY_PRINCIPAL, ...rest] : rest;
}

// dirsOf lists the directories worth a row: every prefix a rule names,
// each of their ancestors, and whatever the tree already knows, the
// root first and the rest in path order. A rule's prefix is there
// whether or not anything is stored under it — a scope outlives its
// contents (0109 §2).
export function dirsOf(rules, known = []) {
  const set = new Set(['']);
  const add = p => {
    const t = trimPrefix(p);
    const segs = t ? t.split('/') : [];
    for (let i = 1; i <= segs.length; i++) set.add(segs.slice(0, i).join('/'));
  };
  (rules || []).forEach(r => add(r.prefix || ''));
  (known || []).forEach(add);
  return [...set].sort((a, b) => (a === '' ? -1 : b === '' ? 1 : a.localeCompare(b)));
}

// effectiveAt is what one principal may do at one directory: the widest
// power among the rules that name it and reach the directory, and the
// rules that give it. `direct` says a rule sits on this very directory
// for this very principal — the cell an operator edits — as opposed to
// one inherited from above. null level means no rule reaches: for this
// principal the directory is not there.
export function effectiveAt(rules, principal, dir) {
  let level = null;
  let via = [];
  let direct = false;
  (rules || []).forEach((r, i) => {
    if (!names(r, principal) || !covers(r.prefix || '', dir)) return;
    const l = levelOf(r);
    if (level === null || rank(l) > rank(level)) { level = l; via = [i]; } else if (l === level) via.push(i);
    if (trimPrefix(r.prefix || '') === trimPrefix(dir) && r.principal === principal) direct = true;
  });
  return { level, via, direct };
}

// aroundDir sorts the rules by where they sit as seen from one
// directory: on it, above it and so reaching it, and beneath it. A
// bounded caller's rules leave out the ones above their subtree, so the
// rows that name them (mine) stand in for those.
export function aroundDir(rules, dir, mine = []) {
  const d = trimPrefix(dir);
  const at = r => trimPrefix(r.prefix || '');
  const all = [...(rules || [])];
  for (const m of mine) {
    if (!all.some(r => at(r) === at(m) && r.principal === m.principal)) all.push(m);
  }
  return {
    here: all.filter(r => at(r) === d),
    above: all.filter(r => at(r) !== d && covers(at(r), d)).sort((a, b) => at(a).length - at(b).length),
    below: all.filter(r => at(r) !== d && covers(d, at(r))).sort((a, b) => at(a).localeCompare(at(b))),
  };
}

// replaceAt is the whole policy with one directory's rules exchanged for
// rows, everything else as it was and in its place.
export function replaceAt(rules, dir, rows) {
  const d = trimPrefix(dir);
  const at = (rules || []).findIndex(r => trimPrefix(r.prefix || '') === d);
  const rest = (rules || []).filter(r => trimPrefix(r.prefix || '') !== d);
  const i = at < 0 ? rest.length : at;
  return validateRules([...rest.slice(0, i), ...rows, ...rest.slice(i)]);
}

// mayAdminister says whether this caller may replace the rules on a
// directory: nothing bounds them (mine is absent), or a rule that names
// them hands them the subtree it is in (design doc 0124).
export function mayAdminister(mine, dir) {
  return mine === undefined || mine.some(r => r.may_admin === true && covers(r.prefix || '', dir));
}

// redundant finds the rules that add nothing: a rule whose principal is
// already given at least as much by a shallower rule that reaches it —
// the `*` row above a team's row being the usual case, and the foot-gun
// every product with an everyone-group warns about. Each entry names
// the rule and the rule that covers it.
export function redundant(rules) {
  const out = [];
  (rules || []).forEach((r, i) => {
    (rules || []).forEach((q, j) => {
      if (i === j || out.some(o => o.rule === i)) return;
      const shallower = trimPrefix(q.prefix || '') !== trimPrefix(r.prefix || '')
        && covers(q.prefix || '', r.prefix || '');
      const sameOrAll = q.principal === r.principal || q.principal === ANY_PRINCIPAL;
      if (shallower && sameOrAll && rank(levelOf(q)) >= rank(levelOf(r))) out.push({ rule: i, by: j });
    });
  });
  return out;
}

// diffEffective says what a save changes, as the people it changes it
// for would put it: at which directories a principal gains or loses
// what. Computed on effective powers, not on rows, so deleting a row
// that a shallower one made redundant reports nothing — nothing
// changes for anybody.
export function diffEffective(before, after, known = []) {
  const dirs = dirsOf([...(before || []), ...(after || [])], known);
  const principals = principalsOf([...(before || []), ...(after || [])]);
  const out = [];
  for (const p of principals) {
    for (const d of dirs) {
      const was = effectiveAt(before, p, d).level;
      const now = effectiveAt(after, p, d).level;
      if (was === now) continue;
      // Only the directory where the change starts: a rule's effect
      // reaches everything beneath it, and one line per descendant
      // would bury the line that matters.
      const parent = d.includes('/') ? d.slice(0, d.lastIndexOf('/')) : (d === '' ? null : '');
      if (parent !== null && effectiveAt(before, p, parent).level === was
        && effectiveAt(after, p, parent).level === now) continue;
      out.push({ principal: p, dir: d, from: was, to: now });
    }
  }
  return out;
}
