---
kind: code
status: blocked
epic: helpers-panes
costs: none
port: true
depends_on: [agent-state-go-check, bg-running-binary, go-resend-rows, goal-entry-binary, herdr-events-binary, login-site-binary, panes-records-go, panes-screen-go, prompt-lines-binary, prompt-took-binary, resend-site-binary, restart-took-binary, screen-sites-binary, session-mtime-binary, session-sites-binary, sessions-go, sign-blocked-binary, status-agents-binary, test-running-binary, tidy-panes-binary, watch-prs-binary, where-binary, helpers-shared-base, helpers-shared-report]
needs: go-resend-rows (https://github.com/redscaresu/swarm-dev/pull/1226, open, helpers-shared-events): internal/resend statusOf, which the anchor test names. agent-state-go-check: internal/layers/agentstatus_test.go. herdr-events-binary: internal/herdrwait's agentStatus and paneEvent. session-mtime-binary: internal/stuckrows listedStatus, and session_mtime.py's import gone. panes-records-go: herdrState, tidyPanes and tidy_panes.py's import gone. The other ports: their panes.py imports gone.; helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [bin/lib/panes.py, bin/lib/agents.sh:panes.py header, internal/layers/agentstatus_test.go:anchors, tests/agent_state_test.sh:panes.py arm, tests/agent_state_test.sh:session branch check, bin/lib/agents.sh:comments naming panes.py, bin/lib/lifecycle.sh:comments naming panes.py, bin/lib/merge.sh:comments naming panes.py, docs/port/swarm-names.tsv:rows naming panes.py]
estimate_lines: 290
easy: false
---

# panes.py is gone, and the Go check proves each function it allows exists

Needs every port of a panes.py importer merged (the depends_on stories): its 17 inline sites and its four.py importers (goal_entry, session_mtime, status_report, tidy_panes). Deletion and its anchors only: no site changes here. Delete bin/lib/panes.py: what the ports left of it, the records, session and screen readers (about 220 lines). Rewrite what is left of agents.sh's panes.py header (:3-26) to name internal/panes, internal/screen and internal/sessions. tests/agent_state_test.sh drops its panes.py arm (the def walk and the session-branch fallback) and its check that panes.py's agent_state has its session branch (:116). Its ALLOWED line for herdr_events stays, as the bash function does. The Go check gains an anchor test: each function it allows exists (herdrState, agentStatus, paneEvent, statusOf, listedStatus, tidyPanes), as the bash test's anchors do (:112-115). Each port fixed the comments naming what it moved. Fix any comment still naming panes.py, and say which in the PR. No swarm-names.tsv row may name panes.py once the ports merged; port_swarm_names_test.sh fails on one left, which this PR then fixes. The three comparison tests skip once panes.py is gone, and panes-compare-delete deletes them, before or after this merges. tests/lib_path_test.sh and port_sites_test.sh stay, because they still guard other epics' sites (see contradictions).

**Done when:**
- (1) bin/lib/panes.py is gone, and no file under bin/ or hooks/ imports or names it. (2) tests/agent_state_test.sh, tests/lib_path_test.sh and tests/port_swarm_names_test.sh pass. (3) The anchor test passes, and fails on a worktree copy without.git with herdrState renamed, and with listedStatus renamed. (4) go test./... passes; a comparison test panes-compare-delete has not yet deleted prints that it skipped because panes.py is gone.
