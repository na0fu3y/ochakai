# ochakai を Cloud Run + Cloud SQL にデプロイする

推奨するのは、組織の中の人だけが接続でき、トークンやパスワードの管理が
要らない構成である。接続できる人は Cloud Run の IAM で決める。ochakai は
誰が何をしたか(provenance)を記録する。既定では、接続できる人は全員が
すべてを読み書きできる。必要なのはコンテナイメージ一つとデータベース一つで、Cloud Run は使われていない
あいだ停止し(scale-to-zero)、Cloud SQL は最小のインスタンスで足りる。

**コスト(概算、us-central1):**

| コンポーネント | 構成 | 月額 |
|---|---|---|
| Cloud SQL | `db-f1-micro`(shared core)、10 GB SSD、単一ゾーン、バックアップ無し | ~$9–10 |
| Cloud Run | リクエスト従量課金、`min-instances=0` | アイドル時 ~$0 |
| Vertex AI embeddings(既定で on、§4) | `gemini-embedding-2`(`global`)、トークン従量課金 | このガイドの規模では数セント |

料金のほとんどは Cloud SQL である。アジアのリージョン(例:
`asia-northeast1`)はやや高いので、レイテンシの要件に合わせて選ぶ。
取り壊しのコマンドは末尾にある。

**推奨: [deploy/terraform](../terraform) で立ち上げる。** §1–§4b と、
web UI、デモの構成を、二回の `terraform apply` と、そのあいだの手作業ひとつ
(スキーマの bootstrap)で作れる。変更を diff としてレビューでき、環境ごとに同じものを
作れ、取り壊しも Terraform でできる。

このガイドは、各リソースの設定の理由を説明する。コマンドを一つずつ手で
実行したいときも、こちらを使う。読むところは目的で変わる。

- **これから立てる**: このページの §1–§5、§5d、§9。
- **すでに動いている**: [運用ガイド](../../docs/guides/operating.md)。
  バックアップと復元、hardening、team web UI、公開デモ、監視、capacity、
  org-policy によるガードレール、アップグレード。
- **自分の製品に組み込む**:
  [REST 統合ガイド](../../docs/guides/rest-integration.md)。§5c の内容に
  あたる認証と delegated provenance、同時書き込みの扱いなど、REST API を
  呼ぶアプリケーションに必要なこと。

## 1. 前提条件

手元に次のツールを用意する。

