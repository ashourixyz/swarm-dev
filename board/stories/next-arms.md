---
kind: code
status: blocked
epic: port-next
port: true
depends_on: [foundation-exit, port-release-gates]
needs: the epics this one waits on (foundation-exit, port-release-gates): this epic is planned ahead of them, so every story waits until they land
touches: [bin/swarm.sh:_next-reads arm, bin/swarm.sh:READ_ONLY_COMMANDS, tests/events_test.sh:RO_EXPECTED, bin/lib/merge.sh:next_bridge_reads beside report_wrappers, cmd/swarm/next_arms.go, cmd/swarm/next_arms_test.go, docs/port/swarm-names.tsv:SWARM_REPORT_AGENTS_FILE row, docs/port/exit-codes.tsv:_next-reads rows]
estimate_lines: 270
easy: false
---

# One batched bash arm answers the reads other epics own, under next's deadline and agent list

Needs nothing from a story. These reads stay bash until later epics port them, and those epics wait on readers-exit, which waits on port-next. So one dispatch arm, `_next-reads <kind> [name...]`, answers each kind of read in one bash start, as close-arms and tell-arms do for theirs. Its body is one function, next_bridge_reads, in bin/lib/merge.sh beside report_wrappers, which status keeps. Kinds:
- step: main_red's line with ci_data's text (bin/lib/merge.sh:2656, 2357) and no_agent_lines' lines and exit (bin/lib/lifecycle.sh:5215). next and _step read both on every call.
- report <name>...: for each name, agent_field's pane_id and agent_status any (bin/lib/agents.sh:2957), stop_kind (:1406), conduct_epic (bin/lib/build.sh:2560) and queued_lines (bin/lib/board.sh:866-878, which stays where it is), plus own_panes (agents.sh:104) once.
- holds <slug>...: no_agent_granted (lifecycle.sh:5176) and has_records (:1864) for each.
- rows <file>...: merge_rows with protected_holds read once (bin/lib/board.sh:2837-2898's review rows).
The arm runs under the report the Go started. When SWARM_REPORT_END is set it installs next_reads' wrappers itself (report_wrappers), so each herdr, gh and claude read is cut at that deadline and named in SWARM_REPORT_SKIP_FILE. `herdr agent list` is answered from the file SWARM_REPORT_AGENTS_FILE names, which holds the one list the Go read. With no file, the list failed, and every reader fails alike, as LEAD_AGENTS_OK does. queued_lines keeps its poll-cache context (WATCH_SHARE, next_queued). cmd/swarm/next_arms.go has one Go func per kind, taking the bridge runner as a func (the switch hands it bridge-deadline's bounded form), and parses the output as the bash callers do. The arm writes nothing, so it joins READ_ONLY_COMMANDS and tests/events_test.sh's RO_EXPECTED. SWARM_REPORT_AGENTS_FILE gets its docs/port/swarm-names.tsv row.

**Done when:**
- (1) A cmd/swarm test runs each Go func against fixture projects and gets what the bash functions print: a red main and a green one; a no-agent line, none, and the list failing; a field present and absent, with any; own panes; each stop kind; conduct_epic for an epic, the backlog and a cut name; has_records and no_agent_granted yes and no; merge_rows for a held and an unheld PR; queued lines for an epic's and the backlog's conductor.
- (2) With a herdr stub that counts its calls, a `report` call for three names makes no `herdr agent list` call when the agents file is given, and each reader fails when it names no file. A gh stub that sleeps past SWARM_REPORT_END is cut and named in the skip file.
- (3) tests/events_test.sh, tests/queue_test.sh, tests/no_agent_test.sh and tests/next_watch_cache_test.sh pass.
- (4) On a worktree copy without .git, the Go test goes red when `step` drops no_agent_lines' exit, and test (2) when the arm reads herdr's list itself. The PR quotes the FAIL lines.
- (5) shellcheck and go test ./..., the layer checks (internal/layers) and scripts/select-tests.sh --run pass.
