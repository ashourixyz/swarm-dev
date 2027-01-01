---
kind: docs
status: ready
fix: true
depends_on: []
touches: ["README.md:Running it day to day", "docs/running.md:the wrong session leads"]
estimate_lines: 15
easy: true
---

# The README says a loop is optional

`README.md` § Running it day to day tells the reader to run `/loop /swarm-dev:swarm` so that the lead comes back to the board.
That is out of date: `swarm.sh wait --lead`, which `/swarm-dev:swarm` starts in the background, wakes the lead and runs the board's upkeep every 10 minutes, so "the lead needs no loop of its own" (docs/reference-lead.md).

Say that running `/swarm-dev:swarm` once is enough while that session stays open and the computer is awake.
Say that `/loop /swarm-dev:swarm` is an optional backup, which brings the lead back if that watcher stops.
Say that the outside check notifies the user when the lead stops, and does not restart it.
Make docs/running.md's `superseded:` row agree: `/swarm-dev:swarm` is enough there too. Check the other mentions of `/loop` in README.md and docs/, and change only one that says a loop is needed.

**Done when:**

1. README.md names `/swarm-dev:swarm` as the way to keep it going and calls the loop optional.
2. No page under docs/ says that a loop is needed.
3. The docs tests pass.
