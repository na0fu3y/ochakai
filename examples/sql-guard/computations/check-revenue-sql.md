---
type: Attested Computation
title: 売上クエリの検査
description: エージェントが書いた売上の SQL を、走らせる前に売上クエリの規則に照らして通す・止める・読めないと言う
tags: [sales, revenue, sql, guard, lean, python]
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

判定を下すのは Lean 4 で書いた検査器で、**検査器が通した SQL は、どんな
データベースでも二つの規則を守る**ことを証明してある。

| ファイル | 中身 |
|---|---|
| [Model.lean](check-revenue-sql/Model.lean) | 読める SQL の構文木、FROM・JOIN・WHERE の実行のモデル(SQL の三値論理を含む)、二つの規則を全データベースについての命題として書いたもの(`CompleteOnly`・`CountOnce`) |
| [Checker.lean](check-revenue-sql/Checker.lean) | 検査器 `check` と、健全性の定理 `check_sound : check q = true → CompleteOnly q ∧ CountOnce q` |
| [Main.lean](check-revenue-sql/Main.lean) | 構文木を JSON で読み、`check` の判定を receipt にする。違反の理由の文はここで作り、証明の外にある |
| [check_revenue_sql.py](check-revenue-sql/check_revenue_sql.py) | SQL を構文木にして Lean の検査器に渡す。標準ライブラリだけの Python |
| [lakefile.toml](check-revenue-sql/lakefile.toml)・[lean-toolchain](check-revenue-sql/lean-toolchain)・[lake-manifest.json](check-revenue-sql/lake-manifest.json) | Lean のビルド。Lean 4.36.0、依存は無い |

一度ビルドしてから、SQL を標準入力で渡す。

```sh
lake build
python3 check_revenue_sql.py < query.sql
```

| 終了コード | `verdict` | 意味 |
|---|---|---|
| 0 | `ok` | 読めて、二つの規則を守っている |
| 1 | `violation` | 規則を破っている。`violations` に規則名と理由がある |
| 3 | `unsupported` | 読める範囲の外にある。`reason` に何が読めなかったかがある |

**読めない SQL は通さない。** 読める範囲は、一つの SELECT、FROM
`order_items`、ON が「列 = 列」一つの INNER・LEFT JOIN、`SUM(sale_price)`
を持つ SELECT 句、までである。WHERE の中の読めない部分(日付の比較、
関数)は「何であってもよいもの」として渡し、証明はその値がどうであっても
成り立つ形で書いてある。だから検査器はそこに頼れない。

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

# 何が証明してあり、何が試してあるだけか

| 主張 | 確かめ方 |
|---|---|
| `check` が通した構文木は、どんなデータベースでも `CompleteOnly` と `CountOnce` を満たす | **証明**(`check_sound`)。使う公理は Lean の標準の三つ(`propext`・`Classical.choice`・`Quot.sound`)だけで、`sorry` は無い。`#print axioms RevenueSql.check_sound` で確かめられる |
| `CompleteOnly`・`CountOnce` が売上計上ポリシーの言っていること | **人の verify**。[売上クエリが守る規則](/policies/revenue-sql-rules.md)を verify する意味がこれである |
| 実行のモデルが SQL エンジンと同じ結果を出す | **試験**。15 のクエリを 60 のランダムなデータベースで、モデルと SQLite の両方で合計し、一致を見る。データベースは規則の前提を満たさないもの(NULL、指す先の無いキー、重複した主キー)も含む |
| Python が SQL を BigQuery と同じ構文木に読む | **試験**。[検査の例](check-revenue-sql/check_revenue_sql_test.py)の判定が、通すべきもの・止めるべきもの・読めないものに分かれる |

試験は `lake build` の後に `python3 -m unittest check_revenue_sql_test`
で走る。例を一つでも動かす変更は規則の意味を変える変更なので、規則を
verify した人に見せる。

**証明の対象はモデルである。** BigQuery そのものではない。モデルと
BigQuery が食い違う書き方があれば、証明があっても規則を破った SQL が
通りうる。その隙間を狭めているのが上の二つの試験で、閉じてはいない。
