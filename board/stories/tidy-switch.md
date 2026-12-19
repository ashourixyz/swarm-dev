---
kind: code
status: blocked
epic: port-close
risk: high
port: true
depends_on: [close-tidy-wire, close-panes-wire, close-tidy-fixtures, readers-exit, port-agent-starts]
needs: close-tidy-wire: runTidy; close-panes-wire: newTidyClosers; close-tidy-fixtures: the fixtures; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [bin/ported/tidy, cmd/swarm/tidy_entry.go, bin/lib/lifecycle.sh:tidy_panes, bin/lib/lifecycle.sh:tidy_worktrees, bin/lib/lifecycle.sh:tidy_board, bin/lib/lifecycle.sh:tidy_board_decided, bin/lib/lifecycle.sh:TIDY_DECIDED_HEAD, bin/lib/lifecycle.sh:tidy_board_when, bin/lib/lifecycle.sh:kb_size, bin/lib/lifecycle.sh:TIDY_BOARD_DAYS, bin/swarm.sh:tidy dispatch arm, tests/agent_state_test.sh:NO_SESSION_CALLER, tests/nopy_list.txt:tidy body lines, docs/port/exit-codes.tsv:tidy rows]
estimate_lines: 150
easy: false
---

# tidy runs in Go, and tidy's bash is gone

Needs close-tidy-wire's runTidy, close-panes-wire's newTidyClosers and close-tidy-fixtures' fixtures. risk high: tidy --yes closes panes and removes worktrees. P2's port PR for tidy. Marker bin/ported/tidy and its entry, registered together, passing newTidyClosers to runTidy; every form of tidy, --board included, goes to the binary. Delete from bin/lib/lifecycle.sh tidy_panes, tidy_worktrees, tidy_board, tidy_board_decided, TIDY_DECIDED_HEAD, tidy_board_when, kb_size and TIDY_BOARD_DAYS, and drop the tidy dispatch arm. tests/agent_state_test.sh: NO_SESSION_CALLER (:58) names tidy_panes, and its anchor loop checks the name is defined (:107), so the variable, its check and its anchor go together, not a table row. Repeat close-tidy-fixtures' mutation proofs on the Go (P2). Fix every doc and docs/port row that names a deleted function. nopy lines: tidy_worktrees_body names python3, awk, sed, perl and du; tidy_board_body names python3, awk, sed and perl.

Re-read note (lead-loop, https://github.com/ashourixyz/swarm-dev/pull/2056): tidy-watcher-close adds tidy fixtures; this story's clean diff_run must keep them clean.

Re-read (2026-12-18, reread-port-close, main 158a6edc): The tidy dispatch arm is at bin/swarm.sh:697-700. tidy_board_decided and TIDY_DECIDED_HEAD came after the plan, and tidy --board alone calls them, so they go with tidy_board. tidy_panes' `_tidy-panes` entry stays: the Go calls its rule in process.

**Done when:**
- (1) tests/diff_run.sh --base <the tree before> <head> is clean on every tidy fixture, with no allow entry. (2) tests/agent_state_test.sh and the tidy tests that select-tests.sh maps pass. (3) tests/nopy_test.sh passes with the two new lines, each FX_EXPECT met. (4) On a worktree copy without .git, each goes red on the Go: two tidy_worktrees reasons swapped, kb_size's MB step moved, 30 days read as 31, and tidy's body returning before its work (FX_EXPECT). The PR quotes the FAIL lines. (5) For each deleted function, a grep under bin/ and hooks/ finds no call and no definition; the PR quotes the grep. The speed job passes.
