# OKF 互換・バンドル・保存形・往復と provenance

ochakai が何を保存し、どう受け取り、どう返すかを定める。形式は Open
Knowledge Format (OKF) だけを使い、独自の形式を作らない(P3)。預けた資産は、
丸ごと取り出せて、丸ごと戻せる(P2)。

## どの OKF か

ochakai が合わせているのは **OKF v0.3** で、コミット
`open-knowledge-format@527e81a` に固定している。正典は
[compatibility.md](../compatibility.md) である。export はルートの `index.md`
に `okf_version: "0.3"` と書く。

版だけでなくコミットに固定するのは、同期のときに diff を取る起点にするため
である。

## バンドルとオブジェクト

ochakai は一つのデプロイに一つのバンドルを保存する。バンドルは、パスから
オブジェクトへの写像で、名前空間はディレクトリで分ける。オブジェクトは
二種類である。

| | 何か | 置き場所 |
|---|---|---|
| **concept** | `type` を持つ frontmatter のある `.md` | 文書のバイト列(DB) |
| **ファイル** | それ以外のすべて(`type` の無い `.md` を含む) | バケットがあれば GCS、無ければ DB |

**バンドルに入れたものは、必ず取り出せる。** 取り込みが飛ばすのは次のもの
だけで、理由を添えて報告する。

- バンドルパスとして不正なもの
- 空のファイル、上限を超えるファイル
- 生成される `log.md`
- 書き込みで concept として拒まれた文書

`.` で始まる名前を含むパス(`.git`、`.DS_Store`、`._*`)は知識ではないので、
報告せずに飛ばす。

### `.md` の扱い

- **`type` の無い `.md` はファイルで、その `.md` の住所に置く**(SPEC §3.2
  規則 2)。frontmatter が無いか、`type` が無い・空(null・空文字列・空リスト)
  の `.md` は concept ではなく、適合にも影響しない。README.md・AGENTS.md・
  SKILL.md をそのままバンドルに置ける。PUT はファイルとして保存し、GET と
  export は同じパスで同じバイト列を返す。一覧では「ファイル」に載り、検索の
  concept にはならない(決定
  [0162](../decisions/0162-a-md-without-type-is-a-file.md))。
- **一つの `.md` の住所には、concept かファイルのどちらか一つだけを置ける。**
  concept の住所への `type` の無い PUT も、ファイルの住所への concept の PUT も
  409 になり、dry run も同じ答えを返す。削除済みで purge していない concept の
  住所も、concept の住所として扱う。`type` を書き忘れた編集で concept が
  ファイルに置き換わるのを防ぐためである。DELETE と `?history` は、そこにある
  ほうを対象にする。`type` の無い `.md` はファイルなので、`If-Match` と `note`
  は取らない。
- **frontmatter がパースできない `.md` は 400 になる**(閉じていない、YAML で
  ない、mapping でない)。concept にもファイルにもしない。SPEC §11.1 が
  非適合とするのはこれだけで、受け取ると export が非適合のバンドルになる。
  取り込みでは `.markdown` に改名して置き、note を出す。NUL を含む `type`
  (ochakai が保存できない唯一の type)の `.md` も同じに扱う。

### 大きさ・置き場所・メディアタイプ

- 上限は、concept の文書もファイルも一つ 5 MiB、JSON の本文は 4 MiB である。
  超えたものには 413 `too_large` を返す。
- ファイルのバイト列は、`OCHAKAI_GCS_BUCKET` があれば GCS、無ければ
  PostgreSQL に置く。どちらのデプロイでも、バンドルを丸ごと往復できる(決定
  [0156](../decisions/0156-files-live-in-postgres-without-a-bucket.md))。
  後からバケットを設定した場合、それまで DB に置いたバイト列は、引き続き
  DB から読む。
- メディアタイプはバイト列の sniff で決め、クライアントの申告は使わない。
  形式を理由に拒否すると往復が成り立たないので、どの形式も受け取る。危険な
  形式は配信のときに制限する。画像・PDF・プレーンテキスト以外は
  `Content-Disposition: attachment`・`nosniff`・`sandbox` を付けて返し、HTML
  と SVG はインラインで配信しない。

### ファイルがどの concept のものか

ファイルの帰属は本文とパスから導出する。添付という操作は無く、置くのは
`PUT`、外すのは `DELETE` である。ある concept のファイルは、次の二つである。

