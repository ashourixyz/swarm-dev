---
kind: code
status: ready
fix: true
touches: [cmd/swarm/status_cmd.go, internal/status/]
estimate_lines: 80
---

# Find why `status` with agents is 127 ms slower than on v0.45.0, and fix it or show it is noise

The stage-2 speed run (https://github.com/ashourixyz/swarm-dev/actions/runs/49112368478, speed.yml with base=v0.45.0, on v0.47.2) found one slower command of 88.
`status_agents` took a median of 560 ms on v0.45.0 and 687 ms on v0.47.2: 127 ms slower, past the margin of 20% and at least 100 ms.
Its process starts went down, from 171 to 151, so the time is spent inside a process, not on starting more of them.
https://github.com/ashourixyz/swarm-dev/pull/2013 moved `swarm.sh status` into the binary after v0.45.0, which is the likely place.
stage2-exit holds the stable move until this is fixed or the user waives it.

Step 1, before any change: run `tests/speed_run.sh` on `status_agents` alone, with v0.45.0 as tree a and main as tree b, three times, and record each median.
If main is within the margin on two of the three, the CI row was noise: say so in the PR with the three runs, change no code, and the PR's own speed run is the evidence.
Otherwise, profile the binary's `status` on the `status_agents` fixture (its `fx_status_agents` in a `tests/diff_fixtures_*.sh` file) and find where the time goes, such as a read done per agent that could be done once, or a wait with a fixed sleep.
Fix it in Go, with output unchanged.

**Done when:**
- (1) The PR quotes step 1's three medians for each tree.
- (2) Either the PR shows the row is noise, as step 1 says, or `status_agents` on main is no more than 20% or 100 ms over v0.45.0 in the PR's speed run.
- (3) With a code change, `tests/diff_run.sh --base` shows no difference for the status fixtures, and `gofmt -l .` prints nothing; `go vet ./...`, `go test ./...` and `scripts/select-tests.sh --run` pass.
