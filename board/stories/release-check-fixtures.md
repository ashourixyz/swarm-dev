---
kind: code
status: blocked
epic: port-release
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_release_check.sh, tests/speed_list.txt:release_check_more line]
estimate_lines: 230
easy: false
---

# The differential run covers merge --release's version check, its origin tag read and its base-move check, on the bash

Needs no story. Tests only, on the bash. New tests/diff_fixtures_release_check.sh, built on tests/merge_fixture.sh and diff_fixtures_release_gates.sh's helpers as main has them (diff_gate_release_project, diff_gate_main, diff_gate_release; it edits none), each fixture the same `swarm.sh merge --release <url>` on both trees. It covers what no fixture covers yet (merge-reader-fixtures has plugin.json absent and unreadable, release-stage-fixtures the minor with no done retro, diff_fixtures_release_gates.sh and patch-gate-fixtures the patch gate and the Go-tree docs gate; release-docs-fixtures and release-grant-fixtures take the docs gate and the grant). release_check (bin/lib/merge.sh:3710-3758): a PR into a branch that is not the project's base; head plugin.json not JSON, and a JSON list; a version not MAJOR.MINOR.PATCH (a number, null, '1.2'), each refusal with Python's %r of it; a version equal to and below the base's; more of plugin.json changed than the version (a key added; true where the base has 1); the same keys in another order (passes: the compare is sorted JSON text); NaN in a non-version key on both sides (passes, as json.loads reads it). release_tag (:3874-3894): no v<was> tag on origin; the tag off origin/<base>; an annotated tag (passes, read by its peeled commit). release_moved (:3655-3661): origin/<base> moved between the check and the merge (a stub step pushes to origin), so the check runs again and says so. A refusal fixture stops at its refusal; a passing one stops at a red head's CI read, as fx_gate_release_go_docs does. Add `release_check_more` (fixture fx_release_check_more) to tests/speed_list.txt, so release-check-switch is timed against the bash.

**Done when:**
- `tests/diff_run.sh --base origin/main HEAD` runs every new fixture and is clean, on the bash.
- On a worktree copy without .git, each break shows a difference in the run, and the PR quotes the lines: the plugin.json compare ignoring an added key; the compare made on unsorted JSON text (the key-order fixture differs); release_tag taking the tag object's SHA over its peeled commit; release_moved not running the check again.
- tests/speed_list.txt's release_check_more line names fx_release_check_more, and scripts/select-tests.sh --run passes.
