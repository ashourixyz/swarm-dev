---
kind: code
status: blocked
epic: port-merge-base
risk: high
port: true
depends_on: [readers-exit, port-wait-pr]
needs: the epics this one waits on (readers-exit, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [internal/merge/unioncommit.go, internal/merge/unioncommit_test.go]
estimate_lines: 200
easy: false
---

# Go that nothing runs: merge signs its own merge of the base and pushes it to the PR's branch

Needs nothing. Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit, port-wait-pr and the epics before them. risk high: it pushes a signed commit to a PR's branch. internal/merge/unioncommit.go, rule for rule from base_union's commit and push (bin/lib/merge.sh:916-925). UnionCommit takes the clone, a tree, <head>, the base tip, the message and the trailers the caller passes (bash's brief_trailers, so no second copy), the sign wait and the branch: commit-tree -S (whatever sign_commits says) with parents <head> and the base tip, inside the sign wait; then a plain push, never a forced one, to origin's <branch>, whose timeout says the commit may yet land. It gives the new commit, or why on one line, in the bash's words. git through Repo.Run.

**Done when:**
- Go tests on a local bare origin, signing with a stub gpg the test writes into its temp dir, as tests/merge_base_moved_test.sh signs: a commit pushed, with its parents, message, trailers and signature checked; a signing past its wait; a push refused; a push past its wait (the may-yet-land text).
- Each goes red on a worktree copy without .git with one rule broken (-S dropped, a forced push, the parents swapped); the PR quotes the FAIL lines.
- gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
