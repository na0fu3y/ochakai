"""Cases for check_revenue_sql.py: python3 -m unittest check_revenue_sql_test

Every case names the verdict it must get. A change to the checker that
moves one of them is a change to what the policy means, and goes to the
person who verified it, not only to whoever edited the checker.
"""

import unittest

from check_revenue_sql import Unsupported, check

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
                self.assertEqual(check(sql), [])

    def test_violation(self):
        for name, (rule, sql) in VIOLATION.items():
            with self.subTest(name):
                self.assertIn(rule, [v["rule"] for v in check(sql)])

    def test_unsupported(self):
        for name, sql in UNSUPPORTED.items():
            with self.subTest(name):
                with self.assertRaises(Unsupported):
                    check(sql)


if __name__ == "__main__":
    unittest.main()
