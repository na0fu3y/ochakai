# 要件と設定

<a id="requirements"></a>

## 要件

**本番で動かすとは Google Cloud で動かすことである。** デプロイに誰が
届くかは Cloud Run の IAM チェックが決め、Cloud SQL はサービスアカウント
を認証する — これが ochakai が自前の秘密を一つも持たない理由であり、
他のクラウドやオンプレミスで動かす手段をサポートしない理由でもある
(設計ドキュメント [0065](design/0065-identity-and-provenance.md) §1、
[0003](design/0003-gcp-only.md))。持ち運べるのはナレッジであって、
ランタイムではない — OKF バンドルとして往復するので、離れることは何から
離れるかに依存しない。`deploy/compose.yaml` は同じバイナリを認証オフで
ローカルに動かす — 本番の縮小版ではなく、開発用のハーネスである。

**既定では認可は無い。** 到達できるかどうかがアクセスモデルのすべてで
ある — 下の[認証に設定はない](#authentication-has-no-configuration)を
見よ。ディレクトリごとに閲覧者と編集者を持たせる**任意の**アクセス
ポリシーは、設計ドキュメント
[0109](design/0109-a-directory-has-readers-and-writers.md) が足した
(`OCHAKAI_ADMINS` と `ochakai access`)。**付与を一つも書いていない
デプロイの挙動は、この段落の一行目のままである** — エージェントの turn
だけが例外で、ポリシーの有無によらず、読めるのは問うた本人と
`OCHAKAI_ADMINS` の管理者だけである。

**PostgreSQL、それに `pg_trgm`。** 最初のマイグレーションがこの拡張を
作るので、`CREATE EXTENSION` の権限を持たないユーザーで動かすデータ
ベースは、管理者が一度だけ作っておく必要がある — deploy ガイドの
bootstrap SQL はそのためにある。**検索はもうこれを引かない**:
migration 0036 が字句索引を `tsvector` の列に移し、trigram 索引には
読み手が一人もいなくなった。それでも要るのは、スキーマが最初の
マイグレーションから再生されるからで、0001 と 0016 が作る trigram 索引
を 0036 が落とす — その往復のためだけに残っている。セマンティック検索は同じ要領で `vector`
(pgvector)を足す — Google Cloud 上では既定で有効であり、ベクトルを
持てないデータベースは、検出されたデプロイであれば失敗ではなく字句検索
へフォールバックする。それが無くてもプレーンな PostgreSQL で足りる。
CI と deploy ガイドはどちらも Postgres 17 で動かしている。

**サーバーには Docker が要る。クライアントのコマンドにはバイナリが
要る。** README のクイックスタートは `ochakai use`・`ochakai import`・
`ochakai search` を手元で動かすので、compose の Docker に加えて CLI が
要る — `go install github.com/na0fu3y/ochakai/cmd/ochakai@latest`
(`go.mod` が名指す toolchain が要る。Go 1.21 以降ならそれを自動で
取ってくる)か、
[リリースアーカイブ](https://github.com/na0fu3y/ochakai/releases)である。
**Docker だけで済ませる**なら、compose のコンテナが同じバイナリを
持っている: `docker compose -f deploy/compose.yaml exec ochakai
/ochakai import /examples/demo`(`examples/` はコンテナの `/examples`
にマウントされている)。あるいは API を直接叩いてもよい — CLI が
やっているのはそれだけなので、一行の `curl` で書き込む版は
[データモデル](architecture.md#the-data-model)にある。

<a id="environment-variables"></a>

## 環境変数

| 環境変数 | 説明 |
|---|---|
| `OCHAKAI_DATABASE_URL` | Cloud SQL の接続文字列(必須) |
| `OCHAKAI_DB_IAM_AUTH` | `true` で Cloud SQL IAM データベース認証を有効にする: 接続パスワードは短命の IAM トークンになるので、接続文字列は秘密を運ばない |
| `OCHAKAI_GCS_BUCKET` | ファイルの実体を置くバケット(認証は ADC — キーは無い)。既定: 未設定 — ファイルの実体は PostgreSQL に置かれる(1 オブジェクト 5 MiB まで。決定 [0156](decisions/0156-files-live-in-postgres-without-a-bucket.md))。ファイルが多い・大きいデプロイは名指す。**後から名指しても、それまで PostgreSQL に置いたファイルはそこから読まれ続け**、新しいファイルだけがバケットに行く |
| `OCHAKAI_EMBEDDINGS` | このデプロイが**どう埋め込むか**を一語で言う(設計ドキュメント [0147](design/0147-search-and-the-default-a-base-was-made-with.md))。未設定 / `on`: Google Cloud 上で動いていれば、ochakai はメタデータサーバーから自分の**プロジェクト**を読み、製品既定のモデルで埋め込みを有効にする — 設定することは何も無い。**既定のモデルと場所は、データベース(ベース)が作られたときに決まる**(設計ドキュメント [0147](design/0147-search-and-the-default-a-base-was-made-with.md) §1.2): v0.29.0 より後のリリースで新しく作ったベースは `gemini-embedding-2` を **`global`** で使い(画像・PDF も中身で検索できる代わりに、本文と検索クエリは `global` の Vertex AI に送られる)、それ以前からあるベースは `gemini-embedding-001` を**動いているリージョン**で使い続ける(asia-northeast1 に立てたなら asia-northeast1 に送られる。アップグレードしても変わらない)。古いベースでリージョンが読めなかったときは埋め込みを有効にしない — 誰も選んでいないリージョンにテキストを送るより、字句検索で動くほうを選ぶ。その場所にモデルが無ければ起動時の問い合わせがそう答え、同じく字句検索に落ちる。export して別のデータベースに import し直したベースは新しいベースとして扱われる。実際に Vertex AI を呼べるかどうかは設定ではなく IAM(`roles/aiplatform.user`)が決め、起動時に一度だけ問い合わせる(設計ドキュメント [0147](design/0147-search-and-the-default-a-base-was-made-with.md))。Google Cloud の外にはメタデータサーバーが無く、何も有効にならない。`off`: 放っておけばハイブリッドになるデプロイを字句検索だけで動かす — Vertex AI は一度も呼ばれない。**Vertex AI のモデル resource name**(`projects/<project>/locations/<location>/publishers/google/models/<model>`): そのモデル・リージョン・プロジェクトで埋め込む。新しいベースでテキストをリージョンに留めたいなら `…/locations/<region>/publishers/google/models/gemini-embedding-001`、古いベースで画像・PDF のファイル検索を使いたいなら model を `gemini-embedding-2`、location を `global`(または `us`/`eu`)にして `ochakai reembed` を走らせる。名指したデプロイはセマンティック検索を**要求した**ことになり、Vertex AI か pgvector が無ければ起動を拒否する(検出しただけのデプロイが字句検索へフォールバックするのと対照的である)。ベクトルの次元は設定ではなくモデルごとの定数で(現在はどちらのモデルも 768)、ochakai が知らないモデルは起動エラーにする — 幅を推測すれば、保存済みのベクトルと比べられないものを書くことになる。ベクトルは concept が書かれたときに書かれるので、埋め込みが届く前に読み込んだベースや、model を変えた後のベースは、`ochakai reembed` を走らせるまで埋め込まれないままになる。三つのどれでもない綴りは、推測せず起動エラーにする。既定: 検出できた場所では on |
| `OCHAKAI_AGENT` | このデプロイ自身の**データエージェント**を入れ、そのモデルを名指す(設計ドキュメント [0142](design/0142-ochakai-carries-a-data-agent-that-does-not-rule.md))。**既定は off で、未設定のあいだ ochakai は今日と一バイトも変わらない。** **勧めるモデルは `gemini-3.8-flash`** で、これは `global` にしか居ないので resource name で名指す: `projects/<project>/locations/global/publishers/google/models/gemini-3.8-flash` — 問いと読んだ concept は `global` で処理される。モデル id だけ(例 `gemini-2.5-flash`): メタデータサーバーから読んだこのデプロイの**プロジェクトとリージョン**で動かす — テキストは動いているリージョンで処理される。**リージョンごとに答えるモデルは違う**: 2026-09 の asia-northeast1 では `gemini-2.5-flash` が答え、`gemini-3.x` 系は `global` にしか無い(設計ドキュメント 0142 §10、2026-09-25 に `gemini-3.8-flash` でも確かめた)。**Vertex AI のモデル resource name**(`projects/<project>/locations/<location>/publishers/google/models/<model>`): そこで動かす。呼ぶのはサービスの身元で、API キーは読まない(`roles/aiplatform.user` が要る)。**名指したデプロイはエージェントを要求したことになり**、リージョンが読めない・モデルがそのリージョンで答えない・権限が無い、のどれでも起動を拒否する — 別のリージョンに黙って送ることはしない。エージェントは Web UI のレビュー画面と `POST /api/v1/agent` から使え、**呼び出した人として読み、書くのは新しい draft だけで(`process:ochakai via <呼び出した人>` として記録される。`read-only` では書かない)、何も裁定しない**。在る concept を書き換えるのは、裁定されていない draft の次の版をエージェントが提案し、問うた人が適用したときだけである(設計ドキュメント [0149](design/0149-the-agent-proposes-and-the-person-applies.md))。数字が要る問いには SQL を**提案**するが、サーバーは SQL を実行しない — 走らせるのはそれを読んだ人自身で、手元の `ochakai ui` ならそのまま走り(プロキシが本人の gcloud の身元で、BigQuery の dry run で SELECT と分かったものだけ、上限 10 GiB)、チームの Web UI では `OCHAKAI_OAUTH_CLIENT_ID` があれば走る。`OCHAKAI_MODE=public` / `sandbox` とは組み合わせられない(誰も名乗らない呼び出しに運用者のモデルを開かない)。`off` のような綴りは、off が既定なので起動エラーにする。既定: 未設定(off) |
| `OCHAKAI_OAUTH_CLIENT_ID` | チームの Web UI(`serve-ui`)が BigQuery を**本人の身元で**読めるようにする Google OAuth の Web クライアント ID(`<number>-<id>.apps.googleusercontent.com`、設計ドキュメント [0142](design/0142-ochakai-carries-a-data-agent-that-does-not-rule.md) §4)。使い道は二つ — エージェントが提案した SQL を走らせることと、ホームの「BigQuery から取り込む」でデータセットのスキーマを読み、テーブルの draft を作ること([0148](design/0148-the-empty-base-fills-from-the-page-too.md))。**secret ではない** — 公開の識別子で、`stats` がページに渡し、ページが Google のサインインをポップアップで開いて `bigquery.readonly` のトークンを受け取り、BigQuery を直接呼ぶ。トークンはページのメモリにだけあり、サーバーには届かない。実行するのは、提案を読んだ人が「実行」を押したとき、またはその人が会話ごとに一度「以後の SQL も確かめずに実行する」に同意したあとで(同意は会話が終われば消え、人が何も書かずに続けて走るのは 6 本まで)、一回の課金上限は 10 GiB。Google Cloud のコンソールで種類「ウェブアプリケーション」のクライアントを作り、**承認済みの JavaScript 生成元**に serve-ui のオリジン、**承認済みのリダイレクト URI** に `<オリジン>/oauth.html` を登録する。手元の `ochakai ui` はこれを使わない — ポップアップを出さず、プロキシが実行する(`OCHAKAI_AGENT` の行)。**`OCHAKAI_AGENT` 無しでも設定できる** — スキーマの取り込みはモデルを要らない。クライアントの作り方を含む手順の全体は[デプロイガイド §4c](../deploy/cloudrun/README.md#4c-optional-the-data-agent)にある。既定: 未設定(チームの Web UI は提案された SQL を見せるだけで、利用者が自分で走らせて結果を貼る) |
| `OCHAKAI_BIGQUERY_PROJECT` | Web UI(`ochakai ui` と serve-ui のどちらも)が提案された SQL を走らせるとき、およびスキーマを取り込むときに**課金するプロジェクト**(Google Cloud のプロジェクト ID)。設定すると、ページは課金プロジェクトの欄を出さず、全員がこのプロジェクトで実行する — 利用者に要るのは、このプロジェクトで BigQuery のジョブを作る権限(`roles/bigquery.jobUser`)と、読むデータへの読み取り権限だけで、プロジェクト ID を知っている必要は無い。未設定なら、ページが実行のたびに欄を出し、利用者が自分のプロジェクトを書く(ブラウザごとに覚える)。`stats` の `agent.bigquery_project` としてページに渡る(エージェントが off でも載る)。`OCHAKAI_AGENT` 無しでも設定でき、プロジェクト ID として読めない綴りは起動エラーにする。既定: 未設定(利用者が書く) |
| `OCHAKAI_ADMINS` | このデプロイを管理する principal をカンマ区切りで並べる — `human:<name>` / `process:<name>`、または全認証済み呼び出し元を指す `*`(台帳の actor と同じ綴り、設計ドキュメント [0065](design/0065-identity-and-provenance.md) §2)。管理者は全部を読み書きでき、アクセスポリシー(`ochakai access`)を編集でき、バンドル全体を取る操作 — export の tar・`move`・`reembed` — を実行できる(`stats` は寄せていない: 範囲を持つ利用者も自分の数を読め、答えが何を数えたかを言う、設計ドキュメント [0123](design/0123-the-numbers-say-what-they-counted.md))。他人のエージェントの turn を読めるのも管理者だけで、これはポリシーが無くても変わらない。**これがデータではなく設定なのは、ポリシーを編集できる者をポリシーの中で決められないからである**(編集できる者は自分に何でも付与できる)。secret は増えない: 増えるのは名前の一覧である。**空(既定)なら認可は存在しない** — 誰も他人の turn を読まないことを除いて。ただしアクセスポリシーの行が既にあるのに空だと、誰もそれを編集できないので**起動を断る**(設計ドキュメント [0109](design/0109-a-directory-has-readers-and-writers.md) §3)。綴りが principal として読めない値も起動エラーである。既定: 空 |
| `OCHAKAI_DELEGATING_CALLERS` | `Ochakai-On-Behalf-Of: human:tanaka@example.co.jp` でエンドユーザーの identity を転送してよい呼び出し元 identity を、カンマ区切りで並べる(`*` で認証済みの呼び出し元すべて)。ochakai を組み込み、多くの人に使わせるアプリケーションのためのもので — これが無いと、そのアプリの利用者は全員アプリの一つのサービスアカウントに潰れてしまう。記録されるのは常に両方の identity であり(`human:tanaka@… via process:app-sa@…`)、転送された側だけになることは無い。既定: 空、委譲は off。一覧に無い呼び出し元からのヘッダは、黙って無視せず 403 にする(設計ドキュメント [0065](design/0065-identity-and-provenance.md) §3) |
| `OCHAKAI_PRODUCER` | `ochakai` CLI 専用: CLI を動かしているソフトウェアを `<producer>/<version>` の形で名乗る — 例 `claude-code/2026.07`。`Ochakai-Producer` として送られ、行為者の**隣に**記録される(`human:tanaka@… using claude-code/2026.07`)のであって、行為者に取って代わることは無い — CLI をシェルアウトで叩くエージェントが、操作者の名前だけの下に書き込むことをやめさせるためのものである。認証済みの呼び出し元は誰でもこのヘッダを送ってよい — 名乗るのは呼び出し元自身のビルドであって他人の identity ではないので、許可リストで絞る必要が無い — 不正な値は黙って捨てず 400 にする。MCP の面では、ヘッダが無ければ同じ値をクライアントの `initialize` 情報から取る。既定: 未設定、何も宣言しない(設計ドキュメント [0065](design/0065-identity-and-provenance.md) §4) |
| `OCHAKAI_IAP_AUDIENCE` | `ochakai serve-ui` 専用: 検証する IAP JWT の audience。これにより、ブラウザからの編集が `process:<webui-sa>` ではなく、サインインした本人(`human:tanaka@… via process:<webui-sa>`)として記録されるようになる。サーバー側の `OCHAKAI_DELEGATING_CALLERS` に webui のサービスアカウントを入れておく必要がある。設定すると、IAP が署名していないリクエストはサービスアカウントとして記録せず、拒否するようになる。既定: 空、利用者ごとの provenance は off(設計ドキュメント [0065](design/0065-identity-and-provenance.md) §5) |
| `OCHAKAI_MODE` | このデプロイが**何であるか**を一語で言う — 姿勢は排他的なので、綴れるのは一つだけである(設計ドキュメント [0066](design/0066-four-postures-one-word.md) §1)。未設定は通常の姿勢: 誰が届くかは Cloud Run IAM が決め、届いた者は読み書きできる。`read-only` はナレッジを変えずに提供する — すべての書き込みは 403 になり、MCP は書き込み系のツールを一切提供せず、web UI も失敗するだけのボタンを描かなくなる。参照専用のインスタンスや、移行の間ベースを凍結する用途に。これは認可ではない: 呼び出し元を見ておらず、操作者も同じように拒否する(設計ドキュメント [0066](design/0066-four-postures-one-word.md) §2)。`public` は誰でも届いてよいデプロイの姿勢である — デモや、配布用の参照専用コピーに。**identity を一切読まない**: `Authorization` ヘッダは無視され(手前に Cloud Run IAM が無ければ署名を誰も検証していないので、信じれば任意の呼び出し元が任意の人物を名乗れてしまう)、委譲も無視され、呼び出し元は全員 `human:anonymous` になり、誰も拒否されない。read-only を**含む** — 誰が尋ねたかを記録しないことは、何も書き込まれないときにしか正当化できないからである(設計ドキュメント [0066](design/0066-four-postures-one-word.md) §3)。`dev` はローカル開発専用: 認証は off で、すべてが `human:anonymous` として動く — デプロイでは絶対に使わない。**そして dev も自分でそう言う**: `GET /api/v1/stats` が `insecure_dev: true` を返し、Web UI は全ページにバナーを出す。ここで消えるのは「人が確認した」の意味である — 誰も認証されていないベースでは、裁定に載る identity は名乗られたとおりのものでしかない。言われる必要があるのは、**言われても使ってしまった**デプロイのほうである。`sandbox` は**その四つ目のセルを意図して配る**姿勢である(設計ドキュメント [0087](design/0087-a-sandbox-says-it-is-one.md)): 匿名で、書けて、運用者が定期的に復元する。ループを試せる唯一の公開姿勢で、`GET /api/v1/stats` が `sandbox: true` を返し Web UI がバナーを出す — **言わないサンドボックスは、そこに書いた人の作業を盗む**。miss は記録しない(public と同じ理由)。利用状況のテレメトリはどの姿勢でも記録される。サーバー自身の観測だからである。これらのどれでもない綴りは、推測せず起動エラーにする。既定: 未設定 |
| `OCHAKAI_RECORD_MISSES` | `false` にすると、どの concept の言葉にも一致しなかった検索を ochakai が残さなくなる(埋め込むデプロイではベクトルが近いものを返していても数える)。miss はここで唯一、呼び出し元がキュレーションしたのではなく打ち込んだものなので、切り替えが用意されている: off にすると `ochakai stats` は `misses -` を返し、ゼロではなく「測っていない」と言う。それ以外のループの計測は変わらない。公開デプロイ(`OCHAKAI_MODE=public`)はどちらにしても何も残さない — identity を読まないので、見知らぬ相手が何を尋ねたかを集めない。生の利用イベントと同じく 180 日保持する(設計ドキュメント [0141](design/0141-a-miss-is-read-off-the-words.md) §4)。既定: on |
| `OCHAKAI_OIDC_ISSUER` | Google Cloud の外で**誰が呼んでいるかを言う二つ目の方法**(設計ドキュメント [0086](design/0086-a-second-way-to-say-who-is-calling.md))。OpenID Connect 発行者の URL(`https://` のみ)を書くと、ochakai が Bearer トークンの**署名・発行者・audience・有効期限を自分で検証する** — Cloud Run ではプロセスの手前で IAM が済ませているチェックを、ここでは中で行う。**secret は増えない**: 検証に使うのは発行者が公開している公開鍵であり、共有鍵系のアルゴリズムは受け付けない。`OCHAKAI_OIDC_AUDIENCE` と必ず対で設定する(片方だけは起動時エラー)。`OCHAKAI_MODE=dev` / `public` とは併用できない — どちらも「identity を読まない」と言っている姿勢だからである。**この経路は `Authorization` だけを読む**(設計ドキュメント [0121](design/0121-each-path-reads-its-own-header.md)) — Cloud Run 経路が `X-Serverless-Authorization` を優先するのは、二本のうち Google が検証したのがそちらだけだからで、自分で検証するデプロイにその理由は無い。だから **Cloud Run IAM の後ろにも置ける**: 到達は IAM が、誰であるかは発行者が決める。**`https://accounts.google.com`(Google Workspace)を名指すと**、JWT でない Google のアクセストークンを Google の tokeninfo に問い、この OAuth クライアントに発行されたこと・期限内・確かめられた email を確かめる(最長 5 分覚える)— Claude のコネクタの形で、`/mcp` の 401 が発行者と `scope="openid email"` を教える(設計ドキュメント [0151](design/0151-claude-reaches-the-knowledge-through-the-persons-google-sign-in.md))。`OCHAKAI_DELEGATING_CALLERS=*` とは併用できない(検証された誰もが任意の人物を名乗れるため)。既定: 未設定(Cloud Run が検証したものを読む) |
| `OCHAKAI_OIDC_AUDIENCE` | このデプロイが答える `aud` クレーム。省略できないのは、audience を見ない検証が、**同じ発行者が別のサービスのために発行したトークン**を受け入れてしまうからである(`aud` が存在する理由)。記録される名前は、発行者が verified と言った email なら人として、そうでなければ `sub` を process として記録する — 発行者が請け合わないアドレスで provenance を作れば、それは誰でも名乗れる名前になる。発行者が Google なら **OAuth クライアント ID**(`…apps.googleusercontent.com`)を書く — Google のアクセストークンの `aud` はそれである(0151) |
| `PORT` | 待ち受けポート(既定 `8080`) |
| `NO_COLOR` | 空でない値が入っていると、CLI は端末でも太字・dim を出さない(設計ドキュメント [0111](design/0111-weight-for-the-eye-and-only-for-an-eye.md))。ochakai が定義した名前ではなく、多くのプログラムが同じ意味で読む既存の綴りを読んでいる — 値は見ず、**在ることだけ**を見る。既定では、標準出力が端末のときだけ太字と dim が付き、パイプ・リダイレクト・`--json` には一切出ない。サーバー側の設定ではない |

クライアント側のコマンドは `OCHAKAI_URL` を読む — 話しかけるサーバーを、
`ochakai use` で選んだものより優先する。残りは
[CLI リファレンス](cli.md)にある。

**この表に無い `OCHAKAI_*` を置くと、`serve` と `serve-ui` は起動しない**
(設計ドキュメント
[0112](design/0112-a-start-refuses-a-variable-it-does-not-read.md))。
エラーはその名前を挙げ、ochakai が読む名前を並べる。打ち間違いと、畳まれた
古い綴り(`OCHAKAI_VERTEX_PROJECT` など)がそのまま残っているデプロイを
捕まえるためのもので、**どちらもこれまでは黙って既定値で起動していた**。
Cloud Run では起動しないリビジョンにトラフィックは移らないので、直前の
リビジョンが答え続ける。名前を消せば次のデプロイは通る。クライアント側の
コマンドはこの検査をしない。

**素通りする名前が二種類ある。** この repo 自身の harness が使う
`OCHAKAI_TEST_*` と、ochakai が配っているものが読む二つ —
想起フックの `OCHAKAI_RECALL_LIMIT`
([examples/claude-code](../examples/claude-code/README.md))と、BigQuery
カタログの job の `OCHAKAI_ID_TOKEN` である。どちらもサーバーは読まない
が、export した shell からサーバーを上げるのは誤設定ではないので止めない
(0112 §4)。打ち間違いは素通りしない — 一覧に載っている綴りだけである。

<a id="authentication-has-no-configuration"></a>

## 認証に設定はない

デプロイに届く者は誰でも、すべてを読み書きできる。それで何が買えるかは
[README の refusal 表](../README.md#what-it-refuses)にある。

**境界が要るなら、二つの答えがある。** 一つは変わらず**デプロイを分ける**
ことで、Cloud Run のサービスと同じ Cloud SQL インスタンスの中の別データ
ベースを足すだけで済み、到達(Cloud Run IAM)と DB(Cloud SQL IAM)の
二層で効く([faq](faq.md#誰が読み書きできるか))。もう一つは、**同じ
バンドルの中にディレクトリ単位の閲覧者と編集者を置く**ことである(設計
ドキュメント [0109](design/0109-a-directory-has-readers-and-writers.md))
— 部門ごとに秘匿しつつ全社の用語集を検証済みのまま共有する、という
分割では買えないものが要るときの答えで、`ochakai access` が
ポリシーの表示と置き換えを行う。管理者は `OCHAKAI_ADMINS` が名指し、
バンドル全体を取る操作(export・`move`・`reembed`・ポリシー自身)は
そこに寄せてある。**`stats` は寄せていない** — 範囲を持つ利用者は自分の
数を読め、答えが `scope` で何を数えたかを言う(設計ドキュメント
[0123](design/0123-the-numbers-say-what-they-counted.md))。**塞げないものが一つある**: 読める concept の
本文が隠した id を名指していれば、その id は本文の中で読める(0109 §4.1)。

**Google Cloud の外では、認証だけが第二の経路を持つ**(設計ドキュメント
[0086](design/0086-a-second-way-to-say-who-is-calling.md))。
`OCHAKAI_OIDC_ISSUER` と `OCHAKAI_OIDC_AUDIENCE` を設定したデプロイは
トークンを自分で検証するので、`dev`(誰も認証しない)と `read-only`
(誰も認証せず書き込みも断る)の二択ではなくなる。

**この経路は `Authorization` だけを読む**(設計ドキュメント
[0121](design/0121-each-path-reads-its-own-header.md))。Cloud Run 経路が
`X-Serverless-Authorization` を優先するのは、二本のうち Google が検証した
のがそちらだけだからで、自分で検証するデプロイにその理由は無い。だから
**OIDC を Cloud Run IAM の後ろに置ける** — 到達は Cloud Run IAM が、誰で
あるかは運用者の発行者が決める二重の関門で、クライアントは Google の
トークンを `X-Serverless-Authorization` に、発行者のトークンを
`Authorization` に置く(Google が二本に分けているのはこのためである)。
`X-Serverless-Authorization` しか無いリクエストは、そう名指して 401 に
なる。**認可が生まれるわけ
ではない** — 発行者が請け合った相手は、Cloud Run の場合と同じく全部を
読み書きできる。検索は字句のみになる(埋め込みは Vertex AI か、無いか)。

ochakai は、Cloud Run が IAM チェックの後に転送してくる呼び出し元の
identity(人には `human:<email>`、サービスアカウントには
`process:<sa-email>`)を読み、provenance として記録する — それ以外の
用途では参照しない。到達性 — そもそも誰がデプロイに届いてよいかを
決めること — は完全に Cloud Run IAM の仕事である。上の `OCHAKAI_MODE`
は、届いた呼び出し元にできることを絞る(`read-only`)か、誰であるかの
記録自体をやめる(`public`)かのどちらかであり、どちらも認可ではない —
どちらも、尋ねているのが誰かを見ていないからである。呼び出し元を見る
仕組みはアクセスポリシー一つだけで、それは既定では空である(0109)。

コストを切り詰めたデプロイの完全な手順(月 $10 程度)は
[deploy/cloudrun/README.md](../deploy/cloudrun/README.md) にある。
セキュリティ強化のチェックリスト(org-policy によるガードレール、
private IP、最後のパスワードを退役させる、など)もそこに含まれる。
