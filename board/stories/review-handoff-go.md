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

Needs review-rules-go's shell quoter in internal/brief (the one finding_rule's printf %q uses), which Handoff calls; never a copy. Go that nothing runs: review-brief-switch runs it. internal/brief/review_handoff.go, text byte for byte: Handoff (review_handoff, bin/lib/build.sh:1000-1095: merge = agent, or the grants line; the stop and nudge files; `mv %q %q` of the findings file through the quoter, bin/lib/build.sh:1005). The CI minutes and base rounds (merge-frame-fields' fields), the conductor's name, the follow text (FollowMoved) and the swarm.sh prefix come in as arguments. StackNote (review_stack_note, :866-871): the parents come in as an argument, and nothing prints when there are none. Go tests compare each with the bash's recorded output in internal/brief/testdata/review_handoff/.

Re-read note (hold-reasons): review-brief-held-reason adds a sentence to review_handoff telling the agent to pass on grants' held: reason. The merge = human text this story records holds that sentence.

Re-read (2026-12-21, reread-port-review-agent, main a77cdb52): review_handoff grew from 58 to 96 lines, and every addition is text Handoff holds byte for byte:
- the held: sentence above is on main (:1011; #2161);
- before review, `_red-runs` closes the story's open red runs and its `not closed:` line goes in the reply (:1016-1021; #1723);
- `_pr-ready` marks the draft ready, with what to do on its exits 5, 1 and 3 (:1022-1033; #1971, #1980);
- the merge step first waits on the head `_pr-ready` named (:1006; #1971);
- `base merge unchecked:` moves the pass aside and runs --next first, nudging the builder only on its refusal (:1046-1057; #2135, #2210, issue 2037);
- the nudge to merge the base in carries `_stack-text push '<base>'`'s line (:1068-1069; #1684), which Handoff takes from internal/stacktext's BaseMergePush (internal/stacktext/stacktext.go:21) in process, never a copy;
- merge's `the head <sha> is not green` and `marked ready for review:` refusals after `_pr-ready` (:1075-1081);
- merge's `held:` refusal ends the round as passed. It writes no stop note: it writes <findings>.held.md and tells the conductor `review-<slug> passed on <head>: <that held: line>` (:1082-1085; #2158).

**Done when:**
- (1) Go tests pass against the bash's recorded text: merge = agent and human, MERGE_CI_SECONDS 1800 and 600, a project path with a space and an apostrophe, and a story stacked on two parents and an unstacked one. (2) On a worktree copy without .git they go red with the grants line dropped, the findings path left unquoted and the stack note printed with no parents; the PR quotes the FAIL lines. (3) go test ./..., the layer checks and scripts/select-tests.sh --run pass.
- It keeps review-base-merge-pull's brief line for `base merge unchecked:` (issue 2037): that story's tests/review_handoff_gaps_test.sh case passes unchanged.
- The Go tests' recorded text holds each addition the Re-read paragraph lists, under merge = agent and human. On a worktree copy without .git they go red with the `_red-runs` step dropped, `_pr-ready`'s exit 1 handed on as a pass, the held: refusal given a stop note, and the base-merge push line left out; the PR quotes the FAIL lines.
