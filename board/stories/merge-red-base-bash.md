---
kind: code
status: ready
risk: high
fix: true
touches: [bin/lib/merge.sh:story merge red base check, tests/merge_test.sh:red base cases, docs/reference-merging.md:§ Merging red base rule]
estimate_lines: 160
easy: false
---

# swarm.sh merge refuses a story PR while its base's head is red, except a fix-main story's PR

Fixes https://github.com/ashourixyz/swarm-dev/issues/2034.
`swarm.sh merge` merged a PR while main was red and a fix-main story was open.
This is the bash fix, in place, for v0.48.0: the user agreed on 2026-12-13 that this merge safety fix may land in bash ahead of its Go port, and gave their go on it.
The Go rule is merge-refuse-red-base (port-merge), which carries this behaviour into Go at its re-read: its Done when already names the same cases.
In bin/lib/merge.sh, before a story PR is enqueued or merged: read the base's head CI as `ci_gate`'s base check does. When the head is red, or a fix-main story for that repo and base is open on the board, refuse with one line naming the red head, its red checks or the open fix-main story, exit 1, and no merge call. A fix-main story's own PR merges over a red base, since it is the fix. A base still pending merges as today. A base read that fails refuses, saying it could not be read, never merges.
`--board`, `--lead` and `--release` keep their own rules; say in the PR whether each also refuses, and why.
Issue 2034's red check was a scheduled (non-push) workflow: say in the PR whether a red scheduled run on the head counts, with a case either way.

**Done when:**
- New cases in tests/merge_test.sh: a story PR over a red base is refused with the line, exit 1 and no `pr merge` or enqueue call; a story PR while an open fix-main story names the same repo and base is refused; a fix-main story's own PR merges over a red base; a pending base merges; a base read that fails refuses with its line; a red scheduled-workflow run on the head behaves as the PR says.
- Each refusal case goes red on a worktree copy without .git with the check removed, and the fix-main case with its exception removed; the PR quotes the FAIL lines and `swarm.sh fail-lines` passes on the body.
- tests/diff_run.sh --base <the tree before> HEAD differs only by the lines an allow entry under scripts/allow/stage-3/merge-red-base-bash.md names, and every other merge fixture is clean.
- docs/reference-merging.md states the rule in its own lines; shellcheck, make check and `scripts/select-tests.sh --run` pass.
