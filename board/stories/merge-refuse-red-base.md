---
kind: code
status: blocked
epic: port-merge
risk: high
fix: true
depends_on: [merge-switch, merge-run-go, ci-gate-switch, readers-exit, port-merge-base, port-reconcile, port-release, port-wait-pr]
needs: merge-switch: merge in Go, its entry and wiring. merge-run-go: Run's order. ci-gate-switch: ci_gate base's Go.; the epics this one waits on (readers-exit, port-merge-base, port-reconcile, port-release, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [internal/merge/redbase.go, internal/merge/redbase_test.go, internal/merge/run.go:red base step, cmd/swarm/merge.go:red base wiring, tests/merge_test.sh:red base cases, tests/diff_fixtures_merge_routes.sh:fx_merge_red_base, scripts/allow/stage-3/merge-refuse-red-base.md, docs/reference-merging.md:red base item]
estimate_lines: 230
easy: false
---

# Refuse a story PR's merge while its base's head is red, except a fix-main story's PR

Needs merge-switch (merge in Go: the entry and its wiring), merge-run-go (Run's order, where the step goes) and ci-gate-switch (ci_gate base's Go, the one copy of the rule for a base's head). From the v0.31.0 retro (2026-11-17): swarm.sh merge has no check that the base is green, so a review agent can merge onto a red main. Folded into the v0.32 port (HLD:317-326); its own story after merge's port (P7). As the story asks (board/stories/merge-refuse-red-base.md:12), the check reads the base's head live, not the swarm's red-main record, so a red the swarm never logged is caught and an old red record does not hold a green base. On the story route, after the head check and before the lock, merge reads the base's head SHA once under its time bound (the PR names the read), and its checks with ci_gate base's Go. Red (exit 1) refuses: the line (exact text in the PR) names the base, the head's 7 characters and its red checks, and says the PR merges once the base is green or a fix-main-<sha7> story lands. Pending or no checks (exit 2) and green pass. A read that fails refuses `cannot tell whether <base> is green at <s7>: <why>; run swarm.sh merge again`. A fix-main-<sha7> story's PR merges over a red base. --board, --release and --lead are not refused, as the story names story PRs. Each refusal exits 1 with no hold field. internal/merge/redbase.go holds the rule; Run gains the step, and cmd/swarm/merge.go wires the read. The step adds reads to every story-route merge, so every story-route fixture's calls change: the allow entry scripts/allow/stage-3/merge-refuse-red-base.md names each one by its exact lines (P14), with the new fixture fx_merge_red_base in tests/diff_fixtures_merge_routes.sh. docs/reference-merging.md gains the rule as its own list item.

**Done when:**
- New cases in tests/merge_test.sh: a story PR over a red base with no main-red in events.tsv is refused with the line, exit 1 and no pr merge; a main-red record over a base now green merges; a pending base merges; an unreadable base read refuses with its line; a fix-main-<sha7> story's PR merges over the red; a --board PR merges over the red.
- The first case goes red on a worktree copy without .git with the step removed, and the fix-main case with its exception removed; the PR quotes the FAIL lines.
- tests/diff_run.sh --base <the tree before> HEAD differs only by the allow entry's lines; every other merge fixture is clean.
- docs/reference-merging.md states the rule; gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass. scripts/select-tests.sh --run passes.
- It keeps merge-red-base-bash's behaviour (issue 2034): that story's tests/merge_test.sh red base cases pass unchanged, and the bash's recorded output this port matches is taken after that story merged.
- It keeps red-base-required-only's behaviour: only a red check the base requires (ci_gate required's Go, every check when it requires none) refuses, the line names only those checks, a head red only on checks the base does not require merges, and a red head whose required checks cannot be read refuses with a `cannot tell whether` line. That story's tests/merge_test.sh red base cases pass unchanged, and the bash's recorded output this port matches is taken after that story merged.
