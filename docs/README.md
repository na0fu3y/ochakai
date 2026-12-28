# ドキュメント

ochakai が何をし、何をしないかと、クイックスタートは
[README](../README.md) にある。このページは、その先のくわしい説明の目次で
ある。

**English speakers: start with [docs/en.md](en.md).** It is one page in
English that says what each Japanese page covers, which order to read them
in, and which names to look for. It is not a translation of the manual.

このマニュアルは日本語で書く([surface.md](surface.md) の G5)。次のページは
英語で書く。

- [README](../README.md)
- [api/openapi.yaml](../api/openapi.yaml)
- [cli.md](cli.md)(バイナリの `-h` から生成する)
- [互換性](compatibility.md)
- [ROADMAP](../ROADMAP.md)
- [SECURITY](../SECURITY.md)
- [SUPPORT](../SUPPORT.md)

対訳は置かない。片方だけが古くなると、どちらが正しいか分からなくなる。

## 導入を検討している人へ

- [FAQ](faq.md): 検証済みのナレッジをエージェントが書き換えられるか、二人が
  同じ concept を編集したらどうなるか、誰が読み書きできるか、使うのをやめたら
  ナレッジはどうなるか、など。
- [ポジショニング](positioning.md): 「X を使えばいいのでは」への答え。
  semantic layer、カタログ、メモリ層、RAG、AI アナリスト製品の検証済み
  クエリ、MCP サーバー付きの markdown vault と比べる。ochakai が劣る場面と、
  そのとき選ぶべきものも書いてある。
- [互換性とサポート](compatibility.md): REST は `/api/v1` で凍結済み。MCP、
  CLI、保存形式はまだ 0.x で、変わることがある。古い名前が使えるのは一
  リリースの間だけで、サポートするのは最新リリースだけである。ochakai の上に
  何かを作る前に読む。
- [ROADMAP](../ROADMAP.md): いま取り組んでいることと、やらないと決めたこと。
- [CHANGELOG](../CHANGELOG.md): リリースごとの変更点。

## 使う人へ

- [改善ループ](loop.md): 思い出す、書き戻す、裁定する、結果を報告する、の
  四つを一周する。試すためのプロンプト、Web UI の四つのフィード、測っている
  数の読み方もここにある。
- [最初のひと月](guides/onboarding.md): 空のベースから始めるときの手順。
  範囲の決め方、先に書き出す 20 の質問、型ごとの順番と量の目安、書いたものが
  エージェントの検索で見つかるかの確かめ方、二周目から毎週見るもの。
- [アーキテクチャ](architecture.md): 仕組みの説明。concept と type、パスに
  なる id、本文から読み取るリンク、信頼の記録が入る OKF の frontmatter、
  検索の動き、部品の組み合わせ。README を読み終えて、使い始めた人向け。
- [CLI リファレンス](cli.md): 全コマンドの書式、フラグ、実例。
  `ochakai <command> -h` の出力そのものなので、バイナリを入れる前にも読める。
  食い違いはテストで見つかる。
- [MCP クライアントを繋ぐ](guides/mcp-clients.md): エージェントが使う
  六つのツールと、クライアントごとのつなぎ方(URL か `mcp-stdio` ブリッジ)、
  設定ファイルの場所。
- [最初のカタログを作る](../examples/bigquery-catalog): BigQuery のテーブルを
  concept として取り込む初日の手順と、それを実行するジョブ、実行結果が
  正しかったかを確かめる attester。コネクタではなく、自分のサービス
  アカウントで動くふつうのクライアントである。

## 運用する人へ

- [動作要件と設定](configuration.md): 起動に必要なものと、すべての環境変数。
- [Terraform でデプロイ](../deploy/terraform/README.md): 推奨の方法。費用は
  月 $10 程度。`terraform apply` を二回実行し、そのあいだにスキーマの
  bootstrap を一度だけ手で行う。
- [Cloud Run にデプロイ](../deploy/cloudrun/README.md): 同じ構成を gcloud の
  コマンドで一つずつ作る手順。各リソースの役割と必要な理由、private IP、IAP
  を前に置いた web UI、セキュリティのチェックリスト、アップグレードの手順も
  ここにある。
- [deploy/compose.yaml](../deploy/compose.yaml): 手元で動かす構成。Google
  アカウントは要らない。CLI で操作するならバイナリも要る
  ([動作要件](configuration.md#requirements))。
- [デプロイの運用](guides/operating.md): 二種類のバックアップとそれぞれで
  復旧できるもの、OKF バンドルから復元したときに戻らないもの、機能の一部が
  落ちたまま動いているときのログ、規模について測ったことと測っていないこと。
- [golden query canary](guides/golden-query-canary.md): 検証済みのクエリを CI
  から定期的に実行し、壊れたことに気づけるようにする。
- [Git をレビュー経路にする](guides/git-review.md): 書き出したファイルを Git
  に置き、ナレッジの変更を PR で通す。往復しても変わらないもの、merge が
  verify にならない理由、CI から取り込むと誰の名前で記録されるか。
- [トラブルシューティング](guides/troubleshooting.md): 手元とクライアント側の
  症状。空の検索結果、スキップされた import、404 や 412、空の web UI、起動
  しないサーバー。Google Cloud 側の症状はデプロイガイドの §7 にある。

## 組み込んで使う人へ

- [api/openapi.yaml](../api/openapi.yaml): REST の契約。統合テストが、すべての
  リクエストとレスポンスをこのファイルと照合する。
- [examples/demo](../examples/demo): 取り込んで試せる 37 concept のナレッジ
  ベース(`ochakai import examples/demo`)。concept どうしがリンクしていて、
  status はまちまちで、期限を過ぎたものもあるので、フィードと検索をすぐに
  試せる。
- [examples/claude-code](../examples/claude-code): そのまま使えるエージェント
  向けの指示、思い出すフックと書き戻すフック、答えられなかった質問を棚卸し
  する skill。
- [REST API を組み込む](guides/rest-integration.md): 認証の方法、サービス
  アカウントではなく利用者本人の名前で記録する方法、ほかの人の書き込みと
  競合しない書き方。

## 変更する人へ

- [CONTRIBUTING.md](../CONTRIBUTING.md): 手元の準備、CI が実行するチェック、
  設計の文書の書き方。
- [表面](surface.md): ochakai の性質、目的、手段の三つの層と、使う人が触れる
  ものの一覧。REST operation、クエリパラメータ、ヘッダ、MCP ツール、CLI
  コマンド、CLI フラグ、環境変数、語彙、このマニュアルのページの九つを数え、
  テストがビルドと照合する。表面を足す変更の既定の答えは no で、足す前に
  答える三つの質問もここにある。
- [docs/spec](spec/README.md): 領域ごとの現行仕様。いまどう動くかと、その理由。
  振る舞いを変えるたびに書き換える。また議論になりそうな選択の理由は
  [決定ログ](decisions/README.md)にある。0152 までの番号は
  [対応表](decisions/records.md)で引ける。
- [SECURITY.md](../SECURITY.md): 脆弱性の報告方法と、何を脆弱性として扱うか。
