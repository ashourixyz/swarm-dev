---
kind: code
status: ready
fix: true
depends_on: []
touches: [cmd/swarm/lead_cmd.go:leadCmdHasBoard, cmd/swarm/lead_cmd_test.go, commands/swarm.md:no board yet, docs/reference-lead.md:no board yet]
estimate_lines: 40
easy: true
---

# swarm.sh lead works on a board that has no stories/README.md

Needs nothing. Fixes https://github.com/ashourixyz/swarm-dev/issues/3090. The PR body has `Fixes #3090`, so the merge closes it.

`leadCmdHasBoard` asks for `<board>/stories/README.md`. A board made by hand has none, so no lead is recorded and two sessions can drive it without being told, though `next` and `status` work there. Count a board as there when `<board>/stories` or `<board>/epics` is a folder. commands/swarm.md uses the same README test before it offers `init`: change it the same way.

**Done when:**
- On a board outside any git repo with stories/ and no README, the first `swarm.sh lead` takes the lead and a second session's prints `superseded:` or takes over, as on any board; a test runs both.
- A project with neither folder still prints the no-board line.
