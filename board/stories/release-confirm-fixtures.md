---
kind: code
status: blocked
epic: port-release
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_release_confirm.sh]
estimate_lines: 300
easy: false
---

# The differential run covers the release's confirmation, its first-parent check and its queue read, on the bash

Needs no story. Tests only, on the bash. New tests/diff_fixtures_release_confirm.sh, each fixture the same `swarm.sh merge --release <url>` on both trees, in the own repo, on a green head, with SWARM_RELEASE_WAIT and SWARM_MERGE_POLL small and stdin not a terminal, so release_upgrade stops at its confirmation. Every fixture that can reach a claude call first checks that `command -v claude` names the fixture's stub, and fails closed (exits non-zero before swarm.sh runs) when it does not, so a stub left off PATH never runs a real claude plugin update. release_confirmed and its helpers (bin/lib/merge.sh:3516-3614), through release_upgrade's warnings: a GitHub release that lacks one file scripts/build.sh --list names, and one whose file is not in state uploaded; a draft release; prerelease behind the tag, ahead of it, and unreadable; no tag within the wait; a tag on a later base commit (compare: ahead, then on the base), which passes on the direct path; the same later tag through a merge queue (RELEASE_EXACT set, :1752), which gives the at-once `other` warning and no claude call; a tag off the base. release_upgrade's early stops (:3424-3430): a repo that is not the plugin's own; CI on the base not green. release_parent (:3685-3699): the merge commit's first parent is not the base the check read (the unchecked warning, then the `refused:` line, and merge's exit as before); that case with the fetch failing while git still reads the commits (named); git log failing (the range `<base7>..<parent7>`); gh unable to read the parent. release_queue_empty (:3667-3678): the queue read fails with a body on stdout and an error on stderr (the refusal names the merged text's last line); a gh that exits 0 with a warning on stderr beside the JSON (refused as an answer with no queue entries, as the merged text is not JSON); an answer with no entries; the queue holding another PR, and 101 entries (`1 more`). The list failures (build.sh missing or failing) and release_move's terminal prompt cannot be reached from a fixture, as the tree under test is the copy; release-confirm-go and release-upgrade-go carry them as Go tests.

**Done when:**
- `tests/diff_run.sh --base origin/main HEAD` runs every new fixture and is clean, on the bash.
- On a worktree copy without .git, each break shows a difference, and the PR quotes the lines: release_confirmed taking a draft release; release_confirmed taking prerelease ahead of the tag; release_on_base answering yes for a tag off the base; release_queue_empty ignoring totalCount past 100; release_parent comparing the first parent with the head instead of RELEASE_BASE; release_parent stopping on a failed fetch.
- With claude's stub taken off PATH, a fixture that reaches the update exits non-zero before swarm.sh runs; the PR quotes it. scripts/select-tests.sh --run passes.
