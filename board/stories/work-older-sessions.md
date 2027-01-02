---
kind: code
status: blocked
epic: work-list
depends_on: [work-command, work-clock-test]
needs: "work-command: the builder's session read behind `swarm.sh work`. work-clock-test: the rows of the four commands that start a new session."
touches: ["cmd/swarm/stall_reads.go:session", "cmd/swarm/stall_reads_test.go:older sessions", "cmd/swarm/testdata/work_clock/restart", "cmd/swarm/testdata/work_clock/step-up", "cmd/swarm/testdata/work_clock/_step-up", "cmd/swarm/testdata/work_clock/_ladder-step", "docs/reference-lead.md:swarm.sh work"]
estimate_lines: 80
easy: true
---

# Count a story's earlier builder sessions in its last movement

Needs from work-command: the `session` read on `stallReadsKept` in cmd/swarm/stall_reads.go, which `swarm.sh work` uses for the builder's own work.
Needs from work-clock-test: the rows in cmd/swarm/testdata/work_clock for `restart`, `step-up`, `_step-up` and `_ladder-step`, which say `moves: back to check's result` today.

Each of those four starts a new session for the story's builder, and `swarm.sh work` reads only the newest one.
So the story's last movement goes back in time until the new builder does its first work, and the story looks quieter than it is.
The epic's goal 5 says none of the four may change the age.

Make the read for `swarm.sh work` the newest own work over every session agents.tsv records for the story's builder.
A session whose file is gone counts for nothing. One that is there and cannot be read makes the movement say so, as today.
A session of a review agent that once had the name does not count.
The stall rule's own read stays on the newest session: it asks whether the builder that runs now is stuck.

**Done when:**

- The four rows say the age is unchanged, and TestMoved's clock test passes with them. Read the newest session alone and all four fail.
- A test with two sessions, the older one holding the newer work, gives the older one's time. A third session whose file is gone changes nothing, and one that cannot be read is named as not read.
- `wait --stall` still reads the newest session only: a test with an older session that worked a minute ago and a new one that is silent past the limit still says it stalled.
- docs/reference-lead.md says the builder's tool activity counts over all of the story's builder sessions.
