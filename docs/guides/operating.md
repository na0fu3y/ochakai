# デプロイの運用

デプロイした後の運用を扱う: バックアップとリストア、モニタリング、
キャパシティ、サプライチェーン、ハードニング、アクセス権、チーム向け
web UI、公開デモ、アップグレード。デプロイの手順と Google Cloud 側の
トラブルシューティングは、Cloud Run デプロイガイドの
[§1–§5](../../deploy/cloudrun/README.md)にある。

<a id="backup-and-restore"></a>

## バックアップとリストア

バックアップは二種類あり、復旧できるものが違う。どちらも、もう一方の
代わりにはならない。

| | Cloud SQL バックアップ | `ochakai export` |
|---|---|---|
| ナレッジ | yes | yes |
| provenance(誰が書き、誰が検証し、いつか) | yes | **no**(文書には書かれるが、取り込みでは読み戻さない) |
| リビジョン履歴 | yes | **no** |
| 利用回数と結果報告 | yes | **no** |
| 添付ファイルのバイト列 | バケットが無ければ yes(PostgreSQL にある)、あれば no(GCS にある) | yes、ファイルとして |
| ochakai なしで読めるか | no | yes: markdown と YAML |
| リストア先 | 同じデータベース | 任意のインスタンス、任意のバージョン、任意の OKF consumer |

Cloud SQL バックアップは、デプロイをそのときの状態に戻すために使う。
OKF の export は、ochakai の外へ持ち出せるコピーを残すために使う。

### Cloud SQL バックアップ

