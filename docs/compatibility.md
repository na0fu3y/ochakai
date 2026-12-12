# Compatibility and support

The short version, so nobody has to infer it:

> **The OKF core of REST is frozen at `/api/v1`**: the bundle round trip
> — `GET`/`PUT`/`DELETE /api/v1/bundle/{path}` — and `GET
> /api/v1/search`. Everything else is still unstable while the major
> version is 0: the rest of `/api/v1`, MCP, the CLI and the stored shape
> may all change in a minor release. **Nothing gets a window** — an MCP
> tool or a CLI command a release renames stops answering under its old
> spelling in that release, and the CHANGELOG marks it **BREAKING**
> ([0152](design/0152-a-rename-at-0x-is-announced-not-bridged.md)). Only
> the latest release is supported. Four things can still break the core
> — a security defect, output that does not conform to OKF
> ([0100](design/0100-md-is-how-a-concept-is-spelled.md)), folding
> away a second spelling of something OKF already defines
> ([0102](design/0102-one-history-in-one-spelling.md)), and a field left
> behind by a capability that was withdrawn
> ([0135](design/0135-a-rejection-is-a-deletion.md)) — though a *new
> field in a response* and a *new optional query parameter* were never
> breaks, and are allowed
> ([0082](design/0082-what-the-freeze-holds-still.md),
> [0101](design/0101-a-level-can-be-walked.md)).

That is the actual policy, not a disclaimer. If you are deciding whether
to build on ochakai, decide against *this*, not against what "SemVer"
usually implies at 0.x.

**The fourth reason is new, and it is a real break rather than a
reading.** [0135](design/0135-a-rejection-is-a-deletion.md) withdrew the
ability to reject a concept as a live ruling — a rejection is a deletion
now — and took the frozen shapes that ability had left behind with it:
`GET /api/v1/search`'s `rejected` parameter, `Summary.rejected`,
`Observed.rejection`, and the `no_rejection` error code. All four could
have stayed, answering `false`, absent, and the empty set forever; the
freeze was kept for the client's sake, and a field whose value can never
vary again keeps telling that client something is still there. A client
reading any of the four breaks on that release, and the changelog marks
it **BREAKING**. The reason is narrow on purpose: it reaches a frozen
line only when the capability behind it is gone, never to tidy one up.

**The core is narrower than the freeze first announced, and that is a
retraction, not a reinterpretation.** From 2026-08-02
([0064](design/0064-rest-stops-at-api-v1.md)) to this release, this page
said all of `/api/v1` was frozen.
[0107](design/0107-the-freeze-holds-the-okf-core.md) records why the
scope moved — the promise the project actually makes is the OKF bundle
and the way in to it, and the freeze had frozen whatever the
implementation happened to carry that day — and why it will not move
again: **the core can only ever widen.** An operation outside it freezes
when it stops moving, as its own recorded decision, which is the same
regime MCP, the CLI and the stored shape were already under.

## What "unstable" covers

Everything a client can touch, except the core below that no longer
moves:

