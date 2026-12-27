---
kind: code
status: ready
depends_on: []
touches: [bin/settings/go_cache_max, internal/doctor/doctor.go:checkGoCache, scripts/test.sh:cache]
estimate_lines: 150
easy: false
fix: true
---

# go-cache-trim, filed by the v0.49.0 retro

the Go build cache filled the disk four times on 2026-12-16 and reached 126 GB on 2026-12-19, killing about 27 agents. Nothing trims it, and the lead ran `go clean -cache` by hand. `scripts/test.sh`, or the lead's drive, checks free disk before a run and trims the go-build cache once it passes a size limit (a new setting file under `bin/settings/`), logging what it freed. `swarm.sh doctor` reports the cache's size.

Filed by the v0.49.0 retro (board/retros/v0.49.0.md). Set ready on 2026-12-27, after v0.49.0, under the user's grant of 2026-12-26/27 to start later stories. The `touches` are the lead's reading of the code: when the build needs another file, the builder says so in its PR and the lead adds it in a board PR.

**Done when:** the behaviour above holds in a test that fails without the change. The PR quotes that FAIL line from a worktree copy without .git. gofmt -l . prints nothing, and go vet ./..., errcheck, go test ./... and scripts/select-tests.sh --run pass.
