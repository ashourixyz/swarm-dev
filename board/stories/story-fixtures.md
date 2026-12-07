---
kind: code
status: blocked
epic: port-story
port: true
depends_on: [start-fixtures, start-caller-fixtures, readers-exit, port-agent-starts]
needs: start-fixtures: FX_HERDR, the claude stub and the masks. start-caller-fixtures: its plain `swarm.sh story` fixture, which this file does not repeat.; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_story.sh]
estimate_lines: 240
easy: false
---

# Differential fixtures for swarm.sh story's stacked and goal paths, on the bash

No deps in this epic. Uses start-fixtures' stubs and masks, and leaves start-caller-fixtures' plain `swarm.sh story` fixture to it. Tests only. New tests/diff_fixtures_story.sh: `swarm.sh story <slug>` stacked on two parents with one left out on a conflict (.swarm/briefs/<slug>.md and the stacked event line), stacked on one parent cleanly, one whose parent has no open PR (blocked again, nothing made, the event lines), goal = 3 (the .goal.md file), and a start whose first try fails retryably (the try event lines). `_brief` never shows the stack lines (bin/swarm.sh:918), so these run `story`. Body fixtures fx_story_stacked_body and fx_story_goal_body run the binary directly with the fixture's SWARMDEV_ frame, as board/stories/config-port.md:15 does: nothing runs on a tree with no bin/ported/story.

**Done when:**
- (1) tests/diff_run.sh --base origin/main HEAD is clean on every new fixture, each with its expected exit on the bash. (2) On a worktree copy without .git, with the left-out parent's stack line dropped and with the no-PR parent's blocked write dropped, the trees differ on the matching fixture; quoted. (3) scripts/select-tests.sh --run passes.
