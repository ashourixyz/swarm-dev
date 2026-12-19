---
kind: code
status: blocked
epic: port-close
risk: high
port: true
depends_on: [close-idle-wire, close-panes-wire, close-idle-fixtures, close-tests-outside, readers-exit, port-agent-starts]
needs: close-idle-wire: runCloseWhenIdle; close-panes-wire: newIdleClosers; close-idle-fixtures: the fixtures; close-tests-outside: conductor_close_test.sh's events reader; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [bin/ported/_close-when-idle, cmd/swarm/close_idle_entry.go, bin/lib/lifecycle.sh:close_idle_wait, bin/swarm.sh:_close-when-idle dispatch arm, tests/agent_state_test.sh:close_idle_wait row, tests/binary_dispatch_test.sh:close fields check, tests/conductor_close_test.sh:waiter pid case, tests/diff_fixtures_close_idle.sh:conductor fixtures, tests/nopy_list.txt:close idle body line, docs/port/exit-codes.tsv:_close-when-idle rows]
estimate_lines: 110
easy: false
---

# The idle pane's waiter runs in Go, and close_idle_wait is gone

Needs close-idle-wire's runCloseWhenIdle, close-panes-wire's newIdleClosers, close-idle-fixtures' fixtures and close-tests-outside's rewritten conductor_close_test.sh. risk high: the waiter closes retired panes unattended. P2's port PR for `_close-when-idle`. Marker bin/ported/_close-when-idle and its entry, registered together, passing newIdleClosers to runCloseWhenIdle. Delete close_idle_wait from bin/lib/lifecycle.sh and drop the _close-when-idle dispatch arm. close_when_idle, the bash starter, stays (contradictions). tests/agent_state_test.sh drops close_idle_wait from its ALLOWED table. Repeat close-idle-fixtures' mutation proofs on the Go (P2). Fix every doc and docs/port row that names close_idle_wait. nopy line: close_idle_body names python3, awk, sed and perl.

From the plan PR's codex pass: this slug was idle-switch, which a helpers-flow-queues story already uses for flow's idle_slots port; renamed so neither overwrites the other.

**Done when:**
- (1) tests/diff_run.sh --base <the tree before> <head> is clean on every idle fixture, with no allow entry. (2) tests/conductor_close_test.sh and tests/agent_state_test.sh pass. (3) tests/nopy_test.sh passes with the new line, its FX_EXPECT met. (4) On a worktree copy without .git, each goes red on the Go: the waiter's retired-name check dropped, herdr's state read before the session's, and the body returning before its work (FX_EXPECT). The PR quotes the FAIL lines. (5) A grep under bin/ and hooks/ finds no call and no definition of close_idle_wait; the PR quotes it. The speed job passes.
