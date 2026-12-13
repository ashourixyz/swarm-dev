---
kind: code
status: ready
fix: true
touches: [internal/frontmatter/bash_compare_test.go:harness prelude, internal/frontmatter/testdata/harness.sh]
estimate_lines: 60
easy: true
---

# TestBashCompare fails once any story on the board says after: its own epic

Found on https://github.com/ashourixyz/swarm-dev/pull/2047, whose `flakes-record` story had `after: flakes`: the merge queue dequeued it twice on go-checks, and the failure reproduced locally on its head.
`board_snap_index` (bin/lib/board.sh:100-117) reads the `after:` values of the stories that may wait on their epic with `fm_list_each` (:113), which runs `binary_run` (:1273).
TestBashCompare's harness sources board.sh with a prelude from bin/swarm.sh (internal/frontmatter/bash_compare_test.go:114, :214-225) but not bin/lib/binary.sh, so that line dies with `binary_run: command not found` and the test fails.
No story on main has `after:` today, so main is green, but the first lead story that uses `after:` as docs/stories/README.md describes turns main's go-checks red.
Fix the harness, not the board: give it `binary_run` (source bin/lib/binary.sh, or a stand-in that runs the test's built binary, as the harness already does for other reads), so the bash side reads `after:` as it does in a real run.
Small and in place, in a test: the Go port picks it up when bash's board snapshot is retired (bash-retired).

**Done when:**
- A board fixture in the harness's corpus has a `kind: lead` story with `after: <its own epic>`, and TestBashCompare passes with it, the Go and the bash agreeing on that story.
- On a worktree copy without .git, with the fix removed, TestBashCompare fails on that fixture with `binary_run: command not found`; the PR quotes the `--- FAIL: TestBashCompare` line, and `swarm.sh fail-lines` passes on the body.
- `go test ./internal/frontmatter/`, `gofmt -l .` (prints nothing), `go vet ./...` and `errcheck ./...` pass.
