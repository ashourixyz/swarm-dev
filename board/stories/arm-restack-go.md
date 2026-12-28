---
kind: code
status: ready
epic: port-frame
port: true
risk: high
depends_on: []
touches: [cmd/swarm/reconcile_arms.go:restack-children, cmd/swarm/reconcile.go:restack call, internal/restack/, bin/swarm.sh:dispatch _restack-children, bin/lib/lifecycle.sh:restack_children, bin/lib/lifecycle.sh:stacked_pr, bin/lib/lifecycle.sh:restack_nudge, "tests/diff_fixtures_restack.sh:arm-restack-go cases", "tests/nopy_list.txt:arm-restack-go cases", "tests/readonly/_restack-children:arm-restack-go cases", "tests/reconcile_arms_test.sh:arm-restack-go cases", "tests/swarm_commands.sh:arm-restack-go cases", tests/diff_fixtures_builder_state.sh:arm-restack-go cases]
estimate_lines: 280
easy: false
---

# Reconcile tells stacked children their parent merged in process, with no bash arm

`_restack-children` (cmd/swarm/reconcile_arms.go:12, from reconcile.go:251) runs bash's restack_children (bin/lib/lifecycle.sh:352) and stacked_pr (:310). Port the rules: which stories are children, the open PR each has on the parent's branch, a child already told of this PR skipped, the lead line when there is no builder, the base cannot be read or the nudge cannot be written, the parent's branch recorded in .swarm/stack/<child> before the tell, a tell that failed or was replaced counting as not told, and one line per child. The tell stays in the background of a group of its own, so a refusal fails only that tell. risk: high, as the merge guard reads .swarm/stack.

Constraints: every line, exit code, file, log line and call order stays as the bash gives it, on success and on each failure: the Go does what the arm does, in process, with no bash start. A read the bash bounds keeps its bound. The arm, and each bash function only it used, are deleted in the same PR, so each rule keeps one implementation. A bash function another bash caller still uses stays, and the PR names that caller. Line numbers are from the v0.49.1 tree. When the build needs a file outside `touches`, the PR says so and the lead adds it.

Filed on 2026-12-27 from stage3-exit's step 4 record: no story named this arm, and frame-go-wire stops on any bash arm still live.

**Done when:**
- (1) `_restack-children` is gone from dispatch, and no Go file names it. (2) The differential fixtures that reach the arm are clean against the base, with one added for each path none reached. (3) On a worktree copy without .git, each rule named above, broken in the Go, turns a test red; the PR quotes the FAIL lines. (4) gofmt -l . prints nothing; go vet ./..., errcheck, go test ./... and scripts/select-tests.sh --run pass.
