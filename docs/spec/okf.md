# OKF 互換・バンドル・保存形・往復と provenance

ochakai が何を保存し、どう受け取り、どう返すか。**形式は Open Knowledge
Format で、その横に第二の形式を発明しない**(P3)。資産は丸ごと出て、
丸ごと戻る(P2)。

## どの OKF か

ochakai が合わせているのは **OKF v0.3** で、留めているのは**コミット**
`open-knowledge-format@527e81a` である。正典は
[compatibility.md](../compatibility.md)。版だけでなくコミットを留めるのは、
同期が diff を取る起点だからである。export はルートの `index.md` で
`okf_version: "0.3"` を名乗る。

## バンドルとオブジェクト

ochakai が持つのは**一つのバンドル — パスからオブジェクトへの写像**である。
一デプロイ = 一バンドルで、名前空間はディレクトリである。オブジェクトは
二種類しかない。

| | 何か | 置き場所 |
|---|---|---|
| **concept** | `type` を持つ frontmatter のある `.md` | 文書のバイト列(DB) |
| **ファイル** | それ以外のすべて(`type` の無い `.md` を含む) | バケットがあれば GCS、無ければ DB |

- **バンドルに入ったものは出てくる。** これが中心の不変条件である。取り込みが
  理由を添えて飛ばすのは、バンドルパスとして不正なもの、空のファイル、上限を
  超えるファイル、導出面の `log.md`、書き込み経路が concept として拒んだ文書
  だけである。`.` で始まる名前を含むパス(`.git`、`.DS_Store`、`._*`)は
  知識ではないので、報告せずに飛ばす。
- **`type` の無い `.md` はファイルで、その `.md` の住所に置く**(SPEC §3.2
  規則 2)。frontmatter が無いか、`type` が無い・空(null・空文字列・空リスト)
  の `.md` は concept ではなく、適合にも影響しない — README.md・AGENTS.md・
  SKILL.md がバンドルにそのまま居られる。PUT はそれをファイルとして保存し、
  GET・export は同じパスで同じバイト列を返す。一覧では「ファイル」に載り、
  検索の concept にはならない(決定
  [0162](../decisions/0162-a-md-without-type-is-a-file.md))。
- **一つの `.md` の住所に居るのは concept かそういうファイルのどちらか一つで、
  互いを黙って置き換えない。** concept(削除済みで purge していない墓石を
  含む)の住所への `type` の無い PUT も、そういうファイルの住所への concept の
  PUT も 409 で、dry run も同じ答えを返す。`type` を書き忘れた編集で concept が
  ファイルに化けないためである。DELETE と `?history` は、そこに居る方に
  ついて答える。ファイルなので `If-Match` と `note` は取らない。
- **frontmatter がパースできない `.md`**(閉じていない、YAML でない、
  mapping でない)は concept にもファイルにもならず 400 である — SPEC §11.1 が
  非適合とするのはこれだけで、export が非適合のバンドルを出さないためである。
  取り込みでは `.markdown` に改名して置き、note を出す。NUL を含む `type`
  (ochakai が持てない唯一の type)の `.md` も同じに扱う。
- 上限は、concept の文書もファイルも一つ 5 MiB で、JSON の本文は 4 MiB で
  ある。REST は超えたものを 413 `too_large` で断る。ファイルのバイト列は
  `OCHAKAI_GCS_BUCKET` があれば GCS、無ければ PostgreSQL に置く — どの
  デプロイもバンドルを丸ごと往復できる(決定
  [0156](../decisions/0156-files-live-in-postgres-without-a-bucket.md))。
  後からバケットを名指したデプロイは、それまで DB に置いたバイト列を
  そこから読み続ける。
- メディアタイプはバイト列の sniff で決め、クライアントの申告を信じない。
  **拒否はしない**(拒否するとバンドルが往復しない)。危険な形式は配信側で
  扱う — 画像・PDF・プレーンテキスト以外は `Content-Disposition:
  attachment`・`nosniff`・`sandbox` を付けて返し、HTML と SVG はインラインで
  配信しない。**受けるが描画しない。**