デプロイガイドの example インスタンスは、費用を月 ~$10 に収めるため
`--no-backup` で作る。バックアップは既定で無効なので、必要なら
[ハードニング](#hardening)のコマンドで有効にする。

リストアは Cloud SQL の手順で行い、戻るのはデータベースだけである。
`OCHAKAI_GCS_BUCKET` を設定していないデプロイでは、ファイルのバイト列も
データベースの中にあるので一緒に戻る。

**`OCHAKAI_GCS_BUCKET` を設定しているデプロイでは、ファイルのバイト列は
バックアップに含まれない。** バイト列は content-addressed なオブジェクト
として GCS にある。データベースをリストアすると、ファイルのメタデータは
バックアップ時点に戻るが、バケットの中身はいまのままになる。これが困る
なら、バケットの object versioning か retention policy を有効にする。

### エクスポートする

```sh
ochakai export ./knowledge          # ディレクトリへ
ochakai export - > okf.tar.gz       # あるいはストリームへ
ochakai export --no-files -   # concept だけ。ファイルのバイト列は入れない
ochakai export --prefix teams/growth -   # 一つのディレクトリだけ(バックアップではない)
```

**`--prefix` を付けた export は、ベース全体のバックアップにはならない。**
一つのディレクトリを持ち出すためのもので、そのディレクトリを読める人なら
誰でも取れる(設計ドキュメント
[0134](../spec/okf.md#取り込みと往復))。一部である
ことは、根の `index.md` の見出しと本文の一文、それに
`ochakai-okf-teams-growth.tar.gz` のようなファイル名で分かる。ベース全体を
バックアップするときは `--prefix` を付けない。アクセスポリシーを置いた
デプロイでは、これを取れるのは管理者だけである。

バンドルは OKF v0.3 のディレクトリで、次のものが入る。

- concept ごとに、YAML frontmatter 付きの markdown ファイルが一つ
- 添付ファイル(その concept の隣に置かれる)
- ディレクトリごとに、`index.md` と `log.md` が一つずつ

たとえば 10 個の concept を持つデモベースを export すると、concept が
10 個、10 ディレクトリ分の index と log で、合わせて 30 ファイルになる。

export は人が読め、diff を取れ、Git に commit できるので、定期実行にも
向く。インスタンス間の移行にも使う。ochakai を使っていないプロジェクトへ
ナレッジを移す方法は、これだけである。

### バンドルからのリストア

```sh
ochakai import ./knowledge
```

リストアには CLI か、同じ処理を実装したクライアントが要る。import は、
クライアントが普通のエンドポイントを繰り返し呼ぶ処理で、サーバー側に
一括 import は無い(設計ドキュメント 0145 §5.2)。災害復旧の runbook を、
Web コンソールだけで済む前提で書かないこと。

バンドルからのリストアでは、次のものが戻らない。10 個の concept を持つ
ベースを export し、空のインスタンスへ import して確かめた結果である。

- **タイムスタンプ**: リストアした concept の `created_at` と
  `updated_at` は、import した時刻になる。
- **リビジョン履歴**: 2 回のリビジョンがあった concept は、1 回になって
  戻る。
- **provenance**: 作成者も検証者も、import した identity として記録される。
  export した frontmatter を `generated.by: human:tanaka@…` と
  `verified.by: human:sato@…` に書き換えて import しても、本文の変更は
  保存され、行為者はどちらも import した identity になった。文書に書いて
  ある名前は、provenance として採用しない(設計ドキュメント 0009)。
- **検証**: import した concept は status を保ったまま `unverified` になり、
  concept ごとの note でそう報告される。文書にある検証の記録は、書き出した
  インスタンスのものなので、台帳にも trust tier にも入らない。
  `x-ochakai-received:` の下に、元のインスタンスの主張として保存される
  (設計ドキュメント 0075 §3.1)。リストアの後に検証し直すこと。
- **利用回数と結果報告**: まったく引き継がれない。

戻るのは、本文、type、status、envelope のフィールドと、元のインスタンスが
何を主張していたかの記録である。

誰がいつ確かめたかは、バンドルを開けば読める。export した .md の
frontmatter に、書き出した側の `generated` / `verified` /
`x-ochakai-created-by` が残っている。記録として保管するのは export した
ファイル一式で足りる。Git に置くかどうかは、それとは別に決めてよい
([Git をレビュー経路にする](git-review.md))。

import は、**すべての concept に作成者として表示されても構わない identity**
で実行する。provenance も戻したいなら、データベースのバックアップも取って
おく。export だけでは、元の状態には戻らない。

## モニタリング

### `/health` で分かること

`GET /health` は無条件に `ok` を返す
([cmd/ochakai/main.go](../../cmd/ochakai/main.go))。データベースには
接続しないので、データベースが落ちていても `ok` のままである。uptime
チェックに使うと、プロセスが応答しているかどうかだけが分かる。

データベースまで確かめたいときは、store を読むリクエストを使う。たとえば
`GET /api/v1/search?sort=verified_at&limit=1` は、データベースが応答した
ときにだけ成功する。シェルからは `ochakai whoami` で同じことを確かめられ、
サーバーから見た自分の identity も表示される。

パスが `/healthz` でないのは、`run.app` の URL では Google のフロント
エンドが `/healthz` を横取りし、自前の 404 を返すからである。

### リクエストログ

`/api/v1` と `/mcp` へのリクエストは、応答が終わった時点で `request` と
いうログが一行ずつ出る。

```
"request" method=GET route="GET /api/v1/search" status=200 duration_ms=34 bytes=1820 actor=process
"request" method=PUT route="PUT /api/v1/bundle/{path...}" status=409 duration_ms=7 bytes=96 actor=human code=already_exists
```

- **`route`** は、パスそのものではなく、一致したルートのパターンである。
  バンドルのパスは concept の id で、利用者のナレッジの一部なので、ログには
  書かない。どの操作が呼ばれたかは分かり、どの concept に対してかは
  分からない。
- **`actor`** は種類(`human` / `process`)だけを出す。誰が書いたかは
  concept の provenance に記録される(設計ドキュメント
  [0065](../spec/identity.md#記録される名前))。
- **`code`** は失敗したときだけ付く。たとえば 409 を返す条件はいくつかあり、
  ステータスだけでは見分けられない(設計ドキュメント
  [0083](../spec/rest-stability.md#契約の書き方の規則))。

ログの出力先は stderr だけで、外部には送らない。Cloud Run では、その
プロジェクトの Cloud Logging に入る。stdout は `ochakai mcp-stdio` の通信と
クライアントコマンドの出力に使う。

`/metrics` は無いので(設計ドキュメント
[0145](../spec/faces.md))、
指標はログから作る。作っておくとよいのは次の三つである。

| 指標 | クエリの骨子 |
|---|---|
| レイテンシ | `jsonPayload.message="request"` の `duration_ms` の分布。`route` で分けると、検索と export のどちらが遅いかが分かる |
| エラー率 | 同じ行の `status>=500`。`4xx` は呼び出し元の問題なので、率を見るなら `code` で分ける |
| 劣化 | `query embedding failed` の件数(下の表)。この間、検索は字句検索だけになっている |

### ログ

ログはすべて `slog` の JSON で、Cloud Logging がそのまま読める。レベルは
`severity`、本文は `message` に入る(slog の既定の `level` と `msg` は
使わない)ので、`severity>=WARNING` で絞り込める。

アラートや保存クエリに使えるメッセージを次の表に挙げる。ほとんどは、機能が
落ちたまま動き続けていることを知らせる warning である。例外は四つで、
export の失敗は `Error`、最後の行の三つ(検証・理由を付けた削除・破棄)はエラーではない
監査ログである。レベルで絞り込むときは、この四つに注意する。

| メッセージ | 意味 |
|---|---|
| `usage flush failed` | usage イベントを一回分まとめて失った。usage の記録はもともと best-effort である(0141 §3)。*続けて*出るなら、データベースの調子が悪い |
| `usage recording failed` | メモリ上のバッファが満杯(20,000 イベント)になり、イベントを捨てた |
| `search miss recording failed` | 同じバッファが満杯で(0141 §4)、一致しなかった検索を記録できなかった。ナレッジには影響しない。`ochakai stats` の数が実際より少なくなる |
| `query embedding failed; falling back to lexical-only` | 検索のときに Vertex AI が応答しなかった。結果は字句検索だけで順位を付けて返る |
| `document embedding failed; concept remains findable by the lexical half of search` / `storing embedding failed` | concept は書き込まれたが、ベクトル索引に入っていない。`ochakai reembed` で直る |
| `attachment embedding failed; attachment remains findable by name` / `storing attachment embedding failed` | 同じことがファイルで起きた。API では 0064 でファイルと呼ぶようになったが、ログの文言は *attachment* のままである |
| `backlink lookup failed` | ある concept の backlink がレスポンスから欠けている |
| `export truncated after the response began` | export が途中で失敗した。**クライアントが受け取ったファイルは、完全なバックアップではない。** クライアント側では気づかないことがある |
| `knowledge verified` / `knowledge rejected` / `knowledge purged` | エラーではない。誰が検証したか、理由を付けて削除したか、破棄したかの監査ログである |

動いているインスタンスで何が有効かは、起動時のログを見ると早い。

```
"ochakai listening" addr=:8080 version=… insecure_dev=false endpoints=[/mcp /api/v1 /health]
"semantic search enabled" model=gemini-embedding-2 dim=768 project=… location=global discovered=true
"file bytes in PostgreSQL (no OCHAKAI_GCS_BUCKET)"
```

`discovered=true` は、model、location、project のどれも設定に書かれておらず、
ochakai が決めたことを示す。project はメタデータサーバーから取り、model と
location はベースが作られた時点の既定になる。`OCHAKAI_EMBEDDINGS` に
モデルの resource name を書くと `discovered=false` になる。semantic search
は Google Cloud では既定で有効である(設計ドキュメント
[0147](../spec/search.md#どこでどのモデルで埋め込むか))。

`location=` は、concept の本文と検索クエリを送っている Vertex AI の場所で、
監査で聞かれることがある。設定に書いていないデプロイでは、ベースがいつ
作られたかで決まる(同 §1.2)。

| ベース | model | location |
|---|---|---|
| v0.29.0 までに作られた(アップグレードしてきた) | `gemini-embedding-001` | 動いているリージョン(例 `asia-northeast1`) |
| それより後のリリースで新しく作った | `gemini-embedding-2` | `global` |

既存のデプロイは、アップグレードしても、保存済みのベクトルもテキストの
送り先も変わらない。新しく作るベースでは、画像と PDF の中身まで検索できる。
ただし、**埋め込みのために送るテキストが自リージョンの外(`global`)に出る**。

- リージョンを固定したいときは、`OCHAKAI_EMBEDDINGS` に
  `…/locations/<region>/publishers/google/models/gemini-embedding-001` を
  書く。
- 既存のベースを新しい既定へ移したいときは、
  `…/locations/global/publishers/google/models/gemini-embedding-2` を書いて
  `ochakai reembed` を実行する。終わるまで検索は字句検索だけになる。

semantic search が無効なときは、`semantic search enabled` の代わりに次の
どれかが出る。

| 行 | 意味 |
|---|---|
| `semantic search off: Vertex AI did not answer for this deployment; …` | 起動時の確認で Vertex AI が応答しなかった。原因は二つあり、`location=` を見て切り分ける。ロールが無いなら、`roles/aiplatform.user` を付与して再起動する。**その場所にモデルが無い**なら、別のリージョンを指定する(古いベースの `gemini-embedding-001` は、使えないリージョンが一部にある)。その場合、テキストは指定したリージョンへ送られる |
| `semantic search off: this base embeds in the region it runs in, and that region could not be read …` | このリリースより前に作られたベースで、project は読めたが region が読めなかった。誰も選んでいないリージョンへは送らないので、字句検索だけで動いている。resource name でリージョンを指定すると有効になる |
| `Vertex AI is not answering; starting anyway, …` | モデルを指定したデプロイで、起動時の確認が時間切れか 5xx などの一時的な失敗になった。障害が終われば、再起動しなくても埋め込みに戻る。その間に書いた concept にはベクトルが無いので、あとで `ochakai reembed` を実行する |
| `semantic search is off: this database cannot hold vectors` | pgvector が無い。このロールでは作成できないことがあるので、admin ユーザーで extension を作成する(デプロイガイド §3) |
| `semantic search off by configuration (OCHAKAI_EMBEDDINGS=off); using lexical search only` | 設定どおりに無効になっている。対処は要らない |
| `semantic search disabled; using lexical search only` | モデルが指定されておらず、project も見つからなかった。Google Cloud の外で動いている |

**手元の PC 以外で `insecure_dev=true` が出ていたら、すぐに止めて直す。**
すべての呼び出し元が `human:anonymous` になり、何も認証されていない。

### アラートを設定するもの

実害の大きい順に並べる。

1. **Cloud Run の 5xx 率**。デプロイが壊れると、まずここに出る。
2. **`export truncated`**。途中で切れたファイルが、バックアップとして
   残ってしまう。
3. **Cloud SQL のディスク使用量**。example インスタンスは
   `--no-storage-auto-increase` 付きの 10 GB なので、いっぱいになると
   自動では増えずに止まる。
4. **`usage flush failed` が続くこと**。データベースの不調を示す。

### レビュー待ちを確認する

`ochakai stats` で、レビュー待ちの件数が分かる(設計ドキュメント
[0141](../spec/loop.md))。レビュー待ちが
たまっても、誰も見ていなければ気づけないので、定期的に確認する。次の四つの
キューには、中身を一覧表示するコマンドも付く。

```console
$ ochakai stats
…
drafts	12	ochakai list usage --status draft
failed	1	ochakai list failed
stale_after	0	ochakai list stale_after
edited	2	ochakai list verified_at --trust unverified
…
```

キューの名前は、一覧表示に使う `sort` の名前と同じである(同 §5.2)。
`drafts` と `edited` だけは対応する `sort` が無く、`sort` と絞り込みを組み
合わせる。

`edited` は、検証した**あとに**編集・移動された concept の件数である。検証は
そのときの内容に対するものなので、これらは unverified に戻っている(同
§2.4)。内容を確かめて検証し直すと空になる。付いているコマンドで一覧すると、
検証されたことの無い concept も、第一列(検証時刻)が空の行として後ろに
並ぶ。

定期実行には `--exit-code` を付ける。どれかのキューに残っていれば 2、すべて
空なら 0 で終わる。エラーのときは 1 なので、サーバーに接続できない場合と
区別できる。`--prefix teams/growth` を付けると、そのディレクトリのキュー
だけを数える。

次は週に一度確かめる GitHub Actions の例である。レビュー待ちがあるとジョブが
失敗するので、ビルドの失敗を通知しているチャンネルにそのまま出る。

```yaml
name: ochakai-review-queue
on:
  schedule:
    - cron: "0 0 * * 1" # 月曜、09:00 JST
env:
  OCHAKAI_URL: ${{ vars.OCHAKAI_URL }}
jobs:
  queues:
    runs-on: ubuntu-latest
    permissions:
      id-token: write # Workload Identity Federation(鍵レス)
    steps:
      - uses: google-github-actions/auth@v3
        with:
          workload_identity_provider: ${{ vars.WIF_PROVIDER }}
          service_account: ${{ vars.REVIEWER_SA }}
      - run: |
          TOKEN=$(gcloud auth print-identity-token --audiences="$OCHAKAI_URL")
          waiting=$(curl -sf -H "Authorization: Bearer $TOKEN" \
            "$OCHAKAI_URL/api/v1/stats" | jq '.queues | add')
          echo "review queue: $waiting waiting"
          [ "$waiting" -eq 0 ] || { echo "::error::$waiting waiting for review"; exit 1; }
```

ochakai 自身には、メール、チャット、webhook で通知する機能は無い(設計
ドキュメント 0141 §6)。

キューの件数の履歴も保存しない。数えるのはいまの状態だけである(同 §5.3)。
推移を見たいときは、上のジョブで `ochakai stats` の出力を日付付きで保存し、
diff を取る。

`ochakai stats` では、ベースのどれだけが検証済みか、期間中にどれだけ
レビューしたか、何を検索して見つからなかったかも分かる(同 §5)。一行に
一つの数字なので、同じ cron から `>>` で日付付きのファイルに追記すれば、
これも履歴になる。

```console
$ ochakai stats --days 7
concepts	128
draft	31
stable	92
…
misses	11
gap	5	解約率の定義
gap	3	arr by segment
```

`gap` の行は、見つからなかった検索を回数の多い順に並べたもので、次に何を
書くかの参考になる。検索を記録しないデプロイでは、`misses 0` ではなく
`misses -` と出る。記録するかどうかは `OCHAKAI_RECORD_MISSES` で決まり、
公開デプロイでは記録しない。

<a id="conversations"></a>

### 離れた人のエージェントとの会話を消す

エージェントとの会話は、質問した本人が消すまで残り、ほかの人は管理者でも
読めない。組織を離れた人の分は、データベースから、中身を読まずに消す。

```sql
-- 何件あるかだけを確かめる
SELECT count(*) FROM agent_turn
 WHERE actor_kind = 'human' AND actor_name = 'tanaka@example.co.jp';

DELETE FROM agent_turn
 WHERE actor_kind = 'human' AND actor_name = 'tanaka@example.co.jp';
```

元には戻せない。その人が書いたナレッジ、検証、結果報告は残る。バックアップに
入っている分は、バックアップの保持期間が過ぎるまで残る。

<a id="capacity"></a>

## キャパシティ

### 分かっていること

- **検索**: 日本語の二文字の語も、ラテン文字の語も索引で引く。以前の版は
  日本語の語を全件のスキャンで探しており、5000 件の concept で約 16 ms
  かかった(ラテン文字の語は 0.2 ms)。いまの索引での時間は、この規模では
  測っていない。
- **ファイル**: 1 ファイル 5 MiB まで(サーバーが強制する)。件数に上限は
  無い。
- **usage バッファ**: メモリ上に 20,000 イベントまでためて、5 秒ごとに
  flush する。上限を超えたイベントは捨てる(設計ドキュメント 0141 §3)。
- **生の usage イベント**: 180 日後に削除する。concept ごとの合計は残る。
- **シャットダウン**: SIGTERM の後、処理中のリクエストを 5 秒まで待ち、
  最後の usage flush をする。Cloud Run が SIGKILL を送るまでは 10 秒ある。

### `--max-instances` を上げる

インスタンスは複数にしてよい。デプロイガイドの `--max-instances=1` は費用を
抑えるための設定で、サーバーはインスタンスが一つであることを前提にして
いない。インスタンスどうしで共有するのはデータベースだけである。usage
バッファはインスタンスごとにあり、もともと best-effort である。

上げるときは、**データベースの接続数**を確かめる。各インスタンスが自分の
接続プールを開き、`pgxpool` の既定は 4 接続と CPU 数の大きいほうなので、
*N* インスタンスではおよそ *4N* 接続になる。`db-f1-micro` は shared-core
で、接続数の上限が小さい。`SHOW max_connections` で上限を確かめる。
インスタンスごとの接続を減らすには、`OCHAKAI_DATABASE_URL` に
`pool_max_conns` を設定する。

### 測っていないこと

次のことは測っていない。

- 扱える concept 数の上限
- スループット
- 並行アクセス時のレイテンシ分布
- `db-f1-micro` では足りなくなる目安

これらが問題になる規模で動かしているなら、実際の数字を
[Discussions](https://github.com/na0fu3y/ochakai/discussions) で知らせて
ほしい。

<a id="supply-chain"></a>

## サプライチェーン

イメージは、GitHub Actions が SBOM と SLSA provenance を付けて
`ghcr.io/na0fu3y/ochakai` に公開している。workflow で使うアクションは
コミット SHA で固定してある。中身は、`distroless/static` に、静的リンクで
trimmed-path の Go バイナリを載せたものである。

デプロイする前に、イメージを検証する。

```sh
gh attestation verify oci://ghcr.io/na0fu3y/ochakai:<tag> -R na0fu3y/ochakai
```

CLI のリリースアーカイブにも同じ attestation がある。ほかに
`checksums.txt` と、アーカイブごとの SPDX SBOM(`*.sbom.json`)をリリースに
添付している。デプロイのたびに自動で検証するには、Binary Authorization を
使う([ハードニング](#hardening))。

<a id="hardening"></a>

## ハードニング

デプロイガイドの手順
([§1–§5](../../deploy/cloudrun/README.md))どおりに作ったデプロイは、
すでに最小権限で、保存された secret をサービスに持たせていない。アクセスは
Cloud Run IAM と Google の identity で決まり、付与は明示したものだけで、
authorized-networks の一覧は空である。イメージには provenance がある。

ここから先は、それをさらに厳しくする手順である。必要なものだけを選ぶ。

### Private IP のみにする

本番のデプロイでは、Cloud SQL のパブリック IP を外す。追加の費用は無い
(VPC、private services access、Cloud Run の Direct VPC egress はどれも
無料である)。

代わりに、ローカルからの admin アクセスには、一時的な public IP か、VPC に
接続したワークステーションが要るようになる。デプロイガイド §3 の SQL と、
下のパスワード退役の作業がこれに当たる。§5 の import は API を通すので影響を
受けない。

VPC ごとに一度だけ、peering range を確保して接続する。Compute API を有効に
した直後は、`addresses create` が `SERVICE_DISABLED` を返すことがある。1 分
ほど待ってやり直す。

```sh
gcloud services enable servicenetworking.googleapis.com compute.googleapis.com
gcloud compute addresses create google-managed-services-default \
  --global --purpose=VPC_PEERING --prefix-length=16 --network=default
gcloud services vpc-peerings connect --service=servicenetworking.googleapis.com \
  --ranges=google-managed-services-default --network=default
```

それから、デプロイガイド §2 の既定の代わりに
`--network=default --no-assign-ip` を付けてインスタンスを作る。すでに
あるインスタンスは次のコマンドで変換する。15–20 分かかる。

```sh
gcloud sql instances patch ochakai --network=default --no-assign-ip
```

Cloud Run サービスに Direct VPC egress を追加して、private IP に接続できる
ようにする。`/cloudsql` のコネクタソケットは自動で切り替わり、
`OCHAKAI_DATABASE_URL` は変えなくてよい。

```sh
gcloud run services update ochakai --region=$REGION \
  --network=default --subnet=default
```

これで、VPC の外からは admin アクセスができなくなる。必要なときは一時的に
public IP を付け、作業が終わったら外す。

```sh
gcloud sql instances patch ochakai --assign-ip       # + cloud-sql-proxy、作業する
gcloud sql instances patch ochakai --no-assign-ip    # 終わったら
```

下の `sql.restrictPublicIp` org policy を強制していると、一時的な
`--assign-ip` もブロックされる。その間だけポリシーを外すか、VPC に接続した
ワークステーションを使う。

<a id="guardrails-against-misconfiguration"></a>

### 設定ミスに対するガードレール

org policy を使うと、危険な設定への変更そのものを禁止できる。Org Policy
Administrator ロールが要る。

```sh
# Cloud SQL への authorized network の追加を、範囲の広さによらず禁止する
gcloud resource-manager org-policies enable-enforce \
  sql.restrictAuthorizedNetworks --project=$PROJECT_ID
# Cloud SQL のパブリック IP を禁止する(上の private IP only と組み合わせる)。
# すでにあるパブリック IP は残る。インスタンスは動き続け、関係のない設定も
# 変更できる。IP の設定の変更だけがブロックされる
gcloud resource-manager org-policies enable-enforce \
  sql.restrictPublicIp --project=$PROJECT_ID
```

反映には 1、2 分かかり、その間は違反する変更も通ることがある。ポリシーが
有効になったかどうかは、実際に試して確かめる。`gcloud sql instances patch
ochakai --authorized-networks=203.0.113.1/32` が `Organization Policy check
failure` で失敗すればよい。成功したら、まだ反映されていない。
`--clear-authorized-networks` で元に戻して、もう一度試す。

Domain Restricted Sharing(`iam.allowedPolicyMemberDomains`)は、org レベルで
有効にしておく。[チーム向け web UI](#the-team-web-ui) を含むすべての
サービスは `--no-allow-unauthenticated` のままで動き、`allUsers` は要らない。
このポリシーにブロックされるのは、`allUsers` を使う構成だけである。デプロイ
ガイド §5d の公開デモとサンドボックス、§5e の Claude コネクタがこれに当たる。
これらを出すときは、org policy はそのままにして、専用のプロジェクトを一つだけ
対象から外す。

**直接接続に TLS を強制する。** 対象は authorized network を通る接続である
(Cloud SQL コネクタの通信は常に mTLS である)。

```sh
gcloud sql instances patch ochakai --ssl-mode=ENCRYPTED_ONLY
```

**最後のパスワードを退役させる。** システム全体で保存されている secret は
admin ユーザーのパスワードだけで、これも無くせる。メンテナンス用に個人の
IAM ログインを作り、admin ユーザーの所有物をそちらへ移して、パスワード
ユーザーを削除する。以後のメンテナンスは、自分の identity で
`cloud-sql-proxy --auto-iam-authn` を通して行う。

手順の順序は、PostgreSQL の次の二つの制約で決まる。

- 起動時のマイグレーションが作ったテーブルは、**ランタイムのサービス
  アカウント**が所有する。admin はこれらに `GRANT` できないので、ロールの
  メンバーになって権限を継承する。
- オブジェクトを所有しているロールや、grant に現れるロールは drop
  できない。先に admin の所有物を移し、grant を消す必要がある。

このとき **admin がこれまでに与えた grant もすべて取り消され、下で付与し
直すまでサービスは正常に動かない**。一回の作業時間の中で最後まで終わらせる
こと。

```sh
gcloud projects add-iam-policy-binding $PROJECT_ID \
  --member=user:you@your-org.example --role=roles/cloudsql.instanceUser
gcloud sql users create you@your-org.example --instance=ochakai --type=cloud_iam_user
```

次に、admin ユーザーとして接続し(`cloud-sql-proxy` + `psql`、デプロイ
ガイド §3)、一つのセッションの中で実行する。

```sql
GRANT "ochakai-run@<PROJECT_ID>.iam" TO "you@your-org.example";  -- ランタイムが所有する、現在と将来のテーブルを継承する
REASSIGN OWNED BY "ochakai" TO "you@your-org.example";
DROP OWNED BY "ochakai";  -- その grant をクリアする; 再付与するまでサービスは劣化する
GRANT USAGE, CREATE ON SCHEMA public
  TO "ochakai-run@<PROJECT_ID>.iam", "you@your-org.example";
```

スキーマの grant は、`cloudsqlsuperuser` のメンバーが出さなければならない。
admin はこの条件を満たすが、個人の IAM ログインは満たさない。

それから自分の identity で接続し(`cloud-sql-proxy --auto-iam-authn`、
`you@your-org.example` として)、いま自分が所有しているテーブルの権限を、
ランタイムに付与し直す。

```sql
GRANT ALL ON ALL TABLES IN SCHEMA public TO "ochakai-run@<PROJECT_ID>.iam";
GRANT ALL ON ALL SEQUENCES IN SCHEMA public TO "ochakai-run@<PROJECT_ID>.iam";
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT ALL ON TABLES TO "ochakai-run@<PROJECT_ID>.iam";
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT ALL ON SEQUENCES TO "ochakai-run@<PROJECT_ID>.iam";
```

接続文字列では、`@` を `%40` に URL エンコードする:
`postgres://you%40your-org.example@localhost:55432/ochakai`。

最後にパスワードユーザーを削除し、コールドスタートできることを確かめる。
スキーマの grant は起動時のマイグレーションで必要になるので、すでに動いて
いるインスタンスでは付与の漏れに気づけない。

```sh
gcloud sql users delete ochakai --instance=ochakai
gcloud run services update ochakai --region=$REGION --update-labels=grants=rotated  # 新しいインスタンスを強制する
# それからデプロイガイド §3 の proxy + curl /health
```

これで、保存された secret は残らない。組み込みの `postgres` ユーザーは残る
ので、緊急時にスキーマの作業が必要になったら、Cloud SQL admin の IAM を持つ
人が使い捨てのパスワードを発行できる
(`gcloud sql users set-password postgres ...`)。admin アクセスは引き続き
IAM で守られる。

**バックアップと point-in-time recovery を有効にする。** デプロイガイドの
example では費用を抑えるために省いているが、本番のナレッジでは有効にする。

```sh
gcloud sql instances patch ochakai --backup-start-time=03:00 --enable-point-in-time-recovery
```

バックアップは、開始時刻を指定すると有効になる(`patch` に素の `--backup`
フラグは無い)。両方を無効に戻すときは、先に PITR を無効にする。
`--no-backup` は、`--no-enable-point-in-time-recovery` と一緒に指定しないと
拒否される。

**デプロイ時にイメージを検証する。** リリースには SLSA provenance があるので
(上の[サプライチェーン](#supply-chain))、Binary Authorization を使えば、
すべてのデプロイで検証を自動的に強制できる。

**監査証跡を残す。** ナレッジの変更は、ochakai がすべて記録している
(`knowledge_revision`、変更ごとの actor)。インフラの操作のうち、admin の
活動は既定で記録される。データアクセスも残すには、Console で Cloud SQL の
Data Access 監査ログを有効にする。

private IP、[チーム向け web UI](#the-team-web-ui) の IAP コマンド、org
policy、TLS の強制、バックアップ、パスワード退役の手順は、デプロイガイドの
example デプロイで最初から最後まで試してある(2026-07、Postgres 17、gcloud
575)。Binary Authorization だけは試しておらず、手順も書いていない。
書かれた通りに動かなければ、報告してほしい。

<a id="access-boundaries"></a>

## ディレクトリごとの閲覧者と編集者

既定では、デプロイに接続できる人全員が、すべてを読み書きできる。範囲を
分けたいときは、**まずデプロイを分ける**ことを考える。増えるのは Cloud Run
のサービスと、同じ Cloud SQL インスタンスの中の別データベースだけで、
サービスへの接続とデータベースの両方で制限できる
([faq](../faq.md#誰が読み書きできるか))。

チームどうしで用語集などを共有している場合は、デプロイを分けにくい。別の
デプロイへコピーすると、取り込みが provenance を読み戻さないので、コピーは
`unverified` になる。その場合は、同じバンドルの中でディレクトリごとに権限を
付ける(設計ドキュメント
[0109](../spec/identity.md#認可-ディレクトリの閲覧者と編集者))。

**先に `OCHAKAI_ADMINS` で管理者を設定する。**

```sh
gcloud run services update ochakai --region "$REGION" \
  --update-env-vars OCHAKAI_ADMINS=human:ops@example.co.jp
```

権限の規則を一行も書いていないあいだ、最初の一行を書けるのは
`OCHAKAI_ADMINS` に書いた管理者だけである。それ以外の呼び出し元が書こうと
すると 403、`OCHAKAI_ADMINS` が空のデプロイでは 400 になり、何も書かれない(設計ドキュメント
[0122](../spec/identity.md#管理者))。
最初の一行を書くと、それ以後はポリシーの編集も管理者に限られる。

ポリシーは一つの JSON 文書で、操作は表示と置き換えだけである。Git に入れて
レビューすることを想定している。

```sh
ochakai access --json > policy.json   # いまの姿(最初は空)
$EDITOR policy.json
ochakai access -f policy.json         # 置き換え、置いた結果が印字される
```

```json
{"rules": [
  {"prefix": "glossary",     "principal": "*",                          "may_write": false, "may_verify": false},
  {"prefix": "teams/growth", "principal": "human:tanaka@example.co.jp", "may_write": true,  "may_verify": false},
  {"prefix": "teams/growth", "principal": "human:sato@example.co.jp",   "may_write": true,  "may_verify": true},
  {"prefix": "personnel",    "principal": "human:hr@example.co.jp",     "may_write": true,  "may_verify": true}
]}
```

一行は「この principal はこのディレクトリ以下を読める」という意味で、できることは
次の四段である。上の段は下の段を含む。

| 段(画面の名前) | 規則 | できること |
|---|---|---|
| 閲覧 | (何も付けない) | 読む |
| 編集 | `may_write` | 書く。一度も検証されていない concept なら、削除・移動もできる |
| 承認 | `may_verify` | 検証する。検証されたことのある concept の削除・移動もできる |
| 管理 | `may_admin` | そこ以下の規則を編集する |

編集者は、検証済みの concept も書き換えられる。書き換えると検証が外れ、確認画面の
「検証後に変更」に並ぶので、承認する人がそこで気づける。

`may_verify` を書かない規則は、`may_write` と同じ値と読む。0.37 までの版では、
書ける人は誰でも検証できたからである。更新すると、それまでの編集者は全員が
「承認」になる。検証できる人を絞るには、更新したあとで `may_verify` を `false` に
する。

- **絞るのは、CLI を更新してからにする。** 古い CLI は `may_verify` を知らない。
  読んだポリシーを古い CLI で置き直すと、キーが落ち、編集者が「承認」に戻る。
- **確認ジョブの分は残す。** 検証を委任したジョブ(`process:`)の `may_verify` を
  外すと、検証が 403 になる。


- 拒否の規則は無い。どの規則でも付与していないものは読めない。
- 照合はセグメント境界で行う。`sales` は `sales/orders` に当たり、
  `sales-legacy/orders` には当たらない。
- principal は `human:` / `process:` で始まる、台帳と同じ形で書く。`*` は
  認証済みの全員を指す。メールアドレスだけを書くと受け付けない。

ポリシーで制限されている人も、自分に関わる規則は読める。
`ochakai access` は、自分の principal と `*` の行だけを `granted to you` と
して表示する。`ochakai whoami` は同じ内容を `scope` の一行にまとめる。404 が
返ったとき、無いのか、権限が無くて見えないのかを自分で確かめるのに使う。
ほかの人の行は表示されない。

全員に閲覧を許して、書くことと検証を数人に限るには、根に付与する。空の prefix は
バンドル全体を指す。必要な行はその人数分で済む。根を読めても、管理者に
なるわけではない。

```json
{"rules": [
  {"prefix": "", "principal": "*",                          "may_write": false},
  {"prefix": "", "principal": "human:tanaka@example.co.jp", "may_write": true}
]}
```

最初の一行を保存すると、そのとき全員に制限がかかる。段階的に有効にする
方法は無い。保存したら、別の identity で `ochakai get` と `ochakai search` を
実行して確かめる。すべて元に戻すには、空のポリシーを置く。

```sh
echo '{"rules": []}' | ochakai access -f -
```

二人以上で編集するときは、`--if-match` で読んだときの版を渡す。ポリシーは
文書全体が置き換わる。二人が同じ版を読んで一行ずつ足すと、先に保存した人の
行が消え、エラーも出ない。その行で権限を得るはずだった人が「読めない」と
言ってくるまで、気づく機会が無い。`--if-match` を付けると、読んだときから
版が変わっていれば、何も書かずに失敗する(設計ドキュメント
[0120](../spec/identity.md))。

```sh
ochakai access --json > policy.json
$EDITOR policy.json
ochakai access -f policy.json --if-match "$(jq -r .version policy.json)"
```

組織を受け入れるたびに一行足すような自動化では、必ず付けること。REST では
`If-Match` ヘッダで渡し、版は `ETag` と本文の `version` の両方に入っている。
空のポリシーにも版があるので、二つの処理が最初の一行を同時に書こうとした
場合も防げる。

一つのディレクトリの権限管理を任せるには、`may_admin` を付ける(設計
ドキュメント
[0124](../spec/identity.md#管理者))。
チームのリーダーや、組織ごとに一行足す自動化に向く。任された人は、その
prefix 以下の規則だけを読み書きできる。その人が保存しても、ほかの
ディレクトリの規則は残るので、上の手順をそのまま使ってもらえる。

```json
{"rules": [
  {"prefix": "teams/growth", "principal": "human:lead@example.co.jp", "may_admin": true}
]}
```

- バンドル全体への `may_admin` は置けない。全体の管理者は `OCHAKAI_ADMINS`
  に書く。
- 任されたディレクトリより上の規則は、その人には見えず、消せない。たとえば
  `prefix: ""` で `*` に読み取りを付けてあれば `teams/growth` も全員が
  読めるが、`teams/growth` の管理者にはそれが分からない。任せる前に、
  web UI で、そのディレクトリの「アクセス」を開いて確かめる。上から継承した
  付与も同じ表に出る。CLI では、ポリシーの全文を読んで確かめる。

権限を分けると、次の三つに影響がある。

1. **バンドル全体を対象にする操作は、管理者だけができる。** `ochakai export`
   (`--prefix` を付けない形)と `ochakai reembed` がこれに当たる。ほかの
   操作は次のとおり。
   - `--prefix` を付けた export は、そのディレクトリを読める人なら取れる。
     どの範囲かはアーカイブに書かれる(設計ドキュメント
     [0134](../spec/okf.md#取り込みと往復))。
   - `ochakai move` は、動かす concept、移動先、その concept を参照して
     いるものすべてに書き込み権限があるときだけ通る。一つでも欠けると、
     何も動かさずに断る(設計ドキュメント
     [0129](../spec/addressing.md#範囲を持つ呼び出し元))。書けない
     ところから参照されている場合、エラーにはその場所が出ないので、管理者に
     頼む。`--directory` を付けたときは、配下の全体について同じ判定をする
     (設計ドキュメント
     [0132](../spec/addressing.md#ディレクトリを丸ごと動かすfrom_prefix--to_prefix))。
   - `ochakai stats` では、範囲を制限された人も自分の範囲の数を読める
     (設計ドキュメント
     [0123](../spec/loop.md#get-apiv1stats))。数えた
     範囲は `scope` 行に出て、全体を数えたときだけこの行が無い。
     一致しなかった検索(miss)は `misses withheld` と出る。これはゼロという
     意味ではない。検索語には id が無く範囲で絞れないので、ほかのチームが
     何を探したかが見えないように、表示を止めている。
     根を付与された呼び出し元では、数はバンドル全体のものになり、`scope`
     行は出ず、miss も出る。cron の `stats --exit-code` は、実行する
     呼び出し元の範囲だけを数える。インスタンス全体を監視するなら、その
     呼び出し元に根の読み取りを付与するか、管理者にする。
2. **範囲の外のものは、403 ではなく 404 になる。** そこに何かがあることも
   知らせない。書けるのに読めない、という状態は無い。
3. **本文に書かれた id は隠せない。** 読める concept の本文に、隠した
   concept の id が書かれていれば、その id は見える。隠した concept は、
   一覧、検索、取得、エクスポート、index には出ない。公開側の concept が
   秘匿対象に触れていないかは、レビューで確かめる。

規則が残っているのに `OCHAKAI_ADMINS` が空のデプロイは**起動しない**。
起動時のエラーに従い、`OCHAKAI_ADMINS` を設定して再デプロイする。

ポリシーは web UI でも編集できる。ホームか、ディレクトリの画面の「アクセス」を
開く。

- そこに置いた付与と、上のディレクトリから継承した付与が一つの表に並ぶ。継承した
  行には、どこで付与したかへのリンクが付く。下のディレクトリの付与は別の表に出る。
- **ユーザーで確かめる**: 名前を一つ入れると、その人がここで何をできるかと、
  その理由の付与が出る。
- **アクセスを付与**: 横に開く窓で、対象と権限(閲覧・編集・承認・管理)を選ぶ。
  変更と取り消しは、行の鉛筆から行う。誰の何がどこで変わるかは、保存の前に
  窓の中に出る。

まとめて直すときと、Git に入れてレビューするときは、CLI を使う。web UI で
付与した分も、`ochakai access --json` で取り出せる。

範囲を制限された人には、自分に届いている権限だけが出る。

`serve-ui`(下の「チーム向け web UI」)では、呼び出し元がサービスの SA 一つに
まとまる。**この SA を `OCHAKAI_ADMINS` に書き、IAP を前に置いていないと、
その URL にアクセスできる全員がポリシーを編集できる。**

<a id="the-team-web-ui"></a>

## チーム向け web UI

Go の CLI を動かせない人がブラウザで使えるようにするには、web UI を別の
サービスとしてデプロイする。`serve` は web UI を配信しない。個人で使う分には
デプロイは要らない。`ochakai ui` を実行すると、loopback で同じページを自分の
identity のまま開ける。

使うのは ochakai 本体と**同じコンテナイメージ**(デプロイガイド §1 の
`$IMAGE`)で、`--args=serve-ui` を付けて起動する。別のイメージをビルドする
必要は無く、同じ `$IMAGE` を使えば UI とサーバーのバージョンもそろう。
`serve-ui` は静的ページを配り、API 呼び出しに自分のサービス identity
(`X-Serverless-Authorization`)を付けて ochakai に中継する。ochakai 本体は
組織限定のままでよい。

web UI のサービスも非公開にする。前に
[Identity-Aware Proxy](https://cloud.google.com/iap/docs/enabling-cloud-run)
を置き、Google アカウントでサインインした組織のメンバーだけを通す。
`allUsers` には何も付与しない。

既定では、UI からの書き込みは web UI のサービスアカウント
(`process:ochakai-webui@…`)の名前で記録される。ブラウザを使っている本人を
記録するには、下の `OCHAKAI_IAP_AUDIENCE` を設定する。MCP と CLI では、
デプロイガイド §5 の proxy を通すと、利用者ごとの identity で記録される。

```sh
# 専用の identity。ochakai を呼び出すことだけを許可する
gcloud iam service-accounts create ochakai-webui
gcloud run services add-iam-policy-binding ochakai --region=$REGION \
  --member=serviceAccount:ochakai-webui@$PROJECT_ID.iam.gserviceaccount.com \
  --role=roles/run.invoker

# IAP を前段に立てて非公開でデプロイする — デプロイガイド §1 と同じ $IMAGE。
# (下の iap web コマンドには Resource Manager API が要る)
gcloud services enable iap.googleapis.com cloudresourcemanager.googleapis.com
gcloud run deploy ochakai-webui \
  --image=$IMAGE --args=serve-ui \
  --region=$REGION --no-allow-unauthenticated --iap \
  --service-account=ochakai-webui@$PROJECT_ID.iam.gserviceaccount.com \
  --min-instances=0 --max-instances=1 --cpu=1 --memory=256Mi \
  --set-env-vars=OCHAKAI_URL=$OCHAKAI_URL

# 組織を IAP 経由で通す(デプロイはすでにサービスに対して IAP の
# サービスエージェントに run.invoker を付与している — 出力の
# "Setting IAP service agent")
gcloud iap web add-iam-policy-binding \
  --resource-type=cloud-run --service=ochakai-webui --region=$REGION \
  --member=domain:your-org.example --role=roles/iap.httpsResourceAccessor
```

web UI サービスの URL を開くと、IAP の Google サインインの後にページが
表示される。UI と API は proxy を通して同一オリジンになるので、ほかの設定は
要らない。IAP が前にあるかどうかは、未認証でリクエストして確かめる。
`x-goog-iap-generated-response: true` ヘッダー付きで `accounts.google.com`
への 302 が返れば正しい。ページが返ったら、IAP を通っていない。

### サービスアカウントではなくブラウザの利用者を記録する

既定では、UI からの編集はどれも `process:ochakai-webui@…` になり、チームの
誰が編集したかが分からない。本人を記録するには、web UI のサービス
アカウントが利用者の identity を転送することを ochakai に許可し、serve-ui に
IAP audience を設定する(設計ドキュメント 0065 §3・§5)。

**必ず次の順序で設定する。** serve-ui が identity を転送し始めたとき、
ochakai がまだ許可していないと 403 になる。先に許可しておけば、UI が
使えない時間はできない。

```sh
# 1. ochakai はこの呼び出し元が転送する identity を受け入れなければならない
gcloud run services update ochakai --region=$REGION \
  --update-env-vars="OCHAKAI_DELEGATING_CALLERS=ochakai-webui@$PROJECT_ID.iam.gserviceaccount.com"

# 2. serve-ui にどの IAP audience を信頼するか伝える。推測はしない:
# 間違った値は何も検証しないのと同じことになるからである。IAP を
# Cloud Run に直接有効にした場合 — この節がデプロイしているのはこれ
# である — audience は
# /projects/PROJECT_NUMBER/locations/REGION/services/SERVICE_NAME である。
# (ロードバランサの背後では代わりに backend service になる。IAP の
# コンソールがそれをくれる: リソース横の ⋮ → "Get JWT audience code"。)
IAP_AUDIENCE="/projects/$(gcloud projects describe $PROJECT_ID --format='value(projectNumber)')/locations/$REGION/services/ochakai-webui"

gcloud run services update ochakai-webui --region=$REGION \
  --update-env-vars="OCHAKAI_IAP_AUDIENCE=$IAP_AUDIENCE"
```

どちらで動いているかは、起動時のログで分かる。設定してあれば
`recording browser users by their IAP identity` と audience が、設定して
いなければ `no OCHAKAI_IAP_AUDIENCE; writes are recorded as this service
account` が出る。

設定すると、書き込みは `human:tanaka@example.co.jp via
process:ochakai-webui@…` のように、必ず両方の identity で記録される。
serve-ui は IAP の署名、audience、有効期限、issuer をリクエストごとに検証し、
**IAP が署名していないリクエストを 403 で拒否する**。IAP が前に無ければ、
設定した時点ですぐに分かる。受け取った audience は、設定した audience と
並べてログに出るので、違っていればログを見て直す。

ブラウザから送られた `Ochakai-On-Behalf-Of` は、この設定の有無にかかわらず、
serve-ui でも `ochakai ui` でも破棄する。ページの側から作成者を指定する
ことはできない(同 §5)。

curl やスクリプトからこの URL を呼ぶときは注意が要る。`--iap` が使う Google
管理の OAuth クライアントでは、普通の ID トークンは拒否される。
`roles/iap.httpsResourceAccessor` を付与したサービスアカウントなら、`aud` が
サービス URL に `/*` を足したものである自己署名 JWT で通れる
(`gcloud iam service-accounts sign-jwt`)。それ以外の方法で呼びたいなら、
カスタム OAuth クライアントで IAP を設定する。この構成はブラウザからの利用を
想定しており、MCP と CLI はデプロイガイド §5 の経路を使う。

<a id="sandbox"></a>

## 使い捨てのサンドボックス

`OCHAKAI_MODE=sandbox` は、誰でも匿名で書けて、中身が定期的に消えるデプロイの
ための設定である(設計ドキュメント
[0087](../spec/deployment.md))。下の公開デモは
read-only なので、draft を書き、人が検証するか削除し、結果を報告する
という流れは試せない。それを試してもらうときに使う。

**中身を元に戻す処理は、ochakai には無い。自分で用意する。** Cloud Scheduler
から Cloud Run job を起動し、job が既知のバンドルを書き戻すようにする。

```sh
# ジョブが実行するもの。ベースを空にしてから、種のバンドルを入れ直す。
ochakai export - > /tmp/before.tar.gz   # 任意: 直前の状態を残したいとき
# フィードもフィルタも渡さない list は、id 順の素の列挙である。
# 1 ページずつ返るので、ベースが 1000 件を超えるならもう一周要る。
ochakai list --limit 1000 --json | jq -r '.hits[].id' | while read -r id; do
  ochakai delete "$id" && ochakai purge "$id"
done
ochakai import /seed
```

この方法では、入れ直したナレッジはすべて未確認になる。import は、バンドルに
書いてある確認をこのサーバーでの確認として扱わないからである。ジョブに
検証させてもいけない。サンドボックスは全員を `human:anonymous` と記録する
ので、機械の確認が人の確認に見えてしまう。

**確認済みのナレッジを最初から見せたいなら、原本を別に持つ。** 同じ Cloud SQL
インスタンスにデータベースをもう一つ作り、非公開の ochakai を一つつなぐ。
そこで人が読んで検証し、初期化のジョブは、原本のデータベースの中身を
サンドボックスのデータベースへ写す。写すのは記録そのものなので、誰がいつ
確認したかも残る。demo.ochak.ai はこの形で、6 時間ごとに写している。
[deploy/sandbox-reset](../../deploy/sandbox-reset) に、使っているものがある。

- `build.sh`: ジョブのイメージを作る。リリースの linux/amd64 アーカイブと、
  そのタグの `examples/demo` が入る。
- `seed.sh`: 原本を、イメージに入っているバンドルに合わせる。リリースごとに
  一度、ジョブとして動かす。変わっていないナレッジの確認は残り、変わった
  ものは未確認に戻る。
- `verify.sh`: 未確認に戻ったものを人が端末で読み、一件ずつ確認する。
  サンドボックスの記録は誰でも読めるので、個人のメールアドレスの代わりに、
  デモ用に決めた名前で記録する。
- `reset.sh`: 原本をサンドボックスへ写す。一つのトランザクションで行うので、
  途中で失敗しても中身は消えない。二つのデータベースでスキーマの版が違うと、
  写さずに失敗する。原本とサンドボックスの ochakai は、同じリリースに揃える。

写すジョブは、両方のデータベースのテーブルを所有しているサービスアカウントで
動かす。二つの ochakai を同じサービスアカウントで動かしていれば、それで
足りる。

**ブラウザで開いてもらうなら、`serve-ui` を前に置く。** サンドボックスの
ochakai 自体は画面を持たない。同じイメージを `--args=serve-ui` でもう一つ
デプロイし、`OCHAKAI_URL` にサンドボックスのサービスの URL を設定して、
`allUsers` に公開する。API と MCP も同じ URL で中継するので、案内する URL は
一つで済む。独自ドメインは、この `serve-ui` のサービスに割り当てる。
`OCHAKAI_URL` に独自ドメインを書くと自分自身に中継してしまうので、
`run.app` の URL を書く。`serve-ui` のサービスアカウントには、権限を何も
付けなくてよい。

サンドボックスであることは、利用者に表示される。`GET /api/v1/stats` は
`sandbox: true` を返し、同梱の Web UI は全ページにバナーを出す。書いたものが
消えることを知らせるためのもので(同 §3)、バナーだけを消す設定は無い。
バナーを消したいなら、モードを変える。

Terraform では、`sandbox = true` で `allUsers` の付与まで行う。
`OCHAKAI_MODE` に設定できる値は一つなので、`public_read_only` とは併用
できない。

<a id="public-demo"></a>

## 公開デモ

Cloud Run の IAM に identity の確認を任せていて、書き込みができるデプロイ
には、`allUsers` を決して付与しない(トークンを自分で検証する Claude の
コネクタのデプロイは別で、デプロイガイド §5e にある)。デモを公開する
ときは、書き込みを止め、identity を読まない設定にする。関係するモードは
次の二つで、公開デモには `public` を使う。

- **`OCHAKAI_MODE=read-only`**: ナレッジを変更できなくする(設計ドキュメント
  0066 §2)。書き込みは 403 になり、MCP には書き込み用のツールが出ず、
  web UI には書き込みのボタンが出ない。参照専用のコピーを作るときや、移行中に
  ベースを凍結するときにも使える。
- **`OCHAKAI_MODE=public`**: identity を一切読まない(設計ドキュメント
  0066 §3)。`Authorization` ヘッダーも `Ochakai-On-Behalf-Of` も無視する。
  前段に Cloud Run IAM が無いと署名を検証できず、偽造した未署名のトークンを
  信じてしまうからである。すべての呼び出し元は `human:anonymous` になり、
  401 は返らない。**read-only も必ず有効になる。** 公開で読めて書き込みも
  できる `public` は設定できない。

### 公開する順序

**read-only にしたデプロイには、ナレッジを入れられない。** 書き込み可能かつ
非公開でデプロイし、import し、それから切り替える。`ochakai import` は普通の
書き込みエンドポイントを使うので(デプロイガイド §5)、read-only では拒否
される。先に切り替えると、デモは空のままになる。

**Terraform**: [deploy/terraform](../../deploy/terraform) で切り替えまで
できる。

```sh
cd deploy/terraform
# 1. 通常の非公開デプロイ: public_read_only は false のまま。
#    (invoker_members = ["user:you@your-org.example"] でデモには十分。)
terraform apply
export OCHAKAI_URL=$(terraform output -raw service_url)
# ... 一度だけのスキーマ bootstrap は、いつも通り(module の README)...

# 2. 非公開で書き込めるうちに、ナレッジを入れる(下の節)。

# 3. 切り替える。一回の apply で OCHAKAI_MODE=public の設定と allUsers への
#    付与の両方を行う。片方だけを行う方法は module に無い。
terraform apply -var public_read_only=true
terraform output -raw demo_url
```

**gcloud**: デプロイガイド §3 の通りに非公開で
(`--no-allow-unauthenticated`)デプロイし、ナレッジを入れてから、次の順序で
切り替える。

```sh
# 1. まだ非公開のうちに、identity を信じるのと書き込みをやめる。
gcloud run services update ochakai --region=$REGION \
  --update-env-vars=OCHAKAI_MODE=public

# 2. それから初めて開く。
gcloud run services add-iam-policy-binding ochakai --region=$REGION \
  --member=allUsers --role=roles/run.invoker
```

この順序なら、二つのコマンドの間もサービスは非公開のままである。逆にすると、
公開された ochakai が、誰が送った `Authorization` ヘッダーでも信じてしまう
時間ができる。環境変数の変更には `--update-env-vars` を使うこと。
`--set-env-vars` を使うと `OCHAKAI_DATABASE_URL` が消える。

### ナレッジを入れる

[examples/demo](../../examples/demo) に、デモ用のナレッジベースがある。互いに
リンクした、いろいろな type の 37 個の concept と、`sort=usage` で並べられる
だけの利用実績が入っている。サービスがまだ非公開のうちに import する。認証は
デプロイガイド §5 と同じで、CLI が自分の gcloud ログインから Google の ID
トークンを取得する。

```sh
git clone --depth 1 https://github.com/na0fu3y/ochakai && cd ochakai
go run ./cmd/ochakai import examples/demo    # $OCHAKAI_URL は上で
```

37 個の concept は `human:you@your-org.example` として記録される。切り替えた
後は書き込めないので、訪問者に見える `created_by` はこれだけになる。

この手順はローカルサーバーで試してある。書き込み可能な状態で import すると
37 created、0 skipped になり、`OCHAKAI_MODE=public` で再起動すると、読み取りは
匿名でできて、書き込みはすべて拒否された。Cloud Run で増えるのは IAM の
binding だけである。

デモで **hybrid search**(デプロイガイド §4)を見せたいなら、import の*前に*
Vertex AI のロールを付与する。ベクトルは concept を書き込むときに作られる。
`ochakai reembed` も書き込みなので、read-only にした後では拒否される。デモの
バンドルに添付ファイルは無いので、デプロイガイド §4b のバケットは要らない。

### 切り替えが反映されたことを確認する

公開デモ(とサンドボックス)には素の `curl` で接続できるので、proxy 無しで
確かめる。

```sh
curl -s -o /dev/null -w '%{http_code}\n' "$OCHAKAI_URL/api/v1/search?q=revenue"  # 200、トークン無し
curl -s -o /dev/null -w '%{http_code}\n' -X DELETE "$OCHAKAI_URL/api/v1/bundle/queries/monthly-revenue.md"  # 403
```

トークン無しで 200 が返れば、公開の付与と `OCHAKAI_MODE=public` が両方とも
反映されている(切り替え前なら Google の 401 が返る)。書き込みが 403 に
なれば、read-only も有効である。でたらめな `Authorization` ヘッダーを
付けても、結果はどちらも変わらない。

### 訪問者の使い方

Google アカウントを持たない人は、curl だけでなく CLI でも使える。CLI は、
資格情報が無ければ付けずに送る。public は 401 を返さないので、そのまま通る。

```sh
go install github.com/na0fu3y/ochakai/cmd/ochakai@latest
ochakai use https://demo.example      # デモの URL
ochakai search "なぜ売上が落ちているのか"
```

このとき `ochakai whoami` は `human:anonymous (no Google credentials
found)` と表示する。public では全員がこの identity になる(設計ドキュメント
0066 §3)。`ochakai ui` と `ochakai mcp-stdio` も資格情報無しで動くので、
web UI を公開しなくても、訪問者は自分の loopback で UI を開ける。資格情報が
要るデプロイに同じことをすると、サーバーが 401 を返し、CLI が
`gcloud auth login` を実行するよう促す。

### コスト

費用はデプロイガイド冒頭の表と同じで、Cloud Run サービスが一つと
`db-f1-micro` が一つである。ただし Cloud Run はリクエスト課金で、公開すると
組織の外からのリクエストも課金される。上限を決めているのは
`--max-instances=1`(デプロイガイド §3)なので、**この値は変えない**。

ochakai には、呼び出し元ごとの回数制限が無い。接続できる人を Cloud Run の
IAM で決めるのと同じく、回数も Cloud Run の側で制限する。インスタンスが
飽和すると、Cloud Run が 429 を返す。一つのクライアントが容量を使い切ると、
ほかの訪問者にも同じ 429 が返る。

訪問者ごとに制限したいなら、外部 HTTPS ロードバランサの後ろに置き、Cloud
Armor のレート制限ポリシーを使う。UI と API の両方の前で本物のクライアント IP
が分かるのは、ロードバランサだけである。API から見える接続元は UI サービスの
一つの IP で、public では `X-Forwarded-For` も信用できない。月 $10 のデモに
ロードバランサの固定費が加わるので、必要になるまでは置かなくてよい。

回数制限を ochakai の中に作らないのは、凍結した search と bundle の操作に
429 を足すことになり(0082 §2)、上限を変えるたびにリリースが要るからである。

### 公開デモでできないこと

- **identity は記録されない。** 訪問者については何も分からない。書き込みを
  受け付けると、`created_by` / `updated_by` に根拠の無い値が入ってしまう
  ので、書き込みは止めてある。
- **ベースの中身はすべて公開される。** 401 はどこでも返らないので、
  concept、リビジョン、著者のメールアドレスが誰にでも見える。入れるのは
  デモ用のバンドルにする。**read-only であっても、本物のナレッジベースを
  この設定で公開してはいけない。**
- **委譲は使えない**(デプロイガイド §5c)。埋め込んだアプリケーションから、
  利用者の identity を転送することはできない。
- **Domain Restricted Sharing を有効にしていると、`allUsers` の binding は
  拒否される。** 上の
  [設定ミスに対するガードレール](#guardrails-against-misconfiguration)に
  説明があり、正確なエラーメッセージはデプロイガイドの §7 にある。デモを
  出すなら、組織全体ではなく、専用のデモプロジェクトだけを対象から外す。

デモのデータベースは、read-only でも少しずつ大きくなる。検索のヒットと
fetch の回数(設計ドキュメント 0141 §3)は、`sort=usage` の順位を
動かすために記録し続ける(設計ドキュメント 0066 §2)。次の二つに注意する。

- 10 GB のディスクは auto-growth が off なので、それ以上は増えない。
  アクセスの多いデモでは使用量を監視する。
- 回数は匿名の訪問者が動かした数である。人気の目安にはなるが、ナレッジの
  正しさの根拠にはならない。

### 元に戻す

デモを丸ごと消す手順は、デプロイガイドの §9 にある。デプロイを残して非公開に
戻すときは、設定したときと逆の順序で、公開の付与を先に外す。こうすると、
書き込めるサービスが公開されている時間はできない。

```sh
gcloud run services remove-iam-policy-binding ochakai --region=$REGION \
  --member=allUsers --role=roles/run.invoker
gcloud run services update ochakai --region=$REGION \
  --remove-env-vars=OCHAKAI_MODE
```

Terraform では、`terraform apply -var public_read_only=false` で、この順序の
まま両方を行う。

<a id="upgrades"></a>

## アップグレード

新しいイメージタグに変えるとアップグレードになる。マイグレーションは起動時に
自動で動く。先に、[changelog](../../CHANGELOG.md) と下のバージョンごとの注記を
読む。changelog には、破壊的変更に印があり、それぞれについて運用担当者が
することが書いてある。

```sh
gcloud run services update ochakai --region=$REGION \
  --image=$REGION-docker.pkg.dev/$PROJECT_ID/ghcr/na0fu3y/ochakai:<new-tag>
```

デプロイガイド §1 で作った Artifact Registry のリモートリポジトリが、新しい
タグを GHCR から取得する。取得したイメージは、上の
[サプライチェーン](#supply-chain)のコマンドで検証する。`:latest` は使わず、
バージョンを固定する。

Cloud Run のトラフィックを以前のリビジョンに戻しても、**データベースの
マイグレーションは元に戻らない**。マイグレーションは追加だけなので、古い
バイナリは新しいスキーマでも動く。

動いているサーバーのバージョンは、`ochakai whoami` の `version:` 行か、
`GET /api/v1/stats` の `version` で確かめる。`ochakai version` で出るのは
手元のバイナリのバージョンである。バージョンを返さない古いサーバーでは、
`version:` 行そのものが出ない。

web UI のバージョンは、見出しの右に出る。`serve` は UI を配信しないので、
ページを配ったビルドと `/api/v1` に答えているビルドは、常に別のプロセスで
ある。

- 二つが同じバージョンなら、番号が一つ出る。
- 違うときは、`UI …` / `API …` の両方が出る。下の一つ目の注意点に当たる
  状態で、ほかの場所には何も出ない。
- 片方しか分からないとき(バージョンを返さない古いサーバーや、`ochakai ui`
  と `serve-ui` 以外が配ったページ)は、分かったほうだけがラベル付きで出る。

アップグレードでは、次のことに注意する。

- **web UI は、API より前か、API と同時にアップグレードする。後にしては
  いけない。** 設計ドキュメント
  [0064](../spec/rest-stability.md)で、委譲用のヘッダーの名前が
  変わり、新旧両方を受け付ける期間は設けなかった。web UI の proxy が取り除く
  のは、自分のビルドが知っている名前のヘッダーだけである。0064 を含む API の
  前に古い web UI があると、新しい名前のヘッダーがそのまま通る。400 には
  ならず、誤った作成者で書き込みが記録される(issue
  [#418](https://github.com/na0fu3y/ochakai/issues/418))。Terraform module は
  常に API を先に適用するので、この変更をまたぐときは `webui_image_tag` を
  `image_tag` より先に進める(issue
  [#426](https://github.com/na0fu3y/ochakai/issues/426))。
- **`OCHAKAI_VERTEX_MODEL` / `OCHAKAI_VERTEX_LOCATION` /
  `OCHAKAI_VERTEX_PROJECT` / `OCHAKAI_EMBEDDING_DIM` を設定しているなら、
  アップグレードの*前*に `OCHAKAI_EMBEDDINGS` へ書き換える。** この四つは
  0.18.0 で使われなくなった(設計ドキュメント
  [0147](../spec/search.md#どこでどのモデルで埋め込むか))。
  - いまのリリースは、四つのどれかが設定されていると、その名前をログに出して
    起動しない(設計ドキュメント
    [0112](../spec/deployment.md#環境変数))。
    起動しないリビジョンにトラフィックは移らず、直前のリビジョンが応答を
    続ける。ログに出た変数を消す。
  - 0.18.0 以降で、この確認が入る前のリリースは、エラーを出さずに無視する。
    モデル、リージョン、幅は既定に変わり、それはログにしか出ない。幅が
    変わると、ベクトルテーブルは新しい幅で作り直されて空になる。幅が同じで
    モデルだけが変わると、古い行は残るが、検索はモデルで絞るので使われない。
    どちらの場合も検索は字句検索だけになり、順位が悪くなるだけなので気づき
    にくい。
  - `ochakai reembed` で直る。Vertex AI の呼び出しがベースの規模に応じて
    かかる。ベクトルは concept から作り直せるので、手で `DROP TABLE` する
    必要は無い(0147 §3)。
- **semantic search が使えるようになったり、モデルが変わったりしても、既存の
  concept の embedding は自動では作られない。** `ochakai reembed` を実行する。
  Vertex AI のトークンをベースの規模に比例して使う。
- **データベースを作り直すと、既定の埋め込みが変わる。** 設定に書いていない
  デプロイの既定は、ベースを作ったときに決まる(0147 §1.2)。export して新しい
  データベースに import し直すと、新しいベースになる。既定は
  `gemini-embedding-001`(サービスのリージョン)から
  `gemini-embedding-2`(`global`)に変わり、本文と検索クエリの送り先も変わる。
  送り先を変えたくないなら、移し替える前に `OCHAKAI_EMBEDDINGS` に
  `…/locations/<region>/publishers/google/models/gemini-embedding-001` を
  書いておく。

### バージョンごとの注記

- **0.9.0 より前から**: 0.9.0 より古いリリースは、すべて
  [retract](https://go.dev/ref/mod#go-mod-file-retract) されている。
  バージョンごとの注記(0.9.0 自身の破壊的変更を含む)は、このページから
  削除した。必要なら git の履歴で読める(`git log --
  docs/guides/operating.md deploy/cloudrun/README.md`)。一つだけ残す。
  **廃止された MCP OAuth コネクタサービスのデプロイに、このイメージを使っては
  いけない。** そのサービスは公開で呼び出せるので、非公開を前提にヘッダーを
  信じる API が、そのまま公開されてしまう。アップグレードせずに削除する
  (`gcloud run services delete ochakai-connector --region=$REGION`)。
