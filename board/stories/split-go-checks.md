---
kind: chore
status: ready
port: true
depends_on: []
touches: [.github/workflows/go.yml, .github/workflows/macos.yml, scripts/go-shard.sh, tests/go_shard_test.sh, tests/workflow_triggers_test.sh, tests/board_only_test.sh, tests/select_tests_test.sh, scripts/board-only.sh, scripts/test-map.tsv, AGENTS.md:macos-tests, docs/reference-merging.md:TestMoved]
estimate_lines: 200
---

# Split cmd/swarm's Go tests over parallel CI jobs, so go-checks stops setting the merge queue's time

port-leftovers moved the 50 slowest bash tests into `cmd/swarm`. The queue got faster, but `go-checks` is now its slowest check, at 11.2 and 12.3 min.
`cmd/swarm`'s tests take 467 s on Linux and 866 s on macOS on main at f7f1f3aa8, up from 214 s and 313 s, and main's macOS job takes 17.6 min, up from about 9 (#3154).

**Scope:**
- Split `cmd/swarm`'s tests by name over jobs that run at the same time, on Linux for each PR, the queue and main, and on macOS for main's push run. Every other package's tests, and gofmt, vet, staticcheck, errcheck, the build and the layer checks, run once.
- One small script names a shard's tests from `go test -list`, so a new test lands in a shard with no list to update. ci.yml's test shards and speed.yml's show how this repo splits a check already: reuse their shape.
- `go-checks` and `macos-tests` are required checks on `main`, by those names. Both names stay and report on every PR, a board-only one too. GitHub counts a skipped required check as passed, and tests/workflow_triggers_test.sh allows no job with `if: always()`: so a shard that fails, is cancelled or never runs must leave the required check red. See how ci.yml's `test` does it.
- Keep each `-timeout`, and what the queue's macOS run skips. Change no test and no product code. Pick the shard count from measured times, and keep macOS at 3 or fewer, as GitHub limits how many macOS jobs run at once.

**Done when:**
- A test shows that the shards of `cmd/swarm` together run every test `go test -list` prints, each once, and goes red when one is left out.
- A test goes red when a required check could pass with a shard failed, cancelled or skipped.
- `go-checks`, from its first shard's start to its end, takes under 8 min on this PR's head, against 11.2 and 12.3 min in the queue. The PR gives each shard's time.
- The PR says how long the macOS push run should take, worked out from the times on main, and that main's first push run after the merge is the proof.
- The docs that say what `go-checks` and `macos-tests` run match.