- 「このファイルはどの concept のものか」は**本文からの導出**である — その
  concept の本文が指すバンドル内のファイルと、`<id>/` 名前空間の直下(一段
  だけ — 更に深いディレクトリのものは、そのディレクトリを名前空間とする
  concept のもの、[files.md](files.md))にある concept でないオブジェクト。
  添付という操作は無く、置くのは `PUT`、外すのは
  `DELETE` である。**本文が指す `.md` のパスに `type` の無い markdown ファイルが
  あれば、それもその concept のファイルである**(SPEC §6.1: concept でない
  ファイルへのリンクは有効で、concept を指さない)。`.md` のリンクが concept と
  ファイルのどちらを指すかはパスに何が居るかで決まり、本文だけでは決まらない
  ので、読むときに決める(決定 [0165](../decisions/0165-a-md-link-names-what-is-there.md))。

## 文書の形

- **concept の id はパスである**(SPEC §2)。`.md` を除いたバンドル・ルート
  からのフルパスで、frontmatter の `id:` は読まない — 届いた `id:` は
  producer の拡張キーとして保たれ、書かれたとおり返る。
- **必須キーは `type` だけ。** `title` は任意で、無ければ id の末尾
  セグメントが名前になる。export は title が空のときだけ省く。
- **書かれたとおりに読まなかったことは、その場で言う。** concept への書き込みの
  応答は、読み替えと落としたものを JSON の本文の `notes` と `Ochakai-Note`
  ヘッダーの両方で運ぶ(文書の表現で返す応答はヘッダーだけ)。MCP も `notes`
  で返し、Web UI は保存のときに出す。`notes` は人とエージェントが読む散文で、
  クライアントが分岐する語彙ではない。ファイルの書き込みには読み替えが無い。
- **型の書かれていないキー**(`title`・`description`・`resource`・`status`・
  `x-ochakai-status-note`・`stale_after`・`runtime`・`computation`)が文字列以外の
  スカラーなら、書かれたテキストとして読み、note を出す。スカラーの位置に
  マッピングやリストが来たら落とし、note を出す。**concept として書くときの
  ハードエラーは、SPEC §11.1 が非適合とするパースできない frontmatter と、
  ochakai が持てない `type`(NUL を含むもの — 行・長さ・文字の制限は無い、
  決定 [0167](../decisions/0167-a-type-has-no-limit-okf-does-not-set.md))と、
  NUL(U+0000)と、UTF-8 でないバイト列だけ**である。
  UTF-8 でない文書(Shift_JIS など)は、文字を置き換えて保存せず 400
  `invalid` で返す。取り込みではスキップになる。
  NUL はテキストではない — OKF の文書は UTF-8 の Markdown で、ochakai が
  文書と frontmatter の索引を置く PostgreSQL の text と jsonb は U+0000 を
  持てない。本文の生の NUL バイトも、frontmatter の YAML エスケープ `\0` が
  綴る NUL も(どのキーの値でも、キー名でも、パースが note を出して落とす値
  でも)、400 `invalid` で、どこにあったか(`` frontmatter `title` ``・`` `body` ``)
  を名指す。取り込みではその文書のスキップになる。同じ理由で、パス・クエリ
  パラメータ・JSON の本文・MCP の引数の NUL も、どの面でも 400 `invalid`
  (MCP ではツールのエラー)である。ファイルのバイト列はテキストではないので、
  NUL を含んでよい。
- `runtime` の無い Attested Computation は受け取り、attestable でないことを
  note で言う。SPEC §10.2・§11.2 が consumer に求めるのは「attested と見せない」
  ことで、拒否ではない。ochakai はどの面でも何かを attested と表示しない
  (決定 [0162](../decisions/0162-a-md-without-type-is-a-file.md))。
- Attested Computation の `executor` は `resource` があれば有効である。
  `receipt` は要求しない。
- **ochakai が文書に書く独自キーは、すべて `x-ochakai-` で始まる**(SPEC
  §4.1 の `x-<producer>-<name>`。OKF は `x-` で始まるキーを将来も定義しない)。
  トップレベルの `x-ochakai-status-note`(状態の理由)・
  `x-ochakai-created-by`(作成者の観測)・`x-ochakai-received`(文書の主張)
  と、`generated` と `verified` の各要素の中の `x-ochakai-via`(誰の代わりか)・
  `x-ochakai-producer`(どのソフトウェアか)である。読み戻すのは
  `x-ochakai-status-note` と `x-ochakai-received` だけである。
