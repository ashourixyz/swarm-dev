---
kind: code
status: blocked
epic: port-agent-starts
port: true
depends_on: [store-start-methods, readers-exit]
needs: store-start-methods: internal/dirlock and Store.MakeDir.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/agentrecord/record.go, internal/agentrecord/record_test.go, cmd/swarm/record_agent.go, bin/ported/_record-agent, bin/lib/agents.sh:record_agent, docs/port/locks.tsv:record_agent row, tests/record_lock_test.sh, scripts/test-map.tsv:internal/agentrecord row]
estimate_lines: 190
easy: false
---

# record_agent runs in Go, under agents.tsv's lock

Uses store-start-methods' internal/dirlock and Store.MakeDir. Rules package internal/agentrecord: Record (record_agent, bin/lib/agents.sh:935): the 7-field line under .swarm/agents.tsv.lock taken with dirlock as state_lock takes it (no stale clear, a die after STATE_LOCK_WAIT 10 s naming the lock, bin/lib/board.sh:3258), the date through internal/clock, and the version file from internal/plugin.Version. Entry `_record-agent <agents-log> <versions-dir> <role> <name> <kind> <model> <effort> <session>`; bash record_agent becomes a binary_run line. start_rung's read-then-replace of agents.tsv stays bash and takes the same lock, so tests/record_lock_test.sh has the bash holding it while the Go waits, and the reverse (P4). Update docs/port/locks.tsv's record_agent row. record_agent has only start_agent as caller: start-agent-go deletes the bash wrapper and calls Record in-process.

**Done when:**
- (1) tests/record_lock_test.sh passes both ways. (2) tests/no_agent_test.sh and tests/escalate_ladder_test.sh pass, and a Go test writes the line and the version file as the bash's recorded output. (3) On a worktree copy without .git, the lock test goes red with the lock not taken; the PR quotes it.
