# REST API を自分のサービスに組み込む

ochakai の REST API は、CLI や MCP クライアントのほか、自分の Web サービスから
直接呼ぶこともできる。例えば、データ分析のチャットアプリや、ブラウザの画面が
ある社内エージェントである。API の契約は
[OpenAPI ファイル](../../api/openapi.yaml)にある。このページでは、スキーマ
だけでは分からない次のことを説明する。

- 認証のしかた
- 製品の利用者を、一人ずつ記録に残す方法
- ほかの書き手の変更を上書きせずに書く方法

まだ ochakai をデプロイしていなければ、
[デプロイガイド](../../deploy/cloudrun/README.md)から始める。

**REST は `/api/v1` で凍結されている**(設計ドキュメント
[0064](../spec/rest-stability.md))。このページで説明する契約は、
セキュリティ修正を除いて変わらない。MCP、CLI、保存形式は、マイナーリリース
でも変わることがある。くわしくは
[docs/compatibility.md](../compatibility.md)にある。

## 認証する

Cloud Run にデプロイした ochakai では、接続できる人を Cloud Run IAM で決める
(設計ドキュメント [0065](../spec/identity.md#記録される名前)、
[0003](../spec/identity.md#google-cloud-の外))。ochakai が発行する API キーやベアラー
トークンは無い。

すべてのリクエストに、Google が署名した **ID トークン**を
`Authorization: Bearer <token>` として付ける。トークンの audience は、
ochakai サービスの URL にする。Cloud Run がトークンを検証してからリクエストを
コンテナに渡し、ochakai は渡された identity を provenance の記録にだけ使う。

ochakai が自分でトークンを検証するデプロイ(OIDC)では、設定した発行者の
トークンを同じヘッダーで送る([要件と設定](../configuration.md))。以下は
Cloud Run IAM の場合の手順である。

自分のサービスアカウントに、ochakai サービスへの `roles/run.invoker` を付ける。

```sh
gcloud run services add-iam-policy-binding ochakai \
  --region="$REGION" \
  --member="serviceAccount:$YOUR_SERVICE_ACCOUNT" \
  --role=roles/run.invoker
```

シェルから試すときは、gcloud でトークンを発行する。

```sh
TOKEN=$(gcloud auth print-identity-token --audiences="$OCHAKAI_URL")
curl -H "Authorization: Bearer $TOKEN" "$OCHAKAI_URL/api/v1/search?q=revenue"
```

サービスのコードからは、クライアントライブラリで発行する。主要な Google Cloud
クライアントライブラリには、どれも ID トークンのヘルパーがある。Python の例:

```python
import google.auth.transport.requests
import google.oauth2.id_token

request = google.auth.transport.requests.Request()
token = google.oauth2.id_token.fetch_id_token(request, audience=OCHAKAI_URL)
```

そのまま動く例が
[`examples/bigquery-catalog`](../../examples/bigquery-catalog/bundle/jobs/sync-bigquery-catalog/sync-bigquery-catalog.py)
にある。Application Default Credentials で BigQuery を読み、発行した ID
トークンで ochakai に書き込む。自前の秘密情報は使わない。

<a id="delegated-provenance-forwarding-who-used-your-product"></a>

## 利用者の名前を記録に残す: Ochakai-On-Behalf-Of

何もしなければ、製品の利用者が書いた concept は、すべてアプリケーションの
サービスアカウントの名前で記録される。誰が書いたかを残すには、利用者の
identity をリクエストごとに転送する(設計ドキュメント
[0065](../spec/identity.md#記録される名前))。

記録には `human:tanaka@… via process:app-sa@…` のように、利用者と
アプリケーションの両方が残る。本人が直接行った書き込みとは区別できる。

まず、アプリケーションの identity に転送を許可する。

```sh
# roles/run.invoker(認証する、前述)に加えて: あなたのアプリケーション
# の identity だけに、利用者の代わりに話すことを許可する。
gcloud run services update ochakai --region="$REGION" \
  --update-env-vars="OCHAKAI_DELEGATING_CALLERS=$YOUR_SERVICE_ACCOUNT"
```

次に、各リクエストにこのヘッダーを付ける。

```
Ochakai-On-Behalf-Of: human:tanaka@example.co.jp
```

種別(`human:` / `process:`)は必ず書く。人なのか別のソフトウェアなのかを、
ochakai が推測することは無い。

注意点:

- **委譲は既定で off である。** `OCHAKAI_DELEGATING_CALLERS` が未設定なら、
  このヘッダーを付けたリクエストは **403** になる。ヘッダーを無視して受け
  付けると、利用者の名前が残っていないことに何か月も気づかないおそれがある。
- **このヘッダーに言及する 403 は、呼び出し元が一覧に無いという意味である。**
  `run.invoker` を付与したサービスアカウントと、ここに書いた値を見比べる。
  たいていはメールアドレスが食い違っている。
- **400 は、ヘッダーの形が正しくないという意味である。** 種別が無い、identity
  に空白が入っている、など。
- `OCHAKAI_DELEGATING_CALLERS` はカンマ区切りの一覧である。`*` は認証済みの
  呼び出し元すべてを許可する。使うのは、IAM が自分のアプリケーションしか
  通さない場合に限る。OIDC で自前の検証をするデプロイでは `*` を使えず、
  起動エラーになる。
- **これは認可ではない。** 決まるのは誰の identity を記録するかだけで、誰が
  何をしてよいかは変わらない(設計ドキュメント 0065 §1)。接続できる人は
  IAM で制限する。ディレクトリごとの
  [アクセスポリシー](operating.md#access-boundaries)を置いていなければ、接続
  できる呼び出し元は誰でもすべてを読み書きできる。置いてあれば、委譲された
  リクエストは、転送された利用者の権限で判定される。

## 書いたソフトウェアを記録する: Ochakai-Producer

どのソフトウェアが書いたかも記録できる(設計ドキュメント
[0065](../spec/identity.md#記録される名前))。次のヘッダーを付ける。

```
Ochakai-Producer: insightflow/1.4.0
```

形は `<producer>/<version>` で、スラッシュは一つ、両側とも空にはできない。
正しくない値は 400 になる。

値は `Actor.producer` として、認証された行為者の隣に記録される
(`human:tanaka@… using insightflow/1.4.0`)。行為者の名前は置き換わらないので、
誰が書いたかも残る。書くのは自分のソフトウェアの名前で、他人の identity では
ないので、許可リストは無い。

## 同時書き込み: ETag と If-Match

何も指定しなければ、あとから書いたほうが残る。ほかの人の変更を上書きしない
ためには、読んだときの `ETag` を `If-Match` に付けて `PUT` する。そのあいだに
誰かが編集していれば `412` が返り、何も書き込まれない(設計ドキュメント
[0030](../spec/concurrency.md#前提条件楽観ロック)、0075 §3.2)。

```sh
etag=$(curl -si "$OCHAKAI_URL/api/v1/bundle/metrics/revenue.md" \
  -H "Authorization: Bearer $TOKEN" | grep -i '^etag:' | cut -d' ' -f2 | tr -d '\r')
curl -X PUT "$OCHAKAI_URL/api/v1/bundle/metrics/revenue.md" \
  -H "Authorization: Bearer $TOKEN" -H "If-Match: $etag" \
  -H "Content-Type: text/markdown" --data-binary @revenue.md
```

`ETag` は `/api/v1/bundle/{path}` への読み書きのたびに返る。値は concept の
正規の OKF ドキュメントのハッシュを引用符で囲んだもので、本文の
`summary.content_hash` にも入っている。変わるのは編集したときだけで、concept の
検証やファイルの添付では変わらない。

## ローカルでの開発

`deploy/compose.yaml` で動かすか、`OCHAKAI_MODE=dev` を設定すると、認証が off に
なり、呼び出し元は全員 `human:anonymous` になる。`Ochakai-On-Behalf-Of` や
`Ochakai-Producer` の形が正しくなければ、ここでもエラーになるので、Cloud Run に
デプロイする前に間違いに気づける。`OCHAKAI_MODE` のほかの値は
[要件と設定](../configuration.md#environment-variables)にある。

## Web UI へのリンク

エージェントの答えに concept を引用したとき、`ochakai serve-ui` のページに
リンクすれば、読んだ人がその concept を確かめられる。リンクは、Web UI の
オリジンに次のハッシュを付けて作る。id はパスなので `/` はそのまま残し、
各セグメントを `encodeURIComponent` で符号化する。

| リンク | 開くもの |
|---|---|
| `#/k/<id>` | concept 一件(`#/k/metrics/revenue`) |
| `#/k/<id>?h=<見出し>` | その concept の、指定した見出しの位置 |
| `#/dir/<パス>` | ディレクトリの一覧(`#/dir/` が根) |
| `#/access/in/<パス>` | そのディレクトリのアクセス(管理者でない人には、自分に届いている権限だけ) |
| `#/search/in/<パス>` | そのディレクトリに絞った検索 |
| `#/search/cites/<URI>` | その資料を `sources` に書いている concept(URI は一つのセグメントとして符号化) |
| `#/review` | 確認待ちのナレッジ(四つのキューをまとめたもの) |
| `#/review/drafts`・`#/search/reported-wrong`・`#/search/stale`・`#/search/edited` | そのうちの一つのキュー(下書き・失敗報告・期限切れ・検証後に編集されたもの) |
| `#/review/stats` | 利用状況(検証・検索・失敗報告の数) |
| `#/search/verification-age` | 検証の古い順の一覧 |
| `#/ask` | デプロイ自身のエージェント(`OCHAKAI_AGENT` を設定したデプロイだけ) |

**リンクの形は、REST の凍結の対象に入らない。** Web UI の実装の一部で、
[compatibility.md](../compatibility.md) の "unstable" と同じ扱いになる。変える
ときは CHANGELOG に書く。

**iframe には埋め込めない。** ページは `frame-ancestors 'none'` を付けて配信
され、`?embed=1` のような埋め込み用の表示も無い。検証や却下のボタンを他人の
ページの枠に入れると、意図しないクリックを誘われるおそれがある
(clickjacking)。concept の中身を自分の製品に表示したいときは、
`GET /api/v1/bundle/{path}` で取得して自分の画面に描き、検証や却下をする人は
上のリンクで Web UI に送る。

## 関連ページ

- [api/openapi.yaml](../../api/openapi.yaml): API の契約。すべてのリクエストと
  レスポンスを CI でこれと照合している。
- [要件と設定](../configuration.md): 上に出てきたすべての環境変数。
- [examples/bigquery-catalog](../../examples/bigquery-catalog): アプリケーション
  として組み込んだ例。ウェアハウスを読み、ochakai に書き込む。秘密情報は
  使わない。