- その concept の本文が指す、バンドル内のファイル。
- `<id>/` 名前空間の直下(一段だけ)にある、concept でないオブジェクト。
  さらに深いディレクトリにあるものは、そのディレクトリを名前空間とする
  concept のものになる([files.md](files.md))。

本文が指す `.md` のパスに `type` の無い markdown ファイルがあれば、それも
その concept のファイルである。SPEC §6.1 では、concept でないファイルへの
リンクは有効だが、concept を指さない。`.md` のリンクが concept とファイルの
どちらを指すかは、そのパスに何があるかで決まる。本文だけでは決まらないので、
読むときに決める(決定
[0165](../decisions/0165-a-md-link-names-what-is-there.md))。

## 文書の形

### id とキー

- **concept の id はパスである**(SPEC §2)。バンドル・ルートからのフルパス
  から `.md` を除いたもので、frontmatter の `id:` は読まない。書かれていた
  `id:` は producer の拡張キーとして保存し、書かれたとおり返す。
- **必須キーは `type` だけである。** `title` は任意で、無ければ id の末尾
  セグメントが名前になる。export は title が空のときだけ省く。
- **書かれたとおりに読まなかったことは、書き込みの応答で知らせる。** 読み替えた
  ものと落としたものを、JSON の本文の `notes` と `Ochakai-Note` ヘッダーの両方に
  入れる(文書を返す応答ではヘッダーだけ)。MCP も `notes` で返し、Web UI は
  保存したときに表示する。`notes` は人とエージェントが読む文で、クライアントが
  分岐に使う語彙ではない。ファイルの書き込みでは読み替えをしない。以下で
  「note を出す」とは、これを指す。
- **文字列を期待するキーに別の型が書かれていても、できるだけ読む。** 対象は
  SPEC が型を書いていない `title`・`description`・`resource`・`status`・
  `x-ochakai-status-note`・`stale_after`・`runtime`・`computation` である。
  文字列以外のスカラーは、書かれたテキストとして読み、note を出す。
  マッピングやリストは落とし、note を出す。
- **null・空文字列・空リストは、キーが無いのと同じである**(SPEC §11.2)。
  - `tags: ["", sales]` の空の要素は、note を出さずに落とす。`sources` と
    `parameters` の空の要素、空白だけの `executor.receipt` の要素も同じで
    ある。
  - `usage_window` は、書かれた端だけを保持する。SPEC §5.1 は `from` と
    `to` のどちらも必須としないので、片端だけの窓も有効である。両端とも空
    なら、窓は無いものとする。
- **`parameters[].required` は真偽値である**(既定は `false`、SPEC §10.2)。
  文字列の `"true"`・`"false"` は書かれた意味で読み、それ以外の値は既定の
  `false` で読む。どちらの場合も note を出す。必須の引数が、知らないうちに
  任意に変わるのを防ぐためである。
- **リストの位置に値が一つあれば、要素一つのリストとして読む**(SPEC
  §11.2)。`sources` と `parameters` にマッピングが一つだけ書かれている場合も
  同じである。`tags: sales, orders` は一つのタグ `sales, orders` で、SPEC の
  規定によりカンマで分割しない。カンマを含むときは note を出す。
- **キーとして比較する文字列は NFC に正規化する。** 対象は id、リンクの
  target、ファイルのパス、取り込みのパス、検索クエリである。macOS で再 tar
  した NFD のパスが、別の concept になるのを防ぐ。本文・title・description は
  正規化しない。

### concept として書けないもの

concept として書くときにエラーになるのは、次の四つだけである。

1. SPEC §11.1 が非適合とする、パースできない frontmatter
2. ochakai が保存できない `type`、つまり NUL を含むもの。行・長さ・文字の
   制限は無い(決定
   [0167](../decisions/0167-a-type-has-no-limit-okf-does-not-set.md))
3. NUL(U+0000)
4. UTF-8 でないバイト列。Shift_JIS などの文書は、文字を置き換えて保存することは
   せず、400 `invalid` を返す。取り込みでは、その文書をスキップする

NUL を断るのは、OKF の文書が UTF-8 の Markdown であり、文書と frontmatter の
索引を置く PostgreSQL の text と jsonb が U+0000 を保存できないためである。

- 本文の生の NUL バイトも、frontmatter の YAML エスケープ `\0` による NUL も、
  400 `invalid` になる。どのキーの値でも、キー名でも、パースのときに note を
  出して落とす値でも同じである。
