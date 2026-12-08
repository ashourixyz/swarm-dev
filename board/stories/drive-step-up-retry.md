---
kind: code
status: ready
epic: v041-fixes-speed
fix: true
depends_on: []
touches: [internal/drive/stepup.go, internal/drive/stepup_test.go, cmd/swarm/drive.go:step-up line, internal/stalls/stalls.go:failed step-up, docs/reference-lead.md:drive step-up line]
estimate_lines: 180
easy: false
---

# The drive retries a step-up that failed to start, and stalls names one

On 2026-12-08 oj-go-join's step-up to Fable logged `step-up:failed (start failed)` at 06:37, and nothing retried it or flagged it for 7 hours. Its open PR held readonly-folder through a clash, and seven v0.41.0 stories waited behind that. The lead found it by hand and ran `swarm.sh step-up --resume oj-go-join`.

In Go: the drive tick (internal/drive, the `_drive` entry) finds a story whose last step-up event is `step-up:failed` with a waiting `.swarm/briefs/<slug>.step-up` and no builder in herdr, and runs `swarm.sh step-up --resume <slug>`, at most once per tick and three times per story, then prints a need line naming it. `swarm.sh stalls` prints `idle: <slug>'s step-up failed to start, for <age>, exit: swarm.sh step-up --resume <slug>` for the same story.

**Done when:**
- A Go test over a recorded events log and brief folder: a failed step-up with no builder is resumed once per tick, stops after three tries with a need line, and one with a builder is left alone.
- internal/stalls has a case for the new idle line, with its age and exit.
- docs/reference-lead.md lists the drive's step-up line and the stalls line, one item each.
- Each case fails when its part is removed (proved on a worktree copy, as AGENTS.md says).
