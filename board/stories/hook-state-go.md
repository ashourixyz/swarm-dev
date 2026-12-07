---
kind: code
status: blocked
epic: port-hooks
port: true
depends_on: [store-start-methods, readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers]
needs: store-start-methods: Store.WritePrivate, a file made at 0600 whatever the umask.; the epics this one waits on (readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers): this epic is planned ahead of them, so every story waits until they land
touches: [internal/agentstate/agentstate.go, internal/agentstate/agentstate_test.go, internal/agentstate/testdata/, scripts/test-map.tsv:internal/agentstate row]
estimate_lines: 240
easy: false
---

# Go decides agent-state's report, release and /clear move, with no caller yet

Needs store-start-methods: Store.WritePrivate, for the marker and the argv temp file at 0600, as agent-state.sh's umask 077 makes them. New rules package internal/agentstate, with no caller: hook-state-switch wires it. Decide is hooks/agent-state.sh:40-63 rule for rule, over the fields as the hook's read leaves them (hookinput's ShellRead, applied by the caller), the resume file, the pane and the seq. No session_id: nothing. The pane's session is the line after the first `--resume` line of the resume file (:41). SessionEnd with reason clear in the pane's own session writes <resume less .argv>.clearing holding the id, and nothing else. SessionStart with source clear and a marker under a minute old, as find -mmin -1 counts it, removes the marker and rewrites every line after a `--resume` line to the new id, through a temp file <resume>.<pid> renamed over it; a failed write does nothing more. A session that is not the pane's: nothing. release only on reason prompt_input_exit or logout, as `release-agent --source swarm --agent claude --seq <seq> <pane>`. working, idle and blocked as `report-agent --source swarm --agent claude --state <s> --seq <seq> --agent-session-id <id> <pane> --` and each line of the resume file as `read -r` gives it, so a last line with no LF is dropped (:62). Any other state: nothing. It returns the herdr args and starts nothing. The seq is the caller's: hook-state-switch reads it from internal/clock first, as the python3 printed time.time_ns() first (:28).

**Done when:**
- (1) go test ./internal/agentstate/ passes with cases recorded from the bash, each argv, file and mode as the bash left them: each state; SessionEnd clear in and out of the pane's session; SessionStart clear with a marker 10 s old, 70 s old and none; release on logout, prompt_input_exit, clear and other; a resume file with two --resume lines, one whose last line has no LF, and an argv line with spaces. (2) On a worktree copy without .git, the test goes red with the marker's age ignored, with release on any reason, with the argv rewritten in place, and with the unterminated last line kept; the PR quotes the FAIL lines. (3) gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
