# 最初のひと月

空のベースから始めて、エージェントが検索でナレッジを見つけられるようになり、
ナレッジが増えていくまでの手順である。次の順に進める。

0. 範囲を決め、質問を書き出す
1. スキーマから draft を作る
2. 種類ごとに中身を書く
3. 検索で見つかることを確かめる
4. 週に一度見直して育てる

外から来て手伝う人がいなくても、読めば自分たちだけで進められるように書いて
ある([surface.md](../surface.md) の G1)。くわしい説明は次のページにある。

- BigQuery カタログの初日の全手順:
  [`skills/build-the-first-catalog`](../../examples/bigquery-catalog)
- ループの説明: [改善ループ](../loop.md)
- golden query の定期実行: [canary ガイド](golden-query-canary.md)

## 0. 始める前に: 範囲と、二十の質問

### 範囲を小さくする

初日は、データセット二つ、テーブル 5〜10 個で十分である。多く入れると
レビューが追いつかない。未検証の draft が数千件たまると、誰もキューを開かなく
なる。三つ目のデータセットは来週足せばよい。

エージェント向けのカタログや semantic layer の製品も、同じことを勧めている。
初めの対象はテーブル 5〜15 個、価値の 8 割を生む 2 割に絞る、全社ダッシュボード
より範囲の狭い重要な領域を一つ選ぶ、といった助言である。全テーブルを一度に文書
にする計画は、3 割ほど埋まったところで止まる。

### 質問を書き出す

次に、チームが実際にしている質問を 10〜20 個書き出し、`questions.txt` に一行に
一つずつ保存する。

```
「先月の売上はいくらだったか」
「リピート購入率は先月から動いたか」
「チャネル別の内訳は」
…
```

この一覧は二回使う。§2 で何から書くかを決めるときと、§3 で検索がうまくいって
いるかを確かめるときである。

思いつかないときは、ウェアハウスのジョブ履歴で何度も実行されているクエリ
([draft-from-query-history](../../examples/bigquery-catalog))と、社内チャットで
繰り返し出てくる質問を見る。

質問は、ナレッジを書く前に書き出す。あとから作ると、自分が書いたナレッジで答え
られるものばかり選んでしまう。ほかの製品も同じ順番を勧めていて、評価用の質問集
を設定より先に作らせるものや、関係者からよく出る質問 20 問を最初に集めさせる
ものがある。

### 担当を決める

役割は三つある。一人が全部を受け持ってもよい。

| 役割 | すること | 使うもの |
|---|---|---|
| 質問する人 | エージェントに質問し、答えを使う。書き戻しはエージェントがする | Claude Code などの MCP クライアント、または `ochakai search` / `get` |
| 書く人 | draft を書く。テーブルの注意書き、golden query、Insight | エージェント経由の `put_concept`、または `ochakai put` / Web UI の編集 |
| 裁定する人 | 検証するか、理由を付けて削除する(却下) | Web UI の「確認」、または `ochakai verify` / `ochakai delete --note` |

