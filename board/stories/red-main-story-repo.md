---
kind: code
status: ready
fix: true
risk: high
touches: [bin/lib/merge.sh:fix_main, bin/lib/board.sh:drop_story, tests/merge_main_ci_test.sh:repo line, tests/events_test.sh:drop refusal]
estimate_lines: 180
---

# Give a fix-main story its repo outside a git repo, and let drop remove a duplicate

Fixes https://github.com/ashourixyz/swarm-dev/issues/2036. Brought into v0.48.0 by the user on 2026-12-14, as a fix to bash in place, like merge-red-base-bash. port-board-writers and port-merge pick it up: each names this story.

1. `fix_main` (bin/lib/merge.sh:2477) writes `repo:` only when the merged story names one or `FIX_MAIN_REPO` is set (:2497-2498, :2520). On a board outside a git repo the story then has none, and `swarm.sh story fix-main-<sha>` fails. When the name is empty and the board is not in a repo, write `repo: <the repo's directory name>`, from the repo whose base went red.
2. A second red sha on the same repo writes a second story, since stories are keyed per sha (:2479) and `retire_fixes` collapses one only when `fix_ancestry` can read the project's origin (:2550, :2620-2622), which a board outside a repo has not. Under the same lock, write no new story while an unstarted fix-main story for the same repo and base is open, and append the new sha and its FAIL lines to that story instead.
3. `drop_story` (bin/lib/board.sh:1527) drops only escalated stories (:1534). Let it drop a `fix-main-*` story with no build started too. board/stories/drop-port.md:16 says "a plain story refused": the lead rewrites that line in a board PR once this merges, since a code PR changes no board file.

It is risk: high because fix-main is the red-main safety path.

**Done when:**
- A tests/merge_main_ci_test.sh case on a board outside a repo: the fix-main story has a `repo:` line naming the red repo. Falsified by removing the write: red.
- A case: a second red sha on the same repo leaves one fix-main story, holding both shas.
- A tests/events_test.sh case: `swarm.sh drop fix-main-<sha> <reason>` drops an unstarted fix-main story; a plain unescalated story is still refused.
- docs/reference-merging.md says both in its fix-main section, one sentence per line.
