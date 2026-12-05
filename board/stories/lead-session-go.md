---
kind: code
status: blocked
epic: port-reports
risk: high
port: true
depends_on: [panes-runner-methods, panes-records-go, flow-cmd-fixtures, nopy-expect, port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes]
needs: panes-runner-methods: iface.AgentRunner's methods and the herdr adapter's files, which ListAgents joins; panes-records-go: the internal/panes package, which SessionForPane joins; flow-cmd-fixtures: fx_flow_lead, the public oracle; nopy-expect: FX_EXPECT, which the body fixture sets; the epics this one waits on (port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes): this epic is planned ahead of them, so every story waits until they land
touches: [internal/iface/iface.go:AgentRunner, internal/adapter/herdr/agents.go, internal/adapter/herdr/agents_test.go, internal/panes/session.go, internal/panes/session_test.go, internal/panes/testdata/session.json, cmd/swarm/session_for_pane.go, cmd/swarm/session_for_pane_test.go, bin/ported/_session-for-pane, bin/lib/agents.sh:session_for_pane, tests/diff_fixtures_session.sh, tests/nopy_list.txt:session_body line, scripts/test-map.tsv:internal/panes session row]
estimate_lines: 240
easy: false
---

# The agent runner lists herdr's agents, session_for_pane runs in Go as the binary's _session-for-pane entry, and bash's session_for_pane runs it

Needs AgentRunner from panes-runner-methods, internal/panes from panes-records-go, fx_flow_lead from flow-cmd-fixtures and FX_EXPECT from nopy-expect. risk high: session_for_pane runs in require_claude on every agent start (bin/lib/agents.sh:157) and in upgrade's resume (bin/lib/lifecycle.sh:6648), and the new 10 s bound changes what a hung herdr does there. Planned ahead of its dependency epics (2026-12-04): it waits until foundation-exit, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes and port-board-readers land.
flow counts the calling session as lead: session_for_pane (bin/lib/agents.sh:876-879) reads `herdr agent list` through json. No planned story gives the Go that list, and once flow is Go no bash can pass the id in. require_claude (agents.sh:157) and lifecycle.sh:6648 call it too.
- iface.AgentRunner gains ListAgents(bound) ([]byte, error). It runs `herdr agent list` from PATH under context.WithTimeout, in internal/adapter/herdr/agents.go. HERDR_LIST_SECONDS is 10 s; the call has no bound today.
- internal/panes/session.go: SessionForPane(list, pane) returns the agent_session.value of the agent whose pane_id equals pane, as the json expression reads it. It returns found, absent (no such agent, agent_session null or no value) and failed (not JSON, no result.agents) apart. A pane_id that is a number never matches, as Python's == does.
- Entry `_session-for-pane <pane>` in cmd/swarm/session_for_pane.go prints the id, with marker bin/ported/_session-for-pane. It is its own entry, not a `_reader` form, for the reason story-text-go gives, and stays out of READ_ONLY_COMMANDS, as only binary_run runs it. It prints nothing, exit 0, when herdr fails or is cut, the list does not parse or nothing matches, as `|| true` does.
- bash session_for_pane becomes one `binary_run _session-for-pane "$1"` line (P3).
No AgentRunner test double exists on main or in a planned story (internal/layers/classes_test.go maps the type alone), so none changes. Comparison testdata recorded from the bash json expression: a match, none, agent_session null, value missing, pane_id a number, not JSON, result missing. Body fixture fx_session_body in tests/diff_fixtures_session.sh with an FX_HERDR stub, two-tree, both trees running the same read: on a tree without bin/ported/_session-for-pane it runs that tree's own bash session_for_pane, a `bash -c` that evals the function's lines from bin/lib/agents.sh, with json from bin/swarm.sh:711 (sed over them) with the frame's values set, so the base runs its bash and not a copy; on a tree with the marker, the tree's binary directly as `_session-for-pane ...` with the SWARMDEV_ frame the fixture sets, never through swarm.sh, whose frame starts awk (port-frame's). Stdout, stderr, exit and calls are all compared, nothing dropped. Once this PR merges every base has the marker, so the bash side runs only in this PR's own run. tests/diff_run.sh sources the fixture files by glob, so no test names this one and it adds no docs/port/tests.tsv reach (tests/port_tests_list_test.sh:15). It sets FX_EXPECT to the pane's session id (nopy-expect). tests/nopy_list.txt gains `session_body python3 awk sed perl`.

**Done when:**
- (1) The Go test passes, each want as the bash gave it. An adapter test returns a stub herdr's output and cuts one that sleeps past the bound.
- (2) tests/diff_run.sh --base <base> <head> is clean on fx_session_body and on fx_flow_lead (flow-cmd-fixtures, once on main), and tests/nopy_test.sh passes with its line.
- (3) On a worktree copy without .git, the Go test goes red when a numeric pane_id matches, the adapter test when the bound is dropped, and tests/nopy_test.sh and the fixture's diff with the _session-for-pane entry dropped from the table, its marker kept. The PR quotes the FAIL lines.
- (4) internal/layers' process-start and deadline checks, go test ./... and scripts/select-tests.sh --run pass.
