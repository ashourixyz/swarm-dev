---
status: active
agreed: 2026-12-15
depends_on: []
---

# The lead hands work off

Source: https://github.com/ashourixyz/swarm-dev/issues/1702

## Problem

The lead is meant to supervise.
`docs/method.md:63-64` says it "supervises, reviews and runs `lead` stories, never the agents' work".
On 2026-12-09, on one board, the lead did the new work itself for about 90 minutes while the agents sat idle.
The issue has the figures: 208 lead tool calls, turns of 13 and 25 minutes, and no builder started in 60 minutes.
They come from one lead session on one day. Nobody has measured another.

Four of the issue's seven asks have shipped:

- `status` and `next` print a `lead-bottleneck:` line (https://github.com/ashourixyz/swarm-dev/pull/1734).
- `swarm.sh optimise` prints a `lead share` row (https://github.com/ashourixyz/swarm-dev/pull/1710).
- `board-pr open` warns when the lead adds a code story no plan wrote (https://github.com/ashourixyz/swarm-dev/pull/1722).
- The upgrade's scar review lists the lead's own scripts (https://github.com/ashourixyz/swarm-dev/pull/1719).

The issue's ask 5, a nudge after a long run of the lead's own work, was folded into the first of these.
Ask 2 (a task agent) is this epic.
Ask 4 (a `next` line for a design outside `docs/hld/`) is dropped, and Non-goals says why.

What is still wrong, on main at `0c50ff26`, 2026-12-15:

- Three shipped texts send the lead to "a task agent", and nothing says what that is.
  They are the bottleneck line's exit (`internal/leadqueue/bottleneck.go:30`), the lead's instructions for that line (`commands/swarm.md:205-208`) and the `lead share` row's fix (`internal/optimise/leadshare.go:148`).
  `docs/reference-building.md:295-297` and `docs/reference-lead.md:1450` repeat them.
- The command for it exists, and the lead is never told to use it this way.
  `swarm.sh agent <tab> <name> <cwd> <role> <prompt-file>` (`bin/lib/agents.sh:615`) starts an agent in its own pane on any brief, and the bottleneck line already counts it as a hand-off (`internal/leadqueue/bottleneck.go:54-56`).
  The planning commands use it (`commands/plan-epic.md:18`).
  `commands/swarm.md` names it only to start a builder in a story's worktree (`commands/swarm.md:286`, `:346`, `:462`, `:466`).
- `commands/swarm.md` has no rule on where each kind of job goes.
  Most of what the lead did by hand in the incident already had a path: `/hld` and the planning chain for the design and its findings, and a one-off story for the config change.
  Timing two test suites had none that the lead was told of.
- The bottleneck line can show while the lead does work that is its own.
  Six of `next`'s steps count as "nothing startable" and are still the lead's: `retro`, `release`, `stage`, `hld`, `collect` and `escalated` (`internal/leadqueue/bottleneck.go:58-64`).
  While a conductor works, the step is `wait` and a due retro or release comes as a later line, `also: retro ...` or `also: release ...` (`internal/next/step.go`, `waitSay`).
  The check reads only the step's first line (`internal/next/report.go`, `Bottleneck`), so it never sees that one.

This board does not show the problem: `swarm.sh optimise`, run once on 2026-12-11, put the lead at 3,343 of 55,756 working minutes over 30 days.
That is 6%, under the row's 25% level.
The incident's board is on another machine, and nobody has read the figure there.

## Goals

The lead has one rule for where each kind of job goes, every text that tells it to hand work off names a path in that rule, and the bottleneck line stays quiet while the lead does its own steps.

**Done when:**

- `commands/swarm.md` has one rule that says where each kind of job goes:
  - A design goes to `/hld`, and findings on a design go to that HLD's agent.
  - A change bigger than one PR goes to `/epic`, then `/plan-epic`.
  - A one-off change to the repo is a one-off story that carries `fix: true` or links its GitHub issue, the two forms `board-pr open` takes with no warning.
  - An investigation goes to an agent started with `swarm.sh agent`.
  - A light measurement goes the same way. One that puts load on the machine, such as timing whole test suites, runs on another machine, as `rules.md` says.
  - A machine setting outside any repo, such as `~/.swarm/test-cap`, stays with the lead. The user's own settings files stay the user's.
  - Several requests from the user at once each go through this rule, so none waits for the lead to finish another.
- For an investigation or a light measurement the rule gives the exact `swarm.sh agent` call, with the role `survey` and a tab whose name starts with neither `scope-` nor `plan-`.
  It says the brief must tell the agent to change nothing, where the report lands, how the lead waits for it, and that the lead closes the pane once it has read the report.
- The PR that adds the call quotes one real run of it as written: the agent started, its report was at the path the rule names, and its pane closed.
- The bottleneck line's exit, its arm in `commands/swarm.md` and the `lead share` row's fix each name a path in that rule, and none of them sends a one-off change through `/plan-epic`.
  `grep -rni "task agent" bin cmd internal commands docs skills templates tests` prints nothing.
- The bottleneck line does not show when `next`'s step is `retro`, `release`, `stage`, `hld`, `collect` or `escalated`, or when its lines name a due retro or release beside a conductor's `wait`.
  With the rest of its test met it still shows at `gate`, `done` and a `wait` with no retro or release due.
  A test holds each case.
- `docs/reference-building.md` (the line and its test) and `docs/reference-lead.md` (the `lead share` row) say what the code does, each in the PR that changes it.

## Non-goals

- Pre-answered user decisions (https://github.com/ashourixyz/swarm-dev/issues/2144).
  They need a new board field that `next`, the gate, `status` and `board-pr open` all read, and get an epic of their own.
  Nothing on the board carries the issue yet, so the lead starts that epic with `/epic` once this one is agreed.
- A new role or command for these jobs. `swarm.sh agent` and the `survey` role do them.
- Enforcing "change nothing".
  `survey` can edit, commit and push, and only its brief says not to, as with the planning agents today (`commands/plan-epic.md:49`).
- Drafting an HLD while the user is away. `/hld` is co-written with the user.
- Logging when the bottleneck line shows.
  The check runs only with `next` or `status`, so a log could never show a lead that runs neither, and nothing would read it.
- Showing the bottleneck line anywhere but `next` and `status`.
  A lead that runs neither for a long stretch does not see it. No such case is on record since the line shipped.
- Keeping the line quiet while the lead runs a `kind: lead` story.
  Nothing records that the lead has started one, so the line can still show then.
- Changing the 20 minutes or the idle-agent part of the line's test.
  Idle agents beside a busy lead are what the incident looked like.
  A finished investigation agent counts as idle until its pane closes, which is why the rule has the lead close it.
- Blocking the lead, whether with a Stop hook or anything else that holds a turn.
- Reading the lead's private notes.
- A `next` line for a design outside `docs/hld/`, the issue's ask 4.
  Its story, `next-design-to-hld`, left the board in https://github.com/ashourixyz/swarm-dev/pull/1903.
  It would read only the board's own files, and the incident's design was in the lead's notes, so it would not have fired.
  It would also have to guess which file reads as a design, and `rules.md` says to match on exact records.
  The new rule covers the case: a design goes to `/hld`.
- Whether `/plan-hld` and `/plan-epic` can plan one design across several repositories. The issue lists it as not verified.
- Measuring the incident's board again.
  The epic closes on its own checks, so it does not prove that a lead there would now hand work off. The user chose this on 2026-12-15.

## Constraints

- New logic lands in Go, as AGENTS.md says while the port runs.
  The line's test and its exit already live there.
- Every story here is `fix: true` and ships in a patch as soon as it merges.
  The user decided on 2026-12-15 that the job rule counts as a fix: the line has told the lead to start "a task agent" since v0.43.0 without saying how.
- One or two stories in all.
  `patch_batch` is 1 on this board, so each fix that merges names a patch, and that patch carries every port merged so far (`internal/next/patch_verdict.go`, `PatchDecide`).
  No port story was ready on 2026-12-15, so landing early avoids shipping half a port group.
- The epic carries no `stage:`.
  A merged story of a staged epic stops `next` from naming any patch until that stage ships (`docs/reference-merging.md:1512`), which would hold up the four port patches of the v0.48 HLD.
- Every line names its exit (`docs/method.md`, "Every stop names its exit"), and the reference docs list it.
- Every match is on an exact record (`rules.md`).

**Your part:** none once you agree this epic.
This board has `merge = agent`, so the review agents merge its PRs.
