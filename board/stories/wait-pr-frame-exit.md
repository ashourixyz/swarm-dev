---
kind: code
status: blocked
epic: port-wait-pr
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [bin/lib/binary.sh:binary_exec, bin/swarm.sh:dispatch ported line, bin/swarm.sh:EXEC_PORTED, tests/binary_dispatch_test.sh:exec in place cases]
estimate_lines: 130
easy: false
---

# A long-running ported command replaces swarm.sh's process, so a signal to its pid reaches the Go

Needs nothing. Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit and the epics before it. Today binary_run runs the binary as a child of a subshell (bin/lib/binary.sh:binary_run), and main runs wait-pr and watch with no traps of their own (bin/swarm.sh's READ_ONLY_COMMANDS). A TERM or HUP to swarm.sh's pid ends bash and leaves the child running: after the switches that child is the whole poll loop. Add binary_exec beside binary_run: the same exports, then `exec` of the binary in place of swarm.sh's own process. dispatch uses it for the names in a new constant, EXEC_PORTED (wait-pr and watch). These are read-only commands that main runs with nothing after dispatch, so nothing is skipped. While a name has no marker, dispatch runs its bash arm as today. A frame die before the exec (a bad config line, a binary binary_path cannot find or fetch) still runs the frame: for wait-pr its EXIT trap exits 2. After the exec, the binary's exit code is final, and no bash trap rewrites it. That drops the need for WAIT_PR_RED on the Go's path.

Keep the flakes fix in watch_cache_test.sh (ON=0.2 and the rename, https://github.com/ashourixyz/swarm-dev/pull/1119): it runs the file as main has it.

**Done when:**
- tests/binary_dispatch_test.sh, through a stand-in exec'd ported command that waits until signalled: a TERM to swarm.sh's pid leaves no process of the run alive; INT, TERM and HUP to the pid and to the group give the stand-in's own exit codes unchanged; for wait-pr, a missing SWARMDEV_BIN exits 2, not 1.
- Each case goes red on a worktree copy without .git with dispatch using binary_run for an EXEC_PORTED name; the missing-binary case goes red with the wait-pr trap removed; the PR quotes the FAIL lines.
- tests/wait_pr_test.sh and tests/watch_cache_test.sh pass as main has them (no marker yet, so the bash arms run).
- shellcheck and make check pass; scripts/select-tests.sh --run passes.
