---
status: active
hld: 2026-12-13-swarm-dev-v0-48-port-by-velocity-operator-merges
depends_on: [port-wait-agent, port-wait-pr]
---

# Hold more conductor wakes that lead to nothing

## Goal

HLD goal 23. Fewer conductor wakes lead to nothing: `wake_action_floor` can also hold `wait:busy` lines, and `task` lines if they can be held at all. It runs on the Go that port-wait-agent leaves, since `swarm.sh wait` is bash today.

## Done when

**Done when:**
- With `wake_action_floor` set, a `wait:busy` line whose reason rarely leads to action is held for a bounded time, and a line that needs action is not. With it off nothing is held.
- The story records whether a `task` wake can be held at all, and drops that half with the reason if not.
- The plan names the target share from `flow`'s conductor_wakes section. One run of `flow` on the real repo after the change gives the share reached.

## Out of scope

- Turning `wake_action_floor` on by default.
- A bash caller for the hold before the port.

## Constraints

- Only bash's conductor_watch asks for the delay, for a watch's line (bin/lib/lifecycle.sh:6183-6197), and watch-switch moves that hold to Go (:6181-6182). `wait:busy` is a line of `swarm.sh wait` (internal/sections/conductor_wakes.go:167), which asks for none. Contradiction 12.
- port-wait-agent's wait-agent-switch waits on stories in later groups (contradiction 3), so this epic starts after port-merge.
- The package port-wait-agent gives `swarm.sh wait` is not on main yet. The plan names it once that port has landed.
- The Go map holds `watch:no-checks` alone (internal/sections/wake_delay.go:24). A line that needs action is never held (:17-23), and 11% of `task` wakes did lead to action (HLD:455).
- A `task` wake is the end of a background task that is no swarm.sh wait (internal/sections/conductor_wakes.go:46), so nothing of swarm.sh stands in its way (HLD open question 6).
- The one run of `flow` follows AGENTS.md:392-398.
- It carries no `stage:`: it ships in the release after its ports land.

**Areas:** internal/sections, cmd/swarm, docs, tests

**Planned (2026-12-25):** two stories, planned by the lead alone on the small path.
- wake-floor-busy (code): `wake_action_floor` also holds a conductor's `wait` that ends busy. It records that a `task` wake cannot be held, and drops that half: Claude Code wakes the session itself when a background task ends, and no swarm.sh command runs in between.
- wake-floor-go (lead): depends on wake-floor-busy. It has the user's **You:** step to set the floor, then one `flow` run.

The first **You:** step below is settled: port-wait-agent has landed, so `swarm.sh wait` is Go (internal/waitagent), and the hold lands there as planned, with no bash exception.

Target, from one `swarm.sh flow --since 2026-12-22` run on 2026-12-25:
- Baseline: 1021 conductor wakes, 75% with no action. `wait:busy` gave 55 of them, 80% with no action: 44 wakes, or 4.3% of all wakes, at a median of 681k tokens read each.
- Target: with the floor set, `wait:busy` wakes that lead to no action fall to 2% or less of all conductor wakes, over a window of at least 3 days.
- `task` wakes (91, 78% with no action) stay as they are, since they cannot be held.
- Reached, from one `flow` run on 2026-12-30: 20 of 810 wakes, 2.5%. The target of 2% was missed.

**Your part:**

- You: decide whether the `wait:busy` hold waits for port-wait-agent, as planned here, or lands in place in bash as a named exception to HLD § 2 (contradiction 12).
- You: set `wake_action_floor` in this board's config if you want the wider hold here. It is off, so nothing changes until you do.
