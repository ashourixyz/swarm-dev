---
kind: code
status: blocked
epic: port-reconcile
port: true
depends_on: [base-port, readers-exit, port-tell]
needs: base-port: RepoDir.; the epics this one waits on (readers-exit, port-tell): this epic is planned ahead of them, so every story waits until they land
touches: [internal/reconcile/reads.go, internal/reconcile/reads_test.go, internal/reconcile/testdata/reads/]
estimate_lines: 300
easy: false
---

# Go that nothing runs yet: reconcile's batched PR reads, in internal/reconcile

Needs base-port's RepoDir. New internal/reconcile/reads.go, rule for rule from bin/lib/board.sh:3656-3831: PRKey; RepoNWO (an origin URL parsed, else gh repo view); Reads (reconcile_reads: the PRs of items in review and of ready or held stories, and the branch story/<slug> of a story with its build in place, one origin read per repo); Batch (pr_batch: one graphql query per repo or per PR_BATCH_MAX 50 reads, the query text as bash builds it, a repo with one PR left to PRState); the answer parsed as PR_BATCH_PY parses it, a merged PR's URL naming its repo as it is now; PRState from the batch, else gh pr view. It reads the board through the store and takes port-next's worktree_for as a func (the lead names its slug, contradictions). A gh call that exits non-zero with a non-empty answer is still read, as pr_batch_read does (bin/lib/board.sh:3725): its resolved aliases kept, a null alias left to PRState alone. Every gh call gets its own context from context.WithTimeout(RECONCILE_READ_WAIT, 60 s, reconcile-read-bounds' value) made in the function that calls the code host, since CodeHost.Run sets no deadline of its own (internal/adapter/gh/gh.go:30). Its unexported package-level names start with its file's stem, so stories sharing the package cannot collide.

**Done when:**
- (1) Go tests with a fake code host cover: the reads for review, ready and held items and for a branch; one origin read per repo; the graphql query text for PRs and branches equal to the bash's, byte for byte, for 1, 2 and 51 reads in one repo; a single-PR repo left out of the batch; an answer with a null alias, an open count above 0, a merged PR under a moved repo; a non-zero gh with a partial answer keeping its resolved PRs and sending the null one to gh pr view; a non-zero gh with no answer adding nothing; PRState from the batch and from gh pr view; each gh call's context carrying a deadline no later than RECONCILE_READ_WAIT, and a cancelled one read as unread. (2) Each goes red on a worktree copy without .git with its rule broken; the PR quotes the FAIL lines. (3) Go testdata holds outputs recorded by running the bash on main over the same cases (the PR names the command that recorded them), and the Go tests match them, so no fixture story of this epic is needed first. gofmt -l . prints nothing; go vet ./... and go test ./... pass, the layer checks included.
