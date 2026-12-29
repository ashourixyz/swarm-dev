---
kind: docs
status: ready
epic: port-leftovers
depends_on: []
touches: [docs/port-leftovers/bash-tests.tsv, docs/port-leftovers/bash-tests.md]
estimate_lines: 450
easy: false
---

# List what each bash test checks and whether a Go test already checks it

Needs nothing. Read-only: it deletes and changes no test. The port kept every bash test as a check from outside, and now 929 Go test files sit beside them.

Write docs/port-leftovers/bash-tests.tsv, one row for every tests/*_test.sh but tests/diff_*, tests/nopy_* and tests/speed_*, which survey-port-tools lists. Columns: `path`, `lines`, `seconds`, `checks` (what it checks, in a few words), `covered_by` (the Go test file and test name that already fails for the same break, or `none`), `verdict` (`delete`, `keep` or `go`), `sure` (`checked` when you read both tests, `guess` when not) and `why`. Take `seconds` from .swarm/port-leftovers/bash-test-seconds.tsv in the main checkout, one full CI run of cb2cdbd1c.

- `delete`: a Go test fails for each break this one catches, or it checks only code that is gone.
- `keep`: it runs the real command from outside and belongs to the core set. Name the core set: the smallest one that runs each main command end to end through bin/swarm.sh, the hooks and the gh shim.
- `go`: it is the only check of something a Go test could check faster.

A test with several cases that differ gets the verdict of its strictest case, and `why` names the cases. When you cannot tell, write `keep` and `guess`. Start with the slowest 50, which take 58% of the time. You may split the reading among read-only subagents, at most 4 at once, and check a sample of each one's rows yourself.

docs/port-leftovers/bash-tests.md is one page: the totals of files, lines and seconds by verdict, the core set, and what the list is unsure of.

**Done when:**
- Every file in scope on the base has exactly one row; the PR shows the command that compares the two lists, printing nothing.
- For 10 rows marked `delete`, spread over the list and the slowest 5 of them among the 10, the PR shows the break made in a scratch copy, the bash test failing and the named Go test failing too. A row that fails this is corrected, and so are the rows like it.
- The totals in the page are the sums of the rows.
