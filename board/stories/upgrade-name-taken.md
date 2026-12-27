---
kind: code
status: ready
depends_on: []
touches: ["internal/resumestart/resumestart.go:Upgrade", "internal/resumestart/resumestart_test.go:Upgrade"]
estimate_lines: 80
easy: true
fix: true
loop: true
---

# Upgrade retries an agent's start when herdr still holds its name

On 2026-12-27 `swarm.sh upgrade` to 0.49.1 stranded 5 of 24 agents. For each, herdr answered
`agent_name_taken` and named the agent's own pane as the holder: claude had exited, but herdr, on a loaded
machine, had not dropped its record yet. `Upgrade` in internal/resumestart/resumestart.go tries
`herdr agent start` once, where `Restart` beside it tries twice with a nap between. A `swarm.sh restart`
of three of them minutes later worked first time.

## Scope

- When the start fails with `agent_name_taken` and the holder herdr names is the agent's own pane, `Upgrade` naps and tries again, up to a small named bound of tries.
- A name held by another pane, and any other failed start, still fails on the first try with today's line.
- After the last try, today's `herdr could not start it again (...)` line and the `not started again` hint stay as they are.
- An upgrade stopped (TERM) during a nap still ends within seconds and names the agent, as today.

## Done when

- A test where herdr answers `agent_name_taken` on the agent's own pane once, then starts it, passes with the agent moved, and fails with the retry removed.
- A test shows a name held by another pane is tried once.
- A test shows the bound: a name never freed ends in today's line after the last try.
