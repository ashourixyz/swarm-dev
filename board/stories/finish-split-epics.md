---
kind: code
status: ready
fix: true
depends_on: []
touches: ["internal/next/front.go:frontFinishable", "cmd/swarm/drive.go:finish step", "docs/reference-lead.md:finish lines", "commands/swarm.md:finish line"]
estimate_lines: 120
---

# next offers to finish a split epic once its children are gone

A split epic (`status: split`) counts as done once none of its child epics is on the board, but nothing takes its file off.
On 2027-01-01 five of them were still there, some for weeks, and #3414 removed them by hand.

`frontFinishable` (`internal/next/front.go`) gives a `finish <epic>` line only for an `active` epic whose conductor has run. A split epic is never active and never has a conductor.

Give the line to a split epic too, when no epic on the board names it as its `parent:` and no story names it as its `epic:`. The conductor check does not apply to it.
Its text should fit a split epic: it says no child epic is left.
`wait --lead`'s drive acts on finish lines, under the same grants as for an active epic; make sure it takes this one.
Check that `swarm.sh finish <epic>` works on a split epic, and fix it if it does not.

**Done when:**

1. A test shows a split epic with no child left gets a finish line, and that one with a child epic or a story still on the board gets none. It fails on today's code, and the PR shows that.
2. A test runs `swarm.sh finish` on a split epic with no child, and its board PR deletes the epic's file.
3. A test shows the drive finishes it with `lead_epics = on`, and only says it needs the lead without a grant.
4. Active epics get the lines they get today.
5. The docs and commands/swarm.md's finish line say that it covers split epics.
