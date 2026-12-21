---
kind: code
status: blocked
epic: port-review-agent
port: true
depends_on: [readers-exit, port-story]
needs: the epics this one waits on (readers-exit, port-story): this epic is planned ahead of them, so every story waits until they land
touches: [internal/brief/review_gates.go, internal/brief/review_gates_test.go, internal/brief/testdata/review_gates/, scripts/allow/stage-3/review-gates-go.md]
estimate_lines: 250
easy: false
---

# Go that nothing runs yet: the review brief's round line, its two gates and the choice between them

Needs nothing. Go that nothing runs: review-brief-switch runs it. internal/brief/review_gates.go, text byte for byte: RoundLine (review_round_line, bin/lib/build.sh:721-754: codex on or off, review_verify ci or full by round, the round cap from the CAP_ROUND it is given, and before the cap the demote_kinds line with its ', ' list), CodexLoopGate (:1106-1138), FollowMoved (:965-967), and Gate: the choice at :1199-1208, internal/review's BotGate under codex off, else CodexLoopGate(slug, PR, nudge file), then internal/review's ThreadsGate either way, so the wiring makes no choice. The swarm.sh prefix comes in as an argument. Go tests compare each piece with the bash's recorded output in internal/brief/testdata/review_gates/, the commands in the PR.

Re-read (2026-12-21, reread-port-review-agent, main a77cdb52): bot_review_gate and BOT_POLL_SECONDS are gone from bash. The review bot's gate is internal/review's BotGate (internal/review/gates.go:21-69; its poll is review.BotPoll, internal/review/botreview.go:20), and review_brief prints it through `_review-gate bot` (cmd/swarm/review_threads.go; #1980). So this story writes no BotReviewGate: Gate calls BotGate's Text in process. Since #1980 every brief ends its gates with the PR's open review-bot threads (ThreadsGate, gates.go:71; `_review-gate threads`, build.sh:1208), so Gate appends it after either gate. Codex off now means codex = off or builder_codex = off (builder_codex_off, :41-49; #1434). Under builder_codex = off RoundLine says `codex is off for builders` (:723-726), and BotGate takes who it is off for and the setting's line. Its Go is internal/brief's rulesCodexOff (internal/brief/rules.go:107), never a copy. CodexLoopGate changed twice. It quotes CLEAN_ROUND (:54), whose Go is internal/brief's CleanRound (rules.go:42), and its nudge asks for a fix of a new P1 or P2 (#1415). For a risk: high story, read from its risk: line, a body whose only record of the loop is `codex skipped:` stops with `stopped: no reviewer read the diff of a risk: high story (codex skipped: <why>)`, and a `reviewed by fallback` line still passes (:1112-1116; #2574, review-skip-hold). That fix landed in place as a loop fix, and its comment (:1105) names this story as the port that picks it up.

**Done when:**
- (1) Go tests pass for each piece against the bash's recorded text: codex on and off, review_verify ci and full on rounds 1 and 2, round 1 with demote_kinds=duplicate-code,efficiency, round 2 with it (no demote line), and Gate under each codex setting. (2) On a worktree copy without .git they go red with the cap line printed on round 1, the demote line dropped, the threads gate left out of Gate and Gate giving the codex loop under codex = off; the PR quotes the FAIL lines. (3) go test ./..., the layer checks and scripts/select-tests.sh --run pass.
- The Go tests also pass against the bash's recorded text for RoundLine and Gate under builder_codex = off, and for CodexLoopGate on a risk: high story and on one without it. On a worktree copy without .git they go red with the risk: high stop text given to a story without risk: high, the plain skip text given to a risk: high story, and builder_codex = off read as codex on; the PR quotes the FAIL lines.
- It keeps review-skip-hold's rule (#2574): tests/review_agent_test.sh's three risk: high codex-skip cases pass unchanged once review-brief-switch runs this Go.