- エラーには、どこにあったかを書く(`` frontmatter `title` ``・`` `body` ``)。
- 取り込みでは、その文書をスキップする。
- パス・クエリパラメータ・JSON の本文・MCP の引数にある NUL も、REST・CLI・
  MCP・Web UI のどれでも 400 `invalid`(MCP ではツールのエラー)になる。
- ファイルのバイト列には NUL を含めてよい。

### Attested Computation

- `runtime` の無い Attested Computation は受け取り、attestable でないことを
  note で知らせる。SPEC §10.2・§11.2 が consumer に求めるのは、attested と
  表示しないことで、拒否は求めていない。ochakai は、REST・MCP・CLI・Web UI の
  どれでも attested という表示をしない(決定
  [0162](../decisions/0162-a-md-without-type-is-a-file.md))。
- `executor` は `resource` があれば有効である。`receipt` は要求しない。

### ochakai の独自キー

ochakai が文書に書く独自キーは、すべて `x-ochakai-` で始まる。SPEC §4.1 の
`x-<producer>-<name>` に従ったもので、OKF は `x-` で始まるキーを将来も定義
しない。

| キー | 位置 | 内容 | 読み戻すか |
|---|---|---|---|
| `x-ochakai-status-note` | トップレベル | 状態の理由 | 読み戻す |
| `x-ochakai-created-by` | トップレベル | 作成者の観測 | 読み戻さない |
| `x-ochakai-received` | トップレベル | 文書の主張 | 読み戻す |
| `x-ochakai-via` | `generated` と `verified` の各要素の中 | 誰の代わりに書いたか | 読み戻さない |
| `x-ochakai-producer` | `generated` と `verified` の各要素の中 | どのソフトウェアが書いたか | 読み戻さない |

接頭辞の無い旧名は、ochakai のキーとして読まない(決定
[0164](../decisions/0164-ochakai-prefixes-its-own-keys.md))。文書に
`status_note`・`created_by`・`received`・`rejected_*` があれば、producer の
拡張キーとして扱う。書かれた位置に保存し、書かれたとおり返すだけで、状態の
理由にも主張にもならない。

### リンク

リンクは文書から導出する(SPEC §6.4 のバンドルグラフ)。辺は二種類あり、
どちらも `linked_from` と `links_to` に出る。

- **本文の markdown リンク**(SPEC §6.1)。インラインのリンク(`<a b.md>` の
  山括弧と `"title"` を含む)と、参照形式の `[text][ref]`・`[text][]`・
  `[text]`(`[ref]: target` の定義を通して)を読む。
- **concept に解決するパス項目**(SPEC §6.2)。`resource`・
  `sources[].resource`・`computation`・`executor.resource`・
  `attester.resource`・`superseded_by` の六つで、リンクの `text` はその項目名
  になる。

target の解決は次のとおり。

- target は、バンドル絶対の `/path.md` か、そのファイルのディレクトリからの
  相対 `x.md`・`./x.md`・`../x.md` である(SPEC §6 の解決規則)。`.md` に解決
  するものだけが concept への辺になる。パス項目も同じ規則で解決する。
- `http(s)://`・コードの中・脚注 `[^1]`・空白を含む `sources[].resource`
  (スコープ記述)は辺にしない。
- 関係の型は無い。SPEC は、リンクテキストを関係名と定めていない。
- 存在しない concept へのリンクも許す。後からその concept を作れば繋がる。
- `.md` のパスにファイルがあるリンクも、concept の `links` に書かれたとおり
  残る。ファイルが消えて、そこに concept が置かれれば繋がる。そのファイルは
  concept の `files` に出る。ファイルは concept ではないので、`linked_from`
  は無い。

**target とパス項目の値は URI 参照である**(SPEC §6)。

- 解決の前に percent-decode する。`my%20concept.md` は concept `my concept` を
  指す。デコードできない `%` は書かれたとおり読む。
