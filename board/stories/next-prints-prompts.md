---
kind: code
status: ready
fix: true
touches: [internal/next/report.go:prompt lines, internal/next/report_test.go:prompt case, docs/reference-lead.md:next lines, commands/swarm.md:next prompt lines]
estimate_lines: 120
---

# next prints the prompt: lines, so a lead that only runs next sees an agent waiting on a question

Found on 2026-12-12, caught by the user. The builder of touches-quoted-comma-lint stopped on a question dialog in its pane. `swarm.sh wait --lead` prints `prompt: <agent> (prompt)` for that (bin/lib/lifecycle.sh, near line 4096), but `next` does not. A lead driven by a /loop that runs `next` each pass, with no `wait --lead` running (as after a session restart), never sees it, and the build sits until someone reads the pane.

Change: `next` prints each `prompt: <agent> (<kind>) ...` line `wait --lead` would, after the step's why, with the same text and exit, and `swarm.sh status` lists it under Waiting on you. It reads the same queue `wait --lead` keeps, starting no new herdr read where the queue already has the line. The logic goes in Go (internal/next); any bash or Python this touches moves to Go in the same PR, as the user asked in the v0.45.0 retro.

**Done when:**
- (1) Go tests: an agent blocked on a question gives one `prompt:` line in next's output, and a `waiting <N> min` form once it has waited question_minutes; no line once it has moved on.
- (2) Breaking the rule turns its test red; the PR quotes each `--- FAIL:` line.
- (3) commands/swarm.md's step 1 and docs/reference-lead.md say next prints these lines and what to do. Any fixture whose output changes has its allow-list entry. go test ./... and scripts/select-tests.sh --run pass.
