---
kind: lead
status: blocked
epic: reliability
depends_on: [review-wait-section]
needs: review-wait-section: the review_wait flow section on main.
---

# Measure review wait once on the real repo, record it on a board PR, and take the largest cause to the user

The epic's last two Your part steps, as one story that waits on review-wait-section alone (epic Constraints). Lead: once review-wait-section has merged, run main's code from an up-to-date main checkout, since the installed plugin lacks the section until a release carries it. Run `gh api rate_limit` and go on only with both budgets at half or more. Say in the record whether outcomes-pr-cache-widen (gh-budget) has merged: without it one flow run read about 1,640 gh calls (HLD:97). Run `swarm.sh flow --since 2026-11-13` once, never in a loop (AGENTS.md:396-402), so the window holds the HLD's 30 days. Record the run in the board PR that removes this story, so it lasts. Its PR count will differ from the HLD's 627: time_in_state counts each PR once by its first build, which the telemetry read put at 433, so give the reason beside the number. Then bring the user the result. **You:** read the review_wait section's result, and agree the fix's epic through /epic or decline it. The HLD's `epics` grant does not cover it (HLD:470). Splitting internal/iface/iface.go is in scope only if the measure names conflicts (epic out of scope).

**Measured (2026-12-15):** one `swarm.sh flow --since 2026-11-13`, run once from main's own `bin/swarm.sh` at ddd2777f (main checkout, the installed v0.47.3 lacks the section), 08:43:02Z to 08:46:40Z, exit 0. Rate limit read just before: GraphQL 4724/5000 (reset 08:52:23Z), core 4893/5000 (reset 09:20:08Z). outcomes-pr-cache-widen (gh-budget, #2062) had merged.

The review_wait section, as printed:

```
epic	prs	review_wait_min	stacked	merges	stopped	rounds	quiet	not_logged	merge_ins_unread	other
gh-budget	1	105	none logged	103/98%	none logged	2/2%	none	none	none	none
hold-reasons	3	164	28/17%	29/18%	none logged	43/26%	6/4%	none	none	58/35%
lead-loop	3	354	none logged	none logged	none logged	113/32%	14/4%	none	none	227/64%
reliability	6	155	none logged	45/29%	none logged	38/25%	40/26%	none	none	32/21%
stages-and-releases	11	222	11/5%	13/6%	none logged	33/15%	44/20%	none	none	121/55%
all	36	1521	39/3%	388/26%	none logged	244/16%	408/27%	none	none	442/29%
largest part: merges, 388 of 1521 minutes of review wait (26%)
```

The window is not the HLD's 30 days. The lead moved machines on 2026-12-15, and this machine's `.swarm/events.tsv` starts at 2026-12-14T23:59:55Z, so the run read about 9 hours of events: 36 PRs, against the HLD's 627 and the telemetry read's 433 (time_in_state counts each PR once by its first build, which is why 433 and not 627). The old machine's events.tsv holds the 30 days. `quiet` (408) and `other` (442, mostly the wait for a review agent to start) are larger than `merges`, but the section names only causes, so merges (GitHub merging main into a PR and its CI rerunning) is the largest named cause. Read the result as a 9-hour sample until a run on the old machine's log, or a `swarm.sh handover` of it, gives the 30 days.

**Done when:**
- The board PR that removes this story quotes the rate_limit reading taken before the run, whether outcomes-pr-cache-widen had merged, the run's review_wait section output, the window's start and end, the PR count beside the HLD's 627 with the reason for the gap, and the largest part with its share.
- The lead's message to the user links that board PR and names the /epic step.
