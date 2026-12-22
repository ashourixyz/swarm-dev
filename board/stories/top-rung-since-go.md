---
kind: code
status: blocked
epic: port-step-up
port: true
depends_on: [step-up-tests-outside, ladder-fixtures, red-scan-reads-go, tell-arms, tell-wire, tell-switch, tell-ladder-fixtures, nopy-expect, readers-exit, port-story, port-close]
needs: step-up-tests-outside: fixture_reads off top_rung_since; ladder-fixtures: fx_ladder_reads and fx_top_rung_since_body; red-scan-reads-go: internal/eventreads' BuildStarted; tell-arms: the arm this replaces; tell-wire and tell-switch: cmd/swarm/tell.go's TopRungSince fill, live; tell-ladder-fixtures: the differential cover; nopy-expect: FX_EXPECT; the epics this one waits on (readers-exit, port-story, port-close): this epic is planned ahead of them, so every story waits until they land
touches: [internal/eventreads/toprung.go, internal/eventreads/toprung_test.go, cmd/swarm/top_rung_since.go, bin/ported/_top-rung-since, bin/lib/lifecycle.sh:top_rung_since, bin/swarm.sh:_top-rung-since arm, cmd/swarm/tell.go:TopRungSince fill, tests/nopy_list.txt:top_rung_since_body line, tests/speed_list.txt:top_rung_since_body line, docs/port/exit-codes.tsv:_top-rung-since rows, scripts/test-map.tsv:cmd/swarm/top_rung_since row]
estimate_lines: 150
easy: false
---

# top_rung_since is Go, and tell calls it directly

Needs step-up-tests-outside's fixture_reads, which no longer calls top_rung_since, and ladder-fixtures' fx_ladder_reads and fx_top_rung_since_body. From other epics: red-scan-reads-go's internal/eventreads (BuildStarted, internal/eventreads/eventreads.go:47); tell-arms' `_top-rung-since` arm, which this replaces; tell-wire's TopRungSince fill in cmd/swarm/tell.go; tell-switch (top_rung_since's last bash caller gone); tell-ladder-fixtures; nopy-expect. internal/eventreads gains toprung.go: TopRungSince (top_rung_since, bin/lib/lifecycle.sh:921-925): the newer of BuildStarted and an ok reset* line of the slug, reset:held included, each outcome read without its tail. Entry `_top-rung-since <slug>` in cmd/swarm/top_rung_since.go, with its marker, in place of the arm; it stays read-only through bin/readonly/_top-rung-since. tell.go's fill (cmd/swarm/tell.go:644-647) calls eventreads.TopRungSince. Bash top_rung_since and the arm go. fx_top_rung_since_body's nopy line names python3, awk, sed, perl and curl, and its name goes on tests/speed_list.txt.

**Done when:**
- (1) go test ./internal/eventreads/ passes with cases recorded from the bash: a reset after the build started, one before, a reset:held, a tailed outcome, none. (2) tests/events_tail_lead_test.sh, ladder_top_rung_test.sh and tell_arms_test.sh pass; tests/diff_run.sh --base <base> <head> is clean on fx_ladder_reads, fx_top_rung_since_body and tell-ladder-fixtures' fixtures; tests/nopy_test.sh passes with the new line; the speed job's log has its row within its bounds. (3) On a worktree copy without .git each goes red: the reset ignored (ladder_top_rung_test.sh), a tailed outcome misread (events_tail_lead_test.sh). The PR quotes the FAIL lines. (4) top_rung_since has no definition under bin/, and bin/swarm.sh has no `_top-rung-since` arm. gofmt -l . prints nothing; go vet ./..., go test ./... (internal/layers included), shellcheck and scripts/select-tests.sh --run pass.
