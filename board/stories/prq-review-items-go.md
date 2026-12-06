---
kind: code
status: blocked
epic: port-lead-queue-prs
port: true
depends_on: [prq-heads-green-go, next-waiting-go, foundation-exit, port-next]
needs: prq-heads-green-go: HeadsGreen, HeldHeads and the cache files. next-waiting-go: next.WaitingOnUser's text.; the epics this one waits on (foundation-exit, port-next): this epic is planned ahead of them, so every story waits until they land
touches: [internal/prqueue/review.go, internal/prqueue/review_test.go, internal/prqueue/testdata/review/]
estimate_lines: 290
easy: false
---

# Go that nothing runs yet: the review items, the heads pass and the queue's merge: lines

Needs prq-heads-green-go (HeadsGreen, HeldHeads and the LEAD_GREEN cache) and next-waiting-go (next.WaitingOnUser's text). review.go, rule for rule from bin/lib/lifecycle.sh:3118-3228 and lead_queue's review loop (:3910-3928): ReviewItems (waiting_on_user's text, a func, to kept: and `<tag> merge:` items under merge and the hold tags), MergeShown (the held: why and exits, dropped_lines_what a func), Unreported, HeadWakes, Heads (lead_heads: held heads first, then the holds read through a func, after LEAD_HELD is written, a held PR reported once, the fresh re-read of a cached head before a wake, LEAD_HEADS.new, then LEAD_GREEN merged as the awk does) and ReviewLines (the queue's loop over the holds bash passes in: each item's verdict from LEAD_HEADS, the kept verdicts written back, a held PR an earlier line reported left out). Go testdata records the bash's outputs.

**Done when:**
- (1) Go tests: each tag, merge = agent dropping a plain item, a held PR under a story and its epic, a cached head gone red on the fresh read and dropped from the cache, unread waking only with the line in LEAD_SEEN, a verdict dropped when its item left review, the holds read after LEAD_HELD is written. (2) Each goes red on a worktree copy without .git with its rule broken; the PR quotes the FAIL lines. (3) gofmt -l . prints nothing; go vet ./... and go test ./... pass, the layer checks included; scripts/select-tests.sh --run passes.
