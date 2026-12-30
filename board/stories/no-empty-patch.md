---
kind: code
status: ready
fix: true
depends_on: []
touches: [internal/next/release.go:patch with a fix, docs/reference-merging.md:patch, commands/swarm.md:release]
estimate_lines: 120
---

# Offer a patch only when it holds a fix

On 2026-12-30 `swarm.sh next` offered v0.51.2 for 18 commits that only moved tests, deleted leftovers and changed CI. A patch restarts every agent, and this one would have changed nothing for them. next called every one of them "a fix", because the patch gate also takes `port: true` stories and tests-only changes.

**Scope:** `next` names a patch release only when at least one change since the tag comes from a `fix: true` story or is a dependency bump of what ships. With none, it gives no release step. What a patch may hold does not change, and neither does `swarm.sh merge --release`: the lead can still cut one.

**Done when:** a test shows no release step for a range of only `port: true` and tests-only changes, and the step once one `fix: true` change joins it. It goes red without the change.
