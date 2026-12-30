# The manual, for English speakers

The manual is in Japanese, because ochakai aims to be one of the best
choices for a Japanese-speaking reader (goal G5 in
[surface.md](surface.md)). Seven pages stay in English, and
[docs/README.md](README.md) lists them.

There are no translated copies, since two versions of a page drift apart
([CONTRIBUTING.md](../CONTRIBUTING.md), *Translating a manual page*).
Machine translation handles the Japanese pages well. This page tells you
which ones to open, in what order, and the names to look for in them.

## Read in this order

**Deciding whether to adopt it.** The [README](../README.md) (English)
says what ochakai is and what it does not do. Then read
[docs/positioning.md](positioning.md), which answers "why not use X?" for
warehouse-native semantic layers, catalogs, agent memory layers, RAG over
your own documents, the verified-query store inside an AI-analyst product,
Palantir-style ontologies, graph-DB ontology platforms, and a markdown
vault with an MCP server. It ends with where ochakai loses and who should
pick something else. If you are evaluating, read that section first.

**Running it.**

- [docs/configuration.md](configuration.md) describes every setting.
- [deploy/terraform](../deploy/terraform) is the recommended path:
  `terraform apply`, one manual step (the schema bootstrap), and a second
  `terraform apply` give you a Cloud Run + Cloud SQL deployment for about
  $10 a month.
- [deploy/cloudrun](../deploy/cloudrun) is the gcloud reference the
  Terraform module was built from. Where the two disagree, follow this one.
- [docs/guides/operating.md](guides/operating.md) covers backups,
  monitoring, hardening, the team web UI and upgrades.

**Using it.**

- [docs/loop.md](loop.md) walks through the loop in four prompts: recall,
  write back, verify or reject, report the outcome.
- [docs/guides/onboarding.md](guides/onboarding.md) covers the first month
  with an empty base. It explains how to set the scope, the twenty
  questions to write down before anything else, what to seed in what order
  and how much of each, how to check that an agent's search finds what you
  wrote, and what to look at weekly from the second pass on.
- [docs/cli.md](cli.md) (English, generated from the binary's own help) is
  the command reference.
- [docs/guides/mcp-clients.md](guides/mcp-clients.md) shows how to point
  each MCP client at a deployment.
- [docs/architecture.md](architecture.md) is the reference: what a concept
  is, types, ids as addresses, links derived from the body.

**Building on it.** [api/openapi.yaml](../api/openapi.yaml) (English) is
the contract, frozen at `/api/v1`.
[docs/guides/rest-integration.md](guides/rest-integration.md) is what an
application embedding it needs.

## The names you would otherwise have to hunt for

**Environment variables.** This is the full list.
[configuration.md](configuration.md) explains each one.

- `NO_COLOR`
- `OCHAKAI_ADMINS`
- `OCHAKAI_AGENT`
- `OCHAKAI_BIGQUERY_PROJECT`
- `OCHAKAI_DATABASE_URL`
- `OCHAKAI_DB_IAM_AUTH`
- `OCHAKAI_DELEGATING_CALLERS`
- `OCHAKAI_EMBEDDINGS`
- `OCHAKAI_GCS_BUCKET`
- `OCHAKAI_IAP_AUDIENCE`
- `OCHAKAI_MODE`
- `OCHAKAI_OAUTH_CLIENT_ID`
- `OCHAKAI_OIDC_AUDIENCE`
- `OCHAKAI_OIDC_ISSUER`
- `OCHAKAI_PRODUCER`
- `OCHAKAI_RECORD_MISSES`
- `OCHAKAI_URL`
- `PORT`

**Access modes.** `OCHAKAI_MODE` sets who can read and write. There are
five modes:

- Unset is the normal one: private and writable. Cloud Run IAM decides who
  can reach the deployment.
- `read-only` serves the base and refuses every write.
- `public` is reachable without a Google account, read-only, and does not
  read any caller's identity.
- `dev` turns authentication off and makes every caller
  `human:anonymous`. Use it on a laptop, never for a deployment.
- `sandbox` is a public deployment that is anonymous and **writable**. It is
  the only public mode where people can try the write-back loop, and the
  mode [demo.ochak.ai](https://demo.ochak.ai) runs in. Whoever runs it
  restores it on a schedule, and anything written since is lost. To warn
  people of that, `GET /api/v1/stats` answers `sandbox: true` and the web
  UI shows a banner.

**Authentication off Google Cloud.** On Cloud Run, the IAM check happens
before a request reaches the process. Elsewhere, set
`OCHAKAI_OIDC_ISSUER` and `OCHAKAI_OIDC_AUDIENCE` to an OpenID Connect
issuer and the audience you expect. ochakai then checks each bearer
token's signature, issuer, audience and expiry against the issuer's
published keys. There is no secret to store. Google, GitHub Actions,
GitLab.com, Buildkite, HCP Terraform and CircleCI's shared issuer
(`https://oidc.circleci.com`) issue tokens to anybody's machines, for any
audience, so from those a service account or a CI job is refused unless
`OCHAKAI_DELEGATING_CALLERS` or `OCHAKAI_ADMINS` names it. Search there is lexical-only,
because embeddings need Vertex AI.

**Authorization.** There is none by default: whoever can reach a
deployment can read and write everything. Identity is recorded as
provenance, and whoever reads a concept judges its trust from that.

A deployment that needs a boundary inside one bundle can grant read and
write under a directory prefix with `ochakai access`. This is off until
the first grant is written ([identity.md](spec/identity.md), Japanese).
There are no roles, user database, deny rules or per-concept permissions,
and there will not be. Before you rely on the boundary, note one limit: if
the text of a readable concept mentions a hidden concept's id, that id is
visible, because the server never rewrites a stored document.

**Connecting an MCP client.** Use a URL if the client speaks HTTP MCP, and
the `ochakai mcp-stdio` bridge if it cannot. The table in the
[MCP client guide](guides/mcp-clients.md) lists each client's config file
and the key it uses for the URL.

## Contributing in English

[docs/spec](spec/README.md) explains how each area works and why, one page
per area, in Japanese. The table there names the areas, so you can pick the
page to machine-translate. Code comments cite
numbers from 0001 to 0152, and [one table](decisions/records.md) says where
each of them lives now.

Write proposals in whichever language you think in, and say so in the pull
request. [CONTRIBUTING.md](../CONTRIBUTING.md) is in English and describes
the checks.
