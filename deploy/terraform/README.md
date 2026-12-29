# Cloud Run + Cloud SQL デプロイの Terraform モジュール

[deploy/cloudrun/README.md](../cloudrun/README.md) の基本構成を Terraform に
したもの。デプロイの変更を diff としてレビューでき、環境ごとに同じものを
作れ、取り壊しもできる。

**ochakai を立ち上げるときは、このモジュールを使うことを勧める。**
`terraform apply` 二回と、そのあいだの手作業ひとつ(スキーマの bootstrap)で
済む。gcloud ガイドには、各リソースの設定の理由と、このモジュールが扱わない
ことが書いてある。`terraform apply` を実行するだけなら読まなくてよい。二つの
内容が食い違っていたら、ガイドのほうが正しく、このモジュールのバグである。

## 何を作るか

既定値は、ガイドの費用を抑えた例とほぼ同じである。月 $10 程度で、ほとんどは
Cloud SQL インスタンスの料金である。違うのは、**日次バックアップが既定で on**
になっていることだけである(ガイドの例は `--no-backup`)。ナレッジは
このデータベースに入るので、バックアップを取る。費用はこの規模で月 $1 に
届かない程度である。使い捨ての評価なら `database_backups = false` で外せる。

| | |
|---|---|
| Artifact Registry | `ghcr.io` をプロキシする**リモートリポジトリ**(§1)。Cloud Run は GHCR から直接 pull できない |
| Cloud SQL | `db-f1-micro`、Postgres 17、10 GB SSD、単一ゾーン、日次バックアップ、`cloudsql.iam_authentication=on`(§2) |
| サービスアカウント | `ochakai-run`。`roles/cloudsql.client` + `roles/cloudsql.instanceUser` と、IAM データベースログイン(§3) |
| Cloud Run | ochakai サービス本体、scale-to-zero、**公開呼び出し不可**、`OCHAKAI_DB_IAM_AUTH=true`(§3) |
| IAM | 指定したメンバーへの `roles/run.invoker`。サービスに接続できる人は、これだけで決まる |

Vertex AI embeddings(§4)は**既定で on** である。モジュールが
`roles/aiplatform.user` を付与して API を有効化し、ochakai は自分の
プロジェクトを自動で見つける(設計ドキュメント 0147)。新しく作るベースは
`gemini-embedding-2` を `global` で使うので、本文と検索クエリはサービスの
リージョンの外へ送られる。リージョン内に留めるには `embedding_model` で
モデルを指定する。既定で off なのは、private IP(§2b)、GCS files(§4b)、
IAP 越しの web UI(§5b)である。

### パスワードは使わない

