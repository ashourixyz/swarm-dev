---
kind: code
status: blocked
epic: port-guard
risk: high
port: true
depends_on: [pg-verdicts-go, pg-forms-tests, readers-exit, port-merge, port-upgrade]
needs: pg-verdicts-go: the table of forms. pg-forms-tests: tests/guard_lose_forms.txt.; the epics this one waits on (readers-exit, port-merge, port-upgrade): this epic is planned ahead of them, so every story waits until they land
touches: [internal/guard/forms_file_test.go]
estimate_lines: 80
easy: false
---

# Go test: the guard's table of lose-work forms and tests/guard_lose_forms.txt stay in step

Needs pg-verdicts-go (the table of forms) and pg-forms-tests (tests/guard_lose_forms.txt). risk high: the merge guard's check of its own list. A Go test and nothing else. internal/guard/forms_file_test.go reads tests/guard_lose_forms.txt from the repository root. It fails when a form the table marks as losing work has no line there, for each git subcommand the form names, and when a line names a form the table lacks, or a session other than lead or agent (the epic's Done when 3: a test fails when the guard blocks a lose-work form the file lacks). Moved here from pg-loss-rules-go, which needs none of it (skeptic). Break points: the agent's `git clean in the main checkout` line deleted from a copy of the file; a made-up form added to it; a new lose-work form added to a copy of the table.

**Done when:**
- (1) go test ./internal/guard/ passes with the file as pg-forms-tests leaves it; gofmt -l . prints nothing; go vet ./... and go test ./internal/layers/ pass. (2) On a copy of the tree without .git, each break point turns the test red with a line naming the form; the PR quotes the FAIL lines.
