---
kind: code
status: blocked
epic: port-review-agent
port: true
depends_on: [review-rules-go, readers-exit, port-story]
needs: review-rules-go: DroppedLinesRule.; the epics this one waits on (readers-exit, port-story): this epic is planned ahead of them, so every story waits until they land
touches: [internal/brief/review_green.go, internal/brief/review_green_test.go, internal/brief/testdata/review_green/]
estimate_lines: 220
easy: false
---

# Go that nothing runs yet: the review brief's green step, dropped-lines check, gate and end-of-review check

Needs review-rules-go's dropped_lines_rule Go, which this text calls. Go that nothing runs: review-brief-switch runs it. internal/brief/review_green.go: ReviewGreen, text byte for byte: the green step (bin/lib/build.sh:1824-1864: wait-pr, the findings triage for the story's repo, nudges, red heads, the follow on a moved head), dropped_lines_rule (:1866), the gate text it is given (:1868), and the end-of-review check (:1871-1881) with codex off's word for reread. Its own input struct; the follow text and the gate come in as arguments. Go tests compare with the bash's recorded slice in internal/brief/testdata/review_green/.

**Done when:**
- (1) Go tests pass against the bash's recorded slice for the default story, codex = off and a story with a repo: line. (2) On a worktree copy without .git they go red with the findings command's repo dropped, the follow text missing at the end-of-review check and the `git status --porcelain` check dropped; the PR quotes the FAIL lines. (3) No function in the file is 200 lines or longer; go test ./..., the layer checks and scripts/select-tests.sh --run pass.
