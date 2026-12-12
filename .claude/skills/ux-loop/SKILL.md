---
name: ux-loop
description: Run one round of the web UI's UX improvement loop — gather what real users said, walk the page as a reader with walk.mjs, have LLM evaluators find problems against a fixed rubric, let the person triage, fix what they accept, and record the round in the ledger. Use when asked to improve, review or polish the web UI's UX, usability, accessibility or Japanese copy.
---

# The web UI's UX loop

The web UI is the one surface a non-contributor reads whole, and people
use it. This loop finds what is in their way, and keeps a count of
whether finding it that way was worth it. The shape follows what the
research says LLMs are and are not good at — [evidence.md](evidence.md)
has the numbers and the sources; the rules below are where each one
landed.

**What an LLM finds is a proposal, never a ruling.** An LLM heuristic
evaluator agrees with experts about half the time and invents issues
the rest (evidence §1); an LLM walking a page is more competent than the
people it stands in for, and misses most of the places they stumble
(§2). So every finding carries evidence a person can check in seconds,
the person decides what is fixed, and the evaluator never fixes its own
findings unreviewed. This is P1's shape applied to the page: the
machine raises candidates, a person rules.

## A round

### 0. Stand it up

A throwaway database holding `examples/demo` and nothing else, the
server, and `ochakai ui` in front — the same stack the smoke uses
(CONTRIBUTING.md, *The web UI's tests*). Pick free ports: 8080 is the
dogfood instance, and other things on a laptop listen on the rest.

**Ask the person to load it**, because the checked-in deny list keeps
an agent session off the CLI's write commands and a walk is only worth
reading on a base with something in it:

```sh
ochakai import examples/demo
ochakai verify metrics/revenue
ochakai report computations/monthly-revenue failed --note "先週のレポートと数字が合わない"
```

The verify gives the review page its trend, the report fills the
re-verification feed — the same setup as the screenshot recipe
(CONTRIBUTING.md, *Web UI screenshots*).

### 1. Start from what real people said

Real signals outrank every synthetic method when choosing what to look
at (§4). Collect what exists — there is no telemetry in the page and
this loop does not add any (an analytics beacon is a surface and a data
flow, and goes through docs/surface.md's three questions like anything
else):

- GitHub issues and discussions that touch the UI
  (`gh issue list --search "ui OR 画面 OR web" --state all`).
- What the person has heard from users directly — ask them.
- A deployment's own numbers, if the person can read one: `stats`
  misses (questions nobody could answer), review-queue lengths that
  never fall, 👎 on 問う.

Have an LLM cluster the text into themes, **every theme quoting its
sources verbatim**; the person merges and names them. Each theme
becomes a task in step 2, or picks one from [tasks.md](tasks.md). With
no signal at all, run the tasks marked *core*.

### 2. Walk the tasks blind

A task is a persona, a goal, a success condition and the shortest path
([tasks.md](tasks.md)). Drive it with
`internal/webui/jstest/walk.mjs`, writing steps the way the persona
would act — by the names on the screen, never by selector:

```sh
node internal/webui/jstest/walk.mjs http://127.0.0.1:8198 task.json /tmp/ux/<task>
```

**Do not read `internal/webui/static/` before or during the walk.** An
evaluator that knows the code knows where the button is; the persona
does not. Decide each next step only from the last stop's `.png` and
`.txt` (cognitive walkthrough: will they know what to do, will they see
the control, will they connect it to their goal, will they know it
worked). Append the step and re-run — each run replays from a fresh
page. Record per task: reached or not, steps taken against the shortest
path, and every step where the choice was a guess. Walks with a history
of what came before agree with real users far more than isolated
screens do (§2), so keep a task's stops together.

Rulings are the person's, here as everywhere: an agent session cannot
press 検証 or 却下, and the harness refuses it. Walk up to the ruling,
take the stop, and leave the step itself to the person.

An agent that succeeds proves little — it is more competent than the
people it imitates. **What counts is where it failed, guessed, or took
the long way**, and a step that could not be written because nothing on
screen had a usable name.

`walk.mjs` with no steps file tours the top-level routes; use it for a
quick look after a change.

### 3. Evaluate against the rubric

Every stop gets two kinds of reading:

- **Mechanical**, already done: `summary.md` lists overflow, controls
  without an accessible name, targets under 24 px, text under 12 px and
  console errors, once each. These need no judgement and no vote.
- **Judged**, against [rubric.md](rubric.md): binary checks, not
  abstract heuristics — models do markedly better with explicit criteria
  (§1, §5). Run **three independent evaluators** (subagents, each given
  the rubric and the stops but not each other's output) and keep a
  finding only when **two of the three** report it. Each finding names
  the stop file, the element as the outline names it, where on the
  screenshot it is, the rubric check it fails, and a severity 0–4. A
  finding without locatable evidence is dropped, not argued. A finding
that something has no name gets one look in the browser first: the
evaluators trust the outline, so a defect in `walk.mjs` comes back as a
confident finding (round 1's chart).

Japanese copy is held by `copy.test.js` and the rules in CONTRIBUTING.md
(*The web UI's Japanese*). The judged pass only asks what a test cannot:
is it clear, does one word mean one thing across screens. LLM judges are
weakest at register in Japanese (§6), so a copy finding is the person's
to confirm.

### 4. Triage with the person

Show one table: finding, evidence (stop file + element), check,
severity, how many evaluators found it, and the fix in one line. The
person marks each **accept**, **decline**, or **needs a real case**.

Sort every accepted finding into one of two kinds before fixing:

- **Fixes that widen nothing** — copy, layout, contrast, target size,
  focus, error messages, the order things appear in. These go straight
  to a fix.
- **Anything that adds** a control, a screen, a route, a setting, or a
  word to the vocabulary. An LLM finding is not docs/surface.md's first
  question — *who actually got stuck* is a person, and a walk is not
  one. These are marked *needs a real case* and wait in the ledger until
  a step-1 signal names one.

### 5. Fix, and walk again

One PR per accepted theme. Re-run the same task's steps: the fix is done
when the walk shows it, not when the code reads right. Put before/after
stops in the PR description (not in the repository), run
`scripts/check ui` and the smoke, and edit `docs/spec/webui.md` if what a
reader can do changed. Do not fix toward the evaluator — an
`aria-label` added so a step can be written is right only if a screen
reader user needed that name too.

### 6. Record the round

Append the round to [ledger.md](ledger.md): date, tasks walked and
their results, and per method (signals, walk, mechanical, judged) how
many findings were proposed, accepted, and fixed. **The acceptance rate
is the loop's own measure** (G4): a method whose findings the person
keeps declining is costing their attention, and is the first thing to
drop or change — not to tune until its counts look better. Re-walk
earlier rounds' tasks now and then; a regression shows up as a task
that used to pass.

A lesson worth keeping beyond this round — something about how curators
actually use the page — goes to the dogfood knowledge base as a draft
through the MCP `put_concept`, for the person to verify.

## What this loop does not do

- Rule on anything, or fix its own findings without the person's
  accept.
- Add telemetry, analytics or session recording to the page.
- Treat an LLM walk as user research, or a finding count as progress.
- Add a surface on the strength of an evaluator's opinion.
