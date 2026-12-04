---
kind: code
status: blocked
epic: helpers-panes
costs: none
port: true
depends_on: [bg-running-binary, goal-entry-binary, login-site-binary, panes-records-go, panes-screen-go, prompt-lines-binary, prompt-took-binary, resend-site-binary, restart-took-binary, screen-sites-binary, session-mtime-binary, session-sites-binary, sessions-go, sign-blocked-binary, status-agents-binary, test-running-binary, tidy-panes-binary, watch-prs-binary, where-binary, helpers-shared-base, helpers-shared-report]
needs: Nothing from helpers-shared. panes-records-go, panes-screen-go and sessions-go: the three comparison tests. The importer ports: no Python importer of panes.py left.; helpers-shared-base (the store file methods, go-store-files) and helpers-shared-report (report.session_log in Go, go-report-logs): this epic is planned ahead of them, so every story waits until both land
touches: [internal/panes/compare_test.go, internal/screen/compare_test.go, internal/sessions/compare_test.go, internal/panes/records_test.go:moved cases, internal/screen/screen_test.go:moved cases, internal/sessions/sessions_test.go:moved cases]
estimate_lines: 280
easy: false
---

# The comparison tests of panes.py's Go are gone, their cases kept

Needs every port of a panes.py importer merged (the depends_on stories): exception 3 keeps a comparison test while the Python copy has an importer (HLD:278-281), and none is left then. Delete internal/panes/compare_test.go, internal/screen/compare_test.go and internal/sessions/compare_test.go. A case that only the comparison ran moves into its package's unit test, with the expected value the comparison showed, so no case is lost. It does not depend on panes-py-delete: each comparison test skips once panes.py is gone, so the two merge in either order, and with this one first panes.py has no importer left to compare for.

**Done when:**
- (1) The three files are gone, and go test./... passes. (2) The PR lists each case only a comparison had and the unit test it moved to, or says there was none. (3) Each moved case goes red with its rule broken, shown on a worktree copy without.git.
