---
type: Policy
title: 売上クエリが守る規則
description: 売上を出す SQL が、書き方によらず必ず守る二つの規則と、それを機械が確かめられる形に書き下したもの
tags: [sales, revenue, policy, sql]
status: draft
---

[売上計上ポリシー](/policies/revenue-recognition.md)の規則 1 を、エージェントが
書いた SQL に当てはめられる形に書き下したものである。書き下した規則は
[売上クエリの検査](/computations/check-revenue-sql.md)が確かめる。

# 規則

1. **`complete-only` — 数える明細は、すべて `status = 'Complete'` である。**
   絞るのは [order_items](/tables/order-items.md) の `status` で、
   [orders](/tables/orders.md) の `status` ではない。値は大文字始まりで、
   `'complete'` はエラーにならずに 0 行を返す([完了した注文](/glossary/completed-order.md))。
2. **`count-once` — 一つの明細は、ちょうど一回数える。** JOIN で明細の
   行が増えてはいけないし、`SUM(DISTINCT ...)` で同じ値段の明細が一つに
   まとまってもいけない。

# 機械が読む形

人には上の二行で足りるが、機械には、規則を全データベースについての命題と
して書いたものと、どの書き方がそれを満たすかの両方が要る。命題の正は
[Model.lean](/computations/check-revenue-sql/Model.lean) の `CompleteOnly`
と `CountOnce` で、書き方の正は [Checker.lean](/computations/check-revenue-sql/Checker.lean)
の `check` である。`check` が命題を満たすことは証明してある。以下はその
二つを日本語で言い直したもので、食い違えば Lean のほうが正しい。

**規則 1 は WHERE の形で決める。** WHERE が行を残すのは条件が真のとき
だけなので、

- `A AND B` は、どちらか一方が絞っていれば絞っている。
- `A OR B` は、両方が絞っていなければ絞っていない。
  `oi.status = 'Complete' OR oi.status = 'Shipped'` は通らない。
- `NOT` の下は、絞っていないものとして読む。
- 絞っている原子は `oi.status = 'Complete'`・`'Complete' = oi.status`・
  `oi.status IN ('Complete')` の三つである。`orders` を結んでいないときに
  限り、`oi.` の無い `status` も明細の状態として読む。

**規則 2 は JOIN の辺で決める。** 一つの明細に高々一行しか結ばない辺だけを
許す。どれも、子の列が主キーを指す多対一の辺である。

| 子 | 親 |
|---|---|
| `order_items.order_id` | `orders.order_id` |
| `order_items.product_id` | `products.id` |
| `order_items.user_id` | `users.id` |
| `orders.user_id` | `users.id` |
| `products.distribution_center_id` | `distribution_centers.id` |

`inventory_items` と `events` には、明細と一対一になる辺が無い
([inventory_item_id は売れた在庫を指さない](/insights/inventory-item-id.md)、
[セッションと明細のつなぎ方](/insights/sessions-and-order-items.md))。

# 前提

規則がこの形で足りるのは、データについて次のことが成り立つからである。
成り立たなくなったら、この concept を書き直す。

- **子の列は必ず埋まっていて、指す先の親の行がちょうど一つある**
  (Model.lean の `Assumptions`)。だから上の辺は INNER でも LEFT でも
  明細を増やしも落としもせず、WHERE が LEFT JOIN を打ち消しても売上は
  変わらない。`CountOnce` が「どの明細もちょうど一回」と言えるのはこの
  前提の下でだけで、前提の崩れたデータについて証明は何も言わない。
- `orders.status` は、その注文のすべての明細の `status` と常に同じである。
  それでも規則 1 は `orders.status` での絞り込みを認めない。成り立って
  いる性質に頼るより、明細を直接絞るほうが壊れにくいからである。

# この規則が言わないこと

- **この書き下しが売上計上ポリシーと合っているかは、人が決める。** それが
  この concept を verify する意味である。検査器は、この concept に書いた
  とおりに SQL を確かめることしかしない。
- **検査を通った SQL は規則を守っているが、問いに答えているとは限らない。**
  「出荷済みの売上」を訊かれて出荷の条件を落とした SQL も、規則は守って
  いるので通る。
- 検査器が読めない SQL(副問い合わせ、CTE、`CASE` の中の `sale_price`
  など)については、何も言わない。
