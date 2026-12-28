# デプロイの姿勢と環境変数

デプロイの構成、公開のしかた(姿勢)、ochakai が読む環境変数。設定は一語で
書けるようにし、間違えたら起動を止める。人の手を借りずに自分で構築できる
こと(No FDE、G1)がこの領域の目的である。

## 構成

- **`ochakai serve`** がサーバー本体(REST・MCP)で、Cloud Run と Cloud SQL
  (PostgreSQL)に置く。データベースへは `OCHAKAI_DB_IAM_AUTH` で Cloud SQL
  IAM 認証を使い、パスワードを使わない。
- **`ochakai serve-ui`** がチーム向けの Web UI で、`serve` の前に置く別の
  Cloud Run サービスである(`OCHAKAI_URL` に `serve` の URL を書く)。IAP を
  前に置けば本人の身元が伝わる([identity.md](identity.md))。一人で使う
  なら手元の **`ochakai ui`** で足りる。
- 推奨の構築方法は `deploy/terraform` で、費用は月 10 ドル程度から。
  `terraform apply` を二回実行し、そのあいだにスキーマの初期化を一度だけ手で
  行う。`deploy/cloudrun` はその元になった gcloud の手順で、両者が食い違えば
  後者が正である。
- 起動時にマイグレーションを流す(一方向で、戻せない)。

## 姿勢: `OCHAKAI_MODE`

姿勢は、**呼び出し元を特定するか**と**書き込めるか**の組み合わせで決まる。
互いに排他なので、一語で指定する。

| `OCHAKAI_MODE` | 特定する | 書ける | 用途 |
|---|---|---|---|
| 未設定 | する | できる | 通常のデプロイ。誰がアクセスできるかは Cloud Run IAM(OIDC を設定したときは ochakai の検証)で決まる |
| `read-only` | する | できない | 参照専用・凍結・監査のあいだ |
| `public` | しない | できない | 公開の読み取り専用デモ |
| `sandbox` | しない | できる | 書き戻しを試せる公開デモ。定期的に消える |
| `dev` | しない | できる | 手元の開発だけ。デプロイに使わない |

- **読めない綴りは起動エラー**にし、既定にはしない。
- **`read-only`** は書き込みをサービス層の一か所で断る。REST は 403 を
  返し、`/api/v1` の全応答に `Ochakai-Read-Only: true` を付ける。MCP は書き込みの
  ツールを**登録しない**。Web UI は書くボタンを出さない。CLI の `whoami` は
  読み取り専用であることを表示する。利用の記録は、サーバー自身の観測
  なので続ける。
- **`public`** はヘッダを読まず、全員を `human:anonymous` とし、401 を
  返さない。公開したサービスではトークンが検証されないためである。
  書き込みを断り、ミスを記録しない。Terraform が `allUsers` を許すのは
  `public` と `sandbox` だけである。自分で検証する(OIDC)デプロイを公開
  invoke にするときは、`deploy/cloudrun` の手順に従う。
- **`sandbox`** は匿名で書き込める。運用者が定期的に復元する(ochakai は
  復元しない)。**書いたものが消えることを、利用者に必ず知らせる。**
  `GET /api/v1/stats` は `sandbox: true` を返し、Web UI は全ページに
  バナーを出し、MCP の instructions はエージェントにそれを伝える。ミスは
  記録しない。
- **`dev`** は認証を切った手元用で、委譲ヘッダは読む(統合を手元で試せる
  ように)。
- `public`・`sandbox`・`dev` は `OCHAKAI_OIDC_ISSUER` と組み合わせられない。
  `public`・`sandbox` ではデータエージェントを有効にできない。

## 環境変数

ochakai が読むのは次の 18 個で、それぞれの意味は
[configuration.md](../configuration.md) にある。

