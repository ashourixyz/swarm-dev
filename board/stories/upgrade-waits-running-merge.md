---
kind: code
status: ready
fix: true
touches: [bin/lib/lifecycle.sh:upgrade_round, tests/upgrade_test.sh:running merge case]
estimate_lines: 90
---

# upgrade waits for an agent's running swarm.sh merge before it restarts the agent

Found in the v0.46.0 retro. On 2026-12-12 the 0.45.0 upgrade restarted two review agents while each had a `swarm.sh merge` running in the background of its pane. The restart's TERM stopped both merges mid-queue, and PRs 1933 and 1943 were left passed and unmerged until the lead ran the merges again.

upgrade_round (bin/lib/lifecycle.sh:5145-5196) restarts an agent whose state reads idle. A review agent whose turn has ended reads idle even while a merge it started in the background still runs, and the restart ends that merge.

Change: before upgrade_round restarts an agent, it checks for a running `swarm.sh merge` that the agent started (the merge's lock and its pid, as merge's own "another swarm.sh merge already waits on" check reads them). While one runs, the agent counts as held, like a busy one: it waits for a later round, and the 2-hour bound still holds. Once the merge exits, the next round restarts it.

This is a small fix to bash that port-upgrade picks up; the PR says so. Keep it small and in place.

**Done when:**
- (1) A test with an idle review agent and a running merge of its PR leaves the agent unrestarted that round and restarts it in the round after the merge exits.
- (2) An idle agent with no running merge is restarted in the first round, as today.
- (3) Break the check (ignore the running merge) and test (1) goes red; the PR quotes each FAIL line.
- (4) scripts/select-tests.sh --run and the diff-run job pass.
