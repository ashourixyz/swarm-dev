---
kind: lead
status: blocked
epic: reliability
depends_on: [review-wait-section]
needs: review-wait-section: the review_wait flow section on main.
---

# Measure review wait once on the real repo, record it on a board PR, and take the largest cause to the user

The epic's last two Your part steps, as one story that waits on review-wait-section alone (epic Constraints). Lead: once review-wait-section has merged, run main's code from an up-to-date main checkout, since the installed plugin lacks the section until a release carries it. Run `gh api rate_limit` and go on only with both budgets at half or more. Say in the record whether outcomes-pr-cache-widen (gh-budget) has merged: without it one flow run read about 1,640 gh calls (HLD:97). Run `swarm.sh flow --since 2026-11-13` once, never in a loop (AGENTS.md:396-402), so the window holds the HLD's 30 days. Record the run in the board PR that removes this story, so it lasts. Its PR count will differ from the HLD's 627: time_in_state counts each PR once by its first build, which the telemetry read put at 433, so give the reason beside the number. Then bring the user the result. **You:** read the review_wait section's result, and agree the fix's epic through /epic or decline it. The HLD's `epics` grant does not cover it (HLD:470). Splitting internal/iface/iface.go is in scope only if the measure names conflicts (epic out of scope).

**Done when:**
- The board PR that removes this story quotes the rate_limit reading taken before the run, whether outcomes-pr-cache-widen had merged, the run's review_wait section output, the window's start and end, the PR count beside the HLD's 627 with the reason for the gap, and the largest part with its share.
- The lead's message to the user links that board PR and names the /epic step.
