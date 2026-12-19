---
kind: code
status: ready
fix: true
loop: true
depends_on: []
touches: [bin/lib/merge.sh:red_base, tests/merge_test.sh:red base not-required case, docs/reference-merging.md:red base item]
estimate_lines: 40
easy: false
---

# merge's red-main gate refuses only on checks the base requires, as `_fix-main` judges red

`red_base` (bin/lib/merge.sh:2858-2893) refuses every story merge while the base's head is red, and it reads that head with `_ci-gate base` (:2884), which counts every check run and commit status on the head. `_fix-main` judges the same head by the base's required checks only. When the red is only on checks the base doesn't require, it prints `not required: CI on <base> at <sha> is red only on checks <base> does not require; no fix-main story written` (bin/lib/lifecycle.sh:3718) and writes no story. So a red non-required check, like the diff-run workflow on main, stops every merge, and nothing on the board will ever turn it green. On 2026-12-17 the user had to land #2349 past the gate with `gh pr merge` by hand.

Make the two agree. red_base refuses only when a check the base requires (`_ci-gate required`) is red at the head, which is the same set `_fix-main` writes a story for, and its refusal names only those checks. A red that's only on non-required checks lets the merge through. The open-fix-main refusal (:2874) stays as it is.

A fix to code that's not ported yet, under AGENTS.md's exception for a bug that breaks the swarm's own loop (here, every merge stops). The PR names merge-refuse-red-base (port-merge) as the port story that picks it up, and says so in that story's carry list. It touches the merge route, so the user decides it.

**Done when:**
- tests/merge_test.sh has a case with the base's head red only on a non-required check (the merge goes on) and a case red on a required one (refused, naming only the required check). Both go red with the fix reverted in a worktree copy without .git, and the PR quotes the FAIL lines.
- shellcheck, make check and scripts/select-tests.sh --run pass.