先に決めておくのは、裁定する人である。検証は、その人の名前で台帳に残る。検索の
順位が上がるのは、この台帳に検証がある concept だけである
([0065](../spec/identity.md#記録される名前))。別の場所に検証の記録を
付けても、順位は変わらない。

MCP には検証や却下のツールが無いので、つないだエージェントが作業のついでに検証
することはない。human-reviewed になるのは、人の検証だけである
([FAQ](../faq.md#エージェントは検証できるか))。

運用を決める前に、次の二つを知っておくとよい。

- **status と trust は別のものである。** status(draft / stable / deprecated)
  は書き手が決める段階で、trust(unverified / machine-confirmed /
  human-reviewed)は検証の台帳から決まる。stable のまま未検証のこともある。
  draft を検証すると、Web UI の ✓ でも `ochakai verify` でも、stable にして
  から検証を記録する(決定 0157)。
- **「二人が確認した」という段は無い。** trust は三段だけである。二人目の検証は
  台帳の二行目に残り、Web UI の provenance 行と `ochakai get` で読めるが、一覧や
  検索の要約に人数は出ない。二人以上の確認を条件にするなら、そこを見る。

## 1. スキーマから draft を作る

スキーマを読んで、テーブルごとに draft を作る。スキーマは自分の権限で読む。
ochakai のサーバーはウェアハウスに接続しない。

### Web UI から

ホームの「⋯」から「BigQuery から取り込む」を開き、`project.dataset` を入れる(公開データなら
`bigquery-public-data.thelook_ecommerce` など)。ページが本人の権限でスキーマを
読み、作られる id を見せてから draft を書く。できる draft は、下のコマンドと同じ
である。すでにある id には上書きしない。

使えるのは、手元の `ochakai ui` か、運用者が `OCHAKAI_OAUTH_CLIENT_ID` を設定した
チームの Web UI である。エージェントは要らない
([0148](../spec/seeding.md))。

### シェルから

クエリを自分で実行し、結果を渡す。

```sh
bq query --max_rows=100000 --format=json --nouse_legacy_sql \
  'SELECT c.table_schema, c.table_name, c.column_name, c.data_type, c.is_nullable, f.description
     FROM `your-project.your_dataset.INFORMATION_SCHEMA.COLUMNS` c
     LEFT JOIN `your-project.your_dataset.INFORMATION_SCHEMA.COLUMN_FIELD_PATHS` f
       ON f.table_name = c.table_name AND f.column_name = c.column_name AND f.field_path = c.column_name
    ORDER BY c.table_name, c.ordinal_position' \
  | ochakai seed --project your-project - | ochakai import -
```

**`--max_rows` は省かない。** `bq query` は既定で先頭 100 行しか出力せず、途中で
切れたことも表示しない。カラムが合計 100 本を超えるデータセットでは、エラーも
警告も出ないまま、一部のテーブルしか入らない。先に行数を確かめておき、`seed` が
最後に出す「seeded N tables」の N も、自分のテーブル数と比べる。日付で分かれた
テーブル(`events_20260101`, `events_20260102`, …)は `events_` の一件にまとまり、
`events_*` として引ける。N はその分少なくなり、まとめた数は直前の `folded` の行に
出る。

`COLUMN_FIELD_PATHS` を結合するのは、列の説明を取るためである。BigQuery では
`COLUMNS` に列の説明が無い。結合しないと、draft の Note 列が空になる。列の説明は、
スキーマの中で唯一、人が書いた文章である。公開データの `chicago_taxi_trips` なら、
`tips` に「現金のチップはたいてい記録されない」とある。Web UI も同じクエリを使う。

### dbt を使っているとき

スキーマの代わりに、dbt が書き出した `target/manifest.json` を渡す。

```sh
dbt parse
ochakai seed target/manifest.json | ochakai import --dry-run -   # 何ができるかを見る
ochakai seed target/manifest.json | ochakai import -
```

draft の id は上のクエリと同じで、中身が増える。

- model と列の説明
- 列ごとの test(取りうる値、参照先)
- 何から作られているかを示すリンク
- MetricFlow の metric(隣の `metrics/` に `Metric` の draft として入る)

YAML に書いてあった説明を打ち直さずに済む。ただし、その説明が正しいかはまだ
確かめていないので、これも draft で入る。`--project` は付けない。プロジェクトは
manifest に書いてある。

`import` は、同じ id の concept があれば置き換える(前の版は履歴に残る)。誰かが
書き足したあとにもう一度取り込むなら、先に `--dry-run` で `updated` の数を見る。

### 説明を埋める

ここまでで入ったものは全部 draft で、まだ誰も説明を書いていないテーブルとカラムの
一覧である([0148](../spec/seeding.md))。

デプロイに `OCHAKAI_AGENT` を設定していれば、空の説明をエージェントと一緒に
埋められる(設計ドキュメント
[0149](../spec/architecture.md))。
「エージェント」の画面で「`tables/<dataset>/<table>` の説明を一緒に埋めて」と頼むと、
次のように進む。

1. エージェントが、何のためのテーブルかを二、三問たずねる。
2. 行数、鮮度、NULL の割合を調べる SQL を出す。実行するのは自分である。
3. エージェントが description と注意書きの案を出す。差分を読んで「適用」を
   押すと書き込まれる。押さなければ何も書かれない。

書き込みはエージェントのもの(`process:ochakai via <あなた>`)として記録され、
draft のまま残る。検証はこのあとで行う。

よく使っている集計を質問すると、エージェントは自分のクエリ履歴(`JOBS_BY_USER`)
から候補を探し、Metric の draft にする。ほかの人のクエリは、権限があっても読ま
ない。

### id の prefix を決める

id の prefix は、あとから変えるのが大変なので、初日に決める。`--prefix` を
あとで変えても、入れたものの名前は変わらない。二つ目のカタログができ、一つ目は
読まれないまま古くなる。id の決め方、毎日の同期、attester については
[`skills/build-the-first-catalog`](../../examples/bigquery-catalog)にある。

## 2. 種類ごとに書く

いちばん時間をかけるのはここである。次の表の上から順に書く。

| # | 型 | 何に答えるか | 最初の目安 |
|---|---|---|---|
| 1 | `BigQuery Table` / `Dataset` | このテーブルは何で、何に注意するか | §1 で入っている。一つだけ人が書き足す |
| 2 | `Glossary Term` | その語が指すもの(「完了した注文」とは) | エージェントが取り違えた語だけ、5 個ほど |
| 3 | `Policy` | 数字を決める規則(収益認識、会計年度) | 2〜3 個 |
| 4 | `Metric` | 指標の定義(`SUM(price)` など) | semantic layer があるなら省いてよい |
| 5 | `Attested Computation` | チームで正式に使うクエリ | §0 の質問一つに一本ずつ、10〜20 本 |
| 6 | `Insight` | 数字の読み方。ベースライン、季節性、しきい値 | 最初は 3〜5 個 |
| 7 | `Skill` | 手順。「このクエリの実行のしかた」 | 最後でよい。無くても動く |

順番があるのは、下の型から上の型へリンクするからである。golden query は `sources`
にテーブルの concept を書き、Insight はメトリクスにリンクする。リンクは本文から
読み取るので([architecture](../architecture.md))、リンク先を先に作っておく。
テーブルの説明が無いままクエリだけを置いても、コメント付きの SQL と変わらない。

いちばん効果が大きいのは 5 である。text-to-SQL の公開実験では、スキーマだけを
渡したときの正答率は 3% 前後、質問と検証済み SQL の組を検索して渡したときは
75〜80% だった。

6 の `Insight` は、semantic layer にもカタログにも無い型である。100 という数字が
良いのか悪いのか、8 月がいつも 15% 低いのは問題なのか、といったことを書く
([ポジショニング](../positioning.md))。

7 の `Skill` は、手順が要るときだけ書く。増やしすぎると効果が下がる。ほかの製品
でも、自由文の指示は「他の手段で解決できない場合の最終手段」とされている。以前は
シノニム集を勧めていたが、いまのモデルではトークンを使うだけなのでやめた製品も
ある。

ただし、このベースの書き方の決まり(`tags` にどの値を使うか、どの型で書くか)は、
早めに `Skill` に書く。エージェントが書くたびに必要になる。MCP の instructions で、
書く前に `Skill` を探し、human-reviewed のものだけに従うよう指示しているので、人が
検証(verify)するまでエージェントは従わない。

### 下書きはエージェントに頼む

全部を自分で書こうとしない。エージェントに広く下書きさせ、人は判断の要る大事な
ものを検証する([改善ループ](../loop.md))。たとえば、テーブルの concept を開いて
渡し、こう頼む。

> このテーブルにクエリを書く前に知っておいたほうがいいことを、`# Caveats` に
> 書き足して ochakai に保存して。必ず付けるフィルタ、名前と中身が合っていない
> カラム、タイムスタンプのタイムゾーンあたりをお願い。

### 検証は、中身を書いてからにする

**スキーマのままのテーブルを先に verify しない。** 検証済みの concept は、MCP の
`put_concept` で書き換えられない
([FAQ](../faq.md#can-an-agent-overwrite-or-delete-knowledge-a-human-verified))。
先に検証すると、エージェントが業務の説明を書き足そうとしても全部拒否される。

進め方は二つある。

- 中身を書き終えるまで、draft のままにしておく。
- 先に検証したなら、説明は別の concept に書かせ、本文からそのテーブルへリンク
  させる。テーブルを取得したエージェントには、`linked_from` にその concept が
  並ぶ([0145](../spec/faces.md))。
  拒否されたときのメッセージにも、この方法が書いてある。

### Markdown の用語集があるとき

Claude Code 向けに、`CLAUDE.md` や Skill の参照ファイルへ用語と注意を書きためて
いるなら、それを draft にする。上の表の 2、3、6 の材料になる。

足りないのは frontmatter の `type` である。`type` の無い `.md` を取り込むと、
concept ではなくファイルとして置かれ、検索に出ない(決定
[0162](../decisions/0162-a-md-without-type-is-a-file.md))。

一つの語を一つの concept に分ける。`glossary.md` 全体に `type` を付けて一件にする
と、どの語で検索してもその一件が返り、どの語を誰が確かめたかも分けて記録でき
ない。

用語集の形はチームごとに違うので、変換用のコマンドは無い。エージェントに頼む。

> `docs/glossary.md` の見出しごとに、`kb/glossary/<語>.md` を一つずつ作って。
> frontmatter は `type: Glossary Term`、`title` に語、`description` に定義を
> 一文、`status: draft`。本文は元の文をそのまま写して、書き換えないで。締め日や
> 税の扱いみたいに数字を決める規則は `type: Policy`、数字の読み方は
> `type: Insight` にして。テーブル名が出てきたら
> `/tables/<dataset>/<table>.md` へのリンクにして。

できたディレクトリは、取り込む前に `ochakai import --dry-run kb/` で確かめる。
`created` の数が語の数と合い、`loose` が 0 で、`warn:` の行が出なければ、全部が
concept として読まれている。

元の用語集に Tier のような成熟度を付けていたなら、`tags: [tier1]` のように残す。
`ochakai list usage --status draft --tag tier1` で、その順にレビューできる。tag を
付けても検証済みにはならない。trust は、ochakai で誰かが検証したかどうかで決まる。

### どこまで検証するか

一ヶ月で verified が 20〜30 個あれば十分である。全部を検証する必要はない。検索
では検証済みの concept の順位が少し上がるので、draft が残っていても影響は小さい。

## 3. 見つけられることを確かめる

**この段は飛ばさない。** 書いたものが、エージェントの検索で見つかるとは限らない。
§0 で書き出した質問を、そのまま検索する。

```sh
while read -r q; do
  printf '\n=== %s\n' "$q"
  ochakai search "$q" --limit 3
done < questions.txt
```

エージェントは、データの質問に答える前に必ず検索する。ここに出る結果が、そのまま
エージェントに見える。結果は三通りに分かれる。

### 期待した concept が返った

その質問は、もう見なくてよい。

### 何も返らない、または近いだけの別物が返る

埋め込みを使うデプロイでは、いつも最も近い concept が返るので、「何も返らない」は
ほとんど起きない。期待した concept が入っているかどうかを見る。

書き足す前に、ウェアハウスで使っている語(`revenue`)で検索し直す。

- **concept が返る**: 中身はあるので、チームで使う語(`売上`)をその concept の
  `synonyms` に足す([0105](../spec/search.md))。
  同じ中身の concept をもう一つ書くと、レビューが二倍になり、どちらが正しいのかも
  分からなくなる。検証済みの concept に足したときは、編集で検証が外れるので、
  もう一度 verify する([0141](../spec/loop.md))。
- **それでも返らない**: ナレッジが足りないので、書く。

どの concept の言葉にも一致しなかった検索は、`ochakai stats` の gap 行に、回数の
多い順に並ぶ。ベクトル検索が何かを返していても並ぶ
([0141](../spec/loop.md))。次に書くもの、
または足す語の一覧として使える。この節で実行する確認の検索も記録される。公開
デプロイでは記録しないので、`stats` に `misses -` と出る。これは測っていないと
いう意味で、ゼロ件ではない。

### 別のものが返った

多くは言葉の問題である。検索は concept の title、description、本文、`synonyms` など
を読むので、チームが実際に使う語を、その concept の中に書く。

concept が長すぎて、後半の内容で見つからないこともある。その件数は
`ochakai stats` の `truncated` に出る([改善ループ](../loop.md))。

### 直したら、全部を実行し直して比べる

うまくいかなかった質問は `questions.txt` に残し、直すたびに全部を実行し直す。SQL の
要る質問は `Attested Computation` にして、[canary](golden-query-canary.md) として
CI で定期的に実行する。

ナレッジを足すと、別の質問の正解が上位から外れることがある。足したら精度が下がった
という実測は、[ポジショニング](../positioning.md#公開されている実測)に二つある。返った id
をファイルに残し、前回との差分を見る。

```sh
while read -r q; do
  printf '=== %s\n' "$q"
  ochakai search "$q" --limit 3 --json | jq -r '.hits[].id'
done < questions.txt > run-new.txt
[ -e run-prev.txt ] && diff run-prev.txt run-new.txt
mv run-new.txt run-prev.txt
```

直した質問で正しい concept が返り、前に返っていた質問も落ちていなければ、検証に
進む。落ちた質問があれば、足した中身か、足し方(語、長さ)を見直す。

検証済みの concept は順位が少し上がるので、一件も検証していないベースでは、この確認の
結果が本来より悪く出ることがある。デモを入れた直後なら、`ochakai verify` を一つ実行してから
確かめる。

## 4. 育てる: 二周目から

エージェントをつなぐ([MCP クライアント](mcp-clients.md))。思い出すことと書き戻す
ことを自動にするなら、[Claude Code のフック](../../examples/claude-code)を入れる。

### 一週間使ってから、レビューの順番を決める

```sh
ochakai list usage --status draft    # 直近 90 日で実際に触られた順
```

初日は全部 0 である。一週間ほど使うと、チームが実際に使っている十件が上に来るので、
そこから検証する。よく読まれているのに、まだ誰も確かめていないものが先になる。

### 週に一度、四つのキューと gap 行を見る

```sh
ochakai stats                 # 四つのキュー、フロー、返らなかった問い
ochakai stats --exit-code     # cron: 誰かが裁定を負っている間は 2 で落ちる
```

検証すると減るのは、draft、失敗の報告、検証後に変更あり(検証のあとに編集・移動された
concept)の三つである。期限切れは、編集して期限を書き直すと減る。検証の古さのフィードは、検証済みの
concept を全件並べるので、空にはならない。空にする必要も無い
([改善ループ](../loop.md#feeds))。

検証済みの割合は目標にしない。全社のナレッジを人が見て回る製品には「検証スコア
80% 以上」のような目標があるが、ochakai では、テーブルの多くが draft のまま残る
のがふつうである。見るのは、エージェントに実際に返っている concept が verified か
どうかである。`ochakai list usage` の上位に draft が多ければ、そこから検証する。
下のほうに未検証が何千件あっても問題は無い。

### 読み切れなくなったら、棚卸しを頼む

gap 行と失敗の報告が、週に一度では読み切れなくなったら、§3 の振り分けと前後の比較を
エージェントに頼む
([棚卸しの skill](../../examples/claude-code/bundle/skills/ochakai-triage.md))。
手順は §3 と同じで、まとめて振り分けるところまでをエージェントが行う。人は、比較を
通った候補と、却下を勧めるものをまとめた一枚を読む。

### 保留は tag で表す

「まだ判断できない」という status は無い。`保留` などの tag を frontmatter に書く。
要約に出るので、エージェントにも未確認だと分かる。tag は文書の一部なので、export
すると一緒に書き出され、取り込んだ先のインスタンスにも残る。

## ひと月後にあるもの

- エージェントが使うテーブルがひと通り入り、何割かには、人しか知らなかったことが
  書いてある。
- §0 の質問の大半は、`ochakai search` で答えが返る。
- golden query が、canary として週に一度動いている。
- 間違いは `report_outcome` で失敗の報告のフィードに並び、レビュー待ちの draft は
  よく使われている順に並んでいる。

準備はここまでで終わりである。あとは §2 と §3 を繰り返す。