- **The OKF core of REST is frozen** — the four operations the top of
  this page names ([0107](design/0107-the-freeze-holds-the-okf-core.md)).
  [0064](design/0064-rest-stops-at-api-v1.md) closed
  the last batch of breaking changes — an unrecognized query parameter is
  now a 400 naming it rather than a silent no-op, which is what makes it
  safe to add one later without breaking a client that predates it. On
  that same footing, [0082](design/0082-what-the-freeze-holds-still.md)
  says what the freeze was never holding still: a property *added* to a
  schema that only ever travels in a response, which a client that
  predates it ignores. What stays frozen is every core address,
  everything a client sends to one, and every removal, rename, retype or
  requiredness change in what it receives back. That
  batch is also where the last *value* changes had to go, because a
  response's shape is what a validating client holds: `title` became
  optional the way OKF SPEC §4.1 always had it,
  `observed.generated.at` became the content's instant rather than the
  row's, and a `type` may now contain `/`, which SPEC §4.1 and §11
  require a consumer to tolerate. The changelog entry says what a client
  does about each. Before
  the freeze, REST moved the same way everything else did: `0.13.0` moved
  the knowledge out of `/context`'s `hits`; `0.14.0` moved seven keys out
  of `attrs` into envelope fields; the largest move,
  [0075](design/0075-the-bundle-is-the-address-space.md) §4's fold, left an object
  with one address — `/api/v1/bundle/{path}` — and removed the second
  spellings it replaced (`/api/v1/knowledge/{id}`,
  `/api/v1/attachments/{id}/{name}`, `/api/v1/backlinks/{id}`,
  `/api/v1/export`) rather than deprecating them. That history does not
  repeat inside the core: its four operations are the address list a
  client can hold onto. **The freeze is checked, not promised.**
  [api/openapi.frozen.txt](../api/openapi.frozen.txt) is a fingerprint of
  everything the core lets a client observe — every core operation and its
  `operationId`, parameter, header, status code, schema field and the
  constraints on it (`pattern`, `format`, `default`, `maximum`, and the
  rest) — and CI fails when the two disagree
  (`cmd/ochakai/frozenwire_test.go`), so a rename that keeps every count
  still cannot land quietly. Prose is deliberately outside it: the
  documentation in the contract stays free to improve, and so is an
  **optional query parameter**: 0064 §2 made an unrecognized key a 400
  expressly so one could be added later, and
  [0101](design/0101-a-level-can-be-walked.md) §5 finished writing that
  down on the request side — the first one added is `cursor`, which walks
  a directory listing past the 1000-row page instead of ending at
  `truncated: true`. A caller that does not send it reads the same answer
  it read before. **What the
  fingerprint cannot hold is which input gets which answer**, and
  [0100](design/0100-md-is-how-a-concept-is-spelled.md) is the first change
  to land in that gap: a `.md` path now holds a concept and nothing else,
  so a markdown document with no `type` is a 400 where it used to be
  stored as a file at that address — a request that used to succeed and
  now does not, with **no line of the fingerprint moving**, because
  OpenAPI cannot spell a `requestBody` that differs per address. It is
  also the first use of the second reason the freeze may be broken:
  ochakai was writing bundles that fail OKF SPEC §11's conformance
  conditions, and the export is the guarantee this project actually
  makes. The second change in that gap is
  [0102](design/0102-one-history-in-one-spelling.md): `?history` answers
  JSON whatever the `Accept` says, because SPEC §9 defines one markdown
  history (`log.md`) and this address rendered a second one — again with
  no fingerprint line moving, since the media type it drops is shared with
  the concept export. The third is
  [decision 0153](decisions/0153-serve-the-bundle-as-okf.md): a plain GET
  of a concept's address answers the document rather than the JSON View,
  and a directory's address answers its `index.md` — a `.md` address that
  answers something other than the document is not serving OKF, and the
  JSON is still there for a client that names `Accept: application/json`.
  The fourth and fifth came with OKF v0.3 (0.32.0), both on the same
  second reason. A PUT of the bundle-root `index.md` reads its
  frontmatter now, because SPEC §8.1 requires a producer that
  regenerates `index.md` to keep it — so a root frontmatter that does
  not parse as a YAML mapping, or writes a key twice, is a 400 where the
  frontmatter used to be ignored. And a single `tags` string is one tag
  (SPEC §11.2 forbids splitting it at commas), so the same document
  answers `tags: ["sales, orders"]` where it used to answer two. Neither
  moves a line of the fingerprint, and ochakai never writes either
  shape itself: its own index.md parses and its own `tags` is a list.
  The sixth and seventh are the same OKF v0.3 reading, in the opposite
  direction: requests that used to answer 400 now succeed
  ([decision 0162](decisions/0162-a-md-without-type-is-a-file.md)). A
  PUT of a `.md` with no frontmatter or no `type` stores a markdown file
  at that address and answers 201 or 200 with a `File`, where it was the
  400 0100 introduced — SPEC §3.2 now says such a file is not a concept
  and does not affect conformance, so the export carrying it conforms,
  and a `GET`, `DELETE` or `?history` of that address answers for the
  file. The one such request whose failure changes shape is a typeless
  body at an address a concept holds: it is a 409 `already_exists`
  rather than a 400, and so is a concept written where such a file
  sits — neither kind replaces the other. A frontmatter that does not
  parse stays a 400. And an Attested Computation without `runtime` is
  written with an `Ochakai-Note` instead of refused, because SPEC §10.2
  asks a consumer not to show it as attested, not to reject it. No line
  of the fingerprint moves for either: the `requestBody`, the `View` /
  `File` answers and the 409 were already declared.
  The eighth is on the same reason and does move a line: a status is
  kept as its producer wrote it
  ([decision 0163](decisions/0163-a-status-is-the-producers-word.md)).
  SPEC §5.4 defines three values and says a consumer keeps any other,
  reads it as not stable and shows it raw, where ochakai read it as
  `draft` and served that. OKF sets no line, length or character limit
  on the value, and neither does ochakai
  ([decision 0166](decisions/0166-a-status-has-no-limit-okf-does-not-set.md)):
  a value spanning lines, one with surrounding space and a long one are
  kept exactly. So the `Status` schema's `enum` goes, with no `pattern`
  in its place — the fingerprint line that moved — and
  `status=retired` on `GET /api/v1/search` answers 200 where it used to
  answer 400, as does any other value a concept could carry; only an
  empty value or one holding a NUL is still a 400. ochakai's own
  surfaces still write only the three values, so a client reading only
  what ochakai wrote sees no difference.
  The ninth is
  [decision 0164](decisions/0164-ochakai-prefixes-its-own-keys.md)
  (0.33.0): ochakai's own frontmatter keys take the `x-ochakai-` prefix
  SPEC §4.1 asks of a producer — `created_by`, `status_note`,
  `received`, and `via` / `producer` inside `generated` and `verified`
  — and the old names are no longer read as ochakai's. A document read
  at a concept's address names the keys differently, a PUT carrying an
  unprefixed `status_note` keeps it as a producer key instead of
  setting the status note, and an export written by an earlier release
  no longer comes back `unchanged`. No fingerprint line moves; the
  migration renames the instance's own stored documents.
  The tenth is the eighth's reading applied to the type, and moves a
  line too: OKF v0.3 §4.1 sets no line, length or character limit on
  a type, and neither does ochakai
  ([decision 0167](decisions/0167-a-type-has-no-limit-okf-does-not-set.md)).
  The `Type` schema's one-line, 128-character `pattern` goes — the
  fingerprint line that moved — so a PUT whose type spans lines or runs
  past 128 bytes stores a concept where it was a 400 (and an import
  stores such a `.md` as a concept rather than renaming it to
  `.markdown`), a quoted type keeps its surrounding space, and
  `type=` on `GET /api/v1/search` takes any value a concept could
  carry. Two requests that used to succeed now answer 400: a `type=`
  filter that is empty or only whitespace, which matched nothing, and
  one holding a NUL, which reached the database as a value it cannot
  take. ochakai's own surfaces write the
  types somebody typed, so a client reading only what ochakai wrote sees
  no difference unless somebody wrote such a type.
