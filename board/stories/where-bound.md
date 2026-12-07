---
kind: code
status: blocked
epic: port-status
fix: true
depends_on: [foundation-exit, port-lead-queue-agents]
needs: the epics this one waits on (foundation-exit, port-lead-queue-agents): this epic is planned ahead of them, so every story waits until they land
touches: [bin/lib/agents.sh:agent_where, tests/where_test.sh:bound checks, docs/port/swarm-names.tsv:SWARM_WHERE_HERDR_WAIT row]
estimate_lines: 70
easy: true
---

# where bounds each of its herdr reads

Needs no story. fix: true, a change on purpose: agent_where (bin/lib/agents.sh:3021-3028) reads herdr's agent, pane, workspace and tab lists with no bound, so a hung herdr holds where for good. where-switch's Go needs a bound on every herdr start (AGENTS.md, Go layers), so this adds it in the bash first and the port changes nothing (critic). It is a fix to bash not yet ported, kept small; where-switch picks it up. New WHERE_HERDR_WAIT=10 beside agent_where: how long each of where's herdr reads may take, as lead-session-go's HERDR_LIST_SECONDS is 10 s. SWARM_WHERE_HERDR_WAIT (a positive integer; a seam that tests set) overrides it, and gets its docs/port/swarm-names.tsv row. Each read runs under `within "${WHERE_HERDR_WAIT}"` with stdin from /dev/null. A cut agent list fails as a failed one does (`herdr gave no agent list`); a cut pane, workspace or tab list reads as empty, as a failed one does. No fixture's output changes, so no allow entry (P14).

**Done when:**
- (1) New checks in tests/where_test.sh, with SWARM_WHERE_HERDR_WAIT=1 and a herdr stub that execs a 37 s sleep for one list: a hung agent list prints `herdr gave no agent list` and exits 1 within 3 s; a hung tab list still prints the agent's line, its tab label as a failed list leaves it, within 3 s. (2) On a worktree copy without .git each goes red with that read's within dropped. The PR quotes the FAIL lines. (3) tests/where_test.sh, tests/port_swarm_names_test.sh, shellcheck and scripts/select-tests.sh --run pass.
