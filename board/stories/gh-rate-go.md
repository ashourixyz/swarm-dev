---
kind: code
status: blocked
epic: port-wait-pr
port: true
depends_on: [readers-exit, ghrate-budget-read]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/ghrate/ghrate.go, internal/ghrate/ghrate_test.go, internal/ghrate/testdata, scripts/test-map.tsv:internal/ghrate row]
estimate_lines: 290
easy: false
---

# Go that nothing runs: GitHub's budget file and the poll loops' back-off

Needs nothing. Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit and the epics before it. New rules package internal/ghrate, rule for rule from bin/lib/merge.sh: rate_lines, rate_parse (base 10), rate_spent, rate_utc, rate_backoff with its `both` arm and its said-once reset (state the caller holds), rate_keep_graphql (REST line kept, a temp file renamed over, nothing written when unchanged or unparsable), poll_graphql_due (said once until no longer spent) and rate_reset (`gh api rate_limit` through CodeHost under the caller's bound; nothing on a cut or a budget left). The thresholds (20, 10 and 2 percent; times 2 and 4; slack 5 s) and both stderr lines word for word. Time through clock.Real. It reads .swarm/gh-rate while the gh shim (bash) writes the REST line beside it, so it writes the same format and never half a file (P4). port-lead-wait reuses this package for wait --lead.

Re-read note (gh-budget, https://github.com/ashourixyz/swarm-dev/pull/2049): internal/ghrate will already exist, with budget.go's Read (ghrate-budget-read) and a scripts/test-map.tsv row. This story adds ghrate.go beside it, reuses Read for rate_reset, and extends that row rather than adding one. internal/merge/queued_rate.go keeps a second copy of the reset read, since a protected package may not import internal/ghrate.

**Done when:**
- Go tests over fixture gh-rate files give bash's RATE_TIMES, RATE_WAIT and stderr: missing, unparsable, a reset passed, under 20, 10 and 2 percent, GraphQL nearly spent with REST low (the sooner reset wins), `both`, and a second call on one reset saying nothing. The wants are recorded from the bash in internal/ghrate/testdata, with the commands in the PR.
- KeepGraphQL writes the REST line then the graphql line, leaves an unchanged file untouched, and drops a bad reading.
- Each test goes red on a worktree copy without .git with one threshold changed or the said-once state dropped; the PR quotes the FAIL lines.
- gofmt -l . prints nothing; go vet ./..., go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.
