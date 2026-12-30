---
kind: code
status: ready
epic: ci-scripts-to-go
port: true
depends_on: []
touches: [cmd/swarm/shard_test.go, cmd/swarm/main_test.go:TestMain, internal/layers/workflow_jobs_test.go, internal/layers/doc.go:package comment, .github/workflows/go.yml:Run this shard of cmd/swarm's tests, .github/workflows/go.yml:go-checks-shard comment, .github/workflows/macos.yml:Run this shard of cmd/swarm's tests, .github/workflows/macos.yml:macos-shard comment, scripts/go-shard.sh, tests/go_shard_test.sh, scripts/test-map.tsv:scripts/go-shard.sh row, AGENTS.md:go-checks and macos-tests lines, AGENTS.md:internal/layers layout line]
estimate_lines: 330
---

# Split cmd/swarm's tests by shard in Go and delete go-shard.sh

**Scope:**

No needs.

Code:
- cmd/swarm/shard_test.go: shardPattern(names, "i/N") is scripts/go-shard.sh:9-28: every Nth name from the i-th, as ^(A|B)$, and an error for a bad i/N or an empty shard. shardRun, when GO_TEST_SHARD is set, lists the names by running os.Args[0] with -test.list '^(Test|Example|Fuzz)' and the variable taken out, sets test.run with flag.Set after flag.Parse, and unsets the variable, as TestCIGateTestsKeepNoWorkflowCache starts the test binary again (cigate_test.go:230). An error goes to stderr and exits 2: a bad shard never runs every test.
- TestMain (cmd/swarm/main_test.go:40) calls shardRun once, after its runMainEnv branch.
- go.yml:203-212 and macos.yml:101-118: each cmd/swarm step sets GO_TEST_SHARD: ${{ matrix.shard }}/${{ strategy.job-total }} and runs plain `go test -count=1 -timeout 30m [its -skip] ./cmd/swarm`. The matrices, job names and conditions stay. -count=1 is needed: go test's cache does not see a variable read before m.Run, so without it shard 2/4 run after 1/4 on one machine passes with 1/4's cached result (tried on go 1.27.5). Say so in shard_test.go.
- internal/layers/workflow_jobs_test.go: a small reader of a workflow's jobs, each a head and its steps (parse in tests/board_only_test.sh is one in Python), over text, as the module takes no YAML package. gate-switch-to-go uses it too. bash-tests-reports' repo-lists-go-tests writes internal/layers/workflows_test.go: start this file's helper names with `jobs`, so the package builds whichever merges second.
- internal/layers/doc.go:1 and AGENTS.md:277 say the package checks the module's code: add the workflows.
- Delete scripts/go-shard.sh and tests/go_shard_test.sh, and the scripts/go-shard.sh row (:61) of scripts/test-map.tsv: scripts/select-tests.sh --run fails on a row that names a path the tree lacks. Fix the comments at go.yml:168-169 and macos.yml:32, and AGENTS.md:547 and :550.

Cases of tests/go_shard_test.sh. Go covers none today.
- To cmd/swarm/shard_test.go: three shards of a known list hold each test once and no benchmark (:36-42); 0/3, 4/3, x, 1/0 and 3 are refused (:47-50); an empty shard is refused (:51-52). The real list split by 3 and by 4, each name once (:54-61), with one listing of the binary.
- To the same file, new, that TestMain applies it: with N the number of listed tests, start os.Args[0] with GO_TEST_SHARD at the index of one cheap test of this file, then at another's: each run starts that test alone. At 0/N it exits 2 and starts none. Pick tests that start no process, or the child runs this one again.
- To internal/layers/workflow_jobs_test.go: each workflow's shard list is 1 to N (matrix_n), and each step that tests ./cmd/swarm sets GO_TEST_SHARD so, with -count=1.
- To the same file, an aggregator table (agg_ok, :63-93, and :125-128): go-checks and macos-tests need every other job of their file, read each one's result, have the cancelled-PR if: and no always(), and their command passes on all success and fails when any one job is failure, cancelled or skipped.
- Gone: the bash test's checks of its own comparison and reader (:43-46, :95-123). The breaks below take their place.

**Done when:**
- `go test -count=1 -run 'Shard' ./cmd/swarm` and `go test ./internal/layers` pass.
- The PR has a table of breaks, each red in tests/go_shard_test.sh and in the Go test: a split that drops one name; one that repeats a name; 0/3 taken; an empty shard taken; a matrix of [1, 2, 4]; go-checks not needing go-checks-shard; its command passing on skipped; its if: set to always(). Each break is made twice, once in the bash script and once in the Go, in a copy of the worktree without .git; the PR quotes both FAIL lines.
- Four breaks in Go alone: a shardRun that always takes shard 1; TestMain not calling it; a bad shard that runs every test; a workflow step without GO_TEST_SHARD.
- `git grep -nE 'go-shard\.sh|go_shard_test'` prints nothing outside board/, docs/port-leftovers/, tests/dropped_holds_cases/ and scripts/test-map.tsv's .github/workflows row.
- On the PR's run the four go-checks-shard test steps take 120 to 240 s each, as before (120, 140, 152 and 213 s on 2026-12-30): one that ignored its shard would take over 600 s.
