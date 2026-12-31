# 要件と設定

<a id="requirements"></a>

## 要件

**本番環境には Google Cloud を勧める。** 接続できる人は Cloud Run の IAM で
決め、Cloud SQL への接続はサービスアカウントで認証するので、パスワードや
トークンを保管する必要が無い(設計ドキュメント
[0065](spec/identity.md#記録される名前)、
[0003](spec/identity.md#google-cloud-の外))。Google Cloud の外でも、OIDC で認証すれば
本番で動かせる。ただし正式なサポートの対象ではなく、データベースの認証情報は
運用者が管理する。くわしくは[認証とアクセスの範囲](#authentication-has-no-configuration)
と [docs/spec/identity.md](spec/identity.md)。

ナレッジは OKF バンドルとして export・import できるので、どの環境からでも
別の環境へ移せる。`deploy/compose.yaml` は、同じバイナリを認証なしで手元で
動かすための開発用の設定で、本番には使えない。

**認可。** 既定では無く、接続できる人は誰でも読み書きできる。ディレクトリ
ごとに閲覧者と編集者を決めたいときは、`OCHAKAI_ADMINS` と `ochakai access` で
アクセスポリシーを設定する(設計ドキュメント
[0109](spec/identity.md#認可-ディレクトリの閲覧者と編集者))。エージェントとの
会話だけは例外で、ポリシーの有無にかかわらず、質問した本人しか読めない。

**データベース。** PostgreSQL と、次の拡張が要る。CI とデプロイガイドは
Postgres 17 を使っている。

- `pg_trgm`: 必須。最初のマイグレーションが作る。`CREATE EXTENSION` の権限が
  無いユーザーで動かすなら、管理者が先に一度だけ作っておく。デプロイガイドの
  bootstrap SQL がこれに当たる。いまの検索では使っていない(migration 0036 で
  `tsvector` の列に移した)が、0001 と 0016 が trigram 索引を作り、0036 が
  それを消すので、マイグレーションを通すために要る。
- `vector`(pgvector): セマンティック検索を使うときだけ要る。作り方は
  `pg_trgm` と同じである。Google Cloud ではセマンティック検索が既定で有効に
  なるが、pgvector を使えないデータベースなら、字句検索だけで動く。
  `OCHAKAI_EMBEDDINGS` にモデルを指定したときは、代わりに起動を拒否する。

**サーバーには Docker、クライアントのコマンドにはバイナリが要る。** README の
クイックスタートは、手元で `ochakai use`・`ochakai import`・`ochakai search` を
実行する。CLI は次のどちらかで入れる。

- `go install github.com/na0fu3y/ochakai/cmd/ochakai@latest`。`go.mod` に
  書かれた toolchain が要る。Go 1.21 以降なら自動で取得する。
- [リリースアーカイブ](https://github.com/na0fu3y/ochakai/releases)を
  ダウンロードする。

Docker だけで済ませるなら、compose のコンテナに入っている同じバイナリを使う:
`docker compose -f deploy/compose.yaml exec ochakai /ochakai import /examples/demo`
(`examples/` はコンテナの `/examples` にマウントしてある)。API を直接呼んでも
よい。`curl` で書き込む例は[データモデル](architecture.md#the-data-model)に
ある。

<a id="environment-variables"></a>

## 環境変数

| 環境変数 | 設定すること | 既定(書かないとき) |
|---|---|---|
| `OCHAKAI_DATABASE_URL` | PostgreSQL(Cloud SQL)の接続文字列 | 必須。無ければ起動しない |
| `OCHAKAI_DB_IAM_AUTH` | `true` で Cloud SQL IAM データベース認証を使う。短命の IAM トークンで接続するので、接続文字列にパスワードを書かなくてよい。`true` / `false` 以外の綴りは起動エラー | `false` |
| `OCHAKAI_GCS_BUCKET` | ファイルの実体を置く Cloud Storage のバケット。認証は ADC で、キーは要らない。[くわしく](#ファイルの置き場所) | PostgreSQL に置く |
| `OCHAKAI_EMBEDDINGS` | セマンティック検索の埋め込み。`on`、`off`、または Vertex AI のモデル resource name。[くわしく](#埋め込み) | `on`。Google Cloud 上なら有効になり、それ以外では字句検索だけになる |
| `OCHAKAI_AGENT` | このデプロイのデータエージェントが使うモデル。[くわしく](#データエージェント) | エージェントは off |
| `OCHAKAI_OAUTH_CLIENT_ID` | チームの Web UI(`serve-ui`)で、利用者が本人の権限で BigQuery を読むための OAuth クライアント ID。[くわしく](#web-ui-から-bigquery-を使う) | チームの Web UI は提案された SQL を表示するだけになる。利用者が自分で実行し、結果を貼る |
| `OCHAKAI_BIGQUERY_PROJECT` | Web UI が BigQuery を使うときに課金するプロジェクトの ID。読めない綴りは起動エラー。[くわしく](#web-ui-から-bigquery-を使う) | 利用者が画面で選ぶ。`ochakai ui` では gcloud のプロジェクトが初めから入る |
| `OCHAKAI_ADMINS` | 管理者のカンマ区切りの一覧。`human:<name>`、`process:<name>`、または `*`(認証済みの全員)。読めない綴りは起動エラー。[くわしく](#管理者) | 空。認可は無い。アクセスポリシーがすでにあれば起動しない |
| `OCHAKAI_DELEGATING_CALLERS` | 利用者の名前を転送してよい呼び出し元のカンマ区切りの一覧。`process:` などの kind は付けない(付けると起動エラー)。`*` で認証済みの全員。[くわしく](#記録される名前) | 空。転送は受け付けない |
| `OCHAKAI_PRODUCER` | `ochakai` CLI 専用。CLI を動かしているソフトウェアを `<producer>/<version>` の形で書く。例: `claude-code/2026.07`。[くわしく](#記録される名前) | 何も送らない |
| `OCHAKAI_IAP_AUDIENCE` | `ochakai serve-ui` 専用。検証する IAP JWT の audience。[くわしく](#記録される名前) | 空。画面からの編集は、サービスアカウントの名前で記録される |
| `OCHAKAI_MODE` | デプロイの動作モード。`read-only`、`public`、`dev`、`sandbox` のどれか一つ。ほかの綴りは起動エラー。[くわしく](#動作モード) | 通常のモード。接続できる人は読み書きできる |
| `OCHAKAI_RECORD_MISSES` | `false` で、どの concept の言葉にも一致しなかった検索を記録しない。`true` / `false` 以外の綴りは起動エラー。[くわしく](#一致しなかった検索の記録) | `true` |
| `OCHAKAI_OIDC_ISSUER` | Google Cloud の外で使う OpenID Connect 発行者の URL(`https://` のみ)。`OCHAKAI_OIDC_AUDIENCE` と必ず一緒に設定する。片方だけなら起動エラー。[くわしく](#authentication-has-no-configuration) | Cloud Run が検証した identity を読む |
| `OCHAKAI_OIDC_AUDIENCE` | このデプロイが受け付けるトークンの `aud` クレーム。発行者が Google なら OAuth クライアント ID(`…apps.googleusercontent.com`)を書く | `OCHAKAI_OIDC_ISSUER` があれば起動エラー |
| `PORT` | 待ち受けポート | `8080` |
| `NO_COLOR` | CLI の表示用。空でない値なら、値によらず、端末でも太字と dim を付けない(設計ドキュメント [0111](spec/faces.md)) | 標準出力が端末のときだけ付ける。パイプ、リダイレクト、`--json` には付けない |

クライアント側のコマンドは `OCHAKAI_URL` も読む。接続先のサーバーを書く変数で、
`ochakai use` で選んだものより優先する。ほかは
[CLI リファレンス](cli.md)にある。

**ochakai が読まない `OCHAKAI_*` があると、`serve` と `serve-ui` は起動しない**
(設計ドキュメント
[0112](spec/deployment.md#環境変数))。
打ち間違いや、廃止した名前(`OCHAKAI_VERTEX_PROJECT` など)が残ったまま、既定値で
動いてしまうのを防ぐ。エラーには、その名前と、ochakai が読む名前の一覧が出る。
Cloud Run では、起動しないリビジョンにトラフィックは移らず、直前のリビジョンが
応答を続ける。その変数を消せば、次のデプロイは通る。クライアント側のコマンドは、
この検査をしない。

次の名前はサーバーが読まないが、設定してあっても起動する(0112 §4)。

- `OCHAKAI_TEST_*`: このリポジトリのテストが使う。
- `OCHAKAI_RECALL_LIMIT`: 想起フックが使う
  ([examples/claude-code](../examples/claude-code/README.md))。
- `OCHAKAI_ID_TOKEN`: BigQuery カタログの job が使う。

### ファイルの置き場所

`OCHAKAI_GCS_BUCKET` を書かなければ、ファイルの実体は PostgreSQL に置かれる
(1 オブジェクト 5 MiB まで。決定
[0156](decisions/0156-files-live-in-postgres-without-a-bucket.md))。ファイルが
多いか大きいなら、バケットを指定する。あとから指定してもよい。新しい
ファイルだけがバケットに入り、それまでのファイルは PostgreSQL から読まれ
続ける。

### 埋め込み

`OCHAKAI_EMBEDDINGS` には、次の三つのどれかを書く。ほかの綴りは起動エラーに
なる(設計ドキュメント
[0147](spec/search.md#どこでどのモデルで埋め込むか))。

- **`on`(未設定も同じ)。** Google Cloud 上なら、プロジェクトをメタデータ
  サーバーから読み、既定のモデルで埋め込みを有効にする。Google Cloud の外では
  有効にならない。
- **`off`。** 字句検索だけで動かす。Vertex AI は呼ばない。
- **Vertex AI のモデル resource name**
  (`projects/<project>/locations/<location>/publishers/google/models/<model>`)。
  そのプロジェクト、リージョン、モデルで埋め込む。

Vertex AI を呼ぶには `roles/aiplatform.user` が要る。使えるかどうかは、起動時に
一度だけ問い合わせて確かめる。Vertex AI か pgvector が使えないとき、`on` と
未設定では字句検索だけで動く。モデルを指定していれば、次のようになる。

- **Vertex AI が断る(権限が無い、その場所にモデルが無い)か、pgvector が無い。**
  起動を拒否する。
- **Vertex AI が一時的に答えない。** 警告を出して起動し、答えるようになるまで
  字句検索だけで動く。

既定のモデルと送り先は、データベースを作ったときの版で決まり、アップグレード
しても変わらない(0147 §1.2)。

| データベース | 既定のモデル | 本文と検索クエリの送り先 | 画像・PDF の中身の検索 |
|---|---|---|---|
| v0.29.0 より後のリリースで新しく作った | `gemini-embedding-2` | `global` の Vertex AI | できる |
| それ以前からある | `gemini-embedding-001` | ochakai が動いているリージョン(asia-northeast1 で動かしていれば asia-northeast1) | できない |

export して別のデータベースに import し直すと、新しいデータベースとして扱われる。
以前からあるデータベースでは、リージョンを読めないときや、そのリージョンに
モデルが無いときは、字句検索だけで動く。別のリージョンには送らない。

既定を変えたいときは、resource name を書く。

- 新しいデータベースで、テキストをリージョンの外に出したくない:
  `…/locations/<region>/publishers/google/models/gemini-embedding-001`
- 以前からあるデータベースで、画像と PDF の中身も検索したい: model を
  `gemini-embedding-2`、location を `global`(または `us`/`eu`)にして、
  `ochakai reembed` を実行する。

ベクトルは concept を書いたときに作られる。埋め込みを有効にする前に書いた
concept や、model を変える前の concept は、`ochakai reembed` を実行するまで
埋め込まれない。ベクトルの次元はモデルごとに決まっていて(いまはどちらの
モデルも 768)、設定では変えられない。ochakai が対応していないモデルを書くと、
起動エラーになる。

### データエージェント

`OCHAKAI_AGENT` にモデルを書くと、エージェントが有効になる(設計ドキュメント
[0142](spec/architecture.md#データエージェント))。書き方は
二つある。

- **resource name**(`projects/<project>/locations/<location>/publishers/google/models/<model>`)。
  書いたプロジェクトとロケーションで動く。
- **モデル id だけ**(例 `gemini-2.5-flash`)。ochakai が動いているプロジェクトと
  リージョンで動き、テキストもそのリージョンで処理される。

勧めるモデルは `gemini-3.8-flash` で、`global` にしか無いので resource name で
書く: `projects/<project>/locations/global/publishers/google/models/gemini-3.8-flash`。
この場合、質問、読んだ concept、SQL の結果は `global` で処理される。使えるモデルは
リージョンによって違う。2026-09 の asia-northeast1 では `gemini-2.5-flash` が
使え、`gemini-3.x` 系は `global` にしか無かった(0142 §10。2026-09-25 に
`gemini-3.8-flash` でも確かめた)。

モデルはサービスのサービスアカウントで呼ぶ。`roles/aiplatform.user` が要り、
API キーは使わない。次のときは起動を拒否する。別のリージョンに送ることは無い。

- リージョンを読めない。
- モデルがそのリージョンで使えない。
- 権限が無い。
- `OCHAKAI_MODE=public` か `sandbox` と組み合わせた。誰でも使えるデプロイで、
  運用者のモデルを使わせないためである。
- `off` のような綴りを書いた。止めるには、変数ごと消す。

エージェントは Web UI の「エージェント」の画面と `POST /api/v1/agent` から使え、質問した
人の権限で読む。できることは次のとおり。

- **書くのは新しい draft だけである。** `process:ochakai via <呼び出した人>` と
  記録される。`read-only` では書かない。検証も却下もしない。
- **すでにある concept は直接書き換えない。** 検証も却下もされていない draft に
  限って次の版を提案し、質問した人が適用したときに変わる(設計ドキュメント
  [0149](spec/architecture.md))。
- **SQL は提案するだけである。** 数字が要る質問には SQL を示し、それを読んだ人が
  自分の権限で実行する。サーバーは SQL を実行しない。

### Web UI から BigQuery を使う

Web UI は、エージェントが提案した SQL の実行と、ホームの「⋯」にある
「BigQuery から取り込む」に BigQuery を使う。「BigQuery から取り込む」は、データセットの
スキーマを読んで、テーブルの draft を作る(設計ドキュメント
[0148](spec/seeding.md))。

手元の `ochakai ui` では設定は要らない。プロキシが本人の gcloud の認証情報で
実行する。実行するのは、BigQuery の dry run で SELECT と分かった SQL だけで、
上限は 10 GiB である。

チームの Web UI(`serve-ui`)では、`OCHAKAI_OAUTH_CLIENT_ID` に Google OAuth の
Web クライアント ID(`<number>-<id>.apps.googleusercontent.com`)を書く(0142
§4)。`OCHAKAI_AGENT` が無くても設定でき、スキーマの取り込みに使える。

1. Google Cloud のコンソールで、種類が「ウェブアプリケーション」のクライアントを
   作る。
2. **承認済みの JavaScript 生成元**に、serve-ui のオリジンを登録する。
3. **承認済みのリダイレクト URI** に、`<オリジン>/oauth.html` を登録する。

くわしい手順は[デプロイガイド §4c](../deploy/cloudrun/README.md#4c-optional-the-data-agent)
にある。クライアント ID は公開してよい識別子で、secret ではない。`stats` が
ページに渡し、ページが Google のサインインをポップアップで開いて
`bigquery.readonly` のトークンを受け取り、BigQuery を直接呼ぶ。トークンは
ページのメモリにだけあり、サーバーには送られない。

チームの Web UI が SQL を実行するのは、提案を読んだ人が「実行」を押したときか、
「この会話では、次から自動で実行」に同意したあとである。同意は会話ごとに要り、
会話が終われば消える。人が何も書かないまま続けて実行できるのは 6 本までで、
一回の課金の上限は 10 GiB である。

`OCHAKAI_BIGQUERY_PROJECT` は、`ochakai ui` と `serve-ui` のどちらにも使われる。

- 設定すると、全員がそのプロジェクトで実行し、課金プロジェクトの欄は画面に
  出ない。利用者に要るのは、そのプロジェクトで BigQuery のジョブを作る権限
  (`roles/bigquery.jobUser`)と、読むデータへの読み取り権限だけである。
- 設定しなければ、課金先の欄が出て、利用者が自分のプロジェクトを書く。書いた
  値はブラウザごとに保存され、次からは初めから入っている。`ochakai ui` では、
  まだ何も書いていなければ、gcloud に設定されているプロジェクト
  (`gcloud config set project <ID>`)が入っている。
- `OCHAKAI_AGENT` が無くても設定できる。値は `stats` の
  `agent.bigquery_project` としてページに渡り、エージェントが off でも載る。

### 管理者

`OCHAKAI_ADMINS` に書いた管理者は、次のことができる。綴りは台帳の actor と同じ
である(設計ドキュメント [0065](spec/identity.md#記録される名前))。

- すべての concept を読み書きする。
- アクセスポリシーを編集する(`ochakai access`)。
- バンドル全体を対象にする操作(全体の export と `reembed`)を実行する。

ほかの人がエージェントと交わした会話は、管理者にも読めない。

次の操作は、管理者でなくてもできる。ディレクトリを読める人は、その部分だけを
export できる(`--prefix`)。`move` は、書き換わるものすべてに書き込み権限が
あればできる。ただし、一度でも検証された concept を動かすには、元と先の両方で
検証の権限(`may_verify`)が要る。

`stats` も管理者でなくても使える。読める範囲が限られた利用者には、その範囲の数を
返し、何を数えたかを `scope` に示す(設計ドキュメント
[0123](spec/loop.md#get-apiv1stats))。

管理者をアクセスポリシーの中で決めると、編集できる人が自分に何でも許可できて
しまうので、環境変数で決める。アクセスポリシーの行がすでにあるのに空にすると、
誰もポリシーを編集できなくなるため、起動を拒否する(設計ドキュメント
[0109](spec/identity.md#認可-ディレクトリの閲覧者と編集者))。

### 記録される名前

誰が書いたかの記録に関わる変数は三つある(設計ドキュメント
[0065](spec/identity.md#記録される名前)〜§5)。

**`OCHAKAI_DELEGATING_CALLERS`** は、ochakai を組み込んだアプリのためのもので
ある。設定しないと、アプリの利用者は全員、アプリのサービスアカウントとして記録
される。ここに書いた呼び出し元は、
`Ochakai-On-Behalf-Of: human:tanaka@example.co.jp` のように利用者の名前を送れる。
記録には必ず両方が残る(`human:tanaka@… via process:app-sa@…`)。一覧に無い
呼び出し元がこのヘッダを送ると、403 になる。

アクセスポリシーと `OCHAKAI_ADMINS` は、送られた利用者の名前で照合する。どちらかを
使うデプロイでは、ここに書いた呼び出し元は、名前を送った人の権限で読み書きできる。
[管理者](#管理者)の名前を送れば、管理者の操作もできる。信頼できるアプリだけを書く。

**`OCHAKAI_PRODUCER`** は、CLI を実行するエージェントの書き込みを、本人が手で
書いたものと見分けるためのものである。値は `Ochakai-Producer` ヘッダとして
送られ、行為者の隣に記録される(`human:tanaka@… using claude-code/2026.07`)。
行為者を置き換えることは無い。自分のソフトウェアの名前を伝えるだけなので、
認証済みなら誰でも送れる。不正な値は 400 になる。MCP では、ヘッダが無ければ
クライアントの `initialize` の情報を使う。

**`OCHAKAI_IAP_AUDIENCE`** を設定すると、ブラウザからの編集が、`process:<webui-sa>`
の代わりに、サインインした本人(`human:tanaka@… via process:<webui-sa>`)として
記録される。サーバー側の `OCHAKAI_DELEGATING_CALLERS` に、webui のサービス
アカウントも書いておく。設定したあとは、IAP が署名していないリクエストを
拒否する。

### 動作モード

`OCHAKAI_MODE` に書けるモードは一つだけで、組み合わせられない(設計ドキュメント
[0066](spec/deployment.md#姿勢-ochakai_mode))。

| 値 | 書き込み | 呼び出し元 | 用途 |
|---|---|---|---|
| 未設定 | できる | Cloud Run IAM で接続できる人を決め、名前を記録する | 通常の運用 |
| `read-only` | 全員 403 | 名前を見ずに、運用者の書き込みも断る | 参照専用、移行中の凍結 |
| `public` | 全員 403 | identity を読まず、全員 `human:anonymous` | 公開デモ、配布用の参照専用コピー |
| `dev` | できる | 認証せず、全員 `human:anonymous` | ローカル開発だけ。デプロイでは使わない |
| `sandbox` | できる | 匿名 | 公開の試用環境。運用者が定期的に復元する |

- **`read-only`**(0066 §2): MCP は書き込み系のツールを出さず、Web UI も書き込みの
  ボタンを出さない。
- **`public`**(0066 §3): `Authorization` ヘッダも委譲も無視する。手前に Cloud Run
  IAM が無いと署名を誰も検証していないので、信じると誰の名前でも使えてしまう。
  誰が書いたかを記録できないので、書き込みも断る。
- **`dev`**: `GET /api/v1/stats` が `insecure_dev: true` を返し、Web UI は全ページに
  バナーを出す。認証していないので、「人が検証した」という記録は信用できない。
- **`sandbox`**(設計ドキュメント
  [0087](spec/deployment.md)): 改善ループを試せる、ただ一つの
  公開用モードである。書いた内容は復元のときに消えるので、
  `GET /api/v1/stats` が `sandbox: true` を返し、Web UI がバナーで知らせる。

`public` と `sandbox` は、一致しなかった検索を記録しない。利用状況の
テレメトリは、どのモードでも記録する。

### 一致しなかった検索の記録

ochakai は、どの concept の言葉にも一致しなかった検索(miss)を記録し、180 日間
保存する(設計ドキュメント [0141](spec/loop.md))。埋め込みが有効なデプロイでは、ベクトル検索が近いものを返していても数える。

miss には利用者が入力した文字列がそのまま残る。残したくなければ、
`OCHAKAI_RECORD_MISSES=false` にする。`ochakai stats` は、測っていないことを示す
`misses -` を返すようになる。ほかの計測は変わらない。`OCHAKAI_MODE=public` と
`sandbox` では、この変数の値によらず記録しない。

<a id="authentication-has-no-configuration"></a>

## 認証とアクセスの範囲

デプロイに接続できる人は誰でも、すべてを読み書きできる。その代わりに省けるものは
[README の表](../README.md#what-it-refuses)にある。

Cloud Run では、IAM の検査を通ったあとに転送される呼び出し元の identity を読み、
provenance として記録する。人は `human:<email>`、サービスアカウントは
`process:<sa-email>` になる。誰が接続できるかは Cloud Run IAM で決める。
`OCHAKAI_MODE` は書き込みや名前の記録を止めるだけで、人によって扱いを変える
ことは無い。

### 読み書きできる範囲を分ける

方法は二つある。

- **デプロイを分ける。** Cloud Run のサービスと、同じ Cloud SQL インスタンスの中の
  別データベースを足す。接続(Cloud Run IAM)とデータベース(Cloud SQL IAM)の
  両方で分かれる([FAQ](faq.md#誰が読み書きできるか))。
- **アクセスポリシーを書く。** 同じバンドルの中で、ディレクトリごとに誰が
  読み、書き、検証できるかを決める(設計ドキュメント
  [0109](spec/identity.md#認可-ディレクトリの閲覧者と編集者))。部門ごとの情報を
  隠しながら、全社の用語集を検証済みのまま共有したいときに使う。
  `OCHAKAI_ADMINS` に[管理者](#管理者)を書き、`ochakai access` でポリシーの表示と
  置き換えを行う。

アクセスポリシーでは隠せないものが一つある。読める concept の本文に、隠した
concept の id が書いてあれば、その id は読める(0109 §4.1)。

### Google Cloud の外で認証する

`OCHAKAI_OIDC_ISSUER` と `OCHAKAI_OIDC_AUDIENCE` を設定すると、ochakai が Bearer
トークンの署名・発行者・audience・有効期限を自分で検証する(設計ドキュメント
[0086](spec/identity.md#自分で検証するoidc))。検証には発行者が公開
している公開鍵を使うので、secret は増えない。共有鍵系のアルゴリズムは受け付けない。

- **認可は増えない。** 発行者が認証した相手は、Cloud Run の場合と同じく、アクセス
  ポリシーが無ければすべてを読み書きできる。
- **audience は省略できない。** 確かめないと、同じ発行者がほかのサービスのために
  発行したトークンも通ってしまう。
- **記録される名前。** 発行者が verified とした email があれば人として、無ければ
  `sub` を process として記録する。
- **発行者が Google か、次の CI サービスなら、機械は名前で許可する。**
  GitHub Actions、GitLab.com、Buildkite、HCP Terraform、CircleCI の共通の発行者
  (`https://oidc.circleci.com`)が当たる。どれも、誰のサービスアカウントや CI の
  ジョブにも、頼まれたとおりの audience でトークンを出す。
  `OCHAKAI_DELEGATING_CALLERS` か `OCHAKAI_ADMINS` に書いていない機械は 401 に
  なる。email の無い JWT も機械とみなす。どちらの権限も渡したくない機械には、
  Cloud Run IAM で守るデプロイを呼ばせる。ほかにも、契約者の誰にでも好きな
  audience でトークンを出す発行者は、ここに設定しない。
- **検索は字句検索だけになる。** メタデータサーバーが無いので、埋め込みは自動では
  有効にならない。埋め込みに使えるのは Vertex AI だけである。
- **併用できない設定。** `OCHAKAI_MODE=dev`・`public`・`sandbox` は identity を
  読まないので、一緒に設定すると起動エラーになる。`OCHAKAI_DELEGATING_CALLERS=*` も
  同じで、認証された誰もが、ほかの人の名前を使えてしまう。

トークンは `Authorization` ヘッダだけから読む(設計ドキュメント
[0121](spec/identity.md))。そのため、Cloud Run IAM の
後ろでも使える。その場合は、接続できる人を IAM で、誰であるかを発行者で確かめる。
クライアントは Google のトークンを `X-Serverless-Authorization` に、発行者の
トークンを `Authorization` に入れる。`X-Serverless-Authorization` しか無い
リクエストは、理由を示して 401 になる。OIDC を使わない Cloud Run のデプロイでは、
Google が検証した `X-Serverless-Authorization` を優先して読む。

発行者に `https://accounts.google.com`(Google Workspace)を書くと、JWT でない
Google のアクセストークンも使える。Claude のコネクタがこの形で接続する(設計
ドキュメント
[0151](spec/identity.md#mcp-クライアントに行き先を教える))。
Google の tokeninfo に問い合わせて、この OAuth クライアントに発行されたこと、
期限内であること、email が確認済みであることを確かめ、結果を最長 5 分保存する。
`/mcp` の 401 には、発行者と `scope="openid email"` が入る。

### デプロイの手順

費用を抑えたデプロイ(月 $10 程度)の手順は、
[deploy/cloudrun/README.md](../deploy/cloudrun/README.md) にある。org-policy に
よるガードレール、private IP、最後のパスワードの廃止などをまとめた、セキュリティ
強化のチェックリストも載っている。
