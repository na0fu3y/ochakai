# BigQuery カタログの同期

BigQuery のテーブルメタデータを ochakai に毎日取り込むジョブ。テーブルは
`BigQuery Table` concept に、データセットごとの一覧は `BigQuery Dataset`
concept になる。`shop.orders` について質問されたエージェントは、カラム、必須の
パーティションフィルタ、人があとから書き足したことを、ここで見つけられる。

人が verify した項目も、テーブルの変更に合わせて更新する。テーブルの形
(カラム、型、パーティション、ビュー、説明)が変わると、項目を書き直す。
それまでの検証は失効し、項目は `unverified` になって確認を待つ。人が項目の
**本文を編集する**と、その項目は以後更新しない。

確認を待つ項目は、人が確かめるか、同じファイルを `--confirm` で実行する
**確認ジョブ**が確かめる。確認ジョブは同期とは別の identity で動かす。確かめる
のは、BigQuery と形が合う公開済みの項目だけで、`machine-confirmed` と記録
される。人の確認としては記録されない(決定
[0160](../../docs/decisions/0160-ruling-is-a-tier-and-a-delegation.md))。

**これは例で、ochakai の機能ではない。** サーバーにはコネクタが無い。サーバーの
中で取り込むには、ウェアハウスの資格情報をサーバーに持たせる必要があるので、
作っていない(README の *What it refuses*、設計ドキュメント
[0142](../../docs/spec/architecture.md#データエージェント))。
このジョブはサーバーの外で、あなたのサービスアカウントで動く。CLI と同じ
REST API を呼ぶ、普通のクライアントである。

## その前に: 初日の一回なら `ochakai seed`

このページのジョブは、receipt と attester、差分の確認を備えた**毎日の同期**で
ある。空のベースに一回だけテーブルを入れて試すなら、Python も receipt も
要らない。自分で実行したクエリの結果を `ochakai seed` に渡すと、draft の OKF
バンドルが出力される([0085](../../docs/spec/seeding.md))。

```sh
bq query --max_rows=100000 --format=json --nouse_legacy_sql \
  'SELECT c.table_schema, c.table_name, c.column_name, c.data_type, c.is_nullable, f.description
     FROM `proj.dataset.INFORMATION_SCHEMA.COLUMNS` c
     LEFT JOIN `proj.dataset.INFORMATION_SCHEMA.COLUMN_FIELD_PATHS` f
       ON f.table_name = c.table_name AND f.column_name = c.column_name AND f.field_path = c.column_name
    ORDER BY c.table_name, c.ordinal_position' \
  | ochakai seed --project proj - | ochakai import -
```

`--max_rows` は必ず付ける。`bq query` は既定で先頭 100 行しか出力せず、
打ち切ったことも表示しない。カラムが 100 本を超えるデータセットでは、一部の
テーブルだけが入ることになる。`seed` が表示する「seeded N tables」の数を、
自分のテーブル数と比べること。

`seed` もウェアハウスには接続しない。クエリを実行するのはあなたの `bq` で、
ochakai が受け取るのはその出力だけである。draft の中身を書き始め、毎日同期
したくなったら、この先を読む。

## バンドルの中身と import

`bundle/` は、5 つの concept と、そこから参照する 3 つの `.py` ファイルの
OKF バンドルである。import すると、ジョブの説明もコードもナレッジベースに
入る。

```sh
ochakai import examples/bigquery-catalog/bundle
```

`OCHAKAI_GCS_BUCKET` を設定していないデプロイでも、ファイルは入る。その場合、
中身は PostgreSQL に置かれる([0156](../../docs/decisions/0156-files-live-in-postgres-without-a-bucket.md))。

| Concept | 型 | |
|---|---|---|
| [`skills/build-the-first-catalog`](bundle/skills/build-the-first-catalog.md) | Skill | **ここから**。初日の手順: 範囲を小さく決め、置き場所を決め、テーブルを取り込み、一つ verify し、それから computation を付ける |
| [`jobs/sync-bigquery-catalog`](bundle/jobs/sync-bigquery-catalog.md) | Attested Computation | `runtime: python`、パラメータ、receipt、取り込みの規則 |
| [`jobs/confirm-bigquery-catalog`](bundle/jobs/confirm-bigquery-catalog.md) | Attested Computation | 同じファイルの `--confirm`。同期で検証が失効した項目のうち、BigQuery と形が合うものを**別の identity で** `machine-confirmed` として確かめ直す |
| [`jobs/draft-from-query-history`](bundle/jobs/draft-from-query-history.md) | Attested Computation | 何度も実行されているクエリを golden query の draft にする。空のベースを始めるときに使う |
| [`skills/run-a-python-job`](bundle/skills/run-a-python-job.md) | Skill | `executor` の参照先: 実行に使う identity、IAM ロール、receipt のフィールド |

ジョブのコードは
[`sync-bigquery-catalog.py`](bundle/jobs/sync-bigquery-catalog/sync-bigquery-catalog.py)
である。`# Computation` フェンスに書くには長いので、concept の `computation`
キーでファイルを指定している
([OKF SPEC](https://github.com/open-knowledge-format/open-knowledge-format/blob/main/SPEC.md)
§10.2)。`ochakai get jobs/sync-bigquery-catalog --download .` で、concept と
コードを一緒に取得できる。ファイルは、文書の隣にある concept と同じ名前の
ディレクトリに置く。`ochakai export` もここに書き出し、Web UI のファイルタブが
示す置き場所もここである(設計ドキュメント
[0075](../../docs/spec/okf.md#バンドルとオブジェクト))。

[`catalog-sync.py`](bundle/attesters/catalog-sync.py) は、`attester.resource` で
指定した、実行結果が有効かどうかを判定するコードである。次のことを確かめる。

- 決めた範囲で実行したか。項目の id は範囲から作るので、prefix を間違えると、
  気づかないうちに二つ目のカタログができる。
- 件数の合計が合うか。
- 更新した項目が一つはあるか。すべて対象外なら、同期が止まっているのと
  変わらない。
- 前回からカタログが大きく減っていないか。

入力は receipt と authorized な値だけで、ネットワークも LLM も使わず、
ナレッジベースも読まない。OKF リファレンスバンドルの
`attesters/sql_equality.py` にならったもので、そちらは SQL の実行について、
初めの二つを確かめる。

この形にすると、カタログの更新を頼まれたエージェントは、どのファイルをどの
パラメータで実行するかを concept から知る。SPEC §10.3 により、エージェントが
computation を自分で書いてはならない。

5 つの concept は、すべて **draft** として import される。自分のプロジェクトでジョブを
実行し、receipt に問題が無いことを確かめてから verify する。IAM ロールの記述も、
そのときに実際に付与したものへ直しておく。

## よく使われるクエリを draft にする: `draft-from-query-history`

テーブルを入れただけのベースでは、カラム名は分かっても、よく聞かれる質問は
分からない。その記録は、ウェアハウスのジョブ履歴にある。

使い方は `seed` と同じである。自分の identity でクエリを実行し、結果をパイプで
渡す。

```sh
bq query --max_rows=100000 --format=json --nouse_legacy_sql \
  'SELECT query, user_email, creation_time, referenced_tables
     FROM `region-us`.INFORMATION_SCHEMA.JOBS
    WHERE creation_time >= TIMESTAMP_SUB(CURRENT_TIMESTAMP(), INTERVAL 90 DAY)
      AND job_type = "QUERY" AND state = "DONE" AND error_result IS NULL' |
  python3 bundle/jobs/draft-from-query-history/draft-from-query-history.py |
  ochakai import -
```

ここでも `--max_rows` が要る。既定の 100 行では、90 日分のつもりが直近の
100 ジョブだけになり、「5 回以上」の条件を満たすクエリがほとんど無くなる。
`jobs_read` の数を確かめること。

リテラル、コメント、空白だけが違う実行は**一つにまとめ**、5 回以上実行された
ものを draft にする。LLM は使わないので、そのクエリがどんな質問に答えるかは
書けない。各 draft の見出しは空になっているので、自分で書くか、**自分の**
エージェントに書かせる。

`seed` でテーブルを、このジョブでよく使われるクエリを入れたら、
[レビューキュー](../../docs/loop.md)で人が検証するか削除する。どちらも draft で
入る。**何度も実行されているクエリは、よく使われてはいるが、正しいとは限らない。**

## 書き込まずに試す(`--dry-run`)

```sh
pip install google-cloud-bigquery google-auth requests

python bundle/jobs/sync-bigquery-catalog/sync-bigquery-catalog.py \
  --project my-project --datasets shop \
  --ochakai-url https://ochakai-<hash>.run.app --dry-run
```

`--dry-run` は、書き込む予定の concept を表示するだけで、ochakai の資格情報は
要らない。毎日のスケジュール、IAM の付与、人が書いた項目を上書きしない規則、
対象外にしたもの(Looker、推奨テーブルのフラグ、削除)は、
[`jobs/sync-bigquery-catalog`](bundle/jobs/sync-bigquery-catalog.md) と
[`skills/run-a-python-job`](bundle/skills/run-a-python-job.md) に書いてある。
