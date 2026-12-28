---
kind: code
status: ready
port: true
touches: [cmd/swarm/step_up_note_test.go:TestStepUpNoteListCutAtTheWait, cmd/swarm/lead_wait_test.go:TestLeadWaitFixRunStarts, cmd/swarm/lead_wait_test.go:newLeadWaitTestFix]
estimate_lines: 40
easy: true
---

# Two Go tests stop failing on a busy Mac

Two tests fail on and off on this Mac, on main too, so builders stop to rerun a suite whose change is fine. Only test code changes.

- TestStepUpNoteListCutAtTheWait gives its stub herdr 500 ms to start and log its call. A new script takes about 470 ms just to start here, so the bound can kill it before it writes, and the log reads empty. frame-events-go's builder saw 3 failures in 10 runs on its branch and 4 in 10 on main. Give the stub time to start, and keep the bound well under the 5 s the test allows and the 30 s the stub sleeps.
- TestLeadWaitFixRunStarts reads the machine's own process list, and a fix run waits while any `swarm.sh merge` runs. So it fails whenever the swarm is merging. Give the test a process list of its own, through the hook the code already has. If there is none, stop and tell the lead what the smallest one would be.

**Done when:**
- TestStepUpNoteListCutAtTheWait passes 20 runs out of 20 (`go test -count=20 -run`), and the PR quotes the count on the base beside it.
- TestLeadWaitFixRunStarts passes with a process running whose command line reads as `swarm.sh merge`, and the PR shows it failing on the base with the same process running.
- On a worktree copy without .git, each test still goes red for what it guards: the list read ignoring its bound, and the fix run started with FixStart's argv in the wrong order. The PR quotes both FAIL lines.
- No file outside `_test.go` changes, and `go test ./cmd/swarm/` passes.
