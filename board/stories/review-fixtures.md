---
kind: code
status: blocked
epic: port-reconcile
port: true
depends_on: [review-gaps-outside, readers-exit, port-tell]
needs: review-gaps-outside: the review_handoff_gaps_test.sh row and lib harness as it leaves them.; the epics this one waits on (readers-exit, port-tell): this epic is planned ahead of them, so every story waits until they land
touches: [tests/diff_fixtures_review.sh, tests/review_handoff_gaps_test.sh:mark_review held case, docs/port/tests.tsv:tests/review_handoff_gaps_test.sh row, tests/speed_list.txt:review line, tests/speed_list.txt:review_head line]
estimate_lines: 260
easy: false
---

# Tests-only: differential fixtures for review and review --head, and review_handoff_gaps_test.sh's held review from outside

Needs review-gaps-outside: both change docs/port/tests.tsv's review_handoff_gaps_test.sh row, and it leaves the mark_review case on the lib harness for this epic. Tests only, on the bash. New tests/diff_fixtures_review.sh, each fixture running `swarm.sh review` on a fixture board with gh and herdr stubs, so the run compares output, exit, board state, events.tsv and the inbox: fx_review (a story under merge = human with its conductor's note, a story that costs money, an epic, a story held for open parents, one of whose costs money, a URL that is no PR); fx_review_head (--head at the reviewed head; a head that adds only clean merges of the base and is green; one carried; one red; a moved head refused; a short sha refused; a second open PR on story/<slug> refused; the same PR under a repo's former owner); fx_review_decline (a decline-only round). tests/review_handoff_gaps_test.sh:196 calls mark_review with review_state and money_walk stubbed: rewrite it to run `swarm.sh review s1 <url>` on a story whose open parent costs money, with the same expected line. tests/speed_list.txt gains review and review_head.

Re-read (2026-12-19, reread-port-reconcile, main 19ba193f): review --head now refuses on an open review-bot thread, and a held --head review writes .swarm/review-held/<slug>, which a pass removes (bin/lib/board.sh:1618-1633). fx_review_head gains a head with an open thread and one whose threads cannot be read, and fx_review a held --head review followed by a pass, comparing the record.

**Done when:**
- (1) Each fixture runs clean head against head under tests/diff_run.sh. (2) On a worktree copy without .git, a fixture's run differs from the unbroken tree with each of these broken: moved_twin's former-owner match, review_heads' other-open-PR refusal, the base-accepted line, and review_note's skip when SWARM_AGENT is the conductor; the PR quotes the diff lines. (3) No line of tests/review_handoff_gaps_test.sh calls mark_review through the lib harness; the case keeps its expected value; docs/port/tests.tsv's row no longer names mark_review. shellcheck and make check pass; scripts/select-tests.sh --run passes.
- The fixtures' runs differ on a worktree copy without .git with the thread refusal dropped, and with the held record left unwritten; the PR quotes the diff lines.
