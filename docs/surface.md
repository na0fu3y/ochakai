# ochakai の表面

ochakai を使う人が覚え、設定し、読まなければならないものを、ここでは
**表面**と呼ぶ。次の九つを、この文書で一箇所にまとめて数える。

- 呼べるエンドポイント(REST)、そのパラメータ(PARAM)とヘッダ(HEADER)
- エージェントのコンテキストを使うツールスキーマ(MCP)
- コマンド(CLI)とフラグ(FLAG)
- 環境変数(ENV)
- 覚える語(VOCAB)
- 読むページ(DOC)

数は `cmd/ochakai/surface_test.go` がビルドと突き合わせ、食い違えば落ちる。
エンドポイントを一本足すと、`## REST (19)` が `(20)` に変わる。上限の行も
書き換えないと CI は通らない。数がいつ、なぜ動いたかは、動かした PR と
[CHANGELOG](../CHANGELOG.md) にある。

## 三つの層

ochakai の条件は、三つの層に分かれる。衝突したときにどちらを取るかを
決めておくためである
([0158](decisions/0158-conditions-are-properties-goals-and-means.md))。

- 性質: ochakai が何であるか。破らない。
- 目的: ochakai が何のためにあるか。達したかどうかを数で確かめる。
- 手段: 性質と目的をいまどう実現しているか。目的と比べて入れ替えてよい。

### 性質(破らない)

