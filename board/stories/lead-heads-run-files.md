---
kind: code
status: ready
epic: lead-loop
fix: true
touches: [internal/prqueue/heads.go:HeadsDeps, internal/prqueue/heads.go:HeadsGreen, internal/prqueue/heads.go:HeldHeads, internal/prqueue/heads.go:headsNewSuffix and headsTmpSuffix, internal/prqueue/review.go:Heads, internal/prqueue/review.go:reviewGreenFold, internal/prqueue/review.go:reviewReplace, internal/prqueue/review.go:ReviewLines verdicts rewrite, internal/prqueue/threads.go:PRThreadsDeps, internal/prqueue/threads.go:PRThreads, internal/prqueue/heads_test.go:overlapping runs cases, internal/prqueue/review_test.go:overlapping runs cases, internal/prqueue/threads_test.go:overlapping PRThreads cases, cmd/swarm/lead_heads.go:the pass's store, cmd/swarm/lead_heads.go:leadHeadsPRThreads, cmd/swarm/lead_heads_test.go:green.new case]
estimate_lines: 230
easy: false
---

# Each heads pass, queue read and threads read writes through temp files of its own, so overlapping wait --lead runs both exit 0

HLD:64-65. A heads pass uses fixed names beside the lead's files: green.new, emptied at the start (internal/prqueue/review.go:325), appended by HeadsGreen (heads.go:191), folded and removed at the end (review.go:414); verdicts .new (:376) and .tmp (:489, in ReviewLines); threads .tmp (review.go:379); green .tmp (:411); held .tmp (heads.go:216). PRThreads (internal/prqueue/threads.go:175-182), run by the _lead-pr-threads entry (cmd/swarm/lead_heads.go:349-369), writes and renames its own fixed pr-threads.tmp, so two runs race there too. A wait --lead that a newer one stops can leave its pass running (bin/lib/lifecycle.sh:4535-4546), and the run that ends second fails at the Remove or the Rename. Give each run names of its own: every write-and-rename goes through a temp file the store makes beside the target (iface.StampStore.CreateTemp, internal/iface/stamp.go), PRThreadsDeps included, and the pass's accumulator is one too, removed by the run that made it. _heads-green alone keeps appending to green.new, which tests/diff_fixtures_lead_heads.sh:71 reads; the pass stops folding that file. The PR says what a KILL mid-write leaves. No change to internal/iface/iface.go. lead-queue-failed-read (lead-wait-fixes, blocked) also edits review.go's ReviewLines: the plan's board PR adds a re-read line to it.

**Done when:**
- internal/prqueue test: two Heads runs on one fake store, interleaved so the second starts after the first emptied its accumulator and ends first, both return nil. The green, verdicts and threads files are byte-equal to what one run alone writes.
- Two overlapping ReviewLines rewrites, and two HeldHeads, each return nil with the file a single run gives.
- Two overlapping PRThreads calls on one fake store, the second writing while the first's temp file is still there, both return nil, and pr-threads holds one run's complete output.
- A run that succeeds leaves no temp file of its own: the folder holds what it held before, plus the targets.
- On a worktree copy without .git, with the fixed green.new restored in Heads, the Heads overlap test goes red with the Remove error; with the fixed pr-threads.tmp restored in PRThreads, the PRThreads overlap test goes red. The PR quotes both FAIL lines.
- tests/diff_run.sh --base <base> HEAD passes with no new difference, or the story's allow entry names each.
- gofmt -l . prints nothing; go vet ./..., errcheck ./..., go test ./... (the layer checks included) and scripts/select-tests.sh --run pass.
