# MCP クライアントを繋ぐ

ochakai は `/mcp` で、streamable HTTP の MCP サーバーを提供する。繋ぎ方は
二つある。

- **URL**: クライアントの設定に `/mcp` の URL を書く。呼び出し元の
  identity を読まないサーバーで使える。
- **ブリッジ**: クライアントに `ochakai mcp-stdio` を起動させる。どの
  サーバーでも使える。

どちらを使うかは、次の二つで決まる。

**サーバーが identity を読むか。** 読むサーバーには、すべてのリクエストに
Google の ID トークンが要る。MCP クライアントはこのトークンを発行できない
ので、ブリッジを使う。ブリッジは stdin/stdout で MCP を話し、ほかの
クライアントコマンドと同じ方法で identity を決め、JSON-RPC メッセージを
そのまま転送する(設計ドキュメント
[0145](../spec/faces.md))。
クライアントの設定に資格情報は書かない。

読まないサーバーには、ローカルの `dev` のほか、公開された `public` と
サンドボックスがある(設計ドキュメント
[0066](../spec/deployment.md#姿勢-ochakai_mode))。`ochakai whoami` を実行
すると、`dev` とサンドボックスでは `posture:` の行が出る。`public` では出ず、
`mode: read-only` とだけ表示される。

**クライアントが URL を開けるか。** コマンドを起動して stdio で話すこと
しかできないクライアントでは、どのサーバーに対してもブリッジを使う。

ブリッジを使うときは、先に[必要なもの](#what-the-bridge-needs)を揃える。

| クライアント | identity を読まないサーバー | identity を読むサーバー | 設定の置き場所 |
|---|---|---|---|
| [Claude Code](#claude-code)* | URL | ブリッジ | `.mcp.json`、または `claude mcp add` |
| [Claude Desktop](#claude-desktop) | ブリッジ(または [`.mcpb`](#claude-desktop)) | ブリッジ | `claude_desktop_config.json` |
| [その他のクライアント](#その他のクライアント) | URL | ブリッジ | クライアントごと(下の表) |
| [Claude のコネクタ](#clients-that-cannot-reach-your-deployment)(claude.ai・Cowork・モバイル・Desktop) | 公開デプロイなら接続できる | **トークンを自分で検証するデプロイなら接続できる**(Google Workspace でサインイン) | Claude の組織設定 |
| [その他のホスト型アシスタント](#clients-that-cannot-reach-your-deployment) | 公開デプロイなら接続できる | 接続できない | 製品ごと |

\* Claude Code はシェルを使えるので、MCP より [CLI を推奨する](#claude-code)。

何もインストールせずに試すなら、公開デモの URL を使う。Claude Code なら
次の一コマンドで繋がり、Go も gcloud も要らない。

```sh
claude mcp add --transport http ochakai https://demo.ochak.ai/mcp
```

`deploy/compose.yaml` を使ってローカルの `docker compose` で動かしている
サーバーの URL は、`http://localhost:8080/mcp` である。

## 使えるツール

| ツール | 説明 |
|---|---|
| `search_concepts` | 型をまたいで検索する。順位は検索語との一致で決まり、verified な concept には小さな加点がある。データの質問はここから始める。返るのは `limit` 件までで、二ページ目は無い |
| `list_concepts` | レビュー用のフィードを最後まで順に読む(`verified_at` / `usage` / `failed` / `stale_after`)。`sort` を省いて `prefixes` を渡すと、そのディレクトリの下をパスの順に列挙する。続きは `cursor` で取る。検索ではないので `query` は受け付けない(設計ドキュメント [0096](../spec/faces.md#同じ機能はどの面でも同じ意味を持つ)) |
| `get_concept` | concept を一件、OKF ドキュメントとして取得する。ファイルのメタデータと、本文からこの concept にリンクしている concept の一覧(`linked_from`)も返る。metric の読み方を書いた insight は `linked_from` に出る |
| `get_file` | concept に添付されたファイルを取得する(ダッシュボードのスクリーンショット、ER 図、seeds ファイルなど) |
| `put_concept` | 学びを書き戻す。id が空いていれば作成し、埋まっていれば置き換える。変更はすべてリビジョンとして残る |
| `report_outcome` | ナレッジをもとに行動したあと、worked か failed を報告する。failed を報告すると、verified な concept が失敗の報告のフィードに出る。`note` には何が起きたかを書く。フィードを見る人がそれを読む(設計ドキュメント [0141](../spec/loop.md))。**返ってくるのは合計だけで、note の一覧は返らない**。note は REST・CLI・Web UI で読む |

どれもナレッジを読み書きするツールで、SQL の実行や LLM の呼び出しはしない。
セマンティックモデルから SQL を生成する `compile_sql` は、0.13.0 を最後に
廃止した(設計ドキュメント
[0070](../spec/declined.md))。代わりに、検証済みの
クエリを検索で見つけ、取得した concept の `linked_from` から注意書きをたどる
(設計ドキュメント 0145 §4)。

`delete_concept` と `get_concept_usage` も廃止した(同 §5.1)。削除と利用回数の
合計は、次の方法で使える。

| すること | REST | CLI |
|---|---|---|
| 削除 | `DELETE /api/v1/bundle/{path}` | `ochakai delete` |
| 利用回数の合計 | `GET /api/v1/usage/{id}` | `ochakai usage` |

どちらも Web UI からもできる。

すべての concept は **MCP リソース**としても読める。URI は `ochakai://` の
後ろに id(concept のパス)を続けたもので、例えば
`ochakai://metrics/revenue` や `ochakai://queries/sales/top-customers` に
なる。リソース参照(`@` メンション)に対応するクライアントなら、ツールを
呼ばずに、frontmatter と本文の入った OKF ドキュメントを読み込める。concept を
探すには `search_concepts` を使う。

読み取り系のツールには `readOnly`、書き込み系には `destructive: false` の
アノテーションが付いている。クライアントの自動承認は、これを見て判断できる。
破壊的なツールは無い。

ツールのスキーマはエージェントのコンテキストを消費するので、MCP のツールは
REST API の一部に絞ってある。一括エクスポート、人が読むための取得、削除、
利用回数の合計、ファイルの書き込みは MCP には無い(設計ドキュメント
[0145](../spec/faces.md))。
シェルを使えるエージェントなら、[CLI](../cli.md) で全機能を使え、スキーマの
分のコンテキストもかからない。

<a id="what-the-bridge-needs"></a>

## ブリッジが必要とするもの

クライアントの `PATH` 上に `ochakai` が要る。identity を読むサーバーに
繋ぐときは、さらに次の二つが要る。

- **`gcloud` CLI。** ID トークンの発行に使う。ブリッジはまずサービス
  アカウントの ADC を試し、無ければ `gcloud auth print-identity-token` を
  使う。ユーザー自身の application-default credentials では、Cloud Run が
  求める audience 付きのトークンを発行できない。そのため、個人のマシンでは
  `gcloud` のほうが使われる。
- **`gcloud auth login` を済ませていること。** サービスに対する
  `roles/run.invoker` のある principal でログインする。

CLI で Cloud Run の URL を直接使うとき(`ochakai use
https://your-service.run.app`)も、同じ方法でトークンを取るので、同じものが
要る。

資格情報は gcloud のセッションにあり、クライアントの設定ファイルには入らない。
ochakai のためにローテーションする鍵も、ディスクには残らない。

クライアントの設定を編集する前に、端末で `ochakai whoami` を実行しておく。
どのサーバーに、誰として接続しているか、応答があるかが表示される。identity が
無いままブリッジを起動すると、多くのクライアントでは「サーバーにツールが
無い」という表示になり、原因が分かりにくい。

### ログインが切れたとき

ID トークンは一時間で失効するが、操作は要らない。ブリッジがトークンの `exp`
を見て、切れていれば次のリクエストのときに発行し直す。

操作が要るのは **gcloud のセッション**が切れたときである。いつ切れるかは
組織の設定などで決まる。Google Workspace のセッション長ポリシー、パスワードの
変更、長い無活動、`gcloud auth revoke` が原因になる。端末で `gcloud auth
login` を実行すれば復旧する。動いているクライアントの再起動は要らず、次の
呼び出しから新しいセッションが使われる。

ただし、ブリッジの起動時に identity を決められなかった場合は、ブリッジが
すぐに終了する。このときは、ログインし直したあとクライアント側で再接続する。

サービスアカウントの ADC を使えばセッション切れは無くなるが、鍵をディスクに
置くことになる。ochakai は secret を持たない方針なので
([0065](../spec/identity.md#記録される名前))、gcloud のセッションを
使う。

`dev` や `public` のサーバーにはトークンが要らないので、この節の話は当て
はまらない。

## Claude Code

**MCP より CLI を推奨する。** Claude Code はシェルを使えるので、CLI なら
ツールスキーマの分のコンテキストを消費せず、使い方は必要なときに `--help` で
読める。ID トークンも CLI が自分で取るので、Cloud Run に対してもプロキシや
ブリッジのプロセスは要らない。手順は README の
[エージェントを繋ぐ](../../README.md#connect-an-agent)にある。

### それでも MCP のツールが欲しい場合

identity を読まないサーバー(ローカルの `docker compose`、公開デモ)には、
URL で繋ぐ。

```sh
claude mcp add --transport http ochakai http://localhost:8080/mcp
```

identity を読むサーバーには、ブリッジで繋ぐ。

```sh
claude mcp add ochakai -- ochakai mcp-stdio
```

設定の置き場所はスコープで変わる。

- 既定: ローカル。そのプロジェクトディレクトリの中だけで使われる
- `-s user`: ユーザーの設定。すべてのプロジェクトで使われる
- `-s project`: `.mcp.json`。リポジトリにコミットして共有する

このリポジトリの `.mcp.json` はローカルの `docker compose` サーバーを指して
いて、サーバーが動いていれば自動で繋がる。`Ochakai-On-Behalf-Of` ヘッダも
付けてある。

```json
{
  "mcpServers": {
    "ochakai": {
      "type": "http",
      "url": "http://localhost:8080/mcp",
      "headers": { "Ochakai-On-Behalf-Of": "process:claude-code" }
    }
  }
}
```

**`dev` のサーバーに書き戻すなら、このヘッダを必ず付ける。** `dev` は
呼び出し元を全員 `human:anonymous` として記録する。ヘッダが無いと、
エージェントの下書きと人が書いたものを記録から区別できない。付ければ
`process:claude-code via human:anonymous` と、両方が残る。

`dev` では誰でもこのヘッダを使えるので、`OCHAKAI_DELEGATING_CALLERS` の設定は
要らない。本番で使うには、`OCHAKAI_DELEGATING_CALLERS` に呼び出し元を書く
([設定](../configuration.md#environment-variables))。ただし、identity を読む
デプロイでは呼び出し元の Google の identity が記録されるので、自分を示すために
このヘッダを付ける必要は無い。

## Claude Desktop

**バンドルを使うのが一番早い。** リリースページの `ochakai_<version>.mcpb` を
開くと、アプリがインストールする。入力するのはサーバーの URL だけで、既定値は
公開デモである。中身は下の JSON と同じブリッジである。バンドルは macOS と
Windows で使える。

バンドルに入っているのは ochakai のバイナリだけである。Cloud Run に繋ぐには、
gcloud とログインも要る([ブリッジが必要とするもの](#what-the-bridge-needs))。
公開デモや、IAM で制限していないデプロイには、バンドルだけで繋がる。

設定を自分で書くこともできる。デスクトップアプリの設定ファイルに書けるのは
コマンドだけで、URL は書けない。どのサーバーに対してもブリッジを使う。

```json
{
  "mcpServers": {
    "ochakai": { "command": "ochakai", "args": ["mcp-stdio"] }
  }
}
```

設定ファイルは、アプリの 設定 → Developer → Edit Config から開ける。場所は
次のとおり。編集したらアプリを再起動する。

- macOS: `~/Library/Application Support/Claude/claude_desktop_config.json`
- Windows: `%APPDATA%\Claude\claude_desktop_config.json`

`command` には絶対パスを書く(`which ochakai` で調べる)。デスクトップアプリは
シェルの `PATH` を継承しない。設定が正しく見えるのにツールが出ないときは、
たいていこれが原因である。

Cloud Run に繋ぐには、この設定のほかに、マシンに gcloud を入れてログインして
おく。アプリの中からログインする方法は無い。

`ochakai use` で選んだサーバーとは別のサーバーに繋ぐときは、次のように
`--url` を足す。

```json
{
  "mcpServers": {
    "ochakai": {
      "command": "/usr/local/bin/ochakai",
      "args": ["mcp-stdio", "--url", "https://your-service.run.app"]
    }
  }
}
```

アプリの**カスタムコネクタ**の画面には URL を入れる。この接続は、自分の
マシンではなく Anthropic のインフラから開かれる。組織が
[Claude のコネクタ](#clients-that-cannot-reach-your-deployment)を設定していれば
Desktop でも使えるので、バンドルは要らない。

## その他のクライアント

設定の形はどのクライアントでもほぼ同じで、違うのは JSON のキー名である。
URL で繋ぐなら上の `http://localhost:8080/mcp` を、ブリッジで繋ぐなら
[Claude Desktop](#claude-desktop) の `command` / `args` を、次の表のキーの下に
書く。

| クライアント | 設定の置き場所 | URL 形式の書き方 |
|---|---|---|
| Cursor | `~/.cursor/mcp.json`(全プロジェクト)、`.cursor/mcp.json`(一つ) | `mcpServers` → `url` |
| VS Code | `.vscode/mcp.json`、または **MCP: Open User Configuration** | `servers` → `type: "http"` と `url` |
| Windsurf | `~/.codeium/windsurf/mcp_config.json` | `mcpServers` → **`serverUrl`** |
| Cline | **MCP Servers → Configure MCP Servers**(ドキュメントとソースでパスが食い違うので、パネルから開く) | `mcpServers` → `type: "streamableHttp"` と `url` |
| Zed | `~/.config/zed/settings.json` | `context_servers` → `url` |
| Gemini CLI | `~/.gemini/settings.json`、またはプロジェクトごとの `.gemini/settings.json` | `mcpServers` → **`httpUrl`** |

ブリッジで繋ぐときは、`url` の項目を `command` / `args` に置き換える。
VS Code だけは `"type": "stdio"` も書く。

**キー名を間違えても、原因の分かるエラーは出ない。** 次の二つは、
[繋がらないとき](#繋がらないとき)より先に確かめる。

- Gemini CLI の `url` は SSE を意味する。`/mcp` を書くと、原因の分からない
  形で失敗する。
- Cline は、`type` の綴りを間違えるとエラーを出さずに SSE へ切り替わる。

この表は、2026 年 7 月時点の各クライアントのドキュメントから写したもので、
ochakai の側では動かして確かめていない。正しいのは各クライアントの
ドキュメントなので、食い違いを見つけたら issue で知らせてほしい。確かめて
いない設定は古くなっても気づけないので、設定の全文は載せていない(設計
ドキュメント [0068](../spec/faces.md))。

## identity を読むサーバーに URL で繋ぐ

URL しか書けないクライアントを、identity を読むサーバーに繋ぐときは、
`ochakai ui` を使う。自分の identity で認証するローカルのプロキシで、web UI と
`/mcp` をループバックで公開する。

```sh
ochakai ui        # http://127.0.0.1:8098/mcp
```

`gcloud run services proxy` でも URL は得られるが、これはただの HTTP トンネルで、
MCP のための処理は無い。デプロイガイドでは、`curl` でデプロイを確かめるときに
使っている
([§3](../../deploy/cloudrun/README.md#3-deploy-cloud-run-dedicated-identity-passwordless-org-restricted))。
クライアントを繋ぐには、ブリッジか `ochakai ui` を使う。

<a id="clients-that-cannot-reach-your-deployment"></a>

## ベンダー側から接続するクライアント

ChatGPT のコネクタ、OpenAI の Responses API、Claude のカスタムコネクタは、
自分のマシンではなくベンダーのインフラから接続する。そのため、`localhost` や、
IAM で制限した Cloud Run サービスには、設定をどう書いても接続できない
(設計ドキュメント [0065](../spec/identity.md#記録される名前))。

**Claude からは、OIDC でトークンを検証するデプロイにすれば接続できる**(設計
ドキュメント
[0151](../spec/identity.md#mcp-クライアントに行き先を教える))。
`OCHAKAI_OIDC_ISSUER` を設定したデプロイは、トークンの無いクライアントに
サインイン先を教える。Claude の利用者は Google Workspace でサインインして
接続する。

このデプロイにはインターネットからアクセスできるようになるが、どの呼び出しにも
Google が発行したトークンが要り、ochakai がそれを検証する。記録に残るのは
本人の名前である。OAuth クライアントの secret は Claude の組織設定に入れ、
ochakai には置かない。手順は
[デプロイガイド §5e](../../deploy/cloudrun/README.md#5e-optional-the-claude-connector)
にある。

<a id="mcpb-or-claude-connector"></a>

### `.mcpb` か、Claude のコネクタか

どちらを使うかは、デプロイをインターネットからアクセスできるようにして
よいかで決める。よいなら、コネクタだけで全員が使え、バンドルは要らない。
できないなら、使えるのはバンドルと Claude Code だけである。

| | `.mcpb`(バンドル) | Claude のコネクタ |
|---|---|---|
| 動く場所 | その人のマシン(上のブリッジ) | Anthropic の基盤 |
| 使える Claude | Claude Desktop | claude.ai・モバイル・Cowork・Desktop |
| 本人であることの証明 | 手元の `gcloud auth login` | ブラウザでの Google Workspace のサインイン |
| 各人が入れるもの | バンドルと gcloud | 何も無い(「接続」を押す) |
| デプロイ | 非公開のまま(Cloud Run IAM) | インターネットからアクセスできる(どの呼び出しにも、検証できるトークンが要る) |
| 選ぶとき | デプロイを公開できない組織 | Web やモバイルから質問する人がいる組織。Desktop もこれで使える |

**それ以外のホスト型アシスタント**(ChatGPT のコネクタなど)も、同じ手順で
サインインし、Google のアクセストークンを送ってくるなら接続できるかもしれ
ないが、確かめていない。`public` とサンドボックス
([0066](../spec/deployment.md#姿勢-ochakai_mode)・
[0087](../spec/deployment.md))は、もともと公開するための
デプロイなので、どこから接続してもよい。

## 繋がらないとき

- **ツールが一つも出ず、エラーも出ない。** クライアントが起動したブリッジが
  サーバーに接続できなかったか、`ochakai` がクライアントの `PATH` に無い。
  端末で `ochakai whoami` を実行し、どのサーバーに誰として接続しているか、
  応答があるかを確かめる。そのうえで `command` に絶対パスを書く。
- **ツールは出るが、呼び出しがすべて失敗する。** たいてい identity の問題で
  ある。Cloud Run に対しては、`gcloud auth login`(または ADC)を済ませ、
  呼び出し元に `roles/run.invoker` を付けておく。Google 側の症状は、
  デプロイガイドの
  [§7](../../deploy/cloudrun/README.md#7-troubleshooting-in-a-security-hardened-org)
  にある。
- **サーバーは curl には応答するがクライアントには応答しない。** URL のパスが
  `/mcp` になっているか確かめる。ルートでは繋がらない。`GET /` を送ると、
  サーバーが提供するエンドポイントが表示される。
- **concept があるはずのベースで検索が空を返す。** 接続の問題ではない。
  日本語のナレッジベースでは、埋め込みを有効にしておく
  ([アーキテクチャの検索の節](../architecture.md#search))。

`ochakai mcp-stdio` は診断情報を stderr に書く(stdout はプロトコル専用)。
サーバーのログを表示できるクライアントなら、そこで読める。
