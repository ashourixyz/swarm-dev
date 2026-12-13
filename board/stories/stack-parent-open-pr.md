---
kind: code
status: ready
fix: true
touches: [bin/lib/build.sh:stack_start, cmd/swarm/reader_open_pr.go, tests/stack_on_clash_test.sh:parent moved to a new PR case]
estimate_lines: 150
easy: false
---

# A stacked story starts on its parent's open PR's branch, not story/<parent>

Fixes https://github.com/ashourixyz/swarm-dev/issues/2068.
On 0.47.2 a parent story's design changed, so it got a new PR on a new branch (`story/<parent>-v2`) and its first PR was left open, superseded.
A story stacked on it then started on the first PR's branch, so it would have built on the old design; its conductor held it until the lead closed the old PR by hand.
`stack_start` (bin/lib/build.sh:2182-2200) fetches and starts from `origin/story/<parent>` for every parent, and `open_pr` (`_reader open-pr`, bin/lib/board.sh:1314) asks only whether `story/<parent>` has an open PR.
Fix: for each parent, take the branch from the parent's open PR, read from its `prs:` line and the PR's head ref. With more than one open PR, take the newest. When the open PRs cannot be told apart (two opened in the same second, or a read that fails), stop with a line naming the PRs found, block the story again and start nothing, never the oldest branch.
New logic lands in Go: the choice of PR and branch goes in the binary's reader (`_reader open-pr` or a new `_reader parent-branch` beside it), and bash's `stack_start` uses the branch it prints. The port story that ports `stack_start` (build-story-go or its stack part) picks up the new reader at its re-read.

**Done when:**
- A new case in tests/stack_on_clash_test.sh (or the stacked-start test file it names): a parent with two open PRs, the newer on `story/<parent>-v2`, gives a stacked story whose worktree starts at the v2 branch's head; with the newer PR's head unreadable, the start stops naming both PRs, the story goes back to blocked, and no worktree or branch is made.
- A Go test for the reader's choice: one open PR, two (the newer wins), two at the same time (an error naming both), none (fails as today).
- Each new test goes red on a worktree copy without .git with the fix removed (stack_start back to `story/<parent>`); the PR quotes the FAIL lines and `swarm.sh fail-lines` passes on the body.
- shellcheck, make check, `gofmt -l .` (prints nothing), `go vet ./...`, `errcheck ./...` and `scripts/select-tests.sh --run` pass.
