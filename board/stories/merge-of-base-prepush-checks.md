---
kind: code
status: blocked
depends_on: [errcheck-local]
needs: errcheck-local (both edit scripts/select-tests.sh)
touches: [scripts/select-tests.sh:merge checks, tests/select_tests_test.sh:merge checks case]
estimate_lines: 120
---

# select-tests --run checks a branch's merges of the base before a push

From the v0.45.0 retro (memory note swarm-dev-stacked-build-parent-merge; PRs 1649, 1828, 1833, 1877, 1550). After a merge of origin/main, builders must remember to run `swarm.sh _dropped-lines` on every first-parent merge, shellcheck the merged files, and grep for test-map rows naming files main deleted. Each missed one held a merge on the dropped-lines check.

Change: scripts/select-tests.sh --run, on a branch with first-parent merges of origin/<base> since origin last had it, runs `swarm.sh _dropped-lines` on each, shellcheck on the shell files those merges changed, and fails on a scripts/test-map.tsv row that names a file the tree lacks. It names what failed. The dropped-lines rule is Go already.

**Done when:**
- (1) A test: a merge that drops one of main's lines fails naming it; a clean merge passes; a map row naming a deleted file fails.
- (2) Each broken rule turns its case red; the PR quotes the FAIL lines.
- (3) scripts/select-tests.sh --run passes.
