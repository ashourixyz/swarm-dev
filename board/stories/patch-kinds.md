---
kind: code
status: blocked
epic: stages-and-releases
depends_on: [release-change-rows, patch-verdict]
needs: release-change-rows: Deps.ChangeRows. patch-verdict: the change type it fills.
touches: [internal/next/patch_kinds.go, internal/next/patch_kinds_test.go]
estimate_lines: 190
easy: false
---

# next reads each change since the tag through its merged PR: a loop fix, a port of group n, or another fix

Needs release-change-rows: Deps.ChangeRows. Needs patch-verdict: its change type. New internal/next/patch_kinds.go: one kind per change since the tag, judged through its merged PR and story as merge --release judges it. For each row of ChangeRows from the tag's commit to origin/<base>: a head of story/fix-main-<sha7> (checked first, as nonfix_rules.go:36 matches it) is another fix. A story/<slug> head has its story file read at the row's base, where JudgeChange reads it (internal/release/nonfix_rules.go:148-170): loop: true beside fix: true is a loop fix; port: true with no fix: is a port of the group its epic carries, read from <board>epics/<epic>.md at the same base; a port whose epic has no group: there is another fix. Any other head (a tests-only change, a bot bump) is another fix. Reading both files at the base, never the board now, keeps the answer fixed for a pair of commits. It runs only when every change is a fix (ReleaseFixes' answer) and either the batch is above 1 or an epic on the board carries group: (Reads.Files and FM, which start no process), so a board with neither makes no new call. The answer is kept for the tag and base commits under a cache key of its own (Reads.NonFixGet and NonFixPut with a Rule value of its own, internal/release/reads.go:40-57), so next makes ChangeRows' one gh pr list at most once for each pair. A failed read gives an error, which patch-hold turns into no patch and a line naming it.

**Done when:**
- Go tests with a fake repo and host: a loop: true fix, a port of a group-2 epic, a port of an epic with no group:, a fix-main build, a tests-only change and a bot bump give loop, port 2, other, other, other and other.
- A story whose loop: line was added after its merge counts as another fix, since its file is read at its base.
- With batch 1 and no group: epic on the board, no git or gh call is made beyond main's, counted by the fakes. A second read for the same tag and base commits makes no gh call.
- A cut gh list, a story file git cannot read, and a ChangeRows error each give an error naming it. Each case is shown red by breaking it; FAIL lines in the PR body.
