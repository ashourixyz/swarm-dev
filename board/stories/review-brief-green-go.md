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

Needs review-rules-go's dropped_lines_rule Go, which this text calls. Go that nothing runs: review-brief-switch runs it. internal/brief/review_green.go: ReviewGreen, text byte for byte: the green step (bin/lib/build.sh:1341-1381: wait-pr, the findings triage for the story's repo, nudges, red heads, the follow on a moved head), dropped_lines_rule (:1383), the gate text it is given (:1385), and the end-of-review check (:1388-1398) with codex off's word for reread. Its own input struct; the follow text and the gate come in as arguments. Go tests compare with the bash's recorded slice in internal/brief/testdata/review_green/.

Re-read (2026-12-21, reread-port-review-agent, main a77cdb52): the slice's text is unchanged, but the words fed into it changed. reread is now `read the PR body and the review-bot threads`, and with codex off `read the bots' comments and threads` (bin/lib/build.sh:1196,1201; #1980). Codex off now means codex = off or builder_codex = off: builder_codex_off (:41-49; #1434) sets it, and internal/brief's rulesCodexOff (internal/brief/rules.go:107) is its Go, which this takes, never a copy. The gate text it is given now ends with the threads gate (:1208).

**Done when:**
- (1) Go tests pass against the bash's recorded slice for the default story, codex = off and a story with a repo: line. (2) On a worktree copy without .git they go red with the findings command's repo dropped, the follow text missing at the end-of-review check and the `git status --porcelain` check dropped; the PR quotes the FAIL lines. (3) No function in the file is 200 lines or longer; go test ./..., the layer checks and scripts/select-tests.sh --run pass.
- The Go tests also pass against the slice recorded under builder_codex = off, each with its reread word. On a worktree copy without .git they go red with builder_codex = off given codex on's word; the PR quotes the FAIL line.
