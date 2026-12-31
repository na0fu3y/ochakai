# 検証ループと利用測定

エージェントが下書きし、人が裁定し、使った結果が戻ってくる。この
**ループが回っているかを数で確かめられる**ようにする(G4)。数は推測せず、
台帳とイベントから数える。

## ループの三つの部品

1. **利用の測定**: 検索のヒットと取得を数える。
2. **検証の時効**: 書き手が宣言した `stale_after` を過ぎた concept と、
   内容が変わって検証が無効になった concept を、一覧で上に出す。
3. **再検証の優先順位**: 使った人・エージェントからの失敗報告で決める。

## 裁定と trust

- **裁定は二つ**ある。検証(`POST /api/v1/review/{id}` に `{"ruling":
  "verified"}`、CLI `ochakai verify`)と、理由を付けた削除(`DELETE` に `note`、CLI
  `ochakai delete --note`)である。どちらも REST・CLI・Web UI から行い、
  MCP からはできない。
- **draft への検証は、それを公開してから記録する**
  ([0157](../decisions/0157-verify-publishes-a-draft.md))。
  1. 文書の `status` の一行だけを `stable` に書き換え、検証者の編集として
     保存する。
  2. **その編集が保存した版を前提条件にして**検証を記録する。そのため、
     検証はいまの内容に対するものになる。

  `If-Match` の有無にかかわらず、公開と検証のあいだに他人の編集が入れば
  412 になり、検証は記録されない。検証者が見ていない内容が検証済みになる
  ことは無い。このとき公開する編集は残り、後から入った内容は未検証の
  ままである。
- stable と deprecated への検証は、文書も ETag も変えない。再確認しても、
  編集中の人の If-Match は無効にならない。
- **検証には、読んだ版を前提条件として付けられる。** `If-Match` を付けた
  検証は、その版がいまの版であるときだけ記録し、違えば 412 を返して何も
  記録しない([concurrency.md](concurrency.md))。draft では、その版が公開
  する編集の前提条件になり、違えば公開もしない。`If-Match` を付けなければ、
  stable と deprecated への検証は、そのときの内容に対するものになる。
