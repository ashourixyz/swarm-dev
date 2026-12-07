---
kind: code
status: blocked
epic: port-merge
port: true
depends_on: [readers-exit, port-merge-base, port-reconcile, port-release, port-wait-pr]
needs: none; the epics this one waits on (readers-exit, port-merge-base, port-reconcile, port-release, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [tests/merge_fixture.sh:events reader, tests/merge_test.sh:release arm checks, docs/port/tests.tsv:port-merge rows]
estimate_lines: 90
easy: true
---

# Tests-only: merge's tests read events.tsv themselves, and merge_test.sh stops grepping merge.sh

Needs no story. Planned ahead of its dependency epics (the user, 2026-12-04 and 2026-12-06): it waits on them and the epics before them. P2 step 1, on the bash. tests/merge_fixture.sh:336 sources bin/lib/agents.sh in a bash -c for EVENT_OUTCOME_AWK. That one line gives every test that sources the fixture its lib reach, the ten rows docs/port/tests.tsv gives port-merge among them (merge_admin, merge_base_accept, merge_base_update, merge_graphql_reads, merge_lock, merge_main_ci, merge_pull_forward, merge_release_queue, merge_test, review_head; tests.tsv:95-151). Rewrite events() with the fixture's own reader: the outcome is the fifth field cut before its ` ~~ ` key=value tail, as board-pr-tests-outside and wait-pr-tests-outside read it. tests/merge_test.sh:405-407 greps bin/lib/merge.sh for `waits on the user's merge (merge = human`, its text reach: replace that check with a public case, `swarm.sh merge --release` under merge = human with no HLD granting release, refused with that text, exit 1 and no pr merge. Update the ten rows as tests.tsv's header asks once the reach is gone (a row stays as the record). The row for tests/merge_test.sh (tests.tsv:118) keeps its go_check text. The refusal it names is release_check's (bin/lib/merge.sh:3745), which port-release's release-check-go ports with its Go test, so the PR names that test in the row's note and this epic writes no second copy. tests/merge_queue_test.sh's qrc case (:180-183,254) is left for merge-switch, which drops it once merge-queue-go's Go cases replace it. Change nothing else.

**Done when:**
- tests/port_tests_list_test.sh passes with the ten rows updated, its reach rule finding no lib reach through tests/merge_fixture.sh and no text reach in tests/merge_test.sh.
- Every test that sources tests/merge_fixture.sh passes on the bash (scripts/select-tests.sh --run lists them).
- The new --release case goes red on a worktree copy without .git with the release grant's refusal dropped, and an events check goes red there with the tail cut dropped from the new reader; the PR quotes the FAIL lines.
