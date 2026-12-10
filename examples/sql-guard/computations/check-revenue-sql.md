---
type: Attested Computation
title: 売上クエリの検査
description: エージェントが書いた売上の SQL を、走らせる前に売上クエリの規則に照らして通す・止める・読めないと言う
tags: [sales, revenue, sql, guard, python]
status: draft
sources:
  - id: rules
    resource: /policies/revenue-sql-rules.md
    title: 売上クエリが守る規則
runtime: python
parameters:
  - { name: sql, type: string, required: true }
computation: /computations/check-revenue-sql/check_revenue_sql.py
executor:
  resource: /skills/guard-revenue-sql.md
  receipt: [verdict, violations, reason]
question: この売上の SQL は走らせてよいか?
---

[売上クエリが守る規則](/policies/revenue-sql-rules.md)を、SQL の文面
だけで確かめる計算である。データには触れないので、誰の権限で走らせても
同じ答えになり、BigQuery の費用もかからない。

[検査器](check-revenue-sql/check_revenue_sql.py)は標準ライブラリだけの
Python で、SQL を標準入力から読み、JSON の receipt を標準出力に出して、
判定を終了コードで返す。

| 終了コード | `verdict` | 意味 |
|---|---|---|
| 0 | `ok` | 読めて、二つの規則を守っている |
| 1 | `violation` | 規則を破っている。`violations` に規則名と理由がある |
| 3 | `unsupported` | 読める範囲の外にある。`reason` に何が読めなかったかがある |

**読めない SQL は通さない。** 読める範囲は、一つの SELECT、FROM
`order_items`、ON が「列 = 列」一つの INNER・LEFT JOIN、`SUM(sale_price)`
を持つ SELECT 句、までである。そこから外れたものを推測で通すと、`ok` が
「読んで、守っていた」という意味を失う。

# このバンドルの SQL に当てると

demo バンドルの検証済みの計算に当てた結果である。

| 計算 | 判定 |
|---|---|
| [月次売上](/computations/monthly-revenue.md) | `ok` |
| [カテゴリ別売上](/computations/revenue-by-category.md) | `ok` |
| [カテゴリ別粗利](/computations/gross-margin-by-category.md) | `ok` |
| [月次受注額](/computations/monthly-bookings.md) | `violation`(`complete-only`) |
| [月次売上の要因分解](/computations/revenue-drivers.md) | `unsupported`(CTE) |

月次受注額が止まるのは正しい。全状態の合計で、売上計上ポリシーが
売上と呼ばないものだからである。要因分解が読めないのは、この検査器の
限界である。人が verify した計算はそのまま使えばよく、検査が要るのは
エージェントがその場で書いた SQL のほうである。

# 何が確かめてあり、何が確かめていないか

- 判定は[検査の例](check-revenue-sql/check_revenue_sql_test.py)で確かめて
  ある(`python3 -m unittest check_revenue_sql_test`)。例を一つでも
  動かす変更は規則の意味を変える変更なので、規則を verify した人に
  見せる。
- **検査器そのものの正しさは証明していない。** 例が網羅しない書き方で、
  規則を破った SQL が `ok` になる可能性は残る。Lean のような証明支援系で
  「検査器が `ok` を返せば規則を満たす」を証明した検査器があれば、
  `computation` をそれに差し替えればよい。規則の concept と、それを人が
  verify したことは、差し替えても変わらない。
- 文面の読み方が BigQuery と同じであることも、証明ではなく例で確かめて
  いる。
