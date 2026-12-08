---
kind: code
status: ready
epic: v041-fixes-speed
fix: true
depends_on: []
touches: [internal/optimise/testcap.go, internal/optimise/testcap_test.go, cmd/swarm/optimise.go:test cap input, scripts/test.sh:slot wait log, AGENTS.md:Levers test-cap, docs/reference-lead.md:optimise test-cap finding]
estimate_lines: 200
easy: false
---

# optimise suggests a test cap from how long make test runs waited for a slot and the machine's load

The user asked on 2026-12-08 that the levers the lead tunes by hand show up in `swarm.sh optimise`. That day the lead set `~/.swarm/test-cap` to 4 when about 30 `make test` runs at once took load to 58 on 14 cores, then raised it to 6 when all 4 slots were full and builders queued just to run their tests, with load at 35 and 25% memory free. Both calls were made by reading `uptime`, the slot folder and memory by hand.

`~/.swarm/test-cap` is no `swarm.sh` setting (AGENTS.md, Working on this repository), so optimise suggests a number, not a config line:
- scripts/test.sh logs, for each run, how long it waited for a slot (a line in a local log it already keeps, or a new one), so the wait can be read later.
- In Go (internal/optimise): from the recent slot waits, the cap in force, the core count and the load average, optimise prints a finding when runs often wait long for a slot while load per core stays low (suggest a higher cap), or when load per core is high while the cap is unset or high (suggest a lower one). Each finding names the numbers it read and gives the fix as `echo <n> > ~/.swarm/test-cap`. Thresholds are named constants.
- AGENTS.md's Levers line for `~/.swarm/test-cap` adds one sentence: `swarm.sh optimise` suggests a value.

It lands in Go where the rules are (internal/optimise); scripts/test.sh only gains the wait line.

**Done when:**
- A Go test over recorded slot waits and load readings: long waits at low load suggest a higher cap, high load with a high or unset cap suggests a lower one, and a balanced machine gives no finding.
- A test.sh case shows the wait line logged for a run that waited for a slot.
- AGENTS.md and docs/reference-lead.md name the finding, one sentence each.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
