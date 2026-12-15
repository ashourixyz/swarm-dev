---
kind: code
status: blocked
epic: the-lead-hands-work-off
fix: true
depends_on: [lead-job-rule]
needs: lead-job-rule (docs/reference-building.md's lead-bottleneck section, which both stories change)
touches: [internal/leadqueue/bottleneck.go:startable, internal/leadqueue/bottleneck.go:bottleneckStartSteps, internal/leadqueue/bottleneck_test.go:startable, internal/next/report.go:Bottleneck, cmd/swarm/lead_bottleneck.go:leadBottleneck, internal/status/report.go:nextSection, docs/reference-building.md:lead-bottleneck]
estimate_lines: 150
easy: false
---

# Keep the bottleneck line quiet while next's step is the lead's own work

Fixes https://github.com/ashourixyz/swarm-dev/issues/1702 (the line showing while the lead does its own steps).

It needs from lead-job-rule: docs/reference-building.md's `lead-bottleneck` section, which both change (that story rewrites its exit; this one its test).

The line shows when "nothing is startable", which `startable` (`internal/leadqueue/bottleneck.go`, `startable`) reads as next's step being none of `bottleneckStartSteps` and no `idle:` line naming capacity. Six of next's steps start nothing and are still the lead's own work: `retro`, `release`, `stage`, `hld`, `collect` and `escalated` (`bottleneck.go:58-64`), so the line can show while the lead does them. And while a conductor works, the step is `wait` and a due retro or release comes as a later line, `also: retro ...` or `also: release ...` (`internal/next/step.go`, `waitSay`); the check is given only the step's first line (`internal/next/report.go`, the `d.Bottleneck(first, ...)` call, `cmd/swarm/lead_bottleneck.go`'s `<step>` argument, and `status`'s Next section in `internal/status/report.go`, `nextSection`), so it never sees that line.

Add a set of the lead's own steps beside `bottleneckStartSteps`, and make the check quiet when the step's first word is one of them. Pass the check the step's `also: retro` and `also: release` lines too (from `report.go`, from `status`'s `nextSection`, and through the `_lead-bottleneck` entry's `<step>` argument as next's whole step text), and make it quiet when one of those lines is there. Change nothing else in the line's test: the 20 minutes and the idle-agent count stay (epic Non-goals).

**Done when:**
- A test case in `internal/leadqueue/bottleneck_test.go` for each of `retro`, `release`, `stage`, `hld`, `collect` and `escalated` as the step, with the rest of the line's test met: no line. Falsified by reverting the new set: each case prints the line.
- A test case with the step `wait conduct-<epic>` and an `also: retro v<x>` line, and one with `also: release ...`: no line.
- A test case each for `gate`, `done` and `wait` with no `also: retro` or `also: release` line, the rest of the test met: the line still shows.
- `swarm.sh status` and `swarm.sh next` agree: a test drives both with a `wait` step and an `also: release` line, and neither prints the line.
- `docs/reference-building.md`'s `lead-bottleneck` section says which steps keep the line quiet, in this PR.