- **接頭辞の無い旧名は ochakai のキーとして読まない**(決定
  [0164](../decisions/0164-ochakai-prefixes-its-own-keys.md))。
  文書に `status_note`・`created_by`・`received`・`rejected_*` があれば、
  それは producer の拡張キーで、書かれた位置に保たれ、書かれたとおり返る —
  状態の理由にも主張にもならない。
- **リンクは文書から導出する**(SPEC §6.4 のバンドルグラフ)。辺は二種類
  ある。一つは本文の markdown リンクで、インラインのリンク
  (`<a b.md>` の山括弧と `"title"` を含む)と参照形式の `[text][ref]`・
  `[text][]`・`[text]`(`[ref]: target` の定義を通して)を読む(SPEC
  §6.1)。もう一つは concept に解決する**パス項目**で、リンクの `text` は
  その項目名(`resource`・`sources[].resource`・`computation`・
  `executor.resource`・`attester.resource`・`superseded_by`)である。
  どちらも `linked_from` と `links_to` に出る。target はバンドル絶対
  `/path.md` か、そのファイルのディレクトリからの相対 `x.md`・`./x.md`・
  `../x.md`(SPEC §6 の解決規則)で、`.md` に解決するものだけが concept
  への辺である。`http(s)://`・コードの中・脚注 `[^1]`・空白を含む
  `sources[].resource`(スコープ記述)は辺にしない。関係の型は持たない
  (SPEC がリンクテキストを関係名と定めていない)。存在しない concept への
  リンクは許し、後で作られれば繋がる。`.md` のパスにファイルが居るリンクも
  同じで、concept の `links` には書かれたとおり残り(ファイルが消えてそこに
  concept が置かれれば繋がる)、そのファイルは concept の `files` に出る。
  ファイルは concept ではないので、`linked_from` を持たない。
- **本文は CommonMark で(SPEC §4.2)、リンクとコードはその文法で読む。**
  タイトルは引用符か括弧で囲んだものだけで、`[a](b.md c)` はリンクでない。
  山括弧の無い宛先は `<` で始まらず、空白と制御文字を含まず、括弧は対に
  なっている — `[a](b(c.md "t")` も、定義の `[r]: <a.md`・`[r]: a(.md` も
  リンクではなく文である。画像(`![alt]` に宛先が続くもの)は辺にせず、ファイルの参照として
  読む(SPEC §3.2 規則 3)。辺にしない「コードの中」は、コードスパンと
  フェンス付きコードブロックである。フェンスは三つ以上の `` ` `` か `~` で、
  ブロックを閉じるのは同じ文字で開きと同じ長さ以上の、後ろに info string の
  無い行だけである — バッククォート四つで開いたブロックの中の三つの行も、
  三つで開いたブロックの中の `` ```js `` の行もコードの行で、閉じなければ
  本文の終わりまでがコードである。インデントしたコードブロックだけは CommonMark と違えて本文として
  読み、そこのリンクは辺になる。リストの続きと見分け損ねると書き手が
  意図した辺を黙って失い、それは例を一つ数えるより悪いからである。
