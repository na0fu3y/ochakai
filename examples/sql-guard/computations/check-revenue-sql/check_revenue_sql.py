"""Check a revenue query against thelook_ecommerce before it runs.

Reads one BigQuery SQL statement on stdin (or from the file named as the
only argument) and holds it to the two rules in
policies/revenue-sql-rules.md:

  complete-only  every order_items row the query sums has
                 status = 'Complete'
  count-once     each of those rows is counted exactly once: no join
                 can repeat it, and no DISTINCT can merge it with another

Prints a JSON receipt on stdout and exits with its verdict:

  0  ok           both rules hold
  1  violation    a rule is broken; `violations` says which and why
  3  unsupported  the statement is outside the subset this checker reads,
                  so it says nothing about it

The subset is deliberately small: one SELECT, no subquery, no CTE, no set
operation; FROM order_items; INNER or LEFT joins on a single equality.
What it cannot read it refuses (exit 3) rather than guesses, so that ok
only ever means "read, and the rules hold". It does not mean the query
answers the question that was asked.

Standard library only. It connects to nothing: it reads SQL text, not data.
"""

import json
import re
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

# Many-to-one edges: (child table, child column) -> (parent table, its
# primary key). Joining along one of these from a table already in the
# query adds at most one row per row and, because the child column is
# always filled in this dataset, removes none.
PARENT = {
    ("order_items", "order_id"): ("orders", "order_id"),
    ("order_items", "product_id"): ("products", "id"),
    ("order_items", "user_id"): ("users", "id"),
    ("orders", "user_id"): ("users", "id"),
    ("products", "distribution_center_id"): ("distribution_centers", "id"),
}

FAN_OUT_HINTS = {
    "inventory_items": "inventory_items は商品ごとに在庫の個体が何行もあり、明細に結ぶと増える"
    "(inventory_item_id は売れた個体を指さない)",
    "events": "events はセッションの行で、明細と 1 対 1 のキーを持たない",
    "order_items": "order_items をもう一度結ぶと、同じ注文の明細どうしが掛け合わさる",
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
    """FROM order_items, then joins, read into alias -> table."""

    def __init__(self, tokens):
        self.tokens, self.pos = tokens, 0
        self.aliases = {}
        self.violations = []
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
        if is_kw(tok, "INNER"):
            tok = self.take()
        elif is_kw(tok, "LEFT"):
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
        self.check_join(table, alias, refs)

    def check_join(self, table, alias, refs):
        (a1, c1), (a2, c2) = refs
        if a1 == alias:
            (a1, c1), (a2, c2) = (a2, c2), (a1, c1)
        if a2 != alias or a1 not in self.aliases or a1 == alias:
            raise Unsupported(f"{alias} の ON は、結ぶテーブルの列と先にあるテーブルの列を等しくする形だけを読む")
        if PARENT.get((self.aliases[a1], c1)) == (table, c2):
            return
        hint = FAN_OUT_HINTS.get(table, f"{table}.{c2} は {self.aliases[a1]}.{c1} が指す主キーではない")
        self.violations.append({
            "rule": "count-once",
            "reason": f"{alias}({table})への JOIN で、一つの明細が複数行になりうる: {hint}",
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


def status_column(tokens, aliases, base):
    """Which table's status an operand names: 'order_items', 'other' or None."""
    if len(tokens) == 3 and tokens[1] == ("op", ".") and tokens[2][1] == "status":
        return "order_items" if tokens[0][1] == base else "other"
    if len(tokens) == 1 and tokens[0][0] == "ident" and tokens[0][1] == "status":
        others = [t for a, t in aliases.items() if a != base and "status" in TABLES[t]]
        return "other" if others else "order_items"
    return None


def guard_of(atom, aliases, base, hints):
    """True when the atom alone keeps only rows with status 'Complete'."""
    toks = atom
    for i, tok in enumerate(toks):
        if tok != ("op", "=") and not is_kw(tok, "IN"):
            continue
        left, right = toks[:i], toks[i + 1:]
        if is_kw(tok, "IN"):
            if len(right) == 3 and right[0] == ("op", "(") and right[2] == ("op", ")"):
                right = [right[1]]
            else:
                return False
        if right and right[0][0] == "str" and len(right) == 1:
            col, lit = left, right[0][1]
        elif left and left[0][0] == "str" and len(left) == 1 and tok == ("op", "="):
            col, lit = right, left[0][1]
        else:
            return False
        which = status_column(col, aliases, base)
        if which is None:
            return False
        if lit != "Complete":
            if lit.lower() == "complete" and which == "order_items":
                hints.append(f"'{lit}' は 'Complete' ではない。状態は大文字始まりで、小文字はエラーにならず 0 行を返す")
            return False
        if which == "other":
            hints.append("明細の状態ではない status で絞っている。絞るのは order_items の status")
            return False
        return True
    return False


def guards(node, aliases, base, hints):
    kind = node[0]
    if kind == "atom":
        return guard_of(node[1], aliases, base, hints)
    if kind == "and":
        return any([guards(k, aliases, base, hints) for k in node[1]])
    if kind == "or":
        return all([guards(k, aliases, base, hints) for k in node[1]])
    return False  # NOT: read conservatively


class Violation(Exception):
    def __init__(self, rule, reason):
        super().__init__(reason)
        self.item = {"rule": rule, "reason": reason}


def sums_sale_price(select, base):
    """True when the SELECT list has SUM(sale_price) over order_items."""
    found = False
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
        if distinct:
            raise Violation("count-once", "SUM(DISTINCT sale_price) は同じ値段の明細をまとめて一つに数える")
        found = True
    return found


def check(sql):
    clauses = split_clauses(tokenize(sql))
    frm = From(clauses["FROM"])
    violations = list(frm.violations)
    try:
        if not sums_sale_price(clauses["SELECT"], frm.base):
            raise Unsupported("SUM(sale_price) の無いクエリは売上の集計として読まない")
    except Violation as v:
        violations.append(v.item)
    hints = []
    where = clauses.get("WHERE")
    if not where or not guards(parse_bool(where), frm.aliases, frm.base, hints):
        reason = f"WHERE が、すべての経路で {frm.base}.status = 'Complete' に絞っていない"
        if hints:
            reason += "(" + "。".join(dict.fromkeys(hints)) + ")"
        violations.insert(0, {"rule": "complete-only", "reason": reason})
    return violations


def main():
    sql = open(sys.argv[1]).read() if len(sys.argv) > 1 else sys.stdin.read()
    try:
        violations = check(sql)
    except Unsupported as e:
        print(json.dumps({"verdict": "unsupported", "reason": str(e)}, ensure_ascii=False))
        return 3
    verdict = "violation" if violations else "ok"
    print(json.dumps({"verdict": verdict, "violations": violations}, ensure_ascii=False))
    return 1 if violations else 0


if __name__ == "__main__":
    sys.exit(main())