- **検証できるのは、ポリシーのあるデプロイでは「承認」以上を付与された人だけ**
  である([identity.md](identity.md#付与)、[0177](../decisions/0177-verifying-is-its-own-grant.md))。
  一度でも検証された concept の削除も同じで、一度も検証されていない
  concept は、書ける人が削除できる。
- **裁定は一件ずつ行う。** 一度の操作で複数の concept を検証する方法は
  無い([0159](../decisions/0159-a-ruling-is-made-one-concept-at-a-time.md))。
- **裁定するのは人か、人が委任した確認ジョブ**である
  ([0160](../decisions/0160-ruling-is-a-tier-and-a-delegation.md))。
  - 委任するには、人がジョブの `process:` の身元を用意し、付与表
    ([identity.md](identity.md))で検証できる範囲(`may_verify`)を決める。
    その範囲がジョブの確認できる範囲になる。
  - ジョブの中身は CI の canary でも LLM でもよい。どちらの検証も
    `machine-confirmed` と読まれ、`human-reviewed` には決してならない。
  - `via` で人の名前を付けたジョブの検証は、その人の検証として記録される
    ので、委任には使わない。
  - デプロイ自身のエージェントは裁定しない
    ([architecture.md](architecture.md))。
  - リポジトリに入っている委任の例は、`examples/bigquery-catalog` の確認
    ジョブである。同期とは別の身元で動く。同期で内容が変わって検証が失効
    した公開済みの項目のうち、BigQuery と形が合うものだけを確かめ直す。
- **内容はどこから変わってもよい。** 書き手の編集でも、エージェントの
  draft でも、ソースへの追従でも、意味のある変更があれば、それまでの
  検証は失効する。配るものには必ずいまの段階と来歴が付く。
- **trust の段階は、いまの内容に対して有効な検証から決まる。** 有効とは、
  台帳の行の `at` が、内容の最後の意味のある変更(`generated.at`)以降で
  あることをいう。有効な行に人のものがあれば `human-reviewed`、ほかの行
  だけなら `machine-confirmed`、無ければ `unverified`(SPEC §5.3)。
  - 編集と move で検証は失効し、整形だけの書き込みでは失効しない。
  - verify は `GREATEST(now(), content_changed_at)` で記録する。
  - 台帳の行は消えない。export の `verified` には有効な行だけを書き
    ([okf.md](okf.md))、全体は `log.md` と `?history` で読める。
  - 有効な検証があれば、検索で一順位ぶん加点する。**失効や失敗報告で順位を
    下げることはしない。** フィードで上に出すだけである。
- **誤りと判断したものは、理由を付けて削除する。** 理由はリビジョンに載り、`log.md` には
  `**Reject**` として出る。理由は参考情報で、書き込みを止めるものではなく、
  削除された id には書き直せる。例外は MCP で、検証済みか deprecated だった
  concept の id には書けない([faces.md](faces.md))。削除された concept は
  検索にも一覧にも出ない。`deprecated` にはならない。使われなくなった知識を、
  読める形で残すときは、削除せず `deprecated` に編集する。
- **status は裁定ではない。** draft / stable / deprecated は内容の段階で、
  書き手が書く。MCP から書いた文書に status が無ければ、draft として書く。
  draft が stable になるのは、書き手が編集したときか、draft が検証された
  ときである。

## 四つのキューと、キューではない一つのフィード

| キュー | 一覧 | 空になる条件 |
|---|---|---|
| `drafts` | `ochakai list usage --status draft` | verify / 公開する編集 / 削除 |
| `failed` | `ochakai list failed` | 最後の失敗報告より後の verify |
| `stale_after` | `ochakai list stale_after` | 書き手が期限を宣言し直す編集 |
| `edited` | `ochakai list verified_at --trust unverified` | verify / 削除 |

四本とも、作業をすれば空にできる。

- `failed` は、`failed > 0` かつ未処理のもの(`verified_at` が無いか、最後の
  失敗の方が新しい)を返す。検証済みの concept の失敗を先に直してほしい
  ので、未検証の draft は最後に並べる。
- `stale_after` は、期限が今日(UTC)以前のものを、超過の大きい順に返す。
  **verify では空にならない。** 期限は書き手の宣言なので、サーバーは
  書き換えない。空にするには、編集で期限を決め直す。
- `edited` は、台帳に行があり、有効な行が無い concept を返す。MCP には
  キューの名前と数は無い(`stats` を載せないので)が、`list_concepts` に
  `sort=verified_at` と `trusts=[unverified]` を渡せば同じ一覧が得られる。
- `sort=verified_at` は、確認が古い順のランキングである。件数はベースの
  大きさと同じで 0 にできないので、キューには数えない。
- `sort=usage` と `sort=failed` は**直近 90 日の数**で並べ、同点なら生涯
  累積で決める。窓は `usage.recent` として応答に出る。
- `source=` は、`sources[].resource` の完全一致で引く逆引きである
  (フィードではない)。

## 利用測定

- 検索のヒットと取得は**メモリにバッファし、5 秒ごとに書く**。読み取りの
  処理の中では書き込まない。best-effort で、上限 20,000 件を超えた分は
  捨ててログに残す。read-only でも記録する(サーバー自身の観測なので)。
- **結果報告(`report_outcome`、REST `POST /api/v1/usage/{id}`、CLI
  `ochakai report`)は同期的に書く。** `worked` / `failed` と、一言の note を
  受け取る。
  - note は **2000 文字まで**で、Unicode のコードポイントで数える(日本語
    でも英語でも同じ長さを書ける)。超えれば 400 になり、何も記録しない。
    削除に添える note も同じ上限である。
  - `GET /api/v1/usage/{id}` は、note 付きの報告を新しい順に 10 件まで返す
    (REST・CLI・Web UI の詳細ページ)。
- 生のイベントは **180 日で刈り**、合計は残す。ほかの窓(90 日、`stats` の
  `days` の上限)は、この 180 日の範囲で決めている。

## 一致しなかった検索(ミス)

**どの concept の言葉にも一致しなかった検索**をミスとして記録する。字句
検索の一覧が空だったかで決める。ベクトルは必ず何かを返し、最低点の基準も
無いので、判定に使わない。

- 記録はサービス層の検索の一か所で行い、どの面からの検索も数える。一覧
  (検索語の無いもの)は数えない。呼び出し元に返る順位は変わらない。
- 入力された文字列の先頭 500 バイトを 180 日保存し、累計は取らない。
- `OCHAKAI_RECORD_MISSES=false` で止まる(既定 on)。`public` と `sandbox`
  では記録しない(誰か分からない相手の文字列を集めないため)。
- 意味検索では見つかったが、言葉が一致しなかった検索もミスに入る。直すには
  concept を書き足すか、既存の concept に `synonyms` を足す。どちらにするかは
  読んだ人が決める。

## `GET /api/v1/stats`

インスタンス全体の数を一回で返す。窓 `days`(既定 30、上限 180、超えは
400)を受け取り、**いまの状態**と**窓の中で起きたこと**を分けて返す。

| いまの状態 | 窓の中 |
|---|---|
| `concepts.total` / `.status` / `.trust` | `concepts.created` |
| `queues.drafts` / `.failed` / `.stale_after` / `.edited` / `.concepts` | `review.verifications` / `review.weekly` |
| `misses.recording` | `outcomes.worked` / `.failed` / `misses.count` / `.queries` |
| | `agent.turns.count` / `.good` / `.bad` |

- `outcomes` は、報告の数のほかに、窓の中で取得された concept の数
  (`concepts_used`)と、そのうち報告があった数(`concepts_reported`)を返す。
  検索結果に出ただけの concept は、使ったと数えない。
- `dropped` は、バッファが溢れたか、データベースに書けなかったために失った、
  利用のイベントとミスの数である。上の数は、この分だけ実際より少ない。範囲
  では絞らない。
- キューの数は、そのキューを一覧するフィードと同じ述語で数える。
- `queues.concepts` は、四つのキューのどれかに入っている concept の数である。
  期限の切れた draft のように二つに入るものも一つと数えるので、四つの数の
  合計とは一致しない。Web UI の「確認」の件数はこれで、一覧の行数と同じに
  なる。CLI は `--json` で出す。
- `status` と `trust` は語彙の全値を 0 込みで返す。
- `review.weekly` は、検証の台帳から数えた、今日から遡る 7 日ずつ 8 本
  (古い順)。まだ誰も検証していないベースでは返さない。Web UI の
  「利用状況」に、軸の無い小さな図として出る。
- `misses.recording` が false のとき、`count` と `queries` は無意味である
  (CLI は `-`)。`queries` は最大 10 件。
- `prefix` はミス以外のすべてを絞る(ミスには属する id が無い)。範囲を
  限られた呼び出し元には、自分の範囲だけを数えて返す
  ([identity.md](identity.md))。
- **`scope` は、何を数えたかを示す。** 数えた prefix の一覧で、管理者が
  `prefix` を渡したときも付く。欄が無ければバンドル全体を数えている。空の
  一覧なら、読める範囲が無い。
- 範囲を限られた呼び出し元には、`misses` を `withheld: true` で返し(0 件と
  いう意味ではない)、`agent.turns` は返さない。どちらも属する id が無く、
  渡すと他のチームの質問が見えてしまう。
- ほかに、このデプロイの情報として、`version`、`embedding`
  ([search.md](search.md))、`files`、`sandbox`、`agent.model` も返す。
- ロールアップは無く、すべてその場で数える。

`ochakai stats --exit-code` は、どれか一本でもキューが空でない間 **2** で
終わる(1 は失敗)。ochakai には通知もスケジューラも無いので、知らせが
要るときは、運用者の cron か CI からこのコマンドを実行する。

## エージェントの会話の記録

デプロイ自身のエージェントとの会話(turn)は、本人が消すまで残り、ループの
入力になる(SQL の結果は残さない)。答えへの 👍/👎 は、答えが使った concept への
人の結果報告になる([architecture.md](architecture.md))。

- ochakai 以外のエージェントも、`POST /api/v1/agent/turns` で turn を
  残し、`GET /api/v1/agent/turns` で読める。読めるのは質問した本人だけで、
  ポリシーの無いデプロイでも、`OCHAKAI_ADMINS` の管理者でも同じである。
  - 送るのは、質問(1,000 バイトまで)、読んだ concept の id(100 件まで。
    必須だが空でもよい)、提案した SQL(16 KiB まで)である。超えた分は
    切らずに 400 を返す。**答えの文と SQL の結果は受け取らない。**
  - 送った人が読めない id には、存在しない id と同じ 400 を返す。
  - 残すのは 180 日である。
  - どのエージェントの turn かは、来歴(`via`・`producer`)で分かる。
- 判定できるのは質問した本人だけで、一度だけである。👍 は、読んだ concept
  すべてへの `worked` になる。👎 は、指定した concept だけへの `failed` に
  なる。
- turn は export に載らない(ナレッジではなく、ループの入力なので)。

## やらないこと

- 自動の降格、status による出し分け、順位の減点。
- 配送・スケジューラ・閾値・抑制・時系列 API・キューの深さの時系列。
- 窓や形の長さの設定、減衰する列。
- ミスのフィード・検索・エクスポート・人ごとの内訳、報告者での逆引き
  (人の監視に使えてしまう)。ミスからの自動生成や名寄せ(LLM が要る)。
- 検索の後に何も取得されなかったことをミスとすること(呼び出しをまたぐ
  状態が要り、MCP は stateless である)。
- ベクトルの距離に閾値を置いてミスを数えること、ミスの数を二通り出すこと。
  閾値はモデルとベースによって変わり、数の意味が分からなくなる。
- 👍 を検証にすること。
- ほかのエージェントの答えの文を、turn で受け取ること(ナレッジにならない
  文が溜まる。会話を読み返す画面も、そのエージェントの側にある)。数えない
  ように頼むヘッダ(測る数を呼び出し元が選べてしまう)。
- 選んだ質問をエージェントにもう一度聞き、答えを前と比べること
  (決定 [0174](../decisions/0174-questions-are-not-kept-for-comparison.md))。
  答えを LLM に採点させること。
- turn の読み書きを MCP と CLI に載せること。
  無くて実際に困った人が出たら見直す。

## 関連

決定 [0155](../decisions/0155-export-the-verifications-that-stand.md)。
利用者向けの説明は [docs/loop.md](../loop.md)。