- **target とパス項目の値は URI 参照である**(SPEC §6)。解決の前に
  percent-decode する — `my%20concept.md` は concept `my concept` を指す。
  デコードできない `%` は書かれたとおり読む。ochakai が書く target
  (生成する `index.md`・`log.md`、move が書き換えたリンクとパス項目)は
  空白・`#`・`?`・`%`・括弧など URI と markdown が予約する ASCII を
  percent-encode し、ASCII でない文字(日本語の id など)はそのまま書く。
  リンクテキストの `[` `]` `\` はエスケープする。
- **パス項目**(`resource`・`sources[].resource`・`computation`・
  `executor.resource`・`attester.resource`・`superseded_by` — SPEC §6.2)も
  同じ規則で解決する。move はこれらを本文のリンク(参照の定義を含む)と
  同じく書き換え、書き換えた値以外の綴り(タイトル・山括弧・ラベル)は
  そのまま残す。本文のリンクと画像は、動いた concept を指すものも、move が
  運んだファイル(`.md` のファイルを含む)を指すものも書き換える。`superseded_by`(SPEC §5.4、非推奨の concept から後継への
  パス)は列を持たず、文書のキーとして保ち、`fm.` で引ける。
- **null・空文字列・空リストは、キーが無いのと同じである**(SPEC §11.2)。
  `tags: ["", sales]` の空の要素は、note を出さずに落とす。`sources` と
  `parameters` の空の要素、空白だけの `executor.receipt` の要素も同じで
  ある。`usage_window` は書かれた端だけを持つ — SPEC §5.1 は `from` と `to`
  のどちらも必須としないので、片端だけの窓もその端の窓で、両端とも空なら
  窓は無い。
- **`parameters[].required` は真偽値である**(既定は `false`、SPEC §10.2)。
  文字列の `"true"`・`"false"` は書かれた意味で読み、それ以外の値は既定の
  `false` で読む — どちらも note を出す。必須の引数が黙って任意になると、
  契約が知らぬ間に緩むからである。
- **リストの位置に値が一つなら、要素一つのリストである**(SPEC §11.2)。
  `sources` と `parameters` にマッピングが一つだけ書かれていれば、要素
  一つのリストとして読む。
  `tags: sales, orders` は一つのタグ `sales, orders` で、カンマで割らない —
  SPEC がそう禁じている。カンマを含むときは note を出す。
- **鍵として比較される文字列は NFC に正規化する** — id、リンクの target、
  ファイルのパス、取り込みのパス、検索クエリ。macOS で再 tar した NFD の
  パスが別の concept として二重化しないためである。本文・title・description
  は正規化しない。

## 保存形: 受け取ったバイト列

**書き込みで保存するのは受け取ったバイト列そのもの**である。正準形は
保存形ではなく導出値で、内容が変わったかの判定と索引にだけ使う。書き手の
`type` の大小を直さず、書き手が書かなかった `status` を書かない — SPEC §5.4 の
既定(`stable`)を適用するのは読み手である。保存前の正規化は **BOM を
落とすこと**、**CRLF → LF**、**末尾の改行一つ**だけである。

- **版(ETag)は保存したバイト列の SHA-256**、`generated.at`(内部の
  `content_changed_at`)を進めるかは**正準形の一致**で判定する。整形だけの
  編集は ETag を動かし、`generated.at` は動かさない。
- 裁定とファイルの追加・削除は concept のバイト列を動かさないので ETag も
  動かさない。
- CLI は渡された文書をそのまま送る。

### 主張と観測

サーバーが所有するキー(`generated`・`verified`・`x-ochakai-created-by`、
および OKF v0.1 の `timestamp`・`verified_by`・`verified_at`)は、この
インスタンスの**観測**である。文書が自分について書いた値は同じ名前の位置に
置いておけない(export で観測を書き戻すのに、YAML は重複キーを許さない)。

- 書き込みはそれらの行を**外科的に取り除き**、他のキー・コメント・順序は
  動かさない。
- **取り除くことは捨てることではない。** 文書が書いた trust family は
  `x-ochakai-received:` の下に**主張**として残し、取り込みの note に出す。
  主張は台帳にも trust tier にも `trust=` にも入らない。文書がすでに
  `x-ochakai-received` を持っていれば、それを主張として保ち、横の trust family
  は観測として取り除く。接頭辞の無い `received` はこの扱いを受けない。
  YAML が読めても同じ形に書き戻せない値(文字にすると同じになる鍵 `0` と
  `0.0` を持つ mapping)は、書かれた文字列のまま主張に入る。
- **行で取り除けない形の frontmatter に trust family があれば、書き込みを
  断る**(400)。flow mapping(`{type: …, verified: …}`)、文書の区切りや
  改行の数え方が行と食い違うものがそれで、そのまま保存して配ると、OKF の
  読み手はそれをこのインスタンスの記録として読む。trust family の無い
  同じ形は、書かれたバイト列のまま保存して配る。
- export(と文書の表現)が書く `verified` は、**いまの内容に対して立って
  いる検証だけ**である。OKF の読み手が SPEC §5.3 で出す段が、ochakai の段と
  一致するように。台帳の全体は `log.md` と `?history` が持つ(決定
  [0155](../decisions/0155-export-the-verifications-that-stand.md))。
- **自分の export 形は主張ではない。** 添えられた trust family がこの
  インスタンスの観測と一致すれば戻ってきた自分の観測として取り除く。だから
  get → 編集 → PUT と export → レビュー → import は前と同じバイト列を保存
  する(`unchanged`)。比べる相手は、いまの concept と**その concept の
  過去のリビジョン**である。履歴から取り出した版も、最後の編集や検証より
  前に取った export も、自分の記録として戻る。どちらでも trust family は
  捨てられるだけで、段は上がらない。接頭辞の無い旧名を持つ export
  (0.33.0 より前の版のもの)はこの扱いを受けないので、取り込み直す前に
  export し直す。

### 瞬間の綴り

`stale_after`・`sources[].last_modified`・`usage_window` の `from`/`to` は、
**RFC 3339 の datetime か `YYYY-MM-DD` の日付**を取る。日付はそれが開く
UTC の真夜中である。offset の無い datetime は取らない。これは SPEC §5 が
定める二つの形そのものである。読めない `last_modified` と `usage_window` の端は、
note を出して落とす(文書のバイト列には残る)。

**出口では、ochakai は綴りを選ばない。** 手元にテキストがあればそのテキストを
返す(frontmatter はタイムスタンプのノードを decode 前に文字列として保つ)。
文書ではなくフィールドで書かれた concept も同じで、ochakai が組み立てる
文書には書き手が渡した綴りがそのまま入る — `2026-06-30` は日付のまま
残る。瞬間でしか持っていない `stale_after` の列だけは RFC 3339 で綴り、
真夜中を日付に畳まない。ochakai が書き手として出す文書(`examples/` など)は
RFC 3339 で書く。

**同じ瞬間の二つの綴りは同じ内容である。** 日付と、それが開く真夜中の
datetime(あるいは offset の違う同じ datetime)を、`stale_after` の比較は
区別しない。綴りだけを書き換える書き込みは内容を変えず(`generated` は
動かない)、文書が日付で列が datetime の行も、文書と列が食い違った行
としては扱わない — draft の昇格がその文書を組み立て直すことはない。

**読めない `stale_after` は新鮮ではない**(SPEC §5.5)。どちらの形でも
ない値(`next quarter` など)を落とすと期限の無い concept として読まれる
ので、落とさない。取り込みと書き込みは note を出して受け取り、文書の
バイト列には書き手のテキストが残る。列はそれを**いま期限切れ**として持つ —
`sort=stale_after` のフィードに入り、どの日付よりも先に並び、キューの
件数にも数える。読み出しの `stale_after` は誰も書いていない日付ではなく
語 `malformed` で、Web UI はそれを「日時として読めない」と示す。直すのは
文書の値である(決定
[0161](../decisions/0161-an-unreadable-stale-after-reads-as-malformed.md))。

## 予約ファイルは導出面である

`index.md`(SPEC §8)と `log.md`(SPEC §9)は、ochakai が既に持っている
情報の OKF が定めた表現で、住所を読むと生成される。

- `index.md` の節は「サブディレクトリ」「概念」「ファイル」。frontmatter を
  持つのはルートだけで、ochakai が書く `okf_version` の後に、バンドルの
  メタデータ(下)を書かれたとおりに続ける。アドレスで読む `index.md` も
  tar の中の `index.md` も同じものを運ぶ — ディレクトリの説明も含めて。
- **ルートの `index.md` の frontmatter は、バンドルが自分について言うこと
  である**(SPEC §8.1: `title`・`description`・`license`・拡張キー)。SPEC は
  `index.md` を生成し直す producer にそれを保つことを要求する。ルートの
  `index.md` への PUT(と取り込み)は、`okf_version` を除いた frontmatter を
  行のまま — コメントとクォートごと — 保つ。行で扱えない形(flow の
  mapping など)だけは、キーと値を保って書き直す。frontmatter が無い、
  または `okf_version` だけのルートの `index.md` は、保ったものを消す — その
  文書が書き手の言うことの全部だからである。閉じていない・YAML でない・
  mapping でない・同じキーを二度書いた frontmatter は 400 である。書けるのは
  バンドル全体に書ける人で、ルートより下の `index.md` の frontmatter は
  読まない(SPEC §8 はそこに frontmatter を置かない)。subtree の tar も
  メタデータを運ぶ — 一部のライセンスは全体のライセンスで、どの一部かは
  見出しが言う。
- `log.md` は新しい順に日付でまとめ、一行一リビジョン。リンクはその
  `log.md` のディレクトリからの相対である。**却下の理由はここで運ぶ**
  (`**Reject**` の行と一言)— OKF の信号は単調で、否定をどのキーに
  乗せても観測が主張として旅することになるからである。
- **`index.md` から読むのは、サブディレクトリの説明だけである。** OKF で
  ディレクトリが何のためにあるかを書ける場所は、親の `index.md` の一行しか
  無い。`index.md` への PUT(と、それを送る取り込み)は、各サブディレクトリ
  の行の説明を保ち、生成する `index.md` と一覧の JSON に載せる。一覧そのもの
  と concept の行は読まない — 一覧は中身から生成し、concept の説明は concept
  が持つ。`## Files` 見出しの下の行はファイルの行として読まない(名前に `.`
  を含められるので、リンク先だけではディレクトリと区別できない)。ochakai
  が説明の無いディレクトリに書く「N concepts」は説明として読まない。書ける
  のはそのディレクトリに書ける人で、ディレクトリを move すれば説明もついて
  いく(決定
  [0154](../decisions/0154-a-directory-says-what-it-is-for.md))。
