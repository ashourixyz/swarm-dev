---
kind: code
status: blocked
epic: port-wait-agent
port: true
depends_on: [store-start-methods, panes-runner-methods, agent-field-go, close-fields-go, frame-start-fields, frame-report-fields, readers-exit]
needs: store-start-methods: internal/dirlock and Store.MakeDir. panes-runner-methods: ReadPane. agent-field-go: Field for agent_status. close-fields-go: agentnames.Fields. frame-start-fields: PANE_DIR. frame-report-fields: AGENTS_LOG, EVENTS_LOG, BUILDER_ROLES and AGENT_NAME_MAX.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/panecheck/check.go, internal/panecheck/check_test.go, internal/panecheck/quiet.go, internal/panecheck/quiet_test.go, internal/panecheck/testdata/, scripts/test-map.tsv:internal/panecheck row]
estimate_lines: 270
easy: false
---

# Go that nothing runs yet: pane_check with its lock and record, turn_ended, stop_kind and pane_quiet

Uses store-start-methods' internal/dirlock and Store.MakeDir; panes-runner-methods' ReadPane; agent-field-go's Field for agent_status; close-fields-go's agentnames.Fields for an incident's slug= and role=, appended through internal/events (on main). Stop, StopID and Sum come in as funcs, which wait-agent-pane-wire fills with internal/screen's, so this has no dependency inside the epic. New rules package internal/panecheck, rule for rule: Check (pane_check: PANE_DIR/<name> as `<sum>\t<pane_at>\t<stop id>`, written through a temp file and a rename; pane_at from SWARM_WAIT_STARTED, passed in, or now on the first read; the lock PANE_DIR/<name>.lock taken once through dirlock with a one-minute stale clear, and the read run without it, writing and logging nothing, when that fails; a stop only once its turn ended and the pane moved past the resumed sum; the same stop by turn, or by line with no prompt; an api-error, model-error or auto-denied incident; an empty read sets nothing), TurnEnded (agent_status done or idle, read through Field, so no new reader for agent-state-go-check), StopKind (stop_kind) and Quiet (pane_quiet: pane_at stall_minutes old, with the background-task and test-run reads as funcs, and its `stuck: no output for <N>m (<pane>)` line). The pane read's bound comes in, filled with wait-agent-call-bounds' WAIT_HERDR_SECONDS. Its files prefix their test doubles with the file's name.

**Done when:**
- (1) Go tests over a temp store and fakes, from the bash's recorded outputs: a first read, an unchanged pane (pane_at kept), a changed one, a stop before its turn ended (none), a stop still on the resumed sum (none), the same stop read twice (one incident), a new stop after a resume with the same lines above (two), a stop with no prompt that scrolls (one), an empty read, a fresh lock held by another (no write, no incident), a lock two minutes old (cleared and taken), the lock at PANE_DIR/<name>.lock exactly, and eight goroutines on one stop (one incident). Quiet at stall_minutes less and more one, with a test run, and with a background task. (2) On a worktree copy without .git, a test goes red with the stale clear always on, with the write done without the lock, with the lock path changed and with the resumed sum ignored; the PR quotes the FAIL lines. (3) gofmt, go vet, go test ./... and internal/layers' checks pass.
