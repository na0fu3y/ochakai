"""Cases for the whole check — the parser here and the Lean checker it
hands to. Run `lake build` first, then:

    python3 -m unittest check_revenue_sql_test

The Lean proof covers the checker. What it does not cover is the parse:
that the `Query` this file's SQL turns into is the query BigQuery would
run. These cases are where that is tested. Every case names the verdict
it must get; a change that moves one is a change to what the policy
means, and goes to the person who verified it.
"""

import json
import random
import sqlite3
import subprocess
import unittest

from check_revenue_sql import CHECKER, check, parse

T = "`bigquery-public-data.thelook_ecommerce"

OK = {
    "the sanctioned monthly revenue": f"""
        SELECT DATE_TRUNC(DATE(oi.created_at), MONTH) AS month,
               ROUND(SUM(oi.sale_price), 2) AS revenue,
               COUNT(DISTINCT oi.order_id) AS orders
        FROM {T}.order_items` AS oi
        WHERE oi.status = 'Complete'
          AND oi.created_at >= TIMESTAMP(
                DATE_SUB(DATE_TRUNC(CURRENT_DATE(), MONTH), INTERVAL 24 MONTH))
        GROUP BY month ORDER BY month""",
    "a join to the product it points at": f"""
        SELECT p.category, SUM(oi.sale_price) AS revenue
        FROM {T}.order_items` AS oi
        JOIN {T}.products` AS p ON p.id = oi.product_id
        WHERE oi.status = 'Complete' GROUP BY p.category""",
    "a chain of many-to-one joins": f"""
        SELECT dc.name, u.country, SUM(oi.sale_price)
        FROM {T}.order_items` oi
        LEFT JOIN {T}.products` p ON oi.product_id = p.id
        INNER JOIN {T}.distribution_centers` dc ON dc.id = p.distribution_center_id
        JOIN {T}.orders` o ON o.order_id = oi.order_id
        JOIN {T}.users` u ON u.id = o.user_id
        WHERE oi.status = 'Complete'
        GROUP BY 1, 2""",
    "the guard on both sides of an OR": """
        SELECT SUM(sale_price) FROM order_items
        WHERE (status = 'Complete' AND created_at < '2025-01-01')
           OR ('Complete' = status AND created_at >= '2026-01-01')""",
    "BETWEEN beside the guard": """
        SELECT SUM(oi.sale_price) FROM thelook_ecommerce.order_items oi
        WHERE oi.created_at BETWEEN @a AND @b AND oi.status IN ('Complete');""",
}

VIOLATION = {
    "no status filter": ("complete-only", """
        SELECT SUM(oi.sale_price) FROM order_items oi"""),
    "lowercase complete returns no rows": ("complete-only", """
        SELECT SUM(oi.sale_price) FROM order_items oi WHERE oi.status = 'complete'"""),
    "the guard on one side of an OR": ("complete-only", """
        SELECT SUM(oi.sale_price) FROM order_items oi
        WHERE oi.status = 'Complete' OR oi.status = 'Shipped'"""),
    "the order's status, not the item's": ("complete-only", """
        SELECT SUM(oi.sale_price) FROM order_items oi
        JOIN orders o ON o.order_id = oi.order_id WHERE o.status = 'Complete'"""),
    "a negated guard": ("complete-only", """
        SELECT SUM(oi.sale_price) FROM order_items oi
        WHERE NOT oi.status != 'Complete'"""),
    "inventory_item_id fans out": ("count-once", """
        SELECT SUM(oi.sale_price) FROM order_items oi
        JOIN inventory_items ii ON ii.id = oi.inventory_item_id
        WHERE oi.status = 'Complete'"""),
    "a join on the wrong key": ("count-once", """
        SELECT SUM(oi.sale_price) FROM order_items oi
        JOIN orders o ON o.user_id = oi.user_id WHERE oi.status = 'Complete'"""),
    "order_items joined to itself": ("count-once", """
        SELECT SUM(a.sale_price) FROM order_items a
        JOIN order_items b ON b.order_id = a.order_id WHERE a.status = 'Complete'"""),
    "SUM DISTINCT merges equal prices": ("count-once", """
        SELECT SUM(DISTINCT oi.sale_price) FROM order_items oi
        WHERE oi.status = 'Complete'"""),
}

UNSUPPORTED = {
    "a CTE": "WITH x AS (SELECT 1) SELECT SUM(sale_price) FROM order_items",
    "a subquery": """SELECT SUM(sale_price) FROM order_items
        WHERE order_id IN (SELECT order_id FROM orders)""",
    "no revenue in it": "SELECT COUNT(*) FROM order_items WHERE status = 'Complete'",
    "revenue computed elsewhere": """
        SELECT SUM(CASE WHEN status = 'Complete' THEN sale_price END) FROM order_items""",
    "FROM orders": """SELECT SUM(oi.sale_price) FROM orders o
        JOIN order_items oi ON oi.order_id = o.order_id WHERE oi.status = 'Complete'""",
    "a join with two conditions": """SELECT SUM(oi.sale_price) FROM order_items oi
        JOIN products p ON p.id = oi.product_id AND p.cost > 0
        WHERE oi.status = 'Complete'""",
    "another dataset": "SELECT SUM(sale_price) FROM shop.order_items WHERE status = 'Complete'",
    "two statements": "SELECT SUM(sale_price) FROM order_items; DELETE FROM order_items",
    "a RIGHT JOIN": """SELECT SUM(oi.sale_price) FROM order_items oi
        RIGHT JOIN products p ON p.id = oi.product_id WHERE oi.status = 'Complete'""",
}


