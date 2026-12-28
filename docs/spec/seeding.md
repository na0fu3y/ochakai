# 空のベースを埋める

入れたばかりのベースは空で、空のベースにエージェントは何も問えない。
**最初の数十件を、人が自分で、コネクタ無しで作れる**ようにすること(G1)。

## 出発点はスキーマで、出るのは draft である

- **テーブル一つにつき `BigQuery Table` の draft が一つ**できる。列は本文の
  markdown の表(列名・型・モード・説明)、`resource` はテーブルの住所。
  日付でシャードされたテーブル(`events_20260101`…)は二つ以上そろえば
  `events_` の一件にまとめ、`events_*` と名乗る。
- **description は空のまま出す。** スキーマは骨格であって、テーブルが何の
  ためにあるか、どの列が嘘をつくか、いつロードが遅れるかを知らない。
  誰も書いていない一文を frontmatter に置けば、その後の全員がそれを信じる。
  列の説明は、BigQuery の中で誰かが書いた文なので、表の Note 列に出所の
  まま入れる。
- **dbt のプロジェクトが書いた説明は、書かれたまま入れる**(下の「dbt の
  manifest」)。空にしておく理由は誰も書いていないことにあり、dbt の
  YAML には誰かが書いている。それでも draft で、確かめるのは裁定である。
- 空の description を埋めるのは、テーブルを知っている人の言葉と、実際に
  数えた事実である。デプロイ自身のエージェントがそれを手伝う — 目的を訊き、
  行数・鮮度・NULL を本人の身元で数え、次の版を**提案**し、問うた人が
  適用する([architecture.md](architecture.md))。

## 二つの入口

### `ochakai seed`(CLI)

- **ウェアハウスに接続しない。** 入力は運用者自身が撃った
  `INFORMATION_SCHEMA.COLUMNS` の答え(JSON の配列か、一行一オブジェクト)
  で、出力は OKF バンドルの tar.gz。書き込むのは既存の `ochakai import`
  である。ウェアハウスに依らないので、同じ行を出せれば Snowflake でも
  Postgres でも使える。
- 文書とヘルプに載せる BigQuery のクエリは、Web UI と同じ一本である —
  `COLUMNS` に `COLUMN_FIELD_PATHS` の列の説明を結ぶ。`COLUMNS` だけでは
  列の説明が落ち、二つの入口が違う draft を作る。
- `--prefix` で置き場所を決める(既定 `tables`)。

#### dbt の manifest

- **`dbt parse` などが書く `target/manifest.json` も同じ `seed` が読む。**
  入力の形で見分ける(`metadata.dbt_schema_version` が manifest のスキーマを
  名指すオブジェクト)ので、フラグもコマンドも増えない。
- model・seed・snapshot・source が一つずつ `BigQuery Table` の draft に
  なり、**住所はスキーマの一覧から作ったときと同じ**
  (`<prefix>/<dataset>/<table>`)である。同じテーブルを両方から seed
  すれば、二つ目は一つ目のリビジョンになり、隣に重複はできない。
  データセットとテーブル名が同じで、BigQuery のプロジェクトだけが違う
  リレーションがあるときだけ、その二つの住所にプロジェクトが入る。
  ephemeral の model はテーブルを持たないので出さず、lineage はそれを
  通り抜けて、その先のテーブルを指す。このプロジェクトが作るテーブルに
  source も宣言されているときは、一つのテーブルとして一つの concept に
  し、本文に source の名を書く。住所の最後が `index` か `log`
  (OKF が生成ファイルに予約している名)になるテーブルと metric は、名を
  挙げて飛ばす。
- 読むのは manifest のスキーマ v10 以降(dbt 1.6 以降)で、それより古い
  ものは断る。test が対象のノードを名指さず、metric が MetricFlow の形で
  ないからである。
- 入るもの: model の description(最初の段落を frontmatter に、残りを
  本文に)、YAML が記述した列とその説明と型(dbt が並べた順)、列ごとの
  data test(`accepted_values` は取りうる値、`relationships` は参照先
  まで)、テーブル全体への test、そして**何から作られているか**を本文の
  リンクで。source は自分のプロジェクトの識別子で住所を持ち、source
  全体の説明は表の説明にせず本文に引く。`resource` はアダプタが
  `bigquery` のときだけ書く。
