---
kind: code
status: ready
depends_on: []
touches: [tests/review_agent_test.sh, tests/diff_run_test.sh, tests/nopy_test.sh, tests/select_tests_test.sh, scripts/test-map.tsv]
estimate_lines: 150
easy: false
fix: true
---

# slow-test-caps, filed by the v0.49.0 retro

four test files keep hitting their caps on builders' runs: tests/review_agent_test.sh (48 reaps at 600 s), tests/diff_run_test.sh (29 at 1800 s), tests/nopy_test.sh (29) and tests/select_tests_test.sh (22), through 2026-12-27. From `.swarm/test-runs.tsv`, the story finds which cases in each run long under max_load, then splits each file so every part runs well under its cap, or marks it SLOW where a split cannot. The PR gives each part's run time before and after. The lead reads `.swarm/test-runs.tsv` for reaps a week after the PR lands; that check is not the builder's.

Filed by the v0.49.0 retro (board/retros/v0.49.0.md). Set ready on 2026-12-27, after v0.49.0, under the user's grant of 2026-12-26/27 to start later stories. The `touches` are the lead's reading of the code: when the build needs another file, the builder says so in its PR and the lead adds it in a board PR.

**Done when:** every case of the four files still runs in some part, by name, and each part's time in the PR is under half its cap. gofmt -l . prints nothing, and go vet ./..., errcheck, go test ./... and scripts/select-tests.sh --run pass.
