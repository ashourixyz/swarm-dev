---
kind: code
status: blocked
epic: bash-retired
port: true
depends_on: [loop-exit, port-frame]
needs: the epics this one waits on (loop-exit, port-frame): this epic is planned ahead of them, so every story waits until they land
touches: [internal/touchesrows/text_compare_test.go:Python runner, internal/touchesrows/files_compare_test.go:TestFilesMatchPython, internal/touchesrows/idle_compare_test.go, internal/touchesrows/testdata/py/]
estimate_lines: 220
easy: false
---

# The touchesrows text and file-reader compare tests check the Go against recorded touches_rows.py answers

Needs no story. internal/touchesrows/text_compare_test.go and files_compare_test.go run bin/lib/touches_rows.py beside the Go (files_compare_test.go:394,407: TestFilesMatchPython's front-matter, entries, events and time cases). Each records its Python side's answers into internal/touchesrows/testdata/py/, once at the base, and compares the live Go with them. Each file-reader case's input tree is frozen under testdata beside its answer, so the reader is checked on the same files. Each test keeps its case count.

Re-read (2026-12-24, reread-bash-retired, main 07122aafa): a third test opens touches_rows.py. internal/touchesrows/idle_compare_test.go (#1907) runs its --idle mode beside Idle (:23, :102) and skips when the file or the mode is gone (idleCompareMode, :115-136). next-switch deleted the mode (#1920), so on main it always skips, and TestIdle keeps its wants (testdata/idle/cases.json). Nothing else uses its helpers, so the file goes. TestIdle's case count stays.

**Done when:**
- (1) No Go test under internal/touchesrows runs or opens touches_rows.py. (2) On a worktree copy without .git with bin/lib/touches_rows.py deleted, go test ./internal/touchesrows/ passes, each test with its base's case count, listed in the PR. (3) On that copy, one text rule and one file-reader rule (a front-matter list item dropped) broken in the Go each turn their test red; the PR quotes the FAIL lines. (4) gofmt -l . prints nothing; go vet ./... and scripts/select-tests.sh --run pass.
- internal/touchesrows/idle_compare_test.go is gone, and TestIdle passes with its base's case count, listed in the PR.