| id | 性質 |
|---|---|
| P1 | 信頼の段を上げるのは裁定だけで、配るものには必ずいまの段と来歴を付ける。内容はどの経路から変わってもよく、変わればそれまでの検証は失効する。裁定は二つある。人の検証と理由を付けた削除、そして人が委任した確認ジョブ(中身が LLM でもよい)が `process:` として残す確認である。後者は `machine-confirmed` になり、`human-reviewed` には決してならない。誰が裁定したかは台帳に残る([0160](decisions/0160-ruling-is-a-tier-and-a-delegation.md)・[architecture](spec/architecture.md)・[loop](spec/loop.md)) |
| P2 | 資産は利用者のものである。丸ごと書き出せ、丸ごと戻せ、求められれば消せる([0009](spec/okf.md#provenance-はインスタンスのものである)・[0031](spec/concurrency.md#削除は二段階である)・[0075](spec/okf.md#バンドルとオブジェクト)) |
| P3 | 形式は Open Knowledge Format である。保存もワイヤも往復も OKF で、その横に第二の形式を作らない([0075](spec/okf.md#バンドルとオブジェクト))。合わせているのは **v0.3** で、版ではなく**コミット**に固定する(`open-knowledge-format@527e81a`、正典は [compatibility.md](compatibility.md))。v0.2 は公開後に、版番号を変えずに normative な規則を変えた。そのとき二つになった綴りの扱いは [0139](spec/okf.md#日時の書き方) にある。他の形式の定義を読んで draft に写すことは、第二の形式を作ることに当たらない。保存とワイヤと往復は OKF のままである |
| P4 | クエリは、それを求めた本人の権限を超えない。ochakai はウェアハウスの資格情報を常設しない([architecture](spec/architecture.md)) |
| P5 | 運用者が保管し更新する長期の secret を、ochakai は持たない([identity](spec/identity.md)) |

性質を変える提案は、表面を一つ足す提案とは別の種類の決定として扱う。

### 目的(数で確かめる)

| id | 目的 |
|---|---|
| G1 | **No FDE**: チームが ochakai の外の人の手を借りずに、最初の**人が確かめた答え**を得る。導入はその途中の一段である。そこまでの手作業の数と時間で確かめる。いまの値は下の「最初の確かめられた答えまで」にある。デプロイ自身のデータエージェントが off のままでも達成でき、入れたデプロイではより少ない手数で済む。エージェントは人の裁定の手間を減らすためにだけ使い、裁定はしない([0142](spec/architecture.md#データエージェント)・[ROADMAP](../ROADMAP.md)) |
| G2 | Claude Code から使える。MCP over HTTP と、それを使えないクライアントのための stdio ブリッジがある([0145](spec/faces.md)) |
| G3 | 利用者が自分の Web サービスに埋め込める、小さな REST API がある。OpenAPI 一枚で足り、クライアントライブラリは要らない([0142](spec/architecture.md#データエージェント)・[0145](spec/faces.md)) |
| G4 | 人間の改善ループを測れる。検証、結果報告、キューの長さ、答えの無かった質問を、推測ではなく数で持つ([0141](spec/loop.md)) |
| G5 | 日本語話者にとって、類似サービスと比較したときの最適な選択肢の一つである。二文字の日本語語を索引で引け(移行 `0036`)、書き手が付けた別名も索引に入る([0105](spec/search.md))。埋め込みとエージェントのモデルは、変数一つでデプロイのリージョンに留められる。**既定では留まらない**。新しいベースの埋め込みは `global`、前からあるベースはリージョンで処理し([0147](spec/search.md#どこでどのモデルで埋め込むか))、エージェントの推奨モデルは `global` にしか無い([configuration.md](configuration.md)) |

### 手段(入れ替えてよい)

| id | 手段 | 何を実現しているか |
|---|---|---|
| M1 | Google Cloud を前提にする(Cloud Run IAM・Cloud SQL IAM)。撤回の条件は [0115](spec/identity.md#google-cloud-の外) | P5 を設定無しで満たす。OIDC の発行者を指定したデプロイは Google Cloud の外でも P5 を満たすが([0086](spec/identity.md#自分で検証するoidc))、データベースの資格情報は運用者が管理する |
| M2 | サーバーは SQL を実行しない | P4 |
| M3 | デプロイ自身のデータエージェントは既定 off | 課金とデータの送り先(G5 のリージョン)を、運用者が自分で決めてから入れる |
| M4 | コネクタと取り込みパイプラインを持たない | 性質の根拠は無い。追従した内容は段が落ちて配られるので、P1 は破らない([0160](decisions/0160-ruling-is-a-tier-and-a-delegation.md))。表面を増やさないこと(M6)だけが理由で、G1 と衝突したら入れ替える側にある |
| M5 | MCP の既定は no で、`MCP-BYTES` に上限を置く | エージェントのコンテキストの消費を抑える(G2) |
| M6 | 面ごとの上限(下の「上限」節) | 表面を増やすことを、明示した決定にする |

### 衝突したときの規則

1. **性質は破らない。**
2. **目的と手段が衝突したら、手段を保つ側が理由を書く。** 書くのは、その
   手段がどの性質を実現しているかと、同じ性質をより少ない手数で満たす
   別の手段が無いかである。どちらも示せなければ、目的を取る。手段が性質に
   結びついていても、同じ性質を満たす別の手段があれば入れ替えてよい。
   たとえば P5 は、M1 と OIDC の検証のどちらでも満たせる。
3. **目的どうしが衝突したら、G1 を先にする。** ほかの目的のあいだに順位は
   無い。順位を全部に付けると、衝突のたびに表を引くだけの判断になる。
4. **どの性質にも目的にも当たらない提案は、三つの問いに進むまでもなく
   no である。** 当たることは必要条件で、十分条件ではない。「G4 に当たる」
   だけでは足す理由にならない(G4 に当たる機構は無限にある)。当たる提案は、
   次の三つの問いに進む。

性質や目的を足すことは、製品を別のものにする決定である。ここに行を足す PR
は、表面を一つ足す PR よりずっと重いものとして扱う。

### 旧 id

2026-10 より前の記録・CHANGELOG・決定ログは、性質と目的を区別しない
八つの条件 C1〜C8 で書かれている。対応は一対一である。

| 旧 | C1 | C2 | C3 | C4 | C5 | C6 | C7 | C8 |
|---|---|---|---|---|---|---|---|---|
| 新 | P2 | P5 | P3 | G1 | G2 | G3 | G4 | G5 |

## 足す前に答える三つの問い

**既定の答えは no である。** 表面を増やす PR は、説明でこの三つに答える。

1. **誰が、何をしていて詰まったか。** 実際に起きた一件を書く。「あると
   便利」「対称性のため」「他のツールにはある」は理由にならない。
   [ROADMAP](../ROADMAP.md) で断ってきたのは、どれも使った結果からでは
   なく、想像から始まった機能である。
2. **既存の面で回避できるか。** 回避できるなら足さない。サーバー側の一括
   import は、既存のエンドポイントのループで足りるので断った。二つ目の
   経路を作っても、便利になるだけで、できることは増えない
   ([0145](spec/faces.md))。
3. **何が畳めるか。** 一つ足すとき、既存のどれが要らなくなるかを探す。
   何も畳めないなら、表面が増えてよい理由を書く。書ければ足してよい。

面ごとの既定は次のとおり
([0145](spec/faces.md))。

- **REST**: 唯一の契約である。機能はすべて `/api/v1` に載せ、載せないものは
  どこにも載せない。
- **CLI**: 完全性の面なので、既定は yes。
- **MCP**: 既定は no。ツールスキーマはエージェントのコンテキストを使うので、
  ツール数は予算である。
- **Web UI**: 人の curation に要るときだけ足す。BI ツールにはしない。

## 上限

下の各節にある数は今の大きさで、ここにあるのはその上限である。面ごとに
宣言し、超えたら CI が落ちる。

- REST: 19
- PARAM: 20
- HEADER: 13
- MCP: 6
- MCP-BYTES: 10900
- MCP-BYTES-SLACK: 500
- CLI: 24
- FLAG: 28
- ENV: 18
- VOCAB: 46
- DOC: 27

- **上限は、誰でも一行で上げられる。** 上げる PR は ochakai を大きくする
  決定なので、上の三つの問いに答える。
- **数が減ったら、上限も下げる。** 名前の一覧の上限は、実数と一致しないと
  CI が落ちる。
- **`MCP-BYTES` は、個数ではなくバイト数の上限である。** ツールスキーマと
  instructions は、エージェントが毎ターン丸ごと持つ。実数とちょうど一致
  させるのは難しいので、上限よりどれだけ少なくてよいかを `MCP-BYTES-SLACK`
  で宣言する。余白がそれより空けば落ちる。
- **文章の量には上限を置かない。** 以前は置いていたが、正しい増加で落ちる
  ことのほうが多かった。マニュアルが長くなるのは、内容ごとに載せるページを
  一つに決める規則と、レビューで抑える。

## 最初の確かめられた答えまで

G1 の数である。チームの誰かが、人が確かめた concept を根拠にした答えを
初めて受け取るまでに、誰が何を手でするかを数える。

経路 1〜3 の段は、文書(README・`deploy/terraform`・`deploy/cloudrun`)を
読んで数えた。経路 2 だけは通しで一度実行し、下の「経路 2 を実際に試した記録」に
結果を書いた。CI はこの節を検査しないので、手順を変える PR で、ここも
書き直す。

それだけで一つの判断か一つの待ちになる手作業を、一段と数える。続けて打つ
コマンドは、複数でも一段に入れることがある(スキーマの bootstrap は四つの
コマンドで一段である)。

### 経路 1: エージェントを入れ、質問する人はブラウザだけ

運用者が 8 段、質問する人が 5 段、合わせて 13 段である。

1. 運用者が `gcloud` と `terraform` を揃え、`gcloud auth login` と
   `gcloud auth application-default login`(Terraform が使う資格情報)を
   する。
2. リポジトリを取得し、`terraform.tfvars` を書く(必須の三つ、
   `invoker_members`、`enable_webui` と `webui_iap_members`、`agent_model`、
   `agent_bigquery_project`)。
3. `terraform init`・`plan`・`apply` を実行する。Cloud SQL の作成に 6〜15 分
   待つ。この `apply` は、bootstrap 前の Cloud Run が起動できずにエラーで
   終わる。
4. スキーマを bootstrap する。SQL を一時バケットに置き、
   `gcloud sql import sql --user=postgres` で流し、バケットを消す。
   パスワードは使わない。
5. コンソールで OAuth の同意画面を作る。
6. コンソールでウェブクライアントを作り、serve-ui のオリジンとリダイレクト
   URI を登録する。serve-ui の URL は 3 が終わるまで決まらない。
7. `agent_oauth_client_id` を `terraform.tfvars` に書き、もう一度 `apply`
   する。この `apply` で、3 で起動できなかったサービスも作り直される。
8. serve-ui の URL を、質問する人に渡す。
9. 質問する人が serve-ui を開き、IAP で Google にサインインする。
10. 「BigQuery から取り込む」に `project.dataset` を書き、初回は Google の
    同意画面を通す。テーブルごとの draft ができる。
11. draft を一つ選び、説明を書く(エージェントが提案した説明を採ってもよい)。
12. ✓ で確かめる。
13. エージェントに質問し、提案された SQL の実行に、会話ごとに一度同意する。

### 経路 2: エージェントを入れず、質問する人が Claude Code を持つ

運用者が 6 段、質問する人が 7 段、合わせて 13 段である。

1. 運用者が経路 1 の 1 を済ませる。
2. `terraform.tfvars` を書く(必須の三つと `invoker_members`)。
3. `terraform init`・`plan`・`apply` を実行する(経路 1 の 3 と同じく、
   エラーで終わる)。
4. スキーマを bootstrap する(経路 1 の 4 と同じ)。
5. もう一度 `apply` し、起動できなかったサービスを作り直す。
6. サービスの URL を、質問する人に渡す。
7. 質問する人が `gcloud` を入れ、`gcloud auth login` する。
8. ochakai の CLI を入れ、`ochakai use <URL>` する。
9. `claude mcp add ochakai -- ochakai mcp-stdio` で Claude Code につなぐ。
10. `bq query` でスキーマを読み、`ochakai seed - | ochakai import -` に流す。
11. draft を一つ選び、説明を書いて保存する(手元の `ochakai ui` でもよい)。
12. `ochakai verify <id>` で確かめる。
13. Claude Code に質問する。

### 経路 3: エージェントを入れず、質問する人はブラウザだけ

この組み合わせで質問する人が答えを得る方法は、Claude のコネクタ
(`deploy/cloudrun` の §5e)だけである。経路 2 の運用者の段に、次の作業が
加わる。

- OAuth クライアントを作る。
- 公開の MCP サービスを別に立てる。
- Claude の組織のオーナーが、コネクタを足す。client secret は ochakai には
  置かないが、Claude の組織設定に置かれる。

draft を作って確かめる場所として、経路 1 の 5・6 と serve-ui も要る。

### 経路 2 を実際に試した記録(2026-10-11)

運用者と質問する人を一人が兼ね、既存のデプロイがあるプロジェクトに、別の
名前(`name = "ochakai-walk"`)で立てた。コマンドはコーディングエージェントが
打ち、gcloud の再認証と verify の指示は人がした。

このプロジェクトには、組織ポリシー `constraints/sql.restrictPublicIp` が
設定されている。**文書どおりには段 3 も段 4 も通らなかった。** 通った手順と
時間は次のとおりである。

| 段 | 何をしたか | 時間 |
|---|---|---|
| 1 | 道具を揃える。terraform は Homebrew の本体に無く、`hashicorp/tap/terraform` から入れた。`libpq` の `psql` は PATH に入らない | 約 1 分 |
| 3 | 最初の `apply`。Cloud SQL が公開 IP を持てずに失敗した | 25 秒 |
| 3a | 専用の VPC とサブネットを作る。`default` には既存のデプロイのピアリングがあり、そこに `enable_private_ip` を使うと、モジュールが同じ名前のアドレスと接続を作ろうとする | 23 秒 |
| 3b | `enable_private_ip = true` と専用のネットワークで、二度目の `apply`。Cloud SQL は 5 分 58 秒でできたが、最後に Cloud Run が起動できずに失敗した(bootstrap 前なので、マイグレーションが `permission denied for schema public` で止まる) | 7 分 40 秒 |
| 4 | bootstrap。手元の `cloud-sql-proxy` はプライベート IP に接続できないので、SQL を一時バケットに置き、`gcloud sql import sql --user=postgres` で流した。パスワードは設定していない | 25 秒 |
| 3c | 三度目の `apply`。失敗した Cloud Run を作り直す | 22 秒 |
| 8 | CLI を入れ、`ochakai use` する | 14 秒 |
| 10 | 公開データセット `thelook_ecommerce` のスキーマを `bq` で読み、`seed` と `import` に流す。7 テーブルの draft ができた | 3 秒 |
| 11 | `orders` の説明を書いて保存する | 19 秒 |
| 12 | `ochakai verify` する。draft は stable として公開された | 1 秒 |
| 13 | 質問する。`orders` が `--trust human-reviewed` で返った | 1 秒 |

段 2(`terraform.tfvars`)と段 11 は作業者が書いたので、人が書く時間は
測れていない。段 9(`claude mcp add`)は、作業者の Claude Code の設定を
変えないように飛ばし、CLI で質問した。

待ち時間の合計はおよそ 9 分で、ほとんどが段 3b の Cloud SQL である。残りの
時間は、文書に無い失敗の原因を調べるのに使った。分かったことは、上の
3・3a・3b・4 の行に書いてある。

### この数から分かること

- 運用者の段のうち 1・3・4 は、三つの経路に共通で、どれもシェルと
  Google Cloud の権限が要る。`deploy/terraform` の「使い方」は、この段を
  コーディングエージェントが実行できる手順書である。人がするのは、課金と
  接続できる相手を決めることと、ブラウザでのサインインである
  ([ROADMAP](../ROADMAP.md) の *Next* の一つ目)。段の数は変わらないが、
  公開 IP を禁じた組織でも同じ手順で通る。
- 経路 1 には、コンソールでしか作れないものが二つある(5・6)。serve-ui の
  URL が決まるまで作れないので、`apply` が二回になる。
- 最初の答えに要る裁定は一件である(経路 1 の 12、経路 2 の 12)。実行した
  記録でも一秒で終わり、時間はほかの段にかかっている。裁定は一件ずつで、
  一括の裁定は無い
  ([0159](decisions/0159-a-ruling-is-made-one-concept-at-a-time.md))。
- エージェントを入れたデプロイ(経路 1)と入れないデプロイ(経路 2)は、
  どちらも 13 段である。G1 は、入れたデプロイのほうが少ない手数で済む
  ことを求めているが、合計はいまのところ同じである。経路 1 では、質問する
  人の段が 7 から 5 に減り、運用者の段が 6 から 8 に増える。

## REST (19)

`/api/v1` の操作を、[api/openapi.yaml](../api/openapi.yaml) からメソッドとパスで
数える。REST は唯一の契約で、機能はすべて `/api/v1` に載せる
([spec/faces.md](spec/faces.md))。

- `DELETE /api/v1/agent/turns/{id}`
- `DELETE /api/v1/bundle/{path}`
- `GET /api/v1/access`
- `GET /api/v1/agent/turns`
- `GET /api/v1/bundle/{path}`
- `GET /api/v1/search`
- `GET /api/v1/stats`
- `GET /api/v1/usage/{id}`
- `POST /api/v1/agent`
- `POST /api/v1/agent/turns`
- `POST /api/v1/agent/turns/{id}`
- `POST /api/v1/agent/turns/{id}/revisions/{concept}`
- `POST /api/v1/frontmatter`
- `POST /api/v1/move`
- `POST /api/v1/reembed`
- `POST /api/v1/review/{id}`
- `POST /api/v1/usage/{id}`
- `PUT /api/v1/access`
- `PUT /api/v1/bundle/{path}`

## PARAM (20)

クエリパラメータの**名前の異なり数**を数える。操作の数だけを数えると、
操作をパラメータや content type に畳んで減らした分が見えない。`limit` は
四つの操作で同じ意味を持ち、覚えるのは一度なので 1 と数える。既にある名前を
使い回しても、数は増えない。パス変数(`{path}`・`{id}`)は、対象の住所なので
数えない。

- `created_by`
- `cursor`
- `days`
- `dry_run`
- `files`
- `fm.{key}`
- `history`
- `limit`
- `links_to`
- `note`
- `prefix`
- `purge`
- `q`
- `sort`
- `source`
- `status`
- `tag`
- `trust`
- `type`
- `verdict`

## HEADER (13)

ワイヤを流れるヘッダの**名前**を、要求と応答を分けずに数える。
`Ochakai-Read-Only` や `If-Match` はクライアントが実装するプロトコルだが、
エンドポイントの数には出ない。応答本文への追加は、ここでは数えない
(語が増えれば VOCAB に出る)。

- `Cache-Control`
- `Content-Disposition`
- `Content-Security-Policy`
- `ETag`
- `If-Match`
- `If-None-Match`
- `Ochakai-Note`
- `Ochakai-On-Behalf-Of`
- `Ochakai-Plan`
- `Ochakai-Producer`
- `Ochakai-Read-Only`
- `Ochakai-Unchanged`
- `X-Content-Type-Options`

## MCP (6)

実際のセッションで `tools/list` が返すツールを数える。ツールスキーマは
エージェントのコンテキストを使うので、MCP の既定は no である。

コンテキストを使うのはバイト数なので、本数のほかに量も数える
(`MCP-BYTES`)。`tools/list` のツール一件ずつの JSON を、入力・出力の両方の
スキーマごとそのまま測り、instructions を足す。

- `get_concept`
- `get_file`
- `list_concepts`
- `put_concept`
- `report_outcome`
- `search_concepts`

## CLI (24)

利用者が打つコマンドを数える。CLI は完全性の面なので既定は yes だが、一つの
機能に対してコマンドは一つにする。`serve` / `serve-ui` / `version` / `help` は
バイナリの動かし方なので数えない(下の「数えていないもの」)。

- `ochakai access`
- `ochakai browse`
- `ochakai completion`
- `ochakai delete`
- `ochakai export`
- `ochakai get`
- `ochakai import`
- `ochakai list`
- `ochakai log`
- `ochakai mcp-stdio`
- `ochakai move`
- `ochakai purge`
- `ochakai put`
- `ochakai reembed`
- `ochakai report`
- `ochakai revisions`
- `ochakai search`
- `ochakai seed`
- `ochakai stats`
- `ochakai ui`
- `ochakai usage`
- `ochakai use`
- `ochakai verify`
- `ochakai whoami`

## FLAG (28)

フラグの**名前の異なり数**を、短いフラグも含めて数える。コマンドの数だけを
数えると、コマンドをフラグに畳んだ分が見えない。既にある名前(`--json`・
`--limit`・`-f`)を使い回しても、数は増えない。

- `created-by`
- `cursor`
- `days`
- `directory`
- `download`
- `dry-run`
- `exit-code`
- `f`
- `fm`
- `if-match`
- `json`
- `limit`
- `links-to`
- `name`
- `no-files`
- `note`
- `once`
- `only-if-new`
- `port`
- `prefix`
- `project`
- `source`
- `status`
- `strict`
- `tag`
- `trust`
- `type`
- `url`

## ENV (18)

テスト以外の Go ソースにある `os.Getenv` の呼び出しから数える。`OCHAKAI_` で
始まらない変数も、呼び出しがあれば入る(Cloud Run が設定する `PORT` など)。
OS が定義する変数(`XDG_CONFIG_HOME`・`AppData`)だけを除く。設定が多いほど
自分で立ち上げにくくなるので、この数は No FDE(G1)に直接かかわる。名前と値の
間違いを起動時に断る規則は [spec/deployment.md](spec/deployment.md) にある。

- `NO_COLOR`
- `OCHAKAI_ADMINS`
- `OCHAKAI_AGENT`
- `OCHAKAI_BIGQUERY_PROJECT`
- `OCHAKAI_DATABASE_URL`
- `OCHAKAI_DB_IAM_AUTH`
- `OCHAKAI_DELEGATING_CALLERS`
- `OCHAKAI_EMBEDDINGS`
- `OCHAKAI_GCS_BUCKET`
- `OCHAKAI_IAP_AUDIENCE`
- `OCHAKAI_MODE`
- `OCHAKAI_OAUTH_CLIENT_ID`
- `OCHAKAI_OIDC_AUDIENCE`
- `OCHAKAI_OIDC_ISSUER`
- `OCHAKAI_PRODUCER`
- `OCHAKAI_RECORD_MISSES`
- `OCHAKAI_URL`
- `PORT`

## VOCAB (46)

キュレーターが覚える**語**を、`internal/domain` から読んで数える。型の綴り、
status、trust、一覧の並び、裁定、キューの名前、リビジョンの動詞、結果報告、
書き込みの plan、エラーの code である。

表記は `族.値` とする。一つの綴りが二つの族で別の意味を持てば 2 と数える
(`failed` は一覧の並びにも結果報告にもある)。一つのものに名前が二つあれば
1 と数える。語の意味は [spec/vocabulary.md](spec/vocabulary.md) にある。

- `change.add_file`
- `change.create`
- `change.delete`
- `change.move`
- `change.reject`
- `change.remove_file`
- `change.update`
- `change.verify`
- `error.already_exists`
- `error.forbidden`
- `error.internal`
- `error.invalid`
- `error.method_not_allowed`
- `error.not_deleted`
- `error.not_found`
- `error.precondition_failed`
- `error.read_only`
- `error.too_large`
- `error.unsupported`
- `outcome.failed`
- `outcome.worked`
- `plan.created`
- `plan.unchanged`
- `plan.updated`
- `queue.drafts`
- `queue.edited`
- `ruling.verified`
- `sort.failed`
- `sort.stale_after`
- `sort.usage`
- `sort.verified_at`
- `status.deprecated`
- `status.draft`
- `status.stable`
- `trust.human-reviewed`
- `trust.machine-confirmed`
- `trust.unverified`
- `type.Attested Computation`
- `type.BigQuery Dataset`
- `type.BigQuery Table`
- `type.Glossary Term`
- `type.Insight`
- `type.Metric`
- `type.Policy`
- `type.Reference`
- `type.Skill`

## DOC (27)

使う人が、評価し、使い、動かすために読む markdown のページを数える。ページを
一枚足せばこの数が動く。既存のページが長くなっても動かない(上限の節)。

数えないページとその理由:

- **[docs/spec](spec/README.md)・[docs/decisions](decisions/README.md)。** 読むのは利用者ではなく、ochakai を
  変えようとする人である。現行仕様は領域ごとに一本を書き換えるので、冊数は
  領域の数で止まる。決定ログには、一本の長さに `DECISION-LINES` の上限が
  あり、0001–0152 の番号は[対応表](decisions/records.md)一枚で引く
  (CONTRIBUTING.md「Design: spec and decisions」)。
- **OKF ドキュメント。** `examples/demo` の 37 件、
  `examples/bigquery-catalog/bundle`、プロジェクト自身のナレッジの
  `kb/bundle` は、ochakai が保存するものの例であり、ochakai の説明ではない。
  frontmatter のある md は知識なので、数えない。
- **CHANGELOG。** 追記で伸びる記録で、読むのは一エントリずつである。
- **CONTRIBUTING・CLAUDE.md・行動規範・`.github`・`.claude`。** 使う人では
  なく、変える人が読む。
- **生成された参照ページ。** ビルドから生成され、テストが一致を確かめ、
  固定ヘッダー以外に手書きの文章が無いもの。いまは [docs/cli.md](cli.md)
  だけである。

- `README.md`
- `ROADMAP.md`
- `SECURITY.md`
- `SUPPORT.md`
- `deploy/cloudrun/README.md`
- `deploy/terraform/README.md`
- `docs/README.md`
- `docs/architecture.md`
- `docs/compatibility.md`
- `docs/configuration.md`
- `docs/en.md`
- `docs/faq.md`
- `docs/guides/git-review.md`
- `docs/guides/golden-query-canary.md`
- `docs/guides/mcp-clients.md`
- `docs/guides/onboarding.md`
- `docs/guides/operating.md`
- `docs/guides/rest-integration.md`
- `docs/guides/troubleshooting.md`
- `docs/loop.md`
- `docs/positioning.md`
- `docs/surface.md`
- `examples/README.md`
- `examples/bigquery-catalog/README.md`
- `examples/claude-code/CLAUDE.md`
- `examples/claude-code/README.md`
- `kb/README.md`

## 数えていないもの

- **Web UI。** 自分のアドレス空間が無く、`/api/v1` のクライアントとして動く
  ([0130](spec/webui.md))。増える
  とすれば REST の節に出る。ページ自身の制約は「ビルドステップなし・フレーム
  ワークなし・CDN なし」の一枚であることで、数ではない。
- **`serve` / `serve-ui` / `version` / `help`。** バイナリの動かし方で、
  ochakai の機能ではない。
- **`/.well-known/oauth-protected-resource/mcp` と、`/mcp` の 401 の
  `WWW-Authenticate`**([0151](spec/identity.md#mcp-クライアントに行き先を教える))。
  自分でトークンを検証するデプロイが、トークンの無いクライアントに認証先を
  伝える。覚える語は無く、変数も増えない。`/api/v1` の外にあるので、
  `api/openapi.yaml` から数える REST と HEADER の節には出ない。
- **実装の行数、内部パッケージ、依存。** 外から見えず、増えても使う人の
  負担にならない。
- **`deploy/terraform` の変数。** このモジュールは、Cloud Run + Cloud SQL に
  載せるための任意の道具で、使わなければ変数も要らない。REST・CLI・MCP・
  Web UI のどれでもない
  ([0145](spec/faces.md))。gcloud の
  ガイドが正で、食い違えばモジュールのほうを直す
  ([deploy/terraform/README.md](../deploy/terraform/README.md))。
  - ochakai の設定になる変数(`enable_gcs_files` → `OCHAKAI_GCS_BUCKET`、
    `read_only` / `public_read_only` → `OCHAKAI_MODE`)は、ENV で既に数えて
    いる。ここでも数えると、一つのものを二度数えることになる。
  - それ以外の変数(`region`・`image_tag`・`database_backups`・
    `maintenance_users` など)は、Cloud SQL・Cloud Run・GCS の資源の選択で
    ある。`serve` / `serve-ui` の引数と同じ理由で数えない。
  - 読む負担は、`deploy/terraform/README.md` として DOC で数えている。

## この数え方で分からないこと

テストで確かめられるのは数だけである。足したものに価値があるか、三つの
問いに本当に答えたかは分からず、数を書き換えれば CI は通る。防げるのは、
気づかないうちに表面が増えることである。判断はレビューで行い、理由は PR に
残す。

次の次元は、ある数を減らした分が別の場所で増えるのを見落とさないように
足した。

- PARAM と HEADER: 操作を畳んで、パラメータやヘッダを増やす変更が見える。
- VOCAB: 機構を畳んで、語を増やす変更が見える。`sort=` の 4 つのモードは、
  以前は `sort` の 1 と数えていたが、いまは `sort.*` の 4 語と数える。
- DOC: 機能を畳んで、説明や記録のページを増やす変更が見える。
- FLAG: REST やコマンドを畳んで、CLI のフラグを増やす変更が見える。
  [0075](spec/okf.md#バンドルとオブジェクト) と
  [0068](spec/faces.md) で REST と CLI の
  コマンドは減ったが、そのあいだフラグは数えていなかった。数え始めた時点で
  29 あり、うち 14 が `ochakai search` に付いていた。

まだ数えていないものもある。

- `sort=` の 4 つのモードで、`limit` の既定値と、`cursor` が使えるかどうかが
  それぞれ違うこと。
- `GET /api/v1/bundle/{path}` が、Accept とパスの接尾辞によって 6 通りの
  応答を返すこと。
- `ochakai://` という URI 形式と、`human:` / `process:` という actor の綴り。
- エラーの文言。code は VOCAB で数えるが
  ([0083](spec/rest-stability.md#契約の書き方の規則))、文言は書き直してよい
  ものなので数えない。
