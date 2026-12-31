# アーキテクチャ

concept の形、id と置き場所、検索の仕組み、部品の組み合わせを説明する。
ochakai が何をするもので、どんなときに向くかは [README](../README.md) に
ある。

いまの仕様は [docs/spec](spec/README.md) に領域ごとにまとめてある。この
ページと食い違うときは、そちらが正しい。それぞれの決定の経緯は、
`(設計ドキュメント NNNN)` として引く。

## コンポーネント構成

```mermaid
flowchart LR
  A["データエージェント<br/>Claude Code・ホスト型 MCP エージェント・CI ジョブ"]
  H["人間のレビュアー<br/>ブラウザ"]
  CLI["ochakai CLI<br/>薄い REST クライアント"]
  UI["Web UI<br/>一枚のページ + 同一オリジンのプロキシ"]

  subgraph SRV["ochakai — Cloud Run 上の一つの Go バイナリ"]
    direction TB
    M["MCP サーバー<br/>/mcp"]
    R["REST API<br/>/api/v1"]
    SVC["service<br/>検索・links・provenance・usage"]
    M --> SVC
    R --> SVC
  end

  PG[("Cloud SQL for PostgreSQL<br/>+ pgvector")]
  GCS[("Cloud Storage<br/>ファイルのバイト列")]
  VX["Vertex AI Embeddings<br/>Google Cloud 上では既定"]

  A -->|MCP over HTTP| M
  A --> CLI
  H --> UI
  CLI -->|REST| R
  UI -->|REST| R
  SVC --> PG
  SVC --> GCS
  SVC -.-> VX
```

`serve` は、MCP サーバーと REST API を一つのポートで動かす。データベースに
接続するのは `serve` だけで、CLI と web UI は REST API を呼ぶ(設計ドキュメント
[0145](spec/faces.md))。

web UI は、ビルドの要らない一枚のページである。手元では `ochakai ui` が
ループバックで配り、チームには `ochakai serve-ui` がサービスとして配る。
どちらも同じコンテナイメージで、渡す引数だけが違う(設計ドキュメント
[0130](spec/webui.md))。

## 誰が読み書きでき、何が記録されるか

