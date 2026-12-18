---
kind: code
status: ready
fix: true
depends_on: []
touches: [tests/diff_allow.py:in_tree, tests/diff_allow_test.sh, scripts/allow/README.md:skipped entries]
estimate_lines: 50
easy: true
---

# A stage run skips an allow entry whose PR the from tag already holds, even when the tag lacks the entry file

The pre-release differential run for v0.48.2 (diff-run.yml dispatched with from=v0.48.1, run 50175168737) failed on four ALLOW-FAIL lines and no other difference. The cause:
- `scripts/allow/stage-3/guard-cd-line-prompts.md` and `done-status-on-move.md` describe the changes from PRs #2109 and #2131. Both PRs are in v0.48.1.
- The entry files themselves were added later, in #2275 and #2264, so v0.48.1 does not contain them.
- `tests/diff_allow.py:in_tree` (line 120) skips an entry only when tree a contains the entry file. So it applied both entries to a stream that already had their `+` lines, and their `-` lines were missing.

scripts/allow/README.md states the rule as "An entry whose PR merged before the tag is a change the tag's output already has". The code checks the file instead.

Make `in_tree` also count an entry as held when tree a's history has a commit whose subject ends `(#<pr>)` for the entry's `pr:`. Use `git -C <tree a> log -E --format=%h --grep='\(#<pr>\)$'`. The `$` anchor keeps a revert's subject (`... (#N)" (#M)`) from matching. When tree a is not a git checkout, or the entry has no `pr:`, keep the file check alone. Run git with the deadline and the timeout the file's other calls use.

**Done when:**
- `tests/diff_allow_test.sh` has a case where tree a holds the entry's PR commit but not the entry file, and the entry is skipped and named on the `skipped (in tree a):` line. It also has a case with a revert subject that does not count as held.
- A mutation proof: with the PR check removed, the new case fails. The PR quotes the FAIL line.
- scripts/allow/README.md's skip sentence says that an entry counts as held when tree a has its file or its PR.
- The PR quotes `tests/diff_run.sh --stage 3` run from v0.48.1 against the PR's tree, restricted to `start_fallback state_drop`, with no ALLOW-FAIL line.
