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

Needs no story. Planned ahead of its dependency epics (the user, 2026-12-04 and 2026-12-06): it waits on them and the epics before them. P2 step 1, on the bash. tests/merge_fixture.sh:371-374 sources bin/lib/agents.sh in a bash -c for EVENT_OUTCOME_AWK (as EVENT_AWK), unless the test set FIXTURE_OWN_EVENTS to define its own events(). That one line gives every test that sources the fixture its lib reach, the fourteen rows docs/port/tests.tsv gives port-merge among them (dropped_hold_glue, merge_admin, merge_base_accept, merge_base_update, merge_graphql_reads, merge_lock, merge_main_ci, merge_pull_forward, merge_requeue, merge_release_queue, merge_test, merge_waiter, review_head, upgrade_merge_hold; tests.tsv:73-199). Rewrite events() with the fixture's own reader: the outcome is the fifth field cut before its ` ~~ ` key=value tail, as board-pr-tests-outside and wait-pr-tests-outside read it. tests/merge_test.sh:476-477 greps internal/release/check.go for `waits on the user's merge (merge = human`: replace that check with a public case, `swarm.sh merge --release` under merge = human with no HLD granting release, refused with that text, exit 1 and no pr merge. Update the fourteen rows as tests.tsv's header asks once the reach is gone (a row stays as the record). The row for tests/merge_test.sh (tests.tsv:141) keeps its go_check text. The refusal it names is Go on main (internal/release/check.go:346, reached through release_check, bin/lib/merge.sh:2506-2510), and cmd/swarm/reader_release_test.go checks it (readerReleaseNoGrant, :38), so the PR names that test in the row's note and this epic writes no second copy. tests/merge_queue_test.sh's qrc case (:175-178, its four calls at :219) and its gate-merge case (:231-269, which sources merge.sh to run queue_merge) are left for merge-switch, which drops them once merge-queue-go's Go cases replace them. Change nothing else.

Re-read (2026-12-21, reread-port-merge, main bbcd54de1): four more tests reach bin/lib only through the fixture and are port-merge's rows now: dropped_hold_glue_test.sh, merge_requeue_test.sh, merge_waiter_test.sh and upgrade_merge_hold_test.sh (each sources tests/merge_fixture.sh and no bin/lib file itself). The fixture gained FIXTURE_OWN_EVENTS, which the new reader keeps. merge_test.sh's grep now reads internal/release/check.go, which tests.tsv's text rule (a file under bin/ or hooks/) does not count, but the row still says lib,text and the check still reads the code, so the public case replaces it as planned.

**Done when:**
- tests/port_tests_list_test.sh passes with the fourteen rows updated, its reach rule finding no lib reach through tests/merge_fixture.sh and no text reach in tests/merge_test.sh.
- dropped_hold_glue_test.sh, merge_requeue_test.sh, merge_waiter_test.sh and upgrade_merge_hold_test.sh pass on the bash with the new reader, and a test that sets FIXTURE_OWN_EVENTS still reads its own events().
- Every test that sources tests/merge_fixture.sh passes on the bash (scripts/select-tests.sh --run lists them).
- The new --release case goes red on a worktree copy without .git with the release grant's refusal dropped, and an events check goes red there with the tail cut dropped from the new reader; the PR quotes the FAIL lines.
