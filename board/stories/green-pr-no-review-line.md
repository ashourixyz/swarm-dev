---
kind: code
status: ready
fix: true
touches: [internal/noagent/lines.go:no-review rule, internal/noagent/lines_test.go:idle conductor green PR cases, cmd/swarm/next.go:queued lines on a cut read, docs/reference-lead.md:no-review and queued lines]
estimate_lines: 220
easy: false
---

# A green story PR with no review on its head is named while its conductor is idle

Fixes https://github.com/ashourixyz/swarm-dev/issues/2072.
On 0.47.2 a non-draft story PR sat green from 20:56 with no review agent, and four more had new heads by about 21:50 with none either. Their conductors were idle between turns on their own waits. `swarm.sh next`, `stalls` and `wait --lead` named none of them, so the lead found them only when the user asked.
Two lines exist for this and neither fired: `next`'s `queued:` line (cmd/swarm/next.go), sent to a running conductor once a PR is green and mergeable for `queue_minutes` with no review on its head, and `wait --lead`'s `no-review:` line (internal/noagent/lines.go).
First find, with a case for each, why they stayed quiet. Likely causes to test:
- `next`'s open-PR read was cut at 30 s, so it printed only a `not checked: ... (gh pr list cut at 30 s)` line and no `queued:` line. This happened on this board today under load.
- `queued:` is aimed only at a working conductor, so an idle one gets no line.
- A head that moved since the last review leaves `no-review:` waiting on a review round it thinks is under way.
- A `no-review:` already shown once is not shown again.

Then fix each cause found, so that a non-draft story PR whose current head has no review and no running review agent for `queue_minutes` gets a line naming it, its head and its exit: start its review agent (`swarm.sh review-agent <slug> <PR URL>`), or tell its conductor.
A cut read must not hide such a PR for good: the next run's `next` takes the PRs from its 90-second cache or reads again, and says the line is late, never drops it.
New logic lands in Go. A small bash change stays in place and names the port story that picks it up.

**Done when:**
- Go cases in internal/noagent/lines_test.go: a green non-draft story PR with no review on its head and an idle conductor, for `queue_minutes`, gives a `no-review:` line with the exit; one whose review agent is running gives none; one whose head moved after a passed review gives the line for the new head.
- A case where `next`'s open-PR read is cut: a later `next` run names the PR, from the cache or a fresh read.
- The PR names each cause it found, with the case that shows it, and says which of the four likely causes did not hold.
- Each new case goes red on a worktree copy without .git with its fix removed; the PR quotes the FAIL lines and `swarm.sh fail-lines` passes on the body.
- docs/reference-lead.md states when each line comes; `gofmt -l .` (prints nothing), `go vet ./...`, `errcheck ./...`, `go test ./...` and `scripts/select-tests.sh --run` pass.