class Verdicts(unittest.TestCase):
    def test_ok(self):
        for name, sql in OK.items():
            with self.subTest(name):
                self.assertEqual(check(sql), (0, {"verdict": "ok", "violations": []}))

    def test_violation(self):
        for name, (rule, sql) in VIOLATION.items():
            with self.subTest(name):
                code, receipt = check(sql)
                self.assertEqual(code, 1, receipt)
                self.assertIn(rule, [v["rule"] for v in receipt["violations"]])

    def test_unsupported(self):
        for name, sql in UNSUPPORTED.items():
            with self.subTest(name):
                code, receipt = check(sql)
                self.assertEqual(code, 3, receipt)


# Queries the model can evaluate on its own: nothing in them is `other`.
# They are chosen for the shapes the rules are about, ok or not, and are
# written in the SQL SQLite and BigQuery share.
MODEL_CASES = [
    "SELECT SUM(oi.sale_price) FROM order_items oi",
    "SELECT SUM(oi.sale_price) FROM order_items oi WHERE oi.status = 'Complete'",
    "SELECT SUM(oi.sale_price) FROM order_items oi WHERE 'Complete' = oi.status",
    "SELECT SUM(oi.sale_price) FROM order_items oi WHERE oi.status = 'complete'",
    "SELECT SUM(oi.sale_price) FROM order_items oi WHERE oi.status IN ('Complete', 'Shipped')",
    "SELECT SUM(oi.sale_price) FROM order_items oi WHERE NOT oi.status = 'Complete'",
    "SELECT SUM(oi.sale_price) FROM order_items oi WHERE oi.status = 'Complete' OR oi.status = 'Shipped'",
    "SELECT SUM(DISTINCT oi.sale_price) FROM order_items oi WHERE oi.status = 'Complete'",
    """SELECT SUM(oi.sale_price) FROM order_items oi
       JOIN products p ON p.id = oi.product_id WHERE oi.status = 'Complete'""",
    """SELECT SUM(oi.sale_price) FROM order_items oi
       LEFT JOIN products p ON oi.product_id = p.id
       WHERE oi.status = 'Complete' AND p.category = 'Jeans'""",
    """SELECT SUM(oi.sale_price) FROM order_items oi
       JOIN orders o ON o.order_id = oi.order_id
       LEFT JOIN users u ON u.id = o.user_id WHERE o.status = 'Complete'""",
    """SELECT SUM(oi.sale_price) FROM order_items oi
       JOIN products p ON p.id = oi.product_id
       JOIN distribution_centers dc ON dc.id = p.distribution_center_id
       WHERE (oi.status = 'Complete')""",
    """SELECT SUM(oi.sale_price) FROM order_items oi
       JOIN inventory_items ii ON ii.product_id = oi.product_id WHERE oi.status = 'Complete'""",
    """SELECT SUM(oi.sale_price) FROM order_items oi
       LEFT JOIN orders o ON o.user_id = oi.user_id WHERE oi.status = 'Complete'""",
    """SELECT SUM(a.sale_price) FROM order_items a
       JOIN order_items b ON b.order_id = a.order_id WHERE a.status = 'Complete'""",
]

COLUMNS = {
    "order_items": ["id", "order_id", "product_id", "user_id", "status", "sale_price"],
    "orders": ["order_id", "user_id", "status"],
    "products": ["id", "distribution_center_id", "category"],
    "users": ["id"],
    "distribution_centers": ["id"],
    "inventory_items": ["id", "product_id"],
}


def random_db(rng):
    """Small tables with colliding keys, NULLs, dangling and duplicated
    keys — the policy's assumptions are not held to here, because the
    model has to agree with the engine whether they hold or not."""
    key = lambda: rng.choice([1, 2, 3, None])
    status = lambda: rng.choice(["Complete", "complete", "Shipped", "Returned", None])
    gen = {
        "id": key, "order_id": key, "product_id": key, "user_id": key,
        "distribution_center_id": key, "status": status,
        "sale_price": lambda: rng.choice([100, 250, 250, 900, None]),
        "category": lambda: rng.choice(["Jeans", "Suits", None]),
    }
    return {t: [{c: gen[c]() for c in cols} for _ in range(rng.randint(0, 5))]
            for t, cols in COLUMNS.items()}


def sqlite_sum(db, sql):
    con = sqlite3.connect(":memory:")
    for t, cols in COLUMNS.items():
        con.execute(f"CREATE TABLE {t} ({', '.join(cols)})")
        con.executemany(f"INSERT INTO {t} VALUES ({', '.join('?' * len(cols))})",
                        [[r[c] for c in cols] for r in db[t]])
    (total,) = con.execute(sql).fetchone()
    return total or 0


def model_sum(db, sql):
    run = subprocess.run([CHECKER, "--eval"], input=json.dumps({"query": parse(sql), "db": db}),
                         capture_output=True, text=True, check=True)
    return int(run.stdout)


class ModelAgreesWithSQLite(unittest.TestCase):
    """The proof is about Model.lean's execution of FROM, JOIN and WHERE.
    This is where that execution is held to an engine: the same parsed
    query, on the same random tables, sums the same in both."""

    def test_sums_agree(self):
        rng = random.Random(20261211)
        for n in range(60):
            db = random_db(rng)
            for sql in MODEL_CASES:
                with self.subTest(db=n, sql=" ".join(sql.split())):
                    self.assertEqual(model_sum(db, sql), sqlite_sum(db, sql))


if __name__ == "__main__":
    unittest.main()
