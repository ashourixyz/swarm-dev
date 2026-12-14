---
kind: docs
status: blocked
epic: stages-and-releases
depends_on: [stage-from-file, moved-call-flag, missing-command-skip]
needs: stage-from-file: scripts/stage-from.txt, which the steps name. moved-call-flag: the moved: line and the stage step's --moved. missing-command-skip: the skipped line.
touches: [board/stories/stage3-exit.md:step 4, board/stories/stage3-exit.md:step 5, board/stories/stage3-exit.md:step 9, board/stories/stage3-exit.md:step 10, board/stories/stage3-exit.md:the stage-from step, board/stories/stage3-exit.md:markers list, board/stories/stage3-exit.md:Done when, board/epics/loop-exit.md:Done when]
estimate_lines: 30
easy: true
---

# stage3-exit and loop-exit name the one from tag, the moved-call hold rule and swarm.sh stable

Needs stage-from-file: the file the steps name. Needs moved-call-flag: the `moved:` line and --moved in the stage step. Needs missing-command-skip: the skipped line. One board PR through swarm.sh board-pr. It names swarm.sh stable before stable-command merges, with no depends_on on it: stage3-exit starts only once every stage-3 epic has left the board, long after v0.48.0 ships the command, and the edge would make this a fourth story in a chain. Edits: stage3-exit step 4 (board/stories/stage3-exit.md:39) dispatches diff-run.yml with stage and from left empty, so it reads scripts/stage-from.txt, and speed.yml with base = that tag; no v0.31.2. Step 5 (:49-50): a change in stdout, stderr, exit code, files written, the order of calls, or a new or dropped call holds the exit; a call the run names on a `moved:` line does not, nor a fixture on the `skipped (no such command in tree a):` line. Steps 9 and 10 (:54-55): the lead runs `swarm.sh stable <tag>` and records its output. Step 9's text gains, as a step of stage3-exit and not of this story: `**You:** run the three commands it prints, in order: they turn the locked ruleset off, push stable and turn the ruleset back on.` The lead then runs `swarm.sh stable --after <tag>` and records its exit. A new step after 10: a lead PR sets scripts/stage-from.txt to `4 <the tag stable moved to>`, so stage 4's tag runs start there. Done when (6) (:67): every fixture ran on both trees with none broken, or is on the skipped line; a fixture left out any other way, one broken, and one not explained still hold. Add `stable (stable-command)` to the markers list (:19) and Done when (2). loop-exit's Done when (board/epics/loop-exit.md:13) names the tag scripts/stage-from.txt holds in place of v0.31.2.

**Done when:**
- On the PR's tree, stage3-exit steps 4, 5, 9 and 10, the new step, its markers list and Done when (2) and (6) read as the scope says, and no line names v0.31.2 as the from tag. The PR quotes each changed line.
- loop-exit's Done when names the tag scripts/stage-from.txt holds. The PR quotes it.
