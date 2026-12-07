---
kind: code
status: blocked
epic: bash-retired
port: true
depends_on: [loop-exit, port-frame]
needs: the epics this one waits on (loop-exit, port-frame): this epic is planned ahead of them, so every story waits until they land
touches: [internal/report/findings_compare_test.go:Python runner, internal/report/fixes_compare_test.go:Python runner, internal/report/git_compare_test.go:Python runner, internal/report/logs_compare_test.go:Python runner, internal/report/merged_compare_test.go:Python runner, internal/report/testdata/py/findings.json, internal/report/testdata/py/fixes.json, internal/report/testdata/py/git.json, internal/report/testdata/py/logs.json, internal/report/testdata/py/merged.json]
estimate_lines: 240
easy: false
---

# Five internal/report compare tests check the Go against recorded report.py answers

Needs no story. internal/report's findings, fixes, git, logs and merged compare tests run bin/lib/report.py (and clock.py) through python3 beside the Go, each with its own runner (runFindingsPython at findings_compare_test.go:261, and so on). Once retired-python-gone deletes the modules they cannot run. A comparison test that runs Python the plan deletes records its outputs as Go testdata (the stage's check). Each test writes its Python side's answers for its cases to internal/report/testdata/py/<name>.json, once at the base, and its runner's body reads that file; the Go side still runs live on every case. A test whose input is a live file outside testdata freezes a copy beside its answer. Each test keeps its case count. Only these five _test.go files and their testdata change; gh_compare, gh_state, rework and text are retired-report-gh-goldens'.

**Done when:**
- (1) None of the five files runs or opens report.py, clock.py or gh_cache.py. (2) On a worktree copy without .git with those three files deleted, `go test -run` over these five tests in ./internal/report/ passes (the package's gh, gh_state, rework and text compare tests are retired-report-gh-goldens', which runs the package-wide check after this story), each of the five tests with its base's case count, listed in the PR. (3) On that copy, one rule broken in the Go under each of findings, fixes, git, logs and merged turns that test red, five FAIL lines quoted, so each golden is compared with a live Go result. (4) gofmt -l . prints nothing; go vet ./... and scripts/select-tests.sh --run pass.
