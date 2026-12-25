---
kind: code
status: ready
depends_on: []
touches: ["hooks/merge-guard.sh:the no-python3 word refusal", "tests/guard_lose_forms_test.sh:the 3 MB call's CPU check"]
estimate_lines: 60
easy: true
fix: true
loop: true
---

# The guard's no-python3 refusal of a 3 MB command stays well inside its CPU bound on a loaded runner

#2862 (pg-nopy-refusals) added `with no python3, a 3 MB git reset --hard is refused ... within 2 s of CPU time` (tests/guard_lose_forms_test.sh:175). On CI it took 3150 ms on main at 31c5c59 (run 51810217664, which passed on rerun) and 2060 ms in #2865's merge queue run (run 51812059703). So it sits at its bound, and the bound fails under runner load. The 6,000-quote case beside it takes 20 ms.

Find where those 2 to 3 s go in the guard's word refusal when python3 is missing, for the 3 MB input: time it locally with the test's `timed` helper. Make that path stop at its first match, or read the call once in place of per word, so the 3 MB call takes under a quarter of the bound (500 ms) on this machine. Keep the bound at 2 s, so it still catches a refusal that scans the input once per word. Widen the bound only if the cost is inherent, and then say why in the PR with the numbers.

**Done when:**
- The PR quotes the 3 MB call's CPU ms before and after, on this machine and on its CI run.
- tests/guard_lose_forms_test.sh passes 20 runs in a row at JOBS=4, under the load of a concurrent `make test`, and the PR quotes the count.
- On a worktree copy without .git, restoring the old scan makes the CPU check go red at a bound of 500 ms, and the PR quotes the FAIL line.
- shellcheck on hooks/merge-guard.sh is clean. scripts/select-tests.sh --run passes.
