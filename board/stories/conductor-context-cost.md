---
kind: code
status: later
touches: [internal/sections/conductor_wakes.go, internal/sections/conductor_wakes_test.go, cmd/swarm/section.go:conductor_wakes, bin/lib/lifecycle.sh:conductor wakes, bin/swarm.sh:CONFIG_KEYS, docs/reference-logs.md:conductor wakes, docs/method.md:wake_action_floor, tests/conductor_wakes_test.sh]
estimate_lines: 280
easy: false
---

# Conductors wake when the repo's own pace says something may need them, and never later than now for anything that does

`swarm.sh flow --since 2026-11-06` (run 2026-12-06) priced conductors at $2,689 over 93 agents at list price, more than half the builders' $4,723 over 329. Their tokens are almost all re-read context: 2.0 billion cache-read input tokens against 4.8 million output. Each wake re-reads the session. The user wants conductors to stay on `opus high` and stay responsive (2026-12-06), so the fix is to measure each wake and tune when the conductor wakes to the repo's real pace, not to cut context or wake less across the board.

Measure, as a new flow section `conductor_wakes`, from the session logs and events.tsv:
- per wake: why it woke (which watch, wait or note line, or a poll), the tokens it re-read, the seconds the turn took, and whether it acted (started a build, told an agent, wrote its report) or only re-armed its wait;
- per wake reason: how often it led to action, and the time from the event to the conductor's first action on it;
- the repo's pace: median and p90 CI time per PR, review time per round, PR open rate and merge-queue time.

Then tune, from those numbers:
- A wake reason that needs action is never delayed: a red check, a finished review, a held or escalated story, a stop note, a note from the lead, a login or API error.
- A wake reason that has led to action in under a set share of its wakes over the last window (a setting, `wake_action_floor`, default off) is spaced to the repo's own pace. For example, a check on a PR's CI does not wake the conductor before that repo's median CI time has passed since the PR's last push.
- Responsiveness is the guard: the event-to-action time for every reason that acts must not get worse. The PR shows it before and after.

Fresh-session handovers are out of scope, unless the measurement shows re-read tokens per wake growing with session age on their own. If so, say so in the PR and file a story.

The user set it ready on 2026-12-06, for the next release.

**Lands in Go** (the user's rule, 2026-12-06: new commands and new logic go in Go). The `conductor_wakes` flow section is a Go section in internal/sections, run through the `_section` entry as the Go flow sections are (https://github.com/ashourixyz/swarm-dev/pull/1252), with no .py file. The wake spacing decision is a Go function in the same package. Only the call that delays a wake stays where the conductor's waits are (bin/lib/lifecycle.sh), and it asks the binary for the decision.

**Split (2026-12-06):** codex ran 17 rounds on this story without a clean pass, so the lead split it into conductor-wakes-measure and conductor-wakes-tune for v0.39.0. This story is kept `later` only so https://github.com/ashourixyz/swarm-dev/pull/1404 stays open as their code source; the lead drops it once both have merged.

**Done when:**
- The logic is in Go and passes `go test ./...` and the layer checks (`go test ./internal/layers/`); bash adds no logic, only the dispatch, through its bin/ported marker.
- `swarm.sh flow` prints `conductor_wakes` with the per-wake, per-reason and pace numbers above. With stand-in session logs and events, the numbers match a hand count. This is in tests/conductor_wakes_test.sh.
- With `wake_action_floor` off, wakes are as today. With it on, a reason below the floor is spaced to the repo's pace, and a reason that needs action is never delayed, in a stand-in test.
- The PR body gives tokens per wake, the no-action share and event-to-action time per reason, before and with the floor on for one epic, and event-to-action time is no worse.
- The setting is in CONFIG_KEYS and docs/method.md's settings table, off by default.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
