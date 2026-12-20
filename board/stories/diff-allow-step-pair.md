---
kind: code
status: ready
fix: true
depends_on: []
touches: [tests/diff_allow.py:hunk on a step neither tree has, tests/diff_allow_test.sh:step pair cases, scripts/allow/README.md:§ Hunks]
estimate_lines: 60
easy: true
---

# The allow list takes a stage run's pair of entries that move a step out and back

A stage run applies the allow entries in the order their PRs merged.
When one entry moves a call into a background step and a later one moves it back out, neither the from tag nor the new tree has that step.
tests/diff_allow.py then refuses the first entry's `^` hunk with "the run has no such stream", though the pair together changes nothing.
board-pr-bounds and board-pr-switch (#2553) are such a pair; conduct-port-board-pr's builder says tell-switch and wait-agent-pane-wire are another, and that main's stage run is red on it today. Check that claim and say what you found.

Let a hunk that starts with `^` and has only `+` lines name a background step that neither tree has, as long as a later entry in the run empties that step again.
A step that no later entry empties is still red, with the message it has today.
This loosens a check every port PR relies on, so keep the change to that one case.

board-pr-switch's builder wrote a first version of this in d581f915 on story/board-pr-switch (tests/diff_allow.py, tests/diff_allow_test.sh, scripts/allow/README.md). Start from it, and once this merges, board-pr-switch drops that commit and merges main in.

**Done when:**
- tests/diff_allow_test.sh has cases for: a pair that moves a step out and back passes; the first entry alone, with no later entry emptying the step, is refused with today's message; a `^` hunk with a `-` line on a missing step is still refused. Each fails with the change reverted, in a worktree copy without .git, and the PR quotes the FAIL lines.
- The PR says whether main's stage run (`diff-run.yml` with no inputs) is red on such a pair today, with the run's link.
- scripts/allow/README.md says when such a hunk is taken.
- shellcheck and scripts/select-tests.sh --run pass.