- **`log.md` は読み戻さない。** 他所の履歴を自分の台帳に入れることは、
  provenance を読み戻すのと同じ誤りである。取り込みで消えるときは note を
  出す。
- 予約名の住所を「そこにあるオブジェクト」以外として読む表現
  (`application/gzip`・`?history`)は 409 である。

## 取り込みと往復

`ochakai import` は、既存の書き込みを一件ずつ叩いて合成する(サーバーに
一括取り込みの口は無い)。

- tar に入れた形がそのまま構造である。アーカイブを自動で剥がさない。
- **取り込みは足すだけで、消さない。** バンドルに無い concept はそのまま残る
  ので、一部だけの export を取り込んでも他は失われない。
- **subtree の export は、全体のバックアップでないことを自分で言う。** ルートの
  `index.md` の見出しと一文、ファイル名 `ochakai-okf-<subtree>.tar.gz` がそれ
  で、ASCII でない名前は percent-encode し、元の綴りを `filename*` に添える。
  パスはバンドルのルートからのままで、frontmatter に範囲のキーは足さない。
- **一文書の 400 はその文書のスキップ**として報告して続け、その文書が指して
  いたファイルは書く(帰属は導出なので、拒否を伝染させない)。認証・
  ネットワーク・5xx は中断する。
- `--dry-run` はサーバーの `dry_run` に聞く — 同じ検証・同じ読み・同じ規則を
  通して書かず、`Ochakai-Plan: created | updated | unchanged` と本文の
  `plan` で答える(常に 200、ETag 無し、DELETE では 400、read-only では
  「書けない」)。`--strict` は note とスキップで落ちるので、CI の関門に
  なる。