- **The rest of `/api/v1` is unstable** — the ruling
  (`POST /api/v1/review/{id}`), the usage totals and outcome reports
  (`/api/v1/usage/{id}`), `stats`, `move` and `reembed`
  ([0107](design/0107-the-freeze-holds-the-okf-core.md)). They move the
  way MCP and the CLI move: a breaking change is marked **BREAKING** in
  the changelog, carries a design record, and ships in a minor release.
  Each of them freezes when it stops moving, as its own recorded
  decision — the regime the 1.0 section below already applied to every
  other unstable surface.
- **An error's sentence is unstable; its `code` is not.** Every error
  response carries both ([0083](design/0083-an-error-carries-a-code.md)):
  `error` is a sentence for a person and may be reworded in any release,
  and `code` is a closed vocabulary a client may branch on. Branch on the
  code, never on the prose — the prose was the only thing separating
  the conditions that share 409 (`already_exists`, `not_deleted`) and
  the two that share 412 (a stale `If-Match`, and an occupied path under
  `If-None-Match: *`), which is what made a string match the only way to
  tell them apart and this policy's permission to reword them a trap.
  **The vocabulary is closed at eleven words, and the freeze holds it
  there** (it was twelve until `no_rejection` left with the capability
  behind it, the fourth reason above) — the enum is written
  into `components/responses/Error`, which the core operations reach, so
  it is a line of the fingerprint, and a thirteenth code *moves* that
  line rather than adding one, which is not what
  [0082](design/0082-what-the-freeze-holds-still.md) and
  [0101](design/0101-a-level-can-be-walked.md) left outside the freeze.
  Nor is there a way in through a side door: `surface_test.go` requires
  that enum and the server's own list to be the same list, and every
  error response anywhere in the contract to draw from it. A twelfth
  code needs one of the reasons above, the way any other change to
  the core does. Treat an unrecognized code as the status alone would be
  treated anyway — that costs nothing until the day one of those three
  lands.
