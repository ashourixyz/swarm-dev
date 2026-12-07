---
kind: code
status: blocked
epic: port-hooks
port: true
depends_on: [readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers]
needs: the epics this one waits on (readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers): this epic is planned ahead of them, so every story waits until they land
touches: [internal/leadstop/cache.go, internal/leadstop/cache_test.go, internal/iface/stamp.go, internal/adapter/store/stamp.go, internal/adapter/store/stamp_test.go]
estimate_lines: 170
easy: false
---

# Go keeps lead-stop's step between stops, with no caller yet

Needs nothing from this epic or another. Adds files to internal/leadstop with no package comment (hook-stop-started-go owns doc.go; neither story needs the other's code). No caller: hook-stop-switch wires it. (1) Fresh (hooks/lead-stop.sh:173-189): the kept line, when the file's time is under LEAD_STOP_CACHE_SECONDS (60) old and not in the future, the line is not empty and not collect, and the caller's board check (hook-stop-started-go's BoardNewer, passed in) finds no story or epic newer than the file; nothing for the forbidden checkout, which the caller says. (2) Keep (:191-200): write the line to a temp file beside .swarm/lead/stop-step, give it the whole second <start> as its time, and rename it over the file; best effort; nothing for the forbidden checkout. The Store cannot set a file's time: add SetModTime in its own file, internal/iface/stamp.go, implemented in internal/adapter/store/stamp.go, so iface.go's Store is untouched.

**Done when:**
- (1) go test ./internal/leadstop/ ./internal/adapter/store/ pass, with cases recorded from the bash: a kept step 59 s and 61 s old, one dated in the future, a kept collect, a board check that says newer, the forbidden checkout (no read, no write); Keep's file time is the start's whole second. (2) On a worktree copy without .git, the test goes red with collect reused, with Keep dating the file to the write, and with the board check's answer ignored; the PR quotes the FAIL lines. (3) gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
