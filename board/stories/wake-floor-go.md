---
kind: lead
status: blocked
epic: wake-floor
depends_on: [wake-floor-on]
needs: "wake-floor-on: the floor set to 20, and wake-floor-reland (#2905) merged. the wait:busy hold in internal/sections/wake_delay.go and internal/waitagent, shipped in a release the conductors run"
touches: [".claude/swarm/config:wake_action_floor"]
estimate_lines: 0
easy: true
---

# Lead: turn the wider wake hold on if the user wants it, and measure the share it reached

Once wake-floor-busy has merged and shipped in a release that every conductor has been upgraded to:

- **You:** set `wake_action_floor` in this board's `.claude/swarm/config` if you want the wider hold here (a percent such as `20`). It is off, so nothing is held until you set it. Say no, and the lead records that the hold stays off and finishes this story.
- The lead lets the conductors run on it for at least 3 days, then runs `swarm.sh flow --since <the day it was set>` once against the real repo, after `gh api rate_limit` (AGENTS.md: never in a loop).
- The lead records the conductor_wakes share reached against the target that the epic's **Planned** paragraph names: `wait:busy` wakes that led to no action, as a share of all conductor wakes. It does so in this story's file, through a board PR, then finishes the story.

**Done when:** the story's file gives the share before and after, beside the target, and the `flow` run's date. Or, on the user's no, it says the hold stays off.

**The user's answer (2026-12-26):** set the floor to 20, which wake-floor-on does. Three days after wake-floor-on merges, the lead runs the one `flow` run and records the share reached against the target.
