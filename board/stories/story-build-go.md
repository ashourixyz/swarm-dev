---
kind: code
status: ready
epic: port-story
risk: high
port: true
depends_on: []
touches: [internal/story/build.go, internal/story/build_test.go, internal/story/startloop.go, internal/story/startloop_test.go]
estimate_lines: 320
easy: false
---

# Go that nothing runs yet: build_story's flow

build_story (bin/lib/build.sh:320-424 at 5038f55a) as internal/story's Build, with nothing running it until story-port. Every step that reaches another package comes in as a plain func field of Deps, so this builds beside old-build-go and needs nothing from it. risk high: its order decides what a refused start leaves behind.

**The order is the contract.** Nothing is made before step 10, but step 9 deletes: it clears the old build. Steps 10 and 11 can still refuse after that, and the old build is then gone with nothing started. That is what the bash does, so keep the order as it is.

1. The story file exists. With strict, a fix-main- slug fix_main did not write is refused.
2. status is ready. The lead's hold refuses, naming its why.
3. kind is code, docs or chore, with the bash's own line for lead, for operator and for anything else. No kind is code.
4. With strict, the load hold.
5. The clash parent: a failure is no parent. Then the overlap check, which skips that parent. It warns, or with strict refuses.
6. Role, env and policy, each refusing with its own line.
7. The repo's folder, its trust, the goal's preflight.
8. The base, which fetches. Then the unpushed check, which needs that fetch.
9. A build that exists: with strict and neither a worktree nor a local branch here, started elsewhere; with held_by, the kept build's line; with a reason to keep it, "has a build already"; else it is cleared, and the start is marked reused.
10. The clash is recorded as stacked_on. Then the open parents: a failed read refuses.
11. With parents, the stacked start. A parent with no open PR, or a branch git cannot fetch, sets the story back to blocked and refuses. With none, the worktree from origin/<base>, and an empty stack record: a write that fails warns and starts all the same.
12. The brief: an earlier build's .goal.md goes first; then the brief, the stacked lines, the line for a reused slug (--force-with-lease), the line for a clash; then the goal file.
13. The start loop (startloop.go): up to STARTS_PER_REVIEW starts. A try is made again only when Retryable says it ran nothing, its error does not say a pane could not be closed, herdr lists its agents and its panes, and the failed try's pane closes. Each retried failure is a story event ending (try N of M), then a stacked event when the story is stacked, then a 3-second nap. The last try's line is the command's own.
14. An escalate build's escalate event, its attempt one more than attempts:. Then the goal, with the time taken before that try's brief.

What start_agent prints on stdout stays on stdout, and what it said before its die goes to stderr, as the bash splits them.

**Done when:**
- (1) go test ./internal/story/ has a case for each refusal in steps 1 to 11 that checks its words and that no later step ran; a plain, a stacked, a clash-stacked and a reused start that check the brief's lines and their order; and for the loop: a start on try 2, three failures, an unclear failure, a pane that could not be closed, herdr listing nothing, and a stacked retry's two events. The words are the bash's, recorded from a run of it.
- (2) On a worktree copy without .git, each goes red and is quoted: the unpushed check before the base, the overlap check after the worktree, the stack record not emptied, the reused line lost, and a retry past the cap.
- (3) No bash changes, nothing registers an entry, and the layer checks pass. The PR changes no file under tests/.
