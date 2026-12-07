---
kind: code
status: blocked
epic: port-status
risk: high
port: true
depends_on: [foundation-exit, port-lead-queue-agents]
needs: the epics this one waits on (foundation-exit, port-lead-queue-agents): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/signals.go:report signal cleanup, cmd/swarm/signals_test.go:report signal cases, AGENTS.md:signals.go sentence]
estimate_lines: 120
easy: false
---

# Go that nothing runs yet: a report's cleanup on TERM, HUP or INT

Needs no story. Moved out of status-switch to keep it small and the chain 3 deep (contradictions). cmd/swarm/signals.go is the one cmd file that may import os/signal and syscall (AGENTS.md, Go layers). It gains one function a report entry calls at its start: on TERM, HUP or INT it cancels the context the report's reads run under, so exec.CommandContext kills the read in flight. Then it runs the given cleanup once and exits 128+N. That is how bash status ends on those signals once its EXIT trap (report_cleanup, bin/lib/merge.sh:2850-2853) has removed the skip file and the snapshot mark. A stop function the entry defers ends the catch. ci_gate's queued-wait catch (signals.go today) is unchanged. AGENTS.md's sentence on what signals.go catches (Working on this repository, Go layers) names the report's catch too. Nothing calls it yet: status-switch does. risk high: it widens the one file that may catch signals, which merge's queued wait runs through.

**Done when:**
- (1) cmd/swarm tests: a TERM, a HUP and an INT each cancel the context, run the cleanup once and exit 143, 129 and 130 (through an exit func the test swaps in); after the entry's stop, a signal runs no cleanup; ci_gate's signals_test.go cases pass unchanged. (2) On a worktree copy without .git the test goes red when the context is not cancelled and when the cleanup runs twice. The PR quotes the FAIL lines. (3) go test ./internal/layers/ passes, with signals.go still the one file importing os/signal and syscall; gofmt -l . (empty), go vet ./..., go test ./..., tests/doc_check_test.sh and scripts/select-tests.sh --run pass.
