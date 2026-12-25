---
kind: code
status: ready
depends_on: []
touches: ["internal/release/nonfix.go:nonfixGate", "internal/release/nonfix.go:nonfixRevertPairs", "internal/release/nonfix_test.go:revert pair cases", "internal/release/testdata/nonfix.json:revert pair rows", "docs/reference-merging.md:patch gate revert pair line", "AGENTS.md:The lead revert pair line"]
estimate_lines: 150
easy: false
fix: true
---

# The patch gate skips a PR that a later revert in the same range takes back out, and skips the revert

v0.48.11 is blocked. #2861 (wake-floor-busy, neither `fix:` nor `port:`) merged during the release freeze. The gate's walk (internal/release/nonfix.go:101 `nonfixGate`, which runs `JudgeChange` on each row) judges each merged PR on its own, so reverting #2861 leaves it on the walk as a non-fix, and the revert PR is a second one. Without this, the only way past it is a minor.

In `nonfixGate`, before the judging loop, pair each change with a later change in the same range that reverts it exactly, and judge neither:
- The later change's commit message names the earlier one, either as git revert's `This reverts commit <full sha>.` or as GitHub's revert PR body `Reverts <owner/repo>#<n>`, where `<n>` is the earlier change's PR in the walk.
- The trees agree outside the board: the later change's diff against its first parent, with the board's directory left out, is exactly the reverse of the earlier change's diff against its first parent with the board left out. The board is left out because a story's merge takes its file off the board, and a revert that put it back would put the story back to build. Read it with git, as the walk reads its other rows. A diff outside the board that differs in any byte pairs nothing.
- A read that fails, or a message that names a change outside the range, pairs nothing, so the gate judges both rows as today (fail closed).
- A change can be in one pair only. A revert of a revert pairs with the first revert by the same rule, and the original change is then judged on its own, as it is back on main.

Print an `accepted: <sha7> #<n> reverted by <sha7> #<m>` line for each pair, as the gate already prints `accepted:` lines for Patch-touches, so `merge --release` names what it skipped. Bump `NonFixRule` (internal/release/nonfix_rules.go:13) so no cached answer from the old rule is read.

Docs: one line in docs/reference-merging.md beside the patch gate's other rules, and one line under AGENTS.md § The lead, after the Patch-touches line. Make both new lines, never lengthen an existing one.

**Done when:**
- go test ./internal/release/, on fixture repos:
  - A non-fix story PR, then its exact git revert: both rows skipped, one `accepted:` line, and the gate prints no non-fix line.
  - The same, with GitHub's `Reverts o/r#<n>` body: the same result.
  - A revert whose diff differs by one line outside the board: both rows judged as today, two non-fix lines.
  - A revert that leaves the story file off the board but reverts every other path exactly: both rows skipped.
  - A revert that names a change outside the range: judged as today.
  - A git read that fails during pairing: judged as today, and the answer is not cached.
  - A non-fix PR, its revert, then a revert of the revert: the first two are skipped, and the third is judged by its own story file.
  - A fix PR's revert: both rows skipped.
- On a worktree copy without .git, dropping the diff comparison and dropping the range check each go red, and the PR quotes the FAIL lines.
- gofmt -l . prints nothing. go vet ./..., errcheck, go test ./... and scripts/select-tests.sh --run pass.