- **MCP** — tool names, arguments, and which tools exist at all.
  `compile_sql` existed until `0.13.0` and does not now, and the five
  tools that said `knowledge` say `concept`. A tool a release renames
  answers only under its new name, and the CHANGELOG entry is marked
  **BREAKING** ([0152](design/0152-a-rename-at-0x-is-announced-not-bridged.md)).
  An agent configured with the old name gets the protocol's unknown-tool
  error; `tools/list` names what to call instead.
- **The CLI** — commands, flags, and the shape of what they print. None
  of them has a window: a renamed command is **BREAKING** in the
  CHANGELOG the way a tool is.
- **The stored data** — migrations run automatically at server start, and
  they are one-way. There is no downgrade path.

The OKF export format is the one part with an external anchor: it follows
[OKF v0.3](https://github.com/open-knowledge-format/open-knowledge-format),
so it changes when the spec does or when ochakai's reading of it does —
`0.14.0` changed the key order in exported frontmatter, which is a diff in
anything that stores bundles in git.

**The anchor is a commit, not a version string.** OKF v0.2 was published
on 2026-07-24 and changed a *normative* rule on 2026-08-21 without moving
its version: SPEC §5 had defined `stale_after`,
`sources[].last_modified` and `usage_window` as `YYYY-MM-DD` dates, and
then fixed every timestamp-valued key as "an ISO 8601 datetime with an
explicit UTC offset". Values that were valid stopped being valid, and
both the heading and the filename still said v0.2, so a version string
could not say which spec a release was built against. v0.3 closes that
gap — its §12 says a change to released normative text needs a new
version — and the pin stays a commit anyway, because a commit is what a
sync diffs from:

    OKF SPEC: open-knowledge-format/open-knowledge-format@527e81a
              (SPEC.md v0.3, released 2026-11-19; the project moved
              out of the GoogleCloudPlatform organization, and the
              v0.2 pin was GoogleCloudPlatform/open-knowledge-format@0b87c52)

v0.3 names two breaking changes, and ochakai already read both ways:
a trust tier comes only from verifications at or after the content's
last meaningful change (SPEC §5.3; ochakai's tier and export have done
so since [0155](decisions/0155-export-the-verifications-that-stand.md)),
and a path without a leading `/` resolves from the directory of the file
that holds it (SPEC §6). What moved with this pin is in the changelog:
the bundle-root `index.md` keeps the frontmatter a producer wrote
(SPEC §8.1), a single `tags` string is one tag (SPEC §11.2), and
`superseded_by` is a path field (SPEC §5.4). Following §4.1's naming
rule for producer keys came after it: since 0.33.0 every key ochakai
writes that OKF does not define starts with `x-ochakai-`.

**Moving this line is a change with a release note**, the same as any
other entry above. It is prose rather than a check: verifying it means
reaching GitHub, and a test that fails when a network is unavailable
teaches people to ignore it. What catches a drift is a sync that reads
the spec, and the pin is what tells that sync where to diff from.

## What you get instead of stability

Not a promise that nothing breaks. A promise that you are told what did:

- **A rename fails loudly rather than quietly.** A tool or command a
  release renames is gone in that release: the call gets the protocol's
  unknown-tool error or the CLI's unknown-command answer, and the list of
  what exists (`tools/list`, `ochakai help`) names what to call instead
  ([0152](design/0152-a-rename-at-0x-is-announced-not-bridged.md) — the
  one-release window 0088 kept was never used and is gone).
- **Every breaking change to MCP, the CLI or the stored shape is marked
  `BREAKING` in [the changelog](../CHANGELOG.md)**, with what an operator has
  to do about it — which migration runs, whether `updated_at` moves, whether
  re-embedding is needed, what a client reading the old shape must change.
- **Changes arrive in batches.** A minor release usually carries several
  at once rather than trickling them out, so upgrading is one reading of
  one changelog entry rather than a standing tax. `0.15.0` landed five
  design records together, including the type-vocabulary realignment and
  two new deployment postures.
- **Every removal from MCP, the CLI or the stored shape has a design record**
  that says why, and what to use instead. `compile_sql` went with
  [0070](design/0070-what-was-retired-and-why.md) §3, the OAuth connector with
  the same record's §2. Features are removed when
  they stop earning their place, and that is treated as maintenance rather than
  as a failure.
- **Your knowledge outlives any of it.** `ochakai export` writes an OKF
  bundle that another tool can read, which is the guarantee the project
  actually makes.

## Support

**Only the latest release.** There is no support window, no backporting,
and no long-term branch: a fix ships in the next release, and the way to
get it is to upgrade. This is also what
[SECURITY.md](../SECURITY.md) means by "the latest release is the
supported version" — it applies to security fixes too.

Releases before `0.9.0` are
[retracted](https://go.dev/ref/mod#go-mod-file-retract) in `go.mod` and
unsupported.

## Living with it

If you are running ochakai anyway — and the project is used this way — the
practices that make an unstable dependency survivable:

- **Pin a version.** The deploy guide pins an image tag rather than
  `:latest`, so a redeploy is a decision and an upgrade is a separate one.
- **Read the changelog before upgrading**, and read the whole entry: the
  breaking notes are written for the person doing exactly that.
- **Keep an export.** `ochakai export` is both your backup and your exit
  ([operating guide](guides/operating.md) (Japanese)).
- **Run the [golden query canary](guides/golden-query-canary.md)
  (Japanese) from CI**, so a knowledge base that quietly stopped matching
  reality says so without waiting for someone to notice.
- **Upgrade the CLI with the server.** They are versioned together, and a
  client one minor behind may be reading a shape that moved.

## 1.0

Still not scheduled, but no longer "no criteria have been set" — the OKF
core reaching a frozen state is the first criterion actually met,
recorded in [0064](design/0064-rest-stops-at-api-v1.md) and scoped by
[0107](design/0107-the-freeze-holds-the-okf-core.md). The rest of
`/api/v1`, MCP, the CLI and the stored shape are not there yet, so the
paragraph at the top of this page still applies to them. When each of
the rest stops moving, that will be its own decision, recorded the same
way.
