---
kind: code
status: ready
depends_on: []
touches: ["cmd/swarm/watch.go:watchScopeOf", "internal/watch/loop.go:Heads", "internal/watch/loop_test.go:a story added mid-run", "cmd/swarm/watch_test.go:scope read per poll"]
estimate_lines: 100
easy: true
fix: true
loop: true
---

# A running `swarm.sh watch --backlog` or `--epic` sees a story filed after it started

On 2026-12-27 the backlog conductor's watch started at 03:52Z with the backlog empty. review-delivery-wait-flake was filed at 05:25Z (#2969), and its PR #2970 opened at 05:51Z. The watch was alive and polling at 06:26Z and had printed nothing for it: no `opened` line, no `checks-finished` line. So no review agent started until the lead's drive saw `no-review` at 06:10Z, about 19 minutes late. Every conductor with a long-running watch misses a story added to its scope the same way.

Cause, found by the backlog conductor: `watchScopeOf` (cmd/swarm/watch.go:258, called once at :147) globs the scope's stories at start, `Loop.Heads` keeps that list, and internal/watch/loop.go:289 skips each PR whose branch is not in it. Nothing refreshes Heads.

Read the scope's story list again on each poll, from the board's files, so a story filed mid-run joins Heads on the next poll. A story that leaves the board leaves Heads. Read only the file names and front matter the scope already reads: no extra gh call per poll.

**Done when:**
- go test ./internal/watch/: a watch started with no story in scope prints `opened` for a PR of a story added mid-run, on the first poll after it is added. A story removed mid-run is no longer watched.
- The watch fixture's process starts per poll do not grow (speed.yml's watch line stays inside its margin).
- On a worktree copy without .git, removing the per-poll read makes the case go red, and the PR quotes the FAIL line.
- gofmt -l . prints nothing. go vet ./..., errcheck, go test ./... and scripts/select-tests.sh --run pass.
