# サンプル

- **[demo/](demo)** — 37 concept のナレッジベース丸ごと。コマンド一つで
  import できる。下で説明する。
- **[bigquery-catalog/](bigquery-catalog)** — 空のベースを BigQuery から
  埋める二つのジョブ。一つはテーブルのメタデータを毎日投影するもの、もう
  一つはジョブ履歴から golden query の draft を起こすものである(何が既に
  訊かれているかは、ウェアハウス側に記録が残っている)。どちらも Attested
  Computation として、その Python を隣に置いて出荷している。コネクタに
  よる取り込みをサーバーの外に留めると、こういう形になる。
- **[claude-code/](claude-code)** — 想起と書き戻しのループを、Claude Code
  の指示とフックにしたもの。ループの人の手が追いつかない側 — 答えられ
  なかった問いの棚卸し — を回す skill も同梱している。
- **[demo-eval/](demo-eval)** — 同じ問いを、BigQuery だけを持つ Claude
  Code と、demo を MCP で引ける Claude Code に訊き、答えを採点する。下の
  「整備でどれだけ変わるか」がその結果である。
- **[sql-guard/](sql-guard)** — エージェントがその場で書いた売上の SQL を、
  走らせる前に規則に照らして止めるための三枚と検査器。下で説明する。
- **[golden-query.md](golden-query.md)** — concept 一つだけ。
  `ochakai put -f` 用。

## demo/: import できるナレッジベース