ランタイムは Cloud SQL IAM データベース認証で Postgres に接続する。この
モジュールは `random_password`、Secret Manager のエントリ、サービス
アカウントキーを作らず、どのリソースにも `password` 引数は無い。理由は
[デプロイガイド](../cloudrun/README.md#3-deploy-cloud-run-dedicated-identity-passwordless-org-restricted)
にある(設計ドキュメント 0065、0003)。

そのため、ガイドの手順と違うところが二つある。

- ガイドにある、パスワード付きの管理者ユーザーを**作らない**。人が
  データベースに直接接続するときは、IAM ログイン(`maintenance_users`)を
  使う。運用ガイドの hardening チェックリストでも、最後は同じ形になる。
- スキーマの bootstrap SQL は Terraform では実行できない。Terraform から
  データベースに接続するにはパスワードが要る。一度だけ、手作業で Cloud SQL
  の import として実行する(下の「使い方」の 3)。

### 公開呼び出しはできない(例外は二つの変数)

`invoker_members` に `allUsers` と `allAuthenticatedUsers` は書けない。
ochakai が provenance に使うヘッダーは、Cloud Run の IAM チェックを通った
リクエストでなければ信用できない
([要件と設定](../../docs/configuration.md#authentication-has-no-configuration))。
この制限があるので、Domain Restricted Sharing の org policy の下でも
デプロイできる。

公開するための変数は二つある。どちらも、`allUsers` の付与と、identity を
読まないモードへの切り替えを同時に行う。

- `public_read_only`(ガイド §5d、設計ドキュメント 0066 §3): 書き込みを
  すべて断る。
- `sandbox`(同 §5d、設計ドキュメント 0087): 書き込みを受け付け、中身が
  消えることを利用者に表示する。

呼び出し元を記録したまま公開する構成は、このモジュールでは作れない。確かめて
いない名前が記録に残るのを防ぐためである。

## 使い方

この節は上から順に実行する手順書で、コーディングエージェントに渡しても実行
できる。**「人に確かめる」と書いた点では止まり、デプロイする人の返事を待つ。**
そこで決めるのは、課金と、誰が接続できるかである。

初日に必要な道具は `gcloud` と `terraform` の二つである。`cloud-sql-proxy` と
`psql` は、あとで人が直接データベースに接続するときにだけ使う(下の
`maintenance_users`)。

### 0. 前提を確かめる

```sh
export PROJECT_ID=<your-project> REGION=<region>
gcloud auth list --filter=status:ACTIVE --format='value(account)'   # デプロイする本人か
gcloud auth application-default print-access-token >/dev/null \
  || gcloud auth application-default login                          # Terraform が使う資格情報
gcloud projects describe $PROJECT_ID --format='value(lifecycleState)'          # ACTIVE
gcloud billing projects describe $PROJECT_ID --format='value(billingEnabled)'  # True
gcloud org-policies describe constraints/sql.restrictPublicIp --project=$PROJECT_ID \
  --effective --format='value(spec.rules[0].enforce)'               # True なら下の「公開 IP を禁じた組織では」
gcloud run services list --project=$PROJECT_ID --format='value(metadata.name)'
gcloud sql instances list --project=$PROJECT_ID --format='value(name)'
```

最後の二つのコマンドの結果に `ochakai` があれば、その名前はすでに使われて
いる。`name` を別の値にして、同じ名前のリソースを作らないようにする。
`gcloud auth application-default login` はブラウザでのサインインが要る。
エージェントが実行しているなら、人に頼む。

### 1. 変数を書く

```sh
cd deploy/terraform
cp terraform.tfvars.example terraform.tfvars
```

`project_id`・`region`・`image_tag` と `invoker_members` を書く。**人に
確かめる:** `invoker_members` に書いた相手は、ナレッジのすべてを読み書き
できる。`image_tag` には最新のリリースの番号を書く(`latest` は書かない)。

### 2. 作る

```sh
terraform init
terraform plan -out=ochakai.plan
```

**人に確かめる:** plan の要約(`Plan: N to add, 0 to change, 0 to destroy`)と、
これで月 $10 程度の課金が始まること。新しいプロジェクトで `change` や
`destroy` が 0 でなければ、そこで止まって理由を調べる。

```sh
terraform apply ochakai.plan    # Cloud SQL の作成に 6〜15 分かかる
```

**この `apply` は、Cloud Run のサービスが起動できずにエラーで終わる。**
スキーマの権限をまだ付けていないので、起動時のマイグレーションが
`permission denied for schema public` で止まる。それ以外のリソースはできて
いる。次の 3 で権限を付け、4 でサービスを作り直す。

### 3. スキーマを bootstrap する

SQL を一時バケットに置き、Cloud SQL に `postgres` ユーザーとして実行させる。
手元からデータベースに接続せず、パスワードも設定しない。手順は公開 IP の
有無によらず同じである。`<name>` は `var.name`(既定 `ochakai`)で、
インスタンスとデータベースの両方の名前になる。

```sh
NAME=ochakai
BUCKET=gs://$PROJECT_ID-$NAME-bootstrap
terraform output -raw database_bootstrap_sql > bootstrap.sql
gcloud storage buckets create $BUCKET --project=$PROJECT_ID --location=$REGION --uniform-bucket-level-access
gcloud storage cp bootstrap.sql $BUCKET/
gcloud storage buckets add-iam-policy-binding $BUCKET \
  --member=serviceAccount:"$(gcloud sql instances describe $NAME --project=$PROJECT_ID --format='value(serviceAccountEmailAddress)')" \
  --role=roles/storage.objectViewer
gcloud sql import sql $NAME $BUCKET/bootstrap.sql --project=$PROJECT_ID --database=$NAME --user=postgres --quiet
gcloud storage rm -r $BUCKET
```

`maintenance_users` に書いた相手がいれば、`bootstrap.sql` を実行する前に、
次の一行を足しておく。テーブルは起動時のマイグレーションがサービスアカウント
として作り、所有者もサービスアカウントになる。この一行が無いと、その相手は
テーブルを読めない。

```sql
GRANT "<database_user output>" TO "you@your-org.example";
```

その相手は、以後 `cloud-sql-proxy --auto-iam-authn` と自分の identity で接続
する。ここでもパスワードは使わない。

### 4. サービスを作り直し、確かめる

```sh
terraform apply                    # 起動できなかったサービスを作り直す
terraform output -raw use_command  # ochakai use <URL>
ochakai whoami                     # health: ok と、自分の名前
```

このあとの、ナレッジを入れる手順とエージェントのつなぎ方は、
[README](../../README.md#connect-an-agent) と
[最初のひと月](../../docs/guides/onboarding.md) にある。

### 更新が一度断られたら

`embedding_model` か `agent_model` を指定していると、ochakai は起動時に
そのモデルを試し、Vertex AI に断られると起動しない。`roles/aiplatform.user` は
付与してから効くまで数分かかることがあるので、ロールの付与とサービスの更新が
同じ `apply` に入ると、更新が `403` で失敗することがある。そのあいだも、前の
リビジョンが応答を続ける。

数分待って `terraform apply` をやり直しても `No changes` で終わり、新しい
リビジョンはできない。設定はもう書き込まれていて、Terraform から見ると差分が
無いからである。次のコマンドで、同じ設定のリビジョンを作り直す。

```sh
gcloud run services update $NAME --project=$PROJECT_ID --region=$REGION --update-labels=retry=1
```

ラベルは次の `apply` の差分に出ることがあるが、そのまま適用してよい。サービスを
初めて作るときに断られた場合は、`terraform apply` をもう一度実行すれば作り直される。

### 公開 IP を禁じた組織では

0 の `sql.restrictPublicIp` が `True` なら、既定の構成の Cloud SQL は作れない。
`terraform.tfvars` に `enable_private_ip = true` を足す。3 の bootstrap は
そのまま使える。

**すでに Service Networking のピアリングがあるネットワークには使わない。**
モジュールはピアリング用のアドレス `google-managed-services-<network>` と
接続を自分で作る。同じネットワークに既存のものがあるとぶつかり、
`terraform destroy` で既存のものまで消える。次のコマンドが何かを返すなら、
そのネットワークにはすでにピアリングがある。

```sh
gcloud services vpc-peerings list --network=default --project=$PROJECT_ID
```

**人に確かめる:** すでにピアリングがあるなら、専用の VPC とサブネットを作り、
`network` と `subnetwork` に指定してよいか。

```sh
gcloud compute networks create $NAME --project=$PROJECT_ID --subnet-mode=custom
gcloud compute networks subnets create $NAME --project=$PROJECT_ID \
  --network=$NAME --region=$REGION --range=10.90.0.0/24
```

2026-10-11 に、この組織ポリシーがあり、ピアリングもすでにあるプロジェクトで、
この節の手順を確かめた(`docs/surface.md` の「経路 2 を実際に試した記録」)。

### bootstrap が何をするか

拡張を作り、ランタイムにオブジェクト権限を与える。Cloud SQL の pgvector は
trusted extension ではないので、`cloudsqlsuperuser` のメンバーが作る必要が
ある。先に作っておけば、起動時のマイグレーションにある
`CREATE EXTENSION IF NOT EXISTS` は権限なしで飛ばされる。ランタイムの
identity に与えるのは、オブジェクトごとの権限だけでよい。

IAM ログインは `cloudsqlsuperuser` になれないので、組み込みの `postgres`
ユーザーとして実行する。`gcloud sql import sql` は Cloud SQL の管理 API の
操作で、呼ぶ人の IAM(`cloudsql.instances.import`)で認可される。`postgres` の
パスワードは要らず、保存されるものも無い。

## オプション

| 変数 | ガイド | 効果 |
|---|---|---|
| `enable_private_ip` | §2b | Cloud SQL の公開エンドポイントを無くし、peering range と Cloud Run 側の Direct VPC egress を作る。無料。手元から `cloud-sql-proxy` を使うには、VPC に接続したワークステーションか、一時的なパブリック IP が要る。 |
| `enable_vertex_embeddings` | §4 | **既定で on**: `roles/aiplatform.user` を付与し `aiplatform.googleapis.com` を有効化する。on にしたときの検索と、デプロイ後にすることは[デプロイガイド](../cloudrun/README.md#4-hybrid-semantic-search-vertex-ai-on-by-default)にある。`false` にすると `OCHAKAI_EMBEDDINGS=off` を設定し、何も付与しない。 |
| `embedding_model` | §4 | 既定は null で、ochakai が自分のプロジェクトと製品既定のモデルを使う。モデル、リージョン、プロジェクトを選ぶなら、Vertex AI のモデル resource name を書く(`OCHAKAI_EMBEDDINGS` に三つをまとめて指定する、設計ドキュメント 0147)。指定すると semantic search が**必須**になるので、pgvector の bootstrap を先に済ませておく。次元はモデルで決まり、設定できない。 |
| `agent_model` | §4c | `OCHAKAI_AGENT` を設定し、データエージェントを入れる。値はモデルで、勧めるのは `global` の `gemini-3.8-flash`(resource name で書く)。`roles/aiplatform.user` と API は、`enable_vertex_embeddings` が false でも付く。 |
| `agent_oauth_client_id` | §4c | `OCHAKAI_OAUTH_CLIENT_ID` を設定する。エージェントが提案した SQL を、チームの Web UI から本人の権限で実行できるようになる(`ochakai ui` では設定しなくても実行できる)。クライアントはコンソールで作る(Terraform では作れない)。 |
| `agent_bigquery_project` | §4c | `OCHAKAI_BIGQUERY_PROJECT` を設定する。提案されたクエリの課金先で、利用者は課金先を書かずに済む。`enable_webui` なら `webui_iap_members` に `roles/bigquery.jobUser` を付与する。 |
| `enable_gcs_files` | §4b | バケット + `roles/storage.objectUser` + `OCHAKAI_GCS_BUCKET`。無ければファイルの実体は Cloud SQL に置かれる。 |
| `enable_webui` | §5b | `serve-ui` を、同じイメージと専用の identity で、IAP の後ろの二つ目の Cloud Run サービスとして立てる。`webui_records_browser_user`(既定 on)なら、UI のサービスアカウントではなく、ブラウザを使っている本人を記録する。 |
| `read_only` | §5d | `OCHAKAI_MODE=read-only` を設定する。非公開のままである。read-only なデプロイには import できないので、on にする*前*にベースへ import しておく。 |
| `public_read_only` | §5d | `OCHAKAI_MODE=public` を設定し、`allUsers` を付与する(`allUsers` を付与する変数は、これと `sandbox` の二つだけである)。`read_only` も有効になる。使えなくなる機能は[デプロイガイド](../cloudrun/README.md#5d-optional-a-public-read-only-demo)にある。書き込み可能な状態で apply し、`ochakai import examples/demo` を実行してから、これを on にしてもう一度 apply する。 |
| `sandbox` | §5d | `OCHAKAI_MODE=sandbox` を設定し、`allUsers` を付与する。**匿名で書ける**デプロイなので、中身が消えることを利用者に表示する(設計ドキュメント 0087)。`public_read_only` とは併用しない。復元のジョブは運用ガイドの[使い捨てのサンドボックス](../../docs/guides/operating.md#sandbox)にある。 |
| `maintenance_users` | §6 | 人のための Cloud SQL IAM ログイン。パスワードは無い。 |
| `database_backups` | §6 | 日次バックアップ。**既定で on**。ナレッジはこのデータベースにあるので、off にするのは使い捨ての評価だけにする。 |

`google-beta` provider は、UI が off のときも download される。使うのは web UI を
有効にしたときだけで、`google_project_service_identity`(IAP のサービス
エージェント)がまだベータである。Cloud Run の IAP は 2026-03 に GA になり、
`iap_enabled` も GA provider 7.21 に入ったので、webui サービス本体には beta を
使わない。

## このモジュールが扱わないもの

次のことは、このモジュールでは行わない。説明はほとんどがガイドに、hardening と
アップグレードは[運用ガイド](../../docs/guides/operating.md)にある。

- **スキーマ bootstrap SQL**(ガイド §3): Terraform からは接続できない。
  上の「使い方」の 3 で、Cloud SQL の import として実行する。
- **ナレッジの読み込みと Claude Code の接続**(ガイド §5): クライアント側の
  作業で、CLI に必要な設定は `ochakai use` だけである。
- **自分のアプリケーションのための delegated provenance**(ガイド §5c):
  変数(`delegating_callers`)はここにある。アプリケーションとその
  サービスアカウントは、自分でデプロイする。
- **Org-policy によるガードレール**(運用ガイドの
  [Hardening](../../docs/guides/operating.md#hardening):
  `sql.restrictAuthorizedNetworks`、`sql.restrictPublicIp`、
  `iam.allowedPolicyMemberDomains`): 組織のレベルで設定するもので、Org Policy
  Administrator ロールが要る。
- **パスワード管理者ユーザーの退役**(同じ節): このモジュールは作らないので、
  退役させるユーザーがいない。
- **`--ssl-mode=ENCRYPTED_ONLY`、point-in-time recovery、Binary
  Authorization、Cloud SQL のデータアクセス監査ログ**(同じ節): 基本構成に
  足す hardening で、それぞれ `gcloud` コマンド一つか console の設定一つで
  できる。
- **既存デプロイのアップグレード**([Upgrades](../../docs/guides/operating.md#upgrades)):
  `image_tag` を変えて apply する。webui をサーバーより先に上げる必要がある
  一つのアップグレードでは、`webui_image_tag` を先に変える。マイグレーションは
  起動時に実行される。Upgrades にあるバージョンごとの注意点は、ここでも当て
  はまる。
- **gcloud で作った既存のデプロイを、このモジュールの state に import する
  こと**: 助ける仕組みは無い。

## 取り壊し

`deletion_protection` は既定で true で、Cloud SQL インスタンスと Cloud Run
サービスの両方を、Terraform と API の両方で削除から守っている。先にこれを
外す。

```sh
terraform apply -var deletion_protection=false
terraform destroy
```

files が有効なら、オブジェクトの入ったバケットは destroy できない。利用者が
追加したファイルは、ここにしか無い。それでも消すときは、同じ `apply` に
`-var gcs_force_destroy=true` を足す。

`enable_private_ip` を使っていると、`destroy` はピアリングの削除で
`Producer services ... are still using this connection` と出て止まることがある。
Cloud SQL を消しても、Google の側ではしばらく使用中として扱われるためである。
Cloud Run が VPC に確保したアドレスも遅れて消えるので、専用に作った VPC と
サブネットもすぐには消せない。課金の中心だった Cloud SQL と Cloud Run は、この
時点で消えている。時間を置いて `terraform destroy` をもう一度実行し、そのあとで
サブネットと VPC を消す。数日かかることもある。

有効にした API は、有効なまま残る。ほかのものが使っているかもしれず、無効に
するとプロジェクト全体に影響する。
