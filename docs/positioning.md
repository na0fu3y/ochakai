# ポジショニング

「X を使えばいいのでは」への答えを一箇所に集めたページ。ochakai には
二つの顔があり、答えは顔ごとに違う。

**ナレッジの置き場としては、答えはたいてい「使えばよいし、両立する」
である** — ochakai はデータエージェントのコンテキストの一層であって、
ウェアハウスやカタログ、メモリ層やあなたのノートアプリの代わりではない。
主張しているのは、そのどれも埋めていない一つの枠である: *人が検証した
ナレッジを、それを使うエージェント自身が書き、すべてのクライアントに
一つの契約で配る。*

**データエージェントとしては、両立では逃げない。** ochakai は自分の
エージェントを持ち(既定は off、
[0142](design/0142-ochakai-carries-a-data-agent-that-does-not-rule.md))、
2026-09-25 にその目標を決めた — **それを入れたチームが、自分でデータ
エージェントを作らなくて済むこと**
([ROADMAP](../ROADMAP.md#where-the-data-agent-is-going))。ブラウザしか
持たない人が直接問う完成品であり、相手は Databricks Genie、Snowflake
Cortex Agents、BigQuery Conversational Analytics、Hex Threads である。
ここは正面から競合するので、下の「データエージェント製品」と「負ける
ところ」は、どこで勝てないかから書く。

このページは評価している人のためのものである。ochakai が断るものは
[README](../README.md#what-it-refuses) と
[ROADMAP](../ROADMAP.md#considered-and-deliberately-not-doing) にあり、
表面が小さいまま保たれる理由は [docs/surface.md](surface.md) にある。
以下で使う語彙はその**性質(P1〜P5)と目的(G1〜G5)**である。

## 一行で

semantic layer は revenue = `SUM(price)` だと教えてくれる。100 という
数字が良いのか悪いのか、この系列では前年比がプラスでも何の情報も無い
こと、同じ名前の `traffic_source` 列が二つあって別物であること、そして
この問いに対して誰かが sanctioned としたクエリが*その*一本であること
は、教えてくれない。ochakai はその後半を持ち、一つ一つに人の裁定を残し、
それを消費するエージェントが次の一つを書き戻せるようにする。自分の
エージェントを入れたデプロイでは、答えがどの concept に立ち、その concept
を人が確かめたかどうかを、答えそのものが言う。

## 外からの実測

上の前半 — 人が書いたコンテキストが精度を運ぶ — は、もうこのページの
主張ではなく公開された実測である。五つ挙げる。**どれも ochakai を測った
ものではない**(最初の四つは 2026-08-21、五つ目は 2026-09-22 に原典を開いて
確かめ、採取時点の数字のまま置いてある)。

- **ベンダー自身の数字。** Snowflake は Cortex Analyst について「agentic
  AI system に semantic model を組み合わせて実世界のユースケースで 90%+
  の SQL 精度」と書き、同じ内部評価セット(150 問)で GPT-4o の単発生成は
  「51% に急落した」と書いている([2024-08-29](https://www.snowflake.com/en/blog/engineering/cortex-analyst-text-to-sql-accuracy-bi/))。
- **人が書いた文書が検索に効く量。** Pinterest は「テーブル文書を埋め込み
  に入れない場合の検索ヒット率は 40%、文書に置く重みに比例して線形に上がり
  90% に達した」と報告している([2024-04-03](https://medium.com/pinterest-engineering/how-we-built-text-to-sql-at-pinterest-30bad30dabff))。
  A/B ではなく重みへの比例である、という形のまま引く価値がある。
- **切り分けた実験。** LinkedIn の SQL Bot は ablation で、ナレッジグラフ
  の構成要素が「4+(correct or close to correct)の割合を 9%(スキーマ
  のみ)から 48%(全部入り)へ上げる」と測り、寄与の大半は **example query
  とテーブル・カラムの記述**だったと書いている([arXiv:2507.14372](https://arxiv.org/abs/2507.14372)、2025-07)。
  同じ表は逆向きの結果も載せている — domain knowledge のレコードを足すと
  4+ の割合はむしろ下がり、論文は無関係なレコードが引き下げたのだろうと
  書く。**キュレーションは足せば効くのではない**という、この節で最も引く
  価値のある一行である。
- **ベンチマークと実環境の差。** Prosus(Toqan)は ProLLM リーダーボードで
  「上位モデルは Stack Overflow データに対する SQL の acceptance が
  85–90%」としたうえで、テーブルが 2 つを超える用途での out-of-the-box の
  text-to-SQL は「25% 未満から始まった」と書く([2024-09-10](https://medium.com/prosus-ai-tech-blog/just-ask-data-insights-for-everyone-a21057d24263))。
- **置き方と門を切り分けた実験。** EvoOntology(中国人民大学、
  [arXiv:2609.15779](https://arxiv.org/abs/2609.15779)、2026-09)は
  データエージェントの前に置く意味層を MCP サーバーにし、エージェントの
  軌跡から型付きの編集を提案して、検証セットで親と比べて上がったものだけを
  採る。この枠に当たる結果が三つある。**同じ中身をプロンプトに静的に前置
  すると、層が無いときをむしろ下回ることがあり**(DDR-Bench の
  Trajectory-Wise で Claude-Sonnet-5 が −15.0)、ツールで引かせると六つの
  バックボーンすべてで上がった(平均 +17.8)。**育てるループから門 —
  親と候補の対比較 — を外すと最も大きく落ち**(−11.2)、次に効いたのは
  失敗を中身の問題か見せ方の問題かに振り分ける段だった(外すと −6.3)。
  中身で最も効いたのは語を列に結ぶ対応づけと、観測した値の分布のような
  根拠の記録で(外すと −13.4 と −8.7)、定義の散文だけではなかった。
  著者自身が自分の実装を測った数字で、ここでは再現していない。

最初の四つが揃って言っているのは一つのことである — 精度を運んでいるのは
モデルではなく、人が書いたコンテキストのほうである。**そしてどれも、それを
どこに置くべきかは言っていない。** LookML でも semantic model でも wiki でも
同じ数字は出るはずで、上の四つはどれもその形で持っている。

五つ目だけが置き方について言う — 丸ごと前置するより引かせるほうがよく、
採る前に比べる門がループのいちばん重い部品である。ochakai は前者をすでに
その形で持っている(想起フックが差し込むのはポインタ行だけで、本文は
エージェントが search → get で取る。[0145](design/0145-four-faces-and-an-answer-that-shows-its-result.md) §4)。
後者の比べる一手は利用者の手順に置いてあり
([最初のひと月](guides/onboarding.md) §3)、**育てるループそのものも
クライアントの側に採った** — 答えられなかった問いと失敗報告を束ね、
見せ方・中身・構造に振り分け、根拠のある候補だけを一件ずつ書いて前後を
比べる [棚卸しの skill](../examples/claude-code/bundle/skills/ochakai-triage.md)
である。あちらでも LLM が走るのは層を**書く**エージェントの側で、MCP
サーバー自体は引かれたものを返すだけなので、形は同じである。ochakai の
検索と読みに LLM は入らない([0142](design/0142-ochakai-carries-a-data-agent-that-does-not-rule.md))。

**変えたところは三つある。** 門を二段にした — 比較(検索が悪化しないか)は
残すかどうかだけを決め、採るかどうかは人が裁定する。あちらの門は検証
セットの点数だけだが、ochakai が配るのは人が確かめたことそのものなので、
比較が通っても検証の印は付けない。次に、**ツールの層は育てない**。あちらの
改善の 57% はエージェントに見せる関数と説明を書き換える層から来ており、
これは差し出しているものである — ochakai の MCP はすべてのクライアントに
同じ一つの契約で配られるので、デプロイごとには動かさない。デプロイごとに
動かせる見せ方(`synonyms` と説明)だけがループに入る。最後に、あちらは
バックボーンごとに別の層を育て、他のバックボーンに移すとどの組でも 6.6
以上落ちると測っている。ochakai は一つのベースをすべてのクライアントに
配るので、特定のモデルに合わせて育てる道は取らない — 合わせた分は、次に
繋いだクライアントが払う。

**2026 年に出た社内エージェントの報告は、置き方の次の問い — 誰が書くか —
で割れた。** 四つ挙げる(2026-09-25 に原典を開いて確かめた。どれも
ochakai を測ったものではない)。

- **Anthropic** の分析エージェントは、skill(必要なときに読む markdown の
  フォルダ)が無いと正答が「21% を超えなかった」のが、足すと集計で 95% を
  超えた。**同じ報告は、過去の数千のクエリを生のまま引かせても精度は
  1 ポイント未満しか動かなかった**と書き、クエリは構造化した文書に蒸留し直して
  いる。Claude が下書きはするが、キュレーションと所有は人が持つ
  ([2026-06-03](https://claude.com/blog/how-anthropic-enables-self-service-data-analytics-with-claude))。
- **OpenAI** の社内データエージェントはコンテキストを六層に分ける —
  テーブルの使用状況(スキーマ・lineage・過去のクエリ)、人の注釈、
  Codex がコードから導いた定義、Slack や Notion の社内知識、メモリ、
  ウェアハウスへのライブクエリ。**人がキュレーションするのは六つのうち
  注釈の一層だけ**で、メモリは利用者の訂正を保存するかを会話の中で訊く
  形である。正解の SQL を人が書いた問いの組で回帰を測る
  ([2026-01-29](https://openai.com/index/inside-our-in-house-data-agent/))。
- **Vercel** の d0 は専用ツールの 80% を消して bash 一本でファイルを読ませ、
  成功率を 80% から 100% に、手数を約 12 から約 7 に減らした。そして
  「semantic layer が既に良い文書だったから効いた」と書く
  ([2025-12-22](https://vercel.com/blog/we-removed-80-percent-of-our-agents-tools))。
  ツールを増やすより、よく書かれた層を読ませるほうが効く、という形である。
- **Snowflake** の Cortex Sense は逆側に立つ。過去のクエリ・変換ツールの
  モデル・BI のメトリクスから**自動で**文脈を掘り、難問セットで 24.1% を
  86.3% に上げた。**そして初期の社内評価セットで、手でキュレーションした
  semantic view に並び、定義が古びたところと view の無い領域で前に出て、
  人を 10 ポイント上回った** — 効いたのは最近のクエリ履歴だという
  ([2026-06-30](https://www.snowflake.com/en/blog/enterprise-ai-agents-grounded-context/)、
  社内の数字)。

**四つは精度を運ぶのがコンテキストだという点で揃い、誰が書くかで割れる。**
Anthropic と Vercel は人が書いた層が効くと言い、過去のクエリは Anthropic
では効かず Snowflake では効いた。二つは測った対象も問いも違い、ここでは
どちらも再現していない。**ochakai は前者に賭けている**が、後者の数字は
ベンダー自身が出した、人の手を上回ったという実測であり、軽く扱ってよい
ものではない(下の「負けるところ」)。

このページが扱うのはその次の問い — 誰が確かめたか、どのクライアントに配れるか、
間違いだと分かったときにどこへ戻すか — であり、外からの実測は ochakai の
証拠ではなく、**この枠が空いていることの証拠**である。

## 隣人たち

| 比較対象 | あちらが持つもの | あちらが持たないもの | 判定 |
|---|---|---|---|
| **[Google Cloud Knowledge Catalog](https://cloud.google.com/products/knowledge-catalog)(旧 Dataplex)** | 同じ Google Cloud の IAM、立てるものが無いこと、自動収集、lineage、品質、用語集、Gemini が生成する説明と example query、Context API と remote MCP | 人の裁定が中核であること、却下の理由が履歴に残ること、OKF での丸ごとの出口、収集ではなくキュレーションであること、**一つのテーブルに二つ目の読み方を並べられること** | 同じ雲で正面から重なる — 下記参照 |
| ウェアハウス native の semantic layer(dbt MCP、Cube、Lightdash、Snowflake Semantic Views、Databricks Metric Views)と、その標準([Apache Ossie](https://github.com/apache/ossie) — 旧 OSI) | メトリクス定義、ディメンション、コンパイルされた SQL。Snowflake は上に Business Ontology(owner・承認状態・用語集、public preview 前)を置く | 解釈、書き戻し、ウェアハウスをまたぐもの、承認されていないものを段付きで配ること、誰がいつ確認したかの台帳 | 両立 — 下記参照 |
| 「コンテキスト層」になったカタログ(OpenMetadata、DataHub、Atlan) | 技術メタデータ、リネージ、オーナーシップ、大規模な収集 | キュレーションされた側が OSS であること — 解釈とレビューループは商用ティアに置かれがち | 両立、あるいは既に運用しているなら ochakai の代わりになる |
| エージェントのメモリ層(mem0、Zep / Graphiti、Letta、[MemPalace](https://github.com/mempalace/mempalace)、[remnic](https://github.com/joshuaswarren/remnic)) | ユーザーごと・エージェントごとの記憶、自動抽出・自動注入、チームで共有する形。**MemPalace は書き込みに LLM を使わず、Letta はメモリが git 管理の markdown + frontmatter、remnic は人の承認の門と provenance と訂正ループを持つ** | 認証された呼び出し元を観測する台帳としての裁定、secret を置かないこと(remnic は bearer token) | 両立 — 下記参照 |
| 自分の文書に対する RAG | 他の理由で書かれた文書からの断片 | 単位としてのレビュー済みの主張、provenance、著者の向き | 両立 |
| **データエージェント製品**([Genie One / Ontology / Agents](https://www.databricks.com/blog/introducing-genie-one-genie-ontology-and-genie-agents)、Cortex Agents + [Cortex Sense](https://www.snowflake.com/en/blog/enterprise-ai-agents-grounded-context/)、[BigQuery Conversational Analytics](https://docs.cloud.google.com/gemini/docs/conversational-analytics-api/data-agent-system-instructions)、[Hex Threads](https://learn.hex.tech/docs/explore-data/threads)) | 完成したエージェント — チャートと表、Slack / Teams / モバイル、スケジュールと行動、初日から答える自動収集の文脈、その中の検証済みクエリ | 人の裁定を台帳に残す根拠、却下の理由、OKF での丸ごとの出口、他のクライアントへ同じ中身を配ること | **正面から競合する**、そしていまは機能で負ける — 下記参照 |
| FDE 型オントロジー([Palantir Foundry Ontology](https://www.palantir.com/docs/foundry/ontology/overview)) | 組織のデジタルツイン — オブジェクトとリンク、Action と write-back、ライブデータへの接続、プラットフォーム内のガバナンス | 出口(オントロジーはプラットフォームのもの)、FDE 無しの立ち上げ、テナントごとの安価なセルフホスト | 約束は同じ、買い方を拒む — 下記参照 |
| OSS の「Palantir 代替」([semantica](https://github.com/semantica-agi/semantica)) | 数十ソースの取り込みと自動抽出、ポリグロットなグラフ・ベクトルストア、OWL/SHACL、PROV-O、エージェントの決定の因果記録、セルフホスト | 人の裁定が中核であること(decision の記録は verify ではない)、secret-zero、単一形式の往復、キュレーションが買う小ささ | 約束の語彙は重なる、軸が違う — 下記参照 |
| ローカルファーストのデータワークスペース([helix-foundry](https://github.com/HelixDB/helix-foundry)) | コーディングエージェントに任せる導入、SaaS とデータベースのコネクタ、ソースをまたいで決定的に提案されるオントロジーと一度の確認、実行した SQL とスナップショットの引用つきの答え、ローカルのモデル | チームと、誰が確かめたかの記録(アカウントが無い)、secret を置かないこと、OKF での丸ごとの出口 | 同じ No FDE を狙い、払うものが違う — 下記参照 |
| グラフ DB ネイティブのオントロジー基盤([NebulaGraph](https://nebula-graph.io/posts/ontology-and-graph-databases-enterprise-ai-from-theory-to-production-reality)、Neo4j + GraphRAG) | 型システムと書き込み時のスキーマ強制、型間のリレーション制約、数十億ノードへのスケール、多段トラバーサルとグラフアルゴリズム | 検証のループが中核であること(あちらでは成熟モデルの最終段)、markdown での出口、キュレーションされた規模が買う単純さ | 規模が前提から違う — 下記参照 |
| **日本で比べられるもの**(BigQuery の会話型分析、primeNumber COMETA、Quollio、DataCurrent OwnSight Agent、Markdown 用語集を Claude Code に読ませる社内の運用) | 東京での保存と処理、承認した集計を「認証済み」にする流れ、国内の伴走と日本語の解説、立てるものが無いこと | 誰がいつ確かめたかの台帳、配るときの段、OKF での丸ごとの出口、セルフホストの OSS | 代替と需要の両方がある — 下記参照 |
| **OKF ネイティブのローカルツール群と、MCP サーバー付きの markdown vault**([okf-skills](https://github.com/scaccogatto/okf-skills)、[okfcli](https://github.com/okfcli/okf)、[serradura/okf](https://github.com/serradura/okf)、[kaut](https://github.com/yurgeno/kaut)、LLM Wiki 系の [llm-wiki-compiler](https://github.com/atomicstrata/llm-wiki-compiler)、Obsidian、ノートの git リポジトリ) | 同じ OKF v0.2 の markdown + frontmatter、リンク、ローカルな所有、エージェントが読み書きすること、一部は draft キューと書き込みの門、**一部は rationale 付きの approve / reject の記録**([KL4A](https://github.com/CogniSwitch/KL4A)) | 認証された呼び出し元を**観測**する台帳としての検証(あちらの `verified` は誰かがタイプした一行である)、outcome と miss の計測 | 両立 — 下記参照 |

### Google Cloud Knowledge Catalog(旧 Dataplex)

*同じ雲の上で正面から重なる。多くのチームには、これで足りる。*

このページで最も重要な隣人である。理由は機能ではなく足場で、他のどの
隣人とも違って**同じ Google Cloud の IAM の上に立つ**。ochakai の
secret-zero(P5)は Cloud Run IAM と Cloud SQL IAM で無設定に買われて
いるが、あちらは立てるものが何も無い — プロジェクトで API を有効にすれば
済み、Cloud Run も Postgres も月 $10 も要らない。Claude Code から使える
こと(G2)も、`https://dataplex.googleapis.com/mcp` のリモート MCP
サーバー(OAuth 2.0 + IAM、read-only と read-write のスコープ)が同じ
ように満たす。**失格要件で落とせない隣人はここだけである。**

持っているものは多い。2026-04-10 に Dataplex Universal Catalog から改名し
([overview](https://docs.cloud.google.com/dataplex/docs/introduction))、
BigQuery ほかからの自動収集・lineage・データ品質・ビジネス用語集を GA で
持つ。その上で Gemini が説明と関係と **example query** を生成し、semantic
search と Context API と MCP でエージェントへ配る([AI agents 向けの
解説](https://docs.cloud.google.com/dataplex/docs/ai-overview))。そして
発表([2026-04-23](https://cloud.google.com/blog/products/data-analytics/introducing-the-google-cloud-knowledge-catalog))は
**verified queries and semantic guardrails**(Preview)を挙げている —
幻覚した join を検証済みのクエリで置き換えるという、ochakai の
`Attested Computation` と同じ問題である。ここは「両立」で逃げられない
(この節の事実は 2026-08-25 と 2026-09-03 に原典を開いて確かめた)。

**そして 2026-08-27 から、あちらは OKF を読む。** リポジトリの `kcmd push`
が OKF v0.2 のバンドルを concept ごとの Entry(`okf-bundle`)と二つの
aspect — 本文と、`verified` / `stale_after` / `generated` / `attester` /
`sources` / `status` を含む 13 欄の `okf` — に写し、`LookupContext` が
エージェントに YAML で配る
([発表](https://cloud.google.com/blog/products/data-analytics/scale-okf-bundles-across-an-organization-with-knowledge-catalog))。
`ochakai export` のバンドルはその入口の形をしている(下の「export は
第三者の検証器を通る」)。**あちらが写すのは主張である**: `verified` は
文書の frontmatter から写され、カタログ自身は検証を行わず、行為者の
identity で記録もしない — ochakai が import で `x-ochakai-received` に置くもの
(0009 §3.2、0046 §2.2)と同じ扱いで、逆向きも同じである。Knowledge
Catalog から来た `verified` を ochakai は裁定として読まない。OKF への
書き戻し、レビューキュー、却下、outcome の報告は記事に無い。concept が
一つずつ Entry になるので、下で言う「二つ目の読み方」は OKF 経由なら並ぶ。

違いは軸である: **あちらは生成して昇格させ、こちらは人が裁定する。**
起点は機械で、data steward の仕事はあちらの use case の言葉で「AI が
生成したメタデータをレビューし、キュレーションし、昇格させる」ことで
ある。ochakai の起点は人か、人の裁定を待つ draft を書くエージェントで
あり、**却下は理由ごと履歴に残る**(G4、[ループ](loop.md)) — 次の
書き手が読めるところに残るのであって、読ませる強制力は無い
([0135](design/0135-a-rejection-is-a-deletion.md) §3)。「誰がいつ確かめたか」は status ではなく別立ての
台帳であって([0065](design/0065-identity-and-provenance.md))、監査ログは
その代わりにならない。出口も向きが違う: メタデータは Cloud Storage へ
export して BigQuery から読めるが、形式はカタログのものであって、丸ごと
出て丸ごと戻る OKF v0.2 バンドルではない(P2・P3、
[0075](design/0075-the-bundle-is-the-address-space.md))。収集で
はなくキュレーションであることの意味は、下の「コンテキスト層としての
カタログ」と「OSS の『Palantir 代替』」の二節が言うとおりである。

**変更履歴は 2026-12-21 に Preview で入った**
([Metadata change history](https://docs.cloud.google.com/knowledge-catalog/docs/about-change-history)、
2026-12-22 に確かめた)。エントリや aspect の作成・更新・削除を、誰が・いつ・
どの欄を変えたかと差分で残し、著者や時刻で絞り込め、コンソールから欄の単位で
差し戻せる。保持は 30 日で固定、変更の理由を書く欄は無く、用語集は対象外で
ある。ochakai の履歴は、期限なしに版ごとの文書全体を持ち、却下の理由も残る。
過去の版への差し戻しは文書の単位で、編集画面で読んでから保存する。著者での
絞り込みと欄単位の差し戻しは、こちらに無い。

**そしてもう一つ、形そのものが決めている違いがある: あちらの単位は
テーブルのスロットで、こちらの単位は文書である。** BigQuery のテーブルには
system entry が一つ自動で建ち、自動で入る required aspect は編集できない
— 足せるのは optional aspect だけで、しかも
[**エントリレベルでは aspect type ごとに最大一つ**](https://docs.cloud.google.com/dataplex/docs/enrich-entries-metadata)
であり(列ごとには複数持てる)、付け直しはその aspect の中身を置き換える。
つまり同じテーブルについて**二つ目の読み方を並べて置けない**。部門ごとに
違う解釈も、まだ裁定されていない draft も、置くには aspect type をもう
一つ作るか自分の entry group に並行の custom entry を建てるかで、どちらも
書くことではなくモデリングである。ochakai の単位は id を持つ文書で、
`resource` は鍵ではなく欄だから、同じテーブルを指す concept は何本でも
並ぶ — それぞれが自分の著者・検証状態・履歴を持ち、draft は verified の
隣に住み、却下されたものは理由ごと履歴に残る。**キュレーションが単位を
文書にする理由がここにある**: 一つの資産についての知識は、一つの値ではない。

**名前は紛らわしかったが、2026-08-14 に規格は自分のリポジトリを持った。**
OKF の SPEC と参照バンドルは
[GoogleCloudPlatform/open-knowledge-format](https://github.com/GoogleCloudPlatform/open-knowledge-format)
にあり、ochakai の型語彙はその参照バンドルに合わせてある
([0036](design/0036-okf-schema-first.md))。それまで置かれていた
`knowledge-catalog/okf` は、その README 自身が「凍結スナップショットで
保守しない」と書く写しである。製品としての Knowledge Catalog はこの節の
隣人であり、規格はもう競合と名前を共有していない。

**見直す条件を書いておく**: verified queries が Preview を出て、かつ
「この一本を誰がいつ確かめたか」を単位ごとに持ち、丸ごと持ち出せる形が
付いたとき。2026-08-27 で前半は主張としては満たされた。残るのは、
カタログ自身が裁定を行為者の identity で記録すること、却下が理由ごと
残ること、丸ごと OKF に戻ることの三つで、そうなればナレッジの置き場が
Google Cloud の中で足りるので、BigQuery 一本のチームに対して ochakai が
言えることはほとんど残らない。2026-09-12 のリリースノートまでに増えたのは
dbt Core / MetricFlow の import(Preview、08-26)と data domains(Preview、
09-07)で、verified queries は Preview のまま、三つのどれも動いていない。

### ウェアハウス native の semantic layer

メトリクス定義については最も近く、2026 年にはウェアハウスがそれを
スキーマオブジェクトとしてネイティブに持つようになった。単一ウェア
ハウスの世界では、その半分はあちらのものであり、ochakai の `Metric`
concept は冗長である。残るのは semantic model の YAML に収まらない
すべて — ベースライン、注意書き、しきい値、誰かが sanctioned とした
クエリ、そしてウェアハウスをまたぐナレッジである。ochakai が SQL の
生成をやめたのは意図した決定であり
([0070](design/0070-what-was-retired-and-why.md) §3)、エージェントが
必要とするのは検証済みのクエリとその周りの注意書きだからである。

**その層は 2026 年に標準を持った — [Apache Ossie](https://github.com/apache/ossie)
(incubating、旧 Open Semantic Interchange / OSI)である。** Snowflake・
dbt Labs・Salesforce ほかが始め、Apache Software Foundation に寄贈されて
Incubator に入った(Apache-2.0)。標準化するのは**定義の層**で、
2026-08 に読んだ `core-spec/spec.yaml`(`0.2.0.dev0`、draft)の
トップレベルは `semantic_model` / `datasets` / `fields` / `metrics` /
`relationships` / `dialects` / `datatypes` である。**その `0.2.0.dev0` は
リポジトリの中の開発版で、リリースされた版は v0.1(2026-01-27)だけ
である** — GitHub release は一つも無い(2026-09-12)。

**ochakai はこれと競合しない。同じ境界の反対側に立っている。** 上の
「一行で」がその境界そのものである — Ossie が一つの綴りに揃えるのは
revenue = `SUM(price)` の側で、ochakai が持つのは 100 が良いのか悪いのか
の側である。決定的なのは、その `spec.yaml` に **provenance・検証・trust・
鮮度・誰が書いたか を運ぶ構造が無い**ことで、あるのはベンダーごとの
`custom_extensions` だけである。つまり OKF が中核に置いているもの —
誰が書き、誰が確認し、いつ古びるか([0065](design/0065-identity-and-provenance.md)・
[0141](design/0141-a-miss-is-read-off-the-words.md))— は Ossie の枠の
外にあり、**二つは同じものを二通りに言っているのではない**。重なって
いないから、両方置ける。

**いま実装はしない。** これは立場の表明であって計画ではない。Ossie を
読み書きすることは OKF の横に第二の形式を持つことであり、P3 がそれを
断っている。ウェアハウス側の semantic model を ochakai の `Metric`
concept に投影したいなら、その形は既にある — 自分のサービスアカウントで
動く普通のクライアント([例](../examples/bigquery-catalog))であって、
ochakai が持つコネクタではない([0142](design/0142-ochakai-carries-a-data-agent-that-does-not-rule.md) §2)。
**見直す条件は書いておく**: Ossie が incubating を出て、かつ「この定義を
人が確認した」を core が運ぶようになったとき。そのときは重なりが本物に
なるので、OKF との対応を書く価値がある。2026-09-12 の時点で、その方向の
提案は Discussion #267(モデルごとに `verified` / `inferred` / `proposed` の
evidence grade を置く外部キット)が一つあるだけで、maintainer の返信は無い。

**この層は、誰が確認したかを持ち始めた(2026-11-04)。** Snowflake は
2026-11-03 に Business Ontology を発表した
([発表](https://www.snowflake.com/en/blog/business-ontology-context/)、
public preview は「soon」で、まだ触れない)。semantic view の上に置く
定義の層で、用語ごとに **owner・承認状態・ドメインの範囲・同義語・
関連する用語・意図した変種**を持ち、計算している semantic view の
メトリクスへ結び付ける。AI の提案と import した用語集は draft で、
owner が承認したものだけがエージェントに配られ、推論した文脈
(Cortex Sense)と衝突すれば承認済みの定義が勝つ。上の表が semantic
layer に無いと書いていた「用語集」と「誰が確認したか」は、Snowflake の
中ではもう言えない。**違いとして残るのは四つである。**

- **関門か、段か。** あちらは承認されていないものを配らない。ochakai は
  全部を、いまの段と来歴を付けて配り、人の裁定と委任された確認ジョブを
  `human-reviewed` と `machine-confirmed` に言い分ける
  ([0160](decisions/0160-ruling-is-a-tier-and-a-delegation.md))。
- **台帳と却下の理由。** 発表が言うのは owner と承認状態という**いまの
  状態**までで、誰がいつ承認したかの履歴と、却下の理由には触れていない。
- **出口に承認が乗るか。** Ossie と RDF で concept・定義・関係を出し入れ
  できるが、owner と承認状態が載るかは書いていない。上の見直す条件は、
  これでは満たされない。
- **一つのプラットフォームの中。** 承認の権限は Horizon Catalog が決め、
  配る先は Snowflake のエージェントである(外のエージェントは MCP で
  semantic view を引ける)。

逆に、**import した定義を draft として受け、人が承認して初めて効かせる**
という形は、ROADMAP の Next が二番目に置いている「Ossie・dbt・semantic
view を draft の材料として読む」と同じである。ベンダーが同じ形を選んだ
ことは、その項目を進める理由になる。

**そして Ossie は、道具どうしが定義を渡す形になった(2026-11-13)。**
Hex の CLI は Ossie のモデルを Hex の semantic YAML に変換し
([changelog](https://learn.hex.tech/changelog)、2026-10-22)、
[WrenAI](https://github.com/Canner/WrenAI) は v0.17 で Ossie に書き出す。
[NVIDIA Auto Ontology](https://github.com/NVIDIA/auto-ontology)
(Apache-2.0、Postgres + pgvector)はウェアハウスを調べて draft を作り、
人が名前・説明・SQL を certify し、Ossie で出し入れし、MCP は読み取り
だけに絞っている — 形はこの枠に最も近い新顔だが、誰がいつ certify したか
の記録はリポジトリに書かれていない。一方で規格そのものは動いていない —
`spec.yaml` は `0.3.0.dev0` の draft、GitHub release は無く、owner・
certified・provenance を運ぶ欄は ROADMAP の将来項目にとどまる。上の見直す
条件は満たされていない。**読み手が増えたことが変えたのは、draft の材料と
して読む価値のほうである** — ROADMAP はこの日、その項目を四番目から二番目
に上げた。

### コンテキスト層としてのカタログ

Google 純正のそれは上の節が単独で扱う。ここはそれ以外である。

意図の上では最も近く、正直なリスクでもある: MCP サーバー付きのカタログ
を既に運用している組織は、それで十分だと考えるのが妥当である。ochakai
の構造上の違いは、解釈のナレッジとレビューループが商用ティアではなく
**オープンソースの中核**であること、そして収集ではなくキュレーション
であること — コネクタも取り込みも無く、量より信頼の密度である。カタログ
を持たないチームには単独で立ち、持つチームにはエージェント向けの検証済み
層としてその隣に立つ。カタログの投影は自分のサービスアカウントで動く
普通のクライアントであって([例](../examples/bigquery-catalog))、
ochakai が持つ資格情報では決してない。

**「商用ティア」には例外が付いた(2026-09-12)。** Lightdash は verified
content を GA にし、chart・dashboard・**AI エージェントの回答**に一つの
verified を置く — バッジは誰がいつ確かめたかを出し、`lightdash download`
の YAML に検証のメタデータが載り、エージェントは verified を先に引く
([docs](https://docs.lightdash.com/guides/verified-content))。単位は
チャートと回答であって定義の読み方ではなく、OSS 版で使えるかは確かめて
いないが、「レビューは商用ティア」はカテゴリ全体には言えなくなった。
**同じ棚に、軸が反対の新顔も並んだ。** [ktx](https://github.com/Kaelio/ktx)
(Apache-2.0)は「data agent 向けの実行可能な context layer」を名乗り、
ウェアハウスの introspection と LLM の編纂で wiki markdown と YAML の
semantic layer を作って CLI と MCP で配る — ochakai が断っている二つ、
LLM に知識を編纂させることとサーバーで SQL を実行することを、どちらも
中核に置く。ochakai が同じ
問題に置いた答えは、編纂の出口を OKF で import すること
(下の LLM Wiki の実測)であって、編纂そのものではない。

**エージェントの痕跡を curator に返す形が、この棚に揃った(2026-11-13)。**
Fivetran の Context Layer(2026-09-16 発表、限定プレビュー)は Notion・
Confluence・Salesforce・dbt を取り込んでウェアハウスに表として書き、
エージェントのセッションを答え・根拠の SQL や文書・置いた仮定ごと書き
戻して、curator に自信の低い答えと穴を見せる
([発表](https://www.fivetran.com/blog/announcing-fivetran-context-layer))。
DataHub Cloud 2.3 は Context Evals を持ち、エージェントの変更は提案として
出す一方、MCP の `save_document` / `update_document` で文書を直接書き
換えもできる([release notes](https://docs.datahub.com/docs/managed-datahub/release-notes/v_2_3_0))。
**痕跡を返す半分は ochakai の `report_outcome` と答えの無かった問いと
同じ形であり、取り込みと直接編集の半分は ochakai が断っている側である** —
エージェントの書き込みは draft のままで、裁定だけが段を上げる。

### エージェントのメモリ層

*メモリ層は起きたことを覚え、ochakai は正しいことをキュレーションする。*
一行目は今も立つ。**その下にこの節が長く書いていた三つの前提は、崩れた**
(2026-09-05 に原典を開いて確認)。

- **「あちらは LLM で抽出する」はカテゴリ全体には言えない。** MemPalace は
  書き込み時の LLM 呼び出しがゼロで — 分類も分割も正規表現と語彙スコア、
  本文は逐語で保存する — その姿勢のまま LongMemEval R@5 96.6% を公表して
  いる。批判論文はその数字を再現できるとしたうえで、効いているのは逐語
  保存と既定の埋め込みであって階層の比喩ではないと書く
  ([arXiv:2604.21284](https://arxiv.org/abs/2604.21284))。**書き込みに
  LLM を使わないことは、もうこの節の差別化ではない。** ochakai が LLM に
  裁定させない理由 — 人の検証への信頼の根拠
  ([0142](design/0142-ochakai-carries-a-data-agent-that-does-not-rule.md))— は
  変わらないが、理由と差別化は同じものではない。
- **「記憶は個体に属する」も言えない。** MemPalace は共有ハブを、Letta は
  クラウドの共有メモリと git のリモートを、mem0 は `app_id` / `org_id` の
  スコープを持つ。
- **「誰もレビューしない」も一律には言えない。** Letta の dreaming は提案を
  適用前に通す門を任意で持ち、Zep は ABAC と保持期限と全リクエストの
  監査証跡を売っている。**ただし門の中身は分かれる**: Letta の設定名は
  "Agent reviews before applying" で、見直すのはエージェント自身であって
  人の承認は要らない。**人が承認する門を持つのは、この並びでは
  [remnic](https://github.com/joshuaswarren/remnic) だけである** — と
  2026-09-05 に書いたが、**2026-09-12 には「OSS で markdown-native の中では」
  と狭めなければならない**。商用の [Memco](https://www.memco.ai/) は承認した
  人を lesson ごとに記録し、TencentDB Agent Memory の Team Memory
  (2026-08-13)は項目に owner / version / status を持って「レビューしてから
  共有する」と言い、Databricks Genie は memory confirmation prompts
  (Beta、2026-09-10)でエージェントが提案した事実を人に確認させる。
  どれも出口を持たず、outcome を承認者に紐づけて数で持つものは見ていない。

**残る差は一つに絞れる**: 裁定が**インスタンス自身の観測**として台帳に残り、
その行が**認証された呼び出し元**を名指すこと
([0075](design/0075-the-bundle-is-the-address-space.md) §3.1)。人が確かめた
のか機械かは、その台帳から導かれる tier が言い分ける — 中核に置いているのは
`human-reviewed` の側である
([0141](design/0141-a-miss-is-read-off-the-words.md) §2.4)。mem0 の
history は old / new と `user_id` を持つが行為者の名前を持たず、feedback
(POSITIVE / NEGATIVE / VERY_NEGATIVE と理由)は蓄えて自社のチューニングに
使うもので、人が読む面が無い。**mem0 自身の 2026 年の報告が、誰が記憶を
検査できて・いつ消えるかは application-layer の未解決事項だと書いている。**
ochakai は人の裁定の後ろにあるチーム共有のナレッジであり、却下は理由ごと
リビジョンと `log.md` に残る — ただし**それが次の提案を止めるわけではない**。
却下を削除にしたとき、塞ぐことはしないと決めている
([0135](design/0135-a-rejection-is-a-deletion.md) §3)。

**形も近づいた。** Letta は 2026-02 にメモリを git 管理の markdown +
YAML frontmatter に作り直した(MemFS)— `system/` の下だけが毎ターン
system prompt に載り、残りはファイル木だけ見せて必要なときに読ませる。
OKF バンドルと同じ形であり、この節と下の vault 節の境目は消えつつある。

あちらから学ぶ価値があるのは記憶の品質ではなく人間工学のほうである:
本当の強みは、エージェントが覚えようと*決める*必要が無いことである。
ochakai は Claude Code の[フック](../examples/claude-code)でそれに
答える — 想起も書き戻しも習慣ではなく仕組みとして、しかも LLM 無しで。
**期限切れの扱いは、そこで分かれる。** mem0 は期限の切れた記憶を既定で
検索から隠すが(`show_expired` で戻せる)、ochakai の期限切れは「間違い」
ではなく「再確認が要る」なので
([0141](design/0141-a-miss-is-read-off-the-words.md) §7)、隠さず、順位も
動かさず、想起のポインタ行に印として出す。

### 自分の文書に対する RAG

RAG は誰かが他の理由で書いた文書から断片を取ってくる。返ってくるものの
正しさは、wiki に何が書いてあったか以上にはならない。ochakai が返すのは
人が `verified` と印を付けた concept であり、誰が書き、誰がいつ確かめた
かを言う provenance と、長く確かめられていないナレッジや間違いとして
戻ってきたナレッジを浮かせるフィードが付いている。**単位はチャンクでは
なく、レビュー済みの主張である。**

もう一つの違いは向きである。RAG の索引は文書*から*作られる。ここでの
ナレッジベースは、それを使うエージェント*によって*書かれ、人が昇格
させる — 書き戻しのループが製品そのものであり、却下された提案はその
理由を履歴に残す。

### データエージェント製品

*ここは両立ではなく競合であり、いまは機能で負ける。* このページは長く
この行を「AI アナリスト製品に内蔵された検証済みクエリストア」と呼び、
ochakai をその下に置く置き場として扱ってきた。2026-09-25 に ochakai が
自分のエージェントを完成品にすると決めたので、比べる単位はストアでは
なくエージェントそのものになった(この節の事実は同日に原典を開いて
確かめた)。

**大きな三つのうち二つは、2026 年に同じ向きへ動いた — 文脈を自動で
集め、アルゴリズムで順位を付ける。** 三つ目は書く人を残している。

- **Databricks** の Genie Ontology はテーブル・クエリ・ダッシュボード・
  パイプライン・繋いだアプリから知識の断片を自動で抜き出し、PageRank に
  似たやり方 — 出どころ、書き手の権威、使われる頻度、certified な資産との
  近さ、鮮度 — で重みを付け、重いものから答える。発表の言葉では、チームに
  「hand-curate を求めずに」文脈の問題を解く
  ([2026-06-16](https://www.databricks.com/blog/introducing-genie-one-genie-ontology-and-genie-agents))。
  その上の Genie One は Slack・Teams・モバイル・スケジュールを持ち、
  Genie Agents は外部のシステムへの書き込みまで持つ。
- **Snowflake** の Cortex Sense は上の実測のとおり過去のクエリから自動で
  掘り、衝突は Web 検索のように relevance・authority・popularity・
  freshness で順位を付ける(private preview、2026-06-30 の発表)。**ただし
  人を外してはいない** — 二つの定義が衝突すると builder に訊き、訂正は
  会話で渡す。人は衝突を裁く役として残り、起点ではない。**2026-11-03
  には、その上に人が承認する定義の層(Business Ontology)を足すと発表した**
  — 承認済みの定義があれば推論より先に効く(上の「ウェアハウス native の
  semantic layer」)。定義については、人が起点の側へ一歩戻ったことになる。
- **Google** の Conversational Analytics は逆に、テーブルと列の説明・
  同義語・example query・system instructions を**開発者が書く** authored
  context を持ち、staging と published の版を分けて戻せる
  ([docs](https://docs.cloud.google.com/gemini/docs/conversational-analytics-api/data-agent-system-instructions)、
  2026-09-23 更新)。書く人がいる点で最も ochakai に近いが、その文書は
  誰が確かめたかを記録するとは書いていない。

**そして Hex Threads は、答えの側で最も近い。** 管理者と editor が資産を
endorse し、Endorsed Mode ではエージェントが「endorse された資産だけを
使う」ように縛られる。2026-08-10 からは新しい thread をこのモードで開く
のを既定にできる([docs](https://learn.hex.tech/docs/explore-data/threads))。
**人が認めたものだけから答える、は ochakai だけのものではない。**

**七週間後(2026-11-13)に確かめると、向きは変わっていなかった。**
Genie は per-user の Memory を GA にし(09-29)、Ontology は dbt など外部の
道具で走ったクエリからも断片を拾うようになった(10-22)。審査の門は
足されていない([release notes](https://docs.databricks.com/gcp/en/ai-bi/release-notes/2026))。
Snowflake の verified query suggestions は、どの verified query にも当たら
なかったよくある問いから候補を作るが、**採るには人の承認が要る**
([docs](https://docs.snowflake.com/en/user-guide/views-semantic/verified-query-suggestions))。
Hex は Endorsed の先に Governed mode を置き、エージェントが使ってよい
semantic model・テーブル・プロジェクトを管理者が列挙する(10-30、
[changelog](https://learn.hex.tech/changelog))。Google は Looker の
verified queries を GA にし(08-28)、Conversational Analytics の応答は
verified query を使ったときにそれを `matchedQuery` で言う。**機械は提案し
人が採る、と、認めたものだけから答える、はこの棚の表の掛け金になった。**
誰もしていないのは、どの答えについても**誰が**いつ確かめたかを台帳で
言うことと、人の確認と機械の確認を別の段として配ることである。

**違いは三つある。** 自動収集へ動いた二つの発表は、三つのどれにも
触れていない。

- **根拠が台帳に載る。** ochakai のエージェントの答えは、立った concept と、
  それを人が確かめたかどうかを言う。確かめたことは status ではなく、
  認証された呼び出し元を名指す台帳の行である
  ([0065](design/0065-identity-and-provenance.md))。エージェントは裁定
  しない — 提案するだけで、信頼の段を上げるのは裁定だけである(人の
  裁定か、人が委任した確認ジョブが `process:` として残す
  `machine-confirmed` — ジョブの中身は LLM でもよい、
  [0160](decisions/0160-ruling-is-a-tier-and-a-delegation.md))
  ([0142](design/0142-ochakai-carries-a-data-agent-that-does-not-rule.md) §3)。
  Genie の重みも Cortex Sense の順位も、どの読み方を採るかを機械が決める
  — Business Ontology で承認された定義がある用語を除けば、であり、その
  承認は配るかどうかの関門であって、台帳から導く段ではない。
- **却下が理由ごと残る。** 答えへの 👎 と一言は失敗の結果報告として
  棚卸しに届き、それから書かれた draft を人が却下すれば、理由ごと履歴に
  残る([ループ](loop.md))。👎 のあと「原因の調査と修正」と頼めば、
  エージェントが原因を名指して直す draft を書く — 書くのは draft だけで、
  裁定は人が下す。
- **中身が丸ごと出る。** ナレッジは OKF v0.3 のバンドルとして往復し
  ([0075](design/0075-the-bundle-is-the-address-space.md) §1)、同じ中身を
  Claude Code にも、ホストされた MCP エージェントにも、CI にも同じ契約で
  配る。自分のエージェントを持っても、他人のエージェントは同じナレッジを
  読み、turn を残せる
  ([0144](design/0144-a-turn-is-kept-whoever-answered.md))。大きな三つの
  文脈はどれも、その製品の中で引かれるために集められている。

**動かないものも書いておく。** 目標はエージェントが何をするかを変えるが、
何をしてよいかは変えない — サーバーは SQL を実行せず、問いは問うた本人の
身元で走り、secret は無く、エージェントは既定で off で、MCP はエージェント
を運ばない([ROADMAP](../ROADMAP.md#where-the-data-agent-is-going))。
だからこの節の競合は、上の三つが持っているもののうち、この線の内側で
作れるものだけに向いている。

### 日本で比べられるもの

*G5 は「日本語話者が類似サービスと比べたとき」と言うのに、このページは
2026-11 まで日本のサービスを一つも名指していなかった。* 以下は 2026-11-13
に調べた範囲である([調査記録](https://github.com/na0fu3y/ochakai/issues/997))。
価格と、国産 SaaS の LLM の推論がどこで走るかは、どれも確かめられて
いない。

- **[BigQuery の会話型分析](https://docs.cloud.google.com/bigquery/docs/conversational-analytics?hl=ja)
  が、日本では最大の代替である。** エージェントの保存と ML 処理を
  asia-northeast1 に置け(2026-06-04 より前に作ったものは global のまま、
  保存後に変えられない)、検証済みクエリが文脈の最優先で、問いに合えば
  決定的に走る。立てるものが無く、国内の Google Cloud パートナーの日本語の
  解説が厚い。ochakai と両立はする — 検証済みクエリの原本を ochakai に
  置き、台帳ごと持つ — が、その三つが要らなければこちらで足りる。
- **primeNumber の [COMETA](https://it.impress.co.jp/articles/-/29878)
  が、考え方で最も近い。** 現場が AI で作った集計をシステム部門が承認
  すると、その計算が「認証済み」としてセマンティックレイヤーに入り、
  以後 AI もその定義で計算する(2026-10-08 の報道、同時に BI 機能)。
  誰がいつ承認したかの履歴と、配るときに段を言うかは確かめていない。
  SaaS で、専門スタッフの支援が付く。
- **[Quollio](https://it.impress.co.jp/articles/-/29717)** は国内の
  データカタログで、2026-08-26 に MCP サーバーを足し、Claude Code などから
  メタデータを読み書きできる。上の「コンテキスト層としてのカタログ」と
  同じ位置に立つ。
- **DataCurrent の [OwnSight Agent](https://www.datacurrent.co.jp/releases/20260630/)**
  (2026-06-30)は、**顧客の Google Cloud の中**に BigQuery と Looker に
  つないで建て、セマンティックレイヤー・用語集・過去の分析知見を持たせる。
  構成は ochakai に最も近く、買い方はコンサルティングとの組み合わせで
  ある。人の承認の仕組みは発表に書かれていない。
- **大手の汎用エージェント。** ChatGPT の Data agent は BigQuery などに
  つないで接続アカウントの権限を引き継ぐ(2026-09 の報道)。
  [ThoughtSpot](https://docs.thoughtspot.com/cloud/latest/spotter-localization)
  は ja-JP を公式に持つ唯一の大手で、coaching は言語ごとに効く。
  ソフトバンクの WithData、NTT データの対話型の可視化 AI など、SIer と
  通信会社の製品は PoC と伴走を売る。

**社内で作った二つの事例は、この枠の需要そのものだった。** ニーリーは
Claude Code に Markdown と Git の用語集を読ませ、指標を Tier 1(重要
KPI に使える)・Tier 2(レビュー済み)・Tier 3(作っただけ)に分けて
運用している([2026-07-29 の登壇](https://speakerdeck.com/nealle/data-democratization-with-claude-code))。
タイミーは約 4,400 行の Markdown を持つ Claude Code の skill が、分析系
skill の利用の 95% を占めたと報告している(2026-08 の登壇、二次情報で
読んだ)。どちらも、段と台帳を手で持っている形である — ochakai が製品と
して持っているのはその段を上げる行為の記録で、移行の道は ROADMAP の Next
に置いた。

**日本の評価者が重く見るもの**は、正確さ(生成 AI の懸念の一位)、情報
漏えい、**保存と推論の所在地を分けて**言えること、伴走、日本語の解説の
厚さ、予測できる価格である。ochakai が言えるのは、自分の Google Cloud
プロジェクトの中で完結し、長期の secret を持たず、ソースが読めることと、
所在地を変数一つで東京に留められること — ただし既定では留まらない
(G5)。言えないのは伴走と、日本語で書かれた導入事例である。

### FDE 型オントロジー

*約束は共有し、買い方を拒む。* オントロジーが売っているもの — 組織の
意味を一箇所に置き、オブジェクトとリンクで結び、意思決定をその上で
回す — は正しく、実はこのページのどの隣人よりも ochakai の埋める枠に
近い。[Palantir Foundry の Ontology](https://www.palantir.com/docs/foundry/ontology/overview)
はそれを二つの支払いで買う: プラットフォームへの接続(semantic な
オブジェクト・リンクに加えて、Action と write-back という kinetic の
半分)と、意味を書き起こす常駐エンジニア(FDE)である。

ochakai の賭けは、2026 年にはこの二つの支払いがどちらも要らなくなった、
というものである。kinetic の半分のうち**実行** — Action を発火させ、
ライブデータに接続し、write-back する — は、ツールを持ったエージェント
自身の仕事になった。実のところ Foundry でも Ontology は実行主体では
ない: action type はスキーマとして Ontology に定義され、実行するのは
その上のアプリケーションである。線は定義と実行の間に引かれ、**定義の
側はここに住む** — sanctioned な計算とその契約(`Attested Computation`
の `runtime` / `executor` / `attester`)も手順(`Skill`)も通常の
concept として検証と provenance の下に置かれ、他の知識と同じ検索で
実行主体に届き、実行した側は結果を `report_outcome` で書き戻す
([architecture](architecture.md))。残る建設対象は semantic の中核と
kinetic の定義、それだけである。書き起こす労働は消えない — 担い手が
FDE からエージェントに変わり、人には判断の要る中核の検証だけが残る
([surface.md](surface.md) の G1、[ループ](loop.md))。

この意味で ochakai は**最小のオントロジー**と呼べる: concept とリンクが
オブジェクトとリンクに、`verified` の台帳と provenance がガバナンスに
対応し、全体が OKF バンドルとして持ち出せるので
([0075](design/0075-the-bundle-is-the-address-space.md))、オントロジーが
プラットフォームのものになることはない。持たないものは意図して持たない。
Action の実行基盤が要る、オペレーショナルな write-back が要る、
kinetic の三つ目の要素 — 誰が実行してよいかの Role — や concept 単位の
権限が要る([0065](design/0065-identity-and-provenance.md) §1)、
Google Cloud の外で動かす([0003](design/0003-gcp-only.md)) — どれか
一つでも真なら、FDE 型を買う理由はまだそこにある。買い方だけを外した
OSS が同じ約束を名乗る場合は、この節の答えが効かないので次の節が扱う。

### OSS の「Palantir 代替」

*約束の語彙は重なる、軸が違う。* このカテゴリ(代表は
[semantica](https://github.com/semantica-agi/semantica)、自称 "The Open
Source Palantir for AI Agents")は上の節の二つの支払いを両方とも外して
くる — OSS でセルフホスト、FDE の代わりに取り込みと自動抽出のパイプ
ラインが意味を書き起こす。だから「買い方を拒む」はここでは答えに
ならず、残る違いは軸そのものである: **あちらは収集し、こちらは検証する。**

あちらは数十ソースを取り込み、プロセス内の ML(NER・関係抽出)で
グラフを機械が建て、衝突検出や SHACL で後から統治する。ochakai は
コネクタも取り込みも持たない
([0142](design/0142-ochakai-carries-a-data-agent-that-does-not-rule.md) §2)。
どちらも「中核に LLM 不要」を名乗るが意味が逆で、あちらは抽出まで機械が
やるための ML を中に持ち、こちらは LLM(エージェント)が外にいる前提で
抽出の実装を一行も持たない — 読む・割る・書き起こすのはエージェントの
仕事で、ochakai は draft を受けて人の裁定を待つ。あちらの Decision
Intelligence が記録するのはエージェントの決定の因果であり、G4 の中核で
ある人の verify / reject と trust tier に相当する段は、グラフ DB 節と
同じく成熟の先にある。姿勢も同じ向きに割れる: ポリグロットなストレージ
と環境変数に並ぶ資格情報に対して、Google Cloud 一択の secret-zero
(P5)と OKF 一枚の往復(P3)である。

なお表面を数字で比べるなら、MCP だけは本数で語らないこと — ツール数は
あちらが多いのに、実測の常駐バイトはツールが書き方を教えるこちらの方が
重い([0145](design/0145-four-faces-and-an-answer-that-shows-its-result.md) §5.1 が「代金は本数ではなく
バイト」と言った当のトレードオフである)。数字を置いておく: ochakai は
6 ツールで 10,485 バイト(2026-09-04、`tools/list` の応答を丸ごと数え、
instructions の 1,037 を含む — [surface.md](surface.md) の `MCP-BYTES` が
天井を置いている当の数)、semantica は 17 ツールで 7,771 バイト
(2026-08-23)。**こちらの数字は 12,290 から落ちている**: 同じ 6 ツールで、
二度言っていた散文を削ったぶんである。トークン数は測っていない — 数えているのはバイトで、天井も
バイトである。断片化した生データから
統治されたグラフを機械で建てたいならあちらを使う。人が確かめた少数の
ナレッジをエージェントに小さな契約で配りたいなら、それがこの枠である。

### ローカルファーストのデータワークスペース

*同じ No FDE を狙い、払うものが違う。* このカテゴリの例は
[helix-foundry](https://github.com/HelixDB/helix-foundry)(2026-10 公開、
Apache 2.0)である。一人の人が自分のコンピュータの上で、会社のデータを
一つのオントロジーにつないで問う。アカウントも、立てるサーバーも無い。
最初の一時間の作りは、いまの ochakai よりはるかに短い。

導入はコーディングエージェントに任せる。README は Claude Code などに
貼るプロンプトを一つ載せていて、エージェントが手順書(`AGENTS.md`)を
読んで Docker の構成を立て、健康診断が通るまで確かめる。立ち上がった
ページは AI・データ・オントロジーの順に案内する。オントロジーは
ソースをまたいで同じ顧客や記録を鍵で突き合わせて提案され、その提案は
決定的である(モデルが書き直すのは説明と名前だけ)。人は名前を変えたり
除いたりしてから一度だけ確かめ、そのあとはホームに主要な指標が並ぶ。
問いへの答えは、実行した SQL とスナップショットの引用を伴う。モデルが
出した定義は、スキーマの検査とデータでの実行を通ってからレビューに回る。

この短さには代価があり、そのどれもが ochakai が性質か手段として断って
いるものである。PostgreSQL・MySQL・Stripe・WorkOS・PostHog・REST・S3
のコネクタと変更の取り込みを持ち(ochakai の M4 の反対)、生成した SQL を
自分の DuckDB で実行する(M2 の反対)。コネクタとモデルの資格情報は
暗号化して保存し、その鍵は `.env` に置く — 運用者が保管する長期の secret
であり、P5 が持たないと決めたものである。そして一人のための設計なので、
アカウントもサインインも無い。誰が確かめたかを区別する手段が無く、
確かめることは「この人がそう思った」以上の記録にならない。helix-foundry
自身も、検査に通ることは業務上の意味を証明しないと書いている。ochakai が
P1 で持とうとしているのは、その意味を誰が確かめたかの台帳である。

一人で、自分のコンピュータの上で、散らばった SaaS のデータを今日つないで
眺めたいなら、あちらを使う。チームで同じ定義を使い、誰がそれを確かめた
かをあとから問える必要があるなら、この枠である。ただし初日の手数の差は
ochakai の側の課題であり、ROADMAP の *Next* が並べている見直し(エージェント
が実行できるデプロイの手順書など)はこの差を縮めるためにある。差を縮める
ために一度で全体を確かめる操作を真似ることはしない — 確かめる量を減らさず
に、確かめたという記録の意味だけを減らすからである
([0159](decisions/0159-a-ruling-is-made-one-concept-at-a-time.md))。

### グラフ DB ネイティブのオントロジー基盤

*主張は頷けるが、規模が前提から違う。* このカテゴリの売り文句は
「オントロジーを運用するには専用のグラフエンジンが要る」である — 型ごとの
必須プロパティを書き込み時に強制し、型間に許されるリレーションを制約し
(Customer は Order を place できるが Supplier はできない)、数十億ノードを
多段にたどる([NebulaGraph の二部作](https://nebula-graph.io/posts/ontology-and-graph-databases-enterprise-ai-from-theory-to-production-reality)が典型)。
断片化した数十の業務システムを一つの意味の層でつなぐなら、正しい道具である。

ochakai の前提はその逆側にある: 人を通った数千の concept(下の「負ける
ところ」の規模の項)であり、その規模に専用エンジンは要らない。多段の
辿りは、リンクは本文の導出でどの concept も `linked_from` を連れて
返るから([0145](design/0145-four-faces-and-an-answer-that-shows-its-result.md) §4)、
エージェントの search → get で足りる。型付き
リレーションは持たない — `rel` は機械可読な型として導入され、機械が
一度も読まなかったので、関係の種類は周囲の散文が運ぶ
([0136 §2](design/0136-a-concept-is-addressed-not-labelled.md))。
書き込み時のスキーマ強制も同じ向きで断っている: 型は開いた語彙
([0038](design/0038-type-vocabulary-realignment.md))で、品質は制約では
なく人の裁定で買う(G4)。

対比が最も鋭いのは成熟モデルの終点である。あちらの四段階の最終段 —
AI が生んだ洞察を人が検証してオントロジーへ還流する閉ループ — は、
12〜18 ヶ月の投資の先にある最前線として売られる。ここではそれが初日の
中核であり(draft → 裁定 → verified、`report_outcome`、
[ループ](loop.md))、その段が言う「LLM は推測せず、決定論的な意味の層に
問う」は ochakai の検索と読みに LLM が入らない理由と同じ線である
([0142](design/0142-ochakai-carries-a-data-agent-that-does-not-rule.md) §3)。
実体が数十億で機械的な多段推論が仕事ならあちらを買う。足りないのが
誰かが確かめたナレッジとそのループなら、グラフ DB を運用していても
この枠は別に残る。

<a id="a-markdown-vault-with-an-mcp-server"></a>

### OKF ネイティブのローカルツール群と、MCP サーバー付きの markdown vault

最も安価な代替であり、2026 年には最も高い確率で既に持っているもので
ある: YAML frontmatter を持つ markdown ノートの vault で、本文にリンク
があり、MCP サーバー経由で Claude Code から 10 分ほどで届く — インフラは
一切要らない。**そしてその vault は、2026 年の夏に OKF を話すようになった。**
Google が OKF v0.2 を公開した 2026-07-24 から三か月で、GitHub の topic
`open-knowledge-format` には 136 のリポジトリが付いた(2026-09-05)—
一週間後には 142 で、首位は 09-05 に生まれた
[okf-agent-memory](https://github.com/okf-memory/okf-agent-memory)(590)、
コーディングエージェントの git-native な OKF メモリで、人の裁定は無い
(2026-09-12)。
**この節の見出しが言う「ローカルツール群」は、もうカテゴリの全体では
ない。** 大きいものの多くは今もローカルで、ファイルで、一台である —
Claude Code プラグインと conformance checker と read-only MCP を持つ
okf-skills(359)、validate / lint / search の一本の Go バイナリ
okfcli、MCP 14 ツールの serradura/okf(153)、Obsidian 互換の
pi-llm-wiki(555)。だが同じ topic には**サーバーもクラウドサービスも
入った**: remnic(193)は HTTP + MCP のサーバーを配り、
aws-samples/sample-okf-llm-wiki は S3 / Athena / Bedrock の上で OKF
バンドルを MCP に出す。**OKF はもう Google Cloud の話ではない。**

**そして「人の裁定」を持つものが増えた。** kaut は書き込みの門と draft
キューと freshness の判定を、okf-hub は「提案だけ受け、管理者役が統合
する」レビューを、どちらも git を正本にして持つ。ここに二つ加わる —
**KL4A** は「nothing is marked `verified` until a human approves it」と
書き、approve / reject / edit を**それぞれイベントとして、reviewer と
rationale と before/after の diff ごとバンドルの中に**記録し、却下された
ものを `include_rejected` で引けるように残す。**remnic** は
「Agents propose; a human approves」を掲げ、エージェントの失敗から古い
信念を割り出して置き換えを人の承認に掛け、古い側を superseded として
残す。**この節が長く「無い」と書いてきたもの — *no* の記憶と、裁定の
記録 — は、もう ochakai だけのものではない。**

**そして規格の側に、二つの圧力が付いた。** 一つは上の「食い違い」が
示した版の運用で、もう一つは**上位互換を名乗るフォーク**である —
[aix-format](https://github.com/DavidROliverBA/aix-format) は「Every AIX
bundle is also a valid OKF bundle」と書きつつ、**パスではない恒久的な
`id`**(move と rename を跨いで生き残る)、**型付きのリレーション**
(`depends-on`・`supersedes`・`contradicts` と逆向き)、`confidence`、
namespace による federation、`manifest.aix.yaml` を足す。この四つのうち
前二つは、ochakai が**明示的に断った**ものである — 住所はパスであり
([0075](design/0075-the-bundle-is-the-address-space.md) §2)、`rel` は
機械が一度も読まなかったので落ちた
([0136](design/0136-a-concept-is-addressed-not-labelled.md) §2)。
断り自体は今も筋が通っているが、**同じ穴を別の答えで埋める形式が出て
きたこと**は、次にこの二つを問い直す人が読むべき事実である。

**そして規格のリポジトリに、ochakai が既に実装で答えている問いが立った**
(2026-09-12、いずれも open で返信はほぼ無い)。
[#13](https://github.com/GoogleCloudPlatform/open-knowledge-format/issues/13)
は `verified` の反対 — 見て、成り立たないと判断した — を記録する
`refuted` を提案する。ochakai の答えは
[0135](design/0135-a-rejection-is-a-deletion.md) で、却下は削除であり、
理由は `log.md` とリビジョンに残り、再提案は塞がない。
[#15](https://github.com/GoogleCloudPlatform/open-knowledge-format/issues/15)
は他のバンドルから取り込んだ concept を、向こうの `verified` を洗浄せずに
再発行する `imported` を提案する。ochakai の答えは
[0009](design/0009-provenance-portability.md) §3.2 で、持ち込まれた
`verified` は `x-ochakai-received` の下に分かれ、台帳に載るのはこのインスタンス自身の
観測だけである。#16 は型付きの関係で、上の aix と同じ穴であり
([0136](design/0136-a-concept-is-addressed-not-labelled.md) §2)、その上に
#22 が `supersedes` と `contested_by` の query 時の意味を登録する提案を
重ねている(2026-09-12)。**規格がここで別の答えを採れば P3 の綴りが動く
ので、この三つは追う。** 追うことと向こうで発言することは別で、後者は
していない — 調査記録は
[#849](https://github.com/na0fu3y/ochakai/issues/849)。

**そこで通した。** 2026-09-05、aix-format の `examples/` を
`ochakai import` に入れ、`ochakai export` で引き戻した。6 文書のうち
`index.md` と `log.md` は予約名なので取り込まれず(SPEC §3.1)、4 concept
が 4/4 で入り、10 ファイルで出た。**4 文書とも、provenance 以外は
frontmatter も本文もバイト一致で戻った。** 動いたのは 0009 §3.2 の
とおり — 文書が申告した `generated` / `verified` が `x-ochakai-received` の下へ分かれ、
このインスタンス自身の `generated` と `x-ochakai-created-by` が付いた。それだけである。

**AIX が足した四つは、四つとも原文のまま出てきた。** 恒久的な
`id: payment-service-v2`、4 本の `links[].rel`(`supersedes`・
`depends-on` ×2・`authored-by`、`note` ごと、4 → 4)、
`provenance.confidence`、federation で修飾した
`to: data-eng/orders-events`。**YAML のコメント行(`# AIX additions`)
まで残っている。** つまり **ochakai がモデル化を断ったものを、失っては
いない** — OKF §4.1 の producer キーがその穴を既に埋めており、それは
0043 §3.6 が約束していることである。

**関係は本文から届く。** `linked from` は 3 件とも本文の markdown リンク
から導出され、「supersedes」は散文が伝えていた — SPEC と 0136 §2 が
そう言っているとおりである。`fm.id` は 400 で断られ、その文面が立場の
説明になっている(「a producer's own key is stored and handed back
exactly as written, not asked for」)。**恒久 id を足すことは、
[0139](design/0139-ochakai-does-not-choose-a-spelling.md) がちょうど
畳んだ「規格が綴りを定めているものの二つ目の綴り」を足し直すこと**でも
ある — 住所を定めているのは SPEC §2 である。

**食い違いは三つ、どれも小さい。** `sources[0]` は `resource` ではなく
`uri` を書くので(SPEC §5.1)、**索引からは落ちる** — `?source=` で
引けない。**文書には残っている**ので P2 は無事で、落ちたのは向こうの
非適合のほうである。`manifest.aix.yaml` は markdown でないので
`OCHAKAI_GCS_BUCKET` の無いデプロイでは保存できない(0075 §1)。そして
**AIX 自身の例が `stale_after: 2026-11-20` と裸の日付を書いている** —
2026-08-21 以降の SPEC §5 に反するが、0139 §3.1 が入りで日付を取り続ける
と決めた理由がまさにこれで、そのまま読めてそのまま戻った。

**だから断りは、測ったうえで有効である。** 型で分岐するコードが一つ出た
日に `rel` のモデル化が値段に見合う、という 0136 §2 の反証条件も動かない。

重なりは表面的ではない — **物理的な形が同じ**なのである。`ochakai
export` のバンドルは YAML frontmatter を持つ markdown ファイルの
ディレクトリで、その関係は普通の本文リンクである
([0136](design/0136-a-concept-is-addressed-not-labelled.md) §2)。
つまり**それはどのツールでも開く**。良いエディタとグラフビューで
ナレッジベースを眺めたいのなら、それがその道具であり、ここにあるものは
何も競合しない。

**export は第三者の検証器を通る。** 2026-09-03、`ochakai export` した
53 concept のバンドルと、当時の `examples/demo` の十八文書を、okfcli v0.5.0 の
`validate` と okf-skills の §11 conformance checker に通した。どちらも
エラー 0 で、警告はバンドルの外のファイルを指すリンクと期限を過ぎた
`stale_after` だけである。P3 は自分のテストではなく他人の検証器で守れる
ようになった。

**`kcmd push` に入れた。** 2026-09-05、`ochakai export` した
demo.ochak.ai のバンドル(18 concept + `export` が生む 22 の
`index.md` / `log.md` = 40 文書)を、`toolbox/mdcode/demo/okf` の
`setup.ts` / `push.ts` / `pull.ts` で ochakai-example の us-central1 へ
出し、引き戻し、entry group と型を消した。

**入口は机上のとおりだった。** エントリ名はファイルパスそのもので
(`.../entryGroups/ochakai_probe/entries/metrics/revenue`)、それは
ochakai の id である
([0075](design/0075-the-bundle-is-the-address-space.md) §2)。`title` /
`description` / `tags` は Documents Layout の上段へ、OKF の信号 11 キーは
`okf` aspect へ、`type` は `okf_type`、`resource` はエントリの resource へ。
**modeled でないキーは `extra` に `[path, value]` の対として退避され、
`pull.ts` がそこから元の形を組み直す。** 往復は 40/40 で値も本文も動かず、
frontmatter を持たない 22 文書は**バイト一致で戻った** — 却下の理由は、
prose としてなら本当に向こうへ渡る。残る 18 は YAML の引用符・キー順・
行の折り方だけが違う。

**食い違いは二つあった。**

**一つ目 — `YYYY-MM-DD` の日付で push が落ちる。** aspect の
`stale_after`・`sources[].last_modified`・`usage_window` は `datetime` 型
で、`Text '2026-07-24' could not be parsed at index 10` で 400 になる。
40 文書のうち 3 文書の 5 値がそれに当たり、RFC 3339 に直せば 40/40 が
通った。**そして push はトランザクションではない** — 24 エントリが
出来たところで止まった。バンドルを丸ごと渡す相手が SPEC に厳密なら、
`export` の出口は今のところ通らないことがある。

**この節は「こちらが広げた側である」と書いていた。それは誤りだった
(2026-09-05 に訂正)。** 広げたのは規格の側である。**v0.2 は公開後に
normative な規則を変え、版番号を動かさなかった。**

- **2026-07-24 に公開された v0.2** の §5.5 は `stale_after` を
  「An absolute date (`YYYY-MM-DD`)」と定義し、比較を
  `today >= stale_after` と書いていた。`sources[].last_modified` も
  `usage_window` も日付だった。ochakai が日付だけを受けていたのは、
  **そのときの SPEC がそう書いていたから**である。
- **2026-08-21**、`knowledge-catalog` の #323 と
  `open-knowledge-format` の #6 が同じ日に同じ変更を入れ、三つの鍵は
  「offset 付きの ISO 8601 datetime」になった。両リポジトリの SPEC は
  現在バイト等価で、**見出しは両方とも今も「Version 0.2」である。**
- SPEC §12 は minor を「後方互換な追加」、major を「破壊的変更」と
  定めている。**この変更はどちらでもない** — 妥当だった値が妥当で
  なくなった。**それでも版は動いていない。**

つまり [0133](design/0133-an-okf-moment-is-an-instant.md) §1 の
「SPEC はそう言っていない」は、**書かれた時点の SPEC については正しく、
ochakai の過去のコードについては誤っている**。あの規則は誤読ではなく、
七日前まで規格そのものだった。**0133 の決定(二つの綴りを取る)は、
理由が変わってむしろ強くなる** — 二つの状態の「v0.2」で書かれた
バンドルを両方読める唯一の規則が、それだからである。

**代金は出口の側に移った。** 0133 §3.1 の「来た綴りで戻す」は、UTC
真夜中を日付に畳んで書く。**OKF 自身の参照エージェントは、その綴りを
黙って落とす** — `is_stale()` は `"T"` を含まない値に対して常に
`False` を返す。2026-09-05 に main の参照エージェントで実測した:

| `stale_after` | 参照エージェントの `is_stale` |
|---|---|
| `2026-01-01`(既に過去) | **False** |
| `2026-01-01T00:00:00Z`(同じ瞬間) | True |

**これは仮定ではなく、そのとき出荷していたバンドルの話だった。**
`examples/demo/queries/sales/revenue-by-traffic-source.md` の
`stale_after` は `2026-08-01` で、ochakai の期限切れフィードは正しく
上げるのに、**OKF 適合の消費者は同じファイルを「期限切れでない」と
読んでいた。** 0133 §2 が「この製品が名指しで断ってきた形」と呼んだ
**黙って値を落とす**が、読む面から出口の面へ移っただけで残っていた。

**これは [0139](design/0139-ochakai-does-not-choose-a-spelling.md) で
畳んだ。** 入り(二つの綴りを取る)は動かさず、出口で
**ochakai が綴りを選ばない**ことにした — 手元にテキストがあればそれを
返し、瞬間で持っている `stale_after` の列だけを RFC 3339 で綴る。
自分のバンドルの日付も規格の綴りにした(値は動かない)。**ただし
他人の文書は正規化しない**(0139 §3.4): バイト列が持ち主のもので
あることが P2 であり、規格は既に一度、版を動かさずに normative を
変えている。**だから push が落ちる条件は残る** — 日付で書かれた文書を
取り込んだベースを export すれば、その三つの鍵は同じ 400 を受ける。
直す口は書き手の側(`POST /api/v1/frontmatter`)にある。

**二つ目 — 向こうが索引する `verified` 欄は、40 件すべてで空だった。**
demo の 18 concept はどれもトップレベルの `verified:` を持たない。検証の
申告は `x-ochakai-received` の中にあり
([0009](design/0009-provenance-portability.md) §3.2)、`x-ochakai-received` は
modeled でないので `extra` の JSON 文字列に落ちる。

**人の裁定を持つベースなら、向きは逆である。** export の `verified` は
常にこのインスタンスの台帳であり、文書が持ち込んだ申告は
`x-ochakai-received.verified` に分かれている(0009 §3.2)。誰かが verify した
ベースを push すれば、その行は向こうの modeled な `verified` 欄に入る。
**測ったのは裁定が一つも無いベースである** — demo は
[サンドボックス](design/0087-a-sandbox-says-it-is-one.md)で、
[0066](design/0066-four-postures-one-word.md) §3 の下では誰も名前のある
人間になれない。

**そして削れないのはこちらである。** 向こうは `verified` に入っている
ものを写すだけで、**観測された裁定と、誰かがタイプした一行を区別できない**。
ochakai の中核は人の裁定が台帳に載ることだが、その区別は向こうの索引の
上では消える。バンドルは渡るが、**バンドルを渡す先が裁定を裁定として
扱うかは、渡した側が決められない**。

**だから足すものは無い。** 出口が OKF v0.2 のバンドルであることが、
そのまま Knowledge Catalog への入口になっている(P3 が買っていたものの
一つがこれである)。上の二つは足すものの話ではなく、**バンドルを渡した
先で何が読めるかの話**である。

**渡らないものを三つ書いておく。** `.md` でないファイルは残る(向こうの
README がそう書いており、[0131](design/0131-a-deployment-says-what-it-cannot-do.md)
のファイルはローカルのままになる)。本文のリンクは markdown のまま運ばれ、
カタログのネイティブなエッジにはならないので、`linked_from`
([0145](design/0145-four-faces-and-an-answer-that-shows-its-result.md) §4)に当たるものは
向こうに無い。そして **`synonyms` は `extra` の JSON に入る** — ochakai では
索引が読む鍵([0105](design/0105-a-concept-answers-to-its-other-names.md))
だが、向こうでは検索できる欄ではなくなる。G5 の機構は、バンドルと一緒には
旅をしない。

**LLM Wiki にも入れた。** Karpathy が 2026-04 に gist で書いた LLM Wiki
パターン — 「Obsidian が IDE、LLM がプログラマ、wiki がコードベース」、
生の資料を LLM が wiki に*コンパイル*し、lint が矛盾と古い主張と孤立
ページを拾う — は、この節が言う vault の中で最も速く増えた形であり、
上の pi-llm-wiki と aws-samples/sample-okf-llm-wiki はその実装である。
**前提が ochakai と正反対である**: 向こうは LLM が wiki を維持することが
本体で、こちらは LLM が人の段を名乗らない — 自分のエージェントを入れた
デプロイでも、そのエージェントは提案するだけで、`human-reviewed` を立てる
のは人の裁定だけである(人が委任した LLM の確認は `machine-confirmed` に
留まる、[0160](decisions/0160-ruling-is-a-tier-and-a-delegation.md))([0142](design/0142-ochakai-carries-a-data-agent-that-does-not-rule.md))。
その代表実装 [llm-wiki-compiler](https://github.com/atomicstrata/llm-wiki-compiler)
(2.0k、MIT、OKF の producer と consumer、レビューキュー、MCP サーバー)
の v1.1.0 に、2026-09-05、当時の `examples/demo` の十八文書と `kb/bundle` の
9 文書を `import --okf` で入れ、`lint` を通し、`export --target okf` で
戻した。

- **入口は LLM を呼ばず、既定で止まる。** import はファイル操作で、
  18/18 と 9/9 が skipped 0 で入る。既定では live にならず
  `.llmwiki/candidates/` に `imported-okf` の理由で積まれ、`review show`
  は本文を「UNTRUSTED(prompt injection の可能性)、provenance は
  unverified」と表示し、`review approve` が LLM を呼ばずに昇格する。
  「import は裁定しない」(v0.22.0)と同じ判断を、向こうは**止める**こと
  で実装している — こちらは書き込んで trust を unverified に置く。
  **却下の理由は残らない**: `review reject` は候補の JSON を `archive/`
  に移すだけで、reviewer も理由も裁定の時刻も書かず、中身は積まれた
  ときのままである。
- **`verified` は向こうでも一行になる。** OKF の `verified` /
  `generated` / `sources` / `status` / `synonyms` は live ページの
  `x-okf.originalFrontmatter` に畳まれ、ページ自身は
  `provenanceState: imported` になる。Knowledge Catalog と同じ結果で、
  台帳は文字列として渡る。向こうの信頼の単位は**生の資料の行範囲への
  引用**であり、`lint` は 18 文書中 13 に「引用の無い推論段落」の警告を
  出した — OKF §5.1 の `sources` と `[^id]` 脚注は引用として読まれない。
  エラーは 0 で、`lint` も LLM を要らない(要るのは `compile` である)。
- **戻りは壊れる。** 再 export の 18 文書のうち 13 で本文リンクが
  `[text](/path)](/path)` に二重化し(35 か所、元は 104 リンク)、
  `references/` が向こうの予約名なので `references/thelook-dataset.md`
  は `concepts/` へ**動かされ**、それを指す 8 リンクは元の住所を指した
  ままになった。0075 §2 の「住所はパスである」と
  [0129](design/0129-a-move-runs-when-its-rewrite-fits.md) の「リンクが
  収まらない move は動かない」が、向こうには無い。`timestamp:` は import
  した時刻(2026-09-05)になり、文書は持たなかった時刻を得る。`index.md`
  は `okf_version: "0.1"` を名乗る。**それでも ochakai の側は戻りを
  18/18 で読む**: 二重化したリンクは本文のまま入り、`verified` と
  `generated` と `timestamp` は 0009 §3.2 のとおり `x-ochakai-received` に分かれ、
  `x-llmwiki` は producer のキーとして残る。壊れたのは本文であって、
  形式ではない。

**この節にとって新しいのは軸である。** 裁定を持つものはもう増えた(上の
KL4A と remnic)。LLM Wiki が持ち込むのは**コンパイラという役割**で —
資料から wiki を LLM が作り、lint が矛盾と古さを機械的に拾う — その後半
は ochakai の期限切れフィードと同型であり、前半は ochakai がエージェント
の側に置いた仕事である。ochakai に LLM Wiki から足すものは無く、LLM
Wiki のコンパイルの出口を OKF で ochakai に入れる道は上の測定どおり今日
も開いている — 本文リンクを除いて。

ファイルの側が持たないのは、ファイル形式でないすべてである:

- **単位。** ノートは誰かが自分の理由で書いた文書である。ochakai の
  concept は、自分のライフサイクル・`verified` の台帳・provenance を
  [OKF](design/0075-the-bundle-is-the-address-space.md) 自身のキーで
  運ぶ主張である。それらのキーは普通の YAML なので vault にも置ける —
  そしてまさにそこに違いが出る。vault では、人の名前が書かれた
  `verified` の concept は誰かがタイプした一行である — **kaut だけは
  v0.8.1(2026-08-27)から `okf export` の `verified.by` を engine 自身の
  git identity に解決する**ので、タイプした一行ではないが、呼び出し元の
  観測でもない。ここではそれは、
  認証された呼び出し元についてインスタンスが観測したことであり、文書
  から読み戻されることは決してない
  ([0009](design/0009-provenance-portability.md)、
  [0075](design/0075-the-bundle-is-the-address-space.md) §3.1) —
  ファイルには観測者がいない。vault の中の何一つ、その台帳に追記も
  しなければ、そこから trust tier を導きも、それに反する書き込みを
  拒みも、最後の確認が古びた concept を浮かせもしない。
- **ループ(G4)。** **この項は 2026-09 に狭くなった。** 大半には今も
  対応するものが無いが、*no* の記憶は KL4A が rationale ごとバンドルに
  持ち、失敗から訂正へ戻す経路は remnic が人の承認付きで持つ — どちらも
  「これが最も鋭い違い」ではもう無い。残るのは**測る側**である: 利用回数、
  検証の古さのフィード、concept に基づいて動いて間違いだったと分かった
  エージェントからの結果報告、そして**答えの無かった問い**
  ([ループ](loop.md)、
  [0141](design/0141-a-miss-is-read-off-the-words.md) §1)。裁定を持つ
  ものは増えたが、**裁定の効き目を数で持つものは、まだ見ていない。**
- **向き。** vault は人が人のために書き、エージェントは読み手である —
  最近は書き手でもあるが、監査もされず測られもしない。ochakai の賭けは
  逆で、エージェントが幅を下書きし、人が判断の要る中核を検証する。
- **複数の書き手。** vault はフォルダであり、その並行性の話はファイル
  同期である。共有された vault は衝突を生む。ochakai は ETag /
  `If-Match` の楽観ロック([0030](design/0030-optimistic-locking.md))を
  持つサーバーであり、人が裁定したものをエージェントが上書きできない
  という面の規則を持つ
  ([FAQ](faq.md#can-an-agent-overwrite-or-delete-knowledge-a-human-verified))。
- **identity、そして secret が無いこと(P5)。** vault の MCP サーバーは
  たいてい、クライアントの設定に API キーを書いたローカル REST API
  プラグインの後ろで動く — それこそ ochakai の設計が拒んでいる当の
  トークンである([0065](design/0065-identity-and-provenance.md) §1、
  [0003](design/0003-gcp-only.md))。そして呼び出し元には記録すべき
  identity が無い: 「これを書いたのは誰か」は「誰のノート PC だったか」
  である。
- **到達(G2、G3)。** vault は一台のマシンの上にあり、その MCP サーバー
  も同じである。ホストされたエージェント、CI ジョブ、そして自分の Web
  サービスに埋め込める REST API は、そこには無い。
- **検索。** 埋め込みを既定でオンにした hybrid search
  ([0147](design/0147-search-and-the-default-a-base-was-made-with.md) §1)、住所で
  絞る検索、画像や PDF の中身に対するファイル検索 — 人のブラウズでは
  なくエージェントの問いの形に合わせた読み取りである。
- **型。** vault は型に無関心であり、それはノートには正しく、ここでは
  代償になる: このファイルが検証済みの golden query で、あちらが議事録
  だと、エージェントに言うものが何も無い。

だから両立は本物で、しかも異例なほど文字どおりである。vault は人が
考えて書く場所であり、ochakai はチームの検証済みデータナレッジが住み、
エージェントに配られる場所である — そして保存形が同じ markdown である
以上、export → Git → レビュー → import のループは、途中で vault を
通ることができる([Git をレビュー経路にする](guides/git-review.md))。

## ochakai が負けるところ

はっきり書く。利点しか見つからない評価は、評価ではないからである。

- **エージェントとしての完成度。** 目標を決めたのは 2026-09-25 で、
  いま比べれば上の「データエージェント製品」に機能で負ける。いまある
  のは、一度の同意の後はエージェントが自分のクエリを走らせ、失敗を読んで
  直し、結果を表と、形が許せばグラフで見せるところまでである(ROADMAP
  の一段目、[0145](design/0145-four-faces-and-an-answer-that-shows-its-result.md)
  §1・§5.4)。どのグラフにするかはページが結果の形だけから決めるので、
  描き方を問いに合わせて選ぶことはできない。走るのは BigQuery だけで
  ([0142](design/0142-ochakai-carries-a-data-agent-that-does-not-rule.md) §4)、
  Slack もモバイルもスケジュールも無い。ダッシュボード — 保存し、ピン
  留めし、定期に走らせ、共有するボード — は、目標が動いても作らない。
- **初日。** Genie Ontology はチームに hand-curate を求めず、Cortex Sense
  は立ち上げが一日だったと書く。helix-foundry は導入をコーディング
  エージェントに任せ、提案したオントロジーを人が一度確かめれば指標が
  並ぶ。ochakai のエージェントは空のベースから始まり、答えの根拠になるのは
  人が裁定したものである — 裁定が無ければ「人が確かめた」と言える答えも
  無い。スキーマからテーブルごとの draft を作り、エージェントが説明を
  提案するところまではある(ROADMAP の三段目、0.29.1)が、裁定は一件ずつで、
  デプロイの手順は人が打つ。**G1(No FDE)が勝つか負けるかはここで
  決まる**と ROADMAP 自身が書いている。
- **人の裁定が律速になる。** 自動で集める側は、人が追いつかない量でも
  文脈を増やせる。ochakai は配る中身を人の裁定でしか変えないので、裁定
  する人の手がそのまま上限になる — エージェントを持つと決めた理由の一つ
  が、流入がその手を超えたことだった
  ([0142](design/0142-ochakai-carries-a-data-agent-that-does-not-rule.md) §1)。
  そして上の Snowflake の数字は、自動で掘った文脈が、ある評価セットでは
  人の手を上回ったと言っている。
- **書く体験。** Obsidian とそのエコシステムは、書く場所としても眺める
  場所としてもはるかに優れている。同梱の Web UI はキュレーションと
  エージェントに問うための面であって、執筆環境でも BI ツールでもない
  ([0145](design/0145-four-faces-and-an-answer-that-shows-its-result.md) §1)。
- **Google Cloud なら純正がある。** 上の Knowledge Catalog は同じ IAM の
  上で立てるものが無く、収集は自動で、MCP も持っている。ochakai の
  プロジェクトと Postgres と月 $10 とセットアップは、人の裁定・却下の
  理由が残ること・OKF の出口に対して払う分であって、その三つが要らない
  なら払う理由も無い。
- **AWS なら、OKF は ochakai を経由しなくてよい。**
  [Data Wiki](https://github.com/aws-samples/sample-okf-llm-wiki)
  (aws-samples)は Glue と Redshift から Bedrock が OKF バンドルを編纂し、
  S3 に置いて Cognito の認証で MCP に配る(2026-09-12)。人の承認手順は
  無く、正本を書くのは LLM である — ochakai が言えるのは上と同じ三つで、
  それだけである。
- **インフラ。** vault を立てるのはただである。ochakai は Google Cloud
  プロジェクトと Postgres を要る — 月 $10 ほどだが、ゼロではないし、
  5 分でもない。
- **Google Cloud 推奨、外は認証だけ。** P5 の secret-zero という性質は
  Cloud Run IAM と Cloud SQL IAM で無設定に買われている
  ([0003](design/0003-gcp-only.md))。外で動かす道は認証には開いた —
  OIDC 発行者を名指せば ochakai が公開鍵で自分で検証し、secret は
  増えない([0086](design/0086-a-second-way-to-say-who-is-calling.md))
  — が、埋め込みは Vertex AI か無いかで検索は lexical のみになり、
  データベースの資格情報は運用者の仕事に戻る。失格要件が一つ消えた
  だけで、Google Cloud の外が快適になったわけではない。
  **ただし「lexical のみ」がどれだけ落ちるかは、推測ではなく測ってある。**
  CI の golden set は同じ 88 問を lexical のみでも走らせており、無関係な
  二つのドメインにまたがる 29 concept のベースで recall@10 = 1.00、
  MRR = 0.91(74 問が 1 位、85 問が 3 位以内)である
  ([CONTRIBUTING](../CONTRIBUTING.md) の *The search eval harness*)。
  日本語を二文字窓で引くのは lexical 側の機構である
  ([0147](design/0147-search-and-the-default-a-base-was-made-with.md) §1)から、
  そうなるのは設計上の筋でもある。**二つ添えて読むこと。** ベースは
  29 concept で、下の「規模」が言う数千ではない — 数が増えれば希釈は
  効くので、これは上限に近い floor であって予測ではない。そして埋め込みが
  何を足すかはこの数字では測れない(fused 側の encoder は lexical と語彙を
  共有する代役である)。言えるのは「外でも日本語の検索は立つ」であって、
  「埋め込みは要らない」ではない。
- **認可は既定で無く、あってもディレクトリ単位である。** 何も書かなければ
  デプロイに到達できる者がすべてを読み書きする
  ([0065](design/0065-identity-and-provenance.md) §1)。ディレクトリごとの
  閲覧者・編集者は書ける([0109](design/0109-a-directory-has-readers-and-writers.md))
  が、concept ごとの権限も役割(role)も無く、読める concept の本文が
  隠した id を名指していればその id は読める(0109 §4.1)。**境界が要る
  ときの最初の答えは認可ではなくデプロイを分けることで**、それで足りない
  のはチームどうしが語彙を共有しているときである([FAQ](faq.md#who-can-read-and-write))。
- **規模。** **キュレーションされた**ベースが届く大きさのために作られて
  いる — 数百万ではなく数千の concept である。一つ残らず人を通っている
  からである。
- **エコシステム。** 維持者は一人、バイナリは一つ、プラグインも
  マーケットプレイスも無い。
- **日本での買いやすさ。** 国産のカタログと SIer の製品は伴走・契約・
  導入支援を売り、BigQuery の会話型分析は東京で処理して立てるものが無い。
  ochakai には伴走も日本語の導入事例も無く、手順はセルフである(上の
  「日本で比べられるもの」)。

## 選ぶ

- Google Cloud で BigQuery を使っていて、足りないのが技術メタデータ・
  lineage・自動生成の説明と example query なら → Knowledge Catalog。
  純正で、立てるものが無い。
- MCP サーバー付きのカタログを既に運用していて、エージェントが取り
  こぼしている問いがリネージとオーナーシップなら → カタログで足りる。
- ウェアハウスが一つで、足りないのがメトリクス定義なら → そのウェア
  ハウス自身の semantic layer。
- 足りないのがエージェントが*あなた*を覚えていること — 好み、進行中の
  文脈 — なら → メモリ層。
- 一人、一台、自分で書くノートなら → OKF ネイティブのローカルツールか
  vault と、その上の MCP サーバー。
- 一人、一台で、散らばった SaaS とデータベースを今日つないで問いたい
  なら → helix-foundry のようなローカルファーストのデータワークスペース。
- オントロジーの約束には頷くが、プラットフォームと FDE という買い方を
  断りたい — そして kinetic の実行(Action、write-back)をエージェントに
  任せられるなら → semantic の中核と kinetic の定義を最小に持つ、それが
  この枠である。
- データが一つのプラットフォームに収まっていて、明日から答えるエージェント
  — Slack、モバイル、スケジュール — が要り、どの読み方を採るかを機械の
  順位に任せてよいなら → そのプラットフォームのエージェント(Genie、
  Cortex Agents、Conversational Analytics)。いまの ochakai より完成して
  いる。
- BigQuery だけを使う日本のチームで、検証済みクエリを東京で処理して
  明日から問いたく、誰が確かめたかの記録も出口も要らないなら →
  BigQuery の会話型分析。既に Markdown の用語集を Claude Code に読ませて
  いて、段を手で付け始めたなら、それが下の行に入る合図である。
- **エージェントと人が複数いて、足りないのが誰かが確かめたナレッジ** —
  どのクエリが sanctioned か、その数字が何を意味するか、何が既に試され
  却下されたか — であり、Google Cloud で動かせるなら → それがこれの
  埋める枠である。自分のエージェントを持っているならその後ろに置き、
  持っていないなら ochakai のエージェントを入れる — どちらでも同じ
  ナレッジを読む。

## いつ戻ってくるか

上の一覧が答えるのは**いま**どれを選ぶかである。評価している人の多くに
とって正しい答えは「まだ要らない」であり、そのときに役に立つのは、何が
起きたらこの枠に入るのかという条件のほうである。2026-08 に 41 組織の
データエージェント利用を調べたときに繰り返し現れたものを四つ挙げ
([調査記録](https://github.com/na0fu3y/ochakai/issues/703))、
プラットフォームが自動収集へ動いたあとに加わった一つを二つ目に置く。

- **単一ベンダーのチャットに閉じないと決めたとき。** 二つ目の
  クライアント — 別のアシスタント、CI、自分のサービス — が同じ検証済み
  クエリを要求した瞬間に、ベンダーのエージェントの中の文脈は原本の
  置き場ではなくなる。上の「データエージェント製品」が挙げた三つ目の
  違い — 中身が丸ごと出ること — が実務で効き始めるのはここである。
- **エージェントの答えについて「どの定義を採ったのか」を訊かれて、
  「順位が高かったから」では足りなくなったとき。** 自動で集めて順位を
  付ける文脈は、採った理由を重みで言う。人が確かめたかどうかで言いたく
  なったら、この枠である。
- **ナレッジの書き手が二人を超えたとき。** vault 節が数えたもの —
  検証の台帳、observer としての identity、*no* の記憶、並行する
  書き込み — は、一人のうちは一つも要らず、二人目から毎日要る。
- **「この数字の根拠クエリを誰がいつ確かめたか」を監査が訊いたとき。**
  ベンダーの中の verified フラグは、その問いに答える台帳ではない。
- **キュレーションした資産の置き場が不安になったとき。** 定義層の
  標準化([Ossie](https://github.com/apache/ossie))は provenance を
  運ばないので、丸ごと出て丸ごと戻ること(P2・P3)がそのまま出口になる。

どれも起きていないなら、上で選んだものを使い続けるのが正しい。

## この調査がどこにあるか

このページは生きた答えであり、代替が変われば変わることを前提にして
いる。その裏にある調査の日付入りスナップショットは
[0001](design/0001-architecture.md) §2 で取られた — カタログが
コンテキスト層になっていることとウェアハウス native の semantic layer に
ついての 2026-07-16 のノート、そしてメモリ層についての 2026-07-17 の
ノートである。0001 は [0142](design/0142-ochakai-carries-a-data-agent-that-does-not-rule.md)
が置き換えたので、あの二つのノートは墓標が指す全文のコミットにある —
**日付の付いた調査は書き換えないので、動かすのではなく置いてきた。**
landscape は決定ではないので、代わりにここで追う。その後の日付入りの
記録は issue にある — 41 組織の事例調査が
[#703](https://github.com/na0fu3y/ochakai/issues/703)(2026-08-19)、
このページの 2026-09-12 の訂正の元になった三週間分の差分が
[#849](https://github.com/na0fu3y/ochakai/issues/849)、日本の比較対象を
初めて調べ、ROADMAP のマイルストーンの元になった 2026-11-13 の差分が
[#997](https://github.com/na0fu3y/ochakai/issues/997)。
