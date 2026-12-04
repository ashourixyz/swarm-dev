---
kind: code
status: blocked
epic: helpers-panes
costs: none
port: true
depends_on: [helpers-shared-base, helpers-shared-report]
needs: Nothing from helpers-shared: pure rules over text.; helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [internal/screen/screen.go, internal/screen/screen_test.go, internal/screen/compare_test.go, tests/pane_prompt_test.sh]
estimate_lines: 280
easy: false
---

# panes.py's pane-screen readers run as Go, and pane_prompt_test.sh becomes a Go test

No deps. New rules package internal/screen: usage_limit, box_borders, input_box, unsent_brief, turn_lines and stuck_kind, with their patterns (panes.py:332-349,384-454). Export UsageLimit, InputBox, UnsentBrief, StuckKind and the patterns callers read (BoxPrompt, MidCommand, ManualMode). Each regexp is a literal (internal/layers' variable-pattern check). tests/pane_prompt_test.sh becomes a Go test over tests/fixtures/panes, keeping each of its cases, and is deleted (docs/port/tests.tsv:111 becomes-a-Go-test). A comparison test runs panes.py's functions and the Go over the same fixtures plus usage-limit screens (exception 3). It skips, with a line saying so, once bin/lib/panes.py is gone, so panes-py-delete and panes-compare-delete can merge in either order; panes-compare-delete deletes it. Nothing calls the Go yet.

**Done when:**
- (1) The Go test gives each fixture in tests/fixtures/panes the kind pane_prompt_test.sh gave it. (2) The comparison test passes over those fixtures and three usage-limit screens: the live dialog, one quoted under a later prompt, the waiting line. (3) It goes red when StuckKind alone takes a menu inside the input box as a prompt, when UsageLimit alone drops the no-prompt-line rule, and when panes.py's stuck_kind alone does the first, each shown on a worktree copy without.git.
