# ファイル

concept でないバンドルのオブジェクト(図、PDF、attester のコード、データの
写しなど)の扱いを定める。知識は concept に書き、ファイルはその根拠や道具と
して置く。

## オブジェクトとしてのファイル

- ファイルは、自分のパスに置かれたバンドルのオブジェクトである。`.md` の住所
  には、concept か、`type` の無い markdown ファイル(README.md など)のどちらか
  一つだけを置ける([okf.md](okf.md))。
- **どの concept のものかは導出する。** その concept の本文がリンクや画像で
  指すファイル(`.md` のファイルを含む)と、`<id>/` 名前空間の直下にある
  ファイルが、その concept のものになる。添付という操作は無く、置くのは
  `PUT`、外すのは `DELETE` である。どの concept からも指されないファイルも、
  置いたパスに残り、export に出る。
- **直下とは一段だけを指す。** 名前空間によってその concept のものになるのは、
  `<id>/` ディレクトリに直接置かれたファイルだけである。`m/sub/q.png` は
  `m/sub` のもので、`m` のものではない。`m/sub` が存在していても、削除済み
  でも、書かれたことが無くても同じである。OKF がバンドルに与える構造は
  ディレクトリの木だけで(SPEC §2)、その木で `m/sub/q.png` の親は `m/sub/` で
  ある(決定 [0169](../decisions/0169-a-concepts-files-are-one-level-deep.md))。
- **concept への操作は、どれも同じ基準でファイルを数える。** 詳細に出る
  ファイルも、purge が消すファイル([concurrency.md](concurrency.md))も、一件の
  move が動かすファイル([addressing.md](addressing.md))も、名前空間の直下の
  同じファイルである。
  - 本文が指すだけの、名前空間の外のファイルは、purge でも move でも置いた
    パスに残る。
  - ディレクトリの move は、concept ではなくディレクトリへの操作なので、その
    下のすべてを動かす。
- 上限は一つ 5 MiB である。空のファイルは受け付けない。
- メディアタイプはバイト列から判定し、申告は使わない。形式を理由に拒むことは
  しない。拒むと、バンドルを往復できなくなる。
- バイト列は SHA-256 で識別し、同じ内容は一度だけ保存する。置き場所は、
  `OCHAKAI_GCS_BUCKET` があれば GCS、無ければ PostgreSQL である。どちらでも
  動作は同じである([okf.md](okf.md)・[concurrency.md](concurrency.md))。

## 配信

- `GET /api/v1/bundle/<パス>` はバイト列を返す。ETag は内容のハッシュで、
  `If-None-Match` が一致すれば 304 を返す。`Accept: application/json` なら、
  中身の無いメタデータ(パス・メディアタイプ・大きさ・ハッシュ)を返す。
- **インラインで返すのは、画像・PDF・プレーンテキストだけである。** それ以外は
  `Content-Disposition: attachment` と `Content-Security-Policy: sandbox` を
  付けて返す。HTML と SVG はインラインで配信しない。`nosniff` は常に付ける。
- `?history` は、そのファイルの変更の履歴を JSON で返す。新しく置くと
  `create`、違うバイト列で置き換えると `update`、外すと `delete` の一行が
  増える。`log.md` にも同じ行が出る。
- **同じバイト列の PUT は何も書かない。** バンドルを取り込み直しても、変わって
  いないファイルは履歴に載らない。

## 検索

- ファイル名は字句検索の対象なので、どのデプロイでも名前で見つかる。
- 埋め込みを使うデプロイでは、ファイルにもベクトルがある(キーはパス)。検索
  では、そのファイルを持つ concept のヒットとして数える。どの concept からも
  指されないファイルも、置いたときに埋め込む。後からリンクすれば、そのときから
  検索に出る。画像と PDF の
  バイト列を埋め込めるのは `gemini-embedding-2` 系だけで、テキストのファイルは、
  どのモデルでも本文を埋め込む([search.md](search.md))。
- **ochakai はファイルの中身を解釈しない。** OCR も要約も、PDF のテキスト抽出
  もしない。ファイルから分かったことは、検索できるように concept の本文に
  書く。

## REST・CLI・MCP・Web UI での操作

- **REST**: `/api/v1/bundle/{path}` の GET・PUT・DELETE。
- **CLI**: `ochakai put`・`get`・`delete` でファイルも扱える(拡張子のある
  パスがファイルの住所)。`ochakai get <パス>` はバイト列を標準出力に出す。
  テキストでなければ端末には出さないので、リダイレクトする。`--json` と
  `--download` は concept 用で、ファイルのパスに付けるとエラーになる。
  `ochakai get <id> --download <dir>` は concept のファイルをダウンロードする。
  取り込みと export にはファイルも含まれる。
- **MCP**: `get_file` で一つずつ読める。ファイルを書くツールは無い(base64 を
  ツールの引数に載せない)。
- **Web UI**: concept の詳細で、ファイルを見る・足す・外す。受け取る形式は
  制限しない。

## やらないこと

- ファイルの中身の解釈(OCR・抽出・キャプション)、どのファイルが当たったか
  の表示。
- 形式の許可リスト。
- 一 concept あたりのファイル数の上限(帰属を導出するので意味が無い)。
- MCP からファイルを書くこと。

## 関連

決定 [0156](../decisions/0156-files-live-in-postgres-without-a-bucket.md)・
[0165](../decisions/0165-a-md-link-names-what-is-there.md)・
[0169](../decisions/0169-a-concepts-files-are-one-level-deep.md)。
