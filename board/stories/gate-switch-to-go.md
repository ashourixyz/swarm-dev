---
kind: code
status: blocked
epic: ci-scripts-to-go
port: true
risk: high
depends_on: [gate-board-only-go, shard-cmd-swarm-go, speed-run-delete]
needs: gate-board-only-go (cmd/boardonly on main, so the base has a Go gate to build); shard-cmd-swarm-go (the workflow reader in internal/layers/workflow_jobs_test.go, and its edits to the macos.yml steps this story changes too); speed-run-delete (it deletes speed.yml and scripts/speed-paths.sh, which run and name the gate, and edits board-only.sh and its test)
touches: [.github/workflows/ci.yml:Gate a board-only step, .github/workflows/ci.yml:comments that name board-only.sh, .github/workflows/go.yml:Gate a board-only step, .github/workflows/go.yml:comments that name board-only.sh, .github/workflows/macos.yml:Gate a board-only step, .github/workflows/macos.yml:board_only conditions, .github/workflows/macos.yml:comments that name board-only.sh, .github/workflows/build-check.yml:Gate on a change to plugin.json comment, scripts/board-only.sh, tests/board_only_test.sh, tests/ci_gate_cases/head.cases:title of the bare form case, internal/layers/gate_steps_test.go, internal/layers/workflow_jobs_test.go:aggregator table, cmd/swarm/cigate.go:init comment, internal/merge/gate.go:header comment, internal/merge/head.go:headMode comment, docs/reference-merging.md:To turn a queue on, docs/reference-merging.md:CI gate on a release PR, AGENTS.md:scripts layout line]
estimate_lines: 330
---

# Run the Go gate in CI and delete board-only.sh

**Scope:**

Needs gate-board-only-go's cmd/boardonly on main, shard-cmd-swarm-go's workflow reader, and speed-run-delete merged. Line numbers of tests/board_only_test.sh are main 3c7aea7d7's; speed-run-delete moves a few.

Workflows. Job names, the step's `id: gate` and the output `board_only` stay.
- The gate step's run: text becomes this, the same in each of the five gated jobs: ci.yml's shellcheck, test-shard and plugin-validate (:49, :115, :161), go.yml's go-checks-main and go-checks-shard (:64, :193).
    no() { echo "board-only: false ($1)"; echo "board_only=false" >> "${GITHUB_OUTPUT}"; exit 0; }
    [ "${GITHUB_EVENT_NAME}" = pull_request ] || no "a ${GITHUB_EVENT_NAME} run tests everything"
    git worktree add --detach "${RUNNER_TEMP}/gate-base" "${BASE_SHA}" || no "cannot check the base out"
    go build -C "${RUNNER_TEMP}/gate-base" -o "${RUNNER_TEMP}/boardonly" ./cmd/boardonly || no "the base has no gate that builds"
    "${RUNNER_TEMP}/boardonly"
  A base with no Go gate, or one that does not build, now runs everything, where the bash step ran the PR's own copy: no PR is judged by its own gate, so never fall back to the checkout's. `git worktree add` prints `HEAD is now at <commit>`, the log's proof of whose gate ran. Only a pull_request builds, so the merge queue and main pay nothing.
- macos.yml: delete the gate step (:76-85), its `steps.gate.outputs.board_only` conditions (:87-134) and macos-shard's checks: and statuses: permissions. The step runs only when the event is not pull_request (:77), and the gate says false on every such event (scripts/board-only.sh:85), so it never skipped anything. Keep fetch-depth: 0.
- Fix each workflow comment that names board-only.sh, build-check.yml:42 too.

Delete scripts/board-only.sh and tests/board_only_test.sh. Fix what names the script: cmd/swarm/cigate.go:12, internal/merge/gate.go:4, internal/merge/head.go:39, docs/reference-merging.md:1016 and :1681, AGENTS.md:286. Leave scripts/test-map.tsv, which skips a deleted test. templates/ci/board-only.sh stays: `swarm.sh init` ships it to projects whose CI has no swarm binary.

Cases left in tests/board_only_test.sh:
- To internal/layers/gate_steps_test.go, over the real workflow files (:268-389): the gated jobs are exactly the five; each has one gate step, a checkout with fetch-depth: 0 and one pinned setup-go (go.mod, cache: false) before it and none after; every later step's if: has `steps.gate.outputs.board_only != 'true'` as an && part and no ||; only gated jobs have checks: read and statuses: read, so macos-shard has neither; each workflow grants contents: read alone; the gate steps' text is the same in all. Also that no macOS step names steps.gate.
- ci.yml's `test` job passes only on test-shard's success (:383-387): add its row to the aggregator table in internal/layers/workflow_jobs_test.go.
- The step as ci.yml runs it (:405-418), in gate_steps_test.go: take its text from ci.yml and run it under bash -e in a fixture repo. A stub go, written under syscall.ForkLock, builds from the folder -C names: it copies that folder's fixture gate, a few lines of sh that say true for a board/-only diff, to the -o path, and fails when the folder has none. A board-only PR gets board_only=true (:411-412), the one case that fails when the step never runs a gate; a PR that breaks its own gate is judged by the base's; a base with no gate, and one that does not build, run everything though the checkout has a good gate; a push runs everything and never starts go. The version-only release (:413-417) is cmd/boardonly/main_test.go's.
- shellcheck covering board-only.sh (:390-400): goes with the script.

**Done when:**
- `go test ./internal/layers ./internal/boardonly ./internal/merge` passes.
- `git grep -n 'board-only\.sh' -- .github` prints nothing. `git grep -n 'scripts/board-only.sh'` prints nothing outside board/, docs/port-leftovers/, tests/dropped_holds_cases/, testdata/, tests/select_tests_test.sh (a sample path in its fixture repo), scripts/test-map.tsv (comments; bash-tools-out deletes the file) and scripts/publish-release.sh (a comment; release-switch-to-go deletes the file).
- The PR has a table of breaks, each red in tests/board_only_test.sh (run in a copy of the base) and in the Go test: a step after the gate with no board_only condition; the same condition under ||; a gated job without fetch-depth: 0; setup-go after the gate; a gate step whose text differs; `test` passing on a skipped shard; the step running the PR's copy of the gate; a job with no gate given checks: read; a workflow granted more than contents: read.
- Three breaks in Go alone, as the bash step fell back by design: `|| go build -o ... ./cmd/boardonly` from the checkout when the base has no gate; the same when the base's does not build; a step that always says false.
- On the PR's own CI run each gated job's gate step logs `HEAD is now at` the PR's base commit, then `board-only: false (<path> is outside board/)`.
- The step's text taken from ci.yml, run in a scratch clone at a merged board-only PR whose parent has cmd/boardonly (else one made there on main's tip), writes board_only=true with the real go.
- The PR gives each gated job's gate step time from `gh run view --json jobs`, before (0 s) and after, on this PR's run. If one is over 20 s, the PR stops for the lead.
- Each context that `gh api repos/ashourixyz/swarm-dev/rules/branches/main` requires still has a job of that name: build-check, gitleaks, go-checks, macos-tests, plugin-validate, shellcheck, test, zizmor.
