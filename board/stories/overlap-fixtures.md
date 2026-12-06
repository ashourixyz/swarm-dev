---
kind: code
status: blocked
epic: port-story
port: true
depends_on: [start-fixtures, readers-exit, port-agent-starts]
needs: start-fixtures: FX_HERDR, the claude stub and the masks.; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_overlap.sh]
estimate_lines: 170
easy: false
---

# Differential fixtures for swarm.sh story's overlap check, plain and --strict, on the bash

No deps in this epic. Uses start-fixtures' stubs and masks. Tests only. New tests/diff_fixtures_overlap.sh: `swarm.sh story --strict <slug>` refused on another epic's open story, on a held one, and with herdr unable to list its agents; a --strict start that passes (no overlap); `swarm.sh story <slug> --strict`, the other order; and a plain start that overlaps and goes on with its warning. Body fixture fx_story_strict_body runs the binary directly with the fixture's SWARMDEV_ frame on the passing --strict case, as board/stories/config-port.md:15 does.

**Done when:**
- (1) tests/diff_run.sh --base origin/main HEAD is clean on every new fixture, each with its expected exit on the bash. (2) On a worktree copy without .git, with the strict refusal turned into a warning, the trees differ on the refused fixtures; quoted. (3) scripts/select-tests.sh --run passes.
