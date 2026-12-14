---
kind: code
status: ready
epic: stages-and-releases
risk: high
touches: [scripts/tag-run.sh, tests/tag_run_test.sh, scripts/test-map.tsv]
estimate_lines: 200
easy: false
---

# scripts/tag-run.sh picks the fixtures a change added or edited, by file, and runs them against a tag

Needs no story. New scripts/tag-run.sh [--list] --stage <n> <tag-tree> <head-tree> <since-tree>. It picks fixtures by file, closed over what they use. A changed fixture file is a tests/diff_fixtures_*.sh whose bytes differ between the since tree and the head, or that only the head has. A changed helper is any other file under tests/ that a fixture file names by path (a source line or a path word), such as tests/merge_fixture.sh, tests/claude_stub.sh or tests/fixtures/panes, whose bytes differ. It picks every fx_ of a changed fixture file, every fx_ of a fixture file that names a changed helper, and every fx_ of a fixture file that names a function a picked file defines, until nothing is added. A fixture body alone is not enough: most fixtures are thin calls into shared helpers (tests/diff_fixtures_board_writers.sh:38, tests/diff_fixtures_base.sh:16, tests/diff_fixtures_bg.sh:13). It lists fx_ names by sourcing each tree's fixture files in a subshell and reading `declare -F`, as the ten-run step does (.github/workflows/diff-run.yml:137). --list prints the names, one a line. With none picked it never calls diff_run.sh, since an empty list runs every fixture (tests/diff_run.sh:229-232): it prints `tag run: no fixture added or edited since <since>` and exits 0. A source or listing that fails on either tree exits 2 naming the tree. Else it runs `bash <head-tree>/tests/diff_run.sh --stage <n> <tag-tree> <head-tree> <names>`, which applies every entry the head holds through stage n and skips those the tag tree holds (tests/diff_run.sh:19-25, tests/diff_allow.py:586-600). A difference another merged story's change made is covered by hunks in that story's entry, as stage2-allow-lead-queue did in scripts/allow/stage-2/prq-bases-switch.md (https://github.com/ashourixyz/swarm-dev/pull/2043). The PR's own entry cannot hold it: its --base run applies its own entry to a base that already has the change, and the hunk fails there. This is CI tooling in bash beside tests/diff_run.sh, not swarm.sh code. fixture-tag-run wires it into CI and adds --moved. Risk high: a wrong pick skips a changed fixture, and its PR goes green.

**Done when:**
- tests/tag_run_test.sh, on stand-in trees with a stage-3 entry: a fixture the head adds is green when a merged story's entry covers its difference from the tag, and red with no entry.
- In the same test: an edited fixture whose older merged entry's hunk no longer applies is red (ALLOW-FAIL), and green once that entry's hunk is edited to match.
- A fixture whose file did not change and names no changed helper is not run, and --list omits it. A fixture in an unchanged file that sources a changed merge_fixture.sh-shaped helper is run, and so is one that calls a function another changed fixture file defines.
- With no fixture picked, a stub diff_run.sh that records its calls records none, the `tag run: no fixture added or edited since` line prints, and the exit is 0. A fixture file that fails to source on the head, and one on the since tree, each exit 2 naming that tree.
- Each red case is shown red by breaking what it guards; FAIL lines in the PR body.
