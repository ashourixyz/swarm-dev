---
kind: code
status: blocked
epic: port-step-up
port: true
depends_on: [finished-binary, adapter-group-kill, readers-exit, port-story, port-close]
needs: finished-binary: GitCall and git.go's Run as it leaves them (stdin); adapter-group-kill: git.go's Run as it leaves it (the group kill); the epics this one waits on (readers-exit, port-story, port-close): this epic is planned ahead of them, so every story waits until they land
touches: [internal/iface/iface.go:GitCall, internal/iface/iface.go:GitResult, internal/adapter/git/git.go:Run, internal/adapter/git/git_test.go:cut cases, internal/rung/diff.go, internal/rung/diff_test.go, internal/rung/testdata/diff, scripts/test-map.tsv:internal/rung row]
estimate_lines: 200
easy: false
---

# Go that nothing runs yet: the handover brief's diff, with git stopped at the 400-line cut

Needs iface.GitCall and the git adapter's Run as finished-binary (stdin) and adapter-group-kill (the group kill) leave them; this extends both. The bash cuts the brief's diff at HANDOVER_DIFF_LINES with head, which stops reading, so git stops too (bin/lib/lifecycle.sh:1495-1502). iface.Repo.Run reads git's stdout to its end or its Bound (internal/adapter/git/git.go:57,76-84), so a Go cut after the read would hold a huge diff in memory and run git to the end. iface.GitCall gains MaxLines. When it is set, the adapter stops reading stdout after that many lines and closes the pipe, so git ends as it does under head, and GitResult says the output was cut. Zero reads to the end as today, so no caller changes. internal/rung/diff.go: Diff gives the diff text and its fence. With a merged parent's tree it runs `git diff <from> <tree>` then `git diff HEAD`, else `git diff <from>`; then each untracked file (`ls-files -z --others --exclude-standard`) as `git diff --no-index -- /dev/null <path>`. One budget of DiffLines = 400 runs over them all: each call gets the lines left, and no call runs once it is spent. git's stderr is dropped, and --no-index's exit 1 is a difference, not a failure. The fence is three backticks, lengthened past any backtick run in the diff. handover-brief-switch and step-up-wire pass Diff to Brief.

**Done when:**
- (1) go test ./internal/adapter/git/ passes with a git stub on PATH that prints 10 lines and then waits on a FIFO: with MaxLines 3, Run returns the stub's first 3 lines and the cut flag within 5 s, well before the stub's wait ends, and no stub process is left; with MaxLines 0 it reads every line. (2) go test ./internal/rung/ passes against testdata recorded from the bash: a merged parent's tree and none; untracked files past the cut; the budget spent in the first diff, after which the fake Repo's call log shows no further git call; backticks in the diff. (3) On a worktree copy without .git each goes red: the adapter reading past the cut (the stub test), the budget given whole to each call, the cut at 401, the fence not lengthened. The PR quotes the FAIL lines. (4) gofmt -l . prints nothing; go vet ./..., go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.
