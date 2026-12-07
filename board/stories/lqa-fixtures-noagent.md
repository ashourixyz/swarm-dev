---
kind: code
status: blocked
epic: port-lead-queue-agents
port: true
depends_on: [prq-fixtures, foundation-exit, port-lead-queue-prs]
needs: prq-fixtures: the wait --lead fixture project, stubs and epoch masks in tests/diff_fixtures_lead_prs.sh; the epics this one waits on (foundation-exit, port-lead-queue-prs): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_lead_noagent.sh, tests/speed_list.txt:lead_noagent_poll line]
estimate_lines: 290
easy: false
---

# Differential fixtures for the no-agent:, no-review: and step-up failed: lines

Needs prq-fixtures: the wait --lead fixture project, its gh, herdr and ps stubs and its masks of epoch columns, reused from tests/diff_fixtures_lead_prs.sh. P2 step 5 needs fixtures that run these lines on both trees. New tests/diff_fixtures_lead_noagent.sh, one fx_ per case, each one `swarm.sh wait --lead 0` poll (or `status`, or `next`) printing its lines, exit status and stderr. Cases: a ready story whose builder closed (no-agent: with the restart exit, and the hold-only exit with no worktree); one with no event (the poll writes the `no-agent <slug>` events.tsv line, the next prints it); a review story under merge = agent with one passing PR (merge --head exit) and with two PRs; that PR held for the user by another story's costs: money, and listed by a story file that cannot be read (pr_held fails closed, bin/lib/board.sh:2006: no no-agent: line either way); merge = human with a merge grant before and after the handover close; a tell pending in ps; a .step-up marker whose step-up runs, has ended, and says closed; an upgrade running; no-review: for a start that failed naming a PR, a review agent that went, a start cut short with tries left (started N of 3, with a review-agent stub), a try cut off mid-start; herdr's list failing and ps failing; status's no-agent rows (no_agent_from); next naming a no-agent step. fx_lead_noagent_poll (one no-agent: and one no-review: line) is the speed case.

**Done when:**
- (1) tests/diff_run.sh --base HEAD is clean over the new file, head against head, run twice. (2) On a worktree copy without .git with no_agent_exit's restart exit text changed, the run names the restart-exit fixture as different; on another, with no_agent_theirs skipping pr_held, it names the held-PR fixtures. The PR quotes both. (3) Each fixture's output holds the line it is named for, and the held-PR fixtures hold none; the PR lists them. (4) scripts/select-tests.sh --run passes.