- `type` の無い `.md` は、そのパスのままファイルとして書き、`warn:` の行を
  出す(SPEC §3.2「validator は警告すべき」)。これは note ではなく、
  `--strict` は落ちない — 書かれたとおりに読んでおり、SPEC が適合に影響しない
  と言うからである。

### provenance はインスタンスのものである

**provenance は、このインスタンスが観測した記録であって、可搬な属性では
ない。** バンドルが運ぶのは知識で、台帳は出ない。

- **同じインスタンスへの往復では provenance は一つも動かない。** 更新は
  `created_by` を引き継ぎ、台帳に触れない。
- 別のインスタンスへ移すとき(移行・共有・新しい concept)は、**取り込んだ
  者が作成者になる**。それは「レビューの関門を通したのは誰か」という正確な
  記録である。移行専用のサービスアカウントで取り込めば、そう読める。
- **Git はレビュー経路である。** export した木を Git に置き、merge 後に
  import する運用を推奨する([git-review](../guides/git-review.md))。
  **merge は verify ではない** — 取り込みは trust tier を動かさず、検証は
  `POST /api/v1/review/{id}` から下る。
- provenance を読み戻すオプション(`--preserve-provenance` の類)は持たない。
  認可の無いデプロイでは誰でも任意の provenance を名乗れることになる。