- `gcloud`: `gcloud auth login` で認証しておく。
- [Go toolchain](https://go.dev/dl/): `go run` と `go install`(§5)に使う。
- [`cloud-sql-proxy`](https://cloud.google.com/sql/docs/postgres/sql-proxy)
  と `psql`: 一度だけ行うデータベースの設定(§3)に使う。
- `openssl`: admin のパスワード(§2)を作る。
- [`gh` CLI](https://cli.github.com)(任意): 下でバージョンを調べるのに
  使う。

```sh
export PROJECT_ID=<your-project>
export REGION=us-central1
gcloud config set project $PROJECT_ID
gcloud services enable run.googleapis.com sqladmin.googleapis.com \
  sql-component.googleapis.com artifactregistry.googleapis.com
```

Cloud Run は ghcr.io から直接イメージを pull できない。そこで、GHCR を
プロキシする Artifact Registry の**リモートリポジトリ**を作る。レイヤーは
最初の pull でキャッシュされる。イメージの digest は GHCR のものと同じなので、
GHCR の attestation(`gh attestation verify`)も、動かすイメージの検証に
そのまま使える。

```sh
gcloud artifacts repositories create ghcr \
  --repository-format=docker \
  --mode=remote-repository \
  --remote-docker-repo=https://ghcr.io \
  --location=$REGION

export VERSION=$(gh release view --repo na0fu3y/ochakai --json tagName -q .tagName | tr -d v)
export IMAGE=$REGION-docker.pkg.dev/$PROJECT_ID/ghcr/na0fu3y/ochakai:$VERSION
```

`:latest` ではなくバージョンを固定する。更新するときは、番号を変えて
デプロイし直す。`gh` CLI が無ければ
[リリースページ](https://github.com/na0fu3y/ochakai/releases)で番号を調べ、
手で設定する: `export VERSION=0.37.0`。

このガイドは 0.9.0 以降を前提にしている。それより前のリリースは
[retract](https://go.dev/ref/mod#go-mod-file-retract) 済みで、サポート
しない。動かしている場合は、§8 からアップグレードの手順を確認する。

## 2. データベースを作る(最安構成)

```sh
gcloud sql instances create ochakai \
  --database-version=POSTGRES_17 \
  --edition=enterprise \
  --tier=db-f1-micro \
  --region=$REGION \
  --storage-size=10 \
  --storage-type=SSD \
  --no-storage-auto-increase \
  --no-backup \
  --database-flags=cloudsql.iam_authentication=on

gcloud sql databases create ochakai --instance=ochakai

# admin user for local import/maintenance only — its password never
# reaches Cloud Run (the service itself connects passwordless, §3)
export DB_PASSWORD=$(openssl rand -hex 24)
gcloud sql users create ochakai --instance=ochakai --password=$DB_PASSWORD
```

補足:

- インスタンスの作成には 10–15 分かかる。
- `--no-backup` は、この例の費用を抑えるために付けている。失って困る
  データを入れるなら、
  `gcloud sql instances patch ochakai --backup-start-time=03:00` で
  バックアップを有効にする。`patch` に `--backup` というフラグは無く、
  開始時刻を指定すると有効になる。
- Cloud SQL の API で作ったユーザーは `cloudsqlsuperuser` のメンバーに
  なり、拡張を作成できる。この admin ユーザーもそうである。ochakai を
  動かすサービスアカウントには、どちらも与えない(§3)。
- **公開 IP について**: 公開 IP はあるが、インターネットから直接は接続
  できない。authorized-networks のリストが空(既定)なら、直接の接続は
  拒否される。接続できるのは Cloud SQL コネクタ経由だけで、IAM チェック
  (`cloudsql.instances.connect`)と mTLS のあとに、データベース認証がある。
  手元からの admin アクセス(§3 の SQL、§6 の保守)にも、同じコネクタ経路を
  使う [`cloud-sql-proxy`](https://cloud.google.com/sql/docs/postgres/sql-proxy)
  を使う。リストへの追加は要らないので、空のままにしておく。公開
  エンドポイント自体を無くす方法は §2b にある。

### 2b. 任意の hardening: private IP のみにする

短い試用で終わらないなら、公開 IP を無くすことを勧める。追加の費用は
かからない。コマンドと、手元からの admin アクセスがどう変わるかは、運用
ガイドの [Hardening](../../docs/guides/operating.md#hardening) にある。

### 2c. 既存のインスタンスを使う

企業では、新しいインスタンスを作らず、既存の PostgreSQL インスタンスに
database を一つ足すことが多い。その場合は §2 を飛ばし、次の二つを実行して
から §3 に進む。§3 以降のインスタンスの接続名は、既存のものに読み替える。

```sh
gcloud sql instances patch <instance> --database-flags=cloudsql.iam_authentication=on
gcloud sql databases create ochakai --instance=<instance>
```

- `--database-flags` は、フラグの一覧を**すべて置き換える**。インスタンスに
  すでにフラグがあるなら、同じコマンドに全部書く。
- フラグを変更すると**インスタンスが再起動する**ので、同居している
  データベースのメンテナンス時間に行う。すでに on なら、この patch は
  要らない。
- §2 の admin ユーザーは作らなくてよい。§3 の bootstrap SQL は、既存の
  管理者ユーザーで実行できる。
- インスタンスが **private IP のみ**なら、§3 の `gcloud run deploy` に
  `--network=<vpc> --subnet=<subnet>` を足し、Cloud Run を同じ VPC に
  入れる(Direct VPC egress)。足さないと Cloud SQL コネクタがタイムアウト
  する(§7)。フラグの意味は運用ガイドの
  [Hardening](../../docs/guides/operating.md#hardening) にある。

<a id="3-deploy-cloud-run-dedicated-identity-passwordless-org-restricted"></a>

## 3. Cloud Run をデプロイする(専用の identity、パスワードレス、組織限定)

ochakai 専用のサービスアカウントを作り、**IAM データベース認証**で
データベースにログインさせる。パスワードの代わりに、接続のたびに取得する
短命の IAM トークンを使うので、データベースのパスワードをデプロイに置かずに
済む。

```sh
gcloud iam service-accounts create ochakai-run --display-name="ochakai service"
export SERVICE_ACCOUNT=ochakai-run@$PROJECT_ID.iam.gserviceaccount.com

gcloud projects add-iam-policy-binding $PROJECT_ID \
  --member=serviceAccount:$SERVICE_ACCOUNT --role=roles/cloudsql.client
gcloud projects add-iam-policy-binding $PROJECT_ID \
  --member=serviceAccount:$SERVICE_ACCOUNT --role=roles/cloudsql.instanceUser

# database principal for the service account (note: no .gserviceaccount.com)
export DB_SA_USER=ochakai-run@$PROJECT_ID.iam
gcloud sql users create $DB_SA_USER --instance=ochakai --type=cloud_iam_service_account
```

次に、このサービスアカウントが使えるようにデータベースを準備する。行うのは
一度だけである。admin ユーザーとして、
`cloud-sql-proxy $PROJECT_ID:$REGION:ochakai --port 55432` と
`psql "host=localhost port=55432 dbname=ochakai user=ochakai"` で接続する。
パスワードは §2 の `$DB_PASSWORD` である。

拡張をここで作っておくので、ochakai の実行時に強い権限は要らない。起動時の
マイグレーションにある `CREATE EXTENSION IF NOT EXISTS` は、拡張があれば
権限なしで飛ばされる。ほかに与えるのはオブジェクトごとの権限だけで、
サービスアカウントを **`cloudsqlsuperuser` にもほかの role のメンバーにも
しない**。

```sql
CREATE EXTENSION IF NOT EXISTS pg_trgm;  -- replayed history only: 0001 and 0016
                                         -- build a trigram index that 0036 drops.
                                         -- No query has read it since
CREATE EXTENSION IF NOT EXISTS vector;   -- for §4's semantic search, which is on
                                         -- by default; Cloud SQL's pgvector is not
                                         -- a trusted extension, hence admin-created
GRANT USAGE, CREATE ON SCHEMA public TO "ochakai-run@<PROJECT_ID>.iam";
GRANT ALL ON ALL TABLES IN SCHEMA public TO "ochakai-run@<PROJECT_ID>.iam";
GRANT ALL ON ALL SEQUENCES IN SCHEMA public TO "ochakai-run@<PROJECT_ID>.iam";
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT ALL ON TABLES TO "ochakai-run@<PROJECT_ID>.iam";
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT ALL ON SEQUENCES TO "ochakai-run@<PROJECT_ID>.iam";
```

§2 の admin ユーザーを作らない場合や、組織が Cloud SQL の公開 IP を禁じて
いて手元の `cloud-sql-proxy` から接続できない場合は、同じ SQL をファイルに
して GCS に置き、
`gcloud sql import sql ochakai gs://… --database=ochakai --user=postgres`
で Cloud SQL に実行させる。手元からの接続もパスワードも要らない。手順は
[Terraform モジュールの README](../terraform/README.md) の「使い方」の 3 に
ある。

専用のサービスアカウントと `OCHAKAI_DB_IAM_AUTH`(パスワードを使わない
データベース接続)を指定して非公開でデプロイし、そのあと組織に呼び出しを
許可する。

```sh
gcloud run deploy ochakai \
  --image=$IMAGE \
  --region=$REGION \
  --service-account=$SERVICE_ACCOUNT \
  --no-allow-unauthenticated \
  --min-instances=0 --max-instances=1 \
  --cpu=1 --memory=512Mi \
  --add-cloudsql-instances=$PROJECT_ID:$REGION:ochakai \
  --set-env-vars="OCHAKAI_DB_IAM_AUTH=true" \
  --set-env-vars="OCHAKAI_DATABASE_URL=postgres:///ochakai?host=/cloudsql/$PROJECT_ID:$REGION:ochakai&user=$DB_SA_USER"

gcloud run services add-iam-policy-binding ochakai --region=$REGION \
  --member=domain:your-org.example --role=roles/run.invoker

export OCHAKAI_URL=$(gcloud run services describe ochakai --region=$REGION --format='value(status.url)')
```

**最初のデプロイで起動時のマイグレーションが終わったら、もう一度だけ SQL を
実行する。** マイグレーションが作るテーブルの所有者は、ochakai の
サービスアカウントになる。import も API 経由なので、admin が所有するものは
できない。admin ユーザーで保守や ad-hoc な SQL を実行できるように、
サービスアカウントの role を与える。上と同じ方法で、§2 の `$DB_PASSWORD` を
使って接続し直す。

```sql
GRANT "ochakai-run@<PROJECT_ID>.iam" TO "ochakai";
```

この構成の要点:

- **サービスに接続できる人は Cloud Run IAM で決まる。** 接続できるのは、
  組織のメンバーと、`roles/run.invoker` を付与したサービスアカウントである。
  匿名のリクエストには、コンテナに渡る前に Google が 401 を返す。ochakai は
  呼び出した人の identity を provenance として記録する。くわしくは
  [要件と設定](../../docs/configuration.md#authentication-has-no-configuration)
  にある。
- **このサービスを、誰でも呼び出せる(`allUsers`)ようにしてはいけない。**
  ochakai が読む identity ヘッダーは、Cloud Run の IAM チェックを通った
  リクエストでなければ信用できない。例外は次の二つだけである。
  - identity を一切読まないデプロイ(§5d の公開デモとサンドボックス)
  - トークンを自分で検証するデプロイ(`OCHAKAI_OIDC_ISSUER`、§5e の Claude の
    コネクタ)。Cloud Run のチェックに頼らず、すべての呼び出しのトークンを
    ochakai が検証する。
- `allUsers` への付与が要らないので、Domain Restricted Sharing の org
  policy(`iam.allowedPolicyMemberDomains`)を有効にしたまま使える。この
  ポリシーは有効にしておくことを勧める。
- `OCHAKAI_DB_IAM_AUTH` を使うと、`OCHAKAI_DATABASE_URL` にパスワードが
  入らず、環境変数に秘密情報が残らない。代わりにパスワード認証を使う
  なら、URL は `--set-secrets` で Secret Manager に置く。
- 発行、保存、ローテーションの要る秘密情報は無い。クライアントは自分の
  Google の identity で、ochakai は自分のサービスアカウントで認証する。

動作は [Cloud Run proxy](https://cloud.google.com/sdk/gcloud/reference/run/services/proxy)
経由で確認する。直接の `curl` は IAM に拒否される。

```sh
gcloud run services proxy ochakai --region=$REGION --port=8787 &
curl http://localhost:8787/health
```

`/healthz` ではなく `/health` を使う。`run.app` の URL では、`/healthz` への
リクエストに Google Frontend が 404 を返し、アプリには渡らない。

<a id="4-hybrid-semantic-search-vertex-ai-on-by-default"></a>

## 4. ハイブリッドなセマンティック検索(Vertex AI、既定で on)

セマンティック検索を使うには、API を有効にし、サービスアカウントに
`roles/aiplatform.user` を付ける。ochakai の側に設定する変数は無い。

```sh
gcloud services enable aiplatform.googleapis.com

gcloud projects add-iam-policy-binding $PROJECT_ID \
  --member=serviceAccount:$SERVICE_ACCOUNT --role=roles/aiplatform.user   # ochakai-run SA from §3
```

Cloud Run 上の ochakai は、自分のプロジェクトをメタデータサーバーから読み、
セマンティック検索を有効にする(設計ドキュメント 0147)。認証には
サービスアカウントの ADC を使うので、API キーは要らない。role が無いと
Vertex AI を呼べない。ochakai は起動時に小さな埋め込みを一つ試し、失敗すれば
ログに一行出して、字句検索だけで動く。

使わない理由が無ければ付けておく。特に日本語のナレッジベースでは付けた
ほうがよい。字句検索が見つけるのは、質問と同じ語が書いてある concept だけで
ある。付けると、次の起動で ochakai が pgvector のテーブルを作り、検索は
ハイブリッド(字句 + ベクトル)になる。そのあと Vertex AI が使えなく
なっても、字句だけで検索を続ける。

このガイドで新しく作るベースは、`gemini-embedding-2` を **`global`** で使い、
画像と PDF も中身で検索できる。**本文と検索クエリは、このサービスの
リージョンではなく `global` の Vertex AI に送られる**(同 §1.2)。リージョン内に
留めたいなら、下の resource name で `gemini-embedding-001` とリージョンを
指定する。v0.29.0 以前に作ったベースは、何もしなければ
`gemini-embedding-001` をサービスのリージョンで使い続ける。

使わないなら、role を付けないでおく。Vertex AI は呼ばれず、課金も無い。
または、次のように明示する。

```sh
gcloud run services update ochakai --region=$REGION \
  --update-env-vars=OCHAKAI_EMBEDDINGS=off
```

`--set-env-vars` ではなく `--update-env-vars` を使う。`--set-env-vars` は
すべての環境変数を**置き換える**ので、`OCHAKAI_DATABASE_URL` が消える。

ochakai は既定で書き込みを制限しないので(設計ドキュメント 0065 §1)、**サービスに
接続できる人なら誰でも、書き込みによって Vertex AI の呼び出しを発生させられる**。
人が手入れするナレッジベースの規模なら、費用は数セントである。

別のモデル、リージョン、プロジェクトを使うときも、同じ変数に Vertex AI の
モデル resource name を書く。たとえば、テキストをサービスのリージョンに
留めるには次のようにする。

```sh
gcloud run services update ochakai --region=$REGION \
  --update-env-vars=OCHAKAI_EMBEDDINGS=projects/$PROJECT_ID/locations/$REGION/publishers/google/models/gemini-embedding-001
```

この書き方をすると、セマンティック検索が**必須**になり、権限やモデルが
無ければ起動しない。Vertex AI の一時的な障害のときは、字句検索だけで起動する。

画像や PDF の検索と、`ochakai reembed` は
[環境変数](../../docs/configuration.md#environment-variables)にある。
`ochakai reembed` は、role の付与前やモデルの変更前に読み込んだベースを
埋め込み直すコマンドである。モデルを変えたときに既存のデータベースが
どうなるかは、運用ガイドの
[Upgrades](../../docs/guides/operating.md#upgrades) にある。

## 4b. ファイルを GCS に置く(任意)

画像や PDF が多いなら、バケットを用意して `OCHAKAI_GCS_BUCKET` を設定する。
設定しなければ、ファイルの実体は Postgres に入る(1 オブジェクト 5 MiB
まで)。設定しても、メタデータとリビジョンは Postgres に残る。認証には
サービスアカウントの ADC を使い、キーは要らない。バケットはあとからでも
設定でき、それまでに Postgres に入れたファイルは、そのまま Postgres から
読まれる。

```sh
gcloud storage buckets create gs://$PROJECT_ID-ochakai-blobs \
  --location=$REGION --uniform-bucket-level-access --public-access-prevention

gcloud storage buckets add-iam-policy-binding gs://$PROJECT_ID-ochakai-blobs \
  --member=serviceAccount:$SERVICE_ACCOUNT --role=roles/storage.objectUser  # ochakai-run SA from §3

gcloud run services update ochakai --region=$REGION \
  --update-env-vars=OCHAKAI_GCS_BUCKET=$PROJECT_ID-ochakai-blobs
```

ファイルの実体は `blob/<sha256>` という名前でバケットに入る。ファイルの削除や
purge のあと、どこからも参照されなくなった実体は、バケットからも消える
([同時実行と削除](../../docs/spec/concurrency.md))。

**0.8.x 以下で添付ファイルがあり、バケットを設定していない場合の
アップグレード**: まず 0.8.x のリリースを、`OCHAKAI_GCS_BUCKET` を設定して
一度動かす。起動時の backfill が、Postgres にある添付ファイルの中身を
バケットへ移す。0.9.0 以降に backfill は無く、中身が Postgres に残っていると
migration 0009 が止まる。このときサービスは対処方法を表示して起動に失敗し、
データは失われない。移行すると bytea 列は無くなるので、バケットに対応
しないバイナリや、バケットの無い設定では添付ファイルを読めない。移行後は、
変数を設定したままにしておく。

<a id="4c-optional-the-data-agent"></a>

## 4c. 任意: データエージェント

Web UI に「エージェント」タブを出し、Claude Code を使っていない人もナレッジに
ついて質問できるようにする(設計ドキュメント
[0142](../../docs/spec/architecture.md#データエージェント))。
**既定は off で、設定できるのは運用者だけである。** 利用者の画面に設定の欄は
出ない。必要なのは①だけで、②と③は使い方に合わせて足す。

**① エージェントを入れる。** モデルを指定する。Vertex AI はサービス
アカウントが呼ぶので、先に §4 の二つのコマンド(API の有効化と
`roles/aiplatform.user`)を済ませておく。勧めるモデルは `gemini-3.8-flash`
である。`global` にしか無いので、場所を含む resource name で指定する。

```sh
gcloud run services update ochakai --region=$REGION \
  --update-env-vars=OCHAKAI_AGENT=projects/$PROJECT_ID/locations/global/publishers/google/models/gemini-3.8-flash
```

質問と、エージェントが読んだ concept は、`global` の Vertex AI で処理される。
サービスのリージョンに留めたいなら、そのリージョンで使えるモデルを id だけで
指定する(asia-northeast1 なら `OCHAKAI_AGENT=gemini-2.5-flash`)。id だけの
モデルは、このサービスのリージョンで動く。そこに無いモデルを指定すると
ochakai は起動せず、直前のリビジョンが動き続ける。どのモデルがどこで使えるかは
[環境変数](../../docs/configuration.md#environment-variables)の
`OCHAKAI_AGENT` の行にある。

これで、エージェントはナレッジを読んで答え、数字が必要な質問には SQL を
**提案する**。サーバーは SQL を実行しない。実行するのは質問した人である。
**手元の `ochakai ui` からは、そのまま実行できる。** プロキシがその人の
gcloud の identity で BigQuery を呼ぶ。先に BigQuery で dry run し、
**SELECT だと確かめられたものだけ**を実行する。課金の上限(10 GiB)も
プロキシが付ける。OAuth の登録は要らず、どのポートで開いても動く。

**② チームの Web UI からも実行できるようにする。** §5b の serve-ui では、
ページが利用者を Google にサインインさせ、`bigquery.readonly` のトークンで
BigQuery を直接呼ぶ。これを設定しないと、serve-ui の利用者は、提案された
SQL を自分で実行して結果を貼ることになる。必要な OAuth クライアントは
**コンソールでしか作れない**(gcloud にも Terraform にも、この種類を作る
機能は無い)。

1. コンソールの **Google Auth Platform** で同意画面(ブランディング)を
   作る。組織の Workspace があるなら、対象を**内部**にする。組織の外に
   開くと、BigQuery のスコープに Google の審査が要ることがある。
2. **クライアント** → 種類「**ウェブ アプリケーション**」で作り、§5b の
   serve-ui のオリジンを二か所に登録する。
   - 承認済みの JavaScript 生成元: `https://ochakai-webui-….run.app`
   - 承認済みのリダイレクト URI: 同じオリジンに `/oauth.html` を付けたもの
3. クライアント ID(`…apps.googleusercontent.com`、secret ではない)を
   設定する。

```sh
gcloud run services update ochakai --region=$REGION \
  --update-env-vars=OCHAKAI_OAUTH_CLIENT_ID=123-abc.apps.googleusercontent.com
```

このクライアントは、ホームの「⋯」にある「BigQuery から取り込む」(データセットの
スキーマからテーブルの draft を作る)でも使う。取り込みにモデルは
要らないので、**エージェントを入れないデプロイでも、この手順だけで
使える**([0148](../../docs/spec/seeding.md))。

**③ 課金するプロジェクトを決める。** 決めておかないと、ページに「課金する
プロジェクト」の欄が実行のたびに出て、利用者が自分のプロジェクト ID を書く
ことになる。gcloud を使わない人はその ID を知らないことが多い。設定すると
欄は消える。利用者がすることは、serve-ui なら初回の実行で Google の同意画面を
一度通すことだけ、`ochakai ui` なら何も無い。

```sh
BQ_PROJECT=analytics-billing   # クエリの課金先
gcloud run services update ochakai --region=$REGION \
  --update-env-vars=OCHAKAI_BIGQUERY_PROJECT=$BQ_PROJECT

# 利用者がそこでジョブを作れるように(読むデータへの閲覧権限は、データの持ち主の付与のまま)
gcloud projects add-iam-policy-binding $BQ_PROJECT \
  --member=domain:your-org.example --role=roles/bigquery.jobUser
```

一回のクエリの課金は 10 GiB で止まる。読めるデータは、利用者本人の権限で
決まる。結果の行はサーバーとモデルを通るが、どこにも保存されない(0142 §4,
§6)。Terraform では `agent_model` / `agent_oauth_client_id` /
`agent_bigquery_project` に同じ値を設定する。`enable_webui` も使うと、
`webui_iap_members` に `roles/bigquery.jobUser` が付与される。

## 5. ナレッジを読み込み、Claude Code を接続する

API で concept を一つ登録してみる。CLI は gcloud のログインから Google ID
トークンを取得するので、Cloud SQL proxy も authorized network も要らない。
`$OCHAKAI_URL` は §3 で設定してある。

```sh
curl -fsSL "https://raw.githubusercontent.com/na0fu3y/ochakai/v$VERSION/examples/golden-query.md" | \
  go run github.com/na0fu3y/ochakai/cmd/ochakai@latest put queries/monthly-revenue
```

自分のテーブルを入れるなら
[examples/bigquery-catalog](../../examples/bigquery-catalog) を使う。初日の
手順と、取り込みの job、実行結果が正しいかを判定する attester がある。
job と attester のコードはファイルとしてバンドルに入っていて、バケットの無い
インスタンスでは Postgres に置かれる。

Claude Code など、シェルを使えるエージェントも同じ URL につなぐ。上の CLI の
実行が通っていれば、proxy 無しで認証できている。README の
[Connect an agent](../../README.md#connect-an-agent) と同じ、推奨の方法である。

```sh
go install github.com/na0fu3y/ochakai/cmd/ochakai@latest
ochakai use $OCHAKAI_URL
```

Claude Code の中で MCP ツールを使いたいなら、代わりに
`claude mcp add ochakai -- ochakai mcp-stdio` を実行する。このブリッジにも
proxy は要らない。`gcloud auth login` と、`PATH` にある `ochakai` が必要で
ある([MCP クライアントを繋ぐ](../../docs/guides/mcp-clients.md#what-the-bridge-needs))。

REST API は、§3 と同じ
[Cloud Run proxy](https://cloud.google.com/sdk/gcloud/reference/run/services/proxy)
経由で確認する。

```sh
gcloud run services proxy ochakai --region=$REGION --port=8787 &
curl "http://localhost:8787/api/v1/search?q=revenue"
```

## 5b. 任意: IAP の後ろの team web UI

Go の CLI を使えない人がブラウザから使うなら、web UI をデプロイする。web UI は
`serve` に含まれず、**別のサービス**として
[Identity-Aware Proxy](https://cloud.google.com/iap/docs/enabling-cloud-run)
の後ろで動く。コマンドは運用ガイドの
[The team web UI](../../docs/guides/operating.md#the-team-web-ui) にある。
サービスアカウントではなく、ブラウザを使っている本人を記録する設定も
そこにある。

## 5c. 任意: 多くの人に使わせるアプリケーション(delegated provenance)

データ分析のチャットアプリや、web フロントエンドのある社内エージェントなど、
自分の製品に ochakai を組み込むときは、provenance の設定が要る。
アプリケーションは*自分の*サービスアカウントで Cloud Run に接続するので、
そのままでは、どの利用者が書いた concept も、その一つの identity で記録
される。

二つのコマンドで行う設定と、認証、delegated provenance、`Ochakai-Producer`、
安全な同時書き込みなど、組み込みに必要なことは
[REST API を自分のサービスに組み込む](../../docs/guides/rest-integration.md)
にある。

<a id="5e-optional-the-claude-connector"></a>

## 5e. 任意: Claude のコネクタ(Google Workspace でサインイン)

claude.ai、Claude Desktop、Cowork から、**本人の Google のサインインで**
ochakai のナレッジを読めるようにする(設計ドキュメント
[0151](../../docs/spec/identity.md#mcp-クライアントに行き先を教える))。
質問に答えるのは Claude である。BigQuery も、Claude が自分のコネクタを使い、
本人として実行する。OAuth クライアントの secret は Claude の組織設定に入れ、
ochakai には渡さない。

**Claude Desktop だけで使うなら、サービスを公開しなくてよい。** 手元で動く
`.mcpb` バンドルが、各人の gcloud の identity で非公開のデプロイに接続する。
選び方は
[MCP クライアントを繋ぐ](../../docs/guides/mcp-clients.md#mcpb-or-claude-connector)
の表にある。Web、モバイル、Cowork から使う人がいるなら、このコネクタを使う。
Desktop からも使える。

**このコネクタには、インターネットから接続できるサービスが要る。** Claude は
Anthropic の基盤から接続するので、Cloud Run で認証なしの呼び出しを許可する
(`allUsers`)。それでも、Google が発行したトークンの無い呼び出しには、
ochakai が 401 を返す。トークンは ochakai が検証する。サービスアカウントの
トークンも、名前を設定に書いたもの以外は 401 になる
([理由](../../docs/spec/identity.md#自分で検証するoidc))。エージェントや
ジョブには、§3 の非公開のサービスを呼ばせる。既存のデプロイを公開
したくなければ、同じデータベースを使う別のサービスを立てる。下の手順は
この方法である。

```sh
# 1. OAuth クライアント(コンソールの「API とサービス → 認証情報」で作る)
#    - 種類: ウェブ アプリケーション
#    - 承認済みのリダイレクト URI: https://claude.ai/api/mcp/auth_callback
#    - OAuth 同意画面の種類は「内部」— その Workspace の人だけがサインインできる
#      (「外部」にすると、Google アカウントを持つ誰もが読み書きできる)
#    client secret は手元に控え、ochakai には渡さない。
CLIENT_ID=<作った OAuth クライアント ID>.apps.googleusercontent.com

# 2. 公開到達の MCP サービス(§3 の ochakai と同じイメージ・同じデータベース)
gcloud run deploy ochakai-mcp \
  --image=$IMAGE --region=$REGION \
  --service-account=$SERVICE_ACCOUNT \
  --allow-unauthenticated \
  --min-instances=0 --max-instances=1 --cpu=1 --memory=512Mi \
  --add-cloudsql-instances=$PROJECT_ID:$REGION:ochakai \
  --set-env-vars="^|^OCHAKAI_DB_IAM_AUTH=true|OCHAKAI_DATABASE_URL=<§3 と同じ>|OCHAKAI_OIDC_ISSUER=https://accounts.google.com|OCHAKAI_OIDC_AUDIENCE=$CLIENT_ID"
# §3 の ochakai が private IP の Cloud SQL を VPC で読んでいるなら、同じ
# --network / --subnet / --vpc-egress を付ける。
MCP_URL=$(gcloud run services describe ochakai-mcp --region=$REGION --format='value(status.url)')/mcp

# 3. 確かめる。トークン無しでは 401 が返り、www-authenticate に認証先が出る
curl -s -D - -o /dev/null -X POST $MCP_URL | grep -i www-authenticate
```

4. Claude の組織設定(オーナー)→ **コネクタ** → **カスタムコネクタを追加**:
   URL に `$MCP_URL`、詳細設定に OAuth クライアント ID と client secret を
   入れる。各人が「接続」を押し、Google でサインインする。
5. 書き込みを許すかどうかを決める。読むだけにするなら、このサービスに
   `OCHAKAI_MODE=read-only` を足す。書き込みを許すと、Claude の書き込みは
   本人の名前で draft として記録され、人が検証するか削除する。

**接続できないとき。** Google のサインインのあと読み込み中のまま進まず、
このサービスのログに Claude からのトークン付きの呼び出しが無いなら、Claude の
側に失敗した接続の状態が残っている。**コネクタを削除し、別の名前で追加し
直す**と直ることがある(2026-09-26 に実機で確かめた)。client secret が空の
ときも同じ症状になる。Google のウェブ クライアントは、トークンの交換に
secret が要る。ochakai が断った呼び出しは、`refused a caller` と理由がログに
出る。

<a id="5d-optional-a-public-read-only-demo"></a>

## 5d. 任意: 公開の read-only なデモ

書き込みができ、identity の確認を Cloud Run の IAM に任せるデプロイには、
`allUsers` を付けてはいけない。トークンを自分で検証する §5e を除くと、公開して
よいのは次の二つのモードだけである。

- `OCHAKAI_MODE=public`(このデモ): identity を一切読まず、書き込みも
  受け付けない(設計ドキュメント 0066 §3)。
- `OCHAKAI_MODE=sandbox`: 匿名の書き込みを受け付け、**中身が消えることを
  利用者に表示する**(設計ドキュメント
  [0087](../../docs/spec/deployment.md))。手順は運用
  ガイドの[使い捨てのサンドボックス](../../docs/guides/operating.md#sandbox)
  にある。

デモの手順は、運用ガイドの
[Public demo](../../docs/guides/operating.md#public-demo) にある。最初の
ナレッジの入れ方、公開したサービスが他人の `Authorization` ヘッダーを信じる
時間を作らないモードの切り替え方、切り替わったことの確認、コスト、使えなく
なる機能、元に戻す方法を書いてある。

## 6. セキュリティ hardening のチェックリスト

§1–§5 のとおりに作ると、保存する秘密情報は無く、権限も最小限になっている。
さらに厳しくする方法は、運用ガイドの
[Hardening](../../docs/guides/operating.md#hardening) にある。org-policy に
よるガードレール、TLS の強制、最後に残るパスワードの廃止、バックアップ、
デプロイ時のイメージの検査を扱う。

<a id="7-troubleshooting-in-a-security-hardened-org"></a>

## 7. セキュリティを固めた組織でのトラブルシューティング

- **`allUsers` の binding が "do not belong to a permitted customer" で
  失敗する**: 組織が Domain Restricted Sharing
  (`iam.allowedPolicyMemberDomains`)を強制している。通常のデプロイに
  `allUsers` は要らない(webui は IAP の後ろに置く、§5b)ので、ポリシーは
  on のままにする。§5d のデモを立てるときは、組織全体ではなく、その
  プロジェクトだけを例外にする。
- **サービスが Ready なのに `run.app` が Google の HTML 404
  ("That's an error")を返す**: まず、アプリケーションの実際のエンドポイント
  (例: `/api/v1/search?q=x`)を呼び、リクエストログを確認する。サービスが
  正常でも、次の二つの場合は Google の 404 ページが返る。
  1. `run.app` の `/healthz` には Google Frontend が 404 を返す。コンテナに
     渡らず、リクエストログにも残らない。`/health` を使う。
  2. アプリケーションが返した 404 は、Google の 404 ページに置き換わる。
     対応していないパスを呼ぶと、ルーティングの失敗のように見える。

  サービス URL が本当に存在しないときは、もっと短い 404 ページが返る
  (~272 バイト、上の場合は ~1.5 KB)。`content-length` で見分けられる。
- **コンテナが `cloudsql.instances.get ... NOT_AUTHORIZED` で終了す
  る**: サービスアカウントに `roles/cloudsql.client` が無い(§3 の最初の
  手順)。
- **コンテナが `connection to Cloud SQL instance at 10.x.x.x:3307
  failed: … timed out` で終了する**: インスタンスは private IP のみなのに、
  Cloud Run サービスが VPC に入っていない。
  `gcloud run services update ochakai --region=$REGION --network=<vpc> --subnet=<subnet>`
  で Direct VPC egress を足す(§2c、運用ガイドの
  [Hardening](../../docs/guides/operating.md#hardening))。
- **サービスアカウントを作った直後に Cloud SQL ソケットが
  `connection refused` になる**: 新しいサービスアカウントへの IAM 付与は、
  反映まで 1 分ほどかかることがある。role が付いているかを
  `gcloud projects get-iam-policy ... --filter=bindings.members:ochakai-run@`
  で確認し、デプロイし直す。

## 8. 既存デプロイのアップグレード

サービスのイメージを新しいタグに変える。マイグレーションは起動時に自動で
実行される。バージョンごとの breaking change を含む手順は、運用ガイドの
[Upgrades](../../docs/guides/operating.md#upgrades) にある。

## 9. 取り壊し

```sh
gcloud run services delete ochakai --region=$REGION --quiet
gcloud run services delete ochakai-webui --region=$REGION --quiet
gcloud sql instances delete ochakai --quiet
gcloud storage rm -r gs://$PROJECT_ID-ochakai-blobs --quiet  # if §4b was used
# if §2b was used:
gcloud services vpc-peerings delete --service=servicenetworking.googleapis.com --network=default --quiet
gcloud compute addresses delete google-managed-services-default --global --quiet
```
