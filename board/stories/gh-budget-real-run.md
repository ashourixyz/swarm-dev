---
kind: lead
status: blocked
epic: gh-budget
depends_on: [outcomes-pr-cache-widen]
needs: outcomes-pr-cache-widen: the widened cache
---

# Count a flow-then-outcomes pair's gh reads on the real repo

The epic's lead step, after outcomes-pr-cache-widen merges. Run main's code from an up-to-date main checkout: the installed plugin is v0.47.3 and lacks the change until a release carries it. Survey question d, the share: the pair makes at most 252 `pr list` rows, a third of the 756 of 2026-12-13, so a cut of two thirds or more. The rows are counted in .swarm/gh-calls.tsv, callers `swarm.sh flow` and `swarm.sh outcomes`, within each run's window. The baseline: 470 from flow, 286 from outcomes, and 381 of the 756 failed on the spent budget. With the cache warm, 103 of 1,011 builder stories were still read every run: 91 off the board with no PR found, 9 with no story text, and 3 on the board. The new rule leaves only on-board stories that are not blocked, plus the merged-PR searches. Steps: (1) `gh api rate_limit`, and go on only with both budgets at half or more. If report-budget-refusal has merged, flow and outcomes refuse below that anyway. A refused run made only the rate_limit read, so the run after the reset is still the one measured run. (2) `swarm.sh flow --since <today>`, once. flow's per-story reads cover every build whatever --since says (flow.go:44). (3) `swarm.sh outcomes`, once, with the window the user picks below. (4) Count the rows, split by exit 0 and non-zero, per run. (5) Put the counts, the window and the rate_limit reading on the outcomes-pr-cache-widen PR as a comment, and in the board PR that removes this story. **You:** the 756 came from outcomes run with no --since (the telemetry note: 906 builds), while AGENTS.md:392-398 asks for --since <today>. Either allow one outcomes run with no --since for this measurement (recommended: the same window as the baseline), or keep --since <today> and accept a narrower comparison.

**Done when:**
- (1) Both runs exited 0 and printed their reports, over the window the user picked.
- (2) Their `pr list` rows total 252 or fewer.
- (3) The board PR that removes this story quotes the rate_limit reading taken before the run, and each run's `pr list` rows, split by exit code.
- (4) No flow, outcomes, retro or dataset run against the real repo is left running afterwards. If (1) or (2) fails, the story stays open. The lead puts the counts to the user, who either changes the epic's target or has the cause filed as a story.
