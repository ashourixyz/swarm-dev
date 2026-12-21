---
kind: code
status: blocked
epic: port-conduct
fix: true
depends_on: [codex-review-go, readers-exit, port-story, port-merge]
needs: codex-review-go: Stop, run by codex-review in Go.; the epics this one waits on (readers-exit, port-story): this epic is planned ahead of them, so every story waits until they land
touches: [internal/codexreview/stop.go:grace wait, internal/codexreview/stop_test.go:slow poll case, scripts/allow/stage-3/codex-stop-grace.md]
estimate_lines: 90
easy: true
---

# codex-review's grace after a TERM is elapsed seconds, not a count of polls

Needs codex-review-go: Stop runs codex's grace in Go, and codex-review runs it. From the v0.31.0 retro (#841, #858) and the folded calls-with-deadlines story's second part. poll_while counted polls, ceil(grace/step), and ignored how long each took (bin/lib/agents.sh:1159-1166), so a slow liveness check stretched the 3 s grace; codex-stop-go kept that count. Stop now waits until CODEX_GRACE seconds have passed on internal/clock, or codex has exited and no other pid of its tree is alive, polling every scaled second. The test uses a fake clock and a liveness read that takes longer than a step and keeps finding a pid alive. Its story file is new, so no P7 rewrite; if a fixture's output changes, scripts/allow/stage-3/codex-stop-grace.md names the lines (P14).

**Done when:**
- (1) A Go test with a fake clock and a liveness read of 2 s that keeps succeeding: Stop sends KILL once 3 s have passed, not after 3 polls (9 s). On a worktree copy without .git it goes red with the poll count put back; the PR quotes the FAIL line. (2) tests/codex_test.sh's signal case and tests/codex_unavailable_timeout_test.sh pass. (3) tests/diff_run.sh --base <base> HEAD differs only by the allow entry's lines, if any. (4) A doc line that says how long codex-review waits after a TERM says seconds, or the PR says Docs: none with the reason; scripts/select-tests.sh --run passes.
