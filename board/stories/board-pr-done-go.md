---
kind: code
status: blocked
epic: port-board-pr
risk: high
port: true
depends_on: [board-pr-start-go, base-port, readers-exit]
needs: board-pr-start-go: Deps, Refusal, Bare, the bounded helpers, the worktree path and Kind. base-port: internal/base's base read.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/boardpr/done.go, internal/boardpr/done_test.go, internal/boardpr/testdata/done/]
estimate_lines: 270
easy: false
---

# Go that nothing runs yet: board-pr done, in internal/boardpr

Needs board-pr-start-go's Deps, Refusal, Bare, helpers, worktree path and Kind, and base-port's internal/base base read. risk high: done deletes branches on origin and here, and worktrees. internal/boardpr/done.go (no package comment), rule for rule from board_pr's done (bin/lib/lifecycle.sh:222-285). Origin's url (a failure dies 'has no origin'); our tip; origin's tip from ls-remote (dies 'cannot tell whether origin has'); origin moved past ours refused; 'there is no <b> here or on origin'; the gh pr list states on the tip, any OPEN refusing 'still open'. With no PR, the base read and rev-list past the base, a rev-list failure reading as 'unknown' and refused. The worktree's checks: its branch, status and lock. The branch checked out elsewhere (worktree list --porcelain). For a closed-unmerged plan PR (the kind read from the worktree's board when it exists, else the main board), critic.json is removed only when its mtime in whole seconds is no newer than the tip's commit time. Then origin deleted first with --force-with-lease, then worktree remove (its die naming git's first line), prune and branch -D, and the two removed lines. Every step bash runs bare under set -e keeps that form, as Bare: the base read, the worktree list (a pipeline under pipefail), worktree prune, branch -D and the rm of critic.json. Two failures pass silently and stay so: git status failing reads as clean (:247), and rev-parse --absolute-git-dir failing checks /locked (:248). Network calls under NetBound, local git under LocalBound. No caller yet.

**Done when:**
- (1) go test ./internal/boardpr/ passes with each want recorded from the bash: origin ahead; no branch anywhere; an open PR; no PR and commits past the base, and none; a dirty and a locked worktree; the branch checked out elsewhere; a closed plan PR with an older critic.json (removed), with one later within the same second (removed), and with one a second or more newer than the tip (kept, line 'removed <wt> and <b>'); a merged plan PR and a closed finish PR, each with critic.json present (kept); origin's delete failing (nothing local removed); a base read failing (Bare, no die line); the worktree list failing (Bare, nothing removed); git status failing (read as clean). (2) On a worktree copy without .git, FAIL lines with the local removal moved before origin's delete, with the critic compared at nanoseconds, and with the critic removed on any closed PR; the PR quotes them. (3) gofmt -l . prints nothing; go vet ./... and go test ./... pass.
