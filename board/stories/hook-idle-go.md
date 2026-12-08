---
kind: code
status: blocked
epic: v041-fixes-speed
port: true
depends_on: [hook-input-go, ]
needs: hook-input-go: internal/hookinput's Fields and ShellRead, which the entry reads the hook's JSON with.; the epics this one waits on (): this epic is planned ahead of them, so every story waits until they land
touches: [internal/agentstate/idle.go, internal/agentstate/idle_test.go, cmd/swarm/agent_idle.go, cmd/swarm/agent_idle_test.go, bin/ported/_agent-idle, scripts/test-map.tsv:internal/agentstate idle row]
estimate_lines: 220
easy: false
---

# Go that nothing runs yet: agent-state's report path, the herdr call it makes for working, idle and blocked

Needs hook-input-go: internal/hookinput's Fields and ShellRead, for the hook's JSON. agent-state.sh idle runs on every Stop of every agent, and starts python3, sed and a subshell before herdr. New file internal/agentstate/idle.go (hook-state-go, port-hooks, adds the /clear move and release to internal/agentstate later and reuses this): Report(fields, resume argv, pane, state, seq) is hooks/agent-state.sh's report path rule for rule: the pane's session is the arg after --resume, a session that is not the pane's reports nothing, and working, idle and blocked give `report-agent --source swarm --agent claude --state <s> --seq <seq> --agent-session-id <id> <pane> -- <argv...>`. A SessionEnd or SessionStart clear, and release, give Shell: the wrapper's sh path keeps them. Entry `_agent-idle <state> <resume file> <pane>` in cmd/swarm/agent_idle.go takes the seq from internal/clock first, reads the JSON on stdin, and prints herdr's args one a line then `end`, or `sh`; it starts nothing and writes nothing. Marker bin/ported/_agent-idle. hook-idle-switch wires it. cmd/swarm gains files from many stories of this epic at once: name every helper after its file, so two siblings never redeclare a name in the merge queue.

**Done when:**
- (1) go test ./internal/agentstate/ passes with Report cases: the pane's own session on Stop (report args), a nested session (nothing), no session_id (nothing), a SessionStart clear and a SessionEnd clear (Shell), release (Shell), a resume file with no --resume (nothing). (2) go test ./cmd/swarm/ passes with the entry printing the args then end for a Stop, and sh for a clear, its seq taken before stdin is read. Each case fails when its part is removed, proved on a worktree copy without .git (AGENTS.md).
