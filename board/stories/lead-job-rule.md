---
kind: code
status: ready
epic: the-lead-hands-work-off
fix: true
touches: [commands/swarm.md:lead-bottleneck, commands/swarm.md:Where each job goes, internal/leadqueue/bottleneck.go:BottleneckExit, internal/leadqueue/bottleneck.go:bottleneckStarts, internal/leadqueue/bottleneck_test.go:a task agent the lead started, internal/optimise/leadshare.go:Fix, cmd/swarm/optimise_work_test.go:lead share, tests/lead_bottleneck_test.sh:LINE, docs/reference-building.md:lead-bottleneck, docs/reference-lead.md:lead share]
estimate_lines: 120
easy: false
---

# Give the lead one rule for where each job goes, and point the bottleneck line and the lead share row at it

Fixes https://github.com/ashourixyz/swarm-dev/issues/1702 (ask 2).

Three shipped texts send the lead to "a task agent", and nothing says what that is: the bottleneck line's exit (`internal/leadqueue/bottleneck.go:30`, `BottleneckExit`), its arm in `commands/swarm.md:205-209`, and the `lead share` row's fix (`internal/optimise/leadshare.go:148`). `docs/reference-building.md:295-297` and `docs/reference-lead.md:1450` repeat them. The command for it already exists: `swarm.sh agent <tab> <name> <cwd> <role> <prompt-file>` (`bin/lib/agents.sh:615`), and the line already counts an ok `agent` as a hand-off (`bottleneck.go:51-56`).

Add one rule to `commands/swarm.md`, in a section of its own ("Where each job goes"), with the cases of the epic's first Done when: a design to `/hld` and findings on it to that HLD's agent; a change bigger than one PR to `/epic` then `/plan-epic`; a one-off repo change to a one-off story with `fix: true` or a linked GitHub issue (the two forms `board-pr open` takes with no warning); an investigation or a light measurement to an agent started with `swarm.sh agent`, a measurement that loads the machine (timing whole test suites) to another machine as `rules.md` says; a machine setting outside any repo (`~/.swarm/test-cap`) stays with the lead, and the user's own settings files stay the user's; several requests at once each go through the rule, so none waits for another.

For the investigation and light-measurement cases the rule gives the exact call: `swarm.sh agent <tab> <name> "$PWD" survey <brief>`, with a tab whose name starts with neither `scope-` nor `plan-` (those tabs are a plan's, `bin/lib/agents.sh:831-835`). It says the brief tells the agent to change nothing and to write its report to `.swarm/<tab>/<name>.md`, that the lead waits with `swarm.sh wait <name>` in the background, and that the lead runs `swarm.sh close <name>` once it has read the report (an open idle pane counts toward the bottleneck line's idle agents).

Then point the three texts at the rule: `BottleneckExit`, the arm in `commands/swarm.md`, the `lead share` row's `Fix`, and the two reference docs, with their tests (`tests/lead_bottleneck_test.sh:57`, `cmd/swarm/optimise_work_test.go:70`, the case name at `internal/leadqueue/bottleneck_test.go:75`, and the comment at `bottleneck.go:53`). None of them may send a one-off change through `/plan-epic`.

**Done when:**
- `commands/swarm.md` has the rule with every case above, and the exact `swarm.sh agent` call for an investigation, with the brief's change-nothing line, the report path, the background wait and the close.
- The PR body quotes one real run of that call as the rule writes it: the agent started, its report was at the path the rule names, and `swarm.sh close` closed its pane.
- `BottleneckExit`, the `commands/swarm.md` arm and the `lead share` row's `Fix` each name a path in the rule, and none sends a one-off change through `/plan-epic`.
- `grep -rni "task agent" bin cmd internal commands docs skills templates tests` prints nothing.
- `tests/lead_bottleneck_test.sh`, `cmd/swarm/optimise_work_test.go` and `internal/leadqueue` tests pass with the new texts.
