---
kind: code
status: blocked
epic: port-lead-queue-agents
port: true
depends_on: [prq-fixtures, foundation-exit, port-lead-queue-prs]
needs: prq-fixtures: the wait --lead fixture project, stubs and epoch masks in tests/diff_fixtures_lead_prs.sh; the epics this one waits on (foundation-exit, port-lead-queue-prs): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_lead_stuck.sh]
estimate_lines: 260
easy: false
---

# Differential fixtures for the stuck:, reported:, sign-blocked: and restack: lines

Needs prq-fixtures: the wait --lead fixture project, stubs and epoch masks. New tests/diff_fixtures_lead_stuck.sh, one fx_ per case, each one `swarm.sh wait --lead 0` poll. Cases: stuck: for findings pending past SWARM_STUCK_MINUTES with the builder idle, and for a conflict first seen that long ago; a findings tell older than the head; a review that passed on the head; the builder working; a background task (bg_running); a test run under its pane (herdr pane process-info and ps stubs); an UNKNOWN mergeable and a herdr list that failed keeping LEAD_SEEN's line; a claude stub that hangs past STUCK_READ_WAIT. reported: for an epic's and the backlog's conductor report with stories left, and none once the group has none. sign-blocked: for an incident with a dirty worktree on the incident's commit, one committed since, a git read that fails keeping LEAD_SEEN's name, two builders sorted. restack: for a lead line, and a pass that saw the child on a new head (the pushed line appended). Each fixture rewrites in place .swarm/lead/pr-heads' epoch columns before it ends.

**Done when:**
- (1) tests/diff_run.sh --base HEAD is clean over the new file, head against head, run twice. (2) On a worktree copy without .git with stuck_lines' minutes check off by one minute, the run names the findings fixture as different; the PR quotes it. (3) Each fixture's output holds the line it is named for; the PR lists them. (4) scripts/select-tests.sh --run passes.
