# 実装の品質ゲート

守るべき条件は、規約として書くだけにせず、壊れたら落ちる検査にする。型や
抽象は増やさず、Go で使える既存の道具を使う。CI と手元は同じ
`scripts/check` を実行するので、検査の内容は同じになる。

## 実行する検査

```sh
scripts/check          # 全部。`scripts/check core` が CI のテストのジョブ
scripts/check --db     # 使い捨ての PostgreSQL で store のテストも
```

gofmt・`go vet`・`go fix -diff`・`go test -race`・静的ビルド・Web UI の
`node --test`・golangci-lint・zizmor(GitHub Actions)・govulncheck。
ブラウザで画面をひととおり操作する検査(`internal/webui/jstest/smoke.mjs`)
だけは、データベースとサーバーと Chrome が要るので、CI の `webui` ジョブで
実行する。

## 静的解析

`.golangci.yml` には、**問題の無いツリーで指摘が 0 件になる**検査だけを
入れる。指摘が出たら、必ず新しいコードに原因があると分かるようにする。
いつもノイズを出す検査は、有名でも入れない(`nolint` が増えるだけになる)。

中心は `exhaustive`(直和型の網羅。`default` を書いた `switch` は網羅した
ものとみなす)で、ほかに `errorlint`・`staticcheck`・`bodyclose`・
`nilerr`・`unconvert` / `unparam` を使う。

## 契約と性質

- **契約テスト**: `internal/restapi` のテストでやり取りする要求と応答を、
  [api/openapi.yaml](../../api/openapi.yaml) に照合する。コード生成器は
  使わず、手書きのハンドラと契約が合っていることをこのテストで確かめる。
  凍結の指紋も検査する([rest-stability.md](rest-stability.md))。
- **性質テスト**: Go 標準の fuzz で、信頼できない入力を読む OKF のパーサ、
  id とリンクの導出、export → import の往復で内容が変わらないことを試す。

## 文書の数と名前の検査

文書に書いた数や名前は、次の検査で実物と比べる。

- **表面の数**: [surface.md](../surface.md) の九つの節と上限を、ビルドから
  数え直す(`surface_test.go`・`TestCeilings`)。
- **設定の名前**: 読む環境変数の一覧を、ソースの `os.Getenv` と比べる。
- **CLI の参照**: `docs/cli.md` はコマンドの `-h` から生成し、ずれたら落ちる。
- **マニュアルのリンク**が切れていないことと、存在しないコマンドが書かれて
  いないこと。
- **廃止した綴り**が、書き直せる文書に残っていないこと。
- **決定ログの形**(番号・題・日付・領域)と長さ(`DECISION-LINES`)。
- **画面の日本語**の規則(`copy.test.js`)。
- **権限**: リフレクションですべての書き込みメソッドを範囲の外の id で
  呼び、拒まれることを確かめる。新しい書き込みメソッドで権限の検査を書き
  忘れても、ここで見つかる。

## 採らないもの

- 検証済みの型を全面に使う設計(Go では、メソッドとゼロ値の扱いで新しい
  問題が出る)。
- NilAway、形式手法(この規模では割に合わない)。
- 第三者のクライアント生成器を CI で実行すること。こちらが何も変えていない
  日に、外の版の都合で落ちる。生成できるかどうかは、契約を決めるときに
  確かめる。
- 文章の量に上限を置くこと(名前の数には置く)。

## 関連

手順は [CONTRIBUTING.md](../../CONTRIBUTING.md)。
