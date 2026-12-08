---
kind: code
status: blocked
epic: helpers-panes
port: true
depends_on: [watch-merged-line, panes-records-go, sessions-go, ci-gate-switch, helpers-shared-base, helpers-shared-report, codex-declines-binary]
needs: watch-merged-line: this story waits on it, as both edit the same part (v041-fixes-speed). codex-declines-binary (it edits the same docs/port/swarm-names.tsv SWARM_LIB row first); panes-records-go: internal/panes.AgentState and cmd/swarm/panes_env.go. sessions-go: internal/sessions.SessionState. ci-gate-switch: no package; the shared touches part bin/lib/merge.sh:watch_prs.; helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [internal/panes/waiting.go, internal/panes/waiting_test.go, cmd/swarm/waiting_agents.go, bin/ported/_waiting-agents, bin/lib/merge.sh:watch_prs, bin/lib/merge.sh:watch_prs comment, docs/port/sites.tsv:watch_prs row, docs/port/swarm-names.tsv:SWARM_LIB row, bin/swarm.sh:_waiting-agents in READ_ONLY_COMMANDS, tests/events_test.sh:_waiting-agents in RO_EXPECTED, tests/diff_fixtures_watch_waiting.sh, tests/nopy_list.txt:fx_waiting_agents_body line, tests/speed_list.txt:watch_waiting line]
estimate_lines: 170
easy: false
---

# watch's waiting-agents lines come from the binary

Needs AgentState and cmd/swarm/panes_env.go from panes-records-go, and SessionState from sessions-go. It also waits on ci-gate-switch (epic helpers-ci-gate-switch, not started). It needs nothing ci-gate-switch builds, but both list bin/lib/merge.sh:watch_prs in their touches (board/stories/ci-gate-switch.md:7), so they clash, and stories that clash across epics take a depends_on (AGENTS.md). Entry _waiting-agents <agents.tsv> in cmd/swarm/waiting_agents.go reads herdr's agent list on stdin. It reads own panes and the session listing through panes_env.go's SWARM_OWN and SWARM_SESSIONS, and the bash keeps both prefixes, so neither row changes. It prints one `<name> (<why>)` line per waiting agent of this project, as the inline program at merge.sh:3449-3460 does; the line rule goes in internal/panes/waiting.go. watch_prs runs it in place of python3, and a failure still changes nothing. This is merge.sh's only SWARM_LIB site, so drop merge.sh from swarm-names.tsv's SWARM_LIB row. Delete watch_prs' sites.tsv row. Fix the comment that names panes.py's agent_state (merge.sh:3444-3445). Marker bin/ported/_waiting-agents. _waiting-agents writes nothing, so each joins READ_ONLY_COMMANDS (bin/swarm.sh:884) and RO_EXPECTED (tests/events_test.sh:181).

**Done when:**
- (1) tests/diff_run.sh --base <base> is clean on fixtures in tests/diff_fixtures_watch_waiting.sh that run `swarm.sh watch` with herdr, claude and gh stubs: an agent waiting with a reason, one waiting with none, one in another project's pane, a codex agent herdr shows blocked, a failed claude list. (2) The fixtures go red on a worktree copy without.git with the Go taking herdr's status for an agent that has a session. (3) tests/nopy_list.txt gains fx_waiting_agents_body with python3: it runs `swarm.sh _waiting-agents` on a herdr list with one waiting agent on stdin, with stdout, stderr and exit status dropped and nothing run on a tree with no bin/ported/_waiting-agents, so both trees match. tests/nopy_test.sh passes. (4) tests/events_test.sh passes.
