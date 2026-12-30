# CLAUDE.md

ochakai is a knowledge store for data-analysis agents. Its properties
frame everything (docs/surface.md, P1–P5): nothing but a ruling raises
a concept's trust, and everything served carries its tier and
provenance — a ruling is a person's, or a confirmation job's a person
delegated (an LLM may be one, 0160), recorded under its own `process:`
identity and read as `machine-confirmed`, never as human-reviewed — a
query never exceeds the permissions of the person who asked, and ochakai keeps no long-lived secret an operator
has to store or rotate. Today those are met by means that can change:
the server executes no SQL (0142 — its own data agent is off by default
and rules on nothing), and Cloud Run IAM + Cloud SQL IAM on Google Cloud,
in-process OIDC verification off it (0086), never tokens or passwords
(0065, 0003).

## Design: spec and decisions

What ochakai does lives in [docs/spec](docs/spec/README.md), one
document per area, **rewritten in place**: a PR that changes what a user
can observe (the wire, the stored form and its round trip, what identity
and provenance mean, a Google Cloud dependency, something ochakai refuses
to do) edits that area's document in the same PR, in the present tense.
Internal changes that leave the outside unchanged belong in the PR
description.

Why it is not otherwise lives in [docs/decisions](docs/decisions/README.md):
short entries (`DECISION-LINES`, checked), never rewritten, numbered from
0153, written only when somebody is likely to reopen the choice. A rule
added inside an area is the spec and the CHANGELOG, not an entry.

Numbers 0001–0152, which code comments and the CHANGELOG cite, were
design records. They are folded into the spec and deleted;
[docs/decisions/records.md](docs/decisions/records.md) says where each
one lives now and links its original text. Do not bring the directory
back. The `design-doc` skill has the procedure; CONTRIBUTING.md's
"Design: spec and decisions" has the reasons.

## Surface, and the default answer

What ochakai costs the person using it is its **surface** — the endpoints
they can call, the tool schemas that spend their agent's context, the
commands they have to learn, the variables they have to set, the pages of
the manual they have to read — not the code behind it.
[docs/surface.md](docs/surface.md) counts all nine dimensions in one
place, and `cmd/ochakai/surface_test.go` fails when the count and the
build disagree, so an addition shows up as a heading moving from `(19)`
to `(20)` instead of disappearing into a spec diff. **Prose is counted
too**, in pages: adding one to the manual moves `DOC` from `(27)` to
`(28)`. The line totals of the manual and the contract are no longer
capped — those ceilings are retired and 上限 says why — so a page that
grows without a new page appearing is caught by review, not by CI.

That document opens with **three layers**. *Properties* say what ochakai
is and are not broken: only a ruling raises trust and what is served
says its tier, the knowledge stays the user's, OKF, a query within the asker's permissions,
no long-lived secret. *Goals* say what it is for and are checked by
numbers: no forward-deployed engineer (first), usable from Claude Code, a
small embeddable REST API, a measurable improvement loop, and being one
of the best choices available to a Japanese-speaking user weighing
similar services. *Means* are how the properties and goals are met
today — Google Cloud, no SQL on the server, the agent off by default, no
connectors, MCP's default of no, the ceilings — and may be exchanged for
a goal. Read them before proposing anything a user would touch. **A
proposal that serves no property or goal is one to decline**, and saying
so is the more useful answer; naming which one it serves is where a
proposal that survives begins. When a means stands in a goal's way, the
side keeping the means writes down which property it serves and why no
cheaper means would do (docs/surface.md, 衝突したときの規則).
Serving a goal is necessary and not sufficient — every goal has
infinitely many mechanisms that would serve it.

**The default answer to a new feature is no.** Before writing code that
widens a surface, answer that document's three questions in the PR
description: who actually got stuck, whether an existing surface already
covers it (if it does, don't add), and what can be folded away in
exchange. Per-surface defaults are
[0067](docs/spec/faces.md) — REST is the only
contract, CLI is the completeness surface, MCP's default is *no* because
tool schemas are paid for out of the agent's context window, and the web
UI is a curation surface rather than a BI tool. Proposing the smaller
thing, or nothing, is the useful answer more often than not.

## Checks and conventions

Run the checks CI runs:

```sh
scripts/check          # everything; `scripts/check core` is CI's test job
scripts/check --db     # plus a throwaway PostgreSQL for the store tests
```

CI calls the same script, so the two cannot drift. Linters are
configured in [.golangci.yml](.golangci.yml) and chosen so a clean tree
reports nothing ([docs/spec/quality.md](docs/spec/quality.md));
[CONTRIBUTING.md](CONTRIBUTING.md) explains the store test setup and
fuzzing.

- Work in short red, green, refactor cycles, and run the new test to see
  it fail for the expected reason before writing the code
  (CONTRIBUTING.md, "Tests and checks").
- The public wire surface is [api/openapi.yaml](api/openapi.yaml); keep
  it, `internal/restapi`, `internal/mcpserver`, and `internal/apiclient`
  in sync.
- New features must land consistently across surfaces per
  [docs/spec/faces.md](docs/spec/faces.md)
  (REST / MCP / CLI / Web UI — including deliberate omissions), and
  [docs/surface.md](docs/surface.md) has to stay true to what shipped.
- A change to what a page looks like is shown in its PR: the `screens`
  workflow comments the before and after by itself, and a new screen or
  state adds the steps that reach it to
  `internal/webui/jstest/screens.json` (CONTRIBUTING.md, "Screens in a
  pull request").
- Write commit messages and code comments in English.
- **A new manual page under `docs/` is written in Japanese** — G5 is why,
  and the pages a person reads to operate and curate have all moved.
  English stays for the front door and the contract: `README.md`,
  `api/openapi.yaml`, the generated `docs/cli.md`,
  `docs/compatibility.md`, `ROADMAP.md`, `SECURITY.md`, `SUPPORT.md`,
  `CONTRIBUTING.md` and this file. No page gets a translated mirror —
  one page, one language, because nobody can tell which half of a pair
  went stale (CONTRIBUTING.md, *Translating a manual page*).
  Write it the way a person would explain it: that section lists the
  habits to avoid, and `docs/faq.md` is the example.
- Cutting a release is a reviewed PR, then a tag, then verification —
  use the `release` skill rather than working from memory. A pushed tag
  is permanent.

## The project's own knowledge base

[kb/](kb) is ochakai's own OKF bundle — development and operating
knowledge, dogfooded through a local instance (see
[kb/README.md](kb/README.md)). When that instance is up, a hook recalls
relevant concepts into your context, and the ochakai MCP tools are the
write path: learnings land as drafts via `put_concept`, outcomes via
`report_outcome`. Never write through the `ochakai` CLI here — the
checked-in deny list enforces it — because the dev instance records CLI
callers as the anonymous human, while the MCP connection carries your
process identity, and that distinction is what keeps the trust tier
honest about who reviewed what
([kb/bundle/policies/ai-human-identity.md](kb/bundle/policies/ai-human-identity.md)).
Rulings — verify and reject — belong to the human; a `process:`
verification is a confirmation job's a person delegated (a CI canary),
and nobody has delegated one to an agent working in this repository.
