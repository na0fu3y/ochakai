# Tasks

A task is what a person came to the page to do, written before anybody
looks at how the page does it. Each names a persona, a goal, the
success condition the walk checks at its last stop, and the shortest
path — the number of steps somebody who knew the page would take, which
is what a walk's step count is read against.

The personas are the people docs/spec/webui.md says the page is for: a
reader looking something up, a curator ruling on drafts, and the person
who set the deployment up. A task that comes from a real signal (SKILL.md
step 1) is added here with the signal it came from, and outranks the
seeded ones. The data is `examples/demo` with `metrics/revenue`
verified and one failure reported.

## Core

### reader-finds-metric

- **Persona** An analyst who has been asked why revenue fell, and has
  heard that the definitions live in ochakai.
- **Goal** Find how revenue is defined and whether anyone has confirmed
  that definition.
- **Start** `#/`
- **Success** On `metrics/revenue`, with its trust tier visible.
- **Shortest** 3: search, type 売上, open the hit.

### reader-reads-the-insight

- **Persona** The same analyst, now holding the definition.
- **Goal** Find what the team already knows about reading a revenue
  drop.
- **Start** `#/k/metrics/revenue`
- **Success** On `insights/reading-revenue` or `insights/why-revenue-falls`.
- **Shortest** 2: open the links tab, open the concept that points here.

### curator-clears-a-draft

- **Persona** A curator with ten minutes, told there are drafts waiting.
- **Goal** Read one draft and verify it.
- **Start** `#/`
- **Success** The draft shows as verified, and the queue count fell by
  one.
- **Shortest** 4: レビュー, open the first draft, 検証, confirm.

### curator-rejects-with-a-reason

- **Persona** The same curator, on a draft that is wrong.
- **Goal** Reject it and say why, so the writer learns.
- **Start** `#/review`
- **Success** The concept is gone from the queue, and the reason is
  recorded.
- **Shortest** 4: open the draft, 削除, type the reason, confirm.

### curator-handles-a-failure

- **Persona** A curator told that someone reported a number as wrong.
- **Goal** Find the report and see what it said.
- **Start** `#/`
- **Success** On `computations/monthly-revenue` with the failure's
  note visible.
- **Shortest** 3: レビュー, 再検証, the concept.

## Further

### writer-adds-a-term

- **Persona** An analyst who wants to write down what リピート顧客 means.
- **Goal** Create a glossary entry as a draft.
- **Start** `#/`
- **Success** The new concept's page, status draft.
- **Shortest** 5: 新規作成, ID, 型, タイトル, 作成.

### newcomer-writes-a-page

Signal: the owner, 2027-01-01 — the web UI is being handed to people who
are not engineers, and those who are not at home with a PC are to be
designed for.

- **Persona** Somebody in sales who writes in a word processor, has never
  seen Markdown, and does not use keyboard shortcuts.
- **Goal** Add to an existing concept a heading, a list with a word in
  bold, and a link to another concept, and see how it will look.
- **Start** `#/k/metrics/gross-margin`
- **Success** The preview shows the heading, the list, the bold word and
  the link, with no notation typed by hand.
- **Shortest** 7: 編集, 見出し, 箇条書き, 太字, リンク, the concept,
  プレビュー.

### reader-on-a-phone

- **Persona** A manager on a phone, sent a link to a concept.
- **Goal** Read it and tell whether it can be trusted.
- **Start** `#/k/metrics/gross-margin` (narrow stops only matter)
- **Success** Trust and status read without zooming or scrolling
  sideways.
- **Shortest** 0.

### curator-finds-stale

- **Persona** A curator doing the monthly pass.
- **Goal** Find the concepts whose `stale_after` has passed.
- **Start** `#/`
- **Success** A list that includes `computations/orders-by-session-source`.
- **Shortest** 2: レビュー, 期限切れ.
