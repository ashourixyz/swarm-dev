---
kind: code
status: ready
depends_on: []
touches: [internal/upgraderun/lock.go:Lock, internal/upgraderun/lock.go:Busy, internal/closepanes/tabs.go:origin, internal/boarditem/boarditem.go:hldOnBase, internal/boarditem/boarditem.go:baseEpics]
estimate_lines: 150
easy: false
fix: true
---

# fail-closed-reads, filed by the v0.49.0 retro

three reads that fail open were declined as out of scope: upgrade's ps read cut at 10 s lets a second upgrade take a live upgrade's pid file (#2767), a git that cannot start reads as no origin (#2466), and hldOnBase reads a failed ls-tree or show on origin's base as no epics, so an HLD's delete passes (#2283). Each read that fails or times out refuses instead, with its own line, and a Go test per read proves the refusal. A `fix: true` story touching internal/upgraderun, the origin read and internal/boarditem.

Filed by the v0.49.0 retro (board/retros/v0.49.0.md). Set ready on 2026-12-27, after v0.49.0, under the user's grant of 2026-12-26/27 to start later stories. The `touches` are the lead's reading of the code: when the build needs another file, the builder says so in its PR and the lead adds it in a board PR.

**Done when:** the behaviour above holds in a test that fails without the change. The PR quotes that FAIL line from a worktree copy without .git. gofmt -l . prints nothing, and go vet ./..., errcheck, go test ./... and scripts/select-tests.sh --run pass.
