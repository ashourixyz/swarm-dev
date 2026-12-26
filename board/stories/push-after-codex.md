---
kind: code
status: ready
depends_on: []
touches: ["internal/brief/story.go:the pre-push sibling build line", "internal/brief/story_test.go:pre-push rule cases", "internal/brief/testdata/story:golden briefs", "docs/reference-building.md:builder push order lines"]
estimate_lines: 120
easy: false
fix: true
loop: true
---

# A builder pushes within minutes of a clean codex round, and the slow pre-push checks run beside the PR

`wait --lead` has printed 173 `unpushed: <slug> (codex clean 10 min ago, nothing pushed)` lines (.swarm/events.tsv). On 2026-12-26 every one of port-hooks' four switch builders and tidy-pr-ends hit it, some for over an hour: hook-state-switch sat in one turn for 66 min after a clean codex round, running its tests in the foreground while load stood at 40-49 on 10 cores. Each stall holds the PR's CI and review, and every `unpushed:` line wakes the lead to send a nudge by hand.

The builder brief tells the builder, before it pushes, to build its branch merged with every ref `swarm.sh _go-siblings <slug> --refs` prints (internal/brief/story.go:138), and `scripts/select-tests.sh --run` runs that build (go-siblings-check) before its tests. With six conductors running, a branch has many siblings, so the pre-push builds run one after another under load, and the builder waits for them in the foreground.

First measure, from this machine's agents.tsv and events.tsv: for the builds merged on 2026-12-25 and 2026-12-26, the minutes from each build's last clean codex round to its first push, and which command ran in that gap (read the builders' session logs, as conductor_wakes reads conductors'). Quote the median and p90 in the PR.

Then change the brief so that the builder commits and pushes, opens its draft PR at once after a clean codex round, and runs the sibling build and `scripts/select-tests.sh --run` in the background (run_in_background) after the push, fixing and pushing again if either fails. CI's go-checks and the merge queue catch a sibling name clash before merge, so a clash costs one more push, never a broken main. Keep the rule to name every Go helper after its file. Docs move with it: docs/reference-building.md's push order.

**Done when:**
- The PR quotes the measured median and p90 gap, and which commands filled it.
- go test ./internal/brief/: the builder brief tells the builder to push right after a clean codex round and to run the sibling build and select-tests in the background after it. It no longer says "Before you push, build your branch merged with each ref". The golden briefs are updated.
- On a worktree copy without .git, restoring the old line makes the brief test go red, and the PR quotes the FAIL line.
- gofmt -l . prints nothing. go vet ./..., errcheck, go test ./... and scripts/select-tests.sh --run pass, and the diff run passes with its allow entry for the brief's changed lines if it needs one.
