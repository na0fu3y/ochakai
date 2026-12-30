# 設計記録 0001–0152 の対応表

コードの注釈や CHANGELOG にある四桁の番号のうち、0152 までを引くための表
である。0153 からは[決定ログ](README.md)の番号になる。

記録は 2026-12-29 に現行仕様へ畳み、`docs/design` を消した。いま効いて
いる規則と理由は「いまの場所」の文書が持つ。記録とそこが食い違うときは、
そこが正しい。番号のリンクは、消す直前の原文を開く。手元では
`git show ddc7b6cec241:docs/design/<ファイル名>` で読める。

古い記録の「§2.3」のような節番号は、原文の節を指す。

| 番号 | 題 | いまの場所 |
|---|---|---|
| [0001](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0001-architecture.md) | 全体アーキテクチャ | [architecture.md](../spec/architecture.md#データエージェント)(0142 が置き換えた) |
| [0002](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0002-authn-authz.md) | 認証・認可 | [identity.md](../spec/identity.md#記録される名前)(0065 が置き換えた) |
| [0003](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0003-gcp-only.md) | Google Cloud 前提化 | [identity.md](../spec/identity.md#google-cloud-の外) |
| [0004](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0004-cli.md) | リモート CLI | [faces.md](../spec/faces.md)(0145 が置き換えた) |
| [0005](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0005-okf-compatibility.md) | OKF 互換とナレッジの構造 | [okf.md](../spec/okf.md#バンドルとオブジェクト)(0075 が置き換えた) |
| [0006](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0006-web-ui-serving.md) | Web UI の二つの配信経路 | [webui.md](../spec/webui.md)(0130 が置き換えた) |
| [0007](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0007-api-only-cli.md) | DB 直結コマンドの廃止(API 一本化) | [faces.md](../spec/faces.md)(0145 が置き換えた) |
| [0008](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0008-image-attachments.md) | 画像添付 | [okf.md](../spec/okf.md#バンドルとオブジェクト)(0075 が置き換えた) |
| [0009](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0009-provenance-portability.md) | OKF/Git 往復と provenance の所有権 | [okf.md](../spec/okf.md#provenance-はインスタンスのものである) |
| [0010](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0010-mcp-oauth-connector.md) | MCP OAuth コネクタサービス | [declined.md](../spec/declined.md)(0070 が置き換えた) |
| [0011](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0011-gcs-attachment-storage.md) | 添付画像バイト列の GCS 移行 | [okf.md](../spec/okf.md#バンドルとオブジェクト)(0075 が置き換えた) |
| [0012](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0012-retire-mcp-oauth-connector.md) | MCP OAuth コネクタサービスの撤去 | [declined.md](../spec/declined.md)(0070 が置き換えた) |
| [0013](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0013-attachment-files-gcs-only.md) | 添付ファイルの一般化と GCS 一本化 | [okf.md](../spec/okf.md#バンドルとオブジェクト)(0075 が置き換えた) |
| [0014](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0014-folder-browse.md) | フォルダブラウズ | [okf.md](../spec/okf.md#バンドルとオブジェクト)(0075 が置き換えた) |
| [0015](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0015-surface-consistency.md) | サーフェス一貫性の方針 | [faces.md](../spec/faces.md)(0145 が置き換えた) |
| [0016](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0016-knowledge-catalog-alignment.md) | knowledge-catalog リファレンスバンドルへの準拠 | [okf.md](../spec/okf.md#バンドルとオブジェクト)(0075 が置き換えた) |
| [0017](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0017-path-addressing.md) | 配置とタイプの分離 — パスが住所、タイプは属性 | [okf.md](../spec/okf.md#バンドルとオブジェクト)(0075 が置き換えた) |
| [0018](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0018-semantic-model-as-knowledge.md) | import-ossie の廃止 — セマンティックモデルを通常ナレッジにする | [declined.md](../spec/declined.md)(0070 が置き換えた) |
| [0019](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0019-release-review-adjustments.md) | v0.10.0 リリース前の整合調整 — ID 文字種の OKF 同等化・インポートのスキップ拡張・compile のモデル解決 | [okf.md](../spec/okf.md)(0136 が置き換えた) |
| [0020](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0020-attachment-search.md) | 添付ファイルの検索 | [search.md](../spec/search.md#どこでどのモデルで埋め込むか)(0147 が置き換えた) |
| [0021](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0021-move-and-webui-refinements.md) | ナレッジの move(パス変更)と Web UI の微調整 | [okf.md](../spec/okf.md#バンドルとオブジェクト)(0075 が置き換えた) |
| [0022](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0022-filename-as-name.md) | ファイル名が名前 — title の任意化・ID の検索対象化・NFC 正規化 | [okf.md](../spec/okf.md)(0136 が置き換えた) |
| [0023](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0023-okf-type-vocabulary.md) | 型の語彙を OKF に一本化する | [vocabulary.md](../spec/vocabulary.md#型は自由な文字列で推奨は-9-つ)(0071 が置き換えた) |
| [0024](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0024-links-from-body.md) | リンクは本文から導出する | [okf.md](../spec/okf.md)(0136 が置き換えた) |
| [0025](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0025-closing-the-loop.md) | 書き戻しループを締める — failed が再検証を呼ぶ | [loop.md](../spec/loop.md)(0141 が置き換えた) |
| 0026 | 欠番 | — |
| [0027](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0027-delegated-provenance.md) | 呼び出し元によるエンドユーザー identity の委譲 | [identity.md](../spec/identity.md#記録される名前)(0065 が置き換えた) |
| [0028](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0028-retire-compile-sql.md) | compile_sql とセマンティックモデル面の撤去 | [declined.md](../spec/declined.md)(0070 が置き換えた) |
| [0029](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0029-usage-recording-off-the-read-path.md) | 利用測定を読み取りパスから外す | [loop.md](../spec/loop.md)(0141 が置き換えた) |
| [0030](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0030-optimistic-locking.md) | If-Match による楽観ロック(opt-in) | [concurrency.md](../spec/concurrency.md#前提条件楽観ロック) |
| [0031](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0031-purge.md) | purge — id を解放する二段階目の削除 | [concurrency.md](../spec/concurrency.md#削除は二段階である) |
| [0032](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0032-webui-iap-identity.md) | Web UI の書き込みを IAP の検証済み identity で記録する | [identity.md](../spec/identity.md#記録される名前)(0065 が置き換えた) |
| [0033](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0033-context-hits-are-a-ranking.md) | context の `hits` は順位に徹する | [faces.md](../spec/faces.md)(0145 が置き換えた) |
| 0034 | 欠番 | — |
| [0035](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0035-verifiability.md) | 不変条件を機械に検査させる | [quality.md](../spec/quality.md) |
| [0036](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0036-okf-schema-first.md) | OKF のスキーマを真とする — 互換規則の全面置き換え | [okf.md](../spec/okf.md#バンドルとオブジェクト)(0075 が置き換えた) |
| [0037](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0037-stale-and-source-lookup.md) | 宣言した期限と引用元から引けるようにする | [loop.md](../spec/loop.md)(0141 が置き換えた) |
| [0038](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0038-type-vocabulary-realignment.md) | 推奨型の語彙を OKF の証拠に合わせ直す | [vocabulary.md](../spec/vocabulary.md#型は自由な文字列で推奨は-9-つ)(0071 が置き換えた) |
| [0039](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0039-mcp-stdio-bridge.md) | stdio しか話せないクライアントに橋を架ける | [faces.md](../spec/faces.md)(0145 が置き換えた) |
| [0040](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0040-read-only-mode.md) | デプロイ単位の read-only | [deployment.md](../spec/deployment.md#姿勢-ochakai_mode)(0066 が置き換えた) |
| [0041](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0041-path-scoped-search.md) | 住所で検索の範囲を絞る — prefix フィルタ | [okf.md](../spec/okf.md#バンドルとオブジェクト)(0075 が置き換えた) |
| [0042](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0042-public-read-only.md) | 公開読み取り専用という姿勢 | [deployment.md](../spec/deployment.md#姿勢-ochakai_mode)(0066 が置き換えた) |
| [0043](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0043-document-first.md) | 文書を真とする — document-first への全面置き換え | [okf.md](../spec/okf.md#バンドルとオブジェクト)(0075 が置き換えた) |
| [0044](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0044-web-ui-edits-documents.md) | Web UI は文書を編集する — フォーム糖衣の撤去 | [webui.md](../spec/webui.md)(0130 が置き換えた) |
| 0045 | 欠番 | — |
| [0046](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0046-bundle-address-space.md) | バンドルがアドレス空間 — 受け取った文書を書き換えない | [okf.md](../spec/okf.md#バンドルとオブジェクト)(0075 が置き換えた) |
| [0047](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0047-fm-carries-okf-keys.md) | 問いの語彙は OKF が定義するキーである | [okf.md](../spec/okf.md)(0136 が置き換えた) |
| [0048](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0048-decision-records-for-wire-contracts.md) | 決定記録はワイヤ契約の決定に絞る | [CONTRIBUTING.md](../../CONTRIBUTING.md#design-spec-and-decisions) |
| [0049](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0049-queue-counts.md) | キューの長さを数える — ループが人を呼べるようにする | [loop.md](../spec/loop.md)(0141 が置き換えた) |
| [0050](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0050-listings-page-rankings-do-not.md) | 一覧はカーソルでページングし、順位はしない | [faces.md](../spec/faces.md)(0068 が置き換えた) |
| [0051](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0051-instance-metrics-and-search-misses.md) | 答えられなかった問いを記録し、ループをインスタンスで測る | [loop.md](../spec/loop.md)(0141 が置き換えた) |
| [0052](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0052-producer-beside-the-actor.md) | 名乗りは actor の隣に置く — SPEC §7 の `<producer>/<version>` | [identity.md](../spec/identity.md#記録される名前)(0065 が置き換えた) |
| [0053](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0053-embeddings-by-default.md) | 埋め込みは既定であり、ベクトル空間は捨ててよい | [search.md](../spec/search.md#どこでどのモデルで埋め込むか)(0147 が置き換えた) |
| [0054](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0054-concept-is-the-okf-word.md) | 知識の単位は concept と呼ぶ | [vocabulary.md](../spec/vocabulary.md#知識の単位は-concept-と呼ぶ)(0057 が置き換えた) |
| [0055](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0055-one-ruling-one-face.md) | 裁定は一つの面から下す | [faces.md](../spec/faces.md)(0068 が置き換えた) |
| [0056](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0056-one-question-one-command.md) | 一つの問いに一つのコマンド、一つの裁定に一つの語 | [faces.md](../spec/faces.md)(0068 が置き換えた) |
| [0057](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0057-concept-is-the-word-a-reader-meets.md) | concept は読む人が出会う語でもある | [vocabulary.md](../spec/vocabulary.md#知識の単位は-concept-と呼ぶ) |
| [0058](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0058-filters-nobody-arrived-through.md) | 誰も通らなかった二つのフィルタ | [faces.md](../spec/faces.md)(0068 が置き換えた) |
| [0059](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0059-a-queue-is-named-by-its-listing.md) | キューは、それを一覧する sort の名で呼ぶ | [loop.md](../spec/loop.md)(0141 が置き換えた) |
| [0060](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0060-one-word-for-the-posture.md) | 姿勢は一語で言う | [deployment.md](../spec/deployment.md#姿勢-ochakai_mode)(0066 が置き換えた) |
| [0061](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0061-a-dry-run-is-the-write-withheld.md) | dry run は書き込みを止めたものであって、別の読み方ではない | [okf.md](../spec/okf.md)(0136 が置き換えた) |
| [0062](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0062-a-listing-is-not-a-search.md) | 一覧は検索ではない | [faces.md](../spec/faces.md)(0068 が置き換えた) |
| [0063](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0063-two-unused-recommended-types-leave.md) | 使われていない2つの推奨型を外す | [vocabulary.md](../spec/vocabulary.md#型は自由な文字列で推奨は-9-つ)(0071 が置き換えた) |
| [0064](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0064-rest-stops-at-api-v1.md) | REST は /api/v1 で止まる | [rest-stability.md](../spec/rest-stability.md) |
| [0065](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0065-identity-and-provenance.md) | 認可は持たず、誰として記録するかだけを決める | [identity.md](../spec/identity.md#記録される名前) |
| [0066](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0066-four-postures-one-word.md) | 四つの姿勢を、一語で言う | [deployment.md](../spec/deployment.md#姿勢-ochakai_mode) |
| [0067](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0067-four-faces-and-what-they-decline.md) | 四つの面と、それぞれが引き受けないもの | [faces.md](../spec/faces.md)(0145 が置き換えた) |
| [0068](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0068-how-a-face-is-added-and-removed.md) | 面はどう足され、どう降ろされるか | [faces.md](../spec/faces.md) |
| [0069](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0069-the-loop-and-what-measures-it.md) | 検証ループと、それを測るもの | [loop.md](../spec/loop.md)(0141 が置き換えた) |
| [0070](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0070-what-was-retired-and-why.md) | 撤去した三つの面と、撤去してよい基準 | [declined.md](../spec/declined.md) |
| [0071](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0071-the-recommended-type-vocabulary.md) | 推奨する型の語彙 | [vocabulary.md](../spec/vocabulary.md#型は自由な文字列で推奨は-9-つ) |
| [0072](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0072-the-web-ui-serves-and-edits-documents.md) | Web UI — 二つの配信経路と、文書としての編集 | [webui.md](../spec/webui.md)(0130 が置き換えた) |
| [0073](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0073-search-and-when-embeddings-apply.md) | 検索が何を融合し、埋め込みがいつ効くか | [search.md](../spec/search.md#どこでどのモデルで埋め込むか)(0147 が置き換えた) |
| [0074](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0074-the-document-and-the-vocabulary-that-asks-it.md) | 文書の形と、それに問う語彙 | [okf.md](../spec/okf.md)(0136 が置き換えた) |
| [0075](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0075-the-bundle-is-the-address-space.md) | バンドルがアドレス空間である | [okf.md](../spec/okf.md#バンドルとオブジェクト) |
| [0076](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0076-two-tools-leave-mcp.md) | 二つのツールが MCP から降りる | [faces.md](../spec/faces.md)(0145 が置き換えた) |
| [0077](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0077-one-address-for-a-file.md) | ファイルの住所は一つである | [files.md](../spec/files.md#restclimcpweb-ui-での操作)(0140 が置き換えた) |
| [0078](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0078-one-variable-says-how-it-embeds.md) | このデプロイがどう埋め込むかを、一つの変数で言う | [search.md](../spec/search.md#どこでどのモデルで埋め込むか)(0147 が置き換えた) |
| [0079](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0079-taking-the-document.md) | 文書を受け取る | [okf.md](../spec/okf.md#取り込みと往復) |
| [0080](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0080-search-and-how-a-deployment-embeds.md) | 検索が何を融合し、このデプロイがどう埋め込むか | [search.md](../spec/search.md#どこでどのモデルで埋め込むか)(0147 が置き換えた) |
| [0081](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0081-what-ochakai-is-and-what-it-refuses-to-hold.md) | ochakai が何であり、何を持たないか | [architecture.md](../spec/architecture.md#データエージェント)(0142 が置き換えた) |
| [0082](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0082-what-the-freeze-holds-still.md) | 凍結が止めているのは何か | [rest-stability.md](../spec/rest-stability.md#凍結後も許される二つの追加) |
| [0083](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0083-an-error-carries-a-code.md) | エラーは機械が読む符号を運ぶ | [rest-stability.md](../spec/rest-stability.md#契約の書き方の規則) |
| [0084](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0084-a-hit-says-why-it-matched.md) | ヒットは、なぜ一致したかを言う | [search.md](../spec/search.md) |
| [0085](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0085-the-empty-base-and-what-fills-it.md) | 空のベースと、それを埋めるもの | [seeding.md](../spec/seeding.md)(0148 が置き換えた) |
| [0086](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0086-a-second-way-to-say-who-is-calling.md) | 誰が呼んでいるかを言う、二つ目の方法 | [identity.md](../spec/identity.md#自分で検証するoidc) |
| [0087](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0087-a-sandbox-says-it-is-one.md) | サンドボックスは、自分がそれだと言う | [deployment.md](../spec/deployment.md) |
| [0088](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0088-a-retired-name-answers-for-one-release.md) | 名前が変わっても、一リリースは答える | [mcp-cli-stability.md](../spec/mcp-cli-stability.md)(0152 が置き換えた) |
| [0089](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0089-a-half-embedded-concept-says-so.md) | 半分しか埋め込まれていない concept は、そう言う | [search.md](../spec/search.md#ベクトル) |
| [0090](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0090-a-queue-ranks-on-what-happened-lately.md) | キューは、最近あったことで並ぶ | [loop.md](../spec/loop.md)(0141 が置き換えた) |
| [0091](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0091-a-file-vector-is-keyed-by-its-path.md) | ファイルのベクトルは、パスで引く | [files.md](../spec/files.md#検索) |
| [0092](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0092-the-page-is-modules-so-it-can-be-tested.md) | ページはモジュールになる — テストできるように | [webui.md](../spec/webui.md)(0130 が置き換えた) |
| [0093](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0093-the-budget-governs-the-whole-response.md) | 予算は応答全体を縛り、一位は名前だけでは返らない | [faces.md](../spec/faces.md)(0145 が置き換えた) |
| [0094](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0094-the-page-runs-under-a-policy.md) | ページはポリシーの下で動く | [webui.md](../spec/webui.md#配信-一枚のページ二つの経路) |
| [0095](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0095-the-loop-has-a-shape.md) | ループには形がある | [loop.md](../spec/loop.md)(0141 が置き換えた) |
| [0096](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0096-a-listing-is-not-a-search-here-either.md) | MCP でも、一覧は検索ではない | [faces.md](../spec/faces.md#同じ機能はどの面でも同じ意味を持つ) |
| [0097](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0097-a-write-says-what-it-did-in-the-body.md) | 書き込みは、自分が何をしたかを本文で言う | [rest-stability.md](../spec/rest-stability.md#契約の書き方の規則) |
| [0098](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0098-the-generator-works-what-was-missing-was-the-declaration.md) | ジェネレータは動く。欠けていたのは宣言だった | [rest-stability.md](../spec/rest-stability.md#契約の書き方の規則) |
| [0099](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0099-a-purge-reaches-the-bytes.md) | purge の約束はバイト列まで届く | [concurrency.md](../spec/concurrency.md#バイト列の回収) |
| [0100](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0100-md-is-how-a-concept-is-spelled.md) | `.md` は concept の綴りである | [okf.md](../spec/okf.md)(OKF v0.3 と決定 [0162](0162-a-md-without-type-is-a-file.md) が置き換えた) |
| [0101](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0101-a-level-can-be-walked.md) | 一覧は歩ける — 凍結はそれを止めていなかった | [addressing.md](../spec/addressing.md#ディレクトリを読む) |
| [0102](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0102-one-history-in-one-spelling.md) | 履歴は一つの綴りで答える | [addressing.md](../spec/addressing.md#一つのアドレス空間) |
| [0103](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0103-the-tool-result-travels-once.md) | ツールの答えは一通で運ばれる | [faces.md](../spec/faces.md#mcp) |
| [0104](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0104-a-ruling-travels-with-its-reason.md) | 裁定は理由ごと運ばれる | [loop.md](../spec/loop.md#裁定と-trust)(0135 が置き換えた) |
| [0105](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0105-a-concept-answers-to-its-other-names.md) | concept は書き手が与えた別名にも答える | [search.md](../spec/search.md) |
| [0106](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0106-a-read-carries-what-points-at-it.md) | 読みは、自分を指すものを連れて返る | [faces.md](../spec/faces.md)(0145 が置き換えた) |
| [0107](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0107-the-freeze-holds-the-okf-core.md) | 凍結が握るのは OKF コアである | [rest-stability.md](../spec/rest-stability.md#凍結するのは-okf-のコアだけ) |
| [0108](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0108-the-context-pack-retires.md) | context pack は退役する | [faces.md](../spec/faces.md)(0145 が置き換えた) |
| [0109](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0109-a-directory-has-readers-and-writers.md) | ディレクトリに閲覧者と編集者を持つ | [identity.md](../spec/identity.md#認可-ディレクトリの閲覧者と編集者) |
| [0110](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0110-the-first-column-is-the-key-you-asked-for.md) | 第一列は、並べてくれと言った鍵である | [search.md](../spec/search.md) |
| [0111](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0111-weight-for-the-eye-and-only-for-an-eye.md) | 目のための重みを、目にだけ出す | [faces.md](../spec/faces.md) |
| [0112](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0112-a-start-refuses-a-variable-it-does-not-read.md) | 起動は、自分が読まない変数を断る | [deployment.md](../spec/deployment.md#環境変数) |
| [0113](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0113-a-reinterpretation-says-itself-in-the-body.md) | 読み替えは、本文でも言う | [okf.md](../spec/okf.md#文書の形) |
| [0114](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0114-a-degraded-ranking-says-so.md) | 退化した順位は、そう名乗る | [search.md](../spec/search.md#検索語を埋め込めなかったとき) |
| [0115](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0115-the-second-footing-waits-for-search.md) | 二つ目の足場は、検索を待つ | [identity.md](../spec/identity.md#google-cloud-の外) |
| [0116](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0116-the-connector-price-changed-not-its-condition.md) | コネクタの値段は変わり、その条件は変わらない | [identity.md](../spec/identity.md#mcp-クライアントに行き先を教える)(0151 が置き換えた) |
| [0117](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0117-a-person-recorded-as-a-process-says-so.md) | 人が process として記録されるとき、そう言う | [identity.md](../spec/identity.md#記録される名前) |
| [0118](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0118-a-call-carries-everything-it-needs.md) | 一回の呼び出しが、必要なものを全部運ぶ | [faces.md](../spec/faces.md)(0145 が置き換えた) |
| [0119](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0119-an-operated-fleet-is-deployments-or-directories.md) | 任された運用の単位は、デプロイかディレクトリである | [identity.md](../spec/identity.md) |
| [0120](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0120-the-policy-is-replaced-only-as-it-was-read.md) | ポリシーは、読んだままの姿でだけ置き換わる | [identity.md](../spec/identity.md) |
| [0121](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0121-each-path-reads-its-own-header.md) | 経路ごとに、読むヘッダが違う | [identity.md](../spec/identity.md) |
| [0122](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0122-the-first-rule-is-an-administrators-to-write.md) | 最初の一行を置けるのは、管理者だけである | [identity.md](../spec/identity.md#管理者) |
| [0123](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0123-the-numbers-say-what-they-counted.md) | 数は、何を数えたかを言う | [loop.md](../spec/loop.md#get-apiv1stats) |
| [0124](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0124-a-directory-can-have-its-own-administrator.md) | ディレクトリは、自分の管理者を持てる | [identity.md](../spec/identity.md#管理者) |
| [0125](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0125-a-body-names-each-field-once.md) | 本文は、鍵を一度だけ名指す | [rest-stability.md](../spec/rest-stability.md#契約の書き方の規則) |
| [0126](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0126-a-browser-says-where-it-came-from.md) | ブラウザは、どこから来たかを言う | [webui.md](../spec/webui.md)(0130 が置き換えた) |
| [0127](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0127-an-archive-says-which-part-it-is.md) | アーカイブは、自分がどの部分かを言う | [okf.md](../spec/okf.md#取り込みと往復)(0134 が置き換えた) |
| [0128](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0128-a-number-is-for-an-area-not-a-rule-inside-it.md) | 番号は領域の決定に与え、その内側の規則には与えない | [CONTRIBUTING.md](../../CONTRIBUTING.md#design-spec-and-decisions) |
| [0129](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0129-a-move-runs-when-its-rewrite-fits.md) | move は、書き換えが収まるとき動く | [addressing.md](../spec/addressing.md#範囲を持つ呼び出し元) |
| [0130](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0130-the-web-ui-and-the-fields-of-a-document.md) | Web UI — 二つの配信経路と、文書とその欄 | [webui.md](../spec/webui.md) |
| [0131](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0131-a-deployment-says-what-it-cannot-do.md) | できないことは面が言い、直し方は直せる人にだけ言う | [webui.md](../spec/webui.md#使えない機能は画面に出さない) |
| [0132](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0132-a-directory-moves-whole-or-not-at-all.md) | ディレクトリは、丸ごと動くか、動かない | [addressing.md](../spec/addressing.md#ディレクトリを丸ごと動かすfrom_prefix--to_prefix) |
| [0133](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0133-an-okf-moment-is-an-instant.md) | OKF の瞬間は、瞬間である | [okf.md](../spec/okf.md#日時の書き方)(0139 が置き換えた) |
| [0134](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0134-an-archive-says-which-part-it-is.md) | アーカイブは、自分がどの部分かを言う | [okf.md](../spec/okf.md#取り込みと往復) |
| [0135](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0135-a-rejection-is-a-deletion.md) | 却下は削除であり、理由は log が運ぶ | [loop.md](../spec/loop.md#裁定と-trust) |
| [0136](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0136-a-concept-is-addressed-not-labelled.md) | 文書の形と、それに問う語彙 — id は住所であって、名札ではない | [okf.md](../spec/okf.md) |
| [0137](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0137-a-report-says-what-it-saw.md) | 報告は、何を見たかを言う | [loop.md](../spec/loop.md)(0141 が置き換えた) |
| [0138](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0138-a-verification-stands-until-the-content-moves.md) | 検証は、内容が動くまで立っている | [loop.md](../spec/loop.md)(0141 が置き換えた) |
| [0139](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0139-ochakai-does-not-choose-a-spelling.md) | ochakai は綴りを選ばない | [okf.md](../spec/okf.md#日時の書き方) |
| [0140](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0140-one-address-reads-as-well-as-writes.md) | 一つの住所は、読みにも開いている | [files.md](../spec/files.md#restclimcpweb-ui-での操作) |
| [0141](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0141-a-miss-is-read-off-the-words.md) | 検証ループと、それを測るもの — ミスは言葉で数える | [loop.md](../spec/loop.md) |
| [0142](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0142-ochakai-carries-a-data-agent-that-does-not-rule.md) | ochakai は裁定しないデータエージェントを持つ | [architecture.md](../spec/architecture.md#データエージェント) |
| [0143](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0143-four-faces-and-an-agent-that-answers-behind-one.md) | 四つの面と、その一つの後ろで答えるエージェント | [faces.md](../spec/faces.md)(0145 が置き換えた) |
| [0144](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0144-a-turn-is-kept-whoever-answered.md) | 答えたのが誰のエージェントでも、turn は残る | [loop.md](../spec/loop.md#エージェントの会話の記録) |
| [0145](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0145-four-faces-and-an-answer-that-shows-its-result.md) | 四つの面と、自分の結果を見せる答え | [faces.md](../spec/faces.md) |
| [0146](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0146-a-kept-question-is-replayed-where-the-person-runs-it.md) | 比較に使う問いは、人が走らせる場所で再生される | [loop.md](../spec/loop.md#エージェントの会話の記録)([0174](0174-questions-are-not-kept-for-comparison.md) が外した) |
| [0147](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0147-search-and-the-default-a-base-was-made-with.md) | 検索が何を融合し、既定の埋め込みはベースが生まれたときに決まる | [search.md](../spec/search.md#どこでどのモデルで埋め込むか) |
| [0148](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0148-the-empty-base-fills-from-the-page-too.md) | 空のベースは、ページからも本人として埋まる | [seeding.md](../spec/seeding.md) |
| [0149](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0149-the-agent-proposes-and-the-person-applies.md) | エージェントが提案し、問うた人が適用する | [architecture.md](../spec/architecture.md) |
| 0150 | 欠番 | — |
| [0151](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0151-claude-reaches-the-knowledge-through-the-persons-google-sign-in.md) | Claude は、本人の Google のサインインでナレッジに届く | [identity.md](../spec/identity.md#mcp-クライアントに行き先を教える) |
| [0152](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0152-a-rename-at-0x-is-announced-not-bridged.md) | 0.x の改名は、橋を架けずに告げる | [mcp-cli-stability.md](../spec/mcp-cli-stability.md) |
