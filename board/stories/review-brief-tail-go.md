---
kind: code
status: blocked
epic: port-review-agent
port: true
depends_on: [review-rules-go, readers-exit, port-story]
needs: review-rules-go: FindingRule.; the epics this one waits on (readers-exit, port-story): this epic is planned ahead of them, so every story waits until they land
touches: [internal/brief/review_tail.go, internal/brief/review_tail_test.go, internal/brief/testdata/review_tail/]
estimate_lines: 250
easy: false
---

# Go that nothing runs yet: the review brief's triage, write-up and findings-to-fix tail

Needs review-rules-go's finding_rule Go, which ends this text. Go that nothing runs: review-brief-switch runs it. internal/brief/review_tail.go: ReviewTail, text byte for byte: triage (bin/lib/build.sh:1400-1406) with the fix and defer texts (:1191,1209-1221: under the round cap, demote_kinds' fix text, and the deferred reason with demote_kinds' ', ' list), the write-up (:1408-1415) with codex off's second and botfixed words, the hand-off text it is given (:1417), the findings-to-fix tail (:1419-1465) and finding_rule (:1467). CAP_ROUND comes in as an argument. Go tests compare with the bash's recorded slice in internal/brief/testdata/review_tail/.

Re-read (2026-12-21, reread-port-review-agent, main a77cdb52): the slice's text is unchanged. Codex off now means codex = off or builder_codex = off (builder_codex_off, :41-49; #1434), so builder_codex = off gets the bot's second and botfixed words too (:1199-1204). Its Go is internal/brief's rulesCodexOff (internal/brief/rules.go:107), which this takes, never a copy.

**Done when:**
- (1) Go tests pass against the bash's recorded slice for round 1, round 2 (the cap), round 1 with demote_kinds set to two kinds, and codex = off. (2) On a worktree copy without .git they go red with the cap's fix text on round 1, the deferred reason's demote_kinds part dropped and the botfixed sentence printed with codex on; the PR quotes the FAIL lines. (3) No function in the file is 200 lines or longer; go test ./..., the layer checks and scripts/select-tests.sh --run pass.
- The Go tests also pass against the slice recorded under builder_codex = off. On a worktree copy without .git they go red with builder_codex = off given codex on's second line; the PR quotes the FAIL line.
