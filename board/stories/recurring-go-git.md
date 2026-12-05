---
kind: code
status: blocked
epic: helpers-reports
port: true
depends_on: [helpers-shared-base, helpers-shared-sections]
needs: Nothing unmerged: iface.Repo.Run is on main (internal/iface/iface.go:22-27).; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [internal/recurring/git.go, internal/recurring/git_test.go, internal/recurring/testdata/git.json]
estimate_lines: 230
easy: false
---

# Go that nothing runs yet: recurring.py's board log, board commits and check story, through the repo interface

Go that nothing runs yet (P10; oj-switch switches it). internal/recurring gains recurring.py's git half in its own file, rule for rule:
- BoardLog (:21-30): origin/HEAD when it verifies, else HEAD; --first-parent, --diff-merges=first-parent, --no-renames and `-- stories/`; '' when git fails;
- BoardCommits (:32-37): the \x01 and \0 split, a path with any characters;
- CheckStory (:39-50): a kind that is not [a-z0-9-]+ is none; -G without --pickaxe-all; the newest deletion's first path and its day.
Git runs through iface.Repo.Run. recurring.py's git calls have no time bound, and Repo.Run needs one: RECURRING_GIT_SECONDS, 60 s. A cut gives '' as a failing git does; that case has no Python answer to record, so its want is the failing git's. The Go test starts no python3, so it outlives the .py (internal/trust/trust_test.go's pattern): each case's answer sits in internal/recurring/testdata/git.json, recorded once from recurring.py's board_log and check_story over the same git fixtures, and the PR shows that python3 run. The test builds each fixture repo with git's names and dates pinned, so its commits are the ones recorded. Fixtures: a deleted checks: story, another story deleted in the same commit, a rename (still a deletion), no origin/HEAD, a story branch's own commit that is no merge, a path with a tab, a kind with a space or a capital, no git repo.

**Done when:**
- (1) The Go test passes, byte for byte, over those fixtures. (2) On a worktree copy without .git it goes red when CheckStory adds --pickaxe-all, when BoardLog drops --first-parent, and when a cut git gives anything but ''. The PR quotes the FAIL lines. (3) go test ./internal/layers/ passes. (4) go test ./... and scripts/select-tests.sh --run pass.
