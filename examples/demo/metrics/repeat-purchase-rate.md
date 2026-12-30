---
type: Metric
title: リピート購入率
description: その月に買った客のうち、その前の 365 日にも買っていた客の割合
tags: [sales, retention, customers]
generated: { by: analysis_agent/claude-fable-5, at: 2026-08-04T07:05:00Z }
status: draft
grain: customer-month
unit: ratio
---

その月に[完了した注文](/glossary/completed-order.md)を持つ客のうち、
その前の 365 日にも完了した注文を持っていた客の割合である。
[売上](/metrics/revenue.md)の伸びが新規獲得によるものか再購入による
ものかを切り分ける途中で、エージェントが下書きした。

**分母は客であって注文ではない。** 月に4回買った客は1として数える。
なお[users](/tables/users.md)の `created_at` は会員登録であって
初回購入ではないので、分母を users から作ってはいけない。登録だけして
買っていない客が混ざる。

この指標には、まだ検証済みの計算が無い。

## 決めてほしいこと

次の二つが決まるまで、この数字をレポートに書かないでください。

- **遡る期間は 365 日でよいですか。**
  無限に遡ると、データが古くなるほど率が上がり続けます。365 日で切れば、
  年をまたいだ比較ができます。その代わり、率はかなり下がります。
- **「買った」は、`Complete` の注文だけでよいですか。**
  このデータでは受注の 4 分の 3 が `Complete` にならないので
  ([完了率](/metrics/completion-rate.md))、`Cancelled` 以外をすべて数えると、
  率は大きく変わります。
