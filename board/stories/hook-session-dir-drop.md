---
kind: code
status: blocked
epic: port-hooks
port: true
depends_on: [hook-reminder-switch, hook-stop-switch, hook-session-dir-go, readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers]
needs: hook-reminder-switch and hook-stop-switch: the last two callers of bash session_dir gone. hook-session-dir-go: its wrapper and entry, which this deletes.; the epics this one waits on (readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers): this epic is planned ahead of them, so every story waits until they land
touches: [hooks/lead-session.sh:session_dir, hooks/lead-session.sh:header, cmd/swarm/session_dir.go, bin/ported/_session-dir, scripts/test-map.tsv:cmd/swarm/session_dir row]
estimate_lines: 40
easy: true
---

# bash session_dir and its _session-dir entry go once no hook calls them

Needs hook-reminder-switch and hook-stop-switch: neither hook calls bash session_dir after them. hook-session-dir-go: the wrapper and entry this deletes, its touches part. hooks/ is protected: the user merges this PR. Delete session_dir and its header line from hooks/lead-session.sh, with cmd/swarm/session_dir.go, bin/ported/_session-dir and its scripts/test-map.tsv row. lead_project stays for bin/lib/lifecycle.sh until port-frame deletes the file (the epic's constraint). Correct the file's header, which says both hooks source it.

**Done when:**
- (1) grep finds no session_dir in hooks/ or bin/, and no _session-dir in cmd/swarm or bin/ported. (2) tests/lead_stop_test.sh, tests/user_caught_reminder_test.sh, tests/live_logs_test.sh and tests/hooks_json_test.sh pass, and tests/diff_run.sh --base <base> HEAD is clean on tests/diff_fixtures_hooks.sh. (3) gofmt -l . prints nothing; go vet ./..., go test ./... (cmd/swarm's marker check included) and scripts/select-tests.sh --run pass.
