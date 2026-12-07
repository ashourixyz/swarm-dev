---
kind: code
status: blocked
epic: port-lead-queue-agents
port: true
depends_on: [foundation-exit, port-lead-queue-prs]
needs: the epics this one waits on (foundation-exit, port-lead-queue-prs): this epic is planned ahead of them, so every story waits until they land
touches: [internal/noagent/doc.go, internal/noagent/events.go, internal/noagent/events_test.go, internal/noagent/testdata/events/, scripts/test-map.tsv:internal/noagent row]
estimate_lines: 280
easy: false
---

# Go that nothing runs yet: the no-agent, no-review and restart-try folds over events.tsv

Needs nothing from a story: internal/eventsoutcome is on main. New rules package internal/noagent (this story writes its doc.go). events.go, rule for rule from bin/lib/lifecycle.sh: no_agent_events (:4800-4837: NO_AGENT_STARTS, the upgrade scope, builder and review names, the reopen left out, the build flag and the explaining event), no_review_events (:4868-4912: the ok and failed starts, the PR a failed line names, review-agent:next, a round under way, the brief written, the refusals that change nothing) and review_restart_try (:4937-4965: restart N and unclear N, the highest try). STARTS_PER_REVIEW is a value the caller passes: bin/lib/build.sh:886 stays its one copy until story-frame-fields puts it in the frame. Each reads events.tsv once through iface.Store and eventsoutcome's outcome rule, and a missing log is no rows. Unexported names start with events. Go testdata records the bash's outputs over each case.

**Done when:**
- (1) The Go test passes, each want as the bash printed it, on: a closed builder; a reopen left out; an upgrade naming -, backlog and an epic; a failed start; a no-agent line; a tell and a hold clearing the event; a review start before a reopen; a failed start naming its PR then a findings tell; a mktemp failure after the brief; a refusal that leaves an earlier start; a try begun with no outcome; a restart line; a try that ran nothing then interrupted; a reopen after a try; a tailed outcome. (2) On a worktree copy without .git it goes red when an upgrade clears a reopen, when a restart line does not raise the try, and when the tail is not cut; the PR quotes the FAIL lines. (3) go test ./internal/layers/ and go test ./... pass.
