---
kind: code
status: blocked
epic: helpers-panes
costs: none
port: true
depends_on: [panes-records-go, helpers-shared-base, helpers-shared-report]
needs: panes-records-go: internal/panes.PaneRecords, HerdrLabels, PaneWhere, and cmd/swarm/panes_env.go's SWARM_TABS.; helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [cmd/swarm/agent_where.go, bin/ported/_agent-where, bin/lib/agents.sh:agent_where_in, bin/lib/agents.sh:agent_where_in comment, docs/port/sites.tsv:agent_where_in row, docs/port/swarm-names.tsv:SWARM_STATE row, docs/port/swarm-names.tsv:SWARM_PANE_LIST row, bin/swarm.sh:_agent-where in READ_ONLY_COMMANDS, tests/events_test.sh:_agent-where in RO_EXPECTED, tests/diff_fixtures_where.sh, tests/nopy_list.txt:fx_agent_where_body line, tests/nopy_list.txt:fx_where line, tests/speed_list.txt:where line]
estimate_lines: 150
easy: false
---

# agent_where_in runs the binary

Needs PaneRecords, HerdrLabels, PaneWhere and cmd/swarm/panes_env.go from panes-records-go. Entry _agent-where in cmd/swarm/agent_where.go runs agent_where_in's program (agents.sh:3117-3135). It finds the agent by name among this project's panes, and prints its pane, workspace label and tab label tab-separated, or today's failure line. The agent, pane and workspace lists, the state dir, own panes and the name come as arguments. SWARM_TABS comes through panes_env.go, and the bash keeps that one prefix. The SWARM_NAME, SWARM_PANES, SWARM_STATE, SWARM_PANE_LIST and SWARM_WS prefixes go. Delete swarm-names.tsv's SWARM_STATE and SWARM_PANE_LIST rows: agent_where_in was their one user, while SWARM_NAME, SWARM_PANES and SWARM_WS keep agents.sh for other functions. Delete agent_where_in's sites.tsv row. Fix agent_where_in's doc, which says the labels are panes.py's (agents.sh:3110). Marker bin/ported/_agent-where. _agent-where writes nothing, so each joins READ_ONLY_COMMANDS (bin/swarm.sh:884) and RO_EXPECTED (tests/events_test.sh:181).

**Done when:**
- (1) tests/diff_run.sh --base <base> is clean on fixtures in tests/diff_fixtures_where.sh that run `swarm.sh where <agent>` with a herdr stub: an agent with labels, a tab with no label (its record's name and id), a workspace list that is not JSON, an agent in another project's pane, an agent list that is not JSON. (2) tests/nopy_list.txt gains fx_agent_where_body with python3: it runs `swarm.sh _agent-where` on the labelled agent's lists, with stdout, stderr and exit status dropped and nothing run on a tree with no bin/ported/_agent-where, so both trees match. tests/nopy_test.sh passes. It gains fx_where too if where starts no python3 by then. (3) The fixtures go red on a worktree copy without.git with the Go taking an agent outside this project's panes. (4) tests/events_test.sh passes.
