"""Check a revenue query against thelook_ecommerce before it runs.

Reads one BigQuery SQL statement on stdin (or from the file named as the
only argument), parses it into the query Model.lean describes, and hands
that to the Lean checker (Checker.lean, built by `lake build`), whose
`check_sound` theorem proves that a query it passes keeps the two rules
of policies/revenue-sql-rules.md in every database:

  complete-only  every order_items row the query sums has
                 status = 'Complete'
  count-once     each of those rows is counted exactly once: no join
                 can repeat it, and no DISTINCT can merge it with another

Prints a JSON receipt on stdout and exits with its verdict:

  0  ok           both rules hold
  1  violation    a rule is broken; `violations` says which and why
  3  unsupported  the statement is outside the subset this parser reads,
                  so nothing is said about it

This file only parses; it decides nothing. The parse is the part the
proof does not cover, so it is kept small: one SELECT, no subquery, no
CTE, no set operation; FROM order_items; INNER or LEFT joins on a single
equality. What it cannot read it refuses (exit 3) rather than guesses.
Whatever it cannot read inside a WHERE it hands over as `other`, which
the checker may not rely on. `--ast` prints the parse instead of checking.

Standard library only. It connects to nothing: it reads SQL text, not data.
"""

import json
import os
import re
import subprocess
import sys

DATASET = "thelook_ecommerce"

TABLES = {
    "order_items": {"status", "sale_price", "order_id", "product_id", "user_id"},
    "orders": {"status", "order_id", "user_id"},
    "products": {"id", "distribution_center_id"},
    "users": {"id"},
    "distribution_centers": {"id"},
    "inventory_items": set(),
    "events": set(),
}

CLAUSES = {"FROM", "WHERE", "GROUP", "HAVING", "QUALIFY", "WINDOW", "ORDER", "LIMIT"}


class Unsupported(Exception):
    pass


TOKEN = re.compile(
    r"""
    (?P<space>\s+|--[^\n]*|\#[^\n]*|/\*.*?\*/)
  | (?P<qident>`[^`]*`)
  | (?P<str>'(?:[^'\\]|\\.)*'|"(?:[^"\\]|\\.)*")
  | (?P<num>\d+(?:\.\d*)?(?:[eE][+-]?\d+)?)
  | (?P<param>@\w+)
  | (?P<ident>[A-Za-z_]\w*)
  | (?P<op><=|>=|<>|!=|\|\||[=<>(),.;*+\-/\[\]])
    """,
    re.VERBOSE | re.DOTALL,
)


def tokenize(sql):
    tokens, pos = [], 0
    while pos < len(sql):
        m = TOKEN.match(sql, pos)
        if not m:
            raise Unsupported(f"読めない文字がある: {sql[pos:pos + 20]!r}")
        pos = m.end()
        kind = m.lastgroup
        if kind == "space":
            continue
        text = m.group()
        if kind == "str":
            if text.startswith(("'''", '"""')):
                raise Unsupported("三重引用符の文字列は読まない")
            text = re.sub(r"\\(.)", r"\1", text[1:-1])
        elif kind == "qident":
            text = text[1:-1]
        tokens.append((kind, text))
    return tokens


def is_kw(tok, *words):
    return tok is not None and tok[0] == "ident" and tok[1].upper() in words


def top_level(tokens):
    """Yield (index, token) for tokens outside any parentheses."""
    depth = 0
    for i, tok in enumerate(tokens):
        if tok == ("op", "("):
            depth += 1
        elif tok == ("op", ")"):
            depth -= 1
            if depth < 0:
                raise Unsupported("括弧が閉じすぎている")
        elif depth == 0:
            yield i, tok
    if depth != 0:
        raise Unsupported("括弧が閉じていない")