- ochakai が書く target(生成する `index.md`・`log.md`、move が書き換えた
  リンクとパス項目)では、空白・`#`・`?`・`%`・括弧など URI と markdown が
  予約する ASCII を percent-encode する。ASCII でない文字(日本語の id など)は
  そのまま書く。リンクテキストの `[` `]` `\` はエスケープする。

move は、本文のリンク(参照の定義を含む)とパス項目を書き換える。

- 書き換えるのは値だけで、それ以外の書き方(タイトル・山括弧・ラベル)は
  そのまま残す。
- 本文のリンクと画像は、動いた concept を指すものと、move が動かしたファイル
  (`.md` のファイルを含む)を指すものを書き換える。

`superseded_by` は、非推奨の concept から後継へのパスである(SPEC §5.4)。
専用の列は無く、文書のキーとして保存し、`fm.` で検索できる。

### 本文の文法

本文は CommonMark で(SPEC §4.2)、リンクとコードはその文法で読む。

- リンクのタイトルは、引用符か括弧で囲んだものだけを認める。`[a](b.md c)` は
  リンクではない。
- 山括弧の無い宛先は、`<` で始まらず、空白と制御文字を含まず、括弧が対に
  なっているものに限る。`[a](b(c.md "t")` も、定義の `[r]: <a.md`・
  `[r]: a(.md` もリンクではなく、ふつうの文として読む。
- 画像(`![alt]` に宛先が続くもの)は辺にせず、ファイルの参照として読む
  (SPEC §3.2 規則 3)。
- 辺にしない「コードの中」とは、コードスパンとフェンス付きコードブロックを
  指す。フェンスは三つ以上の `` ` `` か `~` である。
- フェンス付きのブロックを閉じるのは、同じ文字で、開きと同じ長さ以上で、後ろ
  に info string の無い行だけである。バッククォート四つで開いたブロックの中の
  三つの行も、三つで開いたブロックの中の `` ```js `` の行も、コードの行として
  読む。閉じなければ、本文の終わりまでがコードになる。
- インデントしたコードブロックだけは CommonMark と違い、本文として読む。
  そこにあるリンクは辺になる。リストの続きと見分けにくく、コードと誤って
  判定すると、書き手が意図した辺を失うためである。

## 保存形: 受け取ったバイト列

書き込みでは、受け取ったバイト列をそのまま保存する。保存前の正規化は、
先頭の BOM を取ること、**CRLF → LF**、**末尾の改行一つ**だけである。CLI も、渡された文書をそのまま
送る。

正準形は導出する値で、内容が変わったかどうかの判定と索引にだけ使う。書き手の
`type` の大文字・小文字は直さず、書かれていない `status` を補わない。SPEC §5.4
の既定(`stable`)は、読み手が適用する。

- **版(ETag)は、保存したバイト列の SHA-256 である。**
- `generated.at`(内部の `content_changed_at`)は、正準形が変わったときだけ
  進む。整形だけの編集では ETag が変わり、`generated.at` は変わらない。
- 裁定の記録と、ファイルの追加・削除は、concept のバイト列を変えないので
  ETag も変えない。

### 主張と観測

サーバーが所有するキーは、このインスタンスの**観測**である。対象は
`generated`・`verified`・`x-ochakai-created-by` と、OKF v0.1 の `timestamp`・
`verified_by`・`verified_at` で、以下 trust family と呼ぶ。export ではこの
位置に観測を書く。YAML は重複キーを許さないので、文書が自分について書いた値を
同じ位置に残すことはできない。

- **書き込みは、これらのキーの行だけを取り除く。** 他のキー・コメント・順序は
  変えない。
- **取り除いた値は `x-ochakai-received:` の下に主張として残し、取り込みの
  note に出す。** 主張は台帳にも `trust` の段階にも `trust=` の絞り込みにも
  反映しない。
  - 文書がすでに `x-ochakai-received` を持っていれば、それを主張として保ち、
    並んで書かれた trust family は観測として取り除く。接頭辞の無い `received`
    はこの扱いを受けない。
  - YAML としては読めても同じ形に書き戻せない値(文字にすると同じになる鍵 `0`
    と `0.0` を持つ mapping)は、書かれた文字列のまま主張に入れる。
- **行単位で取り除けない形の frontmatter に trust family があれば、書き込みを
  400 で断る。** flow mapping(`{type: …, verified: …}`)と、文書の区切りや
  改行の数え方が行と食い違うものがこれに当たる。そのまま保存して配ると、OKF
  の読み手がこのインスタンスの記録として読んでしまう。同じ形でも trust family
  が無ければ、書かれたバイト列のまま保存して配る。
- **export と文書の表現が書く `verified` は、いまの内容に対して有効な検証だけ
  である。** これにより、OKF の読み手が SPEC §5.3 で出す段階が、ochakai の
  段階と一致する。台帳の全体は `log.md` と `?history` にある(決定
  [0155](../decisions/0155-export-the-verifications-that-stand.md))。
- **自分が export した形は、主張として扱わない。** 文書の trust family がこの
  インスタンスの観測と一致すれば、自分の観測が戻ってきたものとして取り除く。
  - get → 編集 → PUT と、export → レビュー → import は、前と同じバイト列を
    保存する(`unchanged`)。
  - 比べる相手は、いまの concept と、その concept の過去のリビジョンである。
    履歴から取り出した版も、最後の編集や検証より前に取った export も、自分の
    記録として扱う。どちらの場合も trust family は捨てるだけで、段階は
    上がらない。
  - 0.33.0 より前の版で export した文書は、接頭辞の無い旧名を使っているので、
    この扱いを受けない。取り込み直す前に、新しい版で export し直す。

### 日時の書き方

`stale_after`・`sources[].last_modified`・`usage_window` の `from`/`to` には、
**RFC 3339 の datetime か `YYYY-MM-DD` の日付**を書く。日付は、その日が始まる
UTC の真夜中を指す。offset の無い datetime は受け付けない。これは SPEC §5 が
定める二つの形である。読めない `last_modified` と `usage_window` の端は、note を
出して落とす(文書のバイト列には残る)。

**返すときは、書かれたテキストのまま返す。** frontmatter は、タイムスタンプの
ノードを decode 前に文字列として保存している。

- 文書ではなくフィールドで書かれた concept も同じで、ochakai が組み立てる
  文書には、書き手が渡した書き方がそのまま入る。`2026-06-30` は日付のまま
  残る。
- テキストが無く時刻だけがある `stale_after` の列は、RFC 3339 で書く。真夜中
  でも日付には縮めない。
- ochakai が書き手として出す文書(`examples/` など)は RFC 3339 で書く。

**同じ瞬間を指す二つの書き方は、同じ内容として扱う。** 日付と、それが指す
真夜中の datetime(あるいは offset の違う同じ datetime)を、`stale_after` の
比較は区別しない。

- 書き方だけを変える書き込みは、内容を変えない(`generated` は変わらない)。
- 文書が日付で列が datetime の行も、文書と列が食い違った行としては扱わない。
  draft の昇格で、その文書を組み立て直すことはない。

**読めない `stale_after` は、期限切れとして扱う**(SPEC §5.5)。どちらの形でも
ない値(`next quarter` など)を落とすと、期限の無い concept に見えてしまう
(決定 [0161](../decisions/0161-an-unreadable-stale-after-reads-as-malformed.md))。

- 取り込みと書き込みは、note を出して受け取る。文書のバイト列には、書き手の
  テキストが残る。
- 列には、現在期限切れの値として保存する。`sort=stale_after` のフィードに入り、
  どの日付よりも先に並び、キューの件数にも数える。
- 読み出した `stale_after` は `malformed` という語になり、Web UI は「日時として
  読めない」と表示する。
- 直すには、文書の値を書き換える。

## `index.md` と `log.md` は生成する

`index.md`(SPEC §8)と `log.md`(SPEC §9)は、OKF が形を定めた表現である。
保存せず、その住所を読んだときに生成する。予約名の住所を、「そこにある
オブジェクト」以外として読む表現(`application/gzip`・`?history`)は 409 に
なる。

### `index.md`

- 節は「サブディレクトリ」「概念」「ファイル」である。frontmatter があるのは
  ルートだけで、ochakai が書く `okf_version` の後に、バンドルのメタデータ(下)
  を書かれたとおりに続ける。住所で読む `index.md` も tar の中の `index.md` も、
  ディレクトリの説明を含めて同じ内容である。
- **ルートの `index.md` の frontmatter は、バンドルのメタデータである**
  (SPEC §8.1: `title`・`description`・`license`・拡張キー)。SPEC は、
  `index.md` を生成し直す producer に、これを保つよう求めている。
  - ルートの `index.md` への PUT(と取り込み)は、`okf_version` を除いた
    frontmatter を、コメントとクォートごと行のまま保存する。行単位で扱えない
    形(flow の mapping など)だけは、キーと値を保って書き直す。
  - frontmatter が無い、または `okf_version` だけのルートの `index.md` を PUT
    すると、保存済みのメタデータを消す。
  - 閉じていない・YAML でない・mapping でない・同じキーを二度書いた
    frontmatter は 400 になる。
  - 書けるのは、バンドル全体に書ける人だけである。
  - ルートより下の `index.md` の frontmatter は読まない(SPEC §8 はそこに
    frontmatter を置かない)。
  - subtree の tar にもメタデータを入れる。一部にも、全体のライセンスが
    適用される。どの部分かは見出しに書く。
- **`index.md` の本文から読むのは、サブディレクトリの説明だけである。** OKF で
  ディレクトリの説明を書ける場所は、親の `index.md` の一行しか無い(決定
  [0154](../decisions/0154-a-directory-says-what-it-is-for.md))。
  - `index.md` への PUT(と、それを送る取り込み)は、各サブディレクトリの行の
    説明を保存し、生成する `index.md` と一覧の JSON に載せる。
  - 行に説明が無いか、説明が「N concepts」だけなら、保存済みの説明を消す。
    載っていないサブディレクトリの説明は変えない。
  - 一覧そのものと concept の行は読まない。一覧は中身から生成し、concept の
    説明は concept の文書から取る。
  - `## Files` 見出しの下の行は、サブディレクトリの行として読まない。
    ディレクトリ名にも `.` を使えるので、リンク先だけではファイルとディレクトリ
    を区別できない。
  - ochakai が説明の無いディレクトリに書く「N concepts」は、説明として
    読まない。
  - 書けるのは、そのディレクトリに書ける人である。ディレクトリを move すれば、
    説明も一緒に動く。

### `log.md`

- 新しい順に日付でまとめ、一行に一リビジョンを書く。リンクは、その `log.md`
  のディレクトリからの相対である。
- **削除に付けた理由は `log.md` に出す**(`**Reject**` の行と一言)。OKF の信号は
  単調なので、否定をどのキーに書いても、別のインスタンスに移したときに観測が
  主張として扱われてしまう。
- **`log.md` は読み戻さない。** 他のインスタンスの履歴を自分の台帳に入れる
  ことになるからである。取り込みで捨てるときは note を出す。

## 取り込みと往復

`ochakai import` は、既存の書き込み API を一件ずつ呼ぶ。サーバーに一括取り込み
の API は無い。

- tar に入れた構造が、そのままバンドルの構造になる。アーカイブの外側の
  ディレクトリを自動で外すことはしない。
- **取り込みは足すだけで、何も消さない。** バンドルに無い concept はそのまま
  残るので、一部だけの export を取り込んでも、ほかは失われない。
- **subtree の export には、全体のバックアップではないことを書く。** ルートの
  `index.md` の見出しと一文に書き、ファイル名を `ochakai-okf-<subtree>.tar.gz` に
  する。ASCII でない名前は percent-encode し、元の名前を `filename*` に添える。
  パスはバンドルのルートからのままで、frontmatter に範囲を表すキーは足さない。
- **400 になった文書はスキップとして報告し、処理を続ける。** その文書が指して
  いたファイルは書く(帰属は導出なので、文書の拒否はファイルに影響しない)。
  認証・ネットワーク・5xx のエラーでは中断する。
- `--dry-run` はサーバーの `dry_run` を使う。同じ検証・同じ読み取り・同じ規則を
  通し、書き込みだけをしない。`Ochakai-Plan: created | updated | unchanged` と
  本文の `plan` で結果を返す。常に 200 で、ETag は無い。DELETE では 400 になり、
  read-only では「書けない」と返す。
- `--strict` は、note かスキップがあると失敗する。CI のチェックに使える。
- `type` の無い `.md` は、そのパスのままファイルとして書き、`warn:` の行を出す
  (SPEC §3.2「validator は警告すべき」)。この警告は note ではなく、`--strict`
  でも失敗しない。書かれたとおりに読んでいて、SPEC も適合に影響しないとして
  いる。

### provenance はインスタンスのものである

provenance は、このインスタンスが観測した記録である。バンドルで運べるのは
知識で、台帳は移らない。

- **同じインスタンスへの往復では、provenance は変わらない。** 更新は
  `created_by` を引き継ぎ、台帳を変更しない。
- **別のインスタンスへ移すと、取り込んだ人が作成者になる**(移行・共有・新しい
  concept)。記録されるのは、レビューを経てその知識を入れた人である。移行専用
  のサービスアカウントで取り込めば、移行で入ったことが記録から分かる。
- **Git はレビューの経路として使う。** export した木を Git に置き、merge 後に
  import する運用を勧める([git-review](../guides/git-review.md))。
  **merge は検証にならない。** 取り込みは `trust` の段階を変えない。検証は
  `POST /api/v1/review/{id}` で行う。
- provenance を読み戻すオプション(`--preserve-provenance` の類)は無い。認可の
  無いデプロイでは、誰でも任意の provenance を付けられることになる。

## frontmatter の検索(`fm.`)

frontmatter には索引があり、`fm.<key>=<value>` で検索できる。使えるのは完全
一致と包含だけである。

- **列のあるキー**(`type`・`status`・`tags`・`sources`・`stale_after`)を
  `fm.` で指定すると 400 になり、エラーに使うべきフィルタを書く。同じキーでも
  意味が変わってしまうためである。たとえば `status=stable` は status を書かな
  かった文書にも一致し、`fm.status=stable` は一致しない。
- **OKF が定義しないキー**(producer の拡張キー、ochakai の `x-ochakai-*`、`id` を
  含む)は検索できない。400 になり、検索できるキーの一覧を返す。空の結果を返すと、
  打ち間違いなのか該当が無いのかを区別できないためである。保存と往復には影響
  しない。
- 検索できるキーは、`domain.EnvelopeKeys` と、OKF が定義し列の無いキー
  (`domain.OKFAttrKeys`: `superseded_by`)から導出する。OKF が増やしたキーを
  どちらかの一覧に足せば、マイグレーション無しで検索できる。
- **値は、同じ文字列が frontmatter に書かれたときと同じように読む。** 索引には
  文書の YAML が読んだ値が入っている。
  - 真偽値や数として読まれる書き方(`True`・`FALSE`・`+5`・`0x1F`・`.5`・
    `007` など)は、その値としても文字列としても照合する。`fm.flag=True` は
    `flag: True` にも `flag: "True"` にも一致し、`fm.n=5` は `n: +5` にも一致
    する。
  - null・日付・それ以外の文字列は、文字列としてだけ照合する。
- YAML が無限大・非数として読む値(`.inf`・`-.Inf`・`.NaN`)は、JSON の索引に
  数として入れられない。日付と同じように、書かれたとおりの文字列として索引
  する。文書のバイト列はそのまま保存し、書き込みは断らない。
- `fm.` は REST と CLI で使える。MCP と Web UI には無い。

## 退けた案と戻す条件

- **Git や GCS を保存の本体にすること、型付き JSON の書き込み API、部分更新、
  ファイルの中身の解釈。** 書き込みは、文書のバイト列を送る方法だけにする。文書が
  指す計算の実行、外部リソースの取得、典拠の採点もしない。
- **provenance の読み戻しと、署名を付けた持ち運び。** 主張を、索引・`trust` の
  段階・API の正式な項目にもしない。インスタンスの間で検証できる形で運ぶ必要が
  実際に出たら、署名を検討する。
- **サーバー側の一括取り込みと `ochakai sync`。** 一件ずつの書き込みで足り、権限と
  検証の処理も一つで済む。
- **subtree を根にした export。** id が変わり、外へのリンクが切れる。
- **`[[wikilink]]` と、型のある関係。** OKF のリンクは markdown のリンクで、関係の
  意味は周りの文に書く。型が本当に要る使い方が出たら、SPEC §4.1 の拡張キーで
  足す。
- **`fm.` の演算子(範囲・否定・論理式)、キーごとの named フィルタ、`fm.` の廃止。**
  `fm.resource=` は「この表を説明する concept はどれか」を引く唯一の方法なので、
  残す。
- **`dry_run` をヘッダーにすること、判定をクライアントで作り直すこと。** ヘッダーが
  途中で落ちると、本当に書き込んでしまう。クライアントの判定は、サーバーの答えと
  ずれる。
- **export に `id:` を書くこと、他人の文書の日付を正規化すること。** 前者は住所と
  重複し、後者は書いた人の書き方を変えてしまう。
- **`superseded_by` をたどって、検索や一覧の結果を後継に差し替えること**(SPEC §5.4
  の SHOULD)。後継は文書に書いてあり、`fm.` で検索できる。
- **第二の形式(Apache Ossie など)の読み書き。** 再検討する条件は
  [positioning](../positioning.md) にある。

## 関連

決定 [0162](../decisions/0162-a-md-without-type-is-a-file.md)・
[0165](../decisions/0165-a-md-link-names-what-is-there.md)。
