---
kind: code
status: blocked
epic: after-ports-tidy
risk: high
depends_on: [stage3-exit]
needs: "stage3-exit: the last port patch is cut, so nothing here merges before it (HLD:484; docs/reference-merging.md:1721)"
touches: ["internal/reconcile/reads.go:Batch", "internal/reconcile/reads.go:readsFields", "internal/reconcile/reads.go:add", "internal/reconcile/ends.go", "internal/reconcile/ends_test.go", "internal/tidy/ends.go", "internal/tidy/ends_test.go", "internal/tidy/tidy.go:list", "cmd/swarm/reconcile.go:run", "tests/reconcile_pr_ends_test.sh", "scripts/test-map.tsv", "docs/reference-lead.md:swarm.sh reconcile pr-ends.tsv", "scripts/allow/stage-<n>/tidy-pr-ends.md"]
estimate_lines: 250
easy: false
---

# reconcile records the ended PR of each board/* and release/v* worktree branch in .swarm/pr-ends.tsv

Needs stage3-exit: the last port patch is cut, since a merged feature blocks every patch until the next minor (docs/reference-merging.md:1721, HLD:484).

This is the production writer of the merged-or-closed record that tidy-ended-trees reads.
The shared poll read holds only open story/* PRs (internal/watch/reads.go:35), so it cannot say whether a board or release PR ended.
The writer is reconcile: the drive's tick runs it first (cmd/swarm/drive.go:157), and merge runs it after each merge (internal/merge/after.go:278).

It is `risk: high`. Its aliases ride in reconcile's one GraphQL call per repo (internal/reconcile/reads.go:256-260), which every merge's after step and every drive tick run.
A bad alias fails that whole call, and every story PR and branch in it is then read one gh call at a time (PRState, BranchMerged).

The writer:
- reconcile lists the project's worktrees with `git worktree list --porcelain`, under a bound (as reconcile's other git calls are bounded). A failed, timed-out or cut-short list skips the new aliases and leaves pr-ends.tsv as it was, and the rest of reconcile runs as before. The temp-file-and-rename write is held by reconcile's own lock against a second reconcile. read by the parse internal/tidy/tidy.go:321-366 `list` uses: folders right under `<repo>-wt/`, through any symlink in the way. Export that parse from internal/tidy as a pure function and call it, rather than copy it. With no `<repo>-wt/` folder it runs no git call.
- Each worktree on a branch `board/<name>` or `release/v<rest>` gets one alias in the project repo's batch call: the newest PR on that head branch in any state, `pullRequests(headRefName: "<branch>", first: 1, orderBy: {field: CREATED_AT, direction: DESC}) { nodes { url state headRefOid } }`.
- Only a branch whose name is letters, digits, `.`, `_`, `-` and its one `/` is asked. Any other name gets no alias, so no name can break the query's string.
- Each alias is named by its index (`e0`, `e1`, ...), never from the branch name. Today's scheme only swaps `-` for `_` (reads.go:246), so `/` and `.` would stay in the alias, and GraphQL refuses both.
- `add` (reads.go:281) reads the `e` aliases into the rows, and never as a PR or a story branch.
- Batch drops a repo with one PR to read and no branch (reads.go:222). A repo with an end to ask is always read, so a run with no story to read still makes the one call while such a worktree exists.
- reconcile then writes `.swarm/pr-ends.tsv` whole, through a temp file and a rename. It holds one row for each asked branch whose newest PR is MERGED or CLOSED: branch, state, url and headRefOid, tab-separated, with no time column. A branch whose newest PR is OPEN, or that has none, gets no row.
- A call that fails, is cut short or hits the rate limit leaves the file as it was, and so does an answer that leaves any `e` alias null. None of these fails any other part of reconcile.
- With no such worktree there is no alias and no extra call, and the file is left as it was. It is never created empty.
- Rows are keyed by branch and never by folder, because story slugs start with release- too (board/stories/release-gate-read-pages.md).

The row's type, its line form and its reader go in one file, internal/tidy/ends.go, so the writer and tidy share one parse.
reconcile's writer (internal/reconcile/ends.go) imports internal/tidy for them, and never the other way: internal/tidy imports only base, boardstate, clock, frontmatter, graph and iface, which reconcile has already, while internal/reconcile pulls in internal/merge and internal/release (go list -deps).
The reader reads a row only when it has exactly four fields, a branch `board/*` or `release/v*`, a state MERGED or CLOSED and a head of 40 hex digits.
It gives any other row whose branch field is such a branch as unreadable under that branch, and drops the rest.
A file that cannot be read is an error the caller names.

Cost: when the run already reads the project's repo, the aliases ride in that call and cost nothing more.
Otherwise it is one GraphQL call per reconcile run while such a worktree exists.
.swarm/gh-calls.tsv logs it under whichever command ran reconcile, as it logs reconcile's own reads (HLD:373). The PR body says which case each run in its tests hit.

Docs: one paragraph in docs/reference-lead.md's **`swarm.sh reconcile`** block (:1507): what `.swarm/pr-ends.tsv` holds, when reconcile writes it and leaves it, and that tidy reads it.

diff-run: the new `git worktree list --porcelain` call and the new aliases change the call logs of the reconcile fixtures (tests/diff_fixtures_reconcile.sh, tests/diff_fixtures_reconcile_body.sh) that have a `<repo>-wt/` folder.
Add scripts/allow/stage-<n>/tidy-pr-ends.md naming each changed line, with n read from scripts/stage-from.txt at build time.

**Done when:**
- A Go test: a `git worktree list` that fails, or one cut off by its bound, gives no pr-ends aliases in the query, leaves pr-ends.tsv byte for byte as it was, and fails nothing else in reconcile.
- A Go test of reconcile's read (internal/reconcile/ends_test.go) gets gh answers for board/x (MERGED, head H), release/v1.2.3 (CLOSED), board/scope-a.b-c (OPEN) and a story branch. It writes pr-ends.tsv with exactly two rows, board/x and release/v1.2.3, each with its state, url and head, and none for board/scope-a.b-c or the story. The query it captured names its aliases e0, e1 and e2, and no alias holds `/` or `.`.
- A call that fails, one cut short, one rate-limited and one whose answer leaves an `e` alias null each leave an existing pr-ends.tsv byte for byte. In the null case the story reads in the same answer come out as they do today.
- A board/* branch with no worktree under `<repo>-wt/` is not in the query, and neither is one whose name holds a character outside the set.
- A run with a _board-x worktree and no story PR to read makes exactly one gh call and writes board/x's row.
- A run with no board/* or release/v* worktree makes the same gh calls as before this change, and leaves pr-ends.tsv as it was, or absent when it was absent. With no `<repo>-wt/` folder it runs no `git worktree list`.
- The reader's Go test (internal/tidy/ends_test.go) gives a row with three fields, five fields, a short head, an empty head or the state OPEN as unreadable under its branch, and a good row as written.
- tests/reconcile_pr_ends_test.sh runs `swarm.sh reconcile` in a fixture project with a _board-x worktree and a gh stub, and finds board/x's row. With the stub's MERGED answer changed to OPEN, it finds none.
- Every existing reconcile test passes. The diff run passes with the allow entry, and each line the entry names is the new git call or the new aliases.
- Each new test goes red with its rule broken, proved in a worktree copy without .git, and the PR quotes the FAIL lines. Asking for story/ branches only turns the first case and the shell case red. Building the alias from the branch name turns the first case red.
- `gofmt -l .` prints nothing. go vet ./..., errcheck, go test ./..., the layer checks and scripts/select-tests.sh --run pass.
