---
kind: code
status: blocked
epic: port-story
port: true
depends_on: [readers-exit, port-agent-starts]
needs: the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [tests/epic_goal_test.sh:GOAL_SEND_MAX check, tests/fail_lines_test.sh:mutation rule check, tests/next_agents_test.sh:reply sentence check, docs/port/tests.tsv:tests/epic_goal_test.sh row, docs/port/tests.tsv:tests/fail_lines_test.sh row, docs/port/tests.tsv:tests/next_agents_test.sh row, docs/port/tests.tsv:tests/next_test.sh row]
estimate_lines: 200
easy: false
---

# The /goal cap, mutation-rule and reply-sentence checks drive swarm.sh from outside

No deps in this epic. Tests only, on the bash (P2 step 1). The checks docs/port/tests.tsv gives port-story read bash text: tests/epic_goal_test.sh:66 reads GOAL_SEND_MAX with sed from bin/, tests/fail_lines_test.sh:352-353 evals mutation_rule out of bin/lib, and tests/next_agents_test.sh:327-331 pulls reply_sentence out with awk (#1374 moved it there from next_test.sh). Each reads the same text from outside: the brief `swarm.sh _brief <slug>` prints, and the goal file `swarm.sh story` writes (.swarm/briefs/<slug>.goal.md). The cap becomes literal lengths: a story whose /goal message is exactly 700 characters starts, and one at 701 is refused with nothing made. Update the three tests.tsv rows as resume-report-outside did. next_test.sh and next_release_test.sh keep their rows' port-story owner but read only commands/*.md and .claude-plugin/plugin.json, not bin/: correct next_test.sh's go_check to say its reply check moved to next_agents_test.sh in #1374.

**Done when:**
- (1) epic_goal_test.sh, fail_lines_test.sh and next_agents_test.sh pass on the bash, and none reads a file under bin/ (the PR quotes each file's former reads and its new ones). (2) On a worktree copy without .git, each rewritten check goes red: GOAL_SEND_MAX set to 701 (epic_goal), the paste-each-FAIL-line sentence dropped from mutation_rule (fail_lines), one word of reply_sentence changed (next_agents). The PR quotes the FAIL lines. (3) tests/port_tests_list_test.sh and scripts/select-tests.sh --run pass.
