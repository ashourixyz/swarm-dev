---
kind: code
status: blocked
epic: port-reports
risk: high
port: true
depends_on: [frame-board-fields, usage-estimate-binary, port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes]
needs: frame-board-fields: SWARMDEV_BOARD_IN_REPO and SWARMDEV_BOARD_REL in the same binary_run exports and frame fields, which this extends; it lands after it. usage-estimate-binary (helpers-panes): binary_run with binary_exe split out, the same function this changes; it lands after it; the epics this one waits on (port-board-readers, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes): this epic is planned ahead of them, so every story waits until they land
touches: [bin/lib/binary.sh:binary_run exports, cmd/swarm/frame.go:frame fields, cmd/swarm/frame_test.go:report fields case, tests/binary_dispatch_test.sh:report fields check, tests/binary_dispatch_test.sh:backlog conductor count check, docs/port/swarm-names.tsv:SWARM_FINDING_REVIEWERS row]
estimate_lines: 150
easy: false
---

# binary_run hands the binary the report constants and log paths bash holds

Needs the binary_run exports and frame fields as frame-board-fields leaves them, and binary_run as helpers-panes' usage-estimate-binary leaves it, with binary_exe split out. risk high: every binary entry, merge's _ci-gate among them, runs through the changed binary_run. Planned ahead of its dependency epics (2026-12-04): it waits until foundation-exit, board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines, helpers-panes and port-board-readers land.
The ported reports read values bash holds and the frame does not pass (bin/lib/binary.sh:binary_run):
- CLAUDE_PROJECTS (bin/lib/agents.sh:865);
- AGENTS_LOG, EVENTS_LOG and SESSIONS_DIR (agents.sh:869,874,957);
- the findings log, ${PROJECT_DIR}/.swarm/${FINDINGS_LOG_NAME};
- FINDING_REVIEWERS, BUILDER_ROLES, AGENT_KINDS, NO_AGENT_STARTS and AGENT_NAME_MAX;
- GH_CACHE (bin/lib/reports.sh:142), empty when SWARM_GH_CACHE is set empty;
- the backlog conductor's name (conductor_name backlog).
Deriving any of them in Go would copy bash's rule while bash keeps it, as frame-board-fields says of the board. So binary_run exports each as SWARMDEV_<NAME>, empty values included, and cmd/swarm/frame.go reads them into the frame. bash computes; the Go only reads. The backlog conductor's name starts basename, two tr and a cksum (conductor_name and path_hash, bin/lib/build.sh:2498-2515; agent_name, bin/swarm.sh:658-663). The cache is dropped: a lazy cache set on the first binary_run is lost at each $(...) its callers run it in. Computing it in the frame for every swarm.sh process would add those four starts to every run, most of which never read it. So binary_run derives it per call, and only for the entries that read it: outcomes, dataset and flow, one constant in bin/lib/binary.sh. Each runs once per swarm.sh process, so a run of one starts one cksum, as bash's outcomes_report does today (bin/lib/reports.sh:237), and every other entry starts none. For the others SWARMDEV_BACKLOG_CONDUCTOR is unset, and frame.go's accessor for it fails when it is unset, so an entry that reads it and is missing from the list dies at once.
It owns docs/port/swarm-names.tsv's SWARM_FINDING_REVIEWERS row for this epic, which outcomes-port, dataset-port, flow-port and retro-port each depend on it for. The ports read FINDING_REVIEWERS from the frame and add no file that names SWARM_FINDING_REVIEWERS. bin/lib/reports.sh keeps naming it in FINDING_REVIEWERS' comment (:11) until port-board-writers. So no port changes the row. This PR checks the row's files against the scan, and corrects them if the helper epics left them stale.
No command output changes.

**Done when:**
- (1) go test ./cmd/swarm/ has a case reading every new field, and one where the backlog accessor fails on an unset field.
- (2) tests/binary_dispatch_test.sh (its wrapper-fixture check) shows each reaches the binary, and GH_CACHE comes through empty when SWARM_GH_CACHE is set empty and as the default path when it is unset.
- (3) A new check in tests/binary_dispatch_test.sh, with a cksum stub first on PATH that logs each start: a binary_run of an entry outside the list starts none, also when bash runs binary_run twice in separate command substitutions, and a binary_run of outcomes starts exactly one and hands SWARMDEV_BACKLOG_CONDUCTOR equal to `swarm.sh _conductor backlog`'s line. The PR quotes the counts.
- (4) On a worktree copy without .git, FAIL lines where binary_run drops SWARMDEV_FINDING_REVIEWERS, and where it derives the name for every entry, quoted in the PR.
- (5) tests/port_swarm_names_test.sh and tests/events_test.sh pass, the speed job's rows are within bounds, and scripts/select-tests.sh --run passes.