| 変数 | 領域 |
|---|---|
| `OCHAKAI_DATABASE_URL` / `OCHAKAI_DB_IAM_AUTH` / `PORT` | 接続 |
| `OCHAKAI_MODE` | 姿勢(上) |
| `OCHAKAI_OIDC_ISSUER` / `OCHAKAI_OIDC_AUDIENCE` / `OCHAKAI_DELEGATING_CALLERS` / `OCHAKAI_IAP_AUDIENCE` / `OCHAKAI_ADMINS` | [identity.md](identity.md) |
| `OCHAKAI_EMBEDDINGS` | [search.md](search.md) |
| `OCHAKAI_GCS_BUCKET` | [okf.md](okf.md)(無ければファイルは PostgreSQL) |
| `OCHAKAI_RECORD_MISSES` | [loop.md](loop.md) |
| `OCHAKAI_AGENT` / `OCHAKAI_OAUTH_CLIENT_ID` / `OCHAKAI_BIGQUERY_PROJECT` | [architecture.md](architecture.md) |
| `OCHAKAI_URL` / `OCHAKAI_PRODUCER` / `NO_COLOR` | CLI |

**値か名前を間違えると、起動を止める。**

- 値: 姿勢・埋め込み・エージェント・管理者・委譲の呼び出し元の綴りや、
  `true` / `false` 以外の真偽値など、読めない値は起動エラーにする。`false` の
  つもりの綴りが既定と解釈され、記録や課金が続くようなことを防ぐ。
- 名前: `OCHAKAI_` で始まり ochakai が読まない変数が一つでもあれば、
  `serve` と `serve-ui` は起動しない。エラーには、見つかった変数の全部と、
  読む変数の一覧を出す。一文字違いで無視されている設定や、廃止された後も
  残った古い変数に、ほかでは気づけないためである。Cloud Run では、起動に
  失敗したリビジョンにトラフィックが移らず、前のリビジョンが動き続ける。
- 例外として起動を許すのは、テストの harness が使う `OCHAKAI_TEST_*` と、
  ochakai が配る Go 以外のプログラムが読む名前(`config.KnownElsewhere`)
  だけである。後者は、呼び出しフックの `OCHAKAI_RECALL_LIMIT` と、BigQuery
  の job の `OCHAKAI_ID_TOKEN`。読む変数の一覧(`config.Known`)は、
  ソースの `os.Getenv` と突き合わせて検査する。
- `PORT` と `NO_COLOR` は ochakai 固有の名前ではないので、この検査の対象に
  しない。
- CLI のコマンドは検査しない(`OCHAKAI_URL` の間違いはすぐ分かる)。

## 退けた案と戻す条件

- **姿勢をブールの組み合わせ・CLI フラグ・設定ファイルで指定すること、実行時に
  切り替えること。** 矛盾した組み合わせを書けてしまい、設定する場所が増え、
  サーバーを呼べる人が制限を外せてしまう。
- **`read-only` を安全機構とみなすこと、呼び出し元やエントリごとの
  read-only。** `read-only` は運用上の姿勢である。アクセスを守るのは
  Cloud Run IAM、人ごとの違いを決めるのは付与([identity.md](identity.md))
  である。
- **`dev` を、公開して書き込めるデプロイに使うこと。** `dev` は委譲を読む
  ので、誰でも好きな名前で書けてしまう。書き込める公開デモには `sandbox` を
  使う。
- **sandbox の復元や書き込みの期限を ochakai で管理すること、匿名の書き手に
  session id を付けること。** 復元は運用者が定期実行する。session id は誰でも
  作れるので、誰が書いたかは分からない。
- **読めない値を既定とみなすこと、名前の間違いを警告で済ませること。** 運用者が
  見るのは動いているサービスで、起動ログではない。
- **廃止した名前の一覧や猶予を設けること。** 一覧では打ち間違いを検出できない。
  起動時のエラーに名前が出るので、猶予が無くても気づける。
- **レート制限、監査ログ。** 前段(Cloud Run、Cloud Armor)で行う。

## 関連

変数の数え方は [surface.md](../surface.md) の ENV。
