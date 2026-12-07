---
kind: code
status: blocked
epic: bash-retired
port: true
depends_on: [nopy-expect, loop-exit, port-frame]
needs: nopy-expect: the wrapper fixture's started mark and the self fixtures.; the epics this one waits on (loop-exit, port-frame): this epic is planned ahead of them, so every story waits until they land
touches: [tests/nopy_test.sh:nopy_wrap, tests/nopy_test.sh:self fixtures missing program]
estimate_lines: 60
easy: true
---

# Tests-only: nopy_test.sh fails a fixture whose program is missing, in place of counting it as run

Needs nopy-expect (helpers-reports: the wrapper fixture's started mark and the self fixtures beside fx_nopy_self_*, which this keeps). This re-scopes the later story of the same slug (no epic) into this epic; its file is rewritten, not copied. Tests only. tests/nopy_test.sh's launcher (nopy_wrap) writes `started` before it execs the command, so a fixture whose FX_CMD names a missing program counts as run (the v0.32.0 retro). Record the start only once the program is found, or fail the fixture when the exec fails, naming it. A self fixture, fx_nopy_self_missing, names a program that does not exist, and the test asserts it is red and named.

**Done when:**
- (1) make test TESTS=tests/nopy_test.sh passes, every fixture on tests/nopy_list.txt among them, and fx_nopy_self_missing's red is named in its output. (2) On a worktree copy without .git, `started` written before the exec again turns the fx_nopy_self_missing check red; the PR quotes the FAIL line. (3) scripts/select-tests.sh --run passes.
