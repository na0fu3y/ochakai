# What the loop's shape stands on

A survey of the published work on LLMs evaluating UIs, as of 2026-11,
reduced to the findings that set a rule in SKILL.md. Numbers are the
papers' own, read from their abstracts and HTML pages rather than every
PDF line by line; anything taken only from a snippet or a secondary
source says **[unverified]**. Almost none of these papers report cost.

When a rule here stops matching what the ledger shows for this page,
the ledger wins — these are other people's UIs.

## §1 LLM heuristic evaluation

- Duan et al., CHI 2024 — GPT-4 on Figma layer JSON, 51 UIs: 52 %
  accurate, 19 % partly, 29 % wrong by expert rating. Against 12
  experts: precision 0.60 / recall 0.38, an average expert 0.83 / 0.34.
  62 % of violations were found only by humans, 9 % only by the model.
  Accuracy fell from 52 % to 39 % on later rounds after edits. Experts
  agreed with each other only slightly (κ ≈ 0.11).
- Zhong, McDonald, Hsieh 2025 (synthetic heuristic evaluation) — GPT-4
  found 73–77 % of known issues, more than five pooled experts, and
  stayed consistent across three months (93–96 % overlap), but produced
  43–52 non-issues per app and found 43 % of cross-screen problems
  against experts' 86 %.
- Guerino et al., INTERACT 2025 — GPT-4o on screenshots found 21 % of
  the experts' issues, with hallucinated ones besides.
- Lubos, Felfernig et al. 2025 — agreement with experts on Nielsen's
  heuristics was κ −0.44 to 0.09; severity ranking did better
  (HitRate@5 66.7 %); explicit criteria and binary ratings beat abstract
  heuristics.
- UICrit (Duan et al., UIST 2024) and the visual-prompting follow-up —
  rulers on the screenshot and zoomed patches made findings locatable
  (box IoU 0.12 → 0.36).

**Landed as:** findings are proposals (SKILL.md, the opening); the
rubric is binary checks (rubric.md); every finding names its stop,
element and place on the screenshot; severity is asked for but the
person decides; walks keep a task's stops together because single
screens miss cross-screen problems.

## §2 Simulated users

- Zhong, McDonald, Hsieh, CHI 2026 (synthetic cognitive walkthrough) —
  LLM agents completed 97–100 % of tasks where people completed 88 %,
  in fewer steps, and all their runs together found 3 of the 10 failure
  points people hit. Giving the walkthrough the history of earlier
  steps raised agreement on failure points from κ ≈ 0 to ≈ 0.63.
- Holter et al. (Adobe) 2026, UXCascade — agent feedback surfaced about
  as many issues as people's (2.9 vs 2.6), partly different ones; agents
  varied little and missed subtle visual cues.
- UXAgent (Lu et al., CHI EA 2025) — thousands of persona agents; judged
  only by UX researchers' impressions, never against real users.
- Consumer-choice studies (arXiv 2509.25609, 2509.21501) — agents are
  over-rational and over-swayed by order and nudges.

**Landed as:** a walk is not user research; success proves little and
failures, guesses and long ways are what count; the walker may not read
the page's source; tasks run with their history.

## §3 Accessibility

- AccessGuru (Fathallah et al., ASSETS 2025) — deterministic checks
  (axe) for syntax and layout, an LLM for semantics (does the alt text
  describe the image); it still hallucinated violations and mislocated
  elements.
- López-Gil & Pereira, UAIS 2024 — LLM checks for criteria that
  normally need a person (1.1.1, 2.4.4, 3.1.2) detected 87 %
  **[unverified: snippet]**.

**Landed as:** the mechanical list in `walk.mjs` (names, targets,
overflow, text size, console) needs no vote; T1 in the rubric asks the
semantic question. No axe-core: it would be the repository's first npm
dependency, and the accessibility tree from the browser covers the
names it would check.

## §4 Real-user signals

- Human vs LLM thematic analysis (arXiv 2507.08002) — people found 9
  themes, each LLM approach 6; a third of the human themes were missing
  from both LLM outputs.
- LLM-in-the-loop thematic analysis (Dai et al., EMNLP Findings 2023) —
  close to human quality when a person and the model iterate on the
  codes together.
- GPT-4 vs human coders κ 0.44–0.57, humans with each other 0.73
  **[unverified: secondary summary]**.

**Landed as:** step 1 comes first and outranks synthetic findings; the
LLM clusters with verbatim quotes, the person names the themes.

## §5 Making it reliable

- Yamauchi, Yano, Oyamada 2025 — removing explicit criteria dropped an
  LLM judge's correlation with people from 0.67 to 0.59; averaging
  several samples beat one greedy run.
- Optimising against an LLM judge invites output that pleases the judge
  (reward-hacking survey, arXiv 2604.13602).

**Landed as:** three evaluators, two to keep; findings deduplicated per
check; the person's acceptance rate, not the finding count, measures a
method; no fix made for the evaluator's sake.

## §6 Japanese

- No study of LLMs evaluating Japanese UI copy was found.
- LLM-judge agreement with people is validated mostly in English; a
  near-zero correlation in Japanese is reported second-hand
  **[unverified: original not found]**. Register and keigo are a known
  weak point (JP-TL-Bench, arXiv 2601.00223).

**Landed as:** copy rules are a deterministic test (`copy.test.js`); the
judged pass asks only clarity and one-word-one-thing; a copy finding is
the person's to confirm.

## Sources

- Duan, Warner, Li, Hartmann. Generating Automatic Feedback on UI Mockups with LLMs. CHI 2024. https://arxiv.org/abs/2403.13139
- Duan et al. UICrit. UIST 2024. https://arxiv.org/abs/2407.08850
- Duan et al. Visual Prompting with Iterative Refinement for Design Critique Generation. https://arxiv.org/abs/2412.16829
- Zhong, McDonald, Hsieh. Synthetic Heuristic Evaluation. 2025. https://arxiv.org/abs/2507.02306
- Guerino et al. Can GPT-4o Evaluate Usability Like Human Experts? INTERACT 2025. https://arxiv.org/abs/2506.16345
- Lubos et al. Towards Recommending Usability Improvements with MLLMs. 2025. https://arxiv.org/abs/2508.16165
- Zhong, McDonald, Hsieh. Synthetic Cognitive Walkthrough. CHI 2026. https://arxiv.org/abs/2512.03568
- Holter et al. UXCascade. 2026. https://arxiv.org/abs/2601.15777
- Lu et al. UXAgent. 2025. https://arxiv.org/abs/2502.12561
- A Framework for Studying AI Agent Behavior: Consumer Choice Experiments. 2025. https://arxiv.org/abs/2509.25609
- Can LLM Agents Simulate Customers? 2025. https://arxiv.org/abs/2509.21501
- Fathallah, Hernández, Staab. AccessGuru. ASSETS 2025. https://arxiv.org/abs/2507.19549
- López-Gil, Pereira. Turning manual web accessibility success criteria into automatic. UAIS 2024. https://link.springer.com/10.1007/s10209-024-01108-z
- Human vs. LLM-Based Thematic Analysis for Digital Mental Health Research. 2025. https://arxiv.org/abs/2507.08002
- Dai et al. LLM-in-the-loop: Leveraging LLMs for Thematic Analysis. 2023. https://arxiv.org/abs/2310.15100
- Yamauchi, Yano, Oyamada. An Empirical Study of LLM-as-a-Judge. 2025. https://arxiv.org/abs/2506.13639
- Reward Hacking in the Era of Large Models. 2026. https://arxiv.org/abs/2604.13602
- JP-TL-Bench. 2026. https://arxiv.org/abs/2601.00223
