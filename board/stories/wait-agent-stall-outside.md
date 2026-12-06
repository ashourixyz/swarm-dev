---
kind: code
status: blocked
epic: port-wait-agent
port: true
depends_on: [lib-tests-frame, sign-tests-outside, readers-exit]
needs: lib-tests-frame: the frame in the reads() harness, which this rewrites. sign-tests-outside: stall_scene, for the unsigned-work case.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [tests/incidents_test.sh:reads harness, tests/incidents_test.sh:stall_reads checks, tests/incidents_test.sh:ladder harness]
estimate_lines: 220
easy: false
---

# incidents_test.sh's stall_reads and ladder checks drive swarm.sh from outside

Needs lib-tests-frame (the frame its reads() harness gets, which this rewrites) and sign-tests-outside's stall_scene (the unsigned-work case). Tests only, on the bash (P2 step 1). tests/incidents_test.sh's reads() harness (:145-165) calls stall_reads with stubbed probes, and ladder() (:220-235) calls wait_agent --stall with settle, stall_py, longest_child, ladder_step and own_target stubbed. Rewrite reads()'s checks to drive `swarm.sh step-up <slug> stalled` by hand with escalate_ladder set, as tests/escalate_triggers_test.sh does, and read bg= test= sign= off the escalate line: a background task, a test run under the pane, unsigned work (stall_scene), nothing. Rewrite ladder()'s two checks to drive `swarm.sh wait --stall <agent> 1000` on a stalled builder with escalate_ladder set and the step-up run for real over stubs, as escalate_triggers_test.sh does: one stepped up (step-up's line, then the longest-running line with its PID warning), and one while another step-up holds .swarm/locks/step-up-<slug> with a live pid (the busy line, then the longest-running line as read). Keep every check's name and expected value.

From the plan PR's codex pass: wait_command reads flags only before the first positional argument, so the checks call `swarm.sh wait --stall <agent> 1000`, not `swarm.sh wait <agent> 1000 --stall`, which would turn stall detection off.

**Done when:**
- (1) tests/incidents_test.sh passes on the bash, and no case of a rewritten check sources bin/lib or defines a bash stub. (2) The PR's table has one row per rewritten check: its old and new read, the rule it guards, the mutation and that check's own FAIL line on a worktree copy without .git. The mutations include stall_reads' bg, test and sign reads each inverted, the longest-running line printed before step-up's, the PID warning dropped, and STEP_UP_BUSY's line dropped. (3) scripts/select-tests.sh --run passes.
