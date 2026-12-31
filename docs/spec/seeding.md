# 空のベースを埋める

入れたばかりのベースは空で、エージェントが読めるものが無い。**最初の
数十件を、人が自分で、コネクタ無しで作れる**ようにする(G1)。

## 出発点はスキーマで、出るのは draft である

- **テーブル一つにつき `BigQuery Table` の draft が一つ**できる。列は本文の
  markdown の表(列名・型・モード・説明)に、テーブルの住所は `resource` に
  入る。日付でシャードされたテーブル(`events_20260101`…)は、二つ以上
  そろえば `events_` の一件にまとめ、名前を `events_*` とする。
- **description は空のまま出す。** テーブルが何のためにあるか、値が当てに
  ならない列はどれか、いつロードが遅れるかは、スキーマからは分からない。
  推測した文を frontmatter に入れると、後で読む人がそれを信じてしまう。
  列の説明は、BigQuery の中で誰かが書いた文なので、書かれたまま表の
  Note 列に入れる。
- **dbt のプロジェクトで書かれた説明は、書かれたまま入れる**(下の「dbt の
  manifest」)。誰かが書いた文なので、空にしておく理由が無い。それでも
  draft で、正しいかどうかは裁定で確かめる。
- 空の description は、テーブルに詳しい人の言葉と、実際に数えた事実で
  埋める。デプロイ自身のエージェントがこれを手伝う。目的を聞き、行数・
  鮮度・NULL を本人の身元で数え、次の版を**提案**する。適用するのは質問した
  人である([architecture.md](architecture.md))。

## 二つの入口

### `ochakai seed`(CLI)

- **ウェアハウスに接続しない。** 入力は、運用者が自分で実行した
  `INFORMATION_SCHEMA.COLUMNS` の結果(JSON の配列か、一行一オブジェクト)
  で、出力は OKF バンドルの tar.gz である。書き込みは既存の
  `ochakai import` で行う。同じ形の行を用意できれば、Snowflake でも
  Postgres でも使える。
- 文書とヘルプに載せる BigQuery のクエリは、Web UI が使うものと同じで、
  `COLUMNS` に `COLUMN_FIELD_PATHS` の列の説明を結合する。`COLUMNS` だけでは
  列の説明が落ち、二つの入口で draft の内容が変わってしまう。
- `--prefix` で置き場所を決める(既定 `tables`)。

#### dbt の manifest

- **`dbt parse` などが書く `target/manifest.json` も、同じ `seed` で読む。**
  入力の形で見分けるので、フラグもコマンドも増えない。
  `metadata.dbt_schema_version` に manifest のスキーマが書かれたオブジェクト
  なら manifest とみなす。
- model・seed・snapshot・source が一つずつ `BigQuery Table` の draft に
  なる。**住所はスキーマの一覧から作ったときと同じ**
  (`<prefix>/<dataset>/<table>`)である。同じテーブルを両方から seed
  すると、二つ目は一つ目のリビジョンになり、重複はできない。
  - データセットとテーブル名が同じで、BigQuery のプロジェクトだけが違う
    リレーションがあるときだけ、その二つの住所にプロジェクトが入る。
  - ephemeral の model はテーブルが無いので出さない。lineage はそれを
    飛ばして、その先のテーブルを指す。
  - このプロジェクトが作るテーブルに source も宣言されているときは、一つの
    テーブルとして一つの concept にし、本文に source の名を書く。
  - 住所の最後が `index` か `log`(OKF が生成ファイルに予約している名)に
    なるテーブルと metric は、名前を表示して飛ばす。
- 読むのは manifest のスキーマ v10 以降(dbt 1.6 以降)で、それより古い
  ものは断る。古い manifest では、test に対象のノードが書かれておらず、
  metric も MetricFlow の形ではない。
- 入るものは次のとおり。
  - model の description(最初の段落を frontmatter に、残りを本文に)。
  - YAML に書かれた列とその説明と型(dbt が並べた順)。
  - 列ごとの data test(`accepted_values` は取りうる値、`relationships` は
    参照先まで)と、テーブル全体への test。
  - **何から作られているか**(本文のリンクで)。
- source の住所には、dbt のプロジェクトで宣言された識別子(ウェアハウスでの
  テーブル名)を使う。source 全体の説明は、テーブルの説明にはせず、本文に
  引用する。`resource` は、アダプタが `bigquery` のときだけ書く。
