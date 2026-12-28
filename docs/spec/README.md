# ochakai の現行仕様

ochakai のいまの動作とその理由を、領域ごとに一つの文書にまとめる。
振る舞いを変える PR は、同じ PR でその領域の文書を書き換える。文書は
いつも現在形で書き、改訂の経緯は git の履歴に任せる。「改訂」
「Superseded」「Status の注記」は書かない。どう動くかとなぜそうかは、ここだけを
読めば分かる。コードのコメントにある 0152 までの番号は、
[対応表](../decisions/records.md)でここの文書に引ける。

退けた案と、それを選び直す条件を残しておきたい決定は、
[決定ログ](../decisions/README.md)に短く一本書き、ここの文書から
リンクする。書き方の規則は [CONTRIBUTING.md](../../CONTRIBUTING.md) の
「Design: spec and decisions」にある。

## 領域

全部で 17 領域ある。

| 文書 | 領域 | 状態 |
|---|---|---|
| [architecture.md](architecture.md) | 全体アーキテクチャとデータエージェント | 現行 |
| [identity.md](identity.md) | 認証・identity・認可(secret-zero と OIDC を含む) | 現行 |
| [deployment.md](deployment.md) | デプロイの姿勢と環境変数 | 現行 |
| [okf.md](okf.md) | OKF 互換・バンドル・保存形・往復と provenance | 現行 |
| [addressing.md](addressing.md) | 住所・パス・move | 現行 |
| [vocabulary.md](vocabulary.md) | 型の語彙と呼び名 | 現行 |
| [files.md](files.md) | ファイル | 現行 |
| [search.md](search.md) | 検索と埋め込み | 現行 |
| [faces.md](faces.md) | REST / MCP / CLI / Web UI への機能の割り当て | 現行 |
| [webui.md](webui.md) | Web UI | 現行 |
| [loop.md](loop.md) | 検証ループと利用測定 | 現行 |
| [concurrency.md](concurrency.md) | 同時実行と削除 | 現行 |
| [seeding.md](seeding.md) | 空のベースを埋める | 現行 |
| [rest-stability.md](rest-stability.md) | REST の安定性契約 | 現行 |
| [mcp-cli-stability.md](mcp-cli-stability.md) | MCP・CLI の安定性契約 | 現行 |
| [declined.md](declined.md) | やらないと決めたこと(断り方と撤去の基準。一覧の正は ROADMAP) | 現行 |
| [quality.md](quality.md) | 実装の品質ゲート | 現行 |

決定の書き方は CONTRIBUTING.md にある。[docs/architecture.md](../architecture.md)
は利用者向けの要約である。
