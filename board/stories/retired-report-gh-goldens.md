---
kind: code
status: blocked
epic: bash-retired
port: true
depends_on: [retired-report-goldens, oj-switch, loop-exit, port-frame]
needs: retired-report-goldens: the five compare tests already off report.py, so the package-wide deleted-module check can pass here (the plan's codex review). oj-switch: section_retro_test.go's retro_report.py case as it leaves it.; the epics this one waits on (loop-exit, port-frame): this epic is planned ahead of them, so every story waits until they land
touches: [internal/report/gh_compare_test.go:runGhDriver, internal/report/gh_state_test.go:pySide, internal/report/rework_compare_test.go:Python runner, internal/report/text_compare_test.go:Python runner, internal/report/testdata/py/gh.json, internal/report/testdata/py/gh_state.json, internal/report/testdata/py/rework.json, internal/report/testdata/py/text.json]
estimate_lines: 260
easy: false
---

# internal/report's gh, gh_state, rework and text tests, and cmd/swarm's section tests, check the Go against recorded Python answers

Needs oj-switch (helpers-reports: cmd/swarm/section_retro_test.go's retro_report.py case, which it edits first). Same pattern as retired-report-goldens, for internal/report/gh_compare_test.go (runGhDriver, :246), gh_state_test.go (its pySide, which runs report.py's gh over a state file the Go side shares), rework_compare_test.go and text_compare_test.go. gh_state's Python steps are recorded in order over the same stub and state file, so the Go's steps between them see the state they saw. cmd/swarm/section_test.go (flow_report.py, :21) and cmd/swarm/section_retro_test.go (retro_report.py, :15): on the base, a case that still runs a bin/lib .py records its answers in cmd/swarm/testdata/py/ the same way; one whose .py an earlier story deleted is already changed and stays. Each test keeps its case count.

Re-read (2026-12-24, reread-bash-retired, main 07122aafa): the cmd/swarm half is done. flow_report.py went with #1765, and cmd/swarm/section_test.go now runs bin/sections (:19), no bin/lib .py. cmd/swarm/section_retro_test.go and retro_report.py went with #1712. No test under cmd/swarm runs or opens a bin/lib .py on main, so the story changes only the four internal/report tests, and its cmd/swarm touches are gone. internal/report's runners are runGhDriver (gh_compare_test.go:247), pySide (gh_state_test.go:20), runRework (rework_compare_test.go:290) and runPython (text_compare_test.go:203).

**Done when:**
- (1) No file under internal/report or cmd/swarm runs or opens a bin/lib .py. (2) On a worktree copy without .git with bin/lib/*.py deleted, go test ./internal/report/ ./cmd/swarm/ passes, each changed test with its base's case count, listed in the PR. (3) On that copy, one rule broken in the Go under each changed test (gh, gh_state, rework, text, and each section test changed) turns it red; the PR quotes the FAIL lines. (4) gofmt -l . prints nothing; go vet ./... and scripts/select-tests.sh --run pass.
