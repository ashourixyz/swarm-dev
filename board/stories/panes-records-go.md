---
kind: code
status: blocked
epic: helpers-panes
risk: high
costs: none
port: true
depends_on: [helpers-shared-base, helpers-shared-report]
needs: Nothing open from helpers-shared: Store.Glob and IsFile are on main, since go-store-files has merged (f2b2a06f, https://github.com/redscaresu/swarm-dev/pull/1209).; helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [internal/panes/records.go, internal/panes/records_test.go, internal/panes/compare_test.go, cmd/swarm/panes_env.go]
estimate_lines: 200
easy: false
---

# panes.py's pane records and agent state run as Go, with no caller yet

Uses Store.Glob and IsFile, on main since go-store-files merged (f2b2a06f). New rules package internal/panes: PaneRecords, HerdrLabels, PaneIDs, PaneWhere and AgentState (panes.py:3-46). PaneRecords reads the tab files in the state dir by name, skips *.tmp, and keeps a pane's first record. AgentState takes the session's word as panes' own type, so internal/panes imports no other rules package. Its herdr fallback sits in its own function, herdrState, the one place agent-state-go-check allows a read of agent_status. A comparison test runs panes.py's functions and the Go over the same state dirs and herdr lists (exception 3, HLD:278-281). It skips, with a line saying so, once bin/lib/panes.py is gone, so panes-py-delete and panes-compare-delete can merge in either order; panes-compare-delete deletes it. Port tidy_panes.py through it: entry _tidy-panes in cmd/swarm/tidy_panes.go, function tidyPanes, the one caller of AgentState with no session. lifecycle.sh's tidy_panes runs `binary_run _tidy-panes` in place of python3 (:2167), with the same arguments, its SWARM_OWN prefix and its die. Add cmd/swarm/panes_env.go, the one Go file that names SWARM_OWN, SWARM_SESSIONS and SWARM_TABS for this epic's entries. Later ports then keep bash's env prefixes, and only the story that deletes a.py file edits those rows. Delete tidy_panes.py. agents.sh's panes.py header says status and tidy each import it (:3-4): say status alone. Marker bin/ported/_tidy-panes. _tidy-panes prints the panes to close and closes none, so it joins READ_ONLY_COMMANDS (bin/swarm.sh:884) and RO_EXPECTED (tests/events_test.sh:181). risk is high because tidy --yes closes the panes it prints: an AgentState that reads a working agent as retired or empty closes that agent's pane.

This story is the rules package and cmd/swarm/panes_env.go (the frame values the pane entries read), with no caller: tidy moves to it in tidy-panes-binary. From its review: the comparison cases are \r and \x1c in a record, bad UTF-8, a dotfile and a *.tmp in the state dir, two records of one pane, and a -done name under each of working, blocked, idle, done and missing status. herdr's agent record is a map, or raw JSON read in herdrState, with no agent_status struct tag outside it, as agent-state-go-check allows. Say whether internal/pytext may be imported.

**Done when:**
- The Go records and agent state match panes.py on every comparison case the scope lists, in internal/panes/compare_test.go.
- agent state checks blocked and working before the -done name, as panes.py:40-45 does; moving the -done check first goes red.
