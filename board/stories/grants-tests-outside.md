---
kind: code
status: blocked
epic: port-board-readers
port: true
depends_on: [board-store, helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines]
needs: board-store and the helper epics (helpers-flow-reviews, helpers-reports, helpers-ci-gate, helpers-dropped-lines): this epic is planned ahead of them, so every story waits until they land
touches: [tests/pr_contents_test.sh:grants cases, tests/merge_note_test.sh:sourced merge fixture cases, tests/review_agent_test.sh:grants and policy calls]
estimate_lines: 200
easy: false
---

# The grants, merge-note and review-agent tests drive swarm.sh grants from outside instead of sourcing merge.sh

Tests-only, on the bash. Rewrite only the parts that a public command can reach. tests/pr_contents_test.sh's grants cases: drive `swarm.sh grants <PR URL>` against the gh stub for a board PR whose board file at the head 404s (read as absent) and one that 500s (grants stops). The sourced cases of tests/merge_note_test.sh (merge_fixture.sh) and the grants and policy calls in tests/review_agent_test.sh that run under `bash -c` with sourced scripts move to swarm.sh. Keep tests/pr_contents_test.sh's direct pr_contents checks (raw bytes, exit 1 vs 2, stderr, escaped path and arbitrary ref, :66-90) as they are: grants cannot show bytes or refs, so pr-contents-go records them as Go tests and contents-switch moves them onto `swarm.sh _reader contents`. One mutation proof per rewritten check, on the bash.

**Done when:**
- The rewritten parts source neither bin/lib/merge.sh nor bin/lib/board.sh. The direct pr_contents checks are unchanged. All three files pass on the bash. The PR body has one FAIL line per rewritten check from a worktree copy, including one with pr_contents's 404 branch made to return 2 (the board-PR grants case goes red).
