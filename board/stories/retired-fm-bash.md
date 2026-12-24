---
kind: code
status: blocked
epic: bash-retired
port: true
depends_on: [frame-go-wire, config-bash-moves, loop-exit, port-frame]
needs: frame-go-wire: no bash runs fm. config-bash-moves: writePrelude's own die prelude, which this deletes.; the epics this one waits on (loop-exit, port-frame): this epic is planned ahead of them, so every story waits until they land
touches: [internal/frontmatter/bash_compare_test.go, internal/frontmatter/golden_test.go, internal/frontmatter/testdata/harness.sh, internal/frontmatter/testdata/golden/, docs/port/tests.tsv:internal/frontmatter row]
estimate_lines: 200
easy: false
---

# The front-matter compare test checks the Go against recorded bash answers, and runs no bash

Needs frame-go-wire (port-frame: no bash runs fm, so a live comparison has nothing left to guard) and config-bash-moves (port-frame: writePrelude's own die prelude, which this deletes). HLD exception 1 ends here (HLD:278-281). Record what bash fm prints over internal/frontmatter's fixtures (testdata/board, testdata/state) and over a frozen copy of templates/docs' board files into testdata/golden/: each (file, key) pair read as the compare test reads it today, by the test's own bash side run once at the base. git mv bash_compare_test.go golden_test.go, and TestBashCompare becomes TestGolden: the Go over the same files must equal the recorded answers. The live board/ corpus leaves the test: no bash is left to compare it with. Delete testdata/harness.sh, checkBoardSh, writePrelude and the bash runner. bin/lib/board.sh is not edited: retired-bin-lib-gone deletes fm with the rest of bin/lib. docs/port/tests.tsv's row names the golden test.

Re-read (2026-12-24, reread-bash-retired, main 07122aafa): the bash runner grew. #1456 bounds the harness: harnessRun, harnessBudget and logProgress (internal/frontmatter/bash_compare_test.go:536-606), with TestHarnessTimeout (:703) and its helpers neverRun, readPids and alive (:759-794). #2057 gives the harness the real binary_run: bashCompareBuild (:247) builds the binary, runHarness sources bin/lib/binary.sh (:523), and writePrelude writes board_rel (:217-241). All of it goes with the runner, TestHarnessTimeout too, as it only tests that runner. No scripts/test-map.tsv row names internal/frontmatter or its harness, at the plan or on main (the catch-all :1235 maps them), so that touch is gone.

**Done when:**
- (1) No file under internal/frontmatter runs bash or names bin/lib, and internal/frontmatter/bash_compare_test.go is gone. (2) go test ./internal/frontmatter/ passes with as many fixture and template (file, key) cases as the compare test ran on the base, both counts in the PR. (3) On a worktree copy without .git, the Go keeping a quoted value's quotes, and the Go dropping a list's last item, each turn the golden test red; the PR quotes the FAIL lines. (4) gofmt -l . prints nothing; go vet ./... and scripts/select-tests.sh --run pass.
