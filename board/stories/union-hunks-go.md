---
kind: code
status: blocked
epic: port-merge-base
risk: high
port: true
depends_on: [readers-exit, port-wait-pr]
needs: the epics this one waits on (readers-exit, port-wait-pr): this epic is planned ahead of them, so every story waits until they land
touches: [internal/merge/unionhunks.go, internal/merge/unionhunks_test.go]
estimate_lines: 170
easy: false
---

# Go that nothing runs: how merge resolves a list file's conflict hunks

Needs nothing. Planned ahead of its dependency epics (2026-12-06): every story waits on readers-exit, port-wait-pr and the epics before them. risk high: it decides what merge's own merge commit holds. Which files merge may union is internal/listfile's (list-file-no-clash, https://github.com/ashourixyz/swarm-dev/pull/1383, on main), which bash's union_file already runs through `_union-file`; this story adds no copy of it. internal/merge/unionhunks.go, rule for rule from union_hunks (bin/lib/merge.sh:988-1001). UnionHunks: a diff3 file in; each hunk resolved as ours, then theirs; or the awk's stop text: a marker-like line outside a hunk, a hunk with no base part, a base part that is not empty (quoting its first 80 bytes, as mawk on Linux CI and BWK awk on macOS count), a stray marker, a hunk that does not end, no hunk. Patterns are constants. A pure function: no git and no file.

**Done when:**
- Go tests, wants recorded from the bash with the commands in the PR (union_hunks over each input, under mawk as Linux CI's diff run uses, named in the PR): two hunks resolved; each of the six stops; a CRLF line; an ASCII base line over 80 bytes; a multi-byte line that crosses byte 80.
- Each goes red on a worktree copy without .git with one rule broken (theirs before ours, the empty-base check dropped, the quote cut by characters); the PR quotes the FAIL lines.
- gofmt -l . prints nothing; go vet ./... and go test ./... (internal/layers included) pass.
