---
kind: code
status: ready
epic: misses-measured
depends_on: []
touches: ["internal/sections/flow_incidents.go:who noticed first", internal/sections/flow_noticed.go, cmd/swarm/next_nowait.go:nowait, "docs/reference-logs.md:intervene and who noticed first"]
estimate_lines: 180
easy: false
---

# swarm.sh flow prints how many problems the swarm noticed first and how many the user did

`wait --lead` logs a `lead-woken` event for each line it wakes the lead with, its outcome `ok (<kind>)` (internal/leadlines/lines.go:116). `swarm.sh intervene user-caught` logs what the user found first. Nothing sets the two side by side, so nobody can say whether the swarm is getting better at noticing.

- `flow`'s incidents section gets one more table, `noticed first`, for its window: the swarm's count, per kind and in all, and the user's, per cause and in all.
- Count only the `lead-woken` kinds that name a problem: `no-agent`, `no-review`, `review-idle`, `stuck`, `stopped`, `prompt`, `conflict`, `main-red`, `queue-dropped`, `unsent`, `step-up`, `plan-missing`, `plan-stalled`, `unpushed`, `sign-blocked`, `undelivered`, `held`, `escalated` and `no-wait`. Check each name against what Fold writes, and keep the list in one place. Kinds that are plain news (`merge`, `reported`, `planned`, `idle`, `note`, `usage`) are left out, and the table says so.
- The same target and kind again within an hour is one problem, since a line can go and come back.
- `next` logs the same event, kind `no-wait`, when it prints its `no-wait:` line, once for each time the watch stopped. It still prints the line when it cannot log it. A read-only caller (`_step`) logs nothing.
- Where the window holds no `user-caught` line, print `not measured` for the user's count, never 0: nobody may have logged one. The same goes for the swarm's count with no `lead-woken` line.
- It is a measure only: no target, no gate, and no new file.

**Done when:**

- A test over an events file with several kinds, a repeat within the hour, a repeat after it, and lines outside the window gives the expected counts for both. Count the repeat and it goes red.
- A test: a window with no `user-caught` line prints `not measured` and no 0, and one with two prints 2.
- A test: a plain-news kind is not counted. A test that reads the list against the kinds `leadlines` can write fails when a problem kind is renamed.
- A test: `next` with no watcher for 15 minutes logs one `no-wait` event over two runs, and `_step` logs none.
- `flow`'s other output is unchanged, and docs/reference-logs.md describes the table.
