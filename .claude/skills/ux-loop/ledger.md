# Ledger

One entry per round, newest last. The numbers are what the loop is
judged by (SKILL.md step 6): per method, how many findings it proposed,
how many the person accepted, and how many were fixed. A method's
acceptance rate falling round after round is the signal to change or
drop it.

Methods: **signals** (step 1), **walk** (step 2: failures, guesses,
long ways), **mechanical** (`summary.md`), **judged** (step 3, kept at
two of three).

```
## YYYY-MM-DD

tasks: reader-finds-metric ✓ 3/3 · curator-clears-a-draft ✗ at step 3 (guessed) · …

| method | proposed | accepted | fixed | needs a real case |
|---|---|---|---|---|
| signals | | | | |
| walk | | | | |
| mechanical | | | | |
| judged | | | | |

PRs: #…
notes: what to change about the loop itself, if anything
```

## 2026-11-30

signal: the owner — "the design looks too LLM-generated, and is vaguely
hard to use". Added rubric V1–V4 from it.

tasks: reader-finds-metric ✓ 3/3 (a 検索 tab and a 検索 button shared a
name) · reader-reads-the-insight ✓ 2/2 · curator-clears-a-draft ✗ at
step 3 (検証 hidden in the ⋯ menu) · curator-rejects-with-a-reason not
walked (a ruling: the harness refuses it, rightly) ·
curator-handles-a-failure ✓ 3/3

| method | proposed | accepted | fixed | needs a real case |
|---|---|---|---|---|
| signals | 1 | 1 | 1 | 0 |
| walk | 3 | 3 | 3 | 0 |
| mechanical | 0 | 0 | 0 | 0 |
| judged | 20 | 20 | 19 | 0 |

judged: 75 raw findings from three evaluators, 20 kept at two of three.
One kept finding (20, the review chart has no name) was false: walk.mjs
dropped Chrome's `image` role from the outline, and all three
evaluators believed the outline. Two more the evaluators raised were
left as the owner's call because they are deliberate (English type
names and `frontmatter` in the page; the editor's two panes).

PRs: #1024 #1025 #1026 #1027 #1028 #1029 #1030 #1031 #1032 #1033 #1034
#1035 (fixes), #1023 (the loop, walk.mjs's image role).

notes:
- The mechanical list was not triaged: under 12px fired on the page's
  base small size at every stop, and under 24px on every tree row.
  Either raise the bar to what a person would act on or drop them.
- Ruling steps (検証, 却下) are the person's. Write them in the task as
  the person's step and walk around them.
- An evaluator trusts the outline over the screenshot. A harness defect
  becomes a confident finding, so a finding about a missing name gets
  one look in the browser before it reaches the table.

## 2026-12-01

signal: the owner, after merging round 1 — check again whether it is
clean, consistent, and good Japanese.

walk: nine stops on the merged build (main + #1026 + #1028), both
widths. Lists, the review page, bodies and the narrow layout held; what
still read as generated was the concept page's title row, the emoji
left in the tree, provenance and palette, and the editor's boxed groups
and key-suffixed labels.

copy audit (new this round): one evaluator read every visible string
against CONTRIBUTING.md's rules, findings spot-checked against the code.

| method | proposed | accepted | fixed | needs a real case |
|---|---|---|---|---|
| signals | 1 | 1 | 1 | 0 |
| walk | 3 | 3 | 3 | 0 |
| mechanical | 0 | 0 | 0 | 0 |
| copy audit | 25 | 22 | 22 | 0 |

owner's decisions: type names stay English; 検証済みクエリ goes, so 検証済み
names only the tier; the brand's 🍵 stays.

PRs: #1036 (one word for one thing), #1037 (title row), #1038 (emoji),
#1039 (editor), stacked on #1028 ← #1026.

notes:
- A copy audit that reads the strings, not the screens, found most of
  this round's work; make it a standing step of the judged pass.
- The fixes from round 1 introduced two of round 2's findings (検証する
  against the 体言止め rule; 状態 against ステータス). Check new copy
  against CONTRIBUTING.md before opening a PR, not in the next round.
- Left for a later round: the review page's ループの数 / いまの姿
  labels, and a row's 取得 count reading 直近 90 日 under a 30-day period.
- Stacking PRs that touch the same lines avoided the conflicts round 1
  left for the owner to hand back.

## 2026-12-01 (round 3)

