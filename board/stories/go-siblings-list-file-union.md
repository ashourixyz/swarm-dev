---
kind: code
status: ready
fix: true
touches: [scripts/select-tests.sh:gs_build, tests/select_tests_test.sh:go siblings list file case]
estimate_lines: 70
---

# The Go siblings check keeps both sides of a list-file conflict

From the v0.45.0 retro (memory note swarm-dev-diff-run-local-gotchas). scripts/select-tests.sh gs_build fails the pre-push Go siblings check on any `git merge --no-commit` failure, even one only in the list files whose conflicts swarm.sh merge resolves by keeping both sides. Builders then build by hand.

Change: when every conflicted path is a list file AGENTS.md names (`docs/port/*.tsv` right under docs/port/, tests/nopy_list.txt, tests/speed_list.txt, scripts/test-map.tsv), keep both sides as swarm.sh merge does and go on with the build and vet. A conflict in any other file still fails, naming it.

**Done when:**
- (1) A test: a sibling that conflicts only in tests/speed_list.txt builds; one that conflicts in a .go file fails naming it.
- (2) Each broken rule turns its case red; the PR quotes the FAIL lines.
- (3) scripts/select-tests.sh --run passes.
