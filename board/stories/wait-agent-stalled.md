---
kind: code
status: blocked
epic: port-wait-agent
port: true
depends_on: [stall-binary, bg-running-binary, test-running-binary, session-mtime-binary, base-port, readers-exit]
needs: stall-binary: internal/stall, story_for and stall_age. bg-running-binary: internal/bgtasks. test-running-binary: internal/testrun. session-mtime-binary: the newest own work. base-port: RepoDir.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/stall/stalled.go, internal/stall/stalled_test.go]
estimate_lines: 250
easy: false
---

# Go that nothing runs yet: agent_stalled, stall_reads, wait_activity and stalled_state

Uses stall-binary's story_for and stall_age, bg-running-binary's internal/bgtasks, test-running-binary's internal/testrun, session-mtime-binary's newest own work and base-port's RepoDir. SignHeld, WorkTime, ProcessInfo and signing's verdict come in as funcs, which wait-agent-stall-wire fills, so this has no dependency inside the epic. internal/stall/stalled.go, rule for rule: AgentStalled (agent_stalled: the story from story_for, age over the wait's start, the work time and the session's newest own work; only past stall_minutes the test run, then the background task, then each PR's updatedAt through iface.CodeHost under the bound it is given (wait-agent-call-bounds' WAIT_GH_SECONDS), then the age with the wait's start left out for SignHeld; prints `<min> bg=0 test=0 sign=0`), Reads (stall_reads: `bg=0|1 test=0|1 sign=0|1`, the sign read only for an agent with a story, no gh call), Activity (wait_activity: `activity=<on>|none`, the wait's own second counting as progress) and StalledState (stalled_state's two lines). Its files prefix their test doubles with the file's name.

**Done when:**
- (1) Go tests over fakes from the bash's recorded outputs: no story (not stalled), an age under stall_minutes, a test run, a background task, a PR updated since, a builder whose own age (the wait's start left out) holds it on a blocked signer, a stalled builder with its line, Reads with each read on and none, Activity with a commit in the wait's own second, a session line during the wait, and nothing. (2) On a worktree copy without .git, a test goes red with the PR read moved before the test-run read (gh asked for a busy builder), with the wait's start kept in SignHeld's age, and with Activity's own second not counted; the PR quotes the FAIL lines. (3) gofmt, go vet, go test ./... and the layer checks pass.
