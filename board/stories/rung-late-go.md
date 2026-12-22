---
kind: code
status: blocked
epic: port-step-up
port: true
depends_on: [start-unclear-go, prompt-reads-go, agent-field-go, frame-start-fields, readers-exit, port-story, port-close]
needs: start-unclear-go: Unclear; prompt-reads-go: prompt.Settle; agent-field-go: Field; frame-start-fields: SLOW_PROMPT_TIMEOUT_MS; the epics this one waits on (readers-exit, port-story, port-close): this epic is planned ahead of them, so every story waits until they land
touches: [internal/rung/late.go, internal/rung/late_test.go]
estimate_lines: 130
easy: true
---

# Go that nothing runs yet: the late read of a new rung

Needs start-unclear-go's internal/startretry Unclear, prompt-reads-go's prompt.Settle, agent-field-go's Field and frame-start-fields' SLOW_PROMPT_TIMEOUT_MS. internal/rung gains late.go: Late (rung_late, bin/lib/lifecycle.sh:339-357). An err naming agent_blocked fails. Else only an err startretry.Unclear takes goes on, so the three phrases keep one copy (start_unclear is internal/startretry's Unclear, internal/startretry/unclear.go:16, which bash runs as `_start-unclear`, bin/lib/build.sh:212; rung_late lists the same three). No pane id fails. Then the warning naming who and SLOW_PROMPT_TIMEOUT_MS/1000 seconds, and prompt.Settle against a fresh agent (idle, -) over SLOW_PROMPT_TIMEOUT_MS/5000 reads: taken is 0, again idle 1, anything else printed and 2. Every message word for word. rung-late-switch gives it its entry; step-up-wire and restart-switch call it.

**Done when:**
- (1) go test ./internal/rung/ passes with Late's cases recorded from the bash: each of the three texts, agent_blocked, no pane, taken, again idle and unsure. (2) On a worktree copy without .git each goes red: agent_blocked let through, unsure read as taken. The PR quotes the FAIL lines. (3) gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
