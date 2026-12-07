---
kind: code
status: blocked
epic: port-wait-agent
port: true
depends_on: [lib-tests-frame, readers-exit]
needs: lib-tests-frame: the frame in incidents_test.sh's sites() harness, which this rewrites.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [tests/incidents_test.sh:sites harness, tests/incidents_test.sh:wait_agent checks]
estimate_lines: 240
easy: false
---

# incidents_test.sh's wait_agent checks drive swarm.sh wait from outside

Needs lib-tests-frame: the frame its sites() harness gets, which this rewrites. Tests only, on the bash (P2 step 1); no file under bin/ changes. tests/incidents_test.sh's sites() harness (:40-110) sources agents.sh and lifecycle.sh and stubs settle, nudge_reason, story_work_time, sign_held, test_running, read_state, longest_child, ladder_step and login_expired around wait_agent. Once the Go runs, a bash stub reaches nothing. Rewrite each check whose case calls wait_agent through sites() to drive `swarm.sh wait` with a herdr stub and a claude stub on PATH, as tests/epic_wait_test.sh does: the timeouts on a blocked, a busy and a herdr:working agent; a conductor's slice running out (`wait --until-report` with SWARM_CONDUCTOR_SLICE_MS small, in place of SWARM_WAIT_SLICE); herdr's wait failing early; each activity= case; each login-episode case; the stalled incident on a name cut at 32 characters. The reads() and ladder() harnesses are wait-agent-stall-outside's; fields_for() and the close cases are port-close's. Leave them. Keep every check's name and expected value.

**Done when:**
- (1) tests/incidents_test.sh passes on the bash, and no case of a rewritten check sources bin/lib or defines a bash stub of a function. (2) The PR has a table with one row per rewritten check: its name, its old and new read, the rule it guards, the mutation that breaks that rule and that check's own FAIL line on a worktree copy without .git. Every rewritten check has a row with a FAIL line. Each login-episode boundary has its own row: a tell:note does not end an episode, and an ok tell:findings, a nudge, a resume, a bare tell, a start of the name and a conduct or review-agent start whose name cuts to it each do. (3) scripts/select-tests.sh --run passes.
