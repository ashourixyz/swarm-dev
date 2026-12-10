---
kind: code
status: ready
fix: true
depends_on: []
touches: [scripts/select_tests.py, scripts/select-tests.sh]
estimate_lines: 80
easy: true
---

# select-tests.sh --run leaves a near-full selection to CI rather than running it locally

On 2026-12-10 four builders (lead-story-ready-line, policy-port, config-port, base-port) each ran `scripts/select-tests.sh --run` over 264 to 270 test files, nearly the whole suite. The runs took 1.7 to 3 hours at a load near 50 on 14 cores and held 4 of the 5 machine-wide test slots (`~/.swarm/test-cap`), so other builders queued: hld-plan-go waited 2 h 47 m for a slot, and finish-open-prs' mutation proofs about 1 h 40 m. CI's 14 test shards ran the same files in a fraction of that. AGENTS.md says select-tests.sh never runs the full suite, and it already names a changed file that would select every test and leaves it to CI, but a change that selects most of the suite through many map rows still runs locally.

When the selection is over a limit (a share of tests/*_test.sh, 50% by default, and an env override for tests), print `local run skipped: <n> of <m> test files selected, over <limit>; CI's full run covers them` and the changed files that pulled in the most, run none of them, and exit 0. A selection under the limit runs as now.

**Done when:**
- A change whose map rows select over half the test files runs no test file and prints the skip line with the counts.
- A change selecting a few files runs them as now.
- The override sets the limit for a test.
- Each case goes red when its part is removed, proved on a worktree copy without .git; the PR quotes the FAIL lines.
