---
kind: code
status: blocked
epic: port-lead-queue-prs
port: true
depends_on: [next-story-reads-go, next-ready-go, foundation-exit, port-next]
needs: next-story-reads-go: boardstate.IsEscalated. next-ready-go: next.OneOffStarted and next.BuildableStory.; the epics this one waits on (foundation-exit, port-next): this epic is planned ahead of them, so every story waits until they land
touches: [internal/prqueue/mainred.go, internal/prqueue/mainred_test.go, internal/prqueue/testdata/mainred/]
estimate_lines: 170
easy: false
---

# Go that nothing runs yet: the main-red: lines

Needs next-story-reads-go (boardstate.IsEscalated) and next-ready-go (next.OneOffStarted, next.BuildableStory). mainred.go, rule for rule from bin/lib/lifecycle.sh:4055-4093: each logged red main, then each LEAD_BASES red row no red names; the exit from fix-main-<short sha>'s file, held_for, escalation, build begun or review, buildable with main_red's pick, else not one next builds; with no story, LEAD_FIXES' state (failed, running, skip or none). red_mains' rows and main_red's pick are data bash passes in, read before the entry starts as today. ci_data is a func (prq-arms' ci-data kind fills it). Go testdata records the bash's outputs.

**Done when:**
- (1) Go tests: each of the eight exits, a pick on another base, a logged red that hides its LEAD_BASES row, an empty LEAD_BASES. (2) Each goes red on a worktree copy without .git with its rule broken; the PR quotes the FAIL lines. (3) gofmt -l . prints nothing; go vet ./... and go test ./... pass, the layer checks included; scripts/select-tests.sh --run passes.
