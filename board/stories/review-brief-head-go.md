---
kind: code
status: blocked
epic: port-review-agent
port: true
depends_on: [brief-go, readers-exit, port-story]
needs: brief-go: GuardRule.; the epics this one waits on (readers-exit, port-story): this epic is planned ahead of them, so every story waits until they land
touches: [internal/brief/review_head.go, internal/brief/review_head_test.go, internal/brief/testdata/review_head/]
estimate_lines: 270
easy: false
---

# Go that nothing runs yet: the review brief from its first line to the moved-head rule

Needs brief-go's GuardRule (guard_rule's Go), which this text calls. Go that nothing runs: review-brief-switch runs it. internal/brief/review_head.go: ReviewHead, text byte for byte, from 'Review $2, the PR of story $1' to the end of the moved-head paragraph (bin/lib/build.sh:1247-1339), with the ladder, stepped and stepnote fragments (:1227-1245) when escalate_ladder is set, and codex off's word for again. Its own input struct: slug, PR URL, base, findings, round, nudge and stop files, head, the swarm.sh prefix, the builder's agent name, the conductor's name, the story's touches and Done when text, the scope text and the stack note text (both filled by review-brief-switch), escalate_ladder and codex. The sentences saying the review agent never edits the PR's code and merges only as the pass step says come across as they are. Go tests compare with the slice of the bash's recorded `_review-brief` output that this text covers, in internal/brief/testdata/review_head/.

Re-read (2026-12-21, reread-port-review-agent, main a77cdb52): the slice gained two paragraphs. One checks the inputs the PR leaves open and stops with `stopped: <the input> is not supplied by any story $1 depends on` (bin/lib/build.sh:1260-1265; #2106, undecided-input-stop). The other has the agent run a killed or silent background wait or merge once more, stop on a second, and never end its turn on a question (:1324-1330; #1838). The stack note now comes after the input check (:1266). again is now `PR body check and the threads step`, and with codex off `review bot step and the threads step` (:1196,1201; #1980). Codex off means codex = off or builder_codex = off (builder_codex_off, :41-49), whose Go is internal/brief's rulesCodexOff (internal/brief/rules.go:107), never a copy.

**Done when:**
- (1) Go tests pass against the bash's recorded slice for the default story, escalate_ladder set, codex = off and a project path with a space. (2) On a worktree copy without .git they go red with the 'Never edit, commit or push here' sentence dropped, the ladder fragment printed with the ladder off and the stepnote left out with it on; the PR quotes the FAIL lines. (3) No function in the file is 200 lines or longer; go test ./..., the layer checks and scripts/select-tests.sh --run pass.
- The Go tests also pass against the slice recorded under builder_codex = off and for a stacked story. On a worktree copy without .git they go red with the input check dropped, the run-again paragraph dropped, and builder_codex = off given codex on's word for again; the PR quotes the FAIL lines.
