---
kind: code
status: blocked
epic: port-review-agent
port: true
depends_on: [project-rules-go, start-fixtures, readers-exit, port-story]
needs: project-rules-go: the binary_run frame its lib harness gets, which the calls left on it need. start-fixtures: the herdr and claude stubs.; the epics this one waits on (readers-exit, port-story): this epic is planned ahead of them, so every story waits until they land
touches: [tests/review_handoff_gaps_test.sh:review agent cases, tests/review_handoff_gaps_test.sh:header, docs/port/tests.tsv:tests/review_handoff_gaps_test.sh row]
estimate_lines: 260
easy: false
---

# tests/review_handoff_gaps_test.sh drives the review agent's start, rounds and brief through swarm.sh

Needs project-rules-go's binary_run frame for this file's lib harness, and start-fixtures' herdr and claude stubs. Tests only, on the bash (P2 step 1). The lib harness (tests/review_handoff_gaps_test.sh:58-71) sources bin/lib and calls this epic's functions: review_brief (:75,78,160,426), review_handoff (:88), review_at_head (:102-109), review_agent with start_agent, agent_field and read_state stubbed as shell functions (:123-134,251-320), review_next (:443,471) and review_round_line (:478-489). Rewrite each to drive swarm.sh from outside: `swarm.sh _review-brief` for the brief and the hand-off text in it, and `swarm.sh review-agent [--next]` with gh, herdr and claude stubs on PATH for review_at_head, the start and its failures. Keep every case's expected value. story_conductor's three direct checks (:155,159,163) stay on the lib harness, unchanged: story_conductor stays a bash name (review-shared-rules-go makes it one binary_run line), and the harness has project-rules-go's frame, so after that port they reach the Go, as h3_pass does. So no port in this epic's first wave replaces a function a rewritten check reaches inside. Case 5's brief check (:160-162) moves outside with the rest. The mark_review (:142), conduct_brief and review_rule calls stay on the lib harness too: they are port-reconcile's, port-conduct's and port-story's. Its header (:1-4) says which calls it drives through swarm.sh. docs/port/tests.tsv:149's row moves to port-review-agent and names what is still reached inside (contradictions).

**Done when:**
- (1) No check in tests/review_handoff_gaps_test.sh calls review_agent, review_at_head, review_next, review_brief, review_handoff or review_round_line through the lib harness; the three story_conductor checks are as they were; no case's expected value changed. (2) It passes on the tree as it is. On a worktree copy without .git, a rewritten check goes red with each of these broken: review_at_head's dirty-worktree refusal dropped, review_start_failed's put-back of the moved findings file dropped, the escalate_ladder lines left out of the brief, review_handoff's merge = agent line dropped, and story_conductor's fix-main branch dropped (case 5's rewritten brief check); the PR quotes the FAIL lines. (3) docs/port/tests.tsv's row names port-review-agent and the calls still reached inside (story_conductor, mark_review, conduct_brief, review_rule); tests/port_tests_list_test.sh and scripts/select-tests.sh --run pass.
