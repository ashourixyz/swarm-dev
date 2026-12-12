---
kind: code
status: ready
fix: true
touches: [scripts/diff-run-branches.sh, tests/diff_run_branches_test.sh:stacked parent case]
estimate_lines: 80
---

# diff-run applies a stacked PR's unmerged parents' allow entries

From the v0.45.0 retro (memory note swarm-dev-ci-red-handover-check-shared-timeout, "A second cause"). On a stacked PR, the diff-run check stays red on the parent's allowed difference until the parent merges, since scripts/diff-run-branches.sh prints only the PR's own `HEAD_REF` for a pull_request run, so `--base` applies only its own story's entry. Every push makes another red head, and a builder was stepped up to Fable for it.

Change: for a story/<slug> PR, also print the branch of each `depends_on` parent of the story that is still open and whose branch head the PR's head contains. tests/diff_run.sh already takes several `--branch` flags.

**Done when:**
- (1) A test: a head that contains origin/story/<parent> for an open parent prints both branches; a merged parent, or one the head does not contain, prints only its own.
- (2) Breaking the rule turns the case red; the PR quotes the FAIL line.
- (3) scripts/select-tests.sh --run and the diff-run job pass.
