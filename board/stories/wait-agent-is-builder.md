---
kind: code
status: blocked
epic: port-wait-agent
port: true
depends_on: [wait-agent-fixtures, frame-report-fields, readers-exit]
needs: wait-agent-fixtures: the fixtures that run is_builder, for the clean run. frame-report-fields: AGENTS_LOG and BUILDER_ROLES.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/waitagent/builder.go, internal/waitagent/builder_test.go, cmd/swarm/is_builder.go, cmd/swarm/is_builder_test.go, bin/ported/_is-builder, bin/lib/agents.sh:is_builder, docs/port/exit-codes.tsv:_is-builder rows]
estimate_lines: 120
easy: false
---

# is_builder runs in Go, and its bash runs the binary's _is-builder

Needs wait-agent-fixtures: its nudge and goal fixtures, which run is_builder, for the clean differential run. Uses frame-report-fields' AGENTS_LOG and BUILDER_ROLES. internal/waitagent/builder.go, rule for rule (bin/lib/agents.sh is_builder): IsBuilder, the role on the newest agents.tsv line of the name in BUILDER_ROLES. Entry `_is-builder <name>` in cmd/swarm/is_builder.go with its marker. Bash is_builder becomes one binary_run line, so wait_agent's bash and the lead's two callers (bin/lib/lifecycle.sh:3571 in `_lead-reads`, :3739 in manual_slug; prompt_lines' Bedrock caller has left bash) run the one copy (P3). It writes nothing; it joins READ_ONLY_COMMANDS in wait-agent-switch, the one story of this epic that edits that line, and binary_run logs no line until then. No test sources is_builder (the PR quotes the grep). This file holds no package comment and prefixes its test doubles with builder.

**Done when:**
- (1) Go tests for each role in BUILDER_ROLES, a critic, a name with two lines (the newest wins) and no line. (2) A cmd/swarm test runs `_is-builder` over a temp agents.tsv and exits 0 or 1 as the bash does. (3) tests/diff_run.sh --base <base> HEAD is clean on tests/diff_fixtures_wait.sh; tests/nudge_idle_test.sh and tests/epic_wait_session_test.sh pass. (4) On a worktree copy without .git, a Go test and the goal-on fixture go red with the oldest line read in place of the newest; the PR quotes the FAIL lines. (5) gofmt, go vet, go test ./..., the layer checks, shellcheck and scripts/select-tests.sh --run pass.
