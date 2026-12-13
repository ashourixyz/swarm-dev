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

**Your part:**

- You: decide whether the `wait:busy` hold waits for port-wait-agent, as planned here, or lands in place in bash as a named exception to HLD § 2 (contradiction 12).
- You: set `wake_action_floor` in this board's config if you want the wider hold here. It is off, so nothing changes until you do.
