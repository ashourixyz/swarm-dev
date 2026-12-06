---
kind: code
status: blocked
epic: port-wait-pr
port: true
depends_on: [readers-exit]
needs: the epics this one waits on (readers-exit): this epic is planned ahead of them, so every story waits until they land
touches: [internal/watch/reads.go, internal/watch/reads_test.go, internal/watch/testdata, scripts/test-map.tsv:internal/watch/reads*.go row]
estimate_lines: 290
easy: false
---

# Go that nothing runs: one repo's reads for a watch poll

Needs nothing from this epic; merge.PollCache's command form and internal/clock are on main. Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit and the epics before it. In internal/watch: the GraphQL list (WATCH_GRAPHQL's query; the reply decoded to rows `<n> <head> <branch> <age> <mergeable> <runs> <not completed>`; `- -` where the last commit is not the head or its checks pass one page; an error past one page of PRs; no budget line read as an unreadable answer; gh's last stderr line as the reason; a cut at the poll's bound). The REST list (watch_rows: the paginated, newest-updated list through merge.PollCache's command form in-process while the share is on, ages from the local clock, at least 0). A head's check-run counts. The mergeable read through the conditional host, never shared. The `message` a failed read's body gives. Each returns what it found; the loop says and decides.

**Done when:**
- Go tests with recorded gh replies in internal/watch/testdata, each want the bash's rows: a list with a non-story PR, a last commit that is not the head, 101 checks, 101 PRs, a reply with no rateLimit, a REST list read from the poll cache and then from gh, a check-runs error body, mergeable null.
- Each goes red on a worktree copy without .git with one rule broken (the page check, the age floor, a shared mergeable read); the PR quotes the FAIL lines.
- gofmt -l . prints nothing; go vet ./..., go test ./... (internal/layers included) and scripts/select-tests.sh --run pass.
