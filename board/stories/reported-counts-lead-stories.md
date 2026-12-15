---
kind: code
status: ready
fix: true
touches: [internal/next/holds.go:workLeft, internal/next/holds.go:leadHeld, internal/next/holds_test.go]
estimate_lines: 100
---

# Leave stories held only by lead work out of the reported line's count

On 2026-12-15 `wait --lead` printed `reported: <epic> (1 stories still an agent's), exit: swarm.sh conduct <epic>` for three epics: gh-budget, lead-loop and reliability. Each conductor had just reported that no agent work was left. What remained was a `kind: lead` story (gh-budget-real-run, review-wait-measure), or a code story blocked only on one. The line comes from internal/leadagents/reported.go:72 with the count from AgentWorkCount, which is `workLeft` in internal/next/holds.go:425. A blocked story counts there unless `leadHeld` (:386) holds. One such case is release-gate-wait, which waits on the gh-budget epic, whose one story left is a lead story. leadHeld follows story-level depends_on into stories, so its walk likely misses a dependency that is an epic with only lead work left. Or the status it reads is the story file's, where the swarm keeps live status in .swarm/board-state. Find which, from the three cases, and fix it there. The lead skipped the restart each time, but the line told it to start a conductor that would only report again.

**Done when:**
- A holds_test.go case for each of the three shapes reproduces the count of 1 before the fix and 0 after: a lead story alone; a code story blocked on a lead story; a code story blocked on an epic whose only open story is a lead story.
- A code story blocked on another code story still counts.
