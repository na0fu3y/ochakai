# トラブルシューティング

ローカルとクライアント側で起きる問題を扱う。ほかの問題は次のページにある。

- Google Cloud 側の問題(`/healthz` を GFE が横取りする、`NOT_AUTHORIZED`、
  IAM の伝播遅延):
  [デプロイガイドの §7](../../deploy/cloudrun/README.md#7-troubleshooting-in-a-security-hardened-org)
- MCP クライアントがまったく繋がらない:
  [MCP クライアントを繋ぐ](mcp-clients.md)

まず `ochakai whoami` を実行する。接続先のサーバー、それがどの設定で決まったか、
誰として接続しているか、サーバーが応答するか、サーバーのバージョン、書き込める
かどうかが出る。`$OCHAKAI_PRODUCER` を設定していれば `producer:`、読み書きの範囲を
制限されていれば `scope:`、サンドボックスか開発用のサーバーなら `posture:` の行も
加わる。

```
server:    http://localhost:8080 ($OCHAKAI_URL)
identity:  human:anonymous (plain http, no credentials)
health:    ok
version:   0.29.0
mode:      read-write
```

## CLI

**`ochakai: unknown command "--url"`。** フラグはサブコマンドの後に書く。
`ochakai --url … whoami` ではなく、
`ochakai whoami --url http://localhost:8080` とする。`ochakai` の直後の
単語は、常にコマンドとして読まれる。

**`health: error: … connect: connection refused`。** `server:` 行のサーバーが
listen していない。同じ行に、接続先がどの設定(`$OCHAKAI_URL`、`--url`、
`ochakai use`)で決まったかも出る。たいていは接続先が思っていたものと違う。
`OCHAKAI_URL` は `ochakai use` より優先されるので、以前 export したままの
シェルが残っていないか確かめる。

**`server answered 401 Unauthorized: resolve Google ID token: … gcloud
auth print-identity-token: ERROR: … Reauthentication failed`。** gcloud の
セッションが切れていて、再認証が要る。対話シェルで `gcloud auth login` を
実行する。エージェントや CI はプロンプトに答えられないので、サービスアカウントの
ADC を使う([mcp-clients.md](mcp-clients.md#what-the-bridge-needs))。

CLI は、資格情報を作れなければ認証なしでリクエストを送る。identity を読まない
デプロイ(公開デモやサンドボックス)ではそのまま使えるので、このエラーが
出るのは identity を求めるデプロイに接続したときだけである。同じ状態のとき、
`ochakai whoami` の identity 行は `human:anonymous (no Google
credentials found)` になる。

**書き込みが 403 で失敗し、`mode:` が `read-only` を示す。** デプロイに
`OCHAKAI_MODE`(`read-only` または `public`)が設定されている。このデプロイでは、
運用者も含めて全員の書き込みが拒否される。

## 検索

**`sort=usage lists concepts; it cannot be combined with a search query`、
HTTP 400。** フィードと検索語は一緒に指定できない。テキストで絞るなら検索語
だけを、フィードを順に読むならフィードだけを指定する。**どちらも指定しなければ
列挙になる。** フィルタに一致する concept が id 順に並び(`ochakai list --prefix
teams/growth`)、フィルタも無ければ全件が並ぶ。

**concept があるはずのベースで検索が何も返さない。**

- *検索が「退化している」と表示される。* `ochakai search` が stderr に
  `note:` の行を出す、Web UI の結果の上にその旨が出る、応答に
  `degraded: true` が入る。どれも、**そのときクエリを埋め込めなかった**という
  意味である。結果は字句検索だけで作られていて、語が違い意味だけが近い
  concept は入っていない([0114](../spec/search.md#検索語を埋め込めなかったとき))。
  検索語を変えても直らない。[起動](#startup)時のログを見て、デプロイが
  Vertex AI を呼べているか確かめる。埋め込みを設定していないデプロイは、
  もともと字句検索だけなので、この表示は出ない。
- *ひらがなだけの日本語クエリがヒットしない。* 字句検索は日本語を二文字ずつに
  切り、漢字かカタカナを含むものだけを使う。ひらがなだけの二文字は、ほとんどの
  文書に一致してしまうので使わない。助詞を避けて名詞で検索するか、embeddings を
  on にする。Google Cloud では既定で on だが、サービス identity が Vertex AI を
  呼べる場合に限る。on かどうかは[起動](#startup)時のログで分かる。
- *英語の質問が的外れな concept を返す。* 字句検索は、語がいくつ一致するかで
  順位を決める。そのため、機能語が三つ一致しただけの concept が、主題に合う
  concept より上に来ることがある。embeddings を on にすると改善する。
- *`--trust human-reviewed` を付けると何も返らない。* 取り込んだばかりの
  ベースでは、まだ誰も検証していないので空になる。trust tier は、この
  インスタンスで行われた検証だけで決まる。バンドルにあった `verified:` は、
  文書の主張として `x-ochakai-received` に残るだけである
  ([merge は verify ではない](git-review.md#merge-は-verify-ではない))。
  `ochakai verify <id>` か、Web UI の「検証」で検証する。
- *検証したはずの concept が unverified に戻っている。* 検証したあとに編集や
  移動をすると、その検証は tier に数えられなくなる。数えるのは**いまの内容**を
  確かめた検証だけである(rename は本文のリンクを書き換えるので、これに当たる。
  [0141](../spec/loop.md))。検証の履歴は
  消えておらず、`ochakai log` と REST の `?history` で読める。`ochakai get` の
  `verified` に出るのは、いまの内容に対する検証だけである。
  `ochakai list verified_at --trust unverified` で、こうした concept が先頭に
  並ぶ。内容を確かめて verify し直す。
- *保存されているはずの語が何にもマッチしない。* 削除された concept(却下
  されたものも含む)は、既定の検索に出ない。`--status` を付けると、さらに
  絞り込まれる。concept が無いと決める前に、フィルタを外して検索する。
- *embeddings は on なのにランキングが変わらない。* ベクトルは concept を
  書いたときに作られるので、on にする前からある concept には無い。
  `ochakai reembed` を実行する。

**スコアが無意味に見える。** スコアは並び順を決めるためだけの値で、字句検索と、
embeddings を併用した検索(hybrid)のあいだでは比べられない。件数を絞るには
`--limit` を使う。スコアの下限を指定する機能は無い
([0068](../spec/faces.md))。

## concept の書き込み

**`put --only-if-new` で 412。** その id には、すでに concept がある。
`--only-if-new` を外すか、別の id を選ぶ。

id の concept が削除済みなら、書き込むと、それまでの履歴を残したまま復活する。
ただし、削除前に verified か deprecated だった concept は、MCP からは復活
できない。人の判断が記録された場所を、新しい draft で置き換えないためである。
REST と CLI からは復活できる。却下も削除の一種なので、同じ規則に従う。draft の
まま却下された concept の id には、MCP からも書ける(設計ドキュメント
[0135](../spec/loop.md#裁定と-trust))。

**`put --if-match` で 404。** `--if-match` は既存の concept を置き換えるときに
使う。新規作成はしない。

**`put --if-match` で 412。** 送った `If-Match` が、concept の現在の `ETag` と
違う。読んでから書くまでのあいだに、ほかの誰かが書き込んでいる。何も書き込まれて
いないので、concept を読み直し、変更を当て直してもう一度送る。

**`invalid type "…"`。** type が空か空白だけか、NUL を含んでいる。それ以外の
値はどれも使える。推奨語彙に無い値も、`acme/Table` のように `/` を含むものも、
複数行や長いものも、OKF SPEC §4.1 のとおり有効である(決定 0167)。

**エージェントが `cannot replace … it is verified` を受け取る。** 意図した
動作である。MCP からは、verified か deprecated の concept の上書きや削除は
できない。くわしくは
[FAQ](../faq.md#can-an-agent-overwrite-or-delete-knowledge-a-human-verified)
にある。

## インポートとエクスポート

**`import` がファイルのスキップを報告する。** スキップしたファイルは、stderr に
`skip:` で始まる行で出て、サマリの件数にも入る
(`imported N concepts (…, M skipped)`)。スキップになるのは次の場合である。

- ファイルを保存できない(空、サイズ上限超過、使えないパス)
- サーバーが拒否した。サーバーのエラー文がそのまま出る。バンドルの残りは
  インポートされる
- インポートされなかった concept のファイルである

次の場合は、スキップとしては数えない。

- frontmatter に `type` が無い `.md`: concept にはならず、同じパスのまま
  ファイルとして入る(OKF SPEC §3.2、決定 0162)。例えば `notes/meeting.md`
  など。type をパスから推測することは無い(design doc 0075 §2)。`warn:` の行が
  出るが、`--strict` でも失敗にはならない。
- frontmatter がパースできない `.md`: `.markdown` に改名して入り、note が出る。
  以前の版が `.markdown` に改名して保存したファイルは、そのまま残る。
- `index.md`: サーバーに送られ、サブディレクトリの説明だけが保存される。一覧は
  サーバーが生成し直す(決定
  [0154](../decisions/0154-a-directory-says-what-it-is-for.md))。
- `log.md`: 取り込まれず、note が出る。`--strict` では失敗になる。
- 隠しパス(`.` で始まる名前): 捨てられる。出力にも件数にも出ない。

**すべてが想定より一段深いディレクトリにインポートされる。** アーカイブの中の
ディレクトリ構造は、そのまま使われる。全体が一つのディレクトリに包まれていれば、
そのディレクトリの下に入る。バンドルの namespace を保つための意図した動作で
ある。避けたければ、アーカイブを先に展開し、中のディレクトリをインポートする。

**インポートすると `unchanged` と表示される。** 保存済みのものと同じ concept は書き直さない。
再インポートで revision の履歴が増えないようにしている。

## ファイル

**ファイルが拒否される。** 理由は次の三つのどれかである。

- 空である
- 1 ファイルあたり 5 MiB の上限を超えている
- ochakai で使えない名前である(パスの一区切りでない名前、または `*.md`)

件数の上限は無く、メディアタイプを理由に拒否されることも無い。

ファイルの種類は、クライアントの申告を使わず、バイト列を sniff して決める。
画像・PDF・プレーンテキストはブラウザでそのまま表示され、それ以外は sandbox を
付けてダウンロードになる。SVG や HTML の中のスクリプトは、ochakai の origin では
実行されない。

**ファイルの中身が検索に出てこない。** ファイル名は常に検索できるが、中身は
embeddings が on のときだけ検索できる。画像や PDF には、ファイルに対応した
モデルも要る。v0.29.0 より後に新しく作ったベースは、既定で対応モデル
(`gemini-embedding-2`)を使う。

それ以前からあるベースは `gemini-embedding-001` のままなので、モデルを指定する:
`OCHAKAI_EMBEDDINGS=projects/<p>/locations/global/publishers/google/models/gemini-embedding-2`。
location は `global`・`us`・`eu` のいずれかで、テキストはそこへ送られる。設定を
変えたら `ochakai reembed` を実行する。実行しないと、前からあるファイルの
中身は検索できない。

## Web UI

**API には concept があるのに UI が空。** `ochakai ui` の接続先が、curl で確かめた
サーバーと違うことがある。接続先は、起動時のログと `ochakai whoami` で分かる。

**編集が誤った identity で記録される。** ローカルの `ochakai ui` からの編集は、
自分の名前で記録される。デプロイした `ochakai serve-ui` からの編集は、既定では
サービスアカウントの名前になる。編集した人の名前を
`human:you via process:webui-sa` のように残すには、次の両方を設定する
(design doc 0065 §5)。

- `OCHAKAI_IAP_AUDIENCE` を設定する
- サーバーの `OCHAKAI_DELEGATING_CALLERS` に、webui のサービスアカウントを書く

<a id="startup"></a>

## 起動

**`docker compose … up` が `Bind for 0.0.0.0:8080 failed: port is
already allocated` で止まる。** 別のインスタンスか無関係なプロセスが、8080 番を
使っている。`deploy/compose.yaml` ではポートが固定なので、override ファイルで
変える(`docker compose -f deploy/compose.yaml -f ports.yaml up -d`)。

```yaml
services:
  ochakai:
    ports: !override
      - "8123:8080"
```

そのあと `ochakai use http://localhost:8123` で接続先を変える。**8080 番を使って
いたのが別の ochakai だった場合は、書き込む前に必ず `ochakai whoami` の
`server:` 行を確かめること。** 起動の失敗に気づかないまま import すると、別の
インスタンスに書き込んでしまう。

**`/mcp` だけが `Forbidden: invalid Host header "…"` を返す。** 認証は通り、
`/api/v1` も普通に答えるのに、MCP の呼び出しだけが 403 になる。**前段が
loopback で ochakai に繋いでいる構成**で起きる。例えば、トンネル
(`cloudflared`・`ngrok`)、サイドカーのプロキシ、手元の TLS 終端である。

MCP の SDK は、loopback で listen しているのに `Host` が loopback でない
リクエストを、DNS rebinding の疑いで断る。前段からの正当なリクエストも、
これと区別できない。直すには、前段の向き先を `127.0.0.1` から LAN のアドレス
(コンテナならそのアドレス)に変える。トークンは同じものが使える。Cloud Run の
コンテナは loopback 以外のアドレスで受けるので、この問題は起きない。

**embedding の設定を変えたら、意味検索の結果が出なくなった。**
`ochakai reembed` を実行してベクトルを作り直す。この処理には Vertex AI の料金が
かかる。終わるまで、ランキングは字句検索だけになる。

`OCHAKAI_EMBEDDINGS` で別のモデルを指定すると、古いモデルのベクトルは残るが、
検索には使われない。幅の違うモデルなら、ベクトルのテーブルが空で作り直される。
どちらもログに出る。ベクトルは concept から作り直せるので、ナレッジは失われない
(design doc
[0147](../spec/search.md#どこでどのモデルで埋め込むか))。

**`pgvector is required for semantic search, and this role may not
create it`。** 管理者として一度 `vector` を作成する。デプロイガイドの §3 の
bootstrap SQL で作成できる。`OCHAKAI_EMBEDDINGS` でモデルを指定したデプロイは、
作成するまで起動しない。プロジェクトを自動検出しただけのデプロイは、これを
ログに出し、字句検索だけで動く。

**ログに `semantic search off: Vertex AI did not answer for this
deployment` と出る。** 起動時に Vertex AI を試しに呼んで、失敗している。
ほとんどの場合、サービス identity に `roles/aiplatform.user` が無いか、
`aiplatform.googleapis.com` が有効になっていない。設定して再起動する
(デプロイガイド §4)。そのロケーションに既定のモデルが無い場合にも出る。
その場合は、使えるモデルを `OCHAKAI_EMBEDDINGS` で指定する。指定した
ロケーションに本文と検索クエリが送られる。

**ログに `semantic search off` で始まる行が出る。** 意味検索が無効になっている
ことと、その理由を示す、起動時のログである。
稼働中のインスタンスで何が有効かを知りたいときは、これを見るのが一番早い。
それぞれの意味は[operating.md](operating.md)にある。
