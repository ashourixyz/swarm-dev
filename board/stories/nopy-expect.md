---
kind: code
status: blocked
epic: helpers-reports
port: true
depends_on: [helpers-shared-base, helpers-shared-sections]
needs: Nothing: tests only.; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [tests/nopy_test.sh:wrapper fixtures, tests/nopy_test.sh:listed fixture check, tests/nopy_test.sh:self fixtures, tests/nopy_test.sh:header, tests/nopy_list.txt:header comment]
estimate_lines: 80
easy: true
---

# Tests-only: nopy_test.sh fails a listed fixture that sets FX_EXPECT when its command exits non-zero or its stdout lacks that line

Tests only. tests/nopy_test.sh shows that a listed fixture's command started no barred program, and that it ran (:218-230), but not that it did its work. A command that exits early under the stubs, before its body, passes. A fixture may now set FX_EXPECT, one line its command's stdout must hold:
- the wrapper fixture records FX_EXPECT beside the fixture's started mark;
- for a listed fixture that set it, nopy_test.sh is red when the kept stdout (keep/nopy__<fx>/a/stdout) holds no such line, or the kept exit is not 0, and the line says which;
- a fixture with no FX_EXPECT is checked as today.
Two self-fixtures beside fx_nopy_self_*: fx_nopy_self_expect prints its line and exits 0, and is green; fx_nopy_self_expect_bad prints another line and exits 1, and the test asserts both of its reds are named. The header says what FX_EXPECT does, and tests/nopy_list.txt's header points at it. Every body fixture and whole-command line this epic adds sets FX_EXPECT. nopy-missing-program (status later) changes nopy_wrap, not these parts.

**Done when:**
- (1) make test TESTS=tests/nopy_test.sh passes, and every fixture already on tests/nopy_list.txt still passes. (2) On a worktree copy without .git, the expect self-check goes red when the exit check is dropped, and when the line check is dropped. The PR quotes the FAIL lines. (3) scripts/select-tests.sh --run passes.
