---
kind: code
status: ready
fix: true
touches: [internal/unblock/unblock.go:BuildExists, cmd/swarm/unblock_test.go]
estimate_lines: 120
---

# Count a story/<slug> branch on origin as a started build, so a fresh build never replaces another machine's PR

`swarm.sh story --strict`, `unblock --startable` and `next`'s `idle: ... is ready with no build` lines decide whether a build has started from `BuildExists` (internal/unblock/unblock.go), which checks only for a local worktree or a local `story/<slug>` branch. A build started on another machine leaves only `origin/story/<slug>` and its open PR. Here the story then reads as unstarted, so `story` starts a fresh build whose first push replaces the branch and the PR's commits. On 2026-12-15, after the lead moved machines, seven backlog PRs (#2099, #2106, #2129, #2130, #2132, #2134, #2135) were listed as startable this way, and only the conductor's own check kept their commits.

Make `BuildExists` also true when `origin/story/<slug>` exists (a local ref read, no gh call, as reconcile has just fetched). Where the story has no local worktree, the callers say so (`started elsewhere: origin/story/<slug> has no worktree here`) and start nothing, so the lead re-adopts it instead.

**Done when:**
- A test: a story with no local worktree or branch, and an `origin/story/<slug>` ref, is not startable, and `story --strict` refuses it naming the origin branch. Falsified by reverting: it is startable.
- A story with neither a local nor an origin branch is still startable, as today.
