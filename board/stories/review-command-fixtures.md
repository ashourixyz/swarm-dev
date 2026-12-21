---
kind: code
status: blocked
epic: port-review-agent
port: true
depends_on: [start-fixtures, start-caller-fixtures, readers-exit, port-story]
needs: start-fixtures: the herdr and claude stubs and diff_run's masks. start-caller-fixtures: its review-agent fixture's setup.; the epics this one waits on (readers-exit, port-story): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_review_agent.sh]
estimate_lines: 300
easy: false
---

# Differential fixtures for review-agent --next, --recheck, a start that fails and a pane with no herdr

Needs start-fixtures' stubs and diff_run's masks, and start-caller-fixtures' review-agent setup; the plain start and OUTER_START_RETRY are covered there, not here. Tests only, on the bash. New tests/diff_fixtures_review_agent.sh runs the same command on both trees, with a gh stub for headRefOid and the PR's base and changed-file count, and the herdr stub listing review-<slug> in HERDR_PANE_ID's pane. Fixtures, by name: fx_review_next_round2 (round 2 after a findings tell), fx_review_next_followed (a followed moved head; the round stays), fx_review_next_refusals (round 1, another pane, a round already started), fx_review_recheck_pass (the findings file and .head it writes), fx_review_recheck_refusals (a point no finding names, a hunk that adds lines), fx_review_recheck_red (the ci_gate head stub of tests/diff_fixtures_ci_gate.sh's fx_ci_gate_recheck), fx_review_start_retry (herdr failing with pane_not_found twice, then starting: the review-agent:try lines), fx_review_start_unclear (an unclear start with the agent busy), fx_review_start_dies (a start that dies with the findings file put back) and fx_review_agent_no_herdr (HERDR_ENV unset for the plain start, --next and --recheck: require_herdr's die, exit 1, nothing started). Each compares stdout, stderr, exit, the files under .swarm/reviews and .swarm/briefs, events.tsv lines and stub calls.

Re-read (2026-12-21, reread-port-review-agent, main a77cdb52): the fixtures this one leans on are on main: fx_start_review_agent (tests/diff_fixtures_start_callers.sh:87) and fx_ci_gate_recheck (tests/diff_fixtures_ci_gate.sh:100). Each fixture's worktree has an origin that names the PR's repo. Before it reads the head, review_at_head now runs `_unreviewed record`, which refuses a PR in another repo than the worktree's origin (bin/lib/build.sh:441-445; #1704). The fast-forward of a clean worktree behind a head that adds only merges (issues 2037, 2205; :404-431) is held by tests/review_agent_test.sh's cases, which review-agent-go keeps unchanged, so no fixture here is added for it.

**Done when:**
- (1) tests/diff_run.sh --base origin/main HEAD and head against head are clean on every new fixture. (2) On a worktree copy without .git, a head tree with recheck_hunks' adds-more-lines rule dropped, review_next's started-already refusal dropped, review_start_failed's put-back dropped and the review-agent arm's require_herdr dropped makes the matching fixture differ; the PR quotes the diffs. (3) scripts/select-tests.sh --run passes.
