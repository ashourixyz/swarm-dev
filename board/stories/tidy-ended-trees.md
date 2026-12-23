---
kind: code
status: blocked
epic: after-ports-tidy
risk: high
depends_on: [stage3-exit, tidy-pr-ends]
needs: "tidy-pr-ends: .swarm/pr-ends.tsv and its reader in internal/tidy/ends.go, and reconcile as its writer for the end-to-end test; stage3-exit: nothing here merges before the last port patch (HLD:484; docs/reference-merging.md:1721)"
touches: ["internal/tidy/tidy.go:keep", "internal/tidy/tidy.go:remove", "internal/tidy/tidy.go:Worktrees", "internal/tidy/tidy_test.go", "cmd/swarm/tidy.go:tidyCmdDeps", "tests/tidy_worktrees_test.sh", "docs/reference-lead.md:swarm.sh tidy [--yes]", "docs/reference-merging.md:stage PR worktree", "docs/reference-models.md:settings: tidy_minutes", "bin/swarm.sh:usage: tidy [--yes]", "AGENTS.md:Commands tidy board and release worktrees line", "scripts/allow/stage-<n>/tidy-ended-trees.md"]
estimate_lines: 280
easy: false
---

# tidy removes a board/* or release/v* worktree and its local branch once pr-ends.tsv shows its PR ended at its HEAD

Needs tidy-pr-ends: the `.swarm/pr-ends.tsv` rows reconcile writes, and their reader in internal/tidy/ends.go.
Needs stage3-exit (HLD:484).

Today Worktrees (internal/tidy/tidy.go:239) keeps a merged board or release worktree for one of two reasons.
Its board/<name> branch has no origin ref, which reads as "its board PR is not opened yet" (:376-377).
Or its HEAD is on no origin ref (onOrigin, :480), which a squash merge always fails.

The new rule is for a `board/*` or `release/v*` branch only.
A readable pr-ends.tsv row for that branch, whose head equals the worktree's HEAD exactly, takes the place of those two checks.
Every other check still runs, in today's order: story file, locked, pane (paneIn), open PR (openPR, the existing OpenHeads read) and git status.
With no row, today's rules hold.

The rule keeps the worktree, and names why, when:
- HEAD differs from the row's head. It is kept as unpushed work, and the reason names both short shas.
- the row is unreadable (the reader's unreadable case), or the worktree's own HEAD is empty or not 40 hex digits. Two empty heads never match.
- the branch is `board/plan-*`, `board/scope-*` or `board/stage-v*` and the row is CLOSED. Only a MERGED row removes those.
  A plan PR that closed unmerged leaves `.swarm/<x>/critic.json`, which `board-pr done` removes under its own rule (internal/boardpr/done.go:219). lead-stop's plan check reads that file (internal/leadstop/started.go:126).
  A closed stage PR's worktree is the marker that `next` reads to name the stage again (internal/next/stage.go:141-144).
  So the reason says `swarm.sh board-pr done <name>` clears it, and tidy leaves that to the lead.
- the branch is checked out in any other worktree or in the main checkout, as doneElsewhere refuses it (internal/boardpr/done.go:191). tidy reads this from the same `git worktree list --porcelain` it already runs, with no second read.

Every other `board/*` branch, and every `release/v*` one, is removed on a MERGED or a CLOSED row.

The list line for such a worktree names the branch, the PR URL and its state, in place of `HEAD on origin`: `  remove  <folder>  (<branch>: nothing uncommitted, its PR <url> <state> at HEAD <short>)`.
Plain `tidy` prints it and changes nothing.
With `--yes`, once `git worktree remove` (never `--force`) succeeds, tidy deletes the local branch with `git update-ref -d refs/heads/<branch> <head>`. So a branch that moved since the check is left, and the run names it with git's first line.
A branch it deleted gets its own line, `deleted branch <branch>`.

tidy makes no gh call of its own. Its only gh read stays the open-PR list (internal/closepanes/tabs.go:805-806).
A pr-ends.tsv that cannot be read is said once on stderr, and today's rules hold for every worktree.

Docs, in this PR:
- docs/reference-lead.md's **`swarm.sh tidy [--yes]`** block: the worktree list (:1637-1643) gains the ended-PR rule, its MERGED-only kinds and the other-checkout check, and its "Local branches stay" line (:1649) says which local branches tidy now deletes.
- docs/reference-merging.md:1605-1611: the drive's tidy now removes the stage PR's worktree once the PR merged. The lead still runs `board-pr done stage-v<x-y-z>` once it closed unmerged, and `next` then names the stage again.
- docs/reference-models.md:283 (`tidy_minutes`): the drive's tidy also removes board and release worktrees whose PR ended.
- AGENTS.md: one new line under :180, `swarm.sh tidy [--yes]` and the ended board and release worktrees. :180 is a sentence that lists what tidy does, and it never grows.
- bin/swarm.sh:36's usage line: its closing `local branches stay` turns false. Replace those words with a short pointer, such as `local branches stay, but for an ended board or release PR's (.swarm/pr-ends.tsv)`, so the line grows by a few words only.

The usage text is in the diff run's fixtures, so add scripts/allow/stage-<n>/tidy-ended-trees.md naming those lines, with n read from scripts/stage-from.txt at build time.

tidy-lead-list adds its own usage line right after line 36 and its own paragraph in the same reference-lead.md block. The two stories' touches clash on purpose, so the conductor builds them one at a time.

**Done when:**
- End to end, tests/tidy_worktrees_test.sh runs `swarm.sh reconcile` (the writer, with a gh stub answering MERGED and a headRefOid equal to the worktree's HEAD), then `swarm.sh tidy --yes`. The _board-x worktree and the local board/x branch are gone. So are a folder on release/v9.9.9 (CLOSED) and its branch. The test writes no pr-ends.tsv itself.
- In the same flow, each of these is kept and named with its reason, and its branch stays:
  - a worktree with an uncommitted file
  - one with a commit past the PR's head
  - one whose stub answer is OPEN
  - a row-matched worktree with a herdr pane open in it
  - a row-matched worktree whose row says CLOSED while the stub's `pr list --state open` lists its branch (a PR reopened since reconcile ran)
  - a `board/scope-e` worktree whose row is CLOSED, named with the `board-pr done` pointer
  - a row-matched worktree whose branch is also checked out in another worktree
  - a release-x folder on story/release-x whose story is on the board
- Plain `swarm.sh tidy` over the first case's worktree prints its remove line, naming board/x, the PR URL and MERGED, and leaves the worktree and the branch in place. The `--yes` run's output names the same three.
- The gh stub's log shows tidy made only its `pr list --state open` call, with nothing naming board/x or release/v9.9.9.
- Go tests in internal/tidy/tidy_test.go:
  - a branch that moved between the check and the delete is left (update-ref refuses), and the run says so
  - a row whose head is empty, and a worktree whose HEAD is empty, remove nothing and name why
  - a MERGED `board/stage-v1-2-3` row removes its worktree, and a CLOSED one keeps it
- With no pr-ends.tsv, tidy's output in tests/tidy_worktrees_test.sh's existing cases is unchanged.
- Each new test goes red with its rule broken, proved in a worktree copy without .git, and the PR quotes the FAIL lines. Dropping the HEAD == head check turns the past-head case red. Dropping the row check turns the end-to-end case red. Letting a row skip openPR turns the reopened case red, and letting it skip paneIn turns the pane case red.
- tests/doc_check_test.sh passes, and the diff run passes with the allow entry.
- `gofmt -l .` prints nothing. go vet ./..., errcheck, go test ./..., the layer checks and scripts/select-tests.sh --run pass.
