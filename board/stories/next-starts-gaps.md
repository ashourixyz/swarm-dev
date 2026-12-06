---
kind: code
status: blocked
epic: port-next
fix: true
depends_on: [next-switch, foundation-exit, port-release-gates]
needs: next-switch: ConductReady and Report live in Go (next-conduct-go, next-report-go), and AgentWorkLeft (next-holds-go) wired; the epics this one waits on (foundation-exit, port-release-gates): this epic is planned ahead of them, so every story waits until they land
touches: [internal/next/conduct.go:ConductReady groups, internal/next/conduct_test.go:review groups cases, internal/next/report.go:Report conduct trigger, internal/next/report_test.go:conduct trigger cases, tests/diff_fixtures_next_report.sh:in-review epic fixture, scripts/allow/stage-2/next-starts-gaps.md, docs/reference-lead.md:started line, docs/running.md:conductor starts]
estimate_lines: 160
easy: false
---

# next starts a conductor for an active epic with work in review and no conductor

Needs next-switch: ConductReady and Report in Go (internal/next/conduct.go, report.go) and next-holds-go's AgentWorkLeft. Folded from the v0.31.0 retro (HLD:327, P7; incidents 774, 784). Today conduct_ready runs only after a wait step, or a no-agent step with a conductor running, and only for groups with a ready story (board_ready --started). So an active epic whose stories are all in review, with no conductor, gets none. Change: ConductReady's groups gain each active epic, and the backlog, with a story in review that an agent still owns (AgentWorkLeft's review rule), and Report runs it after any step of `next` when such a group has no conductor. `_step` never starts one. The start is the dispatched `swarm.sh conduct`, which logs its own event. It prints the existing `started:` line; no new step or line kind (contradictions, user). A test fails on the old behaviour; scripts/allow/stage-2/next-starts-gaps.md names each changed line.

**Done when:**
- (1) A fixture in tests/diff_fixtures_next_report.sh: an active epic with a green unreviewed PR and no conductor gets `started: <conductor> (swarm.sh conduct <epic>)` and one `conduct <epic>` event. On a worktree copy without .git with the change removed, none; the PR quotes both.
- (2) A story in review that waits on the user's merge starts none, and `_step` starts none.
- (3) tests/diff_run.sh --base <base> HEAD differs only on the lines scripts/allow/stage-2/next-starts-gaps.md names.
- (4) docs/reference-lead.md and docs/running.md say when next starts a conductor.
- (5) go test ./..., the layer checks (internal/layers) and scripts/select-tests.sh --run pass.
