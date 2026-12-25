---
kind: code
status: ready
epic: wake-floor
depends_on: []
touches: ["internal/sections/wake_delay.go:holdable", "internal/sections/wake_delay.go:NeedsAction", "internal/sections/wake_delay.go:addHeld", "internal/sections/wake_delay_test.go:wait:busy cases", "internal/waitagent/settle.go:Settle deadline read", "internal/waitagent/settle_test.go:busy hold cases", "cmd/swarm/wait.go:SettleDeps wiring", "cmd/swarm/wake_delay.go:wakeDelayFor", "cmd/swarm/wake_delay_test.go:wait:busy cases", "docs/reference-models.md:wake_action_floor entry"]
estimate_lines: 180
easy: false
---

# wake_action_floor also holds a conductor's `wait` that ends busy, when busy rarely leads to action

port-wait-agent left `swarm.sh wait` in Go: internal/waitagent's `Settle` (internal/waitagent/settle.go:90), wired by the wait entry at cmd/swarm/wait.go:356.
A `wait` that reaches its deadline with the agent still at work prints `busy`, and `flow`'s conductor_wakes section counts that wake as `wait:busy` (internal/sections/conductor_wakes.go:167).
Today `wake_action_floor` holds only a watch's `watch:no-checks` line (internal/sections/wake_delay.go:24, asked for by cmd/swarm/watch.go:185).

Add `wait:busy` to `holdable`, so `sections.Delay` may hold it under the same rule as no-checks: the floor set, at least `MinWakeSample` such wakes in the window, and an acted share under the floor.
On a conductor's wait (a wait started from a conductor's pane, as the wait already tells apart), when the deadline read says busy, ask for the delay through `wakeDelayFor`'s source and pace, with the age being the seconds the wait has run.
Keep waiting for at most that many seconds, at the same slices.
A read of idle, waiting or gone, a push on a `--past` wait, the usage limit, an API or model error, a stall or a quiet pane ends the hold at once with the line it ends on today.
Only a hold that runs out prints `busy`.
Log the hold as watch's holds are logged (`wake-held` with `reason=wait:busy` and `seconds=`), so `flow` adds the held seconds to that wake.
`addHeld` (internal/sections/wake_delay.go:104) gives held seconds only to a `watch:` wake today: make it give a `wait:busy` line's seconds to that conductor's first `wait:busy` wake in the 2 minutes after it, by the same rule as for a watch.
With the floor off, or a number that is no number, nothing is held, and the wait is byte for byte what it is today.
A wait that is not a conductor's (the lead's, a review agent's, or one run by hand) is never held.

**A `task` wake cannot be held, so this story drops that half.** A `task` wake is the end of a background task that is no `swarm.sh` wait (internal/sections/conductor_wakes.go:46): Claude Code ends the task and wakes the session itself, and no swarm.sh command runs between the task's end and the wake to hold it. Write that reason in docs/reference-models.md's `wake_action_floor` entry, one sentence on its own line, and in the PR body.

**Done when:**
- go test ./internal/sections/: `NeedsAction("wait:busy")` is false. Every other `wait:` kind (idle, waiting, gone, stalled, pushed and the rest at conductor_wakes.go:167) is still true. `Delay("wait:busy", ...)` follows the no-checks rule: 0 under `MinWakeSample` wakes, 0 when the acted share is at or above the floor, and `pace - age` otherwise.
- go test ./internal/waitagent/, with a fake clock and fake reads:
  - floor on, with a delay of 120 s and busy at the deadline: the wait reads on through 120 s, then prints `busy`, and logs one `wake-held` line with `reason=wait:busy seconds=120`.
  - The same, with idle read at 40 s into the hold: it prints `idle` at once and logs no hold that ran out.
  - floor off: it prints `busy` at the deadline, and no read follows.
  - A wait that is not a conductor's, with the floor on: it prints `busy` at the deadline.
- go test ./internal/sections/: a `wake-held reason=wait:busy seconds=120` line followed by a `wait:busy` wake of the same conductor within 2 minutes gives that wake 120 s more event-to-action time. A `watch:` wake after it gets nothing, and a watch hold still goes only to a `watch:` wake.
- On a worktree copy without .git, dropping `wait:busy` from `holdable`, dropping the idle end in the hold, and dropping the `wait:busy` match in `addHeld` each go red, and the PR quotes the FAIL lines.
- gofmt -l . prints nothing. go vet ./..., errcheck, go test ./... and scripts/select-tests.sh --run pass. The diff run passes with no allow entry, since the floor is off on every fixture.
