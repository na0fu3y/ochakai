# Compatibility and support

The short version:

> **The OKF core of REST is frozen at `/api/v1`**: the bundle round trip
> (`GET`/`PUT`/`DELETE /api/v1/bundle/{path}`) and
> `GET /api/v1/search`.
>
> Everything else is unstable while the major version is 0. The rest of
> `/api/v1`, MCP, the CLI and the stored shape may all change in a minor
> release. There is no transition window: when a release renames an MCP
> tool or a CLI command, the old name stops working in that release, and
> the CHANGELOG marks it **BREAKING**
> ([0152](spec/mcp-cli-stability.md)).
>
> Only the latest release is supported.
>
> Four things can still break the core:
>
> 1. a security defect
> 2. output that does not conform to OKF
>    ([0100](spec/okf.md))
> 3. folding away a second spelling of something OKF already defines
>    ([0102](spec/addressing.md#一つのアドレス空間))
> 4. a field left behind by a capability that was withdrawn
>    ([0135](spec/loop.md#裁定と-trust))
>
> A *new field in a response* and a *new optional query parameter* are not
> breaks, and are allowed
> ([0082](spec/rest-stability.md#凍結後も許される二つの追加),
> [0101](spec/addressing.md#ディレクトリを読む)).

If you are deciding whether to build on ochakai, decide by this policy
rather than by what "SemVer" usually implies at 0.x.

**The fourth reason is new, and it breaks clients.**
[0135](spec/loop.md#裁定と-trust) withdrew the ability to
reject a concept as a live ruling: a rejection is now a deletion. Four
frozen shapes that belonged to that ability went with it:

- `GET /api/v1/search`'s `rejected` parameter
- `Summary.rejected`
- `Observed.rejection`
- the `no_rejection` error code

Keeping them would have meant answering `false`, absent and the empty set
forever, which tells a client that something is still there. A client
reading any of the four breaks on that release, and the changelog marks it
**BREAKING**. This reason applies to a frozen line only when the
capability behind it is gone. It is never used to tidy one up.

**The core is narrower than the freeze first announced.** From 2026-08-02
([0064](spec/rest-stability.md)) until the release that
carried [0107](spec/rest-stability.md#凍結するのは-okf-のコアだけ), this page
said all of `/api/v1` was frozen. 0107 retracted that. The promise the
project makes is the OKF bundle and the way in to it, and the first freeze
had also covered whatever else was implemented that day. The scope will not
shrink again: **the core can only ever widen.** An operation outside it
freezes when it stops moving, as its own recorded decision. MCP, the CLI
and the stored shape already worked that way.

## What "unstable" covers

Everything a client can touch, except the core:

- **The OKF core of REST is frozen.** It is the four operations named at
  the top of this page
  ([0107](spec/rest-stability.md#凍結するのは-okf-のコアだけ)).

  *What is frozen.* Every core address, everything a client sends to one,
  and every removal, rename, retype or requiredness change in what it
  receives back.

  *What may be added.*

  - A property on a schema that only ever travels in a response. A client
    that predates it ignores it
    ([0082](spec/rest-stability.md#凍結後も許される二つの追加)).
  - An **optional query parameter**
    ([0101](spec/addressing.md#ディレクトリを読む)). An unrecognized
    query parameter is a 400 naming it, so no existing client can already
    be sending the new one (0064 §2), and a caller that does not send it
    reads the same answer as before. The first one added is `cursor`,
    which walks a directory listing past the 1000-row page instead of
    ending at `truncated: true`.

  *How it is checked.*
  [api/openapi.frozen.txt](../api/openapi.frozen.txt) is a fingerprint of
  what the core lets a client observe: every core operation and its
  `operationId`, parameter, header, status code, schema field and the
  constraints on it (`pattern`, `format`, `default`, `maximum`, and the
  rest). CI fails when the fingerprint and the contract disagree
  (`cmd/ochakai/frozenwire_test.go`). The prose in the contract is not part
  of the fingerprint, so the documentation can still improve.

  *What came before the freeze.*
  [0064](spec/rest-stability.md) closed the last batch of
  breaking changes, and the changelog entry says what a client does about
  each. An unrecognized query parameter became a 400 where it used to be
  ignored. `title` became optional, as OKF SPEC §4.1 always had it.
  `observed.generated.at` became the content's instant rather than the
  row's. A `type` may now contain `/`, which SPEC §4.1 and §11 require a
  consumer to tolerate. Earlier releases moved more: `0.13.0` moved the
  knowledge out of `/context`'s `hits`, and `0.14.0` moved seven keys out
  of `attrs` into envelope fields.
  [0075](spec/okf.md#バンドルとオブジェクト) gave each
  object one address, `/api/v1/bundle/{path}`, and removed the addresses it
  replaced (`/api/v1/knowledge/{id}`, `/api/v1/attachments/{id}/{name}`,
  `/api/v1/backlinks/{id}`, `/api/v1/export`) without deprecating them
  first. That will not happen again inside the core: its four operations
  are the addresses a client can rely on.

  *What the fingerprint does not show.* It cannot record which input gets
  which answer, because OpenAPI cannot express, for example, a
  `requestBody` that differs per address. Ten changes since the freeze have
  altered an answer. Only the eighth and the tenth moved a line of the
  fingerprint.

  1. **A `.md` path holds a concept and nothing else**
     ([0100](spec/okf.md)). A markdown
     document with no `type` became a 400 where it used to be stored as a
     file at that address. This was the first use of the second reason
     above: ochakai was writing bundles that fail the conformance
     conditions of OKF SPEC §11. The sixth change below reverses the 400.
  2. **`?history` answers JSON whatever the `Accept` says**
     ([0102](spec/addressing.md#一つのアドレス空間)). SPEC §9 defines
     one markdown history (`log.md`), and this address rendered a second
     one. The media type it dropped is shared with the concept export,
     which is why no line moved.
  3. **A plain GET answers the document**
     ([decision 0153](decisions/0153-serve-the-bundle-as-okf.md)). A
     concept's address answers its document rather than the JSON View, and
     a directory's address answers its `index.md`, because serving OKF
     means a `.md` address answers the document. The JSON is still there
     for a client that names `Accept: application/json`.
  4. **A PUT of the bundle-root `index.md` reads its frontmatter**
     (0.32.0, OKF v0.3, second reason). SPEC §8.1 requires a producer that
     regenerates `index.md` to keep the frontmatter. A root frontmatter
     that does not parse as a YAML mapping, or writes a key twice, is
     therefore a 400 where the frontmatter used to be ignored. The
     `index.md` ochakai writes always parses.
  5. **A single `tags` string is one tag** (0.32.0, OKF v0.3, second
     reason). SPEC §11.2 forbids splitting it at commas, so the same
     document answers `tags: ["sales, orders"]` where it used to answer
     two. ochakai itself always writes `tags` as a list.
  6. **A `.md` with no frontmatter or no `type` is stored as a file**
     ([decision 0162](decisions/0162-a-md-without-type-is-a-file.md)). The
     PUT answers 201 or 200 with a `File`, where it was the 400 of the
     first change. SPEC §3.2 now says such a file is not a concept and does
     not affect conformance, so the export carrying it conforms. A `GET`,
     `DELETE` or `?history` of that address answers for the file. A
     typeless body at an address a concept holds is a 409 `already_exists`
     rather than a 400, and so is a concept written where such a file sits:
     neither kind replaces the other. A frontmatter that does not parse
     stays a 400. The `requestBody`, the `View` / `File` answers and the
     409 were already declared.
  7. **An Attested Computation without `runtime` is written with an
     `Ochakai-Note`** instead of refused (decision 0162). SPEC §10.2 asks a
     consumer not to show it as attested, and does not ask it to reject it.
  8. **A status is kept as its producer wrote it**
     ([decision 0163](decisions/0163-a-status-is-the-producers-word.md)).
     SPEC §5.4 defines three values and says a consumer keeps any other,
     reads it as not stable and shows it raw. ochakai used to read it as
     `draft` and serve that. OKF sets no line, length or character limit on
     the value, and neither does ochakai
     ([decision 0166](decisions/0166-a-status-has-no-limit-okf-does-not-set.md)):
     a value spanning lines, one with surrounding space and a long one are
     kept exactly. The `Status` schema's `enum` is gone, with no `pattern`
     in its place; that is the line that moved. `status=retired` on
     `GET /api/v1/search` answers 200 where it used to answer 400, as does
     any other value a concept could carry. Only an empty value or one
     holding a NUL is still a 400. ochakai's own surfaces still write only
     the three values, so a client reading only what ochakai wrote sees no
     difference.
  9. **ochakai's own frontmatter keys take the `x-ochakai-` prefix** that
     SPEC §4.1 asks of a producer (0.33.0,
     [decision 0164](decisions/0164-ochakai-prefixes-its-own-keys.md)).
     These are `created_by`, `status_note`, `received`, and `via` /
     `producer` inside `generated` and `verified`. The old names are no
     longer read as ochakai's. A document read at a concept's address names
     the keys differently, a PUT carrying an unprefixed `status_note` keeps
     it as a producer key instead of setting the status note, and an export
     written by an earlier release no longer comes back `unchanged`. The
     migration renames the keys in the instance's own stored documents.
  10. **A type has no line, length or character limit**, because OKF v0.3
      §4.1 sets none
      ([decision 0167](decisions/0167-a-type-has-no-limit-okf-does-not-set.md)).
      The `Type` schema's one-line, 128-character `pattern` is gone; that
      is the line that moved. A PUT whose type spans lines or runs past 128
      bytes stores a concept where it was a 400, and an import stores such
      a `.md` as a concept rather than renaming it to `.markdown`. A quoted
      type keeps its surrounding space. `type=` on `GET /api/v1/search`
      takes any value a concept could carry. Two requests that used to
      succeed now answer 400: a `type=` filter that is empty or only
      whitespace, which matched nothing, and one holding a NUL, which the
      database cannot take. ochakai's own surfaces write the types somebody
      typed, so a client reading only what ochakai wrote sees no difference
      unless somebody wrote such a type.
- **The rest of `/api/v1` is unstable**: the ruling
  (`POST /api/v1/review/{id}`), the usage totals and outcome reports
  (`/api/v1/usage/{id}`), `stats`, `access`, `frontmatter`, `move`,
  `reembed` and `agent`
  ([0107](spec/rest-stability.md#凍結するのは-okf-のコアだけ)). A breaking
  change to them is marked **BREAKING** in the changelog, is stated in the
  area's [spec](spec/README.md), and ships in a minor release, as it does for MCP and the CLI. Each of
  them freezes when it stops moving, as its own recorded decision.
- **An error's sentence is unstable; its `code` is not.** Every error
  response carries both ([0083](spec/rest-stability.md#契約の書き方の規則)).
  `error` is a sentence for a person and may be reworded in any release.
  `code` is a closed vocabulary a client may branch on. Branch on the code,
  never on the prose. Before the code existed, the prose was the only thing
  separating the conditions that share 409 (`already_exists`,
  `not_deleted`) and the two that share 412 (a stale `If-Match`, and an
  occupied path under `If-None-Match: *`).

  **The vocabulary is closed at eleven words, and the freeze covers it.**
  It was twelve until `no_rejection` left for the fourth reason above. The
  enum is written into `components/responses/Error`, which the core
  operations reach, so it is a line of the fingerprint. A new code *moves*
  that line rather than adding one, so it is not one of the additions
  [0082](spec/rest-stability.md#凍結後も許される二つの追加) and
  [0101](spec/addressing.md#ディレクトリを読む) allow. It needs one of the
  four reasons above, like any other change to the core. `surface_test.go`
  requires that enum and the server's own list to be the same list, and
  every error response anywhere in the contract to draw from it. If you
  receive a code you do not recognize, treat the response as its status
  alone says.
- **MCP**: tool names, arguments, and which tools exist at all.
  `compile_sql` existed until `0.13.0` and does not now, and the five tools
  that said `knowledge` say `concept`. A tool a release renames answers
  only under its new name, and the CHANGELOG entry is marked **BREAKING**
  ([0152](spec/mcp-cli-stability.md)). An
  agent configured with the old name gets the protocol's unknown-tool
  error, and `tools/list` has the new name.
- **The CLI**: commands, flags, and the shape of what they print. There is
  no transition window here either: a renamed command is marked
  **BREAKING** in the CHANGELOG, as a tool is.
- **The stored data**: migrations run automatically at server start, and
  they are one-way. There is no downgrade path.

The OKF export format follows
[OKF v0.3](https://github.com/open-knowledge-format/open-knowledge-format),
so it changes when the spec does or when ochakai's reading of it does.
For example, `0.14.0` changed the key order in exported frontmatter, which
shows as a diff in anything that stores bundles in git.

**ochakai pins the spec by commit, not by version.** OKF v0.2 was published
on 2026-07-24 and changed a *normative* rule on 2026-08-21 without moving
its version. SPEC §5 had defined `stale_after`, `sources[].last_modified`
and `usage_window` as `YYYY-MM-DD` dates, and then fixed every
timestamp-valued key as "an ISO 8601 datetime with an explicit UTC offset".
Values that were valid stopped being valid, while the heading and the
filename still said v0.2, so the version string did not say which spec a
release was built against. v0.3 closes that gap: its §12 says a change to
released normative text needs a new version. The pin is still a commit,
because a sync with the spec diffs from one:

    OKF SPEC: open-knowledge-format/open-knowledge-format@527e81a
              (SPEC.md v0.3, released 2026-11-19; the project moved
              out of the GoogleCloudPlatform organization, and the
              v0.2 pin was GoogleCloudPlatform/open-knowledge-format@0b87c52)

v0.3 names two breaking changes, and ochakai already read both that way:

- A trust tier comes only from verifications at or after the content's last
  meaningful change (SPEC §5.3). ochakai's tier and export have done so
  since [0155](decisions/0155-export-the-verifications-that-stand.md).
- A path without a leading `/` resolves from the directory of the file that
  holds it (SPEC §6).

What changed in ochakai with this pin is in the changelog: the bundle-root
`index.md` keeps the frontmatter a producer wrote (SPEC §8.1), a single
`tags` string is one tag (SPEC §11.2), and `superseded_by` is a path field
(SPEC §5.4). ochakai followed §4.1's naming rule for producer keys later:
since 0.33.0 every key ochakai writes that OKF does not define starts with
`x-ochakai-`.

**Moving this pin is a change with a release note**, like any other entry
above. No test checks it, because the test would need to reach GitHub and
would fail whenever the network does. Drift is found when a sync reads the
spec and diffs from the pin.

## What you get instead of stability

Things will break. You will be told what did:

- **A renamed tool or command fails with an error.** It is gone in the
  release that renames it. The call gets the protocol's unknown-tool error
  or the CLI's unknown-command answer, and `tools/list` or `ochakai help`
  lists the new name
  ([0152](spec/mcp-cli-stability.md), which
  removed the one-release window 0088 had kept, because it was never used).
- **Every breaking change to MCP, the CLI or the stored shape is marked
  `BREAKING` in [the changelog](../CHANGELOG.md)**, with what an operator
  has to do about it: which migration runs, whether `updated_at` moves,
  whether re-embedding is needed, what a client reading the old shape must
  change.
- **Changes arrive in batches.** A minor release usually carries several at
  once, so upgrading means reading one changelog entry. `0.15.0` landed
  five design changes together, including the type-vocabulary realignment
  and two new deployment postures.
- **Every removal from MCP, the CLI or the stored shape is recorded** with
  why, and what to use instead. [0070](spec/declined.md) covers
  `compile_sql` and the OAuth connector. Features are removed when they are no longer
  worth keeping, as part of normal maintenance.
- **Your knowledge does not depend on any of this.** `ochakai export`
  writes an OKF bundle that another tool can read. That is the guarantee
  the project makes.

## Support

**Only the latest release is supported.** There is no support window, no
backporting, and no long-term branch. A fix ships in the next release, and
the way to get it is to upgrade. This applies to security fixes too, and it
is what [SECURITY.md](../SECURITY.md) means by "the latest release is the
supported version".

Releases before `0.9.0` are
[retracted](https://go.dev/ref/mod#go-mod-file-retract) in `go.mod` and
unsupported.

## Living with it

If you run ochakai, these practices make the changes manageable:

- **Pin a version.** The deploy guide pins an image tag rather than
  `:latest`, so a redeploy does not upgrade anything by accident.
- **Read the changelog before upgrading**, and read the whole entry. The
  breaking notes are written for someone about to upgrade.
- **Keep an export.** `ochakai export` is both your backup and your exit
  ([operating guide](guides/operating.md) (Japanese)).
- **Run the [golden query canary](guides/golden-query-canary.md)
  (Japanese) from CI**, so that you find out when the knowledge base no
  longer matches the data.
- **Upgrade the CLI with the server.** They are versioned together, and a
  client one minor behind may be reading a shape that moved.

## 1.0

1.0 is not scheduled. The first criterion for it has been met: the OKF core
is frozen, recorded in [0064](spec/rest-stability.md) and
scoped by [0107](spec/rest-stability.md#凍結するのは-okf-のコアだけ). The rest of
`/api/v1`, MCP, the CLI and the stored shape are not there yet, so the
policy at the top of this page still applies to them. When each of them
stops moving, that will be its own decision, recorded the same way.
