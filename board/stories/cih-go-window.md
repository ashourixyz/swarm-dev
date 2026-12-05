---
kind: code
status: blocked
epic: helpers-flow-queues
port: true
depends_on: [cih-go-reads, go-gh-cache-files, helpers-shared-base, helpers-shared-sections]
needs: cih-go-reads: Capped, Stop, RUN_FIELDS and the state value. go-gh-cache-files (helpers-shared-gh-cache, open PR https://github.com/ashourixyz/swarm-dev/pull/1242): ghcache.Listing.; helpers-shared-base (the store file methods) and helpers-shared-sections (the runner that sends a ported section through the binary): this epic is planned ahead of them, so every story waits until both land
touches: [internal/cihealth/window.go, internal/cihealth/window_test.go, internal/cihealth/testdata/window.json]
estimate_lines: 250
easy: false
---

# Go that nothing runs yet: ci_health's run listing over the gh cache

Needs Capped, Stop, RUN_FIELDS and the state from cih-go-reads, and Listing from go-gh-cache-files. internal/cihealth/window.go, as flow_ci_health.py:129-204: WindowRuns, the repo's completed runs created in the window through ghcache.Listing (the newest cached day and RELIST_DAYS before it listed again, RUN_DAYS kept, holes listed), ListRange and ListRuns, each gh call through Capped. Every unexported package-level name this file adds starts with its own file's word (window, time, flaky), since the three are built at once in one package. A Go test pins each case to what window_runs gave over the same scripted gh and cache, recorded once into internal/cihealth/testdata/window.json; the PR shows the run. Cases: a fresh cache, a cached listing with a hole, a range cut at its limit, the cap reached mid-range, a day past RUN_DAYS, a run still in progress.

**Done when:**
- (1) The Go test passes, the cache files byte for byte. (2) On a worktree copy without .git it goes red when the relist starts at the newest day alone, when a cut range is saved as complete, and when a Stop is swallowed. The PR quotes the FAIL lines. (3) go test ./internal/layers/, go test ./... and scripts/select-tests.sh --run pass.
