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
