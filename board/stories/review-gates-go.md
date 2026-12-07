---
kind: code
status: blocked
epic: port-review-agent
port: true
depends_on: [readers-exit, port-story]
needs: the epics this one waits on (readers-exit, port-story): this epic is planned ahead of them, so every story waits until they land
touches: [internal/brief/review_gates.go, internal/brief/review_gates_test.go, internal/brief/testdata/review_gates/]
estimate_lines: 250
easy: false
---

# Go that nothing runs yet: the review brief's round line, its two gates and the choice between them

Needs nothing. Go that nothing runs: review-brief-switch runs it. internal/brief/review_gates.go, text byte for byte: RoundLine (review_round_line, bin/lib/build.sh:1255-1285: codex on or off, review_verify ci or full by round, the round cap from the CAP_ROUND it is given, and before the cap the demote_kinds line with its ', ' list), CodexLoopGate (:1572-1594), BotReviewGate (:1606-1641; BOT_POLL_SECONDS a Go constant, codex_minutes given), FollowMoved (:1485-1487), and Gate: the choice at :1697-1704, BotReviewGate(PR, head) under codex = off, else CodexLoopGate(slug, PR, nudge file), so the wiring makes no choice. The swarm.sh prefix comes in as an argument. Go tests compare each piece with the bash's recorded output in internal/brief/testdata/review_gates/, the commands in the PR.

**Done when:**
- (1) Go tests pass for each piece against the bash's recorded text: codex on and off, review_verify ci and full on rounds 1 and 2, round 1 with demote_kinds=duplicate-code,efficiency, round 2 with it (no demote line), and Gate under each codex setting. (2) On a worktree copy without .git they go red with the cap line printed on round 1, the demote line dropped, the bot gate's poll seconds changed and Gate giving the codex loop under codex = off; the PR quotes the FAIL lines. (3) go test ./..., the layer checks and scripts/select-tests.sh --run pass.
