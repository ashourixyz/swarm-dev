---
kind: code
status: blocked
epic: port-step-up
port: true
depends_on: [red-scan-switch, tell-arms, close-arms, start-unclear-go, oosf-tests-outside, readers-exit, port-story, port-close]
needs: red-scan-switch: the `_build-started` entry; tell-arms: the `_top-rung-since` arm; close-arms: the `_held-story` arm; start-unclear-go: unclear_reads as it leaves it; oosf-tests-outside: the events_tail_lead and lead_queue_wait rows as it leaves them; the epics this one waits on (readers-exit, port-story, port-close): this epic is planned ahead of them, so every story waits until they land
touches: [tests/events_tail_lead_test.sh:fixture_reads build_started and top_rung_since reads, tests/lead_queue_wait_test.sh:held_story check, tests/escalate_ladder_test.sh:unclear_reads rung_late half, docs/port/tests.tsv:tests/events_tail_lead_test.sh row, docs/port/tests.tsv:tests/lead_queue_wait_test.sh row, docs/port/tests.tsv:tests/escalate_ladder_test.sh row]
estimate_lines: 200
easy: false
---

# events_tail_lead, lead_queue_wait and escalate_ladder's rung_late check drive swarm.sh from outside

Needs red-scan-switch's `_build-started` entry, tell-arms' `_top-rung-since` arm, close-arms' `_held-story` arm, start-unclear-go's edit of unclear_reads (its start_unclear half on binary_run's frame), and the events_tail_lead and lead_queue_wait rows of docs/port/tests.tsv as oosf-tests-outside leaves them. Tests only, on the bash (P2 step 1). (1) tests/events_tail_lead_test.sh's fixture_reads (:75-88) sources the libs to call build_started and top_rung_since: run `swarm.sh _build-started <t>` and `swarm.sh _top-rung-since <t>` instead (both read-only, so no line is logged). Its stepped_up_since read and step_status (:108-111) stay on with_lib: no swarm.sh form runs stepped_up_since on the bash, and stepped-up-since-go gives with_lib binary_run's frame. (2) tests/lead_queue_wait_test.sh:433-444 sources agents.sh and lifecycle.sh to call held_story: run `swarm.sh _held-story s paused '[]'` on a stand-in project with a ready story, and check its held line and its block file. (3) tests/escalate_ladder_test.sh's unclear_reads (:443-457) calls rung_late with agent_field and prompt_settle stubbed in bash, which the Go will never see. Its rung_late half becomes a step-up from outside: `swarm.sh step-up` on a stand-in project whose herdr stub fails the rung's start with each of the three texts, checking what rung_late makes of each in stdout, events.tsv and agents.tsv. Its start_unclear half is start-unclear-go's and stays. (4) docs/port/tests.tsv: each of the three rows names the reach its test has left and the epic that deletes that next, by the file's rule (docs/port/tests.tsv:16). events_tail_lead_test.sh's row keeps port-step-up, for stepped_up_since. The PR names the line each row still reaches.

**Done when:**
- (1) fixture_reads calls neither build_started nor top_rung_since, lead_queue_wait_test.sh sources no bin/lib file for held_story, and unclear_reads calls no rung_late; the three files pass on the bash. (2) On a worktree copy without .git each rewritten check goes red: `_top-rung-since` printing nothing (fixture_reads), held_story's outcome text changed (the held check), and rung_late reading each of the three texts the other way, one break per text (the unclear check). The PR quotes the FAIL lines. (3) Each of the three tests.tsv rows names a line its test still reaches, quoted in the PR. tests/port_tests_list_test.sh and scripts/select-tests.sh --run pass.
