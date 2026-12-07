---
kind: code
status: blocked
epic: port-frame
port: true
depends_on: [wait-agent-rules-go, tell-findings-go, review-rounds-go, wait-agent-sign-held, lq-go-no-agent, lqa-noagent-lines-go, loop-exit]
needs: wait-agent-rules-go: internal/waitagent's login incident read. tell-findings-go: internal/tellrounds. review-rounds-go: internal/review.Rounds. wait-agent-sign-held: internal/stall's held read. lq-go-no-agent: internal/leadqueue. lqa-noagent-lines-go: internal/noagent's lines.; the epics this one waits on (loop-exit): this epic is planned ahead of them, so every story waits until they land
touches: [tests/events_tail_test.sh, tests/events_tail_agents_test.sh, internal/waitagent/rules_test.go:tail case, internal/tellrounds/rounds_test.go:tail case, internal/review/rounds_test.go:tail case, internal/stall/held_test.go:tail case, internal/leadqueue/noagent_test.go:tail case, internal/noagent/lines_test.go:tail case, internal/events/events_test.go:tail read back case, docs/port/tests.tsv:events_tail_test.sh and events_tail_agents_test.sh rows, scripts/test-map.tsv:events_tail_test.sh and events_tail_agents_test.sh rows]
estimate_lines: 250
easy: false
---

# The events_tail tests' tail contract is pinned by Go tests on each Go reader, and the two bash tests go

Needs wait-agent-rules-go (internal/waitagent: login incident), tell-findings-go (internal/tellrounds), review-rounds-go (internal/review.Rounds), wait-agent-sign-held (internal/stall: sign held), lq-go-no-agent (internal/leadqueue) and lqa-noagent-lines-go (internal/noagent): the Go readers whose tests gain a tail case. tests/events_tail_agents_test.sh (becomes-a-Go-test) and tests/events_tail_test.sh (retired-with: port-frame, docs/port/tests.tsv:65,70) cut bin/swarm.sh's last line `main "$@"; exit` and source or run the rest (events_tail_agents_test.sh:35-41, events_tail_test.sh:76-79), and frame-events-go deletes main. Their contract: a ` ~~ k=v` tail on every events.tsv row changes nothing a reader decides. For each reader above, find its Go test's tail case; where it has none, add one table case over the same rows (the v0.29.1 fixture of tests/events_tail_helpers.sh, or the synthetic rows), once plain and once tailed, checking the same answer and a non-trivial plain one. The writer half is internal/events' Appender read back through internal/eventsoutcome. internal/events/bash_compare_test.go reads tests/fixtures/events/v0.29.1-sample.tsv (:22), which stays. Then delete both bash tests and their tests.tsv and test-map rows. tests/events_tail_helpers.sh stays: the flow, lead, merge and stall events_tail tests source it.

**Done when:**
- (1) tests/events_tail_test.sh and tests/events_tail_agents_test.sh are gone with their docs/port/tests.tsv and scripts/test-map.tsv rows, and tests/port_tests_list_test.sh passes. (2) The PR lists each contract of the two tests with the Go test that now pins it: login incident, findings told, review rounds, sign held (blocked, clear, no duplicate on repeated polls), the lead queue's no-agent and no-review lines, and the writer's outcome and fields read back. (3) On a worktree copy without .git, each added case goes red with its reader made to read column 5 whole, tail included; the PR quotes the FAIL lines. (4) go test ./... passes, internal/events/bash_compare_test.go with the same number of cases as at the base.