signal: none from users — no open UI issue on GitHub. The round started
from what round 2 left (the review page's labels and its 90-day line)
and from the tasks not yet walked.

tasks: writer-adds-a-term ✓ up to 作成 (not pressed) · reader-on-a-phone
✓ (one body drew raw `**`) · curator-finds-stale ✓ 2/2. Nothing on the
screens read as generated any more.

| method | proposed | accepted | fixed | needs a real case |
|---|---|---|---|---|
| signals | 0 | 0 | 0 | 0 |
| walk | 2 | 2 | 2 | 0 |
| mechanical | 0 | 0 | 0 | 0 |
| copy audit | 30 | 28 | 28 | 0 |

owner's decisions: a dialog's confirming button keeps 〜する (now a row
in CONTRIBUTING.md's table); the access page keeps OCHAKAI_ADMINS.

PRs: #1041 (emphasis around code, パス required, the emoji table), #1042
(review page), #1043 (terms and register).

notes:
- copy.test.js rejected one of the audit's proposals (two English words
  in prose). The audit proposes; the repository's own checks still
  decide.
- The walk's two misses were the harness's: a label renamed in round 2
  (パス) and an unsaved-edit dialog the walk ran into by navigating away.
  A task that types into the editor ends there.
- With no user signal, the loop is now polishing its own earlier output.
  The next round should wait for one.

## 2026-12-16 (round 4)

signal: the owner — survey comparable software (ochakai's and its web
UI's) and reach the quality of a page a UI/UX designer worked on. New
this round: two research passes before the walk, one on comparable
products (Guru, Notion verified pages, Atlan, Alation, Snowflake
verified queries, Genie, Hex, dbt Catalog, Quollio, COMETA) and one on
design-system guidance (DADS, SmartHR, Radix, Linear, Geist). The second
became eleven extra checks (D1–D11) handed to the evaluators beside the
rubric.

tasks: reader-finds-metric ✓ 3/3 (but the tier was not visible — the
success condition failed silently) · reader-reads-the-insight ✓ 2/2 ·
curator-clears-a-draft ✓ up to 検証 · curator-finds-stale ✓ 2/2 ·
writer-adds-a-term ✓ up to 作成 · reader-on-a-phone ✓ ·
curator-handles-a-failure not walked (nothing reported in the demo
load).

| method | proposed | accepted | fixed | needs a real case |
|---|---|---|---|---|
| signals | 1 | 1 | 1 | 0 |
| walk | 1 | 1 | 1 | 0 |
| mechanical | 0 | 0 | 0 | 0 |
| judged | 21 | 21 | 17 | 3 |

judged: 84 raw findings from three evaluators, 21 kept at two of three,
one dropped after a look (the sidebar "ending" at 900px is the
full-page capture of a sticky element). The owner accepted all 21 and
reversed two earlier decisions: no mark for unverified, and English type
names. Left as they were, with the reasons in #1077: the editor's two
panes and the tabs wrapping on a phone. Waiting on a real case: type
inferred from the path, ruling buttons on queue rows (the spec rules
them out), recent items on the home page.

PRs: #1073 (tier everywhere, verify asks first) ← #1074 (lists, filters,
tree, Japanese type names) ← #1075 (line length, home) ← #1076 (review
tabs, stale days) ← #1077 (editor actions).

notes:
- The design-guidance checks (D1–D11) gave the evaluators numbers to
  hold the page to, and most of the kept findings cite one. Keep them
  next to the rubric if the next round agrees.
- Three walk misses were the harness's or the step writer's: a
  full-width ＋ typed as a half-width +, a tab named 「期限切れ 1」 typed
  without its space, and a walk run from the wrong directory reading a
  stale stop. Copy a name from the outline; never retype it.
- The mechanical list now flags the filter chips' visually hidden
  checkboxes (1×1). The label is the target; walk.mjs should measure the
  label, not the input.
- Nothing here came from a person who uses the page. The next round
  should wait for one.

## 2026-12-17 (round 5)