def split_clauses(tokens):
    if tokens and tokens[-1] == ("op", ";"):
        tokens = tokens[:-1]
    if not tokens or not is_kw(tokens[0], "SELECT"):
        raise Unsupported("SELECT で始まる一文だけを読む(WITH・DML は読まない)")
    for i, tok in enumerate(tokens):
        if i > 0 and is_kw(tok, "SELECT"):
            raise Unsupported("副問い合わせは読まない")
        if tok == ("op", ";"):
            raise Unsupported("複数の文は読まない")
    starts = [(0, "SELECT")]
    for i, tok in top_level(tokens):
        if is_kw(tok, "UNION", "INTERSECT", "EXCEPT"):
            raise Unsupported("集合演算は読まない")
        if i > 0 and is_kw(tok, *CLAUSES):
            starts.append((i, tok[1].upper()))
    clauses = {}
    for n, (i, name) in enumerate(starts):
        end = starts[n + 1][0] if n + 1 < len(starts) else len(tokens)
        if name in clauses:
            raise Unsupported(f"{name} が二度ある")
        clauses[name] = tokens[i + 1:end]
    if "FROM" not in clauses:
        raise Unsupported("FROM が無い")
    return clauses


def table_name(tok):
    parts = tok[1].split(".")
    if len(parts) > 1 and parts[-2] != DATASET:
        raise Unsupported(f"{DATASET} 以外のテーブルは読まない: {tok[1]}")
    if parts[-1] not in TABLES:
        raise Unsupported(f"知らないテーブル: {tok[1]}")
    return parts[-1]


class From:
    """FROM order_items, then joins: alias -> table, and the joins as
    Model.lean's `Join`."""

    def __init__(self, tokens):
        self.tokens, self.pos = tokens, 0
        self.aliases = {}
        self.joins = []
        base, alias = self.table_ref()
        if base != "order_items":
            raise Unsupported("FROM が order_items の売上クエリだけを読む")
        self.base = alias
        self.aliases[alias] = base
        while self.peek() is not None:
            self.join()

    def peek(self, k=0):
        i = self.pos + k
        return self.tokens[i] if i < len(self.tokens) else None

    def take(self):
        tok = self.peek()
        self.pos += 1
        return tok

    def table_ref(self):
        tok = self.take()
        if tok is None or tok[0] not in ("ident", "qident"):
            raise Unsupported("FROM・JOIN の後ろはテーブル名だけを読む(UNNEST・副問い合わせは読まない)")
        name = tok[1]
        while self.peek() == ("op", "."):
            self.take()
            part = self.take()
            if part is None or part[0] not in ("ident", "qident"):
                raise Unsupported("テーブル名が途中で切れている")
            name += "." + part[1]
        table = table_name(("qident", name))
        alias = table
        if is_kw(self.peek(), "AS"):
            self.take()
        nxt = self.peek()
        if nxt is not None and nxt[0] in ("ident", "qident") and not is_kw(
            nxt, "JOIN", "INNER", "LEFT", "RIGHT", "FULL", "CROSS", "ON", "USING"
        ):
            alias = self.take()[1]
        if alias in self.aliases:
            raise Unsupported(f"別名 {alias} が二度使われている")
        return table, alias

    def join(self):
        tok = self.take()
        if tok == ("op", ","):
            raise Unsupported("カンマ結合は読まない")
        kind = "inner"
        if is_kw(tok, "INNER"):
            tok = self.take()
        elif is_kw(tok, "LEFT"):
            kind = "left"
            if is_kw(self.peek(), "OUTER"):
                self.take()
            tok = self.take()
        elif is_kw(tok, "RIGHT", "FULL", "CROSS"):
            raise Unsupported(f"{tok[1].upper()} JOIN は読まない")
        if not is_kw(tok, "JOIN"):
            raise Unsupported(f"FROM の中で読めない語: {tok[1] if tok else '(終わり)'}")
        table, alias = self.table_ref()
        if not is_kw(self.take(), "ON"):
            raise Unsupported("ON の無い JOIN(USING を含む)は読まない")
        cond, depth = [], 0
        while self.peek() is not None:
            nxt = self.peek()
            if depth == 0 and is_kw(nxt, "JOIN", "INNER", "LEFT", "RIGHT", "FULL", "CROSS"):
                break
            if nxt == ("op", ","):
                break
            depth += {("op", "("): 1, ("op", ")"): -1}.get(nxt, 0)
            cond.append(self.take())
        while len(cond) >= 2 and cond[0] == ("op", "(") and cond[-1] == ("op", ")"):
            cond = cond[1:-1]
        refs = column_refs_equal(cond)
        if refs is None:
            raise Unsupported(f"{alias} の ON は、列 = 列 の一つだけを読む")
        self.aliases[alias] = table
        (a1, c1), (a2, c2) = refs
        self.joins.append({
            "kind": kind, "table": table, "alias": alias,
            "on": [{"alias": a1, "col": c1}, {"alias": a2, "col": c2}],
        })


