# 型の語彙と呼び名

利用者が書き、覚え、フィルタに入力する**語**を定める。語も表面に数え、全部の
一覧は [surface.md](../surface.md) の VOCAB にある。

## 型は自由な文字列で、推奨は 9 つ

`type` は閉じた集合ではない。**推奨に無い型も、同じように扱う。** 書き込みも
検索も一覧も変わらない(SPEC §4.1 は型を中央で登録せず、§11 は未知の型を理由に
拒むことを禁じている)。

- 照合では、大文字・小文字と前後の空白を区別しない(`type=metric` は `Metric`
  にも ` Metric ` にも一致する)。改行は値の一部として比べる。保存するのは
  書かれたままの文字列で、NFC に正規化する。
- **型は YAML が返した文字列そのものである。** OKF が行・長さ・文字の制限を
  置かないので、ochakai も置かない
  ([0167](../decisions/0167-a-type-has-no-limit-okf-does-not-set.md))。
  引用した値の前後の空白、ブロックスカラーの改行、文書の上限までの長さを、その
  まま残す。`/` も使える(`acme/Table` は OKF として正しい)。
- 空か空白だけの type は、type が無いのと同じである。その文書は concept では
  なくファイルになる(SPEC §3.2)。
- NUL を含む type は保存できない。PUT は 400 になり、取り込みは `.markdown` に
  名前を変えて置く。
- `type=` の絞り込みは、concept の型になりうる値をすべて受け付ける。400 になる
  のは、空、空白だけ、NUL を含む値だけである。改行はパーセントエンコードして
  渡す。
- CLI の一行の出力では、改行・タブ・前後の空白を含む type を引用符で囲んで
  出す。画面では、長い値を一行で切り、全体をツールチップに出す。
- 型は「何であるか」を表し、住所ではない。パスから型を推測しない
  ([addressing.md](addressing.md))。
- 型ごとのスキーマは無い。SPEC §10.2 は **Attested Computation の `runtime`** を
  必須とするが、無いものも受け取り、attestable でないことを note で知らせる。
  SPEC §10.2・§11.2 が求めるのは attested と見せないことで、拒否ではない
  ([okf.md](okf.md))。

**製品が勧める型**(`--type` のヘルプ、MCP のスキーマ、Web UI の選択肢に出る
もの)は次の 9 つである。「定義 → 実行 → 解釈と規範 → カタログ → 外部の写し」の
順に並べる。

| 型 | 何を書くか |
|---|---|
| `Metric` | 数字の定義と、同義語 |
| `Attested Computation` | 人が認めた計算と、その実行を確かめる手段(golden query はこれ) |
| `Skill` | 手順そのもの。このベースでの書き方もここに書く |
| `Insight` | 数字の読み方: 基準線、季節性、注意点、閾値 |
| `Policy` | 数字の決め方を定める規範。`sources` の典拠になる |
| `Glossary Term` | 用語 |
| `BigQuery Dataset` | データセットのカタログ |
| `BigQuery Table` | テーブルのカタログ |
| `Reference` | 外部資料の写し |

推奨に入れるかどうかは、次の三つで判断する。

- その名前だけで意味が分かるか
- OKF が実際にその名前を使ったか(SPEC の例、OKF 公式のバンドル)
- 誰かがその名前で実際に書いたか

`Semantic Model`・`Golden Query`・`Playbook`・`API Endpoint` は推奨に無いが、
自由な型として書ける。推奨を変えても、保存済みの type は書き換えない。型を
決めるのは書いた人だけである。

