---
kind: code
status: blocked
epic: port-lead-queue-agents
port: true
depends_on: [prq-fixtures, builder-push-nudge, foundation-exit, port-lead-queue-prs]
needs: prq-fixtures: the wait --lead fixture project, stubs and epoch masks in tests/diff_fixtures_lead_prs.sh; builder-push-nudge: the unpushed: line; the epics this one waits on (foundation-exit, port-lead-queue-prs): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_lead_queue.sh]
estimate_lines: 240
easy: false
---

# Differential fixtures for the queue's own lines, each producer's failure rule, the bash inputs the queue takes, and the unsent brief: lines

Needs prq-fixtures: the wait --lead fixture project, stubs and epoch masks in tests/diff_fixtures_lead_prs.sh; builder-push-nudge: the unpushed: line, which one case covers. New tests/diff_fixtures_lead_queue.sh, one fx_ per case, each one `swarm.sh wait --lead 0` poll printing its lines, exit status and stderr. Cases: held: and escalated: lines; a ps that fails, so no_agent_lines cannot check (2), beside a held: line that still prints, with exit 0; an idle check that fails, which warns on stderr and keeps the idle: lines the poll before saw; two red bases where main_red picks the other one (`build fix-main-<sha>, which next names after fix-main-<pick>`); a plan agent's mark older than the default PLAN_START_GRACE but inside the grace a raised SWARM_PROMPT_TIMEOUT_MS gives, and one past it; the unpushed: line for a builder with a clean codex round and unpushed work past queue_minutes, and none once it pushed; the four unsent brief: roles (a builder whose story is ready, not ready and gone; a review agent with its story's PRs; an epic's conductor; the backlog's, closed by its agent name). Each fixture rewrites in place the epoch columns of the lead's files before it ends, as prq-fixtures' do.

**Done when:**
- (1) tests/diff_run.sh --base HEAD is clean over the new file, head against head, run twice. (2) On a worktree copy without .git, each of these makes the run name a fixture as different, and the PR quotes all three: main_red_lines ignoring main_red's pick (the two-bases fixture); PLAN_START_GRACE without its prompt term (the raised-grace fixture); lead_queue's `no_agent_lines record || true` changed to `|| return` (the failed-ps fixture). (3) Each fixture's output holds the line it is named for; the PR lists them. (4) scripts/select-tests.sh --run passes.
