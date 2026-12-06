---
kind: code
status: blocked
epic: port-step-up
port: true
depends_on: [tell-arms, tell-switch, watch-arms, red-scan-switch, rate-backoff-entry, close-arms, close-switch, review-pass-go, dataset-switch, flowq-body-fixture, flowr-runner-switch, oj-go-join, plugin-repo-go, rows-switch, stall-binary, reconcile-arms, readers-exit, port-story, port-close]
needs: tell-arms: tests/tell_arms_test.sh and its pattern; tell-switch, watch-arms, red-scan-switch, rate-backoff-entry, close-arms, close-switch, review-pass-go, dataset-switch, flowq-body-fixture, flowr-runner-switch, oj-go-join, plugin-repo-go, rows-switch, stall-binary: each edits the READ_ONLY_COMMANDS and RO_EXPECTED lines this edits; reconcile-arms: it edits the same READ_ONLY_COMMANDS and RO_EXPECTED lines; the epics this one waits on (readers-exit, port-story, port-close): this epic is planned ahead of them, so every story waits until they land
touches: [bin/swarm.sh:_stall-reads arm, bin/swarm.sh:READ_ONLY_COMMANDS, tests/events_test.sh:RO_EXPECTED, tests/tell_arms_test.sh:_stall-reads case, docs/port/exit-codes.tsv:_stall-reads rows]
estimate_lines: 80
easy: true
---

# stall_reads gets a one-call bridge arm the Go step-up can run

Needs tell-arms' tests/tell_arms_test.sh, whose pattern this follows and which this extends, and reconcile-arms among the stories below. Every story that edits bin/swarm.sh's READ_ONLY_COMMANDS line and tests/events_test.sh's RO_EXPECTED line goes first (depends_on). Bash only; no output changes. A by-hand stalled step-up reads bg= test= sign= fresh with stall_reads (bin/lib/lifecycle.sh:870, bin/lib/agents.sh:1620). stall_reads, story_work_time and sign_held are port-wait-agent's (its Done when names agents.sh:1584-1812), which has no stories yet and comes after this epic (contradictions). So the Go step-up bridges a one-call arm, `_stall-reads <name> <pane>`, printing and exiting as stall_reads does, with no logic of its own, as tell-arms' arms are. The PR says port-wait-agent replaces it with its Go stall_reads under the same name. It joins READ_ONLY_COMMANDS and RO_EXPECTED: a logged line would read as a sign of life to stall.py. sign_held's state line stays its own, as today. docs/port/exit-codes.tsv gains the arm's rows.

**Done when:**
- (1) A new case in tests/tell_arms_test.sh drives `swarm.sh _stall-reads` for a pane that runs a test suite and for one that does not, and prints stall_reads' line each time; events.tsv gets no `_stall-reads` line. (2) It goes red on a worktree copy without .git with the arm's pane argument dropped, and with `_stall-reads` left out of READ_ONLY_COMMANDS; the PR quotes the FAIL lines. (3) tests/events_test.sh passes; shellcheck, make check and scripts/select-tests.sh --run pass.