def column_refs_equal(cond):
    """[a . x = b . y] -> ((a, x), (b, y)), else None."""
    if len(cond) != 7 or cond[3] != ("op", "="):
        return None
    left, right = cond[:3], cond[4:]
    out = []
    for side in (left, right):
        if side[1] != ("op", ".") or side[0][0] not in ("ident", "qident") or side[2][0] not in ("ident", "qident"):
            return None
        out.append((side[0][1], side[2][1]))
    return tuple(out)


def parse_bool(tokens):
    """Parse a WHERE clause into ("and"|"or", [children]), ("not", child)
    or ("atom", tokens). Operands that are not boolean stay as atoms."""
    pos = 0

    def peek():
        return tokens[pos] if pos < len(tokens) else None

    def matching(i):
        depth = 0
        for j in range(i, len(tokens)):
            depth += {("op", "("): 1, ("op", ")"): -1}.get(tokens[j], 0)
            if depth == 0:
                return j
        raise Unsupported("括弧が閉じていない")

    def disjunction():
        nonlocal pos
        kids = [conjunction()]
        while is_kw(peek(), "OR"):
            pos += 1
            kids.append(conjunction())
        return kids[0] if len(kids) == 1 else ("or", kids)

    def conjunction():
        nonlocal pos
        kids = [negation()]
        while is_kw(peek(), "AND"):
            pos += 1
            kids.append(negation())
        return kids[0] if len(kids) == 1 else ("and", kids)

    def negation():
        nonlocal pos
        if is_kw(peek(), "NOT"):
            pos += 1
            return ("not", negation())
        if peek() == ("op", "("):
            close = matching(pos)
            after = tokens[close + 1] if close + 1 < len(tokens) else None
            if after is None or is_kw(after, "AND", "OR") or after == ("op", ")"):
                inner = parse_bool(tokens[pos + 1:close])
                pos = close + 1
                return inner
        return atom()

    def atom():
        nonlocal pos
        start, depth, between = pos, 0, False
        while pos < len(tokens):
            tok = tokens[pos]
            if tok == ("op", "("):
                depth += 1
            elif tok == ("op", ")"):
                if depth == 0:
                    break
                depth -= 1
            elif depth == 0 and is_kw(tok, "BETWEEN"):
                between = True
            elif depth == 0 and is_kw(tok, "AND") and between:
                between = False
            elif depth == 0 and is_kw(tok, "AND", "OR"):
                break
            pos += 1
        if pos == start:
            raise Unsupported("WHERE の条件が空になっている")
        return ("atom", tokens[start:pos])

    tree = disjunction()
    if pos != len(tokens):
        raise Unsupported("WHERE を最後まで読めない")
    return tree


