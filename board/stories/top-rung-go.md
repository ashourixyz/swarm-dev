---
kind: code
status: blocked
epic: port-step-up
port: true
depends_on: [ladder-go, builder-model-go, ladder-fixtures, tell-arms, tell-wire, tell-switch, tell-ladder-fixtures, nopy-expect, readers-exit, port-story, port-close]
needs: ladder-go: Rank and Next; builder-model-go: BuilderModel; ladder-fixtures: fx_ladder_reads and fx_top_rung_body; tell-arms: the arm this replaces; tell-wire and tell-switch: cmd/swarm/tell.go's TopRung fill, live; tell-ladder-fixtures: the differential cover; nopy-expect: FX_EXPECT; the epics this one waits on (readers-exit, port-story, port-close): this epic is planned ahead of them, so every story waits until they land
touches: [internal/ladder/toprung.go, internal/ladder/toprung_test.go, cmd/swarm/top_rung.go, bin/ported/_top-rung, bin/lib/lifecycle.sh:top_rung, bin/swarm.sh:_top-rung arm, cmd/swarm/tell.go:TopRung fill, tests/nopy_list.txt:top_rung_body line, tests/speed_list.txt:ladder_reads line, docs/port/exit-codes.tsv:_top-rung rows, scripts/test-map.tsv:cmd/swarm/top_rung row]
estimate_lines: 160
easy: false
---

# The top-rung check is Go, and tell calls it directly

Needs ladder-go's Rank and Next, builder-model-go's BuilderModel, and ladder-fixtures' fx_ladder_reads and fx_top_rung_body. From other epics: tell-arms' `_top-rung` arm, which this replaces; tell-wire's TopRung fill in cmd/swarm/tell.go; tell-switch (tell_agent, top_rung's last bash caller, gone); tell-ladder-fixtures; nopy-expect. internal/ladder gains toprung.go: TopRung (top_rung, bin/lib/lifecycle.sh:912-917): the ladder set, the build's model ranked, and no Next above it. Entry `_top-rung <slug>` in cmd/swarm/top_rung.go, with its marker, in place of the dispatch arm (exit 0 or 1); it stays read-only through bin/readonly/_top-rung, where tell-arms put it. tell.go's TopRung fill (cmd/swarm/tell.go:640-642) calls ladder.TopRung. Bash top_rung and the arm go. fx_top_rung_body's nopy line names python3, awk, sed, perl and curl, and fx_ladder_reads goes on tests/speed_list.txt.

**Done when:**
- (1) go test ./internal/ladder/ passes with TopRung's cases recorded from the bash: below, at and above the top (fable on sonnet,opus), the ladder empty, an unranked model. (2) tests/ladder_top_rung_test.sh and tell_arms_test.sh pass; tests/diff_run.sh --base <base> <head> is clean on fx_ladder_reads, fx_top_rung_body and tell-ladder-fixtures' fixtures; tests/nopy_test.sh passes with the new line; the speed job's log has a ladder_reads row within its bounds. (3) On a worktree copy without .git each goes red: TopRung true for an unranked model, and true with the ladder empty (fx_ladder_reads). The PR quotes the hunks or FAIL lines. (4) top_rung has no definition under bin/, and bin/swarm.sh has no `_top-rung` arm. gofmt -l . prints nothing; go vet ./..., go test ./... (internal/layers included), shellcheck and scripts/select-tests.sh --run pass.
