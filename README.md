# ochakai

<img src="docs/images/logo-mark.svg" align="right" width="110" alt="ochakai logo: a tea bowl with three rising wisps of steam">

[![ci](https://github.com/na0fu3y/ochakai/actions/workflows/ci.yaml/badge.svg)](https://github.com/na0fu3y/ochakai/actions/workflows/ci.yaml)
[![release](https://img.shields.io/github/v/release/na0fu3y/ochakai?sort=semver)](https://github.com/na0fu3y/ochakai/releases)
[![Go Reference](https://pkg.go.dev/badge/github.com/na0fu3y/ochakai.svg)](https://pkg.go.dev/github.com/na0fu3y/ochakai)
[![Go Report Card](https://goreportcard.com/badge/github.com/na0fu3y/ochakai)](https://goreportcard.com/report/github.com/na0fu3y/ochakai)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/na0fu3y/ochakai/badge)](https://scorecard.dev/viewer/?uri=github.com/na0fu3y/ochakai)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

**ochakai is a context provider for data agents.** Semantic layers tell
you that revenue = `SUM(price)` — they don't tell you whether 100 is good
or bad. ochakai keeps that missing half in one knowledge base: metric
definitions, verified golden queries, interpretation knowledge (how to
*read* a metric), glossary terms, and table catalog entries — curated by
humans and agents together, and served to Claude Code and every other
data agent over [MCP](https://modelcontextprotocol.io), REST, a CLI, and
a bundled web UI. More at [ochak.ai](https://ochak.ai).

One Go binary and Postgres — Docker and nothing else locally, Cloud Run
and Cloud SQL when it is real.

[Quick start](#quick-start) · [Why ochakai](#why-ochakai) ·
[Requirements](#requirements) · [All docs](docs/README.md) (Japanese;
[one page in English](docs/en.md)) ·
[REST API](api/openapi.yaml) · [Changelog](CHANGELOG.md)

![The draft review queue: concepts agents wrote back, waiting for a human
to verify or reject them](docs/images/webui-review.png)

## Quick start

Three steps, in order, and nothing to choose between: read somebody
else's knowledge, then hold your own, then run it for a team.

### Sixty seconds: the public demo

A public demo already holds the knowledge base below. It reads no
identity ([design doc
0066](docs/design/0066-four-postures-one-word.md) §3), so there is no
account and nothing to configure:

```sh
go install github.com/na0fu3y/ochakai/cmd/ochakai@latest
ochakai use https://demo.ochak.ai
ochakai search "なぜ売上が落ちているのか"
ochakai get insights/reading-revenue
```

**The demo knowledge base is written in Japanese**, because that is what
a knowledge base a Japanese team keeps looks like and this demo is one
(goal G5 in [docs/surface.md](docs/surface.md)). What
stays English is what comes from the warehouse — `sale_price`,
`status = 'Complete'`, the SQL in the `# Computation` fence — so
`ochakai search traffic_source` still reaches the Japanese concepts
that carry the column: the computation that splits revenue by it, and
the table concept that lists its five values and says the same column
name means something else in another table.

It is also the one deployment where plain curl works — nothing to sign:
`curl 'https://demo.ochak.ai/api/v1/search?q=売上'`.

**It is a sandbox, and it takes writes.** That is what makes the loop
below — an agent drafts, a human rules — something you can try without
standing anything up first. The price is that the base is restored on a
schedule and everything written to it goes: a sandbox that did not say so
would be taking your work ([design doc
0087](docs/design/0087-a-sandbox-says-it-is-one.md) §3). `ochakai whoami`
says it on the `posture:` line, and `ochakai stats` on its first.

#### What those two calls are worth

Search ranks what bears on the question; `get` hands one concept over in
full, and its `linked_from` rows name what points back at it — which is
how the caveat that says *how to read* a metric reaches whoever reads the
metric ([design doc
0145 §4](docs/design/0106-a-read-carries-what-points-at-it.md)). Here is
part of what the insight above holds, condensed — the quoted sentences
are verbatim, and the English beside them is this page's rendering of
what the demo actually says:

> **作り込まれた成長 (the built-in growth).** The demo's corpus is
> Google's public `thelook_ecommerce` dataset, and its knowledge base
> knows what the schema never says: 「前年比がプラスでも前月比がプラス
> でも、そこに情報は無い」 — the growth is the generator's spec, not
> anyone's achievement. A fall carries little more: revenue swings by a
> tenth month to month with nothing happening, so the base's diagnosis
> checks whether a move is beyond that swing before naming a cause.
>
> **動く過去 (the past that moves).** The dataset is regenerated, history
> and all, every day, so 「先週見た 3 月の売上と今日の 3 月の売上は合わない
> のが普通で、合わないこと自体は不具合ではない」 — last month's revenue
> changes underneath you, and the sanctioned answer is a receipt, not a
> re-run.

An agent with warehouse access alone can run `SUM(sale_price)`. Nothing
in the schema says the orders table holds no money at all, that
`'complete'` in lowercase returns zero rows without an error, or that
two columns named `traffic_source` mean different things in different
tables. Those are somebody's conclusions about their own data, and they
are the difference between *revenue is down* and *you mixed up which
question you were asking*.

The same search hands back what is **not** settled, which is the half a
retrieval system usually drops. The repeat-purchase-rate metric comes back
marked `draft`, carrying the three questions nobody has answered yet — the
lookback window, what counts as having bought, the denominator — and its
frontmatter says who wrote it: `by: analysis_agent/claude-fable-5`. An
agent drafted it while looking into this very question, a human has not
ruled on it, and ochakai says so instead of quietly ranking it beside the
verified ones. The deprecated bookings computation — the number FY2025's
reports were built on — comes back too, by name, for the same reason.

**No LLM ran inside ochakai to produce any of that.** Search and reads
return what people wrote and verified, with the provenance still
attached, whether or not a deployment has turned on its own agent; the
reading is your agent's job ([design doc
0142](docs/design/0142-ochakai-carries-a-data-agent-that-does-not-rule.md) §3).

### Ten minutes: a base of your own

The demo above is somebody else's knowledge, and nothing written to it
outlives the next restore. A server of your own is one command, and
everything after it keeps:

```sh
git clone https://github.com/na0fu3y/ochakai && cd ochakai
docker compose -f deploy/compose.yaml up -d
```

This runs with `OCHAKAI_MODE=dev`: authentication is off and every
request acts as `human:anonymous` — never do this on a deployment
([every mode](docs/configuration.md#environment-variables) (Japanese)).

Point the same CLI at it and load the demo knowledge base — [thirty-seven
concepts](examples/demo) about Google's public `thelook_ecommerce`
dataset, linked to each other, some of them drafts. It is built around
one question an agent is asked: revenue fell — whether that is more than
the usual swing, which driver moved, what to do about it, and where the
data runs out. Asked nine questions twice, Claude Code with BigQuery
alone answered 9 of 18 right and with this bundle 18 of 18
([examples/demo-eval](examples/demo-eval), with its limits in
[examples/README.md](examples/README.md)). Everything goes
through the API, so plain curl reaches it too:

```sh
ochakai use http://localhost:8080
ochakai import examples/demo
curl 'http://localhost:8080/api/v1/search?q=order_items'
ochakai search "なぜ売上が落ちている?"   # the judgment, asked in Japanese
```

The two searches are not translations of each other. The base is written
the way a Japanese team writes its own — Japanese where the judgment is,
English where the warehouse columns are — so the first reaches the table
and the second reaches the metric, whose decomposition points at the
insight that says which driver to look at next. `売上` is a
two-character term, which is the shape a Japanese knowledge base is
mostly made of and the shape a trigram index cannot look up; here it is
an index lookup with nothing installed and nothing configured.

An import writes documents; it does not rule on them. The bundle's own
`verified:` keys arrive as what the document claims, so a base that was
just loaded holds no verification of its own. `ochakai verify
metrics/revenue` — or the web UI's ✓ — is the first one, and until it
lands, `--trust human-reviewed` answers with nothing and the review
page's counters read zero, by design.

That store is Google's synthetic demo dataset — the SQL in the bundle
really runs against it. Your own tables go in the same way, and ochakai
never touches the warehouse to get them — you run the schema query with
your own client and your own identity, and pipe the rows in. Raise your
client's row limit while you do: `bq query` prints the first 100 rows and
says nothing about the rest, so a dataset with more columns than that
seeds only the tables the first 100 rows reached.

```sh
bq query --max_rows=100000 --format=json --nouse_legacy_sql \
  'SELECT c.table_schema, c.table_name, c.column_name, c.data_type, c.is_nullable, f.description
     FROM `your-project.your_dataset.INFORMATION_SCHEMA.COLUMNS` c
     LEFT JOIN `your-project.your_dataset.INFORMATION_SCHEMA.COLUMN_FIELD_PATHS` f
       ON f.table_name = c.table_name AND f.column_name = c.column_name AND f.field_path = c.column_name
    ORDER BY c.table_name, c.ordinal_position' \
  | ochakai seed --project your-project - | ochakai import -
```

The join is for the column descriptions: BigQuery keeps them in
`COLUMN_FIELD_PATHS`, not `COLUMNS`, and they are the only prose in a
schema somebody wrote — `tips` in the public `chicago_taxi_trips` says
cash tips generally will not be recorded. Without it the drafts' notes
come out empty.

The web UI does the same without a shell: **BigQuery から取り込む** on
its home page takes `project.dataset` — a public one such as
`bigquery-public-data.thelook_ecommerce` works — reads the schema as you,
and writes the same drafts, leaving any table somebody already described
alone. It needs `ochakai ui`, or a team web UI whose operator set
`OCHAKAI_OAUTH_CLIENT_ID`; the agent does not have to be on.

Every concept lands as a **draft**, because a projected schema is a
skeleton somebody still has to say something about — which is what the
review queue is for. [The first month](docs/guides/onboarding.md)
(Japanese) is the road from there: how small to scope it, what to write
in what order, **how to check that an agent's search finds it**, and
which drafts to read first — not all of them.

The warehouse also knows *what people keep asking*, which a schema does
not: [examples/bigquery-catalog](examples/bigquery-catalog) (Japanese)
turns repeated queries from your job history into drafts, and carries the
day-one procedure, the job that reruns it, and the attester that says
whether a run counted.

### For real: Cloud Run and Cloud SQL

The same binary, about $10/month, and no secret anywhere — Cloud Run IAM
decides who reaches it, Cloud SQL IAM authenticates the service, and
there is nothing to issue or rotate. [Terraform stands the whole thing
up](deploy/terraform/README.md) (Japanese), or
[the gcloud commands it runs](deploy/cloudrun/README.md) (Japanese) if
you would rather see them one at a time. Your knowledge keeps going the
other way too: `ochakai export` hands back the whole base as an OKF
bundle, which is markdown you can commit.

The Terraform guide is written as a runbook a coding agent can carry out
top to bottom, stopping where a person has to decide — the bill, and who
can reach the deployment. To hand it over, paste this into Claude Code or
any agent that can run commands, from a clone of this repository:

```text
Deploy ochakai to my Google Cloud project <project-id> in <region>,
following deploy/terraform/README.md, section 使い方, from step 0.
Stop and ask me at every point marked 人に確かめる, and before anything
that deletes or changes a resource that already exists in the project.
When it is done, show me `ochakai whoami`.
```

## Connect an agent

For Claude Code — and anything else with a shell (headless agents, CI) —
the recommended interface is the bundled CLI, a thin client of the same
REST API: tool schemas don't occupy the agent's context, output composes
with pipes, and it resolves Google ID tokens itself, so no proxy process
is needed against Cloud Run. The quick start already installed it (a
[release archive](https://github.com/na0fu3y/ochakai/releases) is the
other way), and it is pointed at your own server; the rest of what it
does:

```sh
ochakai use https://your-service.run.app   # or back to http://localhost:8080
ochakai whoami                      # which server, as whom, reachable?
ochakai search "なぜ売上が落ちているのか"  # the read an agent starts a data question with
ochakai verify metrics/revenue      # a human confirmed it; a draft becomes stable
ochakai search "revenue" --type Metric --trust human-reviewed   # what that verify put there
ochakai ui                          # web UI at http://127.0.0.1:8098, acting as you
```

Auth is `gcloud auth login` — there are no tokens to configure. (A
service account's ADC works too; your own `gcloud auth
application-default login` does not, because Cloud Run needs an
audience-bound ID token that only those two can mint — [why, and what to
run instead](docs/guides/mcp-clients.md#what-the-bridge-needs) (Japanese).)
Every command carries its flags and worked examples in `ochakai <command> -h`;
[docs/cli.md](docs/cli.md) is that same text rendered, for reading before
you install anything.

MCP is for the clients that cannot shell out: Claude Desktop, and your
own services calling ochakai under their own identity. Both take one of
two forms — a URL, or the `ochakai mcp-stdio` bridge against a deployment
that reads identity — and see the same six tools. A deployment that reads
no identity takes the URL wherever it lives, so trying the public demo
from Claude Code is one command and no install:
`claude mcp add --transport http ochakai https://demo.ochak.ai/mcp`.
**Claude has two ways in, and they answer different deployments:**

| | `ochakai_<version>.mcpb` | Claude connector |
|---|---|---|
| Runs | on the person's machine (the bridge above, JSON already written) | from Anthropic's infrastructure |
| Claude surfaces | Claude Desktop | claude.ai, mobile, Cowork, Desktop |
| The person proves who they are with | their local `gcloud auth login` | a Google Workspace sign-in in the browser |
| The deployment | stays private behind Cloud Run IAM | is publicly reachable; every call still needs a Google token it verifies |
| Choose it when | nothing may be publicly reachable | people ask from the web or their phone; it covers Desktop too |

The bundle is on the [releases page](https://github.com/na0fu3y/ochakai/releases)
(macOS and Windows). The connector holds no secret: the OAuth client's
secret stays in Claude's organization settings
([deploy guide §5e](deploy/cloudrun/README.md#5e-optional-the-claude-connector), Japanese;
[design doc 0151](docs/design/0151-claude-reaches-the-knowledge-through-the-persons-google-sign-in.md), Japanese).
Every other client: [connecting an MCP client](docs/guides/mcp-clients.md) (Japanese).

Then copy [examples/claude-code/CLAUDE.md](examples/claude-code/CLAUDE.md)
(Japanese) into your project's CLAUDE.md, or install the
[hooks](examples/claude-code) (Japanese) to make recall and write-back automatic
instead of habitual — both without an LLM.
**[Walk the whole loop in four prompts →](docs/loop.md)** (Japanese)

## Why ochakai

In 2026, serving metric definitions to agents over MCP is table stakes —
semantic layers, warehouses, and data catalogs all do it. ochakai exists
for what they still don't do:

- **Interpretation knowledge is a first-class type.** An `Insight` concept
  records the baseline, the seasonality, the caveat, the threshold — the
  tribal knowledge that never fits in a semantic-model YAML and today
  travels by Slack. Your agent gets it in the same search that returns
  the metric definition.
- **Japanese search works with nothing installed and nothing tuned.**
  PostgreSQL does not tokenize Japanese, so a knowledge base written in
  it usually means installing a tokenizer extension and configuring it —
  which managed Postgres, Cloud SQL included, will not let you do.
  ochakai cuts Japanese runs into the two-character windows the language
  actually spells its terms in, stores them as lexemes, and looks a query
  up in the same index: 売上 is an index lookup, not a scan of the
  corpus. Latin words stem on the way, so `revenues` finds `revenue`.
  There is no setting for any of this, and semantic search sits beside it
  by default on Google Cloud ([design doc
  0147](docs/design/0147-search-and-the-default-a-base-was-made-with.md)).
- **A write-back loop with a memory.** Agents write learnings back as
  drafts and a human promotes them, with provenance on every concept and
  every change kept as a revision. A proposal that doesn't make it is
  deleted with the reason, and that reason is published in the bundle's
  own `log.md` — a record of *no*, readable by whoever proposes next.
  And the loop is measured: usage counts, a
  verification-age feed, and outcome reports from agents that acted on a
  concept and found it wrong ([the loop](docs/loop.md)).
- **No forward-deployed engineers, by design.** Encoding what your data
  means is labor, and it doesn't vanish — the only question is *who* does
  it. Palantir's answer is engineers on-site; the warehouse-native answer
  folds it into the data team's workflow. ochakai's bet is a third path:
  the agent *is* the forward-deployed labor, drafting breadth every time
  it learns something, while a human verifies the judgment-heavy core.
  The smallest team that sustains a living knowledge base is one reviewer
  already in the loop. In ontology terms, this is the smallest ontology
  that still works: concepts and their links carry the semantic half —
  verified definitions, readings, policies — and the *definitions* of the
  kinetic half — sanctioned computations, skills, the contract an
  executor honors — while execution itself stays deliberately absent,
  because your agent already owns it
  ([positioning](docs/positioning.md), Japanese).
- **Not a memory layer — the other half of one.** Memory layers (mem0,
  Zep, Letta, MemPalace) auto-extract and auto-inject, and by 2026 some
  do it with no LLM at write time, shared across a team, behind a gate
  that reviews a proposal before it applies — usually another agent;
  among the open-source, markdown-native ones only remnic's gate is a
  person, and the commercial ones that record who approved (Memco,
  TencentDB's Team Memory) keep it inside their own product. What none
  of them holds is the ruling side named above — a ledger row naming the
  authenticated caller who confirmed this content, a tier saying whether
  that caller was a human, and outcomes counted against it. *Memory layers remember what happened; ochakai
  curates what's true.* They compose — preferences there, verified data
  knowledge here.
- **Against the data-agent platforms: a ruling on record, and an exit.**
  Databricks Genie, Snowflake Cortex Agents, BigQuery Conversational
  Analytics and Hex Threads are finished data agents, and ochakai's own
  agent ([0142](docs/design/0142-ochakai-carries-a-data-agent-that-does-not-rule.md),
  Japanese) now competes with them head-on — and today loses on features:
  BigQuery only, no Slack, mobile or schedules, and an empty base on day
  one where Genie Ontology and Cortex Sense harvest context automatically
  and rank it by an algorithm. Answering only from what people endorsed is
  not ochakai's alone either; Hex's Endorsed Mode does it. What ochakai
  competes on is what the harvesting side gave up. An answer names the
  concepts it rests on and whether a person confirmed them, and that
  confirmation is a ledger row naming the authenticated caller, never a
  claim typed into a file; the agent proposes and never rules. A rejected
  draft keeps its reason. And the knowledge leaves whole: the base
  round-trips through
  [OKF v0.3](https://github.com/open-knowledge-format/open-knowledge-format)
  bundles — plain markdown + YAML frontmatter that lives happily in git,
  with trust in the spec's own keys — and the same content serves Claude
  Code, hosted MCP agents and CI jobs over the same contract, whether or
  not you turn ochakai's agent on. Since 2026-08 that format is what
  Google's own Knowledge Catalog ingests and what a ring of local tools
  speaks, so speaking it is no longer the difference; ochakai is the
  format's **ruling side**, with the review loop around it. MIT-licensed
  and self-hosted per tenant: your knowledge is never a hostage.

Each of those has an alternative you may already run — a catalog, a
memory layer, a data-agent platform, a markdown vault with an MCP server.
[Positioning](docs/positioning.md) (Japanese) takes them one at a time, says where
ochakai loses, and says who should pick something else.

### What it refuses

| ochakai has no… | because |
|---|---|
| LLM that rules without a person's delegation, or one on by default | a deployment can turn on its own data agent (`OCHAKAI_AGENT`, off by default — [0142](docs/design/0142-ochakai-carries-a-data-agent-that-does-not-rule.md), Japanese). It answers from the knowledge and writes new drafts, and it verifies, rejects and rewrites nothing: only a ruling raises trust — a person's, or a confirmation job's a person delegated, which reads as `machine-confirmed` and may be an LLM run ([0160](docs/decisions/0160-ruling-is-a-tier-and-a-delegation.md), Japanese) — and search and reads return what people wrote, verbatim, whether the agent is on or not. Its model runs on Vertex AI in your own project, called as the service's identity with no API key; a bare model id runs in the deployment's region, and the recommended `gemini-3.8-flash` exists only in `global`, so naming it sends questions there. With semantic search on, concept bodies and the queries people type are sent to a Vertex AI embedding model in your own project — a deterministic encoder that returns vectors and writes no text. A base created after v0.29.0 embeds in `global` by default and an older one in the deployment's region; one variable pins either to a region ([docs/guides/operating.md](docs/guides/operating.md), Japanese). `OCHAKAI_EMBEDDINGS=off` is the switch |
| SQL execution | it holds no warehouse credentials. A query runs as whoever asked — your agent, or a person in the web UI running what the deployment's agent proposed |
| connector ingestion | knowledge is curated, not harvested. Trust density over volume — and a harvester would need warehouse credentials the server does not hold, so a catalog projection runs as an ordinary client under your own service account ([example](examples/bigquery-catalog) (Japanese)) |
| dashboards | the bundled web UI is where people curate, and where a person without an agent of their own asks the deployment's agent (off by default). An answer shows the result of the query the person ran, as a table and, when the result's shape allows one reading, a chart. Nothing is saved, pinned or scheduled as a board ([0145](docs/design/0145-four-faces-and-an-answer-that-shows-its-result.md) §5.4, Japanese) |
| secrets | Cloud Run IAM decides who reaches it and Cloud SQL authenticates the service account — nothing to issue or rotate |
| roles, a user database, per-concept permissions | reachability is the access model, and the one boundary ochakai does hold is grants of read and write **under a directory**, off unless you write one ([0109](docs/design/0109-a-directory-has-readers-and-writers.md), Japanese) — see [requirements and configuration](docs/configuration.md#authentication-has-no-configuration) (Japanese) |
| telemetry | nothing is reported anywhere. The only hosts ochakai contacts are Google Cloud APIs in your own project |

## Requirements

- **Google Cloud**, recommended: Cloud Run IAM and Cloud SQL IAM are how
  ochakai holds no secret of its own without any configuration. Off
  Google Cloud, naming your own OpenID Connect (OIDC) issuer
  ([0086](docs/design/0086-a-second-way-to-say-who-is-calling.md)) is a
  second, supported authentication path — ochakai verifies the bearer
  token itself against the issuer's published keys, which introduces no
  secret either, so it costs secret-zero nothing. Embeddings stay Vertex
  AI or nothing there, so search off Google Cloud is lexical-only — which
  is measured rather than assumed: the golden set in CI runs that
  configuration too, and scores recall@10 1.00 and MRR 0.91 on its
  29-concept base ([positioning](docs/positioning.md) (Japanese) says
  what that number does and does not claim). What is portable is the
  knowledge; a particular runtime is not required.
- **PostgreSQL 17, able to install `pg_trgm`**. Nothing queries it — the
  lexical index has been a `tsvector` column since the two-character
  windows above replaced trigrams — but the schema replays from its first
  migration, and two of those build a trigram index that a later one
  drops. It stays a requirement for that, and for nothing else. `vector`
  (pgvector) as well where semantic search is on, which on Google Cloud
  is the default.
- **No authorization by default**, as above: deciding who may reach a
  deployment is Cloud Run IAM's job. A deployment that needs a boundary
  inside one bundle can grant read and write under a directory prefix
  ([0109](docs/design/0109-a-directory-has-readers-and-writers.md),
  Japanese), which is off until the first grant is written.

Details, and every environment variable:
[requirements and configuration](docs/configuration.md) (Japanese).

## Documentation

This README describes `main`; the [changelog](CHANGELOG.md) says what is
in the version you are running.

- **Evaluating** — [FAQ](docs/faq.md) (Japanese) ·
  [Positioning](docs/positioning.md) (Japanese) ·
  [Architecture](docs/architecture.md) (Japanese) ·
  [Compatibility and support](docs/compatibility.md) ·
  [Roadmap](ROADMAP.md)
- **Using** — [The improvement loop](docs/loop.md) (Japanese) ·
  [Fill it with your own tables](examples/bigquery-catalog) (Japanese) ·
  [CLI reference](docs/cli.md) ·
  [MCP clients](docs/guides/mcp-clients.md) (Japanese) ·
  [Troubleshooting](docs/guides/troubleshooting.md) (Japanese)
- **Running** — [Deploy with Terraform](deploy/terraform/README.md)
  (Japanese) ·
  [the gcloud reference it runs](deploy/cloudrun/README.md)
  (Japanese) ·
  [Configuration](docs/configuration.md) (Japanese) ·
  [Operating](docs/guides/operating.md) (Japanese) ·
  [Golden query canary](docs/guides/golden-query-canary.md) (Japanese)
- **Building on it** — [REST API](api/openapi.yaml) ·
  [Examples](examples) (Japanese) · [All docs](docs/README.md) (Japanese)
- **Reading it in English** — [docs/en.md](docs/en.md): what each Japanese
  page holds, in what order to read them, and the names you would
  otherwise have to hunt for inside a page you cannot skim. The manual is
  Japanese by decision (goal G5), and this is the way in rather than
  a translation of it
- **Deciding** — [The surface](docs/surface.md), the properties ochakai
  keeps, the goals it exists for, and everything counted against them, and
  [docs/spec](docs/spec/README.md), how each area works today and why
  (Japanese; [docs/en.md](docs/en.md) is the way in), with the decision
  log and the frozen design records behind it.

## Contributing

Issues and PRs welcome — see [CONTRIBUTING.md](CONTRIBUTING.md) for the
local setup and the checks CI runs. A design doc in Japanese is the
project's own habit, not a requirement: propose in whichever language you
think in, and say so in the PR. [SUPPORT.md](SUPPORT.md) is where to ask
a question, [SECURITY.md](SECURITY.md) where to report a vulnerability.

## License

[MIT](LICENSE)
