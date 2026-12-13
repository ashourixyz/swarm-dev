---
kind: code
status: ready
epic: reliability
touches: [scripts/test.sh:the cap comment block, scripts/test.sh:cap wait loop, tests/test_cap_test.sh:load gate cases, AGENTS.md:Working on this repository machine-wide cap paragraph, AGENTS.md:Levers max_load line, README.md:Levers max_load line, docs/method.md:max_load paragraph, docs/reference-models.md:§ Settings max_load item, bin/settings/315-max_load:row, docs/running.md:test-cap bullet, docs/reference-logs.md:§ Flow and features test-waits.tsv line, scripts/allow/stage-3/test-cap-load-gate.md]
estimate_lines: 190
easy: false
---

# scripts/test.sh takes a test slot only while load per core is under max_load, checked on every pass of its wait

Under a cap in ~/.swarm/test-cap, a run also waits while load per core is over the project's max_load, then takes a slot as today. The cap stays the ceiling. The load check runs on every pass of the wait loop (`until take_slot`, scripts/test.sh:348-360), before each take, never once before the loop. So a run that waited on a full cap at low load takes no slot when one frees while load is high. The wait runs before the binary is built (:524-526), so read load in bash: the first uptime load average over getconf _NPROCESSORS_ONLN, as log_run does (:404). Read max_load from the checkout's .claude/swarm/config with a plain parse, with no swarm.sh call (this board sets 3; the default is off, bin/settings/315-max_load). A value that is not a positive number gates nothing, and the run says so once. No gate when max_load is off or unset, with no cap (no slot exists, and CI has no cap file), for a nested run, or in make test-docker, which takes no slot. This is plain load per core: internal/loadhold also adds load per recent build start, which the runner cannot read. While load holds it, it prints the load and max_load each time they change, with no time limit, as the slot wait has none (HLD:460). An interrupt leaves nothing behind (cleanup frees .new.<pid>). test-waits.tsv's seconds stay the wait for a slot alone: the seconds load held the run are left out, so swarm.sh optimise's test-cap finding reads them as before. Tests stub uptime and getconf on PATH, and never create load (rules.md). scripts/test.sh maps to every test, so run make test TESTS=tests/test_cap_test.sh; CI's full run is the gate. agentenv-go touches only scripts/test.sh's AGENT_ENV comment. No port story ports scripts/test.sh, which is this repo's own runner and runs before the build. No new setting (epic out of scope). max_load's meaning grows, so every doc that states it says a make test run of this repo waits too: one sentence added at the end of each, never inside a sentence that lists things. The setting's row is the one line in its own file, so its added clause clashes with no other PR; name the rendered table's change in scripts/allow/stage-3/test-cap-load-gate.md if a diff fixture prints it.

**Done when:**
- tests/test_cap_test.sh, cap 2, stub load above max_load: a run takes no slot, prints the load and max_load while it waits, and starts its tests only once the stub's load drops under it.
- Cap 1, a live run holding the slot, stub load low; then the stub load rises over max_load and the slot frees: the waiting run takes no slot and starts no test until the load falls again.
- With a low stub load and a cap of 1, two runs still never overlap.
- With max_load = off, with no cap file, for a nested run, and in make test-docker, a high stub load holds nothing; a max_load that is no positive number holds nothing and is named once.
- A run held by load and then by a slot writes a test-waits.tsv line whose seconds leave out the load-held seconds.
- A run interrupted while load holds it leaves no .new.<pid> and no slot.
- AGENTS.md's machine-wide cap paragraph and its Levers max_load line, README.md's Levers max_load line, docs/method.md's max_load paragraph, docs/reference-models.md's max_load item, bin/settings/315-max_load's row, docs/running.md's test-cap bullet and docs/reference-logs.md's test-waits.tsv line each say a run of this repo's make test waits for load too.
- Each new check goes red with the load gate removed, and the rising-load check goes red with the gate moved before the loop, proved on a copy of the worktree without .git.
