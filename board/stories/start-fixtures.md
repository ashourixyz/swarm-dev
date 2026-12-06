---
kind: code
status: blocked
epic: port-agent-starts
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_start.sh, tests/diff_run.sh:masks]
estimate_lines: 290
easy: false
---

# Differential fixtures for swarm.sh agent, with the session id and readiness marker masked

No deps in this epic. Tests-only. No fixture starts an agent through swarm.sh agent today (tests/diff_fixtures_*.sh). A start mints a UUID (bin/lib/agents.sh:696) and types a marker with the caller's pid (`swarm: agent environment ready <pid>.<try>`, :547), and tests/diff_run.sh masks neither (:125-135; login-site-binary adds none), so two runs of the same bash differ. Add two masks to tests/diff_run.sh, each of a fixed shape: a UUID becomes <uuid-N>, numbered by first sight in the run, so the same id keeps one token across argv, file names and file contents and two ids stay apart; and the marker's <pid>.<try> becomes <pid>.<try> with the try kept. Say so in diff_run.sh's mask comment. New tests/diff_fixtures_start.sh with an FX_HERDR stub that answers --version, workspace list/create, tab create/rename/close, pane list/split/rename/run/wait-output/close/report-agent, agent start/prompt/get/list/rename, and logs each call, plus a claude stub (--version, agents --json); other fixture files may call these stub functions. login-site-binary's review-agent start fixture (tests/diff_fixtures_login.sh) is the shape to follow; copy nothing from it. Public fixtures, the same command on both trees: `swarm.sh agent` for a claude builder with a story env:, a codex agent, a scope-<epic> codex planner (started/ mark, brief file, workspace-write sandbox), a fifth pane (tab -2), a lead start that makes the lead-agents workspace, a pane whose shell never prints the marker once (start-retry event) and twice (die), herdr's `pane run` refused once and twice, agent_not_ready then a start, herdr refusing the start twice, an idle holder retired and a busy holder refused, a fable model's settle reads, a resume command herdr would refuse, and the stdout line `<name> <pane> <kind>:<model>:<effort>`. Each fixture's stdout, stderr, exit, files written and stub calls are compared, nothing dropped.

**Done when:**
- (1) tests/diff_run.sh --base origin/main HEAD is clean on every fixture in tests/diff_fixtures_start.sh, and a head-against-head run of them is clean too. (2) On a worktree copy without .git: a head tree with start_agent's fresh-pane retry removed makes fx_agent_env_retry differ; one with next_pane's 2x2 split order changed makes fx_agent_fifth_pane differ; one where the resume command's --resume names another id than --session-id makes the claude fixture differ; one with clean_env's markers both `.1` makes the env-retry fixture differ. The PR quotes each diff.
