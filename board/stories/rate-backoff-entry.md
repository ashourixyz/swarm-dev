---
kind: code
status: blocked
epic: port-wait-pr
port: true
depends_on: [gh-rate-go, watch-arms, wait-pr-diff-fixtures, watch-diff-fixtures, readers-exit]
needs: gh-rate-go: internal/ghrate.Backoff. watch-arms: bin/swarm.sh's READ_ONLY_COMMANDS and tests/events_test.sh's RO_EXPECTED, which both edit. wait-pr-diff-fixtures and watch-diff-fixtures: the fixtures the done_when runs.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [cmd/swarm/rate_backoff.go, cmd/swarm/rate_backoff_test.go, bin/ported/_rate-backoff, bin/lib/merge.sh:rate_backoff, bin/swarm.sh:READ_ONLY_COMMANDS, tests/events_test.sh:RO_EXPECTED, tests/diff_fixtures_gh_rate.sh, tests/nopy_list.txt:fx_rate_backoff_body line, tests/speed_list.txt:rate_backoff line, docs/port/exit-codes.tsv:_rate-backoff row, scripts/test-map.tsv:cmd/swarm/rate_backoff row]
estimate_lines: 220
easy: false
---

# bash's rate_backoff runs the binary's _rate-backoff

Needs internal/ghrate's Backoff (gh-rate-go), READ_ONLY_COMMANDS and RO_EXPECTED as watch-arms leaves them, and the wait-pr and watch fixtures (wait-pr-diff-fixtures, watch-diff-fixtures). Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit and the epics before it. wait --lead (bin/lib/lifecycle.sh:wait_lead) calls rate_backoff and stays bash until port-lead-wait, so P3 gives it the binary. Entry `_rate-backoff <loop> [graphql|rest|both] [<said reset>]` in cmd/swarm/rate_backoff.go, marker bin/ported/_rate-backoff. It prints `<times> <wait> <said reset>` and the once-said stderr line. bash's rate_backoff becomes one binary_run call that sets RATE_TIMES, RATE_WAIT and RATE_SAID from it, so each loop still says a wait once; wait_pr and watch_prs take it the same way until their switches. A run that fails is one interval and no wait, as an unreadable file is. It writes nothing, so it joins READ_ONLY_COMMANDS and RO_EXPECTED. A test that sources bin/lib and reaches rate_backoff gets binary_run's frame as lib-tests-frame gave others; the PR names each. Fixtures in tests/diff_fixtures_gh_rate.sh. The nopy line names a body fixture, fx_rate_backoff_body, that runs `$SWARMDEV_BIN _rate-backoff` directly with the frame's variables set, since the frame still starts awk (bin/swarm.sh:120) until port-frame. On a tree with no bin/ported/_rate-backoff it runs nothing, so both trees match, as bg-running-binary's fx_bg_running_body does. A speed_list line runs it through swarm.sh.

**Done when:**
- tests/gh_rate_backoff_test.sh and tests/gh_graphql_polls_test.sh pass as main has them.
- tests/diff_run.sh --base <base> HEAD is clean for tests/diff_fixtures_gh_rate.sh, diff_fixtures_wait_pr.sh and diff_fixtures_watch.sh.
- tests/nopy_test.sh passes with fx_rate_backoff_body naming python3, awk, sed, perl and curl, and fails on a worktree copy whose _rate-backoff starts awk; the PR quotes the FAIL line.
- On a worktree copy without .git where the said reset is not handed back, gh_rate_backoff_test.sh's said-once check goes red; the PR quotes it.
- tests/events_test.sh passes; gofmt -l . prints nothing; go vet ./..., go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.