class Lowering:
    """WHERE tokens -> Model.lean's `Cond`. What is not read becomes
    `other`, numbered so that two unread parts are not the same part."""

    def __init__(self, aliases):
        self.aliases = aliases
        self.next = 0

    def other(self):
        self.next += 1
        return {"other": {"id": self.next}}

    def operand(self, toks):
        if len(toks) == 1 and toks[0][0] == "str":
            return {"str": {"s": toks[0][1]}}
        if len(toks) == 3 and toks[1] == ("op", ".") and toks[0][1] in self.aliases \
                and toks[2][0] in ("ident", "qident"):
            return {"col": {"c": {"alias": toks[0][1], "col": toks[2][1]}}}
        if len(toks) == 1 and toks[0][0] in ("ident", "qident"):
            # A bare column belongs to the one table in scope that has it.
            # Ambiguous or unknown, it is not read.
            owners = [a for a, t in self.aliases.items() if toks[0][1] in TABLES[t]]
            if len(owners) == 1:
                return {"col": {"c": {"alias": owners[0], "col": toks[0][1]}}}
        return self.other()

    def atom(self, toks):
        for i, tok in enumerate(toks):
            if tok == ("op", "="):
                return {"eq": {"a": self.operand(toks[:i]), "b": self.operand(toks[i + 1:])}}
            if is_kw(tok, "IN") and i > 0 and not is_kw(toks[i - 1], "NOT"):
                rest = toks[i + 1:]
                lits = rest[1:-1:2]
                commas = rest[2:-1:2]
                if (len(rest) >= 3 and rest[0] == ("op", "(") and rest[-1] == ("op", ")")
                        and all(t[0] == "str" for t in lits)
                        and all(t == ("op", ",") for t in commas)):
                    return {"isIn": {"a": self.operand(toks[:i]), "lits": [t[1] for t in lits]}}
                break
            if tok[0] == "op" and tok[1] in ("<", ">", "<=", ">=", "<>", "!=") or is_kw(tok, "IS", "LIKE", "BETWEEN", "NOT"):
                break
        return self.other()

    def cond(self, node):
        kind = node[0]
        if kind == "atom":
            return self.atom(node[1])
        if kind == "not":
            return {"not": {"p": self.cond(node[1])}}
        kids = [self.cond(k) for k in node[1]]
        out = kids[0]
        for k in kids[1:]:
            out = {kind: {"p": out, "q": k}}
        return out


def sums_sale_price(select, base):
    """Whether the SELECT list sums order_items.sale_price, and whether
    any such sum is DISTINCT."""
    found = distinct_any = False
    for i, tok in enumerate(select):
        if not is_kw(tok, "SUM") or select[i + 1:i + 2] != [("op", "(")]:
            continue
        rest = select[i + 2:]
        distinct = is_kw(rest[0] if rest else None, "DISTINCT")
        if distinct:
            rest = rest[1:]
        if len(rest) >= 4 and rest[1] == ("op", ".") and rest[2][1] == "sale_price" and rest[3] == ("op", ")"):
            if rest[0][1] != base:
                raise Unsupported(f"sale_price は order_items({base})の列として読む")
        elif rest[:2] != [("ident", "sale_price"), ("op", ")")]:
            continue
        found = True
        distinct_any = distinct_any or distinct
    return found, distinct_any


def parse(sql):
    """SQL text -> Model.lean's `Query`, as JSON."""
    clauses = split_clauses(tokenize(sql))
    frm = From(clauses["FROM"])
    found, distinct = sums_sale_price(clauses["SELECT"], frm.base)
    if not found:
        raise Unsupported("SUM(sale_price) の無いクエリは売上の集計として読まない")
    where = clauses.get("WHERE")
    return {
        "table": "order_items",
        "alias": frm.base,
        "joins": frm.joins,
        "filter": Lowering(frm.aliases).cond(parse_bool(where)) if where else None,
        "sumDistinct": distinct,
    }


HERE = os.path.dirname(os.path.abspath(__file__))
CHECKER = os.path.join(HERE, ".lake", "build", "bin", "check-revenue-sql")


def check(sql, checker=CHECKER):
    """(exit code, receipt) for one statement."""
    try:
        query = parse(sql)
    except Unsupported as e:
        return 3, {"verdict": "unsupported", "reason": str(e)}
    if not os.path.exists(checker):
        sys.exit(f"the Lean checker is not built: run `lake build` in {HERE}")
    run = subprocess.run([checker], input=json.dumps(query), capture_output=True, text=True)
    if run.returncode not in (0, 1, 3):
        sys.exit(f"the Lean checker failed ({run.returncode}): {run.stderr}")
    return run.returncode, json.loads(run.stdout)


def main():
    args = sys.argv[1:]
    ast = "--ast" in args
    args = [a for a in args if a != "--ast"]
    sql = open(args[0]).read() if args else sys.stdin.read()
    if ast:
        try:
            print(json.dumps(parse(sql), ensure_ascii=False, indent=2))
            return 0
        except Unsupported as e:
            print(json.dumps({"verdict": "unsupported", "reason": str(e)}, ensure_ascii=False))
            return 3
    code, receipt = check(sql)
    print(json.dumps(receipt, ensure_ascii=False))
    return code


if __name__ == "__main__":
    sys.exit(main())
