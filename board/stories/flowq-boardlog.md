---
kind: code
status: blocked
epic: helpers-flow-queues
port: true
depends_on: [recurring-go-git, helpers-shared-base, helpers-shared-sections]
needs: recurring-go-git (helpers-reports, no PR yet): internal/recurring/git.go's BoardLog, its bound RECURRING_GIT_SECONDS and its git fixture builder, which this story extends.; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [internal/recurring/git.go:BoardRef, internal/recurring/git.go:BoardLogAt, internal/recurring/git.go:Warner, internal/recurring/git.go:BoardLog, internal/recurring/boardlog_test.go, internal/recurring/testdata/boardlog.json]
estimate_lines: 220
easy: false
---

# Go that nothing runs yet: internal/recurring's board log takes a caller's arguments and paths, gives the board's ref, and warns once as idle_slots does

Needs BoardLog from recurring-go-git, which hard-codes `-- stories/`, gives '' on a failure with no warning and has no ref of its own (board/stories/recurring-go-git.md). holds and idle_slots read the same log with their own arguments and paths (bin/lib/flow_holds.py:30-41, bin/lib/flow_idle_slots.py:46-66, :228), so internal/recurring/git.go gains, beside BoardLog and with no change to what it gives:
- BoardRef: origin/HEAD when `rev-parse -q --verify` passes, else HEAD when it passes, else none (holds' and idle_slots' ref; recurring.py's own rule stays in BoardLog);
- BoardLogAt(ref, args, paths): `git log <ref> --first-parent --diff-merges=first-parent --no-renames <args> -- <paths>`, its stdout as bytes and git's failure (its exit code and stderr's first line, or `exit N`) as the error, each call bounded by RECURRING_GIT_SECONDS. The args carry -G^status:, --diff-filter=D, -1, -s and --format as each caller gives them. A caller decodes the bytes as its Python does: holds as text=True (pytext.Strict), idle_slots with errors replace (pytext.Text). BoardLog runs through it with `stories/`;
- Warner: idle_slots' one stderr warning. The first failure handed to it that is not quiet writes `warning: idle_slots: git <subcommand> in <board> failed (<why>): what it reads is left out` to the writer it holds (:46-54); later failures write nothing.
A Go test over pinned-date git fixtures (recurring-go-git's builder) pins each case to what holds' deleted() and idle_slots' board_ref, board_log and git gave, recorded once into internal/recurring/testdata/boardlog.json; the PR shows the python3 run. Cases: no origin/HEAD, no commit, no git repo (one warning, then none), a merge that deleted ./stories/<slug>.md, -G^status: on a story whose status changed on a branch, a path with a space.

**Done when:**
- (1) The Go test passes, and recurring-go-git's test passes with none of its lines changed. (2) On a worktree copy without .git it goes red when BoardRef takes HEAD while origin/HEAD verifies, when BoardLogAt drops --no-renames, and when the Warner writes a second line. The PR quotes the FAIL lines. (3) go test ./internal/layers/, go test ./... and scripts/select-tests.sh --run pass.
