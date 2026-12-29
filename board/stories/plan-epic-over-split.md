---
kind: code
status: ready
fix: true
depends_on: []
touches: [commands/plan-epic.md:Decompose, commands/plan-epic.md:critic, commands/plan-epic.md:size line, tests/board_pr_kinds_test.sh:plan-epic text]
estimate_lines: 25
easy: true
---

# plan-epic names the ways a plan is split too far

Needs nothing. Fixes https://github.com/ashourixyz/swarm-dev/issues/2765. The PR body has `Fixes #2765`, so the merge closes it.

Text only, in commands/plan-epic.md:
- Step 2 tells the lead: the same steps repeated for each item (a namespace, an app, an account) are one story that runs them in order and stops at the first failure, unless the items need separate merges or approvals; one small change in many repos that one tool run makes is one `kind: lead` story whose run opens the PRs; a step the survey found already done is no story. Say each fold under `contradictions`. This does not change the rule that an agent's story changes one repo.
- The critic reports each such shape, and a story that is only a merge, as a finding of kind `over-split` with the count of stories it would save.
- The size line gives the count of stories beside the summed `estimate_lines`.

**Done when:**
- tests/board_pr_kinds_test.sh fails when the `over-split` text or the count of stories is gone.
- Nothing in the file contradicts the one-repo rule.
