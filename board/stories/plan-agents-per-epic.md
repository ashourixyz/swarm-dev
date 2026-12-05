---
kind: code
status: ready
fix: true
touches: [commands/plan-epic.md:agents, commands/plan-hld.md:agents, bin/lib/lifecycle.sh:plan_lines, bin/lib/agents.sh:agent_name, docs/reference-planning.md:agents, tests/plan_names_test.sh]
estimate_lines: 260
easy: false
---

# Two epics can be planned at the same time: plan agents and their briefs are named per epic

Plans run one at a time today. Every plan's agents share the same names (`survey`, `lead`, `codex`, `critic`, `skeptic-<story>`) and the same brief files (`.swarm/briefs/<name>.md`), so a second plan's agents fail to start while the first's are open. The lead's rules say so too: "Never run two plans' agents at once". About 30 port epics still need plans. Between 2026-12-04 and 2026-12-05 each plan took 1 to 4 hours (the port-board-readers planner sat in one turn for over 4), so planning them in a row would take weeks. The user asked on 2026-12-05 for the port to go faster.

Name each plan agent for its epic: `<role>-<epic>` (for example `lead-port-tell`, `skeptic-port-tell-<story>`), cut to the agent-name limit as agent names are cut today. Write its brief to `.swarm/briefs/<epic>/<role>.md`. The outputs already sit under `.swarm/<epic>/`. plan_lines, `planned:` and `plan-missing:` (and plan-agent-stall's `plan-stalled:`) find a plan's agents by the new names, and still find agents named the old way, for plans started before the upgrade. commands/plan-epic.md and commands/plan-hld.md use the new names. The lead's rule "never run two plans' agents at once" becomes "at most PLAN_PARALLEL (3) plans at once", in commands/swarm.md.

**Done when:**
- Two fixture plans, for epics a and b, start their survey and lead agents at the same time with no name clash, and each `planned:` line names only its own epic's agents.
- A plan started under the old names is still found by plan_lines (`planned:` and `plan-missing:`).
- Each plan's briefs land under `.swarm/briefs/<epic>/`.
- commands/swarm.md allows PLAN_PARALLEL plans at once.
- Each case is in tests/plan_names_test.sh and fails when its part of the fix is removed (proved on a worktree copy, as AGENTS.md says).
