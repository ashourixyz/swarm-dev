---
kind: code
status: blocked
epic: helpers-panes
risk: high
costs: none
port: true
depends_on: [panes-records-go, helpers-shared-base, helpers-shared-report]
needs: panes-records-go (internal/panes: the records and agent state); helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [cmd/swarm/tidy_panes.go, bin/ported/_tidy-panes, bin/lib/tidy_panes.py, bin/lib/lifecycle.sh:tidy_panes, docs/port/swarm-names.tsv:SWARM_OWN row, docs/port/swarm-names.tsv:SWARM_SESSIONS row, docs/port/swarm-names.tsv:SWARM_TABS row, tests/diff_fixtures_tidy.sh, tests/speed_list.txt:tidy line, bin/lib/agents.sh:panes.py header intro, bin/swarm.sh:_tidy-panes in READ_ONLY_COMMANDS, tests/events_test.sh:_tidy-panes in RO_EXPECTED, tests/nopy_list.txt:fx_tidy_panes_body line, tests/nopy_list.txt:fx_tidy line, scripts/allow/stage-2/tidy-panes-binary.md]
estimate_lines: 200
easy: false
---

# tidy reads pane records and agent state through the binary, and tidy_panes.py is deleted

Uses internal/panes from panes-records-go. Uses cmd/swarm/panes_env.go from panes-records-go. Switches lifecycle.sh tidy_panes to the binary through a _tidy-panes entry, deletes tidy_panes.py, and adds the marker, the read-only lists and the swarm-names rows.

From its review: its fixtures add a -done agent herdr reports working, one reported blocked, plain-named idle and done agents, a recorded pane missing from herdr's pane list, and an agent list that is not JSON, has no result.agents, or has agents null. Each must close nothing, and the bad lists exit 1 with tidy's die. The dropped Python traceback gets its allow entry.

**Done when:**
- On each fixture the scope lists, tidy --yes closes nothing it should not, and a bad agent list exits 1 with tidy's die.
- Mutations on a worktree copy without .git each go red: the -done check moved before working and blocked; done read as retired; a bad agent list read as empty.
- The differential run is clean for tidy apart from the allow entry, and tidy starts no python3 (nopy_list.txt).
