---
kind: code
status: blocked
epic: port-lead-queue-agents
port: true
depends_on: [prq-arms, prompt-lines-binary, session-mtime-binary, foundation-exit, port-lead-queue-prs]
needs: prq-arms: cmd/swarm/lead_reads.go's bridge runner; prompt-lines-binary, session-mtime-binary: prompt_lines as they leave it (shared touches part); the epics this one waits on (foundation-exit, port-lead-queue-prs): this epic is planned ahead of them, so every story waits until they land
touches: [bin/swarm.sh:_lead-starts arm, bin/swarm.sh:_lead-starts in READ_ONLY_COMMANDS, tests/events_test.sh:_lead-starts in RO_EXPECTED, bin/lib/lifecycle.sh:lead_bridge_starts beside wait_lead_resume, bin/lib/lifecycle.sh:lead_sleep_exit beside wait_lead_resume, bin/lib/lifecycle.sh:prompt_lines sleep case, cmd/swarm/lead_starts.go, cmd/swarm/lead_starts_test.go, tests/lead_starts_test.sh, docs/port/locks.tsv:review_restart and wait_lead_resume call-site rows, docs/port/exit-codes.tsv:_lead-starts rows, scripts/test-map.tsv:tests/lead_starts_test.sh row]
estimate_lines: 230
easy: false
---

# A second bash arm runs the two starts the lead's Go leaves to bash: a review agent's restart and a sleep stop's resume

Needs prq-arms: cmd/swarm/lead_reads.go's bridge runner, which this arm's Go funcs take as it is, never copied; prompt-lines-binary and session-mtime-binary: prompt_lines as they leave it (a shared touches part). review_restart and wait_lead_resume are detached starts. AGENTS.md allows os/exec in wiring only in cmd/swarm/bridge.go, and bridge-starts is stage 3, so they stay bash and the Go reaches them through the bridge. They get their own arm, `_lead-starts <kind> [args]`, since lqa-arms adds kinds to lead_bridge_reads at the same time; its body lead_bridge_starts sits beside wait_lead_resume. Kinds: review-restart <slug> <PR URL> <try> (review_restart; prints 0 started, 1 not); sleep-exit <agent> <stop> <read file> <pane> <new> <last kind> (the `sleep)` case of prompt_lines moved unchanged into lead_sleep_exit beside wait_lead_resume, printing `<new> <exit>`; prompt_lines calls it in place of its inline case, so its output is the same). The arm logs no command event: it joins READ_ONLY_COMMANDS and tests/events_test.sh's RO_EXPECTED. review_restart and the resume's tell log their own events, as today. cmd/swarm/lead_starts.go: a Go func per kind. Locks: tests/port_locks_test.sh counts a call to a function that holds a lock as a take site, so lead_bridge_starts' review_restart call and lead_sleep_exit's wait_lead_resume call each get a row in docs/port/locks.tsv, and prompt_lines' wait_lead_resume row goes. Both mkdir locks stay bash-held and the Go takes none, so P4's two-sided lock test does not apply; the PR says so.

**Done when:**
- (1) cmd/swarm tests with a stub runner: each kind's func parses its answer, and a failed bridge is an error. (2) tests/lead_starts_test.sh: review-restart with tries left (one review-agent:restart line, a stub review-agent started) and with its lock held (nothing started, 1); sleep-exit for a new sleep stop (the resume started) and one already resumed (the tell's exit); no command event from the arm. (3) tests/wait_lead_test.sh, the sleep cases of tests/wait_lead_lines_test.sh, tests/port_locks_test.sh and tests/events_test.sh pass with no case changed. (4) On a worktree copy without .git, review-restart ignoring its lock, and the arm taken out of READ_ONLY_COMMANDS, each go red; the PR quotes the FAIL lines. (5) shellcheck, make check, gofmt -l ., go vet ./..., go test ./... and scripts/select-tests.sh --run pass.
