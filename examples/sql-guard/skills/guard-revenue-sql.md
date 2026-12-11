---
type: Skill
title: 書いた売上の SQL を走らせる前に検査する
description: 検証済みの計算で答えられず、売上の SQL をその場で書いたとき、BigQuery に送る前に検査を通し、止められたら理由を読んで書き直す手順
tags: [sales, revenue, sql, guard, runbook]
status: draft
---

[売上クエリの検査](/computations/check-revenue-sql.md)が `executor` として
名指す手順である。

**まず書かずに済ませる。** 売上の問いには、検証済みの計算
([月次売上](/computations/monthly-revenue.md)、
[カテゴリ別売上](/computations/revenue-by-category.md)など)をそのまま
走らせて答えるのが先で、それは[BigQuery の計算を実行する](/skills/run-bigquery-query.md)
の手順による。この手順は、それで答えられず、`sale_price` を合計する SQL を
自分で書いたときのものである。

## 検査する

1. 書いた SQL を、BigQuery に送る**前に**検査器に渡す。検査器は
   [売上クエリの検査](/computations/check-revenue-sql.md)に添付された
   ファイル一式で、初めて使うときに一度だけ Lean でビルドする
   (Lean は elan で入れておく)。

   ```sh
   lake build                                  # 初回だけ
   python3 check_revenue_sql.py < query.sql
   ```

2. 終了コードで分ける。

   | 終了コード | すること |
   |---|---|
   | 0 | BigQuery に送ってよい |
   | 1 | 送らない。`violations` の理由を読んで書き直し、1 に戻る |
   | 3 | 送らない。読める形(一つの SELECT、FROM `order_items`、「列 = 列」の JOIN)に書き直して 1 に戻る |

   書き直しは三回までにする。それでも通らないときは、通らなかった SQL と
   最後の receipt を添えて、検査を通していないことを人に伝える。通って
   いない SQL の結果を「売上」として答えない。

3. 検査を通したら、検査をしたことと receipt を答えに添える。

## 通ったことが意味すること

`ok` が言うのは「[売上クエリが守る規則](/policies/revenue-sql-rules.md)を
守っている」だけである。**問いに答えているかは、別に確かめる。** 期間、
単位、訊かれた切り口が SQL に入っているかは、検査器が見ないところである。

検査を通っても、その SQL は検証済みの計算にはならない。何度も書くことに
なった SQL は、Attested Computation の draft として書き戻し、人の
verify を待つ。

## 書き戻す

結果を使ったら、[売上クエリの検査](/computations/check-revenue-sql.md)に
`report_outcome` を呼ぶ。

- `worked` — 判定が正しかった。止めた SQL は本当に規則を破っていて、
  通した SQL は本当に守っていた。
- `failed` — 判定が間違っていた。規則を破った SQL を通した、あるいは
  守っている SQL を止めた。note にはその SQL を書く。それが検査の例に
  足す一件になる。

どちらの場合も、何回目に通ったかと、止められた規則を note に書く。
止められる規則が偏っているなら、書き手がその規則を知らないということで、
[売上](/metrics/revenue.md)の本文か Insight に書き足すことがある。
