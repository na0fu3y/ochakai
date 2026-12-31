# FAQ

よくある質問への短い答え。くわしい説明があるものは、そのページへリンクする。

- 「X を使えばいいのでは」: [ポジショニング](positioning.md)
- うまく動かないとき: [トラブルシューティング](guides/troubleshooting.md)
- 設定: [動作要件と設定](configuration.md)

### Google Cloud 無しで動かせるか

動かせる。推奨は Google Cloud で、Cloud Run の IAM がアクセスを、Cloud SQL
の IAM がデータベース接続を認証するので、秘密鍵やパスワードを持たずに
済む。Google Cloud の外では、OpenID Connect (OIDC) の発行者を指定すると、
ochakai がトークンを検証する。この場合、検索は字句検索だけになる。
くわしくは[動作要件](configuration.md#requirements)。

`deploy/compose.yaml` は、同じバイナリを認証なしの PostgreSQL につないで
手元で動かす開発用の構成である。本番には使わない。

### 自分のデータはプロジェクトの外に出るか

出ない。テレメトリは無い。接続先は、自分のプロジェクトの Google Cloud API
だけである。

- Cloud SQL: 常に使う。`OCHAKAI_GCS_BUCKET` を設定しなければ、添付ファイル
  もここに入る
- Cloud Storage: `OCHAKAI_GCS_BUCKET` を設定したとき
- Vertex AI: 意味検索が有効なとき。Google Cloud では既定で有効になる
  (設計ドキュメント
  [0147](spec/search.md#どこでどのモデルで埋め込むか))

Vertex AI を使いたくなければ、`OCHAKAI_EMBEDDINGS=off` を設定するか、
サービスアカウントに `roles/aiplatform.user` を与えない。

利用回数は自分のデータベースに記録される。よく読まれるナレッジをレビューで
見分けるためのもので、外には送らない。

### RAG やメモリ層、markdown vault と何が違うか

[ポジショニング](positioning.md)で、Google Cloud の Knowledge Catalog
(旧 Dataplex)、semantic layer、カタログ、メモリ層、RAG、AI アナリスト
製品の検証済みクエリ、オントロジー基盤、MCP サーバー付きの markdown vault
と順に比べている。ochakai が劣る場面と、ほかを選んだほうがよい場合も
書いてある。

メモリ層は会話や作業で起きたことを自動でためる。ochakai は、人が確かめた
内容とその記録を残す。markdown vault とはファイル形式が同じなので、
`ochakai export` で書き出したバンドルは vault としてそのまま開ける
([ポジショニング](positioning.md#a-markdown-vault-with-an-mcp-server))。

### 埋め込みは必要か

ナレッジが日本語のとき、文章で質問されるとき、画像や PDF を中身で検索
したいときは、あったほうがよい。Google Cloud では、サービスアカウントが
Vertex AI を呼べれば自動で有効になる。

無くても字句検索は動き、その場合は外部 API を呼ばない。違いは
[アーキテクチャの検索の節](architecture.md#search)、止め方は
[設定](configuration.md#environment-variables)にある。

<a id="can-an-agent-overwrite-or-delete-knowledge-a-human-verified"></a>

### エージェントは裁定済みのナレッジを上書き・削除できるか

MCP からはできない。削除するツールは無く(設計ドキュメント
[0145](spec/faces.md))、
`put_concept` は verified か deprecated の concept への書き込みを断る。
そのとき返すエラーは次のとおり。

> cannot replace metrics/revenue from this surface: a ruling stands on
> it (verified), and this surface has no If-Match precondition to
> replace curated knowledge safely. If it is wrong, say so with
> report_outcome failed — that puts it in the re-verification feed. If
> you have something better, put_concept a new draft at a different id,
> linking this one from its body so the reviewer sees both. Curated
> concepts change from the web UI, the CLI or REST.

CI が `process:` として検証した concept(machine-confirmed)も、同じように
断る。誰が確かめたかは `trust` で分かる([下](#エージェントは検証できるか))。

検証済みのテーブルに業務の説明を足したいときは、別の id に draft を書き、
本文から元の concept へリンクする。元の concept を取得したエージェントには、
`linked_from` にその draft が並ぶ(0145 §4)。

これは MCP に限った制限で、認可ではない。同じデプロイに接続できる人は、
REST、CLI、Web UI からなら編集できる。MCP で断るのは、ほかの人の変更を
上書きしないための `If-Match` を送る方法が無いためである(0145 §6、0030)。

verified か deprecated だった concept は、削除したあとも `put_concept` では
同じ id に書けない。却下も削除の一種なので、同じ規則に従う。draft のまま
却下された concept の id には、MCP からも書ける(設計ドキュメント 0135 §3)。
REST と CLI では、どの id にも書ける。

### エージェントは検証できるか

MCP からはできない。REST と CLI からはできるが、`process:` の呼び出し元に
よる検証は machine-confirmed になる。有効な検証に `human:` の行が一つでも
あれば human-reviewed、無ければ machine-confirmed である(設計ドキュメント
[0141](spec/loop.md))。
[golden query のカナリア](guides/golden-query-canary.md)では、CI のサービス
アカウントがこの検証を記録する。その日にクエリが動いたという記録で、人の
承認にはならない。

人に代わって送った検証は、その人の検証になる。`Ochakai-On-Behalf-Of:
human:<x>` を付けた呼び出しは `human:<x> via process:<呼び出し元>` と記録
され、human-reviewed に数える。同梱の Web UI(`serve-ui`)の検証ボタンも
この形で送る。読み書きできる範囲とエージェントの会話の持ち主も `<x>` に
なる。この代行ができるのは
[`OCHAKAI_DELEGATING_CALLERS`](configuration.md) に書いた呼び出し元だけで、
書かれた呼び出し元は誰の名前でも human-reviewed を付けられる。利用者の
サインインを自分で確かめるアプリだけを書くこと(設計ドキュメント
[0065](spec/identity.md#記録される名前))。

検索の順位は、この二つを区別しない。いまの内容を誰かが確かめていれば、
人でも機械でも同じだけ上がる(0141 §2.4)。区別したいときは `trust` を見る。
`--trust human-reviewed` で絞り込め、`ochakai stats` には trust ごとの件数が
出る。

エージェントが自分の draft を自分で検証することもできる。`created_by` と
検証者の両方が記録に残るので、同じ actor かどうかは確かめられる。ochakai は
誰が確かめたかを記録し、信じるかどうかは読む側が決める(0065 §1)。

### 二人が同じ concept を編集したらどうなるか

何も指定しなければ、あとから保存したほうが残る。上書きを防ぐには、`GET` で
返る `ETag` を `If-Match` に付けて `PUT` する。途中で誰かが編集していれば、
`412` が返り、何も書かれない(設計ドキュメント 0030、0075 §3.2)。

`ETag` は concept の OKF 文書のハッシュで、本文の `summary.content_hash` にも
入っている。変わるのは編集したときだけで、検証、利用の報告、ファイルの添付
では変わらない。

Web UI の編集画面は、開いたときの版に対して保存する。その間に誰かが保存
していれば、上書きせずに止まり、書いた内容は画面に残る。

<a id="who-can-read-and-write"></a>

### 誰が読み書きできるか

既定では、デプロイに接続できる人全員である。接続できる人は Cloud Run の
IAM で決める。呼び出し元の記録のしかたと、書き込みを止める `read-only` と
`public` のモードは、[動作要件と設定](configuration.md#authentication-has-no-configuration)
にある。

部門ごとに読める範囲を変えたいときは、まずデプロイを分ける。増えるのは
Cloud Run のサービス一つと、同じ Cloud SQL インスタンスの中のデータベース
一つである。`OCHAKAI_DATABASE_URL` の dbname を変え、
[デプロイガイド](../deploy/cloudrun/README.md)の bootstrap SQL を新しい
データベースで実行する。Cloud Run はリクエスト課金なので、費用はほとんど
増えない。

サービスアカウントもデプロイごとに分ける。接続できる人を Cloud Run の IAM
が、開けるデータベースを Cloud SQL IAM の GRANT が制限する。保存しておく
秘密情報はどちらにも無い。

### 分けられないときは、ディレクトリごとに閲覧者と編集者を置ける

全社の用語集のように、複数のチームで同じナレッジを使う場合は、デプロイを
分けにくい。別のデプロイへコピーすると検証の記録は引き継がれず、
`unverified` になる(設計ドキュメント
[0075](spec/okf.md#バンドルとオブジェクト))。

そのときは、ディレクトリごとに権限を付ける([0109](spec/identity.md#認可-ディレクトリの閲覧者と編集者))。
`ochakai access` で今の設定を表示し、`-f` で置き換える。設定の一行は「この
principal は、このディレクトリ以下を読める」という意味で、`may_write` なら書け、
`may_verify` なら検証もできる。拒否の規則は無い。`sales` は `sales/orders` に当たり、
`sales-legacy/orders` には当たらない。管理者は `OCHAKAI_ADMINS` に書く。

設定が一行も無いあいだは、接続できる人全員が読み書きできる。最初の一行を
書くと、そのとき全員に制限がかかる。書いたら表示して確かめること。

読めない concept は、一覧、検索、取得、エクスポート、index に出ない。ただし、
読める concept の本文に読めない concept の id が書かれていれば、その id は
見える。サーバーは本文を書き換えないためである(0075 §3)。

### ochakai を使うのをやめたら、ナレッジはどうなるか

`ochakai export ./knowledge` で、全体を OKF v0.3 のバンドルとして書き出せる。
中身は markdown のファイルで、git に置け、OKF に対応するほかのツールでも
読める。`ochakai import` はその逆で、ほかのツールが作ったバンドルも取り込む。

検証などの記録は、書き出して取り込み直すと引き継がれない。何が残るかは
[デプロイの運用](guides/operating.md#backup-and-restore)、Git でレビューする
運用は[Git をレビュー経路にする](guides/git-review.md)にある。

### 維持者が止まったら、どうなるか

維持者は一人で([SUPPORT.md](../SUPPORT.md))、後任は決まっていない。

動いているデプロイは止まらない。接続先は自分のプロジェクトの Google Cloud
API だけで、ライセンスサーバーや外部のサービスには問い合わせない。ナレッジは
全部書き出せる。ライセンスは MIT で、フォークもできる。

新しいリリースは出なくなる。サポートするのは最新リリースだけなので
([互換性とサポート](compatibility.md#support))、脆弱性の修正も止まる。
そのときは、フォークして直すか、バンドルを書き出してほかへ移る。フォークで
変えるのは、`go.mod` の module 行と、`release.yaml` でイメージを push する
パスの二箇所で、CI の検査はそのまま使える。

### ホスティング版はあるか

無い。自分の Google Cloud プロジェクトなどに立てて使う。複数の組織の分を
まとめて運用する場合も、組織ごとにデプロイを立てるか、上のディレクトリの
権限で分ける(設計ドキュメント
[0119](spec/identity.md))。

### 自分のウェアハウスに接続したり、SQL を実行したりするか

サーバーはどちらもしない。ウェアハウスの資格情報も持たない。ochakai が
持つのは、`# Computation` の中の SQL と、`runtime`、`parameters`、
`executor`、`attester` に書かれた実行の条件で、それをそのまま返す。実行する
のは利用者のエージェントである。

### どれくらいの大きさのナレッジベースを扱えるか

上限は測っていない。人が一つずつ確かめる使い方を想定していて、規模は数千の
concept までを考えている。測ったことと測っていないことは
[デプロイの運用](guides/operating.md#capacity)にある。それより明らかに
大きくする予定があれば、
[Discussions](https://github.com/na0fu3y/ochakai/discussions) で知らせて
ほしい。

### Go のツールチェーンを入れずに試せるか

試せる。[リリースのアーカイブ](https://github.com/na0fu3y/ochakai/releases)に、
linux、macOS、Windows 向け(amd64 と arm64)のバイナリがある。チェックサムと
build provenance も付いている。

バイナリを入れずに、REST API を `curl` で直接呼んでもよい。
[データモデル](architecture.md#the-data-model)に、concept を作る `curl` の例が
ある。

### 「concept」とは正確には何か

YAML frontmatter の付いた markdown 文書一つのこと。
`queries/sales/monthly-revenue` のようなパスが id になる。型は frontmatter の
属性で、置き場所とは関係ない(設計ドキュメント 0075 §2)。concept どうしの
関係は本文の markdown リンクから読み取るので、links のような欄は無い(設計
ドキュメント 0136 §2)。`title` は省略でき、その場合は id の最後の部分が名前に
なる(同 §1)。