`Skill` には二つの使い方がある。デプロイ自身のエージェントは「棚卸し」のような
手順を `Skill` から読み、人は `/` と名前で呼び出せる
([architecture.md](architecture.md#データエージェント))。MCP の instructions は、書く前に `Skill` を探すよう
求める。どちらも **`human-reviewed` の `Skill` にだけ従う**。

## 知識の単位は concept と呼ぶ

OKF SPEC §2 は知識の単位を **concept** と呼ぶ。読む人の目に触れる語も concept に
揃える。

- MCP のツールは `search_concepts`・`list_concepts`・`get_concept`・
  `put_concept`(検索と一覧だけ複数形)、JSON の欄は `concepts`、CLI の出力は
  `ochakai://<id>` である。
- Go の型名(`domain.Knowledge`)や内部の表名は、読む人の目に触れないので揃えて
  いない。
- Web UI の日本語では「ナレッジ」(一件も全体も)と「ドキュメント」(保存された
  OKF の文)を使い、`concept` という語は画面に出さない。書き方の規則は
  CONTRIBUTING.md の「The web UI's Japanese」にあり、テストで検査する。

## 型以外の語

VOCAB が数える語のうち、書く人と読む人が使うものを挙げる。

- **status**(内容の段階。書く人が書く): 下の「status の値」にまとめる。
- **trust**(台帳から導く。書けない): `unverified` / `machine-confirmed` /
  `human-reviewed`([loop.md](loop.md))。
- **sort**(一覧の並び): `usage` / `verified_at` / `failed` / `stale_after`。
- **キュー**(`stats` での名前): `drafts` / `failed` / `stale_after` / `edited`。
- **裁定の ruling**(`POST /api/v1/review/{id}`): `verified`。もう一つの裁定である
  `note` 付きの削除は、ruling の値ではない。
- **結果報告**: `worked` / `failed`。
- **書き込みの plan**: `created` / `updated` / `unchanged`。
- **リビジョンの change**: `create` / `update` / `delete` / `move` /
  `verify` / `reject` / `add_file` / `remove_file`。
- **エラーの code**: `invalid` / `not_found` / `already_exists` /
  `precondition_failed` / `forbidden` / `read_only` / `not_deleted` /
  `too_large` / `unsupported` / `method_not_allowed` / `internal`。
  状態コードが同じでも条件を区別できるように、エラー応答には `code` が入る。

### status の値

OKF が定めるのは `draft` / `stable` / `deprecated` の三つで、ochakai の REST・
MCP・CLI・Web UI が書くのもこの三つだけである。書かれていなければ `stable` と
読む。ただし、MCP から書いた文書は `draft` として書かれる。

**それ以外の値も、書かれたとおりに保存して返す**(SPEC §5.4、
[0163](../decisions/0163-a-status-is-the-producers-word.md))。YAML が返した
文字列をそのまま使い、OKF が行・長さ・文字の制限を置かないので、ochakai も置か
ない([0166](../decisions/0166-a-status-has-no-limit-okf-does-not-set.md))。

- 引用した値の前後の空白、ブロックスカラーの改行、文書の上限までの長さを、
  そのまま残す。
- 書かれていないとみなすのは、null と空文字列だけである。空白だけの値は、値
  として扱う。
- 大文字・小文字も区別する。`Stable` は `stable` ではない。

値による動作の違いは次のとおり。

| status | 動作 |
|---|---|
| 書かれていない、またはちょうど `stable` | 「いまの知識」として読む |
| ちょうど `draft` | `draft` に結びつく動作の対象になる(draft のキュー、検証で stable にすること、エージェントの下書き) |
| ちょうど `deprecated` | `deprecated` に結びつく動作の対象になる(裁定済みとして置き換えを拒むこと) |
| それ以外 | どの動作の対象にもならない |

`status=` の絞り込みは、どの値も、書かれたとおりの完全一致で探す。改行や空白は
パーセントエンコードして渡す。400 になるのは、concept の status になりえない値、
つまり空と、NUL を含むものだけである。書き込みでも、NUL を含む status は 400 に
なる。

CLI の一行の出力では、改行・タブ・前後の空白を含む status を引用符で囲んで
出す。画面では、長い値を一行で切り、全体をツールチップに出す。

## 退けた案と戻す条件

- **型ごとの動作やスキーマの登録簿、型の閉じた列挙。** SPEC §4.1・§11 に反し、
  推奨に無い型を低く扱うことになる。
- **推奨に無い型(上の四つなど)を推奨に加えること。** 数が増えるほど選びにくく
  なる。`examples/` か実際のベースで、その名前が使われるようになったら加える。
- **同じ語を、画面や REST・MCP・CLI ごとに言い換えること。** どこでも同じ書き方に
  する。
