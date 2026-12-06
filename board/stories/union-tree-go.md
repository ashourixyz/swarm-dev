---
kind: code
status: blocked
epic: port-merge-base
risk: high
port: true
depends_on: [finished-binary, readers-exit, port-wait-pr]
needs: finished-binary: Repo.Run's stdin, which hash-object -w --stdin reads.; the epics this one waits on (readers-exit, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [internal/merge/uniontree.go, internal/merge/uniontree_test.go]
estimate_lines: 280
easy: false
---

# Go that nothing runs: merge's merged tree of a PR's head and its base, with each list-file conflict resolved

Needs Repo.Run's stdin (finished-binary). Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit, port-wait-pr and the epics before them. risk high: it decides what merge's own merge commit holds. internal/merge/uniontree.go, rule for rule from base_union's tree step (bin/lib/merge.sh:876-915). UnionTree takes the clone, <head>, the fetched base tip, the list-file test and the hunk resolver as funcs (the switch passes listfile.Is from cmd/swarm, as internal/merge may not import internal/listfile, and UnionHunks), so it waits on no story of this epic. git merge-tree --write-tree with diff3 must exit 1 with a tree; each conflicted file must pass the list-file test, with three 100644 versions, only content conflicts, no version holding a marker-like line, and a merged blob ending in a newline. Each is resolved into a temp index (GIT_INDEX_FILE through Repo.Run's Env) read from the merged tree; the resolved file reaches hash-object -w --stdin through Repo.Run's stdin; then write-tree. It gives the tree and the files, or why on one line, in the bash's words. The temp folder goes on every return.

**Done when:**
- Go tests on local repos with real conflicts, a stub resolver and a stub list-file test, wants recorded from the bash: a list-file conflict resolved into a tree whose file holds ours then theirs; each refusal: no conflict, a conflict in another file, a mode change, a delete conflict, a marker-like line in a version, a blob with no final newline, a resolver stop. After each, the temp folder is gone.
- Each goes red on a worktree copy without .git with one rule broken (the list-file test skipped, the mode check dropped, the final-newline check dropped); the PR quotes the FAIL lines.
- gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
