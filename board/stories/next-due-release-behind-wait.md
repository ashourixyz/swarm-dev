---
kind: code
status: ready
fix: true
touches: [internal/next/step.go:conductor arm, internal/next/step_test.go:release behind a wait, commands/swarm.md:wait arm also lines, docs/reference-lead.md:also lines]
estimate_lines: 120
---

# next names a due release or retro while a conductor works

Found in the v0.45.0 retro: the user caught it. On 2026-12-12 v0.45.0 was due for hours (port-release-gates and port-next had both finished), and the lead never saw it. internal/next/step.go's stepArms runs the conductor arm before the release arm. While any conductor works, the step is `wait <conductor>`, and the retro and release steps never print. With one conductor or another running most of the day, a due release can wait for days.

Change: when the step is a conductor's `wait`, run the release arm too, and print the step it would name after the why, as one line: `also: retro v<x.y.z> ...` or `also: release ...`, the same text the release arm's step and why give, joined. Print nothing when no release is due. Keep the release-held: line as it is. A due release does not replace the wait: the conductor still needs watching.

The logic is in Go already. Any bash or Python this change touches moves to Go in the same PR.

**Done when:**
- (1) A Go test with a working conductor and a due minor with no retro gets `wait <conductor>` as the step and an `also: retro v<x.y.z>` line. With a patch due, it gets an `also: release` line. With nothing due, it gets no also: line for a release.
- (2) Break the new branch (skip the release arm under a wait) and the test goes red; the PR quotes each `--- FAIL:` line.
- (3) Any fixture whose output gains the line has its allow-list entry. commands/swarm.md's `wait <agent>` arm and docs/reference-lead.md say what to do with the line: do the retro or release step while the waits run.
- (4) scripts/select-tests.sh --run, go test ./... and the diff-run job pass.
