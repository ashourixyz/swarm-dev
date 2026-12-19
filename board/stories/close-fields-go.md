---
kind: code
status: blocked
epic: port-close
port: true
depends_on: [agent-name-cut-go, agent-field-go, frame-report-fields, readers-exit, port-agent-starts]
needs: agent-name-cut-go: this story waits on it, as both edit the same part (v041-fixes-speed). agent-field-go: internal/agentnames, which this adds files to; frame-report-fields: AGENT_NAME_MAX; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/agentnames/fields.go, internal/agentnames/fields_test.go, internal/closepanes/closed.go, internal/closepanes/closed_test.go]
estimate_lines: 260
easy: false
---

# Go that nothing runs yet: agent_name's per-byte cut, agent_fields, the pane-closed line's fields and tab_conductor

Needs agent-field-go's internal/agentnames, which this adds files to, and frame-report-fields' AGENT_NAME_MAX accessor. (1) Cut is on main: internal/agentnames' Cut (internal/agentnames/cut.go, https://github.com/ashourixyz/swarm-dev/pull/1601) is bash's agent_name (bin/swarm.sh:546-551) per byte, with the length a parameter, and it is not report.AgentNameCut, which works per code point (internal/report/text.go:269-277). Every close package cuts names through it, passing AGENT_NAME_MAX; this story adds no copy. (2) internal/agentnames/fields.go: Fields is agent_fields (bin/lib/agents.sh:406), rule for rule: the role from agents.tsv's newest line under the cut name; a -done name shorter than AGENT_NAME_MAX read as the name before it; the s-prefix rule; review-<slug> and conduct-<epic>; none for the backlog conductor; whole names at any length. BUILDER_ROLES, AGENT_NAME_MAX and the backlog name are parameters. (3) internal/closepanes/closed.go: PaneClosed (pane_closed, lifecycle.sh:2133: the recorded name, a retired one read through RETIRED_LOG's exact pane and name, `conductor` read as the name given) returns the pane-closed line's target and fields for the caller to append through internal/events. tab_conductor (:2151) is internal/agentnames' Conductors.Full on main (internal/agentnames/conductor.go, https://github.com/ashourixyz/swarm-dev/pull/2366): PaneClosed calls it, with no second copy. closed.go adds no doc comment and names its types and test doubles with a closed prefix (ClosedLine, ClosedDeps, closedFakeStore), so the three closepanes stories merge in any order; close-panes-go owns doc.go. Testdata records the bash's outputs.

**Done when:**
- (1) go test ./internal/agentnames/ ./internal/closepanes/ pass with cases from the bash's recorded outputs: a builder, a review agent, a conductor, the backlog conductor, an s-prefixed slug either way, a -done name, a 32-character name whole and cut, a retired pane's record, each equal to bash's. (2) On a worktree copy without .git, the -done rule applied at AGENT_NAME_MAX, and the backlog conductor given a slug, each go red; the PR quotes the FAIL lines. (3) gofmt, go vet and go test ./internal/layers/ pass.
