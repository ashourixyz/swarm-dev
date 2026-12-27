---
kind: code
status: later
depends_on: []
estimate_lines: 150
easy: false
fix: true
---

# slow-test-caps, filed by the v0.49.0 retro

four test files keep hitting their caps on builders' runs: tests/review_agent_test.sh (48 reaps at 600 s), tests/diff_run_test.sh (29 at 1800 s), tests/nopy_test.sh (29) and tests/select_tests_test.sh (22), through 2026-12-27. From `.swarm/test-runs.tsv`, the story finds which cases in each run long under max_load, then splits each file so every part runs well under its cap, or marks it SLOW where a split cannot. Done when a week of builder runs reaps none of them while the machine is awake.

Filed `later` by the v0.49.0 retro (board/retros/v0.49.0.md), so it adds no load during the release. Under the user's grant of 2026-12-26/27 to start later stories, the lead sets it ready after v0.49.0. Before building, the builder writes the exact `touches` entries, and the lead updates them in a board PR.

**Done when:** the behaviour above holds in a test that fails without the change. The PR quotes that FAIL line from a worktree copy without .git. gofmt -l . prints nothing, and go vet ./..., errcheck, go test ./... and scripts/select-tests.sh --run pass.
