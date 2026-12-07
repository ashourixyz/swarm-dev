---
kind: code
status: blocked
epic: port-status
port: true
depends_on: [session-tail-go, agent-state-go-check, foundation-exit, port-lead-queue-agents]
needs: session-tail-go: internal/sessiontail.LastWork. agent-state-go-check: internal/layers/agentstatus_test.go's allowlist, which this adds a function to.; the epics this one waits on (foundation-exit, port-lead-queue-agents): this epic is planned ahead of them, so every story waits until they land
touches: [internal/questionwaits/questions.go, internal/questionwaits/questions_test.go, internal/questionwaits/testdata/, internal/layers/agentstatus_test.go:allowlist, scripts/test-map.tsv:internal/questionwaits row]
estimate_lines: 200
easy: false
---

# Go that nothing runs yet: status's question: rows

Needs session-tail-go (internal/sessiontail.LastWork) and agent-state-go-check (the agent_status allowlist this joins). No planned story ports question_waits (bin/lib/lifecycle.sh:4435-4472). docs/port/sites.tsv:26-27 give it to helpers-panes, but no story names it, and status is its one caller (bin/lib/merge.sh:4668), so this epic takes it. New rules package internal/questionwaits, Questions rule for rule: nothing with no LEAD_STUCK file or no agent list; the agents herdr lists as blocked, idle or done, by name and pane (the one read of agent_status, in questionsLive, added to the allowlist); each agent's session from agents.tsv's 7-field rows; LEAD_SEEN's `prompt: ` lines holding `, exit: `; LEAD_STUCK's 6-field prompt rows at least question_minutes old and still listed, whose session log's LastWork (log path by report.SessionLog, on main) equals the row's work key. Each prints `  question: <agent> waiting <N> min, exit: <exit>`, the exit else `the user answers it in pane <pane>`. Files through iface.Store, now through internal/clock; question_minutes and the LEAD_STUCK and LEAD_SEEN paths are arguments, so no second literal of them (status-wiring passes the lead queue's own). Go testdata records the bash's outputs. Its scripts/test-map.tsv row.

**Done when:**
- (1) The Go test passes, each want as the bash printed it: a question past the limit; one under it; one herdr shows working; one whose session did work since; a seen exit; no stuck file; an agent list that is not JSON (nothing, as the bash's `|| true` gives). (2) On a worktree copy without .git it goes red when the limit check is dropped and when a working agent is kept. The PR quotes the FAIL lines. (3) go test ./internal/layers/ passes, and fails with questionsLive renamed. (4) go test ./... and scripts/select-tests.sh --run pass.
