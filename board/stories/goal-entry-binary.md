---
kind: code
status: blocked
epic: helpers-panes
costs: none
port: true
depends_on: [sessions-go, go-report-logs, helpers-shared-base, helpers-shared-report]
needs: go-report-logs (not started, no PR): report.SessionLog. sessions-go: internal/sessions.SessionID.; helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [internal/goalentry/goalentry.go, internal/goalentry/goalentry_test.go, cmd/swarm/goal_entry.go, bin/ported/_goal-entry, bin/lib/goal_entry.py, bin/lib/build.sh:goal_entry, docs/port/copies.tsv:goal_entry.py row, bin/swarm.sh:_goal-entry in READ_ONLY_COMMANDS, tests/events_test.sh:_goal-entry in RO_EXPECTED, tests/diff_fixtures_goal.sh, tests/nopy_list.txt:fx_goal_entry_body line, tests/speed_list.txt:goal_entry line]
estimate_lines: 220
easy: false
---

# goal_entry runs the binary, and goal_entry.py is gone

Needs SessionID from sessions-go and report.SessionLog from go-report-logs (not started, no PR). New rules package internal/goalentry, goal_entry.py's rule (:1-35). It answers set, continuing, met or `refused: <reason>`, from the newest goal_status entry (for the goal file's condition, whitespace aside) or /goal local_command since <since>. With a goal file and no such entry, it answers pasted when a queued_command's prompt, its pasted_content tags aside, starts with that /goal. Timestamps are read as fromisoformat reads them. Entry _goal-entry in cmd/swarm/goal_entry.go. build.sh's goal_entry runs it in place of python3. Delete goal_entry.py and copies.tsv's report→goal_entry.py row. Marker bin/ported/_goal-entry. _goal-entry writes nothing, so each joins READ_ONLY_COMMANDS (bin/swarm.sh:884) and RO_EXPECTED (tests/events_test.sh:181).

**Done when:**
- (1) Unit tests cover each kind: a goal_status for another condition skipped, an entry before since, a queued /goal paste, a timestamp with an offset and one with Z. (2) tests/diff_run.sh --base <base> is clean on fixtures in tests/diff_fixtures_goal.sh that run a builder start, `swarm.sh story <slug>` with goal on, with herdr and claude stubs over fixture logs. build_story (bin/lib/build.sh:653) sends the builder its /goal through send_goal (:726), whose wait reads goal_entry (:521): set, pasted then set, refused, and no entry by the bound. (3) The fixtures go red on a worktree copy without.git with the Go taking an entry before since. (4) tests/nopy_list.txt gains fx_goal_entry_body with python3: it runs `swarm.sh _goal-entry` on a log with a queued /goal paste, with stdout, stderr and exit status dropped and nothing run on a tree with no bin/ported/_goal-entry, so both trees match. tests/nopy_test.sh passes. (5) tests/events_test.sh passes.