**既定では、デプロイに接続できる人は誰でも、すべてを読み書きできる。**
制限したいときは、ディレクトリごとに誰が読み、書き、検証できるかを決める
アクセスポリシーを書く(設計ドキュメント
[0109](spec/identity.md#認可-ディレクトリの閲覧者と編集者))。設定のしかたと、
書き込みを止めるモードは
[要件と設定](configuration.md#authentication-has-no-configuration)にある
(設計ドキュメント [0065](spec/identity.md#記録される名前))。

ポリシーが無いとき、ochakai が呼び出し元の identity を使うのは、誰が書き、
誰が検証したかを concept に記録するときだけである。検証も、接続できる人なら
誰でもできる。検証した人の名前は必ず残るので、信じるかどうかは読む側が
provenance を見て決める。

運用や組み込みを計画するときは、次のことに注意する。

- **サービスを公開しない。** 公開した Cloud Run サービスでは、identity の
  ヘッダーに誰の名前でも書けてしまい、記録が信用できなくなる。接続できる人を
  IAM で絞ることが、セキュリティの境界になる。チェックリストは
  [運用ガイド](guides/operating.md#hardening)にある。
- **組み込んだアプリの利用者は、そのままでは区別できない。** アプリが自分の
  サービスアカウントで ochakai を呼ぶと、利用者全員がそのサービス
  アカウントとして記録される。運用者が許可した呼び出し元は、
  [利用者の名前を転送できる](guides/rest-integration.md#delegated-provenance-forwarding-who-used-your-product)
  (設計ドキュメント 0065 §3)。チームの web UI は、IAP が署名した JWT を
  使って同じことをする(同 §5)。
- **本人の資格情報で動くエージェントは、本人として記録される。** MCP
  クライアントやスクリプトから呼んだ CLI がこれに当たり、記録の上では本人が
  書いたように見える。どのソフトウェアが書いたかは、
  `Ochakai-Producer: insightflow/1.4.0` のようなヘッダで伝える(MCP では、
  クライアントが接続時に送る名前も使う)。この値は actor の隣に記録され、
  actor を置き換えない。認証で確かめた値ではなく、呼び出し元の自己申告で
  ある(同 §4)。
- **文書に書かれた provenance は、記録として扱わない。** バンドルを import
  しても、frontmatter の検証の記録は台帳に入らず、trust の段階も変わらない。
  provenance になるのは、このインスタンスで実際に起きたことだけである
  (設計ドキュメント [0009](spec/okf.md#provenance-はインスタンスのものである)、
  [0035](spec/quality.md))。文書に書かれていた内容は捨てずに、
  文書の主張だと分かる形で残す([データモデル](#the-data-model))。

デプロイは **read-only** にもできる。これは呼び出し元を見ずに全員の
書き込みを断る設定で、運用者も書けなくなる。REST と MCP がどちらも通る
サービス層で断るので、あとから増えた書き込みエンドポイントにも適用される。
各サーフェスの動きと、identity を読まない **public** モードは
[要件と設定](configuration.md#environment-variables)にある(設計ドキュメント
[0066](spec/deployment.md#姿勢-ochakai_mode))。

<a id="trust-boundary"></a>

もう一つ、MCP だけにかかる制限がある。

- verified か deprecated の concept は、MCP から上書き・変更できない。
- その状態で削除された concept を、同じ id で作り直すこともできない。却下は
  理由を付けた削除なので、同じ規則に従う(設計ドキュメント
  [0135](spec/loop.md#裁定と-trust))。draft のまま削除・却下
  された concept の id には、MCP からも書ける。
- 削除のツールは無い(設計ドキュメント 0145 §5.1)。

これは認可ではなく、気づかないままの上書きを防ぐためのものである。検証済みの
golden query が置き換わっても、誰かが実行して違う数字を得るまで分からない。
MCP には条件付き書き込み(ETag)を送る方法が無いので、エージェントは、
どの版を置き換えるつもりだったかを示せない。REST、CLI、web UI からは編集
できる(設計ドキュメント 0145 §6)。

<a id="the-data-model"></a>

## データモデル

**concept は [OKF](https://github.com/open-knowledge-format/open-knowledge-format)
v0.3 の文書一つである。** YAML の frontmatter の後に、markdown の本文が続く。
保存、API での受け渡し、export のどれも、この形のまま行う。書き込みでは
受け取ったバイト列を保存し、正準形はそこから計算する(設計ドキュメント
[0075](spec/okf.md#バンドルとオブジェクト))。変えるのは、改行を
LF にそろえることと、末尾の改行を一つにすることだけである。誰が書いたか、誰が
検証したかのキーは、サーバーの記録から付ける。読んで、編集して、
同じパスに送り返せばよい。

```sh
curl -X PUT http://localhost:8080/api/v1/bundle/metrics/revenue.md \
  -H 'content-type: text/markdown' \
  --data-binary $'---\ntype: Metric\n---\n\nCompleted orders only, net of refunds.\n'
```

データベースには、sort と filter のための列もある。列の値は文書から計算した
索引で、食い違ったときは文書が正しい。

OKF が定義していないキーも、書いた場所にそのまま残る。トップレベルだけで
なく、`sources` のエントリ、parameter、executor、attester の中でも同じで
ある。

concept のバージョンは、保存した文書のハッシュである。読み取りは `ETag`
として返し、書き込みは `If-Match` として受け取る。検証、利用の報告、
ファイルの添付では変わらないので、手元の `ETag` はそのまま使える。書式を
整えただけの編集では `ETag` は変わるが、`generated.at` は変わらない。内容が
変わったかどうかは `generated.at` で分かる。

**type には推奨の語彙がある。**

| Type | 何を持つか |
|---|---|
| `Metric` | メトリックの定義と同義語 |
| `Attested Computation` | 承認された computation と、その実行を確認する手段。computation は本文の `# Computation` フェンスに、条件は `runtime` / `parameters` / `executor` / `attester` に書く。ochakai は記録するだけで、実行しない。golden query もこの type で、SQL を動かす場所を `runtime` に、答える質問を `question` のような producer 側のキーに書く |
| `Skill` | concept の `executor.resource` が指す手順。その runtime で computation を実際にどう動かすか |
| `Insight` | メトリックの読み方: baseline、季節性、注意点、閾値 |
| `Policy` | 数字を決めるルール。revenue recognition、cost allocation など。concept の `sources[].resource` から引用する |
| `Glossary Term` | 用語集の項目 |
| `BigQuery Dataset` | BigQuery データセットのカタログエントリ。table をまとめるコンテナ |
| `BigQuery Table` | BigQuery table のカタログエントリ: source、列の注記、既知の問題 |
| `Reference` | 外部資料の写し: enum の定義、ライセンス、スキーマ文書 |

ほかの文字列も type に使える。推奨の九つは、OKF の spec の
例と reference bundle にある綴りをそのまま採った(スラッグにせず
`Attested Computation` と書く)。そのため、バンドルを export しても import
しても type の変換は要らない。SPEC §4.1 が type の綴りに求めるのは、
descriptive で self-explanatory であることだけである(設計ドキュメント
[0071](spec/vocabulary.md#型は自由な文字列で推奨は-9-つ))。照合では大文字と
小文字を区別せず、保存するのは書いた綴りのままである。

**id はバンドルの中のパスである。** `queries/sales/monthly-revenue` で一つの
concept を指す。ディレクトリの分け方は自由に決められる。type は concept の
属性で、パスには含まれない。export したバンドルのレイアウトは id だけで
決まる(設計ドキュメント 0075 §2)。MCP では、同じパスに `ochakai://` を付けた
URI が resource の住所になる。この URI はバンドルには書かれない。

`title` は省略でき、その場合は id の最後のセグメントを名前として表示する。
id は NFC に正規化され、検索の対象にもなる(設計ドキュメント
[0136](spec/okf.md))。

検索と `context` は、`--prefix`(REST では `?prefix=`、MCP では `prefixes`)で
ディレクトリ以下に絞り込める。繰り返し指定すると OR になるので、離れた二つの
ディレクトリを一回で検索でき、どちらの結果かは id で分かる(設計ドキュメント
0075 §6)。照合はセグメント単位で、`metrics` は `metrics-legacy` に当たらない。

`--prefix` が役立つのは、共有の語彙とチーム独自の語彙を分けて置くように、
type では表せない区別をディレクトリで付けたときである。
[examples/demo](../examples/demo) のように種類で分けた場合(`metrics/`、
`glossary/`、`computations/`)は、`--type` でほぼ同じことができる。ochakai は
パスに特別な意味を付けない。この絞り込みはアクセス制御でもなく、誰でもどの
prefix でも指定できる。指定しなければ、読める範囲のすべてが返る。

**concept どうしの関係は、本文のリンクで書く。** links というフィールドは
無い。OKF SPEC §6 が定める二つの形、`[revenue](/metrics/revenue.md)` の
ような絶対パスと、`./gross.md` のような相対パスの markdown リンクを、関係と
して読む。frontmatter でパスを書くキー(`resource`、`sources` の `resource`、
`computation`、`executor` と `attester` の `resource`、`superseded_by`)も関係に
なる。リンク先の concept を取得すると、リンク元が `linked_from` に並ぶ
(0145 §4)。どんな関係かは周りの文に書く。ochakai は関係の種類を保存しない
(設計ドキュメント 0136 §2)。

フェンス付きコードブロック(``` や ~~~)と `` `code span` `` の中のリンクは、
例とみなして読まない。インデントで書いたコードは見分けないので、4 スペース
字下げしたリンクは本文として読む。concept を移動すると、それを指すほかの
concept の本文も書き換わる。

**Files** には、concept に添えるファイルを置く。insight のもとになった
dashboard のスクリーンショット、table の ER 図、dataset の seeds.txt や spec の
PDF などである。OKF バンドルでは concept の隣の普通のファイルになり、export
と import で失われない。

- **形式で断ることはない。** どのメディアタイプも保存し、配信する。型は
  ファイル名を見ず、バイト列から判定する(0075 §4)。
- 大きさは 1 オブジェクトあたり 5 MiB まで。
- バイト列は Cloud Storage に置き、必要になったときに取得する。パスは
  データベースが持つ(0075 §1)。`OCHAKAI_GCS_BUCKET` が未設定なら、
  バイト列も PostgreSQL に置く(決定
  [0156](decisions/0156-files-live-in-postgres-without-a-bucket.md))。
- ファイル名は、どのデプロイでも検索に当たる。embeddings が有効なら内容も
  検索に加わる。対象は PNG・JPEG・WebP・PDF・プレーンテキストで、テキストは
  どの embedding model でも、画像と PDF は `gemini-embedding-2` で使える。
- 検索結果に出るのは、そのファイルを持つ concept である。ファイルだけが
  単独で出ることは無い(設計ドキュメント
  [0147](spec/search.md#どこでどのモデルで埋め込むか))。

**trust と provenance は、export した文書にも入る。** ochakai は OKF v0.3 の
スキーマをそのまま使うので、provenance、trust、lifecycle(SPEC §5)は、
OKF を読むほかのツールが探す場所に書き出される。

```yaml
type: Attested Computation
runtime: bigquery
title: Monthly revenue by channel
sources:
  - id: rev-policy
    resource: https://wiki.example/finance/revenue-recognition
    title: Revenue Recognition Policy (FY2026)
    author: human:jsmith@example.co.jp
    last_modified: "2026-06-15T00:00:00Z"
usage_window: { from: "2026-06-01T00:00:00Z", to: "2026-06-30T00:00:00Z" }
generated: { by: process:analyst@example.iam.gserviceaccount.com, x-ochakai-producer: insightflow/1.4.0, at: 2026-07-26T04:12:00Z }
verified:
  - { by: human:tanaka@example.co.jp, at: 2026-07-26T09:30:00Z }
status: stable                 # draft | stable | deprecated
stale_after: "2026-12-31T00:00:00Z"   # 参考情報: この瞬間以降に見直す
```

- `sources`: concept のもとになった資料。`id` を付けると、本文の markdown の
  脚注から、個々の記述の出典として引ける。
- `generated`: いまの内容を誰が書き、いつ最後に変わったか。
- `verified`: 誰がいつ確かめたか。無ければ unverified である。`human:` の
  エントリがあると human-reviewed になる(SPEC §5.3)。
- `status`: lifecycle の段階。SPEC §5.4 は `draft`、`stable`、`deprecated` を
  定めている。それ以外の値も書かれたとおり残し、stable とはみなさない
  (決定 0163・0166)。

trust の段階に数えるのは、いまの内容に対する検証だけである。具体的には、
`at` が `generated.at` 以降のものを数える。検証のあとに編集・移動した concept
は unverified に戻る。検証の台帳は追記だけで、古い記録も消えない(設計
ドキュメント [0141](spec/loop.md))。

`status` と検証は別々に記録する。誰かが検証した draft も、誰も検証して
いない stable な concept もありうる。ほかのツールが書いた lifecycle の値は、
export してもそのまま残る。

却下は、理由を付けた削除である(設計ドキュメント 0135)。`status` の値や
frontmatter のキーにはならない。OKF の trust には否定を表す段階が無く、拡張
キーに書くと、このインスタンスでの判断がほかの場所で文書の主張として読まれて
しまう(0135 §2、0075 §3.1)。理由は削除のリビジョンに残り、OKF SPEC §9 の
`log.md` に `**Reject**` の行として出る。エージェントは、同じ提案をする前に
この log を読める。ただし、却下は書き込みを止めない。却下された id には
書き直せる(0135 §3)。例外は、検証済みか deprecated だった concept を MCP から
作り直す場合だけである([信頼境界](#trust-boundary))。

ochakai は、これらの情報を記録するだけである。source の `resource` は取得
せず、信頼性も採点せず、Attested Computation の `executor` と `attester` も
実行しない。どれを信頼し、いつ実行するかは、concept を使う側が決める
(SPEC §5.1、§10.5)。

変更はすべてリビジョンとして残り、`delete` しても履歴は消えない。履歴ごと
消すには、削除のあとに `purge` を実行する。REST と CLI だけにあり、監査用の
行を一つ残して、id を再び使えるようにする(設計ドキュメント
[0031](spec/concurrency.md#削除は二段階である))。

## 四つのサーフェス

ochakai を使う入口は、REST、MCP、CLI、web UI の四つである。機能を足すときは
四つすべてについて、載せるか載せないかを決める(設計ドキュメント 0145)。

| Surface | 役目 |
|---|---|
| REST `/api/v1` | 唯一の契約。どの機能もまずここに載せる。limit・enum・既定値はすべてサーバー側にある。公開するワイヤの定義は [api/openapi.yaml](../api/openapi.yaml) |
| MCP `/mcp` | エージェント専用の入口。tool schema はエージェントの context を使うので、tool の数を絞り、REST の写しにはしない。search で探し、get で読む。レビュー用の一覧と、添付ファイルの取得もある。取得した concept には `linked_from` も付く |
| CLI | すべての操作ができる REST クライアント。人も、シェルを使えるエージェントも使う |
| Web UI | 人が検索・browse・review をし、履歴を見て、デプロイ自身のエージェントに質問する画面。本人が SQL を実行した結果を表とグラフで見せるが、ダッシュボードは無く、BI ツールではない。認証はページの外で行うので、同じページを `ui` と `serve-ui` の両方で配れる |

載せていない機能は次のとおり。

- **MCP**
  - `browse`(検索で探す)、`revisions`、`links_to` の逆引き(重複するか、
    token を使いすぎる)。concept を指しているものは、`get_concept` の
    `linked_from` で分かる。
  - ファイルの書き込み。tool の引数に base64 を入れると token を使いすぎる。
    エージェントは、検索できるテキストで書く。
  - 一括の export と import。
  - `verify` と `delete`。検証と却下は人の操作なので、MCP には置かない
    (設計ドキュメント 0145 §5.1)。
  - 利用回数の合計。見て判断するのは人である。
- **web UI**: concept の画面からの outcome の報告。画面で worked/failed を
  押しても、実際に試した結果にならない。エージェントの回答に付ける「役に立った」「違っていた」は、
  回答に使った concept の outcome として記録する。
- **REST**: SQL の実行、ユーザー管理、一括の OKF import。LLM を使うのは、
  `OCHAKAI_AGENT` を設定したときのエージェントだけである。

バンドルの import は、CLI が既存のエンドポイントを繰り返し呼んで行う。
サーバー側に専用の API は無い。できることが増えないのに、同じ処理を二か所で
保守することになるためである。CLI を使わずに import を作る場合の手順は
[api/openapi.yaml](../api/openapi.yaml) にすべて書いてある。バイナリを
動かせない環境から restore したいという要望が出たら、この決定を見直す
(設計ドキュメント 0145 §5.2)。

## ストレージ

データベースは PostgreSQL 一つである。concept、リビジョン、リンク、利用の
合計、埋め込みベクトルをすべてここに置く。ベクトルには pgvector を使う。
Cloud SQL でも普通の Postgres でも使えるので、ハイブリッド検索のために足す
インフラは無い(設計ドキュメント
[0142](spec/architecture.md#データエージェント))。
Redis、別のベクトルデータベース、検索クラスタは使わない。マイグレーションは
バイナリに入っている。markdown 以外のファイルのバイト列だけは、データモデルの
Files で述べたとおり Cloud Storage に置く。

利用の記録は、読み取りを遅くしないように、メモリにためて定期的に書き込む。
統計は best-effort で、あふれた分は捨て、リクエストは待たせない。停止する
ときは、残りを処理してから最後の書き込みをする(設計ドキュメント 0141 §3)。

同時編集は、文書のハッシュを使った楽観的ロックで防ぐ(設計ドキュメント
[0030](spec/concurrency.md#前提条件楽観ロック))。

<a id="search"></a>

## 検索

検索は字句検索が基本で、embeddings が有効ならベクトル検索も合わせて使う。

字句検索では、クエリを断片に分け、それぞれが concept に含まれるかを見る。
PostgreSQL の全文検索は日本語を単語に分けられないので、分け方は ochakai が
決めている。対象は id、title、description、tags、本文、ファイル名と、別名
(`synonyms`)である。

- ラテン文字の語は、そのまま使う。
- 日本語は二文字ずつずらして切り、漢字かカタカナを含むものだけを使う。
  ひらがなだけの断片は、ほとんどの文書に当たるので捨てる。

順位は、クエリの断片のうち、ほかの concept にあまり出てこないものをどれだけ
含むかで決まる。キーワードでも日本語の質問でも探せるが、語順や文脈は見ない。

`synonyms` には、concept の別の呼び名を書く。ウェアハウスの列が `revenue` で、
会議では `売上` と呼んでいるなら、ここに書いておけばどちらでも見つかる(設計
ドキュメント [0105](spec/search.md))。
これは OKF にも ochakai にも定義の無い producer のキーで、検証はせず、専用の
フィルタも無い。ほかの producer キーは検索の対象にしない。参照しているだけの
concept まで当たってしまうためである。

**クエリに名前が出てくる concept は、その語を本文に含むだけの文書より上に
出る。** 断片の数だけで順位を決めると、「EC事業のアクティブ会員の継続率を
計算して」という質問では、三つの用語にすべて触れた議事録が一位になり、一語
しか含まない各用語の定義が下がってしまう。そこで、ひらがなに挟まれた、漢字か
カタカナを含む部分を**用語**として取り出し、その名前の concept を上に出す。
名前として見るのは、`title` と id の最後のセグメントである(設計ドキュメント
[0136](spec/okf.md))。空白で語を
区切る言語では、これをしない。英語の質問に "revenue" とあっても、revenue と
いう名前の concept を探しているとは限らないためである。

名前として当たるのは、綴りが一致したときだけである。「売り上げ」のように
ひらがなを含む名前は、途中で切れてしまう。そういう用語は、id を送り仮名なしに
し、`title` に送り仮名のある綴りを書く。`metrics/売上` に `title: 売り上げ` と
書けば、どちらの綴りでも名前として当たる。三つ目の綴りは本文に書いておけば、
字句検索で見つかる。ochakai は表記ゆれの辞書を持たないので、別名は concept の
側に書く。

断片は索引で引く。以前の trigram 索引(0016)は二文字の語に使えず、売上の
ような語ではテーブル全体を読んでいた。migration 0036 で、`search_tsv` 生成列と
GIN 索引に置き換えた。

- ラテン文字の語は `english` 辞書で語幹にそろえる(`revenues` は `revenue` に
  当たる)。
- 空白で区切らない文字列は、上と同じ二文字の断片にして、`simple` の lexeme
  として入れる。そのため `'%売上%'` の部分一致は、`売上` という lexeme の
  等値検索になる。
- `order_items` や `acme-analytics-prod.sales_mart.orders` のようにつないだ
  名前は、部分の語に加えて、全体も一つの lexeme として入れる(migration
  0051)。小文字にそろえ、`-` は `_` とみなす。部分の語だけだと、列のどこかに
  `order` と `items` がある幅の広いテーブルが、その名前のテーブルと同じだけ
  当たってしまう。

クエリ全体がそのまま含まれるときの加点だけは、`search_text` への部分一致で
調べる。索引で選んだ行だけを見るので、読む行は増えない。索引が使われて
いることは、EXPLAIN を読むテストで確かめている
(`internal/store/searchtsv_integration_test.go`)。

ベクトル検索には Vertex AI の embeddings を使う。認証は ADC で、API キーは
要らない。字句検索の順位とは reciprocal rank fusion で合わせる。
**Google Cloud で動かすと、既定で有効になる**(設計ドキュメント 0147 §1)。
有効になる条件と止め方は
[要件と設定](configuration.md#environment-variables)にある。ベクトルは
concept を書いたときに作る。embeddings を有効にする前に書いた concept や、
model を変える前の concept は、`ochakai reembed` を実行するまで埋め込まれない。

クエリを埋め込めなかったときは、字句検索だけで答え、応答に
`degraded: true` を付ける(設計ドキュメント
[0114](spec/search.md#検索語を埋め込めなかったとき))。結果が少ないとき、
クエリのせいか、埋め込みの失敗のせいかをこれで見分けられる。埋め込みを
設定していないデプロイでは、字句検索だけが通常の動作なので付かない。

score は順序を見るためだけに使う。値は較正しておらず、字句検索だけのときと
ベクトル検索を合わせたときとでも比べられない。結果を減らすには、score の閾値を
決めずに `limit` を使う(設計ドキュメント
[0068](spec/faces.md))。検索結果の一行に
あるのは、concept の id と、その順位になった理由である。文書は id で取得する
(設計ドキュメント 0075 §4)。

## 書き戻しと検証のループ

エージェントは、学んだことを `draft` として書く。人はそれを検証するか、
deprecate するか、理由を付けて却下する。誰が何をしたかは provenance と
リビジョンに残るので、あとから見直せる(設計ドキュメント 0142)。四つの
フィードの見方と、それぞれを空にする手順は[改善ループ](loop.md)にある。

仕組みとして知っておくことが二つある。

- **検証は、更新とは別の操作である。** `POST /api/v1/review/{id}` に
  `ruling: verified` を送ると、concept の台帳に一行増える。何も変えない更新は
  何も書き込まないので、「もう一度確かめ、まだ正しかった」ことは更新では
  残せない(設計ドキュメント 0141 §2。期限の宣言と引用元からの逆引きは
  §2.2・§2.3)。
- **過ぎた `stale_after` は、検証しても消えない。** 書き手が文書に書いた
  期限なので、編集して書き直す。

## 自動の検査

ochakai の不変条件の多くは、Go の型では表せない。`Status` は文字列の
エイリアスで、検査済みの id も普通の文字列と同じ型である。そこで、次の三つを
自動の検査で確かめている(設計ドキュメント 0035)。

- **Exhaustiveness。** golangci-lint の `exhaustive` を使う。閉じた集合に値を
  足すと、すべての値を並べているはずの switch でビルドが失敗する。`default` の
  ある switch は、残りの値の扱いを書いてあるので対象にしない。linter は、
  いまのコードで指摘がゼロになるものだけを有効にしている。指摘が出たら、
  新しいコードに原因がある。設定は [.golangci.yml](../.golangci.yml) にある。
- **ワイヤの契約。** 公開する API は [api/openapi.yaml](../api/openapi.yaml)
  に定義してある。REST の統合テストを通るリクエストとレスポンスを、すべて
  契約テストでこれと照合する。各サーフェスの意味を設計して決めるので、コードは
  生成せず、handler は手で書いている。この規模なら、テストで spec と同期させ
  られる(設計ドキュメント 0145)。
- **Properties。** Go 標準の fuzzing で、信頼できない入力を受け取る OKF
  parser、id と link の導出、export → import の round trip(設計ドキュメント
  0075 §3)を試す。seed corpus は普通の `go test` でも再生されるので、CI に
  専用の設定は要らない。

検査はすべて `scripts/check` で動く。CI も手元も同じスクリプトを使う。
使い方は [CONTRIBUTING.md](../CONTRIBUTING.md) にある。イメージには SBOM と
SLSA provenance を付けて公開し、workflow の action は commit SHA で固定して
いる。

## 次に読むもの

- [docs/spec](spec/README.md): 領域ごとの現行仕様
- [api/openapi.yaml](../api/openapi.yaml): API の定義
- [examples/demo](../examples/demo): このページで説明したレイアウト・type・
  リンクを使った、37 concept のナレッジベース
- [deploy/cloudrun/README.md](../deploy/cloudrun/README.md): デプロイの手順と
  hardening のチェックリスト
- [docs/guides/golden-query-canary.md](guides/golden-query-canary.md):
  verified な query を定期的に実行して確かめる方法
