---
kind: code
status: blocked
epic: port-hooks
port: true
depends_on: [readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers]
needs: the epics this one waits on (readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_run.sh:tree build, tests/speed_run.sh:tree build, tests/diff_run_test.sh:tree build case]
estimate_lines: 80
easy: true
---

# The diff and speed runs build each git-checkout tree's binary before its first fixture

Needs nothing from this epic or another. Tests only. A git-checkout tree builds its binary only when a ported command first runs through binary_path (bin/lib/binary.sh:336-351), and diff_run.sh passes SWARMDEV_BIN only to a tree with no .git (:172-175). Once a hook or the gh shim runs the binary through binary_find, which never builds, a fixture that reaches one before any ported command runs the no-binary path on the head tree, and the result depends on fixture order (skeptic). tests/diff_run.sh and tests/speed_run.sh build each git-checkout tree's binary once, before its first fixture, with binary_path on that tree, as tests/diff_fixtures_resend.sh:37 does in a fixture body. A build that fails stops the run red, naming the tree. A tree with no .git keeps PASS_BIN. tests/diff_run_test.sh gains a case: a fixture whose command checks the tree's <tree>/swarm is an executable file before running anything else passes on both trees.

Keep the flakes fix in diff_run_test.sh: its clean case runs a fixed set of fixtures, not every one (https://github.com/ashourixyz/swarm-dev/pull/1944).

**Done when:**
- (1) tests/diff_run_test.sh passes with the new case, and the speed job is within bounds. (2) On a worktree copy without .git, with the build dropped, the new case goes red; the PR quotes the FAIL line. (3) scripts/select-tests.sh --run passes.
