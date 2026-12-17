---
kind: code
status: blocked
epic: port-merge-base
risk: high
port: true
depends_on: [pull-forward-go, base-reads-switch, base-fixtures, adapter-group-kill, config-port, readers-exit, port-wait-pr]
needs: pull-forward-go: PullForward, the rules this wires. base-reads-switch: BaseResolved in internal/eventreads, which fills its base-resolved func. base-fixtures: the pulled, nudged and warning fixtures the differential run reads. adapter-group-kill: the group kill on every bounded git and gh call this switch makes live. config-port: the body-fixture pattern.; the epics this one waits on (readers-exit, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/pull_forward.go, cmd/swarm/pull_forward_test.go, bin/ported/_pull-forward, bin/lib/merge.sh:pull_forward, bin/readonly/_pull-forward, tests/readonly/_pull-forward, tests/diff_fixtures_pull_forward.sh, tests/nopy_list.txt:pull_forward_body line, docs/port/exit-codes.tsv:_pull-forward rows, scripts/test-map.tsv:cmd/swarm/pull_forward row]
estimate_lines: 220
easy: false
---

# pull_forward's git step runs in Go; bash keeps the worktree lookup and the tell

Needs PullForward (pull-forward-go), BaseResolved in internal/eventreads (base-reads-switch), base-fixtures' pulled, nudged and warning fixtures, the adapters' group kill, `gh.Host{Group: true}` / `git.Repo{Group: true}` (internal/adapter/gh/gh.go:55-57,138-143; internal/adapter/git/git.go:59-62,115-119) and config-port's body-fixture pattern. Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit, port-wait-pr and the epics before them. risk high: merge runs it on a builder's worktree. P2's port PR for pull_forward's rules (bin/lib/merge.sh:1105-1139). Entry `_pull-forward <worktree> <old> <new> <branch> <base> <fetch wait>` in cmd/swarm/pull_forward.go fills PullForward's base-resolved func from internal/eventreads and prints the `pulled:` line, nothing, or `tell:` then the message for the builder. Each new entry is a file bin/readonly/<name>, with an empty tests/readonly/<name> (bin/swarm.sh:770-778). bash pull_forward keeps its lookup (the story file, its repo through repo_dir, worktree_for: port-next's binary_run lines if it ported them, else bash), passes `${PULL_FORWARD_WAIT}`, and on a `tell:` answer runs `swarm.sh tell <slug> nudge <file>` within PULL_FORWARD_WAIT and prints its `nudged:` or warning line as now. The tell stays bash glue until port-merge, since bridge.go only hands back forms still in bash (cmd/swarm/bridge.go:15-30) and tell is a public command (contradictions). PULL_FORWARD_WAIT keeps its one bash copy. Body fixture pull_forward_body in tests/diff_fixtures_pull_forward.sh runs the entry on a worktree that holds <new> and one it pulls. Its body fixture follows config-port's pattern: on a tree with no marker for the entry it runs nothing, and it drops the entry's output, so the differential run sees no difference and tests/nopy_test.sh sees its starts; the public-command fixtures are the parity proof. docs/port/exit-codes.tsv gains its rows. Repeat merge_pull_forward_test.sh's mutation proofs on the Go. The PR body maps the deleted bash to its Go (P6).

**Done when:**
- tests/merge_pull_forward_test.sh and merge_base_update_wait_test.sh pass as main has them.
- tests/diff_run.sh --base <base> HEAD is clean for tests/diff_fixtures_merge_base.sh and diff_fixtures_pull_forward.sh, and the merge fixtures are clean over ten runs head against head.
- tests/nopy_list.txt has `pull_forward_body python3 awk sed perl curl`, and tests/nopy_test.sh passes.
- bash's pull_forward makes no git call and holds no part of the builder's message.
- The repeated mutation proofs go red on a worktree copy without .git (the porcelain check dropped, the at-old check dropped, the base-resolved wording dropped); the PR quotes the FAIL lines.
- shellcheck and make check pass; gofmt -l . prints nothing; go vet ./..., go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.