- MetricFlow の metric は、テーブルの置き場所の隣の `metrics`
  (`tables` → `metrics`、`warehouse/tables` → `warehouse/metrics`)に
  `Metric` の draft として出る。
  - measure は、集計と式と、それがあるテーブルへのリンクで書く。
    ratio・derived の入力は、ほかの metric へのリンクで書く。
  - measure や入力に付いた filter と alias も、数の意味を変えるので必ず
    書く。
  - 一覧に出ない定義(累積の窓など)がある metric は、manifest の定義を
    そのまま本文に置く。
  - **SQL は書かない。** コンパイルするのは MetricFlow で、確かめたクエリは
    Attested Computation に書く。
- manifest には各テーブルのプロジェクトが書かれているので、`--project` を
  付けるとエラーにする。
- dbt の YAML は draft の材料としてだけ使う。保存もワイヤも往復も OKF の
  ままである(P3)。

### Web UI の「BigQuery から取り込む」(`#/seed`)

- **ページが本人の身元で読んだスキーマから、同じ draft を作る。** 読み方は
  エージェントの SQL と同じである(同じサインイン、`bigquery.readonly`、
  一回 10 GiB の課金上限。手元の `ochakai ui` では、プロキシが本人として
  実行する)。
- 入力は三つある。
  - 取り込み元: `project.dataset`、または `project.dataset.table`。末尾の
    `*` は、その前の文字で始まる名前に絞る。
  - 課金するプロジェクト: `OCHAKAI_BIGQUERY_PROJECT` があれば出さない。
    初期値は[エージェントの SQL と同じ](webui.md)である。
  - 置き場所。
- 読むのは、`INFORMATION_SCHEMA.COLUMNS` に列の説明を結合したクエリ一本
  だけである。**一覧が 50,000 行を超えたら、一部だけを作ることはせず、
  断る**(途中で切れた一覧は、小さなデータセットと見分けがつかない)。
- **書き込む前に、作られる住所と列の数、まとめたシャードの数を表示する。**
- 書き込みは既存の `PUT` で行い、**既にある住所は上書きしない**
  (`If-None-Match: *`)。上書きしなかった件数は、終わった後に表示する。
- ホームの入口(「⋯」の中)は、書けるデプロイで、BigQuery を読む手段(OAuth クライアント
  か `ochakai ui`)があるときだけ出る。`OCHAKAI_OAUTH_CLIENT_ID` と
  `OCHAKAI_BIGQUERY_PROJECT` は、エージェントを有効にしなくても使える。
- この画面のためにサーバーへ足した機能は無く、REST・MCP・CLI・環境変数の
  数は変わらない。

draft を作る処理は Go(`ochakai seed`)と JS(ページ)の二か所にある。**同じ
ゴールデンファイルで両方を検査し**、二つの入口で draft の内容が変わらない
ようにしている。dbt の manifest を読むのは CLI だけである。manifest は dbt を
実行した手元にあるファイルなので、それを使う人はシェルも使える。

## クエリ履歴

「よく使われている集計は?」のように聞かれたときにだけ、デプロイ自身の
エージェントが**質問した人自身の**クエリ履歴を数え、繰り返し実行されている
集計を、一回 5 件までの draft にする([architecture.md](architecture.md))。
チーム全体の履歴から下書きを作るには、運用者が定期ジョブ
(`examples/bigquery-catalog` の `draft-from-query-history`)を置く。

## やらないこと

- コネクタによる自動収集、定期の取り込み、刈り取り。
- サーバーがウェアハウスに接続すること。
- サーバー側で draft を作るエンドポイント(REST が増え、ほかの形式も読むことに
  なっていく)、Go の処理を WASM にしてページで動かすこと(ページが重くなり、
  CSP を緩めることになる)。二か所の処理のずれは、ゴールデンファイルの検査で
  防ぐ。
- description を推測で埋めること。
- 既にある concept を Web UI から上書きすること(人が書き足した説明が、スキーマで
  消えてしまう)。
- Web UI で BigQuery 以外を読むこと。ほかのウェアハウスでは CLI を使う。
- エージェントに、スキーマからまとめて下書きを作らせること。決まった変換で
  足りる。

## 関連

dbt の manifest は決定 [0168](../decisions/0168-dbt-descriptions-go-in-as-written.md)。
手順は [最初のひと月](../guides/onboarding.md)。
