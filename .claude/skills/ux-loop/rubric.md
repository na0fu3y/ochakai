# The judged rubric

Each check is a yes/no question asked of one stop (its `.png` and
`.txt`) or of a task's stops in order. A finding is a **no**, with the
evidence that makes it one. Abstract heuristics ("is it consistent?")
were turned into these because evaluators agree with experts far better
on explicit criteria than on Nielsen's ten as written (evidence §1, §5)
— the ten are still here, as the source of each group.

Check what is on the screen, not what the code might do. Do not report
the same check once per element: one finding per check per stop, naming
every element it covers.

## Finding format

```
- stop: 04-review-narrow
  element: button "期限切れ 0" (outline), top right of the queue chips
  check: T2
  severity: 2
  saw: the chip is 22px tall and sits 4px from its neighbour
  fix: one line
```

## Severity

| | |
|---|---|
| 0 | Not a problem on reflection — do not report it |
| 1 | Cosmetic: noticed, slows nobody |
| 2 | Slows a reader down, or makes them hesitate |
| 3 | A reader can get it wrong, or give up, on a common path |
| 4 | Loses or misstates knowledge, or misleads about trust |

## Where am I, what happened (visibility of system status)

- **S1** Can a reader tell which screen and which concept they are on
  without scrolling?
- **S2** After the action the step took, does the screen say it worked
  (or failed) where the reader is looking?
- **S3** While something loads, is there something other than an empty
  panel?
- **S4** Is every concept's trust tier and status visible wherever it is
  shown — list, card, detail? (P1: what is served says its tier.)

## Words (match with the real world; consistency)

- **W1** Does every label say what the control does, in words a data
  analyst uses — not the wire's words (`concept`, endpoint names)?
- **W2** Does one thing have one name across the stops of this task
  (ナレッジ / ナレッジベース / ドキュメント, CONTRIBUTING.md)?
- **W3** Does each error say which operation failed and what to do next?
- **W4** Are numbers, spacing and units written the same way within a
  screen (`0 / 0` beside `0/0` is a no)?

## Controls (user control; error prevention; recognition over recall)

- **C1** Can two controls a reader would want to tell apart be told
  apart by their names alone?
- **C2** Does a destructive or ruling action (delete, reject, verify)
  say what it will do before it does it, and can an unsaved edit be left
  without losing it silently?
- **C3** Is there no control that this deployment cannot honour — a
  button that always fails is a lie (docs/spec/webui.md)?
- **C4** Is the primary action of the screen the most prominent one?
- **C5** Does the task avoid a native `confirm`/`prompt`/`alert`
  (`walk.mjs` notes them)? Embedded browsers refuse them.

## Layout (aesthetic and minimalist design)

- **L1** At the narrow width, is nothing cut off, overlapped, or pushed
  sideways?
- **L2** Is the thing the reader came for above the fold, not under
  banners and empty tiles?
- **L3** Does the screen avoid showing the same information twice?
- **L4** Is reading order in the outline the same as visual order?

## Targets and reading (accessibility, beyond the mechanical list)

- **T1** Does every image, icon-only button and chart have a name that
  says what it shows, not what it is ("グラフ" is a no)?
- **T2** Are touch targets at the narrow width far enough apart to hit
  the one meant?
- **T3** Is text readable against its background in the screenshot,
  including disabled and hint text?

## Visual voice (does it read as designed, or as defaults)

Added in the first round, from the owner's own word for the page —
"looks LLM-generated" — and what designers name as the traits behind
that impression: every element given the same weight, boxes doing the
work hierarchy should do, decoration standing in for meaning.

- **V1** Is hierarchy carried by type size, weight and space, rather than
  by a border or card around every item and section?
- **V2** Does every coloured pill, dot, emoji or icon carry a meaning the
  reader needs at that spot — not a tag list, type or status repeated as
  decoration on every row?
- **V3** Is helper text present only where a reader would otherwise get
  it wrong — not under every control and beside every link?
- **V4** Is a list shown as rows a reader can scan down one column (title,
  path, state), rather than as a stack of cards each laid out on its own?
- **V5** Does the layout follow what the screen holds — rows for a list,
  a text column for a document, an index for a tree — rather than one
  arrangement of heading, explanation and boxes used for all of them?
- **V6** Does the copy use the word the job already has (権限, 参照回数,
  絞り込み) rather than a softer one made up for the page?

## Across the task (only on a task's stops in order)

- **A1** Did each step's target appear on the screen the previous step
  left, without needing to know where it was?
- **A2** Was the shortest path also the obvious one?
- **A3** Could the reader tell, at the end, that the goal was reached?
