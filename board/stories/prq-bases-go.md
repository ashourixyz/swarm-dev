---
kind: code
status: blocked
epic: port-lead-queue-prs
port: true
depends_on: [prq-open-prs-go, ci-gate-go-rules, foundation-exit, port-next]
needs: prq-open-prs-go: Nwo and the run's memory (run.go). ci-gate-go-rules: internal/merge's base mode.; the epics this one waits on (foundation-exit, port-next): this epic is planned ahead of them, so every story waits until they land
touches: [internal/prqueue/bases.go, internal/prqueue/bases_test.go, internal/prqueue/testdata/bases/]
estimate_lines: 290
easy: false
---

# Go that nothing runs yet: each repo's base and its CI, for the main-red: lines

Needs prq-open-prs-go (Nwo and the run's memory) and ci-gate-go-rules (internal/merge's base mode). bases.go, rule for rule from bin/lib/lifecycle.sh:3323-3439: Base (the memory's entry, else the first base_branches entry matching-refs lists as a whole name, else default_branch, within BASE_HEAD_WAIT, refusing a name git refuses), Bases (the project's repo and the memory's repos, then each red main's from the red_mains rows bash passes in; the head within BASE_HEAD_WAIT and ci_gate base within BASE_CI_WAIT; every keep rule for an unread head, an unread CI, a red head rerunning, the green recheck after 7200 s, pending for a green rerun; lines of an unnamed repo or an unresolved base kept; the repo lowercased; clear_red_main on a concluded head of a red base) and the base warnings once at the third failed pass. BASE_HEAD_WAIT, BASE_CI_WAIT and the warn count are parameters: bash keeps them (bin/lib/merge.sh:29,43). red_names_only with ci_data, and clear_red_main, are funcs. It prints nothing but the memory handed back. Every gh call has the same arguments, in the same order, as the bash makes it, since the differential run compares the calls (tests/diff_run.sh:126-129). Go testdata records the bash's outputs.

**Done when:**
- (1) Go tests with fakes: each keep rule, a recheck past 7200 s, a red head read red again keeping its line, a repo gh could not name keeping every line, a clear on a concluded red base and none on pending, the third failure's warning once, the memory's LEAD_BASE_OF and LEAD_BASE_FAILS handed back. (2) Each goes red on a worktree copy without .git with its rule broken; the PR quotes the FAIL lines. (3) gofmt -l . prints nothing; go vet ./... and go test ./... pass, the layer checks included; scripts/select-tests.sh --run passes.
