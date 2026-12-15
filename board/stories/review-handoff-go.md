---
kind: code
status: blocked
epic: port-review-agent
port: true
depends_on: [review-rules-go, readers-exit, port-story, review-brief-held-reason]
needs: review-rules-go: the shell quoter in internal/brief.; the epics this one waits on (readers-exit, port-story): this epic is planned ahead of them, so every story waits until they land
touches: [internal/brief/review_handoff.go, internal/brief/review_handoff_test.go, internal/brief/testdata/review_handoff/]
estimate_lines: 200
easy: false
---

# Go that nothing runs yet: the review brief's pass step and stack note

Needs review-rules-go's shell quoter in internal/brief (the one finding_rule's printf %q uses), which Handoff calls; never a copy. Go that nothing runs: review-brief-switch runs it. internal/brief/review_handoff.go, text byte for byte: Handoff (review_handoff, bin/lib/build.sh:1507-1564: merge = agent, or the grants line; the stop and nudge files; `mv %q %q` of the findings file through the quoter, bin/lib/build.sh:1512). The CI minutes and base rounds (merge-frame-fields' fields), the conductor's name, the follow text (FollowMoved) and the swarm.sh prefix come in as arguments. StackNote (review_stack_note, :1403-1408): the parents come in as an argument, and nothing prints when there are none. Go tests compare each with the bash's recorded output in internal/brief/testdata/review_handoff/.

Re-read note (hold-reasons): review-brief-held-reason adds a sentence to review_handoff telling the agent to pass on grants' held: reason. The merge = human text this story records holds that sentence.

**Done when:**
- (1) Go tests pass against the bash's recorded text: merge = agent and human, MERGE_CI_SECONDS 1800 and 600, a project path with a space and an apostrophe, and a story stacked on two parents and an unstacked one. (2) On a worktree copy without .git they go red with the grants line dropped, the findings path left unquoted and the stack note printed with no parents; the PR quotes the FAIL lines. (3) go test ./..., the layer checks and scripts/select-tests.sh --run pass.
- It keeps review-base-merge-pull's brief line for `base merge unchecked:` (issue 2037): that story's tests/review_handoff_gaps_test.sh case passes unchanged.