signal: the owner, the same ask as round 4 — survey comparable software
and reach a designer's quality, the web UI first. Two research passes
again, on what round 4 had not covered: Japanese typesetting and tokens
(DADS, ics.media's 2026 font-family guidance, SmartHR, Radix) and
products with recent redesigns (DataHub, Collate, Secoda, Coalesce,
esa, Mintlify, GitBook, Stripe docs).

tasks: the tour (home, search, concept, review, new, directory) at both
widths, plus metrics/revenue and insights/why-revenue-falls.
reader-finds-metric would have failed on the directory path: the
directory page drew every row as `unverified`, a verified one included.

| method | proposed | accepted | fixed | needs a real case |
|---|---|---|---|---|
| signals | 1 | 1 | 1 | 0 |
| walk | 6 | — | 6 | 0 |
| mechanical | 1 | — | 1 | 0 |
| research | 12 | — | 4 | 0 |

No three-evaluator pass this round: the findings came from reading the
walk's stops against the two research reports. Accepted is blank
because the PRs are the triage. Each is one theme the owner can take
or decline.

walk: the directory listing had no tier (P1, severity 4; the wire
carried none, and the page turned the absence into `unverified`), a
table's first column split 受注点数 across two lines, body headings only
1.15× the body text, an empty third of the pane beside every long body,
a loading panel that looked like an empty one, and tabs as loud as the
document's first line.
mechanical: text under 12px at every stop. Twenty-two font sizes
became eight tokens, and it is now 0.
research, taken: one type scale, phrase-boundary breaking, the outline
in a right column (Mintlify, GitBook), skeletons (DataHub, GitBook).
research, left for a later round or a real case: who ruled and when
beside the tier (Tableau, Coalesce), draft titles greyed as esa does WIP
(it would mute the rows a curator is there for), a metadata column on
the concept page (DataHub, Coalesce), a header strip on SQL blocks,
empty tabs collapsed to one line, relative dates in the Japanese
convention.

PRs: #1078 (a listing says its tier: store, wire, page) and the stack
#1079 (type scale) ← #1080 (outline column) ← #1081 (loading) ← #1082
(header and rows).

notes:
- The P1 defect was found by looking at one stop beside another, the
  directory row against the same concept's page. Neither stop alone
  showed anything wrong. A task that reaches one concept by two paths
  would catch this class of defect. Add one.
- `word-break: auto-phrase` on every table cell made a five-column
  table worse: a phrase is then the narrowest a cell can get. Look at a
  wide table before applying a typesetting rule to all cells.
- smoke.mjs writes. Run against the walk's database, it took
  metrics/revenue out of human-reviewed (an edit after the verify).
  Reload the database before walking again.
- The research report's twenty screenshot checks (D1–D20: one scale,
  two weights, one accent, badges of one height, tabular figures, …)
  overlap round 4's D1–D11. If the next round agrees, merge them into
  rubric.md as one list rather than keeping two lists beside it.

## 2026-12-29 (round 6)

signal: the owner, after rounds 1–5 and the redesign that followed them:
the page *still* reads as AI-made, in its Japanese and in its design.
The method was left open and up to eight hours given to it. Four
research passes: what designers name as the tells of generated pages,
what makes Japanese read as generated, how design systems lay out the
same screens (lists, records, filters, empty states), and home pages
people hold up as good.

tasks: the tour at both widths, plus the concept, review, access and
edit pages at eight widths from 320 to 1030px, with doubled text and
with higher contrast.

| method | proposed | accepted | fixed | needs a real case |
|---|---|---|---|---|
| signals | 1 | 1 | 1 | 0 |
| research | 4 reports | — | the redesign | 0 |
| blind critique | 3 rounds | — | most | 0 |
| mechanical | 1 | — | 1 | 0 |

Accepted is blank because the PR is the triage.

What the diagnosis was: composition, not colour or spacing. A home page
that greeted instead of listing, rounded panels inside a tinted ground,
pills, bold everywhere, twenty filters before the first result, tiles
of numbers, and a paragraph explaining each. Rounds 4 and 5 had tuned
the tokens of that page; the page was the problem.

mechanical: the editor's document box had no accessible name. It had
been in `summary.md` since the box was written.

notes:
- **Start from the content's shape.** A list of forty things wants rows
  in columns, a definition wants a text column with its record beside
  it, a home page over a tree wants an index. Deciding that first made
  most of the token questions go away.
- **The one who made it does not judge it.** The critic was given
  pictures only, old and new unlabelled, and asked which one a person
  had designed and why. It named things the maker had stopped seeing.
  Three rounds; the third found little.
- **The copy problem was word choice.** The rule asking for ordinary
  words had been applied to words the readers use at work, so 権限
  became できること and 参照回数 became 使われた数. CONTRIBUTING.md now
  says ordinary *in that work*. Ending forms and dashes, which the
  checks look for, were a smaller part of it.
- Setting the root font size from a script does not move `em` media
  queries, so an overflow seen that way is an artefact. A 640px
  viewport is what 200% zoom at 1280px amounts to.
- Nothing here came from a person who uses the page, for the third
  round running. Two or three data people reading the home, review and
  concept pages would be worth more than a seventh round.
