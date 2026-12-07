---
kind: code
status: blocked
epic: port-close
risk: high
port: true
depends_on: [finished-binary, readers-exit, port-agent-starts]
needs: finished-binary: stdin on iface.GitCall; the epics this one waits on (readers-exit, port-agent-starts): this epic is planned ahead of them, so every story waits until they land
touches: [internal/unpushed/unpushed.go, internal/unpushed/unpushed_test.go, scripts/test-map.tsv:internal/unpushed row]
estimate_lines: 260
easy: false
---

# Go that nothing runs yet: unpushed_work, the check that keeps work origin lacks

Needs finished-binary's stdin on iface.GitCall. risk high: this check is what stops a close from deleting work no one pushed. New rules package internal/unpushed, rule for rule from lifecycle.sh:630-677: Unpushed(src, wt, slug), with the repo dir and worktree path resolved by its caller (close-clear-wire), so this reads no front matter and needs no worktree_for; UnpushedCount and MissingHeads. Tips from story/<slug> and the worktree's HEAD; status --porcelain --untracked-files=all with ignored files left out; origin's heads from ls-remote, never remote-tracking refs; the count through cat-file --batch-check and rev-list --count --stdin; a fetch of every branch the clone lacks, then a second count, and no fetch when the clone is current and nothing counts; each message. Every git call has Bound UNPUSHED_GIT_SECONDS (120 s). A git failure, an unreadable worktree, or a call cut at its bound fails closed: it prints its message and reports work kept, never nothing unpushed.

**Done when:**
- (1) go test ./internal/unpushed/ passes with cases from the bash's recorded outputs on real git repos in a temp dir: nothing unpushed; a commit on story/<slug> only; a commit on the worktree's HEAD only (detached); uncommitted and untracked files, an ignored file not counted; a commit reached by a branch the clone lacks (fetched, then 0); a stale remote-tracking ref for a branch origin deleted (counted as unpushed); a current clone with nothing unpushed (no fetch runs); a worktree git cannot read; rev-list failing; ls-remote failing; the fetch failing; a call cut at its bound. (2) On a worktree copy without .git, each goes red: origin's remote-tracking refs read in place of ls-remote; the refetch skipped; a git failure reported as nothing unpushed. The PR quotes the FAIL lines. (3) gofmt, go vet and go test ./internal/layers/ pass.
