---
status: draft
depends_on: []
---

# The lead hands work off

Source: https://github.com/ashourixyz/swarm-dev/issues/1702

## Problem

The lead is meant to supervise.
`docs/method.md` says it "supervises, reviews and runs `lead` stories, never the agents' work".
On 2026-12-09, on one board, the lead did the new work itself for about 90 minutes while the agents sat idle.
The issue has the figures: 208 lead tool calls, turns of 13 and 25 minutes, and no builder started in 60 minutes.
They come from one lead session on one day, and nobody has measured a second.

Four of the issue's seven asks shipped in v0.43.0, before this epic was agreed:

- `status` and `next` print a `lead-bottleneck:` line (https://github.com/ashourixyz/swarm-dev/pull/1734).
- `swarm.sh optimise` prints a `lead share` row (https://github.com/ashourixyz/swarm-dev/pull/1710).
- `board-pr open` warns when the lead adds a code story no plan wrote (https://github.com/ashourixyz/swarm-dev/pull/1722).
- The upgrade's scar review lists the lead's own scripts (https://github.com/ashourixyz/swarm-dev/pull/1719).

Ask 4, a `next` line for a design that sits outside `docs/hld/`, was filed as the story `next-design-to-hld` and is dropped.
Non-goals says why.

What is still wrong, as of main on 2026-12-11:

- Three shipped texts send the lead to "a task agent", and swarm-dev has none: no role in the model policy (`internal/policy/policy.go:32-55`), no brief and no command.
  They are the bottleneck line's exit (`internal/leadqueue/bottleneck.go:30`), the lead's instructions for that line (`commands/swarm.md:175-178`) and the `lead share` row's fix (`internal/optimise/leadshare.go:148`).
  `docs/reference-building.md:275-277` and `docs/reference-lead.md:1241` repeat them.
- `commands/swarm.md` still has no rule on where each kind of job goes.
  Four of the five jobs the lead did by hand already had a path: `/hld` and the planning chain, the HLD reviewer, a one-off story, and stories or conductor notes.
  Only timing two test suites had none, and a read-only subagent covers it.
  Nothing tells the lead so.
- The bottleneck line reaches the lead only when it runs `next` or `status` (`bin/lib/board.sh:1353`, `bin/lib/merge.sh:5189`).
  A lead with its head down in the work may run neither.
- The line's test was never agreed.
  It needs "at least one agent idle or done" (`docs/reference-building.md:279`), which is true on almost any board with a finished agent's pane open.
  It also counts a retro or a release as "nothing startable" (`docs/reference-building.md:278`), so it can fire on work that is the lead's by design.
- A line that shows leaves no record: the check "writes nothing" (`cmd/swarm/lead_bottleneck.go:46-47`).
  So nobody can say how often it has shown, or whether the lead then handed anything off.

The measure exists now, and on this board it does not show the problem.
`swarm.sh optimise`, run once on 2026-12-11, says the lead worked 3,343 minutes in 672 turns over 30 days, against 52,413 minutes for the agents.
That is 6% of the working minutes, under the row's 25% level.
The incident's board is another machine, and nobody has run the measure there.

## Goals

OPEN: the goals below are a sketch until the scope is agreed.

**Done when:**
- No line, doc or fix text names a task agent. Each names a path that exists.
- `commands/swarm.md` has the rule on where each kind of job goes.
- OPEN: the bottleneck line's test.
- OPEN: whether the lead sees the line mid-turn.

## Non-goals

- OPEN: a task agent, a new kind of agent for jobs that make no PR.
- Blocking the lead. No Stop hook and nothing that holds a turn.
- Reading the lead's private notes.
- A `next` line for a design outside `docs/hld/`, the issue's ask 4.
  Its story, `next-design-to-hld`, was held for this epic (https://github.com/ashourixyz/swarm-dev/pull/1770) and is dropped from the board, with its stopped build.
  It would read only the board's own files, and the incident's design was in the lead's notes, so it would not have fired.
  It would also have to guess which file "reads as a design", and the rules say to match on exact records.
  The rule on where each job goes covers the case: a design goes to `/hld`.
- Whether `/plan-hld` and `/plan-epic` can plan one design across several repositories. The issue lists it as not verified.

## Constraints

- New logic lands in Go, as AGENTS.md says while the port runs. `status` and `next` are still partly bash and their port epics have stories open, so the bash keeps only the call, and a story that touches the same bash as a port story gets a `depends_on`.
- Every line names its exit (`docs/method.md`, "Every stop names its exit"), and the reference docs list it.
- Match on exact records, never a guess (`rules.md`).
- `hooks/` is a protected path: the user merges every PR that changes a hook file.
- A change to a line's wording is a fix and can ship as a patch. A new line or a new hook is new behaviour and ships in a minor, after its retro.

**Your part:** OPEN.
