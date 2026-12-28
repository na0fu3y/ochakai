# kb/ — ochakai 自身のナレッジベース

ochakai の開発と運用のナレッジを、OKF v0.3 バンドルとして置いてある。この
プロジェクト自身が ochakai を使うためのものである。使い方の手順も、
[examples/bigquery-catalog](../examples/bigquery-catalog) と同じように、
バンドルの中の concept に書いてある。

ローカルインスタンス([deploy/compose.yaml](../deploy/compose.yaml))を
起動して読み込む:

```sh
docker compose -f deploy/compose.yaml up -d
ochakai use http://localhost:8080
ochakai import kb/bundle
```

Claude Code のセッションでは、`.claude/hooks/session-start.sh` が代わりに行う。
Docker が動いていれば compose を起動する。import するのは、インスタンスが
**空で、かつバンドルに `verified:` キーが一つも無いとき**だけである。draft しか
無いバンドルなら、読み込んでも何も検証されない。バンドルに `verified:` キーが
入ったら、下に書いた理由で、import は人が行う。

`up -d` は手元にある image をそのまま使い、pull も再ビルドもしない。数週間前に
起動したインスタンスは、リポジトリのコードが新しくなっても、そのときのビルドの
ままである。フックは、動いている image のビルド時刻とコードの最終変更を比べ、
image のほうが古ければ知らせる。そのときはビルドし直す:

```sh
docker compose -f deploy/compose.yaml up -d --build
```

データベースは名前付き volume(`pgdata`)にあるので、concept も検証の記録も
消えない。

誰がどの identity で書くか、レビューの進め方、ここへの書き戻し方は、
[skills/run-the-dogfood-loop](bundle/skills/run-the-dogfood-loop.md) と
[policies/ai-human-identity](bundle/policies/ai-human-identity.md) に
ある。次の二つは、読み込む前に知っておく。

- **検証の記録は、バンドルではなくデータベースにある。** export して import
  しても、元の記録は引き継がれない。import は、文書の verified キーを、実行した
  人の検証として記録し直す(設計ドキュメント 0043 §3.2)。そのため、import は
  人が行う。
- **ここの文書は draft として入る。** 人が `ochakai verify` するまでは
  unverified のままで、それでよい。
