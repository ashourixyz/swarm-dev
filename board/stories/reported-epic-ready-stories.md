---
kind: code
status: ready
fix: true
touches: [internal/next/front.go:FrontConducts, internal/next/front_test.go:FrontConducts]
estimate_lines: 150
---

# Start a conductor when an epic gains ready stories after its conductor reported

Fixes https://github.com/ashourixyz/swarm-dev/issues/2085.

A conductor reports and stops while its epic's next stories are blocked. The lead finishes the blocker, and the stories turn ready. `swarm.sh next` then prints only `idle: conductor <name> has reported (<time>), exit: collect it` (internal/next/front.go:121). It prints no `conduct <epic>` front line, since the epic still has a conductor's record (front.go:133-194), so nothing builds the ready stories until the lead notices by hand.

Change `FrontConducts` so an epic with a story an agent builds that turned ready after its conductor's report time gets a `conduct <epic>` front line too, after its `collect it` line. The lead then collects the report and starts the conductor, as the swarm command's `conduct` arm says. An epic whose ready stories were all ready before the report gets no new line: its conductor saw them and reported anyway, so the report is what the lead reads. A story under `swarm.sh hold --lead` does not count.

New logic goes in Go, in internal/next, as AGENTS.md's port rule says.

**Done when:**
- A front_test.go case: a conductor's report at T, a story of its epic ready from T+1 (by its status change in the board's git history or events.tsv `unblock` line, whichever front.go already reads), and `next`'s front lines hold both `idle: conductor ... has reported` and `conduct <epic>`. Falsified by reverting the change: the `conduct` line goes.
- A second case: the only ready story was ready before T, and no `conduct <epic>` line comes.
- A third case: the story readied after T is under a lead hold, and no `conduct <epic>` line comes.
- docs/reference-lead.md's list of front lines says when the `conduct` line comes after a report, in its own sentence.
