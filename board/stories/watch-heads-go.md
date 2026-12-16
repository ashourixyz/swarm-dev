---
kind: code
status: blocked
epic: port-wait-pr
port: true
depends_on: [frame-report-fields, readers-exit]
needs: frame-report-fields: AGENT_KINDS in the frame.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/watch/heads.go, internal/watch/heads_test.go, scripts/test-map.tsv:internal/watch/heads*.go row]
estimate_lines: 240
easy: false
---

# Go that nothing runs: watch's rules for one PR and its watch-seen lines

Needs AGENT_KINDS in the frame (frame-report-fields). Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit and the epics before it. In internal/watch. watch-seen's lines are read and appended in their format (`opened <repo>#<n>`, `conflict <sha>`, `done <sha>`, `queued <sha7>`, `stall <sha>`), in the order bash checks them, and each output line word for word. opened_due: an agent's kind, no fix-main, not a base-merged head, and no head: line or .head for <sha> in .swarm/reviews. Then the conflict, done and stall rules. base_merged (internal/eventreads), review_on_head and queued_line are functions the caller passes. queued_line and review_on_head are next's too (queued_line at bin/lib/build.sh:1623, review_on_head at bin/lib/merge.sh:4578), so port-next's Go holds them, or watch-arms' bridge arm does.

**Done when:**
- Go tests through fakes, wants recorded from the bash: a PR said opened once, a lead story's PR and a fix-main PR never said, a reviewed head not said, a conflict said once, a finished head said once and a base-merged one marked done with no line, a stall past WATCH_STALL_SECS, a queued line passed through once per sha7.
- Each goes red on a worktree copy without .git with one rule broken (the queued sha cut to 7, the check order, the fix-main skip); the PR quotes the FAIL lines.
- gofmt -l . prints nothing; go vet ./..., go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.
