---
kind: docs
status: blocked
epic: port-leftovers
depends_on: [survey-bash-tests]
needs: survey-bash-tests (the rows of docs/port-leftovers/bash-tests.tsv whose why starts leans delete or leans go)
touches: [docs/port-leftovers/read-3.tsv]
estimate_lines: 60
easy: false
---

# Read a quarter of the bash tests the survey only guessed at, part 3 of 4

Needs docs/port-leftovers/bash-tests.tsv from survey-bash-tests. Read-only: it deletes and changes no test. The survey guessed at about 200 tests from their headers and names. This story reads its quarter.

Its quarter: take the rows whose `why` starts `leans delete` or `leans go`, sort them by `seconds` (highest first) and then by `path`, number them from 0, and take each row whose number leaves 2 when divided by 4. The other three quarters are read-leaning-tests stories side by side with this one.

For each row, read the bash test and the Go tests for the same code, and write one row of docs/port-leftovers/read-3.tsv with the columns of bash-tests.tsv:

- `delete`: Go tests fail for every break this test catches, the call that wires the rule into the command included. `covered_by` names a Go test for each group of cases.
- `go`: Go covers the rule but not the wiring, or not every case. `why` names the cases left and the Go test file they should join.
- `keep`: only a run of the real command from outside can check it.

The survey found that Go covers a rule well and only bash checks the call that wires it into cmd/swarm, so check the wiring before writing `delete`. `sure` is `checked` when both bodies were read. Work from the slowest row down. You may split the reading among read-only subagents, at most 3 at once. Break the code in a scratch copy only where reading leaves a doubt: each later deletion PR proves its own rows by a break. Do not edit bash-tests.tsv.

**Done when:**
- Every row of the quarter has exactly one row in the file; the PR shows the command that compares the two lists, printing nothing.
- Every `delete` row is `checked` and names a Go test that exists; the PR shows the command that looks each name up.
- For 3 `delete` rows, the slowest among them, the PR shows the break, the bash test failing and the named Go test failing. With fewer than 3 such rows, it shows all of them.
