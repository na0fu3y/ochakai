# ポジショニング

「X を使えばいいのでは」への答えをまとめたページ。ochakai をほかの製品と
比べ、ochakai が劣るところと、ほかを選んだほうがよい場合も書く。

**ナレッジの置き場としては、たいてい両立する。** ochakai は、データ
エージェントに渡すコンテキストの一部を受け持つもので、ウェアハウス、
カタログ、メモリ層、ノートアプリの代わりにはならない。受け持つのは、人が
検証したナレッジを、それを使うエージェント自身が書き、どのクライアントにも
同じ API で配ることである。

データエージェントとしては、ほかの製品と競合する。ochakai には自分の
エージェントがある(既定は off、
[0142](spec/architecture.md#データエージェント))。
2026-09-25 に、入れたチームが自分でデータエージェントを作らなくて済むことを
目標に決めた([ROADMAP](../ROADMAP.md#where-the-data-agent-is-going))。
ブラウザしか使わない人も直接質問できる完成品を目指していて、相手は
Databricks Genie、Snowflake Cortex Agents、BigQuery Conversational
Analytics、Hex Threads である。いまは機能で劣る。くわしくは
[データエージェント製品](#データエージェント製品)と
[ochakai が劣るところ](#ochakai-が劣るところ)に書く。

ochakai が断っているものは [README](../README.md#what-it-refuses) と
[ROADMAP](../ROADMAP.md#considered-and-deliberately-not-doing) に、機能を
小さく保つ理由は [docs/surface.md](surface.md) にある。以下の P1〜P5、
G1〜G5、M2、M4 は、surface.md の性質、目的、手段の番号である。

## 一行で

semantic layer を見れば、revenue = `SUM(price)` だと分かる。次のことは
分からない。

- 100 という数字が良いのか悪いのか
- この系列では、前年比がプラスでも何の情報にもならないこと
- 同じ名前の `traffic_source` 列が二つあり、別物であること
- この質問に使ってよいと誰かが認めた(sanctioned)クエリがどれか

ochakai はこうしたナレッジを保存し、一つずつに検証の記録を付ける。使った
エージェントは、次のナレッジを書き戻せる。ochakai のエージェントを入れると、
答えの根拠になった concept と、それを人が確かめたかどうかが、答えに付く。

## 公開されている実測

人が書いたコンテキストで精度が上がることは、公開された実測で分かっている。
五つ挙げる。**どれも ochakai を測ったものではない。** 最初の四つは
2026-08-21、五つ目は 2026-09-22 に原典で確かめ、数字はそのときのまま載せて
いる。

- **ベンダー自身の数字。** Snowflake は Cortex Analyst について「agentic
  AI system に semantic model を組み合わせて実世界のユースケースで 90%+
  の SQL 精度」と書いている。同じ内部評価セット(150 問)で、GPT-4o の単発
  生成は「51% に急落した」([2024-08-29](https://www.snowflake.com/en/blog/engineering/cortex-analyst-text-to-sql-accuracy-bi/))。
- **人が書いた文書が検索に与える影響。** Pinterest は「テーブル文書を
  埋め込みに入れない場合の検索ヒット率は 40%、文書に置く重みに比例して
  線形に上がり 90% に達した」と報告している([2024-04-03](https://medium.com/pinterest-engineering/how-we-built-text-to-sql-at-pinterest-30bad30dabff))。
  A/B テストの結果ではなく、重みを変えたときの変化である。
- **要素を切り分けた実験。** LinkedIn の SQL Bot は ablation で、ナレッジ
  グラフの構成要素が「4+(correct or close to correct)の割合を 9%(スキーマ
  のみ)から 48%(全部入り)へ上げる」と測った。寄与の大半は example query と
  テーブル・カラムの記述だった([arXiv:2507.14372](https://arxiv.org/abs/2507.14372)、2025-07)。
  一方、domain knowledge のレコードを足すと 4+ の割合は下がった。論文は、
  無関係なレコードのせいだろうと書いている。キュレーションした知識も、
  足せば必ず精度が上がるわけではない。
- **ベンチマークと実環境の差。** Prosus(Toqan)は ProLLM リーダーボードで
  「上位モデルは Stack Overflow データに対する SQL の acceptance が
  85–90%」と書く。テーブルが 2 つを超える用途では、out-of-the-box の
  text-to-SQL は「25% 未満から始まった」([2024-09-10](https://medium.com/prosus-ai-tech-blog/just-ask-data-insights-for-everyone-a21057d24263))。
- **コンテキストの渡し方と、採用前の比較を切り分けた実験。** EvoOntology
  (中国人民大学、[arXiv:2609.15779](https://arxiv.org/abs/2609.15779)、
  2026-09)は、データエージェントの前に置く意味層を MCP サーバーにした。
  エージェントの軌跡から型付きの編集を提案し、検証セットで元の版と比べて
  点が上がったものだけを採用する。著者が自分の実装を測った数字で、ここでは
  再現していない。
  - 同じ中身をプロンプトの先頭に固定で入れると、意味層が無いときを下回る
    ことがあった(DDR-Bench の Trajectory-Wise で Claude-Sonnet-5 が
    −15.0)。ツールで引かせると、六つのバックボーンすべてで上がった(平均
    +17.8)。
  - 育てるループの部品では、元の版と候補の比較を外したときに最も大きく
    下がった(−11.2)。次は、失敗を中身の問題か見せ方の問題かに振り分ける
    段だった(−6.3)。
  - 中身では、語を列に結ぶ対応づけ(外すと −13.4)と、観測した値の分布の
    ような根拠の記録(−8.7)の影響が最も大きかった。定義の文章だけが精度を
    上げていたわけではない。

最初の四つから分かるのは、人が書いたコンテキストが精度を上げることまでで、
それをどこに置くべきかは分からない。LookML でも semantic model でも wiki
でも、同じような数字が出るはずである。

五つ目では、全部を先に渡すより必要なときに引かせるほうがよく、採用する前の
比較がループでいちばん大事だった。ochakai との対応は次のとおり。

- **引かせる。** 想起フックが会話に入れるのは concept への案内の行だけで、
  本文はエージェントが search → get で取る
  ([0145](spec/faces.md))。
- **比べる。** 利用者の手順になっている([最初のひと月](guides/onboarding.md)
  §3)。
- **育てるループ。** クライアント側の
  [棚卸しの skill](../examples/claude-code/bundle/skills/ochakai-triage.md)
  で行う。答えられなかった質問と失敗報告をまとめ、見せ方・中身・構造に
  振り分ける。根拠のある候補だけを一件ずつ書き、前後を比べる。
- **LLM を使う場所。** EvoOntology と同じく、書く側のエージェントだけで
  使う。ochakai の検索と読み取りには使わない(0142)。

次の三つは、EvoOntology と変えている。

- 比較で決めるのは、候補を残すかどうかまでである。比較を通っても検証済みには
  せず、採用するかどうかは人が決める。EvoOntology は検証セットの点数だけで
  決める。
- ツールは育てない。ochakai の MCP ツールはすべてのクライアントで共通なので、
  デプロイごとには変えない。ループで変えるのは `synonyms` と説明だけである。
  EvoOntology の改善の 57% は、エージェントに見せる関数とその説明の書き換えに
  よるもので、この分はあきらめている。
- 特定のモデルには合わせない。EvoOntology はバックボーンごとに別の層を育て、
  ほかのバックボーンに移すとどの組でも 6.6 以上下がったと測っている。
  ochakai は一つのベースをすべてのクライアントで使うので、あるモデルに
  合わせると、別のモデルを使うクライアントで精度が下がる。

2026 年には、社内のデータエージェントの報告も出た。四つ挙げる(2026-09-25 に
原典で確かめた。これも ochakai を測ったものではない)。

- **Anthropic。** 分析エージェントの正答は、skill(必要なときに読む markdown の
  フォルダ)が無いと「21% を超えなかった」が、足すと集計で 95% を超えた。
  過去の数千のクエリをそのまま引かせても、精度は 1 ポイント未満しか
  変わらず、クエリは構造化した文書にまとめ直している。下書きは Claude も
  するが、キュレーションと所有は人が受け持つ
  ([2026-06-03](https://claude.com/blog/how-anthropic-enables-self-service-data-analytics-with-claude))。
- **OpenAI。** コンテキストを六層に分けている。テーブルの使用状況(スキーマ、
  lineage、過去のクエリ)、人の注釈、Codex がコードから導いた定義、Slack や
  Notion の社内知識、メモリ、ウェアハウスへのライブクエリである。人が
  キュレーションするのは注釈の一層だけで、メモリは、利用者の訂正を保存するか
  どうかを会話の中で確認する。回帰は、正解の SQL を人が書いた質問の組で測る
  ([2026-01-29](https://openai.com/index/inside-our-in-house-data-agent/))。
- **Vercel。** d0 は専用ツールの 80% を消し、bash だけでファイルを読ませた。
  成功率は 80% から 100% に上がり、手数は約 12 から約 7 に減った。
  「semantic layer が既に良い文書だったから効いた」と書いている
  ([2025-12-22](https://vercel.com/blog/we-removed-80-percent-of-our-agents-tools))。
- **Snowflake。** Cortex Sense は、過去のクエリ、変換ツールのモデル、BI の
  メトリクスから自動で文脈を集め、難問セットの正答を 24.1% から 86.3% に
  上げた。初期の社内評価セットでは、手でキュレーションした semantic view に
  並び、定義が古くなったところと view の無い領域では上回り、人を 10 ポイント
  上回った。最近のクエリ履歴の影響が大きかったという
  ([2026-06-30](https://www.snowflake.com/en/blog/enterprise-ai-agents-grounded-context/)、
  社内の数字)。

コンテキストで精度が上がる点は四つとも同じで、誰が書くのがよいかは分かれて
いる。Anthropic と Vercel では人が書いた層で精度が上がった。過去のクエリは、
Anthropic では役に立たず、Snowflake では役に立った。測った対象も質問も違い、
ここではどちらも再現していない。ochakai は、人が書いて確かめる側を選んでいる。
自動で集めた文脈が人の手を上回ったという Snowflake の数字は、
[ochakai が劣るところ](#ochakai-が劣るところ)にも挙げた。

ここまでの実測からは、誰が確かめたか、どのクライアントに配れるか、間違いだと
分かったときにどう直すかは分からない。以下では、この三つを中心に比べる。

## 比較

| 比較対象 | 相手にあるもの | 相手に無いもの | ochakai との関係 |
|---|---|---|---|
| [Google Cloud Knowledge Catalog](https://cloud.google.com/products/knowledge-catalog)(旧 Dataplex) | 同じ Google Cloud の IAM、用意するものが無いこと、自動収集、lineage、品質、用語集、Gemini が生成する説明と example query、Context API とリモート MCP | 人の検証を中心にした流れ、削除の理由の記録、OKF での丸ごとの書き出し、一つのテーブルに二つ目の読み方を並べること | 同じ雲で重なる([くわしく](#google-cloud-knowledge-catalog旧-dataplex)) |
| ウェアハウス native の semantic layer(dbt MCP、Cube、Lightdash、Snowflake Semantic Views、Databricks Metric Views)と、その標準([Apache Ossie](https://github.com/apache/ossie)、旧 OSI) | メトリクス定義、ディメンション、コンパイルされた SQL。Snowflake には Business Ontology(owner、承認状態、用語集。public preview 前)もある | 数字の解釈、書き戻し、ウェアハウスをまたぐナレッジ、未承認のものをそう示して配ること、誰がいつ確認したかの記録 | 両立([くわしく](#ウェアハウス-native-の-semantic-layer)) |
| 「コンテキスト層」になったカタログ(OpenMetadata、DataHub、Atlan) | 技術メタデータ、リネージ、オーナーシップ、大規模な収集 | キュレーションの部分が OSS であること(解釈とレビューは有料版にあることが多い) | 両立。既に運用しているなら ochakai の代わりになる([くわしく](#コンテキスト層としてのカタログ)) |
| エージェントのメモリ層(mem0、Zep / Graphiti、Letta、[MemPalace](https://github.com/mempalace/mempalace)、[remnic](https://github.com/joshuaswarren/remnic)) | ユーザーごと・エージェントごとの記憶、自動抽出・自動注入、チームでの共有。MemPalace は書き込みに LLM を使わない。Letta のメモリは git 管理の markdown + frontmatter。remnic には人の承認、provenance、訂正のループがある | 認証された呼び出し元の名前が残る検証の記録、secret を置かないこと(remnic は bearer token) | 両立([くわしく](#エージェントのメモリ層)) |
| 自分の文書に対する RAG | ほかの目的で書かれた文書の断片 | レビュー済みの主張という単位、provenance、エージェントによる書き戻し | 両立([くわしく](#自分の文書に対する-rag)) |
| データエージェント製品([Genie One / Ontology / Agents](https://www.databricks.com/blog/introducing-genie-one-genie-ontology-and-genie-agents)、Cortex Agents + [Cortex Sense](https://www.snowflake.com/en/blog/enterprise-ai-agents-grounded-context/)、[BigQuery Conversational Analytics](https://docs.cloud.google.com/gemini/docs/conversational-analytics-api/data-agent-system-instructions)、[Hex Threads](https://learn.hex.tech/docs/explore-data/threads)) | 完成したエージェント。チャートと表、Slack / Teams / モバイル、スケジュールと外部への操作、初日から使える自動収集の文脈、検証済みクエリ | 人の検証の記録に基づく根拠、削除の理由、OKF での丸ごとの書き出し、ほかのクライアントに同じ中身を配ること | 競合する。いまは ochakai が機能で劣る([くわしく](#データエージェント製品)) |
| 日本で比べられるもの(BigQuery の会話型分析、primeNumber COMETA、Quollio、DataCurrent OwnSight Agent、Markdown 用語集を Claude Code に読ませる社内の運用) | 東京での保存と処理、承認した集計を「認証済み」にする流れ、国内の伴走と日本語の解説、用意するものが無いこと | 誰がいつ確かめたかの記録、配るときに検証の状態を示すこと、OKF での丸ごとの書き出し、自分で動かせる OSS | 代わりになるものと、ochakai の需要を示すものの両方がある([くわしく](#日本で比べられるもの)) |
| FDE 型オントロジー([Palantir Foundry Ontology](https://www.palantir.com/docs/foundry/ontology/overview)) | 組織のデジタルツイン。オブジェクトとリンク、Action と write-back、ライブデータへの接続、プラットフォーム内のガバナンス | プラットフォームの外への持ち出し、FDE 無しの立ち上げ、テナントごとの安価なセルフホスト | 目指すものは同じで、導入の仕方が違う([くわしく](#fde-型オントロジー)) |
| OSS の「Palantir 代替」([semantica](https://github.com/semantica-agi/semantica)) | 数十ソースの取り込みと自動抽出、複数種類のグラフ・ベクトルストア、OWL/SHACL、PROV-O、エージェントの決定の因果記録、セルフホスト | 人の検証を中心にした流れ(decision の記録は検証ではない)、secret を置かないこと、単一形式での往復、キュレーションで保つ小ささ | 使う言葉は重なるが、やることが違う([くわしく](#oss-のpalantir-代替)) |
| ローカルファーストのデータワークスペース([helix-foundry](https://github.com/HelixDB/helix-foundry)) | コーディングエージェントに任せる導入、SaaS とデータベースのコネクタ、ソースをまたいで決定的に提案されるオントロジーと一度の確認、実行した SQL とスナップショットの引用が付く答え、ローカルのモデル | チームでの利用と、誰が確かめたかの記録(アカウントが無い)、secret を置かないこと、OKF での丸ごとの書き出し | 同じ No FDE を目指すが、引き換えにするものが違う([くわしく](#ローカルファーストのデータワークスペース)) |
| グラフ DB ネイティブのオントロジー基盤([NebulaGraph](https://nebula-graph.io/posts/ontology-and-graph-databases-enterprise-ai-from-theory-to-production-reality)、Neo4j + GraphRAG) | 型システムと書き込み時のスキーマ強制、型間のリレーション制約、数十億ノードへのスケール、多段トラバーサルとグラフアルゴリズム | 初めから中心にある検証のループ(成熟モデルの最終段にある)、markdown での書き出し、小さな規模で済む単純さ | 想定する規模が違う([くわしく](#グラフ-db-ネイティブのオントロジー基盤)) |
| OKF ネイティブのローカルツール群と、MCP サーバー付きの markdown vault([okf-skills](https://github.com/scaccogatto/okf-skills)、[okfcli](https://github.com/okfcli/okf)、[serradura/okf](https://github.com/serradura/okf)、[kaut](https://github.com/yurgeno/kaut)、LLM Wiki 系の [llm-wiki-compiler](https://github.com/atomicstrata/llm-wiki-compiler)、Obsidian、ノートの git リポジトリ) | 同じ OKF の markdown + frontmatter、リンク、手元での所有、エージェントによる読み書き。一部には draft キューと書き込みの承認、rationale 付きの approve / reject の記録もある([KL4A](https://github.com/CogniSwitch/KL4A)) | 認証された呼び出し元に基づく検証の記録(`verified` は誰かが書いた一行)、結果報告と、答えの無かった質問の計測 | 両立([くわしく](#a-markdown-vault-with-an-mcp-server)) |

どの相手と比べても違いになる ochakai の特徴が三つある。以下の節ではくり返さず、
ここを参照する。

- **検証の記録。** 誰がいつ確かめたかを、認証された呼び出し元の名前で、
  status とは別に記録する
  ([0065](spec/identity.md#記録される名前)、
  [0075](spec/okf.md#バンドルとオブジェクト))。取り込んだ
  文書の `verified` は、検証として数えない
  ([0009](spec/okf.md#provenance-はインスタンスのものである))。人の検証は
  `human-reviewed`、人が委任した確認ジョブ(`process:`)の検証は
  `machine-confirmed` と表示する(ジョブの中身は LLM でもよい。
  [0160](decisions/0160-ruling-is-a-tier-and-a-delegation.md)、
  [0141](spec/loop.md))。検証していない
  ものも、そうと分かる形で配る。
- **削除の理由。** 誤りと判断した concept は理由を付けて削除し、理由は
  リビジョンと `log.md` に残る。次に書く人は理由を読めるが、同じ提案をもう一度
  書くことは止めない([0135](spec/loop.md#裁定と-trust)、[ループ](loop.md))。
- **丸ごとの書き出し。** ナレッジはすべて OKF のバンドルとして書き出せ、
  そのまま読み込める(P2、P3)。同じ中身を、Claude Code、ホストされた MCP
  エージェント、CI に同じ API で配る。

ochakai がしないことも、どの比較でも同じである。コネクタと取り込みは無く、
サーバーは SQL を実行せず、検索と読み取りに LLM を使わない(0142 §2、§3)。
カタログや semantic model の内容を入れたいときは、自分のサービスアカウントで
動く普通のクライアントとして書く([例](../examples/bigquery-catalog))。

### Google Cloud Knowledge Catalog(旧 Dataplex)

多くのチームは、これで足りる。

Knowledge Catalog は、ochakai と同じ Google Cloud の IAM で動く。用意する
ものは無く、プロジェクトで API を有効にすれば済む。Cloud Run も Postgres も、
月 $10 の費用も要らない。Claude Code からも、リモート MCP サーバー
`https://dataplex.googleapis.com/mcp`(OAuth 2.0 + IAM、read-only と
read-write のスコープ)で使える。P5 と G2 を ochakai と同じように満たすので、
必須の要件だけでは候補から外せない。このページの比較対象で、そう言えるのは
Knowledge Catalog だけである。

主な機能は次のとおり(2026-08-25 と 2026-09-03 に原典で確かめた)。

- BigQuery ほかからの自動収集、lineage、データ品質、ビジネス用語集(GA)
- Gemini が生成する説明、関係、example query
- semantic search、Context API、MCP によるエージェントへの配信
  ([AI agents 向けの解説](https://docs.cloud.google.com/dataplex/docs/ai-overview))
- verified queries and semantic guardrails(Preview、
  [2026-04-23 の発表](https://cloud.google.com/blog/products/data-analytics/introducing-the-google-cloud-knowledge-catalog))。
  幻覚した join を検証済みのクエリで置き換える機能で、ochakai の
  `Attested Computation` と同じ問題を扱う

名前は 2026-04-10 に Dataplex Universal Catalog から変わった
([overview](https://docs.cloud.google.com/dataplex/docs/introduction))。

**ochakai との違いは三つある。**

- **起点。** Knowledge Catalog では機械が生成し、data steward が「AI が
  生成したメタデータをレビューし、キュレーションし、昇格させる」(use case の
  言葉)。ochakai では、人か、人の検証を待つ draft を書くエージェントが
  始める。誰がいつ確かめたかの記録と削除の理由も残る
  ([共通の違い](#比較))。監査ログは、この記録の代わりにならない。
- **書き出し。** Knowledge Catalog のメタデータは Cloud Storage に export して
  BigQuery から読める。ただし形式はカタログ独自で、丸ごと読み込み直せる OKF
  のバンドルではない。
- **単位。** Knowledge Catalog ではテーブルごとの欄に書き、ochakai では文書を
  書く。BigQuery のテーブルには system entry が一つ自動でできる。自動で入る
  required aspect は編集できず、足せるのは optional aspect だけである。
  それも[エントリレベルでは aspect type ごとに最大一つ](https://docs.cloud.google.com/dataplex/docs/enrich-entries-metadata)
  で(列ごとには複数付けられる)、付け直すと前の中身は置き換わる。部門ごとに
  違う解釈や、検証前の draft を同じテーブルに並べるには、aspect type を
  もう一つ作るか、自分の entry group に custom entry を別に作る必要がある。
  ochakai では、同じテーブルを `resource` に書いた concept をいくつでも作れ、
  著者、検証の状態、履歴はそれぞれに付く。

2026-08-27 からは OKF も読む。リポジトリの `kcmd push` が、OKF v0.2 の
バンドルを concept ごとの Entry(`okf-bundle`)に写す。各 Entry には、本文の
aspect と、`verified` / `stale_after` / `generated` / `attester` / `sources` /
`status` を含む 13 欄の `okf` aspect が付く。`LookupContext` はこれを YAML で
エージェントに返す
([発表](https://cloud.google.com/blog/products/data-analytics/scale-okf-bundles-across-an-organization-with-knowledge-catalog))。
この経路なら、一つのテーブルに二つ目の読み方を並べられる。`ochakai export` の
バンドルも入れられる([実測](#kcmd-push))。`verified` は文書の frontmatter から
写すだけで、カタログ自身は検証せず、操作した人の identity も記録しない。
ochakai も、Knowledge Catalog から来た `verified` を検証とは扱わず、import で
`x-ochakai-received` に入れる(0009 §3.2、0046 §2.2)。OKF への書き戻し、
レビューキュー、理由を付けた削除、outcome の報告は、発表の記事に書かれていない。

2026-12-21 には変更履歴が Preview で入った
([Metadata change history](https://docs.cloud.google.com/knowledge-catalog/docs/about-change-history)、
2026-12-22 に確かめた)。エントリや aspect の作成・更新・削除について、誰が、
いつ、どの欄を変えたかと、その差分が残る。ochakai の履歴とは次のように違う。

| | Knowledge Catalog | ochakai |
|---|---|---|
| 保持期間 | 30 日で固定 | 期限なし |
| 残るもの | 欄ごとの差分 | 版ごとの文書全体と、削除の理由 |
| 変更の理由を書く欄 | 無い | 削除には理由を付けられる |
| 絞り込み | 著者、時刻 | 著者では絞り込めない |
| 差し戻し | コンソールから欄の単位で | 文書の単位で。編集画面で読んでから保存する |
| 対象外 | 用語集 | — |

規格の OKF は、製品の Knowledge Catalog とは別のものである。OKF の SPEC と
参照バンドルは、2026-08-14 から
[GoogleCloudPlatform/open-knowledge-format](https://github.com/GoogleCloudPlatform/open-knowledge-format)
にある。ochakai の型の語彙は、この参照バンドルに合わせている
([0036](spec/okf.md#バンドルとオブジェクト))。前に置かれていた
`knowledge-catalog/okf` は、その README に「凍結スナップショットで保守しない」
とある写しである。

ochakai と比べ直すのは、verified queries が Preview を出て、次の三つが
そろったときである。

1. カタログ自身が、検証を行為者の identity で記録する。
2. 認めなかったものが、理由と一緒に残る。
3. 丸ごと OKF に戻せる。

そうなれば、BigQuery だけを使うチームは Google Cloud の中で足りる。ochakai を
選ぶ理由はほとんど残らない。2026-09-12 のリリースノートまでに増えたのは dbt
Core / MetricFlow の import(Preview、08-26)と data domains(Preview、09-07)
である。verified queries は Preview のままで、三つのどれも満たされていない。

### ウェアハウス native の semantic layer

ウェアハウスが一つで、足りないのがメトリクス定義なら、そのウェアハウスの
semantic layer を使えばよい。2026 年にはウェアハウスがメトリクス定義を
スキーマオブジェクトとして保存するようになり、その場合 ochakai の `Metric`
concept は重複する。ochakai が受け持つのは、semantic model の YAML に収まらない
もの、つまりベースライン、注意書き、しきい値、使ってよいと認めたクエリ、
ウェアハウスをまたぐナレッジである。ochakai は SQL の生成をやめている。
エージェントに要るのは検証済みのクエリとその注意書きだと考えたからである
([0070](spec/declined.md))。

[Apache Ossie](https://github.com/apache/ossie)(incubating、旧 Open Semantic
Interchange / OSI)は、定義の層の標準である。Snowflake、dbt Labs、Salesforce
ほかが始め、Apache Software Foundation に寄贈されて Incubator に入った
(Apache-2.0)。2026-08 に読んだ `core-spec/spec.yaml`(`0.2.0.dev0`、draft)の
トップレベルは、`semantic_model` / `datasets` / `fields` / `metrics` /
`relationships` / `dialects` / `datatypes` である。`0.2.0.dev0` はリポジトリの
中の開発版で、リリースされた版は v0.1(2026-01-27)だけだった。GitHub release
は無い(2026-09-12)。

ochakai とは競合しない。Ossie がそろえるのは revenue = `SUM(price)` という定義の
書き方で、ochakai が保存するのは、100 が良いのか悪いのかという解釈である。
Ossie の `spec.yaml` には、provenance、検証、trust、鮮度、著者を書く構造が
無く、あるのはベンダーごとの `custom_extensions` だけである。OKF は、誰が書き、
誰が確認し、いつ古くなるかを中心に置いている(0065、0141)。

ochakai は Ossie を保存形式やワイヤの形式にしない。OKF の横に第二の形式を
置くことになり、P3 に反する。見直すのは、Ossie が incubating を出て、かつ
「この定義を人が確認した」ことを core に書けるようになったときである。その
ときは OKF との対応を書く価値がある。2026-09-12 の時点で近い提案は
Discussion #267 だけで(モデルごとに `verified` / `inferred` / `proposed` の
evidence grade を置く外部キット)、maintainer の返信は無い。

2026-11-13 には、Ossie は道具どうしで定義を渡す形式として使われ始めていた。

- Hex の CLI は、Ossie のモデルを Hex の semantic YAML に変換する
  ([changelog](https://learn.hex.tech/changelog)、2026-10-22)。
- [WrenAI](https://github.com/Canner/WrenAI) は v0.17 で Ossie に書き出す。
- [NVIDIA Auto Ontology](https://github.com/NVIDIA/auto-ontology)(Apache-2.0、
  Postgres + pgvector)は、ウェアハウスを調べて draft を作り、人が名前・説明・
  SQL を certify し、Ossie で出し入れする。MCP は読み取りだけである。新しい
  製品の中では ochakai に最も近いが、誰がいつ certify したかの記録は
  リポジトリに書かれていない。

規格のほうは進んでいない。`spec.yaml` は `0.3.0.dev0` の draft で、GitHub
release は無く、owner・certified・provenance の欄は ROADMAP の将来項目の
ままである。見直す条件は満たされていない。ただし Ossie を読む道具が増えた
ので、draft の材料として読む価値は上がった。ochakai の ROADMAP でも、この項目を
四番目から二番目に上げた。

Snowflake は 2026-11-03 に Business Ontology を発表した
([発表](https://www.snowflake.com/en/blog/business-ontology-context/)、
public preview は「soon」で、まだ使えない。2026-11-04 に確かめた)。semantic view
の上に置く定義の層で、用語ごとに owner、承認状態、ドメインの範囲、同義語、
関連する用語、意図した変種を書き、それを計算する semantic view のメトリクスに
結び付ける。AI の提案と import した用語集は draft になり、owner が承認した
ものだけがエージェントに配られる。推論した文脈(Cortex Sense)と衝突すれば、
承認済みの定義を使う。Snowflake の中に限れば、semantic layer にも用語集と承認の
状態がある。ochakai との違いは四つ残る。

- **未承認のものの扱い。** Business Ontology は配らない。ochakai は、検証の
  状態と来歴を付けて配る。
- **履歴と、認めなかった理由。** 発表にあるのは owner と承認状態という、いまの状態
  までである。誰がいつ承認したかの履歴と、認めなかった理由には触れていない。
- **承認の書き出し。** Ossie と RDF で concept・定義・関係を出し入れできるが、
  owner と承認状態が含まれるかは書かれていない。Ossie を見直す条件は、これでは
  満たされない。
- **使える範囲。** 承認の権限は Horizon Catalog が決め、配る先は Snowflake の
  エージェントである。外のエージェントは、MCP で semantic view を引ける。

import した定義を draft で受け、人が承認してから使うという流れは、ROADMAP の
Next の二番目「Ossie・dbt・semantic view を draft の材料として読む」と同じで
ある。

### コンテキスト層としてのカタログ

Google の Knowledge Catalog 以外のカタログを扱う。

MCP サーバー付きのカタログを既に運用しているなら、それで足りると考えてよい。
目的は ochakai に最も近い。違いは二つある。

- 解釈のナレッジとレビューのループが、有料版ではなくオープンソースの本体に
  ある。
- 収集せず、人がキュレーションする。量よりも、確かめてあることを優先する。

カタログが無いチームは ochakai を単独で使える。カタログがあるチームは、
エージェント向けの検証済みナレッジの置き場として並べて使える。

個別の製品は次のとおり。

- **Lightdash**(2026-09-12)。verified content が GA になり、chart、dashboard、
  AI エージェントの回答に verified を付けられる。バッジには誰がいつ確かめたかが
  出て、`lightdash download` の YAML にも検証のメタデータが入る。エージェントは
  verified のものを先に使う([docs](https://docs.lightdash.com/guides/verified-content))。
  レビューの機能は有料版だけ、とはカテゴリ全体には言えなくなった。ただし
  OSS 版で使えるかは確かめていない。検証の単位はチャートと回答で、定義の
  読み方ではない。
- **[ktx](https://github.com/Kaelio/ktx)**(Apache-2.0)。「data agent 向けの
  実行可能な context layer」で、ウェアハウスの introspection と LLM による編纂で
  wiki markdown と YAML の semantic layer を作り、CLI と MCP で配る。LLM に
  知識を編纂させることと、サーバーで SQL を実行することは、どちらも ochakai が
  断っている。ochakai では、ほかの道具が編纂した結果を OKF で import できる
  ([LLM Wiki での実測](#llm-wiki))。
- **Fivetran の Context Layer**(2026-09-16 発表、限定プレビュー)。Notion、
  Confluence、Salesforce、dbt を取り込んでウェアハウスに表として書く。
  エージェントのセッションも、答え、根拠の SQL や文書、置いた仮定ごと書き戻し、
  curator に自信の低い答えと足りないところを見せる
  ([発表](https://www.fivetran.com/blog/announcing-fivetran-context-layer))。
- **DataHub Cloud 2.3**。Context Evals がある。エージェントの変更は提案として
  出すが、MCP の `save_document` / `update_document` で文書を直接書き換える
  こともできる
  ([release notes](https://docs.datahub.com/docs/managed-datahub/release-notes/v_2_3_0))。

Fivetran と DataHub は 2026-11-13 に確かめた。エージェントが使った結果を
curator に返す点は、ochakai の `report_outcome` と、答えの無かった質問の記録に
あたる。取り込みと、エージェントによる文書の直接の書き換えは、ochakai では
断っている。エージェントが書いたものは draft のままで、検証されるまで信頼の段は
上がらない。

### エージェントのメモリ層

エージェントに、利用者の好みや進行中の作業を覚えさせたいなら、メモリ層を使う。
メモリ層は起きたことを覚え、ochakai は人が確かめたことを残す。両方を使って
よい。

メモリ層も近づいていて、次の三つはもう一律の違いとは言えない(2026-09-05 に
原典で確かめた)。

- **書き込みに LLM を使うか。** MemPalace は使わない。分類も分割も正規表現と
  語彙スコアで行い、本文はそのまま保存して、LongMemEval R@5 96.6% を公表して
  いる。批判する論文も、その数字は再現できるとしている。ただし役に立って
  いるのは、そのまま保存することと既定の埋め込みで、階層の比喩ではないという
  ([arXiv:2604.21284](https://arxiv.org/abs/2604.21284))。
- **記憶が個人だけのものか。** MemPalace には共有ハブが、Letta にはクラウドの
  共有メモリと git のリモートが、mem0 には `app_id` / `org_id` のスコープが
  ある。
- **レビューがあるか。**
  - Letta の dreaming では、提案を適用する前の見直しを任意で入れられる。
    設定名は "Agent reviews before applying" で、見直すのはエージェント自身で
    ある。人の承認は要らない。
  - Zep は、ABAC、保持期限、全リクエストの監査証跡を売っている。
  - 人が承認するものは、OSS で markdown-native の中では
    [remnic](https://github.com/joshuaswarren/remnic) だけである(2026-09-12)。
  - 商用の [Memco](https://www.memco.ai/) は、承認した人を lesson ごとに
    記録する。
  - TencentDB Agent Memory の Team Memory(2026-08-13)は、項目に owner /
    version / status を付け、「レビューしてから共有する」としている。
  - Databricks Genie の memory confirmation prompts(Beta、2026-09-10)は、
    エージェントが提案した事実を人に確認させる。

最後の三つには、丸ごとの書き出しが無い。outcome を承認者に結び付けて数で
記録するものは、見つかっていない。

残る違いは、検証がインスタンス自身の記録として、認証された呼び出し元の名前で
残ることである([共通の違い](#比較))。mem0 の history には old / new と
`user_id` があるが、操作した人の名前は無い。feedback(POSITIVE / NEGATIVE /
VERY_NEGATIVE と理由)は自社のチューニングに使うもので、人が読む画面は無い。
mem0 自身の 2026 年の報告は、誰が記憶を検査できて、いつ消えるかを、
application-layer の未解決事項に挙げている。

保存する形も近づいた。Letta は 2026-02 に、メモリを git 管理の markdown + YAML
frontmatter に作り直した(MemFS)。毎回の system prompt に入るのは `system/` の
下だけで、残りはファイルの一覧だけを見せ、必要なときに読ませる。

ochakai が劣るのは手軽さである。メモリ層では、エージェントが覚えようと判断
しなくても記憶が残る。ochakai では、Claude Code の
[フック](../examples/claude-code)で想起と書き戻しを自動にできる(LLM は
使わない)。

期限切れの扱いも違う。mem0 は期限の切れた記憶を既定で検索から隠す
(`show_expired` で戻せる)。ochakai の期限切れは再確認が要るという意味で、
間違いとは限らない。隠さず、順位も変えず、フックが入れる案内の行に印を付ける
(0141 §7)。

### 自分の文書に対する RAG

RAG は、ほかの目的で書かれた文書から断片を取ってくる。答えの正しさは、元の
wiki の正しさを超えない。ochakai が返すのは concept 単位のナレッジで、誰が
書き、誰がいつ確かめたかが付く。長く確かめていないナレッジと、間違いと報告
されたナレッジは、フィードで見つけられる。

作り方も違う。RAG の索引は既にある文書から作る。ochakai のナレッジは、それを
使うエージェントが draft を書き、人が検証して増やす。

既にある文書を探したいなら RAG、確かめたナレッジを残したいなら ochakai を
使う。両方を使ってもよい。

### データエージェント製品

ここは ochakai と競合し、いまは機能で劣る。ochakai は 2026-09-25 に自分の
エージェントを完成品にすると決めたので、エージェントどうしで比べる。この節の
事実は、ほかに日付が無ければ同じ日に原典で確かめた。

- **Databricks。** 文脈を自動で集める。Genie Ontology は、テーブル、クエリ、
  ダッシュボード、パイプライン、つないだアプリから知識の断片を抜き出す。
  PageRank に似たやり方で重みを付け、重いものから使って答える。重みは、
  出どころ、書き手の権威、使われる頻度、certified な資産との近さ、鮮度で
  決まる。発表では、チームに「hand-curate を求めずに」文脈の問題を解くと
  している
  ([2026-06-16](https://www.databricks.com/blog/introducing-genie-one-genie-ontology-and-genie-agents))。
  Genie One は Slack、Teams、モバイル、スケジュールに対応し、Genie Agents は
  外部のシステムにも書き込める。2026-11-13 に確かめると、per-user の Memory が
  GA になり(09-29)、Ontology は dbt など外部の道具で動いたクエリからも断片を
  集めるようになっていた(10-22)。採用前のレビューは足されていない
  ([release notes](https://docs.databricks.com/gcp/en/ai-bi/release-notes/2026))。
- **Snowflake。** これも自動で集める。Cortex Sense(private preview、
  2026-06-30 の発表)は過去のクエリから文脈を集め、衝突したときは Web 検索の
  ように relevance、authority、popularity、freshness で順位を付ける。二つの
  定義が衝突すれば builder に質問し、訂正は会話で伝える。2026-11-03 には、
  人が承認する定義の層(Business Ontology)も発表した。承認済みの定義があれば、
  推論より先に使う([くわしく](#ウェアハウス-native-の-semantic-layer))。
  verified query suggestions は、どの verified query にも当たらなかったよくある
  質問から候補を作り、採用には人の承認が要る
  ([docs](https://docs.snowflake.com/en/user-guide/views-semantic/verified-query-suggestions)、
  2026-11-13 に確かめた)。
- **Google。** Conversational Analytics では、テーブルと列の説明、同義語、
  example query、system instructions を開発者が書く(authored context)。
  staging と published の版を分け、前の版に戻せる
  ([docs](https://docs.cloud.google.com/gemini/docs/conversational-analytics-api/data-agent-system-instructions)、
  2026-09-23 更新)。人が書く点で ochakai に最も近いが、誰が確かめたかを記録する
  とは文書に書かれていない。Looker の verified queries は GA になり(08-28)、
  応答に verified query を使ったときは `matchedQuery` で分かる(2026-11-13 に
  確かめた)。
- **Hex Threads。** 答え方が ochakai に最も近い。管理者と editor が資産を
  endorse し、Endorsed Mode では、エージェントは「endorse された資産だけを
  使う」。2026-08-10 からは、新しい thread をこのモードで開くことを既定にできる
  ([docs](https://learn.hex.tech/docs/explore-data/threads))。さらに Governed
  mode では、エージェントが使ってよい semantic model、テーブル、プロジェクトを
  管理者が決める(10-30、[changelog](https://learn.hex.tech/changelog))。

機械が候補を出して人が採用することと、人が認めたものだけから答えることは、
ochakai だけの特徴ではない。どの製品にも見当たらないのは、どの答えについても
誰がいつ確かめたかを記録から示すことと、人の確認と機械の確認を分けて配ること
である。

**ochakai との違いは三つある。** Genie Ontology と Cortex Sense の発表は、
どれにも触れていない。

- **根拠の検証が記録で分かる。** ochakai のエージェントの答えには、根拠の
  concept と、それを人が確かめたかどうかが付く。エージェントは提案するだけで、
  検証も削除もしない(0142 §3)。信頼の段が上がるのは、人が検証したときと、人が
  委任した確認ジョブが検証したときだけである([共通の違い](#比較))。Genie と
  Cortex Sense では、どの読み方を使うかを機械の順位で決める。例外は Business
  Ontology で承認された定義がある用語だが、その承認で決まるのは配るかどうか
  だけで、検証の記録から信頼の段を示すものではない。
- **間違いの直し方が残る。** 答えに「違っていた」と一言を付けると、失敗の結果報告として
  棚卸しの対象になる。続けて「修正案を作る」を押すと、エージェントが原因を
  挙げ、直した draft を書く。採用するかどうかは人が決め、採用せずに削除するときは理由を残せる
  ([ループ](loop.md))。
- **中身を丸ごと書き出せる。** ナレッジは OKF v0.3 のバンドルで書き出し、
  読み込める(0075 §1)。ほかのエージェントも同じナレッジを読み、質問と回答
  (turn)を ochakai に残せる
  ([0144](spec/loop.md#エージェントの会話の記録))。Databricks、
  Snowflake、Google の文脈は、それぞれの製品の中で使うために集められている。

完成品を目指しても、次の制限は変えない
([ROADMAP](../ROADMAP.md#where-the-data-agent-is-going))。追いつこうとするのは、
この範囲で作れる機能だけである。

- サーバーは SQL を実行しない
- クエリは質問した本人の権限で動く
- secret を置かない
- エージェントは既定で off
- MCP ではエージェントを提供しない

データが一つのプラットフォームに収まっていて、Slack、モバイル、スケジュール付きの
エージェントが明日から要るなら、そのプラットフォームの製品のほうが完成している。

### 日本で比べられるもの

2026-11-13 に調べた範囲で比べる
([調査記録](https://github.com/na0fu3y/ochakai/issues/997))。価格と、国産 SaaS の
LLM の推論がどこで行われるかは確かめられていない。

- **[BigQuery の会話型分析](https://docs.cloud.google.com/bigquery/docs/conversational-analytics?hl=ja)。**
  日本では、ochakai の代わりとして最も有力である。エージェントの保存と ML 処理を
  asia-northeast1 に置ける(2026-06-04 より前に作ったものは global のままで、
  保存後に変えられない)。文脈の中では検証済みクエリが最優先で、質問に合えば
  必ずそれを実行する。用意するものが無く、国内の Google Cloud パートナーによる
  日本語の解説も多い。両立もでき、検証済みクエリの原本を検証の記録と一緒に
  ochakai に置く使い方がある。その必要が無ければ、こちらで足りる。
- **primeNumber の [COMETA](https://it.impress.co.jp/articles/-/29878)。**
  考え方が最も近い。現場が AI で作った集計をシステム部門が承認すると、その計算が
  「認証済み」としてセマンティックレイヤーに入り、以後は AI もその定義で計算する
  (2026-10-08 の報道、同時に BI 機能)。誰がいつ承認したかの履歴と、配るときに
  承認の状態を示すかは確かめていない。SaaS で、専門スタッフの支援が付く。
- **[Quollio](https://it.impress.co.jp/articles/-/29717)。** 国内のデータ
  カタログ。2026-08-26 に MCP サーバーを足し、Claude Code などからメタデータを
  読み書きできる。ochakai との関係は
  [ほかのカタログ](#コンテキスト層としてのカタログ)と同じである。
- **DataCurrent の [OwnSight Agent](https://www.datacurrent.co.jp/releases/20260630/)**
  (2026-06-30)。構成が最も近い。顧客の Google Cloud の中に作り、BigQuery と
  Looker につなぎ、セマンティックレイヤー、用語集、過去の分析知見を使う。
  コンサルティングと組み合わせて売られている。人が承認する仕組みは発表に
  書かれていない。
- **大手の汎用エージェント。** ChatGPT の Data agent は、BigQuery などに
  つなぎ、接続したアカウントの権限で動く(2026-09 の報道)。
  [ThoughtSpot](https://docs.thoughtspot.com/cloud/latest/spotter-localization)
  は、大手で唯一 ja-JP を公式に扱い、coaching は言語ごとに設定する。
  ソフトバンクの WithData や NTT データの対話型の可視化 AI など、SIer と通信
  会社の製品は、PoC と伴走を売っている。

国内では、似た仕組みを自分たちで作った例が二つ見つかった。どちらも、検証の
段階や知識の蓄積を手作業で管理している。

- ニーリーは、Markdown と Git の用語集を Claude Code に読ませている。指標は
  Tier 1(重要 KPI に使える)、Tier 2(レビュー済み)、Tier 3(作っただけ)に
  分けている([2026-07-29 の登壇](https://speakerdeck.com/nealle/data-democratization-with-claude-code))。
- タイミーでは、約 4,400 行の Markdown を持つ Claude Code の skill が、分析系
  skill の利用の 95% を占めた(2026-08 の登壇、二次情報で読んだ)。

ochakai を使うと、段階を上げた記録が自動で残る。こうした用語集から移る方法は、
ROADMAP の Next にある。

日本で選ぶ人が重く見るのは、正確さ(生成 AI の懸念の一位)、情報漏えい、保存と
推論それぞれの所在地、伴走、日本語の解説の多さ、予測できる価格である。このうち
ochakai が満たすのは次の点である。

- 自分の Google Cloud プロジェクトの中で完結する
- 長期の secret が無い
- ソースが読める
- 変数一つで、処理の場所を東京にできる。**既定では東京に留まらない**(G5)

伴走と、日本語の導入事例は無い。

### FDE 型オントロジー

[Palantir Foundry の Ontology](https://www.palantir.com/docs/foundry/ontology/overview)
は、組織の意味を一箇所にまとめ、オブジェクトとリンクで結び、意思決定をその上で
行うものである。目指すことは、このページの比較対象の中で ochakai に最も近い。
ただし、導入には二つのものが要る。プラットフォームへの接続(semantic な
オブジェクトとリンクに加え、Action と write-back という kinetic の部分)と、
意味を書き起こす常駐エンジニア(FDE)である。

ochakai は、2026 年にはこの二つが要らなくなったと考えている。

- **Action の実行。** Action を動かし、ライブデータに接続し、write-back する
  のは、ツールを使えるエージェントに任せる。Foundry でも、Ontology にあるのは
  action type のスキーマで、実行するのはその上のアプリケーションである。
  ochakai が保存するのも定義の側である。使ってよいと認めた計算とその契約
  (`Attested Computation` の `runtime` / `executor` / `attester`)と手順
  (`Skill`)を、ほかの concept と同じように検証し、検索できる。実行した側は、
  結果を `report_outcome` で書き戻す([architecture](architecture.md))。
- **意味の書き起こし。** 書く作業は FDE の代わりにエージェントが行い、人は
  判断の要る部分を検証する([surface.md](surface.md) の G1、
  [ループ](loop.md))。

この意味で、ochakai は最小のオントロジーと言える。オブジェクトとリンクは
concept とリンクに、ガバナンスは検証の記録と provenance に当たる。OKF の
バンドルで丸ごと持ち出せるので、オントロジーがプラットフォームに縛られない。

次のどれか一つでも要るなら、FDE 型を選ぶ理由がある。

- Action の実行基盤
- 業務システムへの write-back
- 誰が実行してよいかの Role や、concept 単位の権限(0065 §1)
- Google Cloud の外での、意味検索も含めた運用
  ([0003](spec/identity.md#google-cloud-の外)。OIDC を使えば外でも動くが、検索は字句検索
  だけになる)

### OSS の「Palantir 代替」

代表は [semantica](https://github.com/semantica-agi/semantica)(自称 "The Open
Source Palantir for AI Agents")である。OSS でセルフホストでき、FDE の代わりに、
取り込みと自動抽出のパイプラインが意味を書き起こす。数十のソースを取り込み、
プロセス内の ML(NER、関係抽出)でグラフを作り、後から衝突検出や SHACL で
整える。

semantica は集めることを、ochakai は検証することを中心にしている。

- **抽出。** どちらも中核に LLM は要らないが、理由が違う。semantica は抽出まで
  自分の ML で行う。ochakai に抽出の実装は無く、資料を読んで書き起こすのは外の
  エージェントである。ochakai は draft を受け取り、人の検証を待つ。
- **記録。** semantica の Decision Intelligence が残すのは、エージェントの決定の
  因果である。人の verify / reject と trust tier に当たる段階は、
  [グラフ DB 型](#グラフ-db-ネイティブのオントロジー基盤)と同じく、導入が進んだ
  先にある。
- **構成。** semantica は複数種類のストレージを使い、資格情報を環境変数に置く。
  ochakai のデータベースは PostgreSQL だけで、secret を置かず(P5)、OKF だけで
  往復する(P3)。

MCP のコンテキスト消費は、ツールの数では比べられない。ochakai はツールの説明に
書き方の案内も入れているので、ツールは少ないが、バイト数は多い
([0145](spec/faces.md))。
トークン数は測っていない。

| | ツール | `tools/list` のバイト数 | 測った日 |
|---|---|---|---|
| ochakai | 6 | 10,485(instructions の 1,037 を含む) | 2026-09-04 |
| semantica | 17 | 7,771 | 2026-08-23 |

ochakai の値は、重複した説明を削る前は 12,290 だった。上限は
[surface.md](surface.md) の `MCP-BYTES` で決めている。

散らばった生データから、整ったグラフを機械で作りたいなら semantica を使う。
人が確かめた少数のナレッジをエージェントに配りたいなら ochakai を使う。

### ローカルファーストのデータワークスペース

例は [helix-foundry](https://github.com/HelixDB/helix-foundry)(2026-10 公開、
Apache 2.0)である。一人が自分のコンピュータの上で、会社のデータを一つの
オントロジーにつないで質問する。アカウントもサーバーも要らず、使い始めるまで
の時間は、いまの ochakai よりはるかに短い。流れは次のとおり。

1. README のプロンプトを Claude Code などに貼る。エージェントが手順書
   (`AGENTS.md`)を読み、Docker の構成を起動して、ヘルスチェックが通るまで
   確かめる。
2. 起動したページで、AI、データ、オントロジーの順に設定する。
3. オントロジーが提案される。ソースをまたいで、同じ顧客や記録を鍵で突き合わせた
   もので、提案は決定的である(モデルが書き直すのは説明と名前だけ)。
4. 人が名前を変えたり除いたりして、一度だけ確かめる。ホームに主要な指標が並ぶ。

答えには、実行した SQL とスナップショットの引用が付く。モデルが出した定義は、
スキーマの検査とデータでの実行を通ってからレビューに回る。

ochakai は、この手軽さのもとになっている次のことをしていない。

- **コネクタ。** helix-foundry は、PostgreSQL、MySQL、Stripe、WorkOS、PostHog、
  REST、S3 のコネクタで変更も取り込む(M4 の反対)。
- **SQL の実行。** 生成した SQL を自分の DuckDB で実行する(M2 の反対)。
- **長期の secret。** コネクタとモデルの資格情報を暗号化して保存し、鍵は `.env`
  に置く。運用者が保管する長期の secret で、P5 に反する。
- **一人用の設計。** アカウントもサインインも無いので、誰が確かめたかを
  区別できない。helix-foundry 自身も、検査に通ることは業務上の意味を証明しないと
  書いている。ochakai は、その意味を誰が確かめたかを記録する(P1)。

一人で、散らばった SaaS のデータを今日つないで見たいなら helix-foundry を使う。
チームで同じ定義を使い、誰が確かめたかを後から調べる必要があるなら ochakai を
使う。

初日の手間が多いことは ochakai の課題で、ROADMAP の *Next* にある見直し
(エージェントが実行できるデプロイの手順書など)で減らしていく。ただし、一度の
操作で全体を確かめる機能は作らない。中身を見ずに検証済みにできると、検証の
記録の意味が薄れるからである
([0159](decisions/0159-a-ruling-is-made-one-concept-at-a-time.md))。

### グラフ DB ネイティブのオントロジー基盤

オントロジーの運用には専用のグラフエンジンが要る、という考え方の製品である
([NebulaGraph の二部作](https://nebula-graph.io/posts/ontology-and-graph-databases-enterprise-ai-from-theory-to-production-reality)が典型)。
型ごとの必須プロパティを書き込み時に強制し、型の間に許すリレーションを制約し
(Customer は Order を place できるが Supplier はできない)、数十億ノードを多段に
たどる。散らばった数十の業務システムを一つの意味の層でつなぐなら、これが合う。

ochakai とは、想定する規模が違う。ochakai が扱うのは、人が確かめた数千の
concept で、専用のエンジンは要らない。

- **多段のたどり。** どの concept も、本文のリンクから導いた `linked_from` と
  一緒に返るので、エージェントは search → get でたどれる(0145 §4)。
- **型付きリレーション。** 無い。前は `rel` があったが、機械が使わなかったので
  やめ、関係の種類は本文に書く
  ([0136](spec/okf.md))。
- **スキーマの強制。** しない。型は開いた語彙で
  ([0038](spec/vocabulary.md#型は自由な文字列で推奨は-9-つ))、品質は人の検証で保つ
  (G4)。
- **検証のループ。** あちらの成熟モデルでは、AI の洞察を人が検証して
  オントロジーに戻すのは四段階の最後で、12〜18 ヶ月の投資の先にある。ochakai
  では初日から使う([ループ](loop.md))。「LLM は推測せず、決定論的な意味の層に
  問う」という考え方は、ochakai が検索と読み取りに LLM を使わない理由と同じで
  ある(0142 §3)。

数十億の実体に機械的な多段推論をかけるなら、グラフ DB を選ぶ。足りないのが、
誰かが確かめたナレッジとそのループなら、グラフ DB を既に使っていても ochakai を
足す意味がある。

<a id="a-markdown-vault-with-an-mcp-server"></a>

### OKF ネイティブのローカルツール群と、MCP サーバー付きの markdown vault

最も安く、2026 年には既に使っていることがいちばん多い代替である。YAML
frontmatter とリンクのある markdown ノートの vault に、MCP サーバーを付けて
Claude Code から読む。10 分ほどで使え、インフラは要らない。一人で、自分の
コンピュータだけで使うノートなら、こちらを選ぶ。

**同じ点は、ファイルの形である。** `ochakai export` のバンドルも、YAML
frontmatter のある markdown ファイルのディレクトリで、関係は普通の本文リンクで
表す([0136](spec/okf.md))。だから、
どのツールでも開ける。良いエディタとグラフビューでナレッジを眺めたいなら、
書き出して vault で開けばよい。書き出したバンドルは、第三者の検証器も通る。
2026-09-03 に、53 concept のバンドルと当時の `examples/demo` の 18 文書を、
okfcli v0.5.0 の `validate` と okf-skills の §11 conformance checker に通した。
どちらもエラーは 0 で、警告は、バンドルの外のファイルを指すリンクと、期限を
過ぎた `stale_after` だけだった。

2026 年の夏には、OKF を扱う道具が増えた。Google が OKF v0.2 を公開したのは
2026-07-24 で、GitHub の topic `open-knowledge-format` のリポジトリは
2026-09-05 に 136、一週間後に 142 だった。括弧の中の数は GitHub のスター数で
ある。

- **ローカルで使うもの。** okf-skills(359)は Claude Code プラグイン、
  conformance checker、read-only MCP を備える。okfcli は validate / lint /
  search の Go バイナリ、serradura/okf(153)は 14 ツールの MCP、pi-llm-wiki
  (555)は Obsidian 互換の wiki である。topic の首位は、09-05 に
  できた [okf-agent-memory](https://github.com/okf-memory/okf-agent-memory)
  (590)で、git で管理するコーディングエージェントのメモリである。人の承認は
  無い(2026-09-12)。
- **サーバーやクラウドで使うもの。** remnic(193)は HTTP + MCP のサーバーを
  配る。aws-samples/sample-okf-llm-wiki は、S3 / Athena / Bedrock の上で OKF
  バンドルを MCP に出す。
- **人が承認するもの。**
  - kaut には、書き込み前の検査、draft キュー、freshness の判定がある。
  - okf-hub では、提案だけを受け付け、管理者役がレビューして統合する。kaut も
    okf-hub も git を正本にする。
  - KL4A は「nothing is marked `verified` until a human approves it」と書く。
    approve / reject / edit を、reviewer、rationale、前後の diff と一緒に
    イベントとしてバンドルに記録する。却下したものは `include_rejected` で
    引ける。
  - remnic は「Agents propose; a human approves」を掲げる。エージェントの失敗
    から古い記憶を見つけ、置き換えに人の承認を求め、古いほうを superseded と
    して残す。

認めなかった理由と検証の記録を残すことは、もう ochakai だけの特徴ではない。

**ochakai との違いは次のとおり。**

- **検証の根拠。** vault の `verified` は、誰かが書いた一行である。kaut だけは
  v0.8.1(2026-08-27)から、`okf export` の `verified.by` を自分の git identity
  に解決する。それでも、呼び出し元を認証して記録したものとは違う。ochakai の
  検証は、認証された呼び出し元についてインスタンスが記録したもので、文書からは
  読み込まない([共通の違い](#比較))。この記録から信頼の段を決め、検証を
  損なう上書きを拒否し、最後の確認から時間がたった concept をフィードに出す。
- **ループ(G4)。** 認めなかった理由の記録は KL4A が、失敗から訂正に戻す流れは remnic が
  備えている。違いとして残るのは計測である。ochakai では、利用回数、検証の
  古さ、concept を使って間違いだったという結果報告、答えの無かった質問が
  分かる([ループ](loop.md)、[0141](spec/loop.md))。
  検証の効果を数で記録する道具は、ほかに見つかっていない。
- **書く人と読む人。** vault は人が人のために書き、エージェントは主に読む。
  最近はエージェントも書くが、監査も計測もされない。ochakai では、
  エージェントが広く下書きし、人が判断の要る部分を検証する。
- **複数の書き手。** vault はフォルダなので、共有はファイルの同期になり、
  衝突が起きる。ochakai はサーバーで、ETag / `If-Match` の楽観ロック
  ([0030](spec/concurrency.md#前提条件楽観ロック))がある。人が裁定したものを、
  エージェントは上書きできない
  ([FAQ](faq.md#can-an-agent-overwrite-or-delete-knowledge-a-human-verified))。
- **identity と secret(P5)。** vault の MCP サーバーは、たいていローカルの
  REST API プラグインにつなぎ、API キーをクライアントの設定に書く。ochakai は
  こうしたトークンを使わない(0065 §1、[0003](spec/identity.md#google-cloud-の外))。vault
  では、誰が書いたかも、誰の PC だったかまでしか分からない。
- **使える場所(G2、G3)。** vault も、その MCP サーバーも、一台のコンピュータの
  上にある。ホストされたエージェントや CI ジョブからは使えず、自分の Web
  サービスに埋め込める REST API も無い。
- **検索。** ochakai は、埋め込みを既定で使う hybrid search
  ([0147](spec/search.md#どこでどのモデルで埋め込むか))、
  パスで絞る検索、画像や PDF の中身の検索を、エージェントの質問に合わせて
  作っている。
- **型。** vault は型を区別しない。ノートならそれでよいが、あるファイルが
  検証済みの golden query で、別のファイルが議事録だということが、
  エージェントには分からない。

両方を使うこともできる。人が考えて書く場所を vault に、チームの検証済み
ナレッジをエージェントに配る場所を ochakai にする。保存形が同じ markdown
なので、export → Git → レビュー → import の途中で vault を通せる
([Git をレビュー経路にする](guides/git-review.md))。

OKF の規格のまわりでは、ochakai と違う答えを採る動きがある。

- **フォーク。** [aix-format](https://github.com/DavidROliverBA/aix-format) は
  「Every AIX bundle is also a valid OKF bundle」と書き、四つを足している。
  move や rename の後も変わらない恒久的な `id`、型付きのリレーション
  (`depends-on`・`supersedes`・`contradicts` と逆向き)、`confidence`、
  namespace による federation で、`manifest.aix.yaml` も置く。前の二つは
  ochakai が断ったものである。ochakai ではパスを id にし
  ([0075](spec/okf.md#バンドルとオブジェクト))、`rel` は機械が
  使わなかったのでやめた(0136 §2)。この二つを見直すときは、aix-format を
  参考にする。
- **規格への提案**(2026-09-12、どれも open で、返信はほぼ無い)。

  | 提案 | 内容 | ochakai の答え |
  |---|---|---|
  | [#13](https://github.com/GoogleCloudPlatform/open-knowledge-format/issues/13) | `verified` の反対(見て、成り立たないと判断した)を記録する `refuted` | 理由を付けて削除し、理由は `log.md` とリビジョンに残る。再提案は止めない([0135](spec/loop.md#裁定と-trust)) |
  | [#15](https://github.com/GoogleCloudPlatform/open-knowledge-format/issues/15) | ほかのバンドルから取り込んだ concept を、元の `verified` を自分のものにせずに再発行する `imported` | 持ち込まれた `verified` は `x-ochakai-received` に分け、検証の記録にはこのインスタンスで観測したものだけを残す([0009](spec/okf.md#provenance-はインスタンスのものである)) |
  | #16、#22 | 型付きの関係。#22 はその上に、`supersedes` と `contested_by` を query のときにどう扱うかを足す | 関係の種類は本文に書く(0136 §2) |

  規格が違う答えを採れば、P3 で使う綴りが変わるので、これらの提案は追って
  いる。規格の側で発言はしていない
  ([調査記録](https://github.com/na0fu3y/ochakai/issues/849))。

ほかの道具との往復を、2026-09-05 に三つ測った。

**aix-format との往復。** 失われたものは無かった。aix-format の `examples/` を
`ochakai import` で入れ、`ochakai export` で書き出した。6 文書のうち `index.md` と
`log.md` は予約名なので取り込まれず(SPEC §3.1)、残る 4 concept はすべて入り、
10 ファイルで出た。4 文書とも、provenance 以外は frontmatter も本文もバイト
単位で同じだった。変わったのは、文書にあった `generated` / `verified` が
`x-ochakai-received` に移り、このインスタンスの `generated` と
`x-ochakai-created-by` が付いたことだけである(0009 §3.2)。

- AIX が足した四つは、原文のまま出てきた。恒久的な `id: payment-service-v2`、
  4 本の `links[].rel`(`supersedes`・`depends-on` ×2・`authored-by`、`note` も
  含む)、`provenance.confidence`、federation で修飾した
  `to: data-eng/orders-events` である。YAML のコメント行(`# AIX additions`)も
  残った。ochakai が意味を扱わないキーも、OKF §4.1 の producer キーとして
  保存される(0043 §3.6)。
- `linked from` の 3 件は、どれも本文の markdown リンクから導かれた。
  「supersedes」という関係は本文に書かれていた。
- `fm.id` での絞り込みは 400 になる(「a producer's own key is stored and handed
  back exactly as written, not asked for」)。id の綴りは SPEC §2 が定めていて、
  恒久 id を足すと二つ目の綴りになる
  ([0139](spec/okf.md#日時の書き方))。
- `sources[0]` は `resource` の代わりに `uri` を書いているので(SPEC §5.1 に
  合わない)、文書には残るが索引に入らず、`?source=` で引けない。
- `manifest.aix.yaml` は markdown ではないので、測ったときは
  `OCHAKAI_GCS_BUCKET` の無いデプロイで保存できなかった。いまはバケットが
  無くても PostgreSQL に保存される
  ([0156](decisions/0156-files-live-in-postgres-without-a-bucket.md))。
- AIX の例は `stale_after: 2026-11-20` と日付だけを書いている。2026-08-21
  以降の SPEC §5 には合わないが、ochakai は日付も受け付けるので(0139 §3.1)、
  そのまま読めて、そのまま戻った。

この結果から `rel` を足すことはしていない。見直すのは、関係の種類で分岐する
コードが一つでも出たときである(0136 §2)。

<a id="kcmd-push"></a>

**`kcmd push` で Knowledge Catalog に入れる。** 日付の書き方を直せば、すべて
入った。使ったのは demo.ochak.ai のバンドルで、18 concept と、`export` が作る
22 の `index.md` / `log.md` の、合わせて 40 文書である。`toolbox/mdcode/demo/okf`
の `setup.ts` / `push.ts` / `pull.ts` で ochakai-example の us-central1 に入れ、
書き出し、最後に entry group と型を消した。

エントリ名はファイルパスで
(`.../entryGroups/ochakai_probe/entries/metrics/revenue`)、ochakai の id と
同じである(0075 §2)。`title` / `description` / `tags` は Documents Layout の
上段に、OKF の 11 キーは `okf` aspect に、`type` は `okf_type` に、`resource` は
エントリの resource に入る。それ以外のキーは `extra` に `[path, value]` の対で
保存され、`pull.ts` が元の形に戻す。40 文書とも、往復で値も本文も変わらな
かった。frontmatter の無い 22 文書はバイト単位で同じだったので、`log.md` に
ある削除の理由も文章として渡る。残る 18 は、YAML の引用符、キーの順、行の
折り方だけが違った。

問題は二つあった。

1. **`YYYY-MM-DD` の日付があると push が失敗する。** aspect の `stale_after`・
   `sources[].last_modified`・`usage_window` は `datetime` 型で、
   `Text '2026-07-24' could not be parsed at index 10` の 400 になる。40 文書の
   うち 3 文書の 5 値が当たり、RFC 3339 に直すと 40 文書とも入った。push は
   トランザクションではないので、失敗したときは 24 エントリができたところで
   止まっていた。
2. **カタログの `verified` 欄は、40 件とも空だった。** demo には検証済みの
   concept が無いので、トップレベルの `verified:` も無い(demo は
   [サンドボックス](spec/deployment.md)で、誰も名前の
   ある人として検証できない。[0066](spec/deployment.md#姿勢-ochakai_mode))。
   文書が持ち込んだ検証の申告は `x-ochakai-received` の中にあり、`extra` の
   JSON 文字列になる。検証済みの concept があるベースなら、export の
   `verified` に検証の記録が入り、カタログの `verified` 欄に写る。ただし
   カタログは `verified` の中身を写すだけなので、認証された人の検証と、誰かが
   書いた一行を区別できない。

一つ目の問題は、OKF v0.2 の規則が公開後に変わったために起きる。

- 2026-07-24 に公開された v0.2 の §5.5 は、`stale_after` を「An absolute date
  (`YYYY-MM-DD`)」と定義し、比較を `today >= stale_after` と書いていた。
  `sources[].last_modified` と `usage_window` も日付だった。
- 2026-08-21 に、`knowledge-catalog` の #323 と `open-knowledge-format` の #6 が
  同じ変更を入れ、三つのキーは「offset 付きの ISO 8601 datetime」になった。
  二つのリポジトリの SPEC はバイト単位で同じで、見出しは「Version 0.2」の
  ままだった。
- SPEC §12 は、minor を「後方互換な追加」、major を「破壊的変更」と定めて
  いる。この変更で、それまで正しかった値が正しくなくなったが、版番号は
  変わらなかった。

ochakai は、どちらの v0.2 で書かれたバンドルも読めるように、両方の綴りを
受け付ける([0133](spec/okf.md#日時の書き方))。書き出すときは
綴りを選ばず、書かれたテキストがあればそのまま返す。時刻として保存している
`stale_after` の列だけは RFC 3339 で書く(0139)。以前は UTC の真夜中を日付に
縮めて書いていたが、OKF の参照エージェントは、日付だけの `stale_after` を
期限切れと判定しない。`is_stale()` が、`"T"` を含まない値に常に `False` を返す
からである(2026-09-05 に main で実測)。

| `stale_after` | 参照エージェントの `is_stale` |
|---|---|
| `2026-01-01`(既に過去) | False |
| `2026-01-01T00:00:00Z`(同じ瞬間) | True |

当時の `examples/demo/queries/sales/revenue-by-traffic-source.md` も
`stale_after` が `2026-08-01` で、ochakai では期限切れになるのに、参照
エージェントでは期限切れにならなかった。いまは、ochakai 自身のバンドルの日付を
RFC 3339 に直してある。ほかの人が書いた文書は書き換えない(0139 §3.4)。その
ため、日付で書かれた文書を取り込んだベースを export して push すると、同じ
400 になる。先に `POST /api/v1/frontmatter` で直す。

Knowledge Catalog に渡すために、ochakai に足すものは無かった。ただし、次の
三つは渡らない。

- `.md` でないファイル(カタログの側の README にもそうある。
  [0131](spec/webui.md#使えない機能は画面に出さない))。
- 本文のリンク。markdown のまま渡り、カタログのエッジにはならない。
  `linked_from`([0145](spec/faces.md))に
  当たるものは無い。
- 検索に使う `synonyms`
  ([0105](spec/search.md))。`extra` の
  JSON に入るので、カタログでは検索できない。

<a id="llm-wiki"></a>

**LLM Wiki との往復。** 入れるのは問題なく、書き出すと本文のリンクが壊れた。
LLM Wiki は、Karpathy が 2026-04 に gist に書いたパターンである。「Obsidian が
IDE、LLM がプログラマ、wiki がコードベース」と説明され、生の資料を LLM が wiki
に*コンパイル*し、lint が矛盾、古い主張、孤立ページを見つける。vault の中で最も
速く増えた形で、pi-llm-wiki と aws-samples/sample-okf-llm-wiki もその実装で
ある。

LLM Wiki では LLM が wiki を維持し、ochakai では LLM は提案するだけで、人が
検証する。lint が矛盾と古さを見つける点は ochakai の期限切れフィードに近く、
資料から wiki を作る作業は、ochakai ではエージェントに任せている。

試したのは代表的な実装の
[llm-wiki-compiler](https://github.com/atomicstrata/llm-wiki-compiler)(2.0k、
MIT。OKF の読み書き、レビューキュー、MCP サーバーがある)の v1.1.0 である。
当時の `examples/demo` の 18 文書と `kb/bundle` の 9 文書を `import --okf` で
入れ、`lint` を通し、`export --target okf` で書き出した。

- **入れるとき。** LLM は使わず、18/18 と 9/9 が skipped 0 で入った。既定では
  すぐに公開されず、`.llmwiki/candidates/` に `imported-okf` の理由で入る。
  `review show` は本文を「UNTRUSTED(prompt injection の可能性)、provenance は
  unverified」と表示し、`review approve` で公開する(LLM は使わない)。
  ochakai の import も検証にはならないが、こちらは書き込んだうえで unverified に
  する。
- **却下。** 理由は残らない。`review reject` は候補の JSON を `archive/` に
  移すだけで、reviewer も理由も時刻も書かない。
- **`verified`。** Knowledge Catalog と同じく、文字列として渡る。OKF の
  `verified` / `generated` / `sources` / `status` / `synonyms` は公開ページの
  `x-okf.originalFrontmatter` に入り、ページは `provenanceState: imported` に
  なる。
- **`lint`。** LLM は要らず(要るのは `compile`)、エラーは 0 だった。18 文書の
  うち 13 に「引用の無い推論段落」の警告が出た。LLM Wiki の信頼の単位は生の
  資料の行範囲への引用で、OKF §5.1 の `sources` と `[^id]` 脚注は引用として
  読まれない。
- **書き出すとき。** 18 文書のうち 13 で、本文リンクが `[text](/path)](/path)`
  に二重化した(元の 104 リンクのうち 35 か所)。`references/` は LLM Wiki の
  予約名なので、`references/thelook-dataset.md` は `concepts/` に移され、それを
  指す 8 リンクは元のパスのまま切れた(ochakai では、リンクを直しきれない move は
  実行されない。[0129](spec/addressing.md#範囲を持つ呼び出し元))。
  `timestamp:` は import した時刻(2026-09-05)になり、`index.md` は
  `okf_version: "0.1"` になる。
- **ochakai に戻すとき。** 18/18 を読めた。二重化したリンクは本文にそのまま
  残る。`verified`、`generated`、`timestamp` は `x-ochakai-received` に分かれ
  (0009 §3.2)、`x-llmwiki` は producer のキーとして残る。

LLM Wiki でコンパイルした結果は、OKF で ochakai に入れられる。本文のリンクは
確かめて直す必要がある。

## ochakai が劣るところ

- **エージェントとしての完成度。** いまは
  [データエージェント製品](#データエージェント製品)に機能で劣る。いまできる
  のは、一度の同意の後に、エージェントが自分のクエリを実行し、失敗を読んで
  直し、結果を表と、形が合えばグラフで見せるところまでである(ROADMAP の
  一段目、0145 §1・§5.4)。グラフの種類は結果の形だけで決まり、質問に合わせて
  選べない。実行できるのは BigQuery だけで(0142 §4)、Slack、モバイル、
  スケジュールには対応していない。ダッシュボード(保存、ピン留め、定期実行、
  共有ができるボード)は、今後も作らない。
- **初日。** Genie Ontology は、チームに hand-curate を求めない。Cortex Sense
  は、立ち上げが一日だったと書く。helix-foundry は導入をコーディング
  エージェントに任せ、提案したオントロジーを人が一度確かめれば指標が並ぶ。
  ochakai のエージェントは空のベースから始まり、検証したナレッジが無ければ、
  「人が確かめた」と言える答えも無い。スキーマからテーブルごとの draft を作り、
  エージェントが説明を提案するところまではできる(ROADMAP の三段目、0.29.1)。
  デプロイの手順もコーディングエージェントに任せられるが
  ([deploy/terraform](../deploy/terraform/README.md) の「使い方」)、課金と
  接続できる相手は人が決め、検証は一件ずつ人がする。ROADMAP は、G1(No FDE)を
  達成できるかはここで決まるとしている。
- **人の検証の量が上限になる。** 自動で集める製品は、人が追いつかない量でも
  文脈を増やせる。ochakai で検証済みのナレッジが増える速さは、検証する人の
  時間で決まる。draft の流入が人の手を超えたことは、エージェントを入れると
  決めた理由の一つだった(0142 §1)。Snowflake の
  [社内評価](#公開されている実測)では、自動で集めた文脈が人の手を上回ったセットも
  ある。
- **書く体験。** 書く場所としても眺める場所としても、Obsidian とその
  エコシステムのほうがはるかに優れている。ochakai の Web UI は、キュレーションと
  エージェントへの質問のためのもので、執筆環境でも BI ツールでもない
  (0145 §1)。
- **Google Cloud には純正の Knowledge Catalog がある。** 同じ IAM で動き、
  用意するものが無く、収集は自動で、MCP もある。ochakai にはプロジェクトと
  Postgres、月 $10 ほどの費用、セットアップが要る。人の検証、削除の理由、OKF の
  書き出しのどれも要らないなら、ochakai を選ぶ理由は無い。
- **AWS には Data Wiki がある。**
  [Data Wiki](https://github.com/aws-samples/sample-okf-llm-wiki)
  (aws-samples)では、Bedrock が Glue と Redshift から OKF バンドルを作り、S3 に
  置いて、Cognito の認証で MCP に配る(2026-09-12)。人の承認手順は無く、正本を
  書くのは LLM である。ochakai を選ぶ理由になるのは、上と同じ三つだけである。
- **インフラ。** vault は無料で始められる。ochakai の推奨の構成には Google
  Cloud プロジェクトと Postgres が要り、月 $10 ほどかかる。セットアップも
  5 分では終わらない。
- **Google Cloud の外では手間が増える。** Google Cloud では、Cloud Run IAM と
  Cloud SQL IAM のおかげで、設定しなくても secret が要らない(P5、0003)。外でも
  OIDC 発行者を指定すれば、ochakai が公開鍵で検証するので、認証のための secret
  は増えない([0086](spec/identity.md#自分で検証するoidc))。ただし
  データベースの資格情報は運用者が管理し、埋め込みは Vertex AI だけなので、検索は
  lexical のみになる。
  - lexical のみの精度は CI で測っている。無関係な二つのドメインにまたがる
    48 concept のベースに 109 問を質問し、recall@10 は 1.00、MRR は 0.85 である
    ([CONTRIBUTING](../CONTRIBUTING.md) の *The search eval harness*)。日本語は、
    lexical の側で二文字ずつに区切って引く(0147 §1)。
  - concept が増えれば精度は下がるので、数千の concept での精度をこの数字から
    予測することはできない。埋め込みでどれだけ良くなるかも、この測定では
    分からない(比べる側の encoder は、lexical と語彙を共有する代役である)。
- **認可は既定で無く、あってもディレクトリ単位である。** 何も設定しなければ、
  デプロイにアクセスできる人は全員がすべてを読み書きできる(0065 §1)。
  ディレクトリごとに誰が読み、書き、検証できるかを決められるが
  ([0109](spec/identity.md#認可-ディレクトリの閲覧者と編集者))、concept ごとの
  権限と役割(role)は無い。読める concept の本文に、隠した concept の id が
  書いてあれば、その id は見える(0109 §4.1)。境界が要るなら、まずデプロイを
  分ける。ディレクトリの認可は、チームどうしが語彙を共有していて、分けられない
  ときに使う([FAQ](faq.md#who-can-read-and-write))。
- **規模。** 人がすべてを確かめる大きさ、つまり数千の concept を想定している。
  数百万には向かない。
- **エコシステム。** 保守しているのは一人で、バイナリは一つである。プラグインも
  マーケットプレイスも無い。
- **日本での買いやすさ。** 国産のカタログと SIer の製品には、伴走、契約、導入
  支援がある。BigQuery の会話型分析は東京で処理でき、用意するものが無い。
  ochakai には伴走も日本語の導入事例も無く、導入は自分で行う
  ([日本で比べられるもの](#日本で比べられるもの))。

## 選ぶ

| こういうとき | 選ぶもの |
|---|---|
| Google Cloud で BigQuery を使っていて、足りないのが技術メタデータ、lineage、自動生成の説明と example query | Knowledge Catalog。純正で、用意するものが無い |
| MCP サーバー付きのカタログを既に運用していて、エージェントが答えられないのがリネージとオーナーシップの質問 | いまのカタログで足りる |
| ウェアハウスが一つで、足りないのがメトリクス定義 | そのウェアハウスの semantic layer |
| 足りないのが、エージェントが利用者の好みや進行中の文脈を覚えていること | メモリ層 |
| 一人、一台で、自分で書くノート | OKF ネイティブのローカルツールか vault と、その MCP サーバー |
| 一人、一台で、散らばった SaaS とデータベースを今日つないで質問したい | helix-foundry のようなローカルファーストのデータワークスペース |
| データが一つのプラットフォームに収まっていて、Slack、モバイル、スケジュールで使えるエージェントが明日から要り、どの読み方を採るかを機械の順位に任せてよい | そのプラットフォームのエージェント(Genie、Cortex Agents、Conversational Analytics)。いまの ochakai より完成している |
| BigQuery だけを使う日本のチームで、検証済みクエリを東京で処理して明日から使いたく、誰が確かめたかの記録も書き出しも要らない | BigQuery の会話型分析 |
| オントロジーは欲しいが、プラットフォームと FDE は買いたくなく、Action と write-back の実行はエージェントに任せられる | ochakai |
| エージェントと人が複数いて、足りないのが誰かが確かめたナレッジ(使ってよいクエリ、数字の意味、既に試して採用しなかったもの) | ochakai |

ochakai を選ぶ場合、推奨の構成は Google Cloud で動かす。自分のエージェントが
あれば、そのエージェントから ochakai を使う。無ければ、ochakai のエージェントを
有効にする。どちらも同じナレッジを読む。Markdown の用語集を Claude Code に
読ませていて、検証の段階を手で付け始めたチームは、最後の行に当たる。

## どうなったら検討し直すか

評価している人の多くにとって、答えは「まだ要らない」である。次のどれかが
起きたら、検討し直すとよい。二つ目以外の四つは、2026-08 に 41 組織のデータ
エージェント利用を調べたときに、くり返し現れたものである
([調査記録](https://github.com/na0fu3y/ochakai/issues/703))。二つ目は、
プラットフォームが文脈を自動で集めるようになった後に足した。

- **一つのベンダーのチャットだけでは済まなくなったとき。** 別のアシスタント、
  CI、自分のサービスなど、二つ目のクライアントが同じ検証済みクエリを使うなら、
  ベンダーのエージェントの中には原本を置けない。
- **エージェントの答えについて「どの定義を採ったのか」と聞かれ、「順位が
  高かったから」では足りなくなったとき。** 自動で集めた文脈で分かるのは、
  選んだときの重みまでである。人が確かめたかどうかは、検証の記録が要る。
- **ナレッジの書き手が二人を超えたとき。** 検証の記録、書いた人の identity、
  削除の理由、並行する書き込みの制御は、一人なら要らないが、二人目からは毎日
  要る。
- **監査で「この数字の根拠クエリを誰がいつ確かめたか」と聞かれたとき。**
  ベンダーの verified フラグだけでは答えられない。
- **キュレーションした資産の置き場が不安になったとき。** 定義の層の標準
  ([Ossie](https://github.com/apache/ossie))には provenance が含まれない。
  ochakai のナレッジは、丸ごと書き出して丸ごと戻せる(P2・P3)。

どれも起きていないなら、いま選んだものを使い続けるのがよい。

## 元になった調査

このページは、比べる製品が変われば書き換える。元になった日付入りの調査は、
次の場所にある。

- 2026-07-16 のノート(カタログのコンテキスト層化と、ウェアハウス native の
  semantic layer)と 2026-07-17 のノート(メモリ層):
  [0001](spec/architecture.md#データエージェント)。0001 は後の記録に置き換えられたので、
  全文は、そのページに書いてあるコミットで読める。
- 41 組織の事例調査(2026-08-19):
  [#703](https://github.com/na0fu3y/ochakai/issues/703)
- 2026-09-12 の更新の元になった、三週間分の差分:
  [#849](https://github.com/na0fu3y/ochakai/issues/849)
- 日本の比較対象を初めて調べ、ROADMAP のマイルストーンの元になった 2026-11-13
  の差分: [#997](https://github.com/na0fu3y/ochakai/issues/997)
