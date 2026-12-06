---
kind: code
status: blocked
epic: port-wait-pr
port: true
depends_on: [watch-reads-go, watch-heads-go, gh-rate-go, wait-adapters, readers-exit]
needs: watch-reads-go: the GraphQL and REST reads. watch-heads-go: the row rules and watch-seen lines. gh-rate-go: internal/ghrate's Backoff, GraphQLDue and KeepGraphQL. wait-adapters: AgentRunner.Sleep.; the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/watch/loop.go, internal/watch/loop_test.go, internal/watch/epic.go, internal/watch/epic_test.go, scripts/test-map.tsv:internal/watch/loop*.go row]
estimate_lines: 300
easy: false
---

# Go that nothing runs: watch's poll loop

Needs internal/watch's reads (watch-reads-go) and row rules (watch-heads-go), internal/ghrate's Backoff, GraphQLDue and KeepGraphQL (gh-rate-go), and AgentRunner.Sleep (wait-adapters). Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit and the epics before it. In internal/watch, rule for rule from watch_prs. The rules other stories own are functions passed in: the scope, repos, share, queued line, review on head and agent work left (port-next's Go, or watch-arms' arms), the red scan (red-scan-switch's wiring), and the waiting lines (internal/panes' waiting function from watch-prs-binary). Each poll, per repo: the GraphQL list while the budget allows, its budget kept, its failure said once per repo and the REST reads in its place (graphql, rest or both); a failed list said once until it succeeds, and that poll cannot say epic-done. Per row, in bash's order: epic_open, heads, opened (with its pr-opened events line through internal/events), conflict, the red scan (only for the story's own repo, never on a base-merged head), done and queued, check runs (the row's counts, else the REST read, said once per PR), finished, stall. Under HERDR_ENV=1, the waiting lines and watch-seen's waiting lines, rewritten through a temp file and a rename when they change. Then epic-done (epic_unlisted's uncached lists, resolves and said-once keys). Then the pause: the budget's wait unscaled, else Sleep of the scaled poll times RATE_TIMES in bash's `%.3f` form. The red scan's homes are resolved once at the start. A context ends the loop between reads and during the pause.

**Done when:**
- Go tests through fakes, wants recorded from the bash: one poll per output line kind, a GraphQL failure said once over two polls, a failed list blocking epic-done, epic-done after an uncached list, a waiting agent said once and again after it stopped waiting, pauses of 0.600, 1.200 and 2.400 at scale 0.01, a budget wait unscaled, and a context ended mid-pause returning with no watch-seen write after.
- Each goes red on a worktree copy without .git with one rule broken (the said-once key, the row order, the scaled pause's form, the context ignored); the PR quotes the FAIL lines.
- gofmt -l . prints nothing; go vet ./..., go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.
