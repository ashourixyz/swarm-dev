---
kind: code
status: blocked
epic: port-reconcile
port: true
depends_on: [merges-only-switch, ci-gate-go-head, review-rounds-go, readers-exit, port-tell]
needs: merges-only-switch: the base-merges check. ci-gate-go-head: ci_gate's head mode. review-rounds-go: the internal/review package.; the epics this one waits on (readers-exit, port-tell): this epic is planned ahead of them, so every story waits until they land
touches: [internal/review/heads.go, internal/review/heads_test.go, internal/review/testdata/heads/]
estimate_lines: 300
easy: false
---

# Go that nothing runs yet: review --head's check of each PR's head, in internal/review

Needs merges-only-switch's base-merges check (internal/merge/mergesonly.go), ci-gate-go-head's head mode (internal/merge/head.go) and review-rounds-go's internal/review package. The prs: split is pr-words-port's Words, taken as a func in its Deps, so this waits on no story of this epic. New internal/review/heads.go, rule for rule from bin/lib/board.sh:3408-3549: Heads(item, want, urls) lists the open PRs of story/<slug> per named repo (stories only), folds a URL under a repo's former owner into the current one (moved_twin, swap_current, repo_now with its per-run cache), refuses a PR left uncovered, reads each head, and for a head past <want> reads base and changed-file count, then takes it only when base_merges_only passes (merges or carried) and ci_gate head is green, giving the accepted list mark_review prints; every refusal and stderr line as bash words it. Every gh read gets its own context.WithTimeout(REVIEW_HEAD_SECONDS, 60 s). Nothing calls it until review-switch. Its unexported package-level names start with its file's stem, so stories sharing the package cannot collide.

**Done when:**
- (1) Go tests with a fake code host cover: the open-PR list read per repo once; a prs: list with brackets, commas, mixed case and leading zeroes compared exactly; a second open PR left uncovered and refused naming the current owner's URL; a former-owner twin folded with one gh repo view per repo; a head equal to <want>; a merges-only head green, carried, red, not finished and unread, each with bash's stderr line; a head that is not merges-only; each read's context carrying a deadline no later than REVIEW_HEAD_SECONDS, and a read past it failing with bash's die line. (2) Each test goes red on a worktree copy without .git with its rule broken; the PR quotes the FAIL lines. (3) Go testdata holds outputs recorded by running the bash on main over the same cases (the PR names the command that recorded them), and the Go tests match them, so no fixture story of this epic is needed first. gofmt -l . prints nothing; go vet ./... and go test ./... pass, the layer checks included.
