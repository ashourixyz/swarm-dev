---
kind: code
status: blocked
epic: port-hooks
port: true
depends_on: [readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers]
needs: the epics this one waits on (readers-exit, port-guard, lead-wait-fixes, port-board-pr, port-board-writers): this epic is planned ahead of them, so every story waits until they land
touches: [tests/gh_calls_test.sh:signal cases, tests/gh_conditional_test.sh:signal cases]
estimate_lines: 200
easy: false
---

# The gh shim's signal and exit-code contract is pinned on the bash: deaths, ignored signals, background jobs and conditional reads

Needs nothing from this epic or another. Tests only, on the bash (P2 step 1), so ghshim-run-go and ghshim-switch repeat each case on the Go. The stub gh logs the signal it got and its own INT and QUIT dispositions (perl's %SIG reads IGNORE for one ignored at start). Each case runs in a child process, so a signal never reaches the test itself. tests/gh_calls_test.sh gains: a stub that dies on TERM by default (the shim exits 143); one that kills itself with KILL (137); an INT to the shim, with the stub logging TERM and the shim exiting 130; a shim started with HUP ignored and one with INT ignored, where that signal is sent and gh runs to its own exit code, never told; the shim started as an `&` job of a script, where the stub sees INT and QUIT ignored; and a stub that leaves a sleeping child holding stdout, where the shim exits once gh does. tests/gh_conditional_test.sh gains signal cases on a conditional read (codex): a TERM during a 200 with an ETag keeps no file and writes no rate line; one with a kept answer and a 304 serves nothing and exits as gh; one on a many-page answer runs gh once, with no plain second call. Each keeps gh's exit code, stdout and stderr.

**Done when:**
- (1) tests/gh_calls_test.sh and tests/gh_conditional_test.sh pass on the bash. (2) On a worktree copy without .git, a shim copy that forwards INT as INT makes the TERM-logged case red, one that drops the `sig` check before keep_answer makes the 200 case red, and one that re-runs after a signal makes the many-page case red; the PR quotes the FAIL lines. (3) scripts/select-tests.sh --run passes.
