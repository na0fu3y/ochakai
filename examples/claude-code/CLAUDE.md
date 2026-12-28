# ochakai — データ作業のためのチームのナレッジベース

<!--
この節をあなたのプロジェクトの CLAUDE.md にコピーする。CLI の接続先は、
マシンごとに一度設定すればよい。認証には、あなたの gcloud ログインか
サービスアカウントの ADC を使う。設定するトークンは無い:

    ochakai use https://ochakai-<hash>.run.app

環境変数 OCHAKAI_URL でも設定でき、こちらが優先される(CI で便利)。
`ochakai whoami` で、接続先のサーバー、使っている identity、接続できるか
どうかを確かめられる。

ナレッジベースがまだ空で、concept の形を先に見たいなら、ochakai の
リポジトリで `ochakai import examples/demo` を**捨ててよいサーバー**に
対して実行する。9 型のうち 8 型の見本が、37 concept 入っている。SQL は
実在の公開データセットで実行できるが、業務の判断とチームは作り物なので、
実際に使うナレッジベースには入れない
([examples/README.md](../README.md))。
-->

ochakai には、メトリクスの定義、attested computation(承認された SQL。
検証済みの golden query を含む)、メトリクスの読み方、用語、テーブル
カタログがある。分析 SQL を書く前にここを検索し、学んだことを書き戻す
こと。

- `ochakai search "<question or keyword>" [--type '<Type>'] [--trust human-reviewed]`:
  データについての質問は、まずこれで検索する。1 行に 1 件、uri、status、
  title が出る。読む価値のあるものは、下の get で全文を取得する。
  - 検証済みの concept は信用してよい。`--json` を付けると、各ヒットに
    `trust` と `verified_at` が付く。
  - `draft` の concept は、誰が書いたかで判断する。書いた人は検索結果には
    出ないので、get の stderr で確かめる。
- `ochakai get <id>`: concept の全文を markdown(YAML frontmatter + 本文)で
  取得する。
  - stderr の `linked from:` 行に、この concept へ本文からリンクしている
    concept が出る。メトリクスの読み方を書いた insight はここに出るので、
    数字を信用する前にそれも get すること。
  - 本文の `[revenue](/metrics/revenue.md)` のようなリンクは、関連する
    concept を指す。関係を作るには、本文にこのリンクを書く。
  - stderr にファイル(ダッシュボードのスクリーンショット、ER 図)が出たら、
    `ochakai get <id> --download <dir>` で取得する。本文が参照する画像が
    質問に関係するときは、保存したファイルを Read すること。
- `ochakai put <id>/<name> -f <file>`: ファイルをバンドルに置く。形式は
  問わない。指定したパスが、そのまま置き場所になる。
  - concept の本文から `![name](<id last segment>/<name>)` でリンクする
    こと。キャプションで検索でき、どの concept のファイルかも分かる。
  - ファイルを見て分かったことは、concept の本文にも `ochakai put` で書く
    こと。画像の中にしか無いことは検索できない。
- `ochakai report <id> worked|failed [--note "what went wrong"]`:
  ナレッジを使って作業したら、結果が実際に正しかったかを報告する。
  attested computation を実行したときも、メトリクス定義から自分で書いた SQL
  を実行したときも同じである。
  - 検証済みの concept に従って間違った数字が出たときは、必ず `failed` を
    報告すること。その concept は再検証の対象になり、次のエージェントが
    古い内容を気づかないまま使うのを防げる。
- `ochakai put <id> -f entry.md`: 学んだことを書き戻す。形式は `get` が
  出力する OKF markdown か JSON である(`ochakai put -h` を参照)。
  - id は concept のパス(`queries/sales/monthly-revenue`)で、引数で渡す。
    OKF 文書の中には書かない。
  - concept は `draft` から始まり、あなたの identity が書き手として自動的に
    記録される。
- `ochakai export <dir>`: ナレッジベース全体を markdown で書き出す。
  `ochakai import <dir>` はバンドルを読み込む(どの OKF バンドルでもよい)。

**答えには、どの concept を使ったかを書く。** ナレッジベースから取った定義、
数え方、SQL には、**concept の id と、人に確認されたものかどうか**を添える
こと。例: 「売上は税と送料を除く(`metrics/revenue`、2026-07-14 に
human-reviewed)」。確認の有無は、`ochakai get` が stderr に出す行
(`verified by … on …; created by …`)か、`ochakai search --json` の各ヒットの
`trust` と `verified_at` で分かる。

書いておけば、読んだ人は、人が検証した定義と、あなたの推測を見分けられる。
定義が古いと分かったときに、どの concept を直し、どの id に
`ochakai report <id> failed` を実行すればよいかも分かる。

**確認されていないものは、そう書く。** `draft` の concept を使ってもよいが、
「まだ draft」と必ず書くこと。読んだ人が、自分で確かめるかどうかを決められる。

**型は、concept に何を書くかで選ぶ。** 推奨の 9 型それぞれに書く内容は、
`ochakai put -h` に一行ずつ出る。`runbook` のような自分の型を使ってもよい
(任意のスラグが使える)。迷ったら、同じ型の concept を一つ読んで形をまねる
こと。`ochakai search "<話題>" --type '<Type>'` で見つけ、`ochakai get <id>` で
全文を取得する。

関連するナレッジをまとめるために、id は階層にしてよい
(`queries/sales/monthly-revenue`、`runbook/…`)。

自分が書いたクエリが正しく、役に立つと分かったら、
`type: Attested Computation` として保存すること。自分で足すキー(その SQL が
答える質問を書く `question` など)は、OKF の spec が定義するキーと**同じ階層**に
置き、入れ子にしない。後で人が `ochakai verify` で確かめる。
