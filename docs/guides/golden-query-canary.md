# golden query をカナリアとして実行する

検証済みの golden query も、時間がたつと動かなくなったり、結果が合わなくなったり
する。warehouse のカラム名、テーブルの分割のしかた、データの形が変わるからで
ある。ochakai はこの変化を検出しない。

このガイドでは、検証済みのクエリを定期的に実行し(**評価カナリア**)、結果を
ochakai に書き戻す方法を説明する。OpenAI の社内データエージェントが、自社の
golden query に対して続けているやり方である。text-to-SQL の評価で使う
execution-accuracy 指標も、同じ手法を使う。

**golden query は `Attested Computation` 型の concept として保存する。**
OKF SPEC §10 が定義している型で、ochakai 独自の型は無い(設計ドキュメント
[0071](../spec/vocabulary.md#型は自由な文字列で推奨は-9-つ))。中身は次の
とおり。

| 場所 | 内容 |
|---|---|
| `runtime` | どの warehouse で動かすか |
| 本文の `# Computation` のフェンス | SQL |
| `question`(producer key) | その SQL が答える質問 |

古いベースにある `Golden Query` 型の concept も、free type としてそのまま使える。
その場合は、下の `--type` フィルタの値をその綴りに置き換える。

**ochakai は SQL を実行しない。** カナリアは、自分の CI ジョブやスケジュール
実行のエージェントで動かす。warehouse の認証情報もそちらに置く。ochakai は、
実行するクエリを渡し、結果を記録する。

## 手順

### 1. 検証から時間が経ったものを選ぶ

```sh
ochakai list verified_at --type 'Attested Computation' --trust human-reviewed --limit 100 --json \
  | jq -r '.hits[] | [.id, .verified_at, (.title // (.id | split("/") | last))] | @tsv'
```

検証時刻の古い順に並び、未検証の concept は最後に来る。まずは、90 日間再検証
されていない検証済みクエリを実行の対象にするとよい。

取り込んだばかりのベースでは、まだ誰も検証していないので、結果は空になる。
import では検証済みにならないので、`ochakai verify` で検証する。

`title` は省略でき(OKF SPEC §4.1)、書いていない concept ではキーごと無い。
上の `//` は、そのとき id の末尾を表示名にする指定である。

一覧に concept の本文は入らない。実行するものだけを `ochakai get <id>` で
取得すると、question、`runtime`、`# Computation` フェンスを含むドキュメントが
出る。

同じ一覧は、ほかの方法でも取れる。

- REST:
  `GET /api/v1/search?type=Attested%20Computation&trust=human-reviewed&sort=verified_at&limit=100`
- MCP: `list_concepts` に `sort: "verified_at"` を渡す。`search_concepts` は
  検索専用なので使えない(設計ドキュメント
  [0096](../spec/faces.md#同じ機能はどの面でも同じ意味を持つ))
- CI で OKF export を取り出す: `ochakai export`、または
  `Accept: application/gzip` を付けた `GET /api/v1/bundle/`

### 2. 自分の認証情報で実行する

各 concept の `# Computation` フェンスの SQL を、warehouse で実行する(BigQuery
なら `bq query`)。どの warehouse かは `runtime` で分かる。SQL の置き場所は
フェンスだけで、frontmatter のキーには無い(SPEC §10.2)。

### 3. 結果を判定する

| 結果 | 判定 |
|---|---|
| 実行エラー(テーブルやカラムが無くなっている) | **失敗**。スキーマ変更でクエリが壊れた |
| 行数やヘッドライン集計が閾値を超えて動いた | **警告**。データが変わったか、定義がずれた |
| 正常 | 再検証として記録する(→ 4) |

### 4. 結果を書き戻す

**実行して結果まで合った場合**は、再検証を記録する。
`ochakai verify queries/<id>` を実行するか、REST で
`POST /api/v1/review/queries/<id>` に `{"ruling":"verified"}` を送る。

- concept の検証の記録に、呼び出し元と現在時刻が追記される。何回検証されたかも
  分かる。concept は `sort=verified_at` フィードの末尾に移る。
- `update` では代わりにならない。内容が変わらない update は何も書かないので、
  確かめたという記録が残らない(設計ドキュメント 0141 §2)。
- MCP には検証するツールが無い(設計ドキュメント 0145 §5.1)。
- CI で動かすカナリアの検証は、CI 自身の identity で記録され、
  machine-confirmed になる([FAQ](../faq.md#エージェントは検証できるか))。
- アクセスポリシーのあるデプロイでは、カナリアの identity に `may_verify` を
  付与する。`may_write` だけでは、検証が 403 になる。

**失敗または警告の場合**は、次のどちらかで人に知らせる。

- 影響を受けた concept について、draft の `Insight`(`kind: caveat`)を作る
- 理由を書いた `x-ochakai-status-note` を付けて、`status: deprecated` を提案する

人が provenance を見て判断し、concept が誤りだと分かったら
`ochakai delete <id> --note "…"` で、理由を付けて削除する。理由は履歴に残り、その id には
あとからまた書ける(設計ドキュメント 0135 §3)。検証や削除は、Web UI、CLI、REST
から行う。

エージェントがカナリアを動かしている場合、検証済み concept の上書きと status の
変更は、どちらも MCP では拒否される(設計ドキュメント 0145 §6)。エージェントは、
下の `report_outcome failed` で報告するか、別の id で draft を作る。

**どちらの場合も、結果を報告する。**

- CLI: `ochakai report queries/<id> worked` /
  `ochakai report queries/<id> failed --note "何が起きたか"`
- REST: `POST /api/v1/usage/queries/<id>`
- MCP: `report_outcome`

worked と failed の合計は `/usage` に出る。`--note` の内容もそこに出て、
`ochakai usage <id>` の `report` 行か、Web UI の詳細ページの「利用」タブで、
新しい順に最大 10 件まで読める。人が読んで直すところが分かるように、何を実行して
何が合わなかったかを一文で書く。スタックトレースは貼らない(設計ドキュメント
[0141](../spec/loop.md))。報告は 180 日で
消え、それより古い note は残らない。

**`sort=failed` の失敗の報告のフィード**には、間違いだと報告された回数が多い順に
concept が並ぶ。`sort=verified_at` と合わせて使うと、失敗の多い検証済み concept を
先に再検証できる(設計ドキュメント 0141 §2.1)。

- CLI: `ochakai list failed --trust human-reviewed`
- REST: `GET /api/v1/search?sort=failed`
- MCP: `list_concepts` に `sort: "failed"` を渡す

## CI のスニペット(GitHub Actions + BigQuery)

```yaml
name: golden-query-canary
on:
  schedule:
    - cron: "0 21 * * 0" # 月曜 06:00 JST(日曜 21:00 UTC)
env:
  OCHAKAI_URL: ${{ vars.OCHAKAI_URL }}
jobs:
  canary:
    runs-on: ubuntu-latest
    permissions:
      id-token: write # Workload Identity Federation(鍵レス)
    steps:
      - uses: google-github-actions/auth@v3
        with:
          workload_identity_provider: ${{ vars.WIF_PROVIDER }}
          service_account: ${{ vars.CANARY_SA }}
      - name: run canaries
        run: |
          set -o pipefail
          TOKEN=$(gcloud auth print-identity-token --audiences="$OCHAKAI_URL")
          curl -sSf -H "Authorization: Bearer $TOKEN" \
            "$OCHAKAI_URL/api/v1/search?type=Attested%20Computation&trust=human-reviewed&sort=verified_at&limit=1000" \
          | jq -r '.hits[].id' | while read -r id; do
              doc=$(curl -sSf -H "Authorization: Bearer $TOKEN" \
                -H 'Accept: text/markdown' "$OCHAKAI_URL/api/v1/bundle/$id.md")
              sql=$(printf '%s' "$doc" | sed -n '/^```sql$/,/^```$/p' | sed '1d;$d')
              if ! bq query --nouse_legacy_sql --dry_run "$sql" >/dev/null 2>&1; then
                echo "::error::computation $id no longer compiles against the warehouse"
                curl -sSf -X POST -H "Authorization: Bearer $TOKEN" \
                  -H 'Content-Type: application/json' \
                  -d '{"outcome":"failed","note":"canary: dry-run failed"}' \
                  "$OCHAKAI_URL/api/v1/usage/$id" >/dev/null
              fi
            done
```

この例は、失敗だけを書き戻す。`--dry_run` で分かるのはクエリがまだコンパイル
できることだけなので、通っても `verify` は呼ばない。クエリを実行して結果まで
比べるカナリアなら、一致したときにステップ 4 の `POST /api/v1/review/{id}` を
足す。

一覧か本文を取得できないときは、`set -o pipefail` と `curl` の `-f` がジョブを
失敗させる。この 2 つを外すと、URL や権限の設定を間違えて 1 件も確かめていなくても
成功で終わり、本文を取得できなかった concept は壊れたと報告される。

verify しなければ `sort=verified_at` の並びは変わらず、`limit` が小さいと毎回
同じ先頭だけを見ることになる。そのため、この例は 1 ページの上限の 1000 件を
取っている。それより多ければ、`cursor` で続きを取る。

`--dry_run` は無料で、スキーマ変更による破損(ステップ 3 の「失敗」)を見つけ
られる。結果のずれまで見るには、クエリを実行して前回の結果と比べる。行数と
いくつかのヘッドライン集計を artifact として保存し、diff を取るのが簡単である。

## 補助的なシグナル: usage テレメトリ

`ochakai usage queries/<id>`(REST: `GET /api/v1/usage/queries/<id>`)で、その
クエリが検索で返された回数、fetch された回数、worked と failed の報告数、最後に
使われた日時が分かる。MCP には無い(設計ドキュメント
[0145](../spec/faces.md))。

- **長いあいだ誰も使っていない検証済み concept**: カナリアの優先度を下げるか、
  deprecated にすることを検討する。
- **failure が多い検証済み concept**: 先に再検証する。
