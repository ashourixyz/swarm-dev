---
kind: code
status: blocked
epic: port-reconcile
port: true
depends_on: [readers-exit, port-tell]
needs: none; the epics this one waits on (readers-exit, port-tell): this epic is planned ahead of them, so every story waits until they land
touches: [internal/fixmain/logs.go, internal/fixmain/logs_test.go]
estimate_lines: 250
easy: false
---

# Go that nothing runs yet: the failed runs' FAIL lines and the flaky notes, in internal/fixmain

Needs nothing from this epic. New internal/fixmain/logs.go (the package doc is on main, in fixmain.go), rule for rule from bin/lib/merge.sh:1877-1925: RunFailLines (gh run view's status polled at SWARM_MERGE_POLL, else MERGE_POLL through the frame's sleep scale, until completed or the deadline; --log-failed of the attempt; the third tab field, ANSI colour and timestamps taken off; lines holding FAIL as a word; 1 on a gh failure, 2 at the deadline); MainNotes(repo, target, ok) (the warning lines, and per flaky line the flaky: line and a flake event naming <target> with the run URL, the target passed in, since bash reads merge_pr's unexported MERGE_TARGET (bin/lib/merge.sh:1199,1909), under one FIX_MAIN_LOG_SECONDS deadline); CIData (control characters off, each line cut at FIX_MAIN_LINE_CHARS); RedNamesOnly (each URL after a CI_CONCLUSIONS word taken off); MainKey (the repo lower-cased, then the base). The time comes from internal/clock; every gh call runs within what is left of the deadline. Its unexported package-level names start with its file's stem, so stories sharing the package cannot collide.

**Done when:**
- (1) Go tests with a fake code host cover: a run still in progress then completed; a gh failure (1) and the deadline (2); an earlier attempt read at once; ANSI and timestamp stripping; FAIL as a word only; a warning and a flaky line with its event naming the target passed; CIData on control characters and a long line; RedNamesOnly keeping a name's own `(linux)`; MainKey on a mixed-case repo. (2) Each goes red on a worktree copy without .git with its rule broken; the PR quotes the FAIL lines. (3) Go testdata holds outputs recorded by running the bash on main over the same cases (the PR names the command that recorded them), and the Go tests match them, so no fixture story of this epic is needed first. gofmt -l . prints nothing; go vet ./... and go test ./... pass, the layer checks included.
