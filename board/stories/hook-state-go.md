---
kind: code
status: blocked
epic: port-hooks
port: true
depends_on: [store-start-methods, readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers]
needs: store-start-methods: Store.WritePrivate, a file made at 0600 whatever the umask.; the epics this one waits on (readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers): this epic is planned ahead of them, so every story waits until they land
touches: [internal/agentstate/decide.go, internal/agentstate/decide_test.go, internal/agentstate/testdata/, scripts/test-map.tsv:internal/agentstate row]
estimate_lines: 200
easy: false
---

# Go decides agent-state's release and /clear move, with no caller yet

Needs store-start-methods (merged): Store.WritePrivate (internal/iface/iface.go:264-267), for the marker and the argv temp file at 0600, as agent-state.sh's umask 077 makes them. internal/agentstate is on main (hook-idle-switch, #1586): Report (internal/agentstate/idle.go) decides working, idle and blocked, and hands every other case to the hook's sh path as Shell: a SessionEnd with reason clear, a SessionStart with source clear, and release. This story adds Decide for those, in internal/agentstate/decide.go, with no package comment (idle.go has it) and no caller: hook-state-switch wires it. Decide is hooks/agent-state.sh:69-93 rule for rule, over the fields as hookinput.Fields and ShellRead give them, the resume file, the pane and the seq. It reuses idle.go's idlePaneSession and idleReadLines and Report's report args, so the package keeps one copy of each. No session_id: nothing. SessionEnd with reason clear in the pane's own session writes <resume less .argv>.clearing holding the id, and nothing else. SessionStart with source clear and a marker under a minute old, as find -mmin -1 counts it, removes the marker and rewrites every line after a `--resume` line to the new id, through a temp file <resume>.<pid> renamed over it; a failed write does nothing more. Then the new id is the pane's session, so the event reports as Report reports it. A session that is not the pane's: nothing. release only on reason prompt_input_exit or logout, as `release-agent --source swarm --agent claude --seq <seq> <pane>`. Any other state: nothing. It reaches files only through iface.Store, returns the herdr args, and starts nothing. The seq is the caller's: `_agent-idle` reads it from internal/clock first (cmd/swarm/agent_idle.go:38), as the python3 printed time.time_ns() first (hooks/agent-state.sh:57).

Re-read (2026-12-24, reread-port-hooks, main dba9f730f): working, idle and blocked are Go already (Report), so Decide covers only what Report hands to Shell, and its tests add no case for a plain report.

**Done when:**
- (1) go test ./internal/agentstate/ passes with cases recorded from the bash, each argv, file and mode as the bash left them: SessionEnd clear in and out of the pane's session; SessionStart clear with a marker 10 s old, 70 s old and none, each with its report; release on logout, prompt_input_exit, clear and other; a resume file with two --resume lines, one whose last line has no LF, and an argv line with spaces. idle.go's tests pass unchanged. (2) On a worktree copy without .git, the test goes red with the marker's age ignored, with release on any reason, with the argv rewritten in place, and with the unterminated last line kept; the PR quotes the FAIL lines. (3) gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
