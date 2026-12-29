---
kind: code
status: blocked
port: true
epic: port-leftovers
depends_on: [comparison-run-gone]
needs: comparison-run-gone (tests/diff_run.sh, which ran these fixtures, is gone)
touches: [tests/diff_fixtures_*.sh (half 1 of the rows marked delete)]
estimate_lines: 3500
easy: false
---

# Delete the comparison fixtures nothing else runs, half 1 of 2

Needs comparison-run-gone: once tests/diff_run.sh is gone, only the speed run sources fixtures, and it names none of these.

Take the tests/diff_fixtures_*.sh rows docs/port-leftovers/tools.tsv marks `delete`, sorted by path: the first 43. A fixture never held a right answer, it only gave the old and new tree the same input. So for each one, name the test that runs the same command to the same outcome. `covered_by` that starts `maybe:` is a guess: read it. Where no test does, add the smallest Go test that does, before you delete the fixture.

**Done when:**
- The PR has one line for each deleted file: its test, and whether that test was there or is new.
- For 5 of them, spread over the half, the PR shows the break and the named test failing.
- `tests/speed_run.sh` still runs, and CI is green.
