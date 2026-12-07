---
kind: code
status: blocked
epic: port-status
port: true
depends_on: [swarms-go, swarms-fixtures, herdr-lists-go, path-hash-entry, where-switch, next-window-go, next-switch, nopy-expect, foundation-exit, port-lead-queue-agents]
needs: swarms-go: internal/swarms. swarms-fixtures: the fixtures and the speed row. herdr-lists-go: AgentRunner's Panes and Workspaces. path-hash-entry: internal/pathhash.PathHash, handed to internal/swarms. where-switch: the `where)` arm right above `swarms)` (bin/swarm.sh:891-895), which it deletes in the hunk this one deletes in. next-window-go: reportwindow's REPORT_SECONDS parse. next-switch: the helper next's wiring reads the SWARM_REPORT_* values with. nopy-expect: FX_EXPECT.; the epics this one waits on (foundation-exit, port-lead-queue-agents): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/swarms.go, cmd/swarm/swarms_test.go, bin/ported/swarms, bin/swarm.sh:swarms arm, bin/lib/agents.sh:swarms and swarms_read, docs/port/swarm-names.tsv:SWARM_AGENTS row, docs/port/swarm-names.tsv:SWARM_RECORD row, docs/port/swarm-names.tsv:SWARM_SEP row, docs/port/swarm-names.tsv:SWARM_WS row, docs/port/swarm-names.tsv:SWARM_PANES row, docs/port/exit-codes.tsv:swarms rows, tests/diff_fixtures_swarms_body.sh, tests/nopy_list.txt:swarms_body line, scripts/test-map.tsv:cmd/swarm swarms row]
estimate_lines: 200
easy: false
---

# swarm.sh swarms runs in Go, and its bash and inline python3 are gone

Needs swarms-go, swarms-fixtures, herdr-lists-go (Panes, Workspaces), path-hash-entry (PathHash), where-switch (the arm beside this one's), next-window-go (the REPORT_SECONDS parse: SWARM_REPORT_SECONDS, 30 by default), next-switch (the helper that reads it) and nopy-expect. Entry `swarms` in cmd/swarm/swarms.go, marker bin/ported/swarms. No arguments, or the die `swarms: takes no arguments (swarm.sh swarms)`. The workspace, pane and agent lists are read in that order, each under REPORT_SECONDS, read through next-switch's helper, so no new file names it. A failed or cut list dies `swarms: herdr's <kind> list was cut after N s` or `swarms: herdr gave no <kind> list`. internal/swarms runs over them with HOME, ` · `, the record's name and pathhash.PathHash. Delete swarms, swarms_read and the `swarms)` arm. docs/port/swarm-names.tsv: delete the SWARM_AGENTS, SWARM_RECORD and SWARM_SEP rows, since swarms was their one user. Drop agents.sh from the SWARM_WS and SWARM_PANES rows only where no other agents.sh line names them. docs/port/exit-codes.tsv's swarms rows name the Go; docs/port/names.tsv is frozen and stays. If the differential run shows a Python traceback case the Go cannot print, the PR adds its allow entry (P14), as tidy-panes-binary does. Body fixture fx_swarms_body runs the entry on the binary directly with a herdr stub and sets FX_EXPECT; its nopy line names python3, awk, sed and perl.

**Done when:**
- (1) tests/diff_run.sh --base <base> is clean on tests/diff_fixtures_swarms.sh, and tests/swarms_test.sh passes. (2) On a worktree copy without .git the cut fixture goes red when a cut list reads as no list, and the hash fixture when the entry hands internal/swarms a hash of the dir's name. The PR quotes the FAIL lines. (3) tests/nopy_test.sh passes with the swarms_body line. (4) CI's speed job passes on the PR. (5) tests/port_swarm_names_test.sh, tests/port_names_test.sh, tests/doc_check_test.sh, gofmt -l . (empty), go vet ./..., go test ./... (internal/layers included), shellcheck and scripts/select-tests.sh --run pass.
