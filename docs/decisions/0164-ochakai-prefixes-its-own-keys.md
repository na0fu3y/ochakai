# 0164: ochakai の独自キーは `x-ochakai-` で始め、旧名は読まない

Date: 2026-11-29
領域: [OKF 互換・バンドル・保存形・往復と provenance](../spec/okf.md)

## 背景

ochakai は OKF が定義しないキーを、接頭辞なしで文書に書いていた —
`created_by`・`status_note`・`received`、`generated` と `verified` の中の
`via`・`producer`。OKF v0.3 の §4.1 は、producer が OKF のマッピングの中も
含めてどこにでもキーを足してよいとし、**将来の OKF は `x-` で始まるキーを
定義しない**、producer は自分のキーを `x-<producer>-<name>` と名付ける
べきだ(SHOULD)と定めた。接頭辞の無い名前は、将来の版がいつ意味を
与えてもおかしくなく、別の producer の同名キーとも区別がつかない。

## 決定

- 独自キーを `x-ochakai-created-by`・`x-ochakai-status-note`・
  `x-ochakai-received`・`x-ochakai-via`・`x-ochakai-producer` に改める。
  kebab-case で揃える。JSON の欄名(`status_note`・`created_by` など)は
  OKF の外なので変えない。
- **旧名は ochakai のキーとして読まない。** 届いた文書の `status_note` は
  状態の理由にならず、`received` は主張の置き場とみなされず、`created_by`・
  `rejected_*` はサーバー所有として抜き取られない。どれも producer の
  拡張キーとして書かれた位置に保たれる。OKF のキー(`generated`・
  `verified`・v0.1 の綴り)はサーバー所有のままで、主張として
  `x-ochakai-received` へ移る。
- インスタンス自身の保存形とリビジョンは migration 0060 で新しい名前に
  書き換える。保存された `status_note` は書き手を区別できないが、これまで
  状態の理由として読み戻していたので ochakai のものとして改名する。

## 退けた案

- **旧名も読み続ける(互換の読み取り)。** 接頭辞を付けた意味が消える。
  旧名を使う別の producer のキーを ochakai が奪い続け、OKF が将来
  `status_note` を定義すれば衝突する。読み取りの分岐は外す日が来ない。
- **接頭辞なしのまま据え置く。** SHOULD を破り続ける。いまはまだ書き手が
  少なく、改名の費用が最も安い。
- **snake_case(`x-ochakai-status_note`)。** OKF の例は `x-acme-owner` で、
  一つの名前に二つの区切りを混ぜる理由が無い。

## 戻す条件

OKF がこれらの意味を持つキーを自分で定義したとき — そのときは OKF の
キーへ移る。
