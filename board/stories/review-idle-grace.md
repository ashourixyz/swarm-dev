---
kind: code
status: ready
epic: lead-loop
touches: [internal/stalls/reviewidle.go:ReviewIdleLines, internal/stalls/stalls.go:Board, internal/stalls/reviewidle_test.go:grace cases, cmd/swarm/review_idle.go:reviewIdleCmd, cmd/swarm/review_idle.go:reviewAgents, cmd/swarm/lead_queue.go:reviewIdle, cmd/swarm/lead_queue_test.go:review-idle grace case, scripts/allow/stage-3/review-idle-grace.md, commands/swarm.md:the review-idle: arm of the wait --lead handler, docs/reference-lead.md:§ The lead - the review-idle paragraph, docs/reference-lead.md:§ Commands - swarm.sh wait --lead's review-idle: item]
estimate_lines: 160
easy: false
---

# wait --lead's review-idle: line comes once the stop grace has passed, not stall_minutes

HLD goal 8, second case: a review agent that ends its turn with no review file and no note waits stall_minutes for review-idle: (internal/stalls/reviewidle.go:75), 105 on this board. A review agent never ends its turn on purpose with neither: it waits on its builder with a background swarm.sh wait --stall (bin/lib/build.sh:1963), which counts as Background. Give ReviewIdleLines its wait as a Board value (internal/stalls/stalls.go:110). The lead's form (cmd/swarm/lead_queue.go:342-353 runs _review-idle in-process) passes SWARM_STOP_GRACE's seconds, the 120 s stopped: waits. swarm.sh stalls keeps stall_minutes (internal/stalls/stalls.go:154), and so does the background-task window (cmd/swarm/review_idle.go:170). The line keeps its form; <N> is the wait in whole minutes, rounded up. Same class as lead-idle-builder (lead-wait-fixes, blocked): the plan's board PR adds this story to lead-idle-builder-go's depends_on so its re-read picks up the rule (epic Constraints). New behaviour, not fix: true.

**Done when:**
- internal/stalls test with a fake now: an idle candidate with no background task whose last own work is grace+1 s old gets the line under the lead's wait, and none at grace-1 s. Under the stalls wait the same agent gets none until stall_minutes.
- A cmd/swarm test shows the lead queue's review-idle read passes the stop grace, and SWARM_STOP_GRACE=300 moves it.
- A counting background task, a review file as new as the brief, or a stop note still gives no line: those cases stay green.
- On a worktree copy without .git, with the lead's form passing stall_minutes again, the grace+1 s case goes red; the PR quotes the FAIL line.
- tests/diff_run.sh --base <base> HEAD passes, with scripts/allow/stage-3/review-idle-grace.md naming each changed line if any fixture changed.
- docs/reference-lead.md and commands/swarm.md say the line comes after the stop grace under wait --lead and after stall_minutes under swarm.sh stalls.
- gofmt -l . prints nothing; go vet ./..., errcheck ./..., go test ./... (the layer checks included) and scripts/select-tests.sh --run pass.
