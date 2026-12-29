---
kind: docs
status: ready
epic: port-leftovers
depends_on: []
touches: [docs/port-leftovers/tools.tsv, docs/port-leftovers/tools.md]
estimate_lines: 300
easy: false
---

# List what the port's comparison tools and leftover bash are still for

Needs nothing. Read-only: it deletes and changes nothing it lists.

Write docs/port-leftovers/tools.tsv. Columns: `path`, `lines`, `seconds`, `checks` (what it checks, in a few words), `covered_by` (the Go test file and test name that already fails for the same break, or `none`), `verdict` (`delete`, `keep` or `go`), `sure` (`checked` when you read both tests, `guess` when not) and `why`. One row for each of:
- the files of tests/diff_* that are not fixtures, and one row per fixture (a `fx_<name>` in tests/diff_fixtures_*.sh), saying whether any other test checks what it runs;
- scripts/allow/, one row per stage folder;
- tests/nopy_*, tests/speed_*, scripts/*.sh and scripts/*.py;
- the Go tests held to recorded bash answers or that still start bash or python3, by file, and the testdata scripts that recorded them;
- docs/port/, one row per file, with what still reads it;
- .github/workflows/diff-run.yml and speed.yml, and each job elsewhere that runs a tool listed here;
- bin/binary.sh, one row per function, saying what calls it and whether it could go, be shorter or move to Go.

Verdicts are `delete`, `keep` or `go` (move to Go). `why` names every reader found by grep, CI included, that a deletion must change with it. A `guess` is marked as one, and one you cannot settle is `keep`.

docs/port-leftovers/tools.md is one page: the totals by verdict, the order the deletions must go in, each required check a deletion touches (.swarm/port-leftovers/required-checks.txt in the main checkout; the comparison and speed runs are not among them), and what is lost when the comparison run goes, with what would catch it instead.

**Done when:**
- Every fixture, file and function in scope on the base has exactly one row; the PR shows the commands that compare the lists, printing nothing.
- Each `delete` row with a reader left in the repo names it, and the PR shows the grep.
- The totals in the page are the sums of the rows.