## 問いの語彙

frontmatter は索引され、`fm.<key>=<value>` で引ける(完全一致と包含だけ)。

- **列を持つキー**(`type`・`status`・`tags`・`sources`・`stale_after`)を
  `fm.` で名指すと 400 で、使うべきフィルタを名指す。同じキーが綴りによって
  別の問いになる(`status=stable` は書かなかった文書にも当たり、
  `fm.status=stable` は当たらない)からである。
- **OKF が定義しないキー**(producer の拡張キー、ochakai 自身の `x-ochakai-*`、
  `id` を含む)は引けず、400 で引けるキーの一覧を返す — 空の結果では、
  打ち間違いと「該当なし」を区別できないからである。保存と往復には触れない。
- 引ける集合は `domain.EnvelopeKeys` と、OKF が定義し列を持たないキー
  (`domain.OKFAttrKeys`: `superseded_by`)から導出する — OKF がキーを足し、
  どちらかの一覧が覚えた日に、マイグレーション無しで引ける。
- **値は、同じ綴りが frontmatter に書かれたときと同じに読む。** 索引は
  文書の YAML が読んだ値を持つので、真偽値や数として読まれる綴り
  (`True`・`FALSE`・`+5`・`0x1F`・`.5`・`007` など)は、その値としても
  文字列としても照らす(`fm.flag=True` は `flag: True` にも
  `flag: "True"` にも当たり、`fm.n=5` は `n: +5` にも当たる)。null・
  日付・それ以外の文字列は文字列としてだけ照らす。
- YAML が無限大・非数として読む値(`.inf`・`-.Inf`・`.NaN`)は JSON の
  索引に数として置けないので、書かれた綴りの文字列として索引する
  (日付と同じ)。文書のバイト列はそのまま保存し、書き込みは断らない。
- `fm.` は REST と CLI にあり、MCP と Web UI には載せない。

## 退けた案と戻す条件

- **Git や GCS を保存の本体にする、型付き JSON の書き込み面、部分更新、
  ファイルの中身の解釈。** 書き込みは文書のバイト列一つに揃える。文書が
  指す計算の実行、外部リソースの取得、典拠の採点もしない。
- **provenance の読み戻し・署名付きの持ち運び。** 主張を索引・trust tier・
  ワイヤの一級市民にもしない。インスタンスの間で検証できる形で運ぶ必要が
  実際に出たら、署名を考え直す。
- **サーバー側の一括取り込みと `ochakai sync`。** 一件ずつの書き込みの合成で
  足り、権限と検証の経路が一つで済む。
- **subtree を根にして export する。** id が変わり、外へのリンクが切れる。
- **`[[wikilink]]` と、型のある関係。** OKF のリンクは markdown のリンクで、
  関係の意味は周りの文が運ぶ。型が本当に要る利用が出たら、SPEC §4.1 の
  拡張キーで足す。
- **`fm.` の演算子(範囲・否定・論理式)、キーごとの named フィルタ、`fm.` の
  廃止。** `fm.resource=` は「この表を説明する concept はどれか」を引く唯一の
  綴りなので残す。
- **`dry_run` をヘッダーにする、判定をクライアントで再実装する。** 途中で
  落ちたヘッダーは本当の書き込みになり、再実装はサーバーの答えとずれる。
- **export に `id:` を書く、他人の文書の日付を正規化する。** 前者は住所の横に
  第二の綴りを置き、後者は書き手の綴りを奪う。
- **`superseded_by` をたどって、検索や一覧の結果を後継に差し替える**(SPEC
  §5.4 の SHOULD)。後継は文書が言い、`fm.` で引ける。
- **第二の形式(Apache Ossie など)の読み書き。** 戻す条件は
  [positioning](../positioning.md) にある。

## 関連

決定 [0162](../decisions/0162-a-md-without-type-is-a-file.md)・
[0165](../decisions/0165-a-md-link-names-what-is-there.md)。
