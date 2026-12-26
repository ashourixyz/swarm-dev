---
kind: code
status: ready
epic: wake-floor
depends_on: []
touches: ["internal/sections/wake_delay.go:holdable", "internal/sections/wake_delay.go:NeedsAction", "internal/sections/wake_delay.go:addHeld", "internal/sections/wake_delay_test.go:wait:busy cases", "internal/waitagent/settle.go:Settle deadline read", "internal/waitagent/settle_test.go:busy hold cases", "cmd/swarm/wait.go:SettleDeps wiring", "cmd/swarm/wake_delay.go:wakeDelayFor", "cmd/swarm/wake_delay_test.go:wait:busy cases", "docs/reference-models.md:wake_action_floor entry"]
estimate_lines: 180
easy: false
---

# Land wake-floor-busy again, after stage 3, by reverting its revert

wake-floor-busy merged as #2861 (bddc4e1) during stage 3's patch phase, though the epic ships in the release after its ports land. As a non-fix, it blocked every port patch, so the lead reverted it. Land it again now, as stage 3 cuts no more patches (the user's one-release choice, 2026-12-26): `git revert` the revert commit, which brings back #2861's change as it was reviewed. Then bring it up to main: merge `origin/main` in, keep #2861's lines and main's, and fix anything that no longer builds or passes.

**Done when:** the PR's diff against main is #2861's change, adjusted only for what main moved since, and the PR lists each adjustment. wake-floor-busy's own Done when passes again: the internal/sections, internal/waitagent and addHeld cases, its mutation proofs on a worktree copy without .git, and gofmt, go vet, errcheck, go test ./... and scripts/select-tests.sh --run.
