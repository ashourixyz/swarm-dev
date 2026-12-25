---
kind: code
status: ready
depends_on: []
touches: ["internal/prqueue/mainred.go:mainredNoStory", "internal/prqueue/mainred_test.go:a write that never ran", "cmd/swarm/fix_main.go:the run's state record"]
estimate_lines: 120
easy: false
fix: true
loop: true
---

# wait --lead says a fix-main run is writing a story that no run writes, and the red main is left with no fix

On 2026-12-25, main went red at eac543a (CI test-shard 9: tests/guard_lose_forms_test.sh). From 16:25Z, `wait --lead` printed `main-red: eac543a ... exit: wait for fix-main-eac543a, which a fix-main run is writing and next then names first`. No run wrote it: no board/stories/fix-main-eac543a.md, no .swarm/lead/fix-main-eac543a.log, and `swarm.sh story fix-main-eac543a` at 16:26Z found no story. So `next` named no fix-main step, every merge into main was held, and the red stayed for over 15 minutes with nobody fixing it.

That exit is `mainredNoStory` (internal/prqueue/mainred.go:146), taken whenever LEAD_FIXES' state for the head is neither empty nor `skip`. Find which state it read, and why the run behind it (cmd/swarm/fix_main.go) never wrote the story or its log: it never started, it died, or it ran and skipped without saying so.

Fix it so that a state for a run that is not running, and that wrote no story within the run's bound, counts as failed. Then `mainredNoStory` gives its `read ... .log, as no run wrote ...` exit, or the next poll starts the run again. A run that is still running keeps today's exit.

**Done when:**
- go test ./internal/prqueue/: a head with a LEAD_FIXES state, no running fix-main run, no story and no log, older than the run's bound, gets the failed exit or a fresh start. A head whose run is still running keeps `which a fix-main run is writing`.
- A Go or shell test from the fix-main run's side: a run that ends before it writes the story leaves a state that the next poll reads as failed.
- On a worktree copy without .git, dropping the new check goes red, and the PR quotes the FAIL line.
- gofmt -l . prints nothing. go vet ./..., errcheck, go test ./... and scripts/select-tests.sh --run pass.
