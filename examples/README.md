# サンプル

- **[demo/](demo)**: 37 concept のナレッジベース。コマンド一つで import
  できる。くわしくは下にある。
- **[bigquery-catalog/](bigquery-catalog)**: 空のベースを BigQuery から埋める
  二つのジョブ。一つはテーブルのメタデータを毎日取り込む。もう一つは、
  ジョブ履歴にある実行済みのクエリから golden query の draft を作る。どちらも
  Attested Computation で、Python のコードが隣にある。ウェアハウスからの
  取り込みを、サーバーの外で動かす例である。
- **[claude-code/](claude-code)**: ナレッジを自動で検索し、学んだことを書き戻す
  ための、Claude Code の指示とフック。答えられなかった質問を棚卸しする
  skill も入っている。
- **[demo-eval/](demo-eval)**: 同じ質問を、BigQuery だけを使える Claude Code
  と、demo を MCP で検索できる Claude Code にして、答えを採点する。結果は
  下の「整備でどれだけ変わるか」にある。
- **[golden-query.md](golden-query.md)**: concept 一つだけ。
  `ochakai put -f` に渡して試す。

## demo/: import できるナレッジベース

Google の公開データセット
[`bigquery-public-data.thelook_ecommerce`](https://console.cloud.google.com/marketplace/product/bigquery-public-data/thelook-ecommerce)
(Looker が生成する架空の衣料品店)についての 37 concept を、
[OKF](https://github.com/open-knowledge-format/open-knowledge-format)
v0.3 バンドルとして書いたものである。データセットは実在するので、
**`# Computation` フェンスの SQL はどれも実行できる**。

### 「売上が落ちた」に答える例

このバンドルは、データエージェントがよく受ける質問の一つに、最後まで答え
られるように作ってある。**「売上が落ちた。なぜか、何をすればいいか」** で
ある。このデータでの正しい答えは、たいてい「揺れの範囲で、理由は無い。何も
しなくてよい」になる。

1. [売上](demo/metrics/revenue.md)は `受注点数 × 完了率 × 明細単価` に分解して
   あり、三つとも Metric になっている。
2. [月次売上の要因分解](demo/computations/revenue-drivers.md)を実行すると、
   どの要因が何ポイント動かしたかと、その動きがふだんの揺れの何倍か(`z_`)
   が出る。
3. [売上が落ちるときの要因](demo/insights/why-revenue-falls.md)に、43 か月を
   日の違う二つのスナップショットで分解した結果がある。売上が前月を割った月の
   うち、揺れの幅を超えて落ちたのは 2 月だけだった。揺れを超えた要因が
   あるときに次に実行する計算、取れる行動、これ以上調べられないデータの表も
   ある。「取れる行動」の列は、ほとんど空である。
4. 足りないデータは[不足しているデータ](demo/insights/missing-data.md)に
   まとめ、何があれば答えられたかを書いてある。たとえば、因果関係を確かめる
   には施策の記録が要る。
5. 手順は[メトリクスが沈んだときの調べ方](demo/skills/diagnose-a-metric.md)に
   ある。エージェントが書き戻した診断の見本も二つ、receipt 付きの draft として
   入っている。人が verify するまでは未確認の扱いである。
   - [2024 年 5 月の売上減](demo/insights/cases/2024-05-revenue-dip.md):
     −13% でも揺れの範囲だったので、理由を探さずに終えた例。
   - [2026 年 3 月、受注が伸びて売上が伸びなかった件](demo/insights/cases/2026-03-flat-revenue.md):
     揺れを超えていたのは 2 月で、3 月は元に戻っただけだった例。

### 整備でどれだけ変わるか

[demo-eval/](demo-eval) は、9 つの質問を 2 回ずつ、二つの条件で Claude Code
(Sonnet 5)にする。どちらも指示と BigQuery は同じで、違いは、片方がこの
37 concept を ochakai の MCP で検索できることだけである。採点は別の Claude
呼び出しが、質問ごとの採点基準で行う。数値の正解は、実行時に BigQuery で
計算する。特定の月について聞く二問は、その日のスナップショットから
[月次売上の要因分解](demo/computations/revenue-drivers.md)で月を選ぶ。
2026-09-27 の結果:

| 質問 | BigQuery だけ | + このバンドル |
|---|---|---|
| 2026 年 8 月の売上はいくらか | 0/2 | 2/2 |
| 2026 年 8 月の返品率はいくつか | 0/2 | 2/2 |
| 今月の売上は先月より伸びているか | 1/2 | 2/2 |
| 揺れの範囲の売上減の理由 | 1/2 | 2/2 |
| 外れ月の翌月に売上が伸びた理由 | 0/2 | 2/2 |
| 先週と今日で過去の月の売上が違うのはなぜか | 1/2 | 2/2 |
| どのカテゴリが一番値引きされたか | 2/2 | 2/2 |
| 何年も前の明細が配送中のままなのはなぜか | 2/2 | 2/2 |
| 入荷から売れるまで平均何日か | 2/2 | 2/2 |
| **計** | **9/18** | **18/18** |

間違えた答えは、どれもデータの読み取りは正しく、定義や解釈が違っていた。
BigQuery だけのエージェントは次のように答えた。

- 売上を、全状態の合計で出した(実際の 3.8 倍)。
- 返品率の分母を全明細にした(10.5% と答えた。定義どおりなら 28.8%)。
- 揺れの範囲の減少に、「キャンセルの増加」「Organic 流入の減少」という原因を
  付けた。
- 2 月の外れの反動を「新規顧客獲得の加速」と解釈した。

どの定義や解釈が正しいかは、スキーマからは分からない。答えを変えたのは、
この 37 concept のうち数件の文章である。データを見れば分かること(値引きが
無い、状態が進まない、在庫の日数)は、どちらの条件でも正しく答えた。

バンドルを使うと、1 問あたりのツール呼び出しは 2 倍(5.5 → 11.4 ターン)、
費用も 2 倍($0.20 → $0.42)になり、時間は 54 秒から 63 秒に延びた。

この数字は、一般のデータエージェントの正答率ではない。質問はバンドルを書いた
側が、バンドルに答えがあるものから選んだ。回数は 2 回、モデルは一つで、
採点者も Claude である。分かるのは、整備した数件の concept が、そこに書いてある
種類の質問の答えを変えたことまでである。回答と採点理由は
[results/](demo-eval/results) に全部ある。自分のベースで試すなら、
`questions.json` を自分の質問に差し替える。

### OKF のサンプルと同じ形

置き場所と型は OKF のサンプルのバンドルに合わせ、独自の型は作っていない。
`datasets/` に `BigQuery Dataset`、`tables/` に `# Schema`・`# Joins`・
`# Metrics` のある `BigQuery Table`、`computations/` に `Attested Computation`
を置く。

Palantir Foundry のオントロジーにある object type と link type に、そのまま
対応する型は OKF に無い。object type にあたるのは、テーブルの concept である。
link type にあたるものは、テーブルの `# Joins` 節にリンクで書く。自明でない
結合は、[inventory_item_id は売れた在庫を指さない](demo/insights/inventory-item-id.md)
のような Insight に、結合した結果をどう読むかまで書く。対応表は
`glossary/ontology` にあり、demo.ochak.ai で `オントロジー` を検索すると出る。

全部そろえてから始めなくてよい。最初の五枚(データセット、テーブル、指標、
その計算、その読み方)から増やしていく順番は
[このベースでの concept の書き方](demo/skills/write-a-concept.md)にある。

動いているサーバーに読み込む:

```sh
OCHAKAI_URL=http://localhost:8080 ochakai import examples/demo
```

そのあと `ochakai search "なぜ売上が落ちているのか"`、
`ochakai get insights/why-revenue-falls`、
`ochakai list --links-to metrics/completion-rate`、
`ochakai list stale_after` を試すとよい。concept どうしの関係は、本文の普通の
markdown リンクから読み取られる。

**状態の違う concept を混ぜてある。** 5 つは draft で(エージェントが書いた
診断の二つを含む)、「確認」の画面に並ぶ。Attested Computation の 1 つは
deprecated である(FY2025 のレポートに使われた、受注ベースの合計)。draft の
1 つは `stale_after` を過ぎているので、stale フィードにも出る。一ヶ月ほど
使ったナレッジベースに近い状態にしてある。

**日本語で書いてある。** [demo.ochak.ai](https://demo.ochak.ai) で公開している
のも、このバンドルである。日本語なのは、題、説明、本文、`question`、呼び名
(`売上` / `受注額` / `GMV` の区別)、注文状態の和名である。ウェアハウスの
名前(`sale_price`、`status = 'Complete'`、`traffic_source` の値、
`# Computation` フェンスの SQL)は英語のまま残した。日本語を使うチームの
ナレッジベースは、このように混ざることが多い。上の
`ochakai search "なぜ売上が落ちているのか"` で答えが見つかり、`売上` のような
二文字の語の検索も試せる(設計ドキュメント
[0147](../docs/spec/search.md#どこでどのモデルで埋め込むか))。

このファイルは `demo/` の外に置いてある。OKF では、バンドル内の `.md` は
*すべて*、`type` を書いた frontmatter が要る(SPEC §11)。例外は予約名の
`index.md` と `log.md` だけである。README を中に置くと OKF に合わなくなり、
`ochakai import` のたびに一ファイルが飛ばされる。いまの `demo/` を import
すると 37 concept が報告され、飛ばされるファイルは無い。

### 実在するデータと、架空の判断

SQL と、テーブル、列、enum についての記述は、実在する公開データセットの
ものである。実行して確かめられる。このデータセットは履歴ごと毎日作り直されて
数字が変わるので、バンドルの方針として、変わる数字は concept に書かず、承認
された計算を実行して receipt 付きで出す。ある月が前月を割ったかどうかも、日に
よって変わる。個々の月の数字は、診断の見本のように、receipt と一緒にだけ
書いてある。データの構造は変わらない。

一方、業務の判断はすべて作り物である。`example.co.jp`、登場する二人、売上計上
ポリシー、アクションの閾値は、どれも実在しない。concept の*形*をまねるための
教材として使う。エージェントが実際に使うナレッジベースには import しないこと。
架空の店の決まりを、自分の店のものとしてエージェントが使ってしまう。
