---
kind: code
status: blocked
epic: port-lead-queue-agents
port: true
depends_on: [builder-push-nudge, foundation-exit, port-lead-queue-prs]
needs: builder-push-nudge: the unpushed: line and its rule in lead_queue; the epics this one waits on (foundation-exit, port-lead-queue-prs): this epic is planned ahead of them, so every story waits until they land
touches: [internal/leadagents/unpushed.go, internal/leadagents/unpushed_test.go, internal/leadagents/testdata/unpushed/]
estimate_lines: 160
easy: false
---

# Go that nothing runs yet: the unpushed: line

Needs builder-push-nudge: the unpushed: line and its rule as it merges into lead_queue. lead_queue is not ported when that story builds, so its line lands in bash (AGENTS.md: a fix to bash not yet ported stays small and names its port story, this one). unpushed.go in internal/leadagents, rule for rule from that bash: a builder whose last codex round is clean and whose branch has unpushed commits or changes for more than queue_minutes gets the unpushed: line, worded as builder-push-nudge prints it. The codex verdict and its time, the git reads under their bounds and queue_minutes come in as funcs and values. These files build without doc.go. Unexported names start with unpushed. Go testdata records the bash's outputs. lqa-queue-switch puts it in the queue's order.

**Done when:**
- (1) The Go test passes, each want as the bash printed it, on: a clean round with unpushed commits past queue_minutes; one with only uncommitted changes; one a minute short; one pushed; a round with findings; a git read that fails, as the bash treats it. (2) On a worktree copy without .git it goes red when the minutes check is off by one and when pushed work is still flagged; the PR quotes the FAIL lines. (3) go test ./internal/layers/ and go test ./... pass.