- MetricFlow の metric は、テーブルの置き場所の隣の `metrics`
  (`tables` → `metrics`、`warehouse/tables` → `warehouse/metrics`)に
  `Metric` の draft として出る。measure は集計と式と、それを持つ
  テーブルへのリンクで、ratio・derived の入力は他の metric へのリンク
  で書く。measure や入力に付いた filter と alias も、数の意味を変えるので
  必ず書く。一覧に出ない定義(累積の窓など)を持つ metric は、manifest の
  定義をそのまま本文に置く。**SQL は書かない** — コンパイルするのは
  MetricFlow で、確かめたクエリは Attested Computation に書く。
- manifest は各テーブルのプロジェクトを持つので、`--project` は受け取らず
  断る。
- dbt の YAML は draft の材料であって、第二の形式ではない — 保存も
  ワイヤも往復も OKF のままである(P3)。

### Web UI の「BigQuery から取り込む」(`#/seed`)

- **同じ投影を、ページが本人の身元で読んだスキーマから作る。** 読み方は
  エージェントの SQL と同じ(同じサインイン、`bigquery.readonly`、一回
  10 GiB の課金上限。手元の `ochakai ui` ではプロキシが本人として走らせる)。
- 入力は三つ: 取り込み元(`project.dataset`、または `project.dataset.table`
  で末尾の `*` は名前の先頭で絞る)、課金するプロジェクト
  (`OCHAKAI_BIGQUERY_PROJECT` があれば出さない)、置き場所。
- 読むのは `INFORMATION_SCHEMA.COLUMNS` に列の説明を結んだ一本だけで、
  **一覧が 50,000 行を超えたら、一部を作らずに断る**(途中で切れた一覧は
  小さなデータセットと見分けがつかない)。
- **書く前に、作られる住所・列の数・まとめたシャードの数を見せる。**
- 書くのは既存の `PUT` で、**既にある住所は上書きしない**
  (`If-None-Match: *`)。触れなかった件数は、終わったあとに言う。
- ホームの入口は、書けるデプロイで、BigQuery を読む手段(OAuth クライアント
  か `ochakai ui`)があるときだけ出る。`OCHAKAI_OAUTH_CLIENT_ID` と
  `OCHAKAI_BIGQUERY_PROJECT` はエージェント無しでも効く。
- **サーバーは何も新しく提供しない** — REST・MCP・CLI・環境変数のどの数も
  動かない。

**投影は Go(`ochakai seed`)と JS(ページ)の二か所にあり、一つの
ゴールデンファイルが両方を縛る。** 二つの入口が違う draft を作ることは
ない。dbt の manifest を読むのは CLI だけである。manifest は dbt を
走らせた手元のファイルで、それを持つ人はシェルも持っている。

## クエリ履歴

「よく使われている集計は?」と問われたときにだけ、デプロイ自身の
エージェントが**問うた人自身の**クエリ履歴を数え、繰り返し走っている集計を
一回 5 件までの draft にする([architecture.md](architecture.md))。チーム
全体の履歴から下書きを作るのは、運用者が置く定期ジョブ
(`examples/bigquery-catalog` の `draft-from-query-history`)の仕事である。

## やらないこと

- コネクタによる自動収集、定期の取り込み、刈り取り。
- サーバーがウェアハウスに接続すること。
- サーバー側の投影エンドポイント(REST が増え、他の形式を読む入口になる)、
  Go の投影を WASM にしてページで走らせること(ページが重くなり、CSP を
  緩めることになる)。投影が二か所にあるずれはゴールデンファイルが止める。
- description を推測で埋めること。
- 既にある concept を Web UI から上書きすること(人が書き足した説明を
  スキーマで消す)。
- Web UI で BigQuery 以外を読むこと。ほかのウェアハウスは CLI が受ける。
- エージェントにスキーマからの一括の下書きをさせること。決まった変換で
  足りる。

## 関連

dbt の manifest は決定 [0168](../decisions/0168-dbt-descriptions-go-in-as-written.md)。
手順は [最初のひと月](../guides/onboarding.md)。