Google の公開データセット
[`bigquery-public-data.thelook_ecommerce`](https://console.cloud.google.com/marketplace/product/bigquery-public-data/thelook-ecommerce)
(Looker が生成する架空の衣料品店)についての 37 concept を、
[OKF](https://github.com/open-knowledge-format/open-knowledge-format)
v0.2 バンドルとして書いたものである。実在のデータセットなので、
**`# Computation` フェンスの SQL はどれも実際に走る**。

### 一つの問いに答えられるように作ってある

このバンドルは、データエージェントがよく訊かれる一つの問いに、最後まで
答えられるように組んである。**「売上が落ちた。なぜか、何をすればいいか」**
である。そしてこのデータでの正しい答えは、たいてい**「揺れの範囲で、
理由は無い。何もしなくてよい」**になる。

1. [売上](demo/metrics/revenue.md)は `受注点数 × 完了率 × 明細単価` に
   分解してあり、三つはそれぞれ Metric になっている。
2. [月次売上の要因分解](demo/computations/revenue-drivers.md)が、どの要因が
   何ポイント動かしたかと、その動きがふだんの揺れの何倍か(`z_`)を
   一度に出す。
3. [売上が落ちるときの要因](demo/insights/why-revenue-falls.md)に、43 か月を
   日を変えた二つのスナップショットで分解して分かったことがある。売上が
   前月を割った月のうち、揺れの幅を超えて落ちたのは 2 月だけだった。揺れを超えた要因があったときに次に
   走らせる計算、取れる行動、行き止まるデータも表にしてある。「取れる
   行動」の列がほとんど空であることも、そのまま書いてある。
4. 行き止まりは[不足しているデータ](demo/insights/missing-data.md)に集め、
   「何があれば答えられたか」まで書いてある。因果を言うのに要る介入の
   記録も、その一行である。
5. 手順は[メトリクスが沈んだときの調べ方](demo/skills/diagnose-a-metric.md)
   にある。エージェントが書き戻した診断の見本が二つ、receipt 付きの draft
   として入っている。人が verify するまで、それは信用されない。
   - [2024 年 5 月の売上減](demo/insights/cases/2024-05-revenue-dip.md):
     −13% でも揺れの範囲で、理由を探さずに止まった例。
   - [2026 年 3 月、受注が伸びて売上が伸びなかった件](demo/insights/cases/2026-03-flat-revenue.md):
     揺れを超えていたのは 2 月のほうで、3 月は戻っただけだった例。

### 整備でどれだけ変わるか

[demo-eval/](demo-eval) は 9 つの問いを 2 回ずつ、二つの条件で Claude Code
(Sonnet 5)に訊く。どちらも同じ指示と同じ BigQuery を持ち、違いは片方が
この 37 枚を ochakai の MCP で引けることだけである。採点は別の Claude
呼び出しが問いごとの採点基準で行い、数値の正解は実行時に BigQuery で出す。
月を名指しする二問は、その日のスナップショットから
[月次売上の要因分解](demo/computations/revenue-drivers.md)で月を選ぶ。
2026-09-27 の結果:

| 問い | BigQuery だけ | + このバンドル |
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

外した答えは、どれもウェアハウスを正しく読んだうえで外している。
BigQuery だけのエージェントは売上を全状態の合計で出し(実際の 3.8 倍)、
返品率の分母を全明細にし(10.5% と答え、定義どおりなら 28.8%)、揺れの
範囲の減少に「キャンセルの増加」「Organic 流入の減少」という原因を付け、
2 月の外れの反動を「新規顧客獲得の加速」と読んだ。スキーマには、どれが
正しいかを決める材料が無い。決めていたのは、この 37 枚のうち数枚の文章
である。データを見れば分かること(値引きが無い、状態が進まない、在庫の
日数)は、どちらも正しく答えた。

代わりに払っているものもある。バンドルを引くほうは 1 問あたりのツール
呼び出しが 2 倍(5.5 → 11.4 ターン)、費用が 2 倍($0.20 → $0.42)で、
時間は 54 秒から 63 秒になった。

数字の読み方には限りがある。問いを書いたのはバンドルを書いた側で、
バンドルが答えを持っている問いを選んでいる。回数は 2 回、モデルは一つ、
採点者も Claude である。言えるのは「整備した数枚が、書いてある種類の問い
の答えを変えた」までで、一般のデータエージェントの正答率ではない。
回答と採点理由は [results/](demo-eval/results) に全部残してある。自分の
ベースで同じことをするなら、`questions.json` を自分の店の問いに差し替える。

### OKF のサンプルと同じ形

置き場所と型は OKF のサンプルのバンドルに合わせた。`datasets/` に
`BigQuery Dataset`、`tables/` に `# Schema`・`# Joins`・`# Metrics` を持つ
`BigQuery Table`、`computations/` に `Attested Computation` を置く。独自の
型は作っていない。

Palantir Foundry がオントロジーと呼ぶもののうち、object type にあたる型は
OKF に無く、テーブルの concept がその役をしている。link type は専用の
concept にせず、テーブルの `# Joins` 節のリンクと、自明でない結合に
ついての Insight([inventory_item_id は売れた在庫を指さない](demo/insights/inventory-item-id.md)
など)で持つ。関係の意味は、結び方より「結ぶとこう読める」のほうに
あるからである。対応表は `glossary/ontology` にあり、demo.ochak.ai で
`オントロジー` を検索すると出てくる。

全部そろえてから始める必要は無い。最初の五枚(データセット、テーブル、
指標、その計算、その読み方)から育てる順番は
[このベースでの concept の書き方](demo/skills/write-a-concept.md)にある。

動いているサーバーに読み込ませる:

```sh
OCHAKAI_URL=http://localhost:8080 ochakai import examples/demo
```

そのあと `ochakai search "なぜ売上が落ちているのか"`、
`ochakai get insights/why-revenue-falls`、
`ochakai list --links-to metrics/completion-rate`、
`ochakai list stale_after` を試すとよい。concept は普通の markdown リンク
で互いを指しているので、グラフは何も宣言しなくても既にそこにある。

**わざと均質にしていない。** 5 つの concept は draft なので(エージェントが
書いた診断の二つもそれに含まれる)レビューキューは空にならず、1 つの Attested Computation は deprecated(FY2025 のレポート
が乗っていた受注ベースの合計)で、1 つの draft は `stale_after` を既に過ぎ
ているので stale フィードにも住人がいる。一ヶ月使った本物のナレッジベース
は、だいたいこう見える。

**書かれているのは日本語である。** ochak.ai のデモは日本語でやると決めた
からで、[demo.ochak.ai](https://demo.ochak.ai) が見せているのもこのバンドル
である。日本語なのは人が読む側、つまり題・説明・本文・`question`・呼び名
(`売上` / `受注額` / `GMV` の区別)と注文状態の和名までで、ウェアハウス
から来る名前(`sale_price`、`status = 'Complete'`、`traffic_source` の値、
`# Computation` フェンスの SQL)は英語のままである。列は英語で、判断は
日本語で下る。日本語話者のチームのナレッジベースは実際にこうなるので、
デモもそうしてある。上の `ochakai search "なぜ売上が落ちているのか"` が
答えを返すのはこのためで、`売上` のような二文字語が索引で引けることが何を
意味するかも、ここで実際に見える(設計ドキュメント
[0147](../docs/design/0147-search-and-the-default-a-base-was-made-with.md))。

このファイルが `demo/` の中に無いのは意図的である。OKF 適合はバンドル内の
予約名でない*すべて*の `.md` が `type` を持つ frontmatter を運ぶことを求めて
おり(SPEC §11)、免除されるのは `index.md` と `log.md` だけである。バンドル
の中に README があるとその規則を破り、`ochakai import` が毎回ファイルを一つ
スキップすることになる。`demo/` 以下のすべての `.md` は concept 文書なので、
import は 37 concept を報告し、何もスキップしない。

### データは実在し、チームは架空である

SQL と、テーブル・列・enum についての記述は、実在する公開データセットに
対するものである。走らせて確かめられるし、確かめるべきものとして書いてある
(バンドル自身の方針として、動く数字は concept に書かず、承認された計算が
receipt 付きで出す)。このデータセットは履歴ごと毎日作り直されるので、
ある月が前月を割ったかどうかも日によって変わる。変わらないのは構造の
ほうで、個々の月についての数字は、診断の見本のように receipt と一緒に
しか書いていない。

一方で判断の側はすべて作り物である。`example.co.jp` も、登場する二人も、
売上計上ポリシーも、アクションの閾値も、誰の業務でもない。これは教材で
あり、concept の*形*を読んで真似するためのものである。この判断を自分の店
に持ち込むためのものではない。エージェントが実際に使うナレッジベースに
これを import すると、自分の店ではない店の決めごとを教え込むことになる。

## sql-guard/: 書いた SQL を走らせる前に止める

検証済みの計算で答えられない問いに、エージェントは SQL をその場で書く。
その SQL はエラーなく走り、そして規則を破ることがある — 全状態の明細を
合計する、`'complete'` と小文字で絞って 0 を返す、`inventory_items` を
結んで明細を何倍にも数える。このディレクトリは、それを BigQuery に送る
前に止める形を、demo の売上について三枚の concept と一つの検査器で示す。

- [売上クエリが守る規則](sql-guard/policies/revenue-sql-rules.md)
  (Policy)— 規則を人の言葉と、機械が読む形の両方で書く。この書き下しが
  売上計上ポリシーと合っているかを決めるのは人で、それがこの concept を
  verify する意味である。
- [売上クエリの検査](sql-guard/computations/check-revenue-sql.md)
  (Attested Computation)— 規則を SQL の文面だけで確かめる。判定は Lean 4
  で書いた検査器が下し、**検査器が通した SQL はどんなデータベースでも
  二つの規則を守る**ことを証明してある。SQL を構文木に読むのは標準
  ライブラリだけの Python で、ここは証明ではなく試験で確かめている。
  `ok`・`violation`・`unsupported` を終了コード 0・1・3 で返し、読めない
  SQL は通さない。データには触れない。
- [書いた売上の SQL を走らせる前に検査する](sql-guard/skills/guard-revenue-sql.md)
  (Skill)— 止められたら理由を読んで書き直し、判定が正しかったかを
  `report_outcome` で返す手順。

demo の隣に読み込む。リンクは demo の concept を指している。

```sh
ochakai import examples/demo
ochakai import examples/sql-guard
```

検査器は ochakai の中では走らない。走らせるのはエージェントの側で、
ochakai が持つのは規則と、それを確かめる計算と、手順である。検査を
通っても concept の信用は上がらない — `ok` が言うのは「規則を守っている」
までで、問いに答えているかは言わない。証明があっても、規則の命題が
売上計上ポリシーの言っていることかどうかは証明できない。それを決めるのが
Policy への人の verify で、ochakai の信用が上がるのもそこだけである。
