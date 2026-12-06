---
kind: code
status: blocked
epic: port-wait-agent
port: true
depends_on: [herdr-events-binary, readers-exit]
needs: herdr-events-binary: internal/herdrwait and its agentStatus.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/waitagent/herdr.go, internal/waitagent/herdr_test.go, internal/herdrwait/reply.go, internal/herdrwait/reply_test.go]
estimate_lines: 250
easy: false
---

# Go that nothing runs yet: herdr_step and herdr_wait, the wait for an agent with no session

Uses herdr-events-binary's internal/herdrwait for the event stream, and its agentStatus for the agent_status in `herdr agent wait`'s reply, through an exported wrapper in a new file of that package, so the read stays in a function agent-state-go-check allows. New rules package internal/waitagent; this file holds no package comment (wait-agent-command-go's doc.go does) and prefixes its test doubles with herdr. internal/waitagent/herdr.go, rule for rule: Step (herdr_step: the event stream for the step, else AgentWait for what it left, idle/blocked/done/gone printed, 1 on a timeout read from stderr's "timeout", 2 on any other failure or no status) and HerdrWait (herdr_wait: STALL_POLL_MS steps; between steps the stall, then pane_check and pane_quiet; a step failing other than by timing out ends the stepping, and the last step fails with the step's stderr and the last; on a wait --past, past_pushed after every step, the last too, with `pushed <sha>`). The stream, AgentWait with its bound, the stall, the pane check, the quiet read, past_pushed and the clock come in as funcs in a Deps of its own, which wait-agent-switch fills.

**Done when:**
- (1) Go tests over fakes from the bash's recorded outputs: a stream that answers idle; no socket, then AgentWait idle; a stream failing with time left; AgentWait timing out on every step to the timeout (exit 1, both stderr texts); a step failing with 2 mid-way; a stall after the second step; a quiet pane; a push seen after the last step. (2) On a worktree copy without .git, a test goes red with the stall read before the step, with the step's stderr dropped from a failure, and with past_pushed skipped on the last step; the PR quotes the FAIL lines. (3) gofmt, go vet, go test ./... and internal/layers' checks (agentstatus included) pass.
