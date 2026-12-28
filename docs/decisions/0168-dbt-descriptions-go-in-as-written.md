# 0168: dbt の説明は、書かれたまま draft に入れる

Date: 2026-12-15
領域: [空のベースを埋める](../spec/seeding.md)

## 背景

スキーマの投影は description を空のまま出す。誰も書いていない一文を
frontmatter に置けば、その後の全員がそれを信じるからである
([0148](https://github.com/na0fu3y/ochakai/blob/ddc7b6cec2414494f2956906681106249014862f/docs/design/0148-the-empty-base-fills-from-the-page-too.md) §2.1)。
ROADMAP の *Next* は、Apache Ossie・dbt・semantic view の定義を draft の
材料として読むことを二番目に置いた。dbt の `manifest.json` には、model と
列の説明、data test、lineage、MetricFlow の metric が入っている。

## 決定

- `ochakai seed` が manifest を読む。入力の形で見分け、コマンドもフラグも
  足さない。
- **dbt の説明は、書かれたまま description と本文に入れる。** 空にする理由は
  「誰も書いていない」ことで、dbt の YAML には人が書いている。BigQuery の
  列の説明を表の Note に出所のまま入れるのと同じ扱いである。それでも
  draft で入り、段は上がらない — YAML の一文は書いた人の主張で、確かめる
  のは裁定である(P1)。
- テーブルの住所はスキーマの一覧から作るときと同じにする。同じテーブルを
  両方から seed すれば、二つ目は一つ目のリビジョンになる。
- metric の SQL は書かない。コンパイルするのは MetricFlow で、ochakai が
  書けば、誰も確かめていない SQL が確かめた計算と並ぶ。

## 退けた案

- **説明を捨てて空のまま出す。** dbt を使うチームは、自分の YAML に書いた
  ことをレビューのたびに打ち直すことになる。G1 が数える段(説明を書く)が、
  そのチームにだけ余分に残る。
- **エージェント(Claude Code など)に manifest を変換させ、ochakai は何も
  しない。** 面は増えないが、チームごとに同じ投影を作り直すことになり、
  住所・test・lineage の出し方がチームごとに変わる。同じ manifest から
  同じ draft が出ることは、決まった変換でしか保てない。
- **`--format dbt` のようなフラグで選ばせる。** manifest は
  `metadata.dbt_schema_version` で自分が何かを言っており、フラグは覚える
  語を一つ増やすだけである(FLAG)。
- **住所を `dbt/<project>/…` にする。** スキーマから seed した同じテーブル
  と別の住所になり、同じテーブルの concept が二つできる。

## 戻す条件

dbt の説明をそのまま入れた draft が、確かめられないまま信じられている
ことが実際の利用で分かったとき。または dbt が manifest の形を、
`dbt_schema_version` で見分けられないほど変えたとき。
