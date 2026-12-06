---
kind: code
status: blocked
epic: port-next
port: true
depends_on: [next-switch, nopy-expect, foundation-exit, port-release-gates]
needs: next-switch: the next and _step entries and their markers; nopy-expect: FX_EXPECT; the epics this one waits on (foundation-exit, port-release-gates): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_next.sh:body fixtures, tests/nopy_list.txt:next_body and step_body lines]
estimate_lines: 120
easy: false
---

# Tests-only: next's and _step's Go bodies start no python3, awk, sed, perl or curl

Needs next-switch: the next and _step entries and their markers. Tests only (P13), after the port: once next-switch merges, every base has the markers, so the fixture needs no bash side for a tree without them. Body fixtures fx_next_body and fx_step_body in tests/diff_fixtures_next.sh run the binary directly with the SWARMDEV_ frame the fixture sets, never through swarm.sh, whose frame starts awk (bin/swarm.sh:121, port-frame's). The body ends at the bridge: SWARMDEV_HOME names a stub plugin root whose bin/swarm.sh answers `_next-reads` with fixed lines and starts no listed program. Those lines equal what the real reads give on the fixture's board (main green, no no-agent line, HERDR_ENV unset), so the diff stays clean. The real bridges keep their own cover: their output in the fx_next_* fixtures and their deadline in tests/next_time_limit_test.sh. Each sets FX_EXPECT to its step line (nopy-expect). tests/nopy_list.txt gains `next_body python3 awk sed perl curl` and `step_body python3 awk sed perl curl`.

**Done when:**
- (1) tests/diff_run.sh --base <base> HEAD is clean on fx_next_body and fx_step_body, and tests/nopy_test.sh passes with both lines.
- (2) On a worktree copy without .git, tests/nopy_test.sh goes red when the Go next wiring starts awk (an exec.Command added there), when the stub swarm.sh starts sed, and when FX_EXPECT names another step. The PR quotes the FAIL lines.
- (3) scripts/select-tests.sh --run passes.
