# ochakai

<img src="docs/images/logo-mark.svg" align="right" width="110" alt="ochakai logo: a tea bowl with three rising wisps of steam">

[![ci](https://github.com/na0fu3y/ochakai/actions/workflows/ci.yaml/badge.svg)](https://github.com/na0fu3y/ochakai/actions/workflows/ci.yaml)
[![release](https://img.shields.io/github/v/release/na0fu3y/ochakai?sort=semver)](https://github.com/na0fu3y/ochakai/releases)
[![Go Reference](https://pkg.go.dev/badge/github.com/na0fu3y/ochakai.svg)](https://pkg.go.dev/github.com/na0fu3y/ochakai)
[![Go Report Card](https://goreportcard.com/badge/github.com/na0fu3y/ochakai)](https://goreportcard.com/report/github.com/na0fu3y/ochakai)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/na0fu3y/ochakai/badge)](https://scorecard.dev/viewer/?uri=github.com/na0fu3y/ochakai)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

**ochakai is a context provider for data agents.** A semantic layer tells
an agent that revenue is `SUM(price)`. It does not say whether 100 is good
or bad. ochakai stores that part: metric definitions, verified golden
queries, notes on how to read a metric, glossary terms and table catalog
entries. Humans and agents write them together, and Claude Code or any
other data agent reads them over
[MCP](https://modelcontextprotocol.io), REST, a CLI or the bundled web UI.
More at [ochak.ai](https://ochak.ai).

It is one Go binary and Postgres. Locally it needs only Docker; in
production it runs on Cloud Run and Cloud SQL.

[Quick start](#quick-start) · [Why ochakai](#why-ochakai) ·
[Requirements](#requirements) · [All docs](docs/README.md) (Japanese;
[one page in English](docs/en.md)) ·
[REST API](api/openapi.yaml) · [Changelog](CHANGELOG.md)

![The review queue: what is waiting for a person in a list, and beside it
the concept being read, with the buttons to delete, edit or verify it](docs/images/webui-review.png)

## Quick start

Try the public demo first, then run a server of your own, then deploy it
for a team.

### Sixty seconds: the public demo

Open **[demo.ochak.ai](https://demo.ochak.ai)** in a browser. It is the
bundled web UI over a small knowledge base: look up 売上 (revenue), and
see which concepts carry a person's confirmation and which are still
waiting for one.

The same address answers the CLI, REST and MCP. The demo needs no account
and no configuration, because it does not check who is calling ([design
doc 0066](docs/spec/deployment.md#姿勢-ochakai_mode)):

```sh
go install github.com/na0fu3y/ochakai/cmd/ochakai@latest
ochakai use https://demo.ochak.ai
ochakai search "なぜ売上が落ちているのか"
ochakai get insights/reading-revenue
```

The demo knowledge base is written in Japanese, as a Japanese team would
write its own (goal G5 in [docs/surface.md](docs/surface.md)). Names that
come from the warehouse stay in English: `sale_price`,
`status = 'Complete'`, the SQL in the `# Computation` fence. So
`ochakai search traffic_source` finds the Japanese concepts that use the
column, including the computation that splits revenue by it and the table
concept that lists its five values.

Plain curl works too, since nothing has to be signed:
`curl 'https://demo.ochak.ai/api/v1/search?q=売上'`.

You can also write to the demo, so you can try the whole loop there: an
agent drafts, a human verifies or rejects. The demo is restored on a
schedule, and anything you wrote is deleted then ([design doc
0087](docs/spec/deployment.md)). `ochakai whoami`
shows this on its `posture:` line, and `ochakai stats` on its first line.

#### What those two calls are worth

`search` returns the concepts related to the question. `get` returns one
concept in full, with `linked_from` listing the concepts that link to it.
That list is how an agent that fetched a metric also finds the note on how
to read it ([design doc 0145
§4](docs/spec/faces.md)).
Here is part of the insight fetched above, condensed. The Japanese
sentences are quoted as they are, and the English is a translation for
this page:

> **作り込まれた成長 (the built-in growth).** The demo uses Google's public
> `thelook_ecommerce` dataset, whose sales grow because the generator makes
> them grow: 「前年比がプラスでも前月比がプラスでも、そこに情報は無い」
> (a rise over last year or last month tells you nothing). Revenue also
> swings by a tenth from month to month with nothing happening, so the
> diagnosis first checks whether a fall is larger than that.
>
> **動く過去 (the past that moves).** The whole dataset, history included,
> is regenerated every day: 「先週見た 3 月の売上と今日の 3 月の売上は合わない
> のが普通で、合わないこと自体は不具合ではない」 (last week's figure for March
> and today's normally differ, and that is not a bug). To explain a number
> you reported, keep the result you got then; running the query again gives
> a different one.

An agent with only warehouse access can run `SUM(sale_price)`. The schema
does not tell it that the orders table holds no money, that `'complete'`
in lowercase returns zero rows without an error, or that two columns named
`traffic_source` mean different things in different tables.

The same search also returns what is not settled. The
repeat-purchase-rate metric comes back as `draft`, with three open
questions: the lookback window, what counts as a purchase, and the
denominator. Its frontmatter says who wrote it
(`by: analysis_agent/claude-fable-5`): an agent drafted it, and no human
has reviewed it yet. The deprecated bookings computation, which FY2025's
reports were built on, comes back too, marked as deprecated.

No LLM runs inside ochakai for any of this. Search and reads return what
people and agents wrote, with its provenance, whether or not the
deployment has turned on its own agent ([design doc
0142](docs/spec/architecture.md#データエージェント)).

### Ten minutes: a base of your own

Start a server on your own machine. What you write here is kept:

```sh
git clone https://github.com/na0fu3y/ochakai && cd ochakai
docker compose -f deploy/compose.yaml up -d
```

This runs with `OCHAKAI_MODE=dev`: authentication is off and every
request acts as `human:anonymous`. Never use it on a deployment
([every mode](docs/configuration.md#environment-variables) (Japanese)).

Point the same CLI at it and load the demo knowledge base:
[37 concepts](examples/demo) about Google's public `thelook_ecommerce`
dataset, linked to each other, some of them drafts. They answer one
question: revenue fell, so is that more than the usual swing, what caused
it, what should we do, and what can the data not tell us?

Claude Code was asked nine questions twice each. With BigQuery alone it
got 9 of 18 right; with this bundle, 18 of 18
([examples/demo-eval](examples/demo-eval), with its limits in
[examples/README.md](examples/README.md)).

```sh
ochakai use http://localhost:8080
ochakai import examples/demo
curl 'http://localhost:8080/api/v1/search?q=order_items'
ochakai search "なぜ売上が落ちている?"   # the judgment, asked in Japanese
```

The first search finds the table, the second the metric. The second is in
Japanese because the base is: notes are in Japanese and column names in
English. From the metric, links lead to the insight that says which driver
to look at next.

Importing does not verify anything. The bundle's own `verified:` keys are
kept as what the document claims, so a base you just loaded has no
verification of its own: `--trust human-reviewed` finds nothing, and the
counters on the review page are zero. Run `ochakai verify
metrics/revenue`, or press ✓ in the web UI, to record the first one.

The dataset is synthetic but real enough to query: the SQL in the bundle
runs against it. Your own tables go in the same way. ochakai never
connects to the warehouse; you run the schema query with your own client
and identity, and pipe the rows in. Raise the client's row limit when you
do. `bq query` prints only the first 100 rows without saying so, and any
table past that point would be missing.

```sh
bq query --max_rows=100000 --format=json --nouse_legacy_sql \
  'SELECT c.table_schema, c.table_name, c.column_name, c.data_type, c.is_nullable, f.description
     FROM `your-project.your_dataset.INFORMATION_SCHEMA.COLUMNS` c
     LEFT JOIN `your-project.your_dataset.INFORMATION_SCHEMA.COLUMN_FIELD_PATHS` f
       ON f.table_name = c.table_name AND f.column_name = c.column_name AND f.field_path = c.column_name
    ORDER BY c.table_name, c.ordinal_position' \
  | ochakai seed --project your-project - | ochakai import -
```

The join adds the column descriptions, which BigQuery keeps in
`COLUMN_FIELD_PATHS` and not in `COLUMNS`. Without it the notes in the
drafts are empty. They are often worth having: `tips` in the public
`chicago_taxi_trips` says cash tips generally will not be recorded.

You can do the same in the web UI. **BigQuery から取り込む** on the home
page takes `project.dataset` (a public one such as
`bigquery-public-data.thelook_ecommerce` works), reads the schema as you,
and writes the same drafts. Tables somebody already described are left
alone. This needs `ochakai ui`, or a team web UI whose operator set
`OCHAKAI_OAUTH_CLIENT_ID`; the agent does not have to be on.

Every table arrives as a **draft**, since a schema alone does not say what
the data means. [The first month](docs/guides/onboarding.md) (Japanese)
covers what comes next: how small to scope it, what to write in what
order, how to check that an agent's search finds it, and which drafts to
review first.

Your job history also shows what people keep asking.
[examples/bigquery-catalog](examples/bigquery-catalog) (Japanese) turns
repeated queries into drafts. It has the day-one procedure, the job that
reruns it, and the attester that says whether a run counted.

### For real: Cloud Run and Cloud SQL

The same binary runs on Google Cloud for about $10/month. There is no
secret to issue or rotate: Cloud Run IAM decides who can reach it, and
Cloud SQL IAM authenticates the service. [Deploy it with
Terraform](deploy/terraform/README.md) (Japanese), or run [the gcloud
commands](deploy/cloudrun/README.md) (Japanese) one at a time.
`ochakai export` writes the whole base out as an OKF bundle, which is
markdown you can commit.

A coding agent can follow the Terraform guide from top to bottom. It stops
where a person has to decide, such as the bill and who can reach the
deployment. To hand it over, paste this into Claude Code or any agent that
can run commands, from a clone of this repository:

```text
Deploy ochakai to my Google Cloud project <project-id> in <region>,
following deploy/terraform/README.md, section 使い方, from step 0.
Stop and ask me at every point marked 人に確かめる, and before anything
that deletes or changes a resource that already exists in the project.
When it is done, show me `ochakai whoami`.
```

## Connect an agent

For Claude Code, and anything else with a shell (headless agents, CI), use
the bundled CLI. It is a thin client of the REST API. Compared with MCP,
no tool schemas take up the agent's context, output can be piped, and it
gets Google ID tokens itself, so Cloud Run needs no proxy process. The
quick start already installed it (or take a
[release archive](https://github.com/na0fu3y/ochakai/releases)):

```sh
ochakai use https://your-service.run.app   # or back to http://localhost:8080
ochakai whoami                      # which server, as whom, reachable?
ochakai search "なぜ売上が落ちているのか"  # the read an agent starts a data question with
ochakai verify metrics/revenue      # a human confirmed it; a draft becomes stable
ochakai search "revenue" --type Metric --trust human-reviewed   # what that verify put there
ochakai ui                          # web UI at http://127.0.0.1:8098, acting as you
```

To sign in, run `gcloud auth login`. There are no tokens to configure. A
service account's ADC works too. Your own `gcloud auth
application-default login` does not, because it cannot mint the
audience-bound ID token Cloud Run needs ([what to run
instead](docs/guides/mcp-clients.md#what-the-bridge-needs) (Japanese)).
`ochakai <command> -h` shows every flag with worked examples, and
[docs/cli.md](docs/cli.md) is the same text as a page.

MCP is for clients that cannot run commands: Claude Desktop, and your own
services calling ochakai under their own identity. They connect by URL, or
through the `ochakai mcp-stdio` bridge when the deployment checks who is
calling. Both give the same six tools. The public demo takes the URL, so
you can try it from Claude Code without installing anything:
`claude mcp add --transport http ochakai https://demo.ochak.ai/mcp`.

There are two ways to connect Claude, depending on the deployment:

| | `ochakai_<version>.mcpb` | Claude connector |
|---|---|---|
| Runs | on the person's machine (the bridge above, JSON already written) | from Anthropic's infrastructure |
| Claude surfaces | Claude Desktop | claude.ai, mobile, Cowork, Desktop |
| The person proves who they are with | their local `gcloud auth login` | a Google Workspace sign-in in the browser |
| The deployment | stays private behind Cloud Run IAM | is publicly reachable; every call still needs a Google token it verifies |
| Choose it when | nothing may be publicly reachable | people ask from the web or their phone; it covers Desktop too |

The bundle is on the [releases page](https://github.com/na0fu3y/ochakai/releases)
(macOS and Windows). With the connector, the OAuth client's secret is kept
in Claude's organization settings and ochakai holds none
([deploy guide §5e](deploy/cloudrun/README.md#5e-optional-the-claude-connector), Japanese;
[design doc 0151](docs/spec/identity.md#mcp-クライアントに行き先を教える), Japanese).
Every other client: [connecting an MCP client](docs/guides/mcp-clients.md) (Japanese).

Then copy [examples/claude-code/CLAUDE.md](examples/claude-code/CLAUDE.md)
(Japanese) into your project's CLAUDE.md, or install the
[hooks](examples/claude-code) (Japanese) to make recall and write-back
automatic. Neither uses an LLM.
**[Walk the whole loop in four prompts →](docs/loop.md)** (Japanese)

## Why ochakai

In 2026, semantic layers, warehouses and data catalogs all serve metric
definitions to agents over MCP. ochakai adds the following:

- **How to read a number.** An `Insight` concept records the baseline, the
  seasonality, the caveats and the thresholds: the knowledge that has no
  place in a semantic-model YAML and today is passed around on Slack. The
  search that returns the metric definition returns it too.
- **Japanese search without setup.** PostgreSQL does not tokenize
  Japanese. The usual fix is a tokenizer extension, which managed Postgres
  such as Cloud SQL does not let you install. ochakai splits Japanese text
  into two-character pieces and indexes those, so 売上 is an index lookup.
  Latin words are stemmed, so `revenues` finds `revenue`. There is nothing
  to configure. On Google Cloud, semantic search is on by default as well
  ([design doc
  0147](docs/spec/search.md#どこでどのモデルで埋め込むか)).
- **Agents write back, humans review.** Agents write what they learned as
  drafts, and a human verifies or rejects them. Every concept carries its
  provenance and every change is kept as a revision. A rejected draft is
  deleted, and the reason is published in the bundle's `log.md`, where the
  next author can read it. ochakai also counts usage, lists concepts whose
  verification is getting old, and collects reports from agents that acted
  on a concept and found it wrong ([the loop](docs/loop.md)).
- **No forward-deployed engineers.** Someone has to write down what your
  data means. Palantir sends engineers on-site; warehouse vendors leave it
  to the data team. With ochakai, agents write drafts as they work and a
  human checks the parts that need judgment. One reviewer is enough to
  keep a base alive. In ontology terms, ochakai holds the definitions,
  readings, policies, sanctioned computations and skills, and leaves
  execution to your agent ([positioning](docs/positioning.md), Japanese).
- **Different from a memory layer.** Memory layers (mem0, Zep, Letta,
  MemPalace) extract and inject automatically. By 2026 some do it with no
  LLM at write time, share it across a team, and review a proposal before
  applying it, usually with another agent. Among the open-source,
  markdown-native ones only remnic has a person review; the commercial
  ones that record who approved (Memco, TencentDB's Team Memory) keep that
  record inside their own product. ochakai records the authenticated
  caller who confirmed each concept, shows whether that caller was a
  human, and counts reported outcomes against it. You can use both:
  preferences in the memory layer, verified data knowledge here.
- **Compared with data-agent platforms.** Databricks Genie, Snowflake
  Cortex Agents, BigQuery Conversational Analytics and Hex Threads are
  finished data agents. ochakai has its own agent
  ([0142](docs/spec/architecture.md#データエージェント),
  Japanese), and today it has fewer features: BigQuery only, no Slack, no
  mobile, no schedules. The base is also empty on day one, where Genie
  Ontology and Cortex Sense collect context automatically. Hex's Endorsed
  Mode also answers only from what people endorsed. In ochakai, an answer
  names the concepts it is based on and whether a person confirmed them.
  The confirmation is recorded from the authenticated caller, so nobody
  can claim it by editing a file. ochakai's agent proposes and never
  verifies or rejects.
- **You can take everything with you.** The base exports to and imports
  from [OKF v0.3](https://github.com/open-knowledge-format/open-knowledge-format)
  bundles: markdown with YAML frontmatter that fits in git, with trust
  written in the spec's own keys. Google's own Knowledge Catalog has
  ingested the format since 2026-08, and a number of local tools read it.
  Claude Code, hosted MCP agents and CI jobs all read the same content,
  with or without ochakai's agent. ochakai is MIT-licensed and
  self-hosted.

[Positioning](docs/positioning.md) (Japanese) compares ochakai with
catalogs, memory layers, data-agent platforms and markdown vaults with an
MCP server, including where ochakai is worse and when to pick something
else.

### What it refuses

| ochakai has no… | because |
|---|---|
| LLM that verifies on its own, or one that is on by default | a deployment can turn on its own data agent (`OCHAKAI_AGENT`, off by default; [0142](docs/spec/architecture.md#データエージェント), Japanese). It answers from the knowledge and writes new drafts, but cannot verify, reject or rewrite. Only a person, or a confirmation job a person set up, can raise trust. Such a job may be an LLM run, and its confirmations read as `machine-confirmed` ([0160](docs/decisions/0160-ruling-is-a-tier-and-a-delegation.md), Japanese). The agent's model runs on Vertex AI in your own project, called as the service's identity with no API key. A bare model id runs in the deployment's region. The recommended `gemini-3.8-flash` exists only in `global`, so choosing it sends questions there |
| text generation in search | search and reads return what was written, verbatim. With semantic search on, concept bodies and queries are sent to a Vertex AI embedding model in your own project, which returns vectors and writes no text. A base created after v0.29.0 embeds in `global` by default and an older one in the deployment's region; one variable pins either to a region ([docs/guides/operating.md](docs/guides/operating.md), Japanese). `OCHAKAI_EMBEDDINGS=off` turns it off |
| SQL execution | the server holds no warehouse credentials. A query runs as whoever asked: your agent, or a person in the web UI running what the deployment's agent proposed |
| connector ingestion | what goes in is meant to be reviewed, and a harvester would need warehouse credentials the server does not hold. To load a catalog, run an ordinary client under your own service account ([example](examples/bigquery-catalog) (Japanese)) |
| dashboards | the web UI is for curating, and for asking the deployment's agent if you have none of your own. An answer shows the result of the query the person ran as a table and, where the result fits one, a chart. Nothing is saved, pinned or scheduled ([0145](docs/spec/faces.md), Japanese) |
| secrets | Cloud Run IAM decides who can reach it and Cloud SQL authenticates the service account, so there is nothing to issue or rotate |
| roles, a user database, per-concept permissions | whoever can reach the deployment can use it. If you need a boundary inside it, you can grant read and write under a directory ([0109](docs/spec/identity.md#認可-ディレクトリの閲覧者と編集者), Japanese); see [requirements and configuration](docs/configuration.md#authentication-has-no-configuration) (Japanese) |
| telemetry | nothing is reported anywhere. The only hosts ochakai contacts are Google Cloud APIs in your own project |

## Requirements

- **Google Cloud**, recommended. Cloud Run IAM and Cloud SQL IAM handle
  authentication with no secret and no configuration. Off Google Cloud,
  name your own OpenID Connect (OIDC) issuer
  ([0086](docs/spec/identity.md#自分で検証するoidc)) and
  ochakai verifies the bearer token against the issuer's published keys.
  This path is supported too. Embeddings come only from Vertex AI, so
  search is lexical-only there. CI measures that configuration: recall@10
  1.00 and MRR 0.85 for 109 questions on a 48-concept base
  ([positioning](docs/positioning.md) (Japanese) explains how far to trust
  those numbers).
- **PostgreSQL 17, able to install `pg_trgm`**. Search no longer uses the
  extension, but the first migrations still create indexes with it before
  a later one drops them. Semantic search, on by default on Google Cloud,
  also needs `vector` (pgvector).
- **No authorization by default**. Cloud Run IAM decides who can reach a
  deployment, and everyone who can has the same access. You can grant read
  and write under a directory prefix
  ([0109](docs/spec/identity.md#認可-ディレクトリの閲覧者と編集者),
  Japanese); it takes effect with the first grant you write.

Details, and every environment variable:
[requirements and configuration](docs/configuration.md) (Japanese).

## Documentation

This README describes `main`; the [changelog](CHANGELOG.md) says what is
in the version you are running.

- **Evaluating**: [FAQ](docs/faq.md) (Japanese) ·
  [Positioning](docs/positioning.md) (Japanese) ·
  [Architecture](docs/architecture.md) (Japanese) ·
  [Compatibility and support](docs/compatibility.md) ·
  [Roadmap](ROADMAP.md)
- **Using**: [The improvement loop](docs/loop.md) (Japanese) ·
  [Fill it with your own tables](examples/bigquery-catalog) (Japanese) ·
  [CLI reference](docs/cli.md) ·
  [MCP clients](docs/guides/mcp-clients.md) (Japanese) ·
  [Troubleshooting](docs/guides/troubleshooting.md) (Japanese)
- **Running**: [Deploy with Terraform](deploy/terraform/README.md)
  (Japanese) ·
  [the gcloud reference](deploy/cloudrun/README.md)
  (Japanese) ·
  [Configuration](docs/configuration.md) (Japanese) ·
  [Operating](docs/guides/operating.md) (Japanese) ·
  [Golden query canary](docs/guides/golden-query-canary.md) (Japanese)
- **Building on it**: [REST API](api/openapi.yaml) ·
  [Examples](examples) (Japanese) · [All docs](docs/README.md) (Japanese)
- **Reading it in English**: the manual is in Japanese (goal G5).
  [docs/en.md](docs/en.md) says what each page holds, in what order to
  read them, and which names to search for
- **How it is decided**: [The surface](docs/surface.md) has the
  properties, the goals and everything counted against them.
  [docs/spec](docs/spec/README.md) says how each area works today, and
  links to the decision log (all Japanese)

## Contributing

Issues are welcome, including ones that come with a fix; pull requests are
opened by the maintainer only. [CONTRIBUTING.md](CONTRIBUTING.md) says how a
change gets in, and has the local setup and the checks CI runs. The project
writes its design notes in Japanese, but you can propose in any language. Ask
questions through
[SUPPORT.md](SUPPORT.md), and report a vulnerability through
[SECURITY.md](SECURITY.md).

## License

[MIT](LICENSE)
