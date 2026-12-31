# Git をナレッジのレビュー経路にする

ナレッジベースは、markdown + YAML frontmatter のバンドルとして全体を書き出し、
取り込み直せる(設計ドキュメント
[0075](../spec/okf.md#バンドルとオブジェクト))。そのため、コード
と同じように Git でレビューできる。export した木を Git に置き、変更を PR で
出し、merge してから import する。

このページでは、その手順と、Git のレビューでは代わりにならないことを説明する。
取り込みが provenance を読み戻さない理由は
[0009](../spec/okf.md#provenance-はインスタンスのものである) にある。

**多くのチームには要らない。** エージェントが書いた draft を人が確かめるだけなら、
Web UI のレビューキューで足りる([改善ループ](../loop.md))。Git を使うのは、
ナレッジの変更にもコードと同じレビューを求めたいチームである。例えば、次の
ような場合に向いている。

- 定義の変更に、二人目の確認を必須にしたい
- 変更の理由を、PR の議論として残したい
- ナレッジの変更にも、既存の CODEOWNERS を使いたい

## 手順

必ず、サーバーの今の内容を取り出すところから始める。

```sh
# 1. サーバーの今を木として取り出す。ここが出発点であって、Git ではない
ochakai export ./knowledge
git add -A knowledge && git commit -m "Sync from ochakai"

# 2. ブランチを切り、変更を書き、PR を出す
git switch -c knowledge/revenue-definition
$EDITOR knowledge/metrics/revenue.md
```

PR の CI では、取り込みを試して、失敗したら merge できないようにする。

```sh
ochakai import ./knowledge --dry-run --strict
```

`--dry-run` を付けると、書き込みはせずに、本番の import と同じ判定をサーバーが
返す。`--strict` を付けると、書いたとおりに読めないものがあれば失敗する。判定の
一部はサーバーにしかできないので、バンドルだけを見る検証を自作すると、通っても
本番の import で失敗することがある(設計ドキュメント
[0136](../spec/okf.md))。

merge したら取り込む。実行するのは、merge した人か CI のサービスアカウントで
ある。

```sh
ochakai import ./knowledge
```

## export と import で変わらないもの

**同じインスタンスに取り込み直しても、変えていない concept は変わらない。**
`unchanged` と報告され、リビジョンも `updated_at` も動かない。毎日取り込む
cron を置いても、履歴は増えない。export された文書には `generated` /
`verified` / `x-ochakai-created-by` が付いているが、このインスタンス自身の
記録なので、書き込むときに取り除かれる(0075 §3.1)。

これらの記録は .md の中にあるので、Git の diff に出る。例えば、誰かが `verify`
すると、次の export で `verified:` に一行増え、検証した人の identity が入る。
この部分はレビューしなくてよい。PR で書き換えても検証の記録にはならず、
`x-ochakai-received:` の下に文書の主張として残るだけである(0075 §3.1)。

リビジョン履歴も、各ディレクトリの `log.md` として書き出されるが、取り込まれない。
削除するときに書いた理由は `log.md` に載る(設計ドキュメント
[0135](../spec/loop.md#裁定と-trust))。利用回数と結果報告は、
バンドルに入らない。

## merge は verify ではない

PR を merge して import しても、concept の trust tier は変わらない。検証は
`ochakai verify <id>` か、Web UI の「検証」で別に行う。

frontmatter に `verified:` を書き足しても、検証したことにはならない。ほかから
来た文書のこうした記述は、`x-ochakai-received:` の下に**主張として**保存され、
検証の記録にも trust tier にも入らない(0075 §3.1)。取り込みのときに note で
報告される。

Git でレビューするチームも、次の二つは分けて行う。

- PR のレビュー: この文言でよいか
- `verify`: このナレッジはまだ正しいか

失敗の報告のフィードから concept が消えるのは、`verify` したときだけである
([改善ループ](../loop.md#feeds))。

## 最新の内容はサーバーにある

エージェントは MCP からサーバーに書き込むので、**最新の内容は常にサーバーに
ある**。Git のチェックアウトは古くなっていることがある。

- **PR を出す前に export をやり直す。** 古い木の上に PR を作ると、そのあいだに
  エージェントが書いた draft が、diff では消えたように見える。
- **import は何も消さない。** 木からファイルを消して merge しても、サーバーの
  concept は残る。消すには `ochakai delete` を使う。レビューしていない削除が
  import で起きないように、こうしている。

## CI から取り込むとき

CI で import すると、CI のサービスアカウントが actor として記録される。誰の
変更だったかは、Git の履歴で確かめる。

認証はほかのクライアントと同じで、保存しておくトークンは無い。Workload Identity
Federation で得た identity が、そのまま actor になる
([REST を組み込む](rest-integration.md#認証する)、設計ドキュメント
[0065](../spec/identity.md#記録される名前))。誰として接続しているかは
`ochakai whoami` で分かる。

## 別のインスタンスへ渡すとき

別のインスタンスに取り込むのは**移行**で、引き継がれないものがある。
タイムスタンプ、リビジョン履歴、利用回数、検証済みという状態である。くわしい
内容と、先に決めておくことは
[デプロイの運用](operating.md#バンドルからのリストア)にある。
